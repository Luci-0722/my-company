package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/permissions"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

// Service 是会话内消息网关，统一处理用户消息和 Agent 间消息投递。
type Service struct {
	Store    store.Store
	Events   events.Publisher
	Inbox    runtime.AgentInbox
	Runtime  *runtime.Runtime
	Notices  MessageNoticeSink
	StartRun func(runID domain.ID, input runtime.RunInput)

	// deliveryReservationMu 保护所有用户消息投递的 run reservation 区段。
	deliveryReservationMu sync.Mutex
}

// MessageNoticeSink 接收消息投递产生的未读提醒。
type MessageNoticeSink interface {
	AgentMessageDelivered(ctx context.Context, conversation domain.Conversation, runID domain.ID, messageID domain.ID, fromName string, target domain.ConversationAgent, content string) error
	GroupMessageDelivered(ctx context.Context, conversation domain.Conversation, runID domain.ID, groupMessageID domain.ID, fromName string, content string) error
	CompanyMessageDelivered(ctx context.Context, targetConversation domain.Conversation, runID domain.ID, messageID domain.ID, fromName string, target domain.ConversationAgent, content string) error
}

// UserMessageResult 描述用户消息的投递结果。
type UserMessageResult struct {
	Message domain.Message
	RunID   domain.ID
}

// ErrAgentBusy 表示目标 Agent 正在运行，当前消息未被投递。
var ErrAgentBusy = errors.New("agent is busy")

const groupMessageTargetName = "group"

type deliveryOptions struct {
	rejectActiveAgent bool
	externalSender    *domain.ExternalChairmanSource
}

// messagePersistenceError 标记用户消息持久化失败，供 reservation 回滚使用。
type messagePersistenceError struct {
	err error
}

func (e *messagePersistenceError) Error() string {
	return e.err.Error()
}

func (e *messagePersistenceError) Unwrap() error {
	return e.err
}

type messageSenderInfo struct {
	AgentID        string
	AgentName      string
	AgentType      string
	EmployeeID     string
	EmployeeName   string
	Title          string
	Role           string
	ConversationID string
	TeamID         string
	TeamName       string
}

// DeliverUserMessage 将用户消息投递给会话内指定 Agent。
func (s *Service) DeliverUserMessage(ctx context.Context, conversationID domain.ID, targetAgentID string, content []domain.ContentBlock, reasoningEffort string, toolPermissionMode string) (UserMessageResult, error) {
	return s.deliverUserMessage(ctx, conversationID, targetAgentID, content, reasoningEffort, toolPermissionMode, deliveryOptions{})
}

// DeliverUserMessageWhenIdle 仅在目标 Agent 空闲时投递用户消息。
func (s *Service) DeliverUserMessageWhenIdle(ctx context.Context, conversationID domain.ID, targetAgentID string, content []domain.ContentBlock, reasoningEffort string, toolPermissionMode string) (UserMessageResult, error) {
	return s.deliverUserMessage(ctx, conversationID, targetAgentID, content, reasoningEffort, toolPermissionMode, deliveryOptions{rejectActiveAgent: true})
}

// DeliverExternalChairmanMessageWhenIdle 使用服务端可信身份向原公司会话投递访客消息。
func (s *Service) DeliverExternalChairmanMessageWhenIdle(ctx context.Context, conversationID domain.ID, targetAgentID string, content []domain.ContentBlock, reasoningEffort string, toolPermissionMode string, source domain.ExternalChairmanSource) (UserMessageResult, error) {
	return s.deliverUserMessage(ctx, conversationID, targetAgentID, content, reasoningEffort, toolPermissionMode, deliveryOptions{
		rejectActiveAgent: true,
		externalSender:    &source,
	})
}

