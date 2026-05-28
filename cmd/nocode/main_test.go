package main

import (
	"testing"

	"nocode_go/internal/domain"
)

func TestDefaultModelUsesSavedSettings(t *testing.T) {
	settings := domain.DefaultSettings().Model
	settings.DefaultModel = "deepseek/deepseek-chat"
	if got := defaultModel(settings, ""); got != "deepseek/deepseek-chat" {
		t.Fatalf("defaultModel() = %q", got)
	}
}

func TestDefaultModelAllowsEmptyFallback(t *testing.T) {
	if got := defaultModel(domain.DefaultSettings().Model, ""); got != "" {
		t.Fatalf("defaultModel() = %q, want empty", got)
	}
}
