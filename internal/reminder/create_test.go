package reminder

import (
	"context"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

func TestCreateTaskUsesSharedIntervalAndCronSemantics(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 27, 9, 0, 0, 0, time.UTC)
	target := Target{ConversationID: "conv-1", AgentID: "agent-1", EmployeeID: "0001"}

	intervalStore := store.NewMemoryStore()
	interval, err := CreateTask(ctx, intervalStore, CreateInput{
		Message:         "检查发布进度",
		ScheduleType:    domain.ReminderScheduleInterval,
		IntervalSeconds: 300,
		RepeatCount:     1,
		Target:          target,
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	if interval.NextRemindAt != now.Add(5*time.Minute) || interval.RepeatCount != 1 || interval.Status != domain.ReminderTaskStatusActive {
		t.Fatalf("interval task = %#v", interval)
	}

	cronStore := store.NewMemoryStore()
	cronTask, err := CreateTask(ctx, cronStore, CreateInput{
		Message:        "整理日报",
		ScheduleType:   domain.ReminderScheduleCron,
		CronExpression: "0 0 9 * * *",
		RepeatCount:    0,
		Target:         target,
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	if cronTask.TimeZone != domain.ReminderSystemTimeZone || !cronTask.NextRemindAt.After(now) || cronTask.RepeatCount != 0 {
		t.Fatalf("cron task = %#v", cronTask)
	}
}

func TestCreateTaskRejectsInvalidInputs(t *testing.T) {
	now := time.Now()
	target := Target{ConversationID: "conv-1", AgentID: "agent-1", EmployeeID: "0001"}
	tests := []struct {
		name  string
		input CreateInput
		want  string
	}{
		{name: "empty message", input: CreateInput{ScheduleType: domain.ReminderScheduleInterval, IntervalSeconds: 1, Target: target}, want: "提醒内容不能为空"},
		{name: "invalid interval", input: CreateInput{Message: "提醒", ScheduleType: domain.ReminderScheduleInterval, Target: target}, want: "interval_seconds"},
		{name: "invalid cron", input: CreateInput{Message: "提醒", ScheduleType: domain.ReminderScheduleCron, CronExpression: "bad", Target: target}, want: "cron_expression 格式无效"},
		{name: "invalid timezone", input: CreateInput{Message: "提醒", ScheduleType: domain.ReminderScheduleCron, CronExpression: "@daily", TimeZone: "Mars/Olympus", Target: target}, want: "timezone 无效"},
		{name: "negative repeat", input: CreateInput{Message: "提醒", ScheduleType: domain.ReminderScheduleInterval, IntervalSeconds: 1, RepeatCount: -1, Target: target}, want: "重复次数不能小于 0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := CreateTask(context.Background(), store.NewMemoryStore(), tt.input, now)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want containing %q", err, tt.want)
			}
		})
	}
}

func TestResolveEmployeeTargetRequiresActiveConversationParticipant(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID: "conv-1",
		Participants: []domain.ConversationAgent{{
			ID: "agent-1", EmployeeID: "0001", JoinedAt: now,
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := st.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	employee := domain.Employee{
		ID: "0001", ParticipantID: "agent-1", ConversationID: conversation.ID,
		Name: "张明", Status: domain.EmployeeStatusActive, CreatedAt: now, UpdatedAt: now,
	}
	if err := st.CreateEmployee(ctx, employee); err != nil {
		t.Fatal(err)
	}
	target, err := ResolveEmployeeTarget(ctx, st, employee.ID)
	if err != nil {
		t.Fatal(err)
	}
	if target.ConversationID != conversation.ID || target.AgentID != "agent-1" || target.EmployeeName != "张明" {
		t.Fatalf("target = %#v", target)
	}

	employee.Status = domain.EmployeeStatusInactive
	if err := st.UpdateEmployee(ctx, employee); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveEmployeeTarget(ctx, st, employee.ID); err == nil || !strings.Contains(err.Error(), "当前不可用") {
		t.Fatalf("inactive error = %v", err)
	}
}
