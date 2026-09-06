package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/resources"

	"gopkg.in/yaml.v3"
)

const (
	conversationFile    = "conversation.json"
	employeesFile       = "employees.json"
	permissionsFile     = "permission_records.json"
	noticesFile         = "message_notices.json"
	chairmanTodosFile   = "chairman_todos.json"
	teamTasksFile       = "team_tasks.json"
	teamTaskPlansFile   = "team_task_agent_plans.json"
	reminderTasksFile   = "reminder_tasks.json"
	recordingsFile      = "audio_recordings.json"
	segmentsFile        = "audio_recording_segments.json"
	messagesFile        = "messages.json"
	turnsFile           = "turns.json"
	itemsFile           = "items.json"
	agentInboxFile      = "agent_inbox.json"
	mailboxMessagesFile = "mailbox_messages.json"
	mailboxReceiptsFile = "mailbox_receipts.json"
	runsFile            = "runs.json"
	eventsFile          = "events.json"
	compactionsFile     = "context_compactions.json"
	selfReviewFile      = "self-review.md"
)

// JSONFileStore 将配置写入 YAML，将会话状态按工作区和会话 ID 拆分保存。
type JSONFileStore struct {
	mu         sync.RWMutex
	path       string
	configPath string
	state      jsonState
	settings   domain.Settings
}

type jsonState struct {
	Employees       map[domain.ID]domain.Employee
	Permissions     map[domain.ID]domain.PermissionRecord
	MessageNotices  map[domain.ID]domain.MessageNotice
	ChairmanTodos   map[domain.ID]domain.ChairmanTodo
	TeamTasks       map[domain.ID]domain.TeamTask
	TeamTaskPlans   map[string]domain.TeamTaskAgentPlan
	ReminderTasks   map[domain.ID]domain.ReminderTask
	Recordings      map[domain.ID]domain.AudioRecording
	Segments        map[domain.ID][]domain.AudioRecordingSegment
	Conversations   map[domain.ID]domain.Conversation
	Messages        map[domain.ID][]domain.Message
	Turns           map[domain.ID]domain.ConversationTurn
	Items           map[domain.ID][]domain.ConversationItem
	NextSequence    int64
	AgentInbox      map[domain.ID]domain.AgentInboxMessage
	MailboxMessages map[domain.ID]domain.MailboxMessage
	MailboxReceipts map[string]domain.MailboxReceipt
	Runs            map[domain.ID]domain.Run
	Events          map[domain.ID][]domain.Event
	Compactions     map[string]domain.AgentContextCompaction
}

// NewJSONFileStore 创建并加载目录型 JSON store。
func NewJSONFileStore(path string) (*JSONFileStore, error) {
	return NewJSONFileStoreWithConfig(path, "")
}

// NewJSONFileStoreWithConfig 创建并加载运行状态目录和 YAML 配置文件。
func NewJSONFileStoreWithConfig(path string, configPath string) (*JSONFileStore, error) {
	store := &JSONFileStore{
		path:       path,
		configPath: configPath,
		state:      newJSONState(),
		settings:   domain.DefaultSettings(),
	}
	if err := store.load(); err != nil {
		return nil, err
	}
	return store, nil
}

// CreateEmployee 持久化一个公司员工档案。
func (s *JSONFileStore) CreateEmployee(ctx context.Context, employee domain.Employee) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Employees[employee.ID]; ok {
		return ErrAlreadyExists
	}
	s.state.Employees[employee.ID] = employee
	return s.saveEmployeesLocked()
}

// GetEmployee 根据工号加载员工档案。
func (s *JSONFileStore) GetEmployee(ctx context.Context, id domain.ID) (domain.Employee, error) {
	if err := ctx.Err(); err != nil {
		return domain.Employee{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	employee, ok := s.state.Employees[id]
	if !ok {
		return domain.Employee{}, ErrNotFound
	}
	return employee, nil
}

// ListEmployees 返回公司员工目录。
func (s *JSONFileStore) ListEmployees(ctx context.Context) ([]domain.Employee, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	employees := make([]domain.Employee, 0, len(s.state.Employees))
	for _, employee := range s.state.Employees {
		employees = append(employees, employee)
	}
	return employees, nil
}

// UpdateEmployee 持久化员工档案变更。
func (s *JSONFileStore) UpdateEmployee(ctx context.Context, employee domain.Employee) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Employees[employee.ID]; !ok {
		return ErrNotFound
	}
	s.state.Employees[employee.ID] = employee
	return s.saveEmployeesLocked()
}

// DeleteEmployee 永久删除一个公司员工档案。
func (s *JSONFileStore) DeleteEmployee(ctx context.Context, id domain.ID) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	employee, ok := s.state.Employees[id]
	if !ok {
		return ErrNotFound
	}
	delete(s.state.Employees, id)
	if err := s.saveEmployeesLocked(); err != nil {
		s.state.Employees[id] = employee
		return err
	}
	return nil
}

// CreateConversation 持久化一个新会话。
func (s *JSONFileStore) CreateConversation(ctx context.Context, conversation domain.Conversation) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	conversation = normalizeConversation(conversation)
	s.state.Conversations[conversation.ID] = conversation
	return s.saveConversationLocked(conversation.ID)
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
	return normalizeConversation(conversation), nil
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
		conversations = append(conversations, normalizeConversation(conversation))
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
	previous, ok := s.state.Conversations[conversation.ID]
	if !ok {
		return ErrNotFound
	}
	conversation = normalizeConversation(conversation)
	s.state.Conversations[conversation.ID] = conversation
	if err := s.saveConversationLocked(conversation.ID); err != nil {
		return err
	}
	if previous.WorkspacePath != conversation.WorkspacePath {
		_ = os.RemoveAll(s.conversationDir(previous))
	}
	return nil
}

// UpdateConversationParticipants 在存储锁内原子地修改会话，避免并发读-改-写竞态。
func (s *JSONFileStore) UpdateConversationParticipants(ctx context.Context, conversationID domain.ID, update func(domain.Conversation) (domain.Conversation, error)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	conversation, ok := s.state.Conversations[conversationID]
	if !ok {
		return ErrNotFound
	}
	previous := conversation
	updated, err := update(conversation)
	if err != nil {
		return err
	}
	updated = normalizeConversation(updated)
	s.state.Conversations[conversationID] = updated
	if err := s.saveConversationLocked(conversationID); err != nil {
		return err
	}
	if previous.WorkspacePath != updated.WorkspacePath {
		_ = os.RemoveAll(s.conversationDir(previous))
	}
	return nil
}

// DeleteConversation 删除会话及其消息。
func (s *JSONFileStore) DeleteConversation(ctx context.Context, id domain.ID) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	conversation, ok := s.state.Conversations[id]
	if !ok {
		return ErrNotFound
	}
	delete(s.state.Conversations, id)
	delete(s.state.Messages, id)
	for key, compaction := range s.state.Compactions {
		if compaction.ConversationID == id {
			delete(s.state.Compactions, key)
		}
	}
	for inboxID, message := range s.state.AgentInbox {
		if message.ConversationID == id {
			delete(s.state.AgentInbox, inboxID)
		}
	}
	for messageID, message := range s.state.MailboxMessages {
		if message.ConversationID == id {
			delete(s.state.MailboxMessages, messageID)
		}
	}
	for key, receipt := range s.state.MailboxReceipts {
		if receipt.ConversationID == id {
			delete(s.state.MailboxReceipts, key)
		}
	}
	for runID, run := range s.state.Runs {
		if run.ConversationID == id {
			delete(s.state.Runs, runID)
			delete(s.state.Events, runID)
		}
	}
	for turnID, turn := range s.state.Turns {
		if turn.ConversationID == id {
			delete(s.state.Turns, turnID)
		}
	}
	delete(s.state.Items, id)
	for noticeID, notice := range s.state.MessageNotices {
		if notice.ConversationID == id {
			delete(s.state.MessageNotices, noticeID)
		}
	}
	for taskID, task := range s.state.TeamTasks {
		if task.ConversationID == id {
			delete(s.state.TeamTasks, taskID)
			for key, plan := range s.state.TeamTaskPlans {
				if plan.TaskID == taskID {
					delete(s.state.TeamTaskPlans, key)
				}
			}
		}
	}
	if s.path == "" {
		return nil
	}
	if err := s.saveNoticesLocked(); err != nil {
		return err
	}
	if err := s.saveTeamTasksLocked(); err != nil {
		return err
	}
	if err := s.saveTeamTaskAgentPlansLocked(); err != nil {
		return err
	}
	return os.RemoveAll(s.conversationDir(conversation))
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
	s.appendMessageItemLocked(message)
	return s.saveConversationLocked(message.ConversationID)
}

