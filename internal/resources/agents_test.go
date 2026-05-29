package resources

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBuiltinAgentsAvailable(t *testing.T) {
	want := map[string]bool{
		"main":         false,
		"plan":         false,
		"general":      false,
		"verification": false,
	}
	definitions, err := DiscoverAgentDefinitions(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, definition := range definitions {
		if _, ok := want[definition.ID]; ok {
			if definition.Source != "builtin" {
				t.Fatalf("%s source = %q", definition.ID, definition.Source)
			}
			want[definition.ID] = true
		}
	}
	for id, found := range want {
		if !found {
			t.Fatalf("expected builtin agent %q in %#v", id, definitions)
		}
	}
}

func TestDefaultAgentConfigsIncludeBuiltinPeerAgents(t *testing.T) {
	want := map[string]bool{
		"main":                false,
		"plan":                false,
		"verification":        false,
		"general":             false,
		"executive_assistant": false,
	}
	for _, agent := range DefaultAgentConfigs() {
		if _, ok := want[agent.ID]; ok {
			want[agent.ID] = true
		}
		if !containsString(agent.Toolbox.Tools, "*") || !containsString(agent.Toolbox.Skills, "*") || !containsString(agent.Toolbox.MCPServers, "*") {
			t.Fatalf("%s should enable all toolbox capabilities by default: %#v", agent.ID, agent.Toolbox)
		}
		if agent.ID != "main" && agent.SystemPrompt == "" {
			t.Fatalf("%s should have bundled prompt", agent.ID)
		}
	}
	for id, found := range want {
		if !found {
			t.Fatalf("expected default Agent %q", id)
		}
	}

}

func TestDefaultAgentConfigsExcludeCodingSpecialists(t *testing.T) {
	removed := map[string]bool{
		"explorer":        true,
		"general-purpose": true,
	}
	for _, agent := range DefaultAgentConfigs() {
		if removed[agent.ID] {
			t.Fatalf("coding specialist %q should not be a default built-in position", agent.ID)
		}
	}
}

func TestDefaultAgentsUseEmployeeDirectoryTool(t *testing.T) {
	for _, agent := range DefaultAgentConfigs() {
		if !containsString(agent.Toolbox.Tools, "*") {
			t.Fatalf("%s should enable all tools", agent.ID)
		}
	}
}

func TestDefaultAgentsEnableCompanyMessageTool(t *testing.T) {
	for _, agent := range DefaultAgentConfigs() {
		if !containsString(agent.Toolbox.Tools, "*") {
			t.Fatalf("%s should enable all tools", agent.ID)
		}
	}
}

func TestBuiltInTeamPositionsAutoJoinByDefault(t *testing.T) {
	teams := BuiltInTeamConfigs()
	if len(teams) == 0 {
		t.Fatal("expected built-in teams")
	}
	for _, team := range teams {
		for _, member := range team.AgentTypes {
			if !member.AutoJoin {
				t.Fatalf("内置团队岗位应该默认自动招聘: team=%s member=%#v", team.ID, member)
			}
		}
	}
}

func TestParseTeamAgentConfigsAllowsExplicitAutoJoinFalse(t *testing.T) {
	members := parseTeamAgentConfigs([]string{"type:plan;autoJoin:false"})
	if len(members) != 1 {
		t.Fatalf("members = %#v", members)
	}
	if members[0].AutoJoin {
		t.Fatalf("显式 autoJoin:false 应该保留: %#v", members[0])
	}
}

func TestFindAgentDefinitionCaseInsensitive(t *testing.T) {
	definition, ok := FindAgentDefinition(t.TempDir(), "PLAN")
	if !ok {
		t.Fatal("expected case-insensitive plan lookup")
	}
	if definition.ID != "plan" {
		t.Fatalf("definition.ID = %q", definition.ID)
	}
}

func TestBuiltinAgentsAvailableOutsideRepoWorkingDirectory(t *testing.T) {
	t.Setenv("NOCODE_BUILTIN_DIR", filepath.Join(t.TempDir(), "missing"))
	t.Chdir(t.TempDir())

	definition, ok := FindAgentDefinition(t.TempDir(), "plan")
	if !ok {
		t.Fatal("expected embedded plan definition")
	}
	if definition.Source != "builtin" {
		t.Fatalf("Source = %q, want builtin", definition.Source)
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

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
