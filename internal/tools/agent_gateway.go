package tools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"nocode_go/internal/agentmanager"
	"nocode_go/internal/domain"
)

const (
	// InviteAgentToolName 是把 Agent 拉入当前讨论组的工具名。
	InviteAgentToolName = "invite_agent"
	// ListAgentsToolName 是查看当前启用平级 Agent 的工具名。
	ListAgentsToolName = "list_agents"
	// SendAgentMessageToolName 是向另一个 Agent 投递消息通知的工具名。
	SendAgentMessageToolName = "send_message_to_agent"
	// ReadAgentMessageToolName 是读取投递消息正文的工具名。
	ReadAgentMessageToolName = "read_agent_message"
)

// InviteAgentTool 把一个全局 Agent 配置实例化到当前会话讨论组。
type InviteAgentTool struct{}

// Spec 返回工具规格。
func (InviteAgentTool) Spec() Spec {
	return Spec{
		Name:           InviteAgentToolName,
		Description:    "把一个 Agent 拉入当前讨论组。传入 agent_type 后返回该 Agent 实例的 id、类型和介绍。",
		PermissionMode: PermissionNone,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"agent_type": map[string]any{"type": "string", "description": "要邀请的 Agent 类型，也就是设置里的 Agent ID，例如 explorer、plan、verification。"},
			},
			"required": []string{"agent_type"},
		},
	}
}

// Execute 执行工具。
func (InviteAgentTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	agentType := strings.TrimSpace(stringArgAny(exec.Call.Arguments, "agent_type", "agentType", "type", "agent_id", "agentId"))
	if agentType == "" {
		return domain.ToolResult{}, fmt.Errorf("agent_type is required")
	}
	conversation, err := exec.Store.GetConversation(ctx, exec.Conversation.ID)
	if err != nil {
		return domain.ToolResult{}, err
	}
	conversation, err = ensureConversationAgents(ctx, exec, conversation)
	if err != nil {
		return domain.ToolResult{}, err
	}
	config, err := agentmanager.New(exec.Store).FindEnabled(ctx, agentType)
	if err != nil {
		return domain.ToolResult{}, fmt.Errorf("unknown Agent type: %s", agentType)
	}
	participant := conversationAgentFromConfig(config, time.Now().UTC())
	conversation.Agents = append(conversation.Agents, participant)
	if err := exec.Store.UpdateConversation(ctx, conversation); err != nil {
		return domain.ToolResult{}, err
	}
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: renderInvitedAgent(participant, false)}, nil
}

// ListAgentsTool 列出当前讨论组里已经被邀请的 Agent 实例。
type ListAgentsTool struct{}

// Spec 返回工具规格。
func (ListAgentsTool) Spec() Spec {
	return Spec{
		Name:           ListAgentsToolName,
		Description:    "列出当前讨论组里已经被邀请的 Agent 实例，包含实例 ID、类型、名称和描述。给其他 Agent 发消息前先用它确认目标实例 ID。",
		PermissionMode: PermissionNone,
		Parameters: map[string]any{
			"type":       "object",
			"properties": map[string]any{},
		},
	}
}

// Execute 执行工具。
func (ListAgentsTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	conversation, err := exec.Store.GetConversation(ctx, exec.Conversation.ID)
	if err != nil {
		return domain.ToolResult{}, err
	}
	conversation, err = ensureConversationAgents(ctx, exec, conversation)
	if err != nil {
		return domain.ToolResult{}, err
	}
	if len(conversation.Agents) == 0 {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "当前讨论组里没有 Agent。"}, nil
	}
	lines := make([]string, 0, len(conversation.Agents))
	for _, agent := range conversation.Agents {
		description := strings.TrimSpace(agent.Description)
		if description != "" {
			lines = append(lines, fmt.Sprintf("- id=%s; type=%s; name=%s; description=%s", agent.ID, agent.Type, agent.Name, description))
		} else {
			lines = append(lines, fmt.Sprintf("- id=%s; type=%s; name=%s", agent.ID, agent.Type, agent.Name))
		}
	}
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: strings.Join(lines, "\n")}, nil
}

// SendAgentMessageTool 向同一会话中的另一个 Agent 投递消息通知。
type SendAgentMessageTool struct{}

// Spec 返回工具规格。
func (SendAgentMessageTool) Spec() Spec {
	return Spec{
		Name:           SendAgentMessageToolName,
		Description:    "通过 MessageGateway 给同一会话中的另一个平级 Agent 发送异步消息通知。",
		PermissionMode: PermissionNone,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"target_agent_id": map[string]any{"type": "string", "description": "目标 Agent ID。"},
				"content":         map[string]any{"type": "string", "description": "要发送的消息正文。"},
			},
			"required": []string{"target_agent_id", "content"},
		},
	}
}