func (s *JSONFileStore) appendMessageItemLocked(message domain.Message) {
	if message.TurnID == "" || message.ContextOnly || message.Role == domain.RoleTool {
		return
	}
	s.state.NextSequence++
	item := domain.ConversationItem{
		ID: domain.ID("item-" + string(message.ID)), Sequence: s.state.NextSequence,
		ConversationID: message.ConversationID, TurnID: message.TurnID, RunID: message.RunID,
		AgentID: message.AgentID, CreatedAt: message.CreatedAt,
	}
	if message.Notice != nil {
		item.Kind, item.Notice = domain.ConversationItemNotice, message.Notice
		copy := message
		item.Message = &copy
	} else {
		copy := message
		item.Kind, item.Message = domain.ConversationItemMessage, &copy
	}
	s.state.Items[message.ConversationID] = append(s.state.Items[message.ConversationID], item)
}

func (s *JSONFileStore) CreateConversationTurnWithMessage(ctx context.Context, turn domain.ConversationTurn, message domain.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Conversations[turn.ConversationID]; !ok {
		return ErrNotFound
	}
	if _, ok := s.state.Turns[turn.ID]; ok {
		return ErrAlreadyExists
	}
	turn.TriggerMessageID = message.ID
	message.ConversationID, message.AgentID, message.TurnID = turn.ConversationID, turn.AgentID, turn.ID
	s.state.Turns[turn.ID] = turn
	s.state.Messages[turn.ConversationID] = append(s.state.Messages[turn.ConversationID], message)
	s.appendMessageItemLocked(message)
	return s.saveConversationLocked(turn.ConversationID)
}

