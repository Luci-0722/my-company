package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"nocode_go/internal/agentmanager"
	"nocode_go/internal/domain"
	"nocode_go/internal/employees"
	"nocode_go/internal/permissions"
	"nocode_go/internal/store"
	"nocode_go/internal/teammanager"
)

const (
	// RecruitEmployeeToolName 是招聘员工加入当前团队的工具名。
	RecruitEmployeeToolName = "recruit_employee"
	// SendMessageToolName 是向 Agent 或群聊投递消息通知的工具名。
	SendMessageToolName = "send_message"
	// ListEmployeesToolName 是列出当前 Agent 可联系员工的工具名。
	ListEmployeesToolName = "list_employees"
	// ListPositionsToolName 是列出当前 Agent 可查询岗位的工具名。
	ListPositionsToolName = "list_positions"
	// ReadMessageToolName 是读取投递消息正文的工具名。
	ReadMessageToolName = "read_message"
	// GroupMessageTargetName 是 send_message 的群聊目标名。
	GroupMessageTargetName = "group"
)

// RecruitEmployeeTool 按岗位招聘一个员工加入当前会话。
type RecruitEmployeeTool struct{}

// Spec 返回工具规格。
func (RecruitEmployeeTool) Spec() Spec {
	return Spec{
		Name:           RecruitEmployeeToolName,
		Description:    "按岗位招聘一个员工加入当前团队。传入 position_type 后返回新员工的姓名、岗位类型和介绍。",
		PermissionMode: PermissionNone,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"position_type": map[string]any{"type": "string", "description": "要招聘的岗位类型，也就是 list_positions 返回的 position_type，例如 explorer、plan、verification。"},
			},
			"required": []string{"position_type"},
		},
	}
}

// Execute 执行工具。
func (RecruitEmployeeTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	source, ok := currentEmployee(ctx, exec.Store, exec.Conversation, exec.AgentConfig.ID)
	if !ok || !(permissions.CompanyRolePolicy{}).CanRecruitInTeam(source) {
		return domain.ToolResult{}, fmt.Errorf("当前权限不能招聘员工")
	}
	agentType := strings.TrimSpace(stringArgAny(exec.Call.Arguments, "position_type", "positionType"))
	if agentType == "" {
		return domain.ToolResult{}, fmt.Errorf("position_type is required")
	}
	config, err := agentmanager.New(exec.Store).FindEnabled(ctx, agentType)
	if err != nil {
		return domain.ToolResult{}, fmt.Errorf("unknown position type: %s", agentType)
	}
	var participant domain.ConversationAgent
	var employee domain.Employee
	now := time.Now().UTC()
	if err := exec.Store.UpdateConversationParticipants(ctx, exec.Conversation.ID, func(conversation domain.Conversation) (domain.Conversation, error) {
		conversation, err := ensureConversationParticipants(ctx, exec, conversation)
		if err != nil {
			return conversation, err
		}
		if !teamAllowsAgentType(conversation.Team.AgentTypes, agentType) {
			return conversation, fmt.Errorf("岗位类型 %s 不在团队 %s 的可招聘范围内", agentType, conversation.Team.Name)
		}
		if maxCount := teamAgentTypeMaxCount(conversation.Team.AgentTypes, agentType); maxCount > 0 && countParticipantsByType(conversation.Participants, agentType) >= maxCount {
			return conversation, fmt.Errorf("岗位类型 %s 已达到招聘数量上限 %d", agentType, maxCount)
		}
		participant = teammanager.NewParticipant(config, conversation.Participants, now)
		employee = employees.NewEmployee(conversation, participant, now)
		participant.EmployeeID = string(employee.ID)
		conversation.Participants = append(conversation.Participants, participant)
		return conversation, nil
	}); err != nil {
		return domain.ToolResult{}, err
	}
	if employee.ID != "" {
		if err := exec.Store.CreateEmployee(ctx, employee); err != nil {
			return domain.ToolResult{}, err
		}
	}
	if err := exec.Store.AddMessage(ctx, domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: exec.Conversation.ID,
		AgentID:        participant.ID,
		Role:           domain.RoleUser,
		Content:        textContent(fmt.Sprintf("<system message> 你已被 %q 招聘进入当前会话。招聘者: %s。你的姓名: %s。", exec.AgentConfig.Name, exec.AgentConfig.Name, participant.Name)),
		RunID:          exec.RunID,
		CreatedAt:      time.Now().UTC(),
	}); err != nil {
		return domain.ToolResult{}, err
	}
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: renderRecruitedEmployee(participant)}, nil
}

