package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"nocode_go/internal/cloudnode"
	"nocode_go/internal/domain"
	"nocode_go/internal/runtime"
	"nocode_go/internal/socialattachment"
	"nocode_go/internal/store"

	"github.com/google/uuid"
)

type localSocialGroup struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	OwnerUserID string                 `json:"owner_user_id"`
	Members     []localSocialMember    `json:"members"`
	Secretaries []localSocialSecretary `json:"secretaries"`
}

type localSocialMember struct {
	Profile struct {
		UserID             string `json:"user_id"`
		DisplayName        string `json:"display_name"`
		ChairmanAppearance string `json:"chairman_appearance"`
	} `json:"profile"`
	Role   string `json:"role"`
	Online bool   `json:"online"`
}

func socialGroupSenderAppearance(group localSocialGroup, message domain.SocialGroupMessage) string {
	if message.SenderKind == "human" {
		for _, member := range group.Members {
			if member.Profile.UserID == message.SenderID {
				return strings.TrimSpace(member.Profile.ChairmanAppearance)
			}
		}
		return ""
	}
	for _, secretary := range group.Secretaries {
		if secretary.SecretaryID == message.SenderID || (message.SenderOwnerUserID != "" && secretary.OwnerUserID == message.SenderOwnerUserID) {
			return strings.TrimSpace(secretary.Appearance)
		}
	}
	return ""
}

func socialGroupDisplayAttachments(attachments []domain.SocialAttachment) []domain.SocialAttachment {
	display := append([]domain.SocialAttachment(nil), attachments...)
	for index := range display {
		if display[index].Status == domain.SocialAttachmentAvailable && display[index].LocalPath != "" {
			display[index].ContentURL = "/api/social/attachments/" + display[index].ID + "/content"
		}
	}
	return display
}

type localSocialSecretary struct {
	OwnerUserID     string `json:"owner_user_id"`
	SecretaryID     string `json:"secretary_id"`
	DisplayName     string `json:"display_name"`
	Name            string `json:"name"`
	Appearance      string `json:"appearance"`
	Online          bool   `json:"online"`
	ReceiveMessages bool   `json:"receive_messages"`
	WakeMode        string `json:"wake_mode"`
	AllowSpeaking   bool   `json:"allow_speaking"`
}

type localSocialGroupMention struct {
	Kind        string `json:"kind"`
	UserID      string `json:"user_id,omitempty"`
	OwnerUserID string `json:"owner_user_id,omitempty"`
	SecretaryID string `json:"secretary_id,omitempty"`
}

type localSecretaryDelivery struct {
	SecretaryID string `json:"secretary_id"`
	Receive     bool   `json:"receive"`
	Wake        bool   `json:"wake"`
}

func socialGroupMessageDirection(senderKind, senderUserID, accountUserID string) domain.FriendMessageDirection {
	if senderKind == "human" && senderUserID == accountUserID {
		return domain.FriendMessageOutgoing
	}
	return domain.FriendMessageIncoming
}

func socialGroupMessageSenderType(message domain.SocialGroupMessage) string {
	accountUserID := strings.TrimSpace(message.AccountUserID)
	switch strings.TrimSpace(message.SenderKind) {
	case "human":
		if accountUserID != "" && strings.TrimSpace(message.SenderID) == accountUserID {
			return "本公司董事长"
		}
		return "其他公司董事长"
	case "secretary":
		if accountUserID != "" && strings.TrimSpace(message.SenderOwnerUserID) == accountUserID {
			return "本公司秘书"
		}
		return "其他公司秘书"
	default:
		return "未知身份"
	}
}