func (s *JSONFileStore) GetConversationTurn(ctx context.Context, id domain.ID) (domain.ConversationTurn, error) {
	if err := ctx.Err(); err != nil {
		return domain.ConversationTurn{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	turn, ok := s.state.Turns[id]
	if !ok {
		return domain.ConversationTurn{}, ErrNotFound
	}
	return turn, nil
}

func (s *JSONFileStore) UpdateConversationTurn(ctx context.Context, turn domain.ConversationTurn) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Turns[turn.ID]; !ok {
		return ErrNotFound
	}
	s.state.Turns[turn.ID] = turn
	return s.saveConversationLocked(turn.ConversationID)
}

func (s *JSONFileStore) ClaimNextConversationTurn(ctx context.Context, conversationID domain.ID, agentID string, now time.Time) (domain.ConversationTurn, bool, error) {
	if err := ctx.Err(); err != nil {
		return domain.ConversationTurn{}, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, turn := range s.state.Turns {
		if turn.ConversationID == conversationID && turn.AgentID == agentID && !isTerminalRunStatus(turn.Status) && turn.Status != domain.RunQueued {
			return domain.ConversationTurn{}, false, nil
		}
	}
	var selected domain.ConversationTurn
	for _, turn := range s.state.Turns {
		if turn.ConversationID != conversationID || turn.AgentID != agentID || turn.Status != domain.RunQueued {
			continue
		}
		if selected.ID == "" || turn.CreatedAt.Before(selected.CreatedAt) || (turn.CreatedAt.Equal(selected.CreatedAt) && turn.ID < selected.ID) {
			selected = turn
		}
	}
	if selected.ID == "" {
		return domain.ConversationTurn{}, false, nil
	}
	selected.Status, selected.StartedAt = domain.RunRunning, now
	s.state.Turns[selected.ID] = selected
	if err := s.saveConversationLocked(conversationID); err != nil {
		return domain.ConversationTurn{}, false, err
	}
	return selected, true, nil
}

// GetAgentContextCompaction 读取某个员工当前生效的上下文压缩快照。
func (s *JSONFileStore) GetAgentContextCompaction(ctx context.Context, conversationID domain.ID, agentID string) (domain.AgentContextCompaction, error) {
	if err := ctx.Err(); err != nil {
		return domain.AgentContextCompaction{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	compaction, ok := s.state.Compactions[agentContextCompactionKey(conversationID, agentID)]
	if !ok {
		return domain.AgentContextCompaction{}, ErrNotFound
	}
	return compaction, nil
}

// UpsertAgentContextCompaction 原子写入某个员工最新的上下文压缩快照。
func (s *JSONFileStore) UpsertAgentContextCompaction(ctx context.Context, compaction domain.AgentContextCompaction) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Conversations[compaction.ConversationID]; !ok {
		return ErrNotFound
	}
	s.state.Compactions[agentContextCompactionKey(compaction.ConversationID, compaction.AgentID)] = compaction
	return s.saveConversationLocked(compaction.ConversationID)
}

// RewriteCancelledTurn 原子重写一个已取消的人类会话轮次。
func (s *JSONFileStore) RewriteCancelledTurn(ctx context.Context, conversationID domain.ID, turnID domain.ID, newTurn domain.ConversationTurn, newMessage domain.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Conversations[conversationID]; !ok {
		return ErrNotFound
	}
	target, ok := s.state.Turns[turnID]
	if !ok {
		return ErrNotFound
	}
	allTurns := make([]domain.ConversationTurn, 0, len(s.state.Turns))
	for _, turn := range s.state.Turns {
		if turn.ConversationID == conversationID {
			allTurns = append(allTurns, turn)
		}
	}
	if err := validateRewriteTarget(conversationID, target, allTurns); err != nil {
		return err
	}
	agentID := target.AgentID

	// 校验旧触发消息是真实用户消息。
	var triggerFound bool
	var trigger domain.Message
	for _, message := range s.state.Messages[conversationID] {
		if message.ID == target.TriggerMessageID {
			trigger, triggerFound = message, true
			break
		}
	}
	if err := validateRewriteTriggerMessage(trigger, triggerFound); err != nil {
		return err
	}

	runIDs := make(map[domain.ID]bool)
	for runID, run := range s.state.Runs {
		if run.ConversationID == conversationID && run.TurnID == turnID {
			runIDs[runID] = true
		}
	}

	// 记录快照，save 失败时回滚，避免进程内半写状态。
	snapshot := jsonRewriteSnapshot{
		oldTurn:       target,
		messages:      append([]domain.Message(nil), s.state.Messages[conversationID]...),
		items:         append([]domain.ConversationItem(nil), s.state.Items[conversationID]...),
		nextSequence:  s.state.NextSequence,
		removedRuns:   make(map[domain.ID]domain.Run),
		removedEvents: make(map[domain.ID][]domain.Event),
		removedPerms:  make(map[domain.ID]domain.PermissionRecord),
	}
	if compaction, ok := s.state.Compactions[agentContextCompactionKey(conversationID, agentID)]; ok {
		snapshot.hadCompaction = true
		snapshot.compaction = compaction
	}

	keptMessages := make([]domain.Message, 0, len(s.state.Messages[conversationID]))
	for _, message := range s.state.Messages[conversationID] {
		if message.TurnID == turnID || runIDs[message.RunID] {
			continue
		}
		keptMessages = append(keptMessages, message)
	}
	s.state.Messages[conversationID] = keptMessages

	keptItems := make([]domain.ConversationItem, 0, len(s.state.Items[conversationID]))
	for _, item := range s.state.Items[conversationID] {
		if item.TurnID == turnID || runIDs[item.RunID] {
			continue
		}
		keptItems = append(keptItems, item)
	}
	s.state.Items[conversationID] = keptItems

	for runID := range runIDs {
		if run, ok := s.state.Runs[runID]; ok {
			snapshot.removedRuns[runID] = run
		}
		if events, ok := s.state.Events[runID]; ok {
			snapshot.removedEvents[runID] = append([]domain.Event(nil), events...)
		}
		delete(s.state.Events, runID)
		delete(s.state.Runs, runID)
	}
	permissionsChanged := false
	for id, record := range s.state.Permissions {
		if runIDs[record.Request.RunID] {
			snapshot.removedPerms[id] = record
			delete(s.state.Permissions, id)
			permissionsChanged = true
		}
	}

	delete(s.state.Compactions, agentContextCompactionKey(conversationID, agentID))
	delete(s.state.Turns, turnID)

	newTurn.ConversationID = conversationID
	newTurn.AgentID = agentID
	newTurn.TriggerMessageID = newMessage.ID
	newMessage.ConversationID = conversationID
	newMessage.AgentID = agentID
	newMessage.TurnID = newTurn.ID
	s.state.Turns[newTurn.ID] = newTurn
	s.state.Messages[conversationID] = append(s.state.Messages[conversationID], newMessage)
	s.appendMessageItemLocked(newMessage)

	if err := s.saveConversationLocked(conversationID); err != nil {
		s.restoreJSONRewrite(conversationID, agentID, newTurn.ID, snapshot)
		return err
	}
	if permissionsChanged {
		if err := s.savePermissionRecordsLocked(); err != nil {
			s.restoreJSONRewrite(conversationID, agentID, newTurn.ID, snapshot)
			return err
		}
	}
	return nil
}

// jsonRewriteSnapshot 保存 RewriteCancelledTurn 修改前的受影响状态，供失败回滚。
type jsonRewriteSnapshot struct {
	oldTurn       domain.ConversationTurn
	messages      []domain.Message
	items         []domain.ConversationItem
	nextSequence  int64
	removedRuns   map[domain.ID]domain.Run
	removedEvents map[domain.ID][]domain.Event
	removedPerms  map[domain.ID]domain.PermissionRecord
	hadCompaction bool
	compaction    domain.AgentContextCompaction
}

func (s *JSONFileStore) restoreJSONRewrite(conversationID domain.ID, agentID string, newTurnID domain.ID, snapshot jsonRewriteSnapshot) {
	delete(s.state.Turns, newTurnID)
	s.state.Turns[snapshot.oldTurn.ID] = snapshot.oldTurn
	s.state.Messages[conversationID] = append([]domain.Message(nil), snapshot.messages...)
	s.state.Items[conversationID] = append([]domain.ConversationItem(nil), snapshot.items...)
	s.state.NextSequence = snapshot.nextSequence
	for runID, run := range snapshot.removedRuns {
		s.state.Runs[runID] = run
	}
	for runID, events := range snapshot.removedEvents {
		s.state.Events[runID] = events
	}
	for id, record := range snapshot.removedPerms {
		s.state.Permissions[id] = record
	}
	key := agentContextCompactionKey(conversationID, agentID)
	if snapshot.hadCompaction {
		s.state.Compactions[key] = snapshot.compaction
	} else {
		delete(s.state.Compactions, key)
	}
}

// ReplaceAgentMessagesFrom 从指定消息开始删除该员工的后续消息，并插入替代消息。
func (s *JSONFileStore) ReplaceAgentMessagesFrom(ctx context.Context, conversationID domain.ID, agentID string, fromMessageID domain.ID, replacement domain.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Conversations[conversationID]; !ok {
		return ErrNotFound
	}
	messages := s.state.Messages[conversationID]
	index := -1
	for i, message := range messages {
		if message.ID == fromMessageID && message.AgentID == agentID {
			index = i
			break
		}
	}
	if index < 0 {
		return ErrNotFound
	}
	replacement.ConversationID = conversationID
	replacement.AgentID = agentID
	kept := make([]domain.Message, 0, len(messages))
	for messageIndex, message := range messages {
		if message.AgentID == agentID && messageIndex >= index {
			continue
		}
		kept = append(kept, message)
	}
	s.state.Messages[conversationID] = append(kept, replacement)
	return s.saveConversationLocked(conversationID)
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

// ListAgentMessages 按写入顺序返回某个会话中指定员工的消息。
func (s *JSONFileStore) ListAgentMessages(ctx context.Context, conversationID domain.ID, agentID string) ([]domain.Message, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	messages := s.state.Messages[conversationID]
	result := make([]domain.Message, 0, len(messages))
	for _, message := range messages {
		if message.AgentID == agentID {
			result = append(result, message)
		}
	}
	return result, nil
}

// ListConversationTurnPage 按完整会话轮次返回一页可重放的消息、运行和事件。
func (s *JSONFileStore) ListConversationTurnPage(ctx context.Context, conversationID domain.ID, options ConversationTurnPageOptions) (ConversationTurnPage, error) {
	if err := ctx.Err(); err != nil {
		return ConversationTurnPage{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, ok := s.state.Conversations[conversationID]; !ok {
		return ConversationTurnPage{}, ErrNotFound
	}
	turns := make([]domain.ConversationTurn, 0)
	for _, turn := range s.state.Turns {
		if turn.ConversationID == conversationID {
			turns = append(turns, turn)
		}
	}
	runs := make([]domain.Run, 0)
	for _, run := range s.state.Runs {
		if run.ConversationID == conversationID {
			runs = append(runs, run)
		}
	}
	selection := selectConversationTurnPage(turns, options)
	return ConversationTurnPage{
		Turns:    buildConversationTurnSnapshots(selection, runs, append([]domain.ConversationItem(nil), s.state.Items[conversationID]...)),
		PageInfo: selection.pageInfo, EventCursor: s.state.NextSequence,
	}, nil
}

// EnqueueAgentInboxMessage 写入一条等待目标员工运行时 drain 的 inbox 消息。
func (s *JSONFileStore) EnqueueAgentInboxMessage(ctx context.Context, message domain.AgentInboxMessage) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	message = normalizeAgentInboxMessage(message)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Conversations[message.ConversationID]; !ok {
		return ErrNotFound
	}
	if _, ok := s.state.AgentInbox[message.ID]; ok {
		return ErrAlreadyExists
	}
	s.state.AgentInbox[message.ID] = message
	return s.saveConversationLocked(message.ConversationID)
}

// HasAgentInboxMessages 判断指定逻辑队列是否存在可领取消息。
func (s *JSONFileStore) HasAgentInboxMessages(ctx context.Context, conversationID domain.ID, agentID string, mode domain.AgentInboxMode, now time.Time) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Conversations[conversationID]; !ok {
		return false, ErrNotFound
	}
	for id, message := range s.state.AgentInbox {
		message = recoverStaleAgentInboxClaim(message, now)
		s.state.AgentInbox[id] = message
		if message.ClaimID == "" && message.ConversationID == conversationID && message.AgentID == agentID && message.Mode == mode && !message.AvailableAt.After(now) {
			return true, nil
		}
	}
	return false, nil
}

// ClaimAgentInboxMessages 领取指定逻辑队列的全部可用消息。
func (s *JSONFileStore) ClaimAgentInboxMessages(ctx context.Context, conversationID domain.ID, agentID string, mode domain.AgentInboxMode, now time.Time) (domain.AgentInboxBatch, error) {
	if err := ctx.Err(); err != nil {
		return domain.AgentInboxBatch{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Conversations[conversationID]; !ok {
		return domain.AgentInboxBatch{}, ErrNotFound
	}
	claimID := domain.NewID("inbox-claim")
	messages := make([]domain.AgentInboxMessage, 0)
	for id, message := range s.state.AgentInbox {
		message = recoverStaleAgentInboxClaim(message, now)
		if message.ClaimID != "" || message.ConversationID != conversationID || message.AgentID != agentID || message.Mode != mode || message.AvailableAt.After(now) {
			s.state.AgentInbox[id] = message
			continue
		}
		message.ClaimID, message.ClaimedAt = claimID, now
		messages = append(messages, message)
		s.state.AgentInbox[id] = message
	}
	if len(messages) == 0 {
		return domain.AgentInboxBatch{Mode: mode}, nil
	}
	sortAgentInboxMessages(messages)
	return domain.AgentInboxBatch{ClaimID: claimID, Mode: mode, Entries: messages}, s.saveConversationLocked(conversationID)
}

func (s *JSONFileStore) AckAgentInboxClaim(ctx context.Context, claimID domain.ID) error {
	return s.updateAgentInboxClaim(ctx, claimID, true)
}

func (s *JSONFileStore) ReleaseAgentInboxClaim(ctx context.Context, claimID domain.ID) error {
	return s.updateAgentInboxClaim(ctx, claimID, false)
}

func (s *JSONFileStore) updateAgentInboxClaim(ctx context.Context, claimID domain.ID, remove bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	conversations := make(map[domain.ID]struct{})
	for id, message := range s.state.AgentInbox {
		if message.ClaimID != claimID {
			continue
		}
		conversations[message.ConversationID] = struct{}{}
		if remove {
			delete(s.state.AgentInbox, id)
		} else {
			message.ClaimID = ""
			message.ClaimedAt = time.Time{}
			s.state.AgentInbox[id] = message
		}
	}
	for conversationID := range conversations {
		if err := s.saveConversationLocked(conversationID); err != nil {
			return err
		}
	}
	return nil
}

// CreateRun 持久化一个新 run。
func (s *JSONFileStore) CreateRun(ctx context.Context, run domain.Run) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Conversations[run.ConversationID]; !ok {
		return ErrNotFound
	}
	s.state.Runs[run.ID] = run
	return s.saveConversationLocked(run.ConversationID)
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
	if _, ok := s.state.Conversations[run.ConversationID]; !ok {
		return ErrNotFound
	}
	s.state.Runs[run.ID] = run
	return s.saveConversationLocked(run.ConversationID)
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

// ListActiveRuns 返回公司内尚未进入终态的全部 run。
func (s *JSONFileStore) ListActiveRuns(ctx context.Context) ([]domain.Run, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	runs := make([]domain.Run, 0)
	for _, run := range s.state.Runs {
		if !isTerminalRunStatus(run.Status) {
			runs = append(runs, run)
		}
	}
	return runs, nil
}

// CreatePermissionRecord 持久化一条待审批权限申请。
func (s *JSONFileStore) CreatePermissionRecord(ctx context.Context, record domain.PermissionRecord) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id := record.Request.ID
	if _, ok := s.state.Permissions[id]; ok {
		return ErrAlreadyExists
	}
	s.state.Permissions[id] = record
	return s.savePermissionRecordsLocked()
}

// GetPermissionRecord 根据申请 ID 读取权限记录。
func (s *JSONFileStore) GetPermissionRecord(ctx context.Context, id domain.ID) (domain.PermissionRecord, error) {
	if err := ctx.Err(); err != nil {
		return domain.PermissionRecord{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	record, ok := s.state.Permissions[id]
	if !ok {
		return domain.PermissionRecord{}, ErrNotFound
	}
	return record, nil
}

// ListPermissionRecords 按审批中心分组返回权限记录。
func (s *JSONFileStore) ListPermissionRecords(ctx context.Context, state domain.PermissionRecordState) ([]domain.PermissionRecord, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	records := make([]domain.PermissionRecord, 0, len(s.state.Permissions))
	for _, record := range s.state.Permissions {
		if permissionRecordMatchesState(record, state) {
			records = append(records, record)
		}
	}
	sortPermissionRecords(records, state)
	return records, nil
}

// UpdatePermissionRecord 持久化权限申请的最终状态。
func (s *JSONFileStore) UpdatePermissionRecord(ctx context.Context, record domain.PermissionRecord) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id := record.Request.ID
	if _, ok := s.state.Permissions[id]; !ok {
		return ErrNotFound
	}
	s.state.Permissions[id] = record
	return s.savePermissionRecordsLocked()
}

// CreateMessageNotice 持久化一条消息提醒。
func (s *JSONFileStore) CreateMessageNotice(ctx context.Context, notice domain.MessageNotice) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.MessageNotices[notice.ID]; ok {
		return ErrAlreadyExists
	}
	s.state.MessageNotices[notice.ID] = notice
	return s.saveNoticesLocked()
}

// ListMessageNotices 按过滤条件返回消息提醒。
func (s *JSONFileStore) ListMessageNotices(ctx context.Context, filter domain.MessageNoticeFilter) ([]domain.MessageNotice, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	notices := make([]domain.MessageNotice, 0, len(s.state.MessageNotices))
	for _, notice := range s.state.MessageNotices {
		if messageNoticeMatches(notice, filter) {
			notices = append(notices, notice)
		}
	}
	sortMessageNotices(notices)
	return notices, nil
}

// MarkMessageNoticesRead 将匹配的提醒标记为已读。
func (s *JSONFileStore) MarkMessageNoticesRead(ctx context.Context, filter domain.MessageNoticeFilter, readAt time.Time) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for id, notice := range s.state.MessageNotices {
		if !messageNoticeMatches(notice, filter) || notice.Status == domain.MessageNoticeStatusRead {
			continue
		}
		notice.Status = domain.MessageNoticeStatusRead
		notice.ReadAt = readAt
		s.state.MessageNotices[id] = notice
		count++
	}
	if count == 0 {
		return 0, nil
	}
	return count, s.saveNoticesLocked()
}

// CreateChairmanTodo 持久化一条董事长待办。
func (s *JSONFileStore) CreateChairmanTodo(ctx context.Context, todo domain.ChairmanTodo) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.ChairmanTodos[todo.ID]; ok {
		return ErrAlreadyExists
	}
	s.state.ChairmanTodos[todo.ID] = todo
	return s.saveChairmanTodosLocked()
}

// GetChairmanTodo 根据 ID 读取董事长待办。
func (s *JSONFileStore) GetChairmanTodo(ctx context.Context, id domain.ID) (domain.ChairmanTodo, error) {
	if err := ctx.Err(); err != nil {
		return domain.ChairmanTodo{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	todo, ok := s.state.ChairmanTodos[id]
	if !ok {
		return domain.ChairmanTodo{}, ErrNotFound
	}
	return todo, nil
}

// ListChairmanTodos 按过滤条件返回董事长待办。
func (s *JSONFileStore) ListChairmanTodos(ctx context.Context, filter domain.ChairmanTodoFilter) ([]domain.ChairmanTodo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	todos := make([]domain.ChairmanTodo, 0, len(s.state.ChairmanTodos))
	for _, todo := range s.state.ChairmanTodos {
		if chairmanTodoMatchesFilter(todo, filter) {
			todos = append(todos, todo)
		}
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
func (s *JSONFileStore) UpdateChairmanTodo(ctx context.Context, todo domain.ChairmanTodo) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.ChairmanTodos[todo.ID]; !ok {
		return ErrNotFound
	}
	s.state.ChairmanTodos[todo.ID] = todo
	return s.saveChairmanTodosLocked()
}

// CreateReminderTask 持久化一条提醒调度任务。
func (s *JSONFileStore) CreateReminderTask(ctx context.Context, task domain.ReminderTask) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.ReminderTasks[task.ID]; ok {
		return ErrAlreadyExists
	}
	s.state.ReminderTasks[task.ID] = task
	return s.saveReminderTasksLocked()
}

// GetReminderTask 根据 ID 读取提醒调度任务。
func (s *JSONFileStore) GetReminderTask(ctx context.Context, id domain.ID) (domain.ReminderTask, error) {
	if err := ctx.Err(); err != nil {
		return domain.ReminderTask{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	task, ok := s.state.ReminderTasks[id]
	if !ok {
		return domain.ReminderTask{}, ErrNotFound
	}
	return task, nil
}

// ListReminderTasks 按过滤条件返回提醒调度任务。
func (s *JSONFileStore) ListReminderTasks(ctx context.Context, filter domain.ReminderTaskFilter) ([]domain.ReminderTask, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	tasks := make([]domain.ReminderTask, 0, len(s.state.ReminderTasks))
	for _, task := range s.state.ReminderTasks {
		if reminderTaskMatchesFilter(task, filter) {
			tasks = append(tasks, task)
		}
	}
	sortReminderTasks(tasks)
	return tasks, nil
}

// ListDueReminderTasks 返回已到期且仍处于 active 状态的提醒调度任务。
func (s *JSONFileStore) ListDueReminderTasks(ctx context.Context, before time.Time) ([]domain.ReminderTask, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	tasks := make([]domain.ReminderTask, 0)
	for _, task := range s.state.ReminderTasks {
		if task.Status == domain.ReminderTaskStatusActive && !task.NextRemindAt.After(before) {
			tasks = append(tasks, task)
		}
	}
	sortReminderTasks(tasks)
	return tasks, nil
}

// UpdateReminderTask 持久化提醒调度任务变更。
func (s *JSONFileStore) UpdateReminderTask(ctx context.Context, task domain.ReminderTask) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.ReminderTasks[task.ID]; !ok {
		return ErrNotFound
	}
	s.state.ReminderTasks[task.ID] = task
	return s.saveReminderTasksLocked()
}

// CreateAudioRecording 持久化一条本机录音记录。
func (s *JSONFileStore) CreateAudioRecording(ctx context.Context, recording domain.AudioRecording) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Recordings[recording.ID]; ok {
		return ErrAlreadyExists
	}
	s.state.Recordings[recording.ID] = recording
	return s.saveAudioRecordingsLocked()
}

// GetAudioRecording 根据 ID 读取本机录音记录。
func (s *JSONFileStore) GetAudioRecording(ctx context.Context, id domain.ID) (domain.AudioRecording, error) {
	if err := ctx.Err(); err != nil {
		return domain.AudioRecording{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	recording, ok := s.state.Recordings[id]
	if !ok {
		return domain.AudioRecording{}, ErrNotFound
	}
	return recording, nil
}

// ListAudioRecordings 按过滤条件返回本机录音记录。
func (s *JSONFileStore) ListAudioRecordings(ctx context.Context, filter domain.AudioRecordingFilter) ([]domain.AudioRecording, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	recordings := make([]domain.AudioRecording, 0, len(s.state.Recordings))
	for _, recording := range s.state.Recordings {
		if audioRecordingMatchesFilter(recording, filter) {
			recordings = append(recordings, recording)
		}
	}
	sortAudioRecordings(recordings)
	return recordings, nil
}

// UpdateAudioRecording 持久化本机录音记录变更。
func (s *JSONFileStore) UpdateAudioRecording(ctx context.Context, recording domain.AudioRecording) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Recordings[recording.ID]; !ok {
		return ErrNotFound
	}
	s.state.Recordings[recording.ID] = recording
	return s.saveAudioRecordingsLocked()
}

// AddAudioRecordingSegment 追加一条录音分段转写。
func (s *JSONFileStore) AddAudioRecordingSegment(ctx context.Context, segment domain.AudioRecordingSegment) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Recordings[segment.RecordingID]; !ok {
		return ErrNotFound
	}
	s.state.Segments[segment.RecordingID] = append(s.state.Segments[segment.RecordingID], segment)
	sortAudioRecordingSegments(s.state.Segments[segment.RecordingID])
	return s.saveAudioRecordingSegmentsLocked()
}

// ListAudioRecordingSegments 按分段顺序返回某条录音的转写分段。
func (s *JSONFileStore) ListAudioRecordingSegments(ctx context.Context, recordingID domain.ID) ([]domain.AudioRecordingSegment, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	segments := append([]domain.AudioRecordingSegment(nil), s.state.Segments[recordingID]...)
	sortAudioRecordingSegments(segments)
	return segments, nil
}

// AppendEvent 向事件日志追加一个事件。
func (s *JSONFileStore) AppendEvent(ctx context.Context, event domain.Event) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	conversationID := event.ConversationID
	if conversationID == "" {
		run, ok := s.state.Runs[event.RunID]
		if !ok {
			return ErrNotFound
		}
		conversationID = run.ConversationID
		event.ConversationID = conversationID
	}
	s.state.Events[event.RunID] = append(s.state.Events[event.RunID], event)
	if run, ok := s.state.Runs[event.RunID]; ok && run.TurnID != "" {
		s.state.NextSequence++
		copy := event
		s.state.Items[conversationID] = append(s.state.Items[conversationID], domain.ConversationItem{
			ID: domain.ID("item-" + string(event.ID)), Sequence: s.state.NextSequence,
			ConversationID: conversationID, TurnID: run.TurnID, RunID: run.ID, AgentID: run.AgentID,
			Kind: domain.ConversationItemEvent, Event: &copy, CreatedAt: event.CreatedAt,
		})
	}
	return s.saveConversationLocked(conversationID)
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

func (s *JSONFileStore) ListConversationEventsAfter(ctx context.Context, conversationID domain.ID, sequence int64) ([]domain.Event, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return conversationEventsAfter(s.state.Items[conversationID], sequence), nil
}

// GetSettings 读取 Web 设置。
func (s *JSONFileStore) GetSettings(ctx context.Context) (domain.Settings, error) {
	if err := ctx.Err(); err != nil {
		return domain.Settings{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return normalizeSettings(s.settings), nil
}

// SaveSettings 保存 Web 设置。
func (s *JSONFileStore) SaveSettings(ctx context.Context, settings domain.Settings) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings = normalizeSettings(settings)
	return s.saveSettingsLocked()
}

// UpdateSettings 在锁内读取最新设置并写回修改后的设置，避免并发读改写互相覆盖。
func (s *JSONFileStore) UpdateSettings(ctx context.Context, update func(domain.Settings) (domain.Settings, error)) (domain.Settings, error) {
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
	if err := s.saveSettingsLocked(); err != nil {
		return domain.Settings{}, err
	}
	return s.settings, nil
}

// AppendSelfReview 将自审结果追加到会话目录中的 self-review.md。
func (s *JSONFileStore) AppendSelfReview(ctx context.Context, conversationID domain.ID, content string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	conversation, ok := s.state.Conversations[conversationID]
	if !ok {
		return "", ErrNotFound
	}
	if s.path == "" {
		return "", nil
	}
	dir := s.conversationDir(conversation)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, selfReviewFile)
	trimmed := strings.TrimSpace(content)
	entry := fmt.Sprintf("## Self Review %s\n\n%s\n\n", time.Now().Format(time.RFC3339), trimmed)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return path, os.WriteFile(path, []byte("# Self Review\n\n"+entry), 0644)
	} else if err != nil {
		return "", err
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return "", err
	}
	defer file.Close()
	_, err = file.WriteString(entry)
	return path, err
}

func (s *JSONFileStore) load() error {
	if err := s.loadSettings(); err != nil {
		return err
	}
	if err := s.loadEmployees(); err != nil {
		return err
	}
	if err := s.loadPermissionRecords(); err != nil {
		return err
	}
	if err := s.migrateLoadedEmployeeRuntimeConfigs(); err != nil {
		return err
	}
	if err := s.loadNotices(); err != nil {
		return err
	}
	if err := s.loadChairmanTodos(); err != nil {
		return err
	}
	if err := s.loadTeamTasks(); err != nil {
		return err
	}
	if err := s.loadTeamTaskAgentPlans(); err != nil {
		return err
	}
	if err := s.loadReminderTasks(); err != nil {
		return err
	}
	if err := s.loadAudioRecordings(); err != nil {
		return err
	}
	if err := s.loadAudioRecordingSegments(); err != nil {
		return err
	}
	return s.loadConversations()
}

func (s *JSONFileStore) migrateLoadedEmployeeRuntimeConfigs() error {
	changed := false
	assistantPersonalityStored := false
	legacyAssistantPersonality := domain.AssistantPersonalityDescription(s.settings.Company.Assistant.Personality)
	for id, employee := range s.state.Employees {
		migrated := employee
		if employee.RuntimeConfig == nil {
			var err error
			migrated, err = migrateEmployeeRuntimeConfig(employee, s.settings)
			if err != nil {
				return err
			}
		}
		migrated = migrateEmployeePersonality(migrated, s.settings)
		if migrated.Role == domain.EmployeeRoleExecutiveAssistant && strings.TrimSpace(migrated.Personality) != "" {
			assistantPersonalityStored = true
		}
		if reflect.DeepEqual(employee, migrated) {
			continue
		}
		s.state.Employees[id] = migrated
		changed = true
	}
	if changed {
		if err := s.saveEmployeesLocked(); err != nil {
			return err
		}
	}
	if assistantPersonalityStored && legacyAssistantPersonality != "" {
		s.settings.Company.Assistant.Personality = domain.AssistantPersonality{}
		return s.saveSettingsLocked()
	}
	return nil
}

func (s *JSONFileStore) loadSettings() error {
	if s.configPath == "" {
		return nil
	}
	data, err := os.ReadFile(s.configPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	settings := domain.DefaultSettings()
	if err := yaml.Unmarshal(data, &settings); err != nil {
		return err
	}
	normalized := normalizeSettings(settings)
	s.settings = normalized
	if !reflect.DeepEqual(settings, normalized) {
		return s.saveSettingsLocked()
	}
	return nil
}

func (s *JSONFileStore) loadEmployees() error {
	if s.path == "" {
		return nil
	}
	var employees []domain.Employee
	if err := readOptionalJSON(filepath.Join(s.path, employeesFile), &employees); err != nil {
		return err
	}
	for _, employee := range employees {
		if employee.ID != "" {
			s.state.Employees[employee.ID] = employee
		}
	}
	return nil
}

func (s *JSONFileStore) loadNotices() error {
	if s.path == "" {
		return nil
	}
	var notices []domain.MessageNotice
	if err := readOptionalJSON(filepath.Join(s.path, noticesFile), &notices); err != nil {
		return err
	}
	for _, notice := range notices {
		if notice.ID != "" {
			s.state.MessageNotices[notice.ID] = notice
		}
	}
	return nil
}

func (s *JSONFileStore) loadPermissionRecords() error {
	if s.path == "" {
		return nil
	}
	var records []domain.PermissionRecord
	if err := readOptionalJSON(filepath.Join(s.path, permissionsFile), &records); err != nil {
		return err
	}
	for _, record := range records {
		if record.Request.ID != "" {
			s.state.Permissions[record.Request.ID] = record
		}
	}
	return nil
}

func (s *JSONFileStore) loadChairmanTodos() error {
	if s.path == "" {
		return nil
	}
	var todos []domain.ChairmanTodo
	if err := readOptionalJSON(filepath.Join(s.path, chairmanTodosFile), &todos); err != nil {
		return err
	}
	for _, todo := range todos {
		if todo.ID != "" {
			s.state.ChairmanTodos[todo.ID] = todo
		}
	}
	return nil
}

func (s *JSONFileStore) loadReminderTasks() error {
	if s.path == "" {
		return nil
	}
	var tasks []domain.ReminderTask
	if err := readOptionalJSON(filepath.Join(s.path, reminderTasksFile), &tasks); err != nil {
		return err
	}
	for _, task := range tasks {
		if task.ID != "" {
			s.state.ReminderTasks[task.ID] = task
		}
	}
	return nil
}

func (s *JSONFileStore) loadAudioRecordings() error {
	if s.path == "" {
		return nil
	}
	var recordings []domain.AudioRecording
	if err := readOptionalJSON(filepath.Join(s.path, recordingsFile), &recordings); err != nil {
		return err
	}
	for _, recording := range recordings {
		if recording.ID != "" {
			s.state.Recordings[recording.ID] = recording
		}
	}
	return nil
}

func (s *JSONFileStore) loadAudioRecordingSegments() error {
	if s.path == "" {
		return nil
	}
	var segments []domain.AudioRecordingSegment
	if err := readOptionalJSON(filepath.Join(s.path, segmentsFile), &segments); err != nil {
		return err
	}
	for _, segment := range segments {
		if segment.ID != "" && segment.RecordingID != "" {
			s.state.Segments[segment.RecordingID] = append(s.state.Segments[segment.RecordingID], segment)
		}
	}
	for recordingID := range s.state.Segments {
		sortAudioRecordingSegments(s.state.Segments[recordingID])
	}
	return nil
}

func (s *JSONFileStore) loadConversations() error {
	if s.path == "" {
		return nil
	}
	if _, err := os.Stat(s.path); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	return filepath.WalkDir(s.path, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || entry.Name() != conversationFile {
			return nil
		}
		return s.loadConversationDir(filepath.Dir(path))
	})
}

func (s *JSONFileStore) loadConversationDir(dir string) error {
	var conversation domain.Conversation
	if err := readJSON(filepath.Join(dir, conversationFile), &conversation); err != nil {
		return err
	}
	if conversation.ID == "" {
		return nil
	}
	normalized := normalizeConversation(conversation)
	s.state.Conversations[conversation.ID] = normalized
	if !reflect.DeepEqual(conversation, normalized) {
		if err := writeJSON(filepath.Join(dir, conversationFile), normalized); err != nil {
			return err
		}
	}

	var messages []domain.Message
	if err := readOptionalJSON(filepath.Join(dir, messagesFile), &messages); err != nil {
		return err
	}
	s.state.Messages[conversation.ID] = messages

	var turns []domain.ConversationTurn
	if err := readOptionalJSON(filepath.Join(dir, turnsFile), &turns); err != nil {
		return err
	}
	for _, turn := range turns {
		s.state.Turns[turn.ID] = turn
	}

	var items []domain.ConversationItem
	if err := readOptionalJSON(filepath.Join(dir, itemsFile), &items); err != nil {
		return err
	}
	for _, item := range items {
		if item.Sequence > s.state.NextSequence {
			s.state.NextSequence = item.Sequence
		}
	}
	s.state.Items[conversation.ID] = items

	var inboxMessages []domain.AgentInboxMessage
	if err := readOptionalJSON(filepath.Join(dir, agentInboxFile), &inboxMessages); err != nil {
		return err
	}
	for _, message := range inboxMessages {
		if message.ID != "" {
			s.state.AgentInbox[message.ID] = message
		}
	}

	var mailboxMessages []domain.MailboxMessage
	if err := readOptionalJSON(filepath.Join(dir, mailboxMessagesFile), &mailboxMessages); err != nil {
		return err
	}
	for _, message := range mailboxMessages {
		if message.ID != "" {
			s.state.MailboxMessages[message.ID] = message
		}
	}
	var mailboxReceipts []domain.MailboxReceipt
	if err := readOptionalJSON(filepath.Join(dir, mailboxReceiptsFile), &mailboxReceipts); err != nil {
		return err
	}
	for _, receipt := range mailboxReceipts {
		if receipt.MessageID != "" && receipt.AgentID != "" {
			s.state.MailboxReceipts[mailboxReceiptKey(receipt.MessageID, receipt.AgentID)] = receipt
		}
	}

	var runs []domain.Run
	if err := readOptionalJSON(filepath.Join(dir, runsFile), &runs); err != nil {
		return err
	}
	for _, run := range runs {
		s.state.Runs[run.ID] = run
	}

	var compactions []domain.AgentContextCompaction
	if err := readOptionalJSON(filepath.Join(dir, compactionsFile), &compactions); err != nil {
		return err
	}
	for _, compaction := range compactions {
		if compaction.ConversationID != "" && compaction.AgentID != "" {
			s.state.Compactions[agentContextCompactionKey(compaction.ConversationID, compaction.AgentID)] = compaction
		}
	}

	events := make(map[domain.ID][]domain.Event)
	if err := readOptionalJSON(filepath.Join(dir, eventsFile), &events); err != nil {
		return err
	}
	for runID, runEvents := range events {
		s.state.Events[runID] = runEvents
	}
	return nil
}

func (s *JSONFileStore) saveEmployeesLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(s.path, 0755); err != nil {
		return err
	}
	employees := make([]domain.Employee, 0, len(s.state.Employees))
	for _, employee := range s.state.Employees {
		employees = append(employees, employee)
	}
	return writeJSON(filepath.Join(s.path, employeesFile), employees)
}

func (s *JSONFileStore) saveNoticesLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(s.path, 0755); err != nil {
		return err
	}
	notices := make([]domain.MessageNotice, 0, len(s.state.MessageNotices))
	for _, notice := range s.state.MessageNotices {
		notices = append(notices, notice)
	}
	sortMessageNotices(notices)
	return writeJSON(filepath.Join(s.path, noticesFile), notices)
}

func (s *JSONFileStore) savePermissionRecordsLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(s.path, 0755); err != nil {
		return err
	}
	records := make([]domain.PermissionRecord, 0, len(s.state.Permissions))
	for _, record := range s.state.Permissions {
		records = append(records, record)
	}
	sortPermissionRecords(records, "")
	return writeJSON(filepath.Join(s.path, permissionsFile), records)
}

func (s *JSONFileStore) saveChairmanTodosLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(s.path, 0755); err != nil {
		return err
	}
	todos := make([]domain.ChairmanTodo, 0, len(s.state.ChairmanTodos))
	for _, todo := range s.state.ChairmanTodos {
		todos = append(todos, todo)
	}
	sort.Slice(todos, func(i, j int) bool {
		if todos[i].CreatedAt.Equal(todos[j].CreatedAt) {
			return todos[i].ID < todos[j].ID
		}
		return todos[i].CreatedAt.Before(todos[j].CreatedAt)
	})
	return writeJSON(filepath.Join(s.path, chairmanTodosFile), todos)
}

