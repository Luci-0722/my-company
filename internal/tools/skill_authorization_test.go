package tools

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"nocode_go/internal/domain"
)

func TestInvokeSkillRejectsSkillOutsideAgentAuthorization(t *testing.T) {
	workspace := t.TempDir()
	skillDir := filepath.Join(workspace, ".nocode", "skills", "secret")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("---\nname: secret\ndescription: secret\n---\n# Secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := (InvokeSkillTool{}).Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		AgentConfig:   domain.AgentConfig{ID: "employee-1", Toolbox: domain.AgentToolboxConfig{Skills: []string{"allowed"}}},
		Call:          domain.ToolCall{ID: "call-1", Name: "invoke_skill", Arguments: map[string]any{"skill_name": "secret"}},
	})
	if err == nil {
		t.Fatal("未授权 Skill 不应被直接调用")
	}
}