// Execute 执行工具。
func (SendAgentMessageTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	targetAgentID := strings.TrimSpace(stringArgAny(exec.Call.Arguments, "target_agent_id", "targetAgentId", "agent_id", "agentId"))
	content := strings.TrimSpace(stringArgAny(exec.Call.Arguments, "content", "message"))
	if targetAgentID == "" {
		return domain.ToolResult{}, fmt.Errorf("target_agent_id is required")
	}
	if content == "" {
		return domain.ToolResult{}, fmt.Errorf("content is required")
	}
	conversation, err := exec.Store.GetConversation(ctx, exec.Conversation.ID)
	if err != nil {
		return domain.ToolResult{}, err
	}
	conversation, err = ensureConversationAgents(ctx, exec, conversation)
	if err != nil {
		return domain.ToolResult{}, err
	}
	targetAgent, ok := findConversationAgent(conversation.Agents, targetAgentID)
	if !ok {
		return domain.ToolResult{}, fmt.Errorf("Agent %s is not in the current discussion; use %s first", targetAgentID, InviteAgentToolName)
	}
	targetName := targetAgent.Name
	sourceName := exec.AgentConfig.Name
	if sourceName == "" {
		sourceName = exec.AgentConfig.ID
	}
	message := domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: exec.Conversation.ID,
		AgentID:        targetAgent.ID,
		Role:           domain.RoleSystem,
		RunID:          exec.RunID,
		CreatedAt:      time.Now().UTC(),
	}
	notice := fmt.Sprintf("收到来自 %q 的消息。可使用工具 %q 查看消息。message_id=%s", sourceName, ReadAgentMessageToolName, message.ID)
	message.Content = textContent(notice)
	if err := exec.Store.AddMessage(ctx, message); err != nil {
		return domain.ToolResult{}, err
	}
	if exec.PublishEvent != nil {
		if err := exec.PublishEvent(ctx, domain.EventAgentMessageDelivered, exec.RunID, map[string]any{
			"messageId":     message.ID,
			"fromAgentId":   exec.AgentConfig.ID,
			"fromAgentName": sourceName,
			"toAgentId":     targetAgent.ID,
			"toAgentName":   targetName,
			"content":       content,
		}); err != nil {
			return domain.ToolResult{}, err
		}
	}
	startedRunID := domain.ID("")
	if exec.StartAgentRun != nil {
		runID, err := exec.StartAgentRun(ctx, exec.Conversation.ID, domain.ID(targetAgent.ID), message.ID)
		if err != nil {
			return domain.ToolResult{}, err
		}
		startedRunID = runID
	}
	summary := fmt.Sprintf("已发送给 %s，message_id=%s", targetName, message.ID)
	if startedRunID != "" {
		summary = fmt.Sprintf("%s，run_id=%s", summary, startedRunID)
	}
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: summary}, nil
}

// ReadAgentMessageTool 读取 MessageGateway 投递给当前 Agent 的完整消息。
type ReadAgentMessageTool struct{}

// Spec 返回工具规格。
func (ReadAgentMessageTool) Spec() Spec {
	return Spec{
		Name:           ReadAgentMessageToolName,
		Description:    "读取 MessageGateway 投递给当前 Agent 的完整消息。",
		PermissionMode: PermissionNone,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"message_id": map[string]any{"type": "string", "description": "系统通知中的 message_id。"},
			},
			"required": []string{"message_id"},
		},
	}
}

// Execute 执行工具。
func (ReadAgentMessageTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	messageID := strings.TrimSpace(stringArgAny(exec.Call.Arguments, "message_id", "messageId"))
	if messageID == "" {
		return domain.ToolResult{}, fmt.Errorf("message_id is required")
	}
	runs, err := exec.Store.ListRunsByConversation(ctx, exec.Conversation.ID)
	if err != nil {
		return domain.ToolResult{}, err
	}
	for _, run := range runs {
		events, err := exec.Store.ListRunEvents(ctx, run.ID)
		if err != nil {
			return domain.ToolResult{}, err
		}
		for _, event := range events {
			if event.Type != domain.EventAgentMessageDelivered {
				continue
			}
			payload, ok := event.Payload.(map[string]any)
			if !ok || fmt.Sprint(payload["messageId"]) != messageID || fmt.Sprint(payload["toAgentId"]) != exec.AgentConfig.ID {
				continue
			}
			return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: fmt.Sprint(payload["content"])}, nil
		}
	}
	return domain.ToolResult{}, fmt.Errorf("message %s not found for Agent %s", messageID, exec.AgentConfig.ID)
}

func stringArgAny(values map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := values[key]; ok {
			return fmt.Sprint(value)
		}
	}
	return ""
}

func textContent(text string) []domain.ContentBlock {
	if text == "" {
		return nil
	}
	return []domain.ContentBlock{{Type: domain.ContentText, Text: text}}
}

func ensureConversationAgents(ctx context.Context, exec Execution, conversation domain.Conversation) (domain.Conversation, error) {
	if len(conversation.Agents) > 0 {
		return conversation, nil
	}
	config, err := agentmanager.New(exec.Store).FindEnabled(ctx, conversation.DefaultAgentID)
	if err != nil {
		return conversation, err
	}
	conversation.Agents = []domain.ConversationAgent{conversationAgentFromConfig(config, conversation.CreatedAt)}
	if err := exec.Store.UpdateConversation(ctx, conversation); err != nil {
		return conversation, err
	}
	return conversation, nil
}

func conversationAgentFromConfig(config domain.AgentConfig, invitedAt time.Time) domain.ConversationAgent {
	return domain.ConversationAgent{
		ID:          string(domain.NewID(config.ID)),
		Type:        config.ID,
		Name:        config.Name,
		Description: config.Description,
		InvitedAt:   invitedAt,
	}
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

func renderInvitedAgent(agent domain.ConversationAgent, alreadyInvited bool) string {
	prefix := "已邀请 Agent"
	if alreadyInvited {
		prefix = "Agent 已在当前讨论组中"
	}
	lines := []string{
		prefix,
		fmt.Sprintf("id: %s", agent.ID),
		fmt.Sprintf("type: %s", agent.Type),
		fmt.Sprintf("name: %s", agent.Name),
	}
	if strings.TrimSpace(agent.Description) != "" {
		lines = append(lines, fmt.Sprintf("description: %s", agent.Description))
	}
	return strings.Join(lines, "\n")
}