func (s *JSONFileStore) saveReminderTasksLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(s.path, 0755); err != nil {
		return err
	}
	tasks := make([]domain.ReminderTask, 0, len(s.state.ReminderTasks))
	for _, task := range s.state.ReminderTasks {
		tasks = append(tasks, task)
	}
	sortReminderTasks(tasks)
	return writeJSON(filepath.Join(s.path, reminderTasksFile), tasks)
}

func (s *JSONFileStore) saveAudioRecordingsLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(s.path, 0755); err != nil {
		return err
	}
	recordings := make([]domain.AudioRecording, 0, len(s.state.Recordings))
	for _, recording := range s.state.Recordings {
		recordings = append(recordings, recording)
	}
	sortAudioRecordings(recordings)
	return writeJSON(filepath.Join(s.path, recordingsFile), recordings)
}

func (s *JSONFileStore) saveAudioRecordingSegmentsLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(s.path, 0755); err != nil {
		return err
	}
	var segments []domain.AudioRecordingSegment
	for _, items := range s.state.Segments {
		segments = append(segments, items...)
	}
	sortAudioRecordingSegments(segments)
	return writeJSON(filepath.Join(s.path, segmentsFile), segments)
}

func (s *JSONFileStore) saveConversationLocked(conversationID domain.ID) error {
	if s.path == "" {
		return nil
	}
	conversation, ok := s.state.Conversations[conversationID]
	if !ok {
		return ErrNotFound
	}
	dir := s.conversationDir(conversation)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, conversationFile), conversation); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, messagesFile), s.state.Messages[conversationID]); err != nil {
		return err
	}
	turns := make([]domain.ConversationTurn, 0)
	for _, turn := range s.state.Turns {
		if turn.ConversationID == conversationID {
			turns = append(turns, turn)
		}
	}
	if err := writeJSON(filepath.Join(dir, turnsFile), turns); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, itemsFile), s.state.Items[conversationID]); err != nil {
		return err
	}
	inboxMessages := make([]domain.AgentInboxMessage, 0)
	for _, message := range s.state.AgentInbox {
		if message.ConversationID == conversationID {
			inboxMessages = append(inboxMessages, message)
		}
	}
	sortAgentInboxMessages(inboxMessages)
	if err := writeJSON(filepath.Join(dir, agentInboxFile), inboxMessages); err != nil {
		return err
	}
	mailboxMessages := make([]domain.MailboxMessage, 0)
	for _, message := range s.state.MailboxMessages {
		if message.ConversationID == conversationID {
			mailboxMessages = append(mailboxMessages, message)
		}
	}
	sortMailboxMessages(mailboxMessages)
	if err := writeJSON(filepath.Join(dir, mailboxMessagesFile), mailboxMessages); err != nil {
		return err
	}
	mailboxReceipts := make([]domain.MailboxReceipt, 0)
	for _, receipt := range s.state.MailboxReceipts {
		if receipt.ConversationID == conversationID {
			mailboxReceipts = append(mailboxReceipts, receipt)
		}
	}
	if err := writeJSON(filepath.Join(dir, mailboxReceiptsFile), mailboxReceipts); err != nil {
		return err
	}
	runs := make([]domain.Run, 0)
	events := make(map[domain.ID][]domain.Event)
	for runID, run := range s.state.Runs {
		if run.ConversationID != conversationID {
			continue
		}
		runs = append(runs, run)
		if runEvents := s.state.Events[runID]; len(runEvents) > 0 {
			events[runID] = runEvents
		}
	}
	if err := writeJSON(filepath.Join(dir, runsFile), runs); err != nil {
		return err
	}
	compactions := make([]domain.AgentContextCompaction, 0)
	for _, compaction := range s.state.Compactions {
		if compaction.ConversationID == conversationID {
			compactions = append(compactions, compaction)
		}
	}
	if err := writeJSON(filepath.Join(dir, compactionsFile), compactions); err != nil {
		return err
	}
	return writeJSON(filepath.Join(dir, eventsFile), events)
}

