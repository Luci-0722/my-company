package logging

import (
	"io"
	"log/slog"
	"os"
	"strings"
	"time"
)

// Config 描述应用日志的启动配置。
type Config struct {
	Level  string
	Format string
	Writer io.Writer
}

// NewLogger 根据配置创建 slog logger。
func NewLogger(config Config) *slog.Logger {
	writer := config.Writer
	if writer == nil {
		writer = os.Stderr
	}
	options := &slog.HandlerOptions{Level: ParseLevel(config.Level)}
	switch strings.ToLower(strings.TrimSpace(config.Format)) {
	case "json":
		return slog.New(slog.NewJSONHandler(writer, options))
	default:
		return slog.New(slog.NewTextHandler(writer, options))
	}
}

// Setup 初始化全局默认 logger。
func Setup(config Config) *slog.Logger {
	logger := NewLogger(config)
	slog.SetDefault(logger)
	return logger
}

// ParseLevel 把配置文本解析为 slog 级别。
func ParseLevel(value string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// Component 返回带 component 字段的 logger。
func Component(name string) *slog.Logger {
	return slog.Default().With("component", name)
}

// DurationMS 把耗时统一记录为毫秒字段。
func DurationMS(start time.Time) slog.Attr {
	return slog.Int64("duration_ms", time.Since(start).Milliseconds())
}

// ErrorAttr 统一错误字段名。
func ErrorAttr(err error) slog.Attr {
	if err == nil {
		return slog.String("error", "")
	}
	return slog.String("error", err.Error())
}

// Summary 返回适合日志记录的单行摘要，避免把大段输出写入日志。
func Summary(value string, limit int) string {
	text := strings.Join(strings.Fields(value), " ")
	if limit <= 0 || len(text) <= limit {
		return text
	}
	if limit <= 3 {
		return text[:limit]
	}
	return text[:limit-3] + "..."
}
