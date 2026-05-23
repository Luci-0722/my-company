package runtime

import (
	"sync"

	"nocode_go/internal/domain"
)

// AgentInbox 暂存投递给运行中 Agent 的消息，runtime 会在安全点消费。
type AgentInbox interface {
	Add(message domain.Message)
	Drain(conversationID domain.ID, agentID string) []domain.Message
}

// MemoryAgentInbox 按会话和 Agent 保存运行中的追加消息。
type MemoryAgentInbox struct {
	mu       sync.Mutex
	messages map[domain.ID][]domain.Message
}

// NewMemoryAgentInbox 创建运行中消息缓冲区。
func NewMemoryAgentInbox() *MemoryAgentInbox {
	return &MemoryAgentInbox{
		messages: make(map[domain.ID][]domain.Message),
	}
}

// Add 把一条消息追加到对应 Agent 的缓冲区。
func (p *MemoryAgentInbox) Add(message domain.Message) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.messages[p.key(message.ConversationID, message.AgentID)] = append(p.messages[p.key(message.ConversationID, message.AgentID)], message)
}

// Drain 取出并清空某个 Agent 的全部待处理消息。
func (p *MemoryAgentInbox) Drain(conversationID domain.ID, agentID string) []domain.Message {
	p.mu.Lock()
	defer p.mu.Unlock()
	key := p.key(conversationID, agentID)
	messages := append([]domain.Message(nil), p.messages[key]...)
	delete(p.messages, key)
	return messages
}

func (p *MemoryAgentInbox) key(conversationID domain.ID, agentID string) domain.ID {
	return domain.ID(string(conversationID) + ":" + agentID)
}
