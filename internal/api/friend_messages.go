package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"nocode_go/internal/cloudnode"
	"nocode_go/internal/domain"
	"nocode_go/internal/store"

	"github.com/google/uuid"
)

type localFriendEventBroker struct {
	mu          sync.Mutex
	subscribers map[chan []byte]struct{}
}

func newLocalFriendEventBroker() *localFriendEventBroker {
	return &localFriendEventBroker{subscribers: make(map[chan []byte]struct{})}
}

func (b *localFriendEventBroker) subscribe() (<-chan []byte, func()) {
	channel := make(chan []byte, 32)
	b.mu.Lock()
	b.subscribers[channel] = struct{}{}
	b.mu.Unlock()
	return channel, func() {
		b.mu.Lock()
		delete(b.subscribers, channel)
		b.mu.Unlock()
	}
}

func (b *localFriendEventBroker) publish(payload []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for channel := range b.subscribers {
		select {
		case channel <- append([]byte(nil), payload...):
		default:
		}
	}
}

func (s *Server) startFriendEventLoop() {
	s.friendLoopOnce.Do(func() {
		go func() {
			for {
				err := s.cloudNodeManager.StreamSocialEvents(context.Background(), s.handleRemoteFriendEvent)
				delay := 3 * time.Second
				if errors.Is(err, os.ErrNotExist) {
					delay = time.Second
				}
				time.Sleep(delay)
			}
		}()
	})
}

