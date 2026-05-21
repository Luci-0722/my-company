package main

import (
	"testing"

	"nocode_go/internal/domain"
)

func TestDefaultModelUsesSavedSettings(t *testing.T) {
	settings := domain.DefaultSettings().Model
	settings.DefaultModel = "deepseek/deepseek-chat"
	if got := defaultModel(settings, "openai/gpt-5.4"); got != "deepseek/deepseek-chat" {
		t.Fatalf("defaultModel() = %q", got)
	}
}
