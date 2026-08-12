package teamtask

import (
	"context"
	"errors"
	"strings"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

var ErrPlanRevisionConflict = errors.New("计划已被当前 Agent 的其他运行更新，请刷新后重试")

// PlanTodoInput 描述一次全量计划快照中的待办项。
type PlanTodoInput struct {
	ID      domain.ID
	Content string
	Status  domain.TeamTaskPlanTodoStatus
	Note    string
}

// UpdatePlan 更新当前 Agent 在任务下的完整计划快照。
func (s Service) UpdatePlan(ctx context.Context, scope Scope, taskID domain.ID, expectedRevision int64, inputs []PlanTodoInput) (domain.TeamTaskAgentPlan, domain.TeamTaskProgress, error) {
	task, err := s.Get(ctx, scope, taskID)
	if err != nil {
		return domain.TeamTaskAgentPlan{}, domain.TeamTaskProgress{}, err
	}
	if scope.ActorEmployeeID == "" || !taskActorParticipates(task, scope.ActorEmployeeID) {
		return domain.TeamTaskAgentPlan{}, domain.TeamTaskProgress{}, errors.New("只有任务负责人或协作者可以维护自己的计划")
	}
	if task.Status == domain.TeamTaskStatusCompleted || task.Status == domain.TeamTaskStatusCancelled || task.Status == domain.TeamTaskStatusArchived {
		return domain.TeamTaskAgentPlan{}, domain.TeamTaskProgress{}, errors.New("已完成、已取消或已归档任务不能更新计划")
	}

	now := s.now()
	plan, err := s.Store.GetTeamTaskAgentPlan(ctx, taskID, scope.ActorEmployeeID)
	if errors.Is(err, store.ErrNotFound) {
		if expectedRevision != 0 {
			return domain.TeamTaskAgentPlan{}, domain.TeamTaskProgress{}, ErrPlanRevisionConflict
		}
		plan = domain.TeamTaskAgentPlan{TaskID: taskID, EmployeeID: scope.ActorEmployeeID, CreatedAt: now}
	} else if err != nil {
		return domain.TeamTaskAgentPlan{}, domain.TeamTaskProgress{}, err
	} else if plan.Revision != expectedRevision {
		return domain.TeamTaskAgentPlan{}, domain.TeamTaskProgress{}, ErrPlanRevisionConflict
	}

	existing := make(map[domain.ID]domain.TeamTaskPlanTodo, len(plan.Todos))
	for _, todo := range plan.Todos {
		existing[todo.ID] = todo
	}
	seen := make(map[domain.ID]bool, len(inputs))
	todos := make([]domain.TeamTaskPlanTodo, 0, len(inputs))
	inProgressCount := 0
	for index, input := range inputs {
		content := strings.TrimSpace(input.Content)
		if content == "" {
			return domain.TeamTaskAgentPlan{}, domain.TeamTaskProgress{}, errors.New("Todo 内容不能为空")
		}
		status := input.Status
		if status == "" {
			status = domain.TeamTaskPlanTodoPending
		}
		if !validPlanTodoStatus(status) {
			return domain.TeamTaskAgentPlan{}, domain.TeamTaskProgress{}, errors.New("Todo 状态必须是 pending、in_progress、completed 或 cancelled")
		}
		if status == domain.TeamTaskPlanTodoInProgress {
			inProgressCount++
			if inProgressCount > 1 {
				return domain.TeamTaskAgentPlan{}, domain.TeamTaskProgress{}, errors.New("一份 Agent 计划同时只能有一个进行中的 Todo")
			}
		}
		note := strings.TrimSpace(input.Note)
		if status == domain.TeamTaskPlanTodoCancelled && note == "" {
			return domain.TeamTaskAgentPlan{}, domain.TeamTaskProgress{}, errors.New("取消 Todo 时必须填写原因")
		}
		todo := domain.TeamTaskPlanTodo{ID: input.ID, Content: content, Status: status, Note: note, Order: index, CreatedAt: now, UpdatedAt: now}
		if input.ID == "" {
			todo.ID = domain.NewID("todo")
		} else {
			current, ok := existing[input.ID]
			if !ok || seen[input.ID] {
				return domain.TeamTaskAgentPlan{}, domain.TeamTaskProgress{}, errors.New("Todo ID 不属于当前计划或重复出现")
			}
			if (current.Status == domain.TeamTaskPlanTodoCompleted || current.Status == domain.TeamTaskPlanTodoCancelled) && current.Status != status {
				return domain.TeamTaskAgentPlan{}, domain.TeamTaskProgress{}, errors.New("已完成或已取消的 Todo 不能恢复到其他状态")
			}
			todo.CreatedAt = current.CreatedAt
		}
		seen[todo.ID] = true
		todos = append(todos, todo)
	}
	for id := range existing {
		if !seen[id] {
			return domain.TeamTaskAgentPlan{}, domain.TeamTaskProgress{}, errors.New("已有 Todo 不能从快照中删除，请改为 cancelled 并填写原因")
		}
	}
	plan.Todos, plan.Revision, plan.UpdatedAt = todos, expectedRevision+1, now
	if err := s.Store.SaveTeamTaskAgentPlan(ctx, plan, expectedRevision); err != nil {
		if errors.Is(err, store.ErrConflict) {
			return domain.TeamTaskAgentPlan{}, domain.TeamTaskProgress{}, ErrPlanRevisionConflict
		}
		return domain.TeamTaskAgentPlan{}, domain.TeamTaskProgress{}, err
	}
	progress, err := s.Progress(ctx, task)
	return plan, progress, err
}

// Plans 返回任务下所有 Agent 计划。
func (s Service) Plans(ctx context.Context, task domain.TeamTask) ([]domain.TeamTaskAgentPlan, error) {
	plans, err := s.Store.ListTeamTaskAgentPlans(ctx, task.ID)
	if err != nil {
		return nil, err
	}
	participants := taskParticipantSet(task)
	visible := make([]domain.TeamTaskAgentPlan, 0, len(plans))
	for _, plan := range plans {
		if participants[plan.EmployeeID] {
			visible = append(visible, plan)
		}
	}
	return visible, nil
}

// Progress 根据当前参与者计划实时计算任务总进度。
func (s Service) Progress(ctx context.Context, task domain.TeamTask) (domain.TeamTaskProgress, error) {
	plans, err := s.Plans(ctx, task)
	if err != nil {
		return domain.TeamTaskProgress{}, err
	}
	progress := domain.TeamTaskProgress{}
	for _, plan := range plans {
		for _, todo := range plan.Todos {
			if todo.Status == domain.TeamTaskPlanTodoCancelled {
				continue
			}
			progress.Total++
			if todo.Status == domain.TeamTaskPlanTodoCompleted {
				progress.Completed++
			}
		}
	}
	if progress.Total > 0 {
		progress.Percent = progress.Completed * 100 / progress.Total
	}
	return progress, nil
}

func validPlanTodoStatus(status domain.TeamTaskPlanTodoStatus) bool {
	switch status {
	case domain.TeamTaskPlanTodoPending, domain.TeamTaskPlanTodoInProgress, domain.TeamTaskPlanTodoCompleted, domain.TeamTaskPlanTodoCancelled:
		return true
	default:
		return false
	}
}

func taskParticipantSet(task domain.TeamTask) map[domain.ID]bool {
	participants := make(map[domain.ID]bool, len(task.CollaboratorEmployeeIDs)+1)
	if task.AssigneeEmployeeID != "" {
		participants[task.AssigneeEmployeeID] = true
	}
	for _, id := range task.CollaboratorEmployeeIDs {
		participants[id] = true
	}
	return participants
}
