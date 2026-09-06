package gateway

import (
	"context"
	"crypto/sha256"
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
	"nocode_go/internal/tools"
)

// Service 是会话内消息网关，统一处理用户消息和 Agent 间消息投递。
type Service struct {
	Store    store.Store
	Events   events.Publisher
	Inbox    runtime.AgentInbox
	Runtime  *runtime.Runtime
	Notices  MessageNoticeSink
	StartRun func(runID domain.ID, input runtime.RunInput)
	// SocialGroupSender 把本机会话中的秘书回复发送到在线好友群。
	SocialGroupSender func(ctx context.Context, groupID, secretaryID, content string, urgency domain.MessageUrgency, recipients []domain.MessageRecipient) (string, error)

	// deliveryReservationMu 串行化 Turn 创建与领取，避免并发提交绕过空闲检查。
	deliveryReservationMu sync.Mutex
	// inboxWakeMu 保证同一会话与 Agent 同时只有一个 Inbox 唤醒守卫。
	inboxWakeMu  sync.Mutex
	inboxWakeups map[string]struct{}
}

// DeliverSocialGroupMessage 把秘书的工具调用转发到在线好友群。
func (s *Service) DeliverSocialGroupMessage(ctx context.Context, groupID, secretaryID, content string, urgency domain.MessageUrgency, recipients []domain.MessageRecipient) (string, error) {
	if s == nil || s.SocialGroupSender == nil {
		return "", fmt.Errorf("在线群聊发送能力不可用")
	}
	return s.SocialGroupSender(ctx, groupID, secretaryID, content, urgency, recipients)
}

// QueueMailboxMessage 向目标运行时投递只含 Mailbox 消息 ID 的提示。
func (s *Service) QueueMailboxMessage(ctx context.Context, conversation domain.Conversation, agentID string, messageID domain.ID, urgency domain.MessageUrgency, source domain.AgentInboxSource, toolPermissionMode string, turnSource domain.ConversationTurnSource) (domain.ID, error) {
	return s.enqueueMailboxNotification(ctx, conversation, agentID, messageID, urgency, source, toolPermissionMode, turnSource)
}

// WakeAgentInbox 确保指定模式的主动通知在当前运行结束后仍能准确启动一次新轮次。
func (s *Service) WakeAgentInbox(conversation domain.Conversation, agentID, toolPermissionMode string, mode domain.AgentInboxMode) {
	if s == nil || s.Inbox == nil || s.Store == nil || strings.TrimSpace(agentID) == "" {
		return
	}
	key := string(conversation.ID) + ":" + agentID + ":" + string(mode)
	s.inboxWakeMu.Lock()
	if s.inboxWakeups == nil {
		s.inboxWakeups = make(map[string]struct{})
	}
	if _, exists := s.inboxWakeups[key]; exists {
		s.inboxWakeMu.Unlock()
		return
	}
	s.inboxWakeups[key] = struct{}{}
	s.inboxWakeMu.Unlock()
	go s.runInboxWakeGuard(key, conversation, agentID, toolPermissionMode, mode)
}

