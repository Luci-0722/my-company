package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Config 是后端启动所需的运行配置。
type Config struct {
	Host          string
	Port          string
	DefaultModel  string
	StatePath     string
	OpenAIAPIKey  string
	OpenAIBaseURL string
	MaxIterations int
	MaxToolCalls  int
	RunTimeout    time.Duration
}

// Load 从环境变量读取配置。
func Load() Config {
	return Config{
		Host:          envString("NOCODE_HOST", "127.0.0.1"),
		Port:          envString("NOCODE_PORT", "8765"),
		DefaultModel:  envString("NOCODE_MODEL", "gpt-5.4"),
		StatePath:     envString("NOCODE_STATE_PATH", ".nocode/state.json"),
		OpenAIAPIKey:  os.Getenv("OPENAI_API_KEY"),
		OpenAIBaseURL: os.Getenv("OPENAI_BASE_URL"),
		MaxIterations: envInt("NOCODE_MAX_ITERATIONS", 8),
		MaxToolCalls:  envInt("NOCODE_MAX_TOOL_CALLS", 32),
		RunTimeout:    envDuration("NOCODE_RUN_TIMEOUT", 10*time.Minute),
	}
}

// Addr 返回 HTTP 监听地址。
func (c Config) Addr() string {
	return c.Host + ":" + c.Port
}

func envString(name string, fallback string) string {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	return value
}

func envInt(name string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func envDuration(name string, fallback time.Duration) time.Duration {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return fallback
	}
	return parsed
}
