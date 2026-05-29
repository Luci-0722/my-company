package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

// Service 是会话内消息网关，统一处理用户消息和 Agent 间消息投递。
type Service struct {
	Store    store.Store
	Events   events.Publisher
	Inbox    runtime.AgentInbox
	Runtime  *runtime.Runtime
	StartRun func(runID domain.ID, input runtime.RunInput)
}

// UserMessageResult 描述用户消息的投递结果。
type UserMessageResult struct {
	Message domain.Message
	RunID   domain.ID
}

const groupMessageTargetName = "group"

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
	if strings.EqualFold(targetAgentID, groupMessageTargetName) {
		return s.deliverUserGroupMessage(ctx, conversation, content, reasoningEffort, toolPermissionMode)
	}
	if _, ok := findConversationAgent(conversation.Participants, targetAgentID); !ok {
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

func (s *Service) deliverUserGroupMessage(ctx context.Context, conversation domain.Conversation, content []domain.ContentBlock, reasoningEffort string, toolPermissionMode string) (UserMessageResult, error) {
	if len(conversation.Participants) == 0 {
		return UserMessageResult{}, fmt.Errorf("group has no recipients")
	}
	publicMessage := domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: conversation.ID,
		AgentID:        groupMessageTargetName,
		Role:           domain.RoleUser,
		Content:        content,
		CreatedAt:      time.Now().UTC(),
	}
	if err := s.Store.AddMessage(ctx, publicMessage); err != nil {
		return UserMessageResult{}, err
	}
	messages := make(map[string]domain.Message, len(conversation.Participants))
	runIDs := make(map[string]domain.ID, len(conversation.Participants))
	eventRunIDs := make([]domain.ID, 0, len(conversation.Participants))
	precreatedRunIDs := map[domain.ID]bool{}
	userName, userRole := conversationUserIdentity(conversation)
	for _, participant := range conversation.Participants {
		notice := domain.Message{
			ID:             domain.NewID("msg"),
			ConversationID: conversation.ID,
			AgentID:        participant.ID,
			Role:           domain.RoleUser,
			CreatedAt:      publicMessage.CreatedAt,
		}
		notice.Content = []domain.ContentBlock{{
			Type: domain.ContentText,
			Text: renderGroupMessageNotice(userDisplayName(userName, userRole), "user", userRole, publicMessage.ID, notice.ID, nil),
		}}
		runID, ok := s.activeRunID(ctx, conversation.ID, participant.ID)
		if !ok {
			runID = domain.NewID("run")
			if err := s.Store.CreateRun(ctx, domain.Run{
				ID:             runID,
				ConversationID: conversation.ID,
				AgentID:        participant.ID,
				UserMessageID:  notice.ID,
				Status:         domain.RunQueued,
				CreatedAt:      publicMessage.CreatedAt,
			}); err != nil {
				return UserMessageResult{}, err
			}
			precreatedRunIDs[runID] = true
		}
		messages[participant.ID] = notice
		runIDs[participant.ID] = runID
		eventRunIDs = append(eventRunIDs, runID)
	}
	if err := s.appendUserGroupMessageEvents(ctx, conversation.ID, eventRunIDs, publicMessage.ID, messages, contentBlocksText(content), userName, userRole); err != nil {
		return UserMessageResult{}, err
	}
	var firstRunID domain.ID
	for _, participant := range conversation.Participants {
		runID, err := s.deliverToAgentWithRunID(ctx, conversation, participant.ID, messages[participant.ID], reasoningEffort, toolPermissionMode, runIDs[participant.ID], precreatedRunIDs[runIDs[participant.ID]])
		if err != nil {
			return UserMessageResult{}, err
		}
		if firstRunID == "" && runID != "" {
			firstRunID = runID
		}
	}
	return UserMessageResult{Message: publicMessage, RunID: firstRunID}, nil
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
	target, ok := findConversationAgent(conversation.Participants, targetAgentID)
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
	runID, err := s.deliverToAgent(ctx, conversation, target.ID, message, "", toolPermissionMode)
	if err != nil {
		return "", "", err
	}
	return message.ID, runID, nil
}

