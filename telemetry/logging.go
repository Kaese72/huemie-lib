package telemetry

import (
	"context"

	"go.opentelemetry.io/otel/trace"
)

// LogFields returns trace_id and span_id for the span in ctx, for adding to
// a log line so Grafana can jump from the log to its trace. Empty when ctx
// carries no trace.
func LogFields(ctx context.Context) map[string]interface{} {
	fields := map[string]interface{}{}
	if ctx == nil {
		return fields
	}
	sc := trace.SpanContextFromContext(ctx)
	if !sc.IsValid() {
		return fields
	}
	fields["trace_id"] = sc.TraceID().String()
	fields["span_id"] = sc.SpanID().String()
	return fields
}