func renderSocialGroupAgentMessage(group localSocialGroup, message domain.SocialGroupMessage) string {
	replyTargetID := "social-group:" + group.ID
	attachments := make([]map[string]any, 0, len(message.Attachments))
	for _, attachment := range message.Attachments {
		item := map[string]any{
			"id": attachment.ID, "kind": attachment.Kind, "name": attachment.Name,
			"media_type": attachment.MediaType, "size_bytes": attachment.SizeBytes,
		}
		if attachment.Kind == "file" {
			if attachment.Status == domain.SocialAttachmentAvailable && attachment.LocalPath != "" {
				item["resource"] = map[string]any{
					"id": attachment.ID, "type": "local_file", "path": attachment.LocalPath,
				}
				item["state"] = "文件已有本机 Resource 来源，可通过 Resource 路径读取"
			} else {
				item["state"] = "文件尚未由董事长手动下载，当前没有本机路径"
			}
		} else if attachment.Status == domain.SocialAttachmentAvailable {
			item["state"] = "图片已作为视觉内容附在本消息中"
		} else {
			item["state"] = "图片暂不可读"
		}
		attachments = append(attachments, item)
	}
	notice, _ := json.Marshal(map[string]any{
		"type": "agent_message_notice", "scope": "online_social_group",
		"group_id": group.ID, "group_name": group.Name, "from_name": message.SenderName,
		"from_type": socialGroupMessageSenderType(message), "message_id": message.ID,
		"system_message": fmt.Sprintf("在线好友群“%s”收到来自 %q 的消息。", group.Name, message.SenderName),
		"content":        message.Content, "attachments": attachments, "reply_target_id": replyTargetID,
		"instruction": fmt.Sprintf("是否回复由你自行判断；如需回复，请使用 send_message，target_id=%s。", replyTargetID),
	})
	return string(notice)
}

func socialGroupSecretaryContent(group localSocialGroup, message domain.SocialGroupMessage) []domain.ContentBlock {
	blocks := []domain.ContentBlock{{Type: domain.ContentText, Text: renderSocialGroupAgentMessage(group, message)}}
	for _, attachment := range message.Attachments {
		if attachment.Kind != "image" || attachment.Status != domain.SocialAttachmentAvailable || attachment.LocalPath == "" {
			continue
		}
		imageURL, err := socialattachment.ModelDataURL(attachment.LocalPath, attachment.MediaType)
		if err != nil {
			continue
		}
		blocks = append(blocks, domain.ContentBlock{Type: domain.ContentImageURL, ImageURL: imageURL})
	}
	return blocks
}

