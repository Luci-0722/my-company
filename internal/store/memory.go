package store

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"nocode_go/internal/domain"
)

// MemoryStore 是用于开发和测试的内存持久化实现。
type MemoryStore struct {
	mu            sync.RWMutex
	employees     map[domain.ID]domain.Employee
	conversations map[domain.ID]domain.Conversation
	messages      map[domain.ID][]domain.Message
	agentInbox    map[domain.ID]domain.AgentInboxMessage
	reminders     map[domain.ID]domain.Reminder
	reminderTasks map[domain.ID]domain.ReminderTask
	recordings    map[domain.ID]domain.AudioRecording
	segments      map[domain.ID][]domain.AudioRecordingSegment
	runs          map[domain.ID]domain.Run
	notices       map[domain.ID]domain.MessageNotice
	chairmanTodos map[domain.ID]domain.ChairmanTodo
	events        map[domain.ID][]domain.Event
	selfReviews   map[domain.ID][]string
	embeddings    map[string]memoryEmbeddingCacheEntry
	settings      domain.Settings
}

type memoryEmbeddingCacheEntry struct {
	Dimensions int
	Vector     []float64
	UpdatedAt  time.Time
}

// NewMemoryStore 创建一个空的内存 store。
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		employees:     make(map[domain.ID]domain.Employee),
		conversations: make(map[domain.ID]domain.Conversation),
		messages:      make(map[domain.ID][]domain.Message),
		agentInbox:    make(map[domain.ID]domain.AgentInboxMessage),
		reminderTasks: make(map[domain.ID]domain.ReminderTask),
		recordings:    make(map[domain.ID]domain.AudioRecording),
		segments:      make(map[domain.ID][]domain.AudioRecordingSegment),
		runs:          make(map[domain.ID]domain.Run),
		notices:       make(map[domain.ID]domain.MessageNotice),
		chairmanTodos: make(map[domain.ID]domain.ChairmanTodo),
		events:        make(map[domain.ID][]domain.Event),
		selfReviews:   make(map[domain.ID][]string),
		embeddings:    make(map[string]memoryEmbeddingCacheEntry),
		settings:      domain.DefaultSettings(),
	}
}

// GetMemoryEmbedding 读取匹配当前内容 hash、模型和维度的记忆向量缓存。
func (s *MemoryStore) GetMemoryEmbedding(ctx context.Context, conversationID string, agentID string, sourceType string, sourceKey string, contentHash string, model string, dimensions int) ([]float64, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if dimensions > 0 {
		entry, ok := s.embeddings[memoryEmbeddingCacheKey(conversationID, agentID, sourceType, sourceKey, contentHash, model, dimensions)]
		if !ok {
			return nil, false, nil
		}
		return copyFloat64Slice(entry.Vector), true, nil
	}
	prefix := memoryEmbeddingCacheKeyPrefix(conversationID, agentID, sourceType, sourceKey, contentHash, model)
	var latest memoryEmbeddingCacheEntry
	found := false
	for key, entry := range s.embeddings {
		if !strings.HasPrefix(key, prefix) {
			continue
		}
		if !found || entry.UpdatedAt.After(latest.UpdatedAt) {
			latest = entry
			found = true
		}
	}
	if !found {
		return nil, false, nil
	}
	return copyFloat64Slice(latest.Vector), true, nil
}

// PutMemoryEmbedding 写入或更新记忆向量缓存。
func (s *MemoryStore) PutMemoryEmbedding(ctx context.Context, conversationID string, agentID string, sourceType string, sourceKey string, contentHash string, model string, dimensions int, vector []float64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if dimensions <= 0 {
		dimensions = len(vector)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.embeddings[memoryEmbeddingCacheKey(conversationID, agentID, sourceType, sourceKey, contentHash, model, dimensions)] = memoryEmbeddingCacheEntry{
		Dimensions: dimensions,
		Vector:     copyFloat64Slice(vector),
		UpdatedAt:  time.Now().UTC(),
	}
	return nil
}

// CreateEmployee 持久化一个公司员工档案。
func (s *MemoryStore) CreateEmployee(ctx context.Context, employee domain.Employee) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.employees[employee.ID]; ok {
		return ErrAlreadyExists
	}
	s.employees[employee.ID] = employee
	return nil
}

