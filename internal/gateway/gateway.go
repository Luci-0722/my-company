package gateway

import (
	"context"
	"fmt"
	"sort"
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
	runID, err := s.deliverToAgent(ctx, conversation, targetAgentID, message, reasoningEffort, toolPermissionMode, true)
	if err != nil {
		return UserMessageResult{}, err
	}
	return UserMessageResult{Message: message, RunID: runID}, nil
}

// DeliverAgentMessage 将一个 Agent 的消息投递给同会话内的另一个 Agent。
func (s *Service) DeliverAgentMessage(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, targetAgentID string, content string, metadata map[string]any, toolPermissionMode string) (domain.ID, domain.ID, error) {
	if s == nil || s.Store == nil {
		return "", "", fmt.Errorf("missing conversation gateway")
	}
	targetAgentID = strings.TrimSpace(targetAgentID)
	content = strings.TrimSpace(content)
	if targetAgentID == "" {
		return "", "", fmt.Errorf("target_agent_id is required")
	}
	if content == "" {
		return "", "", fmt.Errorf("content is required")
	}
	conversation, err := s.Store.GetConversation(ctx, conversationID)
	if err != nil {
		return "", "", err
	}
	target, ok := findConversationAgent(conversation.Agents, targetAgentID)
	if !ok {
		return "", "", fmt.Errorf("Agent %s is not in the current discussion", targetAgentID)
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
		Text: renderAgentMessageNotice(sourceName, fromAgent.ID, message.ID, metadata),
	}}
	noticeContent := message.Content[0].Text
	if err := s.publishAgentMessageDelivered(ctx, conversation.ID, sourceRunID, fromAgent, target, message.ID, content, noticeContent, metadata); err != nil {
		return "", "", err
	}
	runID, err := s.deliverToAgent(ctx, conversation, target.ID, message, "", toolPermissionMode, agentMessageNeedsRun(metadata))
	if err != nil {
		return "", "", err
	}
	return message.ID, runID, nil
}

func (s *Service) deliverToAgent(ctx context.Context, conversation domain.Conversation, agentID string, message domain.Message, reasoningEffort string, toolPermissionMode string, startRun bool) (domain.ID, error) {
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
	if !startRun || s.Runtime == nil {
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

func agentMessageNeedsRun(metadata map[string]any) bool {
	value, ok := metadata["need_reply"]
	if !ok {
		return true
	}
	needReply, ok := value.(bool)
	if !ok {
		return true
	}
	return needReply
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

func (s *Service) publishAgentMessageDelivered(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, target domain.ConversationAgent, messageID domain.ID, content string, noticeContent string, metadata map[string]any) error {
	sourceName := fromAgent.Name
	if sourceName == "" {
		sourceName = fromAgent.ID
	}
	payload := map[string]any{
		"messageId":     messageID,
		"fromAgentId":   fromAgent.ID,
		"fromAgentName": sourceName,
		"toAgentId":     target.ID,
		"toAgentName":   target.Name,
		"content":       content,
		"noticeContent": noticeContent,
	}
	if len(metadata) > 0 {
		payload["metadata"] = cloneMetadata(metadata)
	}
	event := domain.Event{
		ID:             domain.NewID("evt"),
		Type:           domain.EventAgentMessageDelivered,
		RunID:          sourceRunID,
		ConversationID: conversationID,
		Payload:        payload,
		CreatedAt:      time.Now().UTC(),
	}
	if err := s.Store.AppendEvent(ctx, event); err != nil {
		return err
	}
	if s.Events != nil {
		return s.Events.Publish(ctx, event)
	}
	return nil
}

func renderAgentMessageNotice(sourceName string, fromAgentID string, messageID domain.ID, metadata map[string]any) string {
	notice := fmt.Sprintf("<system message> 收到来自 %q 的消息。可使用工具 %q 查看消息。from_agent_id=%s message_id=%s", sourceName, "read_agent_message", fromAgentID, messageID)
	if len(metadata) == 0 {
		return notice
	}
	return notice + "\nmetadata:\n" + renderMetadataLines(metadata)
}

func renderMetadataLines(metadata map[string]any) string {
	keys := make([]string, 0, len(metadata))
	for key := range metadata {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	lines := make([]string, 0, len(keys))
	for _, key := range keys {
		lines = append(lines, fmt.Sprintf("- %s: %v", key, metadata[key]))
	}
	return strings.Join(lines, "\n")
}

func cloneMetadata(metadata map[string]any) map[string]any {
	if len(metadata) == 0 {
		return nil
	}
	out := make(map[string]any, len(metadata))
	for key, value := range metadata {
		out[key] = value
	}
	return out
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
