package resources

import (
	"os"
	"path/filepath"
	"testing"

	"nocode_go/internal/domain"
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
disabledMcpServers:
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
	if got := definition.DisabledMCPServers; len(got) != 1 || got[0] != "filesystem" {
		t.Fatalf("DisabledMCPServers = %#v", got)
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
	if len(configs) != 6 {
		t.Fatalf("len(configs) = %d", len(configs))
	}
	expected := map[string]string{
		"001": "负责人",
		"002": "设计师",
		"003": "测试工程师",
		"004": "研发工程师",
		"005": "董事长助理",
		"006": "研究员",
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
		if containsString(config.Toolbox.Tools, "recall") {
			t.Fatalf("config %q tools should not include removed recall tool: %#v", config.ID, config.Toolbox.Tools)
		}
	}
}

func TestBuiltInAgentConfigsIncludeReminderToolForTeamPositions(t *testing.T) {
	configs := BuiltInAgentConfigs()
	for _, config := range configs {
		if !containsString(config.Toolbox.Tools, "register_reminder") {
			t.Fatalf("config %q tools should include register_reminder: %#v", config.ID, config.Toolbox.Tools)
		}
	}
}

func TestBuiltInAgentConfigsUseBoardToolsByRole(t *testing.T) {
	configs := BuiltInAgentConfigs()
	for _, config := range configs {
		if config.ID == "005" {
			for _, tool := range []string{"chairman_todo_list", "company_team_task_create"} {
				if !containsString(config.Toolbox.Tools, tool) {
					t.Fatalf("秘书 %q 应包含 %s: %#v", config.ID, tool, config.Toolbox.Tools)
				}
			}
			continue
		}
		for _, tool := range []string{"chairman_todo_list", "chairman_todo_create", "chairman_todo_update", "chairman_todo_archive"} {
			if containsString(config.Toolbox.Tools, tool) {
				t.Fatalf("普通团队岗位 %q 不应包含 %s: %#v", config.ID, tool, config.Toolbox.Tools)
			}
		}
		if !containsString(config.Toolbox.Tools, "team_task_list") || !containsString(config.Toolbox.Tools, "team_task_plan_update") || !containsString(config.Toolbox.Tools, "team_task_claim") || !containsString(config.Toolbox.Tools, "team_task_submit") || !containsString(config.Toolbox.Tools, "team_task_block") {
			t.Fatalf("团队岗位 %q 缺少看板协作工具: %#v", config.ID, config.Toolbox.Tools)
		}
		if config.ID == "001" && !containsString(config.Toolbox.Tools, "team_task_accept") {
			t.Fatalf("负责人缺少看板管理工具: %#v", config.Toolbox.Tools)
		}
	}
}

func TestExecutiveAssistantIncludesTeamManagementTools(t *testing.T) {
	for _, config := range BuiltInAgentConfigs() {
		if config.ID != "005" {
			continue
		}
		if !containsString(config.Toolbox.ToolGroups, "team_management") {
			t.Fatalf("assistant tool groups = %#v", config.Toolbox.ToolGroups)
		}
		for _, name := range []string{"list_team_templates", "list_teams", "create_team", "delete_team"} {
			if !containsString(config.Toolbox.Tools, name) {
				t.Fatalf("assistant tools = %#v, want %q", config.Toolbox.Tools, name)
			}
		}
		return
	}
	t.Fatal("未找到董事长助理岗位")
}

func TestBuiltInLeaderIncludesRecruitEmployeeByDefault(t *testing.T) {
	for _, config := range BuiltInAgentConfigs() {
		if config.ID != "001" {
			continue
		}
		if !containsString(config.Toolbox.Tools, "recruit_employee") {
			t.Fatalf("leader default tools = %#v, want recruit_employee", config.Toolbox.Tools)
		}
		return
	}
	t.Fatal("未找到负责人岗位")
}

func TestReadOnlyBuiltInAgentDoesNotReceiveWriteTools(t *testing.T) {
	configs := BuiltInAgentConfigs()
	var designer domain.AgentConfig
	for _, config := range configs {
		if config.ID == "002" {
			designer = config
			break
		}
	}
	if designer.ID == "" {
		t.Fatal("designer config not found")
	}
	for _, tool := range []string{"write", "edit"} {
		if containsString(designer.Toolbox.Tools, tool) {
			t.Fatalf("designer should not receive write tool %q: %#v", tool, designer.Toolbox.Tools)
		}
	}
}

func TestBuiltInAgentConfigsDoNotEnableLocalPerceptionByDefault(t *testing.T) {
	configs := BuiltInAgentConfigs()
	for _, config := range configs {
		for _, tool := range []string{"capture_screen", "capture_camera"} {
			if containsString(config.Toolbox.Tools, tool) {
				t.Fatalf("config %q should not enable local perception tool %q by default: %#v", config.ID, tool, config.Toolbox.Tools)
			}
		}
		if containsString(config.Toolbox.ToolGroups, "local_perception") {
			t.Fatalf("config %q should not enable local perception group by default: %#v", config.ID, config.Toolbox.ToolGroups)
		}
	}
}

func TestBuiltInTeamConfigsUseBundledPositionIDs(t *testing.T) {
	configs := BuiltInTeamConfigs()
	if len(configs) != 2 {
		t.Fatalf("len(configs) = %d", len(configs))
	}
	teams := map[string]domain.TeamConfig{}
	for _, config := range configs {
		teams[config.ID] = config
	}
	dev := teams["dev"]
	if dev.ID == "" {
		t.Fatalf("dev team not found")
	}
	if dev.LeaderAgentType != "001" {
		t.Fatalf("dev LeaderAgentType = %q", dev.LeaderAgentType)
	}
	if len(dev.AgentTypes) != 5 {
		t.Fatalf("dev len(AgentTypes) = %d", len(dev.AgentTypes))
	}
	if !domain.TeamUserVisible(dev) {
		t.Fatalf("dev team should be user visible")
	}
	for index, expected := range []string{"001", "002", "003", "004", "006"} {
		if dev.AgentTypes[index].Type != expected {
			t.Fatalf("dev AgentTypes[%d].Type = %q", index, dev.AgentTypes[index].Type)
		}
		if !dev.AgentTypes[index].AutoJoin {
			t.Fatalf("dev AgentTypes[%d].AutoJoin = false", index)
		}
		wantInitialCount := 1
		if expected == "003" {
			wantInitialCount = 2
		}
		if dev.AgentTypes[index].InitialCount != wantInitialCount {
			t.Fatalf("dev AgentTypes[%d].InitialCount = %d, want %d", index, dev.AgentTypes[index].InitialCount, wantInitialCount)
		}
		if expected == "001" || expected == "006" {
			if dev.AgentTypes[index].MaxCount != 1 {
				t.Fatalf("dev AgentTypes[%d].MaxCount = %d, want 1", index, dev.AgentTypes[index].MaxCount)
			}
		}
	}
	office := teams["company_office"]
	if office.ID == "" {
		t.Fatalf("company_office team not found")
	}
	if office.Name != "董事长办公室" || office.LeaderAgentType != "005" {
		t.Fatalf("office team = %#v", office)
	}
	if domain.TeamUserVisible(office) {
		t.Fatalf("company_office team should be hidden from user-visible templates")
	}
	if len(office.AgentTypes) != 1 || office.AgentTypes[0].Type != "005" || !office.AgentTypes[0].AutoJoin || office.AgentTypes[0].InitialCount != 1 {
		t.Fatalf("office AgentTypes = %#v", office.AgentTypes)
	}
}

func TestExecutiveAssistantAgentIsHiddenFromTeamEntrances(t *testing.T) {
	configs := BuiltInAgentConfigs()
	for _, config := range configs {
		if config.ID != "005" {
			continue
		}
		if AgentVisible := domain.AgentUserVisible(config); AgentVisible {
			t.Fatalf("董事长助理不应出现在普通团队岗位入口: %#v", config)
		}
		return
	}
	t.Fatal("未找到董事长助理岗位")
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