// SendMessageTool 向同一会话中的另一个 Agent 或群聊投递消息通知。
type SendMessageTool struct {
	Gateway MessageGateway
}

// MessageGateway 投递同一会话内的 Agent 间消息。
type MessageGateway interface {
	DeliverAgentMessage(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, targetAgentID string, content string, metadata map[string]any, toolPermissionMode string) (domain.ID, domain.ID, error)
	DeliverGroupMessage(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, content string, metadata map[string]any, toolPermissionMode string) (domain.ID, []domain.ID, error)
}

// CompanyMessageGateway 按公司员工工号投递消息。
type CompanyMessageGateway interface {
	DeliverCompanyMessageToEmployee(ctx context.Context, sourceConversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, targetEmployeeID domain.ID, targetEmployeeName string, content string, metadata map[string]any, toolPermissionMode string) (domain.ID, domain.ID, error)
}

// Spec 返回工具规格。
func (SendMessageTool) Spec() Spec {
	return Spec{
		Name:           SendMessageToolName,
		Description:    "发送异步消息通知。target_agent_name 填当前会话 Agent 姓名表示私聊，填 group 表示当前会话群聊；target_employee_id 和 target_employee_name 同时填写时表示走公司消息路由。",
		PermissionMode: PermissionNone,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"target_agent_name": map[string]any{"type": "string", "description": "目标 Agent 姓名；填 group 表示发送到当前会话群聊。"},
				"target_employee_id": map[string]any{
					"type":        "string",
					"description": "目标员工工号。填写后将按公司消息路由投递，并由权限系统判断是否允许跨团队发送。",
				},
				"target_employee_name": map[string]any{
					"type":        "string",
					"description": "目标员工姓名。走公司消息路由时必须和 target_employee_id 同时填写，用于校验工号对应的人。",
				},
				"content":    map[string]any{"type": "string", "description": "要发送的消息正文。"},
				"need_reply": map[string]any{"type": "boolean", "description": "是否需要目标 Agent 回复。该值会作为消息元信息传递给对方。"},
			},
			"required": []string{"content"},
		},
	}
}