func (s *Server) handleLocalSocialGroupMessages(w http.ResponseWriter, r *http.Request, groupID string) {
	messageStore, ok := s.store.(store.SocialGroupMessageStore)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, errors.New("本机群聊消息存储不可用"))
		return
	}
	accountUserID, ok := s.currentSocialAccountUserID(w)
	if !ok {
		return
	}
	if r.Method == http.MethodGet {
		messages, err := messageStore.ListSocialGroupMessages(r.Context(), accountUserID, groupID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, errors.New("读取本机群聊记录失败"))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"messages": messages}})
		return
	}
	var request struct {
		ID            string                    `json:"id"`
		Content       string                    `json:"content"`
		AttachmentIDs []string                  `json:"attachment_ids"`
		Mentions      []localSocialGroupMention `json:"mentions"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, localSocialBodyLimit)).Decode(&request) != nil {
		writeError(w, http.StatusBadRequest, errors.New("群消息格式无效"))
		return
	}
	request.ID = strings.TrimSpace(request.ID)
	request.Content = strings.TrimSpace(request.Content)
	contentLength := utf8.RuneCountInString(request.Content)
	if _, err := uuid.Parse(request.ID); err != nil || contentLength > 4000 || (contentLength < 1 && len(request.AttachmentIDs) == 0) {
		writeError(w, http.StatusBadRequest, errors.New("消息需包含文字或附件，文字不能超过 4000 个字符"))
		return
	}
	group, err := s.loadRemoteSocialGroup(r.Context(), groupID)
	if err != nil {
		writeError(w, http.StatusBadGateway, errors.New("读取群聊资料失败"))
		return
	}
	senderName := socialGroupMemberName(group, accountUserID)
	attachments, err := s.bindLocalSocialAttachments(r.Context(), accountUserID, "group", groupID, request.ID, request.AttachmentIDs)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	now := time.Now().UTC()
	message := domain.SocialGroupMessage{
		ID: request.ID, AccountUserID: accountUserID, GroupID: groupID,
		SenderKind: "human", SenderID: accountUserID, SenderOwnerUserID: accountUserID, SenderName: senderName,
		Direction: domain.FriendMessageOutgoing, Content: request.Content, Attachments: attachments,
		Status: domain.FriendMessageSending, CreatedAt: now, UpdatedAt: now,
	}
	if err := messageStore.UpsertSocialGroupMessage(r.Context(), message); err != nil {
		writeError(w, http.StatusInternalServerError, errors.New("保存群消息失败"))
		return
	}
	body, _ := json.Marshal(map[string]any{
		"id": request.ID, "content": request.Content, "sender_type": "human",
		"attachment_ids": request.AttachmentIDs, "mentions": request.Mentions,
	})
	response, remoteErr := s.cloudNodeManager.DoSocialRequest(r.Context(), http.MethodPost, "/v1/social-groups/"+groupID+"/messages", body)
	if remoteErr != nil || response.Status < 200 || response.Status >= 300 {
		_ = messageStore.UpdateSocialGroupMessageStatus(context.Background(), message.ID, domain.FriendMessageFailed)
		s.writeSocialProxyResponse(w, response, remoteErr)
		return
	}
	_ = messageStore.UpdateSocialGroupMessageStatus(r.Context(), message.ID, domain.FriendMessageDelivered)
	message.Status = domain.FriendMessageDelivered
	message.UpdatedAt = time.Now().UTC()
	writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]any{"message": message}})
}

func (s *Server) handleLocalSocialGroupSecretary(w http.ResponseWriter, r *http.Request, groupID string) {
	conversation, secretary, err := s.mobileSecretaryConversation(r.Context())
	if err != nil {
		writeError(w, http.StatusNotFound, errors.New("请先在公司里初始化自己的秘书"))
		return
	}
	body, _ := json.Marshal(map[string]string{
		"secretary_id": secretary.ID, "name": secretary.Name, "appearance": secretary.Appearance,
	})
	response, remoteErr := s.cloudNodeManager.DoSocialRequest(r.Context(), http.MethodPut, "/v1/social-groups/"+groupID+"/secretary", body)
	if remoteErr == nil && response.Status >= 200 && response.Status < 300 {
		if group, err := socialGroupFromResponse(response.Body); err == nil {
			_ = s.enqueueSocialGroupMembers(r.Context(), conversation, secretary, group)
		}
	}
	s.writeSocialProxyResponse(w, response, remoteErr)
}

func (s *Server) sendSocialGroupSecretaryMessage(ctx context.Context, groupID, secretaryID, content string) (string, error) {
	messageStore, ok := s.store.(store.SocialGroupMessageStore)
	if !ok || s.cloudNodeManager == nil {
		return "", errors.New("在线群聊发送能力不可用")
	}
	status, err := s.cloudNodeManager.AccountStatus()
	if err != nil || !status.LoggedIn {
		return "", errors.New("请先登录在线账号")
	}
	accountUserID, _ := status.User["id"].(string)
	group, err := s.loadRemoteSocialGroup(ctx, groupID)
	if err != nil {
		return "", errors.New("读取群聊资料失败")
	}
	secretaryName := "我的秘书"
	if groupSecretary, found := ownSocialGroupSecretary(group, accountUserID, secretaryID); found {
		if !groupSecretary.AllowSpeaking {
			return "", errors.New("秘书当前禁止在在线群发言")
		}
		secretaryName = groupSecretary.DisplayName
	}
	messageID := uuid.NewString()
	now := time.Now().UTC()
	message := domain.SocialGroupMessage{
		ID: messageID, AccountUserID: accountUserID, GroupID: groupID,
		SenderKind: "secretary", SenderID: secretaryID, SenderOwnerUserID: accountUserID, SenderName: secretaryName,
		Direction: domain.FriendMessageIncoming, Content: strings.TrimSpace(content),
		Status: domain.FriendMessageSending, CreatedAt: now, UpdatedAt: now,
	}
	if err := messageStore.UpsertSocialGroupMessage(ctx, message); err != nil {
		return "", err
	}
	body, _ := json.Marshal(map[string]string{
		"id": messageID, "content": message.Content, "sender_type": "secretary", "secretary_id": secretaryID,
	})
	response, remoteErr := s.cloudNodeManager.DoSocialRequest(ctx, http.MethodPost, "/v1/social-groups/"+groupID+"/messages", body)
	if remoteErr != nil || response.Status < 200 || response.Status >= 300 {
		_ = messageStore.UpdateSocialGroupMessageStatus(context.Background(), messageID, domain.FriendMessageFailed)
		return "", errors.New("在线群消息发送失败")
	}
	_ = messageStore.UpdateSocialGroupMessageStatus(ctx, messageID, domain.FriendMessageDelivered)
	return messageID, nil
}

func (s *Server) currentSocialAccountUserID(w http.ResponseWriter) (string, bool) {
	status, err := s.cloudNodeManager.AccountStatus()
	if err != nil || !status.LoggedIn {
		writeError(w, http.StatusUnauthorized, errors.New("请先登录在线账号"))
		return "", false
	}
	userID, _ := status.User["id"].(string)
	return userID, userID != ""
}

func (s *Server) loadRemoteSocialGroup(ctx context.Context, groupID string) (localSocialGroup, error) {
	response, err := s.cloudNodeManager.DoSocialRequest(ctx, http.MethodGet, "/v1/social-groups/"+groupID, nil)
	if err != nil || response.Status < 200 || response.Status >= 300 {
		return localSocialGroup{}, cloudnode.ErrRemoteUnavailable
	}
	return socialGroupFromResponse(response.Body)
}

func socialGroupFromResponse(body []byte) (localSocialGroup, error) {
	var envelope struct {
		Data struct {
			Group localSocialGroup `json:"group"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil || envelope.Data.Group.ID == "" {
		return localSocialGroup{}, fmt.Errorf("群聊资料无效")
	}
	return envelope.Data.Group, nil
}

