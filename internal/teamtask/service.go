package teamtask

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

var (
	// ErrRevisionConflict 表示任务已被其他成员更新。
	ErrRevisionConflict = errors.New("任务已被其他成员更新，请刷新后重试")
	// ErrTeamScope 表示调用者尝试访问其他团队的任务。
	ErrTeamScope = errors.New("不能访问其他团队的任务")
	// ErrDependenciesPending 表示任务仍在等待上游卡片验收完成。
	ErrDependenciesPending = errors.New("任务依赖尚未完成")
	// ErrAssigneeBusy 表示负责人已有一张正式任务卡在执行。
	ErrAssigneeBusy = errors.New("负责人已有进行中的任务")
)

// DispatchReason 描述任务进入派发流程的原因。
type DispatchReason string

const (
	DispatchReasonCreate             DispatchReason = "create"
	DispatchReasonAssign             DispatchReason = "assign"
	DispatchReasonRetry              DispatchReason = "retry_dispatch"
	DispatchReasonDependencyUpdated  DispatchReason = "dependency_updated"
	DispatchReasonDependencyUnlocked DispatchReason = "dependency_unlocked"
	DispatchReasonResume             DispatchReason = "resume"
	DispatchReasonRecovery           DispatchReason = "recovery"
)

// DispatchRequest 描述一次任务派发的来源和操作者。
type DispatchRequest struct {
	Reason          DispatchReason
	ActorEmployeeID domain.ID
}

// DispatchReasonForAction 把看板动作转换为稳定的派发原因。
func DispatchReasonForAction(action string) DispatchReason {
	switch action {
	case "create":
		return DispatchReasonCreate
	case "assign":
		return DispatchReasonAssign
	case "retry_dispatch":
		return DispatchReasonRetry
	case "resume":
		return DispatchReasonResume
	default:
		return DispatchReason(action)
	}
}

// Service 统一管理团队任务校验、状态流转和并发版本。
type Service struct {
	Store store.Store
	Now   func() time.Time
}

// Scope 描述本次操作能够访问的团队范围。
type Scope struct {
	TeamID          string
	Company         bool
	CanManage       bool
	ActorEmployeeID domain.ID
}

// CreateInput 描述创建团队任务所需字段。
type CreateInput struct {
	TeamID                  string
	ConversationID          domain.ID
	ParentTaskID            domain.ID
	DependencyTaskIDs       []domain.ID
	Title                   string
	Detail                  string
	AcceptanceCriteria      string
	Priority                domain.TeamTaskPriority
	AssigneeEmployeeID      domain.ID
	CollaboratorEmployeeIDs []domain.ID
	DueAt                   *time.Time
}

// UpdateInput 描述任务基础信息的可更新字段。
type UpdateInput struct {
	Title                   *string
	Detail                  *string
	AcceptanceCriteria      *string
	Priority                *domain.TeamTaskPriority
	CollaboratorEmployeeIDs *[]domain.ID
	DueAt                   *time.Time
	DueAtSet                bool
}

// DependencyUpdateResult 描述依赖调整后的任务状态和仍未完成的上游任务。
type DependencyUpdateResult struct {
	Task                domain.TeamTask
	PendingDependencies []domain.TeamTask
	Paused              bool
}

// ActionInput 描述一次任务状态动作。
type ActionInput struct {
	Action               string
	ExpectedRevision     int64
	AssigneeEmployeeID   domain.ID
	ResultSummary        string
	VerificationEvidence []string
	Blocker              string
	Feedback             string
	CancelReason         string
}

// List 返回调用范围内的任务。
func (s Service) List(ctx context.Context, scope Scope, filter domain.TeamTaskFilter) ([]domain.TeamTask, error) {
	if s.Store == nil {
		return nil, errors.New("团队任务存储不可用")
	}
	if !scope.Company {
		if strings.TrimSpace(scope.TeamID) == "" {
			return nil, errors.New("当前会话没有团队编号")
		}
		filter.TeamID = strings.TrimSpace(scope.TeamID)
	}
	return s.Store.ListTeamTasks(ctx, filter)
}

// Get 返回调用范围内的一条任务。
func (s Service) Get(ctx context.Context, scope Scope, id domain.ID) (domain.TeamTask, error) {
	if s.Store == nil {
		return domain.TeamTask{}, errors.New("团队任务存储不可用")
	}
	task, err := s.Store.GetTeamTask(ctx, id)
	if err != nil {
		return domain.TeamTask{}, err
	}
	if !scope.Company && task.TeamID != strings.TrimSpace(scope.TeamID) {
		return domain.TeamTask{}, ErrTeamScope
	}
	return task, nil
}

