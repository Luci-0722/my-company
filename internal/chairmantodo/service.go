package chairmantodo

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

// Service 统一管理董事长待办的校验、默认值和持久化。
type Service struct {
	Store store.Store
	Now   func() time.Time
}

// CreateInput 描述创建董事长待办所需字段。
type CreateInput struct {
	Title                 string
	Detail                string
	Status                domain.ChairmanTodoStatus
	Priority              domain.ChairmanTodoPriority
	AssigneeEmployeeID    domain.ID
	RelatedConversationID domain.ID
	RelatedEmployeeID     domain.ID
	Tags                  []string
	Source                domain.ChairmanTodoSource
	SourceAgentID         domain.ID
	SourceEmployeeID      domain.ID
	DueAt                 *time.Time
}

// UpdateInput 描述可更新的董事长待办字段。
type UpdateInput struct {
	Title                 *string
	Detail                *string
	Status                *domain.ChairmanTodoStatus
	Priority              *domain.ChairmanTodoPriority
	AssigneeEmployeeID    *domain.ID
	RelatedConversationID *domain.ID
	RelatedEmployeeID     *domain.ID
	Tags                  *[]string
	DueAt                 *time.Time
}

// List 返回匹配条件的董事长待办。
func (s Service) List(ctx context.Context, filter domain.ChairmanTodoFilter) ([]domain.ChairmanTodo, error) {
	if s.Store == nil {
		return nil, errors.New("待办存储不可用")
	}
	return s.Store.ListChairmanTodos(ctx, filter)
}

