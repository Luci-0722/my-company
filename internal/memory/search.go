package memory

import (
	"context"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/tools"
)

const maxMemorySearchFileSize = 1024 * 1024

// MemorySearchScorer 可接入向量或混合搜索评分。
type MemorySearchScorer interface {
	ScoreMemory(ctx context.Context, query string, documents []MemorySearchDocument) ([]MemorySearchScore, error)
}

// MemoryReranker 是后续备用的 TopN 候选重排扩展点；第一版 search_memory 不默认启用模型重排。
type MemoryReranker interface {
	RerankMemory(ctx context.Context, query string, candidates []SearchResult, documents []MemorySearchDocument) ([]SearchResult, error)
}

// MemorySearchDocument 是可被搜索的 Markdown 记忆页。
type MemorySearchDocument struct {
	Path       string
	Content    string
	ModifiedAt time.Time
}

// MemorySearchScore 是外部相似度评分结果。
type MemorySearchScore struct {
	Path  string
	Score float64
}

// MemorySearchTool 在记忆工作区里搜索 Markdown 记忆页。
type MemorySearchTool struct {
	Scorer MemorySearchScorer
}

func (t MemorySearchTool) Spec() tools.Spec {
	return tools.Spec{
		Name:           "search_memory",
		Description:    "按自然语言 query 搜索当前员工 memory/ 目录下的 Markdown 记忆页，返回候选路径、状态、证据和片段；搜索结果只是线索，必须 read 关键页面并核查 raw evidence 后才能当结论。",
		PermissionMode: tools.PermissionReadonly,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{
					"type":        "string",
					"description": "要搜索的记忆线索或问题。",
				},
				"limit": map[string]any{
					"type":        "integer",
					"description": "最多返回多少条结果，默认 5，最大 20。",
					"default":     5,
				},
			},
			"required":             []string{"query"},
			"additionalProperties": false,
		},
	}
}

func (t MemorySearchTool) Execute(ctx context.Context, exec tools.Execution) (domain.ToolResult, error) {
	query := strings.TrimSpace(stringArg(exec.Call.Arguments, "query"))
	if query == "" {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "缺少 query。", IsError: true}, nil
	}
	limit := memorySearchLimit(exec.Call.Arguments)
	documents, err := LoadSearchDocuments(ctx, filepath.Join(exec.WorkspacePath, "memory"))
	if err != nil {
		return domain.ToolResult{}, err
	}
	if len(documents) == 0 {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "记忆目录没有可搜索的 Markdown 文件。"}, nil
	}
	results, err := RankSearchDocuments(ctx, query, documents, t.Scorer)
	if err != nil {
		return domain.ToolResult{}, err
	}
	if len(results) > limit {
		results = results[:limit]
	}
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: renderMemorySearchResults(query, results)}, nil
}

type SearchResult struct {
	Path     string
	Category string
	Status   string
	Score    float64
	RawRefs  []string
	Snippet  string
}

type memorySearchBM25Document struct {
	Path        string
	Content     string
	Tokens      []string
	Frequencies map[string]int
	Length      float64
}

type memorySearchRankedScore struct {
	Path  string
	Score float64
}

func memorySearchLimit(arguments map[string]any) int {
	limit := 5
	if value, ok := arguments["limit"]; ok {
		switch typed := value.(type) {
		case int:
			limit = typed
		case float64:
			limit = int(typed)
		default:
			limitText := strings.TrimSpace(fmt.Sprint(typed))
			if limitText != "" {
				var parsed int
				if _, err := fmt.Sscanf(limitText, "%d", &parsed); err == nil {
					limit = parsed
				}
			}
		}
	}
	if limit <= 0 {
		return 5
	}
	if limit > 20 {
		return 20
	}
	return limit
}