// Execute 执行工具。
func (t SendMessageTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	targetAgentName := strings.TrimSpace(stringArgAny(exec.Call.Arguments, "target_agent_name", "targetAgentName", "target_agent_id", "targetAgentId", "agent_id", "agentId"))
	targetEmployeeID := strings.TrimSpace(stringArgAny(exec.Call.Arguments, "target_employee_id", "targetEmployeeId", "employee_id", "employeeId"))
	targetEmployeeName := strings.TrimSpace(stringArgAny(exec.Call.Arguments, "target_employee_name", "targetEmployeeName", "employee_name", "employeeName"))
	content := strings.TrimSpace(stringArgAny(exec.Call.Arguments, "content", "message"))
	if content == "" {
		return domain.ToolResult{}, fmt.Errorf("content is required")
	}
	metadata := agentMessageMetadata(exec.Call.Arguments)
	if targetEmployeeName != "" && targetEmployeeID == "" {
		return domain.ToolResult{}, fmt.Errorf("target_employee_id is required when target_employee_name is provided")
	}
	if targetEmployeeID != "" {
		if targetEmployeeName == "" {
			return domain.ToolResult{}, fmt.Errorf("target_employee_name is required when target_employee_id is provided")
		}
		companyGateway, ok := t.Gateway.(CompanyMessageGateway)
		if !ok {
			return domain.ToolResult{}, fmt.Errorf("missing company message gateway")
		}
		messageID, startedRunID, err := companyGateway.DeliverCompanyMessageToEmployee(ctx, exec.Conversation.ID, exec.RunID, exec.AgentConfig, domain.ID(targetEmployeeID), targetEmployeeName, content, metadata, exec.ToolPermissionMode)
		if err != nil {
			return domain.ToolResult{}, err
		}
		summary := fmt.Sprintf("已发送给员工 %s(%s)，message_id=%s", targetEmployeeName, targetEmployeeID, messageID)
		if startedRunID != "" {
			summary = fmt.Sprintf("%s，run_id=%s", summary, startedRunID)
		}
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: summary}, nil
	}
	if targetAgentName == "" {
		return domain.ToolResult{}, fmt.Errorf("target_agent_name or target_employee_id is required")
	}
	conversation, err := exec.Store.GetConversation(ctx, exec.Conversation.ID)
	if err != nil {
		return domain.ToolResult{}, err
	}
	conversation, err = ensureConversationParticipants(ctx, exec, conversation)
	if err != nil {
		return domain.ToolResult{}, err
	}
	if t.Gateway == nil {
		return domain.ToolResult{}, fmt.Errorf("missing conversation gateway")
	}
	if isGroupMessageTarget(targetAgentName) {
		groupMessageID, startedRunIDs, err := t.Gateway.DeliverGroupMessage(ctx, exec.Conversation.ID, exec.RunID, exec.AgentConfig, content, metadata, exec.ToolPermissionMode)
		if err != nil {
			return domain.ToolResult{}, err
		}
		summary := fmt.Sprintf("已发送到群聊，message_id=%s", groupMessageID)
		if len(startedRunIDs) > 0 {
			runIDs := make([]string, 0, len(startedRunIDs))
			for _, runID := range startedRunIDs {
				if runID != "" {
					runIDs = append(runIDs, string(runID))
				}
			}
			if len(runIDs) > 0 {
				summary = fmt.Sprintf("%s，run_ids=%s", summary, strings.Join(runIDs, ","))
			}
		}
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: summary}, nil
	}
	targetAgent, ok := findConversationAgent(conversation.Participants, targetAgentName)
	if !ok {
		return domain.ToolResult{}, fmt.Errorf("员工 %s 不在当前团队中；需要时先使用 %s 招聘", targetAgentName, RecruitEmployeeToolName)
	}
	messageID, startedRunID, err := t.Gateway.DeliverAgentMessage(ctx, exec.Conversation.ID, exec.RunID, exec.AgentConfig, targetAgent.ID, content, metadata, exec.ToolPermissionMode)
	if err != nil {
		return domain.ToolResult{}, err
	}
	summary := fmt.Sprintf("已发送给 %s，message_id=%s", targetAgent.Name, messageID)
	if startedRunID != "" {
		summary = fmt.Sprintf("%s，run_id=%s", summary, startedRunID)
	}
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: summary}, nil
}

// ListPositionsTool 列出当前 Agent 按权限可查询的岗位。
type ListPositionsTool struct{}

// Spec 返回工具规格。
func (ListPositionsTool) Spec() Spec {
	return Spec{
		Name:           ListPositionsToolName,
		Description:    "按权限列出当前 Agent 可查询的岗位和权限角色。需要按岗位查询员工前先用它确认 title 或 role。",
		PermissionMode: PermissionNone,
		Parameters: map[string]any{
			"type":       "object",
			"properties": map[string]any{},
		},
	}
}

