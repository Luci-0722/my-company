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
		ID:           "explorer",
		Name:         "Explorer",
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
			DefaultAgentType: "explorer",
			AgentTypes:       []domain.TeamAgentConfig{{Type: "explorer"}},
		},
		Participants: []domain.ConversationAgent{{
			ID:          "explorer-a1b2c3",
			Type:        "explorer",
			Name:        "林舟",
			Description: "负责快速摸清项目结构。",
			JoinedAt:    now,
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}

	config, err := New(memory).Resolve(ctx, conversation, "explorer-a1b2c3")
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	for _, want := range []string{
		"# 当前 Agent 身份",
		"- 姓名：林舟",
		"- 会话内 ID：explorer-a1b2c3",
		"- Agent 类型：explorer",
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
		ID:           "explorer",
		Name:         "Explorer",
		Enabled:      true,
		SystemPrompt: "你负责探索代码。",
	}}
	if err := memory.SaveSettings(ctx, settings); err != nil {
		t.Fatalf("SaveSettings() error = %v", err)
	}
	config, err := New(memory).Resolve(ctx, domain.Conversation{
		Team: domain.ConversationTeam{DefaultAgentType: "explorer"},
	}, "explorer")
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if config.ID != "explorer" || strings.Contains(config.SystemPrompt, "# 当前 Agent 身份") {
		t.Fatalf("未匹配会话实例时不应注入身份: %#v", config)
	}
}