// Create 创建一条可验收的团队任务。
func (s Service) Create(ctx context.Context, scope Scope, input CreateInput) (domain.TeamTask, error) {
	if s.Store == nil {
		return domain.TeamTask{}, errors.New("团队任务存储不可用")
	}
	if !scope.Company && !scope.CanManage {
		return domain.TeamTask{}, errors.New("只有团队负责人可以创建团队任务")
	}
	teamID := strings.TrimSpace(input.TeamID)
	if !scope.Company {
		teamID = strings.TrimSpace(scope.TeamID)
	}
	conversation, err := s.resolveTeamConversation(ctx, teamID, input.ConversationID)
	if err != nil {
		return domain.TeamTask{}, err
	}
	if !scope.Company && conversation.TeamID != strings.TrimSpace(scope.TeamID) {
		return domain.TeamTask{}, ErrTeamScope
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return domain.TeamTask{}, errors.New("任务标题不能为空")
	}
	acceptance := strings.TrimSpace(input.AcceptanceCriteria)
	if acceptance == "" {
		return domain.TeamTask{}, errors.New("验收标准不能为空")
	}
	priority, err := normalizePriority(input.Priority)
	if err != nil {
		return domain.TeamTask{}, err
	}
	if err := s.validateTaskMembers(ctx, conversation, input.AssigneeEmployeeID, input.CollaboratorEmployeeIDs); err != nil {
		return domain.TeamTask{}, err
	}
	if input.ParentTaskID != "" {
		parent, err := s.Store.GetTeamTask(ctx, input.ParentTaskID)
		if err != nil {
			return domain.TeamTask{}, fmt.Errorf("读取父任务失败: %w", err)
		}
		if parent.TeamID != conversation.TeamID || parent.ConversationID != conversation.ID {
			return domain.TeamTask{}, ErrTeamScope
		}
	}
	dependencies, err := s.validateDependencies(ctx, conversation, input.ParentTaskID, input.DependencyTaskIDs)
	if err != nil {
		return domain.TeamTask{}, err
	}
	now := s.now()
	task := domain.TeamTask{
		ID: domain.NewID("task"), TeamID: conversation.TeamID, ConversationID: conversation.ID,
		ParentTaskID: input.ParentTaskID, DependencyTaskIDs: dependencies, Title: title, Detail: strings.TrimSpace(input.Detail), AcceptanceCriteria: acceptance,
		Status: domain.TeamTaskStatusUnclaimed, Priority: priority, AssigneeEmployeeID: input.AssigneeEmployeeID,
		CollaboratorEmployeeIDs: normalizeIDs(input.CollaboratorEmployeeIDs), DueAt: cloneTime(input.DueAt),
		Origin: domain.TeamTaskOriginTeam, CreatedByEmployeeID: scope.ActorEmployeeID, UpdatedByEmployeeID: scope.ActorEmployeeID,
		DispatchStatus: domain.TeamTaskDispatchPending, Revision: 1, CreatedAt: now, UpdatedAt: now,
	}
	if scope.Company {
		task.Origin = domain.TeamTaskOriginChairman
	}
	if err := s.Store.CreateTeamTask(ctx, task); err != nil {
		return domain.TeamTask{}, err
	}
	return task, nil
}

// Update 更新任务基础信息。
func (s Service) Update(ctx context.Context, scope Scope, id domain.ID, expectedRevision int64, input UpdateInput) (domain.TeamTask, error) {
	task, err := s.Get(ctx, scope, id)
	if err != nil {
		return domain.TeamTask{}, err
	}
	if !scope.Company && !scope.CanManage {
		return domain.TeamTask{}, errors.New("只有团队负责人可以编辑任务定义")
	}
	if input.Title != nil {
		task.Title = strings.TrimSpace(*input.Title)
		if task.Title == "" {
			return domain.TeamTask{}, errors.New("任务标题不能为空")
		}
	}
	if input.Detail != nil {
		task.Detail = strings.TrimSpace(*input.Detail)
	}
	if input.AcceptanceCriteria != nil {
		task.AcceptanceCriteria = strings.TrimSpace(*input.AcceptanceCriteria)
		if task.AcceptanceCriteria == "" {
			return domain.TeamTask{}, errors.New("验收标准不能为空")
		}
	}
	if input.Priority != nil {
		priority, err := normalizePriority(*input.Priority)
		if err != nil {
			return domain.TeamTask{}, err
		}
		task.Priority = priority
	}
	if input.CollaboratorEmployeeIDs != nil {
		if err := s.validateTaskMembers(ctx, domain.Conversation{ID: task.ConversationID, TeamID: task.TeamID}, task.AssigneeEmployeeID, *input.CollaboratorEmployeeIDs); err != nil {
			return domain.TeamTask{}, err
		}
		task.CollaboratorEmployeeIDs = normalizeIDs(*input.CollaboratorEmployeeIDs)
	}
	if input.DueAtSet || input.DueAt != nil {
		task.DueAt = cloneTime(input.DueAt)
	}
	return s.save(ctx, task, expectedRevision, scope.ActorEmployeeID)
}