// DeliverGroupMessage 将一个 Agent 的消息投递到当前会话群聊，并通知除发送者外的所有参与者。
func (s *Service) DeliverGroupMessage(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, content string, metadata map[string]any, toolPermissionMode string) (domain.ID, []domain.ID, error) {
	if s == nil || s.Store == nil {
		return "", nil, fmt.Errorf("missing conversation gateway")
	}
	content = strings.TrimSpace(content)
	if content == "" {
		return "", nil, fmt.Errorf("content is required")
	}
	conversation, err := s.Store.GetConversation(ctx, conversationID)
	if err != nil {
		return "", nil, err
	}
	groupMessageID := domain.NewID("gmsg")
	sourceName := fromAgent.Name
	if sourceName == "" {
		sourceName = fromAgent.ID
	}
	targets := make([]domain.ConversationAgent, 0, len(conversation.Participants))
	messages := make(map[string]domain.Message)
	for _, participant := range conversation.Participants {
		if participant.ID == fromAgent.ID {
			continue
		}
		message := domain.Message{
			ID:             domain.NewID("msg"),
			ConversationID: conversation.ID,
			AgentID:        participant.ID,
			Role:           domain.RoleUser,
			RunID:          sourceRunID,
			CreatedAt:      time.Now().UTC(),
		}
		message.Content = []domain.ContentBlock{{
			Type: domain.ContentText,
			Text: renderGroupMessageNotice(sourceName, fromAgent.ID, "", groupMessageID, message.ID, metadata),
		}}
		targets = append(targets, participant)
		messages[participant.ID] = message
	}
	if len(targets) == 0 {
		return "", nil, fmt.Errorf("group has no recipients")
	}
	if err := s.publishGroupMessageDelivered(ctx, conversation.ID, sourceRunID, fromAgent, targets, groupMessageID, messages, content, metadata); err != nil {
		return "", nil, err
	}
	startedRunIDs := make([]domain.ID, 0, len(targets))
	for _, target := range targets {
		runID, err := s.deliverToAgent(ctx, conversation, target.ID, messages[target.ID], "", toolPermissionMode)
		if err != nil {
			return "", startedRunIDs, err
		}
		if runID != "" {
			startedRunIDs = append(startedRunIDs, runID)
		}
	}
	return groupMessageID, startedRunIDs, nil
}

// DeliverManagementMessageToLeader 将董事长助理的管理消息投递给指定项目里的团队 leader。
func (s *Service) DeliverManagementMessageToLeader(ctx context.Context, sourceConversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, targetWorkspacePath string, targetTeamName string, content string, metadata map[string]any, toolPermissionMode string) (domain.ID, domain.ID, error) {
	targetWorkspacePath = strings.TrimSpace(targetWorkspacePath)
	targetTeamName = strings.TrimSpace(targetTeamName)
	content = strings.TrimSpace(content)
	if targetWorkspacePath == "" {
		return "", "", fmt.Errorf("target_workspace_path is required")
	}
	if targetTeamName == "" {
		return "", "", fmt.Errorf("target_team_name is required")
	}
	if content == "" {
		return "", "", fmt.Errorf("content is required")
	}
	conversation, leader, err := s.findTeamLeaderConversation(ctx, targetWorkspacePath, targetTeamName)
	if err != nil {
		return "", "", err
	}
	return s.deliverManagementMessage(ctx, sourceConversationID, sourceRunID, fromAgent, conversation, leader, content, metadata, toolPermissionMode)
}

