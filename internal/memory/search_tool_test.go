package memory_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"nocode_go/internal/domain"
	"nocode_go/internal/memory"
	"nocode_go/internal/tools"
)

func TestMemorySearchToolRanksMarkdownFiles(t *testing.T) {
	ctx := context.Background()
	workspace := t.TempDir()
	writeMemoryTestFile(t, filepath.Join(workspace, "memory", "facts", "user-preferences.md"), "# 用户偏好\n\n用户喜欢吃橙子。\n证据：[[raw:msg-pref]]\n")
	writeMemoryTestFile(t, filepath.Join(workspace, "memory", "topics", "project-rules.md"), "# 项目规则\n\n注释和文档使用中文。\n")
	result, err := (memory.MemorySearchTool{}).Execute(ctx, tools.Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:        "search-1",
			Name:      "search_memory",
			Arguments: map[string]any{"query": "用户喜欢吃什么水果", "limit": 2},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "facts/user-preferences.md") || !strings.Contains(result.Content, "橙子") {
		t.Fatalf("search result = %q", result.Content)
	}
	if strings.Index(result.Content, "facts/user-preferences.md") > strings.Index(result.Content, "topics/project-rules.md") && strings.Contains(result.Content, "topics/project-rules.md") {
		t.Fatalf("preference file should rank before project rules: %s", result.Content)
	}
}

func TestMemorySearchBM25PrefersRareSpecificTerm(t *testing.T) {
	ctx := context.Background()
	workspace := t.TempDir()
	writeMemoryTestFile(t, filepath.Join(workspace, "memory", "topics", "general.md"), "# 泛化偏好\n\n用户 用户 用户 喜欢 喜欢 喜欢 记录 记录。\n")
	writeMemoryTestFile(t, filepath.Join(workspace, "memory", "facts", "orange.md"), "# 橙子偏好\n\n用户喜欢吃橙子，证据：[[raw:msg-orange]]。\n")
	result, err := (memory.MemorySearchTool{}).Execute(ctx, tools.Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:        "search-bm25",
			Name:      "search_memory",
			Arguments: map[string]any{"query": "用户喜欢橙子", "limit": 2},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "facts/orange.md") {
		t.Fatalf("search result missing rare term document: %s", result.Content)
	}
	if strings.Contains(result.Content, "topics/general.md") && strings.Index(result.Content, "facts/orange.md") > strings.Index(result.Content, "topics/general.md") {
		t.Fatalf("rare term document should rank first: %s", result.Content)
	}
}

func TestMemorySearchToolReturnsCandidateMetadata(t *testing.T) {
	ctx := context.Background()
	workspace := t.TempDir()
	writeMemoryTestFile(t, filepath.Join(workspace, "memory", "facts", "memory-architecture.md"), "# 记忆架构\n\n类型：fact\n状态：active\n\n用户喜欢 Markdown 记忆图。\n\n## 证据\n- [[raw:msg-memory-graph]]\n")
	result, err := (memory.MemorySearchTool{}).Execute(ctx, tools.Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:        "search-metadata",
			Name:      "search_memory",
			Arguments: map[string]any{"query": "记忆图", "limit": 1},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"path: facts/memory-architecture.md",
		"category: fact",
		"status: active",
		"raw_refs: [[raw:msg-memory-graph]]",
	} {
		if !strings.Contains(result.Content, want) {
			t.Fatalf("search metadata missing %q:\n%s", want, result.Content)
		}
	}
}
