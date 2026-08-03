package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

func TestSocialGroupMessageSenderType(t *testing.T) {
	tests := []struct {
		name    string
		message domain.SocialGroupMessage
		want    string
	}{
		{
			name:    "本公司董事长",
			message: domain.SocialGroupMessage{AccountUserID: "user-1", SenderKind: "human", SenderID: "user-1"},
			want:    "本公司董事长",
		},
		{
			name:    "其他公司董事长",
			message: domain.SocialGroupMessage{AccountUserID: "user-1", SenderKind: "human", SenderID: "user-2"},
			want:    "其他公司董事长",
		},
		{
			name:    "本公司秘书",
			message: domain.SocialGroupMessage{AccountUserID: "user-1", SenderKind: "secretary", SenderOwnerUserID: "user-1"},
			want:    "本公司秘书",
		},
		{
			name:    "其他公司秘书",
			message: domain.SocialGroupMessage{AccountUserID: "user-1", SenderKind: "secretary", SenderOwnerUserID: "user-2"},
			want:    "其他公司秘书",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := socialGroupMessageSenderType(test.message); got != test.want {
				t.Fatalf("发送者身份 = %q，期望 %q", got, test.want)
			}
		})
	}
}

func TestReadMessageReturnsResolvedSocialGroupSenderType(t *testing.T) {
	ctx := context.Background()
	directory := t.TempDir()
	st, err := store.NewSQLiteStoreWithConfig(filepath.Join(directory, "state.db"), filepath.Join(directory, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now().UTC()
	message := domain.SocialGroupMessage{
		ID: "message-1", AccountUserID: "user-1", GroupID: "group-1",
		SenderKind: "human", SenderID: "user-1", SenderOwnerUserID: "user-1", SenderName: "luci",
		TargetAgentID: "secretary-1", Direction: domain.FriendMessageOutgoing, Content: "hello",
		Status: domain.FriendMessageDelivered, CreatedAt: now, UpdatedAt: now,
	}
	if err := st.UpsertSocialGroupMessage(ctx, message); err != nil {
		t.Fatal(err)
	}
	exec := Execution{Store: st, AgentConfig: domain.AgentConfig{ID: "secretary-1"}}
	result, err := ReadMessageTool{}.Execute(ctx, withCall(exec, "call-read", ReadMessageToolName, map[string]any{"message_id": message.ID}))
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(result.Content), &payload); err != nil {
		t.Fatalf("read_message 返回值不是 JSON：%q", result.Content)
	}
	if payload["from_name"] != "luci" || payload["from_type"] != "本公司董事长" || payload["content"] != "hello" {
		t.Fatalf("read_message 返回身份不正确：%s", result.Content)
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
	mem := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := testConversation(now, []domain.ConversationAgent{{ID: "main", EmployeeID: "emp-main", Type: "001", Name: "Main", IsLeader: true, JoinedAt: now}})
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	exec := Execution{
		Conversation: conversation,
		AgentConfig:  domain.AgentConfig{ID: "main", Name: "Main"},
		RunID:        "run-1",
		Store:        mem,
	}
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
	mem := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := testConversation(now, []domain.ConversationAgent{{ID: "main", EmployeeID: "emp-main", Type: "001", Name: "Main", IsLeader: true, JoinedAt: now}})
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	exec := Execution{
		Conversation: conversation,
		AgentConfig:  domain.AgentConfig{ID: "main", Name: "Main"},
		RunID:        "run-1",
		Store:        mem,
	}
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
			exec := Execution{Call: domain.ToolCall{ID: "call-reminder", Name: registerReminderToolName, Arguments: tt.args}}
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
	mem := store.NewMemoryStore()
	now := time.Now().UTC()
	task := domain.ReminderTask{
		ID:              "remtask-test",
		ConversationID:  "conv-1",
		TargetAgentID:   "main",
		Message:         "提醒",
		ScheduleType:    domain.ReminderScheduleInterval,
		NextRemindAt:    now.Add(time.Hour),
		IntervalSeconds: 300,
		Status:          domain.ReminderTaskStatusActive,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := mem.CreateReminderTask(ctx, task); err != nil {
		t.Fatal(err)
	}
	exec := Execution{Store: mem}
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
	if len(messages) != 1 || messages[0].Role != domain.RoleUser || !strings.Contains(messages[0].Content[0].Text, "<system message> 你已被") || !strings.Contains(messages[0].Content[0].Text, "招聘进入当前会话") {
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

func TestSendMessageStartsTargetAgentRunAndReadMessageFindsDeliveredContent(t *testing.T) {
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
	deliveredMessageID := domain.ID("msg-delivered")
	gateway := fakeAgentMessageGateway{
		deliver: func(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, targetAgentID string, content string, metadata map[string]any, toolPermissionMode string) (domain.ID, domain.ID, error) {
			deliveredTarget = targetAgentID
			deliveredContent = content
			deliveredMetadata = metadata
			deliveredPermissionMode = toolPermissionMode
			eventMetadata := map[string]any{}
			for key, value := range metadata {
				eventMetadata[key] = value
			}
			eventMetadata["instruction"] = "必须使用 send_message 回复发送方，target_id=emp-main。普通文本只会显示给董事长，发送方员工收不到。"
			if err := mem.AppendEvent(ctx, domain.Event{
				ID:             domain.NewID("evt"),
				Type:           domain.EventAgentMessageDelivered,
				RunID:          "run-1",
				ConversationID: conversation.ID,
				Payload: map[string]any{
					"messageId":          deliveredMessageID,
					"toAgentId":          targetAgentID,
					"fromAgentId":        "main",
					"fromAgentName":      "Main",
					"fromAgentType":      "main",
					"fromEmployeeId":     "emp-main",
					"fromAgentTitle":     "团队负责人",
					"fromAgentRole":      "team_leader",
					"fromTeamName":       "测试团队",
					"fromTeamId":         "dev",
					"fromConversationId": conversation.ID,
					"content":            content,
					"metadata":           eventMetadata,
				},
				CreatedAt: time.Now().UTC(),
			}); err != nil {
				return "", "", err
			}
			return deliveredMessageID, "run-2", nil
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
	readExec := exec
	readExec.AgentConfig = domain.AgentConfig{ID: "general-1", Name: "通用工程师"}
	readResult, err := ReadMessageTool{}.Execute(ctx, withCall(readExec, "call-read", ReadMessageToolName, map[string]any{
		"message_id": string(deliveredMessageID),
	}))
	if err != nil {
		t.Fatal(err)
	}
	var readPayload map[string]any
	if err := json.Unmarshal([]byte(readResult.Content), &readPayload); err != nil {
		t.Fatalf("read result is not json: %q", readResult.Content)
	}
	metadata, _ := readPayload["metadata"].(map[string]any)
	if readPayload["from_agent_id"] != "main" || readPayload["from_employee_id"] != "emp-main" || readPayload["from_agent_title"] != "团队负责人" || readPayload["from_agent_role"] != "team_leader" || readPayload["from_team_name"] != "测试团队" || readPayload["content"] != "看一下目录" || metadata["need_reply"] != true {
		t.Fatalf("read result = %q", readResult.Content)
	}
	if instruction, ok := metadata["instruction"].(string); !ok || !strings.Contains(instruction, "send_message") || !strings.Contains(instruction, "普通文本") {
		t.Fatalf("metadata instruction = %#v", metadata["instruction"])
	}
}

func TestSendMessageToGroupUsesGroupGatewayAndReadMessageFindsContent(t *testing.T) {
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
	generalNoticeID := domain.ID("msg-general-notice")
	gateway := fakeAgentMessageGateway{
		deliverGroup: func(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, content string, metadata map[string]any, toolPermissionMode string) (domain.ID, []domain.ID, error) {
			if content != "大家看一下方案" || metadata["need_reply"] != true || toolPermissionMode != "full_access" {
				t.Fatalf("deliverGroup content=%q metadata=%#v mode=%q", content, metadata, toolPermissionMode)
			}
			if err := mem.AppendEvent(ctx, domain.Event{
				ID:             domain.NewID("evt"),
				Type:           domain.EventAgentMessageDelivered,
				RunID:          "run-1",
				ConversationID: conversation.ID,
				Payload: map[string]any{
					"scope":          "group",
					"groupMessageId": groupMessageID,
					"messageId":      groupMessageID,
					"messageIds": map[string]any{
						"general-1": generalNoticeID,
						"plan-1":    "msg-plan-notice",
					},
					"fromAgentId":   "main",
					"fromAgentName": "Main",
					"toAgentIds":    []string{"general-1", "plan-1"},
					"content":       content,
					"metadata":      metadata,
				},
				CreatedAt: time.Now().UTC(),
			}); err != nil {
				return "", nil, err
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
	readExec := exec
	readExec.AgentConfig = domain.AgentConfig{ID: "general-1", Name: "通用工程师"}
	readResult, err := ReadMessageTool{}.Execute(ctx, withCall(readExec, "call-read", ReadMessageToolName, map[string]any{
		"message_id": string(generalNoticeID),
	}))
	if err != nil {
		t.Fatal(err)
	}
	var readPayload map[string]any
	if err := json.Unmarshal([]byte(readResult.Content), &readPayload); err != nil {
		t.Fatalf("read result is not json: %q", readResult.Content)
	}
	metadata, _ := readPayload["metadata"].(map[string]any)
	if readPayload["scope"] != "group" || readPayload["group_message_id"] != string(groupMessageID) || readPayload["content"] != "大家看一下方案" || metadata["need_reply"] != true {
		t.Fatalf("read result = %q", readResult.Content)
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
	for _, want := range []string{"position_type=001", "position_type=004", "position_type=002", "position_type=003"} {
		if !strings.Contains(result.Content, want) {
			t.Fatalf("leader positions missing %q in %q", want, result.Content)
		}
	}
	for _, notWant := range []string{"董事长助理", "其他团队负责人", "role=team_leader"} {
		if strings.Contains(result.Content, notWant) {
			t.Fatalf("leader positions should not include %q in %q", notWant, result.Content)
		}
	}
}

type fakeAgentMessageGateway struct {
	deliver        func(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, targetAgentID string, content string, metadata map[string]any, toolPermissionMode string) (domain.ID, domain.ID, error)
	deliverGroup   func(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, content string, metadata map[string]any, toolPermissionMode string) (domain.ID, []domain.ID, error)
	deliverCompany func(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, targetEmployeeID domain.ID, targetEmployeeName string, content string, metadata map[string]any, toolPermissionMode string) (domain.ID, domain.ID, error)
}

func (g fakeAgentMessageGateway) DeliverAgentMessage(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, targetAgentID string, content string, metadata map[string]any, toolPermissionMode string) (domain.ID, domain.ID, error) {
	if g.deliver == nil {
		return "", "", nil
	}
	return g.deliver(ctx, conversationID, sourceRunID, fromAgent, targetAgentID, content, metadata, toolPermissionMode)
}

func (g fakeAgentMessageGateway) DeliverGroupMessage(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, content string, metadata map[string]any, toolPermissionMode string) (domain.ID, []domain.ID, error) {
	if g.deliverGroup == nil {
		return "", nil, nil
	}
	return g.deliverGroup(ctx, conversationID, sourceRunID, fromAgent, content, metadata, toolPermissionMode)
}

func (g fakeAgentMessageGateway) DeliverCompanyMessageToEmployee(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, targetEmployeeID domain.ID, targetEmployeeName string, content string, metadata map[string]any, toolPermissionMode string) (domain.ID, domain.ID, error) {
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
