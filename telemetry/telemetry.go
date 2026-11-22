package telemetry

import (
	"context"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"

	liblogger "github.com/Kaese72/huemie-lib/logging"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// ShutdownFunc flushes buffered spans and stops the exporter.
type ShutdownFunc func(context.Context) error

var enabled atomic.Bool

// Enabled reports whether Setup turned tracing on.
func Enabled() bool { return enabled.Load() }

// configuredByEnv reports whether the environment asks for trace export.
func configuredByEnv() bool {
	if strings.EqualFold(os.Getenv("OTEL_SDK_DISABLED"), "true") {
		return false
	}
	if strings.EqualFold(os.Getenv("OTEL_TRACES_EXPORTER"), "none") {
		return false
	}
	return os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") != "" || os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") != ""
}

// Setup installs the global propagators and, when the environment enables
// it (see the package doc), a TracerProvider exporting OTLP/HTTP.
// serviceName is service.name unless OTEL_SERVICE_NAME overrides it.
//
// It never fails the service: if the exporter cannot be set up, it logs the
// error and carries on without tracing. Call it once, before anything
// creates HTTP clients or opens the database, and defer the returned
// function.
//
// When tracing is enabled it also wraps http.DefaultTransport, so every
// client that doesn't bring its own Transport (http.DefaultClient,
// &http.Client{}, and library code such as token introspection) creates
// client spans and propagates the trace. Clients with a custom Transport can
// use Transport to get the same.
func Setup(ctx context.Context, serviceName string) ShutdownFunc {
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{}))
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		liblogger.Error("opentelemetry: "+err.Error(), map[string]interface{}{"telemetry": true})
	}))

	noop := func(context.Context) error { return nil }
	if !configuredByEnv() {
		return noop
	}

	exporter, err := otlptracehttp.New(ctx)
	if err != nil {
		liblogger.Error("tracing disabled, could not create OTLP exporter: "+err.Error(), map[string]interface{}{"telemetry": true})
		return noop
	}
	// Later options win, so OTEL_SERVICE_NAME / OTEL_RESOURCE_ATTRIBUTES
	// (WithFromEnv) override the name passed in.
	res, err := resource.New(ctx,
		resource.WithAttributes(attribute.String("service.name", serviceName)),
		resource.WithTelemetrySDK(),
		resource.WithFromEnv(),
	)
	if err != nil {
		// Partial resources come back with the error; keep what we have.
		liblogger.Error("opentelemetry resource: "+err.Error(), map[string]interface{}{"telemetry": true})
	}
	// The sampler is read from OTEL_TRACES_SAMPLER by the SDK itself
	// (default parentbased_always_on).
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
	)
	otel.SetTracerProvider(provider)
	http.DefaultTransport = otelhttp.NewTransport(http.DefaultTransport)
	enabled.Store(true)
	liblogger.Info("tracing enabled", map[string]interface{}{"telemetry": true, "service.name": serviceName})

	return func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		return provider.Shutdown(ctx)
	}
}