func (s *Service) runInboxWakeGuard(key string, conversation domain.Conversation, agentID, toolPermissionMode string, mode domain.AgentInboxMode) {
	defer func() {
		s.inboxWakeMu.Lock()
		delete(s.inboxWakeups, key)
		s.inboxWakeMu.Unlock()
	}()
	for {
		pending, err := s.Inbox.HasPending(context.Background(), conversation.ID, agentID, mode)
		if err != nil {
			time.Sleep(time.Second)
			continue
		}
		if !pending {
			return
		}
		if _, active, err := s.activeRunIDWithError(context.Background(), conversation.ID, agentID); err != nil || active {
			time.Sleep(250 * time.Millisecond)
			continue
		}
		batch, err := s.Inbox.Claim(context.Background(), conversation.ID, agentID, mode)
		if err != nil {
			time.Sleep(time.Second)
			continue
		}
		if len(batch.Entries) == 0 {
			continue
		}
		trigger := inboxBatchTrigger(conversation.ID, agentID, batch)
		_, err = s.deliverToAgentWithOptions(inboxDiagnosticsContext(context.Background(), batch), conversation, agentID, trigger, "", toolPermissionMode, deliveryOptions{
			rejectActiveAgent: true,
			source: inboxBatchTurnSource(batch, domain.ConversationTurnSource{
				Kind: domain.ConversationTurnSourceExternal, Channel: "inbox", SourceMessageID: trigger.ID,
			}),
		})
		if err != nil {
			_ = s.Inbox.Release(context.Background(), batch.ClaimID)
			if errors.Is(err, ErrAgentBusy) {
				time.Sleep(250 * time.Millisecond)
				continue
			}
			time.Sleep(time.Second)
			continue
		}
		if err := s.Inbox.Ack(context.Background(), batch.ClaimID); err != nil {
			time.Sleep(time.Second)
			continue
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func inboxBatchTrigger(conversationID domain.ID, agentID string, batch domain.AgentInboxBatch) domain.Message {
	blocks := make([]domain.ContentBlock, 0, len(batch.Entries))
	for _, entry := range batch.Entries {
		content := entry.ContentBlocks
		if len(content) == 0 {
			content = []domain.ContentBlock{{Type: domain.ContentText, Text: entry.Content}}
		}
		blocks = append(blocks, content...)
	}
	now := time.Now().UTC()
	return domain.Message{
		ID: domain.NewID("msg"), ConversationID: conversationID, AgentID: agentID,
		Role: domain.RoleUser, Content: blocks, Notice: inboxBatchNotice(batch), CreatedAt: now,
	}
}

func inboxBatchNotice(batch domain.AgentInboxBatch) *domain.ConversationNotice {
	count := len(batch.Entries)
	if count == 0 {
		return nil
	}
	first := batch.Entries[0]
	channel := inboxMetadataString(first.Metadata, "channel")
	title := "收到新消息"
	switch channel {
	case "group", "social_group":
		title = "收到群聊消息"
	case "direct":
		title = "收到员工消息"
	case "company":
		title = "收到跨公司消息"
	}
	return &domain.ConversationNotice{
		Channel: channel, SourceMessageID: domain.ID(inboxMetadataString(first.Metadata, "source_message_id")),
		SenderAgentID: inboxMetadataString(first.Metadata, "sender_id"), SenderName: inboxMetadataString(first.Metadata, "sender_name"),
		Title: title, Summary: fmt.Sprintf("收到 %d 条新消息，正在处理。", count),
	}
}

func inboxBatchTurnSource(batch domain.AgentInboxBatch, fallback domain.ConversationTurnSource) domain.ConversationTurnSource {
	if len(batch.Entries) == 0 {
		return fallback
	}
	metadata := batch.Entries[0].Metadata
	source := domain.ConversationTurnSource{
		Kind:    domain.ConversationTurnSourceKind(inboxMetadataString(metadata, "source_kind")),
		Channel: inboxMetadataString(metadata, "channel"), ChannelName: inboxMetadataString(metadata, "channel_name"),
		SourceMessageID: domain.ID(inboxMetadataString(metadata, "source_message_id")), ParentTurnID: domain.ID(inboxMetadataString(metadata, "parent_turn_id")),
		SenderAgentID: inboxMetadataString(metadata, "sender_id"), SenderName: inboxMetadataString(metadata, "sender_name"),
		SenderAppearance: inboxMetadataString(metadata, "sender_appearance"),
	}
	if source.Kind == "" {
		source.Kind = fallback.Kind
	}
	if source.Channel == "" {
		source.Channel = fallback.Channel
	}
	if source.SourceMessageID == "" {
		source.SourceMessageID = fallback.SourceMessageID
	}
	return source
}

func inboxMetadataString(metadata map[string]any, key string) string {
	switch value := metadata[key].(type) {
	case string:
		return strings.TrimSpace(value)
	case domain.ID:
		return strings.TrimSpace(string(value))
	case domain.ConversationTurnSourceKind:
		return strings.TrimSpace(string(value))
	default:
		return ""
	}
}

// DeliverExternalTrigger 把外部渠道消息作为独立轮次投递给目标 Agent。
func (s *Service) DeliverExternalTrigger(ctx context.Context, conversation domain.Conversation, agentID string, message domain.Message, source domain.ConversationTurnSource, toolPermissionMode string) (domain.ID, error) {
	return s.deliverToAgentWithOptions(ctx, conversation, agentID, message, "", toolPermissionMode, deliveryOptions{source: source})
}

// DeliverGroupTriggerOrEnqueue 在目标空闲时创建可见群聊触发轮次，运行中则合并到 Inbox。
func (s *Service) DeliverGroupTriggerOrEnqueue(ctx context.Context, conversation domain.Conversation, agentID string, message domain.Message, inbox domain.AgentInboxMessage, source domain.ConversationTurnSource, toolPermissionMode string) (domain.ID, error) {
	return s.deliverToAgentWithOptions(ctx, conversation, agentID, message, "", toolPermissionMode, deliveryOptions{
		source: source, groupInbox: &inbox,
	})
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
	TurnID  domain.ID
}

// ErrAgentBusy 表示目标 Agent 正在运行，当前消息未被投递。
var ErrAgentBusy = errors.New("agent is busy")

// ErrTurnRunActive 表示目标轮次仍有未结束的运行，无法重写。
var ErrTurnRunActive = errors.New("turn has active run")

const groupMessageTargetName = "group"

type deliveryOptions struct {
	rejectActiveAgent bool
	source            domain.ConversationTurnSource
	groupInbox        *domain.AgentInboxMessage
	pluginMentions    []domain.PluginMention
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
	Appearance     string
}

// RewriteTurn 原子重写一个已取消的人类聊天轮次并启动新 run。
// 校验目标是最新且已取消的人类聊天轮次，删除其关联数据后写入新消息与轮次。
func (s *Service) RewriteTurn(ctx context.Context, conversationID domain.ID, turnID domain.ID, content []domain.ContentBlock, pluginMentions []domain.PluginMention) (UserMessageResult, error) {
	if s == nil || s.Store == nil {
		return UserMessageResult{}, fmt.Errorf("missing conversation gateway")
	}
	if s.Runtime == nil && s.StartRun == nil {
		return UserMessageResult{}, fmt.Errorf("missing agent runtime")
	}
	s.deliveryReservationMu.Lock()
	defer s.deliveryReservationMu.Unlock()

	conversation, err := s.Store.GetConversation(ctx, conversationID)
	if err != nil {
		return UserMessageResult{}, err
	}
	target, err := s.Store.GetConversationTurn(ctx, turnID)
	if err != nil {
		return UserMessageResult{}, err
	}
	if target.ConversationID != conversationID {
		return UserMessageResult{}, store.ErrNotFound
	}

	// 旧 run 必须已终态，避免 finalizer 在重写后复写状态。
	runs, err := s.Store.ListRunsByConversation(ctx, conversationID)
	if err != nil {
		return UserMessageResult{}, err
	}
	for _, run := range runs {
		if run.TurnID != turnID {
			continue
		}
		if run.Status != domain.RunCompleted && run.Status != domain.RunCancelled && run.Status != domain.RunFailed {
			return UserMessageResult{}, ErrTurnRunActive
		}
	}

	newMessage := domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: conversationID,
		AgentID:        target.AgentID,
		Role:           domain.RoleUser,
		Content:        content,
		PluginMentions: clonePluginMentions(pluginMentions),
		CreatedAt:      time.Now().UTC(),
	}
	newTurn := domain.ConversationTurn{
		ID:             domain.NewID("turn"),
		ConversationID: conversationID,
		AgentID:        target.AgentID,
		Source: domain.ConversationTurnSource{
			Kind:             domain.ConversationTurnSourceHuman,
			Channel:          "chat",
			SourceMessageID:  newMessage.ID,
			SenderName:       target.Source.SenderName,
			SenderAppearance: target.Source.SenderAppearance,
		},
		Status:             domain.RunQueued,
		ReasoningEffort:    target.ReasoningEffort,
		ToolPermissionMode: target.ToolPermissionMode,
		Diagnostics:        diagnosticsFromContext(ctx),
		TraceOrigin:        traceOriginFromContext(ctx),
		CreatedAt:          newMessage.CreatedAt,
	}

	if err := s.Store.RewriteCancelledTurn(ctx, conversationID, turnID, newTurn, newMessage); err != nil {
		return UserMessageResult{}, err
	}
	// 持久化成功即不可逆成功点；发布 message.added 供其他窗口/SSE 同步。
	if publisher, ok := s.Events.(events.LivePublisher); ok && !newMessage.ContextOnly {
		_ = publisher.PublishLive(ctx, domain.Event{
			ID: domain.NewID("evt"), Type: domain.EventMessageAdded, ConversationID: conversationID,
			Payload: map[string]any{
				"message": newMessage,
				"turn": map[string]any{
					"id": newTurn.ID, "agentId": newTurn.AgentID, "source": newTurn.Source,
				},
			}, CreatedAt: newMessage.CreatedAt,
		})
	}
	// 启动新 run；失败不阻断返回：新 turn 已持久化为 queued，可由后续唤醒异步重试。
	runID, _ := s.startNextTurnLocked(ctx, conversation, target.AgentID)
	return UserMessageResult{Message: newMessage, RunID: runID, TurnID: newTurn.ID}, nil
}

// DeliverUserMessage 将用户消息投递给会话内指定 Agent。
func (s *Service) DeliverUserMessage(ctx context.Context, conversationID domain.ID, targetAgentID string, content []domain.ContentBlock, reasoningEffort string, toolPermissionMode string) (UserMessageResult, error) {
	return s.deliverUserMessage(ctx, conversationID, targetAgentID, content, reasoningEffort, toolPermissionMode, deliveryOptions{})
}

// DeliverUserMessageWithPluginMentions 投递带结构化插件引用的用户消息。
func (s *Service) DeliverUserMessageWithPluginMentions(ctx context.Context, conversationID domain.ID, targetAgentID string, content []domain.ContentBlock, pluginMentions []domain.PluginMention, reasoningEffort string, toolPermissionMode string) (UserMessageResult, error) {
	return s.deliverUserMessage(ctx, conversationID, targetAgentID, content, reasoningEffort, toolPermissionMode, deliveryOptions{
		pluginMentions: clonePluginMentions(pluginMentions),
	})
}

// DeliverUserSteerInputWithPluginMentions 把董事长追加的方向调整投递到当前运行的 steer inbox。
// 该路径不创建独立 Turn；如果消息恰好错过当前运行的最后一个安全点，Inbox 唤醒守卫会保证消息不会丢失。
func (s *Service) DeliverUserSteerInputWithPluginMentions(ctx context.Context, conversationID domain.ID, targetAgentID string, content []domain.ContentBlock, pluginMentions []domain.PluginMention, toolPermissionMode string) (UserMessageResult, error) {
	if s == nil || s.Store == nil || s.Inbox == nil {
		return UserMessageResult{}, fmt.Errorf("missing agent inbox")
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
		return UserMessageResult{}, fmt.Errorf("group does not support steer input")
	}
	if _, ok := findConversationAgent(conversation.Participants, targetAgentID); !ok {
		return UserMessageResult{}, fmt.Errorf("Agent %s is not in the current discussion", targetAgentID)
	}
	now := time.Now().UTC()
	message := domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: conversation.ID,
		AgentID:        targetAgentID,
		Role:           domain.RoleUser,
		Content:        append([]domain.ContentBlock(nil), content...),
		PluginMentions: clonePluginMentions(pluginMentions),
		ContextOnly:    true,
		CreatedAt:      now,
	}
	activeRunID, _, err := s.activeRunIDWithError(ctx, conversation.ID, targetAgentID)
	if err != nil {
		return UserMessageResult{}, err
	}
	entry := domain.AgentInboxMessage{
		ID:             message.ID,
		ConversationID: conversation.ID,
		AgentID:        targetAgentID,
		Role:           domain.RoleUser,
		Content:        messageDisplayText(message),
		ContentBlocks:  append([]domain.ContentBlock(nil), content...),
		PluginMentions: clonePluginMentions(pluginMentions),
		Source:         domain.AgentInboxSourceHumanSteer,
		Mode:           domain.AgentInboxModeSteer,
		ContextOnly:    true,
		AvailableAt:    now,
		CreatedAt:      now,
		Metadata: map[string]any{
			"channel":           "chat",
			"display_content":   messageDisplayText(message),
			"source_message_id": message.ID,
		},
	}
	entry.Metadata = diagnosticsInboxMetadata(ctx, entry.Metadata)
	if err := s.Inbox.AddInboxMessage(ctx, entry); err != nil && !errors.Is(err, store.ErrAlreadyExists) {
		return UserMessageResult{}, err
	}
	s.WakeAgentInbox(conversation, targetAgentID, toolPermissionMode, domain.AgentInboxModeSteer)
	return UserMessageResult{Message: message, RunID: activeRunID}, nil
}

// DeliverUserMessageWhenIdle 仅在目标 Agent 空闲时投递用户消息。
func (s *Service) DeliverUserMessageWhenIdle(ctx context.Context, conversationID domain.ID, targetAgentID string, content []domain.ContentBlock, reasoningEffort string, toolPermissionMode string) (UserMessageResult, error) {
	return s.deliverUserMessage(ctx, conversationID, targetAgentID, content, reasoningEffort, toolPermissionMode, deliveryOptions{rejectActiveAgent: true})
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
		return s.deliverUserGroupMessage(ctx, conversation, content, reasoningEffort, toolPermissionMode, options)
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
		PluginMentions: clonePluginMentions(options.pluginMentions),
		CreatedAt:      time.Now().UTC(),
	}
	message.TurnID = turnIDForMessage(message.ID)
	options.source = domain.ConversationTurnSource{Kind: domain.ConversationTurnSourceHuman, Channel: "chat", SourceMessageID: message.ID}
	runID, err := s.deliverToAgentWithOptions(ctx, conversation, targetAgentID, message, reasoningEffort, toolPermissionMode, options)
	if err != nil {
		return UserMessageResult{}, err
	}
	return UserMessageResult{Message: message, RunID: runID, TurnID: message.TurnID}, nil
}

