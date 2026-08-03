package session

import (
	"context"
	"errors"
	"sync"

	"nocode_go/internal/agent"
	"nocode_go/internal/agentbuilder"
	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

// Session 是会话级运行对象，持有会话配置和该会话内的平级 Agent。
type Session struct {
	ID            domain.ID
	Conversation  domain.Conversation
	WorkspacePath string
	Agents        map[string]*agent.Agent
}

// SessionManager 管理 conversation 到 session/agent 的映射。
type SessionManager struct {
	mu       sync.Mutex
	store    store.Store
	runner   agent.Runner
	sessions map[domain.ID]*Session
}

// NewSessionManager 创建会话管理器。
func NewSessionManager(store store.Store, runner agent.Runner) *SessionManager {
	return &SessionManager{
		store:    store,
		runner:   runner,
		sessions: make(map[domain.ID]*Session),
	}
}

// GetSession 返回会话对象；如内存中不存在，会从 store 加载并创建默认 Agent。
func (m *SessionManager) GetSession(ctx context.Context, conversationID domain.ID, opts agent.Options) (*Session, error) {
	if m == nil || m.store == nil || m.runner == nil {
		return nil, agent.ErrMissingRunner
	}
	conversation, err := m.store.GetConversation(ctx, conversationID)
	if err != nil {
		return nil, err
	}
	if opts.ReasoningEffort != "" {
		conversation.ReasoningEffort = opts.ReasoningEffort
		_ = m.store.UpdateConversation(ctx, conversation)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	session, ok := m.sessions[conversationID]
	if !ok {
		session = &Session{ID: conversationID, Agents: map[string]*agent.Agent{}}
		m.sessions[conversationID] = session
	}
	session.Conversation = conversation
	session.WorkspacePath = conversation.WorkspacePath
	return session, nil
}

// GetAgent 返回会话里的指定平级 Agent。
func (m *SessionManager) GetAgent(ctx context.Context, conversationID domain.ID, opts agent.Options) (*agent.Agent, error) {
	session, err := m.GetSession(ctx, conversationID, opts)
	if err != nil {
		return nil, err
	}
	config, err := agentbuilder.New(m.store).Resolve(ctx, session.Conversation, opts.AgentID)
	if err != nil {
		return nil, err
	}
	messages, err := m.store.ListMessages(ctx, conversationID)
	if err != nil {
		return nil, err
	}
	agentMessages := filterAgentMessages(messages, config.ID)
	compaction, err := m.store.GetAgentContextCompaction(ctx, conversationID, config.ID)
	if err == nil {
		agentMessages = applyAgentContextCompaction(agentMessages, compaction)
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	agentMessages, err = m.repairAgentMessages(ctx, conversationID, agentMessages)
	if err != nil {
		return nil, err
	}
	runAgent, ok := session.Agents[config.ID]
	if !ok {
		runAgent = agent.New(m.runner, session.Conversation, config, agentMessages)
		session.Agents[config.ID] = runAgent
	} else {
		runAgent.Sync(session.Conversation, config, agentMessages)
	}
	return runAgent, nil
}

// repairAgentMessages 在最终模型消息视图中补齐并归位工具结果。
// 已有原始消息不改写；仅在结果确实缺失时追加一条取消结果。
func (m *SessionManager) repairAgentMessages(ctx context.Context, conversationID domain.ID, messages []domain.Message) ([]domain.Message, error) {
	repairedMessages, repairs, repaired := agent.RepairIncompleteToolResults(conversationID, messages)
	if !repaired {
		return agent.NormalizeToolMessageSequence(messages), nil
	}
	for _, repair := range repairs {
		if err := m.store.AddMessage(ctx, repair); err != nil {
			return nil, err
		}
	}
	return agent.NormalizeToolMessageSequence(repairedMessages), nil
}

func applyAgentContextCompaction(messages []domain.Message, compaction domain.AgentContextCompaction) []domain.Message {
	throughIndex := -1
	for index, message := range messages {
		if message.ID == compaction.ThroughMessageID {
			throughIndex = index
			break
		}
	}
	if throughIndex < 0 || compaction.SummaryMessage.ID == "" {
		return messages
	}
	out := make([]domain.Message, 0, len(messages)-throughIndex)
	out = append(out, compaction.SummaryMessage)
	out = append(out, messages[throughIndex+1:]...)
	return out
}

func filterAgentMessages(messages []domain.Message, agentID string) []domain.Message {
	out := make([]domain.Message, 0, len(messages))
	for _, message := range messages {
		if message.AgentID == agentID {
			out = append(out, message)
		}
	}
	return out
}

// DeleteSession 删除内存中的会话对象。
func (m *SessionManager) DeleteSession(conversationID domain.ID) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, conversationID)
}
