package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"nocode_go/internal/domain"
)

// CreateTeamTask 持久化一条团队任务。
func (s *SQLiteStore) CreateTeamTask(ctx context.Context, task domain.TeamTask) error {
	value, err := marshalJSON(task)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO team_tasks(id, value_json, team_id, conversation_id, status, priority, assignee_employee_id, revision, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		task.ID, value, task.TeamID, task.ConversationID, task.Status, task.Priority, task.AssigneeEmployeeID, task.Revision, timeString(task.CreatedAt), timeString(task.UpdatedAt))
	return err
}

// GetTeamTask 根据 ID 读取团队任务。
func (s *SQLiteStore) GetTeamTask(ctx context.Context, id domain.ID) (domain.TeamTask, error) {
	var value string
	if err := s.db.QueryRowContext(ctx, `SELECT value_json FROM team_tasks WHERE id = ?`, id).Scan(&value); err != nil {
		return domain.TeamTask{}, sqliteNotFound(err)
	}
	var task domain.TeamTask
	if err := json.Unmarshal([]byte(value), &task); err != nil {
		return domain.TeamTask{}, err
	}
	return task, nil
}

// ListTeamTasks 按条件读取团队任务。
func (s *SQLiteStore) ListTeamTasks(ctx context.Context, filter domain.TeamTaskFilter) ([]domain.TeamTask, error) {
	query := `SELECT value_json FROM team_tasks`
	clauses := make([]string, 0, 5)
	args := make([]any, 0, 5)
	if !filter.IncludeArchived {
		clauses = append(clauses, `status NOT IN (?, ?)`)
		args = append(args, domain.TeamTaskStatusArchived, domain.TeamTaskStatusCancelled)
	}
	if filter.TeamID != "" {
		clauses, args = append(clauses, `team_id = ?`), append(args, filter.TeamID)
	}
	if filter.ConversationID != "" {
		clauses, args = append(clauses, `conversation_id = ?`), append(args, filter.ConversationID)
	}
	if filter.Status != "" {
		clauses, args = append(clauses, `status = ?`), append(args, filter.Status)
	}
	if filter.AssigneeEmployeeID != "" {
		clauses, args = append(clauses, `assignee_employee_id = ?`), append(args, filter.AssigneeEmployeeID)
	}
	if len(clauses) > 0 {
		query += ` WHERE ` + strings.Join(clauses, ` AND `)
	}
	query += ` ORDER BY CASE WHEN status = 'blocked' THEN 0 ELSE 1 END, CASE priority WHEN 'urgent' THEN 0 WHEN 'high' THEN 1 WHEN 'normal' THEN 2 ELSE 3 END, updated_at DESC, id`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tasks := make([]domain.TeamTask, 0)
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		var task domain.TeamTask
		if err := json.Unmarshal([]byte(value), &task); err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	return tasks, rows.Err()
}

// UpdateTeamTask 按期望版本原子更新团队任务。
func (s *SQLiteStore) UpdateTeamTask(ctx context.Context, task domain.TeamTask, expectedRevision int64) error {
	value, err := marshalJSON(task)
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `UPDATE team_tasks SET value_json = ?, team_id = ?, conversation_id = ?, status = ?, priority = ?, assignee_employee_id = ?, revision = ?, updated_at = ? WHERE id = ? AND revision = ?`,
		value, task.TeamID, task.ConversationID, task.Status, task.Priority, task.AssigneeEmployeeID, task.Revision, timeString(task.UpdatedAt), task.ID, expectedRevision)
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
	if err := s.db.QueryRowContext(ctx, `SELECT revision FROM team_tasks WHERE id = ?`, task.ID).Scan(&revision); err != nil {
		if err == sql.ErrNoRows {
			return ErrNotFound
		}
		return err
	}
	return ErrConflict
}

// UpdateTeamTasks 按各自期望版本在同一事务中更新一组团队任务。
func (s *SQLiteStore) UpdateTeamTasks(ctx context.Context, updates []TeamTaskUpdate) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, update := range updates {
		value, marshalErr := marshalJSON(update.Task)
		if marshalErr != nil {
			return marshalErr
		}
		result, updateErr := tx.ExecContext(ctx, `UPDATE team_tasks SET value_json = ?, team_id = ?, conversation_id = ?, status = ?, priority = ?, assignee_employee_id = ?, revision = ?, updated_at = ? WHERE id = ? AND revision = ?`,
			value, update.Task.TeamID, update.Task.ConversationID, update.Task.Status, update.Task.Priority, update.Task.AssigneeEmployeeID, update.Task.Revision, timeString(update.Task.UpdatedAt), update.Task.ID, update.ExpectedRevision)
		if updateErr != nil {
			return updateErr
		}
		affected, rowsErr := result.RowsAffected()
		if rowsErr != nil {
			return rowsErr
		}
		if affected == 0 {
			var revision int64
			if queryErr := tx.QueryRowContext(ctx, `SELECT revision FROM team_tasks WHERE id = ?`, update.Task.ID).Scan(&revision); queryErr != nil {
				if queryErr == sql.ErrNoRows {
					return ErrNotFound
				}
				return queryErr
			}
			return ErrConflict
		}
	}
	return tx.Commit()
}

// DeleteTeamTasksByConversation 删除团队会话下的全部任务。
func (s *SQLiteStore) DeleteTeamTasksByConversation(ctx context.Context, conversationID domain.ID) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM team_task_agent_plans WHERE task_id IN (SELECT id FROM team_tasks WHERE conversation_id = ?)`, conversationID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM team_tasks WHERE conversation_id = ?`, conversationID); err != nil {
		return err
	}
	return tx.Commit()
}
