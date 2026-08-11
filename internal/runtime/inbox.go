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
	HasPending(ctx context.Context, conversationID domain.ID, agentID string, mode domain.AgentInboxMode) (bool, error)
	Claim(ctx context.Context, conversationID domain.ID, agentID string, mode domain.AgentInboxMode) (domain.AgentInboxBatch, error)
	Ack(ctx context.Context, claimID domain.ID) error
	Release(ctx context.Context, claimID domain.ID) error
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
	return p.AddInboxMessage(ctx, domain.AgentInboxMessage{
		ID: message.ID, ConversationID: message.ConversationID, AgentID: message.AgentID,
		Role: message.Role, Content: messageText(message), Source: domain.AgentInboxSourceEmployeeMessage,
		Mode: domain.AgentInboxModeInject, AvailableAt: message.CreatedAt, CreatedAt: message.CreatedAt,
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
func (p *MemoryAgentInbox) HasPending(ctx context.Context, conversationID domain.ID, agentID string, mode domain.AgentInboxMode) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, message := range p.messages[p.key(conversationID, agentID)] {
		if message.Mode == mode && message.ClaimID == "" && !message.AvailableAt.After(time.Now().UTC()) {
			return true, nil
		}
	}
	return false, nil
}

// Claim 领取指定逻辑队列的全部待处理消息。
func (p *MemoryAgentInbox) Claim(ctx context.Context, conversationID domain.ID, agentID string, mode domain.AgentInboxMode) (domain.AgentInboxBatch, error) {
	if err := ctx.Err(); err != nil {
		return domain.AgentInboxBatch{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	key := p.key(conversationID, agentID)
	claimID := domain.NewID("inbox-claim")
	now := time.Now().UTC()
	entries := make([]domain.AgentInboxMessage, 0)
	for index := range p.messages[key] {
		message := &p.messages[key][index]
		if message.Mode != mode || message.ClaimID != "" || message.AvailableAt.After(now) {
			continue
		}
		message.ClaimID, message.ClaimedAt = claimID, now
		entries = append(entries, *message)
	}
	if len(entries) == 0 {
		return domain.AgentInboxBatch{Mode: mode}, nil
	}
	return domain.AgentInboxBatch{ClaimID: claimID, Mode: mode, Entries: entries}, nil
}

func (p *MemoryAgentInbox) Ack(ctx context.Context, claimID domain.ID) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for key, messages := range p.messages {
		kept := messages[:0]
		for _, message := range messages {
			if message.ClaimID != claimID {
				kept = append(kept, message)
			}
		}
		if len(kept) == 0 {
			delete(p.messages, key)
		} else {
			p.messages[key] = kept
		}
	}
	return nil
}

func (p *MemoryAgentInbox) Release(ctx context.Context, claimID domain.ID) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for key := range p.messages {
		for index := range p.messages[key] {
			if p.messages[key][index].ClaimID == claimID {
				p.messages[key][index].ClaimID = ""
				p.messages[key][index].ClaimedAt = time.Time{}
			}
		}
	}
	return nil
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
		Mode:           domain.AgentInboxModeInject,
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
func (p *StoreAgentInbox) HasPending(ctx context.Context, conversationID domain.ID, agentID string, mode domain.AgentInboxMode) (bool, error) {
	if p == nil || p.store == nil {
		return false, ErrMissingDependency
	}
	return p.store.HasAgentInboxMessages(ctx, conversationID, agentID, mode, time.Now().UTC())
}

// Claim 从持久化 inbox 领取一个逻辑队列的待处理消息。
func (p *StoreAgentInbox) Claim(ctx context.Context, conversationID domain.ID, agentID string, mode domain.AgentInboxMode) (domain.AgentInboxBatch, error) {
	if p == nil || p.store == nil {
		return domain.AgentInboxBatch{}, ErrMissingDependency
	}
	return p.store.ClaimAgentInboxMessages(ctx, conversationID, agentID, mode, time.Now().UTC())
}

func (p *StoreAgentInbox) Ack(ctx context.Context, claimID domain.ID) error {
	if p == nil || p.store == nil {
		return ErrMissingDependency
	}
	return p.store.AckAgentInboxClaim(ctx, claimID)
}

func (p *StoreAgentInbox) Release(ctx context.Context, claimID domain.ID) error {
	if p == nil || p.store == nil {
		return ErrMissingDependency
	}
	return p.store.ReleaseAgentInboxClaim(ctx, claimID)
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
