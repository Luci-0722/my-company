package reminder

import (
	"fmt"
	"strings"
	"time"

	"github.com/robfig/cron/v3"

	"nocode_go/internal/domain"
)

var reminderCronParser = cron.NewParser(
	cron.Second |
		cron.Minute |
		cron.Hour |
		cron.Dom |
		cron.Month |
		cron.Dow |
		cron.Descriptor,
)

// PrepareSchedule 校验提醒调度配置，并计算首次触发时间。
func PrepareSchedule(task *domain.ReminderTask, now time.Time) error {
	if task == nil {
		return fmt.Errorf("提醒任务不能为空")
	}
	switch task.ScheduleType {
	case domain.ReminderScheduleInterval:
		if task.IntervalSeconds <= 0 {
			return fmt.Errorf("interval 调度必须提供大于 0 的 interval_seconds")
		}
		if strings.TrimSpace(task.CronExpression) != "" || strings.TrimSpace(task.TimeZone) != "" {
			return fmt.Errorf("interval 调度不能提供 cron_expression 或 timezone")
		}
		task.NextRemindAt = now.UTC().Add(time.Duration(task.IntervalSeconds) * time.Second)
		return nil
	case domain.ReminderScheduleCron:
		if task.IntervalSeconds != 0 {
			return fmt.Errorf("cron 调度不能提供 interval_seconds")
		}
		schedule, location, normalizedTimeZone, err := parseCronSchedule(task.CronExpression, task.TimeZone)
		if err != nil {
			return err
		}
		task.CronExpression = strings.TrimSpace(task.CronExpression)
		task.TimeZone = normalizedTimeZone
		task.NextRemindAt = schedule.Next(now.In(location)).UTC()
		if task.NextRemindAt.IsZero() {
			return fmt.Errorf("cron_expression 无法计算出下一次提醒时间")
		}
		return nil
	default:
		return fmt.Errorf("schedule_type 只能是 interval 或 cron")
	}
}

// NextTriggerTime 计算任务在当前时间之后的下一次触发时间。
func NextTriggerTime(task domain.ReminderTask, now time.Time) (time.Time, error) {
	switch task.ScheduleType {
	case domain.ReminderScheduleInterval:
		if task.IntervalSeconds <= 0 {
			return time.Time{}, fmt.Errorf("interval_seconds 必须大于 0")
		}
		interval := time.Duration(task.IntervalSeconds) * time.Second
		previous := task.NextRemindAt.UTC()
		if previous.IsZero() {
			return now.UTC().Add(interval), nil
		}
		if previous.After(now) {
			return previous, nil
		}
		steps := now.UTC().Sub(previous)/interval + 1
		return previous.Add(steps * interval), nil
	case domain.ReminderScheduleCron:
		schedule, location, _, err := parseCronSchedule(task.CronExpression, task.TimeZone)
		if err != nil {
			return time.Time{}, err
		}
		next := schedule.Next(now.In(location)).UTC()
		if next.IsZero() {
			return time.Time{}, fmt.Errorf("cron_expression 无法计算出下一次提醒时间")
		}
		return next, nil
	default:
		return time.Time{}, fmt.Errorf("不支持的提醒调度类型 %q", task.ScheduleType)
	}
}

func parseCronSchedule(expression string, timeZone string) (cron.Schedule, *time.Location, string, error) {
	expression = strings.TrimSpace(expression)
	if expression == "" {
		return nil, nil, "", fmt.Errorf("cron 调度必须提供 cron_expression")
	}
	upper := strings.ToUpper(expression)
	if strings.HasPrefix(upper, "TZ=") || strings.HasPrefix(upper, "CRON_TZ=") {
		return nil, nil, "", fmt.Errorf("cron_expression 不能内嵌时区，请使用 timezone 参数")
	}
	location, normalizedTimeZone, err := reminderLocation(timeZone)
	if err != nil {
		return nil, nil, "", err
	}
	schedule, err := reminderCronParser.Parse(expression)
	if err != nil {
		return nil, nil, "", fmt.Errorf("cron_expression 格式无效，请使用含秒的六段表达式或 @every、@hourly、@daily")
	}
	return schedule, location, normalizedTimeZone, nil
}

func reminderLocation(timeZone string) (*time.Location, string, error) {
	timeZone = strings.TrimSpace(timeZone)
	if timeZone == "" || strings.EqualFold(timeZone, domain.ReminderSystemTimeZone) {
		return time.Local, domain.ReminderSystemTimeZone, nil
	}
	location, err := time.LoadLocation(timeZone)
	if err != nil {
		return nil, "", fmt.Errorf("timezone 无效，请使用 IANA 时区名称，例如 Asia/Shanghai")
	}
	return location, timeZone, nil
}
