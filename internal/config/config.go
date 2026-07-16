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
	Host              string
	Port              string
	DefaultModel      string
	StatePath         string
	ConfigPath        string
	LogLevel          string
	LogFormat         string
	MobileAccessToken string
	MobileHost        string
	MobilePort        string
	MobilePublicURL   string
	CloudServerURL    string
	CloudNodePath     string
	MaxIterations     int
	MaxToolCalls      int
	RunTimeout        time.Duration
}

// Load 从环境变量读取配置。
func Load() Config {
	return Config{
		Host:              envString("NOCODE_HOST", "127.0.0.1"),
		Port:              envString("NOCODE_PORT", "8765"),
		DefaultModel:      envString("NOCODE_MODEL", ""),
		StatePath:         envString("NOCODE_STATE_PATH", defaultStatePath()),
		ConfigPath:        envString("NOCODE_CONFIG_PATH", defaultConfigPath()),
		LogLevel:          envString("NOCODE_LOG_LEVEL", "info"),
		LogFormat:         envString("NOCODE_LOG_FORMAT", "text"),
		MobileAccessToken: envString("NOCODE_MOBILE_ACCESS_TOKEN", ""),
		MobileHost:        envString("NOCODE_MOBILE_HOST", "127.0.0.1"),
		MobilePort:        envString("NOCODE_MOBILE_PORT", "8766"),
		MobilePublicURL:   envString("NOCODE_MOBILE_PUBLIC_URL", ""),
		CloudServerURL:    envString("NOCODE_CLOUD_SERVER_URL", ""),
		CloudNodePath:     envString("NOCODE_CLOUD_NODE_PATH", defaultCloudNodePath()),
		MaxIterations:     envInt("NOCODE_MAX_ITERATIONS", 0),
		MaxToolCalls:      envInt("NOCODE_MAX_TOOL_CALLS", 0),
		RunTimeout:        envDuration("NOCODE_RUN_TIMEOUT", 0),
	}
}

// Addr 返回 HTTP 监听地址。
func (c Config) Addr() string {
	return c.Host + ":" + c.Port
}

// MobileAddr 返回只供远程秘书入口使用的回环监听地址。
func (c Config) MobileAddr() string {
	return c.MobileHost + ":" + c.MobilePort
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
		return filepath.Join(".nocode", "workspaces")
	}
	return filepath.Join(home, ".nocode", "workspaces")
}

func defaultConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return filepath.Join(".nocode", "config.yaml")
	}
	return filepath.Join(home, ".nocode", "config.yaml")
}

func defaultCloudNodePath() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return filepath.Join(".nocode", "cloud-node.json")
	}
	return filepath.Join(home, ".nocode", "cloud-node.json")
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