func socialGroupMemberName(group localSocialGroup, userID string) string {
	for _, member := range group.Members {
		if member.Profile.UserID == userID {
			return member.Profile.DisplayName
		}
	}
	return "我"
}

func ownSocialGroupSecretary(group localSocialGroup, accountUserID, secretaryID string) (localSocialSecretary, bool) {
	for _, secretary := range group.Secretaries {
		if secretary.OwnerUserID == accountUserID && secretary.SecretaryID == secretaryID {
			return secretary, true
		}
	}
	return localSocialSecretary{}, false
}

func (s *Server) enqueueSocialGroupMembers(ctx context.Context, conversation domain.Conversation, secretary domain.ConversationAgent, group localSocialGroup) error {
	lines := make([]string, 0, len(group.Members)+len(group.Secretaries))
	for _, member := range group.Members {
		relation := "群成员"
		if member.Profile.UserID == group.OwnerUserID {
			relation = "群主"
		}
		lines = append(lines, fmt.Sprintf("- %s（真人，%s）", member.Profile.DisplayName, relation))
	}
	for _, item := range group.Secretaries {
		lines = append(lines, fmt.Sprintf("- %s（秘书，所属用户：%s）", item.DisplayName, socialGroupMemberName(group, item.OwnerUserID)))
	}
	now := time.Now().UTC()
	return s.store.EnqueueAgentInboxMessage(ctx, domain.AgentInboxMessage{
		ID: domain.NewID("inbox"), ConversationID: conversation.ID, AgentID: secretary.ID,
		EmployeeID: domain.ID(secretary.EmployeeID), Role: domain.RoleSystem,
		Content: fmt.Sprintf("<system message> 你已加入在线好友群“%s”（群号：%s）。当前成员名册如下：\n%s\n在线群昵称与公司内称呼可能不同，请按此名册识别消息发送者。", group.Name, group.ID, strings.Join(lines, "\n")),
		Source:  domain.AgentInboxSourceSocialGroupMembers, Mode: domain.AgentInboxModeInjectOnly,
		AvailableAt: now, CreatedAt: now, Metadata: map[string]any{"group_id": group.ID, "group_name": group.Name},
	})
}

