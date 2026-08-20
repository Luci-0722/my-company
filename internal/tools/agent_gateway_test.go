package tools

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

func reminderTestExecution(t *testing.T, role domain.EmployeeRole) (*store.MemoryStore, Execution) {
	t.Helper()
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := testConversation(now, []domain.ConversationAgent{{
		ID: "main", EmployeeID: "emp-main", Type: "001", Name: "Main", IsLeader: role == domain.EmployeeRoleTeamLeader, JoinedAt: now,
	}})
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	if err := mem.CreateEmployee(ctx, testEmployee("emp-main", "main", conversation.ID, conversation.Team.TemplateID, conversation.Team.Name, "Main", "测试员工", role)); err != nil {
		t.Fatal(err)
	}
	return mem, Execution{
		Conversation: conversation,
		AgentConfig:  domain.AgentConfig{ID: "main", Name: "Main"},
		RunID:        "run-1",
		Store:        mem,
	}
}

func TestSendMessageSpecRequiresTargetIDAndContent(t *testing.T) {
	spec := SendMessageTool{}.Spec()
	required, ok := spec.Parameters["required"].([]string)
	if !ok {
		t.Fatalf("required schema = %#v", spec.Parameters["required"])
	}
	want := []string{"target_id", "content"}
	if !reflect.DeepEqual(required, want) {
		t.Fatalf("required = %#v, want %#v", required, want)
	}
}