func (s *Service) deliverUserMessage(ctx context.Context, conversationID domain.ID, targetAgentID string, content []domain.ContentBlock, reasoningEffort string, toolPermissionMode string, options deliveryOptions) (UserMessageResult, error) {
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
		return s.deliverUserGroupMessage(ctx, conversation, content, reasoningEffort, toolPermissionMode, options.externalSender)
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
	if options.externalSender != nil {
		message.ApplyExternalChairmanSource(*options.externalSender)
	}
	preferredRunID, runAlreadyCreated, err := s.reserveUserMessageRun(
		ctx,
		conversation.ID,
		targetAgentID,
		message,
		options.rejectActiveAgent,
	)
	if err != nil {
		return UserMessageResult{}, err
	}
	runID, err := s.deliverToAgentWithRunIDAndOptions(ctx, conversation, targetAgentID, message, reasoningEffort, toolPermissionMode, preferredRunID, runAlreadyCreated, options)
	if err != nil {
		if runAlreadyCreated {
			rollbackErr := s.cancelReservedRun(context.WithoutCancel(ctx), preferredRunID)
			var persistenceErr *messagePersistenceError
			if errors.As(err, &persistenceErr) {
				if rollbackErr != nil {
					return UserMessageResult{}, errors.Join(persistenceErr.err, rollbackErr)
				}
				return UserMessageResult{}, persistenceErr.err
			}
			if rollbackErr != nil {
				return UserMessageResult{}, errors.Join(err, rollbackErr)
			}
		}
		return UserMessageResult{}, err
	}
	return UserMessageResult{Message: message, RunID: runID}, nil
}

// DeliverSystemMessageToAgent 将系统内部通知直接投递给目标 Agent。
func (s *Service) DeliverSystemMessageToAgent(ctx context.Context, conversationID domain.ID, targetAgentID string, content string) (domain.ID, error) {
	if s == nil || s.Store == nil {
		return "", fmt.Errorf("missing conversation gateway")
	}
	targetAgentID = strings.TrimSpace(targetAgentID)
	content = strings.TrimSpace(content)
	if targetAgentID == "" {
		return "", fmt.Errorf("target_agent_id is required")
	}
	if content == "" {
		return "", fmt.Errorf("content is required")
	}
	conversation, err := s.Store.GetConversation(ctx, conversationID)
	if err != nil {
		return "", err
	}
	if _, ok := findConversationAgent(conversation.Participants, targetAgentID); !ok {
		return "", fmt.Errorf("Agent %s is not in the current discussion", targetAgentID)
	}
	message := domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: conversation.ID,
		AgentID:        targetAgentID,
		Role:           domain.RoleUser,
		Content:        []domain.ContentBlock{{Type: domain.ContentText, Text: renderSystemMessage(content)}},
		CreatedAt:      time.Now().UTC(),
	}
	return s.deliverToAgent(ctx, conversation, targetAgentID, message, "", "")
}

func (s *Service) reserveUserMessageRun(ctx context.Context, conversationID domain.ID, agentID string, message domain.Message, rejectActiveAgent bool) (domain.ID, bool, error) {
	s.deliveryReservationMu.Lock()
	defer s.deliveryReservationMu.Unlock()

	if activeRunID, ok, err := s.activeRunIDWithError(ctx, conversationID, agentID); err != nil {
		return "", false, err
	} else if ok {
		if rejectActiveAgent {
			return "", false, ErrAgentBusy
		}
		return activeRunID, false, nil
	}
	runID := domain.NewID("run")
	if err := s.Store.CreateRun(ctx, domain.Run{
		ID:             runID,
		ConversationID: conversationID,
		AgentID:        agentID,
		UserMessageID:  message.ID,
		Status:         domain.RunQueued,
		CreatedAt:      message.CreatedAt,
	}); err != nil {
		return "", false, err
	}
	return runID, true, nil
}

func (s *Service) cancelReservedRun(ctx context.Context, runID domain.ID) error {
	run, err := s.Store.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	run.Status = domain.RunCancelled
	run.FinishedAt = time.Now().UTC()
	run.Error = "消息保存失败，运行未启动"
	return s.Store.UpdateRun(ctx, run)
}