// Execute 执行工具。
func (ListPositionsTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	source, ok := currentEmployee(ctx, exec.Store, exec.Conversation, exec.AgentConfig.ID)
	if !ok {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "当前 Agent 尚未绑定员工工号，不能查询岗位。"}, nil
	}
	switch (permissions.CompanyRolePolicy{}).PositionScope(source) {
	case permissions.CompanyPositionScopeCompanyEmployees:
		return listCompanyEmployeePositions(ctx, exec, source)
	case permissions.CompanyPositionScopeTeamRecruitable:
		return listTeamRecruitablePositions(ctx, exec)
	case permissions.CompanyPositionScopeTeamEmployees:
		return listTeamEmployeePositions(ctx, exec, source)
	default:
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "当前权限不能查询岗位。"}, nil
	}
}

func listCompanyEmployeePositions(ctx context.Context, exec Execution, source domain.Employee) (domain.ToolResult, error) {
	employees, err := exec.Store.ListEmployees(ctx)
	if err != nil {
		return domain.ToolResult{}, err
	}
	lines := renderEmployeePositionSummaries(employees, func(employee domain.Employee) bool {
		return employee.Status == domain.EmployeeStatusActive && (permissions.CompanyRolePolicy{}).CanViewEmployee(source, employee)
	})
	if len(lines) == 0 {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "当前没有可查询的岗位。"}, nil
	}
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: strings.Join(lines, "\n")}, nil
}

func listTeamEmployeePositions(ctx context.Context, exec Execution, source domain.Employee) (domain.ToolResult, error) {
	employees, err := exec.Store.ListEmployees(ctx)
	if err != nil {
		return domain.ToolResult{}, err
	}
	lines := renderEmployeePositionSummaries(employees, func(employee domain.Employee) bool {
		return employee.Status == domain.EmployeeStatusActive && (permissions.CompanyRolePolicy{}).CanViewEmployee(source, employee)
	})
	if len(lines) == 0 {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "当前没有可查询的岗位。"}, nil
	}
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: strings.Join(lines, "\n")}, nil
}

func listTeamRecruitablePositions(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	conversation, err := exec.Store.GetConversation(ctx, exec.Conversation.ID)
	if err != nil {
		return domain.ToolResult{}, err
	}
	manager := agentmanager.New(exec.Store)
	lines := make([]string, 0, len(conversation.Team.AgentTypes))
	for _, item := range conversation.Team.AgentTypes {
		agentType := strings.TrimSpace(item.Type)
		if agentType == "" {
			continue
		}
		config, err := manager.FindEnabled(ctx, agentType)
		if err != nil {
			continue
		}
		title := strings.TrimSpace(config.Name)
		if title == "" {
			title = agentType
		}
		lines = append(lines, fmt.Sprintf("- title=%s; position_type=%s; max_count=%d; auto_join=%t", title, agentType, item.MaxCount, item.AutoJoin))
	}
	sort.Strings(lines)
	if len(lines) == 0 {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "当前团队没有可招聘岗位。"}, nil
	}
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: strings.Join(lines, "\n")}, nil
}

func renderEmployeePositionSummaries(employees []domain.Employee, include func(domain.Employee) bool) []string {
	type positionSummary struct {
		title string
		role  domain.EmployeeRole
		count int
	}
	summaries := map[string]positionSummary{}
	for _, employee := range employees {
		if !include(employee) {
			continue
		}
		title := strings.TrimSpace(employee.Title)
		if title == "" {
			title = "员工"
		}
		key := normalizeEmployeeFilterLabel(title) + "|" + string(employee.Role)
		summary := summaries[key]
		summary.title = title
		summary.role = employee.Role
		summary.count++
		summaries[key] = summary
	}
	lines := make([]string, 0, len(summaries))
	for _, summary := range summaries {
		lines = append(lines, fmt.Sprintf("- title=%s; role=%s; count=%d", summary.title, summary.role, summary.count))
	}
	sort.Strings(lines)
	return lines
}

// ListEmployeesTool 列出当前 Agent 按公司权限可联系的员工。
type ListEmployeesTool struct{}

