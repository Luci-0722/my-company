package configured

import (
	"testing"

	"nocode_go/internal/domain"
)

func TestResolveUsesProviderSpecificConfiguration(t *testing.T) {
	settings := domain.ModelSettings{
		ProviderName: "deepseek",
		DefaultModel: "deepseek/deepseek-chat",
		Providers: []domain.ProviderSettings{
			{Name: "deepseek", BaseURL: "https://api.deepseek.com/v1", APIKey: "deepseek-key", Enabled: true},
			{Name: "zhipu", BaseURL: "https://open.bigmodel.cn/api/coding/paas/v4", APIKey: "zhipu-key"},
		},
	}

	resolved, err := Resolve(settings, "zhipu/glm-4-flash")
	if err != nil {
		t.Fatal(err)
	}
	if resolved.ProviderName != "zhipu" {
		t.Fatalf("provider = %q", resolved.ProviderName)
	}
	if resolved.Model != "glm-4-flash" {
		t.Fatalf("model = %q", resolved.Model)
	}
	if resolved.BaseURL != "https://open.bigmodel.cn/api/coding/paas/v4" {
		t.Fatalf("baseURL = %q", resolved.BaseURL)
	}
	if resolved.APIKey != "zhipu-key" {
		t.Fatalf("api key was not read from provider")
	}
}

func TestResolveRejectsBareModelName(t *testing.T) {
	_, err := Resolve(domain.ModelSettings{DefaultModel: "gpt-5.4"}, "")
	if err == nil {
		t.Fatal("expected provider/model validation error")
	}
}

func TestResolveAPIKeyPrefersStoredProviderKey(t *testing.T) {
	t.Setenv("DEEPSEEK_API_KEY", "env-deepseek")
	t.Setenv("NOCODE_API_KEY", "env-generic")
	key := resolveAPIKey(ResolvedModel{
		ProviderName: "deepseek",
		BaseURL:      "https://api.deepseek.com/v1",
		APIKey:       "stored",
	})
	if key != "stored" {
		t.Fatalf("api key = %q", key)
	}
}

func TestResolveAPIKeyFallsBackToProviderEnvironment(t *testing.T) {
	t.Setenv("DEEPSEEK_API_KEY", "env-deepseek")
	t.Setenv("NOCODE_API_KEY", "env-generic")
	key := resolveAPIKey(ResolvedModel{
		ProviderName: "deepseek",
		BaseURL:      "https://api.deepseek.com/v1",
	})
	if key != "env-deepseek" {
		t.Fatalf("api key = %q", key)
	}
}