func (s *Service) deliverUserGroupMessage(ctx context.Context, conversation domain.Conversation, content []domain.ContentBlock, reasoningEffort string, toolPermissionMode string, externalSender *domain.ExternalChairmanSource) (UserMessageResult, error) {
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
	if externalSender != nil {
		publicMessage.ApplyExternalChairmanSource(*externalSender)
	}
	if err := s.Store.AddMessage(ctx, publicMessage); err != nil {
		return UserMessageResult{}, err
	}
	messages := make(map[string]domain.Message, len(conversation.Participants))
	runIDs := make(map[string]domain.ID, len(conversation.Participants))
	eventRunIDs := make([]domain.ID, 0, len(conversation.Participants))
	precreatedRunIDs := map[domain.ID]bool{}
	userName, userRole := s.conversationOwnerIdentity(ctx, conversation)
	for _, participant := range conversation.Participants {
		notice := domain.Message{
			ID:             domain.NewID("msg"),
			ConversationID: conversation.ID,
			AgentID:        participant.ID,
			Role:           domain.RoleUser,
			CreatedAt:      publicMessage.CreatedAt,
		}
		if externalSender != nil {
			notice.ApplyExternalChairmanSource(*externalSender)
		}
		notice.Content = []domain.ContentBlock{{
			Type: domain.ContentText,
			Text: renderGroupMessageNotice(userSenderInfo(userName, userRole), publicMessage.ID, notice.ID, nil),
		}}
		runID, created, err := s.reserveUserMessageRun(ctx, conversation.ID, participant.ID, notice, false)
		if err != nil {
			if rollbackErr := s.cancelUnstartedReservations(context.WithoutCancel(ctx), precreatedRunIDs, nil); rollbackErr != nil {
				return UserMessageResult{}, errors.Join(err, rollbackErr)
			}
			return UserMessageResult{}, err
		}
		if created {
			precreatedRunIDs[runID] = true
		}
		messages[participant.ID] = notice
		runIDs[participant.ID] = runID
		eventRunIDs = append(eventRunIDs, runID)
	}
	if err := s.appendUserGroupMessageEvents(ctx, conversation.ID, eventRunIDs, publicMessage.ID, messages, contentBlocksText(content), userName, userRole); err != nil {
		if rollbackErr := s.cancelUnstartedReservations(context.WithoutCancel(ctx), precreatedRunIDs, nil); rollbackErr != nil {
			return UserMessageResult{}, errors.Join(err, rollbackErr)
		}
		return UserMessageResult{}, err
	}
	var firstRunID domain.ID
	startedReservations := map[domain.ID]bool{}
	for _, participant := range conversation.Participants {
		reservedRunID := runIDs[participant.ID]
		runID, err := s.deliverToAgentWithRunID(ctx, conversation, participant.ID, messages[participant.ID], reasoningEffort, toolPermissionMode, reservedRunID, precreatedRunIDs[reservedRunID])
		if err != nil {
			if rollbackErr := s.cancelUnstartedReservations(context.WithoutCancel(ctx), precreatedRunIDs, startedReservations); rollbackErr != nil {
				return UserMessageResult{}, errors.Join(err, rollbackErr)
			}
			return UserMessageResult{}, err
		}
		if precreatedRunIDs[reservedRunID] {
			startedReservations[reservedRunID] = true
		}
		if firstRunID == "" && runID != "" {
			firstRunID = runID
		}
	}
	return UserMessageResult{Message: publicMessage, RunID: firstRunID}, nil
}