// DeliverScheduledMessageToAgent 将定时提醒直接投递给目标 Agent。
func (s *Service) DeliverScheduledMessageToAgent(ctx context.Context, conversationID domain.ID, targetAgentID string, content string) (domain.ID, error) {
	return s.deliverInternalMessageToAgent(ctx, conversationID, targetAgentID, content, domain.ConversationTurnSourceSchedule, "schedule", "")
}

// DeliverBoardMessageToAgent 将看板事件直接投递给目标 Agent。
func (s *Service) DeliverBoardMessageToAgent(ctx context.Context, conversationID domain.ID, targetAgentID string, content string) (domain.ID, error) {
	return s.deliverInternalMessageToAgent(ctx, conversationID, targetAgentID, content, domain.ConversationTurnSourceBoard, "board", "")
}

// DeliverBoardNotificationToAgent 使用稳定事件键投递看板通知，同一事件重复触发时只保留一个轮次。
func (s *Service) DeliverBoardNotificationToAgent(ctx context.Context, conversationID domain.ID, targetAgentID string, notificationKey string, content string) (domain.ID, error) {
	if strings.TrimSpace(notificationKey) == "" {
		return "", fmt.Errorf("notification_key is required")
	}
	return s.deliverInternalMessageToAgent(ctx, conversationID, targetAgentID, content, domain.ConversationTurnSourceBoard, "board", notificationKey)
}

