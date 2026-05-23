package runtime

import (
	"sync"

	"nocode_go/internal/domain"
)

// UserInputBuffer 暂存运行中追加的用户输入，runtime 会在安全点消费。
type UserInputBuffer interface {
	Drain(conversationID domain.ID, agentID string) []domain.Message
}

// PendingUserInputs 按会话保存运行中的追加用户输入。
type PendingUserInputs struct {
	mu       sync.Mutex
	messages map[domain.ID][]domain.Message
}

// NewPendingUserInputs 创建运行中输入缓冲区。
func NewPendingUserInputs() *PendingUserInputs {
	return &PendingUserInputs{
		messages: make(map[domain.ID][]domain.Message),
	}
}

// Add 把一条用户输入追加到对应会话的缓冲区。
func (p *PendingUserInputs) Add(message domain.Message) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.messages[p.key(message.ConversationID, message.AgentID)] = append(p.messages[p.key(message.ConversationID, message.AgentID)], message)
}

// Drain 取出并清空某个会话的全部待处理用户输入。
func (p *PendingUserInputs) Drain(conversationID domain.ID, agentID string) []domain.Message {
	p.mu.Lock()
	defer p.mu.Unlock()
	key := p.key(conversationID, agentID)
	messages := append([]domain.Message(nil), p.messages[key]...)
	delete(p.messages, key)
	return messages
}

func (p *PendingUserInputs) key(conversationID domain.ID, agentID string) domain.ID {
	return domain.ID(string(conversationID) + ":" + agentID)
}
