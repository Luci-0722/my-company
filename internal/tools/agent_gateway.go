package tools

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"

	"nocode_go/internal/agentmanager"
	"nocode_go/internal/domain"
)

const (
	// InviteAgentToolName 是把 Agent 拉入当前团队的工具名。
	InviteAgentToolName = "invite_agent"
	// ListAgentTypesToolName 是列出可邀请 Agent 类型的工具名。
	ListAgentTypesToolName = "list_agent_types"
	// ListAgentInvitedToolName 是查看当前团队已邀请 Agent 实例的工具名。
	ListAgentInvitedToolName = "list_agent_invited"
	// SendAgentMessageToolName 是向另一个 Agent 投递消息通知的工具名。
	SendAgentMessageToolName = "send_message_to_agent"
	// ReadAgentMessageToolName 是读取投递消息正文的工具名。
	ReadAgentMessageToolName = "read_agent_message"
)

// InviteAgentTool 把一个全局 Agent 配置实例化到当前会话团队。
type InviteAgentTool struct{}

// Spec 返回工具规格。
func (InviteAgentTool) Spec() Spec {
	return Spec{
		Name:           InviteAgentToolName,
		Description:    "把一个 Agent 拉入当前团队。传入 agent_type 后返回该 Agent 实例的 id、类型和介绍。",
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
	conversation.Team.Agents = append(conversation.Team.Agents, participant)
	if err := exec.Store.UpdateConversation(ctx, conversation); err != nil {
		return domain.ToolResult{}, err
	}
	if err := exec.Store.AddMessage(ctx, domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: conversation.ID,
		AgentID:        participant.ID,
		Role:           domain.RoleUser,
		Content:        textContent(fmt.Sprintf("<system message> 你已被 Agent %q 拉入当前团队。邀请者 ID: %s。你的实例 ID: %s。", exec.AgentConfig.Name, exec.AgentConfig.ID, participant.ID)),
		RunID:          exec.RunID,
		CreatedAt:      time.Now().UTC(),
	}); err != nil {
		return domain.ToolResult{}, err
	}
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: renderInvitedAgent(participant, false)}, nil
}

// ListAgentTypesTool 列出当前设置中可邀请的 Agent 类型。
type ListAgentTypesTool struct{}

// Spec 返回工具规格。
func (ListAgentTypesTool) Spec() Spec {
	return Spec{
		Name:           ListAgentTypesToolName,
		Description:    "列出当前设置中已启用、可通过 invite_agent 邀请的 Agent 类型，包含类型 ID、名称和描述。",
		PermissionMode: PermissionNone,
		Parameters: map[string]any{
			"type":       "object",
			"properties": map[string]any{},
		},
	}
}

// Execute 执行工具。
func (ListAgentTypesTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	agents, err := agentmanager.New(exec.Store).EnabledAgents(ctx)
	if err != nil {
		return domain.ToolResult{}, err
	}
	if len(agents) == 0 {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "当前没有可邀请的 Agent 类型。"}, nil
	}
	lines := make([]string, 0, len(agents))
	for _, agent := range agents {
		description := strings.TrimSpace(agent.Description)
		if description != "" {
			lines = append(lines, fmt.Sprintf("- type=%s; name=%s; description=%s", agent.ID, agent.Name, description))
		} else {
			lines = append(lines, fmt.Sprintf("- type=%s; name=%s", agent.ID, agent.Name))
		}
	}
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: strings.Join(lines, "\n")}, nil
}

// ListAgentInvitedTool 列出当前团队里已经被邀请的 Agent 实例。
type ListAgentInvitedTool struct{}

// Spec 返回工具规格。
func (ListAgentInvitedTool) Spec() Spec {
	return Spec{
		Name:           ListAgentInvitedToolName,
		Description:    "列出当前团队里已经被邀请的 Agent 实例，包含实例 ID、类型、名称和描述。给其他 Agent 发消息前先用它确认目标实例 ID。",
		PermissionMode: PermissionNone,
		Parameters: map[string]any{
			"type":       "object",
			"properties": map[string]any{},
		},
	}
}