// UpdateDefinition 更新 Agent 看板工具允许修改的任务定义字段。
func (s Service) UpdateDefinition(ctx context.Context, scope Scope, id domain.ID, expectedRevision int64, input UpdateInput) (domain.TeamTask, []string, error) {
	task, err := s.Get(ctx, scope, id)
	if err != nil {
		return domain.TeamTask{}, nil, err
	}
	if task.Revision != expectedRevision {
		return domain.TeamTask{}, nil, ErrRevisionConflict
	}
	if !scope.Company && !scope.CanManage {
		return domain.TeamTask{}, nil, errors.New("只有团队负责人可以编辑任务定义")
	}
	if !taskDefinitionEditable(task.Status) {
		return domain.TeamTask{}, nil, errors.New("只能修改待认领、进行中或受阻任务")
	}

	changed := make([]string, 0, 5)
	if input.Title != nil {
		value := strings.TrimSpace(*input.Title)
		if value == "" {
			return domain.TeamTask{}, nil, errors.New("任务标题不能为空")
		}
		if value != task.Title {
			task.Title = value
			changed = append(changed, "任务标题")
		}
	}
	if input.Detail != nil {
		value := strings.TrimSpace(*input.Detail)
		if value != task.Detail {
			task.Detail = value
			changed = append(changed, "任务说明")
		}
	}
	if input.AcceptanceCriteria != nil {
		value := strings.TrimSpace(*input.AcceptanceCriteria)
		if value == "" {
			return domain.TeamTask{}, nil, errors.New("验收标准不能为空")
		}
		if value != task.AcceptanceCriteria {
			task.AcceptanceCriteria = value
			changed = append(changed, "验收标准")
		}
	}
	if input.Priority != nil {
		priority, priorityErr := normalizePriority(*input.Priority)
		if priorityErr != nil {
			return domain.TeamTask{}, nil, priorityErr
		}
		if priority != task.Priority {
			task.Priority = priority
			changed = append(changed, "优先级")
		}
	}
	if input.DueAtSet {
		if !sameTime(task.DueAt, input.DueAt) {
			task.DueAt = cloneTime(input.DueAt)
			changed = append(changed, "截止时间")
		}
	}
	if len(changed) == 0 {
		return domain.TeamTask{}, nil, errors.New("任务内容没有变化")
	}
	updated, err := s.save(ctx, task, expectedRevision, scope.ActorEmployeeID)
	if err != nil {
		return domain.TeamTask{}, nil, err
	}
	return updated, changed, nil
}

