package memory_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/memory"
	"nocode_go/internal/store"
)

type memoryEmbeddingCacheEvaluationReport struct {
	DocumentCount int
	Warm          memoryEmbeddingCacheEvaluationPhase
	Repeat        memoryEmbeddingCacheEvaluationPhase
	Changed       memoryEmbeddingCacheEvaluationPhase
	Markdown      string
}

type memoryEmbeddingCacheEvaluationPhase struct {
	Name          string
	TotalInputs   int
	CacheHits     int
	CacheMisses   int
	HitRate       float64
	EmbedRequests int
	Duration      time.Duration
}

func TestMemoryEmbeddingCacheEvaluationSmoke(t *testing.T) {
	report := runMemoryEmbeddingCacheEvaluation(t, 8)
	if report.Warm.HitRate != 0 {
		t.Fatalf("warm cache hit rate = %.2f", report.Warm.HitRate)
	}
	if report.Repeat.HitRate != 1 {
		t.Fatalf("repeat cache hit rate = %.2f", report.Repeat.HitRate)
	}
	if report.Changed.HitRate <= 0 || report.Changed.HitRate >= 1 {
		t.Fatalf("changed cache hit rate = %.2f", report.Changed.HitRate)
	}
	for _, want := range []string{"embedding 缓存命中率", "warm", "repeat", "changed"} {
		if !strings.Contains(report.Markdown, want) {
			t.Fatalf("report missing %q:\n%s", want, report.Markdown)
		}
	}
}

