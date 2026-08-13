package store

import (
	"context"
	"sort"

	"nocode_go/internal/domain"
)

// CreateTeamTask 持久化一条团队任务。
func (s *MemoryStore) CreateTeamTask(ctx context.Context, task domain.TeamTask) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.teamTasks[task.ID]; exists {
		return ErrAlreadyExists
	}
	s.teamTasks[task.ID] = task
	return nil
}

// GetTeamTask 根据 ID 读取团队任务。
func (s *MemoryStore) GetTeamTask(ctx context.Context, id domain.ID) (domain.TeamTask, error) {
	if err := ctx.Err(); err != nil {
		return domain.TeamTask{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	task, exists := s.teamTasks[id]
	if !exists {
		return domain.TeamTask{}, ErrNotFound
	}
	return task, nil
}

// ListTeamTasks 按条件读取团队任务。
func (s *MemoryStore) ListTeamTasks(ctx context.Context, filter domain.TeamTaskFilter) ([]domain.TeamTask, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	tasks := make([]domain.TeamTask, 0, len(s.teamTasks))
	for _, task := range s.teamTasks {
		if teamTaskMatchesFilter(task, filter) {
			tasks = append(tasks, task)
		}
	}
	sort.Slice(tasks, func(i, j int) bool { return teamTaskLess(tasks[i], tasks[j]) })
	return tasks, nil
}

// UpdateTeamTask 按期望版本原子更新团队任务。
func (s *MemoryStore) UpdateTeamTask(ctx context.Context, task domain.TeamTask, expectedRevision int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current, exists := s.teamTasks[task.ID]
	if !exists {
		return ErrNotFound
	}
	if current.Revision != expectedRevision {
		return ErrConflict
	}
	s.teamTasks[task.ID] = task
	return nil
}

// UpdateTeamTasks 按各自期望版本原子更新一组团队任务。
func (s *MemoryStore) UpdateTeamTasks(ctx context.Context, updates []TeamTaskUpdate) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, update := range updates {
		current, exists := s.teamTasks[update.Task.ID]
		if !exists {
			return ErrNotFound
		}
		if current.Revision != update.ExpectedRevision {
			return ErrConflict
		}
	}
	for _, update := range updates {
		s.teamTasks[update.Task.ID] = update.Task
	}
	return nil
}

// DeleteTeamTasksByConversation 删除团队会话下的全部任务。
func (s *MemoryStore) DeleteTeamTasksByConversation(ctx context.Context, conversationID domain.ID) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, task := range s.teamTasks {
		if task.ConversationID == conversationID {
			delete(s.teamTasks, id)
			for key, plan := range s.teamTaskPlans {
				if plan.TaskID == id {
					delete(s.teamTaskPlans, key)
				}
			}
		}
	}
	return nil
}
