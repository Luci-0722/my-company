package roletools

import (
	"testing"

	"nocode_go/internal/domain"
)

func TestPolicyCatalogIsValid(t *testing.T) {
	if err := Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestEffectiveToolboxAppliesEmployeePolicy(t *testing.T) {
	toolbox := domain.AgentToolboxConfig{
		Tools:              []string{"read", "recruit_employee", "company_team_task_create"},
		DisabledTools:      []string{"send_message", "team_task_claim"},
		Skills:             []string{"frontend-design"},
		DisabledMCPServers: []string{"github"},
	}
	effective := EffectiveToolbox(toolbox, domain.EmployeeRoleEmployee)
	assertContains(t, effective.Tools,
		"read", "send_message", "team_task_list", "team_task_read", "team_task_plan_update", "team_task_claim", "team_task_submit", "team_task_block",
		"register_reminder", "list_reminders", "cancel_reminder", "pause_reminder", "resume_reminder", "archive_reminder",
	)
	assertExcludes(t, effective.Tools, "recruit_employee", "company_team_task_create", "team_task_assign", "team_task_accept")
	assertContains(t, effective.Skills, "frontend-design")
	assertContains(t, effective.DisabledMCPServers, "github")
}

func TestEffectiveToolboxAppliesLeaderPolicyThroughWildcard(t *testing.T) {
	effective := EffectiveToolbox(domain.AgentToolboxConfig{Tools: []string{"*"}}, domain.EmployeeRoleTeamLeader)
	assertContains(t, effective.Tools, "*")
	assertContains(t, effective.DisabledTools, "company_team_task_create", "chairman_todo_create", "create_team")
	assertExcludes(t, effective.DisabledTools,
		"send_message", "team_task_plan_update", "team_task_claim", "team_task_submit", "team_task_block", "recruit_employee", "team_task_manage_create", "team_task_update", "team_task_dependencies_update", "team_task_assign", "team_task_accept", "team_task_collaborators_update", "team_task_cancel",
		"register_reminder", "list_reminders", "cancel_reminder", "pause_reminder", "resume_reminder", "archive_reminder",
		"read", "edit", "bash",
	)
}

func TestEffectiveToolboxWildcardCannotDisableRequiredTool(t *testing.T) {
	effective := EffectiveToolbox(domain.AgentToolboxConfig{
		Tools:         []string{"*"},
		DisabledTools: []string{"send_message", "register_reminder", "archive_reminder", "read"},
	}, domain.EmployeeRoleEmployee)
	assertExcludes(t, effective.DisabledTools, "send_message", "register_reminder", "archive_reminder")
	assertContains(t, effective.DisabledTools, "read", "recruit_employee", "team_task_accept")
}

func TestReminderToolsAreRequiredForEveryEmployeeRole(t *testing.T) {
	reminderTools := []string{"register_reminder", "list_reminders", "cancel_reminder", "pause_reminder", "resume_reminder", "archive_reminder"}
	for _, role := range []domain.EmployeeRole{domain.EmployeeRoleEmployee, domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant} {
		effective := EffectiveToolbox(domain.AgentToolboxConfig{
			ToolGroups:    []string{"reminder_task"},
			DisabledTools: append([]string(nil), reminderTools...),
		}, role)
		assertContains(t, effective.Tools, reminderTools...)
		assertExcludes(t, effective.DisabledTools, reminderTools...)
	}
}

func TestMemoryToolsAreRequiredForEveryEmployeeRole(t *testing.T) {
	memoryTools := []string{"memory_list", "memory_read", "memory_search"}
	for _, role := range []domain.EmployeeRole{domain.EmployeeRoleEmployee, domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant} {
		effective := EffectiveToolbox(domain.AgentToolboxConfig{
			DisabledTools: append([]string(nil), memoryTools...),
		}, role)
		assertContains(t, effective.Tools, memoryTools...)
		assertExcludes(t, effective.DisabledTools, memoryTools...)
	}
}

func TestEffectiveToolboxAppliesAssistantPolicy(t *testing.T) {
	effective := EffectiveToolbox(domain.AgentToolboxConfig{
		Tools:         []string{"read", "recruit_employee", "team_task_claim", "team_task_accept"},
		DisabledTools: []string{"send_message", "register_reminder", "chairman_todo_list"},
	}, domain.EmployeeRoleExecutiveAssistant)
	assertContains(t, effective.Tools,
		"read", "send_message", "team_task_list", "team_task_read",
		"list_team_templates", "create_team", "delete_team",
		"register_reminder", "list_reminders", "chairman_todo_list",
		"company_team_task_create", "team_task_update", "team_task_dependencies_update", "team_task_assign", "team_task_reject", "team_task_resume", "team_task_archive", "team_task_retry_dispatch", "team_task_cancel",
	)
	assertExcludes(t, effective.Tools, "recruit_employee", "team_task_claim", "team_task_submit", "team_task_block", "team_task_manage_create", "team_task_accept")
}

func TestConfigurableKeepsWorkToolsEditable(t *testing.T) {
	for _, role := range []domain.EmployeeRole{domain.EmployeeRoleEmployee, domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant} {
		for _, name := range []string{"read", "edit", "bash"} {
			if !Configurable(role, name) {
				t.Fatalf("%s should be configurable for %s", name, role)
			}
		}
	}
	if Configurable(domain.EmployeeRoleEmployee, "send_message") {
		t.Fatal("employee should not configure required send_message")
	}
	for _, name := range []string{"register_reminder", "list_reminders", "cancel_reminder", "pause_reminder", "resume_reminder", "archive_reminder"} {
		if Configurable(domain.EmployeeRoleEmployee, name) || Configurable(domain.EmployeeRoleTeamLeader, name) || Configurable(domain.EmployeeRoleExecutiveAssistant, name) {
			t.Fatalf("%s should be locked for every employee role", name)
		}
	}
	if Configurable(domain.EmployeeRoleEmployee, "team_task_accept") {
		t.Fatal("employee should not configure leader-only team_task_accept")
	}
}

func TestEditableToolboxRemovesSystemToolsAndKeepsExtensions(t *testing.T) {
	editable := EditableToolbox(domain.AgentToolboxConfig{
		ToolGroups:         []string{"team", "team_board_work", "workspace_read", "command"},
		Tools:              []string{"company_team_task_create", "memory_search", "edit"},
		Skills:             []string{"frontend-design"},
		DisabledMCPServers: []string{"github"},
	}, domain.EmployeeRoleEmployee)
	assertContains(t, editable.Tools, "read", "glob", "grep", "bash", "edit")
	assertExcludes(t, editable.Tools, "send_message", "recruit_employee", "team_task_list", "team_task_claim", "company_team_task_create", "memory_search")
	assertContains(t, editable.Skills, "frontend-design")
	assertContains(t, editable.DisabledMCPServers, "github")
}

func assertContains(t *testing.T, values []string, names ...string) {
	t.Helper()
	set := map[string]bool{}
	for _, value := range values {
		set[value] = true
	}
	for _, name := range names {
		if !set[name] {
			t.Errorf("missing %q in %#v", name, values)
		}
	}
}

func assertExcludes(t *testing.T, values []string, names ...string) {
	t.Helper()
	set := map[string]bool{}
	for _, value := range values {
		set[value] = true
	}
	for _, name := range names {
		if set[name] {
			t.Errorf("unexpected %q in %#v", name, values)
		}
	}
}
