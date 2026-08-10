package employees

import (
	"context"
	"fmt"
	"strings"
	"time"

	"nocode_go/internal/agentmanager"
	"nocode_go/internal/domain"
	"nocode_go/internal/roletools"
	"nocode_go/internal/store"
)

const (
	// ChairmanEmployeeID 是董事长固定工号。
	ChairmanEmployeeID domain.ID = "0000"
	employeeIDLimit              = 9999
)

// BindConversationParticipants 为会话参与者创建公司员工档案，并把工号写回参与者。
func BindConversationParticipants(ctx context.Context, st store.Store, conversation domain.Conversation, now time.Time) (domain.Conversation, error) {
	for index := range conversation.Participants {
		participant := &conversation.Participants[index]
		if strings.TrimSpace(participant.EmployeeID) != "" {
			continue
		}
		config, err := agentmanager.New(st).FindEnabled(ctx, participant.Type)
		if err != nil {
			return conversation, err
		}
		employee := NewEmployee(conversation, *participant, config, now)
		assigned, err := AssignEmployeeID(ctx, st, employee)
		if err != nil {
			return conversation, err
		}
		employee = assigned
		participant.EmployeeID = string(employee.ID)
		participant.Role = employee.Role
		if err := st.CreateEmployee(ctx, employee); err != nil {
			return conversation, err
		}
	}
	return conversation, nil
}

// NewEmployee 从会话参与者和岗位模板生成拥有独立运行配置的员工档案。
func NewEmployee(conversation domain.Conversation, participant domain.ConversationAgent, config domain.AgentConfig, now time.Time) domain.Employee {
	role := EmployeeRole(conversation, participant)
	runtimeConfig := domain.RuntimeConfigFromAgentConfig(config)
	runtimeConfig.Toolbox = roletools.EditableToolbox(runtimeConfig.Toolbox, role)
	return domain.Employee{
		AgentType:      participant.Type,
		RuntimeConfig:  &runtimeConfig,
		ParticipantID:  participant.ID,
		ConversationID: conversation.ID,
		WorkspacePath:  conversation.WorkspacePath,
		TeamID:         conversation.TeamID,
		TeamName:       conversation.Team.Name,
		Name:           participant.Name,
		Title:          EmployeeTitle(role, participant),
		Role:           role,
		Status:         domain.EmployeeStatusActive,
		Appearance:     participant.Appearance,
		Gender:         employeeGender(participant),
		Description:    participant.Description,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
}

func employeeGender(participant domain.ConversationAgent) domain.EmployeeGender {
	if gender := domain.NormalizeEmployeeGender(participant.Gender); gender != "" {
		return gender
	}
	return domain.EmployeeGenderFromAppearance(participant.Appearance)
}

// AssignEmployeeID 为员工档案分配公司内短工号。
func AssignEmployeeID(ctx context.Context, st store.Store, employee domain.Employee) (domain.Employee, error) {
	if strings.TrimSpace(string(employee.ID)) != "" {
		return employee, nil
	}
	id, err := NextEmployeeID(ctx, st, employee.Role)
	if err != nil {
		return employee, err
	}
	employee.ID = id
	return employee, nil
}

// NextEmployeeID 返回下一个可用的四位员工工号。
func NextEmployeeID(ctx context.Context, st store.Store, role domain.EmployeeRole) (domain.ID, error) {
	employees, err := st.ListEmployees(ctx)
	if err != nil {
		return "", err
	}
	return NextEmployeeIDFromUsed(role, UsedEmployeeIDs(employees))
}

// UsedEmployeeIDs 汇总已有员工工号。
func UsedEmployeeIDs(employees []domain.Employee) map[domain.ID]bool {
	used := make(map[domain.ID]bool, len(employees))
	for _, employee := range employees {
		if strings.TrimSpace(string(employee.ID)) == "" {
			continue
		}
		used[employee.ID] = true
	}
	return used
}

// NextEmployeeIDFromUsed 从已占用工号集合里挑选下一个可用四位工号。
func NextEmployeeIDFromUsed(role domain.EmployeeRole, used map[domain.ID]bool) (domain.ID, error) {
	if role == domain.EmployeeRoleChairman {
		if !used[ChairmanEmployeeID] {
			return ChairmanEmployeeID, nil
		}
		return "", fmt.Errorf("董事长工号 %s 已存在", ChairmanEmployeeID)
	}
	for index := 1; index <= employeeIDLimit; index++ {
		id := domain.ID(fmt.Sprintf("%04d", index))
		if !used[id] {
			return id, nil
		}
	}
	return "", fmt.Errorf("员工工号已用尽")
}

// EmployeeRole 根据会话和参与者身份决定员工权限角色。
func EmployeeRole(conversation domain.Conversation, participant domain.ConversationAgent) domain.EmployeeRole {
	if conversation.Kind == domain.ConversationKindCompany {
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