func TestRegisterReminderReturnsToolMetadata(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := testConversation(now, []domain.ConversationAgent{{ID: "main", EmployeeID: "emp-main", Type: "001", Name: "Main", IsLeader: true, JoinedAt: now}})
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	if err := mem.CreateEmployee(ctx, testEmployee("emp-main", "main", conversation.ID, conversation.Team.TemplateID, conversation.Team.Name, "Main", "团队负责人", domain.EmployeeRoleTeamLeader)); err != nil {
		t.Fatal(err)
	}
	exec := Execution{
		Conversation: conversation,
		AgentConfig:  domain.AgentConfig{ID: "main", Name: "Main"},
		RunID:        "run-1",
		Store:        mem,
	}
	result, err := RegisterReminderTool{}.Execute(ctx, withCall(exec, "call-reminder", registerReminderToolName, map[string]any{
		"message":          "十秒后提醒一次",
		"schedule_type":    "interval",
		"interval_seconds": 10,
		"repeat_count":     1,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if result.ToolCallID != "call-reminder" || result.Name != registerReminderToolName || result.IsError {
		t.Fatalf("reminder result metadata = %#v", result)
	}
	if !strings.Contains(result.Content, "提醒任务已注册") {
		t.Fatalf("reminder result content = %q", result.Content)
	}
	tasks, err := mem.ListReminderTasks(ctx, domain.ReminderTaskFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 {
		t.Fatalf("reminder tasks = %#v", tasks)
	}
	if tasks[0].ScheduleType != domain.ReminderScheduleInterval || tasks[0].IntervalSeconds != 10 || tasks[0].RepeatCount != 1 || tasks[0].Status != domain.ReminderTaskStatusActive || tasks[0].TargetEmployeeID != "emp-main" {
		t.Fatalf("created reminder task = %#v", tasks[0])
	}
}

func TestRegisterReminderSpecUsesServerTimeAndOnlyExposesIntervalAndCron(t *testing.T) {
	spec := RegisterReminderTool{}.Spec()
	for _, want := range []string{
		"interval",
		"cron",
		"服务端",
		"不应",
		"bash",
		"repeat_count",
		"传 1",
	} {
		if !strings.Contains(spec.Description, want) {
			t.Fatalf("register_reminder description missing %q:\n%s", want, spec.Description)
		}
	}
	for _, unwanted := range []string{"date -Iseconds", "remind_at", "once"} {
		if strings.Contains(spec.Description, unwanted) {
			t.Fatalf("register_reminder description should not contain %q:\n%s", unwanted, spec.Description)
		}
	}
	properties, ok := spec.Parameters["properties"].(map[string]any)
	if !ok {
		t.Fatalf("properties schema = %#v", spec.Parameters["properties"])
	}
	for _, name := range []string{"schedule_type", "interval_seconds", "cron_expression", "timezone", "repeat_count"} {
		if _, ok := properties[name]; !ok {
			t.Fatalf("register_reminder parameters missing %s: %#v", name, properties)
		}
	}
	if _, ok := properties["remind_at"]; ok {
		t.Fatalf("register_reminder should not expose remind_at: %#v", properties)
	}
	scheduleType := properties["schedule_type"].(map[string]any)
	if !reflect.DeepEqual(scheduleType["enum"], []string{"interval", "cron"}) {
		t.Fatalf("schedule_type enum = %#v", scheduleType["enum"])
	}
	required, ok := spec.Parameters["required"].([]string)
	if !ok || !reflect.DeepEqual(required, []string{"message", "schedule_type"}) {
		t.Fatalf("required = %#v", spec.Parameters["required"])
	}
}

func TestRegisterReminderErrorReturnsToolMetadata(t *testing.T) {
	ctx := context.Background()
	exec := Execution{Call: domain.ToolCall{ID: "call-reminder", Name: registerReminderToolName, Arguments: map[string]any{
		"message":       "",
		"schedule_type": "interval",
	}}}
	result, err := RegisterReminderTool{}.Execute(ctx, exec)
	if err != nil {
		t.Fatal(err)
	}
	if result.ToolCallID != "call-reminder" || result.Name != registerReminderToolName || !result.IsError {
		t.Fatalf("reminder error metadata = %#v", result)
	}
	if !strings.Contains(result.Content, "参数 message 不能为空") {
		t.Fatalf("reminder error content = %q", result.Content)
	}
}

func TestRegisterReminderCreatesIntervalTask(t *testing.T) {
	ctx := context.Background()
	mem, exec := reminderTestExecution(t, domain.EmployeeRoleEmployee)
	now := time.Now().UTC()
	result, err := RegisterReminderTool{}.Execute(ctx, withCall(exec, "call-reminder-interval", registerReminderToolName, map[string]any{
		"message":          "每 5 分钟提醒",
		"schedule_type":    "interval",
		"interval_seconds": 300,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("reminder result = %#v", result)
	}
	tasks, err := mem.ListReminderTasks(ctx, domain.ReminderTaskFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 {
		t.Fatalf("reminder tasks = %#v", tasks)
	}
	if tasks[0].ScheduleType != domain.ReminderScheduleInterval || tasks[0].IntervalSeconds != 300 {
		t.Fatalf("interval task = %#v", tasks[0])
	}
	if !tasks[0].NextRemindAt.After(now) {
		t.Fatalf("next remind at = %s, want after %s", tasks[0].NextRemindAt, now)
	}
}

func TestRegisterReminderCreatesCronTaskWithRepeatCount(t *testing.T) {
	ctx := context.Background()
	mem, exec := reminderTestExecution(t, domain.EmployeeRoleEmployee)
	now := time.Now().UTC()
	result, err := RegisterReminderTool{}.Execute(ctx, withCall(exec, "call-reminder-cron", registerReminderToolName, map[string]any{
		"message":         "每天九点提醒",
		"schedule_type":   "cron",
		"cron_expression": "0 0 9 * * *",
		"timezone":        "Asia/Shanghai",
		"repeat_count":    5,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("reminder result = %#v", result)
	}
	tasks, err := mem.ListReminderTasks(ctx, domain.ReminderTaskFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 {
		t.Fatalf("reminder tasks = %#v", tasks)
	}
	task := tasks[0]
	if task.ScheduleType != domain.ReminderScheduleCron || task.CronExpression != "0 0 9 * * *" || task.TimeZone != "Asia/Shanghai" || task.RepeatCount != 5 || !task.NextRemindAt.After(now) {
		t.Fatalf("cron task = %#v", task)
	}
	listResult, err := ListRemindersTool{}.Execute(ctx, withCall(exec, "call-list-cron", "list_reminders", map[string]any{}))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Cron: 0 0 9 * * *", "时区: Asia/Shanghai", "已触发 0/5 次"} {
		if !strings.Contains(listResult.Content, want) {
			t.Fatalf("list reminder result missing %q: %s", want, listResult.Content)
		}
	}
}

func TestRegisterReminderRejectsInvalidSchedulingArguments(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name    string
		args    map[string]any
		wantErr string
	}{
		{
			name:    "missing schedule type",
			args:    map[string]any{"message": "提醒"},
			wantErr: "schedule_type",
		},
		{
			name:    "unsupported schedule type",
			args:    map[string]any{"message": "提醒", "schedule_type": "once"},
			wantErr: "interval 或 cron",
		},
		{
			name:    "missing interval",
			args:    map[string]any{"message": "提醒", "schedule_type": "interval"},
			wantErr: "interval_seconds",
		},
		{
			name:    "non integer interval",
			args:    map[string]any{"message": "提醒", "schedule_type": "interval", "interval_seconds": 1.5},
			wantErr: "必须是整数",
		},
		{
			name:    "zero repeat count",
			args:    map[string]any{"message": "提醒", "schedule_type": "interval", "interval_seconds": 10, "repeat_count": 0},
			wantErr: "repeat_count 必须大于 0",
		},
		{
			name:    "missing cron",
			args:    map[string]any{"message": "提醒", "schedule_type": "cron"},
			wantErr: "cron_expression",
		},
		{
			name:    "cron interval conflict",
			args:    map[string]any{"message": "提醒", "schedule_type": "cron", "cron_expression": "@daily", "interval_seconds": 10},
			wantErr: "不能提供 interval_seconds",
		},
		{
			name:    "invalid timezone",
			args:    map[string]any{"message": "提醒", "schedule_type": "cron", "cron_expression": "@daily", "timezone": "Mars/Base"},
			wantErr: "timezone 无效",
		},
		{
			name:    "embedded timezone",
			args:    map[string]any{"message": "提醒", "schedule_type": "cron", "cron_expression": "TZ=Asia/Shanghai 0 0 9 * * *"},
			wantErr: "不能内嵌时区",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, exec := reminderTestExecution(t, domain.EmployeeRoleEmployee)
			exec.Call = domain.ToolCall{ID: "call-reminder", Name: registerReminderToolName, Arguments: tt.args}
			result, err := RegisterReminderTool{}.Execute(ctx, exec)
			if err != nil {
				t.Fatal(err)
			}
			if !result.IsError || !strings.Contains(result.Content, tt.wantErr) {
				t.Fatalf("result = %#v, want error containing %q", result, tt.wantErr)
			}
		})
	}
}

func TestReminderManagementToolsUpdateTaskStatus(t *testing.T) {
	ctx := context.Background()
	mem, exec := reminderTestExecution(t, domain.EmployeeRoleEmployee)
	now := time.Now().UTC()
	task := domain.ReminderTask{
		ID:               "remtask-test",
		ConversationID:   exec.Conversation.ID,
		TargetAgentID:    "main",
		TargetEmployeeID: "emp-main",
		Message:          "提醒",
		ScheduleType:     domain.ReminderScheduleInterval,
		NextRemindAt:     now.Add(time.Hour),
		IntervalSeconds:  300,
		Status:           domain.ReminderTaskStatusActive,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := mem.CreateReminderTask(ctx, task); err != nil {
		t.Fatal(err)
	}
	pauseResult, err := PauseReminderTool{}.Execute(ctx, withCall(exec, "call-pause", "pause_reminder", map[string]any{"id": string(task.ID)}))
	if err != nil {
		t.Fatal(err)
	}
	if pauseResult.IsError {
		t.Fatalf("pause result = %#v", pauseResult)
	}
	paused, err := mem.GetReminderTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if paused.Status != domain.ReminderTaskStatusPaused {
		t.Fatalf("paused task status = %s", paused.Status)
	}
	resumeResult, err := ResumeReminderTool{}.Execute(ctx, withCall(exec, "call-resume", "resume_reminder", map[string]any{"id": string(task.ID)}))
	if err != nil {
		t.Fatal(err)
	}
	if resumeResult.IsError {
		t.Fatalf("resume result = %#v", resumeResult)
	}
	resumed, err := mem.GetReminderTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if resumed.Status != domain.ReminderTaskStatusActive {
		t.Fatalf("resumed task status = %s", resumed.Status)
	}
	cancelResult, err := CancelReminderTool{}.Execute(ctx, withCall(exec, "call-cancel", "cancel_reminder", map[string]any{"id": string(task.ID)}))
	if err != nil {
		t.Fatal(err)
	}
	if cancelResult.IsError {
		t.Fatalf("cancel result = %#v", cancelResult)
	}
	cancelled, err := mem.GetReminderTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cancelled.Status != domain.ReminderTaskStatusCancelled {
		t.Fatalf("cancelled task status = %s", cancelled.Status)
	}
	archiveResult, err := ArchiveReminderTool{}.Execute(ctx, withCall(exec, "call-archive", "archive_reminder", map[string]any{"id": string(task.ID)}))
	if err != nil {
		t.Fatal(err)
	}
	if archiveResult.IsError {
		t.Fatalf("archive result = %#v", archiveResult)
	}
	archived, err := mem.GetReminderTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if archived.Status != domain.ReminderTaskStatusArchived {
		t.Fatalf("archived task status = %s", archived.Status)
	}
	defaultList, err := ListRemindersTool{}.Execute(ctx, withCall(exec, "call-list-reminders", "list_reminders", map[string]any{}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(defaultList.Content, string(task.ID)) {
		t.Fatalf("default reminder list should hide archived task: %q", defaultList.Content)
	}
	withArchived, err := ListRemindersTool{}.Execute(ctx, withCall(exec, "call-list-archived-reminders", "list_reminders", map[string]any{"include_archived": true}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(withArchived.Content, string(task.ID)) || !strings.Contains(withArchived.Content, "archived") {
		t.Fatalf("include archived reminder list = %q", withArchived.Content)
	}

	activeTask := task
	activeTask.ID = "remtask-active-archive"
	activeTask.Status = domain.ReminderTaskStatusActive
	if err := mem.CreateReminderTask(ctx, activeTask); err != nil {
		t.Fatal(err)
	}
	activeArchive, err := ArchiveReminderTool{}.Execute(ctx, withCall(exec, "call-archive-active", "archive_reminder", map[string]any{"id": string(activeTask.ID)}))
	if err != nil {
		t.Fatal(err)
	}
	if !activeArchive.IsError || !strings.Contains(activeArchive.Content, "只能关闭已完成或已取消") {
		t.Fatalf("active archive result = %#v", activeArchive)
	}
}

func TestRecruitEmployeeAndListEmployeesShowsRecruitedEmployee(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := testConversation(now, []domain.ConversationAgent{{ID: "main", EmployeeID: "emp-main", Type: "001", Name: "Main", IsLeader: true, JoinedAt: now}})
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	if err := mem.CreateEmployee(ctx, testEmployee("emp-main", "main", conversation.ID, conversation.Team.TemplateID, conversation.Team.Name, "Main", "团队负责人", domain.EmployeeRoleTeamLeader)); err != nil {
		t.Fatal(err)
	}
	exec := Execution{
		Conversation: conversation,
		AgentConfig:  domain.AgentConfig{ID: "main", Name: "Main"},
		RunID:        "run-1",
		Store:        mem,
	}
	recruitResult, err := RecruitEmployeeTool{}.Execute(ctx, withCall(exec, "call-recruit", RecruitEmployeeToolName, map[string]any{"position_type": "004"}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(recruitResult.Content, "已招聘员工") || !strings.Contains(recruitResult.Content, "employee_id: 0001") || !strings.Contains(recruitResult.Content, "name: ") || !strings.Contains(recruitResult.Content, "position_type: 004") {
		t.Fatalf("recruit result = %q", recruitResult.Content)
	}
	hired, err := mem.GetEmployee(ctx, "0001")
	if err != nil {
		t.Fatal(err)
	}
	if hired.RuntimeConfig == nil || hired.AgentType != "004" || strings.TrimSpace(hired.RuntimeConfig.SystemPrompt) == "" {
		t.Fatalf("recruited employee should own a frozen runtime config: %#v", hired)
	}
	messages, err := mem.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].Role != domain.RoleSystem || !messages[0].ContextOnly || !strings.Contains(messages[0].Content[0].Text, "<system message> 你已被") || !strings.Contains(messages[0].Content[0].Text, "招聘进入当前会话") {
		t.Fatalf("recruit system messages = %#v", messages)
	}

	listResult, err := ListEmployeesTool{}.Execute(ctx, withCall(exec, "call-list", ListEmployeesToolName, map[string]any{}))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"target_id=G0001", "type=group", "name=Main", "title=研发工程师"} {
		if !strings.Contains(listResult.Content, want) {
			t.Fatalf("list result missing %q in %q", want, listResult.Content)
		}
	}
}

func TestRecruitEmployeeRejectsSystemManagedPositions(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := testConversation(now, []domain.ConversationAgent{{ID: "main", EmployeeID: "emp-main", Type: "001", Name: "Main", IsLeader: true, JoinedAt: now}})
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	if err := mem.CreateEmployee(ctx, testEmployee("emp-main", "main", conversation.ID, conversation.Team.TemplateID, conversation.Team.Name, "Main", "团队负责人", domain.EmployeeRoleTeamLeader)); err != nil {
		t.Fatal(err)
	}
	exec := Execution{Conversation: conversation, AgentConfig: domain.AgentConfig{ID: "main", Name: "Main"}, RunID: "run-1", Store: mem}
	for _, positionType := range []string{domain.BuiltInTeamLeaderAgentID, domain.BuiltInExecutiveAssistantAgentID} {
		_, err := RecruitEmployeeTool{}.Execute(ctx, withCall(exec, domain.NewID("call"), RecruitEmployeeToolName, map[string]any{"position_type": positionType}))
		if err == nil || !strings.Contains(err.Error(), "不能由团队负责人招聘") {
			t.Fatalf("position %s err = %v", positionType, err)
		}
	}
}

func TestRecruitEmployeeAllowsMultipleInstancesOfSameType(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := testConversation(now, []domain.ConversationAgent{{ID: "main", EmployeeID: "emp-main", Type: "001", Name: "Main", IsLeader: true, JoinedAt: now}})
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	if err := mem.CreateEmployee(ctx, testEmployee("emp-main", "main", conversation.ID, conversation.Team.TemplateID, conversation.Team.Name, "Main", "团队负责人", domain.EmployeeRoleTeamLeader)); err != nil {
		t.Fatal(err)
	}
	exec := Execution{
		Conversation: conversation,
		AgentConfig:  domain.AgentConfig{ID: "main", Name: "Main"},
		RunID:        "run-1",
		Store:        mem,
	}
	first, err := RecruitEmployeeTool{}.Execute(ctx, withCall(exec, "call-recruit-1", RecruitEmployeeToolName, map[string]any{"position_type": "004"}))
	if err != nil {
		t.Fatal(err)
	}
	second, err := RecruitEmployeeTool{}.Execute(ctx, withCall(exec, "call-recruit-2", RecruitEmployeeToolName, map[string]any{"position_type": "004"}))
	if err != nil {
		t.Fatal(err)
	}
	if first.Content == second.Content || strings.Contains(second.Content, "已在当前团队") {
		t.Fatalf("expected two distinct general instances, first=%q second=%q", first.Content, second.Content)
	}
}

func TestRecruitEmployeeRespectsPositionMaxCount(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := testConversation(now, []domain.ConversationAgent{{ID: "main", EmployeeID: "emp-main", Type: "001", Name: "Main", IsLeader: true, JoinedAt: now}})
	conversation.Team.AgentTypes = []domain.TeamAgentConfig{{Type: "001", MaxCount: 1}, {Type: "004", MaxCount: 1}}
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	if err := mem.CreateEmployee(ctx, testEmployee("emp-main", "main", conversation.ID, conversation.Team.TemplateID, conversation.Team.Name, "Main", "团队负责人", domain.EmployeeRoleTeamLeader)); err != nil {
		t.Fatal(err)
	}
	exec := Execution{
		Conversation: conversation,
		AgentConfig:  domain.AgentConfig{ID: "main", Name: "Main"},
		RunID:        "run-1",
		Store:        mem,
	}
	if _, err := (RecruitEmployeeTool{}).Execute(ctx, withCall(exec, "call-recruit-1", RecruitEmployeeToolName, map[string]any{"position_type": "004"})); err != nil {
		t.Fatal(err)
	}
	_, err := (RecruitEmployeeTool{}).Execute(ctx, withCall(exec, "call-recruit-2", RecruitEmployeeToolName, map[string]any{"position_type": "004"}))
	if err == nil || !strings.Contains(err.Error(), "已达到招聘数量上限 1") {
		t.Fatalf("expected max count error, got %v", err)
	}
}

func TestSendMessageStartsTargetAgentRun(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := testConversation(now, []domain.ConversationAgent{
		{ID: "main", EmployeeID: "emp-main", Type: "main", Name: "Main", JoinedAt: now},
		{ID: "general-1", EmployeeID: "emp-general-1", Type: "general", Name: "通用工程师", JoinedAt: now},
	})
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	if err := mem.CreateRun(ctx, domain.Run{ID: "run-1", ConversationID: conversation.ID, AgentID: "main", Status: domain.RunRunning}); err != nil {
		t.Fatal(err)
	}
	var deliveredTarget string
	var deliveredContent string
	var deliveredMetadata map[string]any
	var deliveredPermissionMode string
	gateway := fakeAgentMessageGateway{
		deliver: func(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, targetAgentID string, content string, metadata map[string]any, toolPermissionMode string) (domain.ID, domain.ID, error) {
			deliveredTarget = targetAgentID
			deliveredContent = content
			deliveredMetadata = metadata
			deliveredPermissionMode = toolPermissionMode
			return "msg-delivered", "run-2", nil
		},
	}
	exec := Execution{
		Conversation:       conversation,
		AgentConfig:        domain.AgentConfig{ID: "main", Name: "Main"},
		ToolPermissionMode: "full_access",
		RunID:              "run-1",
		Store:              mem,
	}
	sendResult, err := (SendMessageTool{Gateway: gateway}).Execute(ctx, withCall(exec, "call-send", SendMessageToolName, map[string]any{
		"target_id":  "emp-general-1",
		"content":    "看一下目录",
		"need_reply": true,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if deliveredTarget != "general-1" || deliveredContent != "看一下目录" || deliveredMetadata["need_reply"] != true || !strings.Contains(sendResult.Content, "run_id=run-2") {
		t.Fatalf("sendResult=%q deliveredTarget=%s deliveredContent=%s metadata=%#v", sendResult.Content, deliveredTarget, deliveredContent, deliveredMetadata)
	}
	if deliveredPermissionMode != "full_access" {
		t.Fatalf("tool permission mode = %q, want full_access", deliveredPermissionMode)
	}
}

func TestSendMessageToGroupUsesGroupGateway(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := testConversation(now, []domain.ConversationAgent{
		{ID: "main", Type: "main", Name: "Main", JoinedAt: now},
		{ID: "general-1", Type: "general", Name: "通用工程师", JoinedAt: now},
		{ID: "plan-1", Type: "plan", Name: "Planner", JoinedAt: now},
	})
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	if err := mem.CreateRun(ctx, domain.Run{ID: "run-1", ConversationID: conversation.ID, AgentID: "main", Status: domain.RunRunning}); err != nil {
		t.Fatal(err)
	}
	groupMessageID := domain.ID("gmsg-delivered")
	gateway := fakeAgentMessageGateway{
		deliverGroup: func(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, content string, metadata map[string]any, toolPermissionMode string) (domain.ID, []domain.ID, error) {
			if content != "大家看一下方案" || metadata["need_reply"] != true || toolPermissionMode != "full_access" {
				t.Fatalf("deliverGroup content=%q metadata=%#v mode=%q", content, metadata, toolPermissionMode)
			}
			return groupMessageID, []domain.ID{"run-2", "run-3"}, nil
		},
	}
	exec := Execution{
		Conversation:       conversation,
		AgentConfig:        domain.AgentConfig{ID: "main", Name: "Main"},
		ToolPermissionMode: "full_access",
		RunID:              "run-1",
		Store:              mem,
	}
	sendResult, err := (SendMessageTool{Gateway: gateway}).Execute(ctx, withCall(exec, "call-send-group", SendMessageToolName, map[string]any{
		"target_id":  conversation.GroupID,
		"content":    "大家看一下方案",
		"need_reply": true,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sendResult.Content, "已发送到群聊") || !strings.Contains(sendResult.Content, "run_ids=run-2,run-3") {
		t.Fatalf("send result = %q", sendResult.Content)
	}
}

func TestSendMessageDefaultsToQueuedAndPassesStructuredGroupRecipients(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := testConversation(now, []domain.ConversationAgent{
		{ID: "main", EmployeeID: "emp-main", Type: "main", Name: "Main", JoinedAt: now},
		{ID: "general-1", EmployeeID: "emp-general", Type: "general", Name: "工程师", JoinedAt: now},
	})
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	var urgency domain.MessageUrgency
	var recipients []domain.MessageRecipient
	gateway := fakeAgentMessageGateway{urgencySink: &urgency, recipientsSink: &recipients}
	exec := Execution{Conversation: conversation, AgentConfig: domain.AgentConfig{ID: "main", Name: "Main"}, RunID: "run-1", Store: mem}
	_, err := (SendMessageTool{Gateway: gateway}).Execute(ctx, withCall(exec, "call-send", SendMessageToolName, map[string]any{
		"target_id": conversation.GroupID, "content": "请工程师查看",
		"recipients": []any{map[string]any{"kind": "employee", "employee_id": "emp-general"}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if urgency != domain.MessageUrgencyQueued || len(recipients) != 1 || recipients[0].EmployeeID != "emp-general" {
		t.Fatalf("urgency=%s recipients=%#v", urgency, recipients)
	}
}

func TestSendMessagePassesSteerUrgencyAndRejectsMixedAllRecipients(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := testConversation(now, []domain.ConversationAgent{{ID: "main", Type: "main", Name: "Main", JoinedAt: now}})
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	var urgency domain.MessageUrgency
	exec := Execution{Conversation: conversation, AgentConfig: domain.AgentConfig{ID: "main", Name: "Main"}, RunID: "run-1", Store: mem}
	_, err := (SendMessageTool{Gateway: fakeAgentMessageGateway{urgencySink: &urgency}}).Execute(ctx, withCall(exec, "call-steer", SendMessageToolName, map[string]any{
		"target_id": conversation.GroupID, "content": "紧急补充", "urgency": "steer", "recipients": []any{map[string]any{"kind": "all"}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if urgency != domain.MessageUrgencySteer {
		t.Fatalf("urgency = %s", urgency)
	}
	_, err = (SendMessageTool{Gateway: fakeAgentMessageGateway{urgencySink: &urgency}}).Execute(ctx, withCall(exec, "call-silent", SendMessageToolName, map[string]any{
		"target_id": conversation.GroupID, "content": "静默同步", "urgency": "silent", "recipients": []any{map[string]any{"kind": "all"}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if urgency != domain.MessageUrgencySilent {
		t.Fatalf("silent urgency = %s", urgency)
	}
	_, err = (SendMessageTool{Gateway: fakeAgentMessageGateway{}}).Execute(ctx, withCall(exec, "call-old-inject", SendMessageToolName, map[string]any{
		"target_id": conversation.GroupID, "content": "旧模式", "urgency": "inject", "recipients": []any{map[string]any{"kind": "all"}},
	}))
	if err == nil || !strings.Contains(err.Error(), "queued、steer 或 silent") {
		t.Fatalf("expected old inject urgency error, got %v", err)
	}
	_, err = (SendMessageTool{Gateway: fakeAgentMessageGateway{}}).Execute(ctx, withCall(exec, "call-invalid", SendMessageToolName, map[string]any{
		"target_id": conversation.GroupID, "content": "错误收件人", "recipients": []any{map[string]any{"kind": "all"}, map[string]any{"kind": "employee", "employee_id": "emp-1"}},
	}))
	if err == nil || !strings.Contains(err.Error(), "all 不能") {
		t.Fatalf("expected mixed all error, got %v", err)
	}
}

func TestSendMessagePassesOnlineSecretaryRecipient(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := testConversation(now, []domain.ConversationAgent{{ID: "secretary-1", Type: "005", Name: "秘书", JoinedAt: now}})
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	var urgency domain.MessageUrgency
	var recipients []domain.MessageRecipient
	gateway := fakeAgentMessageGateway{
		urgencySink: &urgency, recipientsSink: &recipients,
		deliverSocial: func(_ context.Context, groupID, secretaryID, content string, _ domain.MessageUrgency, _ []domain.MessageRecipient) (string, error) {
			if groupID != "group-1" || secretaryID != "secretary-1" || content != "请查看" {
				t.Fatalf("group=%s secretary=%s content=%s", groupID, secretaryID, content)
			}
			return "message-1", nil
		},
	}
	exec := Execution{Conversation: conversation, AgentConfig: domain.AgentConfig{ID: "secretary-1", Name: "秘书"}, RunID: "run-1", Store: mem}
	result, err := (SendMessageTool{Gateway: gateway}).Execute(ctx, withCall(exec, "call-social", SendMessageToolName, map[string]any{
		"target_id": "social-group:group-1", "content": "请查看", "urgency": "steer",
		"recipients": []any{map[string]any{"kind": "secretary", "owner_user_id": "user-2", "secretary_id": "secretary-2"}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if urgency != domain.MessageUrgencySteer || len(recipients) != 1 || recipients[0].SecretaryID != "secretary-2" || !strings.Contains(result.Content, "message-1") {
		t.Fatalf("urgency=%s recipients=%#v result=%q", urgency, recipients, result.Content)
	}
}

func TestSendMessageRequiresTargetID(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := testConversation(now, []domain.ConversationAgent{{ID: "main", Type: "main", Name: "Main", JoinedAt: now}})
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	exec := Execution{
		Conversation: conversation,
		AgentConfig:  domain.AgentConfig{ID: "main", Name: "Main"},
		RunID:        "run-1",
		Store:        mem,
	}
	_, err := (SendMessageTool{Gateway: fakeAgentMessageGateway{}}).Execute(ctx, withCall(exec, "call-send", SendMessageToolName, map[string]any{
		"content": "看一下这里",
	}))
	if err == nil || !strings.Contains(err.Error(), "target_id is required") {
		t.Fatalf("expected target_id error, got %v", err)
	}
}

func TestSendMessageRoutesCompanyMessageByEmployeeIDAndName(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := testConversation(now, []domain.ConversationAgent{
		{ID: "main-a", EmployeeID: "emp-main-a", Type: "main", Name: "一组负责人", IsLeader: true, JoinedAt: now},
	})
	conversation.Team.TemplateID = "dev-a"
	conversation.Team.Name = "开发一组"
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	if err := mem.CreateEmployee(ctx, testEmployee("emp-main-a", "main-a", conversation.ID, "dev-a", "开发一组", "一组负责人", "团队负责人", domain.EmployeeRoleTeamLeader)); err != nil {
		t.Fatal(err)
	}
	if err := mem.CreateEmployee(ctx, testEmployee("emp-main-b", "main-b", "conv-b", "dev-b", "开发二组", "二组负责人", "团队负责人", domain.EmployeeRoleTeamLeader)); err != nil {
		t.Fatal(err)
	}
	var deliveredEmployeeID domain.ID
	var deliveredEmployeeName string
	gateway := fakeAgentMessageGateway{
		deliverCompany: func(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, targetEmployeeID domain.ID, targetEmployeeName string, content string, metadata map[string]any, toolPermissionMode string) (domain.ID, domain.ID, error) {
			if SourceToolCallID(ctx) != "call-send-company" {
				t.Fatalf("source tool call id = %q", SourceToolCallID(ctx))
			}
			deliveredEmployeeID = targetEmployeeID
			deliveredEmployeeName = targetEmployeeName
			if conversationID != conversation.ID || sourceRunID != "run-main-a" || content != "同步一下接口风险" || metadata["need_reply"] != true {
				t.Fatalf("company delivery args: conversationID=%s sourceRunID=%s content=%q metadata=%#v", conversationID, sourceRunID, content, metadata)
			}
			return "msg-company", "run-target", nil
		},
	}
	exec := Execution{
		Conversation: conversation,
		AgentConfig:  domain.AgentConfig{ID: "main-a", Name: "一组负责人"},
		RunID:        "run-main-a",
		Store:        mem,
	}
	result, err := (SendMessageTool{Gateway: gateway}).Execute(ctx, withCall(exec, "call-send-company", SendMessageToolName, map[string]any{
		"target_id":  "emp-main-b",
		"content":    "同步一下接口风险",
		"need_reply": true,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if deliveredEmployeeID != "emp-main-b" || deliveredEmployeeName != "二组负责人" || !strings.Contains(result.Content, "run_id=run-target") {
		t.Fatalf("result=%q deliveredEmployeeID=%s deliveredEmployeeName=%s", result.Content, deliveredEmployeeID, deliveredEmployeeName)
	}
}

func TestSendMessageRejectsLegacyAgentTargetSchema(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := testConversation(now, []domain.ConversationAgent{
		{ID: "main", Type: "main", Name: "Main", JoinedAt: now},
		{ID: "general", Type: "general", Name: "通用工程师", JoinedAt: now},
	})
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	exec := Execution{
		Conversation: conversation,
		AgentConfig:  domain.AgentConfig{ID: "main", Name: "Main"},
		RunID:        "run-1",
		Store:        mem,
	}
	_, err := (SendMessageTool{Gateway: fakeAgentMessageGateway{}}).Execute(ctx, withCall(exec, "call-send-legacy", SendMessageToolName, map[string]any{
		"target_agent_name": "通用工程师",
		"content":           "看一下这里",
	}))
	if err == nil || !strings.Contains(err.Error(), "target_id is required") {
		t.Fatalf("expected legacy schema rejection, got %v", err)
	}
}

func TestListEmployeesFiltersByPermissionAndRole(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := testConversation(now, []domain.ConversationAgent{
		{ID: "main-a", EmployeeID: "emp-main-a", Type: "main", Name: "一组负责人", IsLeader: true, JoinedAt: now},
		{ID: "worker-a", EmployeeID: "emp-worker-a", Type: "general", Name: "一组员工", JoinedAt: now},
	})
	conversation.Team.TemplateID = "dev-a"
	conversation.Team.Name = "开发一组"
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for _, employee := range []domain.Employee{
		testEmployee("emp-main-a", "main-a", conversation.ID, "dev-a", "开发一组", "一组负责人", "团队负责人", domain.EmployeeRoleTeamLeader),
		testEmployee("emp-worker-a", "worker-a", conversation.ID, "dev-a", "开发一组", "一组员工", "员工", domain.EmployeeRoleEmployee),
		testEmployee("emp-main-b", "main-b", "conv-b", "dev-b", "开发二组", "二组负责人", "团队负责人", domain.EmployeeRoleTeamLeader),
		testEmployee("emp-worker-b", "worker-b", "conv-b", "dev-b", "开发二组", "二组员工", "员工", domain.EmployeeRoleEmployee),
	} {
		employee.CreatedAt = now
		employee.UpdatedAt = now
		if err := mem.CreateEmployee(ctx, employee); err != nil {
			t.Fatal(err)
		}
	}
	exec := Execution{
		Conversation: conversation,
		AgentConfig:  domain.AgentConfig{ID: "worker-a", Name: "一组员工"},
		RunID:        "run-worker-a",
		Store:        mem,
	}
	workerResult, err := ListEmployeesTool{}.Execute(ctx, withCall(exec, "call-list-workers", ListEmployeesToolName, map[string]any{}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(workerResult.Content, "一组负责人") || strings.Contains(workerResult.Content, "二组负责人") || strings.Contains(workerResult.Content, "二组员工") {
		t.Fatalf("worker list result = %q", workerResult.Content)
	}
	exec.AgentConfig = domain.AgentConfig{ID: "main-a", Name: "一组负责人"}
	leaderResult, err := ListEmployeesTool{}.Execute(ctx, withCall(exec, "call-list-leaders", ListEmployeesToolName, map[string]any{"role": "team_leader"}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(leaderResult.Content, "二组负责人") || strings.Contains(leaderResult.Content, "二组员工") {
		t.Fatalf("leader should not see other team members, result = %q", leaderResult.Content)
	}
}

func TestListEmployeesEmployeeCannotSeeSameTemplateOtherConversation(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := testConversation(now, []domain.ConversationAgent{
		{ID: "worker-a", EmployeeID: "emp-worker-a", Type: "general", Name: "一组员工", JoinedAt: now},
	})
	conversation.ID = "conv-a"
	conversation.Team.TemplateID = "dev"
	conversation.Team.Name = "开发一组"
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for _, employee := range []domain.Employee{
		testEmployee("emp-worker-a", "worker-a", "conv-a", "dev", "开发一组", "一组员工", "员工", domain.EmployeeRoleEmployee),
		testEmployee("emp-worker-b", "worker-b", "conv-b", "dev", "开发二组", "二组员工", "员工", domain.EmployeeRoleEmployee),
	} {
		employee.CreatedAt = now
		employee.UpdatedAt = now
		if err := mem.CreateEmployee(ctx, employee); err != nil {
			t.Fatal(err)
		}
	}
	exec := Execution{
		Conversation: conversation,
		AgentConfig:  domain.AgentConfig{ID: "worker-a", Name: "一组员工"},
		RunID:        "run-worker-a",
		Store:        mem,
	}
	result, err := ListEmployeesTool{}.Execute(ctx, withCall(exec, "call-list-employees", ListEmployeesToolName, map[string]any{}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(result.Content, "二组员工") || strings.Contains(result.Content, "conv-b") {
		t.Fatalf("same template employees should not be visible across conversations: %q", result.Content)
	}
}

func TestListPositionsAssistantSeesCompanyEmployeePositions(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:       "conv-company",
		Kind:     domain.ConversationKindCompany,
		Title:    "董事长办公室",
		ThreadID: "thread-company",
		Participants: []domain.ConversationAgent{{
			ID:         "executive_assistant",
			EmployeeID: "emp-assistant",
			Type:       "executive_assistant",
			Name:       "林知夏",
			Title:      "董事长助理",
			JoinedAt:   now,
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for _, employee := range []domain.Employee{
		testEmployee("emp-assistant", "executive_assistant", conversation.ID, "company", "董事长办公室", "林知夏", "董事长助理", domain.EmployeeRoleExecutiveAssistant),
		testEmployee("emp-main-a", "main-a", "conv-a", "dev-a", "开发一组", "一组负责人", "团队负责人", domain.EmployeeRoleTeamLeader),
		testEmployee("emp-worker-b", "worker-b", "conv-b", "dev-b", "开发二组", "二组员工", "后端工程师", domain.EmployeeRoleEmployee),
	} {
		if err := mem.CreateEmployee(ctx, employee); err != nil {
			t.Fatal(err)
		}
	}
	exec := Execution{
		Conversation: conversation,
		AgentConfig:  domain.AgentConfig{ID: "executive_assistant", Name: "林知夏"},
		RunID:        "run-assistant",
		Store:        mem,
	}
	result, err := ListPositionsTool{}.Execute(ctx, withCall(exec, "call-list-positions", ListPositionsToolName, map[string]any{}))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"title=董事长助理; role=executive_assistant", "title=团队负责人; role=team_leader", "title=后端工程师; role=employee"} {
		if !strings.Contains(result.Content, want) {
			t.Fatalf("assistant positions missing %q in %q", want, result.Content)
		}
	}
}

func TestListPositionsLeaderSeesTeamRecruitablePositions(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := testConversation(now, []domain.ConversationAgent{
		{ID: "main-a", EmployeeID: "emp-main-a", Type: "main", Name: "一组负责人", IsLeader: true, JoinedAt: now},
	})
	conversation.Team.TemplateID = "dev-a"
	conversation.Team.Name = "开发一组"
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for _, employee := range []domain.Employee{
		testEmployee("emp-main-a", "main-a", conversation.ID, "dev-a", "开发一组", "一组负责人", "团队负责人", domain.EmployeeRoleTeamLeader),
		testEmployee("emp-assistant", "executive_assistant", "conv-company", "company", "董事长办公室", "林知夏", "董事长助理", domain.EmployeeRoleExecutiveAssistant),
		testEmployee("emp-main-b", "main-b", "conv-b", "dev-b", "开发二组", "二组负责人", "其他团队负责人", domain.EmployeeRoleTeamLeader),
	} {
		if err := mem.CreateEmployee(ctx, employee); err != nil {
			t.Fatal(err)
		}
	}
	exec := Execution{
		Conversation: conversation,
		AgentConfig:  domain.AgentConfig{ID: "main-a", Name: "一组负责人"},
		RunID:        "run-main-a",
		Store:        mem,
	}
	result, err := ListPositionsTool{}.Execute(ctx, withCall(exec, "call-list-positions", ListPositionsToolName, map[string]any{}))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"position_type=004", "position_type=002", "position_type=003"} {
		if !strings.Contains(result.Content, want) {
			t.Fatalf("leader positions missing %q in %q", want, result.Content)
		}
	}
	for _, notWant := range []string{"position_type=001", "董事长助理", "其他团队负责人", "role=team_leader"} {
		if strings.Contains(result.Content, notWant) {
			t.Fatalf("leader positions should not include %q in %q", notWant, result.Content)
		}
	}
}

type fakeAgentMessageGateway struct {
	deliver        func(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, targetAgentID string, content string, metadata map[string]any, toolPermissionMode string) (domain.ID, domain.ID, error)
	deliverGroup   func(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, content string, metadata map[string]any, toolPermissionMode string) (domain.ID, []domain.ID, error)
	deliverCompany func(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, targetEmployeeID domain.ID, targetEmployeeName string, content string, metadata map[string]any, toolPermissionMode string) (domain.ID, domain.ID, error)
	urgencySink    *domain.MessageUrgency
	recipientsSink *[]domain.MessageRecipient
	deliverSocial  func(ctx context.Context, groupID, secretaryID, content string, urgency domain.MessageUrgency, recipients []domain.MessageRecipient) (string, error)
}

func (g fakeAgentMessageGateway) DeliverSocialGroupMessage(ctx context.Context, groupID, secretaryID, content string, urgency domain.MessageUrgency, recipients []domain.MessageRecipient) (string, error) {
	if g.urgencySink != nil {
		*g.urgencySink = urgency
	}
	if g.recipientsSink != nil {
		*g.recipientsSink = append([]domain.MessageRecipient(nil), recipients...)
	}
	if g.deliverSocial == nil {
		return "", nil
	}
	return g.deliverSocial(ctx, groupID, secretaryID, content, urgency, recipients)
}

func (g fakeAgentMessageGateway) DeliverAgentMessage(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, targetAgentID string, content string, metadata map[string]any, urgency domain.MessageUrgency, toolPermissionMode string) (domain.ID, domain.ID, error) {
	if g.urgencySink != nil {
		*g.urgencySink = urgency
	}
	if g.deliver == nil {
		return "", "", nil
	}
	return g.deliver(ctx, conversationID, sourceRunID, fromAgent, targetAgentID, content, metadata, toolPermissionMode)
}

func (g fakeAgentMessageGateway) DeliverGroupMessage(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, content string, metadata map[string]any, urgency domain.MessageUrgency, recipients []domain.MessageRecipient, toolPermissionMode string) (domain.ID, []domain.ID, error) {
	if g.urgencySink != nil {
		*g.urgencySink = urgency
	}
	if g.recipientsSink != nil {
		*g.recipientsSink = append([]domain.MessageRecipient(nil), recipients...)
	}
	if g.deliverGroup == nil {
		return "", nil, nil
	}
	return g.deliverGroup(ctx, conversationID, sourceRunID, fromAgent, content, metadata, toolPermissionMode)
}

func (g fakeAgentMessageGateway) DeliverCompanyMessageToEmployee(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, targetEmployeeID domain.ID, targetEmployeeName string, content string, metadata map[string]any, urgency domain.MessageUrgency, toolPermissionMode string) (domain.ID, domain.ID, error) {
	if g.urgencySink != nil {
		*g.urgencySink = urgency
	}
	if g.deliverCompany == nil {
		return "", "", nil
	}
	return g.deliverCompany(ctx, conversationID, sourceRunID, fromAgent, targetEmployeeID, targetEmployeeName, content, metadata, toolPermissionMode)
}

func withCall(exec Execution, id domain.ID, name string, args map[string]any) Execution {
	seedToolTestAgents(exec.Store)
	exec.Call = domain.ToolCall{ID: id, Name: name, Arguments: args}
	return exec
}

func seedToolTestAgents(st store.Store) {
	if st == nil {
		return
	}
	ctx := context.Background()
	settings, err := st.GetSettings(ctx)
	if err != nil || len(settings.Agents.Items) > 0 {
		return
	}
	settings.Agents.Items = []domain.AgentConfig{
		{ID: "001", Name: "Main", Enabled: true},
		{ID: "004", Name: "通用工程师", Enabled: true},
		{ID: "002", Name: "设计师", Enabled: true},
		{ID: "003", Name: "测试工程师", Enabled: true},
	}
	_ = st.SaveSettings(ctx, settings)
}

func testConversation(now time.Time, agents []domain.ConversationAgent) domain.Conversation {
	return domain.Conversation{
		ID:       "conv-1",
		GroupID:  "G0001",
		Title:    "测试会话",
		ThreadID: "thread-1",
		Team: domain.ConversationTeam{
			TemplateID:      "dev",
			Name:            "内置团队",
			LeaderAgentType: "001",
			AgentTypes:      []domain.TeamAgentConfig{{Type: "001"}, {Type: "004"}, {Type: "002"}, {Type: "003"}},
		},
		Participants: agents,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
}

func testEmployee(id domain.ID, participantID string, conversationID domain.ID, teamID string, teamName string, name string, title string, role domain.EmployeeRole) domain.Employee {
	return domain.Employee{
		ID:             id,
		AgentType:      "001",
		ParticipantID:  participantID,
		ConversationID: conversationID,
		TeamID:         teamID,
		TeamName:       teamName,
		Name:           name,
		Title:          title,
		Role:           role,
		Status:         domain.EmployeeStatusActive,
	}
}

func TestRecruitEmployeeConcurrentRecruitPreservesAllParticipants(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := testConversation(now, []domain.ConversationAgent{{ID: "main", EmployeeID: "emp-main", Type: "001", Name: "Main", IsLeader: true, JoinedAt: now}})
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	if err := mem.CreateEmployee(ctx, testEmployee("emp-main", "main", conversation.ID, conversation.Team.TemplateID, conversation.Team.Name, "Main", "团队负责人", domain.EmployeeRoleTeamLeader)); err != nil {
		t.Fatal(err)
	}

	agentTypes := []string{"004", "002", "003"}
	var wg sync.WaitGroup
	results := make([]domain.ToolResult, len(agentTypes))
	errors := make([]error, len(agentTypes))

	for i, agentType := range agentTypes {
		wg.Add(1)
		go func(idx int, at string) {
			defer wg.Done()
			exec := Execution{
				Conversation: conversation,
				AgentConfig:  domain.AgentConfig{ID: "main", Name: "Main"},
				RunID:        domain.ID(fmt.Sprintf("run-%d", idx)),
				Store:        mem,
			}
			results[idx], errors[idx] = RecruitEmployeeTool{}.Execute(ctx, withCall(exec,
				domain.ID(fmt.Sprintf("call-recruit-%d", idx)),
				RecruitEmployeeToolName,
				map[string]any{"position_type": at},
			))
		}(i, agentType)
	}
	wg.Wait()

	for i, err := range errors {
		if err != nil {
			t.Fatalf("recruit %s failed: %v", agentTypes[i], err)
		}
	}

	updated, err := mem.GetConversation(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("participants count: %d", len(updated.Participants))
	for _, p := range updated.Participants {
		t.Logf("  - id=%s type=%s name=%s", p.ID, p.Type, p.Name)
	}

	if len(updated.Participants) != 4 {
		t.Fatalf("expected 4 participants (main + 3 recruited), got %d — concurrent recruit lost updates", len(updated.Participants))
	}
}
