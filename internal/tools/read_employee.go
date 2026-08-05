package tools

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/permissions"
	"nocode_go/internal/store"
)

const (
	// ReadEmployeeToolName 是读取员工当前工作状态的工具名。
	ReadEmployeeToolName = "read_employee"

	readEmployeeTurnLimit     = 100
	currentWorkSummaryLimit   = 300
	latestEmployeeResultLimit = 1000
)

// ReadEmployeeTool 读取一名可见员工的当前工作状态和最近成果。
type ReadEmployeeTool struct{}

// Spec 返回工具规格。
func (ReadEmployeeTool) Spec() Spec {
	return Spec{
		Name:           ReadEmployeeToolName,
		Description:    "读取一名员工当前是否空闲、排队、工作中、等待授权或正在取消，并返回当前工作摘要和最近成果。employee_id 必须来自 list_employees。",
		PermissionMode: PermissionReadonly,
		Parameters: objectSchema(map[string]any{
			"employee_id": map[string]any{"type": "string", "description": "list_employees 返回的员工工号。"},
		}, []string{"employee_id"}),
	}
}

// Execute 执行工具。
func (ReadEmployeeTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ToolResult{}, err
	}
	employeeID := domain.ID(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "employee_id", "employeeId")))
	if employeeID == "" {
		return domain.ToolResult{}, fmt.Errorf("employee_id is required")
	}
	source, ok := currentEmployee(ctx, exec.Store, exec.Conversation, exec.AgentConfig.ID)
	if !ok {
		return domain.ToolResult{}, fmt.Errorf("当前员工尚未绑定工号，不能查看员工状态")
	}
	target, err := exec.Store.GetEmployee(ctx, employeeID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return domain.ToolResult{}, fmt.Errorf("员工不存在或当前不可查看")
		}
		return domain.ToolResult{}, err
	}
	if target.Status != domain.EmployeeStatusActive || !(permissions.CompanyRolePolicy{}).CanViewEmployee(source, target) {
		return domain.ToolResult{}, fmt.Errorf("员工不存在或当前不可查看")
	}
	if target.ConversationID == "" || strings.TrimSpace(target.ParticipantID) == "" {
		return domain.ToolResult{}, fmt.Errorf("员工当前没有可读取的工作状态")
	}
	conversation, err := exec.Store.GetConversation(ctx, target.ConversationID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return domain.ToolResult{}, fmt.Errorf("员工当前没有可读取的工作状态")
		}
		return domain.ToolResult{}, err
	}
	if !conversationContainsEmployeeParticipant(conversation, target) {
		return domain.ToolResult{}, fmt.Errorf("员工当前没有可读取的工作状态")
	}

	page, err := exec.Store.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{
		Limit:   readEmployeeTurnLimit,
		AgentID: target.ParticipantID,
	})
	if err != nil {
		return domain.ToolResult{}, err
	}
	runs, err := exec.Store.ListRunsByConversation(ctx, conversation.ID)
	if err != nil {
		return domain.ToolResult{}, err
	}

	status, active := employeeCurrentWork(page.Turns)
	latestRun, hasLatestRun := latestEmployeeRun(runs, target.ParticipantID)
	latestResult, latestResultAt := latestVisibleEmployeeResult(page.Turns, target.ParticipantID)
	updatedAt := employeeWorkUpdatedAt(target, conversation, page.Turns, runs, latestResultAt)

	result := readEmployeeResult{
		EmployeeID:         target.ID,
		Name:               target.Name,
		Title:              target.Title,
		TeamID:             target.TeamID,
		TeamName:           target.TeamName,
		WorkStatus:         status,
		NeedsAttention:     status == employeeWorkWaitingPermission,
		CurrentWorkSummary: currentWorkSummary(active),
		LatestResult:       latestResult,
		UpdatedAt:          updatedAt.UTC().Format(time.RFC3339Nano),
	}
	if hasLatestRun {
		result.LatestRunStatus = latestRun.Status
		if latestRun.Status == domain.RunFailed {
			result.FailureSummary = truncateRunes(strings.TrimSpace(latestRun.Error), latestEmployeeResultLimit)
		}
	}
	return jsonToolResult(exec.Call, result)
}

type employeeWorkState string

const (
	employeeWorkIdle              employeeWorkState = "idle"
	employeeWorkQueued            employeeWorkState = "queued"
	employeeWorkWorking           employeeWorkState = "working"
	employeeWorkWaitingPermission employeeWorkState = "waiting_permission"
	employeeWorkCancelling        employeeWorkState = "cancelling"
)

type readEmployeeResult struct {
	EmployeeID         domain.ID         `json:"employee_id"`
	Name               string            `json:"name"`
	Title              string            `json:"title"`
	TeamID             string            `json:"team_id"`
	TeamName           string            `json:"team_name"`
	WorkStatus         employeeWorkState `json:"work_status"`
	NeedsAttention     bool              `json:"needs_attention"`
	CurrentWorkSummary string            `json:"current_work_summary,omitempty"`
	LatestRunStatus    domain.RunStatus  `json:"latest_run_status,omitempty"`
	LatestResult       string            `json:"latest_result,omitempty"`
	FailureSummary     string            `json:"failure_summary,omitempty"`
	UpdatedAt          string            `json:"updated_at"`
}