// DeliverManagementMessageToAssistant 将团队 leader 的管理消息投递给董事长助理。
func (s *Service) DeliverManagementMessageToAssistant(ctx context.Context, sourceConversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, content string, metadata map[string]any, toolPermissionMode string) (domain.ID, domain.ID, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return "", "", fmt.Errorf("content is required")
	}
	conversation, assistant, err := s.findAssistantConversation(ctx)
	if err != nil {
		return "", "", err
	}
	return s.deliverManagementMessage(ctx, sourceConversationID, sourceRunID, fromAgent, conversation, assistant, content, metadata, toolPermissionMode)
}

// DeliverCompanyMessageToEmployee 按员工工号和姓名投递公司消息，并执行跨团队权限检查。
func (s *Service) DeliverCompanyMessageToEmployee(ctx context.Context, sourceConversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, targetEmployeeID domain.ID, targetEmployeeName string, content string, metadata map[string]any, toolPermissionMode string) (domain.ID, domain.ID, error) {
	content = strings.TrimSpace(content)
	targetEmployeeName = strings.TrimSpace(targetEmployeeName)
	if targetEmployeeID == "" {
		return "", "", fmt.Errorf("target_employee_id is required")
	}
	if targetEmployeeName == "" {
		return "", "", fmt.Errorf("target_employee_name is required")
	}
	if content == "" {
		return "", "", fmt.Errorf("content is required")
	}
	sourceConversation, err := s.Store.GetConversation(ctx, sourceConversationID)
	if err != nil {
		return "", "", err
	}
	sourceEmployee, err := s.sourceEmployee(ctx, sourceConversation, fromAgent.ID)
	if err != nil {
		return "", "", err
	}
	targetEmployee, err := s.Store.GetEmployee(ctx, targetEmployeeID)
	if err != nil {
		return "", "", err
	}
	if targetEmployee.Status != domain.EmployeeStatusActive {
		return "", "", fmt.Errorf("目标员工已停用，无法发送消息")
	}
	if !employeeNameMatches(targetEmployee.Name, targetEmployeeName) {
		return "", "", fmt.Errorf("目标员工姓名和工号不匹配")
	}
	if !canSendCompanyMessage(sourceEmployee, targetEmployee) {
		return "", "", fmt.Errorf("当前职位无权向员工 %s 发送跨公司消息", targetEmployee.ID)
	}
	targetConversation, err := s.Store.GetConversation(ctx, targetEmployee.ConversationID)
	if err != nil {
		return "", "", err
	}
	targetParticipant, ok := findConversationAgentByEmployee(targetConversation.Participants, targetEmployee.ID)
	if !ok {
		return "", "", fmt.Errorf("目标员工 %s 当前没有可投递的会话参与者", targetEmployee.ID)
	}
	companyMetadata := cloneMetadata(metadata)
	if companyMetadata == nil {
		companyMetadata = map[string]any{}
	}
	companyMetadata["company_channel"] = true
	companyMetadata["source_employee_id"] = string(sourceEmployee.ID)
	companyMetadata["target_employee_id"] = string(targetEmployee.ID)
	companyMetadata["target_employee_name"] = targetEmployee.Name
	return s.deliverManagementMessage(ctx, sourceConversationID, sourceRunID, fromAgent, targetConversation, targetParticipant, content, companyMetadata, toolPermissionMode)
}

