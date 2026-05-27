package session

import (
	"context"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/agent"
	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

type noopRunner struct{}

func (noopRunner) RunAgent(ctx context.Context, runAgent *agent.Agent, input agent.RunInput) (domain.Run, error) {
	return domain.Run{}, nil
}

func TestGetAgentInjectsParticipantIdentityIntoSystemPrompt(t *testing.T) {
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
		ID:            "conv-session-agent",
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
	if err := memory.CreateConversation(ctx, conversation); err != nil {
		t.Fatalf("CreateConversation() error = %v", err)
	}

	runAgent, err := NewSessionManager(memory, noopRunner{}).GetAgent(ctx, conversation.ID, agent.Options{AgentID: "explorer-a1b2c3"})
	if err != nil {
		t.Fatalf("GetAgent() error = %v", err)
	}
	_, config, _, done := runAgent.BeginRun()
	defer done(nil)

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