// GetEmployee 根据工号加载员工档案。
func (s *MemoryStore) GetEmployee(ctx context.Context, id domain.ID) (domain.Employee, error) {
	if err := ctx.Err(); err != nil {
		return domain.Employee{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	employee, ok := s.employees[id]
	if !ok {
		return domain.Employee{}, ErrNotFound
	}
	return employee, nil
}

// ListEmployees 返回公司员工目录。
func (s *MemoryStore) ListEmployees(ctx context.Context) ([]domain.Employee, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	employees := make([]domain.Employee, 0, len(s.employees))
	for _, employee := range s.employees {
		employees = append(employees, employee)
	}
	return employees, nil
}

// UpdateEmployee 持久化员工档案变更。
func (s *MemoryStore) UpdateEmployee(ctx context.Context, employee domain.Employee) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.employees[employee.ID]; !ok {
		return ErrNotFound
	}
	s.employees[employee.ID] = employee
	return nil
}

// CreateConversation 持久化一个新会话。
func (s *MemoryStore) CreateConversation(ctx context.Context, conversation domain.Conversation) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	conversation = normalizeConversation(conversation)
	s.conversations[conversation.ID] = conversation
	return nil
}

// GetConversation 根据 ID 加载一个会话。
func (s *MemoryStore) GetConversation(ctx context.Context, id domain.ID) (domain.Conversation, error) {
	if err := ctx.Err(); err != nil {
		return domain.Conversation{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	conversation, ok := s.conversations[id]
	if !ok {
		return domain.Conversation{}, ErrNotFound
	}
	return normalizeConversation(conversation), nil
}

// ListConversations 返回所有会话。
func (s *MemoryStore) ListConversations(ctx context.Context) ([]domain.Conversation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	conversations := make([]domain.Conversation, 0, len(s.conversations))
	for _, conversation := range s.conversations {
		conversations = append(conversations, normalizeConversation(conversation))
	}
	return conversations, nil
}

// UpdateConversation 持久化会话元数据变更。
func (s *MemoryStore) UpdateConversation(ctx context.Context, conversation domain.Conversation) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.conversations[conversation.ID]; !ok {
		return ErrNotFound
	}
	conversation = normalizeConversation(conversation)
	s.conversations[conversation.ID] = conversation
	return nil
}

// UpdateConversationParticipants 在存储锁内原子地修改会话参与者，避免并发读-改-写竞态。
func (s *MemoryStore) UpdateConversationParticipants(ctx context.Context, conversationID domain.ID, update func(domain.Conversation) (domain.Conversation, error)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	conversation, ok := s.conversations[conversationID]
	if !ok {
		return ErrNotFound
	}
	updated, err := update(conversation)
	if err != nil {
		return err
	}
	updated = normalizeConversation(updated)
	s.conversations[conversationID] = updated
	return nil
}

// DeleteConversation 删除会话及其消息。
func (s *MemoryStore) DeleteConversation(ctx context.Context, id domain.ID) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.conversations[id]; !ok {
		return ErrNotFound
	}
	delete(s.conversations, id)
	delete(s.messages, id)
	for inboxID, message := range s.agentInbox {
		if message.ConversationID == id {
			delete(s.agentInbox, inboxID)
		}
	}
	for runID, run := range s.runs {
		if run.ConversationID == id {
			delete(s.runs, runID)
			delete(s.events, runID)
		}
	}
	for noticeID, notice := range s.notices {
		if notice.ConversationID == id {
			delete(s.notices, noticeID)
		}
	}
	return nil
}

// AddMessage 向会话记录追加一条消息。
func (s *MemoryStore) AddMessage(ctx context.Context, message domain.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.conversations[message.ConversationID]; !ok {
		return ErrNotFound
	}
	s.messages[message.ConversationID] = append(s.messages[message.ConversationID], message)
	return nil
}

// ReplaceMessagesFrom 从指定消息开始删除会话消息，并插入替代消息。
func (s *MemoryStore) ReplaceMessagesFrom(ctx context.Context, conversationID domain.ID, fromMessageID domain.ID, replacement domain.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.conversations[conversationID]; !ok {
		return ErrNotFound
	}
	messages := s.messages[conversationID]
	index := -1
	for i, message := range messages {
		if message.ID == fromMessageID {
			index = i
			break
		}
	}
	if index < 0 {
		return ErrNotFound
	}
	replacement.ConversationID = conversationID
	s.messages[conversationID] = append(append([]domain.Message(nil), messages[:index]...), replacement)
	return nil
}

