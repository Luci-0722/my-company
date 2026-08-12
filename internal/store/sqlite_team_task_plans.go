package store

import (
	"context"
	"database/sql"
	"encoding/json"

	"nocode_go/internal/domain"
)

// GetTeamTaskAgentPlan 读取一名员工在任务下的计划。
func (s *SQLiteStore) GetTeamTaskAgentPlan(ctx context.Context, taskID domain.ID, employeeID domain.ID) (domain.TeamTaskAgentPlan, error) {
	var value string
	if err := s.db.QueryRowContext(ctx, `SELECT value_json FROM team_task_agent_plans WHERE task_id = ? AND employee_id = ?`, taskID, employeeID).Scan(&value); err != nil {
		return domain.TeamTaskAgentPlan{}, sqliteNotFound(err)
	}
	var plan domain.TeamTaskAgentPlan
	if err := json.Unmarshal([]byte(value), &plan); err != nil {
		return domain.TeamTaskAgentPlan{}, err
	}
	return plan, nil
}

// ListTeamTaskAgentPlans 读取任务下所有员工计划。
func (s *SQLiteStore) ListTeamTaskAgentPlans(ctx context.Context, taskID domain.ID) ([]domain.TeamTaskAgentPlan, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT value_json FROM team_task_agent_plans WHERE task_id = ? ORDER BY employee_id`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	plans := make([]domain.TeamTaskAgentPlan, 0)
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		var plan domain.TeamTaskAgentPlan
		if err := json.Unmarshal([]byte(value), &plan); err != nil {
			return nil, err
		}
		plans = append(plans, plan)
	}
	return plans, rows.Err()
}

// SaveTeamTaskAgentPlan 按计划自身的期望版本创建或更新计划。
func (s *SQLiteStore) SaveTeamTaskAgentPlan(ctx context.Context, plan domain.TeamTaskAgentPlan, expectedRevision int64) error {
	value, err := marshalJSON(plan)
	if err != nil {
		return err
	}
	if expectedRevision == 0 {
		_, err = s.db.ExecContext(ctx, `INSERT INTO team_task_agent_plans(task_id, employee_id, value_json, revision, updated_at) VALUES (?, ?, ?, ?, ?)`,
			plan.TaskID, plan.EmployeeID, value, plan.Revision, timeString(plan.UpdatedAt))
		if err != nil {
			var revision int64
			if lookupErr := s.db.QueryRowContext(ctx, `SELECT revision FROM team_task_agent_plans WHERE task_id = ? AND employee_id = ?`, plan.TaskID, plan.EmployeeID).Scan(&revision); lookupErr == nil {
				return ErrConflict
			}
			return err
		}
		return nil
	}
	result, err := s.db.ExecContext(ctx, `UPDATE team_task_agent_plans SET value_json = ?, revision = ?, updated_at = ? WHERE task_id = ? AND employee_id = ? AND revision = ?`,
		value, plan.Revision, timeString(plan.UpdatedAt), plan.TaskID, plan.EmployeeID, expectedRevision)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected > 0 {
		return nil
	}
	var revision int64
	if err := s.db.QueryRowContext(ctx, `SELECT revision FROM team_task_agent_plans WHERE task_id = ? AND employee_id = ?`, plan.TaskID, plan.EmployeeID).Scan(&revision); err != nil {
		if err == sql.ErrNoRows {
			return ErrNotFound
		}
		return err
	}
	return ErrConflict
}
