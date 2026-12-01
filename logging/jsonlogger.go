package logging

import (
	"encoding/json"
	"fmt"
)

type JSONLogger struct {
}

func (log JSONLogger) Log(msg string, priority int, datas ...map[string]interface{}) {
	// "level" with these values is what Loki's level detection
	// (detected_level) recognises in a JSON log line.
	level, ok := map[int]string{
		7: "debug",
		6: "info",
		4: "warn",
		3: "error",
		1: "fatal",
	}[priority]
	if !ok {
		level = "error"
	}
	providedDatas := mergeMaps(datas...)
	totalDatas := mergeMaps(providedDatas, collectData(), map[string]interface{}{
		"level":    level,
		"priority": priority,
		"message":  msg,
	})
	encoded, err := json.Marshal(totalDatas)
	if err != nil {
		Error("Could not Marshal log", map[string]interface{}{"originalmessage": msg, "marshalerror": err.Error()})
		return
	}
	fmt.Printf("%s\n", string(encoded))
}