// ListMessages 按写入顺序返回某个会话的消息。
func (s *MemoryStore) ListMessages(ctx context.Context, conversationID domain.ID) ([]domain.Message, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	messages := append([]domain.Message(nil), s.messages[conversationID]...)
	return messages, nil
}

// ListConversationTurnPage 按完整会话轮次返回一页可重放的消息、运行和事件。
func (s *MemoryStore) ListConversationTurnPage(ctx context.Context, conversationID domain.ID, options ConversationTurnPageOptions) (ConversationTurnPage, error) {
	if err := ctx.Err(); err != nil {
		return ConversationTurnPage{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, ok := s.conversations[conversationID]; !ok {
		return ConversationTurnPage{}, ErrNotFound
	}
	messages := append([]domain.Message(nil), s.messages[conversationID]...)
	runs := make([]domain.Run, 0)
	for _, run := range s.runs {
		if run.ConversationID == conversationID {
			runs = append(runs, run)
		}
	}
	selection := selectConversationTurnPage(messages, runs, options)
	runEvents := make(map[domain.ID][]domain.Event, len(selection.runIDs))
	for _, runID := range selection.runIDs {
		runEvents[runID] = append([]domain.Event(nil), s.events[runID]...)
	}
	return ConversationTurnPage{
		Messages:  selection.messages,
		Runs:      selection.runs,
		RunEvents: runEvents,
		PageInfo:  selection.pageInfo,
	}, nil
}

// EnqueueAgentInboxMessage 写入一条等待目标员工运行时 drain 的 inbox 消息。
func (s *MemoryStore) EnqueueAgentInboxMessage(ctx context.Context, message domain.AgentInboxMessage) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	message = normalizeAgentInboxMessage(message)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.agentInbox[message.ID]; ok {
		return ErrAlreadyExists
	}
	s.agentInbox[message.ID] = message
	return nil
}

// HasAgentInboxMessages 判断目标员工当前是否有可 drain 的 inbox 消息。
func (s *MemoryStore) HasAgentInboxMessages(ctx context.Context, conversationID domain.ID, agentID string, now time.Time) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, message := range s.agentInbox {
		if message.ConversationID == conversationID && message.AgentID == agentID && !message.AvailableAt.After(now) {
			return true, nil
		}
	}
	return false, nil
}

// DrainAgentInboxMessages 取出并删除目标员工当前可用的 inbox 消息。
func (s *MemoryStore) DrainAgentInboxMessages(ctx context.Context, conversationID domain.ID, agentID string, now time.Time) ([]domain.AgentInboxMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	messages := make([]domain.AgentInboxMessage, 0)
	for id, message := range s.agentInbox {
		if message.ConversationID != conversationID || message.AgentID != agentID || message.AvailableAt.After(now) {
			continue
		}
		messages = append(messages, message)
		delete(s.agentInbox, id)
	}
	sortAgentInboxMessages(messages)
	return messages, nil
}

// ListRawMemoryMessages 在内存 store 中用消息列表模拟原始消息归档。
func (s *MemoryStore) ListRawMemoryMessages(ctx context.Context, conversationID domain.ID) ([]domain.Message, error) {
	return s.ListMessages(ctx, conversationID)
}

// ReadRawMemoryMessages 按 message id 精确读取当前员工域内的原始消息证据。
func (s *MemoryStore) ReadRawMemoryMessages(ctx context.Context, conversationID domain.ID, agentID string, messageIDs []domain.ID) ([]domain.Message, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ids := compactDomainIDs(messageIDs)
	if len(ids) == 0 {
		return nil, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	byID := make(map[domain.ID]domain.Message, len(s.messages[conversationID]))
	for _, message := range s.messages[conversationID] {
		if agentID != "" && message.AgentID != agentID {
			continue
		}
		byID[message.ID] = message
	}
	messages := make([]domain.Message, 0, len(ids))
	for _, id := range ids {
		if message, ok := byID[id]; ok {
			messages = append(messages, message)
		}
	}
	return messages, nil
}

// CreateRun 持久化一个新 run。
func (s *MemoryStore) CreateRun(ctx context.Context, run domain.Run) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runs[run.ID] = run
	return nil
}

