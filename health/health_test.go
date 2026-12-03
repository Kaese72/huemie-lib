package health

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func get(t *testing.T, h http.Handler, path string) int {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec.Code
}

func TestReadyzFailsWhenAnyCheckFails(t *testing.T) {
	ok := func(context.Context) error { return nil }
	down := func(context.Context) error { return errors.New("down") }

	if code := get(t, Handler(map[string]Check{"a": ok, "b": ok}), "/readyz"); code != http.StatusOK {
		t.Fatalf("all checks pass: got %d, want 200", code)
	}
	if code := get(t, Handler(map[string]Check{"a": ok, "b": down}), "/readyz"); code != http.StatusServiceUnavailable {
		t.Fatalf("one check fails: got %d, want 503", code)
	}
}

func TestLivezIgnoresChecks(t *testing.T) {
	down := func(context.Context) error { return errors.New("down") }
	if code := get(t, Handler(map[string]Check{"a": down}), "/livez"); code != http.StatusOK {
		t.Fatalf("got %d, want 200", code)
	}
}
