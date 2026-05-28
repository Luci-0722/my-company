package config

import (
	"os"
	"path/filepath"
	"testing"
)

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
	if cfg.DefaultModel != "" {
		t.Fatalf("DefaultModel = %q, want empty", cfg.DefaultModel)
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
