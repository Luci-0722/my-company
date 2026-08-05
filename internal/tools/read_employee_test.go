package tools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

func TestReadEmployeeSpecRequiresEmployeeID(t *testing.T) {
	spec := ReadEmployeeTool{}.Spec()
	if spec.Name != ReadEmployeeToolName || spec.PermissionMode != PermissionReadonly {
		t.Fatalf("spec = %#v", spec)
	}
	required, ok := spec.Parameters["required"].([]string)
	if !ok || len(required) != 1 || required[0] != "employee_id" {
		t.Fatalf("required = %#v", spec.Parameters["required"])
	}
}

func TestReadEmployeeReportsEveryWorkStatus(t *testing.T) {
	testCases := []struct {
		name          string
		turnStatus    domain.RunStatus
		wantStatus    employeeWorkState
		wantAttention bool
		shouldHaveRun bool
	}{
		{name: "idle", wantStatus: employeeWorkIdle},
		{name: "queued", turnStatus: domain.RunQueued, wantStatus: employeeWorkQueued},
		{name: "working", turnStatus: domain.RunRunning, wantStatus: employeeWorkWorking, shouldHaveRun: true},
		{name: "waiting permission", turnStatus: domain.RunWaitingPermission, wantStatus: employeeWorkWaitingPermission, wantAttention: true, shouldHaveRun: true},
		{name: "cancelling", turnStatus: domain.RunCancelling, wantStatus: employeeWorkCancelling, shouldHaveRun: true},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newReadEmployeeFixture(t, domain.EmployeeRoleTeamLeader, "T0001")
			if testCase.turnStatus != "" {
				fixture.addTurn(t, "turn-current", testCase.turnStatus, fixture.now.Add(time.Minute), "整理本周发布计划", testCase.shouldHaveRun)
			}
			result := fixture.read(t, fixture.target.ID)
			if result.WorkStatus != testCase.wantStatus || result.NeedsAttention != testCase.wantAttention {
				t.Fatalf("result status = %s attention=%t, want %s attention=%t", result.WorkStatus, result.NeedsAttention, testCase.wantStatus, testCase.wantAttention)
			}
			if testCase.turnStatus != "" && result.CurrentWorkSummary != "整理本周发布计划" {
				t.Fatalf("current_work_summary = %q", result.CurrentWorkSummary)
			}
			if testCase.shouldHaveRun && result.LatestRunStatus != testCase.turnStatus {
				t.Fatalf("latest_run_status = %q, want %q", result.LatestRunStatus, testCase.turnStatus)
			}
		})
	}
}

func TestReadEmployeePrefersAttentionOverWorkingAndQueued(t *testing.T) {
	fixture := newReadEmployeeFixture(t, domain.EmployeeRoleTeamLeader, "T0001")
	fixture.addTurn(t, "turn-queued", domain.RunQueued, fixture.now.Add(time.Minute), "排队事项", false)
	fixture.addTurn(t, "turn-working", domain.RunRunning, fixture.now.Add(2*time.Minute), "正在执行事项", true)
	longSummary := strings.Repeat("等", currentWorkSummaryLimit+25)
	fixture.addTurn(t, "turn-waiting", domain.RunWaitingPermission, fixture.now.Add(3*time.Minute), longSummary, true)

	result := fixture.read(t, fixture.target.ID)
	if result.WorkStatus != employeeWorkWaitingPermission || !result.NeedsAttention {
		t.Fatalf("result = %#v", result)
	}
	if got := []rune(result.CurrentWorkSummary); len(got) != currentWorkSummaryLimit || strings.Contains(result.CurrentWorkSummary, "正在执行事项") {
		t.Fatalf("current_work_summary length=%d value=%q", len(got), result.CurrentWorkSummary)
	}
}