func (s *JSONFileStore) saveSettingsLocked() error {
	if s.configPath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.configPath), 0755); err != nil {
		return err
	}
	data, err := yaml.Marshal(s.settings)
	if err != nil {
		return err
	}
	// Windows: 确保文件可写，避免因只读属性导致写入失败
	if _, err := os.Stat(s.configPath); err == nil {
		os.Chmod(s.configPath, 0600)
	}
	return os.WriteFile(s.configPath, data, 0600)
}

func (s *JSONFileStore) conversationDir(conversation domain.Conversation) string {
	return filepath.Join(s.path, workspaceKey(conversation.WorkspacePath), string(conversation.ID))
}

func workspaceKey(workspacePath string) string {
	cleaned := filepath.Clean(strings.TrimSpace(workspacePath))
	if cleaned == "." {
		cleaned = "default"
	}
	base := sanitizePathPart(filepath.Base(cleaned))
	sum := sha256.Sum256([]byte(cleaned))
	return base + "-" + hex.EncodeToString(sum[:8])
}

func sanitizePathPart(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || value == "." || value == string(filepath.Separator) {
		return "workspace"
	}
	var builder strings.Builder
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			builder.WriteRune(r)
			continue
		}
		builder.WriteByte('_')
	}
	if builder.Len() == 0 {
		return "workspace"
	}
	return builder.String()
}

