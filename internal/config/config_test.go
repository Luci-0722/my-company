package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadReadsMobileAccessToken(t *testing.T) {
	t.Setenv("NOCODE_MOBILE_ACCESS_TOKEN", "mobile-secret")
	cfg := Load()
	if got := cfg.MobileAccessToken; got != "mobile-secret" {
		t.Fatalf("MobileAccessToken = %q", got)
	}
	if got := cfg.MobileAddr(); got != "127.0.0.1:8766" {
		t.Fatalf("MobileAddr() = %q, want loopback default", got)
	}
}

func TestLoadAllowsMobileAddressOverride(t *testing.T) {
	t.Setenv("NOCODE_MOBILE_HOST", "0.0.0.0")
	t.Setenv("NOCODE_MOBILE_PORT", "18766")
	t.Setenv("NOCODE_MOBILE_PUBLIC_URL", "https://secretary.example.test")

	cfg := Load()
	if got := cfg.MobileAddr(); got != "0.0.0.0:18766" {
		t.Fatalf("MobileAddr() = %q", got)
	}
	if got := cfg.MobilePublicURL; got != "https://secretary.example.test" {
		t.Fatalf("MobilePublicURL = %q", got)
	}
}

func TestLoadDefaultsStatePathToHomeNocode(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("NOCODE_STATE_PATH", "")
	t.Setenv("NOCODE_CONFIG_PATH", "")

	cfg := Load()
	wantState := filepath.Join(os.Getenv("HOME"), ".nocode", "workspaces")
	if cfg.StatePath != wantState {
		t.Fatalf("StatePath = %q, want %q", cfg.StatePath, wantState)
	}
	wantConfig := filepath.Join(os.Getenv("HOME"), ".nocode", "config.yaml")
	if cfg.ConfigPath != wantConfig {
		t.Fatalf("ConfigPath = %q, want %q", cfg.ConfigPath, wantConfig)
	}
	wantCloudNodePath := filepath.Join(os.Getenv("HOME"), ".nocode", "cloud-node.json")
	if cfg.CloudNodePath != wantCloudNodePath {
		t.Fatalf("CloudNodePath = %q, want %q", cfg.CloudNodePath, wantCloudNodePath)
	}
	if cfg.DefaultModel != "" {
		t.Fatalf("DefaultModel = %q, want empty", cfg.DefaultModel)
	}
	if cfg.LogLevel != "info" {
		t.Fatalf("LogLevel = %q, want info", cfg.LogLevel)
	}
	if cfg.LogFormat != "text" {
		t.Fatalf("LogFormat = %q, want text", cfg.LogFormat)
	}
}

func TestLoadAllowsCloudNodeOverride(t *testing.T) {
	t.Setenv("NOCODE_CLOUD_SERVER_URL", "https://cloud.example.test")
	t.Setenv("NOCODE_CLOUD_NODE_PATH", "/tmp/cloud-node.json")

	cfg := Load()
	if cfg.CloudServerURL != "https://cloud.example.test" {
		t.Fatalf("CloudServerURL = %q", cfg.CloudServerURL)
	}
	if cfg.CloudNodePath != "/tmp/cloud-node.json" {
		t.Fatalf("CloudNodePath = %q", cfg.CloudNodePath)
	}
}

func TestLoadAllowsStatePathOverride(t *testing.T) {
	t.Setenv("NOCODE_STATE_PATH", "/tmp/custom-state")

	cfg := Load()
	if cfg.StatePath != "/tmp/custom-state" {
		t.Fatalf("StatePath = %q, want override", cfg.StatePath)
	}
}

func TestLoadAllowsConfigPathOverride(t *testing.T) {
	t.Setenv("NOCODE_CONFIG_PATH", "/tmp/custom-config.yaml")

	cfg := Load()
	if cfg.ConfigPath != "/tmp/custom-config.yaml" {
		t.Fatalf("ConfigPath = %q, want override", cfg.ConfigPath)
	}
}

func TestLoadAllowsLogConfigOverride(t *testing.T) {
	t.Setenv("NOCODE_LOG_LEVEL", "debug")
	t.Setenv("NOCODE_LOG_FORMAT", "json")

	cfg := Load()
	if cfg.LogLevel != "debug" {
		t.Fatalf("LogLevel = %q, want debug", cfg.LogLevel)
	}
	if cfg.LogFormat != "json" {
		t.Fatalf("LogFormat = %q, want json", cfg.LogFormat)
	}
}
