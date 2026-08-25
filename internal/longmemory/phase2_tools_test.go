package longmemory

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"nocode_go/internal/domain"
	"nocode_go/internal/tools"
)

func TestPhase2ToolsOnlyModifyPublishedArtifacts(t *testing.T) {
	workspace := t.TempDir()
	writeTool := phase2Tools()[3]
	for _, testCase := range []struct {
		path    string
		allowed bool
	}{
		{path: "MEMORY.md", allowed: true},
		{path: "memory_summary.md", allowed: true},
		{path: "skills/release/SKILL.md", allowed: true},
		{path: "raw_memories.md", allowed: false},
		{path: "rollout_summaries/rollout-a.md", allowed: false},
		{path: "phase2_workspace_diff.md", allowed: false},
		{path: "../outside.md", allowed: false},
	} {
		t.Run(testCase.path, func(t *testing.T) {
			_, err := writeTool.Execute(context.Background(), tools.Execution{
				WorkspacePath: workspace,
				Call: domain.ToolCall{ID: "call", Name: "write", Arguments: map[string]any{
					"file_path": testCase.path,
					"content":   "test",
				}},
			})
			if testCase.allowed && err != nil {
				t.Fatalf("允许路径写入失败: %v", err)
			}
			if !testCase.allowed && err == nil {
				t.Fatal("受保护输入不应允许修改")
			}
		})
	}
	if data, err := os.ReadFile(filepath.Join(workspace, "MEMORY.md")); err != nil || string(data) != "test" {
		t.Fatalf("发布产物没有写入: data=%q err=%v", data, err)
	}
}

func TestPhase2ToolsDoNotExposeBashOrNetwork(t *testing.T) {
	names := map[string]bool{}
	for _, tool := range phase2Tools() {
		names[tool.Spec().Name] = true
	}
	for _, forbidden := range []string{"bash", "web_search", "mcp", "spawn_agent", "collaboration"} {
		if names[forbidden] {
			t.Fatalf("Phase 2 暴露了禁止工具 %q", forbidden)
		}
	}
	for _, required := range []string{"read", "grep", "glob", "write", "edit"} {
		if !names[required] {
			t.Fatalf("Phase 2 缺少工具 %q", required)
		}
	}
}