// GetRun 根据 ID 加载一个 run。
func (s *MemoryStore) GetRun(ctx context.Context, id domain.ID) (domain.Run, error) {
	if err := ctx.Err(); err != nil {
		return domain.Run{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	run, ok := s.runs[id]
	if !ok {
		return domain.Run{}, ErrNotFound
	}
	return run, nil
}

// UpdateRun 持久化 run 状态或元数据变更。
func (s *MemoryStore) UpdateRun(ctx context.Context, run domain.Run) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.runs[run.ID]; !ok {
		return ErrNotFound
	}
	s.runs[run.ID] = run
	return nil
}

// ListRunsByConversation 返回某个会话的 run。
func (s *MemoryStore) ListRunsByConversation(ctx context.Context, conversationID domain.ID) ([]domain.Run, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	runs := make([]domain.Run, 0)
	for _, run := range s.runs {
		if run.ConversationID == conversationID {
			runs = append(runs, run)
		}
	}
	return runs, nil
}

// CreateMessageNotice 持久化一条消息提醒。
func (s *MemoryStore) CreateMessageNotice(ctx context.Context, notice domain.MessageNotice) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.notices[notice.ID]; ok {
		return ErrAlreadyExists
	}
	s.notices[notice.ID] = notice
	return nil
}

// ListMessageNotices 按过滤条件返回消息提醒。
func (s *MemoryStore) ListMessageNotices(ctx context.Context, filter domain.MessageNoticeFilter) ([]domain.MessageNotice, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	notices := make([]domain.MessageNotice, 0, len(s.notices))
	for _, notice := range s.notices {
		if messageNoticeMatches(notice, filter) {
			notices = append(notices, notice)
		}
	}
	sortMessageNotices(notices)
	return notices, nil
}

// MarkMessageNoticesRead 将匹配的提醒标记为已读。
func (s *MemoryStore) MarkMessageNoticesRead(ctx context.Context, filter domain.MessageNoticeFilter, readAt time.Time) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for id, notice := range s.notices {
		if !messageNoticeMatches(notice, filter) || notice.Status == domain.MessageNoticeStatusRead {
			continue
		}
		notice.Status = domain.MessageNoticeStatusRead
		notice.ReadAt = readAt
		s.notices[id] = notice
		count++
	}
	return count, nil
}

// CreateChairmanTodo 持久化一条董事长待办。
func (s *MemoryStore) CreateChairmanTodo(ctx context.Context, todo domain.ChairmanTodo) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.chairmanTodos[todo.ID]; ok {
		return ErrAlreadyExists
	}
	s.chairmanTodos[todo.ID] = todo
	return nil
}

// GetChairmanTodo 根据 ID 读取董事长待办。
func (s *MemoryStore) GetChairmanTodo(ctx context.Context, id domain.ID) (domain.ChairmanTodo, error) {
	if err := ctx.Err(); err != nil {
		return domain.ChairmanTodo{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	todo, ok := s.chairmanTodos[id]
	if !ok {
		return domain.ChairmanTodo{}, ErrNotFound
	}
	return todo, nil
}

// ListChairmanTodos 按过滤条件返回董事长待办。
func (s *MemoryStore) ListChairmanTodos(ctx context.Context, filter domain.ChairmanTodoFilter) ([]domain.ChairmanTodo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	todos := make([]domain.ChairmanTodo, 0, len(s.chairmanTodos))
	for _, todo := range s.chairmanTodos {
		if !chairmanTodoMatchesFilter(todo, filter) {
			continue
		}
		todos = append(todos, todo)
	}
	sort.Slice(todos, func(i, j int) bool {
		if todos[i].CreatedAt.Equal(todos[j].CreatedAt) {
			return todos[i].ID < todos[j].ID
		}
		return todos[i].CreatedAt.Before(todos[j].CreatedAt)
	})
	return todos, nil
}

// UpdateChairmanTodo 持久化董事长待办变更。
func (s *MemoryStore) UpdateChairmanTodo(ctx context.Context, todo domain.ChairmanTodo) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.chairmanTodos[todo.ID]; !ok {
		return ErrNotFound
	}
	s.chairmanTodos[todo.ID] = todo
	return nil
}

// CreateReminderTask 持久化一条提醒调度任务。
func (s *MemoryStore) CreateReminderTask(ctx context.Context, task domain.ReminderTask) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reminderTasks == nil {
		s.reminderTasks = make(map[domain.ID]domain.ReminderTask)
	}
	if _, ok := s.reminderTasks[task.ID]; ok {
		return ErrAlreadyExists
	}
	s.reminderTasks[task.ID] = task
	return nil
}