func (s *Service) cancelUnstartedReservations(ctx context.Context, reservations map[domain.ID]bool, started map[domain.ID]bool) error {
	var rollbackErr error
	for runID, reserved := range reservations {
		if !reserved || started[runID] {
			continue
		}
		if err := s.cancelReservedRun(ctx, runID); err != nil {
			rollbackErr = errors.Join(rollbackErr, err)
		}
	}
	return rollbackErr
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
	sender := s.messageSenderInfo(ctx, conversation, fromAgent)
	metadata = withReplyInstruction(metadata, sender)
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
		Text: renderAgentMessageNotice(sender, message.ID, metadata),
	}}
	noticeContent := message.Content[0].Text
	if err := s.publishAgentMessageDelivered(ctx, conversation.ID, sourceRunID, sender, target, message.ID, content, noticeContent, metadata); err != nil {
		return "", "", err
	}
	s.createAgentMessageNotice(ctx, conversation, sourceRunID, message.ID, sender.displayName(), target, content)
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
	sender := s.messageSenderInfo(ctx, conversation, fromAgent)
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
			Text: renderGroupMessageNotice(sender, groupMessageID, message.ID, metadata),
		}}
		targets = append(targets, participant)
		messages[participant.ID] = message
	}
	if len(targets) == 0 {
		return "", nil, fmt.Errorf("group has no recipients")
	}
	if err := s.publishGroupMessageDelivered(ctx, conversation.ID, sourceRunID, sender, targets, groupMessageID, messages, content, metadata); err != nil {
		return "", nil, err
	}
	s.createGroupMessageNotice(ctx, conversation, sourceRunID, groupMessageID, sender.displayName(), content)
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
	if !(permissions.CompanyRolePolicy{}).CanSendMessage(sourceEmployee, targetEmployee) {
		return "", "", fmt.Errorf("无权限向员工 %s 发送消息", targetEmployee.ID)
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
	return s.deliverCompanyMessage(ctx, sourceConversation, sourceRunID, fromAgent, targetConversation, targetParticipant, content, companyMetadata, toolPermissionMode)
}