func TestMemoryEmbeddingCacheEvaluationReport(t *testing.T) {
	if os.Getenv("NOCODE_MEMORY_EMBEDDING_CACHE_EVAL") != "1" {
		t.Skip("set NOCODE_MEMORY_EMBEDDING_CACHE_EVAL=1 to write the embedding cache evaluation report")
	}
	report := runMemoryEmbeddingCacheEvaluation(t, 100)
	path := os.Getenv("NOCODE_MEMORY_EMBEDDING_CACHE_REPORT")
	if strings.TrimSpace(path) == "" {
		path = filepath.Join(memoryTestRepoRoot(t), "docs", "memory-evaluation", "2026-06-14-embedding-cache.md")
	} else if !filepath.IsAbs(path) {
		path = filepath.Join(memoryTestRepoRoot(t), path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(report.Markdown), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Log("\n" + report.Markdown)
}

func runMemoryEmbeddingCacheEvaluation(t *testing.T, documentCount int) memoryEmbeddingCacheEvaluationReport {
	t.Helper()
	if documentCount < 2 {
		t.Fatal("document count must be at least 2")
	}
	documents := makeMemoryEmbeddingCacheDocuments(documentCount)
	cache := store.NewMemoryStore()
	client := &countingEmbeddingClient{}
	scorer := memory.EmbeddingMemorySearchScorer{
		Client:         client,
		Cache:          cache,
		ConversationID: "conv-embedding-cache-eval",
		AgentID:        "agent-embedding-cache-eval",
		SourceType:     memory.MemoryEmbeddingSourceMarkdown,
		Model:          "eval-cache-model",
		MaxBatchSize:   25,
	}
	warm := runMemoryEmbeddingCachePhase(t, "warm", scorer, client, "长期记忆缓存命中率", documents, 0, documentCount+1)
	repeat := runMemoryEmbeddingCachePhase(t, "repeat", scorer, client, "长期记忆缓存命中率", documents, documentCount+1, 0)
	changedDocuments := append([]memory.MemorySearchDocument(nil), documents...)
	changedDocuments[0].Content += "\n新增内容导致 content_hash 变化。"
	changed := runMemoryEmbeddingCachePhase(t, "changed", scorer, client, "长期记忆缓存命中率", changedDocuments, documentCount, 1)
	report := memoryEmbeddingCacheEvaluationReport{
		DocumentCount: documentCount,
		Warm:          warm,
		Repeat:        repeat,
		Changed:       changed,
	}
	report.Markdown = renderMemoryEmbeddingCacheEvaluationReport(report)
	return report
}

func runMemoryEmbeddingCachePhase(t *testing.T, name string, scorer memory.EmbeddingMemorySearchScorer, client *countingEmbeddingClient, query string, documents []memory.MemorySearchDocument, expectedHits int, expectedMisses int) memoryEmbeddingCacheEvaluationPhase {
	t.Helper()
	before := client.InputCount()
	startedAt := time.Now()
	if _, err := scorer.ScoreMemory(context.Background(), query, documents); err != nil {
		t.Fatal(err)
	}
	duration := time.Since(startedAt)
	embedRequests := client.InputCount() - before
	totalInputs := len(documents) + 1
	cacheMisses := embedRequests
	cacheHits := totalInputs - cacheMisses
	if cacheHits != expectedHits || cacheMisses != expectedMisses {
		t.Fatalf("%s cache hits/misses = %d/%d, want %d/%d", name, cacheHits, cacheMisses, expectedHits, expectedMisses)
	}
	return memoryEmbeddingCacheEvaluationPhase{
		Name:          name,
		TotalInputs:   totalInputs,
		CacheHits:     cacheHits,
		CacheMisses:   cacheMisses,
		HitRate:       float64(cacheHits) / float64(totalInputs),
		EmbedRequests: embedRequests,
		Duration:      duration,
	}
}

func makeMemoryEmbeddingCacheDocuments(count int) []memory.MemorySearchDocument {
	documents := make([]memory.MemorySearchDocument, 0, count)
	for index := 0; index < count; index++ {
		documents = append(documents, memory.MemorySearchDocument{
			Path: fmt.Sprintf("facts/cache-eval-%04d.md", index),
			Content: strings.Join([]string{
				fmt.Sprintf("# 缓存评测记忆 %04d", index),
				"",
				"类型：fact",
				"状态：active",
				"",
				"长期记忆系统需要评估 embedding 缓存命中率，避免重复向量化 Markdown 记忆页。",
				"",
				"## 证据",
				fmt.Sprintf("- [[raw:raw-cache-eval-%04d]]", index),
			}, "\n"),
		})
	}
	return documents
}

func renderMemoryEmbeddingCacheEvaluationReport(report memoryEmbeddingCacheEvaluationReport) string {
	lines := []string{
		"# embedding 缓存命中率评测",
		"",
		"## 方法",
		"",
		"- 使用确定性的 fake embedding client，不访问外部 API。",
		"- 通过真实 `EmbeddingMemorySearchScorer` 和 `MemoryEmbeddingCache` 接口评测 query 与 Markdown 文档向量缓存。",
		"- 每轮输入数量 = 1 个 query + N 个 Markdown 文档。",
		"- warm 阶段填充缓存；repeat 阶段复用完全相同 query 和文档；changed 阶段只修改 1 个文档内容。",
		"",
		"## 结果",
		"",
		fmt.Sprintf("- 文档数量：%d", report.DocumentCount),
		"",
		"| 阶段 | 输入数量 | cache hits | cache misses | hit rate | embedding 请求输入数 | 耗时 |",
		"| --- | ---: | ---: | ---: | ---: | ---: | ---: |",
	}
	for _, phase := range []memoryEmbeddingCacheEvaluationPhase{report.Warm, report.Repeat, report.Changed} {
		lines = append(lines, fmt.Sprintf(
			"| %s | %d | %d | %d | %.2f | %d | %s |",
			phase.Name,
			phase.TotalInputs,
			phase.CacheHits,
			phase.CacheMisses,
			phase.HitRate,
			phase.EmbedRequests,
			phase.Duration.Round(time.Microsecond),
		))
	}
	lines = append(lines,
		"",
		"## 结论",
		"",
		"- repeat 阶段命中率应为 1.00，证明相同 query 和 Markdown 文档不会重复向量化。",
		"- changed 阶段只应 miss 变更文档，其余 query 和未变更文档继续复用缓存。",
	)
	return strings.Join(lines, "\n") + "\n"
}

type countingEmbeddingClient struct {
	inputCount int
}

func (c *countingEmbeddingClient) Embed(ctx context.Context, input []string) ([][]float64, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.inputCount += len(input)
	vectors := make([][]float64, len(input))
	for index := range input {
		vectors[index] = []float64{1, float64((c.inputCount+index)%7) + 1}
	}
	return vectors, nil
}

func (c *countingEmbeddingClient) InputCount() int {
	return c.inputCount
}
