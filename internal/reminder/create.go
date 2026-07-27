package reminder

import (
	"context"
	"fmt"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

// Target 是提醒任务解析后的投递目标。
type Target struct {
	ConversationID domain.ID
	AgentID        string
	EmployeeID     domain.ID
	EmployeeName   string
}

// CreateInput 描述创建提醒任务所需的完整输入。
type CreateInput struct {
	Message         string
	ScheduleType    domain.ReminderScheduleType
	IntervalSeconds int
	CronExpression  string
	TimeZone        string
	RepeatCount     int
	Target          Target
}

// ResolveEmployeeTarget 根据员工工号解析提醒投递所需的会话和 Agent。
func ResolveEmployeeTarget(ctx context.Context, st store.Store, employeeID domain.ID) (Target, error) {
	employeeID = domain.ID(strings.TrimSpace(string(employeeID)))
	if employeeID == "" {
		return Target{}, fmt.Errorf("请选择提醒成员")
	}
	employee, err := st.GetEmployee(ctx, employeeID)
	if err != nil {
		return Target{}, fmt.Errorf("找不到目标员工 %s", employeeID)
	}
	if employee.Status != domain.EmployeeStatusActive {
		return Target{}, fmt.Errorf("目标员工 %s 当前不可用", employeeID)
	}
	if employee.ConversationID == "" {
		return Target{}, fmt.Errorf("目标员工 %s 尚未加入团队会话", employeeID)
	}
	conversation, err := st.GetConversation(ctx, employee.ConversationID)
	if err != nil {
		return Target{}, fmt.Errorf("读取目标员工会话失败")
	}
	for _, participant := range conversation.Participants {
		if strings.TrimSpace(participant.EmployeeID) != string(employeeID) {
			continue
		}
		return Target{
			ConversationID: conversation.ID,
			AgentID:        participant.ID,
			EmployeeID:     employee.ID,
			EmployeeName:   employee.Name,
		}, nil
	}
	return Target{}, fmt.Errorf("目标员工 %s 不在团队会话中，无法创建提醒", employeeID)
}

// CreateTask 校验调度配置、计算首次触发时间并持久化提醒任务。
func CreateTask(ctx context.Context, st store.Store, input CreateInput, now time.Time) (domain.ReminderTask, error) {
	message := strings.TrimSpace(input.Message)
	if message == "" {
		return domain.ReminderTask{}, fmt.Errorf("提醒内容不能为空")
	}
	if input.RepeatCount < 0 {
		return domain.ReminderTask{}, fmt.Errorf("重复次数不能小于 0")
	}
	now = now.UTC()
	task := domain.ReminderTask{
		ID:               domain.NewID("remtask"),
		ConversationID:   input.Target.ConversationID,
		TargetAgentID:    strings.TrimSpace(input.Target.AgentID),
		TargetEmployeeID: input.Target.EmployeeID,
		Message:          message,
		ScheduleType:     input.ScheduleType,
		IntervalSeconds:  input.IntervalSeconds,
		CronExpression:   strings.TrimSpace(input.CronExpression),
		TimeZone:         strings.TrimSpace(input.TimeZone),
		RepeatCount:      input.RepeatCount,
		Status:           domain.ReminderTaskStatusActive,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := PrepareSchedule(&task, now); err != nil {
		return domain.ReminderTask{}, err
	}
	if input.Target.ConversationID == "" || strings.TrimSpace(input.Target.AgentID) == "" {
		return domain.ReminderTask{}, fmt.Errorf("提醒目标无效")
	}
	if err := st.CreateReminderTask(ctx, task); err != nil {
		return domain.ReminderTask{}, fmt.Errorf("创建提醒任务失败: %w", err)
	}
	return task, nil
}
