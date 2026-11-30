package otel

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	keelcore "github.com/slice-soft/ss-keel-core/core"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
)

// instrumentationName is the instrumentation scope of the spans and metrics
// this package produces, so backends can tell them apart from the app's own.
const instrumentationName = "github.com/slice-soft/ss-keel-otel"

// durationBuckets are the explicit boundaries the HTTP semantic conventions
// recommend for http.server.request.duration, in seconds.
var durationBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.075, 0.1, 0.25, 0.5, 0.75, 1, 2.5, 5, 7.5, 10}

// Middleware returns a Fiber handler that creates an OTel server span per
// HTTP request and records the http.server.request.duration and
// http.server.active_requests metrics. It extracts incoming trace context
// (W3C TraceContext + Baggage) and stores the span in the Fiber user context
// so handlers can start child spans from c.UserContext().
//
// Only routes registered after this middleware are traced, so setupOtel runs
// right after core.New, ahead of addons that register routes (OAuth login).
// /health is registered by core.New itself and is never traced; requests
// under Config.PanelPath (DevPanel) are skipped.
//
// Usage:
//
//	app.Fiber().Use(otelProvider.Middleware())
func (p *Provider) Middleware() fiber.Handler {
	if !p.IsEnabled() {
		return func(c *fiber.Ctx) error { return c.Next() }
	}

	tracer := p.tracerProvider.Tracer(instrumentationName)
	meter := p.meterProvider.Meter(instrumentationName)
	propagator := propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{})

	duration, _ := meter.Float64Histogram("http.server.request.duration",
		metric.WithUnit("s"),
		metric.WithDescription("Duration of HTTP server requests."),
		metric.WithExplicitBucketBoundaries(durationBuckets...),
	)
	active, _ := meter.Int64UpDownCounter("http.server.active_requests",
		metric.WithUnit("{request}"),
		metric.WithDescription("Number of active HTTP server requests."),
	)

	panelPath := strings.TrimRight(strings.TrimSpace(p.config.PanelPath), "/")

	return func(c *fiber.Ctx) (err error) {
		if panelPath != "" && underPrefix(c.Path(), panelPath) {
			return c.Next()
		}
		start := time.Now()
		self := c.Route()
		method := strings.Clone(c.Method())
		scheme := strings.Clone(c.Protocol())

		ctx := propagator.Extract(c.UserContext(), fiberCarrier{c: c})

		attrs := []attribute.KeyValue{
			semconv.HTTPRequestMethodKey.String(method),
			semconv.URLPath(strings.Clone(c.Path())),
			semconv.URLScheme(scheme),
			semconv.ClientAddress(strings.Clone(c.IP())),
		}
		host, port := splitHostPort(strings.Clone(c.Hostname()), scheme)
		if host != "" {
			attrs = append(attrs, semconv.ServerAddress(host))
		}
		if port > 0 {
			attrs = append(attrs, semconv.ServerPort(port))
		}
		if ua := c.Get(fiber.HeaderUserAgent); ua != "" {
			attrs = append(attrs, semconv.UserAgentOriginal(strings.Clone(ua)))
		}

		// The matched route is only known after c.Next(); start with the method.
		ctx, span := tracer.Start(ctx, method,
			trace.WithSpanKind(trace.SpanKindServer),
			trace.WithAttributes(attrs...),
		)
		activeAttrs := metric.WithAttributes(semconv.HTTPRequestMethodKey.String(method), semconv.URLScheme(scheme))
		active.Add(ctx, 1, activeAttrs)
		c.SetUserContext(ctx)

		// finish runs on every exit path, including a panic in a handler.
		finish := func(status int, err error, panicked bool) {
			defer span.End()
			defer active.Add(ctx, -1, activeAttrs)

			metricAttrs := []attribute.KeyValue{
				semconv.HTTPRequestMethodKey.String(method),
				semconv.URLScheme(scheme),
				semconv.HTTPResponseStatusCode(status),
			}
			if route, ok := matchedRoute(c, self); ok && !panicked && !isRouteNotFound(err, method) {
				span.SetName(method + " " + route)
				span.SetAttributes(semconv.HTTPRoute(route))
				metricAttrs = append(metricAttrs, semconv.HTTPRoute(route))
			}
			span.SetAttributes(semconv.HTTPResponseStatusCode(status))

			// Server spans: 5xx is an error; 4xx is the client's and stays Unset.
			if status >= 500 {
				if err != nil {
					span.RecordError(err)
					span.SetStatus(codes.Error, err.Error())
				} else {
					span.SetStatus(codes.Error, strconv.Itoa(status))
				}
				metricAttrs = append(metricAttrs, semconv.ErrorTypeKey.String(errorType(status, err)))
			}

			duration.Record(ctx, time.Since(start).Seconds(), metric.WithAttributes(metricAttrs...))
		}

		defer func() {
			if r := recover(); r != nil {
				finish(fiber.StatusInternalServerError, fmt.Errorf("panic: %v", r), true)
				panic(r)
			}
		}()

		err = c.Next()
		finish(resolveStatus(c, err), err, false)
		return err
	}
}

