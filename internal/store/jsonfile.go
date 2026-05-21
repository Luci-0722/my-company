package store

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"nocode_go/internal/domain"
)

// JSONFileStore 使用单个 JSON 文件持久化会话、消息和 run。
type JSONFileStore struct {
	mu    sync.RWMutex
	path  string
	state jsonState
}

type jsonState struct {
	Conversations map[domain.ID]domain.Conversation `json:"conversations"`
	Messages      map[domain.ID][]domain.Message    `json:"messages"`
	Runs          map[domain.ID]domain.Run          `json:"runs"`
	Events        map[domain.ID][]domain.Event      `json:"events"`
	Settings      domain.Settings                   `json:"settings"`
}

// NewJSONFileStore 创建并加载 JSON 文件 store。
func NewJSONFileStore(path string) (*JSONFileStore, error) {
	store := &JSONFileStore{
		path:  path,
		state: newJSONState(),
	}
	if err := store.load(); err != nil {
		return nil, err
	}
	return store, nil
}

// CreateConversation 持久化一个新会话。
func (s *JSONFileStore) CreateConversation(ctx context.Context, conversation domain.Conversation) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Conversations[conversation.ID] = conversation
	return s.saveLocked()
}

// GetConversation 根据 ID 加载一个会话。
func (s *JSONFileStore) GetConversation(ctx context.Context, id domain.ID) (domain.Conversation, error) {
	if err := ctx.Err(); err != nil {
		return domain.Conversation{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	conversation, ok := s.state.Conversations[id]
	if !ok {
		return domain.Conversation{}, ErrNotFound
	}
	return conversation, nil
}

// ListConversations 返回所有会话。
func (s *JSONFileStore) ListConversations(ctx context.Context) ([]domain.Conversation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	conversations := make([]domain.Conversation, 0, len(s.state.Conversations))
	for _, conversation := range s.state.Conversations {
		conversations = append(conversations, conversation)
	}
	return conversations, nil
}

// UpdateConversation 持久化会话元数据变更。
func (s *JSONFileStore) UpdateConversation(ctx context.Context, conversation domain.Conversation) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Conversations[conversation.ID]; !ok {
		return ErrNotFound
	}
	s.state.Conversations[conversation.ID] = conversation
	return s.saveLocked()
}

// DeleteConversation 删除会话及其消息。
func (s *JSONFileStore) DeleteConversation(ctx context.Context, id domain.ID) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Conversations[id]; !ok {
		return ErrNotFound
	}
	delete(s.state.Conversations, id)
	delete(s.state.Messages, id)
	for runID, run := range s.state.Runs {
		if run.ConversationID == id {
			delete(s.state.Runs, runID)
			delete(s.state.Events, runID)
		}
	}
	return s.saveLocked()
}

// AddMessage 向会话记录追加一条消息。
func (s *JSONFileStore) AddMessage(ctx context.Context, message domain.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Conversations[message.ConversationID]; !ok {
		return ErrNotFound
	}
	s.state.Messages[message.ConversationID] = append(s.state.Messages[message.ConversationID], message)
	return s.saveLocked()
}

// ReplaceMessages 用修复后的完整消息列表覆盖会话记录。
func (s *JSONFileStore) ReplaceMessages(ctx context.Context, conversationID domain.ID, messages []domain.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Conversations[conversationID]; !ok {
		return ErrNotFound
	}
	s.state.Messages[conversationID] = append([]domain.Message(nil), messages...)
	return s.saveLocked()
}

// ListMessages 按写入顺序返回某个会话的消息。
func (s *JSONFileStore) ListMessages(ctx context.Context, conversationID domain.ID) ([]domain.Message, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.Message(nil), s.state.Messages[conversationID]...), nil
}

// CreateRun 持久化一个新 run。
func (s *JSONFileStore) CreateRun(ctx context.Context, run domain.Run) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Runs[run.ID] = run
	return s.saveLocked()
}

// GetRun 根据 ID 加载一个 run。
func (s *JSONFileStore) GetRun(ctx context.Context, id domain.ID) (domain.Run, error) {
	if err := ctx.Err(); err != nil {
		return domain.Run{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	run, ok := s.state.Runs[id]
	if !ok {
		return domain.Run{}, ErrNotFound
	}
	return run, nil
}

// UpdateRun 持久化 run 状态或元数据变更。
func (s *JSONFileStore) UpdateRun(ctx context.Context, run domain.Run) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Runs[run.ID]; !ok {
		return ErrNotFound
	}
	s.state.Runs[run.ID] = run
	return s.saveLocked()
}

// ListRunsByConversation 返回某个会话的 run。
func (s *JSONFileStore) ListRunsByConversation(ctx context.Context, conversationID domain.ID) ([]domain.Run, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	runs := make([]domain.Run, 0)
	for _, run := range s.state.Runs {
		if run.ConversationID == conversationID {
			runs = append(runs, run)
		}
	}
	return runs, nil
}

// AppendEvent 向事件日志追加一个事件。
func (s *JSONFileStore) AppendEvent(ctx context.Context, event domain.Event) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Events[event.RunID] = append(s.state.Events[event.RunID], event)
	return s.saveLocked()
}

// ListRunEvents 按追加顺序返回某个 run 的事件。
func (s *JSONFileStore) ListRunEvents(ctx context.Context, runID domain.ID) ([]domain.Event, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.Event(nil), s.state.Events[runID]...), nil
}

// GetSettings 读取 Web 设置。
func (s *JSONFileStore) GetSettings(ctx context.Context) (domain.Settings, error) {
	if err := ctx.Err(); err != nil {
		return domain.Settings{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.Settings, nil
}

// SaveSettings 保存 Web 设置。
func (s *JSONFileStore) SaveSettings(ctx context.Context, settings domain.Settings) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Settings = settings
	return s.saveLocked()
}

func (s *JSONFileStore) load() error {
	if s.path == "" {
		return nil
	}
	data, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	state := newJSONState()
	if err := json.Unmarshal(data, &state); err != nil {
		return err
	}
	if state.Conversations == nil {
		state.Conversations = make(map[domain.ID]domain.Conversation)
	}
	if state.Messages == nil {
		state.Messages = make(map[domain.ID][]domain.Message)
	}
	if state.Runs == nil {
		state.Runs = make(map[domain.ID]domain.Run)
	}
	if state.Events == nil {
		state.Events = make(map[domain.ID][]domain.Event)
	}
	if state.Settings.Model.ProviderName == "" {
		state.Settings = domain.DefaultSettings()
	}
	s.state = state
	return nil
}

func (s *JSONFileStore) saveLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, data, 0644)
}

func newJSONState() jsonState {
	return jsonState{
		Conversations: make(map[domain.ID]domain.Conversation),
		Messages:      make(map[domain.ID][]domain.Message),
		Runs:          make(map[domain.ID]domain.Run),
		Events:        make(map[domain.ID][]domain.Event),
		Settings:      domain.DefaultSettings(),
	}
}
