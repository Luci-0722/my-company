package config

import (
	"os"
	"path/filepath"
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
	ConfigPath    string
	MaxIterations int
	MaxToolCalls  int
	RunTimeout    time.Duration
}

// Load 从环境变量读取配置。
func Load() Config {
	return Config{
		Host:          envString("OPC_HOST", "127.0.0.1"),
		Port:          envString("OPC_PORT", "8765"),
		DefaultModel:  envString("OPC_MODEL", ""),
		StatePath:     envString("OPC_STATE_PATH", defaultStatePath()),
		ConfigPath:    envString("OPC_CONFIG_PATH", defaultConfigPath()),
		MaxIterations: envInt("OPC_MAX_ITERATIONS", 0),
		MaxToolCalls:  envInt("OPC_MAX_TOOL_CALLS", 0),
		RunTimeout:    envDuration("OPC_RUN_TIMEOUT", 0),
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

func defaultStatePath() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return filepath.Join(".opc", "workspaces")
	}
	return filepath.Join(home, ".opc", "workspaces")
}

func defaultConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return filepath.Join(".opc", "config.yaml")
	}
	return filepath.Join(home, ".opc", "config.yaml")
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