// UpdateDependencies 完整替换一张活动任务的上游依赖。
func (s Service) UpdateDependencies(ctx context.Context, scope Scope, id domain.ID, expectedRevision int64, dependencyIDs []domain.ID) (DependencyUpdateResult, error) {
	task, err := s.Get(ctx, scope, id)
	if err != nil {
		return DependencyUpdateResult{}, err
	}
	if task.Revision != expectedRevision {
		return DependencyUpdateResult{}, ErrRevisionConflict
	}
	if !scope.Company && !scope.CanManage {
		return DependencyUpdateResult{}, errors.New("只有团队负责人可以调整任务依赖")
	}
	if !taskDefinitionEditable(task.Status) {
		return DependencyUpdateResult{}, errors.New("只能调整待认领、进行中或受阻任务的依赖")
	}

	conversation, err := s.resolveTeamConversation(ctx, task.TeamID, task.ConversationID)
	if err != nil {
		return DependencyUpdateResult{}, err
	}
	dependencies, err := s.validateUpdatedDependencies(ctx, conversation, task, dependencyIDs)
	if err != nil {
		return DependencyUpdateResult{}, err
	}
	if sameIDSet(task.DependencyTaskIDs, dependencies) {
		return DependencyUpdateResult{}, errors.New("任务依赖没有变化")
	}

	wasDispatched := task.DispatchStatus == domain.TeamTaskDispatchStarted
	task.DependencyTaskIDs = dependencies
	pending, err := s.PendingDependencies(ctx, task)
	if err != nil {
		return DependencyUpdateResult{}, err
	}
	paused := len(pending) > 0 && (task.Status == domain.TeamTaskStatusInProgress || (task.Status == domain.TeamTaskStatusUnclaimed && wasDispatched))
	if task.Status == domain.TeamTaskStatusInProgress && len(pending) > 0 {
		task.Status = domain.TeamTaskStatusUnclaimed
	}
	if task.Status == domain.TeamTaskStatusUnclaimed {
		task.DispatchStatus, task.DispatchMessage = domain.TeamTaskDispatchPending, ""
	}
	updated, err := s.save(ctx, task, expectedRevision, scope.ActorEmployeeID)
	if err != nil {
		return DependencyUpdateResult{}, err
	}
	return DependencyUpdateResult{Task: updated, PendingDependencies: pending, Paused: paused}, nil
}

