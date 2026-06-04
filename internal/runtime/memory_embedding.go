package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"strings"
)

// MemoryEmbeddingClient 负责把文本转换成向量。
type MemoryEmbeddingClient interface {
	Embed(ctx context.Context, input []string) ([][]float64, error)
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
	Client MemoryEmbeddingClient
}

func (s EmbeddingMemorySearchScorer) ScoreMemory(ctx context.Context, query string, documents []MemorySearchDocument) ([]MemorySearchScore, error) {
	if s.Client == nil || strings.TrimSpace(query) == "" || len(documents) == 0 {
		return nil, nil
	}
	input := make([]string, 0, len(documents)+1)
	input = append(input, query)
	for _, document := range documents {
		input = append(input, compactLine(document.Path+"\n"+document.Content, 2400))
	}
	vectors, err := s.Client.Embed(ctx, input)
	if err != nil {
		return nil, err
	}
	queryVector := vectors[0]
	scores := make([]MemorySearchScore, 0, len(documents))
	for index, document := range documents {
		score := cosineSimilarity(queryVector, vectors[index+1])
		if score <= 0 {
			continue
		}
		scores = append(scores, MemorySearchScore{Path: document.Path, Score: score * 20})
	}
	return scores, nil
}

func environmentMemorySearchScorer() MemorySearchScorer {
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
	return EmbeddingMemorySearchScorer{Client: OpenAICompatibleEmbeddingClient{
		APIKey:  apiKey,
		BaseURL: baseURL,
		Model:   model,
	}}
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