func readJSON(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}

func readOptionalJSON(path string, target any) error {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	return readJSON(path, target)
}

func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

func newJSONState() jsonState {
	return jsonState{
		Employees:       make(map[domain.ID]domain.Employee),
		Permissions:     make(map[domain.ID]domain.PermissionRecord),
		MessageNotices:  make(map[domain.ID]domain.MessageNotice),
		ChairmanTodos:   make(map[domain.ID]domain.ChairmanTodo),
		TeamTasks:       make(map[domain.ID]domain.TeamTask),
		TeamTaskPlans:   make(map[string]domain.TeamTaskAgentPlan),
		ReminderTasks:   make(map[domain.ID]domain.ReminderTask),
		Recordings:      make(map[domain.ID]domain.AudioRecording),
		Segments:        make(map[domain.ID][]domain.AudioRecordingSegment),
		Conversations:   make(map[domain.ID]domain.Conversation),
		Messages:        make(map[domain.ID][]domain.Message),
		Turns:           make(map[domain.ID]domain.ConversationTurn),
		Items:           make(map[domain.ID][]domain.ConversationItem),
		AgentInbox:      make(map[domain.ID]domain.AgentInboxMessage),
		MailboxMessages: make(map[domain.ID]domain.MailboxMessage),
		MailboxReceipts: make(map[string]domain.MailboxReceipt),
		Runs:            make(map[domain.ID]domain.Run),
		Events:          make(map[domain.ID][]domain.Event),
		Compactions:     make(map[string]domain.AgentContextCompaction),
	}
}