// deliverInternalMessageToAgent 按明确来源投递系统内部消息。
func (s *Service) deliverInternalMessageToAgent(ctx context.Context, conversationID domain.ID, targetAgentID string, content string, sourceKind domain.ConversationTurnSourceKind, sourceChannel string, notificationKey string) (domain.ID, error) {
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
	messageID := domain.NewID("msg")
	if notificationKey != "" {
		digest := sha256.Sum256([]byte(string(conversationID) + "\x00" + targetAgentID + "\x00" + notificationKey))
		messageID = domain.ID(fmt.Sprintf("msg-board-%x", digest[:16]))
	}
	message := domain.Message{
		ID:             messageID,
		ConversationID: conversation.ID,
		AgentID:        targetAgentID,
		Role:           domain.RoleUser,
		Content:        []domain.ContentBlock{{Type: domain.ContentText, Text: renderSystemMessage(content)}},
		CreatedAt:      time.Now().UTC(),
	}
	return s.deliverToAgentWithOptions(ctx, conversation, targetAgentID, message, "", "", deliveryOptions{
		source: domain.ConversationTurnSource{Kind: sourceKind, Channel: sourceChannel, SourceMessageID: message.ID},
	})
}

func (s *Service) deliverUserGroupMessage(ctx context.Context, conversation domain.Conversation, content []domain.ContentBlock, reasoningEffort string, toolPermissionMode string, options deliveryOptions) (UserMessageResult, error) {
	if len(conversation.Participants) == 0 {
		return UserMessageResult{}, fmt.Errorf("group has no recipients")
	}
	publicMessage := domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: conversation.ID,
		AgentID:        groupMessageTargetName,
		Role:           domain.RoleUser,
		Content:        content,
		PluginMentions: clonePluginMentions(options.pluginMentions),
		CreatedAt:      time.Now().UTC(),
	}
	var firstRunID domain.ID
	var firstTurnID domain.ID
	for _, participant := range conversation.Participants {
		trigger := domain.Message{
			ID:             domain.NewID("msg"),
			ConversationID: conversation.ID,
			AgentID:        participant.ID,
			Role:           domain.RoleUser,
			Content:        content,
			PluginMentions: clonePluginMentions(options.pluginMentions),
			CreatedAt:      publicMessage.CreatedAt,
		}
		trigger.TurnID = turnIDForMessage(trigger.ID)
		if firstTurnID == "" {
			firstTurnID = trigger.TurnID
		}
		runID, err := s.deliverToAgentWithOptions(ctx, conversation, participant.ID, trigger, reasoningEffort, toolPermissionMode, deliveryOptions{
			source: domain.ConversationTurnSource{
				Kind: domain.ConversationTurnSourceHuman, Channel: "group", ChannelName: conversation.Title,
				SourceMessageID: publicMessage.ID, SenderName: "我",
			},
			groupInbox: groupInboxMessage(trigger, domain.ConversationTurnSource{
				Kind: domain.ConversationTurnSourceHuman, Channel: "group", ChannelName: conversation.Title,
				SourceMessageID: publicMessage.ID, SenderName: "我",
			}, messageDisplayText(trigger)),
		})
		if err != nil {
			return UserMessageResult{}, err
		}
		if firstRunID == "" && runID != "" {
			firstRunID = runID
		}
	}
	return UserMessageResult{Message: publicMessage, RunID: firstRunID, TurnID: firstTurnID}, nil
}

func clonePluginMentions(mentions []domain.PluginMention) []domain.PluginMention {
	if len(mentions) == 0 {
		return nil
	}
	return append([]domain.PluginMention(nil), mentions...)
}

// DeliverAgentMessage 将一个 Agent 的消息投递给同会话内的另一个 Agent。
func (s *Service) DeliverAgentMessage(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, targetAgentID string, content string, metadata map[string]any, urgency domain.MessageUrgency, toolPermissionMode string) (domain.ID, domain.ID, error) {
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
		CreatedAt:      time.Now().UTC(),
	}
	message.Content = []domain.ContentBlock{{
		Type: domain.ContentText,
		Text: renderAgentMessageNotice(sender, message.ID, content, metadata),
	}}
	noticeContent := message.Content[0].Text
	message.Notice = noticeFromMessage(message)
	if err := s.Store.CreateMailboxMessage(ctx, domain.MailboxMessage{
		ID: message.ID, SourceMessageID: message.ID, ConversationID: conversation.ID, Scope: domain.MailboxScopeEmployee,
		Sender: mailboxSender(sender), Content: []domain.ContentBlock{{Type: domain.ContentText, Text: content}}, Metadata: cloneMetadata(metadata), CreatedAt: message.CreatedAt,
	}, []string{target.ID}); err != nil {
		return "", "", err
	}
	if err := s.publishAgentMessageDelivered(ctx, conversation.ID, sourceRunID, sender, target, message.ID, content, noticeContent, metadata); err != nil {
		return "", "", err
	}
	s.createAgentMessageNotice(ctx, conversation, sourceRunID, message.ID, sender.displayName(), target, content)
	runID, err := s.enqueueMailboxNotification(ctx, conversation, target.ID, message.ID, urgency, domain.AgentInboxSourceEmployeeMessage, toolPermissionMode, domain.ConversationTurnSource{
		Kind: domain.ConversationTurnSourceAgent, Channel: "direct", SourceMessageID: message.ID,
		ParentTurnID: s.turnIDForRun(ctx, sourceRunID), SenderAgentID: sender.AgentID, SenderName: sender.displayName(),
	})
	if err != nil {
		return "", "", err
	}
	return message.ID, runID, nil
}

