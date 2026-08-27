package configured

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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
			{Name: "zhipu", BaseURL: "https://open.bigmodel.cn/api/coding/paas/v4", APIKey: "zhipu-key", ModelTypes: map[string]domain.ModelType{"glm-4-flash": domain.ModelTypeMultimodal}},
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
	if resolved.ModelType != domain.ModelTypeMultimodal {
		t.Fatalf("model type = %q", resolved.ModelType)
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
		Model:           "openai-codex/gpt-5.4",
		ReasoningEffort: "high",
		Messages:        []domain.Message{{CreatedAt: time.Now()}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	if recorder.request.Model != "gpt-5.4" || recorder.request.ReasoningEffort != "high" {
		t.Fatalf("request = %#v", recorder.request)
	}
}

func TestClientDropsUnsupportedReasoningEffort(t *testing.T) {
	var body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		body = string(data)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()

	memory := store.NewMemoryStore()
	settings := domain.DefaultSettings()
	settings.Model = domain.ModelSettings{
		ProviderName: "deepseek", DefaultModel: "deepseek/deepseek-chat",
		Providers: []domain.ProviderSettings{{
			Name: "deepseek", BaseURL: server.URL, APIKey: "key", Models: []string{"deepseek-chat"}, Enabled: true,
		}},
	}
	if err := memory.SaveSettings(t.Context(), settings); err != nil {
		t.Fatal(err)
	}
	client := &Client{Store: memory}
	stream, err := client.Stream(t.Context(), llm.Request{
		Model: "deepseek/deepseek-chat", ReasoningEffort: "high",
		Messages: []domain.Message{{Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "你好"}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = stream.Close()
	if strings.Contains(body, "reasoning_effort") {
		t.Fatalf("unsupported request should omit reasoning_effort: %s", body)
	}
}

func TestClientDefaultsModelTypeToText(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), `"image_url"`) || !strings.Contains(string(data), "模型类型设置为文本") {
			t.Fatalf("文本模型请求不符合预期：%s", string(data))
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()

	memory := store.NewMemoryStore()
	settings := domain.DefaultSettings()
	settings.Model = domain.ModelSettings{
		ProviderName: "custom",
		DefaultModel: "custom/text-model",
		Providers: []domain.ProviderSettings{{
			Name: "custom", BaseURL: server.URL, APIKey: "key", Models: []string{"text-model"}, Enabled: true,
		}},
	}
	if err := memory.SaveSettings(t.Context(), settings); err != nil {
		t.Fatal(err)
	}
	client := &Client{Store: memory}
	request := llm.Request{
		Model: "custom/text-model",
		Messages: []domain.Message{{Role: domain.RoleUser, Content: []domain.ContentBlock{
			{Type: domain.ContentText, Text: "看图"},
			{Type: domain.ContentImageURL, ImageURL: "data:image/png;base64,aaa"},
		}}},
	}
	stream, err := client.Stream(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	_ = stream.Close()
	if requests != 1 {
		t.Fatalf("requests = %d", requests)
	}
}

func TestClientSendsImagesForMultimodalModel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), `"image_url"`) || strings.Contains(string(data), "模型类型设置为文本") {
			t.Fatalf("多模态模型请求不符合预期：%s", string(data))
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()

	memory := store.NewMemoryStore()
	settings := domain.DefaultSettings()
	settings.Model = domain.ModelSettings{
		ProviderName: "custom",
		DefaultModel: "custom/vision-model",
		Providers: []domain.ProviderSettings{{
			Name: "custom", BaseURL: server.URL, APIKey: "key", Models: []string{"vision-model"},
			ModelTypes: map[string]domain.ModelType{"vision-model": domain.ModelTypeMultimodal}, Enabled: true,
		}},
	}
	if err := memory.SaveSettings(t.Context(), settings); err != nil {
		t.Fatal(err)
	}
	stream, err := (&Client{Store: memory}).Stream(t.Context(), llm.Request{
		Model: "custom/vision-model",
		Messages: []domain.Message{{Role: domain.RoleUser, Content: []domain.ContentBlock{
			{Type: domain.ContentText, Text: "看图"},
			{Type: domain.ContentImageURL, ImageURL: "data:image/png;base64,aaa"},
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = stream.Close()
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
