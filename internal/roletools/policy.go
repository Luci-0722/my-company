// Package roletools 集中管理公司权限身份拥有的系统工具。
package roletools

import (
	"fmt"
	"strings"

	"nocode_go/internal/domain"
	"nocode_go/internal/toolcatalog"
)

// Policy 描述一个系统工具对公司权限身份的要求。
// AllowedRoles 为空表示普通工作工具；系统策略中的 RequiredRoles 表示对应身份无法关闭。
type Policy struct {
	Name          string
	RequiredRoles []domain.EmployeeRole
	AllowedRoles  []domain.EmployeeRole
}

var policies = []Policy{
	requiredFor("send_message", domain.EmployeeRoleEmployee, domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant),
	requiredFor("read_messages", domain.EmployeeRoleEmployee, domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant),
	requiredFor("list_positions", domain.EmployeeRoleEmployee, domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant),
	requiredFor("list_employees", domain.EmployeeRoleEmployee, domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant),
	requiredFor("read_employee", domain.EmployeeRoleEmployee, domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant),
	requiredFor("team_task_list", domain.EmployeeRoleEmployee, domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant),
	requiredFor("team_task_read", domain.EmployeeRoleEmployee, domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant),
	requiredAndAllowedFor("team_task_plan_update", []domain.EmployeeRole{domain.EmployeeRoleEmployee, domain.EmployeeRoleTeamLeader}),
	requiredAndAllowedFor("team_task_claim", []domain.EmployeeRole{domain.EmployeeRoleEmployee, domain.EmployeeRoleTeamLeader}),
	requiredAndAllowedFor("team_task_submit", []domain.EmployeeRole{domain.EmployeeRoleEmployee, domain.EmployeeRoleTeamLeader}),
	requiredAndAllowedFor("team_task_block", []domain.EmployeeRole{domain.EmployeeRoleEmployee, domain.EmployeeRoleTeamLeader}),
	requiredAndAllowedFor("recruit_employee", []domain.EmployeeRole{domain.EmployeeRoleTeamLeader}),
	requiredAndAllowedFor("team_task_manage_create", []domain.EmployeeRole{domain.EmployeeRoleTeamLeader}),
	requiredAndAllowedFor("team_task_update", []domain.EmployeeRole{domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant}),
	requiredAndAllowedFor("team_task_dependencies_update", []domain.EmployeeRole{domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant}),
	requiredAndAllowedFor("team_task_assign", []domain.EmployeeRole{domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant}),
	requiredAndAllowedFor("team_task_accept", []domain.EmployeeRole{domain.EmployeeRoleTeamLeader}),
	requiredAndAllowedFor("team_task_reject", []domain.EmployeeRole{domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant}),
	requiredAndAllowedFor("team_task_resume", []domain.EmployeeRole{domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant}),
	requiredAndAllowedFor("team_task_archive", []domain.EmployeeRole{domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant}),
	requiredAndAllowedFor("team_task_retry_dispatch", []domain.EmployeeRole{domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant}),
	requiredAndAllowedFor("team_task_collaborators_update", []domain.EmployeeRole{domain.EmployeeRoleTeamLeader}),
	requiredAndAllowedFor("team_task_cancel", []domain.EmployeeRole{domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant}),
	requiredAndAllowedFor("list_team_templates", []domain.EmployeeRole{domain.EmployeeRoleExecutiveAssistant}),
	requiredAndAllowedFor("list_teams", []domain.EmployeeRole{domain.EmployeeRoleExecutiveAssistant}),
	requiredAndAllowedFor("create_team", []domain.EmployeeRole{domain.EmployeeRoleExecutiveAssistant}),
	requiredAndAllowedFor("delete_team", []domain.EmployeeRole{domain.EmployeeRoleExecutiveAssistant}),
	requiredFor("register_reminder", domain.EmployeeRoleEmployee, domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant),
	requiredFor("list_reminders", domain.EmployeeRoleEmployee, domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant),
	requiredFor("cancel_reminder", domain.EmployeeRoleEmployee, domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant),
	requiredFor("pause_reminder", domain.EmployeeRoleEmployee, domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant),
	requiredFor("resume_reminder", domain.EmployeeRoleEmployee, domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant),
	requiredFor("archive_reminder", domain.EmployeeRoleEmployee, domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant),
	requiredFor("memory_list", domain.EmployeeRoleEmployee, domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant),
	requiredFor("memory_read", domain.EmployeeRoleEmployee, domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant),
	requiredFor("memory_search", domain.EmployeeRoleEmployee, domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant),
	requiredAndAllowedFor("chairman_todo_list", []domain.EmployeeRole{domain.EmployeeRoleExecutiveAssistant}),
	requiredAndAllowedFor("chairman_todo_create", []domain.EmployeeRole{domain.EmployeeRoleExecutiveAssistant}),
	requiredAndAllowedFor("chairman_todo_update", []domain.EmployeeRole{domain.EmployeeRoleExecutiveAssistant}),
	requiredAndAllowedFor("chairman_todo_archive", []domain.EmployeeRole{domain.EmployeeRoleExecutiveAssistant}),
	requiredAndAllowedFor("company_team_task_create", []domain.EmployeeRole{domain.EmployeeRoleExecutiveAssistant}),
}

