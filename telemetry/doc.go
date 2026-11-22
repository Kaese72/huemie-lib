// Package telemetry is the OpenTelemetry setup shared by every Humi Go
// service.
//
// It is configured only through the standard OTEL_* environment variables
// (https://opentelemetry.io/docs/specs/otel/configuration/sdk-environment-variables/),
// so services need no config of their own and a deployment opts in by
// setting env vars. With none of them set, Setup installs nothing but the W3C
// propagators: no spans are recorded, nothing is exported, and a service
// running without tracing still passes an incoming traceparent on to the
// services it calls.
//
// Tracing is enabled when OTEL_EXPORTER_OTLP_ENDPOINT or
// OTEL_EXPORTER_OTLP_TRACES_ENDPOINT is set, unless OTEL_SDK_DISABLED=true or
// OTEL_TRACES_EXPORTER=none. Export is OTLP over HTTP (http/protobuf) only.
// Other honoured variables include OTEL_SERVICE_NAME (overrides the name
// passed to Setup), OTEL_RESOURCE_ATTRIBUTES, OTEL_EXPORTER_OTLP_HEADERS and
// OTEL_TRACES_SAMPLER / OTEL_TRACES_SAMPLER_ARG.
//
// A service typically does:
//
//	shutdown := telemetry.Setup(ctx, "device-store")
//	defer shutdown(context.Background())
//	db, err := telemetry.OpenDB("mysql", dsn)
//	...
//	http.ListenAndServe(addr, telemetry.Router(router))
//
// and adds LogFields(ctx) to its log lines so they carry trace_id/span_id.
package telemetry