func (s *Server) deliverSocialGroupMessageToSecretary(ctx context.Context, group localSocialGroup, message domain.SocialGroupMessage, delivery localSecretaryDelivery) error {
	if message.TargetAgentID != "" {
		return nil
	}
	conversation, secretary, err := s.mobileSecretaryConversation(ctx)
	if err != nil {
		return nil
	}
	if message.SenderKind == "secretary" && message.SenderID == secretary.ID {
		return nil
	}
	status, err := s.cloudNodeManager.AccountStatus()
	if err != nil {
		return nil
	}
	accountUserID, _ := status.User["id"].(string)
	_, inGroup := ownSocialGroupSecretary(group, accountUserID, secretary.ID)
	if !delivery.Receive || delivery.SecretaryID != secretary.ID || !inGroup || (message.SenderKind == "secretary" && message.SenderOwnerUserID == accountUserID && message.SenderID == secretary.ID) {
		return nil
	}
	message.TargetAgentID = secretary.ID
	if messageStore, ok := s.store.(store.SocialGroupMessageStore); ok {
		if err := messageStore.UpsertSocialGroupMessage(ctx, message); err != nil {
			return err
		}
	}
	now := time.Now().UTC()
	inbox := domain.AgentInboxMessage{
		ID: domain.ID("social-group-" + message.ID), ConversationID: conversation.ID, AgentID: secretary.ID,
		EmployeeID: domain.ID(secretary.EmployeeID), Role: domain.RoleSystem,
		Content: renderSocialGroupAgentMessage(group, message), ContentBlocks: socialGroupSecretaryContent(group, message),
		Source: domain.AgentInboxSourceSocialGroupMessage, Mode: domain.AgentInboxModeInjectOnly,
		AvailableAt: now, CreatedAt: now,
		Metadata: map[string]any{
			"group_id": group.ID, "group_name": group.Name, "message_id": message.ID,
			"channel": "social_group", "source_message_id": message.ID,
			"sender_kind": message.SenderKind, "sender_id": message.SenderID,
			"sender_owner_user_id": message.SenderOwnerUserID, "sender_name": message.SenderName,
			"sender_appearance": socialGroupSenderAppearance(group, message),
			"display_content":   message.Content, "source_created_at": message.CreatedAt,
			"attachments": socialGroupDisplayAttachments(message.Attachments), "reply_target_id": "social-group:" + group.ID,
		},
	}
	if err := s.store.EnqueueAgentInboxMessage(ctx, inbox); err != nil {
		return err
	}
	if delivery.Wake {
		s.queueSocialGroupSecretaryWake(conversation, secretary, message)
	}
	return nil
}

func (s *Server) queueSocialGroupMessageForSecretary(accountUserID, groupID, messageID string, delivery localSecretaryDelivery) {
	if !delivery.Receive {
		return
	}
	key := accountUserID + ":" + messageID
	s.mu.Lock()
	if _, exists := s.secretaryDeliveries[key]; exists {
		s.mu.Unlock()
		return
	}
	s.secretaryDeliveries[key] = struct{}{}
	s.mu.Unlock()
	go func() {
		defer func() {
			s.mu.Lock()
			delete(s.secretaryDeliveries, key)
			s.mu.Unlock()
		}()
		deadline := time.Now().Add(2 * time.Minute)
		pollDelay := 300 * time.Millisecond
		for {
			message, found, err := s.loadStoredSocialGroupMessage(context.Background(), accountUserID, groupID, messageID)
			if err != nil || !found {
				return
			}
			if message.TargetAgentID != "" {
				return
			}
			waitingForImage := false
			for _, attachment := range message.Attachments {
				if attachment.Kind == "image" && attachment.Status == domain.SocialAttachmentDownloading {
					waitingForImage = true
					break
				}
			}
			if !waitingForImage || time.Now().After(deadline) {
				if group, err := s.loadRemoteSocialGroup(context.Background(), groupID); err == nil {
					_ = s.deliverSocialGroupMessageToSecretary(context.Background(), group, message, delivery)
				}
				return
			}
			time.Sleep(pollDelay)
			pollDelay = min(3*time.Second, pollDelay*2)
		}
	}()
}

func (s *Server) queueSocialGroupSecretaryWake(conversation domain.Conversation, secretary domain.ConversationAgent, source domain.SocialGroupMessage) {
	key := string(conversation.ID) + ":" + secretary.ID
	s.mu.Lock()
	generation := s.secretaryWakeups[key] + 1
	s.secretaryWakeups[key] = generation
	start := generation == 1
	s.mu.Unlock()
	if !start {
		return
	}
	go s.runSocialGroupSecretaryWakeLoop(key, conversation, secretary, source)
}

