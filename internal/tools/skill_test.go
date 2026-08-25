package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nocode_go/internal/domain"
	"nocode_go/internal/resources"
)

func TestInvokeSkillTool(t *testing.T) {
	workspace := t.TempDir()
	writeToolTestFile(t, filepath.Join(workspace, ".nocode", "skills", "design", "SKILL.md"), `---
name: design
description: 设计技能
allowed-tools: [read, write]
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
	for _, want := range []string{"[skill: design]", "[Allowed tools: read, write]", "dashboard", "Use careful UI judgment."} {
		if !strings.Contains(result.Content, want) {
			t.Fatalf("result content does not contain %q: %s", want, result.Content)
		}
	}
}

func TestInvokeSkillRequiresExplicitSlashForModelDisabledSkill(t *testing.T) {
	entry := resources.SkillEntry{
		Name: "memory:scripted", UserInvocable: true, DisableModelInvocation: true,
		MarkdownContent: "显式调用后可读取。",
	}
	call := domain.ToolCall{ID: "tool-scripted", Name: "invoke_skill", Arguments: map[string]any{"skill_name": entry.Name}}
	_, err := (InvokeSkillTool{}).Execute(context.Background(), Execution{
		AgentConfig:  domain.AgentConfig{ID: "employee", Toolbox: domain.AgentToolboxConfig{Skills: []string{entry.Name}}},
		SkillEntries: []resources.SkillEntry{entry}, Call: call,
	})
	if err == nil {
		t.Fatal("禁止模型自动调用的 Skill 不应仅凭工具调用加载")
	}
	result, err := (InvokeSkillTool{}).Execute(context.Background(), Execution{
		AgentConfig:  domain.AgentConfig{ID: "employee", Toolbox: domain.AgentToolboxConfig{Skills: []string{entry.Name}}},
		SkillEntries: []resources.SkillEntry{entry}, ExplicitSkillNames: []string{entry.Name}, Call: call,
	})
	if err != nil || !strings.Contains(result.Content, "显式调用后可读取") {
		t.Fatalf("真人显式调用未加载 Skill: result=%#v err=%v", result, err)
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
