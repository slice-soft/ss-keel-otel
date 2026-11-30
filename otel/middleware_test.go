package otel

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/recover"
	keelcore "github.com/slice-soft/ss-keel-core/core"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

type harness struct {
	app      *fiber.App
	provider *Provider
	spans    *tracetest.InMemoryExporter
	reader   *sdkmetric.ManualReader
}

// newHarness wires a provider to in-memory exporters and mounts the
// middleware the way setup_otel.go does: on the app, before the routes.
func newHarness(t *testing.T) *harness {
	t.Helper()
	spans := tracetest.NewInMemoryExporter()
	reader := sdkmetric.NewManualReader()
	p := newEnabledProvider(
		Config{Enabled: true, ServiceName: "test-svc"},
		nil,
		sdktrace.WithSyncer(spans),
		reader,
	)
	t.Cleanup(func() { _ = p.Shutdown(context.Background()) })

	app := fiber.New(fiber.Config{
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			var ke *keelcore.KError
			if errors.As(err, &ke) {
				return c.Status(ke.StatusCode).SendString(ke.Message)
			}
			var fe *fiber.Error
			if errors.As(err, &fe) {
				return c.Status(fe.Code).SendString(fe.Message)
			}
			return c.Status(500).SendString(err.Error())
		},
	})
	app.Use(recover.New())
	app.Use(p.Middleware())
	app.Get("/users/:id", func(c *fiber.Ctx) error { return c.SendString("ok") })
	app.Get("/missing/:id", func(c *fiber.Ctx) error { return keelcore.NotFound("user not found") })
	app.Post("/invalid", func(c *fiber.Ctx) error { return fiber.NewError(422, "bad body") })
	app.Get("/boom", func(c *fiber.Ctx) error { return errors.New("database exploded") })
	app.Get("/status503", func(c *fiber.Ctx) error { return c.SendStatus(503) })
	app.Get("/panic", func(c *fiber.Ctx) error { panic("nil map") })
	return &harness{app: app, provider: p, spans: spans, reader: reader}
}

func (h *harness) do(t *testing.T, method, target string, headers ...string) int {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	resp, err := h.app.Test(req, -1)
	if err != nil {
		t.Fatalf("%s %s: %v", method, target, err)
	}
	return resp.StatusCode
}

func (h *harness) onlySpan(t *testing.T) tracetest.SpanStub {
	t.Helper()
	got := h.spans.GetSpans()
	if len(got) != 1 {
		t.Fatalf("expected 1 span, got %d", len(got))
	}
	return got[0]
}

func attrMap(kvs []attribute.KeyValue) map[attribute.Key]attribute.Value {
	m := make(map[attribute.Key]attribute.Value, len(kvs))
	for _, kv := range kvs {
		m[kv.Key] = kv.Value
	}
	return m
}

func TestMiddleware_MatchedRouteSpan(t *testing.T) {
	h := newHarness(t)
	if code := h.do(t, "GET", "http://api.example.com:8080/users/42", "User-Agent", "curl/8"); code != 200 {
		t.Fatalf("status = %d", code)
	}
	s := h.onlySpan(t)
	if s.Name != "GET /users/:id" {
		t.Errorf("name = %q, want GET /users/:id", s.Name)
	}
	if s.SpanKind != trace.SpanKindServer {
		t.Errorf("kind = %v, want server", s.SpanKind)
	}
	if s.Status.Code != codes.Unset {
		t.Errorf("status = %v, want Unset", s.Status.Code)
	}
	if s.InstrumentationScope.Name != instrumentationName {
		t.Errorf("scope = %q, want %q", s.InstrumentationScope.Name, instrumentationName)
	}
	a := attrMap(s.Attributes)
	want := map[attribute.Key]any{
		"http.request.method":       "GET",
		"http.route":                "/users/:id",
		"http.response.status_code": int64(200),
		"url.path":                  "/users/42",
		"url.scheme":                "http",
		"server.address":            "api.example.com",
		"server.port":               int64(8080),
		"user_agent.original":       "curl/8",
	}
	for k, v := range want {
		if got, ok := a[k]; !ok || got.AsInterface() != v {
			t.Errorf("%s = %v, want %v", k, got.AsInterface(), v)
		}
	}
	if _, ok := a["client.address"]; !ok {
		t.Error("client.address missing")
	}
	if _, ok := a["net.peer.ip"]; ok {
		t.Error("net.peer.ip is deprecated; use client.address")
	}
}

