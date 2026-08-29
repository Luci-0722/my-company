package store

import (
	"context"
	"time"

	"nocode_go/internal/domain"
)

// Store 是会话、消息和 run 的持久化边界。
type Store interface {
	// CreateEmployee 持久化一个公司员工档案。
	CreateEmployee(ctx context.Context, employee domain.Employee) error
	// GetEmployee 根据工号加载员工档案。
	GetEmployee(ctx context.Context, id domain.ID) (domain.Employee, error)
	// ListEmployees 返回公司员工目录。
	ListEmployees(ctx context.Context) ([]domain.Employee, error)
	// UpdateEmployee 持久化员工档案变更。
	UpdateEmployee(ctx context.Context, employee domain.Employee) error
	// DeleteEmployee 永久删除一个公司员工档案。
	DeleteEmployee(ctx context.Context, id domain.ID) error

	// CreateConversation 持久化一个新会话。
	CreateConversation(ctx context.Context, conversation domain.Conversation) error
	// GetConversation 根据 ID 加载一个会话。
	GetConversation(ctx context.Context, id domain.ID) (domain.Conversation, error)
	// ListConversations 按存储层定义的顺序返回会话列表。
	ListConversations(ctx context.Context) ([]domain.Conversation, error)
	// UpdateConversation 持久化会话元数据变更。
	UpdateConversation(ctx context.Context, conversation domain.Conversation) error
	// UpdateConversationParticipants 在存储锁内原子地修改会话参与者，避免并发读-改-写竞态。
	UpdateConversationParticipants(ctx context.Context, conversationID domain.ID, update func(domain.Conversation) (domain.Conversation, error)) error
	// DeleteConversation 删除会话及其消息。
	DeleteConversation(ctx context.Context, id domain.ID) error

	// AddMessage 向会话记录追加一条消息。
	AddMessage(ctx context.Context, message domain.Message) error
	// ReplaceAgentMessagesFrom 从指定消息开始删除该员工的后续消息，并插入替代消息。
	ReplaceAgentMessagesFrom(ctx context.Context, conversationID domain.ID, agentID string, fromMessageID domain.ID, replacement domain.Message) error
	// ListMessages 按对话顺序返回某个会话的消息。
	ListMessages(ctx context.Context, conversationID domain.ID) ([]domain.Message, error)
	// ListAgentMessages 按对话顺序返回某个会话中指定员工的消息。
	ListAgentMessages(ctx context.Context, conversationID domain.ID, agentID string) ([]domain.Message, error)
	// CreateConversationTurnWithMessage 原子创建会话轮次及其触发消息。
	CreateConversationTurnWithMessage(ctx context.Context, turn domain.ConversationTurn, message domain.Message) error
	// GetConversationTurn 根据 ID 读取会话轮次。
	GetConversationTurn(ctx context.Context, id domain.ID) (domain.ConversationTurn, error)
	// UpdateConversationTurn 持久化会话轮次状态。
	UpdateConversationTurn(ctx context.Context, turn domain.ConversationTurn) error
	// ClaimNextConversationTurn 原子领取目标 Agent 最早的排队轮次；没有可领取轮次时返回 found=false。
	ClaimNextConversationTurn(ctx context.Context, conversationID domain.ID, agentID string, now time.Time) (turn domain.ConversationTurn, found bool, err error)
	// ListConversationTurnPage 按完整会话轮次返回一页可重放的消息、运行和事件。
	ListConversationTurnPage(ctx context.Context, conversationID domain.ID, options ConversationTurnPageOptions) (ConversationTurnPage, error)
	// GetAgentContextCompaction 读取某个员工当前生效的上下文压缩快照。
	GetAgentContextCompaction(ctx context.Context, conversationID domain.ID, agentID string) (domain.AgentContextCompaction, error)
	// UpsertAgentContextCompaction 原子写入某个员工最新的上下文压缩快照。
	UpsertAgentContextCompaction(ctx context.Context, compaction domain.AgentContextCompaction) error
	// RewriteCancelledTurn 原子重写一个已取消的人类会话轮次：校验目标是最新且已取消的人类聊天轮次，
	// 删除旧轮次关联的消息、items、events、runs、permission records，清理目标 agent 的上下文压缩，
	// 写入新 message/turn；任何一步失败都不产生部分写入。
	RewriteCancelledTurn(ctx context.Context, conversationID domain.ID, turnID domain.ID, newTurn domain.ConversationTurn, newMessage domain.Message) error

	// EnqueueAgentInboxMessage 写入一条等待目标员工运行时 drain 的 inbox 消息。
	EnqueueAgentInboxMessage(ctx context.Context, message domain.AgentInboxMessage) error
	// HasAgentInboxMessages 判断指定逻辑队列是否存在可领取消息。
	HasAgentInboxMessages(ctx context.Context, conversationID domain.ID, agentID string, mode domain.AgentInboxMode, now time.Time) (bool, error)
	// ClaimAgentInboxMessages 领取指定逻辑队列的全部可用消息。
	ClaimAgentInboxMessages(ctx context.Context, conversationID domain.ID, agentID string, mode domain.AgentInboxMode, now time.Time) (domain.AgentInboxBatch, error)
	// AckAgentInboxClaim 在消息成功进入运行上下文或新轮次后删除领取批次。
	AckAgentInboxClaim(ctx context.Context, claimID domain.ID) error
	// ReleaseAgentInboxClaim 在消费失败时把领取批次放回原队列。
	ReleaseAgentInboxClaim(ctx context.Context, claimID domain.ID) error

	// CreateMailboxMessage 原子保存一条消息正文以及所有目标 Agent 的 receipt。
	CreateMailboxMessage(ctx context.Context, message domain.MailboxMessage, recipientAgentIDs []string) error
	// ClaimMailboxMessages 读取显式 ID，或在 messageIDs 为空时领取当前 Agent 的全部未读消息。
	ClaimMailboxMessages(ctx context.Context, conversationID domain.ID, agentID string, messageIDs []domain.ID, now time.Time) (domain.MailboxReadBatch, error)
	// FinalizeMailboxReadClaim 在工具结果持久化后把领取的 receipt 标记为已读。
	FinalizeMailboxReadClaim(ctx context.Context, claimID domain.ID, readAt time.Time) error
	// ReleaseMailboxReadClaim 在工具结果未持久化时把 receipt 恢复为未读。
	ReleaseMailboxReadClaim(ctx context.Context, claimID domain.ID) error

	// CreateRun 持久化一个新 run。
	CreateRun(ctx context.Context, run domain.Run) error
	// GetRun 根据 ID 加载一个 run。
	GetRun(ctx context.Context, id domain.ID) (domain.Run, error)
	// UpdateRun 持久化 run 状态或元数据变更。
	UpdateRun(ctx context.Context, run domain.Run) error
	// ListRunsByConversation 返回某个会话的 run。
	ListRunsByConversation(ctx context.Context, conversationID domain.ID) ([]domain.Run, error)
	// ListActiveRuns 返回公司内尚未进入终态的全部 run。
	ListActiveRuns(ctx context.Context) ([]domain.Run, error)

	// CreatePermissionRecord 持久化一条待审批权限申请。
	CreatePermissionRecord(ctx context.Context, record domain.PermissionRecord) error
	// GetPermissionRecord 根据申请 ID 读取权限记录。
	GetPermissionRecord(ctx context.Context, id domain.ID) (domain.PermissionRecord, error)
	// ListPermissionRecords 按审批中心分组返回权限记录。
	ListPermissionRecords(ctx context.Context, state domain.PermissionRecordState) ([]domain.PermissionRecord, error)
	// UpdatePermissionRecord 持久化权限申请的最终状态。
	UpdatePermissionRecord(ctx context.Context, record domain.PermissionRecord) error

	// CreateMessageNotice 持久化一条消息提醒。
	CreateMessageNotice(ctx context.Context, notice domain.MessageNotice) error
	// ListMessageNotices 按过滤条件返回消息提醒。
	ListMessageNotices(ctx context.Context, filter domain.MessageNoticeFilter) ([]domain.MessageNotice, error)
	// MarkMessageNoticesRead 将匹配的提醒标记为已读。
	MarkMessageNoticesRead(ctx context.Context, filter domain.MessageNoticeFilter, readAt time.Time) (int, error)

	// CreateChairmanTodo 持久化一条董事长待办。
	CreateChairmanTodo(ctx context.Context, todo domain.ChairmanTodo) error
	// GetChairmanTodo 根据 ID 读取董事长待办。
	GetChairmanTodo(ctx context.Context, id domain.ID) (domain.ChairmanTodo, error)
	// ListChairmanTodos 按过滤条件返回董事长待办。
	ListChairmanTodos(ctx context.Context, filter domain.ChairmanTodoFilter) ([]domain.ChairmanTodo, error)
	// UpdateChairmanTodo 持久化董事长待办变更。
	UpdateChairmanTodo(ctx context.Context, todo domain.ChairmanTodo) error

	// CreateTeamTask 持久化一条团队任务。
	CreateTeamTask(ctx context.Context, task domain.TeamTask) error
	// GetTeamTask 根据 ID 读取团队任务。
	GetTeamTask(ctx context.Context, id domain.ID) (domain.TeamTask, error)
	// ListTeamTasks 按团队、状态或负责人筛选任务。
	ListTeamTasks(ctx context.Context, filter domain.TeamTaskFilter) ([]domain.TeamTask, error)
	// UpdateTeamTask 按期望版本原子更新团队任务。
	UpdateTeamTask(ctx context.Context, task domain.TeamTask, expectedRevision int64) error
	// UpdateTeamTasks 按各自期望版本原子更新一组团队任务。
	UpdateTeamTasks(ctx context.Context, updates []TeamTaskUpdate) error
	// DeleteTeamTasksByConversation 删除指定团队会话的全部任务。
	DeleteTeamTasksByConversation(ctx context.Context, conversationID domain.ID) error
	// GetTeamTaskAgentPlan 读取一名员工在任务下的计划。
	GetTeamTaskAgentPlan(ctx context.Context, taskID domain.ID, employeeID domain.ID) (domain.TeamTaskAgentPlan, error)
	// ListTeamTaskAgentPlans 读取任务下所有员工计划。
	ListTeamTaskAgentPlans(ctx context.Context, taskID domain.ID) ([]domain.TeamTaskAgentPlan, error)
	// SaveTeamTaskAgentPlan 按计划自身的期望版本创建或更新计划。
	SaveTeamTaskAgentPlan(ctx context.Context, plan domain.TeamTaskAgentPlan, expectedRevision int64) error

	// CreateReminderTask 持久化一条提醒调度任务。
	CreateReminderTask(ctx context.Context, task domain.ReminderTask) error
	// GetReminderTask 根据 ID 读取提醒调度任务。
	GetReminderTask(ctx context.Context, id domain.ID) (domain.ReminderTask, error)
	// ListReminderTasks 按过滤条件返回提醒调度任务。
	ListReminderTasks(ctx context.Context, filter domain.ReminderTaskFilter) ([]domain.ReminderTask, error)
	// ListDueReminderTasks 返回已到期且仍处于 active 状态的提醒调度任务。
	ListDueReminderTasks(ctx context.Context, before time.Time) ([]domain.ReminderTask, error)
	// UpdateReminderTask 持久化提醒调度任务变更。
	UpdateReminderTask(ctx context.Context, task domain.ReminderTask) error

	// CreateAudioRecording 持久化一条本机录音记录。
	CreateAudioRecording(ctx context.Context, recording domain.AudioRecording) error
	// GetAudioRecording 根据 ID 读取本机录音记录。
	GetAudioRecording(ctx context.Context, id domain.ID) (domain.AudioRecording, error)
	// ListAudioRecordings 按过滤条件返回本机录音记录。
	ListAudioRecordings(ctx context.Context, filter domain.AudioRecordingFilter) ([]domain.AudioRecording, error)
	// UpdateAudioRecording 持久化本机录音记录变更。
	UpdateAudioRecording(ctx context.Context, recording domain.AudioRecording) error
	// AddAudioRecordingSegment 追加一条录音分段转写。
	AddAudioRecordingSegment(ctx context.Context, segment domain.AudioRecordingSegment) error
	// ListAudioRecordingSegments 按分段顺序返回某条录音的转写分段。
	ListAudioRecordingSegments(ctx context.Context, recordingID domain.ID) ([]domain.AudioRecordingSegment, error)

	// AppendEvent 向事件日志追加一个事件。
	AppendEvent(ctx context.Context, event domain.Event) error
	// ListRunEvents 按追加顺序返回某个 run 的事件。
	ListRunEvents(ctx context.Context, runID domain.ID) ([]domain.Event, error)
	// ListConversationEventsAfter 返回会话追加序号之后的持久化事件。
	ListConversationEventsAfter(ctx context.Context, conversationID domain.ID, sequence int64) ([]domain.Event, error)

	// GetSettings 读取 Web 设置。
	GetSettings(ctx context.Context) (domain.Settings, error)
	// SaveSettings 保存 Web 设置。
	SaveSettings(ctx context.Context, settings domain.Settings) error
	// UpdateSettings 在存储锁内基于最新设置做原子修改。
	UpdateSettings(ctx context.Context, update func(domain.Settings) (domain.Settings, error)) (domain.Settings, error)
}

// ConversationTurnPageOptions 描述会话轮次分页读取条件。
type ConversationTurnPageOptions struct {
	Limit   int
	Before  string
	AgentID string
}

// ConversationTurnPage 是一页完整会话轮次所需的重放数据。
type ConversationTurnPage struct {
	Turns       []ConversationTurnSnapshot
	PageInfo    ConversationTurnPageInfo
	EventCursor int64
}

// ConversationTurnSnapshot 是一个可独立重放的完整轮次。
type ConversationTurnSnapshot struct {
	Turn  domain.ConversationTurn
	Runs  []domain.Run
	Items []domain.ConversationItem
}

// ConversationTurnPageInfo 描述当前轮次页和更早历史状态。
type ConversationTurnPageInfo struct {
	OldestCursor  string
	NewestCursor  string
	HasMoreBefore bool
	TurnLimit     int
}

// SelfReviewStore 是支持把自审结果落盘到会话目录的可选 store 能力。
type SelfReviewStore interface {
	// AppendSelfReview 将一次自审结果追加到当前会话的 self-review.md。
	AppendSelfReview(ctx context.Context, conversationID domain.ID, content string) (string, error)
}