func TestReadEmployeeReturnsLatestVisibleResultAndFailure(t *testing.T) {
	fixture := newReadEmployeeFixture(t, domain.EmployeeRoleTeamLeader, "T0001")
	completed := fixture.addTurn(t, "turn-completed", domain.RunCompleted, fixture.now.Add(time.Minute), "完成发布检查", true)
	longResult := strings.Repeat("成果", latestEmployeeResultLimit/2+30)
	fixture.addMessage(t, domain.Message{
		ID: "msg-visible", ConversationID: fixture.conversation.ID, AgentID: fixture.target.ParticipantID,
		Role: domain.RoleAssistant, TurnID: completed.ID, RunID: "run-turn-completed",
		Content: []domain.ContentBlock{{Type: domain.ContentText, Text: longResult}}, ReasoningContent: "内部推理不能返回",
		CreatedAt: fixture.now.Add(2 * time.Minute),
	})
	fixture.addMessage(t, domain.Message{
		ID: "msg-context", ConversationID: fixture.conversation.ID, AgentID: fixture.target.ParticipantID,
		Role: domain.RoleAssistant, TurnID: completed.ID, RunID: "run-turn-completed", ContextOnly: true,
		Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "上下文消息不能返回"}}, CreatedAt: fixture.now.Add(3 * time.Minute),
	})
	fixture.addMessage(t, domain.Message{
		ID: "msg-tool", ConversationID: fixture.conversation.ID, AgentID: fixture.target.ParticipantID,
		Role: domain.RoleTool, TurnID: completed.ID, RunID: "run-turn-completed",
		Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "工具结果不能返回"}}, CreatedAt: fixture.now.Add(4 * time.Minute),
	})
	fixture.addMessage(t, domain.Message{
		ID: "msg-other", ConversationID: fixture.conversation.ID, AgentID: "other-agent",
		Role: domain.RoleAssistant, TurnID: completed.ID, RunID: "run-turn-completed",
		Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "其他员工结果不能返回"}}, CreatedAt: fixture.now.Add(5 * time.Minute),
	})
	failed := fixture.addTurn(t, "turn-failed", domain.RunFailed, fixture.now.Add(6*time.Minute), "执行失败事项", true)
	run, err := fixture.store.GetRun(context.Background(), "run-"+failed.ID)
	if err != nil {
		t.Fatal(err)
	}
	run.Error = "模型暂时不可用"
	run.FinishedAt = fixture.now.Add(7 * time.Minute)
	if err := fixture.store.UpdateRun(context.Background(), run); err != nil {
		t.Fatal(err)
	}

	result := fixture.read(t, fixture.target.ID)
	if result.WorkStatus != employeeWorkIdle || result.LatestRunStatus != domain.RunFailed || result.FailureSummary != "模型暂时不可用" {
		t.Fatalf("result = %#v", result)
	}
	if len([]rune(result.LatestResult)) != latestEmployeeResultLimit {
		t.Fatalf("latest_result length = %d", len([]rune(result.LatestResult)))
	}
	for _, forbidden := range []string{"内部推理", "上下文消息", "工具结果", "其他员工结果"} {
		if strings.Contains(result.LatestResult, forbidden) {
			t.Fatalf("latest_result contains %q: %q", forbidden, result.LatestResult)
		}
	}
	if result.UpdatedAt != run.FinishedAt.UTC().Format(time.RFC3339Nano) {
		t.Fatalf("updated_at = %q, want %q", result.UpdatedAt, run.FinishedAt.UTC().Format(time.RFC3339Nano))
	}
}

func TestReadEmployeeEnforcesEmployeeVisibility(t *testing.T) {
	t.Run("self", func(t *testing.T) {
		fixture := newReadEmployeeFixture(t, domain.EmployeeRoleEmployee, "T0001")
		fixture.exec.AgentConfig.ID = fixture.target.ParticipantID
		fixture.exec.Conversation = fixture.conversation
		result := fixture.read(t, fixture.target.ID)
		if result.EmployeeID != fixture.target.ID {
			t.Fatalf("result = %#v", result)
		}
	})

	t.Run("executive assistant can read another team", func(t *testing.T) {
		fixture := newReadEmployeeFixture(t, domain.EmployeeRoleExecutiveAssistant, "T0002")
		result := fixture.read(t, fixture.target.ID)
		if result.EmployeeID != fixture.target.ID {
			t.Fatalf("result = %#v", result)
		}
	})

	t.Run("ordinary employee cannot read another team", func(t *testing.T) {
		fixture := newReadEmployeeFixture(t, domain.EmployeeRoleEmployee, "T0002")
		fixture.readError(t, fixture.target.ID, "员工不存在或当前不可查看")
	})

	t.Run("inactive employee is hidden", func(t *testing.T) {
		fixture := newReadEmployeeFixture(t, domain.EmployeeRoleTeamLeader, "T0001")
		fixture.target.Status = domain.EmployeeStatusInactive
		if err := fixture.store.UpdateEmployee(context.Background(), fixture.target); err != nil {
			t.Fatal(err)
		}
		fixture.readError(t, fixture.target.ID, "员工不存在或当前不可查看")
	})

	t.Run("broken conversation membership is hidden", func(t *testing.T) {
		fixture := newReadEmployeeFixture(t, domain.EmployeeRoleTeamLeader, "T0001")
		fixture.target.ParticipantID = "missing-agent"
		if err := fixture.store.UpdateEmployee(context.Background(), fixture.target); err != nil {
			t.Fatal(err)
		}
		fixture.readError(t, fixture.target.ID, "员工当前没有可读取的工作状态")
	})
}

type readEmployeeFixture struct {
	store        *store.MemoryStore
	exec         Execution
	conversation domain.Conversation
	target       domain.Employee
	now          time.Time
}

