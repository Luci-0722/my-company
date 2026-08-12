package store

import (
	"context"
	"sort"

	"nocode_go/internal/domain"
)

func teamTaskPlanKey(taskID domain.ID, employeeID domain.ID) string {
	return string(taskID) + "\x00" + string(employeeID)
}

// GetTeamTaskAgentPlan 读取一名员工在任务下的计划。
func (s *MemoryStore) GetTeamTaskAgentPlan(ctx context.Context, taskID domain.ID, employeeID domain.ID) (domain.TeamTaskAgentPlan, error) {
	if err := ctx.Err(); err != nil {
		return domain.TeamTaskAgentPlan{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	plan, exists := s.teamTaskPlans[teamTaskPlanKey(taskID, employeeID)]
	if !exists {
		return domain.TeamTaskAgentPlan{}, ErrNotFound
	}
	return plan, nil
}

// ListTeamTaskAgentPlans 读取任务下所有员工计划。
func (s *MemoryStore) ListTeamTaskAgentPlans(ctx context.Context, taskID domain.ID) ([]domain.TeamTaskAgentPlan, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	plans := make([]domain.TeamTaskAgentPlan, 0)
	for _, plan := range s.teamTaskPlans {
		if plan.TaskID == taskID {
			plans = append(plans, plan)
		}
	}
	sort.Slice(plans, func(i, j int) bool { return plans[i].EmployeeID < plans[j].EmployeeID })
	return plans, nil
}

// SaveTeamTaskAgentPlan 按计划自身的期望版本创建或更新计划。
func (s *MemoryStore) SaveTeamTaskAgentPlan(ctx context.Context, plan domain.TeamTaskAgentPlan, expectedRevision int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := teamTaskPlanKey(plan.TaskID, plan.EmployeeID)
	current, exists := s.teamTaskPlans[key]
	if (!exists && expectedRevision != 0) || (exists && current.Revision != expectedRevision) {
		return ErrConflict
	}
	s.teamTaskPlans[key] = plan
	return nil
}
