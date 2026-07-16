package main

import (
	"context"
	"errors"
	"testing"

	"nocode_go/internal/desktoppet"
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

func TestStartDesktopPetAutomaticallySkipsDisabledSetting(t *testing.T) {
	called := false
	err := startDesktopPetAutomatically(context.Background(), domain.CompanySettings{}, "http://127.0.0.1:8765", func(context.Context, desktoppet.LaunchOptions) error {
		called = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("自动启动关闭时不应拉起桌宠")
	}
}

func TestStartDesktopPetAutomaticallyLaunchesEnabledSetting(t *testing.T) {
	var got desktoppet.LaunchOptions
	err := startDesktopPetAutomatically(context.Background(), domain.CompanySettings{DesktopPetAutoStart: true}, "http://127.0.0.1:8765", func(_ context.Context, options desktoppet.LaunchOptions) error {
		got = options
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.ServerURL != "http://127.0.0.1:8765" {
		t.Fatalf("ServerURL = %q", got.ServerURL)
	}
}

func TestStartDesktopPetAutomaticallyReturnsLaunchError(t *testing.T) {
	want := errors.New("桌宠启动失败")
	err := startDesktopPetAutomatically(context.Background(), domain.CompanySettings{DesktopPetAutoStart: true}, "http://127.0.0.1:8765", func(context.Context, desktoppet.LaunchOptions) error {
		return want
	})
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want %v", err, want)
	}
}

func TestDesktopPetServerURLUsesLoopbackForWildcardListener(t *testing.T) {
	if got := desktopPetServerURL("0.0.0.0", "8765"); got != "http://127.0.0.1:8765" {
		t.Fatalf("desktopPetServerURL() = %q", got)
	}
	if got := desktopPetServerURL("::", "8765"); got != "http://127.0.0.1:8765" {
		t.Fatalf("desktopPetServerURL() = %q", got)
	}
}