// Create 创建董事长待办。
func (s Service) Create(ctx context.Context, input CreateInput) (domain.ChairmanTodo, error) {
	if s.Store == nil {
		return domain.ChairmanTodo{}, errors.New("待办存储不可用")
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return domain.ChairmanTodo{}, errors.New("待办标题不能为空")
	}
	status, err := normalizeStatus(input.Status, domain.ChairmanTodoStatusPending)
	if err != nil {
		return domain.ChairmanTodo{}, err
	}
	priority, err := normalizePriority(input.Priority)
	if err != nil {
		return domain.ChairmanTodo{}, err
	}
	source, err := normalizeSource(input.Source)
	if err != nil {
		return domain.ChairmanTodo{}, err
	}
	now := s.now()
	todo := domain.ChairmanTodo{
		ID:                    domain.NewID("todo"),
		Title:                 title,
		Detail:                strings.TrimSpace(input.Detail),
		Status:                status,
		Priority:              priority,
		AssigneeEmployeeID:    input.AssigneeEmployeeID,
		RelatedConversationID: input.RelatedConversationID,
		RelatedEmployeeID:     input.RelatedEmployeeID,
		Tags:                  normalizeTags(input.Tags),
		Source:                source,
		SourceAgentID:         input.SourceAgentID,
		SourceEmployeeID:      input.SourceEmployeeID,
		DueAt:                 cloneTime(input.DueAt),
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	applyStatusTimes(&todo, now)
	if err := s.Store.CreateChairmanTodo(ctx, todo); err != nil {
		return domain.ChairmanTodo{}, err
	}
	return todo, nil
}

// Update 更新董事长待办。
func (s Service) Update(ctx context.Context, id domain.ID, input UpdateInput) (domain.ChairmanTodo, error) {
	if s.Store == nil {
		return domain.ChairmanTodo{}, errors.New("待办存储不可用")
	}
	todo, err := s.Store.GetChairmanTodo(ctx, id)
	if err != nil {
		return domain.ChairmanTodo{}, err
	}
	if input.Title != nil {
		title := strings.TrimSpace(*input.Title)
		if title == "" {
			return domain.ChairmanTodo{}, errors.New("待办标题不能为空")
		}
		todo.Title = title
	}
	if input.Detail != nil {
		todo.Detail = strings.TrimSpace(*input.Detail)
	}
	if input.Status != nil {
		status, err := normalizeStatus(*input.Status, domain.ChairmanTodoStatusPending)
		if err != nil {
			return domain.ChairmanTodo{}, err
		}
		todo.Status = status
	}
	if input.Priority != nil {
		priority, err := normalizePriority(*input.Priority)
		if err != nil {
			return domain.ChairmanTodo{}, err
		}
		todo.Priority = priority
	}
	if input.AssigneeEmployeeID != nil {
		todo.AssigneeEmployeeID = *input.AssigneeEmployeeID
	}
	if input.RelatedConversationID != nil {
		todo.RelatedConversationID = *input.RelatedConversationID
	}
	if input.RelatedEmployeeID != nil {
		todo.RelatedEmployeeID = *input.RelatedEmployeeID
	}
	if input.Tags != nil {
		todo.Tags = normalizeTags(*input.Tags)
	}
	if input.DueAt != nil {
		todo.DueAt = cloneTime(input.DueAt)
	}
	now := s.now()
	todo.UpdatedAt = now
	applyStatusTimes(&todo, now)
	if err := s.Store.UpdateChairmanTodo(ctx, todo); err != nil {
		return domain.ChairmanTodo{}, err
	}
	return todo, nil
}

// Archive 归档董事长待办。
func (s Service) Archive(ctx context.Context, id domain.ID) (domain.ChairmanTodo, error) {
	status := domain.ChairmanTodoStatusArchived
	return s.Update(ctx, id, UpdateInput{Status: &status})
}

func (s Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func normalizeStatus(status domain.ChairmanTodoStatus, fallback domain.ChairmanTodoStatus) (domain.ChairmanTodoStatus, error) {
	if strings.TrimSpace(string(status)) == "" {
		return fallback, nil
	}
	switch status {
	case domain.ChairmanTodoStatusPending, domain.ChairmanTodoStatusInProgress, domain.ChairmanTodoStatusBlocked, domain.ChairmanTodoStatusCompleted, domain.ChairmanTodoStatusArchived:
		return status, nil
	default:
		return "", fmt.Errorf("待办状态无效: %s", status)
	}
}

func normalizePriority(priority domain.ChairmanTodoPriority) (domain.ChairmanTodoPriority, error) {
	if strings.TrimSpace(string(priority)) == "" {
		return domain.ChairmanTodoPriorityNormal, nil
	}
	switch priority {
	case domain.ChairmanTodoPriorityLow, domain.ChairmanTodoPriorityNormal, domain.ChairmanTodoPriorityHigh, domain.ChairmanTodoPriorityUrgent:
		return priority, nil
	default:
		return "", fmt.Errorf("待办优先级无效: %s", priority)
	}
}

func normalizeSource(source domain.ChairmanTodoSource) (domain.ChairmanTodoSource, error) {
	if strings.TrimSpace(string(source)) == "" {
		return domain.ChairmanTodoSourceUser, nil
	}
	switch source {
	case domain.ChairmanTodoSourceUser, domain.ChairmanTodoSourceTool:
		return source, nil
	default:
		return "", fmt.Errorf("待办来源无效: %s", source)
	}
}

func normalizeTags(tags []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" || seen[tag] {
			continue
		}
		seen[tag] = true
		out = append(out, tag)
	}
	return out
}

func cloneTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	cloned := value.UTC()
	return &cloned
}

func applyStatusTimes(todo *domain.ChairmanTodo, now time.Time) {
	if todo.Status == domain.ChairmanTodoStatusCompleted && todo.CompletedAt == nil {
		todo.CompletedAt = &now
	}
	if todo.Status != domain.ChairmanTodoStatusCompleted {
		todo.CompletedAt = nil
	}
	if todo.Status == domain.ChairmanTodoStatusArchived && todo.ArchivedAt == nil {
		todo.ArchivedAt = &now
	}
	if todo.Status != domain.ChairmanTodoStatusArchived {
		todo.ArchivedAt = nil
	}
}
