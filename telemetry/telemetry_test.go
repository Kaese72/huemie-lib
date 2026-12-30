package telemetry

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gorilla/mux"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestStripPatterns(t *testing.T) {
	cases := map[string]string{
		"/service/device-store/v0/devices":                                "/service/device-store/v0/devices",
		"/service/device-store/v0/devices/{storeDeviceIdentifier:[0-9]+}": "/service/device-store/v0/devices/{storeDeviceIdentifier}",
		"/a/{id:[0-9]{2,3}}/b/{name}":                             "/a/{id}/b/{name}",
		"/x/{a:[0-9]+}/capabilities/{capabilityId}":               "/x/{a}/capabilities/{capabilityId}",
	}
	for in, want := range cases {
		if got := stripPatterns(in); got != want {
			t.Errorf("stripPatterns(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestConfiguredByEnv(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"nothing set", map[string]string{}, false},
		{"endpoint", map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://x:4318"}, true},
		{"traces endpoint", map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": "http://x:4318/v1/traces"}, true},
		{"sdk disabled", map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://x:4318", "OTEL_SDK_DISABLED": "true"}, false},
		{"exporter none", map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://x:4318", "OTEL_TRACES_EXPORTER": "none"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, k := range []string{"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "OTEL_SDK_DISABLED", "OTEL_TRACES_EXPORTER"} {
				t.Setenv(k, tc.env[k])
			}
			if got := configuredByEnv(); got != tc.want {
				t.Errorf("configuredByEnv() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRouterNamesSpanAfterRoute(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))
	t.Cleanup(func() { otel.SetTracerProvider(previous) })

	var logged map[string]interface{}
	router := mux.NewRouter()
	router.HandleFunc("/devices/{id:[0-9]+}", func(w http.ResponseWriter, r *http.Request) {
		logged = LogFields(r.Context())
	})

	Router(router).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/devices/42", nil))

	spans := recorder.Ended()
	if len(spans) != 1 {
		t.Fatalf("got %d spans, want 1", len(spans))
	}
	if got := spans[0].Name(); got != "GET /devices/{id}" {
		t.Errorf("span name = %q", got)
	}
	if logged["trace_id"] != spans[0].SpanContext().TraceID().String() {
		t.Errorf("LogFields trace_id = %v, want %s", logged["trace_id"], spans[0].SpanContext().TraceID())
	}
}

func TestLogFieldsWithoutTrace(t *testing.T) {
	if got := LogFields(context.Background()); len(got) != 0 {
		t.Errorf("LogFields(no trace) = %v, want empty", got)
	}
}