// Semantic conventions: a 4xx on a server span is the client's fault and
// must leave the span status Unset, or every 404 counts as a server error.
func TestMiddleware_ClientErrorsLeaveStatusUnset(t *testing.T) {
	for _, tc := range []struct {
		method, path string
		code         int
	}{
		{"GET", "/missing/1", 404},
		{"POST", "/invalid", 422},
	} {
		t.Run(tc.path, func(t *testing.T) {
			h := newHarness(t)
			if code := h.do(t, tc.method, tc.path); code != tc.code {
				t.Fatalf("status = %d, want %d", code, tc.code)
			}
			s := h.onlySpan(t)
			if s.Status.Code != codes.Unset {
				t.Errorf("status = %v (%q), want Unset", s.Status.Code, s.Status.Description)
			}
			if got := attrMap(s.Attributes)["http.response.status_code"].AsInt64(); got != int64(tc.code) {
				t.Errorf("http.response.status_code = %d, want %d", got, tc.code)
			}
		})
	}
}

func TestMiddleware_UnmatchedRouteHasNoRoute(t *testing.T) {
	h := newHarness(t)
	if code := h.do(t, "GET", "/nope/random/path"); code != 404 {
		t.Fatalf("status = %d", code)
	}
	s := h.onlySpan(t)
	if s.Name != "GET" {
		t.Errorf("name = %q, want GET (no route matched)", s.Name)
	}
	if _, ok := attrMap(s.Attributes)["http.route"]; ok {
		t.Errorf("http.route must be absent for unmatched requests, got %v", attrMap(s.Attributes)["http.route"])
	}
	if s.Status.Code != codes.Unset {
		t.Errorf("status = %v, want Unset", s.Status.Code)
	}
}

func TestMiddleware_ServerErrorsMarkSpanAsError(t *testing.T) {
	for _, path := range []string{"/boom", "/status503"} {
		t.Run(path, func(t *testing.T) {
			h := newHarness(t)
			h.do(t, "GET", path)
			s := h.onlySpan(t)
			if s.Status.Code != codes.Error {
				t.Errorf("status = %v, want Error", s.Status.Code)
			}
		})
	}
}

func TestMiddleware_PanicIsRecordedAndRepanicked(t *testing.T) {
	h := newHarness(t)
	if code := h.do(t, "GET", "/panic"); code != 500 {
		t.Fatalf("status = %d, want 500 from the outer recover", code)
	}
	s := h.onlySpan(t)
	if s.Status.Code != codes.Error {
		t.Errorf("status = %v, want Error", s.Status.Code)
	}
	if got := attrMap(s.Attributes)["http.response.status_code"].AsInt64(); got != 500 {
		t.Errorf("http.response.status_code = %d, want 500", got)
	}
	if len(s.Events) == 0 || s.Events[0].Name != "exception" {
		t.Errorf("expected an exception event, got %+v", s.Events)
	}
}

func TestMiddleware_ContinuesIncomingTrace(t *testing.T) {
	h := newHarness(t)
	h.do(t, "GET", "/users/1", "traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	s := h.onlySpan(t)
	if s.SpanContext.TraceID().String() != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Errorf("trace id = %s, want the incoming one", s.SpanContext.TraceID())
	}
	if s.Parent.SpanID().String() != "00f067aa0ba902b7" {
		t.Errorf("parent = %s, want 00f067aa0ba902b7", s.Parent.SpanID())
	}
}

func TestMiddleware_ChildSpansNestUnderRequest(t *testing.T) {
	h := newHarness(t)
	h.app.Get("/nested", func(c *fiber.Ctx) error {
		_, child := h.provider.tracer.Start(c.UserContext(), "UserService.Get")
		child.End()
		return c.SendString("ok")
	})
	h.do(t, "GET", "/nested")
	got := h.spans.GetSpans()
	if len(got) != 2 {
		t.Fatalf("expected 2 spans, got %d", len(got))
	}
	child, server := got[0], got[1]
	if child.Parent.SpanID() != server.SpanContext.SpanID() {
		t.Errorf("child parent = %s, want server span %s", child.Parent.SpanID(), server.SpanContext.SpanID())
	}
}

func TestMiddleware_RecordsRequestDurationMetric(t *testing.T) {
	h := newHarness(t)
	h.do(t, "GET", "/users/1")
	h.do(t, "GET", "/users/2")
	h.do(t, "GET", "/missing/9")

	var rm metricdata.ResourceMetrics
	if err := h.reader.Collect(context.Background(), &rm); err != nil {
		t.Fatal(err)
	}
	var duration *metricdata.Histogram[float64]
	var active *metricdata.Sum[int64]
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			switch m.Name {
			case "http.server.request.duration":
				if m.Unit != "s" {
					t.Errorf("duration unit = %q, want s", m.Unit)
				}
				d := m.Data.(metricdata.Histogram[float64])
				duration = &d
			case "http.server.active_requests":
				d := m.Data.(metricdata.Sum[int64])
				active = &d
			}
		}
	}
	if duration == nil {
		t.Fatal("http.server.request.duration was not recorded")
	}
	counts := map[string]uint64{}
	for _, dp := range duration.DataPoints {
		route, _ := dp.Attributes.Value("http.route")
		status, _ := dp.Attributes.Value("http.response.status_code")
		counts[route.AsString()+" "+status.Emit()] += dp.Count
	}
	if counts["/users/:id 200"] != 2 || counts["/missing/:id 404"] != 1 {
		t.Errorf("duration counts by route/status = %v", counts)
	}
	if active == nil {
		t.Fatal("http.server.active_requests was not recorded")
	}
	for _, dp := range active.DataPoints {
		if dp.Value != 0 {
			t.Errorf("active requests = %d after all requests finished, want 0", dp.Value)
		}
	}
}