func (s *Service) deliverManagementMessage(ctx context.Context, sourceConversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, targetConversation domain.Conversation, target domain.ConversationAgent, content string, metadata map[string]any, toolPermissionMode string) (domain.ID, domain.ID, error) {
	if s == nil || s.Store == nil {
		return "", "", fmt.Errorf("missing conversation gateway")
	}
	sourceName := fromAgent.Name
	if sourceName == "" {
		sourceName = fromAgent.ID
	}
	managementMetadata := cloneMetadata(metadata)
	if managementMetadata == nil {
		managementMetadata = map[string]any{}
	}
	managementMetadata["management_channel"] = true
	if sourceConversationID != "" {
		managementMetadata["source_conversation_id"] = string(sourceConversationID)
	}
	message := domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: targetConversation.ID,
		AgentID:        target.ID,
		Role:           domain.RoleUser,
		RunID:          sourceRunID,
		CreatedAt:      time.Now().UTC(),
	}
	message.Content = []domain.ContentBlock{{
		Type: domain.ContentText,
		Text: renderAgentMessageNotice(sourceName, fromAgent.ID, message.ID, managementMetadata),
	}}
	noticeContent := message.Content[0].Text
	eventRunID, active := s.activeRunID(ctx, targetConversation.ID, target.ID)
	precreatedRun := false
	if !active {
		eventRunID = domain.NewID("run")
		if err := s.Store.CreateRun(ctx, domain.Run{
			ID:             eventRunID,
			ConversationID: targetConversation.ID,
			AgentID:        target.ID,
			UserMessageID:  message.ID,
			Status:         domain.RunQueued,
			CreatedAt:      message.CreatedAt,
		}); err != nil {
			return "", "", err
		}
		precreatedRun = true
	}
	startedRunID, err := s.deliverToAgentWithRunID(ctx, targetConversation, target.ID, message, "", toolPermissionMode, eventRunID, precreatedRun)
	if err != nil {
		return "", "", err
	}
	if startedRunID != "" {
		eventRunID = startedRunID
	}
	if eventRunID == "" {
		eventRunID = sourceRunID
	}
	if err := s.publishManagementMessageDelivered(ctx, targetConversation.ID, eventRunID, fromAgent, target, message.ID, content, noticeContent, managementMetadata); err != nil {
		return "", "", err
	}
	return message.ID, startedRunID, nil
}

func (s *Service) sourceEmployee(ctx context.Context, conversation domain.Conversation, agentID string) (domain.Employee, error) {
	for _, participant := range conversation.Participants {
		if participant.ID != agentID {
			continue
		}
		if strings.TrimSpace(participant.EmployeeID) == "" {
			return domain.Employee{}, fmt.Errorf("当前 Agent 尚未绑定员工工号")
		}
		return s.Store.GetEmployee(ctx, domain.ID(participant.EmployeeID))
	}
	return domain.Employee{}, fmt.Errorf("当前 Agent 不在源会话中")
}

func findConversationAgentByEmployee(agents []domain.ConversationAgent, employeeID domain.ID) (domain.ConversationAgent, bool) {
	for _, agent := range agents {
		if agent.EmployeeID == string(employeeID) {
			return agent, true
		}
	}
	return domain.ConversationAgent{}, false
}

func canSendCompanyMessage(source domain.Employee, target domain.Employee) bool {
	if source.ID == "" || target.ID == "" || source.ID == target.ID {
		return false
	}
	switch source.Role {
	case domain.EmployeeRoleChairman:
		return true
	case domain.EmployeeRoleExecutiveAssistant:
		return target.Role == domain.EmployeeRoleTeamLeader
	case domain.EmployeeRoleTeamLeader:
		return sameEmployeeTeam(source, target) || target.Role == domain.EmployeeRoleTeamLeader || target.Role == domain.EmployeeRoleExecutiveAssistant
	default:
		return sameEmployeeTeam(source, target)
	}
}

func sameEmployeeTeam(left domain.Employee, right domain.Employee) bool {
	return strings.TrimSpace(left.TeamID) != "" && left.TeamID == right.TeamID
}

func employeeNameMatches(stored string, provided string) bool {
	return strings.EqualFold(strings.TrimSpace(stored), strings.TrimSpace(provided))
}

