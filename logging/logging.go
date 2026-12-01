package logging

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/Kaese72/huemie-lib/liberrors"
	"github.com/pkg/errors"
)

type Logger interface {
	Log(string, int, ...map[string]interface{})
}

var logger Logger = JSONLogger{}

func SetLogger(newLogger Logger) {
	logger = newLogger
}

var debugLogging bool = false

func Debug(msg string, data ...map[string]interface{}) {
	if debugLogging {
		logger.Log(msg, 7, data...)
	}
}

func Info(msg string, data ...map[string]interface{}) {
	logger.Log(msg, 6, data...)
}

func Warn(msg string, data ...map[string]interface{}) {
	logger.Log(msg, 4, data...)
}

func Error(msg string, data ...map[string]interface{}) {
	logger.Log(msg, 3, data...)
}

func Fatal(msg string, data ...map[string]interface{}) {
	logger.Log(msg, 1, data...)
}

func extractErrInfo(err error) map[string]interface{} {
	labels := map[string]interface{}{}
	earlyTracer := liberrors.EarliestTracer(err)
	if earlyTracer != nil {
		labels["trace.early"] = fmt.Sprintf("%+v", earlyTracer.StackTrace())
	}
	err = errors.Cause(err)
	if err != nil {
		labels["cause.error"] = err.Error()
	}
	return labels
}

func ErrError(err error, data ...map[string]interface{}) {
	logger.Log(err.Error(), 3, append(data, extractErrInfo(err))...)
}

func ErrWarn(err error, data ...map[string]interface{}) {
	logger.Log(err.Error(), 4, append(data, extractErrInfo(err))...)
}

func SetDebugLogging(flag bool) {
	debugLogging = flag
}

func mergeMaps(datas ...map[string]interface{}) map[string]interface{} {
	merged := make(map[string]interface{})
	for _, data := range datas {
		for key, value := range data {
			merged[key] = value
		}
	}
	return merged
}

// collectData returns the file and line of the code that logged: the first
// frame outside any package named "logging". That skips this package (and
// MultiLogger) as well as the thin internal/logging wrappers the services put
// in front of it, however many frames deep they are.
func collectData() map[string]interface{} {
	pcs := make([]uintptr, 32)
	n := runtime.Callers(2, pcs) // skip runtime.Callers and collectData
	frames := runtime.CallersFrames(pcs[:n])
	var file string
	var line int
	for {
		frame, more := frames.Next()
		file, line = frame.File, frame.Line
		if !inLoggingPackage(frame.Function) || !more {
			break
		}
	}
	return map[string]interface{}{
		"FILE": file,
		"LINE": line,
	}
}

// inLoggingPackage reports whether function (as runtime.Frame.Function
// names it, e.g. "github.com/x/y/internal/logging.(*T).Error.func1") belongs
// to a package whose last path element is "logging".
func inLoggingPackage(function string) bool {
	if i := strings.LastIndex(function, "/"); i >= 0 {
		function = function[i+1:]
	}
	pkg, _, _ := strings.Cut(function, ".")
	return pkg == "logging"
}