// Action 执行认领、指派、提交、验收等状态动作。
func (s Service) Action(ctx context.Context, scope Scope, id domain.ID, input ActionInput) (domain.TeamTask, error) {
	task, err := s.Get(ctx, scope, id)
	if err != nil {
		return domain.TeamTask{}, err
	}
	now := s.now()
	switch strings.TrimSpace(input.Action) {
	case "claim":
		if task.Status != domain.TeamTaskStatusUnclaimed {
			return domain.TeamTask{}, errors.New("只能认领待认领任务")
		}
		if scope.ActorEmployeeID == "" {
			return domain.TeamTask{}, errors.New("无法识别认领任务的员工")
		}
		if task.AssigneeEmployeeID != "" && task.AssigneeEmployeeID != scope.ActorEmployeeID {
			return domain.TeamTask{}, errors.New("任务已经指派给其他员工")
		}
		if pending, err := s.PendingDependencies(ctx, task); err != nil {
			return domain.TeamTask{}, err
		} else if len(pending) > 0 {
			return domain.TeamTask{}, fmt.Errorf("%w：%s", ErrDependenciesPending, strings.Join(taskTitles(pending), "、"))
		}
		if err := s.validateTaskMembers(ctx, domain.Conversation{ID: task.ConversationID, TeamID: task.TeamID}, scope.ActorEmployeeID, nil); err != nil {
			return domain.TeamTask{}, err
		}
		task.AssigneeEmployeeID, task.Status = scope.ActorEmployeeID, domain.TeamTaskStatusInProgress
	case "assign":
		if !scope.Company && !scope.CanManage {
			return domain.TeamTask{}, errors.New("只有团队负责人可以指派任务")
		}
		if input.AssigneeEmployeeID == "" {
			return domain.TeamTask{}, errors.New("请选择负责人")
		}
		if task.Status == domain.TeamTaskStatusCompleted || task.Status == domain.TeamTaskStatusCancelled || task.Status == domain.TeamTaskStatusArchived {
			return domain.TeamTask{}, errors.New("已完成、已取消或已归档任务不能重新指派")
		}
		if err := s.validateTaskMembers(ctx, domain.Conversation{ID: task.ConversationID, TeamID: task.TeamID}, input.AssigneeEmployeeID, task.CollaboratorEmployeeIDs); err != nil {
			return domain.TeamTask{}, err
		}
		task.AssigneeEmployeeID, task.Status = input.AssigneeEmployeeID, domain.TeamTaskStatusUnclaimed
		task.DispatchStatus, task.DispatchMessage = domain.TeamTaskDispatchPending, ""
	case "submit":
		if task.Status != domain.TeamTaskStatusInProgress {
			return domain.TeamTask{}, errors.New("只有进行中的任务可以提交验收")
		}
		if !taskActorParticipates(task, scope.ActorEmployeeID) && !scope.Company {
			return domain.TeamTask{}, errors.New("只有负责人或协作者可以提交任务")
		}
		progress, err := s.Progress(ctx, task)
		if err != nil {
			return domain.TeamTask{}, err
		}
		if progress.Total == 0 {
			return domain.TeamTask{}, errors.New("提交验收前必须先创建至少一个 Todo")
		}
		if progress.Completed != progress.Total {
			return domain.TeamTask{}, fmt.Errorf("还有 %d 个 Todo 未完成，不能提交验收", progress.Total-progress.Completed)
		}
		task.ResultSummary = strings.TrimSpace(input.ResultSummary)
		task.VerificationEvidence = normalizeStrings(input.VerificationEvidence)
		if task.ResultSummary == "" || len(task.VerificationEvidence) == 0 {
			return domain.TeamTask{}, errors.New("提交待验收时必须填写结果摘要和验证证据")
		}
		task.Status, task.SubmittedAt, task.Blocker, task.NeedsChairmanDecision = domain.TeamTaskStatusReview, &now, "", false
		task.ReviewerNotifiedAt = nil
	case "accept":
		if task.Status != domain.TeamTaskStatusReview {
			return domain.TeamTask{}, errors.New("只有待验收任务可以通过验收")
		}
		if task.Origin == domain.TeamTaskOriginChairman && !scope.Company {
			return domain.TeamTask{}, errors.New("董事长下发的任务只能由董事长验收")
		}
		if task.Origin == domain.TeamTaskOriginTeam && (scope.Company || !scope.CanManage) {
			return domain.TeamTask{}, errors.New("团队内部任务只能由团队负责人验收")
		}
		task.Status, task.CompletedAt = domain.TeamTaskStatusCompleted, &now
	case "reject":
		if !scope.Company && !scope.CanManage {
			return domain.TeamTask{}, errors.New("只有团队负责人可以驳回验收")
		}
		if task.Status != domain.TeamTaskStatusReview {
			return domain.TeamTask{}, errors.New("只能驳回待验收任务")
		}
		feedback := strings.TrimSpace(input.Feedback)
		if feedback == "" {
			return domain.TeamTask{}, errors.New("驳回验收时必须填写修改意见")
		}
		task.Status, task.CompletedAt, task.SubmittedAt = domain.TeamTaskStatusInProgress, nil, nil
		task.DispatchStatus, task.DispatchMessage = domain.TeamTaskDispatchPending, ""
		task.ReviewerNotifiedAt = nil
		task.Blocker = "验收反馈：" + feedback
	case "resume":
		if !scope.Company && !scope.CanManage {
			return domain.TeamTask{}, errors.New("只有团队负责人可以恢复受阻任务")
		}
		if task.Status != domain.TeamTaskStatusBlocked {
			return domain.TeamTask{}, errors.New("只能恢复受阻任务")
		}
		task.Status, task.NeedsChairmanDecision, task.BlockedAt = domain.TeamTaskStatusInProgress, false, nil
		task.DispatchStatus, task.DispatchMessage = domain.TeamTaskDispatchPending, ""
		if feedback := strings.TrimSpace(input.Feedback); feedback != "" {
			task.Blocker = "恢复说明：" + feedback
		}
	case "block":
		if task.Status != domain.TeamTaskStatusUnclaimed && task.Status != domain.TeamTaskStatusInProgress {
			return domain.TeamTask{}, errors.New("只能将待认领或进行中任务标记为受阻")
		}
		task.Blocker = strings.TrimSpace(input.Blocker)
		if task.Blocker == "" {
			return domain.TeamTask{}, errors.New("标记受阻时必须填写阻塞原因和需要的帮助")
		}
		task.Status, task.NeedsChairmanDecision, task.BlockedAt = domain.TeamTaskStatusBlocked, true, &now
	case "archive":
		if !scope.Company && !scope.CanManage {
			return domain.TeamTask{}, errors.New("只有团队负责人可以归档任务")
		}
		if task.Status != domain.TeamTaskStatusCompleted {
			return domain.TeamTask{}, errors.New("只能归档已完成任务")
		}
		return s.archiveTaskTree(ctx, task, input.ExpectedRevision, scope.ActorEmployeeID, now)
	case "cancel":
		if !scope.Company && !scope.CanManage {
			return domain.TeamTask{}, errors.New("只有团队负责人可以取消任务")
		}
		if task.Status == domain.TeamTaskStatusCompleted || task.Status == domain.TeamTaskStatusCancelled || task.Status == domain.TeamTaskStatusArchived {
			return domain.TeamTask{}, errors.New("已完成、已取消或已归档任务不能取消")
		}
		task.CancelReason = strings.TrimSpace(input.CancelReason)
		if task.CancelReason == "" {
			return domain.TeamTask{}, errors.New("取消任务时必须填写原因")
		}
		task.Status, task.CancelledAt = domain.TeamTaskStatusCancelled, &now
	case "retry_dispatch":
		if !scope.Company && !scope.CanManage {
			return domain.TeamTask{}, errors.New("只有团队负责人可以重新派发任务")
		}
		task.DispatchStatus, task.DispatchMessage = domain.TeamTaskDispatchPending, ""
	default:
		return domain.TeamTask{}, errors.New("不支持的任务动作")
	}
	return s.save(ctx, task, input.ExpectedRevision, scope.ActorEmployeeID)
}