func (s *Service) findTeamLeaderConversation(ctx context.Context, workspacePath string, teamName string) (domain.Conversation, domain.ConversationAgent, error) {
	conversations, err := s.Store.ListConversations(ctx)
	if err != nil {
		return domain.Conversation{}, domain.ConversationAgent{}, err
	}
	for _, conversation := range conversations {
		if conversation.Kind == domain.ConversationKindCompany {
			continue
		}
		if !managementWorkspaceMatches(conversation.WorkspacePath, workspacePath) || !managementTeamMatches(conversation.Team, teamName) {
			continue
		}
		if leader, ok := conversationLeader(conversation); ok {
			return conversation, leader, nil
		}
	}
	return domain.Conversation{}, domain.ConversationAgent{}, fmt.Errorf("team leader not found: %s/%s", workspacePath, teamName)
}

func managementWorkspaceMatches(conversationWorkspacePath string, targetWorkspacePath string) bool {
	conversationPath := normalizeManagementPath(conversationWorkspacePath)
	targetPath := normalizeManagementPath(targetWorkspacePath)
	if conversationPath == "" || targetPath == "" {
		return false
	}
	if conversationPath == targetPath {
		return true
	}
	return filepath.Base(conversationPath) == targetPath || filepath.Base(targetPath) == filepath.Base(conversationPath)
}

func managementTeamMatches(team domain.ConversationTeam, targetTeamName string) bool {
	target := normalizeManagementLabel(targetTeamName)
	if target == "" {
		return false
	}
	return normalizeManagementLabel(team.Name) == target || normalizeManagementLabel(team.ID) == target
}

func normalizeManagementPath(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	return filepath.Clean(value)
}

