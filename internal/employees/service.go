package employees

import (
	"context"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

// BindConversationParticipants 为会话参与者创建公司员工档案，并把工号写回参与者。
func BindConversationParticipants(ctx context.Context, st store.Store, conversation domain.Conversation, now time.Time) (domain.Conversation, error) {
	for index := range conversation.Participants {
		participant := &conversation.Participants[index]
		if strings.TrimSpace(participant.EmployeeID) != "" {
			continue
		}
		employee := NewEmployee(conversation, *participant, now)
		participant.EmployeeID = string(employee.ID)
		if err := st.CreateEmployee(ctx, employee); err != nil {
			return conversation, err
		}
	}
	return conversation, nil
}

// NewEmployee 从会话参与者生成公司员工档案。
func NewEmployee(conversation domain.Conversation, participant domain.ConversationAgent, now time.Time) domain.Employee {
	role := EmployeeRole(conversation, participant)
	return domain.Employee{
		ID:             domain.NewID("emp"),
		AgentType:      participant.Type,
		ParticipantID:  participant.ID,
		ConversationID: conversation.ID,
		WorkspacePath:  conversation.WorkspacePath,
		TeamID:         conversation.Team.ID,
		TeamName:       conversation.Team.Name,
		Name:           participant.Name,
		Title:          EmployeeTitle(role, participant),
		Role:           role,
		Status:         domain.EmployeeStatusActive,
		Appearance:     participant.Appearance,
		Description:    participant.Description,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
}

// EmployeeRole 根据会话和参与者身份决定员工权限角色。
func EmployeeRole(conversation domain.Conversation, participant domain.ConversationAgent) domain.EmployeeRole {
	if conversation.Kind == domain.ConversationKindCompany || participant.Type == "executive_assistant" {
		return domain.EmployeeRoleExecutiveAssistant
	}
	if participant.IsLeader {
		return domain.EmployeeRoleTeamLeader
	}
	return domain.EmployeeRoleEmployee
}

// EmployeeTitle 返回员工岗位，缺省时按权限角色给出兜底岗位。
func EmployeeTitle(role domain.EmployeeRole, participant domain.ConversationAgent) string {
	if title := strings.TrimSpace(participant.Title); title != "" {
		return title
	}
	switch role {
	case domain.EmployeeRoleTeamLeader:
		return "团队负责人"
	case domain.EmployeeRoleExecutiveAssistant:
		return "董事长助理"
	case domain.EmployeeRoleChairman:
		return "董事长"
	default:
		return "员工"
	}
}