func conversationContainsEmployeeParticipant(conversation domain.Conversation, employee domain.Employee) bool {
	for _, participant := range conversation.Participants {
		if participant.ID == employee.ParticipantID && participant.EmployeeID == string(employee.ID) {
			return true
		}
	}
	return false
}

func employeeCurrentWork(turns []store.ConversationTurnSnapshot) (employeeWorkState, *store.ConversationTurnSnapshot) {
	status := employeeWorkIdle
	priority := 0
	var selected *store.ConversationTurnSnapshot
	for index := range turns {
		candidate, candidatePriority, active := employeeWorkStateForRunStatus(turns[index].Turn.Status)
		if !active || candidatePriority <= priority {
			continue
		}
		status = candidate
		priority = candidatePriority
		selected = &turns[index]
	}
	return status, selected
}

func employeeWorkStateForRunStatus(status domain.RunStatus) (employeeWorkState, int, bool) {
	switch status {
	case domain.RunWaitingPermission:
		return employeeWorkWaitingPermission, 4, true
	case domain.RunCancelling:
		return employeeWorkCancelling, 3, true
	case domain.RunRunning:
		return employeeWorkWorking, 2, true
	case domain.RunQueued:
		return employeeWorkQueued, 1, true
	default:
		return employeeWorkIdle, 0, false
	}
}

func currentWorkSummary(snapshot *store.ConversationTurnSnapshot) string {
	if snapshot == nil {
		return ""
	}
	for _, item := range snapshot.Items {
		if item.Message == nil || item.Message.ID != snapshot.Turn.TriggerMessageID {
			continue
		}
		if item.Notice != nil && strings.TrimSpace(item.Notice.Summary) != "" {
			return truncateRunes(strings.TrimSpace(item.Notice.Summary), currentWorkSummaryLimit)
		}
		if item.Message.Notice != nil && strings.TrimSpace(item.Message.Notice.Summary) != "" {
			return truncateRunes(strings.TrimSpace(item.Message.Notice.Summary), currentWorkSummaryLimit)
		}
		return truncateRunes(visibleMessageText(*item.Message), currentWorkSummaryLimit)
	}
	return ""
}

func latestEmployeeRun(runs []domain.Run, agentID string) (domain.Run, bool) {
	var latest domain.Run
	found := false
	for _, run := range runs {
		if run.AgentID != agentID {
			continue
		}
		if !found || run.CreatedAt.After(latest.CreatedAt) || (run.CreatedAt.Equal(latest.CreatedAt) && run.ID > latest.ID) {
			latest = run
			found = true
		}
	}
	return latest, found
}

func latestVisibleEmployeeResult(turns []store.ConversationTurnSnapshot, agentID string) (string, time.Time) {
	for turnIndex := len(turns) - 1; turnIndex >= 0; turnIndex-- {
		snapshot := turns[turnIndex]
		if !terminalEmployeeTurn(snapshot.Turn.Status) {
			continue
		}
		for itemIndex := len(snapshot.Items) - 1; itemIndex >= 0; itemIndex-- {
			message := snapshot.Items[itemIndex].Message
			if message == nil || message.AgentID != agentID || message.Role != domain.RoleAssistant || message.ContextOnly {
				continue
			}
			text := visibleMessageText(*message)
			if text == "" {
				continue
			}
			return truncateRunes(text, latestEmployeeResultLimit), message.CreatedAt
		}
	}
	return "", time.Time{}
}

func terminalEmployeeTurn(status domain.RunStatus) bool {
	return status == domain.RunCompleted || status == domain.RunCancelled || status == domain.RunFailed
}

func visibleMessageText(message domain.Message) string {
	if message.ContextOnly || message.Role == domain.RoleTool {
		return ""
	}
	parts := make([]string, 0, len(message.Content))
	for _, block := range message.Content {
		if block.Type != domain.ContentText {
			continue
		}
		if text := strings.TrimSpace(block.Text); text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, "\n")
}

func truncateRunes(value string, limit int) string {
	value = strings.TrimSpace(value)
	if limit <= 0 || value == "" {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

func employeeWorkUpdatedAt(employee domain.Employee, conversation domain.Conversation, turns []store.ConversationTurnSnapshot, runs []domain.Run, latestResultAt time.Time) time.Time {
	updatedAt := latestTime(employee.UpdatedAt, conversation.UpdatedAt, latestResultAt)
	for _, snapshot := range turns {
		updatedAt = latestTime(updatedAt, snapshot.Turn.CreatedAt, snapshot.Turn.StartedAt, snapshot.Turn.FinishedAt)
		for _, item := range snapshot.Items {
			updatedAt = latestTime(updatedAt, item.CreatedAt)
		}
	}
	for _, run := range runs {
		if run.AgentID == employee.ParticipantID {
			updatedAt = latestTime(updatedAt, run.CreatedAt, run.StartedAt, run.FinishedAt)
		}
	}
	return updatedAt
}

func latestTime(values ...time.Time) time.Time {
	var latest time.Time
	for _, value := range values {
		if value.After(latest) {
			latest = value
		}
	}
	return latest
}