// Spec 返回工具规格。
func (ListEmployeesTool) Spec() Spec {
	return Spec{
		Name:           ListEmployeesToolName,
		Description:    "按权限列出当前 Agent 可查询的公司员工，包含工号、姓名、岗位、权限角色、团队和会话内 Agent ID。可用 role、title、team_name 缩小范围；跨团队发消息前先用它确认 target_employee_id 和 target_employee_name。",
		PermissionMode: PermissionNone,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"role":      map[string]any{"type": "string", "description": "按权限角色过滤，例如 team_leader、employee、executive_assistant。"},
				"title":     map[string]any{"type": "string", "description": "按岗位过滤，例如 后端工程师、产品经理、董事长助理。"},
				"team_name": map[string]any{"type": "string", "description": "按团队名称过滤。普通员工只能看到本团队员工。"},
			},
		},
	}
}

// Execute 执行工具。
func (ListEmployeesTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	employees, err := exec.Store.ListEmployees(ctx)
	if err != nil {
		return domain.ToolResult{}, err
	}
	source, ok := currentEmployee(ctx, exec.Store, exec.Conversation, exec.AgentConfig.ID)
	if !ok {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "当前 Agent 尚未绑定员工工号，不能查询员工。"}, nil
	}
	roleFilter := normalizeEmployeeFilterLabel(stringArgAny(exec.Call.Arguments, "role"))
	titleFilter := normalizeEmployeeFilterLabel(stringArgAny(exec.Call.Arguments, "title", "position"))
	teamFilter := normalizeEmployeeFilterLabel(stringArgAny(exec.Call.Arguments, "team_name", "teamName"))
	lines := make([]string, 0, len(employees))
	for _, employee := range employees {
		if employee.Status != domain.EmployeeStatusActive {
			continue
		}
		if !(permissions.CompanyRolePolicy{}).CanViewEmployee(source, employee) {
			continue
		}
		if roleFilter != "" && normalizeEmployeeFilterLabel(string(employee.Role)) != roleFilter {
			continue
		}
		if titleFilter != "" && normalizeEmployeeFilterLabel(employee.Title) != titleFilter {
			continue
		}
		if teamFilter != "" && normalizeEmployeeFilterLabel(employee.TeamName) != teamFilter {
			continue
		}
		lines = append(lines, fmt.Sprintf("- employee_id=%s; name=%s; title=%s; role=%s; team=%s; conversation_id=%s; agent_id=%s", employee.ID, employee.Name, employee.Title, employee.Role, employee.TeamName, employee.ConversationID, employee.ParticipantID))
	}
	if len(lines) == 0 {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "当前没有可联系的员工。"}, nil
	}
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: strings.Join(lines, "\n")}, nil
}

// ReadMessageTool 读取 MessageGateway 投递给当前 Agent 的完整消息。
type ReadMessageTool struct{}

// Spec 返回工具规格。
func (ReadMessageTool) Spec() Spec {
	return Spec{
		Name:           ReadMessageToolName,
		Description:    "读取 MessageGateway 投递给当前 Agent 的完整 JSON 消息；如果返回的 metadata.need_reply 为 true，表示发送方需要你回复。",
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
func (ReadMessageTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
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
			if !ok || !messagePayloadBelongsToAgent(payload, messageID, exec.AgentConfig.ID) {
				continue
			}
			content := renderAgentMessagePayload(payload)
			return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: content}, nil
		}
	}
	return domain.ToolResult{}, fmt.Errorf("message %s not found for Agent %s", messageID, exec.AgentConfig.ID)
}

func isGroupMessageTarget(value string) bool {
	return strings.EqualFold(strings.TrimSpace(value), GroupMessageTargetName)
}

func messagePayloadBelongsToAgent(payload map[string]any, messageID string, agentID string) bool {
	if fmt.Sprint(payload["scope"]) == GroupMessageTargetName {
		messageIDs, ok := payload["messageIds"].(map[string]any)
		if !ok {
			return false
		}
		return fmt.Sprint(messageIDs[agentID]) == messageID
	}
	return fmt.Sprint(payload["messageId"]) == messageID && fmt.Sprint(payload["toAgentId"]) == agentID
}

