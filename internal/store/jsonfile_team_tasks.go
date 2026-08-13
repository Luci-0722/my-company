package store

import (
	"context"
	"path/filepath"
	"sort"

	"nocode_go/internal/domain"
)

// CreateTeamTask 持久化一条团队任务。
func (s *JSONFileStore) CreateTeamTask(ctx context.Context, task domain.TeamTask) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.state.TeamTasks[task.ID]; exists {
		return ErrAlreadyExists
	}
	s.state.TeamTasks[task.ID] = task
	return s.saveTeamTasksLocked()
}

// GetTeamTask 根据 ID 读取团队任务。
func (s *JSONFileStore) GetTeamTask(ctx context.Context, id domain.ID) (domain.TeamTask, error) {
	if err := ctx.Err(); err != nil {
		return domain.TeamTask{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	task, exists := s.state.TeamTasks[id]
	if !exists {
		return domain.TeamTask{}, ErrNotFound
	}
	return task, nil
}

// ListTeamTasks 按条件读取团队任务。
func (s *JSONFileStore) ListTeamTasks(ctx context.Context, filter domain.TeamTaskFilter) ([]domain.TeamTask, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	tasks := make([]domain.TeamTask, 0, len(s.state.TeamTasks))
	for _, task := range s.state.TeamTasks {
		if teamTaskMatchesFilter(task, filter) {
			tasks = append(tasks, task)
		}
	}
	sort.Slice(tasks, func(i, j int) bool { return teamTaskLess(tasks[i], tasks[j]) })
	return tasks, nil
}

// UpdateTeamTask 按期望版本原子更新团队任务。
func (s *JSONFileStore) UpdateTeamTask(ctx context.Context, task domain.TeamTask, expectedRevision int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current, exists := s.state.TeamTasks[task.ID]
	if !exists {
		return ErrNotFound
	}
	if current.Revision != expectedRevision {
		return ErrConflict
	}
	s.state.TeamTasks[task.ID] = task
	return s.saveTeamTasksLocked()
}

// UpdateTeamTasks 按各自期望版本原子更新一组团队任务。
func (s *JSONFileStore) UpdateTeamTasks(ctx context.Context, updates []TeamTaskUpdate) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := make(map[domain.ID]domain.TeamTask, len(updates))
	for _, update := range updates {
		current, exists := s.state.TeamTasks[update.Task.ID]
		if !exists {
			return ErrNotFound
		}
		if current.Revision != update.ExpectedRevision {
			return ErrConflict
		}
		previous[update.Task.ID] = current
	}
	for _, update := range updates {
		s.state.TeamTasks[update.Task.ID] = update.Task
	}
	if err := s.saveTeamTasksLocked(); err != nil {
		for id, task := range previous {
			s.state.TeamTasks[id] = task
		}
		return err
	}
	return nil
}

// DeleteTeamTasksByConversation 删除团队会话下的全部任务。
func (s *JSONFileStore) DeleteTeamTasksByConversation(ctx context.Context, conversationID domain.ID) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, task := range s.state.TeamTasks {
		if task.ConversationID == conversationID {
			delete(s.state.TeamTasks, id)
			for key, plan := range s.state.TeamTaskPlans {
				if plan.TaskID == id {
					delete(s.state.TeamTaskPlans, key)
				}
			}
		}
	}
	if err := s.saveTeamTasksLocked(); err != nil {
		return err
	}
	return s.saveTeamTaskAgentPlansLocked()
}

func (s *JSONFileStore) loadTeamTasks() error {
	if s.path == "" {
		return nil
	}
	var tasks []domain.TeamTask
	if err := readOptionalJSON(filepath.Join(s.path, teamTasksFile), &tasks); err != nil {
		return err
	}
	for _, task := range tasks {
		if task.ID != "" {
			s.state.TeamTasks[task.ID] = task
		}
	}
	return nil
}

func (s *JSONFileStore) saveTeamTasksLocked() error {
	if s.path == "" {
		return nil
	}
	tasks := make([]domain.TeamTask, 0, len(s.state.TeamTasks))
	for _, task := range s.state.TeamTasks {
		tasks = append(tasks, task)
	}
	sort.Slice(tasks, func(i, j int) bool { return teamTaskLess(tasks[i], tasks[j]) })
	return writeJSON(filepath.Join(s.path, teamTasksFile), tasks)
}
