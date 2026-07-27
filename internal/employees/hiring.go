package employees

import (
	"context"
	"fmt"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
	"nocode_go/internal/teammanager"
)

// HireInput 描述一次由用户界面或主管发起的员工入职。
type HireInput struct {
	Config           domain.AgentConfig
	SourceTemplateID string
	Name             string
	Title            string
	Description      string
	Personality      string
	Gender           domain.EmployeeGender
	Appearance       string
	Now              time.Time
	// Validate 在会话写锁内执行，用于主管招聘权限和人数上限校验。
	Validate func(domain.Conversation) error
}

// HireEmployee 把一份已经确定的岗位配置冻结为员工个人配置并加入团队。
func HireEmployee(ctx context.Context, st store.Store, conversationID domain.ID, input HireInput) (domain.ConversationAgent, domain.Employee, domain.Conversation, error) {
	if st == nil {
		return domain.ConversationAgent{}, domain.Employee{}, domain.Conversation{}, fmt.Errorf("缺少员工存储")
	}
	if strings.TrimSpace(input.Config.ID) == "" {
		return domain.ConversationAgent{}, domain.Employee{}, domain.Conversation{}, fmt.Errorf("员工运行配置 ID 不能为空")
	}
	now := input.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	existingEmployees, err := st.ListEmployees(ctx)
	if err != nil {
		return domain.ConversationAgent{}, domain.Employee{}, domain.Conversation{}, err
	}
	var participant domain.ConversationAgent
	var employee domain.Employee
	err = st.UpdateConversationParticipants(ctx, conversationID, func(conversation domain.Conversation) (domain.Conversation, error) {
		if conversation.Kind == domain.ConversationKindCompany {
			return conversation, fmt.Errorf("董事长办公室不能添加普通员工")
		}
		if input.Validate != nil {
			if err := input.Validate(conversation); err != nil {
				return conversation, err
			}
		}
		participant = teammanager.NewParticipant(input.Config, conversation.Participants, now)
		if name := strings.TrimSpace(input.Name); name != "" {
			for _, existing := range conversation.Participants {
				if strings.EqualFold(strings.TrimSpace(existing.Name), name) {
					return conversation, fmt.Errorf("团队中已存在员工：%s", name)
				}
			}
			participant.Name = name
		}
		if title := strings.TrimSpace(input.Title); title != "" {
			participant.Title = title
		}
		if description := strings.TrimSpace(input.Description); description != "" {
			participant.Description = description
		}
		if gender := domain.NormalizeEmployeeGender(input.Gender); gender != "" {
			participant.Gender = gender
		}
		if appearance := strings.TrimSpace(input.Appearance); appearance != "" {
			participant.Appearance = appearance
		}
		if len(conversation.Participants) == 0 {
			participant.IsLeader = true
			conversation.Team.LeaderAgentType = participant.Type
		}
		if strings.TrimSpace(input.SourceTemplateID) != "" && !teamHasAgentType(conversation.Team.AgentTypes, input.SourceTemplateID) {
			conversation.Team.AgentTypes = append(conversation.Team.AgentTypes, domain.TeamAgentConfig{Type: input.SourceTemplateID})
		}
		employee = NewEmployee(conversation, participant, input.Config, now)
		employee.AgentType = strings.TrimSpace(input.SourceTemplateID)
		employee.Personality = strings.TrimSpace(input.Personality)
		usedEmployeeIDs := UsedEmployeeIDs(existingEmployees)
		for _, existing := range conversation.Participants {
			if strings.TrimSpace(existing.EmployeeID) != "" {
				usedEmployeeIDs[domain.ID(existing.EmployeeID)] = true
			}
		}
		employeeID, err := NextEmployeeIDFromUsed(employee.Role, usedEmployeeIDs)
		if err != nil {
			return conversation, err
		}
		employee.ID = employeeID
		participant.EmployeeID = string(employeeID)
		participant.Role = employee.Role
		conversation.Participants = append(conversation.Participants, participant)
		conversation.UpdatedAt = now
		return conversation, nil
	})
	if err != nil {
		return domain.ConversationAgent{}, domain.Employee{}, domain.Conversation{}, err
	}
	if err := st.CreateEmployee(ctx, employee); err != nil {
		return domain.ConversationAgent{}, domain.Employee{}, domain.Conversation{}, err
	}
	conversation, err := st.GetConversation(ctx, conversationID)
	if err != nil {
		return domain.ConversationAgent{}, domain.Employee{}, domain.Conversation{}, err
	}
	return participant, employee, conversation, nil
}

func teamHasAgentType(items []domain.TeamAgentConfig, agentType string) bool {
	agentType = strings.TrimSpace(agentType)
	for _, item := range items {
		if strings.TrimSpace(item.Type) == agentType {
			return true
		}
	}
	return false
}
