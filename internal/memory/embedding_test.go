package memory_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/memory"
	"nocode_go/internal/store"
	"nocode_go/internal/tools"
)

func TestOpenAICompatibleEmbeddingClientEmbeds(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/compatible-mode/v1/embeddings" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Fatalf("authorization = %q", r.Header.Get("Authorization"))
		}
		var body struct {
			Model string   `json:"model"`
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Model != "text-embedding-v4" || strings.Join(body.Input, ",") != "query,document" {
			t.Fatalf("request body = %#v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"index":0,"embedding":[1,0]},{"index":1,"embedding":[0.5,0.5]}]}`))
	}))
	defer server.Close()
	vectors, err := (memory.OpenAICompatibleEmbeddingClient{
		APIKey:  "test-key",
		BaseURL: server.URL + "/compatible-mode/v1",
		Model:   "text-embedding-v4",
	}).Embed(context.Background(), []string{"query", "document"})
	if err != nil {
		t.Fatal(err)
	}
	if len(vectors) != 2 || vectors[0][0] != 1 || vectors[1][1] != 0.5 {
		t.Fatalf("vectors = %#v", vectors)
	}
}

func TestMemorySearchToolUsesEmbeddingScorer(t *testing.T) {
	ctx := context.Background()
	workspace := t.TempDir()
	writeMemoryTestFile(t, filepath.Join(workspace, "memory", "facts", "user-preferences.md"), "# 用户偏好\n\n橙子。\n")
	writeMemoryTestFile(t, filepath.Join(workspace, "memory", "topics", "project-rules.md"), "# 项目规则\n\n中文注释。\n")
	result, err := (memory.MemorySearchTool{Scorer: fixedMemorySearchScorer{
		scores: map[string]float64{
			"topics/project-rules.md":   10,
			"facts/user-preferences.md": 1,
		},
	}}).Execute(ctx, tools.Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:        "search-embedding",
			Name:      "search_memory",
			Arguments: map[string]any{"query": "完全不在正文里的线索", "limit": 2},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Index(result.Content, "topics/project-rules.md") > strings.Index(result.Content, "facts/user-preferences.md") {
		t.Fatalf("embedding score should rank project rules first: %s", result.Content)
	}
}

func TestMemorySearchToolKeepsGovernanceFilterWithEmbeddingScorer(t *testing.T) {
	ctx := context.Background()
	workspace := t.TempDir()
	writeMemoryTestFile(t, filepath.Join(workspace, "memory", "facts", "active.md"), "# 活跃记忆\n\n状态：active\n\n用户喜欢可追溯证据。\n")
	writeMemoryTestFile(t, filepath.Join(workspace, "memory", "facts", "dormant.md"), "# 休眠记忆\n\n状态：dormant\n\n用户喜欢过期噪声。\n")
	result, err := (memory.MemorySearchTool{Scorer: fixedMemorySearchScorer{
		scores: map[string]float64{
			"facts/dormant.md": 100,
			"facts/active.md":  1,
		},
	}}).Execute(ctx, tools.Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:        "search-embedding-governance",
			Name:      "search_memory",
			Arguments: map[string]any{"query": "用户喜欢什么", "limit": 5},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "facts/active.md") {
		t.Fatalf("active memory missing: %s", result.Content)
	}
	if strings.Contains(result.Content, "facts/dormant.md") {
		t.Fatalf("dormant memory should remain filtered despite high embedding score: %s", result.Content)
	}
}

func TestEmbeddingMemorySearchScorerBatchesDocuments(t *testing.T) {
	documents := make([]memory.MemorySearchDocument, 0, 12)
	for index := 0; index < 12; index++ {
		documents = append(documents, memory.MemorySearchDocument{
			Path:    filepath.ToSlash(filepath.Join("facts", "doc-"+string(rune('a'+index))+".md")),
			Content: "测试内容",
		})
	}
	client := &recordingEmbeddingClient{}
	scores, err := (memory.EmbeddingMemorySearchScorer{Client: client, MaxBatchSize: 10}).ScoreMemory(context.Background(), "查询", documents)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(client.batchSizes, ",") != "1,10,2" {
		t.Fatalf("batch sizes = %#v", client.batchSizes)
	}
	if len(scores) != len(documents) {
		t.Fatalf("scores = %#v", scores)
	}
}

func TestEmbeddingMemorySearchScorerCachesQueryAndDocuments(t *testing.T) {
	documents := []memory.MemorySearchDocument{
		{Path: "facts/a.md", Content: "记忆图"},
		{Path: "facts/b.md", Content: "当前头脑"},
	}
	client := &recordingEmbeddingClient{}
	cache := store.NewMemoryStore()
	scorer := memory.EmbeddingMemorySearchScorer{
		Client:         client,
		Cache:          cache,
		ConversationID: "conv-cache",
		AgentID:        "agent-cache",
		SourceType:     memory.MemoryEmbeddingSourceMarkdown,
		Model:          "cache-model",
		MaxBatchSize:   10,
	}
	if _, err := scorer.ScoreMemory(context.Background(), "记忆图查询", documents); err != nil {
		t.Fatal(err)
	}
	if strings.Join(client.batchSizes, ",") != "1,2" {
		t.Fatalf("first batch sizes = %#v", client.batchSizes)
	}
	if _, err := scorer.ScoreMemory(context.Background(), "记忆图查询", documents); err != nil {
		t.Fatal(err)
	}
	if strings.Join(client.batchSizes, ",") != "1,2" {
		t.Fatalf("second search should use cache, batch sizes = %#v", client.batchSizes)
	}
}

func TestEmbeddingMemorySearchScorerCachesNormalizedQuery(t *testing.T) {
	documents := []memory.MemorySearchDocument{{Path: "facts/a.md", Content: "Memory Agent"}}
	client := &recordingEmbeddingClient{}
	cache := store.NewMemoryStore()
	scorer := memory.EmbeddingMemorySearchScorer{
		Client:         client,
		Cache:          cache,
		ConversationID: "conv-cache",
		AgentID:        "agent-cache",
		SourceType:     memory.MemoryEmbeddingSourceMarkdown,
		Model:          "cache-model",
		MaxBatchSize:   10,
	}
	if _, err := scorer.ScoreMemory(context.Background(), "Memory   Agent", documents); err != nil {
		t.Fatal(err)
	}
	if _, err := scorer.ScoreMemory(context.Background(), "memory agent", documents); err != nil {
		t.Fatal(err)
	}
	if strings.Join(client.batchSizes, ",") != "1,1" {
		t.Fatalf("normalized query should hit cache on second search: %#v", client.batchSizes)
	}
}

func TestEmbeddingMemorySearchScorerInvalidatesChangedDocumentContent(t *testing.T) {
	client := &recordingEmbeddingClient{}
	cache := store.NewMemoryStore()
	scorer := memory.EmbeddingMemorySearchScorer{
		Client:         client,
		Cache:          cache,
		ConversationID: "conv-cache",
		AgentID:        "agent-cache",
		SourceType:     memory.MemoryEmbeddingSourceMarkdown,
		Model:          "cache-model",
		MaxBatchSize:   10,
	}
	documents := []memory.MemorySearchDocument{{Path: "facts/a.md", Content: "旧内容"}}
	if _, err := scorer.ScoreMemory(context.Background(), "查询", documents); err != nil {
		t.Fatal(err)
	}
	documents[0].Content = "新内容"
	if _, err := scorer.ScoreMemory(context.Background(), "查询", documents); err != nil {
		t.Fatal(err)
	}
	if strings.Join(client.batchSizes, ",") != "1,1,1" {
		t.Fatalf("changed document should miss cache while query stays cached: %#v", client.batchSizes)
	}
}

func TestEnvironmentMemorySearchScorerUsesEvalEmbeddingEnv(t *testing.T) {
	t.Setenv("NOCODE_MEMORY_EVAL_EMBED_API_KEY", "eval-key")
	t.Setenv("NOCODE_MEMORY_EVAL_EMBED_BASE_URL", "https://example.test/v1")
	t.Setenv("NOCODE_MEMORY_EVAL_EMBED_MODEL", "eval-embedding")
	t.Setenv("NOCODE_MEMORY_EVAL_EMBED_DIMENSIONS", "1024")
	scorer, ok := memory.EnvironmentSearchScorer().(memory.EmbeddingMemorySearchScorer)
	if !ok {
		t.Fatalf("expected embedding scorer")
	}
	client, ok := scorer.Client.(memory.OpenAICompatibleEmbeddingClient)
	if !ok {
		t.Fatalf("expected OpenAI-compatible embedding client")
	}
	if client.APIKey != "eval-key" || client.BaseURL != "https://example.test/v1" || client.Model != "eval-embedding" || scorer.Dimensions != 1024 {
		t.Fatalf("client = %#v", client)
	}
}

func TestSettingsMemorySearchScorerUsesSavedEmbeddingSettings(t *testing.T) {
	scorer, ok := memory.SettingsSearchScorerWithCache(nil, "conv-settings", "agent-settings", memory.MemoryEmbeddingSourceMarkdown, domain.EmbeddingSettings{
		ProviderName: "dashscope",
		BaseURL:      "https://dashscope.aliyuncs.com/compatible-mode/v1",
		APIKey:       "settings-key",
		Model:        "text-embedding-v4",
		Dimensions:   1024,
	}).(memory.EmbeddingMemorySearchScorer)
	if !ok {
		t.Fatalf("expected embedding scorer")
	}
	client, ok := scorer.Client.(memory.OpenAICompatibleEmbeddingClient)
	if !ok {
		t.Fatalf("expected OpenAI-compatible embedding client")
	}
	if client.APIKey != "settings-key" || client.BaseURL != "https://dashscope.aliyuncs.com/compatible-mode/v1" || client.Model != "text-embedding-v4" {
		t.Fatalf("client = %#v", client)
	}
	if scorer.ConversationID != "conv-settings" || scorer.AgentID != "agent-settings" || scorer.Dimensions != 1024 || scorer.Model != "dashscope|https://dashscope.aliyuncs.com/compatible-mode/v1|text-embedding-v4" {
		t.Fatalf("scorer = %#v", scorer)
	}
}

func TestSettingsMemorySearchScorerCacheModelIncludesProviderEndpoint(t *testing.T) {
	first, ok := memory.SettingsSearchScorerWithCache(nil, "conv", "agent", memory.MemoryEmbeddingSourceMarkdown, domain.EmbeddingSettings{
		ProviderName: "dashscope",
		BaseURL:      "https://dashscope.aliyuncs.com/compatible-mode/v1",
		APIKey:       "key",
		Model:        "text-embedding-v4",
	}).(memory.EmbeddingMemorySearchScorer)
	if !ok {
		t.Fatalf("expected first embedding scorer")
	}
	second, ok := memory.SettingsSearchScorerWithCache(nil, "conv", "agent", memory.MemoryEmbeddingSourceMarkdown, domain.EmbeddingSettings{
		ProviderName: "custom",
		BaseURL:      "https://embedding.example.test/v1",
		APIKey:       "key",
		Model:        "text-embedding-v4",
	}).(memory.EmbeddingMemorySearchScorer)
	if !ok {
		t.Fatalf("expected second embedding scorer")
	}
	if first.Model == second.Model {
		t.Fatalf("cache model should include provider and endpoint: %q", first.Model)
	}
}

func TestSettingsMemorySearchScorerKeepsEnvOverride(t *testing.T) {
	t.Setenv("NOCODE_MEMORY_EMBEDDING_API_KEY", "env-key")
	t.Setenv("NOCODE_MEMORY_EMBEDDING_BASE_URL", "https://env.test/v1")
	t.Setenv("NOCODE_MEMORY_EMBEDDING_MODEL", "env-embedding")
	scorer, ok := memory.SettingsSearchScorerWithCache(nil, "conv", "agent", memory.MemoryEmbeddingSourceMarkdown, domain.EmbeddingSettings{
		APIKey: "settings-key",
		Model:  "settings-model",
	}).(memory.EmbeddingMemorySearchScorer)
	if !ok {
		t.Fatalf("expected embedding scorer")
	}
	client := scorer.Client.(memory.OpenAICompatibleEmbeddingClient)
	if client.APIKey != "env-key" || client.BaseURL != "https://env.test/v1" || client.Model != "env-embedding" {
		t.Fatalf("client = %#v", client)
	}
}

func TestSettingsMemorySearchScorerFallsBackToLocalEmbedding(t *testing.T) {
	local := &recordingEmbeddingClient{}
	scorer, ok := memory.SettingsSearchScorerWithOptions(nil, "conv", "agent", memory.MemoryEmbeddingSourceMarkdown, domain.EmbeddingSettings{}, memory.SearchScorerOptions{
		LocalEmbedding: fixedLocalEmbeddingProvider{
			client:     local,
			model:      "local-test-model",
			dimensions: 384,
		},
	}).(memory.EmbeddingMemorySearchScorer)
	if !ok {
		t.Fatalf("expected local embedding scorer")
	}
	if scorer.Client != local {
		t.Fatalf("client = %#v", scorer.Client)
	}
	if scorer.Model != "local|local-test-model" || scorer.Dimensions != 384 {
		t.Fatalf("scorer = %#v", scorer)
	}
}

func TestSettingsMemorySearchScorerPrefersSavedSettingsOverLocalEmbedding(t *testing.T) {
	local := &recordingEmbeddingClient{}
	scorer, ok := memory.SettingsSearchScorerWithOptions(nil, "conv", "agent", memory.MemoryEmbeddingSourceMarkdown, domain.EmbeddingSettings{
		ProviderName: "dashscope",
		BaseURL:      "https://dashscope.aliyuncs.com/compatible-mode/v1",
		APIKey:       "settings-key",
		Model:        "text-embedding-v4",
	}, memory.SearchScorerOptions{
		LocalEmbedding: fixedLocalEmbeddingProvider{
			client:     local,
			model:      "local-test-model",
			dimensions: 384,
		},
	}).(memory.EmbeddingMemorySearchScorer)
	if !ok {
		t.Fatalf("expected settings embedding scorer")
	}
	if _, ok := scorer.Client.(memory.OpenAICompatibleEmbeddingClient); !ok {
		t.Fatalf("expected OpenAI-compatible client, got %#v", scorer.Client)
	}
	if scorer.Model != "dashscope|https://dashscope.aliyuncs.com/compatible-mode/v1|text-embedding-v4" {
		t.Fatalf("scorer = %#v", scorer)
	}
	if len(local.batchSizes) != 0 {
		t.Fatalf("local client should not be used before scoring: %#v", local.batchSizes)
	}
}

func TestSettingsMemorySearchScorerSkipsLocalEmbeddingWhenDisabled(t *testing.T) {
	t.Setenv("NOCODE_MEMORY_LOCAL_EMBEDDING", "off")
	if scorer := memory.SettingsSearchScorerWithCache(nil, "conv", "agent", memory.MemoryEmbeddingSourceMarkdown, domain.EmbeddingSettings{}); scorer != nil {
		t.Fatalf("scorer = %#v, want nil", scorer)
	}
}

func TestAsyncLocalEmbeddingProviderTimesOutThenReturnsReadyClient(t *testing.T) {
	local := &recordingEmbeddingClient{}
	slow := &blockingLocalEmbeddingProvider{
		started: make(chan struct{}),
		release: make(chan struct{}),
		client:  local,
		metadata: memory.LocalEmbeddingMetadata{
			Model:      "local-test-model",
			Dimensions: 384,
		},
	}
	provider := &memory.AsyncLocalEmbeddingProvider{
		Delegate: slow,
		Timeout:  10 * time.Millisecond,
	}
	if client, _, err := provider.LocalEmbeddingClient(context.Background()); err == nil || client != nil {
		t.Fatalf("client=%#v err=%v, want initialization timeout", client, err)
	}
	<-slow.started
	close(slow.release)
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		client, metadata, err := provider.LocalEmbeddingClient(context.Background())
		if err == nil && client == local && metadata.Model == "local-test-model" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("local embedding client did not become ready")
}

func TestStartLocalEmbeddingWarmupReturnsImmediately(t *testing.T) {
	slow := &blockingLocalEmbeddingProvider{
		started: make(chan struct{}),
		release: make(chan struct{}),
		client:  &recordingEmbeddingClient{},
		metadata: memory.LocalEmbeddingMetadata{
			Model:      "local-test-model",
			Dimensions: 384,
		},
	}
	started := memory.StartLocalEmbeddingWarmupWithProvider(context.Background(), slow)
	if !started {
		t.Fatal("warmup should start")
	}
	select {
	case <-slow.started:
	case <-time.After(time.Second):
		t.Fatal("warmup did not call provider")
	}
	select {
	case <-slow.release:
		t.Fatal("warmup should not close provider release channel")
	default:
	}
	close(slow.release)
}

func TestStartLocalEmbeddingWarmupSkipsConfiguredEmbedding(t *testing.T) {
	started := memory.StartLocalEmbeddingWarmupForSettingsWithProvider(context.Background(), domain.EmbeddingSettings{
		APIKey: "settings-key",
		Model:  "text-embedding-v4",
	}, fixedLocalEmbeddingProvider{
		client:     &recordingEmbeddingClient{},
		model:      "local-test-model",
		dimensions: 384,
	})
	if started {
		t.Fatal("configured embedding API should skip local warmup")
	}
}

type recordingEmbeddingClient struct {
	batchSizes []string
}

func (c *recordingEmbeddingClient) Embed(ctx context.Context, input []string) ([][]float64, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.batchSizes = append(c.batchSizes, strconv.Itoa(len(input)))
	vectors := make([][]float64, len(input))
	for index := range input {
		vectors[index] = []float64{1, 0}
	}
	return vectors, nil
}

type fixedMemorySearchScorer struct {
	scores map[string]float64
}

func (s fixedMemorySearchScorer) ScoreMemory(ctx context.Context, query string, documents []memory.MemorySearchDocument) ([]memory.MemorySearchScore, error) {
	out := make([]memory.MemorySearchScore, 0, len(s.scores))
	for _, document := range documents {
		if score := s.scores[document.Path]; score > 0 {
			out = append(out, memory.MemorySearchScore{Path: document.Path, Score: score})
		}
	}
	return out, nil
}

type fixedLocalEmbeddingProvider struct {
	client     memory.MemoryEmbeddingClient
	model      string
	dimensions int
}

func (p fixedLocalEmbeddingProvider) LocalEmbeddingClient(ctx context.Context) (memory.MemoryEmbeddingClient, memory.LocalEmbeddingMetadata, error) {
	return p.client, memory.LocalEmbeddingMetadata{Model: p.model, Dimensions: p.dimensions}, nil
}

type blockingLocalEmbeddingProvider struct {
	started  chan struct{}
	release  chan struct{}
	client   memory.MemoryEmbeddingClient
	metadata memory.LocalEmbeddingMetadata
	once     atomic.Bool
}

func (p *blockingLocalEmbeddingProvider) LocalEmbeddingClient(ctx context.Context) (memory.MemoryEmbeddingClient, memory.LocalEmbeddingMetadata, error) {
	if p.once.CompareAndSwap(false, true) {
		close(p.started)
	}
	select {
	case <-ctx.Done():
		return nil, memory.LocalEmbeddingMetadata{}, ctx.Err()
	case <-p.release:
		return p.client, p.metadata, nil
	}
}
