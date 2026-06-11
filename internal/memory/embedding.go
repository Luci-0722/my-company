package memory

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"

	"nocode_go/internal/domain"
)

const (
	MemoryEmbeddingSourceQuery      = "query"
	MemoryEmbeddingSourceMarkdown   = "markdown"
	MemoryEmbeddingSourceRawMessage = "raw_message"
)

// MemoryEmbeddingClient 负责把文本转换成向量。
type MemoryEmbeddingClient interface {
	Embed(ctx context.Context, input []string) ([][]float64, error)
}

// MemoryEmbeddingCache 缓存 query、Markdown 记忆页和 raw message 的向量。
type MemoryEmbeddingCache interface {
	GetMemoryEmbedding(ctx context.Context, conversationID string, agentID string, sourceType string, sourceKey string, contentHash string, model string, dimensions int) ([]float64, bool, error)
	PutMemoryEmbedding(ctx context.Context, conversationID string, agentID string, sourceType string, sourceKey string, contentHash string, model string, dimensions int, vector []float64) error
}

// OpenAICompatibleEmbeddingClient 调用 OpenAI-compatible embeddings API。
type OpenAICompatibleEmbeddingClient struct {
	APIKey     string
	BaseURL    string
	Model      string
	HTTPClient *http.Client
}

