package otel

import (
	"context"
	"testing"

	"github.com/slice-soft/ss-keel-core/contracts"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

var _ contracts.Debuggable = (*Provider)(nil)

type registryMock struct{ addons []contracts.Debuggable }

func (r *registryMock) RegisterAddon(d contracts.Debuggable) { r.addons = append(r.addons, d) }

func newTestTracer(events chan contracts.PanelEvent) *sdktrace.TracerProvider {
	return sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(newSpanEventProcessor(events, "otel")))
}

func TestSpanEventProcessor_EmitsEventOnSpanEnd(t *testing.T) {
	events := make(chan contracts.PanelEvent, 1)
	tp := newTestTracer(events)
	defer tp.Shutdown(context.Background())

	_, span := tp.Tracer("test").Start(context.Background(), "load-user")
	span.SetAttributes(attribute.String("user.id", "42"))
	span.End()

	select {
	case ev := <-events:
		if ev.AddonID != "otel" || ev.Label != "load-user" || ev.Level != "info" {
			t.Fatalf("unexpected event: %+v", ev)
		}
		detail := ev.Detail
		if detail["user.id"] != "42" || detail["trace_id"] == "" || detail["duration"] == nil {
			t.Fatalf("unexpected detail: %+v", detail)
		}
	default:
		t.Fatal("no event emitted when the span ended")
	}
}

func TestSpanEventProcessor_ErrorStatusIsErrorLevel(t *testing.T) {
	events := make(chan contracts.PanelEvent, 1)
	tp := newTestTracer(events)
	defer tp.Shutdown(context.Background())

	_, span := tp.Tracer("test").Start(context.Background(), "charge")
	span.SetStatus(codes.Error, "card declined")
	span.End()

	if ev := <-events; ev.Level != "error" {
		t.Fatalf("level = %q, want error", ev.Level)
	}
}

func TestSpanEventProcessor_DropsWhenChannelFull(t *testing.T) {
	events := make(chan contracts.PanelEvent, 1)
	tp := newTestTracer(events)
	defer tp.Shutdown(context.Background())

	tracer := tp.Tracer("test")
	for i := 0; i < 3; i++ {
		_, span := tracer.Start(context.Background(), "op")
		span.End() // must not block once the buffer is full
	}
	if len(events) != 1 {
		t.Fatalf("buffered events = %d, want 1", len(events))
	}
}

func TestProvider_RegisterWithPanel(t *testing.T) {
	p, err := New(Config{Enabled: false, ServiceName: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if p.PanelEvents() == nil {
		t.Fatal("disabled provider must still expose a non-nil events channel")
	}
	r := &registryMock{}
	p.RegisterWithPanel(r)
	if len(r.addons) != 1 || r.addons[0].PanelID() != "otel" || r.addons[0].PanelLabel() != "OpenTelemetry" {
		t.Fatalf("unexpected registration: %+v", r.addons)
	}
}
