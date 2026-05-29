package resources

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAgentDefinitionParsesToolboxMetadata(t *testing.T) {
	workspace := t.TempDir()
	path := filepath.Join(workspace, ".nocode", "agents", "worker.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`---
id: 101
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

	definition, ok := FindAgentDefinition(workspace, "101")
	if !ok {
		t.Fatal("expected Worker definition")
	}
	if definition.Name != "Worker" {
		t.Fatalf("Name = %q", definition.Name)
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
id: 101
name: Worker
description: 执行任务
---
你是 Worker。
`), 0o644); err != nil {
		t.Fatal(err)
	}

	definition, ok := FindAgentDefinition(workspace, "101")
	if !ok {
		t.Fatal("expected case-insensitive project position lookup")
	}
	if definition.ID != "101" {
		t.Fatalf("definition.ID = %q", definition.ID)
	}
}

func TestBuiltInAgentConfigsComeFromBundledResources(t *testing.T) {
	configs := BuiltInAgentConfigs()
	if len(configs) != 5 {
		t.Fatalf("len(configs) = %d", len(configs))
	}
	expected := map[string]string{
		"001": "负责人",
		"002": "设计师",
		"003": "测试工程师",
		"004": "通用工程师",
		"005": "董事长助理",
	}
	for _, config := range configs {
		if config.Name != expected[config.ID] {
			t.Fatalf("config %q name = %q", config.ID, config.Name)
		}
		if !config.BuiltIn {
			t.Fatalf("config %q should be built-in", config.ID)
		}
		if config.BuiltInKey != config.ID {
			t.Fatalf("config %q BuiltInKey = %q", config.ID, config.BuiltInKey)
		}
	}
}

func TestBuiltInTeamConfigsUseBundledPositionIDs(t *testing.T) {
	configs := BuiltInTeamConfigs()
	if len(configs) != 1 {
		t.Fatalf("len(configs) = %d", len(configs))
	}
	team := configs[0]
	if team.ID != "dev" {
		t.Fatalf("team.ID = %q", team.ID)
	}
	if team.LeaderAgentType != "001" {
		t.Fatalf("LeaderAgentType = %q", team.LeaderAgentType)
	}
	if len(team.AgentTypes) != 4 {
		t.Fatalf("len(AgentTypes) = %d", len(team.AgentTypes))
	}
	for index, expected := range []string{"001", "002", "003", "004"} {
		if team.AgentTypes[index].Type != expected {
			t.Fatalf("AgentTypes[%d].Type = %q", index, team.AgentTypes[index].Type)
		}
		if !team.AgentTypes[index].AutoJoin {
			t.Fatalf("AgentTypes[%d].AutoJoin = false", index)
		}
	}
}
