package session

import (
	"context"
	"sync"

	"nocode_go/internal/agent"
	"nocode_go/internal/agentmanager"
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
	}
	if opts.ReasoningEffort != "" {
		_ = m.store.UpdateConversation(ctx, conversation)
	}
	messages, err := m.store.ListMessages(ctx, conversationID)
	if err != nil {
		return nil, err
	}
	if repairedMessages, repaired := agent.RepairIncompleteToolResults(conversation.ID, messages); repaired {
		messages = repairedMessages
		if replacer, ok := m.store.(messageReplacer); ok {
			if err := replacer.ReplaceMessages(ctx, conversation.ID, messages); err != nil {
				return nil, err
			}
		}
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
	requestedID := opts.AgentID
	configID := requestedID
	var participant *domain.ConversationAgent
	for index := range session.Conversation.Participants {
		if session.Conversation.Participants[index].ID == requestedID {
			participant = &session.Conversation.Participants[index]
			configID = participant.Type
			break
		}
	}
	config, err := agentmanager.New(m.store).Resolve(ctx, configID, session.Conversation.Team.DefaultAgentType)
	if err != nil {
		return nil, err
	}
	if participant != nil {
		config.ID = participant.ID
		if participant.Name != "" {
			config.Name = participant.Name
		}
		if participant.Description != "" {
			config.Description = participant.Description
		}
	}
	messages, err := m.store.ListMessages(ctx, conversationID)
	if err != nil {
		return nil, err
	}
	agentMessages := filterAgentMessages(messages, config.ID)
	runAgent, ok := session.Agents[config.ID]
	if !ok {
		runAgent = agent.New(m.runner, session.Conversation, config, agentMessages)
		session.Agents[config.ID] = runAgent
	} else {
		runAgent.Sync(session.Conversation, config, agentMessages)
	}
	return runAgent, nil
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

type messageReplacer interface {
	ReplaceMessages(ctx context.Context, conversationID domain.ID, messages []domain.Message) error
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