// GetReminderTask 根据 ID 读取提醒调度任务。
func (s *MemoryStore) GetReminderTask(ctx context.Context, id domain.ID) (domain.ReminderTask, error) {
	if err := ctx.Err(); err != nil {
		return domain.ReminderTask{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	task, ok := s.reminderTasks[id]
	if !ok {
		return domain.ReminderTask{}, ErrNotFound
	}
	return task, nil
}

// ListReminderTasks 按过滤条件返回提醒调度任务。
func (s *MemoryStore) ListReminderTasks(ctx context.Context, filter domain.ReminderTaskFilter) ([]domain.ReminderTask, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	tasks := make([]domain.ReminderTask, 0, len(s.reminderTasks))
	for _, task := range s.reminderTasks {
		if reminderTaskMatchesFilter(task, filter) {
			tasks = append(tasks, task)
		}
	}
	sortReminderTasks(tasks)
	return tasks, nil
}

// ListDueReminderTasks 返回已到期且仍处于 active 状态的提醒调度任务。
func (s *MemoryStore) ListDueReminderTasks(ctx context.Context, before time.Time) ([]domain.ReminderTask, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	tasks := make([]domain.ReminderTask, 0)
	for _, task := range s.reminderTasks {
		if task.Status == domain.ReminderTaskStatusActive && !task.NextRemindAt.After(before) {
			tasks = append(tasks, task)
		}
	}
	sortReminderTasks(tasks)
	return tasks, nil
}

// UpdateReminderTask 持久化提醒调度任务变更。
func (s *MemoryStore) UpdateReminderTask(ctx context.Context, task domain.ReminderTask) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.reminderTasks[task.ID]; !ok {
		return ErrNotFound
	}
	s.reminderTasks[task.ID] = task
	return nil
}

// CreateAudioRecording 持久化一条本机录音记录。
func (s *MemoryStore) CreateAudioRecording(ctx context.Context, recording domain.AudioRecording) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.recordings[recording.ID]; ok {
		return ErrAlreadyExists
	}
	s.recordings[recording.ID] = recording
	return nil
}

// GetAudioRecording 根据 ID 读取本机录音记录。
func (s *MemoryStore) GetAudioRecording(ctx context.Context, id domain.ID) (domain.AudioRecording, error) {
	if err := ctx.Err(); err != nil {
		return domain.AudioRecording{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	recording, ok := s.recordings[id]
	if !ok {
		return domain.AudioRecording{}, ErrNotFound
	}
	return recording, nil
}

// ListAudioRecordings 按过滤条件返回本机录音记录。
func (s *MemoryStore) ListAudioRecordings(ctx context.Context, filter domain.AudioRecordingFilter) ([]domain.AudioRecording, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	recordings := make([]domain.AudioRecording, 0, len(s.recordings))
	for _, recording := range s.recordings {
		if audioRecordingMatchesFilter(recording, filter) {
			recordings = append(recordings, recording)
		}
	}
	sortAudioRecordings(recordings)
	return recordings, nil
}

// UpdateAudioRecording 持久化本机录音记录变更。
func (s *MemoryStore) UpdateAudioRecording(ctx context.Context, recording domain.AudioRecording) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.recordings[recording.ID]; !ok {
		return ErrNotFound
	}
	s.recordings[recording.ID] = recording
	return nil
}

// AddAudioRecordingSegment 追加一条录音分段转写。
func (s *MemoryStore) AddAudioRecordingSegment(ctx context.Context, segment domain.AudioRecordingSegment) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.recordings[segment.RecordingID]; !ok {
		return ErrNotFound
	}
	s.segments[segment.RecordingID] = append(s.segments[segment.RecordingID], segment)
	sortAudioRecordingSegments(s.segments[segment.RecordingID])
	return nil
}

// ListAudioRecordingSegments 按分段顺序返回某条录音的转写分段。
func (s *MemoryStore) ListAudioRecordingSegments(ctx context.Context, recordingID domain.ID) ([]domain.AudioRecordingSegment, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	segments := append([]domain.AudioRecordingSegment(nil), s.segments[recordingID]...)
	sortAudioRecordingSegments(segments)
	return segments, nil
}

func chairmanTodoMatchesFilter(todo domain.ChairmanTodo, filter domain.ChairmanTodoFilter) bool {
	if !filter.IncludeArchived && todo.Status == domain.ChairmanTodoStatusArchived {
		return false
	}
	if filter.Status != "" && todo.Status != filter.Status {
		return false
	}
	if filter.Priority != "" && todo.Priority != filter.Priority {
		return false
	}
	if filter.AssigneeEmployeeID != "" && todo.AssigneeEmployeeID != filter.AssigneeEmployeeID {
		return false
	}
	return true
}

