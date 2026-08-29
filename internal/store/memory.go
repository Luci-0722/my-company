package store

import (
	"context"
	"sort"
	"sync"
	"time"

	"nocode_go/internal/domain"
)

// MemoryStore 是用于开发和测试的内存持久化实现。
type MemoryStore struct {
	mu              sync.RWMutex
	employees       map[domain.ID]domain.Employee
	conversations   map[domain.ID]domain.Conversation
	messages        map[domain.ID][]domain.Message
	turns           map[domain.ID]domain.ConversationTurn
	items           map[domain.ID][]domain.ConversationItem
	nextSequence    int64
	compactions     map[string]domain.AgentContextCompaction
	agentInbox      map[domain.ID]domain.AgentInboxMessage
	mailboxMessages map[domain.ID]domain.MailboxMessage
	mailboxReceipts map[string]domain.MailboxReceipt
	reminderTasks   map[domain.ID]domain.ReminderTask
	recordings      map[domain.ID]domain.AudioRecording
	segments        map[domain.ID][]domain.AudioRecordingSegment
	runs            map[domain.ID]domain.Run
	permissions     map[domain.ID]domain.PermissionRecord
	notices         map[domain.ID]domain.MessageNotice
	chairmanTodos   map[domain.ID]domain.ChairmanTodo
	teamTasks       map[domain.ID]domain.TeamTask
	teamTaskPlans   map[string]domain.TeamTaskAgentPlan
	events          map[domain.ID][]domain.Event
	selfReviews     map[domain.ID][]string
	settings        domain.Settings
}

// NewMemoryStore 创建一个空的内存 store。
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		employees:       make(map[domain.ID]domain.Employee),
		conversations:   make(map[domain.ID]domain.Conversation),
		messages:        make(map[domain.ID][]domain.Message),
		turns:           make(map[domain.ID]domain.ConversationTurn),
		items:           make(map[domain.ID][]domain.ConversationItem),
		compactions:     make(map[string]domain.AgentContextCompaction),
		agentInbox:      make(map[domain.ID]domain.AgentInboxMessage),
		mailboxMessages: make(map[domain.ID]domain.MailboxMessage),
		mailboxReceipts: make(map[string]domain.MailboxReceipt),
		reminderTasks:   make(map[domain.ID]domain.ReminderTask),
		recordings:      make(map[domain.ID]domain.AudioRecording),
		segments:        make(map[domain.ID][]domain.AudioRecordingSegment),
		runs:            make(map[domain.ID]domain.Run),
		permissions:     make(map[domain.ID]domain.PermissionRecord),
		notices:         make(map[domain.ID]domain.MessageNotice),
		chairmanTodos:   make(map[domain.ID]domain.ChairmanTodo),
		teamTasks:       make(map[domain.ID]domain.TeamTask),
		teamTaskPlans:   make(map[string]domain.TeamTaskAgentPlan),
		events:          make(map[domain.ID][]domain.Event),
		selfReviews:     make(map[domain.ID][]string),
		settings:        domain.DefaultSettings(),
	}
}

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
	s.mu.Lock()
	defer s.mu.Unlock()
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