// archiveTaskTree 将指定任务及其全部已结束后代原子归档。
func (s Service) archiveTaskTree(ctx context.Context, root domain.TeamTask, expectedRevision int64, actor domain.ID, now time.Time) (domain.TeamTask, error) {
	if root.Revision != expectedRevision {
		return domain.TeamTask{}, ErrRevisionConflict
	}
	tasks, err := s.Store.ListTeamTasks(ctx, domain.TeamTaskFilter{ConversationID: root.ConversationID, IncludeArchived: true})
	if err != nil {
		return domain.TeamTask{}, err
	}
	children := make(map[domain.ID][]domain.TeamTask)
	for _, task := range tasks {
		children[task.ParentTaskID] = append(children[task.ParentTaskID], task)
	}
	for parentID := range children {
		sort.Slice(children[parentID], func(i, j int) bool { return children[parentID][i].ID < children[parentID][j].ID })
	}

	tree := []domain.TeamTask{root}
	for index := 0; index < len(tree); index++ {
		tree = append(tree, children[tree[index].ID]...)
	}
	for _, task := range tree[1:] {
		if task.Status != domain.TeamTaskStatusCompleted && task.Status != domain.TeamTaskStatusCancelled && task.Status != domain.TeamTaskStatusArchived {
			return domain.TeamTask{}, fmt.Errorf("任务流中仍有未结束任务，不能归档：%s", task.Title)
		}
	}

	updates := make([]store.TeamTaskUpdate, 0, len(tree))
	archivedRoot := root
	for _, task := range tree {
		if task.Status == domain.TeamTaskStatusArchived {
			continue
		}
		previousRevision := task.Revision
		task.Status, task.ArchivedAt = domain.TeamTaskStatusArchived, cloneTime(&now)
		task.Revision++
		task.UpdatedAt, task.UpdatedByEmployeeID = now, actor
		updates = append(updates, store.TeamTaskUpdate{Task: task, ExpectedRevision: previousRevision})
		if task.ID == root.ID {
			archivedRoot = task
		}
	}
	if err := s.Store.UpdateTeamTasks(ctx, updates); err != nil {
		if errors.Is(err, store.ErrConflict) {
			return domain.TeamTask{}, ErrRevisionConflict
		}
		return domain.TeamTask{}, err
	}
	return archivedRoot, nil
}

// PendingDependencies 返回仍未通过验收的上游任务。
func (s Service) PendingDependencies(ctx context.Context, task domain.TeamTask) ([]domain.TeamTask, error) {
	pending := make([]domain.TeamTask, 0, len(task.DependencyTaskIDs))
	for _, dependencyID := range task.DependencyTaskIDs {
		dependency, err := s.Store.GetTeamTask(ctx, dependencyID)
		if err != nil {
			return nil, fmt.Errorf("读取任务依赖失败: %w", err)
		}
		if dependency.Status != domain.TeamTaskStatusCompleted && dependency.Status != domain.TeamTaskStatusArchived {
			pending = append(pending, dependency)
		}
	}
	return pending, nil
}

func (s Service) validateDependencies(ctx context.Context, conversation domain.Conversation, parentTaskID domain.ID, values []domain.ID) ([]domain.ID, error) {
	dependencies := normalizeIDs(values)
	if len(dependencies) == 0 {
		return nil, nil
	}
	if parentTaskID == "" {
		return nil, errors.New("只有同一根任务下的子任务可以设置依赖")
	}
	for _, dependencyID := range dependencies {
		dependency, err := s.Store.GetTeamTask(ctx, dependencyID)
		if err != nil {
			return nil, fmt.Errorf("读取任务依赖失败: %w", err)
		}
		if dependency.TeamID != conversation.TeamID || dependency.ConversationID != conversation.ID {
			return nil, ErrTeamScope
		}
		if dependency.ParentTaskID != parentTaskID {
			return nil, errors.New("任务依赖必须来自同一根任务流")
		}
		if dependency.Status == domain.TeamTaskStatusCancelled {
			return nil, fmt.Errorf("已取消任务不能作为依赖：%s", dependency.Title)
		}
	}
	return dependencies, nil
}