func LoadSearchDocuments(ctx context.Context, memoryPath string) ([]MemorySearchDocument, error) {
	info, err := os.Stat(memoryPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	if !info.IsDir() {
		return nil, nil
	}
	documents := make([]MemorySearchDocument, 0)
	err = filepath.WalkDir(memoryPath, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if !strings.EqualFold(filepath.Ext(path), ".md") {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() > maxMemorySearchFileSize {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relativePath, err := filepath.Rel(memoryPath, path)
		if err != nil {
			return err
		}
		documents = append(documents, MemorySearchDocument{
			Path:       filepath.ToSlash(relativePath),
			Content:    string(content),
			ModifiedAt: info.ModTime(),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(documents, func(i, j int) bool {
		return documents[i].Path < documents[j].Path
	})
	return documents, nil
}

func RankSearchDocuments(ctx context.Context, query string, documents []MemorySearchDocument, scorer MemorySearchScorer) ([]SearchResult, error) {
	bm25Scores := bm25MemorySearchScores(query, documents)
	externalScores := map[string]float64{}
	if scorer != nil {
		scores, err := scorer.ScoreMemory(ctx, query, documents)
		if err != nil {
			return nil, err
		}
		for _, score := range scores {
			externalScores[score.Path] = score.Score
		}
	}
	fusedScores := reciprocalRankFusionScores(bm25Scores, externalScores)
	results := make([]SearchResult, 0, len(documents))
	now := time.Now().UTC()
	for _, document := range documents {
		governanceScore, searchable := memorySearchGovernanceScore(document, now)
		if !searchable {
			continue
		}
		score := fusedScores[document.Path]
		score += governanceScore
		if score <= 0 {
			continue
		}
		results = append(results, SearchResult{
			Path:     document.Path,
			Category: memoryPathCategory(document.Path),
			Status:   memorySearchDocumentStatus(document),
			Score:    score,
			RawRefs:  memoryRawRefs(document.Content),
			Snippet:  memorySearchSnippet(query, document.Content),
		})
	}
	sort.Slice(results, func(i, j int) bool {
		if results[i].Score == results[j].Score {
			return results[i].Path < results[j].Path
		}
		return results[i].Score > results[j].Score
	})
	return results, nil
}

func reciprocalRankFusionScores(scoreMaps ...map[string]float64) map[string]float64 {
	const k = 60.0
	const scale = 100.0
	fused := map[string]float64{}
	for _, scores := range scoreMaps {
		ranked := rankedMemorySearchScores(scores)
		for rank, item := range ranked {
			fused[item.Path] += scale / (k + float64(rank+1))
		}
	}
	return fused
}

func rankedMemorySearchScores(scores map[string]float64) []memorySearchRankedScore {
	ranked := make([]memorySearchRankedScore, 0, len(scores))
	for path, score := range scores {
		if score <= 0 {
			continue
		}
		ranked = append(ranked, memorySearchRankedScore{Path: path, Score: score})
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].Score == ranked[j].Score {
			return ranked[i].Path < ranked[j].Path
		}
		return ranked[i].Score > ranked[j].Score
	})
	return ranked
}

func bm25MemorySearchScores(query string, documents []MemorySearchDocument) map[string]float64 {
	queryTokens := defaultMemoryAnalyzer.Analyze(query)
	scores := make(map[string]float64, len(documents))
	if len(queryTokens) == 0 || len(documents) == 0 {
		return scores
	}
	prepared := make([]memorySearchBM25Document, 0, len(documents))
	documentFrequency := make(map[string]int, len(queryTokens))
	totalLength := 0.0
	for _, document := range documents {
		tokens := memorySearchDocumentTokens(document)
		frequencies := make(map[string]int, len(tokens))
		seenInDocument := make(map[string]bool, len(queryTokens))
		for _, token := range tokens {
			frequencies[token]++
			seenInDocument[token] = true
		}
		for _, token := range queryTokens {
			if seenInDocument[token] {
				documentFrequency[token]++
			}
		}
		length := float64(len(tokens))
		if length == 0 {
			length = 1
		}
		totalLength += length
		prepared = append(prepared, memorySearchBM25Document{
			Path:        document.Path,
			Content:     document.Content,
			Tokens:      tokens,
			Frequencies: frequencies,
			Length:      length,
		})
	}
	averageLength := totalLength / float64(len(prepared))
	if averageLength <= 0 {
		averageLength = 1
	}
	const k1 = 1.5
	const b = 0.75
	documentCount := float64(len(prepared))
	for _, document := range prepared {
		score := exactMemorySearchBoost(query, document.Path, document.Content)
		for _, token := range queryTokens {
			frequency := float64(document.Frequencies[token])
			if frequency <= 0 {
				continue
			}
			df := float64(documentFrequency[token])
			idf := bm25IDF(documentCount, df)
			denominator := frequency + k1*(1-b+b*(document.Length/averageLength))
			score += idf * ((frequency * (k1 + 1)) / denominator)
		}
		if score > 0 {
			scores[document.Path] = score
		}
	}
	return scores
}

func memorySearchDocumentTokens(document MemorySearchDocument) []string {
	pathTokens := defaultMemoryAnalyzer.Analyze(strings.ReplaceAll(document.Path, "/", " "))
	contentTokens := defaultMemoryAnalyzer.Analyze(document.Content)
	tokens := make([]string, 0, len(pathTokens)*2+len(contentTokens))
	for _, token := range pathTokens {
		tokens = append(tokens, token, token)
	}
	tokens = append(tokens, contentTokens...)
	return tokens
}

func bm25IDF(documentCount float64, documentFrequency float64) float64 {
	if documentFrequency <= 0 {
		return 0
	}
	return 1 + math.Log(1+(documentCount-documentFrequency+0.5)/(documentFrequency+0.5))
}

func exactMemorySearchBoost(query string, path string, content string) float64 {
	normalizedQuery := strings.ToLower(strings.TrimSpace(query))
	if normalizedQuery == "" {
		return 0
	}
	normalizedPath := strings.ToLower(path)
	normalizedContent := strings.ToLower(content)
	score := 0.0
	if strings.Contains(normalizedContent, normalizedQuery) {
		score += 6
	}
	if strings.Contains(normalizedPath, normalizedQuery) {
		score += 3
	}
	return score
}

func memorySearchSnippet(query string, content string) string {
	lines := strings.Split(content, "\n")
	tokens := defaultMemoryAnalyzer.Analyze(query)
	bestIndex := 0
	bestScore := -1
	for index, line := range lines {
		normalized := strings.ToLower(line)
		score := 0
		for _, token := range tokens {
			if strings.Contains(normalized, token) {
				score++
			}
		}
		if score > bestScore {
			bestScore = score
			bestIndex = index
		}
	}
	start := bestIndex - 1
	if start < 0 {
		start = 0
	}
	end := bestIndex + 2
	if end > len(lines) {
		end = len(lines)
	}
	snippet := strings.TrimSpace(strings.Join(lines[start:end], "\n"))
	return compactLine(snippet, 600)
}

func renderMemorySearchResults(query string, results []SearchResult) string {
	if len(results) == 0 {
		return "没有搜索到相关记忆。"
	}
	lines := []string{fmt.Sprintf("记忆搜索结果：%q", query)}
	for _, result := range results {
		lines = append(lines,
			fmt.Sprintf("- path: %s", result.Path),
			fmt.Sprintf("  category: %s", result.Category),
			fmt.Sprintf("  status: %s", result.Status),
			fmt.Sprintf("  score: %.2f", result.Score),
			fmt.Sprintf("  raw_refs: %s", renderMemoryRawRefs(result.RawRefs)),
			fmt.Sprintf("  snippet: %q", result.Snippet),
		)
	}
	return strings.Join(lines, "\n")
}

func memorySearchDocumentStatus(document MemorySearchDocument) string {
	switch memoryPathCategory(document.Path) {
	case "current", "index":
		return "active"
	}
	status := strings.TrimSpace(parseMemoryGovernanceMetadata(document.Content).Status)
	if status == "" {
		return "active"
	}
	return status
}

func memoryRawRefs(content string) []string {
	matches := memoryRawRefPattern.FindAllString(content, -1)
	return compactStringList(matches)
}

func renderMemoryRawRefs(rawRefs []string) string {
	if len(rawRefs) == 0 {
		return "[]"
	}
	return strings.Join(rawRefs, ", ")
}