func newReadEmployeeFixture(t *testing.T, sourceRole domain.EmployeeRole, targetTeamID string) readEmployeeFixture {
	t.Helper()
	ctx := context.Background()
	now := time.Date(2026, 8, 5, 10, 0, 0, 0, time.UTC)
	mem := store.NewMemoryStore()
	sourceConversation := domain.Conversation{
		ID: "conv-source", TeamID: "T0001", GroupID: "G0001", Kind: domain.ConversationKindTeam,
		Title: "来源团队", Team: domain.ConversationTeam{Name: "来源团队"},
		Participants: []domain.ConversationAgent{{ID: "source-agent", EmployeeID: "0001", Name: "来源员工"}},
		CreatedAt:    now, UpdatedAt: now,
	}
	if err := mem.CreateConversation(ctx, sourceConversation); err != nil {
		t.Fatal(err)
	}
	source := domain.Employee{
		ID: "0001", ParticipantID: "source-agent", ConversationID: sourceConversation.ID,
		TeamID: sourceConversation.TeamID, TeamName: sourceConversation.Team.Name,
		Name: "来源员工", Title: "负责人", Role: sourceRole, Status: domain.EmployeeStatusActive,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := mem.CreateEmployee(ctx, source); err != nil {
		t.Fatal(err)
	}
	targetConversation := sourceConversation
	if targetTeamID != sourceConversation.TeamID {
		targetConversation = domain.Conversation{
			ID: "conv-target", TeamID: targetTeamID, GroupID: "G0002", Kind: domain.ConversationKindTeam,
			Title: "目标团队", Team: domain.ConversationTeam{Name: "目标团队"},
			CreatedAt: now, UpdatedAt: now,
		}
	}
	target := domain.Employee{
		ID: "0002", ParticipantID: "target-agent", ConversationID: targetConversation.ID,
		TeamID: targetTeamID, TeamName: targetConversation.Team.Name,
		Name: "目标员工", Title: "工程师", Role: domain.EmployeeRoleEmployee, Status: domain.EmployeeStatusActive,
		CreatedAt: now, UpdatedAt: now,
	}
	targetConversation.Participants = append(targetConversation.Participants, domain.ConversationAgent{
		ID: target.ParticipantID, EmployeeID: string(target.ID), Name: target.Name, Title: target.Title,
	})
	if targetConversation.ID == sourceConversation.ID {
		if err := mem.UpdateConversation(ctx, targetConversation); err != nil {
			t.Fatal(err)
		}
		sourceConversation = targetConversation
	} else if err := mem.CreateConversation(ctx, targetConversation); err != nil {
		t.Fatal(err)
	}
	if err := mem.CreateEmployee(ctx, target); err != nil {
		t.Fatal(err)
	}
	return readEmployeeFixture{
		store: mem, conversation: targetConversation, target: target, now: now,
		exec: Execution{
			Conversation: sourceConversation, AgentConfig: domain.AgentConfig{ID: source.ParticipantID, Name: source.Name},
			Store: mem, Call: domain.ToolCall{ID: "call-read-employee", Name: ReadEmployeeToolName},
		},
	}
}

func (fixture readEmployeeFixture) addTurn(t *testing.T, id domain.ID, status domain.RunStatus, createdAt time.Time, summary string, createRun bool) domain.ConversationTurn {
	t.Helper()
	turn := domain.ConversationTurn{
		ID: id, ConversationID: fixture.conversation.ID, AgentID: fixture.target.ParticipantID,
		TriggerMessageID: domain.ID("msg-" + string(id)), Status: status, CreatedAt: createdAt,
	}
	message := domain.Message{
		ID: turn.TriggerMessageID, ConversationID: fixture.conversation.ID, AgentID: fixture.target.ParticipantID,
		Role: domain.RoleUser, TurnID: turn.ID, Notice: &domain.ConversationNotice{Title: "发来一条消息", Summary: summary},
		Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "不应优先返回的原始消息"}}, CreatedAt: createdAt,
	}
	if err := fixture.store.CreateConversationTurnWithMessage(context.Background(), turn, message); err != nil {
		t.Fatal(err)
	}
	if createRun {
		run := domain.Run{
			ID: domain.ID("run-" + string(id)), ConversationID: fixture.conversation.ID, AgentID: fixture.target.ParticipantID,
			TurnID: turn.ID, Status: status, CreatedAt: createdAt, StartedAt: createdAt,
		}
		if terminalEmployeeTurn(status) {
			run.FinishedAt = createdAt.Add(time.Second)
		}
		if err := fixture.store.CreateRun(context.Background(), run); err != nil {
			t.Fatal(err)
		}
	}
	return turn
}

func (fixture readEmployeeFixture) addMessage(t *testing.T, message domain.Message) {
	t.Helper()
	if err := fixture.store.AddMessage(context.Background(), message); err != nil {
		t.Fatal(err)
	}
}

func (fixture readEmployeeFixture) read(t *testing.T, employeeID domain.ID) readEmployeeResult {
	t.Helper()
	exec := fixture.exec
	exec.Call.Arguments = map[string]any{"employee_id": string(employeeID)}
	result, err := (ReadEmployeeTool{}).Execute(context.Background(), exec)
	if err != nil {
		t.Fatal(err)
	}
	var payload readEmployeeResult
	if err := json.Unmarshal([]byte(result.Content), &payload); err != nil {
		t.Fatalf("unmarshal result %q: %v", result.Content, err)
	}
	return payload
}

func (fixture readEmployeeFixture) readError(t *testing.T, employeeID domain.ID, want string) {
	t.Helper()
	exec := fixture.exec
	exec.Call.Arguments = map[string]any{"employee_id": string(employeeID)}
	_, err := (ReadEmployeeTool{}).Execute(context.Background(), exec)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want contains %q", err, want)
	}
}