func (s *Server) runSocialGroupSecretaryWakeLoop(key string, conversation domain.Conversation, secretary domain.ConversationAgent, source domain.SocialGroupMessage) {
	deadline := time.Now().Add(2 * time.Minute)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		generation := s.secretaryWakeups[key]
		s.mu.Unlock()
		pending, pendingErr := s.inbox.HasPending(context.Background(), conversation.ID, secretary.ID)
		if pendingErr != nil {
			time.Sleep(500 * time.Millisecond)
			continue
		}
		if !pending {
			s.mu.Lock()
			if s.secretaryWakeups[key] == generation {
				delete(s.secretaryWakeups, key)
				s.mu.Unlock()
				return
			}
			s.mu.Unlock()
			continue
		}

		now := time.Now().UTC()
		trigger, turnSource := socialGroupWakeTrigger(conversation, secretary, source, now)
		_, err := s.gateway.DeliverExternalTrigger(context.Background(), conversation, secretary.ID, trigger, turnSource, runtime.ToolPermissionFullAccess)
		if err != nil {
			time.Sleep(500 * time.Millisecond)
			continue
		}

		for time.Now().Before(deadline) {
			stillPending, err := s.inbox.HasPending(context.Background(), conversation.ID, secretary.ID)
			if err == nil && !stillPending {
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
	s.mu.Lock()
	delete(s.secretaryWakeups, key)
	s.mu.Unlock()
}

func socialGroupWakeTrigger(conversation domain.Conversation, secretary domain.ConversationAgent, source domain.SocialGroupMessage, now time.Time) (domain.Message, domain.ConversationTurnSource) {
	trigger := domain.Message{
		ID: domain.NewID("msg"), ConversationID: conversation.ID, AgentID: secretary.ID,
		Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "<system message> 在线好友群 Inbox 收到新消息，请结合刚注入的群聊上下文自行判断是否需要处理或回复。"}},
		ContextOnly: true, CreatedAt: now,
	}
	sourceInfo := domain.ConversationTurnSource{
		Kind: domain.ConversationTurnSourceExternal, Channel: "social_group", ChannelName: "在线好友群",
		SourceMessageID: domain.ID(source.ID), SenderName: source.SenderName,
	}
	return trigger, sourceInfo
}

func (s *Server) loadStoredSocialGroupMessage(ctx context.Context, accountUserID, groupID, messageID string) (domain.SocialGroupMessage, bool, error) {
	messageStore, ok := s.store.(store.SocialGroupMessageStore)
	if !ok {
		return domain.SocialGroupMessage{}, false, errors.New("本机群聊消息存储不可用")
	}
	messages, err := messageStore.ListSocialGroupMessages(ctx, accountUserID, groupID)
	if err != nil {
		return domain.SocialGroupMessage{}, false, err
	}
	for _, message := range messages {
		if message.ID == messageID {
			return message, true, nil
		}
	}
	return domain.SocialGroupMessage{}, false, nil
}

func (s *Server) enqueueDownloadedSocialAttachmentForSecretary(ctx context.Context, attachment domain.SocialAttachment) {
	if attachment.MessageKind != "group" || attachment.Kind != "file" || attachment.LocalPath == "" {
		return
	}
	conversation, secretary, err := s.mobileSecretaryConversation(ctx)
	if err != nil {
		return
	}
	status, err := s.cloudNodeManager.AccountStatus()
	if err != nil {
		return
	}
	accountUserID, _ := status.User["id"].(string)
	group, err := s.loadRemoteSocialGroup(ctx, attachment.TargetID)
	if err != nil {
		return
	}
	if _, inGroup := ownSocialGroupSecretary(group, accountUserID, secretary.ID); !inGroup {
		return
	}
	now := time.Now().UTC()
	_ = s.store.EnqueueAgentInboxMessage(ctx, domain.AgentInboxMessage{
		ID: domain.NewID("inbox"), ConversationID: conversation.ID, AgentID: secretary.ID,
		EmployeeID: domain.ID(secretary.EmployeeID), Role: domain.RoleSystem,
		Content: renderDownloadedSocialAttachmentNotice(attachment), Source: domain.AgentInboxSourceSocialGroupMessage,
		Mode: domain.AgentInboxModeInjectOnly, AvailableAt: now, CreatedAt: now,
		Metadata: map[string]any{"group_id": attachment.TargetID, "message_id": attachment.MessageID, "attachment_id": attachment.ID},
	})
}

func renderDownloadedSocialAttachmentNotice(attachment domain.SocialAttachment) string {
	payload, _ := json.Marshal(map[string]any{
		"type": "social_group_attachment_downloaded", "group_id": attachment.TargetID,
		"message_id": attachment.MessageID, "name": attachment.Name,
		"size_bytes": attachment.SizeBytes,
		"resource": map[string]any{
			"id": attachment.ID, "type": "local_file", "path": attachment.LocalPath,
		},
		"system_message": fmt.Sprintf("董事长已手动下载一份在线群文件，文件已保存到本机路径 %q。", attachment.LocalPath),
	})
	return "<system message> " + string(payload)
}
