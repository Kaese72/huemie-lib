package logging_test

import (
	"encoding/json"
	"io"
	"os"
	"runtime"
	"strings"
	"testing"

	. "github.com/Kaese72/huemie-lib/logging"
)

// captureStdout runs f and returns what it printed.
func captureStdout(t *testing.T, f func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = orig }()
	f()
	w.Close()
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func decodeLine(t *testing.T, out string) map[string]interface{} {
	t.Helper()
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &m); err != nil {
		t.Fatalf("not one JSON line: %q: %v", out, err)
	}
	return m
}

func TestJSONLoggerLevelAndCaller(t *testing.T) {
	cases := []struct {
		name  string
		log   func()
		level string
	}{
		{"info", func() { Info("hello") }, "info"},
		{"warn", func() { Warn("hello") }, "warn"},
		{"error", func() { Error("hello") }, "error"},
		{"fatal", func() { Fatal("hello") }, "fatal"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := captureStdout(t, c.log)
			m := decodeLine(t, out)
			if m["level"] != c.level {
				t.Errorf("level = %v, want %v", m["level"], c.level)
			}
			if _, ok := m["label"]; ok {
				t.Errorf("unexpected label field: %v", m)
			}
			if m["message"] != "hello" {
				t.Errorf("message = %v", m["message"])
			}
			if file, _ := m["FILE"].(string); !strings.HasSuffix(file, "logging_test.go") {
				t.Errorf("FILE = %v, want logging_test.go", m["FILE"])
			}
		})
	}
}

func TestCallerExactLineThroughMultiLogger(t *testing.T) {
	SetLogger(MultiLogger{Loggers: []Logger{JSONLogger{}}})
	defer SetLogger(JSONLogger{})

	var wantLine int
	out := captureStdout(t, func() {
		_, _, wantLine, _ = runtime.Caller(0)
		Info("via multi") // must stay on the line right after runtime.Caller
		wantLine++
	})
	m := decodeLine(t, out)
	if file, _ := m["FILE"].(string); !strings.HasSuffix(file, "logging_test.go") {
		t.Errorf("FILE = %v, want logging_test.go", m["FILE"])
	}
	if got := int(m["LINE"].(float64)); got != wantLine {
		t.Errorf("LINE = %d, want %d", got, wantLine)
	}
}

func TestInLoggingPackage(t *testing.T) {
	cases := map[string]bool{
		"github.com/Kaese72/huemie-lib/logging.Info":                              true,
		"github.com/Kaese72/huemie-lib/logging.JSONLogger.Log":                    true,
		"github.com/Kaese72/huemie-lib/logging.MultiLogger.Log":                   true,
		"github.com/Kaese72/cloud-connect/client/internal/logging.Error":          true,
		"github.com/Kaese72/device-store/internal/logging.(*Wrapper).Error.func1": true,
		"github.com/Kaese72/cloud-connect/client/internal/tunnel.Run":             false,
		"github.com/Kaese72/huemie-lib/logging_test.TestSomething":                false,
		"github.com/Kaese72/ittt-orchestrator/internal/scheduler.(*S).loop.func2": false,
		"main.main": false,
	}
	for fn, want := range cases {
		if got := InLoggingPackage(fn); got != want {
			t.Errorf("InLoggingPackage(%q) = %v, want %v", fn, got, want)
		}
	}
}
