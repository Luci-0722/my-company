package channels

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

// RouteResult 描述一条外部消息的路由结果。
type RouteResult struct {
	Kind           string
	Reason         string
	ConversationID domain.ID
	MessageID      domain.ID
	RunID          domain.ID
}

// Router 把外部通道消息路由成本地 conversation、message 和 run。
type Router struct {
	store   store.Store
	runtime *runtime.Runtime
	mu      sync.Mutex
	locks   map[string]*sync.Mutex
}

// NewRouter 创建通道路由器。
func NewRouter(store store.Store, runtime *runtime.Runtime) *Router {
	return &Router{
		store:   store,
		runtime: runtime,
		locks:   map[string]*sync.Mutex{},
	}
}

// RouteMessage 按外部聊天绑定路由消息，并异步启动 agent run。
func (r *Router) RouteMessage(ctx context.Context, message ChannelMessage, workspacePath string) (RouteResult, error) {
	lock := r.chatLock(message.Source.ChannelID, message.Source.ExternalChatID)
	lock.Lock()
	defer lock.Unlock()

	settings, err := r.store.GetSettings(ctx)
	if err != nil {
		return RouteResult{}, err
	}
	var isNew bool
	settings.Channels, isNew = MarkSeen(settings.Channels, message.Source.ChannelID, message.Source.ExternalMessageID)
	if !isNew {
		return RouteResult{Kind: "skipped", Reason: "duplicate"}, nil
	}

	binding, ok := GetBinding(settings.Channels, message.Source.ChannelID, message.Source.ExternalChatID)
	if !ok {
		resolvedWorkspace, err := resolveWorkspace(workspacePath)
		if err != nil {
			return RouteResult{}, err
		}
		conversation := newChannelConversation(message, resolvedWorkspace)
		if err := r.store.CreateConversation(ctx, conversation); err != nil {
			return RouteResult{}, err
		}
		settings.Channels, binding = BindConversation(settings.Channels, message.Source.ChannelID, message.Source.ExternalChatID, conversation.ID, resolvedWorkspace)
	}
	settings.Channels = SaveBindingContextToken(settings.Channels, message.Source.ChannelID, message.Source.ExternalChatID, message.ContextToken)
	if err := r.store.SaveSettings(ctx, settings); err != nil {
		return RouteResult{}, err
	}

	userMessage := newChannelUserMessage(binding.ConversationID, message.Text)
	if err := r.store.AddMessage(ctx, userMessage); err != nil {
		return RouteResult{}, err
	}
	runID := domain.NewID("run")
	go func() {
		if r.runtime == nil {
			return
		}
		_, _ = r.runtime.Run(context.Background(), runtime.RunInput{
			RunID:          runID,
			ConversationID: binding.ConversationID,
			MessageID:      userMessage.ID,
		})
	}()
	return RouteResult{
		Kind:           "routed",
		ConversationID: binding.ConversationID,
		MessageID:      userMessage.ID,
		RunID:          runID,
	}, nil
}

func (r *Router) chatLock(channelID string, externalChatID string) *sync.Mutex {
	key := channelID + ":" + externalChatID
	r.mu.Lock()
	defer r.mu.Unlock()
	lock := r.locks[key]
	if lock == nil {
		lock = &sync.Mutex{}
		r.locks[key] = lock
	}
	return lock
}

func newChannelConversation(message ChannelMessage, workspacePath string) domain.Conversation {
	now := time.Now().UTC()
	return domain.Conversation{
		ID:             domain.NewID("conv"),
		Title:          channelConversationTitle(message),
		ThreadID:       domain.NewID("thread"),
		DefaultAgentID: "main",
		WorkspacePath:  workspacePath,
		Agents: []domain.ConversationAgent{{
			ID:        "main",
			Type:      "main",
			Name:      "Main",
			InvitedAt: now,
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func newChannelUserMessage(conversationID domain.ID, text string) domain.Message {
	return domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: conversationID,
		AgentID:        "main",
		Role:           domain.RoleUser,
		Content:        []domain.ContentBlock{{Type: domain.ContentText, Text: text}},
		CreatedAt:      time.Now().UTC(),
	}
}

func channelConversationTitle(message ChannelMessage) string {
	source := message.Source
	if source.ChatType == "group" {
		label := source.SenderName
		if label == "" {
			label = lastRunes(source.ExternalChatID, 8)
		}
		return source.Label + "群聊 · " + label
	}
	if source.SenderName != "" {
		return source.Label + " · " + source.SenderName
	}
	return source.Label + " DM"
}

func resolveWorkspace(workspacePath string) (string, error) {
	path := strings.TrimSpace(workspacePath)
	if path == "" {
		path = "."
	}
	return filepath.Abs(path)
}

func lastRunes(value string, n int) string {
	runes := []rune(value)
	if len(runes) <= n {
		return value
	}
	return string(runes[len(runes)-n:])
}
