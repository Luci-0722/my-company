package agentbuilder

import (
	"context"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
	"nocode_go/internal/toolcatalog"
)

func TestResolveInjectsParticipantIdentityIntoSystemPrompt(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	settings := domain.DefaultSettings()
	settings.Agents.Items = []domain.AgentConfig{{
		ID:           "general",
		Name:         "通用工程师",
		Description:  "探索型 Agent",
		Enabled:      true,
		SystemPrompt: "你负责探索代码。",
	}}
	if err := memory.SaveSettings(ctx, settings); err != nil {
		t.Fatalf("SaveSettings() error = %v", err)
	}
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:            "conv-agent-builder",
		WorkspacePath: t.TempDir(),
		Team: domain.ConversationTeam{
			LeaderAgentType: "general",
			AgentTypes:      []domain.TeamAgentConfig{{Type: "general"}},
		},
		Participants: []domain.ConversationAgent{{
			ID:          "general-a1b2c3",
			Type:        "general",
			Name:        "林舟",
			Description: "负责快速摸清项目结构。",
			EmployeeID:  "emp-general",
			JoinedAt:    now,
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := memory.CreateEmployee(ctx, domain.Employee{
		ID:             "emp-general",
		AgentType:      "general",
		RuntimeConfig:  runtimeConfig(settings.Agents.Items[0]),
		ParticipantID:  "general-a1b2c3",
		ConversationID: conversation.ID,
		Name:           "林舟",
		Title:          "通用工程师",
		Role:           domain.EmployeeRoleEmployee,
		Status:         domain.EmployeeStatusActive,
		CreatedAt:      now,
		UpdatedAt:      now,
	}); err != nil {
		t.Fatalf("CreateEmployee() error = %v", err)
	}

	config, err := New(memory).Resolve(ctx, conversation, "general-a1b2c3")
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	for _, want := range []string{
		"# 当前 Agent 身份",
		"- 姓名：林舟",
		"- 会话内 ID：general-a1b2c3",
		"- Agent 类型：general",
		"- 介绍：负责快速摸清项目结构。",
		"你负责探索代码。",
	} {
		if !strings.Contains(config.SystemPrompt, want) {
			t.Fatalf("注入后的系统提示词缺少 %q:\n%s", want, config.SystemPrompt)
		}
	}
	if strings.Index(config.SystemPrompt, "# 当前 Agent 身份") > strings.Index(config.SystemPrompt, "你负责探索代码。") {
		t.Fatalf("身份注入应位于基础提示词之前:\n%s", config.SystemPrompt)
	}
}

func TestResolveKeepsBaseConfigWhenNoParticipantMatches(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	settings := domain.DefaultSettings()
	settings.Agents.Items = []domain.AgentConfig{{
		ID:           "general",
		Name:         "通用工程师",
		Enabled:      true,
		SystemPrompt: "你负责探索代码。",
	}}
	if err := memory.SaveSettings(ctx, settings); err != nil {
		t.Fatalf("SaveSettings() error = %v", err)
	}
	config, err := New(memory).Resolve(ctx, domain.Conversation{
		Team: domain.ConversationTeam{LeaderAgentType: "general"},
	}, "general")
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if config.ID != "general" || strings.Contains(config.SystemPrompt, "# 当前 Agent 身份") {
		t.Fatalf("未匹配会话实例时不应注入身份: %#v", config)
	}
}

func TestResolveUsesFrozenEmployeeConfigAfterTemplateChanges(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	template := domain.AgentConfig{
		ID:           "developer",
		Name:         "研发工程师",
		Enabled:      true,
		SystemPrompt: "入职时提示词",
		ModelName:    "model/original",
		Toolbox:      domain.AgentToolboxConfig{Tools: []string{"read"}},
	}
	settings := domain.DefaultSettings()
	settings.Agents.Items = []domain.AgentConfig{template}
	if err := memory.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID: "conv-frozen-config",
		Team: domain.ConversationTeam{
			LeaderAgentType: "developer",
			AgentTypes:      []domain.TeamAgentConfig{{Type: "developer"}},
		},
		Participants: []domain.ConversationAgent{{
			ID:         "developer-a1b2c3",
			Type:       "developer",
			Name:       "林舟",
			EmployeeID: "emp-frozen",
			JoinedAt:   now,
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := memory.CreateEmployee(ctx, domain.Employee{
		ID:             "emp-frozen",
		AgentType:      "developer",
		RuntimeConfig:  runtimeConfig(template),
		ParticipantID:  "developer-a1b2c3",
		ConversationID: conversation.ID,
		Name:           "林舟",
		Title:          "研发工程师",
		Role:           domain.EmployeeRoleEmployee,
		Status:         domain.EmployeeStatusActive,
		CreatedAt:      now,
		UpdatedAt:      now,
	}); err != nil {
		t.Fatal(err)
	}
	settings.Agents.Items[0].SystemPrompt = "模板后来被修改"
	settings.Agents.Items[0].ModelName = "model/changed"
	settings.Agents.Items[0].Toolbox.Tools = []string{"write"}
	if err := memory.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}

	config, err := New(memory).Resolve(ctx, conversation, "developer-a1b2c3")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(config.SystemPrompt, "入职时提示词") || strings.Contains(config.SystemPrompt, "模板后来被修改") {
		t.Fatalf("system prompt = %q", config.SystemPrompt)
	}
	if config.ModelName != "model/original" || strings.Join(config.Toolbox.Tools, ",") != "read" {
		t.Fatalf("config should remain frozen: %#v", config)
	}
}

func TestResolvePreservesAssistantToolboxConfiguration(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:   "conv-company",
		Kind: domain.ConversationKindCompany,
		Participants: []domain.ConversationAgent{{
			ID: "assistant", Type: "005", Name: "林知夏", EmployeeID: "emp-assistant", Role: domain.EmployeeRoleExecutiveAssistant,
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := memory.CreateEmployee(ctx, domain.Employee{
		ID: "emp-assistant", AgentType: "005", ParticipantID: "assistant", ConversationID: conversation.ID,
		Name: "林知夏", Role: domain.EmployeeRoleExecutiveAssistant, Status: domain.EmployeeStatusActive,
		RuntimeConfig: &domain.EmployeeRuntimeConfig{
			SystemPrompt: "旧提示：你不能创建团队。",
			Toolbox: domain.AgentToolboxConfig{
				Tools:         []string{"read"},
				DisabledTools: []string{"create_team"},
			},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	config, err := New(memory).Resolve(ctx, conversation, "assistant")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(config.Toolbox.Tools, ","); got != "read" {
		t.Fatalf("tools = %q, want saved assistant configuration", got)
	}
	if got := strings.Join(config.Toolbox.DisabledTools, ","); got != "create_team" {
		t.Fatalf("disabled tools = %q, want saved assistant configuration", got)
	}
	assertToolboxContains(t, config.Toolbox,
		"team_task_list", "team_task_read", "team_task_work_action",
		"company_team_task_create", "company_team_task_action",
	)
	assertToolboxExcludes(t, config.Toolbox, "team_task_manage_create", "team_task_manage_action")
	if strings.Contains(config.SystemPrompt, "# 当前团队管理能力") {
		t.Fatalf("system prompt should not inject role capabilities: %q", config.SystemPrompt)
	}
}

func TestResolvePreservesTeamLeaderRecruitToolDisable(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID: "conv-team",
		Participants: []domain.ConversationAgent{{
			ID: "leader", Type: "001", Name: "林舟", EmployeeID: "emp-leader", Role: domain.EmployeeRoleTeamLeader,
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := memory.CreateEmployee(ctx, domain.Employee{
		ID: "emp-leader", AgentType: "001", ParticipantID: "leader", ConversationID: conversation.ID,
		Name: "林舟", Role: domain.EmployeeRoleTeamLeader, Status: domain.EmployeeStatusActive,
		RuntimeConfig: &domain.EmployeeRuntimeConfig{Toolbox: domain.AgentToolboxConfig{
			ToolGroups:    []string{"team"},
			DisabledTools: []string{"recruit_employee"},
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	config, err := New(memory).Resolve(ctx, conversation, "leader")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(config.Toolbox.DisabledTools, ","); got != "recruit_employee" {
		t.Fatalf("disabled tools = %q, want saved leader configuration", got)
	}
}

func TestResolveUsesEmployeeToolboxOverride(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	settings := domain.DefaultSettings()
	settings.Agents.Items = []domain.AgentConfig{{
		ID:      "general",
		Name:    "通用工程师",
		Enabled: true,
		Toolbox: domain.AgentToolboxConfig{
			Tools:      []string{"read", "write", "shell"},
			Skills:     []string{"frontend-qa", "release-build"},
			MCPServers: []string{"github", "gmail"},
		},
	}}
	if err := memory.SaveSettings(ctx, settings); err != nil {
		t.Fatalf("SaveSettings() error = %v", err)
	}
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:            "conv-agent-builder-toolbox",
		WorkspacePath: t.TempDir(),
		Team: domain.ConversationTeam{
			LeaderAgentType: "general",
			AgentTypes:      []domain.TeamAgentConfig{{Type: "general"}},
		},
		Participants: []domain.ConversationAgent{{
			ID:         "general-a1b2c3",
			Type:       "general",
			Name:       "林舟",
			EmployeeID: "emp-toolbox",
			JoinedAt:   now,
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}
	employeeConfig := settings.Agents.Items[0]
	employeeConfig.Toolbox = domain.AgentToolboxConfig{
		Tools:      []string{"read", "send_message"},
		Skills:     []string{"find-skills"},
		MCPServers: []string{"github"},
	}
	if err := memory.CreateEmployee(ctx, domain.Employee{
		ID:             "emp-toolbox",
		AgentType:      "general",
		RuntimeConfig:  runtimeConfig(employeeConfig),
		ParticipantID:  "general-a1b2c3",
		ConversationID: conversation.ID,
		Name:           "林舟",
		Title:          "通用工程师",
		Role:           domain.EmployeeRoleEmployee,
		Status:         domain.EmployeeStatusActive,
		CreatedAt:      now,
		UpdatedAt:      now,
	}); err != nil {
		t.Fatalf("CreateEmployee() error = %v", err)
	}

	config, err := New(memory).Resolve(ctx, conversation, "general-a1b2c3")
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	if got := strings.Join(config.Toolbox.Tools, ","); got != "read,send_message" {
		t.Fatalf("tools = %q, want employee override", got)
	}
	if got := strings.Join(config.Toolbox.Skills, ","); got != "find-skills" {
		t.Fatalf("skills = %q, want employee override", got)
	}
	if got := strings.Join(config.Toolbox.MCPServers, ","); got != "github" {
		t.Fatalf("mcp servers = %q, want employee override", got)
	}
	assertToolboxContains(t, config.Toolbox, "team_task_list", "team_task_read", "team_task_work_action")
	assertToolboxExcludes(t, config.Toolbox, "team_task_manage_create", "team_task_manage_action")
}

func TestResolveRestoresMandatoryTeamBoardToolsDisabledByEmployee(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID: "conv-board-member",
		Participants: []domain.ConversationAgent{{
			ID: "member", Type: "general", Name: "林舟", EmployeeID: "emp-member", Role: domain.EmployeeRoleEmployee,
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := memory.CreateEmployee(ctx, domain.Employee{
		ID: "emp-member", AgentType: "general", ParticipantID: "member", ConversationID: conversation.ID,
		Name: "林舟", Role: domain.EmployeeRoleEmployee, Status: domain.EmployeeStatusActive,
		RuntimeConfig: &domain.EmployeeRuntimeConfig{Toolbox: domain.AgentToolboxConfig{
			Tools:         []string{"read"},
			DisabledTools: []string{"team_task_list", "team_task_read", "team_task_work_action", "write"},
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	config, err := New(memory).Resolve(ctx, conversation, "member")
	if err != nil {
		t.Fatal(err)
	}
	assertToolboxContains(t, config.Toolbox, "team_task_list", "team_task_read", "team_task_work_action")
	assertToolboxExcludes(t, config.Toolbox, "team_task_manage_create", "team_task_manage_action", "write")
	if got := strings.Join(config.Toolbox.DisabledTools, ","); got != "write" {
		t.Fatalf("disabled tools = %q, want unrelated disabled tool preserved", got)
	}
}

func TestResolveGivesTeamLeaderBoardManagementTools(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID: "conv-board-leader",
		Participants: []domain.ConversationAgent{{
			ID: "leader", Type: "main", Name: "周岚", EmployeeID: "emp-board-leader", Role: domain.EmployeeRoleTeamLeader,
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := memory.CreateEmployee(ctx, domain.Employee{
		ID: "emp-board-leader", AgentType: "main", ParticipantID: "leader", ConversationID: conversation.ID,
		Name: "周岚", Role: domain.EmployeeRoleTeamLeader, Status: domain.EmployeeStatusActive,
		RuntimeConfig: &domain.EmployeeRuntimeConfig{Toolbox: domain.AgentToolboxConfig{
			DisabledTools: []string{"team_task_manage_create", "team_task_manage_action"},
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	config, err := New(memory).Resolve(ctx, conversation, "leader")
	if err != nil {
		t.Fatal(err)
	}
	assertToolboxContains(t, config.Toolbox,
		"team_task_list", "team_task_read", "team_task_work_action",
		"team_task_manage_create", "team_task_manage_action",
	)
}

func assertToolboxContains(t *testing.T, toolbox domain.AgentToolboxConfig, names ...string) {
	t.Helper()
	enabled := map[string]bool{}
	for _, name := range toolcatalog.ExpandTools(toolcatalog.Toolbox{
		ToolGroups: toolbox.ToolGroups, Tools: toolbox.Tools, DisabledTools: toolbox.DisabledTools,
	}) {
		enabled[name] = true
	}
	for _, name := range names {
		if !enabled[name] {
			t.Errorf("toolbox should enable %q: %#v", name, toolbox)
		}
	}
}

func assertToolboxExcludes(t *testing.T, toolbox domain.AgentToolboxConfig, names ...string) {
	t.Helper()
	enabled := map[string]bool{}
	for _, name := range toolcatalog.ExpandTools(toolcatalog.Toolbox{
		ToolGroups: toolbox.ToolGroups, Tools: toolbox.Tools, DisabledTools: toolbox.DisabledTools,
	}) {
		enabled[name] = true
	}
	for _, name := range names {
		if enabled[name] {
			t.Errorf("toolbox should not enable %q: %#v", name, toolbox)
		}
	}
}

func TestResolveInjectsEmployeeGenderIntoSystemPrompt(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	settings := domain.DefaultSettings()
	settings.Agents.Items = []domain.AgentConfig{{
		ID:           "general",
		Name:         "通用工程师",
		Enabled:      true,
		SystemPrompt: "你负责实现任务。",
	}}
	if err := memory.SaveSettings(ctx, settings); err != nil {
		t.Fatalf("SaveSettings() error = %v", err)
	}
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID: "conv-agent-builder-gender",
		Team: domain.ConversationTeam{
			Name:            "开发团队",
			LeaderAgentType: "general",
			AgentTypes:      []domain.TeamAgentConfig{{Type: "general"}},
		},
		Participants: []domain.ConversationAgent{{
			ID:         "general-gender",
			Type:       "general",
			Name:       "沈岚",
			EmployeeID: "emp-gender",
			JoinedAt:   now,
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := memory.CreateEmployee(ctx, domain.Employee{
		ID:             "emp-gender",
		AgentType:      "general",
		RuntimeConfig:  runtimeConfig(settings.Agents.Items[0]),
		ParticipantID:  "general-gender",
		ConversationID: conversation.ID,
		Name:           "沈岚",
		Title:          "前端工程师",
		Role:           domain.EmployeeRoleEmployee,
		Status:         domain.EmployeeStatusActive,
		Gender:         domain.EmployeeGenderFemale,
		CreatedAt:      now,
		UpdatedAt:      now,
	}); err != nil {
		t.Fatalf("CreateEmployee() error = %v", err)
	}

	config, err := New(memory).Resolve(ctx, conversation, "general-gender")
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if !strings.Contains(config.SystemPrompt, "- 性别：女") {
		t.Fatalf("系统提示词应注入员工性别:\n%s", config.SystemPrompt)
	}
}

func TestResolveInjectsEmployeePersonalityAsIndependentPromptBlock(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	settings := domain.DefaultSettings()
	settings.Agents.Items = []domain.AgentConfig{{
		ID:           "general",
		Name:         "通用工程师",
		Enabled:      true,
		SystemPrompt: "你负责实现任务。",
	}}
	if err := memory.SaveSettings(ctx, settings); err != nil {
		t.Fatalf("SaveSettings() error = %v", err)
	}
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID: "conv-agent-builder-personality",
		Team: domain.ConversationTeam{
			Name:            "开发团队",
			LeaderAgentType: "general",
			AgentTypes:      []domain.TeamAgentConfig{{Type: "general"}},
		},
		Participants: []domain.ConversationAgent{{
			ID:         "general-personality",
			Type:       "general",
			Name:       "沈岚",
			EmployeeID: "emp-personality",
			JoinedAt:   now,
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := memory.CreateEmployee(ctx, domain.Employee{
		ID:             "emp-personality",
		AgentType:      "general",
		RuntimeConfig:  runtimeConfig(settings.Agents.Items[0]),
		ParticipantID:  "general-personality",
		ConversationID: conversation.ID,
		Name:           "沈岚",
		Title:          "前端工程师",
		Role:           domain.EmployeeRoleEmployee,
		Status:         domain.EmployeeStatusActive,
		Personality:    "直接高效，先说结论再列下一步。",
		CreatedAt:      now,
		UpdatedAt:      now,
	}); err != nil {
		t.Fatalf("CreateEmployee() error = %v", err)
	}

	config, err := New(memory).Resolve(ctx, conversation, "general-personality")
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	for _, want := range []string{
		"# 当前 Agent 身份",
		"# 性格",
		"不改变岗位职责、权限、安全边界",
		"直接高效，先说结论再列下一步。",
		"你负责实现任务。",
	} {
		if !strings.Contains(config.SystemPrompt, want) {
			t.Fatalf("系统提示词缺少 %q:\n%s", want, config.SystemPrompt)
		}
	}
	if strings.Count(config.SystemPrompt, "# 性格") != 1 {
		t.Fatalf("性格区块重复:\n%s", config.SystemPrompt)
	}
	if strings.Index(config.SystemPrompt, "# 性格") > strings.Index(config.SystemPrompt, "你负责实现任务。") {
		t.Fatalf("性格区块应位于岗位基础提示词之前:\n%s", config.SystemPrompt)
	}
}

func TestResolveSkipsEmptyEmployeePersonalityPromptBlock(t *testing.T) {
	if got := renderEmployeePersonalityPrompt(&domain.Employee{}); got != "" {
		t.Fatalf("空性格不应生成提示词区块: %q", got)
	}
}

func runtimeConfig(config domain.AgentConfig) *domain.EmployeeRuntimeConfig {
	runtimeConfig := domain.RuntimeConfigFromAgentConfig(config)
	return &runtimeConfig
}
