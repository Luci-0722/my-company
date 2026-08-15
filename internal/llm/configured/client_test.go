package configured

import (
	"context"
	"io"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/llm"
	"nocode_go/internal/store"
)

type recordingCodexClient struct {
	request llm.Request
}

func (c *recordingCodexClient) Stream(_ context.Context, request llm.Request) (llm.Stream, error) {
	c.request = request
	return &singleDoneStream{}, nil
}

type singleDoneStream struct{ done bool }

func (s *singleDoneStream) Recv() (llm.Chunk, error) {
	if s.done {
		return llm.Chunk{}, io.EOF
	}
	s.done = true
	return llm.Chunk{Type: llm.ChunkDone}, nil
}

func (*singleDoneStream) Close() error { return nil }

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

func TestClientUsesOpenAICodexWithoutAPIKey(t *testing.T) {
	memory := store.NewMemoryStore()
	settings := domain.DefaultSettings()
	settings.Model = domain.ModelSettings{
		ProviderName: "openai-codex",
		DefaultModel: "openai-codex/gpt-5.4",
		Model:        "gpt-5.4",
		Providers: []domain.ProviderSettings{{
			Name: "openai-codex", AuthType: "chatgpt_oauth", BaseURL: "https://chatgpt.com/backend-api",
			Models: []string{"gpt-5.4"}, Enabled: true,
		}},
	}
	if err := memory.SaveSettings(t.Context(), settings); err != nil {
		t.Fatal(err)
	}
	recorder := &recordingCodexClient{}
	client := Client{Store: memory, OpenAICodex: recorder}
	stream, err := client.Stream(t.Context(), llm.Request{
		Model:    "openai-codex/gpt-5.4",
		Messages: []domain.Message{{CreatedAt: time.Now()}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	if recorder.request.Model != "gpt-5.4" {
		t.Fatalf("model = %q", recorder.request.Model)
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
