<img src="https://cdn.slicesoft.dev/boat.svg" width="400" />

# ss-keel-otel
Official OpenTelemetry addon for Keel — traces, metrics, and automatic Fiber HTTP spans via OTLP.

[![CI](https://github.com/slice-soft/ss-keel-otel/actions/workflows/ci.yml/badge.svg)](https://github.com/slice-soft/ss-keel-otel/actions)
[![Release](https://img.shields.io/github/v/release/slice-soft/ss-keel-otel)](https://github.com/slice-soft/ss-keel-otel/releases)
![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?logo=go&logoColor=white)
[![Go Report Card](https://goreportcard.com/badge/github.com/slice-soft/ss-keel-otel)](https://goreportcard.com/report/github.com/slice-soft/ss-keel-otel)
[![Go Reference](https://pkg.go.dev/badge/github.com/slice-soft/ss-keel-otel.svg)](https://pkg.go.dev/github.com/slice-soft/ss-keel-otel)
![License](https://img.shields.io/badge/License-MIT-green)
![Made in Colombia](https://img.shields.io/badge/Made%20in-Colombia-FCD116?labelColor=003893)


## OpenTelemetry addon for Keel

`ss-keel-otel` adds distributed tracing and metrics to a [Keel](https://keel-go.dev) application via the [OpenTelemetry Go SDK](https://opentelemetry.io/docs/languages/go/).
It implements `contracts.Tracer` from `ss-keel-core`, registers automatic HTTP spans for every Fiber request, and exports telemetry through OTLP to any compatible observability backend — Grafana, Jaeger, Datadog, New Relic, AWS X-Ray, Honeycomb, and more.

When `OTEL_ENABLED=false` (the default) the addon is completely inert — no SDK components are initialized, no connections are made, and all spans are no-ops.

---

## 🚀 Installation

```bash
keel add otel
```

The Keel CLI will:
1. Add `github.com/slice-soft/ss-keel-otel` as a dependency.
2. Create `cmd/setup_otel.go` and inject initialization code into `cmd/main.go`,
   right after `app := core.New(...)` (keel CLI v1.28.0 or later).
3. Register the Fiber HTTP middleware and OTel shutdown hook automatically.
4. Add all required environment variable examples to `.env` and `.env.example`.

---

## 📡 What the middleware records

Every request handled by a route registered after the middleware gets a
server span named `METHOD /route/template` (just `METHOD` when no route
matched, so random 404 paths do not create one span name each). Following the
[HTTP semantic conventions](https://opentelemetry.io/docs/specs/semconv/http/http-spans/):

| Attribute | Example |
|---|---|
| `http.request.method` | `GET` |
| `http.route` | `/users/:id` (absent when no route matched) |
| `url.path` / `url.scheme` | `/users/123` / `https` |
| `server.address` / `server.port` | `api.myapp.com` / `443` |
| `client.address` | `203.0.113.1` |
| `user_agent.original` | `curl/8.5.0` |
| `http.response.status_code` | `200` |

Only 5xx responses and panics mark the span as `Error`; 4xx responses are
client errors and leave the status unset. A panic is recorded on the span
and re-raised for your recover middleware.

Metrics, exported through the same OTLP endpoint:

| Metric | Type | Attributes |
|---|---|---|
| `http.server.request.duration` (s) | histogram | method, route, status code, scheme, `error.type` on 5xx |
| `http.server.active_requests` | up-down counter | method, scheme |

`/health` and the DevPanel routes are registered before the middleware in a
generated project, so they are not traced.

---

## ⚙️ Configuration

Configuration is loaded through Keel's typed config system (`application.properties` + env vars):

```go
provider, err := ssotel.New(ssotel.Config{
    Enabled:          true,
    ServiceName:      "my-api",
    ServiceVersion:   "1.4.2",
    Environment:      "production",
    ExporterProtocol: ssotel.ProtocolHTTP, // or ssotel.ProtocolGRPC
    SamplerType:      ssotel.SamplerParentBasedAlwaysOn,
    Logger:           log,
})
```

| Field | Default | Description |
|---|---|---|
| `Enabled` | `false` | Master switch — must be `true` to activate |
| `ServiceName` | `app.name`, else `keel-app` | Logical service name shown in dashboards |
| `ServiceVersion` | `0.0.0` | Reported as a resource attribute |
| `Environment` | `development` | Deployment environment |
| `ExporterProtocol` | `http/protobuf` | `http/protobuf` or `grpc` |
| `SamplerType` | `parentbased_always_on` | Sampler strategy |
| `SamplerArg` | — | Ratio value for ratio-based samplers |

---

## 🌐 Environment variables

The OTLP exporters read standard OTel env vars directly — no extra config needed:

| Variable | Default | Description |
|---|---|---|
| `OTEL_ENABLED` | `false` | Enable telemetry |
| `OTEL_SERVICE_NAME` | `app.name` | Service name (empty uses `app.name`) |
| `OTEL_SERVICE_VERSION` | `0.0.0` | Service version |
| `OTEL_ENVIRONMENT` | `development` | Deployment environment |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | `http://localhost:4318` | Collector endpoint |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `http/protobuf` | `http/protobuf` or `grpc` |
| `OTEL_EXPORTER_OTLP_HEADERS` | — | Auth headers (e.g. `Authorization=Bearer <token>`) |
| `OTEL_TRACES_SAMPLER` | `parentbased_always_on` | Sampler strategy |
| `OTEL_TRACES_SAMPLER_ARG` | — | Sampler ratio (e.g. `0.1` = 10%) |

---

## 📡 HTTP middleware

The addon automatically registers a Fiber middleware that creates a server span for every HTTP request:

```go
// Registered automatically by setupOtel()
app.Fiber().Use(provider.Middleware())
```

Fiber runs a middleware only for routes registered **after** it. Call
`setupOtel` right after `core.New`, before any setup that registers routes:
`setupOAuth` registers the login and callback routes, and placed below it they
get no server span and their calls to the provider appear as orphan traces.

```go
app := core.New(appConfig)

otelProvider := setupOtel(app, appLogger) // first
panel := setupDevPanel(app)
// ... setupOAuth, setupMongo, modules
```

Requests under `panel.path` (DevPanel, `/keel/panel` by default) are not
traced: the panel polls itself and would bury the application's traces.
`/health` is registered by `core.New` and is not traced either.

Each request span includes: HTTP method, URL path, route pattern, status code, client IP, and error recording.
Incoming trace context is extracted from `traceparent` / `baggage` headers (W3C TraceContext).

---

## 🔍 Manual spans

Use `app.Tracer()` to start child spans anywhere in your application:

```go
func (s *UserService) GetByID(ctx context.Context, id string) (*User, error) {
    ctx, span := app.Tracer().Start(ctx, "UserService.GetByID")
    defer span.End()

    span.SetAttribute("user.id", id)

    user, err := s.repo.FindByID(ctx, id)
    if err != nil {
        span.RecordError(err)
        return nil, err
    }
    return user, nil
}
```

In Fiber handlers, pass `c.UserContext()` as the parent context:

```go
func (h *Handler) GetUser(c *httpx.Ctx) error {
    ctx, span := app.Tracer().Start(c.UserContext(), "GetUser")
    defer span.End()
    // ...
}
```

---

## 📊 Samplers

| Value | Description |
|---|---|
| `always_on` | Sample every trace (high volume — development only) |
| `always_off` | Drop all traces |
| `parentbased_always_on` | Follow parent decision; sample root spans always (default) |
| `traceidratio` | Sample a fraction of root spans independently |
| `parentbased_traceidratio` | Follow parent decision; sample root spans at the given ratio |

Production recommendation: `parentbased_traceidratio` with `OTEL_TRACES_SAMPLER_ARG=0.1` (10%).

---

## 🔌 Backends

The addon exports via OTLP — compatible with any standard backend:

| Backend | OTLP endpoint | Notes |
|---|---|---|
| **Grafana** | Grafana Alloy / Grafana Cloud OTLP | Traces → Tempo, Metrics → Prometheus/Mimir |
| **Jaeger** | `http://localhost:4318` | Enable OTLP receiver in Jaeger |
| **Datadog** | Datadog Agent OTLP receiver | Set `DD_OTLP_CONFIG_RECEIVER_PROTOCOLS_HTTP_ENDPOINT` |
| **New Relic** | `https://otlp.nr-data.net` | Add `api-key` header |
| **Honeycomb** | `https://api.honeycomb.io` | Add `x-honeycomb-team` header |
| **AWS X-Ray** | OTel Collector with X-Ray exporter | Use ADOT collector |
| **OTel Collector** | `http://localhost:4318` | Relay to any backend |

---

## 🤚 CI/CD and releases

- **CI** runs on every pull request targeting `main` via `.github/workflows/ci.yml`.
- **Releases** are created automatically on merge to `main` via `.github/workflows/release.yml` using Release Please.

---

## 💡 Recommendations

* Keep `OTEL_ENABLED=false` in development and enable per environment — telemetry should never break a startup.
* Use `parentbased_traceidratio` with a ratio of `0.01`–`0.1` in production to control cost.
* Accept `contracts.Tracer` in your services — not `*ssotel.Provider` — so you can swap the implementation in tests.

---

## Contributing

See [CONTRIBUTING.md](./CONTRIBUTING.md) for setup and repository-specific rules.
The base workflow, commit conventions, and community standards live in [ss-community](https://github.com/slice-soft/ss-community/blob/main/CONTRIBUTING.md).

## Community

- 💬 **Questions and chat:** [SliceSoft Discord](https://discord.gg/JTTXyX5cEQ), channel `#help`
- 🐛 **Bugs, ideas and proposals:** [open an issue](https://github.com/slice-soft/ss-keel-otel/issues/new/choose)
- 📜 **Governance:** the rules for every SliceSoft project live in [ss-community](https://github.com/slice-soft/ss-community). Key documents:

| Document | |
|---|---|
| [CONTRIBUTING.md](https://github.com/slice-soft/ss-community/blob/main/CONTRIBUTING.md) | Workflow, commit conventions, and PR guidelines |
| [GOVERNANCE.md](https://github.com/slice-soft/ss-community/blob/main/GOVERNANCE.md) | Decision-making, roles, and release process |
| [CODE_OF_CONDUCT.md](https://github.com/slice-soft/ss-community/blob/main/CODE_OF_CONDUCT.md) | Community standards |
| [VERSIONING.md](https://github.com/slice-soft/ss-community/blob/main/VERSIONING.md) | SemVer policy and breaking changes |
| [SECURITY.md](https://github.com/slice-soft/ss-community/blob/main/SECURITY.md) | How to report vulnerabilities |
| [MAINTAINERS.md](https://github.com/slice-soft/ss-community/blob/main/MAINTAINERS.md) | Active maintainers |

## License

MIT License - see [LICENSE](LICENSE) for details.

## Links

- Website: [keel-go.dev](https://keel-go.dev)
- GitHub: [github.com/slice-soft/ss-keel-otel](https://github.com/slice-soft/ss-keel-otel)
- Documentation: [docs.keel-go.dev](https://docs.keel-go.dev)

---

Made by [SliceSoft](https://slicesoft.dev) — Colombia 💙