func (c OpenAICompatibleEmbeddingClient) Embed(ctx context.Context, input []string) ([][]float64, error) {
	if strings.TrimSpace(c.APIKey) == "" {
		return nil, fmt.Errorf("embedding api key is empty")
	}
	if strings.TrimSpace(c.Model) == "" {
		return nil, fmt.Errorf("embedding model is empty")
	}
	body, err := json.Marshal(map[string]any{
		"model": c.Model,
		"input": input,
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.embeddingsURL(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", "application/json")
	client := c.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("embedding request failed: status=%d body=%s", resp.StatusCode, string(data))
	}
	var decoded embeddingResponse
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, err
	}
	vectors := make([][]float64, len(input))
	for _, item := range decoded.Data {
		if item.Index >= 0 && item.Index < len(vectors) {
			vectors[item.Index] = item.Embedding
		}
	}
	for index, vector := range vectors {
		if len(vector) == 0 {
			return nil, fmt.Errorf("embedding response missing vector at index %d", index)
		}
	}
	return vectors, nil
}

func (c OpenAICompatibleEmbeddingClient) embeddingsURL() string {
	base := strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	if base == "" {
		base = "https://dashscope.aliyuncs.com/compatible-mode/v1"
	}
	return base + "/embeddings"
}

type embeddingResponse struct {
	Data []struct {
		Index     int       `json:"index"`
		Embedding []float64 `json:"embedding"`
	} `json:"data"`
}

// EmbeddingMemorySearchScorer 用 query 和文档向量相似度增强记忆搜索。
type EmbeddingMemorySearchScorer struct {
	Client         MemoryEmbeddingClient
	Cache          MemoryEmbeddingCache
	ConversationID string
	AgentID        string
	SourceType     string
	Model          string
	Dimensions     int
	MaxBatchSize   int
}

func (s EmbeddingMemorySearchScorer) ScoreMemory(ctx context.Context, query string, documents []MemorySearchDocument) ([]MemorySearchScore, error) {
	if s.Client == nil || strings.TrimSpace(query) == "" || len(documents) == 0 {
		return nil, nil
	}
	queryText := normalizeEmbeddingQuery(query)
	queryVector, err := s.embeddingFor(ctx, MemoryEmbeddingSourceQuery, queryText, queryText)
	if err != nil {
		return nil, err
	}
	if len(queryVector) == 0 {
		return nil, fmt.Errorf("embedding response missing query vector")
	}
	documentVectors, err := s.documentEmbeddings(ctx, documents)
	if err != nil {
		return nil, err
	}
	scores := make([]MemorySearchScore, 0, len(documents))
	for index, document := range documents {
		score := cosineSimilarity(queryVector, documentVectors[index])
		if score <= 0 {
			continue
		}
		scores = append(scores, MemorySearchScore{Path: document.Path, Score: score * 20})
	}
	return scores, nil
}

type memoryEmbeddingInput struct {
	SourceType string
	SourceKey  string
	Content    string
}

func (s EmbeddingMemorySearchScorer) documentEmbeddings(ctx context.Context, documents []MemorySearchDocument) ([][]float64, error) {
	inputs := make([]memoryEmbeddingInput, 0, len(documents))
	sourceType := firstNonEmpty(s.SourceType, MemoryEmbeddingSourceMarkdown)
	for _, document := range documents {
		inputs = append(inputs, memoryEmbeddingInput{
			SourceType: sourceType,
			SourceKey:  document.Path,
			Content:    compactLine(document.Path+"\n"+document.Content, 2400),
		})
	}
	return s.embeddingsFor(ctx, inputs)
}

func (s EmbeddingMemorySearchScorer) embeddingFor(ctx context.Context, sourceType string, sourceKey string, content string) ([]float64, error) {
	vectors, err := s.embeddingsFor(ctx, []memoryEmbeddingInput{{
		SourceType: sourceType,
		SourceKey:  sourceKey,
		Content:    content,
	}})
	if err != nil {
		return nil, err
	}
	if len(vectors) != 1 {
		return nil, fmt.Errorf("embedding response vector count mismatch: got %d want 1", len(vectors))
	}
	return vectors[0], nil
}

func (s EmbeddingMemorySearchScorer) embeddingsFor(ctx context.Context, inputs []memoryEmbeddingInput) ([][]float64, error) {
	vectors := make([][]float64, len(inputs))
	missIndexes := make([]int, 0, len(inputs))
	missInput := make([]string, 0, len(inputs))
	for index, input := range inputs {
		hash := memoryEmbeddingContentHash(input.Content)
		if s.Cache != nil {
			cached, ok, err := s.Cache.GetMemoryEmbedding(ctx, s.ConversationID, s.AgentID, input.SourceType, input.SourceKey, hash, s.cacheModel(), s.Dimensions)
			if err != nil {
				return nil, err
			}
			if ok && len(cached) > 0 {
				vectors[index] = cached
				continue
			}
		}
		missIndexes = append(missIndexes, index)
		missInput = append(missInput, input.Content)
	}
	batchSize := s.batchSize()
	for start := 0; start < len(missInput); start += batchSize {
		end := start + batchSize
		if end > len(missInput) {
			end = len(missInput)
		}
		batchVectors, err := s.Client.Embed(ctx, missInput[start:end])
		if err != nil {
			return nil, err
		}
		if len(batchVectors) != end-start {
			return nil, fmt.Errorf("embedding response vector count mismatch: got %d want %d", len(batchVectors), end-start)
		}
		for offset, vector := range batchVectors {
			index := missIndexes[start+offset]
			if len(vector) == 0 {
				return nil, fmt.Errorf("embedding response missing vector at index %d", index)
			}
			vectors[index] = vector
			if s.Cache != nil {
				input := inputs[index]
				if err := s.Cache.PutMemoryEmbedding(ctx, s.ConversationID, s.AgentID, input.SourceType, input.SourceKey, memoryEmbeddingContentHash(input.Content), s.cacheModel(), len(vector), vector); err != nil {
					return nil, err
				}
			}
		}
	}
	return vectors, nil
}

func (s EmbeddingMemorySearchScorer) batchSize() int {
	if s.MaxBatchSize > 0 {
		return s.MaxBatchSize
	}
	return 10
}

func (s EmbeddingMemorySearchScorer) cacheModel() string {
	return strings.TrimSpace(s.Model)
}

func EnvironmentSearchScorer() MemorySearchScorer {
	return EnvironmentSearchScorerWithCache(nil, "", "", MemoryEmbeddingSourceMarkdown)
}

func EnvironmentSearchScorerWithCache(cache MemoryEmbeddingCache, conversationID string, agentID string, sourceType string) MemorySearchScorer {
	apiKey := firstNonEmpty(
		os.Getenv("NOCODE_MEMORY_EVAL_EMBED_API_KEY"),
		os.Getenv("NOCODE_MEMORY_EMBEDDING_API_KEY"),
		os.Getenv("DASHSCOPE_API_KEY"),
		os.Getenv("BAILIAN_API_KEY"),
	)
	if apiKey == "" {
		return nil
	}
	model := firstNonEmpty(os.Getenv("NOCODE_MEMORY_EVAL_EMBED_MODEL"), os.Getenv("NOCODE_MEMORY_EMBEDDING_MODEL"), "text-embedding-v4")
	baseURL := firstNonEmpty(os.Getenv("NOCODE_MEMORY_EVAL_EMBED_BASE_URL"), os.Getenv("NOCODE_MEMORY_EMBEDDING_BASE_URL"), "https://dashscope.aliyuncs.com/compatible-mode/v1")
	dimensions := intEnv(firstNonEmpty(os.Getenv("NOCODE_MEMORY_EVAL_EMBED_DIMENSIONS"), os.Getenv("NOCODE_MEMORY_EMBEDDING_DIMENSIONS")))
	return EmbeddingMemorySearchScorer{Client: OpenAICompatibleEmbeddingClient{
		APIKey:  apiKey,
		BaseURL: baseURL,
		Model:   model,
	}, Cache: cache, ConversationID: conversationID, AgentID: agentID, SourceType: firstNonEmpty(sourceType, MemoryEmbeddingSourceMarkdown), Model: embeddingCacheModel("env", baseURL, model), Dimensions: dimensions}
}

func SettingsSearchScorerWithCache(cache MemoryEmbeddingCache, conversationID string, agentID string, sourceType string, settings domain.EmbeddingSettings) MemorySearchScorer {
	return SettingsSearchScorerWithContext(context.Background(), cache, conversationID, agentID, sourceType, settings)
}

func SettingsSearchScorerWithContext(ctx context.Context, cache MemoryEmbeddingCache, conversationID string, agentID string, sourceType string, settings domain.EmbeddingSettings) MemorySearchScorer {
	return SettingsSearchScorerWithOptions(cache, conversationID, agentID, sourceType, settings, SearchScorerOptions{
		LocalEmbedding: DefaultLocalEmbeddingProvider(),
	}, ctx)
}

// SearchScorerOptions 保存记忆搜索 scorer 的可插拔依赖。
type SearchScorerOptions struct {
	LocalEmbedding LocalEmbeddingProvider
}

func SettingsSearchScorerWithOptions(cache MemoryEmbeddingCache, conversationID string, agentID string, sourceType string, settings domain.EmbeddingSettings, options SearchScorerOptions, ctx ...context.Context) MemorySearchScorer {
	if envScorer := EnvironmentSearchScorerWithCache(cache, conversationID, agentID, sourceType); envScorer != nil {
		return envScorer
	}
	apiKey := strings.TrimSpace(settings.APIKey)
	model := strings.TrimSpace(settings.Model)
	if apiKey != "" && model != "" {
		baseURL := strings.TrimSpace(settings.BaseURL)
		if baseURL == "" {
			baseURL = "https://dashscope.aliyuncs.com/compatible-mode/v1"
		}
		return EmbeddingMemorySearchScorer{Client: OpenAICompatibleEmbeddingClient{
			APIKey:  apiKey,
			BaseURL: baseURL,
			Model:   model,
		}, Cache: cache, ConversationID: conversationID, AgentID: agentID, SourceType: firstNonEmpty(sourceType, MemoryEmbeddingSourceMarkdown), Model: embeddingCacheModel(settings.ProviderName, baseURL, model), Dimensions: settings.Dimensions}
	}
	if options.LocalEmbedding == nil {
		return nil
	}
	localContext := context.Background()
	if len(ctx) > 0 && ctx[0] != nil {
		localContext = ctx[0]
	}
	client, metadata, err := options.LocalEmbedding.LocalEmbeddingClient(localContext)
	if err != nil || client == nil {
		return nil
	}
	return EmbeddingMemorySearchScorer{Client: client, Cache: cache, ConversationID: conversationID, AgentID: agentID, SourceType: firstNonEmpty(sourceType, MemoryEmbeddingSourceMarkdown), Model: "local|" + strings.TrimSpace(metadata.Model), Dimensions: metadata.Dimensions}
}

func embeddingCacheModel(providerName string, baseURL string, model string) string {
	return strings.Join([]string{
		strings.TrimSpace(providerName),
		strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		strings.TrimSpace(model),
	}, "|")
}

func memoryEmbeddingContentHash(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func normalizeEmbeddingQuery(query string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(query)), " "))
}

func intEnv(value string) int {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 0 {
		return 0
	}
	return parsed
}

func cosineSimilarity(a []float64, b []float64) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, aNorm, bNorm float64
	for index := range a {
		dot += a[index] * b[index]
		aNorm += a[index] * a[index]
		bNorm += b[index] * b[index]
	}
	if aNorm == 0 || bNorm == 0 {
		return 0
	}
	return dot / (math.Sqrt(aNorm) * math.Sqrt(bNorm))
}
