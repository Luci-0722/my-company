package logging

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestParseLevel(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  slog.Level
	}{
		{name: "debug", value: "debug", want: slog.LevelDebug},
		{name: "info fallback", value: "", want: slog.LevelInfo},
		{name: "warn alias", value: "warning", want: slog.LevelWarn},
		{name: "error", value: "ERROR", want: slog.LevelError},
		{name: "invalid fallback", value: "verbose", want: slog.LevelInfo},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ParseLevel(tt.value); got != tt.want {
				t.Fatalf("ParseLevel() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNewLoggerUsesJSONFormat(t *testing.T) {
	var out bytes.Buffer
	logger := NewLogger(Config{Level: "info", Format: "json", Writer: &out})
	logger.Info("hello", "component", "test")

	text := out.String()
	if !strings.Contains(text, `"msg":"hello"`) {
		t.Fatalf("json log missing message: %s", text)
	}
	if !strings.Contains(text, `"component":"test"`) {
		t.Fatalf("json log missing field: %s", text)
	}
}

func TestSummaryTrimsMultilineText(t *testing.T) {
	got := Summary(" first line\nsecond\tline third line ", 20)
	if got != "first line second..." {
		t.Fatalf("Summary() = %q", got)
	}
}