func requiredFor(name string, roles ...domain.EmployeeRole) Policy {
	return Policy{Name: name, RequiredRoles: roles, AllowedRoles: append([]domain.EmployeeRole(nil), roles...)}
}

func requiredAndAllowedFor(name string, roles []domain.EmployeeRole) Policy {
	return Policy{Name: name, RequiredRoles: roles, AllowedRoles: roles}
}

// Policies 返回系统工具策略的副本。
func Policies() []Policy {
	out := make([]Policy, 0, len(policies))
	for _, item := range policies {
		out = append(out, clonePolicy(item))
	}
	return out
}

// Lookup 返回指定工具的系统策略。
func Lookup(name string) (Policy, bool) {
	name = strings.TrimSpace(name)
	for _, item := range policies {
		if item.Name == name {
			return clonePolicy(item), true
		}
	}
	return Policy{}, false
}

// EffectiveToolbox 根据员工权限身份生成真正交给 Agent 的工具箱。
func EffectiveToolbox(toolbox domain.AgentToolboxConfig, role domain.EmployeeRole) domain.AgentToolboxConfig {
	if containsWildcard(toolbox.Tools) {
		disabled := make([]string, 0, len(toolbox.DisabledTools)+len(policies))
		seenDisabled := map[string]bool{}
		for _, raw := range toolbox.DisabledTools {
			name := strings.TrimSpace(raw)
			if name == "" || Required(role, name) || seenDisabled[name] {
				continue
			}
			seenDisabled[name] = true
			disabled = append(disabled, name)
		}
		for _, item := range policies {
			if Allowed(role, item.Name) || seenDisabled[item.Name] {
				continue
			}
			seenDisabled[item.Name] = true
			disabled = append(disabled, item.Name)
		}
		return domain.AgentToolboxConfig{
			Tools:              []string{"*"},
			DisabledTools:      disabled,
			Skills:             append([]string(nil), toolbox.Skills...),
			DisabledMCPServers: append([]string(nil), toolbox.DisabledMCPServers...),
		}
	}
	configured := expandedToolNames(toolbox)
	enabled := make(map[string]bool, len(configured)+len(policies))
	ordered := make([]string, 0, len(configured)+len(policies))
	for _, name := range configured {
		if !Allowed(role, name) || enabled[name] {
			continue
		}
		enabled[name] = true
		ordered = append(ordered, name)
	}
	for _, item := range policies {
		if !roleIn(role, item.RequiredRoles) || enabled[item.Name] {
			continue
		}
		enabled[item.Name] = true
		ordered = append(ordered, item.Name)
	}
	return domain.AgentToolboxConfig{
		Tools:              ordered,
		Skills:             append([]string(nil), toolbox.Skills...),
		DisabledMCPServers: append([]string(nil), toolbox.DisabledMCPServers...),
	}
}

