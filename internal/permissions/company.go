package permissions

import (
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
		return sameEmployeeTeam(source, target) || target.Role == domain.EmployeeRoleTeamLeader || target.Role == domain.EmployeeRoleExecutiveAssistant
	default:
		return sameEmployeeTeam(source, target)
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
		return target.Role == domain.EmployeeRoleTeamLeader
	case domain.EmployeeRoleTeamLeader:
		return sameEmployeeTeam(source, target) || target.Role == domain.EmployeeRoleTeamLeader || target.Role == domain.EmployeeRoleExecutiveAssistant
	default:
		return sameEmployeeTeam(source, target)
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

// CanRecruitInTeam 判断员工是否可以查看可招聘岗位并执行招聘。
func (CompanyRolePolicy) CanRecruitInTeam(source domain.Employee) bool {
	return source.ID != "" && source.Role == domain.EmployeeRoleTeamLeader
}

func sameEmployeeTeam(left domain.Employee, right domain.Employee) bool {
	return strings.TrimSpace(left.TeamID) != "" && left.TeamID == right.TeamID
}