func (s Service) validateUpdatedDependencies(ctx context.Context, conversation domain.Conversation, task domain.TeamTask, values []domain.ID) ([]domain.ID, error) {
	dependencies := normalizeIDs(values)
	if len(dependencies) == 0 {
		return nil, nil
	}
	if task.ParentTaskID == "" {
		return nil, errors.New("只有同一根任务下的子任务可以设置依赖")
	}
	for _, dependencyID := range dependencies {
		if dependencyID == task.ID {
			return nil, errors.New("任务不能依赖自身")
		}
		dependency, err := s.Store.GetTeamTask(ctx, dependencyID)
		if err != nil {
			return nil, fmt.Errorf("读取任务依赖失败: %w", err)
		}
		if dependency.TeamID != conversation.TeamID || dependency.ConversationID != conversation.ID {
			return nil, ErrTeamScope
		}
		if dependency.ParentTaskID != task.ParentTaskID {
			return nil, errors.New("任务依赖必须来自同一根任务流")
		}
		if dependency.Status == domain.TeamTaskStatusCancelled {
			return nil, fmt.Errorf("已取消任务不能作为依赖：%s", dependency.Title)
		}
	}

	tasks, err := s.Store.ListTeamTasks(ctx, domain.TeamTaskFilter{ConversationID: conversation.ID, IncludeArchived: true})
	if err != nil {
		return nil, err
	}
	byID := make(map[domain.ID]domain.TeamTask, len(tasks))
	for _, item := range tasks {
		byID[item.ID] = item
	}
	for _, dependencyID := range dependencies {
		if dependencyReachesTask(dependencyID, task.ID, byID, map[domain.ID]bool{}) {
			return nil, errors.New("任务依赖不能形成环路")
		}
	}
	return dependencies, nil
}

func dependencyReachesTask(currentID, targetID domain.ID, tasks map[domain.ID]domain.TeamTask, visiting map[domain.ID]bool) bool {
	if currentID == targetID {
		return true
	}
	if visiting[currentID] {
		return false
	}
	visiting[currentID] = true
	defer delete(visiting, currentID)
	for _, dependencyID := range tasks[currentID].DependencyTaskIDs {
		if dependencyReachesTask(dependencyID, targetID, tasks, visiting) {
			return true
		}
	}
	return false
}

func taskTitles(tasks []domain.TeamTask) []string {
	titles := make([]string, 0, len(tasks))
	for _, task := range tasks {
		titles = append(titles, task.Title)
	}
	return titles
}

// MarkDispatchResult 记录任务派发结果。
func (s Service) MarkDispatchResult(ctx context.Context, id domain.ID, expectedRevision int64, started bool, message string) (domain.TeamTask, error) {
	task, err := s.Store.GetTeamTask(ctx, id)
	if err != nil {
		return domain.TeamTask{}, err
	}
	now := s.now()
	task.DispatchStatus, task.DispatchMessage, task.LastDispatchedAt = domain.TeamTaskDispatchStarted, "", &now
	if !started {
		task.DispatchStatus, task.DispatchMessage = domain.TeamTaskDispatchFailed, strings.TrimSpace(message)
	}
	return s.save(ctx, task, expectedRevision, "")
}

// MarkReviewerNotified 记录待验收节点已经成功唤醒负责人。
func (s Service) MarkReviewerNotified(ctx context.Context, id domain.ID, expectedRevision int64) (domain.TeamTask, error) {
	task, err := s.Store.GetTeamTask(ctx, id)
	if err != nil {
		return domain.TeamTask{}, err
	}
	now := s.now()
	task.ReviewerNotifiedAt = &now
	return s.save(ctx, task, expectedRevision, "")
}

// MarkFlowReadyNotified 记录根任务已收到全部子任务完成的接力通知。
func (s Service) MarkFlowReadyNotified(ctx context.Context, id domain.ID, expectedRevision int64) (domain.TeamTask, error) {
	task, err := s.Store.GetTeamTask(ctx, id)
	if err != nil {
		return domain.TeamTask{}, err
	}
	now := s.now()
	task.FlowReadyNotifiedAt = &now
	return s.save(ctx, task, expectedRevision, "")
}