func normalizeAgentInboxMessage(message domain.AgentInboxMessage) domain.AgentInboxMessage {
	if message.ID == "" {
		message.ID = domain.NewID("inbox")
	}
	if message.CreatedAt.IsZero() {
		message.CreatedAt = time.Now().UTC()
	}
	if message.AvailableAt.IsZero() {
		message.AvailableAt = message.CreatedAt
	}
	return message
}

const agentInboxClaimTimeout = 5 * time.Minute

func recoverStaleAgentInboxClaim(message domain.AgentInboxMessage, now time.Time) domain.AgentInboxMessage {
	if message.ClaimID == "" || message.ClaimedAt.IsZero() || message.ClaimedAt.Add(agentInboxClaimTimeout).After(now) {
		return message
	}
	message.ClaimID = ""
	message.ClaimedAt = time.Time{}
	return message
}

func sortAgentInboxMessages(messages []domain.AgentInboxMessage) {
	sort.SliceStable(messages, func(i, j int) bool {
		if messages[i].CreatedAt.Equal(messages[j].CreatedAt) {
			return messages[i].ID < messages[j].ID
		}
		return messages[i].CreatedAt.Before(messages[j].CreatedAt)
	})
}

func normalizeSettings(settings domain.Settings) domain.Settings {
	settings.Observability = domain.NormalizeObservabilitySettings(settings.Observability)
	defaults := domain.DefaultSettings()
	if settings.Model.Temperature == 0 {
		settings.Model.Temperature = defaults.Model.Temperature
	}
	if settings.Model.MaxOutputTokens == 0 || settings.Model.MaxOutputTokens == 4096 {
		settings.Model.MaxOutputTokens = defaults.Model.MaxOutputTokens
	}
	if settings.Model.Providers == nil {
		settings.Model.Providers = []domain.ProviderSettings{}
	}
	if strings.TrimSpace(settings.Transcription.Model) == "" {
		settings.Transcription.Model = defaults.Transcription.Model
	}
	settings.Transcription.APIKeyConfigured = strings.TrimSpace(settings.Transcription.APIKey) != ""
	if strings.TrimSpace(settings.TextToSpeech.Model) == "" {
		settings.TextToSpeech.Model = defaults.TextToSpeech.Model
	}
	if strings.TrimSpace(settings.TextToSpeech.Voice) == "" {
		settings.TextToSpeech.Voice = defaults.TextToSpeech.Voice
	}
	if strings.TrimSpace(settings.TextToSpeech.Language) == "" {
		settings.TextToSpeech.Language = defaults.TextToSpeech.Language
	}
	if strings.TrimSpace(settings.TextToSpeech.Instructions) == "" {
		settings.TextToSpeech.Instructions = defaults.TextToSpeech.Instructions
	}
	settings.TextToSpeech.PlaybackMode = domain.NormalizeTextToSpeechPlaybackMode(settings.TextToSpeech.PlaybackMode)
	settings.TextToSpeech.VoiceSendMode = domain.NormalizeTextToSpeechVoiceSendMode(settings.TextToSpeech.VoiceSendMode)
	settings.TextToSpeech.APIKeyConfigured = strings.TrimSpace(settings.TextToSpeech.APIKey) != ""
	settings.WebSearch.Provider = strings.ToLower(strings.TrimSpace(settings.WebSearch.Provider))
	if settings.WebSearch.Provider != "tavily" && settings.WebSearch.Provider != "brave" {
		settings.WebSearch.Provider = defaults.WebSearch.Provider
	}
	if settings.WebSearch.MaxResults <= 0 || settings.WebSearch.MaxResults > 10 {
		settings.WebSearch.MaxResults = defaults.WebSearch.MaxResults
	}
	providerSettings := make(map[string]domain.WebSearchProviderSettings, 2)
	for _, providerID := range []string{"tavily", "brave"} {
		config := settings.WebSearch.Providers[providerID]
		config.APIKey = strings.TrimSpace(config.APIKey)
		config.APIKeyConfigured = config.APIKey != ""
		if providerID == "tavily" {
			config.SearchDepth = strings.ToLower(strings.TrimSpace(config.SearchDepth))
			if config.SearchDepth != "advanced" {
				config.SearchDepth = "basic"
			}
		} else {
			config.SearchDepth = ""
		}
		providerSettings[providerID] = config
	}
	settings.WebSearch.Providers = providerSettings
	if strings.TrimSpace(settings.Company.Owner.Title) == "" {
		settings.Company.Owner.Title = defaults.Company.Owner.Title
	}
	if strings.TrimSpace(settings.Company.Owner.Appearance) == "" {
		settings.Company.Owner.Appearance = defaults.Company.Owner.Appearance
	}
	settings.Company.Owner.Appearance = domain.NormalizeChairmanAppearance(settings.Company.Owner.Appearance)
	if strings.TrimSpace(settings.Company.Assistant.AgentID) == "" {
		settings.Company.Assistant.AgentID = defaults.Company.Assistant.AgentID
	}
	if strings.TrimSpace(settings.Company.Assistant.Title) == "" {
		settings.Company.Assistant.Title = defaults.Company.Assistant.Title
	}
	settings.Company.Assistant.Appearance = domain.NormalizeExecutiveAssistantAppearance(settings.Company.Assistant.Appearance)
	if settings.Proxy.NoProxy == nil {
		settings.Proxy.NoProxy = []string{}
	}
	if settings.MCP.Servers == nil {
		settings.MCP.Servers = []domain.McpServerSettings{}
	}
	if settings.Plugins.Installations == nil {
		settings.Plugins.Installations = []domain.PluginInstallation{}
	}
	if settings.Channels.Connections == nil {
		settings.Channels.Connections = []domain.ChannelConnection{}
	}
	if settings.Channels.Bindings == nil {
		settings.Channels.Bindings = []domain.ChannelBinding{}
	}
	if settings.Channels.SeenMessages == nil {
		settings.Channels.SeenMessages = []domain.ChannelSeenMessage{}
	}
	if strings.TrimSpace(settings.Channels.DefaultWorkspacePath) == "" {
		settings.Channels.DefaultWorkspacePath = defaults.Channels.DefaultWorkspacePath
	}
	settings.Agents.Items = mergeBuiltInAgents(settings.Agents.Items)
	settings.Teams.Items = mergeBuiltInTeams(settings.Teams.Items)
	if settings.Teams.DefaultTeamTemplateID == "" || !visibleEnabledTeamExists(settings.Teams.Items, settings.Teams.DefaultTeamTemplateID) {
		settings.Teams.DefaultTeamTemplateID = firstVisibleEnabledTeamID(settings.Teams.Items)
	}
	return settings
}

