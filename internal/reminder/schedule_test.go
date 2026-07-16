package reminder

import (
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
)

func TestPrepareScheduleIntervalUsesServerTime(t *testing.T) {
	now := time.Date(2026, 7, 16, 10, 0, 0, 0, time.UTC)
	task := domain.ReminderTask{
		ScheduleType:    domain.ReminderScheduleInterval,
		IntervalSeconds: 10,
		RepeatCount:     1,
	}
	if err := PrepareSchedule(&task, now); err != nil {
		t.Fatal(err)
	}
	want := now.Add(10 * time.Second)
	if !task.NextRemindAt.Equal(want) {
		t.Fatalf("NextRemindAt = %s, want %s", task.NextRemindAt, want)
	}
}

func TestPrepareScheduleCronUsesExplicitTimeZone(t *testing.T) {
	now := time.Date(2026, 7, 16, 0, 30, 0, 0, time.UTC)
	task := domain.ReminderTask{
		ScheduleType:   domain.ReminderScheduleCron,
		CronExpression: "0 0 9 * * *",
		TimeZone:       "Asia/Shanghai",
	}
	if err := PrepareSchedule(&task, now); err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 7, 16, 1, 0, 0, 0, time.UTC)
	if !task.NextRemindAt.Equal(want) {
		t.Fatalf("NextRemindAt = %s, want %s", task.NextRemindAt, want)
	}
}

func TestPrepareScheduleCronSupportsDescriptorsAndSystemTimeZone(t *testing.T) {
	previousLocal := time.Local
	time.Local = time.FixedZone("test-local", 8*60*60)
	t.Cleanup(func() { time.Local = previousLocal })

	now := time.Date(2026, 7, 16, 10, 0, 0, 0, time.Local)
	task := domain.ReminderTask{
		ScheduleType:   domain.ReminderScheduleCron,
		CronExpression: "@every 10s",
	}
	if err := PrepareSchedule(&task, now); err != nil {
		t.Fatal(err)
	}
	if task.TimeZone != domain.ReminderSystemTimeZone {
		t.Fatalf("TimeZone = %q, want %q", task.TimeZone, domain.ReminderSystemTimeZone)
	}
	if !task.NextRemindAt.Equal(now.Add(10 * time.Second).UTC()) {
		t.Fatalf("NextRemindAt = %s, want %s", task.NextRemindAt, now.Add(10*time.Second).UTC())
	}
}

func TestNextTriggerTimeIntervalSkipsMissedOccurrences(t *testing.T) {
	task := domain.ReminderTask{
		ScheduleType:    domain.ReminderScheduleInterval,
		IntervalSeconds: 10,
		NextRemindAt:    time.Date(2026, 7, 16, 10, 0, 0, 0, time.UTC),
	}
	now := time.Date(2026, 7, 16, 10, 0, 35, 0, time.UTC)
	got, err := NextTriggerTime(task, now)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 7, 16, 10, 0, 40, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("NextTriggerTime() = %s, want %s", got, want)
	}
}

func TestNextTriggerTimeCronKeepsLocalClockAcrossDST(t *testing.T) {
	location, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	task := domain.ReminderTask{
		ScheduleType:   domain.ReminderScheduleCron,
		CronExpression: "0 0 9 * * *",
		TimeZone:       "America/New_York",
	}
	now := time.Date(2026, 3, 7, 10, 0, 0, 0, location)
	next, err := NextTriggerTime(task, now)
	if err != nil {
		t.Fatal(err)
	}
	localNext := next.In(location)
	if localNext.Day() != 8 || localNext.Hour() != 9 || localNext.Minute() != 0 {
		t.Fatalf("next local time = %s, want March 8 at 09:00", localNext)
	}
}

func TestPrepareScheduleRejectsInvalidConfigurations(t *testing.T) {
	now := time.Date(2026, 7, 16, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		task    domain.ReminderTask
		wantErr string
	}{
		{
			name:    "unsupported type",
			task:    domain.ReminderTask{ScheduleType: "once"},
			wantErr: "interval 或 cron",
		},
		{
			name:    "invalid interval",
			task:    domain.ReminderTask{ScheduleType: domain.ReminderScheduleInterval},
			wantErr: "interval_seconds",
		},
		{
			name: "interval cron conflict",
			task: domain.ReminderTask{
				ScheduleType:    domain.ReminderScheduleInterval,
				IntervalSeconds: 10,
				CronExpression:  "@daily",
			},
			wantErr: "不能提供 cron_expression",
		},
		{
			name: "cron interval conflict",
			task: domain.ReminderTask{
				ScheduleType:    domain.ReminderScheduleCron,
				IntervalSeconds: 10,
				CronExpression:  "@daily",
			},
			wantErr: "不能提供 interval_seconds",
		},
		{
			name:    "missing cron expression",
			task:    domain.ReminderTask{ScheduleType: domain.ReminderScheduleCron},
			wantErr: "cron_expression",
		},
		{
			name: "embedded timezone",
			task: domain.ReminderTask{
				ScheduleType:   domain.ReminderScheduleCron,
				CronExpression: "CRON_TZ=Asia/Shanghai 0 0 9 * * *",
			},
			wantErr: "不能内嵌时区",
		},
		{
			name: "invalid timezone",
			task: domain.ReminderTask{
				ScheduleType:   domain.ReminderScheduleCron,
				CronExpression: "0 0 9 * * *",
				TimeZone:       "Mars/Base",
			},
			wantErr: "timezone 无效",
		},
		{
			name: "invalid cron",
			task: domain.ReminderTask{
				ScheduleType:   domain.ReminderScheduleCron,
				CronExpression: "not a cron",
			},
			wantErr: "cron_expression 格式无效",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := PrepareSchedule(&tt.task, now)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("PrepareSchedule() error = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}
