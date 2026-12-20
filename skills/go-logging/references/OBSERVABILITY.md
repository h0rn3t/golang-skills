# Production Observability Checklist

> Sources: https://pkg.go.dev/log/slog; https://prometheus.io/docs/practices/histograms/; https://opentelemetry.io/docs/languages/go/
> Authority: advisory
> Last verified: 2026-10-30

> **Advisory**: Apply this checklist to production services. Skip libraries
> and CLIs. Use the project's existing stack. Translate the Prometheus terms
> for OpenTelemetry or the installed vendor agent.

Before you finish a service feature, check that operators can detect failures.

**Metrics**

- Count operations and errors. Use histograms for latency. Histograms
  aggregate across instances. Summary quantiles do not.
- Match buckets to expected latency (`prometheus.ExponentialBuckets`).
  `DefBuckets` starts at 5 ms and can hide a sub-millisecond p99.
- End counter names in `_total`. Use units such as `_seconds` or `_bytes`.
- For Prometheus exemplars, enable OpenMetrics
  (`promhttp.HandlerOpts{EnableOpenMetrics: true}`).
- Keep each query beside its metric declaration.

**Cardinality**

- Use bounded labels such as method, route pattern and status. Exclude user
  IDs, full URLs and request bodies.
- Read `_, route := mux.Handler(r)` before `next`. Use
  `cmp.Or(route, "unmatched")` for the label. A 404 or 405 gives `""`.
- Do not rely on `r.Pattern` unless `next` is the mux itself. A wrapper
  that passes `r.WithContext(…)` can leave the original field empty.

**Logs**

- Include the request or trace ID in structured records.
  Follow [Request-Scoped Logging](../SKILL.md#request-scoped-logging).
- In an OpenTelemetry handler, read `sc := trace.SpanContextFromContext(ctx)`.
  If `sc.IsValid()`, set `trace_id` from `sc.TraceID().String()` and
  `span_id` from `sc.SpanID().String()`. Never read the trace ID from a
  context key of your own.
- Keep the stdout handler beside `otelslog.NewHandler` with
  `slog.NewMultiHandler`. The global OTel `LoggerProvider` discards records
  until `global.SetLoggerProvider` installs a provider with an exporter.

**Traces**

- Alongside `otel.SetTracerProvider`, call `otel.SetTextMapPropagator` with
  `propagation.TraceContext{}`. Without a propagator,
  `otelhttp.NewHandler` and `otelhttp.NewTransport` cannot propagate
  `traceparent`. Each service then starts its own trace.
- For baggage, register
  `propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{})`
  once. A second setter call replaces the first propagator.
- For a failed span, call `span.RecordError(err)`. Also call
  `span.SetStatus(codes.Error, …)` to set the status.
- Use `sdktrace.ParentBased(sdktrace.TraceIDRatioBased(r))` to respect the
  caller's sampling decision. A bare ratio sampler can split traces.
- At exit, call `tp.Shutdown(ctx)` to flush the last batch.

**Request bodies**

Keep bodies out of traces by default. `otelhttp` records none. Elastic's
`ELASTIC_APM_CAPTURE_BODY` defaults to `off`. While capture is off, pass no
body to the agent. If an operator needs capture, enforce the
[body cap](../../go-http/SKILL.md#middleware) first. Allow only small bodies
of approved content types on routes without secrets. Each capture costs
memory and trace storage.

**Dashboards and profiles**

- Connect every metric to dashboards and alerts. Report any missing connections.
- Mount `net/http/pprof` on a separate internal listener. Never expose it on
  the public mux ([go-security](../../go-security/SKILL.md#http-surface)).
  See [go-troubleshooting](../../go-troubleshooting/SKILL.md) to read profiles.

## Verify a service optimization

Use the service's existing SLO and dashboard. For a p99 complaint, compare
the same route's p99 across versions at similar request rates, payload mix
and cache state. Prefer concurrent canary and control traffic when available.
Aggregate histogram buckets across replicas before calculating the percentile.
Check sample volume, completed throughput, timeouts and error rate alongside
latency. Fast failures or dropped requests can make the tail look better.

Record versions, windows and the query with the result. Keep a monitor on
the original metric against the agreed budget. If traffic or telemetry is
insufficient, report the gap and the comparison still needed. Load tests
describe only the tested environment and offered load.
