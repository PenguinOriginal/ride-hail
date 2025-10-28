package logger

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

type Field struct {
	Key   string
	Value interface{}
}

func F(key string, value interface{}) Field {
	return Field{Key: key, Value: value}
}

type Logger struct {
	service  string
	action   string
	minLevel int
}

func mapLevelToNumber(level string) int {
	level = strings.ToUpper(level)
	switch level {
	case "DEBUG":
		return 0
	case "INFO":
		return 1
	case "ERROR":
		return 2
	default:
		return 3
	}
}
func NewLogger(service, action, minLevel string) *Logger {
	return &Logger{
		service:  service,
		action:   action,
		minLevel: mapLevelToNumber(minLevel),
	}
}
func (l *Logger) shouldLog(logLevel string) bool {
	return mapLevelToNumber(logLevel) >= l.minLevel
}

func (l *Logger) logJSON(level, message string, fields ...Field) {
	if !l.shouldLog(level) {
		return
	}
	entry := map[string]interface{}{
		"timestamp": time.Now().Format(time.RFC3339),
		"level":     level,
		"service":   l.service,
		"action":    l.action,
		"message":   message,
		"hostname":  "localhost",
		"request":   "",
		"driver_id": "",
	}
	for _, field := range fields {
		entry[field.Key] = field.Value
	}
	if jsonBytes, err := json.Marshal(entry); err != nil {
		fmt.Println(string(jsonBytes))
	} else {
		fmt.Fprintf(os.Stderr, `{"error": "Failed to marshal log entry", "detail": "%v", "original_message": "%s"}\n`, err, message)
	}
}
func (l *Logger) Info(message string, fields ...Field) {
	l.logJSON("INFO", message, fields...)
}
func (l *Logger) Debug(message string, fields ...Field) {
	l.logJSON("DEBUG", message, fields...)
}
func (l *Logger) Error(message string, err error, fields ...Field) {
	allFiedls := append([]Field{F("error_details", err.Error())}, fields...)
	l.logJSON("Error", message, allFiedls...)
}

func (l *Logger) WitchAction(action string) *Logger {
	return NewLogger(l.action, action, strings.ToUpper(l.service))
}
