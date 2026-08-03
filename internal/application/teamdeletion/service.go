package teamdeletion

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

var (
	// ErrTeamIDRequired 表示删除团队时没有提供团队编号。
	ErrTeamIDRequired = errors.New("请输入团队编号")
	// ErrProtectedConversation 表示请求删除董事长办公室或其他非普通团队会话。
	ErrProtectedConversation = errors.New("不能删除董事长办公室")
)

// DeleteByTeamID 按团队编号永久删除普通团队及其历史数据。
func DeleteByTeamID(ctx context.Context, st store.Store, teamID string, now time.Time) (domain.Conversation, error) {
	conversation, err := FindByTeamID(ctx, st, teamID)
	if err != nil {
		return domain.Conversation{}, err
	}
	return deleteConversation(ctx, st, conversation, now)
}

// FindByTeamID 返回团队编号对应的普通团队会话。
func FindByTeamID(ctx context.Context, st store.Store, teamID string) (domain.Conversation, error) {
	if st == nil {
		return domain.Conversation{}, fmt.Errorf("缺少团队存储")
	}
	teamID = strings.TrimSpace(teamID)
	if teamID == "" {
		return domain.Conversation{}, ErrTeamIDRequired
	}
	conversations, err := st.ListConversations(ctx)
	if err != nil {
		return domain.Conversation{}, err
	}
	for _, conversation := range conversations {
		if !strings.EqualFold(strings.TrimSpace(conversation.TeamID), teamID) {
			continue
		}
		if conversation.Kind != domain.ConversationKindTeam {
			return domain.Conversation{}, ErrProtectedConversation
		}
		return conversation, nil
	}
	return domain.Conversation{}, fmt.Errorf("%w: 找不到团队 %s", store.ErrNotFound, teamID)
}

// DeleteByConversationID 按会话 ID 永久删除普通团队及其历史数据。
func DeleteByConversationID(ctx context.Context, st store.Store, conversationID domain.ID, now time.Time) (domain.Conversation, error) {
	if st == nil {
		return domain.Conversation{}, fmt.Errorf("缺少团队存储")
	}
	conversation, err := st.GetConversation(ctx, conversationID)
	if err != nil {
		return domain.Conversation{}, err
	}
	if conversation.Kind != domain.ConversationKindTeam {
		return domain.Conversation{}, ErrProtectedConversation
	}
	return deleteConversation(ctx, st, conversation, now)
}

func deleteConversation(ctx context.Context, st store.Store, conversation domain.Conversation, now time.Time) (domain.Conversation, error) {
	now = now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	employees, err := st.ListEmployees(ctx)
	if err != nil {
		return domain.Conversation{}, err
	}
	updated := make([]domain.Employee, 0, len(employees))
	for _, employee := range employees {
		if !employeeBelongsToTeam(employee, conversation) || employee.Status == domain.EmployeeStatusInactive {
			continue
		}
		original := employee
		employee.Status = domain.EmployeeStatusInactive
		employee.UpdatedAt = now
		if err := st.UpdateEmployee(ctx, employee); err != nil {
			rollbackErr := rollbackEmployees(context.WithoutCancel(ctx), st, updated)
			if rollbackErr != nil {
				return domain.Conversation{}, errors.Join(err, rollbackErr)
			}
			return domain.Conversation{}, err
		}
		updated = append(updated, original)
	}
	if err := st.DeleteConversation(ctx, conversation.ID); err != nil {
		rollbackErr := rollbackEmployees(context.WithoutCancel(ctx), st, updated)
		if rollbackErr != nil {
			return domain.Conversation{}, errors.Join(err, rollbackErr)
		}
		return domain.Conversation{}, err
	}
	return conversation, nil
}

func employeeBelongsToTeam(employee domain.Employee, conversation domain.Conversation) bool {
	if employee.ConversationID == conversation.ID {
		return true
	}
	teamID := strings.TrimSpace(conversation.TeamID)
	return teamID != "" && strings.EqualFold(strings.TrimSpace(employee.TeamID), teamID)
}

func rollbackEmployees(ctx context.Context, st store.Store, employees []domain.Employee) error {
	var rollbackErr error
	for index := len(employees) - 1; index >= 0; index-- {
		if err := st.UpdateEmployee(ctx, employees[index]); err != nil {
			rollbackErr = errors.Join(rollbackErr, err)
		}
	}
	return rollbackErr
}