func normalizeConversation(conversation domain.Conversation) domain.Conversation {
	for index, participant := range conversation.Participants {
		if participant.Role == domain.EmployeeRoleExecutiveAssistant ||
			participant.Type == "executive_assistant" ||
			participant.Title == "董事长助理" {
			conversation.Participants[index].Appearance = domain.NormalizeExecutiveAssistantAppearance(participant.Appearance)
		}
	}
	return conversation
}

func mergeBuiltInAgents(items []domain.AgentConfig) []domain.AgentConfig {
	defaults := resources.BuiltInAgentConfigs()
	if len(items) == 0 {
		return defaults
	}
	out := make([]domain.AgentConfig, 0, len(items)+len(defaults))
	seen := map[string]bool{}
	for _, item := range items {
		out = append(out, item)
		seen[item.ID] = true
	}
	for _, item := range defaults {
		if seen[item.ID] {
			continue
		}
		out = append(out, item)
	}
	return out
}

func mergeBuiltInTeams(items []domain.TeamConfig) []domain.TeamConfig {
	defaults := resources.BuiltInTeamConfigs()
	if len(items) == 0 {
		return defaults
	}
	defaultsByID := map[string]domain.TeamConfig{}
	for _, item := range defaults {
		defaultsByID[item.ID] = item
	}
	out := make([]domain.TeamConfig, 0, len(items)+len(defaults))
	seen := map[string]bool{}
	for _, item := range items {
		if fallback, ok := defaultsByID[item.ID]; ok && item.UserVisible == nil {
			item.UserVisible = fallback.UserVisible
		}
		out = append(out, item)
		seen[item.ID] = true
	}
	for _, item := range defaults {
		if seen[item.ID] {
			continue
		}
		out = append(out, item)
	}
	return out
}

func visibleEnabledTeamExists(items []domain.TeamConfig, id string) bool {
	for _, item := range items {
		if item.ID == id && item.Enabled && domain.TeamUserVisible(item) {
			return true
		}
	}
	return false
}

func firstVisibleEnabledTeamID(items []domain.TeamConfig) string {
	for _, item := range items {
		if item.Enabled && domain.TeamUserVisible(item) {
			return item.ID
		}
	}
	return ""
}
