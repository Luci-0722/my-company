package agentbuilder

import (
	"context"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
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
			JoinedAt:    now,
		}},
		CreatedAt: now,
		UpdatedAt: now,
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
	if err := memory.CreateEmployee(ctx, domain.Employee{
		ID:             "emp-toolbox",
		AgentType:      "general",
		ParticipantID:  "general-a1b2c3",
		ConversationID: conversation.ID,
		Name:           "林舟",
		Title:          "通用工程师",
		Role:           domain.EmployeeRoleEmployee,
		Status:         domain.EmployeeStatusActive,
		ToolboxOverride: &domain.AgentToolboxConfig{
			Tools:      []string{"read", "send_message"},
			Skills:     []string{"find-skills"},
			MCPServers: []string{"github"},
		},
		CreatedAt: now,
		UpdatedAt: now,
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
