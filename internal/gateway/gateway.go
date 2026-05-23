package gateway

import (
	"context"
	"fmt"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

// Service 是会话内消息网关，统一处理用户消息和 Agent 间消息投递。
type Service struct {
	Store   store.Store
	Events  events.Publisher
	Inbox   runtime.AgentInbox
	Runtime *runtime.Runtime
}

// AgentMessageResult 描述 Agent 间消息的投递结果。
type AgentMessageResult struct {
	MessageID domain.ID
	RunID     domain.ID
}

// UserMessageResult 描述用户消息的投递结果。
type UserMessageResult struct {
	Message domain.Message
	RunID   domain.ID
}

// DeliverUserMessage 将用户消息投递给会话内指定 Agent。
func (s *Service) DeliverUserMessage(ctx context.Context, conversationID domain.ID, targetAgentID string, content []domain.ContentBlock, reasoningEffort string, toolPermissionMode string) (UserMessageResult, error) {
	if s == nil || s.Store == nil {
		return UserMessageResult{}, fmt.Errorf("missing conversation gateway")
	}
	targetAgentID = strings.TrimSpace(targetAgentID)
	if targetAgentID == "" {
		return UserMessageResult{}, fmt.Errorf("target_agent_id is required")
	}
	conversation, err := s.Store.GetConversation(ctx, conversationID)
	if err != nil {
		return UserMessageResult{}, err
	}
	if _, ok := findConversationAgent(conversation.Agents, targetAgentID); !ok {
		return UserMessageResult{}, fmt.Errorf("Agent %s is not in the current discussion", targetAgentID)
	}
	message := domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: conversation.ID,
		AgentID:        targetAgentID,
		Role:           domain.RoleUser,
		Content:        content,
		CreatedAt:      time.Now().UTC(),
	}
	runID, err := s.deliverToAgent(ctx, conversation, targetAgentID, message, reasoningEffort, toolPermissionMode)
	if err != nil {
		return UserMessageResult{}, err
	}
	return UserMessageResult{Message: message, RunID: runID}, nil
}

// DeliverAgentMessage 将一个 Agent 的消息投递给同会话内的另一个 Agent。
func (s *Service) DeliverAgentMessage(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, targetAgentID string, content string) (AgentMessageResult, error) {
	if s == nil || s.Store == nil {
		return AgentMessageResult{}, fmt.Errorf("missing conversation gateway")
	}
	targetAgentID = strings.TrimSpace(targetAgentID)
	content = strings.TrimSpace(content)
	if targetAgentID == "" {
		return AgentMessageResult{}, fmt.Errorf("target_agent_id is required")
	}
	if content == "" {
		return AgentMessageResult{}, fmt.Errorf("content is required")
	}
	conversation, err := s.Store.GetConversation(ctx, conversationID)
	if err != nil {
		return AgentMessageResult{}, err
	}
	target, ok := findConversationAgent(conversation.Agents, targetAgentID)
	if !ok {
		return AgentMessageResult{}, fmt.Errorf("Agent %s is not in the current discussion", targetAgentID)
	}
	sourceName := fromAgent.Name
	if sourceName == "" {
		sourceName = fromAgent.ID
	}
	message := domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: conversation.ID,
		AgentID:        target.ID,
		Role:           domain.RoleUser,
		RunID:          sourceRunID,
		CreatedAt:      time.Now().UTC(),
	}
	message.Content = []domain.ContentBlock{{
		Type: domain.ContentText,
		Text: fmt.Sprintf("<system message> 收到来自 %q 的消息。可使用工具 %q 查看消息。from_agent_id=%s message_id=%s", sourceName, "read_agent_message", fromAgent.ID, message.ID),
	}}
	if err := s.publishAgentMessageDelivered(ctx, conversation.ID, sourceRunID, fromAgent, target, message.ID, content); err != nil {
		return AgentMessageResult{}, err
	}
	runID, err := s.deliverToAgent(ctx, conversation, target.ID, message, "", "")
	if err != nil {
		return AgentMessageResult{}, err
	}
	return AgentMessageResult{MessageID: message.ID, RunID: runID}, nil
}

func (s *Service) deliverToAgent(ctx context.Context, conversation domain.Conversation, agentID string, message domain.Message, reasoningEffort string, toolPermissionMode string) (domain.ID, error) {
	if s.agentIsRunning(ctx, conversation.ID, agentID) {
		if s.Inbox == nil {
			return "", fmt.Errorf("missing agent inbox")
		}
		s.Inbox.Add(message)
		return "", nil
	}
	if err := s.Store.AddMessage(ctx, message); err != nil {
		return "", err
	}
	if s.Runtime == nil {
		return "", nil
	}
	runID := domain.NewID("run")
	go func() {
		_, _ = s.Runtime.Run(context.Background(), runtime.RunInput{
			RunID:              runID,
			ConversationID:     conversation.ID,
			AgentID:            domain.ID(agentID),
			MessageID:          message.ID,
			ReasoningEffort:    reasoningEffort,
			ToolPermissionMode: toolPermissionMode,
		})
	}()
	return runID, nil
}

func (s *Service) agentIsRunning(ctx context.Context, conversationID domain.ID, agentID string) bool {
	runs, err := s.Store.ListRunsByConversation(ctx, conversationID)
	if err != nil {
		return false
	}
	for _, run := range runs {
		if run.AgentID != agentID {
			continue
		}
		switch run.Status {
		case domain.RunCompleted, domain.RunCancelled, domain.RunFailed:
			continue
		default:
			return true
		}
	}
	return false
}

func (s *Service) publishAgentMessageDelivered(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, target domain.ConversationAgent, messageID domain.ID, content string) error {
	sourceName := fromAgent.Name
	if sourceName == "" {
		sourceName = fromAgent.ID
	}
	event := domain.Event{
		ID:             domain.NewID("evt"),
		Type:           domain.EventAgentMessageDelivered,
		RunID:          sourceRunID,
		ConversationID: conversationID,
		Payload: map[string]any{
			"messageId":     messageID,
			"fromAgentId":   fromAgent.ID,
			"fromAgentName": sourceName,
			"toAgentId":     target.ID,
			"toAgentName":   target.Name,
			"content":       content,
		},
		CreatedAt: time.Now().UTC(),
	}
	if err := s.Store.AppendEvent(ctx, event); err != nil {
		return err
	}
	if s.Events != nil {
		return s.Events.Publish(ctx, event)
	}
	return nil
}

func findConversationAgent(agents []domain.ConversationAgent, id string) (domain.ConversationAgent, bool) {
	id = strings.TrimSpace(id)
	for _, agent := range agents {
		if agent.ID == id {
			return agent, true
		}
	}
	return domain.ConversationAgent{}, false
}
