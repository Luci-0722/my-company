package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadModelSettingsFileParsesPythonConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	data := []byte(`
providers:
  deepseek:
    base_url: https://api.deepseek.com/chat/completions
    api_key: ds-key
  zhipu:
    base_url: "https://open.bigmodel.cn/api/coding/paas/v4"
    api_key: "zp-key"
default_model: zhipu/glm-4-flash
temperature: 0.2
max_tokens: 30000
`)
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}

	settings, ok, err := LoadModelSettingsFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected config to be loaded")
	}
	if settings.ProviderName != "zhipu" {
		t.Fatalf("provider = %q", settings.ProviderName)
	}
	if settings.Model != "glm-4-flash" {
		t.Fatalf("model = %q", settings.Model)
	}
	if settings.DefaultModel != "zhipu/glm-4-flash" {
		t.Fatalf("default model = %q", settings.DefaultModel)
	}
	if settings.BaseURL != "https://open.bigmodel.cn/api/coding/paas/v4" {
		t.Fatalf("base url = %q", settings.BaseURL)
	}
	if settings.APIKey != "zp-key" {
		t.Fatalf("api key = %q", settings.APIKey)
	}
	if settings.Temperature != 0.2 {
		t.Fatalf("temperature = %v", settings.Temperature)
	}
	if settings.MaxOutputTokens != 30000 {
		t.Fatalf("max tokens = %d", settings.MaxOutputTokens)
	}
	if len(settings.Providers) != 2 {
		t.Fatalf("providers = %d", len(settings.Providers))
	}
	if settings.Providers[0].BaseURL != "https://api.deepseek.com/v1" {
		t.Fatalf("deepseek base url = %q", settings.Providers[0].BaseURL)
	}
	if !settings.Providers[1].Enabled || !settings.Providers[1].APIKeyConfigured {
		t.Fatalf("zhipu flags = enabled:%v key:%v", settings.Providers[1].Enabled, settings.Providers[1].APIKeyConfigured)
	}
}

func TestLoadModelSettingsFileMissingPath(t *testing.T) {
	settings, ok, err := LoadModelSettingsFile(filepath.Join(t.TempDir(), "missing.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatalf("expected missing config to be ignored, got %#v", settings)
	}
}