func (s *Server) handleRemoteFriendEvent(payload []byte) error {
	var event struct {
		Type string          `json:"type"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(payload, &event); err != nil {
		return nil
	}
	status, err := s.cloudNodeManager.AccountStatus()
	if err != nil || !status.LoggedIn {
		return err
	}
	accountUserID, _ := status.User["id"].(string)
	switch event.Type {
	case "friend_message.incoming":
		messageStore, ok := s.store.(store.FriendMessageStore)
		if !ok {
			return errors.New("本机消息存储不可用")
		}
		var incoming struct {
			ID      string `json:"id"`
			Content string `json:"content"`
			Sender  struct {
				UserID string `json:"user_id"`
			} `json:"sender"`
			CreatedAt time.Time `json:"created_at"`
		}
		if json.Unmarshal(event.Data, &incoming) != nil || incoming.ID == "" || incoming.Sender.UserID == "" {
			return nil
		}
		now := time.Now().UTC()
		if incoming.CreatedAt.IsZero() {
			incoming.CreatedAt = now
		}
		if err := messageStore.UpsertFriendMessage(context.Background(), domain.FriendMessage{
			ID: incoming.ID, AccountUserID: accountUserID, FriendUserID: incoming.Sender.UserID,
			Direction: domain.FriendMessageIncoming, Content: incoming.Content,
			Status: domain.FriendMessageDelivered, CreatedAt: incoming.CreatedAt, UpdatedAt: now,
		}); err != nil {
			return err
		}
		response, err := s.cloudNodeManager.DoSocialRequest(context.Background(), http.MethodPost, "/v1/friend-messages/"+incoming.ID+"/ack", nil)
		if err != nil || response.Status != http.StatusNoContent {
			return cloudnode.ErrRemoteUnavailable
		}
	case "friend_message.delivered":
		messageStore, ok := s.store.(store.FriendMessageStore)
		if !ok {
			return errors.New("本机消息存储不可用")
		}
		var delivered struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(event.Data, &delivered) == nil && delivered.ID != "" {
			_ = messageStore.UpdateFriendMessageStatus(context.Background(), delivered.ID, domain.FriendMessageDelivered)
		}
	case "social_group.message_incoming":
		messageStore, ok := s.store.(store.SocialGroupMessageStore)
		if !ok {
			return errors.New("本机群聊消息存储不可用")
		}
		var incoming struct {
			ID        string    `json:"id"`
			GroupID   string    `json:"group_id"`
			GroupName string    `json:"group_name"`
			Content   string    `json:"content"`
			CreatedAt time.Time `json:"created_at"`
			Sender    struct {
				Kind        string `json:"kind"`
				UserID      string `json:"user_id"`
				SecretaryID string `json:"secretary_id"`
				OwnerUserID string `json:"owner_user_id"`
				DisplayName string `json:"display_name"`
			} `json:"sender"`
		}
		if json.Unmarshal(event.Data, &incoming) != nil || incoming.ID == "" || incoming.GroupID == "" {
			return nil
		}
		now := time.Now().UTC()
		if incoming.CreatedAt.IsZero() {
			incoming.CreatedAt = now
		}
		senderID := incoming.Sender.UserID
		if incoming.Sender.Kind == "secretary" {
			senderID = incoming.Sender.SecretaryID
		}
		direction := domain.FriendMessageIncoming
		if incoming.Sender.UserID == accountUserID || incoming.Sender.OwnerUserID == accountUserID {
			direction = domain.FriendMessageOutgoing
		}
		message := domain.SocialGroupMessage{
			ID: incoming.ID, AccountUserID: accountUserID, GroupID: incoming.GroupID,
			SenderKind: incoming.Sender.Kind, SenderID: senderID, SenderOwnerUserID: incoming.Sender.OwnerUserID,
			SenderName: incoming.Sender.DisplayName, Direction: direction, Content: incoming.Content,
			Status: domain.FriendMessageDelivered, CreatedAt: incoming.CreatedAt, UpdatedAt: now,
		}
		if err := messageStore.UpsertSocialGroupMessage(context.Background(), message); err != nil {
			return err
		}
		if group, err := s.loadRemoteSocialGroup(context.Background(), incoming.GroupID); err == nil {
			_ = s.deliverSocialGroupMessageToSecretary(context.Background(), group, message)
		}
	case "social_group.updated":
		var update struct {
			GroupID string `json:"group_id"`
		}
		if json.Unmarshal(event.Data, &update) == nil && update.GroupID != "" {
			if group, err := s.loadRemoteSocialGroup(context.Background(), update.GroupID); err == nil {
				if conversation, secretary, err := s.mobileSecretaryConversation(context.Background()); err == nil {
					for _, item := range group.Secretaries {
						if item.OwnerUserID == accountUserID && item.SecretaryID == secretary.ID {
							_ = s.enqueueSocialGroupMembers(context.Background(), conversation, secretary, group)
							break
						}
					}
				}
			}
		}
	}
	s.friendEvents.publish(payload)
	return nil
}

func (s *Server) serveFriendEvents(w http.ResponseWriter, r *http.Request) {
	channel, unsubscribe := s.friendEvents.subscribe()
	defer unsubscribe()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	controller := http.NewResponseController(w)
	_, _ = w.Write([]byte(": connected\n\n"))
	_ = controller.Flush()
	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case payload := <-channel:
			_, _ = w.Write([]byte("event: update\ndata: "))
			_, _ = w.Write(payload)
			_, _ = w.Write([]byte("\n\n"))
			if controller.Flush() != nil {
				return
			}
		case <-heartbeat.C:
			_, _ = w.Write([]byte(": heartbeat\n\n"))
			if controller.Flush() != nil {
				return
			}
		}
	}
}

func (s *Server) handleLocalFriendMessages(w http.ResponseWriter, r *http.Request, friendUserID string) {
	messageStore, ok := s.store.(store.FriendMessageStore)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, errors.New("本机消息存储不可用"))
		return
	}
	status, err := s.cloudNodeManager.AccountStatus()
	if err != nil || !status.LoggedIn {
		writeError(w, http.StatusUnauthorized, errors.New("请先登录在线账号"))
		return
	}
	accountUserID, _ := status.User["id"].(string)
	if r.Method == http.MethodGet {
		messages, err := messageStore.ListFriendMessages(r.Context(), accountUserID, friendUserID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, errors.New("读取本机聊天记录失败"))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"messages": messages}})
		return
	}
	var request struct {
		ID      string `json:"id"`
		Content string `json:"content"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, localSocialBodyLimit)).Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("消息格式无效"))
		return
	}
	request.ID = strings.TrimSpace(request.ID)
	request.Content = strings.TrimSpace(request.Content)
	if _, err := uuid.Parse(request.ID); err != nil || utf8.RuneCountInString(request.Content) < 1 || utf8.RuneCountInString(request.Content) > 4000 {
		writeError(w, http.StatusBadRequest, errors.New("消息内容需为 1 到 4000 个字符"))
		return
	}
	now := time.Now().UTC()
	message := domain.FriendMessage{
		ID: request.ID, AccountUserID: accountUserID, FriendUserID: friendUserID,
		Direction: domain.FriendMessageOutgoing, Content: request.Content,
		Status: domain.FriendMessageSending, CreatedAt: now, UpdatedAt: now,
	}
	if err := messageStore.UpsertFriendMessage(r.Context(), message); err != nil {
		writeError(w, http.StatusInternalServerError, errors.New("保存消息失败"))
		return
	}
	body, _ := json.Marshal(map[string]string{"id": request.ID, "content": request.Content})
	response, remoteErr := s.cloudNodeManager.DoSocialRequest(r.Context(), http.MethodPost, "/v1/friends/"+friendUserID+"/messages", body)
	if remoteErr != nil || response.Status < 200 || response.Status >= 300 {
		_ = messageStore.UpdateFriendMessageStatus(context.Background(), message.ID, domain.FriendMessageFailed)
		s.writeSocialProxyResponse(w, response, remoteErr)
		return
	}
	_ = messageStore.UpdateFriendMessageStatus(r.Context(), message.ID, domain.FriendMessageDelivered)
	message.Status = domain.FriendMessageDelivered
	message.UpdatedAt = time.Now().UTC()
	writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]any{"message": message}})
}