func TestSpanEventProcessor_LevelFollowsStatusCode(t *testing.T) {
	h := newHarness(t)
	events := h.provider.events
	h.do(t, "GET", "/users/1")
	h.do(t, "GET", "/missing/1")
	h.do(t, "GET", "/boom")
	levels := []string{(<-events).Level, (<-events).Level, (<-events).Level}
	want := []string{"info", "warn", "error"}
	for i := range want {
		if levels[i] != want[i] {
			t.Errorf("levels = %v, want %v", levels, want)
			break
		}
	}
}

func TestMiddleware_UnmatchedRouteWithLaterMiddleware(t *testing.T) {
	h := newHarness(t)
	h.app.Use(func(c *fiber.Ctx) error { return c.Next() }) // e.g. a module's own middleware
	h.do(t, "GET", "/still/nothing")
	s := h.onlySpan(t)
	if s.Name != "GET" {
		t.Errorf("name = %q, want GET", s.Name)
	}
	if _, ok := attrMap(s.Attributes)["http.route"]; ok {
		t.Error("http.route must be absent for unmatched requests")
	}
}

// A plain error from a handler is a 500 once Fiber's error handler runs;
// reading the response status before that reported 200.
func TestMiddleware_PlainErrorIsStatus500(t *testing.T) {
	h := newHarness(t)
	h.do(t, "GET", "/boom")
	if got := attrMap(h.onlySpan(t).Attributes)["http.response.status_code"].AsInt64(); got != 500 {
		t.Errorf("http.response.status_code = %d, want 500", got)
	}
}

// With Fiber's zero-copy mode and a proxy header, c.IP() points into the
// request buffer. Spans are exported after the request, so the attribute must
// be a copy, or it shows the next request's bytes.
func TestMiddleware_ClientAddressSurvivesBufferReuse(t *testing.T) {
	spans := tracetest.NewInMemoryExporter()
	p := newEnabledProvider(Config{Enabled: true, ServiceName: "test-svc"}, nil, sdktrace.WithSyncer(spans), sdkmetric.NewManualReader())
	t.Cleanup(func() { _ = p.Shutdown(context.Background()) })
	app := fiber.New(fiber.Config{ProxyHeader: "X-Forwarded-For"})
	app.Use(p.Middleware())
	app.Get("/*", func(c *fiber.Ctx) error { return c.SendString("ok") })

	sent := []string{"198.51.100.20", "203.0.113.9", "192.0.2.77", "198.51.100.3", "203.0.113.250"}
	for i, ip := range sent {
		req := httptest.NewRequest("GET", "/"+strings.Repeat("p", i*3), nil)
		req.Header.Set("X-Filler", strings.Repeat("f", 5-i))
		req.Header.Set("X-Forwarded-For", ip)
		if _, err := app.Test(req, -1); err != nil {
			t.Fatal(err)
		}
	}
	for i, span := range spans.GetSpans() {
		for _, a := range span.Attributes {
			if a.Key == "client.address" && a.Value.AsString() != sent[i] {
				t.Errorf("span %d: client.address = %q, want %q", i, a.Value.AsString(), sent[i])
			}
		}
	}
}

func TestMiddleware_SkipsDevPanelRoutes(t *testing.T) {
	spans := tracetest.NewInMemoryExporter()
	p := newEnabledProvider(Config{Enabled: true, ServiceName: "test-svc", PanelPath: "/keel/panel/"}, nil, sdktrace.WithSyncer(spans), sdkmetric.NewManualReader())
	t.Cleanup(func() { _ = p.Shutdown(context.Background()) })
	app := fiber.New()
	app.Use(p.Middleware())
	app.Get("/*", func(c *fiber.Ctx) error { return c.SendString("ok") })

	for _, target := range []string{"/keel/panel", "/keel/panel/addons/otel", "/keel/panelist", "/users"} {
		if _, err := app.Test(httptest.NewRequest("GET", target, nil), -1); err != nil {
			t.Fatal(err)
		}
	}
	var traced []string
	for _, s := range spans.GetSpans() {
		for _, a := range s.Attributes {
			if a.Key == "url.path" {
				traced = append(traced, a.Value.AsString())
			}
		}
	}
	if strings.Join(traced, ",") != "/keel/panelist,/users" {
		t.Fatalf("traced %v, want only /keel/panelist and /users", traced)
	}
}