func (s *Service) deliverCompanyMessage(ctx context.Context, sourceConversation domain.Conversation, sourceRunID domain.ID, fromAgent domain.AgentConfig, targetConversation domain.Conversation, target domain.ConversationAgent, content string, metadata map[string]any, toolPermissionMode string) (domain.ID, domain.ID, error) {
	if s == nil || s.Store == nil {
		return "", "", fmt.Errorf("missing conversation gateway")
	}
	sender := s.messageSenderInfo(ctx, sourceConversation, fromAgent)
	companyMetadata := cloneMetadata(metadata)
	if companyMetadata == nil {
		companyMetadata = map[string]any{}
	}
	companyMetadata["company_channel"] = true
	companyMetadata = withReplyInstruction(companyMetadata, sender)
	if sourceConversation.TeamID != "" {
		companyMetadata["source_team_id"] = sourceConversation.TeamID
	}
	if sourceConversation.Team.Name != "" {
		companyMetadata["source_team_name"] = sourceConversation.Team.Name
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
		Text: renderAgentMessageNotice(sender, message.ID, companyMetadata),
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
	if err := s.publishCompanyMessageDelivered(ctx, targetConversation.ID, eventRunID, sender, target, message.ID, content, noticeContent, companyMetadata); err != nil {
		return "", "", err
	}
	s.createCompanyMessageNotice(ctx, targetConversation, eventRunID, message.ID, sender.displayName(), target, content)
	return message.ID, startedRunID, nil
}

func (s *Service) createAgentMessageNotice(ctx context.Context, conversation domain.Conversation, runID domain.ID, messageID domain.ID, fromName string, target domain.ConversationAgent, content string) {
	if s.Notices == nil {
		return
	}
	_ = s.Notices.AgentMessageDelivered(ctx, conversation, runID, messageID, fromName, target, content)
}

func (s *Service) createGroupMessageNotice(ctx context.Context, conversation domain.Conversation, runID domain.ID, groupMessageID domain.ID, fromName string, content string) {
	if s.Notices == nil {
		return
	}
	_ = s.Notices.GroupMessageDelivered(ctx, conversation, runID, groupMessageID, fromName, content)
}

func (s *Service) createCompanyMessageNotice(ctx context.Context, targetConversation domain.Conversation, runID domain.ID, messageID domain.ID, fromName string, target domain.ConversationAgent, content string) {
	if s.Notices == nil {
		return
	}
	_ = s.Notices.CompanyMessageDelivered(ctx, targetConversation, runID, messageID, fromName, target, content)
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

func employeeNameMatches(stored string, provided string) bool {
	return strings.EqualFold(strings.TrimSpace(stored), strings.TrimSpace(provided))
}

func (s *Service) deliverToAgent(ctx context.Context, conversation domain.Conversation, agentID string, message domain.Message, reasoningEffort string, toolPermissionMode string) (domain.ID, error) {
	return s.deliverToAgentWithOptions(ctx, conversation, agentID, message, reasoningEffort, toolPermissionMode, deliveryOptions{})
}

func (s *Service) deliverToAgentWithOptions(ctx context.Context, conversation domain.Conversation, agentID string, message domain.Message, reasoningEffort string, toolPermissionMode string, options deliveryOptions) (domain.ID, error) {
	return s.deliverToAgentWithRunIDAndOptions(ctx, conversation, agentID, message, reasoningEffort, toolPermissionMode, "", false, options)
}

func (s *Service) deliverToAgentWithRunID(ctx context.Context, conversation domain.Conversation, agentID string, message domain.Message, reasoningEffort string, toolPermissionMode string, preferredRunID domain.ID, runAlreadyCreated bool) (domain.ID, error) {
	return s.deliverToAgentWithRunIDAndOptions(ctx, conversation, agentID, message, reasoningEffort, toolPermissionMode, preferredRunID, runAlreadyCreated, deliveryOptions{})
}

func (s *Service) deliverToAgentWithRunIDAndOptions(ctx context.Context, conversation domain.Conversation, agentID string, message domain.Message, reasoningEffort string, toolPermissionMode string, preferredRunID domain.ID, runAlreadyCreated bool, options deliveryOptions) (domain.ID, error) {
	if s.Inbox == nil {
		return "", fmt.Errorf("missing agent inbox")
	}
	if activeRunID, ok := s.activeRunID(ctx, conversation.ID, agentID); ok && (!runAlreadyCreated || activeRunID != preferredRunID) {
		if options.rejectActiveAgent {
			return "", ErrAgentBusy
		}
		if err := s.Inbox.Add(ctx, message); err != nil {
			return "", err
		}
		s.scheduleIdleInboxWake(conversation, agentID, toolPermissionMode)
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
		if runAlreadyCreated {
			return "", &messagePersistenceError{err: err}
		}
		return "", err
	}
	if isAgentMessageNotice(message) {
		if err := s.publishMessageAdded(ctx, conversation.ID, runID, message); err != nil {
			return "", err
		}
	}
	if s.Runtime == nil {
		return "", fmt.Errorf("missing agent runtime")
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
		go s.runFallback(input)
	}
	return runID, nil
}

func (s *Service) runFallback(input runtime.RunInput) {
	if _, err := s.Runtime.Run(context.Background(), input); err != nil {
		_ = s.finishFallbackRun(context.Background(), input.RunID, err)
	}
}

func (s *Service) finishFallbackRun(ctx context.Context, runID domain.ID, runErr error) error {
	run, err := s.Store.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	switch run.Status {
	case domain.RunCompleted, domain.RunCancelled, domain.RunFailed:
		return nil
	}
	eventType := domain.EventRunFailed
	if errors.Is(runErr, context.Canceled) {
		run.Status = domain.RunCancelled
		eventType = domain.EventRunCancelled
	} else {
		run.Status = domain.RunFailed
	}
	run.FinishedAt = time.Now().UTC()
	run.Error = runErr.Error()
	if err := s.Store.UpdateRun(ctx, run); err != nil {
		return err
	}
	event := domain.Event{
		ID:             domain.NewID("evt"),
		Type:           eventType,
		RunID:          run.ID,
		ConversationID: run.ConversationID,
		Payload:        map[string]any{"error": runErr.Error()},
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

func (s *Service) scheduleIdleInboxWake(conversation domain.Conversation, agentID string, toolPermissionMode string) {
	if s == nil || s.Inbox == nil || s.Runtime == nil {
		return
	}
	go func() {
		time.Sleep(80 * time.Millisecond)
		ctx := context.Background()
		if s.agentIsRunning(ctx, conversation.ID, agentID) {
			return
		}
		hasPending, err := s.Inbox.HasPending(ctx, conversation.ID, agentID)
		if err != nil || !hasPending {
			return
		}
		runID := domain.NewID("run")
		input := runtime.RunInput{
			RunID:              runID,
			ConversationID:     conversation.ID,
			AgentID:            domain.ID(agentID),
			ToolPermissionMode: toolPermissionMode,
		}
		if s.StartRun != nil {
			s.StartRun(runID, input)
			return
		}
		_, _ = s.Runtime.Run(ctx, input)
	}()
}

func (s *Service) publishMessageAdded(ctx context.Context, conversationID domain.ID, runID domain.ID, message domain.Message) error {
	event := domain.Event{
		ID:             domain.NewID("evt"),
		Type:           domain.EventMessageAdded,
		RunID:          runID,
		ConversationID: conversationID,
		Payload: map[string]any{
			"message": message,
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

func isAgentMessageNotice(message domain.Message) bool {
	if len(message.Content) == 0 {
		return false
	}
	var payload struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal([]byte(message.Content[0].Text), &payload); err != nil {
		return false
	}
	return payload.Type == "agent_message_notice"
}

func (s *Service) agentIsRunning(ctx context.Context, conversationID domain.ID, agentID string) bool {
	_, ok := s.activeRunID(ctx, conversationID, agentID)
	return ok
}

func (s *Service) activeRunID(ctx context.Context, conversationID domain.ID, agentID string) (domain.ID, bool) {
	runID, ok, _ := s.activeRunIDWithError(ctx, conversationID, agentID)
	return runID, ok
}

func (s *Service) activeRunIDWithError(ctx context.Context, conversationID domain.ID, agentID string) (domain.ID, bool, error) {
	runs, err := s.Store.ListRunsByConversation(ctx, conversationID)
	if err != nil {
		return "", false, err
	}
	for _, run := range runs {
		if run.AgentID != agentID {
			continue
		}
		switch run.Status {
		case domain.RunCompleted, domain.RunCancelled, domain.RunFailed:
			continue
		default:
			return run.ID, true, nil
		}
	}
	return "", false, nil
}

func (s *Service) messageSenderInfo(ctx context.Context, conversation domain.Conversation, fromAgent domain.AgentConfig) messageSenderInfo {
	info := messageSenderInfo{
		AgentID:        strings.TrimSpace(fromAgent.ID),
		AgentName:      strings.TrimSpace(fromAgent.Name),
		ConversationID: string(conversation.ID),
		TeamID:         strings.TrimSpace(conversation.TeamID),
		TeamName:       strings.TrimSpace(conversation.Team.Name),
	}
	if info.AgentName == "" {
		info.AgentName = info.AgentID
	}
	for _, participant := range conversation.Participants {
		if participant.ID != info.AgentID {
			continue
		}
		info.AgentType = strings.TrimSpace(participant.Type)
		info.EmployeeID = strings.TrimSpace(participant.EmployeeID)
		if name := strings.TrimSpace(participant.Name); name != "" {
			info.AgentName = name
		}
		info.EmployeeName = strings.TrimSpace(participant.Name)
		info.Title = strings.TrimSpace(participant.Title)
		info.Role = strings.TrimSpace(string(participant.Role))
		break
	}
	if info.EmployeeID != "" && s != nil && s.Store != nil {
		if employee, err := s.Store.GetEmployee(ctx, domain.ID(info.EmployeeID)); err == nil {
			info.EmployeeName = strings.TrimSpace(employee.Name)
			if info.EmployeeName != "" {
				info.AgentName = info.EmployeeName
			}
			info.AgentType = strings.TrimSpace(employee.AgentType)
			info.Title = strings.TrimSpace(employee.Title)
			info.Role = strings.TrimSpace(string(employee.Role))
			info.TeamID = strings.TrimSpace(employee.TeamID)
			info.TeamName = strings.TrimSpace(employee.TeamName)
			if employee.ConversationID != "" {
				info.ConversationID = string(employee.ConversationID)
			}
		}
	}
	return info
}

func userSenderInfo(userName string, userRole string) messageSenderInfo {
	return messageSenderInfo{
		AgentID:   "user",
		AgentName: userDisplayName(userName, userRole),
		Title:     strings.TrimSpace(userRole),
		Role:      strings.TrimSpace(userRole),
	}
}

func (info messageSenderInfo) displayName() string {
	if strings.TrimSpace(info.AgentName) != "" {
		return strings.TrimSpace(info.AgentName)
	}
	return strings.TrimSpace(info.AgentID)
}

func withReplyInstruction(metadata map[string]any, sender messageSenderInfo) map[string]any {
	if !metadataNeedReply(metadata) {
		return metadata
	}
	targetID := strings.TrimSpace(sender.EmployeeID)
	if targetID == "" {
		return metadata
	}
	out := cloneMetadata(metadata)
	if out == nil {
		out = map[string]any{}
	}
	out["instruction"] = fmt.Sprintf("必须使用 send_message 回复发送方，target_id=%s。普通文本只会显示给董事长，发送方员工收不到。", targetID)
	return out
}

func metadataNeedReply(metadata map[string]any) bool {
	if len(metadata) == 0 {
		return false
	}
	switch value := metadata["need_reply"].(type) {
	case bool:
		return value
	case string:
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "true", "1", "yes", "y":
			return true
		}
	}
	return false
}

func (info messageSenderInfo) eventFields() map[string]any {
	fields := map[string]any{
		"fromAgentId":   info.AgentID,
		"fromAgentName": info.displayName(),
	}
	addNonEmpty(fields, "fromAgentType", info.AgentType)
	addNonEmpty(fields, "fromEmployeeId", info.EmployeeID)
	addNonEmpty(fields, "fromEmployeeName", info.EmployeeName)
	addNonEmpty(fields, "fromAgentTitle", info.Title)
	addNonEmpty(fields, "fromAgentRole", info.Role)
	addNonEmpty(fields, "fromTeamId", info.TeamID)
	addNonEmpty(fields, "fromTeamName", info.TeamName)
	return fields
}

func (info messageSenderInfo) noticeFields() map[string]any {
	fields := map[string]any{
		"from_agent_id":   info.AgentID,
		"from_agent_name": info.displayName(),
	}
	addNonEmpty(fields, "from_agent_type", info.AgentType)
	addNonEmpty(fields, "from_employee_id", info.EmployeeID)
	addNonEmpty(fields, "from_employee_name", info.EmployeeName)
	addNonEmpty(fields, "from_agent_title", info.Title)
	addNonEmpty(fields, "from_agent_role", info.Role)
	addNonEmpty(fields, "from_team_id", info.TeamID)
	addNonEmpty(fields, "from_team_name", info.TeamName)
	return fields
}

func addNonEmpty(fields map[string]any, key string, value string) {
	if strings.TrimSpace(value) != "" {
		fields[key] = strings.TrimSpace(value)
	}
}

func (s *Service) publishAgentMessageDelivered(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, sender messageSenderInfo, target domain.ConversationAgent, messageID domain.ID, content string, noticeContent string, metadata map[string]any) error {
	payload := map[string]any{
		"messageId":     messageID,
		"toAgentId":     target.ID,
		"toAgentName":   target.Name,
		"content":       content,
		"noticeContent": noticeContent,
	}
	for key, value := range sender.eventFields() {
		payload[key] = value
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

func (s *Service) publishGroupMessageDelivered(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, sender messageSenderInfo, targets []domain.ConversationAgent, groupMessageID domain.ID, messages map[string]domain.Message, content string, metadata map[string]any) error {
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
		"toAgentIds":     toAgentIDs,
		"toAgentNames":   toAgentNames,
		"content":        content,
		"noticeContents": noticeContents,
	}
	for key, value := range sender.eventFields() {
		payload[key] = value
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

func (s *Service) publishCompanyMessageDelivered(ctx context.Context, conversationID domain.ID, runID domain.ID, sender messageSenderInfo, target domain.ConversationAgent, messageID domain.ID, content string, noticeContent string, metadata map[string]any) error {
	payload := map[string]any{
		"scope":         "company",
		"messageId":     messageID,
		"toAgentId":     target.ID,
		"toAgentName":   target.Name,
		"content":       content,
		"noticeContent": noticeContent,
	}
	for key, value := range sender.eventFields() {
		payload[key] = value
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

func renderAgentMessageNotice(sender messageSenderInfo, messageID domain.ID, metadata map[string]any) string {
	payload := map[string]any{
		"type":           "agent_message_notice",
		"system_message": fmt.Sprintf("收到来自 %q 的消息。", sender.displayName()),
		"message_id":     messageID,
		"read_tool":      "read_message",
		"instruction":    fmt.Sprintf("请调用 %q 并传入 message_id 读取完整消息。", "read_message"),
	}
	for key, value := range sender.noticeFields() {
		payload[key] = value
	}
	if len(metadata) > 0 {
		payload["metadata"] = cloneMetadata(metadata)
	}
	encoded, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Sprintf(`{"type":"agent_message_notice","from_agent_id":%q,"message_id":%q,"read_tool":"read_message"}`, sender.AgentID, messageID)
	}
	return string(encoded)
}

func renderGroupMessageNotice(sender messageSenderInfo, groupMessageID domain.ID, messageID domain.ID, metadata map[string]any) string {
	payload := map[string]any{
		"type":             "agent_message_notice",
		"scope":            "group",
		"system_message":   fmt.Sprintf("群聊收到来自 %q 的消息。", sender.displayName()),
		"group_message_id": groupMessageID,
		"message_id":       messageID,
		"read_tool":        "read_message",
		"instruction":      fmt.Sprintf("请调用 %q 并传入 message_id 读取完整群聊消息。", "read_message"),
	}
	for key, value := range sender.noticeFields() {
		payload[key] = value
	}
	if len(metadata) > 0 {
		payload["metadata"] = cloneMetadata(metadata)
	}
	encoded, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Sprintf(`{"type":"agent_message_notice","scope":"group","from_agent_id":%q,"group_message_id":%q,"message_id":%q,"read_tool":"read_message"}`, sender.AgentID, groupMessageID, messageID)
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

func renderSystemMessage(content string) string {
	content = strings.TrimSpace(content)
	if strings.HasPrefix(content, "<system message>") {
		return content
	}
	return "<system message> " + content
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

func (s *Service) conversationOwnerIdentity(ctx context.Context, conversation domain.Conversation) (string, string) {
	name := ""
	role := ""
	if s != nil && s.Store != nil {
		settings, err := s.Store.GetSettings(ctx)
		if err == nil {
			name = strings.TrimSpace(settings.Company.Owner.Name)
			role = strings.TrimSpace(settings.Company.Owner.Title)
		}
	}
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
