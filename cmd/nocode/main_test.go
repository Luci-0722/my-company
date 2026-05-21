package main

import (
	"testing"

	"nocode_go/internal/domain"
)

func TestShouldImportModelSettingsOnlyForDefaultState(t *testing.T) {
	if !shouldImportModelSettings(domain.DefaultSettings().Model) {
		t.Fatal("expected default settings to import")
	}

	custom := domain.DefaultSettings().Model
	custom.ProviderName = "deepseek"
	custom.Model = "deepseek-chat"
	custom.DefaultModel = "deepseek/deepseek-chat"
	if shouldImportModelSettings(custom) {
		t.Fatal("expected custom settings to be preserved")
	}

	withKey := domain.DefaultSettings().Model
	withKey.Providers[0].APIKey = "secret"
	if shouldImportModelSettings(withKey) {
		t.Fatal("expected settings with key to be preserved")
	}
}
