package runtime

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"nocode_go/internal/domain"
	"nocode_go/internal/tools"
)

const maxMemorySearchFileSize = 1024 * 1024

// MemorySearchScorer 可接入向量或混合搜索评分。
type MemorySearchScorer interface {
	ScoreMemory(ctx context.Context, query string, documents []MemorySearchDocument) ([]MemorySearchScore, error)
}

// MemorySearchDocument 是可被搜索的 Markdown 记忆页。
type MemorySearchDocument struct {
	Path    string
	Content string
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
		Description:    "按自然语言 query 搜索当前员工 memory/ 目录下的 Markdown 记忆页，返回最相关的路径和片段。",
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
	query := strings.TrimSpace(recallStringArg(exec.Call.Arguments, "query"))
	if query == "" {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "缺少 query。", IsError: true}, nil
	}
	limit := memorySearchLimit(exec.Call.Arguments)
	documents, err := loadMemorySearchDocuments(ctx, filepath.Join(exec.WorkspacePath, "memory"))
	if err != nil {
		return domain.ToolResult{}, err
	}
	if len(documents) == 0 {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "记忆目录没有可搜索的 Markdown 文件。"}, nil
	}
	results, err := rankMemorySearchDocuments(ctx, query, documents, t.Scorer)
	if err != nil {
		return domain.ToolResult{}, err
	}
	if len(results) > limit {
		results = results[:limit]
	}
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: renderMemorySearchResults(query, results)}, nil
}

type memorySearchResult struct {
	Path    string
	Score   float64
	Snippet string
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

func loadMemorySearchDocuments(ctx context.Context, memoryPath string) ([]MemorySearchDocument, error) {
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
			Path:    filepath.ToSlash(relativePath),
			Content: string(content),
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

func rankMemorySearchDocuments(ctx context.Context, query string, documents []MemorySearchDocument, scorer MemorySearchScorer) ([]memorySearchResult, error) {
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
	results := make([]memorySearchResult, 0, len(documents))
	for _, document := range documents {
		score := keywordMemorySearchScore(query, document.Path, document.Content)
		if externalScore, ok := externalScores[document.Path]; ok {
			score += externalScore
		}
		if score <= 0 {
			continue
		}
		results = append(results, memorySearchResult{
			Path:    document.Path,
			Score:   score,
			Snippet: memorySearchSnippet(query, document.Content),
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

var memorySearchTokenPattern = regexp.MustCompile(`[\p{Han}]+|[A-Za-z0-9._-]+`)

func keywordMemorySearchScore(query string, path string, content string) float64 {
	query = strings.TrimSpace(query)
	if query == "" {
		return 0
	}
	normalizedPath := strings.ToLower(path)
	normalizedContent := strings.ToLower(content)
	normalizedQuery := strings.ToLower(query)
	score := 0.0
	if strings.Contains(normalizedContent, normalizedQuery) {
		score += 12
	}
	if strings.Contains(normalizedPath, normalizedQuery) {
		score += 5
	}
	for _, token := range memorySearchTokens(normalizedQuery) {
		if token == "" {
			continue
		}
		if strings.Contains(normalizedPath, token) {
			score += 3
		}
		count := strings.Count(normalizedContent, token)
		if count > 8 {
			count = 8
		}
		score += float64(count)
	}
	return score
}

func memorySearchTokens(query string) []string {
	matches := memorySearchTokenPattern.FindAllString(query, -1)
	out := make([]string, 0, len(matches))
	for _, match := range matches {
		match = strings.TrimSpace(match)
		if utf8.RuneCountInString(match) <= 1 {
			continue
		}
		if memorySearchAllHan(match) {
			out = append(out, memorySearchHanWindows(match)...)
			continue
		}
		out = append(out, match)
	}
	return out
}

func memorySearchAllHan(text string) bool {
	for _, char := range text {
		if !unicode.Is(unicode.Han, char) {
			return false
		}
	}
	return text != ""
}

func memorySearchHanWindows(text string) []string {
	runes := []rune(text)
	out := make([]string, 0, len(runes))
	if len(runes) <= 8 {
		out = append(out, string(runes))
	}
	for index := 0; index+1 < len(runes); index++ {
		out = append(out, string(runes[index:index+2]))
	}
	return compactStringList(out)
}

func memorySearchSnippet(query string, content string) string {
	lines := strings.Split(content, "\n")
	tokens := memorySearchTokens(strings.ToLower(query))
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

func renderMemorySearchResults(query string, results []memorySearchResult) string {
	if len(results) == 0 {
		return "没有搜索到相关记忆。"
	}
	lines := []string{fmt.Sprintf("记忆搜索结果：%q", query)}
	for _, result := range results {
		lines = append(lines,
			fmt.Sprintf("- path: %s", result.Path),
			fmt.Sprintf("  score: %.2f", result.Score),
			fmt.Sprintf("  snippet: %q", result.Snippet),
		)
	}
	return strings.Join(lines, "\n")
}