// DeliverGroupMessage 将一个 Agent 的消息投递到当前会话群聊，并通知除发送者外的所有参与者。
func (s *Service) DeliverGroupMessage(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, content string, metadata map[string]any, urgency domain.MessageUrgency, recipients []domain.MessageRecipient, toolPermissionMode string) (domain.ID, []domain.ID, error) {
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
			CreatedAt:      time.Now().UTC(),
		}
		message.Content = []domain.ContentBlock{{
			Type: domain.ContentText,
			Text: renderGroupMessageNotice(sender, groupMessageID, message.ID, content, metadata),
		}}
		message.Notice = noticeFromMessage(message)
		targets = append(targets, participant)
		messages[participant.ID] = message
	}
	if len(targets) == 0 {
		return "", nil, fmt.Errorf("group has no recipients")
	}
	priorityTargets, err := resolveLocalGroupRecipients(targets, recipients)
	if err != nil {
		return "", nil, err
	}
	priorityTargetIDs := make(map[string]struct{}, len(priorityTargets))
	for _, target := range priorityTargets {
		priorityTargetIDs[target.ID] = struct{}{}
	}
	receiptAgentIDs := make([]string, 0, len(targets))
	for _, target := range targets {
		receiptAgentIDs = append(receiptAgentIDs, target.ID)
	}
	if err := s.Store.CreateMailboxMessage(ctx, domain.MailboxMessage{
		ID: groupMessageID, SourceMessageID: groupMessageID, ConversationID: conversation.ID, GroupID: domain.ID(conversation.GroupID), Scope: domain.MailboxScopeGroup,
		Sender: mailboxSender(sender), Content: []domain.ContentBlock{{Type: domain.ContentText, Text: content}}, Metadata: cloneMetadata(metadata), CreatedAt: time.Now().UTC(),
	}, receiptAgentIDs); err != nil {
		return "", nil, err
	}
	if err := s.publishGroupMessageDelivered(ctx, conversation.ID, sourceRunID, sender, targets, groupMessageID, messages, content, metadata); err != nil {
		return "", nil, err
	}
	s.createGroupMessageNotice(ctx, conversation, sourceRunID, groupMessageID, sender.displayName(), content)
	startedRunIDs := make([]domain.ID, 0, len(targets))
	for _, target := range targets {
		targetUrgency := domain.MessageUrgencySilent
		_, selected := priorityTargetIDs[target.ID]
		if selected {
			targetUrgency = urgency
		}
		runID, err := s.enqueueMailboxNotification(ctx, conversation, target.ID, groupMessageID, targetUrgency, domain.AgentInboxSourceEmployeeMessage, toolPermissionMode, domain.ConversationTurnSource{
			Kind: domain.ConversationTurnSourceAgent, Channel: "group", ChannelName: conversation.Title, SourceMessageID: groupMessageID,
			ParentTurnID: s.turnIDForRun(ctx, sourceRunID), SenderAgentID: sender.AgentID, SenderName: sender.displayName(),
			SenderAppearance: sender.Appearance,
		})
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
func (s *Service) DeliverCompanyMessageToEmployee(ctx context.Context, sourceConversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, targetEmployeeID domain.ID, targetEmployeeName string, content string, metadata map[string]any, urgency domain.MessageUrgency, toolPermissionMode string) (domain.ID, domain.ID, error) {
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
	return s.deliverCompanyMessage(ctx, sourceConversation, sourceRunID, fromAgent, targetConversation, targetParticipant, content, companyMetadata, urgency, toolPermissionMode)
}

func (s *Service) deliverCompanyMessage(ctx context.Context, sourceConversation domain.Conversation, sourceRunID domain.ID, fromAgent domain.AgentConfig, targetConversation domain.Conversation, target domain.ConversationAgent, content string, metadata map[string]any, urgency domain.MessageUrgency, toolPermissionMode string) (domain.ID, domain.ID, error) {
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
		CreatedAt:      time.Now().UTC(),
	}
	message.Content = []domain.ContentBlock{{
		Type: domain.ContentText,
		Text: renderAgentMessageNotice(sender, message.ID, content, companyMetadata),
	}}
	noticeContent := message.Content[0].Text
	message.Notice = noticeFromMessage(message)
	if err := s.Store.CreateMailboxMessage(ctx, domain.MailboxMessage{
		ID: message.ID, SourceMessageID: message.ID, ConversationID: targetConversation.ID, Scope: domain.MailboxScopeCompany,
		Sender: mailboxSender(sender), Content: []domain.ContentBlock{{Type: domain.ContentText, Text: content}}, Metadata: cloneMetadata(companyMetadata), CreatedAt: message.CreatedAt,
	}, []string{target.ID}); err != nil {
		return "", "", err
	}
	startedRunID, err := s.enqueueMailboxNotification(ctx, targetConversation, target.ID, message.ID, urgency, domain.AgentInboxSourceCompanyMessage, toolPermissionMode, domain.ConversationTurnSource{
		Kind: domain.ConversationTurnSourceAgent, Channel: "company", SourceMessageID: message.ID,
		ParentTurnID: s.turnIDForRun(ctx, sourceRunID), SenderAgentID: sender.AgentID, SenderName: sender.displayName(),
	})
	if err != nil {
		return "", "", err
	}
	if err := s.publishCompanyMessageDelivered(ctx, sourceConversation.ID, sourceRunID, sender, target, message.ID, content, noticeContent, companyMetadata); err != nil {
		return "", "", err
	}
	s.createCompanyMessageNotice(ctx, targetConversation, startedRunID, message.ID, sender.displayName(), target, content)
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

func (s *Service) deliverToAgentWithOptions(ctx context.Context, conversation domain.Conversation, agentID string, message domain.Message, reasoningEffort string, toolPermissionMode string, options deliveryOptions) (domain.ID, error) {
	if s.Store == nil || (s.Runtime == nil && s.StartRun == nil) {
		return "", fmt.Errorf("missing agent runtime")
	}
	s.deliveryReservationMu.Lock()
	defer s.deliveryReservationMu.Unlock()
	turnID := message.TurnID
	if turnID == "" {
		turnID = turnIDForMessage(message.ID)
	}
	if _, err := s.Store.GetConversationTurn(ctx, turnID); err == nil {
		return "", nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return "", err
	}
	if options.groupInbox != nil {
		activeRunID, active, err := s.activeRunIDWithError(ctx, conversation.ID, agentID)
		if err != nil {
			return "", err
		}
		if active {
			if s.Inbox == nil {
				return "", fmt.Errorf("missing agent inbox")
			}
			inbox := *options.groupInbox
			inbox.ConversationID, inbox.AgentID = conversation.ID, agentID
			inbox.Metadata = diagnosticsInboxMetadata(ctx, inbox.Metadata)
			if err := s.Inbox.AddInboxMessage(ctx, inbox); err != nil && !errors.Is(err, store.ErrAlreadyExists) {
				return "", err
			}
			s.WakeAgentInbox(conversation, agentID, toolPermissionMode, domain.AgentInboxModeQueued)
			return activeRunID, nil
		}
	}
	if options.rejectActiveAgent {
		if _, active, err := s.activeRunIDWithError(ctx, conversation.ID, agentID); err != nil {
			return "", err
		} else if active {
			return "", ErrAgentBusy
		}
	}
	if options.source.Kind == "" {
		options.source = inferTurnSource(message)
	}
	if options.source.SourceMessageID == "" {
		options.source.SourceMessageID = message.ID
	}
	turn := domain.ConversationTurn{
		ID: turnID, ConversationID: conversation.ID, AgentID: agentID,
		TriggerMessageID: message.ID, Source: options.source, Status: domain.RunQueued,
		ReasoningEffort: reasoningEffort, ToolPermissionMode: toolPermissionMode, CreatedAt: message.CreatedAt,
		Diagnostics: diagnosticsFromContext(ctx), TraceOrigin: traceOriginFromContext(ctx),
	}
	message.TurnID = turn.ID
	if message.Notice == nil && isAgentMessageNotice(message) {
		message.Notice = noticeFromMessage(message)
	}
	if err := s.Store.CreateConversationTurnWithMessage(ctx, turn, message); err != nil {
		return "", err
	}
	if publisher, ok := s.Events.(events.LivePublisher); ok && !message.ContextOnly {
		_ = publisher.PublishLive(ctx, domain.Event{
			ID: domain.NewID("evt"), Type: domain.EventMessageAdded, ConversationID: conversation.ID,
			Payload: map[string]any{
				"message": message,
				"turn": map[string]any{
					"id": turn.ID, "agentId": turn.AgentID, "source": turn.Source,
				},
			}, CreatedAt: message.CreatedAt,
		})
	}
	return s.startNextTurnLocked(ctx, conversation, agentID)
}

func (s *Service) enqueueMailboxNotification(ctx context.Context, conversation domain.Conversation, agentID string, messageID domain.ID, urgency domain.MessageUrgency, source domain.AgentInboxSource, toolPermissionMode string, turnSource domain.ConversationTurnSource) (domain.ID, error) {
	if s.Inbox == nil {
		return "", fmt.Errorf("missing agent inbox")
	}
	mode := domain.AgentInboxModeQueued
	switch urgency {
	case domain.MessageUrgencySteer:
		mode = domain.AgentInboxModeSteer
	case domain.MessageUrgencySilent:
		mode = domain.AgentInboxModeSilent
	}
	hint, _ := json.Marshal(map[string]any{
		"type": "mailbox_hint", "delivery_mode": mode, "message_ids": []domain.ID{messageID},
	})
	now := time.Now().UTC()
	metadata := map[string]any{
		"source_message_id": messageID, "source_kind": turnSource.Kind,
		"channel": turnSource.Channel, "channel_name": turnSource.ChannelName,
		"parent_turn_id": turnSource.ParentTurnID, "sender_id": turnSource.SenderAgentID,
		"sender_name": turnSource.SenderName, "sender_appearance": turnSource.SenderAppearance,
	}
	entry := domain.AgentInboxMessage{
		ID: domain.NewID("inbox"), ConversationID: conversation.ID, AgentID: agentID,
		Role: domain.RoleUser, Content: string(hint), Source: source, Mode: mode, ContextOnly: true,
		AvailableAt: now, CreatedAt: now, Metadata: metadata,
	}
	entry.Metadata = diagnosticsInboxMetadata(ctx, entry.Metadata)
	if err := s.Inbox.AddInboxMessage(ctx, entry); err != nil {
		return "", err
	}
	if mode == domain.AgentInboxModeSilent {
		return "", nil
	}
	if _, active, err := s.activeRunIDWithError(ctx, conversation.ID, agentID); err != nil {
		return "", err
	} else if active {
		s.WakeAgentInbox(conversation, agentID, toolPermissionMode, mode)
		return "", nil
	}
	batch, err := s.Inbox.Claim(ctx, conversation.ID, agentID, mode)
	if err != nil {
		return "", err
	}
	if len(batch.Entries) == 0 {
		s.WakeAgentInbox(conversation, agentID, toolPermissionMode, mode)
		return "", nil
	}
	trigger := inboxBatchTrigger(conversation.ID, agentID, batch)
	runID, err := s.deliverToAgentWithOptions(inboxDiagnosticsContext(ctx, batch), conversation, agentID, trigger, "", toolPermissionMode, deliveryOptions{rejectActiveAgent: true, source: turnSource})
	if err != nil {
		_ = s.Inbox.Release(context.Background(), batch.ClaimID)
		s.WakeAgentInbox(conversation, agentID, toolPermissionMode, mode)
		if errors.Is(err, ErrAgentBusy) {
			return "", nil
		}
		return "", err
	}
	if err := s.Inbox.Ack(ctx, batch.ClaimID); err != nil {
		return "", err
	}
	return runID, nil
}

func mailboxSender(sender messageSenderInfo) domain.MailboxSender {
	return domain.MailboxSender{
		Kind: "agent", AgentID: sender.AgentID, EmployeeID: domain.ID(sender.EmployeeID), Name: sender.displayName(),
	}
}

func resolveLocalGroupRecipients(targets []domain.ConversationAgent, recipients []domain.MessageRecipient) ([]domain.ConversationAgent, error) {
	if len(recipients) == 0 {
		return nil, nil
	}
	if len(recipients) == 1 && recipients[0].Kind == domain.MessageRecipientAll {
		return append([]domain.ConversationAgent(nil), targets...), nil
	}
	byEmployee := make(map[domain.ID]domain.ConversationAgent, len(targets))
	for _, target := range targets {
		if target.EmployeeID != "" {
			byEmployee[domain.ID(target.EmployeeID)] = target
		}
	}
	seen := make(map[string]struct{})
	selected := make([]domain.ConversationAgent, 0, len(recipients))
	for _, recipient := range recipients {
		if recipient.Kind != domain.MessageRecipientEmployee {
			return nil, fmt.Errorf("本地公司群只支持 employee 或 all 收件人")
		}
		target, ok := byEmployee[recipient.EmployeeID]
		if !ok {
			return nil, fmt.Errorf("收件人不在当前群聊")
		}
		if _, ok := seen[target.ID]; ok {
			continue
		}
		seen[target.ID] = struct{}{}
		selected = append(selected, target)
	}
	return selected, nil
}

func groupInboxMessage(message domain.Message, source domain.ConversationTurnSource, displayContent string) *domain.AgentInboxMessage {
	createdAt := message.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	metadata := map[string]any{
		"source_message_id": source.SourceMessageID,
		"source_created_at": createdAt,
		"channel":           source.Channel,
		"channel_name":      source.ChannelName,
		"group_name":        source.ChannelName,
		"sender_id":         source.SenderAgentID,
		"sender_name":       source.SenderName,
		"sender_appearance": source.SenderAppearance,
		"display_content":   strings.TrimSpace(displayContent),
	}
	return &domain.AgentInboxMessage{
		ID: message.ID, ConversationID: message.ConversationID, AgentID: message.AgentID,
		Role: message.Role, Content: messageDisplayText(message), ContentBlocks: message.Content,
		Source: domain.AgentInboxSourceSocialGroupMessage, Mode: domain.AgentInboxModeQueued, ContextOnly: true,
		AvailableAt: createdAt, CreatedAt: createdAt, Metadata: metadata,
	}
}

func messageDisplayText(message domain.Message) string {
	if message.Notice != nil && strings.TrimSpace(message.Notice.Summary) != "" {
		return strings.TrimSpace(message.Notice.Summary)
	}
	var builder strings.Builder
	for _, block := range message.Content {
		if block.Type != domain.ContentText || strings.TrimSpace(block.Text) == "" {
			continue
		}
		if builder.Len() > 0 {
			builder.WriteByte('\n')
		}
		builder.WriteString(block.Text)
	}
	return strings.TrimSpace(builder.String())
}

func turnIDForMessage(messageID domain.ID) domain.ID {
	return domain.ID("turn-" + string(messageID))
}

func inferTurnSource(message domain.Message) domain.ConversationTurnSource {
	if message.Notice != nil || isAgentMessageNotice(message) {
		notice := message.Notice
		if notice == nil {
			notice = noticeFromMessage(message)
		}
		if notice != nil {
			return domain.ConversationTurnSource{
				Kind: domain.ConversationTurnSourceAgent, Channel: notice.Channel,
				SourceMessageID: notice.SourceMessageID, SenderAgentID: notice.SenderAgentID, SenderName: notice.SenderName,
			}
		}
	}
	return domain.ConversationTurnSource{Kind: domain.ConversationTurnSourceHuman, Channel: "chat", SourceMessageID: message.ID}
}

func noticeFromMessage(message domain.Message) *domain.ConversationNotice {
	if len(message.Content) == 0 {
		return nil
	}
	var payload struct {
		Type           string    `json:"type"`
		Scope          string    `json:"scope"`
		MessageID      domain.ID `json:"message_id"`
		GroupMessageID domain.ID `json:"group_message_id"`
		FromAgentID    string    `json:"from_agent_id"`
		FromAgentName  string    `json:"from_agent_name"`
		Content        string    `json:"content"`
	}
	if json.Unmarshal([]byte(message.Content[0].Text), &payload) != nil || payload.Type != "agent_message_notice" {
		return nil
	}
	channel := payload.Scope
	if channel == "" {
		channel = "direct"
	}
	sourceMessageID := payload.GroupMessageID
	if sourceMessageID == "" {
		sourceMessageID = payload.MessageID
	}
	title := "发来一条消息"
	if channel == "group" {
		title = "在群聊发来一条消息"
	}
	return &domain.ConversationNotice{
		Channel: channel, SourceMessageID: sourceMessageID, SenderAgentID: payload.FromAgentID,
		SenderName: payload.FromAgentName, Title: title, Summary: strings.TrimSpace(payload.Content), Status: "received",
	}
}

func (s *Service) startNextTurn(ctx context.Context, conversation domain.Conversation, agentID string) (domain.ID, error) {
	s.deliveryReservationMu.Lock()
	defer s.deliveryReservationMu.Unlock()
	return s.startNextTurnLocked(ctx, conversation, agentID)
}

func (s *Service) startNextTurnLocked(ctx context.Context, conversation domain.Conversation, agentID string) (domain.ID, error) {
	turn, found, err := s.Store.ClaimNextConversationTurn(ctx, conversation.ID, agentID, time.Now().UTC())
	if err != nil || !found {
		return "", err
	}
	runID := domain.NewID("run")
	run := domain.Run{ID: runID, ConversationID: conversation.ID, AgentID: agentID, TurnID: turn.ID, Status: domain.RunQueued, CreatedAt: time.Now().UTC(), Diagnostics: turn.Diagnostics, TraceOrigin: turn.TraceOrigin}
	if err := s.Store.CreateRun(ctx, run); err != nil {
		turn.Status, turn.FinishedAt, turn.Error = domain.RunFailed, time.Now().UTC(), err.Error()
		_ = s.Store.UpdateConversationTurn(context.WithoutCancel(ctx), turn)
		return "", err
	}
	input := runtime.RunInput{
		RunID: runID, ConversationID: conversation.ID, AgentID: domain.ID(agentID),
		TurnID: turn.ID, MessageID: turn.TriggerMessageID,
		ReasoningEffort: turn.ReasoningEffort, ToolPermissionMode: turn.ToolPermissionMode,
		Diagnostics: turn.Diagnostics, TraceOrigin: turn.TraceOrigin,
	}
	if s.StartRun != nil {
		s.StartRun(runID, input)
	} else {
		go s.runFallback(input)
	}
	return runID, nil
}

// WakeNextTurn 在当前轮次结束后启动目标 Agent 最早的排队轮次。
func (s *Service) WakeNextTurn(conversationID domain.ID, agentID string) {
	_, _, _ = s.StartNextTurn(context.Background(), conversationID, agentID)
}

// StartNextTurn 原子领取并启动目标 Agent 最早的排队轮次。
func (s *Service) StartNextTurn(ctx context.Context, conversationID domain.ID, agentID string) (domain.ID, domain.ID, error) {
	if s == nil || s.Store == nil {
		return "", "", fmt.Errorf("missing conversation gateway")
	}
	conversation, err := s.Store.GetConversation(ctx, conversationID)
	if err != nil {
		return "", "", err
	}
	runID, err := s.startNextTurn(ctx, conversation, agentID)
	if err != nil || runID == "" {
		return runID, "", err
	}
	run, err := s.Store.GetRun(ctx, runID)
	if err != nil {
		return "", "", err
	}
	return runID, run.TurnID, nil
}

func (s *Service) runFallback(input runtime.RunInput) {
	defer s.WakeNextTurn(input.ConversationID, string(input.AgentID))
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
	if run.TurnID != "" {
		if turn, turnErr := s.Store.GetConversationTurn(ctx, run.TurnID); turnErr == nil {
			turn.Status = run.Status
			turn.FinishedAt = run.FinishedAt
			turn.Error = run.Error
			_ = s.Store.UpdateConversationTurn(ctx, turn)
		}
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

func (s *Service) turnIDForRun(ctx context.Context, runID domain.ID) domain.ID {
	if runID == "" || s == nil || s.Store == nil {
		return ""
	}
	run, err := s.Store.GetRun(ctx, runID)
	if err != nil {
		return ""
	}
	return run.TurnID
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
		info.Appearance = strings.TrimSpace(participant.Appearance)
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
			info.Appearance = strings.TrimSpace(employee.Appearance)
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
		"direction":     "outbound",
		"messageId":     messageID,
		"toAgentId":     target.ID,
		"toAgentName":   target.Name,
		"content":       content,
		"noticeContent": noticeContent,
	}
	if toolCallID := tools.SourceToolCallID(ctx); toolCallID != "" {
		payload["toolCallId"] = toolCallID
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
		"direction":      "outbound",
		"scope":          "group",
		"groupMessageId": groupMessageID,
		"messageId":      groupMessageID,
		"messageIds":     messageIDs,
		"toAgentIds":     toAgentIDs,
		"toAgentNames":   toAgentNames,
		"content":        content,
		"noticeContents": noticeContents,
	}
	if toolCallID := tools.SourceToolCallID(ctx); toolCallID != "" {
		payload["toolCallId"] = toolCallID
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
		"direction":     "outbound",
		"scope":         "company",
		"messageId":     messageID,
		"toAgentId":     target.ID,
		"toAgentName":   target.Name,
		"content":       content,
		"noticeContent": noticeContent,
	}
	if toolCallID := tools.SourceToolCallID(ctx); toolCallID != "" {
		payload["toolCallId"] = toolCallID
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
		"direction":      "inbound",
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

func renderAgentMessageNotice(sender messageSenderInfo, messageID domain.ID, content string, metadata map[string]any) string {
	payload := map[string]any{
		"type":           "agent_message_notice",
		"system_message": fmt.Sprintf("收到来自 %q 的消息。", sender.displayName()),
		"message_id":     messageID,
		"content":        content,
	}
	for key, value := range sender.noticeFields() {
		payload[key] = value
	}
	if len(metadata) > 0 {
		payload["metadata"] = cloneMetadata(metadata)
	}
	encoded, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		encoded, _ = json.Marshal(map[string]any{
			"type": "agent_message_notice", "from_agent_id": sender.AgentID,
			"message_id": messageID, "content": content,
		})
	}
	return string(encoded)
}

func renderGroupMessageNotice(sender messageSenderInfo, groupMessageID domain.ID, messageID domain.ID, content string, metadata map[string]any) string {
	payload := map[string]any{
		"type":             "agent_message_notice",
		"scope":            "group",
		"system_message":   fmt.Sprintf("群聊收到来自 %q 的消息。", sender.displayName()),
		"group_message_id": groupMessageID,
		"message_id":       messageID,
		"content":          content,
	}
	for key, value := range sender.noticeFields() {
		payload[key] = value
	}
	if len(metadata) > 0 {
		payload["metadata"] = cloneMetadata(metadata)
	}
	encoded, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		encoded, _ = json.Marshal(map[string]any{
			"type": "agent_message_notice", "scope": "group", "from_agent_id": sender.AgentID,
			"group_message_id": groupMessageID, "message_id": messageID, "content": content,
		})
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
		case domain.ContentLocalFilePath:
			if builder.Len() > 0 {
				builder.WriteString("\n")
			}
			name := strings.TrimSpace(block.FileName)
			if name == "" {
				name = "本地文件"
			}
			builder.WriteString("[文件：" + name + "]")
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