// Execute 执行工具。
func (ListAgentInvitedTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	conversation, err := exec.Store.GetConversation(ctx, exec.Conversation.ID)
	if err != nil {
		return domain.ToolResult{}, err
	}
	conversation, err = ensureConversationAgents(ctx, exec, conversation)
	if err != nil {
		return domain.ToolResult{}, err
	}
	if len(conversation.Team.Agents) == 0 {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "当前团队里没有 Agent。"}, nil
	}
	lines := make([]string, 0, len(conversation.Team.Agents))
	for _, agent := range conversation.Team.Agents {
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
type SendAgentMessageTool struct {
	Gateway AgentMessageGateway
}

// AgentMessageGateway 投递同一会话内的 Agent 间消息。
type AgentMessageGateway interface {
	DeliverAgentMessage(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, targetAgentID string, content string, metadata map[string]any, toolPermissionMode string) (domain.ID, domain.ID, error)
}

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
				"need_reply":      map[string]any{"type": "boolean", "description": "是否需要目标 Agent 回复。该值会作为消息元信息传递给对方。"},
			},
			"required": []string{"target_agent_id", "content"},
		},
	}
}

// Execute 执行工具。
func (t SendAgentMessageTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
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
	if _, ok := findConversationAgent(conversation.Team.Agents, targetAgentID); !ok {
		return domain.ToolResult{}, fmt.Errorf("Agent %s is not in the current discussion; use %s first", targetAgentID, InviteAgentToolName)
	}
	if t.Gateway == nil {
		return domain.ToolResult{}, fmt.Errorf("missing conversation gateway")
	}
	metadata := agentMessageMetadata(exec.Call.Arguments)
	messageID, startedRunID, err := t.Gateway.DeliverAgentMessage(ctx, exec.Conversation.ID, exec.RunID, exec.AgentConfig, targetAgentID, content, metadata, exec.ToolPermissionMode)
	if err != nil {
		return domain.ToolResult{}, err
	}
	summary := fmt.Sprintf("已发送给 %s，message_id=%s", targetAgentID, messageID)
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
			content := fmt.Sprintf("from_agent_id: %s\n\n%s", fmt.Sprint(payload["fromAgentId"]), fmt.Sprint(payload["content"]))
			if metadata, ok := payload["metadata"].(map[string]any); ok && len(metadata) > 0 {
				content += "\n\nmetadata:\n" + renderMetadataLines(metadata)
			}
			return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: content}, nil
		}
	}
	return domain.ToolResult{}, fmt.Errorf("message %s not found for Agent %s", messageID, exec.AgentConfig.ID)
}

func agentMessageMetadata(values map[string]any) map[string]any {
	out := map[string]any{}
	if value, ok := boolArgAny(values, "need_reply", "needReply"); ok {
		out["need_reply"] = value
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func boolArgAny(values map[string]any, keys ...string) (bool, bool) {
	for _, key := range keys {
		value, ok := values[key]
		if !ok {
			continue
		}
		switch typed := value.(type) {
		case bool:
			return typed, true
		case string:
			switch strings.ToLower(strings.TrimSpace(typed)) {
			case "true", "1", "yes", "y":
				return true, true
			case "false", "0", "no", "n":
				return false, true
			}
		}
	}
	return false, false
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
	if len(conversation.Team.Agents) > 0 {
		return conversation, nil
	}
	config, err := agentmanager.New(exec.Store).FindEnabled(ctx, conversation.Team.DefaultAgentID)
	if err != nil {
		return conversation, err
	}
	conversation.Team.Agents = []domain.ConversationAgent{conversationAgentFromConfig(config, conversation.CreatedAt)}
	if err := exec.Store.UpdateConversation(ctx, conversation); err != nil {
		return conversation, err
	}
	return conversation, nil
}

func conversationAgentFromConfig(config domain.AgentConfig, invitedAt time.Time) domain.ConversationAgent {
	return domain.ConversationAgent{
		ID:          shortConversationAgentID(config.ID),
		Type:        config.ID,
		Name:        config.Name,
		Description: config.Description,
		InvitedAt:   invitedAt,
	}
}

func shortConversationAgentID(agentType string) string {
	const alphabet = "23456789abcdefghijkmnpqrstuvwxyz"
	var builder strings.Builder
	builder.Grow(6)
	limit := big.NewInt(int64(len(alphabet)))
	for builder.Len() < 6 {
		index, err := rand.Int(rand.Reader, limit)
		if err != nil {
			panic(err)
		}
		builder.WriteByte(alphabet[index.Int64()])
	}
	agentType = strings.TrimSpace(agentType)
	if agentType == "" {
		return builder.String()
	}
	return agentType + "-" + builder.String()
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
		prefix = "Agent 已在当前团队中"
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
