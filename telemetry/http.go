package telemetry

import (
	"net/http"
	"strings"

	"github.com/gorilla/mux"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// Router wraps a gorilla/mux router (huma's humamux included) in a server
// span per request. Wrap the router itself, at ListenAndServe, rather than
// adding a router.Use middleware: it then also covers every other
// middleware (authentication, token introspection) and requests that match
// no route.
//
// Spans are named "<METHOD> <route template>", e.g.
// "GET /service/device-store/v0/devices/{storeDeviceIdentifier}", and carry
// http.route.
func Router(router *mux.Router) http.Handler {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var match mux.RouteMatch
		if router.Match(r, &match) && match.Route != nil {
			if tmpl, err := match.Route.GetPathTemplate(); err == nil {
				route := stripPatterns(tmpl)
				span := trace.SpanFromContext(r.Context())
				span.SetName(r.Method + " " + route)
				span.SetAttributes(attribute.String("http.route", route))
			}
		}
		router.ServeHTTP(w, r)
	})
	return otelhttp.NewHandler(inner, "http.server")
}

// Transport instruments a custom RoundTripper (nil means
// http.DefaultTransport). Only needed for clients that set their own
// Transport; the rest are covered by Setup. Call it after Setup: before,
// or with tracing off, it returns base unchanged.
func Transport(base http.RoundTripper) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	if !Enabled() {
		return base
	}
	return otelhttp.NewTransport(base)
}

// stripPatterns turns "/devices/{id:[0-9]+}" into "/devices/{id}".
func stripPatterns(tmpl string) string {
	var b strings.Builder
	depth := 0
	skip := false // inside a variable's ":pattern" part
	for _, c := range tmpl {
		switch c {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				skip = false
			}
		case ':':
			if depth == 1 {
				skip = true
			}
		}
		if !skip {
			b.WriteRune(c)
		}
	}
	return b.String()
}