func renderAgentMessagePayload(payload map[string]any) string {
	out := map[string]any{
		"from_agent_id":   fmt.Sprint(payload["fromAgentId"]),
		"from_agent_name": fmt.Sprint(payload["fromAgentName"]),
		"content":         fmt.Sprint(payload["content"]),
	}
	if role := strings.TrimSpace(fmt.Sprint(payload["fromAgentRole"])); role != "" && role != "<nil>" {
		out["from_agent_role"] = role
	}
	if fmt.Sprint(payload["scope"]) == GroupMessageTargetName {
		out["scope"] = GroupMessageTargetName
		out["group_message_id"] = fmt.Sprint(payload["groupMessageId"])
	}
	if metadata, ok := payload["metadata"].(map[string]any); ok && len(metadata) > 0 {
		out["metadata"] = metadata
	}
	encoded, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fmt.Sprintf(`{"from_agent_id":%q,"content":%q}`, fmt.Sprint(payload["fromAgentId"]), fmt.Sprint(payload["content"]))
	}
	return string(encoded)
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

func normalizeEmployeeFilterLabel(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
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

func ensureConversationParticipants(ctx context.Context, exec Execution, conversation domain.Conversation) (domain.Conversation, error) {
	if len(conversation.Participants) > 0 {
		return conversation, nil
	}
	config, err := agentmanager.New(exec.Store).FindEnabled(ctx, conversation.Team.LeaderAgentType)
	if err != nil {
		return conversation, err
	}
	participant := teammanager.NewParticipant(config, nil, conversation.CreatedAt)
	participant.IsLeader = true
	employee := employees.NewEmployee(conversation, participant, time.Now().UTC())
	participant.EmployeeID = string(employee.ID)
	conversation.Participants = []domain.ConversationAgent{participant}
	if err := exec.Store.CreateEmployee(ctx, employee); err != nil {
		return conversation, err
	}
	if err := exec.Store.UpdateConversation(ctx, conversation); err != nil {
		return conversation, err
	}
	return conversation, nil
}

func currentEmployee(ctx context.Context, st store.Store, conversation domain.Conversation, agentID string) (domain.Employee, bool) {
	for _, participant := range conversation.Participants {
		if participant.ID != agentID || strings.TrimSpace(participant.EmployeeID) == "" {
			continue
		}
		employee, err := st.GetEmployee(ctx, domain.ID(participant.EmployeeID))
		return employee, err == nil
	}
	return domain.Employee{}, false
}

func findConversationAgent(agents []domain.ConversationAgent, value string) (domain.ConversationAgent, bool) {
	value = strings.TrimSpace(value)
	for _, agent := range agents {
		if agent.Name == value || agent.ID == value {
			return agent, true
		}
	}
	return domain.ConversationAgent{}, false
}

func renderRecruitedEmployee(agent domain.ConversationAgent) string {
	lines := []string{
		"已招聘员工",
		fmt.Sprintf("name: %s", agent.Name),
		fmt.Sprintf("position_type: %s", agent.Type),
	}
	if strings.TrimSpace(agent.Description) != "" {
		lines = append(lines, fmt.Sprintf("description: %s", agent.Description))
	}
	return strings.Join(lines, "\n")
}

func teamAllowsAgentType(agentTypes []domain.TeamAgentConfig, agentType string) bool {
	agentType = strings.TrimSpace(agentType)
	for _, item := range agentTypes {
		if item.Type == agentType {
			return true
		}
	}
	return false
}

func teamAgentTypeMaxCount(agentTypes []domain.TeamAgentConfig, agentType string) int {
	agentType = strings.TrimSpace(agentType)
	for _, item := range agentTypes {
		if item.Type == agentType {
			return item.MaxCount
		}
	}
	return 0
}

func countParticipantsByType(participants []domain.ConversationAgent, agentType string) int {
	count := 0
	for _, participant := range participants {
		if participant.Type == agentType {
			count++
		}
	}
	return count
}
