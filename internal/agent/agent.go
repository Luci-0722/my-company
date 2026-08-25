package agent

import (
	"context"
	"sync"
	"time"

	"nocode_go/internal/domain"
)

// Options 是会话级 agent 配置覆盖项。
type Options struct {
	AgentID         string
	ReasoningEffort string
}

// RunInput 标识一次 agent run 的运行参数。
type RunInput struct {
	RunID              domain.ID
	TurnID             domain.ID
	TriggerMessageID   domain.ID
	ToolPermissionMode string
}

// Runner 是执行 agent loop 的运行时能力。
type Runner interface {
	RunAgent(ctx context.Context, agent *Agent, input RunInput) (domain.Run, error)
}

// Agent 是某个会话里的可执行 agent。
// 会话级配置保存在 Conversation 中，消息列表是 agent 的当前记忆。
type Agent struct {
	mu                       sync.Mutex
	runner                   Runner
	conversation             domain.Conversation
	config                   domain.AgentConfig
	messages                 []domain.Message
	threadContext            []domain.Message
	threadContextInitialized bool
}

// New 创建一个 agent。
func New(runner Runner, conversation domain.Conversation, config domain.AgentConfig, messages []domain.Message) *Agent {
	return &Agent{
		runner:       runner,
		conversation: conversation,
		config:       config,
		messages:     append([]domain.Message(nil), messages...),
	}
}

// Fork 复制当前 agent 的会话配置和消息记忆，派生出一个不会写回主 agent 记忆的分支。
func (a *Agent) Fork() *Agent {
	a.mu.Lock()
	defer a.mu.Unlock()
	fork := New(a.runner, a.conversation, a.config, a.messages)
	fork.threadContext = append([]domain.Message(nil), a.threadContext...)
	fork.threadContextInitialized = a.threadContextInitialized
	return fork
}

// WithRunner 替换 fork agent 的运行器，供业务层适配执行行为。
func (a *Agent) WithRunner(runner Runner) *Agent {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.runner = runner
	return a
}

// AppendUserText 向 agent 追加一条临时用户消息。
func (a *Agent) AppendUserText(id domain.ID, text string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.messages = append(a.messages, domain.Message{
		ID:             id,
		ConversationID: a.conversation.ID,
		AgentID:        a.config.ID,
		Role:           domain.RoleUser,
		Content:        textBlocks(text),
		CreatedAt:      time.Now().UTC(),
	})
}

// Sync 用最新会话状态刷新 agent。
func (a *Agent) Sync(conversation domain.Conversation, config domain.AgentConfig, messages []domain.Message) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.conversation = conversation
	a.config = config
	a.messages = append([]domain.Message(nil), messages...)
}

// Snapshot 返回当前员工的只读运行快照，不占用后续运行锁。
func (a *Agent) Snapshot() (domain.Conversation, domain.AgentConfig, []domain.Message) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.conversation, a.config, append([]domain.Message(nil), a.messages...)
}

// Run 是业务层调用入口，实际 loop 由 runtime 执行。
func (a *Agent) Run(ctx context.Context, input RunInput) (domain.Run, error) {
	if a.runner == nil {
		return domain.Run{}, ErrMissingRunner
	}
	return a.runner.RunAgent(ctx, a, input)
}

// BeginRun 锁定 agent 并返回当前快照，调用方必须调用返回的 done。
func (a *Agent) BeginRun() (domain.Conversation, domain.AgentConfig, []domain.Message, []domain.Message, bool, func([]domain.Message, []domain.Message, bool)) {
	a.mu.Lock()
	conversation := a.conversation
	config := a.config
	messages := append([]domain.Message(nil), a.messages...)
	threadContext := append([]domain.Message(nil), a.threadContext...)
	threadContextInitialized := a.threadContextInitialized
	return conversation, config, messages, threadContext, threadContextInitialized, func(next, nextThreadContext []domain.Message, nextThreadContextInitialized bool) {
		a.messages = append([]domain.Message(nil), next...)
		a.threadContext = append([]domain.Message(nil), nextThreadContext...)
		a.threadContextInitialized = nextThreadContextInitialized
		a.mu.Unlock()
	}
}

func textBlocks(text string) []domain.ContentBlock {
	return []domain.ContentBlock{{Type: domain.ContentText, Text: text}}
}