func normalizeManagementLabel(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func (s *Service) findAssistantConversation(ctx context.Context) (domain.Conversation, domain.ConversationAgent, error) {
	settings, err := s.Store.GetSettings(ctx)
	if err != nil {
		return domain.Conversation{}, domain.ConversationAgent{}, err
	}
	assistantID := strings.TrimSpace(settings.Company.Assistant.AgentID)
	if assistantID == "" {
		assistantID = "executive_assistant"
	}
	conversations, err := s.Store.ListConversations(ctx)
	if err != nil {
		return domain.Conversation{}, domain.ConversationAgent{}, err
	}
	for _, conversation := range conversations {
		if conversation.Kind != domain.ConversationKindCompany {
			continue
		}
		for _, participant := range conversation.Participants {
			if participant.ID == assistantID || participant.Type == assistantID {
				return conversation, participant, nil
			}
		}
	}
	return domain.Conversation{}, domain.ConversationAgent{}, fmt.Errorf("董事长助理会话尚未创建")
}

func (s *Service) deliverToAgent(ctx context.Context, conversation domain.Conversation, agentID string, message domain.Message, reasoningEffort string, toolPermissionMode string) (domain.ID, error) {
	return s.deliverToAgentWithRunID(ctx, conversation, agentID, message, reasoningEffort, toolPermissionMode, "", false)
}

func (s *Service) deliverToAgentWithRunID(ctx context.Context, conversation domain.Conversation, agentID string, message domain.Message, reasoningEffort string, toolPermissionMode string, preferredRunID domain.ID, runAlreadyCreated bool) (domain.ID, error) {
	if activeRunID, ok := s.activeRunID(ctx, conversation.ID, agentID); ok && (!runAlreadyCreated || activeRunID != preferredRunID) {
		if s.Inbox == nil {
			return "", fmt.Errorf("missing agent inbox")
		}
		s.Inbox.Add(message)
		return "", nil
	}
	runID := preferredRunID
	if runID == "" {
		runID = domain.NewID("run")
	}
	if runAlreadyCreated {
		message.RunID = runID
	}
	if err := s.Store.AddMessage(ctx, message); err != nil {
		return "", err
	}
	if s.Runtime == nil {
		return "", nil
	}
	input := runtime.RunInput{
		RunID:              runID,
		ConversationID:     conversation.ID,
		AgentID:            domain.ID(agentID),
		MessageID:          message.ID,
		ReasoningEffort:    reasoningEffort,
		ToolPermissionMode: toolPermissionMode,
	}
	if s.StartRun != nil {
		s.StartRun(runID, input)
	} else {
		go func() {
			_, _ = s.Runtime.Run(context.Background(), input)
		}()
	}
	return runID, nil
}

func (s *Service) agentIsRunning(ctx context.Context, conversationID domain.ID, agentID string) bool {
	_, ok := s.activeRunID(ctx, conversationID, agentID)
	return ok
}

func (s *Service) activeRunID(ctx context.Context, conversationID domain.ID, agentID string) (domain.ID, bool) {
	runs, err := s.Store.ListRunsByConversation(ctx, conversationID)
	if err != nil {
		return "", false
	}
	for _, run := range runs {
		if run.AgentID != agentID {
			continue
		}
		switch run.Status {
		case domain.RunCompleted, domain.RunCancelled, domain.RunFailed:
			continue
		default:
			return run.ID, true
		}
	}
	return "", false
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

func (s *Service) publishGroupMessageDelivered(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, targets []domain.ConversationAgent, groupMessageID domain.ID, messages map[string]domain.Message, content string, metadata map[string]any) error {
	sourceName := fromAgent.Name
	if sourceName == "" {
		sourceName = fromAgent.ID
	}
	toAgentIDs := make([]string, 0, len(targets))
	toAgentNames := make([]string, 0, len(targets))
	messageIDs := make(map[string]any, len(targets))
	noticeContents := make(map[string]any, len(targets))
	for _, target := range targets {
		message := messages[target.ID]
		toAgentIDs = append(toAgentIDs, target.ID)
		toAgentNames = append(toAgentNames, target.Name)
		messageIDs[target.ID] = string(message.ID)
		if len(message.Content) > 0 {
			noticeContents[target.ID] = message.Content[0].Text
		}
	}
	payload := map[string]any{
		"scope":          "group",
		"groupMessageId": groupMessageID,
		"messageId":      groupMessageID,
		"messageIds":     messageIDs,
		"fromAgentId":    fromAgent.ID,
		"fromAgentName":  sourceName,
		"toAgentIds":     toAgentIDs,
		"toAgentNames":   toAgentNames,
		"content":        content,
		"noticeContents": noticeContents,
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

func (s *Service) publishManagementMessageDelivered(ctx context.Context, conversationID domain.ID, runID domain.ID, fromAgent domain.AgentConfig, target domain.ConversationAgent, messageID domain.ID, content string, noticeContent string, metadata map[string]any) error {
	sourceName := fromAgent.Name
	if sourceName == "" {
		sourceName = fromAgent.ID
	}
	payload := map[string]any{
		"scope":         "management",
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
		RunID:          runID,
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

func (s *Service) appendUserGroupMessageEvents(ctx context.Context, conversationID domain.ID, runIDs []domain.ID, groupMessageID domain.ID, messages map[string]domain.Message, content string, userName string, userRole string) error {
	toAgentIDs := make([]string, 0, len(messages))
	messageIDs := make(map[string]any, len(messages))
	noticeContents := make(map[string]any, len(messages))
	for agentID, message := range messages {
		toAgentIDs = append(toAgentIDs, agentID)
		messageIDs[agentID] = string(message.ID)
		if len(message.Content) > 0 {
			noticeContents[agentID] = message.Content[0].Text
		}
	}
	payload := map[string]any{
		"scope":          "group",
		"groupMessageId": groupMessageID,
		"messageId":      groupMessageID,
		"messageIds":     messageIDs,
		"fromAgentId":    "user",
		"fromAgentName":  userName,
		"fromAgentRole":  userRole,
		"toAgentIds":     toAgentIDs,
		"content":        content,
		"noticeContents": noticeContents,
	}
	seen := map[domain.ID]bool{}
	for _, runID := range runIDs {
		if runID == "" || seen[runID] {
			continue
		}
		seen[runID] = true
		event := domain.Event{
			ID:             domain.NewID("evt"),
			Type:           domain.EventAgentMessageDelivered,
			RunID:          runID,
			ConversationID: conversationID,
			Payload:        payload,
			CreatedAt:      time.Now().UTC(),
		}
		if err := s.Store.AppendEvent(ctx, event); err != nil {
			return err
		}
		if s.Events != nil {
			if err := s.Events.Publish(ctx, event); err != nil {
				return err
			}
		}
	}
	return nil
}

func renderAgentMessageNotice(sourceName string, fromAgentID string, messageID domain.ID, metadata map[string]any) string {
	payload := map[string]any{
		"type":            "agent_message_notice",
		"system_message":  fmt.Sprintf("收到来自 %q 的消息。", sourceName),
		"from_agent_id":   fromAgentID,
		"from_agent_name": sourceName,
		"message_id":      messageID,
		"read_tool":       "read_message",
		"instruction":     fmt.Sprintf("请调用 %q 并传入 message_id 读取完整消息。", "read_message"),
	}
	if len(metadata) > 0 {
		payload["metadata"] = cloneMetadata(metadata)
	}
	encoded, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Sprintf(`{"type":"agent_message_notice","from_agent_id":%q,"message_id":%q,"read_tool":"read_message"}`, fromAgentID, messageID)
	}
	return string(encoded)
}

func renderGroupMessageNotice(sourceName string, fromAgentID string, sourceRole string, groupMessageID domain.ID, messageID domain.ID, metadata map[string]any) string {
	payload := map[string]any{
		"type":             "agent_message_notice",
		"scope":            "group",
		"system_message":   fmt.Sprintf("群聊收到来自 %q 的消息。", sourceName),
		"from_agent_id":    fromAgentID,
		"from_agent_name":  sourceName,
		"group_message_id": groupMessageID,
		"message_id":       messageID,
		"read_tool":        "read_message",
		"instruction":      fmt.Sprintf("请调用 %q 并传入 message_id 读取完整群聊消息。", "read_message"),
	}
	if strings.TrimSpace(sourceRole) != "" {
		payload["from_agent_role"] = strings.TrimSpace(sourceRole)
	}
	if len(metadata) > 0 {
		payload["metadata"] = cloneMetadata(metadata)
	}
	encoded, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Sprintf(`{"type":"agent_message_notice","scope":"group","from_agent_id":%q,"group_message_id":%q,"message_id":%q,"read_tool":"read_message"}`, fromAgentID, groupMessageID, messageID)
	}
	return string(encoded)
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

func contentBlocksText(blocks []domain.ContentBlock) string {
	var builder strings.Builder
	for _, block := range blocks {
		switch block.Type {
		case domain.ContentText:
			builder.WriteString(block.Text)
		case domain.ContentImageURL:
			if builder.Len() > 0 {
				builder.WriteString("\n")
			}
			builder.WriteString("[图片]")
		}
	}
	return strings.TrimSpace(builder.String())
}

func conversationUserIdentity(conversation domain.Conversation) (string, string) {
	name := strings.TrimSpace(conversation.Team.UserIdentity.Name)
	role := strings.TrimSpace(conversation.Team.UserIdentity.Role)
	if name == "" {
		name = "我"
	}
	if role == "" {
		role = "用户"
	}
	return name, role
}

func userDisplayName(name string, role string) string {
	name = strings.TrimSpace(name)
	role = strings.TrimSpace(role)
	if name == "" {
		name = "我"
	}
	if role == "" {
		return name
	}
	return fmt.Sprintf("%s（%s）", name, role)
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

func conversationLeader(conversation domain.Conversation) (domain.ConversationAgent, bool) {
	for _, agent := range conversation.Participants {
		if agent.IsLeader {
			return agent, true
		}
	}
	if len(conversation.Participants) > 0 {
		return conversation.Participants[0], true
	}
	return domain.ConversationAgent{}, false
}