// DeleteEmployee 永久删除一个公司员工档案。
func (s *MemoryStore) DeleteEmployee(ctx context.Context, id domain.ID) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.employees[id]; !ok {
		return ErrNotFound
	}
	delete(s.employees, id)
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
	delete(s.items, id)
	for turnID, turn := range s.turns {
		if turn.ConversationID == id {
			delete(s.turns, turnID)
		}
	}
	for key, compaction := range s.compactions {
		if compaction.ConversationID == id {
			delete(s.compactions, key)
		}
	}
	for inboxID, message := range s.agentInbox {
		if message.ConversationID == id {
			delete(s.agentInbox, inboxID)
		}
	}
	for messageID, message := range s.mailboxMessages {
		if message.ConversationID == id {
			delete(s.mailboxMessages, messageID)
		}
	}
	for key, receipt := range s.mailboxReceipts {
		if receipt.ConversationID == id {
			delete(s.mailboxReceipts, key)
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
	for taskID, task := range s.teamTasks {
		if task.ConversationID == id {
			delete(s.teamTasks, taskID)
			for key, plan := range s.teamTaskPlans {
				if plan.TaskID == taskID {
					delete(s.teamTaskPlans, key)
				}
			}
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
	s.appendMessageItemLocked(message)
	return nil
}

func (s *MemoryStore) appendMessageItemLocked(message domain.Message) {
	if message.TurnID == "" || message.ContextOnly || message.Role == domain.RoleTool {
		return
	}
	s.nextSequence++
	item := domain.ConversationItem{
		ID: domain.ID("item-" + string(message.ID)), Sequence: s.nextSequence,
		ConversationID: message.ConversationID, TurnID: message.TurnID, RunID: message.RunID,
		AgentID: message.AgentID, CreatedAt: message.CreatedAt,
	}
	if message.Notice != nil {
		item.Kind = domain.ConversationItemNotice
		item.Notice = message.Notice
		copy := message
		item.Message = &copy
	} else {
		item.Kind = domain.ConversationItemMessage
		copy := message
		item.Message = &copy
	}
	s.items[message.ConversationID] = append(s.items[message.ConversationID], item)
}

func (s *MemoryStore) CreateConversationTurnWithMessage(ctx context.Context, turn domain.ConversationTurn, message domain.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.conversations[turn.ConversationID]; !ok {
		return ErrNotFound
	}
	if _, ok := s.turns[turn.ID]; ok {
		return ErrAlreadyExists
	}
	turn.TriggerMessageID = message.ID
	message.ConversationID = turn.ConversationID
	message.AgentID = turn.AgentID
	message.TurnID = turn.ID
	s.turns[turn.ID] = turn
	s.messages[turn.ConversationID] = append(s.messages[turn.ConversationID], message)
	s.appendMessageItemLocked(message)
	return nil
}

func (s *MemoryStore) GetConversationTurn(ctx context.Context, id domain.ID) (domain.ConversationTurn, error) {
	if err := ctx.Err(); err != nil {
		return domain.ConversationTurn{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	turn, ok := s.turns[id]
	if !ok {
		return domain.ConversationTurn{}, ErrNotFound
	}
	return turn, nil
}

func (s *MemoryStore) UpdateConversationTurn(ctx context.Context, turn domain.ConversationTurn) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.turns[turn.ID]; !ok {
		return ErrNotFound
	}
	s.turns[turn.ID] = turn
	return nil
}

func (s *MemoryStore) ClaimNextConversationTurn(ctx context.Context, conversationID domain.ID, agentID string, now time.Time) (domain.ConversationTurn, bool, error) {
	if err := ctx.Err(); err != nil {
		return domain.ConversationTurn{}, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, turn := range s.turns {
		if turn.ConversationID == conversationID && turn.AgentID == agentID && !isTerminalRunStatus(turn.Status) && turn.Status != domain.RunQueued {
			return domain.ConversationTurn{}, false, nil
		}
	}
	var selected domain.ConversationTurn
	for _, turn := range s.turns {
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
	selected.Status = domain.RunRunning
	selected.StartedAt = now
	s.turns[selected.ID] = selected
	return selected, true, nil
}

// ReplaceAgentMessagesFrom 从指定消息开始删除该员工的后续消息，并插入替代消息。
func (s *MemoryStore) ReplaceAgentMessagesFrom(ctx context.Context, conversationID domain.ID, agentID string, fromMessageID domain.ID, replacement domain.Message) error {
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
	s.messages[conversationID] = append(kept, replacement)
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

// ListAgentMessages 按写入顺序返回某个会话中指定员工的消息。
func (s *MemoryStore) ListAgentMessages(ctx context.Context, conversationID domain.ID, agentID string) ([]domain.Message, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	messages := s.messages[conversationID]
	result := make([]domain.Message, 0, len(messages))
	for _, message := range messages {
		if message.AgentID == agentID {
			result = append(result, message)
		}
	}
	return result, nil
}

// GetAgentContextCompaction 读取某个员工当前生效的上下文压缩快照。
func (s *MemoryStore) GetAgentContextCompaction(ctx context.Context, conversationID domain.ID, agentID string) (domain.AgentContextCompaction, error) {
	if err := ctx.Err(); err != nil {
		return domain.AgentContextCompaction{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	compaction, ok := s.compactions[agentContextCompactionKey(conversationID, agentID)]
	if !ok {
		return domain.AgentContextCompaction{}, ErrNotFound
	}
	return compaction, nil
}

// UpsertAgentContextCompaction 原子写入某个员工最新的上下文压缩快照。
func (s *MemoryStore) UpsertAgentContextCompaction(ctx context.Context, compaction domain.AgentContextCompaction) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.conversations[compaction.ConversationID]; !ok {
		return ErrNotFound
	}
	s.compactions[agentContextCompactionKey(compaction.ConversationID, compaction.AgentID)] = compaction
	return nil
}

func agentContextCompactionKey(conversationID domain.ID, agentID string) string {
	return string(conversationID) + "\x00" + agentID
}

// RewriteCancelledTurn 原子重写一个已取消的人类会话轮次。
func (s *MemoryStore) RewriteCancelledTurn(ctx context.Context, conversationID domain.ID, turnID domain.ID, newTurn domain.ConversationTurn, newMessage domain.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.conversations[conversationID]; !ok {
		return ErrNotFound
	}
	target, ok := s.turns[turnID]
	if !ok {
		return ErrNotFound
	}
	allTurns := make([]domain.ConversationTurn, 0, len(s.turns))
	for _, turn := range s.turns {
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
	for _, message := range s.messages[conversationID] {
		if message.ID == target.TriggerMessageID {
			trigger, triggerFound = message, true
			break
		}
	}
	if err := validateRewriteTriggerMessage(trigger, triggerFound); err != nil {
		return err
	}

	// 收集该 turn 关联的 runID 列表。
	runIDs := make(map[domain.ID]bool)
	for runID, run := range s.runs {
		if run.ConversationID == conversationID && run.TurnID == turnID {
			runIDs[runID] = true
		}
	}

	// 删除关联消息。
	keptMessages := make([]domain.Message, 0, len(s.messages[conversationID]))
	for _, message := range s.messages[conversationID] {
		if message.TurnID == turnID || runIDs[message.RunID] {
			continue
		}
		keptMessages = append(keptMessages, message)
	}
	s.messages[conversationID] = keptMessages

	// 删除关联 items（按 TurnID 或 RunID）。
	keptItems := make([]domain.ConversationItem, 0, len(s.items[conversationID]))
	for _, item := range s.items[conversationID] {
		if item.TurnID == turnID || runIDs[item.RunID] {
			continue
		}
		keptItems = append(keptItems, item)
	}
	s.items[conversationID] = keptItems

	// 删除关联 events 与 runs。
	for runID := range runIDs {
		delete(s.events, runID)
		delete(s.runs, runID)
	}

	// 删除关联 permission records。
	for id, record := range s.permissions {
		if runIDs[record.Request.RunID] {
			delete(s.permissions, id)
		}
	}

	// 清理目标 agent 的上下文压缩。
	delete(s.compactions, agentContextCompactionKey(conversationID, agentID))

	// 删除旧 turn（避免已取消轮次继续出现在快照中）。
	delete(s.turns, turnID)

	// 写入新 turn 与 message。
	newTurn.ConversationID = conversationID
	newTurn.AgentID = agentID
	newTurn.TriggerMessageID = newMessage.ID
	newMessage.ConversationID = conversationID
	newMessage.AgentID = agentID
	newMessage.TurnID = newTurn.ID
	s.turns[newTurn.ID] = newTurn
	s.messages[conversationID] = append(s.messages[conversationID], newMessage)
	s.appendMessageItemLocked(newMessage)
	return nil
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
	turns := make([]domain.ConversationTurn, 0)
	for _, turn := range s.turns {
		if turn.ConversationID == conversationID {
			turns = append(turns, turn)
		}
	}
	runs := make([]domain.Run, 0)
	for _, run := range s.runs {
		if run.ConversationID == conversationID {
			runs = append(runs, run)
		}
	}
	selection := selectConversationTurnPage(turns, options)
	items := append([]domain.ConversationItem(nil), s.items[conversationID]...)
	return ConversationTurnPage{
		Turns: buildConversationTurnSnapshots(selection, runs, items), PageInfo: selection.pageInfo,
		EventCursor: s.nextSequence,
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

// HasAgentInboxMessages 判断指定逻辑队列是否存在可领取消息。
func (s *MemoryStore) HasAgentInboxMessages(ctx context.Context, conversationID domain.ID, agentID string, mode domain.AgentInboxMode, now time.Time) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for id, message := range s.agentInbox {
		message = recoverStaleAgentInboxClaim(message, now)
		if message.ClaimID == "" && message.ConversationID == conversationID && message.AgentID == agentID && message.Mode == mode && !message.AvailableAt.After(now) {
			s.agentInbox[id] = message
			return true, nil
		}
	}
	return false, nil
}

// ClaimAgentInboxMessages 领取指定逻辑队列的全部可用消息。
func (s *MemoryStore) ClaimAgentInboxMessages(ctx context.Context, conversationID domain.ID, agentID string, mode domain.AgentInboxMode, now time.Time) (domain.AgentInboxBatch, error) {
	if err := ctx.Err(); err != nil {
		return domain.AgentInboxBatch{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	claimID := domain.NewID("inbox-claim")
	messages := make([]domain.AgentInboxMessage, 0)
	for id, message := range s.agentInbox {
		message = recoverStaleAgentInboxClaim(message, now)
		if message.ClaimID != "" || message.ConversationID != conversationID || message.AgentID != agentID || message.Mode != mode || message.AvailableAt.After(now) {
			s.agentInbox[id] = message
			continue
		}
		message.ClaimID, message.ClaimedAt = claimID, now
		messages = append(messages, message)
		s.agentInbox[id] = message
	}
	sortAgentInboxMessages(messages)
	if len(messages) == 0 {
		return domain.AgentInboxBatch{Mode: mode}, nil
	}
	return domain.AgentInboxBatch{ClaimID: claimID, Mode: mode, Entries: messages}, nil
}

// AckAgentInboxClaim 删除已成功消费的领取批次。
func (s *MemoryStore) AckAgentInboxClaim(ctx context.Context, claimID domain.ID) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, message := range s.agentInbox {
		if message.ClaimID == claimID {
			delete(s.agentInbox, id)
		}
	}
	return nil
}

// ReleaseAgentInboxClaim 把消费失败的领取批次恢复到原队列。
func (s *MemoryStore) ReleaseAgentInboxClaim(ctx context.Context, claimID domain.ID) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, message := range s.agentInbox {
		if message.ClaimID == claimID {
			message.ClaimID = ""
			message.ClaimedAt = time.Time{}
			s.agentInbox[id] = message
		}
	}
	return nil
}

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

// ListActiveRuns 返回公司内尚未进入终态的全部 run。
func (s *MemoryStore) ListActiveRuns(ctx context.Context) ([]domain.Run, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	runs := make([]domain.Run, 0)
	for _, run := range s.runs {
		if !isTerminalRunStatus(run.Status) {
			runs = append(runs, run)
		}
	}
	return runs, nil
}

// CreatePermissionRecord 持久化一条待审批权限申请。
func (s *MemoryStore) CreatePermissionRecord(ctx context.Context, record domain.PermissionRecord) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id := record.Request.ID
	if _, ok := s.permissions[id]; ok {
		return ErrAlreadyExists
	}
	s.permissions[id] = record
	return nil
}

// GetPermissionRecord 根据申请 ID 读取权限记录。
func (s *MemoryStore) GetPermissionRecord(ctx context.Context, id domain.ID) (domain.PermissionRecord, error) {
	if err := ctx.Err(); err != nil {
		return domain.PermissionRecord{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	record, ok := s.permissions[id]
	if !ok {
		return domain.PermissionRecord{}, ErrNotFound
	}
	return record, nil
}

// ListPermissionRecords 按审批中心分组返回权限记录。
func (s *MemoryStore) ListPermissionRecords(ctx context.Context, state domain.PermissionRecordState) ([]domain.PermissionRecord, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	records := make([]domain.PermissionRecord, 0, len(s.permissions))
	for _, record := range s.permissions {
		if permissionRecordMatchesState(record, state) {
			records = append(records, record)
		}
	}
	sortPermissionRecords(records, state)
	return records, nil
}

// UpdatePermissionRecord 持久化权限申请的最终状态。
func (s *MemoryStore) UpdatePermissionRecord(ctx context.Context, record domain.PermissionRecord) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id := record.Request.ID
	if _, ok := s.permissions[id]; !ok {
		return ErrNotFound
	}
	s.permissions[id] = record
	return nil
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
	run, hasRun := s.runs[event.RunID]
	if event.ConversationID == "" && hasRun {
		event.ConversationID = run.ConversationID
	}
	s.events[event.RunID] = append(s.events[event.RunID], event)
	if hasRun && run.TurnID != "" {
		s.nextSequence++
		copy := event
		s.items[event.ConversationID] = append(s.items[event.ConversationID], domain.ConversationItem{
			ID: domain.ID("item-" + string(event.ID)), Sequence: s.nextSequence, ConversationID: event.ConversationID,
			TurnID: run.TurnID, RunID: event.RunID, AgentID: run.AgentID,
			Kind: domain.ConversationItemEvent, Event: &copy, CreatedAt: event.CreatedAt,
		})
	}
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

func (s *MemoryStore) ListConversationEventsAfter(ctx context.Context, conversationID domain.ID, sequence int64) ([]domain.Event, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return conversationEventsAfter(s.items[conversationID], sequence), nil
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