func (s Service) save(ctx context.Context, task domain.TeamTask, expectedRevision int64, actor domain.ID) (domain.TeamTask, error) {
	if task.Revision != expectedRevision {
		return domain.TeamTask{}, ErrRevisionConflict
	}
	task.Revision++
	task.UpdatedAt, task.UpdatedByEmployeeID = s.now(), actor
	if err := s.Store.UpdateTeamTask(ctx, task, expectedRevision); err != nil {
		if errors.Is(err, store.ErrConflict) {
			return domain.TeamTask{}, ErrRevisionConflict
		}
		return domain.TeamTask{}, err
	}
	return task, nil
}

func (s Service) resolveTeamConversation(ctx context.Context, teamID string, conversationID domain.ID) (domain.Conversation, error) {
	if conversationID != "" {
		conversation, err := s.Store.GetConversation(ctx, conversationID)
		if err != nil {
			return domain.Conversation{}, err
		}
		if conversation.Kind != domain.ConversationKindTeam || (teamID != "" && conversation.TeamID != teamID) {
			return domain.Conversation{}, ErrTeamScope
		}
		return conversation, nil
	}
	if teamID == "" {
		return domain.Conversation{}, errors.New("请选择主责团队")
	}
	conversations, err := s.Store.ListConversations(ctx)
	if err != nil {
		return domain.Conversation{}, err
	}
	for _, conversation := range conversations {
		if conversation.Kind == domain.ConversationKindTeam && conversation.TeamID == teamID {
			return conversation, nil
		}
	}
	return domain.Conversation{}, errors.New("找不到主责团队")
}

func (s Service) validateTaskMembers(ctx context.Context, conversation domain.Conversation, assignee domain.ID, collaborators []domain.ID) error {
	if assignee == "" && len(collaborators) == 0 {
		return nil
	}
	employees, err := s.Store.ListEmployees(ctx)
	if err != nil {
		return err
	}
	byID := make(map[domain.ID]domain.Employee, len(employees))
	for _, employee := range employees {
		byID[employee.ID] = employee
	}
	for _, id := range append([]domain.ID{assignee}, collaborators...) {
		if id == "" {
			continue
		}
		employee, ok := byID[id]
		if !ok || employee.Status != domain.EmployeeStatusActive || employee.TeamID != conversation.TeamID || employee.ConversationID != conversation.ID {
			return fmt.Errorf("员工 %s 不属于当前团队或已停用", id)
		}
	}
	return nil
}

func (s Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func normalizePriority(priority domain.TeamTaskPriority) (domain.TeamTaskPriority, error) {
	if priority == "" {
		return domain.TeamTaskPriorityNormal, nil
	}
	switch priority {
	case domain.TeamTaskPriorityLow, domain.TeamTaskPriorityNormal, domain.TeamTaskPriorityHigh, domain.TeamTaskPriorityUrgent:
		return priority, nil
	default:
		return "", errors.New("任务优先级无效")
	}
}

func normalizeIDs(values []domain.ID) []domain.ID {
	seen := map[domain.ID]bool{}
	out := make([]domain.ID, 0, len(values))
	for _, value := range values {
		if value != "" && !seen[value] {
			seen[value], out = true, append(out, value)
		}
	}
	return out
}

func sameIDSet(left, right []domain.ID) bool {
	if len(left) != len(right) {
		return false
	}
	seen := make(map[domain.ID]bool, len(left))
	for _, value := range left {
		seen[value] = true
	}
	for _, value := range right {
		if !seen[value] {
			return false
		}
	}
	return true
}

func taskDefinitionEditable(status domain.TeamTaskStatus) bool {
	return status == domain.TeamTaskStatusUnclaimed || status == domain.TeamTaskStatusInProgress || status == domain.TeamTaskStatusBlocked
}

func sameTime(left, right *time.Time) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return left.Equal(*right)
}

func normalizeStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" && !seen[value] {
			seen[value], out = true, append(out, value)
		}
	}
	return out
}

func taskActorParticipates(task domain.TeamTask, actor domain.ID) bool {
	if actor == "" {
		return false
	}
	if task.AssigneeEmployeeID == actor {
		return true
	}
	for _, id := range task.CollaboratorEmployeeIDs {
		if id == actor {
			return true
		}
	}
	return false
}

func cloneTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	cloned := value.UTC()
	return &cloned
}