// matchedRoute returns the route template that handled the request. When no
// route matched, c.Route() still points at this middleware's own route (or
// another middleware's), which is not the request's route.
func matchedRoute(c *fiber.Ctx, self *fiber.Route) (string, bool) {
	r := c.Route()
	if r == nil || r == self || r.Path == "" || len(r.Handlers) == 0 {
		return "", false
	}
	return strings.Clone(r.Path), true
}

// isRouteNotFound reports Fiber's own 404 for a request no route matched.
func isRouteNotFound(err error, method string) bool {
	var fe *fiber.Error
	return errors.As(err, &fe) && fe.Code == fiber.StatusNotFound && strings.HasPrefix(fe.Message, "Cannot "+method+" ")
}

func errorType(status int, err error) string {
	if err != nil && status >= 500 {
		var ke *keelcore.KError
		if !errors.As(err, &ke) {
			if _, ok := err.(*fiber.Error); !ok {
				return fmt.Sprintf("%T", err)
			}
		}
	}
	return strconv.Itoa(status)
}

// splitHostPort separates the Host header into server.address and
// server.port, falling back to the scheme's default port.
func splitHostPort(hostport, scheme string) (string, int) {
	host := hostport
	portStr := ""
	if i := strings.LastIndexByte(hostport, ':'); i >= 0 && !strings.HasSuffix(hostport, "]") {
		host, portStr = hostport[:i], hostport[i+1:]
	}
	host = strings.Trim(host, "[]")
	if port, err := strconv.Atoi(portStr); err == nil {
		return host, port
	}
	switch scheme {
	case "https":
		return host, 443
	case "http":
		return host, 80
	}
	return host, 0
}

// resolveStatus returns the true HTTP status code for the request.
// c.Response().StatusCode() reads 200 before Fiber's error handler runs,
// so we inspect the returned error directly when one is present.
func resolveStatus(c *fiber.Ctx, err error) int {
	if err != nil {
		var ke *keelcore.KError
		if errors.As(err, &ke) {
			return ke.StatusCode
		}
		var fe *fiber.Error
		if errors.As(err, &fe) {
			return fe.Code
		}
		return fiber.StatusInternalServerError
	}
	return c.Response().StatusCode()
}

// fiberCarrier adapts Fiber's request/response headers to propagation.TextMapCarrier.
type fiberCarrier struct{ c *fiber.Ctx }

func (f fiberCarrier) Get(key string) string { return f.c.Get(key) }

func (f fiberCarrier) Set(key, val string) { f.c.Set(key, val) }

func (f fiberCarrier) Keys() []string {
	headers := f.c.GetReqHeaders()
	keys := make([]string, 0, len(headers))
	for k := range headers {
		keys = append(keys, k)
	}
	return keys
}

var _ propagation.TextMapCarrier = fiberCarrier{}

// underPrefix reports whether path is prefix or below it ("/keel/panel",
// "/keel/panel/addons"), but not a sibling such as "/keel/panelist".
func underPrefix(path, prefix string) bool {
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}
