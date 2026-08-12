package store

import (
	"context"
	"path/filepath"
	"sort"

	"nocode_go/internal/domain"
)

// GetTeamTaskAgentPlan 读取一名员工在任务下的计划。
func (s *JSONFileStore) GetTeamTaskAgentPlan(ctx context.Context, taskID domain.ID, employeeID domain.ID) (domain.TeamTaskAgentPlan, error) {
	if err := ctx.Err(); err != nil {
		return domain.TeamTaskAgentPlan{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	plan, exists := s.state.TeamTaskPlans[teamTaskPlanKey(taskID, employeeID)]
	if !exists {
		return domain.TeamTaskAgentPlan{}, ErrNotFound
	}
	return plan, nil
}

// ListTeamTaskAgentPlans 读取任务下所有员工计划。
func (s *JSONFileStore) ListTeamTaskAgentPlans(ctx context.Context, taskID domain.ID) ([]domain.TeamTaskAgentPlan, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	plans := make([]domain.TeamTaskAgentPlan, 0)
	for _, plan := range s.state.TeamTaskPlans {
		if plan.TaskID == taskID {
			plans = append(plans, plan)
		}
	}
	sort.Slice(plans, func(i, j int) bool { return plans[i].EmployeeID < plans[j].EmployeeID })
	return plans, nil
}

// SaveTeamTaskAgentPlan 按计划自身的期望版本创建或更新计划。
func (s *JSONFileStore) SaveTeamTaskAgentPlan(ctx context.Context, plan domain.TeamTaskAgentPlan, expectedRevision int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := teamTaskPlanKey(plan.TaskID, plan.EmployeeID)
	current, exists := s.state.TeamTaskPlans[key]
	if (!exists && expectedRevision != 0) || (exists && current.Revision != expectedRevision) {
		return ErrConflict
	}
	s.state.TeamTaskPlans[key] = plan
	return s.saveTeamTaskAgentPlansLocked()
}

func (s *JSONFileStore) loadTeamTaskAgentPlans() error {
	if s.path == "" {
		return nil
	}
	var plans []domain.TeamTaskAgentPlan
	if err := readOptionalJSON(filepath.Join(s.path, teamTaskPlansFile), &plans); err != nil {
		return err
	}
	for _, plan := range plans {
		if plan.TaskID != "" && plan.EmployeeID != "" {
			s.state.TeamTaskPlans[teamTaskPlanKey(plan.TaskID, plan.EmployeeID)] = plan
		}
	}
	return nil
}

func (s *JSONFileStore) saveTeamTaskAgentPlansLocked() error {
	if s.path == "" {
		return nil
	}
	plans := make([]domain.TeamTaskAgentPlan, 0, len(s.state.TeamTaskPlans))
	for _, plan := range s.state.TeamTaskPlans {
		plans = append(plans, plan)
	}
	sort.Slice(plans, func(i, j int) bool {
		if plans[i].TaskID != plans[j].TaskID {
			return plans[i].TaskID < plans[j].TaskID
		}
		return plans[i].EmployeeID < plans[j].EmployeeID
	})
	return writeJSON(filepath.Join(s.path, teamTaskPlansFile), plans)
}
