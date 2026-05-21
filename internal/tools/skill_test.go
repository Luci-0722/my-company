package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nocode_go/internal/domain"
)

func TestInvokeSkillTool(t *testing.T) {
	workspace := t.TempDir()
	writeToolTestFile(t, filepath.Join(workspace, ".nocode", "skills", "design", "SKILL.md"), `---
name: design
description: 设计技能
allowed-tools: [read_file, list_dir]
---
# Design Skill

Use careful UI judgment.
`)
	tool := InvokeSkillTool{}
	result, err := tool.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:        "tool-1",
			Name:      "invoke_skill",
			Arguments: map[string]any{"skill_name": "design", "skill_args": "dashboard"},
		},
	})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	for _, want := range []string{"[skill: design]", "[Allowed tools: read_file, list_dir]", "dashboard", "Use careful UI judgment."} {
		if !strings.Contains(result.Content, want) {
			t.Fatalf("result content does not contain %q: %s", want, result.Content)
		}
	}
}

func writeToolTestFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
}
