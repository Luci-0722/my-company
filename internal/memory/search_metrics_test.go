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

func TestMemorySearchMetricsCoverKeywordSemanticGovernanceAndConflict(t *testing.T) {
	workspace := t.TempDir()
	files := map[string]string{
		"facts/memory-graph.md": "# 记忆图\n\n类型：fact\n状态：active\n\n用户希望长期记忆像图一样逐层回忆。\n\n## 证据\n- [[raw:msg-graph]]\n",
		"facts/fruit.md":        "# 水果偏好\n\n类型：fact\n状态：active\n\n用户喜欢橙子。\n\n## 证据\n- [[raw:msg-orange]]\n",
		"facts/dormant.md":      "# 过期偏好\n\n类型：fact\n状态：dormant\n\n用户喜欢过期噪声。\n\n## 证据\n- [[raw:msg-old]]\n",
		"facts/conflict.md":     "# 冲突偏好\n\n类型：fact\n状态：conflicted\n\n用户曾说喜欢苹果。\n\n## 冲突\n- 和 [[facts/fruit.md]] 存在冲突。\n\n## 证据\n- [[raw:msg-conflict]]\n",
	}
	for path, content := range files {
		writeMemoryTestFile(t, filepath.Join(workspace, "memory", filepath.FromSlash(path)), content)
	}
	cases := []struct {
		name      string
		query     string
		scorer    memory.MemorySearchScorer
		want      []string
		forbidden []string
	}{
		{
			name:  "keyword recall",
			query: "长期记忆图",
			want:  []string{"facts/memory-graph.md", "category: fact", "raw_refs: [[raw:msg-graph]]"},
		},
		{
			name:  "semantic recall",
			query: "如何从模糊印象深入到具体证据",
			scorer: fixedMemorySearchScorer{scores: map[string]float64{
				"facts/memory-graph.md": 100,
				"facts/fruit.md":        1,
			}},
			want: []string{"facts/memory-graph.md"},
		},
		{
			name:      "governance filters dormant",
			query:     "用户喜欢过期噪声",
			want:      []string{"facts/fruit.md"},
			forbidden: []string{"facts/dormant.md", "[[raw:msg-old]]"},
		},
		{
			name:  "conflicted remains searchable with status",
			query: "用户曾说喜欢苹果",
			want:  []string{"facts/conflict.md", "status: conflicted", "[[raw:msg-conflict]]"},
		},
	}
	var passed int
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := (memory.MemorySearchTool{Scorer: tc.scorer}).Execute(context.Background(), tools.Execution{
				WorkspacePath: workspace,
				Call: domain.ToolCall{
					ID:        domain.NewID("search"),
					Name:      "search_memory",
					Arguments: map[string]any{"query": tc.query, "limit": 5},
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tc.want {
				if !strings.Contains(result.Content, want) {
					t.Fatalf("missing %q:\n%s", want, result.Content)
				}
			}
			for _, forbidden := range tc.forbidden {
				if strings.Contains(result.Content, forbidden) {
					t.Fatalf("forbidden %q found:\n%s", forbidden, result.Content)
				}
			}
			passed++
		})
	}
	if passed != len(cases) {
		t.Fatalf("search metric cases passed %d/%d", passed, len(cases))
	}
}
