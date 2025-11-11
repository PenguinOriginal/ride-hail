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

	hostname, _ := os.Hostname()

	entry := map[string]interface{}{
		"timestamp": time.Now().Format(time.RFC3339),
		"level":     level,
		"service":   l.service,
		"action":    l.action,
		"message":   message,
		"hostname":  hostname,
	}

	for _, field := range fields {
		entry[field.Key] = field.Value
	}

	// ВОТ ОШИБКА! У вас было перепутано:
	// if jsonBytes, err := json.Marshal(entry); err != nil {
	//     fmt.Println(string(jsonBytes))  <- это выполнялось при ОШИБКЕ
	// } else {
	//     fmt.Fprintf(os.Stderr, ...)     <- это при успехе
	// }

	jsonBytes, err := json.Marshal(entry)
	if err != nil {
		// При ошибке маршалинга - выводим ошибку
		fmt.Fprintf(os.Stderr, `{"error": "Failed to marshal log entry", "detail": "%v", "original_message": "%s"}`+"\n", err, message)
		return
	}

	// При успехе - выводим JSON
	fmt.Println(string(jsonBytes))
}

func (l *Logger) Info(message string, fields ...Field) {
	l.logJSON("INFO", message, fields...)
}

func (l *Logger) Debug(message string, fields ...Field) {
	l.logJSON("DEBUG", message, fields...)
}

func (l *Logger) Error(message string, err error, fields ...Field) {
	var allFields []Field
	if err != nil {
		allFields = append([]Field{F("error", map[string]string{
			"msg": err.Error(),
		})}, fields...)
	} else {
		allFields = append([]Field{F("error", map[string]string{
			"msg": "unknown error",
		})}, fields...)
	}
	l.logJSON("ERROR", message, allFields...) // Было "Error", должно быть "ERROR"
}

func (l *Logger) WithAction(action string) *Logger {
	return NewLogger(l.service, action, strings.ToLower(mapNumberToLevel(l.minLevel)))
}

func mapNumberToLevel(level int) string {
	switch level {
	case 0:
		return "DEBUG"
	case 1:
		return "INFO"
	case 2:
		return "ERROR"
	default:
		return "INFO"
	}
}