func reminderTaskMatchesFilter(task domain.ReminderTask, filter domain.ReminderTaskFilter) bool {
	if !filter.IncludeArchived && task.Status == domain.ReminderTaskStatusArchived {
		return false
	}
	if filter.Status != "" && task.Status != filter.Status {
		return false
	}
	if filter.ConversationID != "" && task.ConversationID != filter.ConversationID {
		return false
	}
	if filter.TargetAgentID != "" && task.TargetAgentID != filter.TargetAgentID {
		return false
	}
	if filter.TargetEmployeeID != "" && task.TargetEmployeeID != filter.TargetEmployeeID {
		return false
	}
	return true
}

func sortReminderTasks(tasks []domain.ReminderTask) {
	sort.Slice(tasks, func(i, j int) bool {
		if tasks[i].NextRemindAt.Equal(tasks[j].NextRemindAt) {
			return tasks[i].ID < tasks[j].ID
		}
		return tasks[i].NextRemindAt.Before(tasks[j].NextRemindAt)
	})
}

// AppendEvent 向事件日志追加一个事件。
func (s *MemoryStore) AppendEvent(ctx context.Context, event domain.Event) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events[event.RunID] = append(s.events[event.RunID], event)
	return nil
}

// ListRunEvents 按追加顺序返回某个 run 的事件。
func (s *MemoryStore) ListRunEvents(ctx context.Context, runID domain.ID) ([]domain.Event, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.Event(nil), s.events[runID]...), nil
}

// GetSettings 读取 Web 设置。
func (s *MemoryStore) GetSettings(ctx context.Context) (domain.Settings, error) {
	if err := ctx.Err(); err != nil {
		return domain.Settings{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return normalizeSettings(s.settings), nil
}

// SaveSettings 保存 Web 设置。
func (s *MemoryStore) SaveSettings(ctx context.Context, settings domain.Settings) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings = normalizeSettings(settings)
	return nil
}

// UpdateSettings 在锁内读取最新设置并写回修改后的设置，避免并发读改写互相覆盖。
func (s *MemoryStore) UpdateSettings(ctx context.Context, update func(domain.Settings) (domain.Settings, error)) (domain.Settings, error) {
	if err := ctx.Err(); err != nil {
		return domain.Settings{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := update(normalizeSettings(s.settings))
	if err != nil {
		return domain.Settings{}, err
	}
	s.settings = normalizeSettings(next)
	return s.settings, nil
}

// AppendSelfReview 在内存 store 中记录自审结果，测试环境不写文件。
func (s *MemoryStore) AppendSelfReview(ctx context.Context, conversationID domain.ID, content string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.conversations[conversationID]; !ok {
		return "", ErrNotFound
	}
	s.selfReviews[conversationID] = append(s.selfReviews[conversationID], content)
	return "", nil
}

func memoryEmbeddingCacheKey(conversationID string, agentID string, sourceType string, sourceKey string, contentHash string, model string, dimensions int) string {
	return strings.Join([]string{conversationID, agentID, sourceType, sourceKey, contentHash, model, strconv.Itoa(dimensions)}, "\x00")
}

func memoryEmbeddingCacheKeyPrefix(conversationID string, agentID string, sourceType string, sourceKey string, contentHash string, model string) string {
	return strings.Join([]string{conversationID, agentID, sourceType, sourceKey, contentHash, model, ""}, "\x00")
}

func copyFloat64Slice(values []float64) []float64 {
	if len(values) == 0 {
		return nil
	}
	out := make([]float64, len(values))
	copy(out, values)
	return out
}

func (m *MemoryStore) CreateReminder(ctx context.Context, reminder domain.Reminder) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.reminders == nil {
		m.reminders = make(map[domain.ID]domain.Reminder)
	}
	m.reminders[reminder.ID] = reminder
	return nil
}

func (m *MemoryStore) ListDueReminders(ctx context.Context, before time.Time) ([]domain.Reminder, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var result []domain.Reminder
	for _, r := range m.reminders {
		if r.Status == domain.ReminderStatusPending && !r.RemindAt.After(before) {
			result = append(result, r)
		}
	}
	return result, nil
}

func (m *MemoryStore) MarkReminderSent(ctx context.Context, id domain.ID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, ok := m.reminders[id]; ok {
		r.Status = domain.ReminderStatusSent
		m.reminders[id] = r
	}
	return nil
}
