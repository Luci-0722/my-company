package resources

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultAgentConfigsEmpty(t *testing.T) {
	if got := DefaultAgentConfigs(); len(got) != 0 {
		t.Fatalf("默认岗位配置应该为空: %#v", got)
	}
	if got := BuiltInAgentConfigs(); len(got) != 0 {
		t.Fatalf("内置岗位配置应该为空: %#v", got)
	}
}

func TestAgentDefinitionParsesToolboxMetadata(t *testing.T) {
	workspace := t.TempDir()
	path := filepath.Join(workspace, ".nocode", "agents", "worker.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`---
name: Worker
description: 执行任务
when_not_to_use: 不适合规划任务
tools:
  - read
  - grep
skills:
  - agent-browser
  - frontend-design
mcp:
  - filesystem
---
你是 Worker。
`), 0o644); err != nil {
		t.Fatal(err)
	}

	definition, ok := FindAgentDefinition(workspace, "Worker")
	if !ok {
		t.Fatal("expected Worker definition")
	}
	if definition.WhenNotToUse != "不适合规划任务" {
		t.Fatalf("WhenNotToUse = %q", definition.WhenNotToUse)
	}
	if got := definition.Tools; len(got) != 2 || got[0] != "read" || got[1] != "grep" {
		t.Fatalf("Tools = %#v", got)
	}
	if got := definition.Skills; len(got) != 2 || got[0] != "agent-browser" || got[1] != "frontend-design" {
		t.Fatalf("Skills = %#v", got)
	}
	if got := definition.MCPServers; len(got) != 1 || got[0] != "filesystem" {
		t.Fatalf("MCPServers = %#v", got)
	}
}

func TestFindAgentDefinitionCaseInsensitiveForProjectPosition(t *testing.T) {
	workspace := t.TempDir()
	path := filepath.Join(workspace, ".nocode", "agents", "worker.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`---
name: Worker
description: 执行任务
---
你是 Worker。
`), 0o644); err != nil {
		t.Fatal(err)
	}

	definition, ok := FindAgentDefinition(workspace, "worker")
	if !ok {
		t.Fatal("expected case-insensitive project position lookup")
	}
	if definition.ID != "Worker" {
		t.Fatalf("definition.ID = %q", definition.ID)
	}
}