// EditableToolbox 只保留当前身份允许用户调整的工作工具。
// 系统工具不会写入用户配置，Skills 和 MCP 不属于本版本的系统工具策略。
func EditableToolbox(toolbox domain.AgentToolboxConfig, role domain.EmployeeRole) domain.AgentToolboxConfig {
	if containsWildcard(toolbox.Tools) {
		disabled := make([]string, 0, len(toolbox.DisabledTools))
		seenDisabled := map[string]bool{}
		for _, raw := range toolbox.DisabledTools {
			name := strings.TrimSpace(raw)
			if name == "" || !Configurable(role, name) || seenDisabled[name] {
				continue
			}
			seenDisabled[name] = true
			disabled = append(disabled, name)
		}
		return domain.AgentToolboxConfig{
			Tools:              []string{"*"},
			DisabledTools:      disabled,
			Skills:             append([]string(nil), toolbox.Skills...),
			DisabledMCPServers: append([]string(nil), toolbox.DisabledMCPServers...),
		}
	}
	configured := expandedToolNames(toolbox)
	tools := make([]string, 0, len(configured))
	for _, name := range configured {
		if Configurable(role, name) {
			tools = append(tools, name)
		}
	}
	return domain.AgentToolboxConfig{
		Tools:              tools,
		Skills:             append([]string(nil), toolbox.Skills...),
		DisabledMCPServers: append([]string(nil), toolbox.DisabledMCPServers...),
	}
}

// Allowed 判断指定身份能否拥有工具；非系统排他工具默认允许配置。
func Allowed(role domain.EmployeeRole, name string) bool {
	policy, ok := Lookup(name)
	if !ok || len(policy.AllowedRoles) == 0 {
		return true
	}
	return roleIn(role, policy.AllowedRoles)
}

// Required 判断工具是否由当前身份固定提供。
func Required(role domain.EmployeeRole, name string) bool {
	policy, ok := Lookup(name)
	return ok && roleIn(role, policy.RequiredRoles)
}

// Configurable 判断员工能否修改工具开关。
func Configurable(role domain.EmployeeRole, name string) bool {
	return Allowed(role, name) && !Required(role, name)
}

// LockedToolNames 返回当前身份固定拥有的工具。
func LockedToolNames(role domain.EmployeeRole) []string {
	names := make([]string, 0, len(policies))
	for _, item := range policies {
		if roleIn(role, item.RequiredRoles) {
			names = append(names, item.Name)
		}
	}
	return names
}

// Validate 校验系统策略只引用存在的工具和已知员工身份。
func Validate() error {
	knownTools := map[string]bool{}
	for _, item := range toolcatalog.Tools() {
		knownTools[item.Name] = true
	}
	seen := map[string]bool{}
	for _, item := range policies {
		if !knownTools[item.Name] {
			return fmt.Errorf("系统工具策略引用了未知工具: %s", item.Name)
		}
		if seen[item.Name] {
			return fmt.Errorf("系统工具策略重复定义: %s", item.Name)
		}
		seen[item.Name] = true
		for _, role := range append(append([]domain.EmployeeRole(nil), item.RequiredRoles...), item.AllowedRoles...) {
			if !knownRole(role) {
				return fmt.Errorf("系统工具 %s 引用了未知身份: %s", item.Name, role)
			}
		}
		for _, role := range item.RequiredRoles {
			if len(item.AllowedRoles) > 0 && !roleIn(role, item.AllowedRoles) {
				return fmt.Errorf("系统工具 %s 的必需身份 %s 不在允许范围内", item.Name, role)
			}
		}
	}
	return nil
}

func clonePolicy(policy Policy) Policy {
	policy.RequiredRoles = append([]domain.EmployeeRole(nil), policy.RequiredRoles...)
	policy.AllowedRoles = append([]domain.EmployeeRole(nil), policy.AllowedRoles...)
	return policy
}

func roleIn(role domain.EmployeeRole, roles []domain.EmployeeRole) bool {
	for _, item := range roles {
		if item == role {
			return true
		}
	}
	return false
}

func knownRole(role domain.EmployeeRole) bool {
	switch role {
	case domain.EmployeeRoleEmployee, domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant:
		return true
	default:
		return false
	}
}

func expandedToolNames(toolbox domain.AgentToolboxConfig) []string {
	return toolcatalog.ExpandTools(toolcatalog.Toolbox{
		ToolGroups:    toolbox.ToolGroups,
		Tools:         toolbox.Tools,
		DisabledTools: toolbox.DisabledTools,
	})
}

func containsWildcard(names []string) bool {
	for _, name := range names {
		if strings.TrimSpace(name) == "*" {
			return true
		}
	}
	return false
}
