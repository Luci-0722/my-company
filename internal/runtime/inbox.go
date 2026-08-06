package runtime

import (
	"context"
	"strings"
	"sync"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

// AgentInbox 暂存投递给运行中 Agent 的消息，runtime 会在安全点消费。
type AgentInbox interface {
	AddInboxMessage(ctx context.Context, message domain.AgentInboxMessage) error
	HasPending(ctx context.Context, conversationID domain.ID, agentID string) (bool, error)
	Drain(ctx context.Context, conversationID domain.ID, agentID string) ([]domain.AgentInboxMessage, error)
}

// MemoryAgentInbox 按会话和 Agent 保存运行中的追加消息。
type MemoryAgentInbox struct {
	mu       sync.Mutex
	messages map[domain.ID][]domain.AgentInboxMessage
}

// NewMemoryAgentInbox 创建运行中消息缓冲区。
func NewMemoryAgentInbox() *MemoryAgentInbox {
	return &MemoryAgentInbox{
		messages: make(map[domain.ID][]domain.AgentInboxMessage),
	}
}

// Add 把一条消息追加到对应 Agent 的缓冲区。
func (p *MemoryAgentInbox) Add(ctx context.Context, message domain.Message) error {
	mode := domain.AgentInboxModeTrigger
	if message.ContextOnly {
		mode = domain.AgentInboxModeInjectOnly
	}
	return p.AddInboxMessage(ctx, domain.AgentInboxMessage{
		ID: message.ID, ConversationID: message.ConversationID, AgentID: message.AgentID,
		Role: message.Role, Content: messageText(message), Source: domain.AgentInboxSourceEmployeeMessage,
		Mode: mode, AvailableAt: message.CreatedAt, CreatedAt: message.CreatedAt,
	})
}

// AddInboxMessage 保留运行时注入消息的来源、模式和结构化元数据。
func (p *MemoryAgentInbox) AddInboxMessage(ctx context.Context, message domain.AgentInboxMessage) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.messages[p.key(message.ConversationID, message.AgentID)] = append(p.messages[p.key(message.ConversationID, message.AgentID)], message)
	return nil
}

// HasPending 判断某个 Agent 当前是否有待处理消息。
func (p *MemoryAgentInbox) HasPending(ctx context.Context, conversationID domain.ID, agentID string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.messages[p.key(conversationID, agentID)]) > 0, nil
}

// Drain 取出并清空某个 Agent 的全部待处理消息。
func (p *MemoryAgentInbox) Drain(ctx context.Context, conversationID domain.ID, agentID string) ([]domain.AgentInboxMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	key := p.key(conversationID, agentID)
	messages := append([]domain.AgentInboxMessage(nil), p.messages[key]...)
	delete(p.messages, key)
	return messages, nil
}

func (p *MemoryAgentInbox) key(conversationID domain.ID, agentID string) domain.ID {
	return domain.ID(string(conversationID) + ":" + agentID)
}

// StoreAgentInbox 使用持久化 store 保存员工 inbox。
type StoreAgentInbox struct {
	store store.Store
}

// NewStoreAgentInbox 创建持久化员工 inbox。
func NewStoreAgentInbox(store store.Store) *StoreAgentInbox {
	return &StoreAgentInbox{store: store}
}

// Add 把普通上下文消息写入持久化 inbox。
func (p *StoreAgentInbox) Add(ctx context.Context, message domain.Message) error {
	if p == nil || p.store == nil {
		return ErrMissingDependency
	}
	return p.store.EnqueueAgentInboxMessage(ctx, domain.AgentInboxMessage{
		ID:             message.ID,
		ConversationID: message.ConversationID,
		AgentID:        message.AgentID,
		Role:           message.Role,
		Content:        messageText(message),
		Source:         domain.AgentInboxSourceEmployeeMessage,
		Mode:           domain.AgentInboxModeInjectOnly,
		AvailableAt:    message.CreatedAt,
		CreatedAt:      message.CreatedAt,
	})
}

// AddInboxMessage 保留来源、批次展示和唤醒语义后写入持久化 inbox。
func (p *StoreAgentInbox) AddInboxMessage(ctx context.Context, message domain.AgentInboxMessage) error {
	if p == nil || p.store == nil {
		return ErrMissingDependency
	}
	return p.store.EnqueueAgentInboxMessage(ctx, message)
}

// HasPending 判断某个 Agent 当前是否有待处理消息。
func (p *StoreAgentInbox) HasPending(ctx context.Context, conversationID domain.ID, agentID string) (bool, error) {
	if p == nil || p.store == nil {
		return false, ErrMissingDependency
	}
	return p.store.HasAgentInboxMessages(ctx, conversationID, agentID, time.Now().UTC())
}

// Drain 从持久化 inbox 取出并删除某个 Agent 的待处理消息。
func (p *StoreAgentInbox) Drain(ctx context.Context, conversationID domain.ID, agentID string) ([]domain.AgentInboxMessage, error) {
	if p == nil || p.store == nil {
		return nil, ErrMissingDependency
	}
	return p.store.DrainAgentInboxMessages(ctx, conversationID, agentID, time.Now().UTC())
}

func messageText(message domain.Message) string {
	var builder strings.Builder
	for _, block := range message.Content {
		if block.Type != domain.ContentText || block.Text == "" {
			continue
		}
		if builder.Len() > 0 {
			builder.WriteByte('\n')
		}
		builder.WriteString(block.Text)
	}
	return builder.String()
}
