package permissions

import (
	"strconv"
	"strings"

	"nocode_go/internal/domain"
)

// CompanyPositionScope 描述员工调用岗位查询时允许看到的范围。
type CompanyPositionScope string

const (
	// CompanyPositionScopeNone 表示当前身份不能查询岗位。
	CompanyPositionScopeNone CompanyPositionScope = "none"
	// CompanyPositionScopeCompanyEmployees 表示可按全公司员工目录汇总岗位。
	CompanyPositionScopeCompanyEmployees CompanyPositionScope = "company_employees"
	// CompanyPositionScopeTeamRecruitable 表示只可查看当前团队配置的可招聘岗位。
	CompanyPositionScopeTeamRecruitable CompanyPositionScope = "team_recruitable"
	// CompanyPositionScopeTeamEmployees 表示只可按本团队员工目录汇总岗位。
	CompanyPositionScopeTeamEmployees CompanyPositionScope = "team_employees"
)

// CompanyRolePolicy 集中管理公司员工角色权限。
type CompanyRolePolicy struct{}

// RecruitDecision 是岗位招聘策略的判断结果。
type RecruitDecision struct {
	Allowed bool
	Reason  string
}

// CanViewEmployee 判断 source 是否可以在员工目录中看到 target。
func (CompanyRolePolicy) CanViewEmployee(source domain.Employee, target domain.Employee) bool {
	if source.ID == "" || target.ID == "" {
		return false
	}
	if source.ID == target.ID {
		return true
	}
	switch source.Role {
	case domain.EmployeeRoleChairman:
		return true
	case domain.EmployeeRoleExecutiveAssistant:
		return true
	case domain.EmployeeRoleTeamLeader:
		return sameEmployeeTeam(source, target) || target.Role == domain.EmployeeRoleExecutiveAssistant
	default:
		return sameEmployeeTeam(source, target) || target.Role == domain.EmployeeRoleExecutiveAssistant
	}
}

// CanSendMessage 判断 source 是否可以向 target 发送消息。
func (CompanyRolePolicy) CanSendMessage(source domain.Employee, target domain.Employee) bool {
	if source.ID == "" || target.ID == "" || source.ID == target.ID {
		return false
	}
	switch source.Role {
	case domain.EmployeeRoleChairman:
		return true
	case domain.EmployeeRoleExecutiveAssistant:
		return target.Role == domain.EmployeeRoleTeamLeader || target.Role == domain.EmployeeRoleEmployee
	case domain.EmployeeRoleTeamLeader:
		return sameEmployeeTeam(source, target) || target.Role == domain.EmployeeRoleExecutiveAssistant
	default:
		return sameEmployeeTeam(source, target) || target.Role == domain.EmployeeRoleExecutiveAssistant
	}
}

// CanManageReminderTarget 判断 source 是否可以为 target 创建或管理提醒。
func (CompanyRolePolicy) CanManageReminderTarget(source domain.Employee, target domain.Employee) bool {
	if source.ID == "" || target.ID == "" {
		return false
	}
	switch source.Role {
	case domain.EmployeeRoleChairman, domain.EmployeeRoleExecutiveAssistant:
		return true
	case domain.EmployeeRoleTeamLeader:
		return sameEmployeeTeam(source, target)
	case domain.EmployeeRoleEmployee:
		return source.ID == target.ID
	default:
		return false
	}
}

// PositionScope 返回 source 可以查询的岗位范围。
func (CompanyRolePolicy) PositionScope(source domain.Employee) CompanyPositionScope {
	switch source.Role {
	case domain.EmployeeRoleChairman, domain.EmployeeRoleExecutiveAssistant:
		return CompanyPositionScopeCompanyEmployees
	case domain.EmployeeRoleTeamLeader:
		return CompanyPositionScopeTeamRecruitable
	case domain.EmployeeRoleEmployee:
		return CompanyPositionScopeTeamEmployees
	default:
		return CompanyPositionScopeNone
	}
}

// CanRecruitInTeam 判断员工是否可以在当前团队招聘指定岗位。
func (CompanyRolePolicy) CanRecruitInTeam(source domain.Employee, team domain.ConversationTeam, participants []domain.ConversationAgent, positionType string) RecruitDecision {
	positionType = strings.TrimSpace(positionType)
	if source.ID == "" || source.Role != domain.EmployeeRoleTeamLeader {
		return RecruitDecision{Reason: "当前权限不能招聘员工"}
	}
	if positionType == "" {
		return RecruitDecision{Reason: "position_type is required"}
	}
	position, ok := findRecruitablePosition(team.AgentTypes, positionType)
	if !ok {
		return RecruitDecision{Reason: "岗位类型 " + positionType + " 不在团队 " + team.Name + " 的可招聘范围内"}
	}
	if position.MaxCount > 0 && countParticipantsByType(participants, positionType) >= position.MaxCount {
		return RecruitDecision{Reason: "岗位类型 " + positionType + " 已达到招聘数量上限 " + strconv.Itoa(position.MaxCount)}
	}
	return RecruitDecision{Allowed: true}
}

func sameEmployeeTeam(left domain.Employee, right domain.Employee) bool {
	return left.ConversationID != "" && left.ConversationID == right.ConversationID
}

func findRecruitablePosition(agentTypes []domain.TeamAgentConfig, positionType string) (domain.TeamAgentConfig, bool) {
	for _, item := range agentTypes {
		if strings.TrimSpace(item.Type) == positionType {
			return item, true
		}
	}
	return domain.TeamAgentConfig{}, false
}

func countParticipantsByType(participants []domain.ConversationAgent, positionType string) int {
	count := 0
	for _, participant := range participants {
		if participant.Type == positionType {
			count++
		}
	}
	return count
}
