package tools

import (
	"context"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

type reminderPermissionFixture struct {
	store         *store.MemoryStore
	employeeExec  Execution
	leaderExec    Execution
	assistantExec Execution
}

func TestRegisterReminderUsesRoleScope(t *testing.T) {
	ctx := context.Background()
	fixture := newReminderPermissionFixture(t)
	args := func(target domain.ID) map[string]any {
		return map[string]any{
			"message": "权限测试提醒", "schedule_type": "interval", "interval_seconds": 60, "repeat_count": 1,
			"target_employee_id": string(target),
		}
	}

	employeeDenied, err := RegisterReminderTool{}.Execute(ctx, withCall(fixture.employeeExec, "call-employee-denied", registerReminderToolName, args("employee-b")))
	if err != nil || !employeeDenied.IsError || !strings.Contains(employeeDenied.Content, "当前身份无权") {
		t.Fatalf("employee denied result = %#v err=%v", employeeDenied, err)
	}
	leaderAllowed, err := RegisterReminderTool{}.Execute(ctx, withCall(fixture.leaderExec, "call-leader-allowed", registerReminderToolName, args("employee-b")))
	if err != nil || leaderAllowed.IsError {
		t.Fatalf("leader allowed result = %#v err=%v", leaderAllowed, err)
	}
	leaderDenied, err := RegisterReminderTool{}.Execute(ctx, withCall(fixture.leaderExec, "call-leader-denied", registerReminderToolName, args("employee-c")))
	if err != nil || !leaderDenied.IsError || !strings.Contains(leaderDenied.Content, "当前身份无权") {
		t.Fatalf("leader denied result = %#v err=%v", leaderDenied, err)
	}
	assistantAllowed, err := RegisterReminderTool{}.Execute(ctx, withCall(fixture.assistantExec, "call-assistant-allowed", registerReminderToolName, args("employee-c")))
	if err != nil || assistantAllowed.IsError {
		t.Fatalf("assistant allowed result = %#v err=%v", assistantAllowed, err)
	}
}

func TestListRemindersUsesRoleScope(t *testing.T) {
	ctx := context.Background()
	fixture := newReminderPermissionFixture(t)
	createReminderPermissionTask(t, fixture.store, "rem-self", "employee-a", "team-a", "agent-a")
	createReminderPermissionTask(t, fixture.store, "rem-leader", "leader-a", "team-a", "leader-a-agent")
	createReminderPermissionTask(t, fixture.store, "rem-teammate", "employee-b", "team-a", "agent-b")
	createReminderPermissionTask(t, fixture.store, "rem-other", "employee-c", "team-b", "agent-c")
	createReminderPermissionTask(t, fixture.store, "rem-unbound", "", "team-b", "legacy-agent")

	employeeList, err := ListRemindersTool{}.Execute(ctx, withCall(fixture.employeeExec, "call-employee-list", "list_reminders", map[string]any{}))
	if err != nil || employeeList.IsError || !strings.Contains(employeeList.Content, "rem-self") || strings.Contains(employeeList.Content, "rem-teammate") || strings.Contains(employeeList.Content, "rem-other") || strings.Contains(employeeList.Content, "rem-unbound") {
		t.Fatalf("employee list = %#v err=%v", employeeList, err)
	}
	leaderList, err := ListRemindersTool{}.Execute(ctx, withCall(fixture.leaderExec, "call-leader-list", "list_reminders", map[string]any{}))
	if err != nil || leaderList.IsError || !strings.Contains(leaderList.Content, "rem-self") || !strings.Contains(leaderList.Content, "rem-leader") || !strings.Contains(leaderList.Content, "rem-teammate") || strings.Contains(leaderList.Content, "rem-other") || strings.Contains(leaderList.Content, "rem-unbound") {
		t.Fatalf("leader list = %#v err=%v", leaderList, err)
	}
	assistantList, err := ListRemindersTool{}.Execute(ctx, withCall(fixture.assistantExec, "call-assistant-list", "list_reminders", map[string]any{}))
	if err != nil || assistantList.IsError {
		t.Fatalf("assistant list = %#v err=%v", assistantList, err)
	}
	for _, id := range []string{"rem-self", "rem-leader", "rem-teammate", "rem-other", "rem-unbound"} {
		if !strings.Contains(assistantList.Content, id) {
			t.Fatalf("assistant list missing %s: %s", id, assistantList.Content)
		}
	}

	deniedTarget, err := ListRemindersTool{}.Execute(ctx, withCall(fixture.employeeExec, "call-employee-target", "list_reminders", map[string]any{"target_employee_id": "employee-b"}))
	if err != nil || !deniedTarget.IsError || !strings.Contains(deniedTarget.Content, "当前身份无权") {
		t.Fatalf("employee target result = %#v err=%v", deniedTarget, err)
	}
}

func TestReminderActionsUseRoleScopeWithoutLeakingTask(t *testing.T) {
	ctx := context.Background()
	fixture := newReminderPermissionFixture(t)
	createReminderPermissionTask(t, fixture.store, "rem-teammate-action", "employee-b", "team-a", "agent-b")
	createReminderPermissionTask(t, fixture.store, "rem-other-action", "employee-c", "team-b", "agent-c")
	createReminderPermissionTask(t, fixture.store, "rem-unbound-action", "", "team-b", "legacy-agent")

	employeeDenied, err := PauseReminderTool{}.Execute(ctx, withCall(fixture.employeeExec, "call-employee-pause", "pause_reminder", map[string]any{"id": "rem-teammate-action"}))
	if err != nil || !employeeDenied.IsError || employeeDenied.Content != "找不到提醒任务或当前身份无权操作" {
		t.Fatalf("employee action result = %#v err=%v", employeeDenied, err)
	}
	leaderAllowed, err := PauseReminderTool{}.Execute(ctx, withCall(fixture.leaderExec, "call-leader-pause", "pause_reminder", map[string]any{"id": "rem-teammate-action"}))
	if err != nil || leaderAllowed.IsError {
		t.Fatalf("leader action result = %#v err=%v", leaderAllowed, err)
	}
	leaderDenied, err := PauseReminderTool{}.Execute(ctx, withCall(fixture.leaderExec, "call-leader-other", "pause_reminder", map[string]any{"id": "rem-other-action"}))
	if err != nil || !leaderDenied.IsError || leaderDenied.Content != "找不到提醒任务或当前身份无权操作" {
		t.Fatalf("leader denied action = %#v err=%v", leaderDenied, err)
	}
	assistantAllowed, err := PauseReminderTool{}.Execute(ctx, withCall(fixture.assistantExec, "call-assistant-other", "pause_reminder", map[string]any{"id": "rem-other-action"}))
	if err != nil || assistantAllowed.IsError {
		t.Fatalf("assistant action result = %#v err=%v", assistantAllowed, err)
	}
	assistantLegacy, err := PauseReminderTool{}.Execute(ctx, withCall(fixture.assistantExec, "call-assistant-unbound", "pause_reminder", map[string]any{"id": "rem-unbound-action"}))
	if err != nil || assistantLegacy.IsError {
		t.Fatalf("assistant unbound action = %#v err=%v", assistantLegacy, err)
	}
}

func newReminderPermissionFixture(t *testing.T) reminderPermissionFixture {
	t.Helper()
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Now().UTC()
	teamA := reminderPermissionConversation("team-a", "测试团队 A", now, []domain.ConversationAgent{
		{ID: "leader-a-agent", EmployeeID: "leader-a", Name: "负责人 A", Role: domain.EmployeeRoleTeamLeader, IsLeader: true, JoinedAt: now},
		{ID: "agent-a", EmployeeID: "employee-a", Name: "员工 A", Role: domain.EmployeeRoleEmployee, JoinedAt: now},
		{ID: "agent-b", EmployeeID: "employee-b", Name: "员工 B", Role: domain.EmployeeRoleEmployee, JoinedAt: now},
	})
	teamB := reminderPermissionConversation("team-b", "测试团队 B", now, []domain.ConversationAgent{
		{ID: "agent-c", EmployeeID: "employee-c", Name: "员工 C", Role: domain.EmployeeRoleEmployee, JoinedAt: now},
	})
	company := reminderPermissionConversation("company", "董事长办公室", now, []domain.ConversationAgent{
		{ID: "assistant-agent", EmployeeID: "assistant", Name: "董事长秘书", Role: domain.EmployeeRoleExecutiveAssistant, JoinedAt: now},
	})
	for _, conversation := range []domain.Conversation{teamA, teamB, company} {
		if err := mem.CreateConversation(ctx, conversation); err != nil {
			t.Fatal(err)
		}
	}
	employees := []domain.Employee{
		testEmployee("leader-a", "leader-a-agent", teamA.ID, "team-a", teamA.Team.Name, "负责人 A", "负责人", domain.EmployeeRoleTeamLeader),
		testEmployee("employee-a", "agent-a", teamA.ID, "team-a", teamA.Team.Name, "员工 A", "研发", domain.EmployeeRoleEmployee),
		testEmployee("employee-b", "agent-b", teamA.ID, "team-a", teamA.Team.Name, "员工 B", "测试", domain.EmployeeRoleEmployee),
		testEmployee("employee-c", "agent-c", teamB.ID, "team-b", teamB.Team.Name, "员工 C", "研究", domain.EmployeeRoleEmployee),
		testEmployee("assistant", "assistant-agent", company.ID, "company", company.Team.Name, "董事长秘书", "董事长秘书", domain.EmployeeRoleExecutiveAssistant),
	}
	for _, employee := range employees {
		if err := mem.CreateEmployee(ctx, employee); err != nil {
			t.Fatal(err)
		}
	}
	return reminderPermissionFixture{
		store:         mem,
		employeeExec:  Execution{Conversation: teamA, AgentConfig: domain.AgentConfig{ID: "agent-a", Name: "员工 A"}, Store: mem},
		leaderExec:    Execution{Conversation: teamA, AgentConfig: domain.AgentConfig{ID: "leader-a-agent", Name: "负责人 A"}, Store: mem},
		assistantExec: Execution{Conversation: company, AgentConfig: domain.AgentConfig{ID: "assistant-agent", Name: "董事长秘书"}, Store: mem},
	}
}

func reminderPermissionConversation(id domain.ID, name string, now time.Time, participants []domain.ConversationAgent) domain.Conversation {
	return domain.Conversation{
		ID: id, TeamID: string(id), Title: name, ThreadID: domain.ID(string(id) + "-thread"),
		Team:         domain.ConversationTeam{TemplateID: string(id), Name: name, LeaderAgentType: "001"},
		Participants: participants, CreatedAt: now, UpdatedAt: now,
	}
}

func createReminderPermissionTask(t *testing.T, mem *store.MemoryStore, id domain.ID, targetEmployeeID domain.ID, conversationID domain.ID, agentID string) {
	t.Helper()
	now := time.Now().UTC()
	if err := mem.CreateReminderTask(context.Background(), domain.ReminderTask{
		ID: id, ConversationID: conversationID, TargetAgentID: agentID, TargetEmployeeID: targetEmployeeID,
		Message: "权限测试", ScheduleType: domain.ReminderScheduleInterval, IntervalSeconds: 60,
		NextRemindAt: now.Add(time.Hour), Status: domain.ReminderTaskStatusActive, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
}
