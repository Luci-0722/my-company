package api

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"nocode_go/internal/channels"
	"nocode_go/internal/domain"
	"nocode_go/internal/employees"
	"nocode_go/internal/events"
	"nocode_go/internal/llm"
	"nocode_go/internal/permissions"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
	"nocode_go/internal/tools"
)

func TestHealth(t *testing.T) {
	server := newTestServer()
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/health", nil)

	server.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
}

func TestChairmanTodoAPICreateUpdateArchiveAndList(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()

	create := performJSON(t, handler, http.MethodPost, "/api/chairman-todos", map[string]any{
		"title":              "确认预算",
		"detail":             "需要董事长确认 Q3 预算上限",
		"priority":           "urgent",
		"assigneeEmployeeId": "005",
		"tags":               []string{"预算", "决策"},
	})
	if create.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", create.Code, create.Body.String())
	}
	var created struct {
		Todo domain.ChairmanTodo `json:"todo"`
	}
	decodeBody(t, create, &created)
	if created.Todo.ID == "" || created.Todo.Title != "确认预算" || created.Todo.Source != domain.ChairmanTodoSourceUser {
		t.Fatalf("created todo = %#v", created.Todo)
	}

	update := performJSON(t, handler, http.MethodPatch, "/api/chairman-todos/"+string(created.Todo.ID), map[string]any{
		"status":   "completed",
		"priority": "high",
		"detail":   "董事长已确认预算上限",
	})
	if update.Code != http.StatusOK {
		t.Fatalf("update status = %d body=%s", update.Code, update.Body.String())
	}
	var updated struct {
		Todo domain.ChairmanTodo `json:"todo"`
	}
	decodeBody(t, update, &updated)
	if updated.Todo.Status != domain.ChairmanTodoStatusCompleted || updated.Todo.CompletedAt == nil || updated.Todo.Priority != domain.ChairmanTodoPriorityHigh {
		t.Fatalf("updated todo = %#v", updated.Todo)
	}

	remove := performJSON(t, handler, http.MethodDelete, "/api/chairman-todos/"+string(created.Todo.ID), nil)
	if remove.Code != http.StatusOK {
		t.Fatalf("delete status = %d body=%s", remove.Code, remove.Body.String())
	}
	var archivedBody struct {
		Todo domain.ChairmanTodo `json:"todo"`
	}
	decodeBody(t, remove, &archivedBody)
	if archivedBody.Todo.Status != domain.ChairmanTodoStatusArchived || archivedBody.Todo.ArchivedAt == nil {
		t.Fatalf("archived todo = %#v", archivedBody.Todo)
	}

	list := performJSON(t, handler, http.MethodGet, "/api/chairman-todos", nil)
	if list.Code != http.StatusOK {
		t.Fatalf("list status = %d body=%s", list.Code, list.Body.String())
	}
	var listed struct {
		Todos []domain.ChairmanTodo `json:"todos"`
	}
	decodeBody(t, list, &listed)
	if len(listed.Todos) != 0 {
		t.Fatalf("default list should hide archived todos: %#v", listed.Todos)
	}
}

func TestChairmanTodoAPIRejectsInvalidInput(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()
	empty := performJSON(t, handler, http.MethodPost, "/api/chairman-todos", map[string]any{
		"title": "   ",
	})
	if empty.Code != http.StatusBadRequest {
		t.Fatalf("empty title status = %d body=%s", empty.Code, empty.Body.String())
	}
	invalid := performJSON(t, handler, http.MethodPost, "/api/chairman-todos", map[string]any{
		"title":    "确认计划",
		"status":   "done",
		"priority": "soon",
	})
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid enum status = %d body=%s", invalid.Code, invalid.Body.String())
	}
}

func TestReminderAPIListAndActions(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()
	ctx := context.Background()
	now := time.Now().UTC()
	task := domain.ReminderTask{
		ID:               "remtask-api",
		ConversationID:   "conv-api",
		TargetAgentID:    "agent-api",
		TargetEmployeeID: "emp-api",
		Message:          "检查 API",
		ScheduleType:     domain.ReminderScheduleInterval,
		NextRemindAt:     now.Add(time.Hour),
		IntervalSeconds:  300,
		Status:           domain.ReminderTaskStatusActive,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := server.store.CreateReminderTask(ctx, task); err != nil {
		t.Fatal(err)
	}

	empty := performJSON(t, handler, http.MethodGet, "/api/reminders?status=completed", nil)
	if empty.Code != http.StatusOK {
		t.Fatalf("empty list status = %d body=%s", empty.Code, empty.Body.String())
	}
	var emptyBody struct {
		Reminders []domain.ReminderTask `json:"reminders"`
	}
	decodeBody(t, empty, &emptyBody)
	if len(emptyBody.Reminders) != 0 {
		t.Fatalf("empty reminders = %#v", emptyBody.Reminders)
	}

	list := performJSON(t, handler, http.MethodGet, "/api/reminders", nil)
	if list.Code != http.StatusOK {
		t.Fatalf("list status = %d body=%s", list.Code, list.Body.String())
	}
	var listed struct {
		Reminders []domain.ReminderTask `json:"reminders"`
	}
	decodeBody(t, list, &listed)
	if len(listed.Reminders) != 1 || listed.Reminders[0].ID != task.ID {
		t.Fatalf("listed reminders = %#v", listed.Reminders)
	}

	pause := performJSON(t, handler, http.MethodPost, "/api/reminders/"+string(task.ID)+"/pause", nil)
	if pause.Code != http.StatusOK {
		t.Fatalf("pause status = %d body=%s", pause.Code, pause.Body.String())
	}
	var paused struct {
		Reminder domain.ReminderTask `json:"reminder"`
	}
	decodeBody(t, pause, &paused)
	if paused.Reminder.Status != domain.ReminderTaskStatusPaused {
		t.Fatalf("paused reminder = %#v", paused.Reminder)
	}

	resume := performJSON(t, handler, http.MethodPost, "/api/reminders/"+string(task.ID)+"/resume", nil)
	if resume.Code != http.StatusOK {
		t.Fatalf("resume status = %d body=%s", resume.Code, resume.Body.String())
	}
	var resumed struct {
		Reminder domain.ReminderTask `json:"reminder"`
	}
	decodeBody(t, resume, &resumed)
	if resumed.Reminder.Status != domain.ReminderTaskStatusActive {
		t.Fatalf("resumed reminder = %#v", resumed.Reminder)
	}

	cancel := performJSON(t, handler, http.MethodPost, "/api/reminders/"+string(task.ID)+"/cancel", nil)
	if cancel.Code != http.StatusOK {
		t.Fatalf("cancel status = %d body=%s", cancel.Code, cancel.Body.String())
	}
	var cancelled struct {
		Reminder domain.ReminderTask `json:"reminder"`
	}
	decodeBody(t, cancel, &cancelled)
	if cancelled.Reminder.Status != domain.ReminderTaskStatusCancelled {
		t.Fatalf("cancelled reminder = %#v", cancelled.Reminder)
	}

	archive := performJSON(t, handler, http.MethodPost, "/api/reminders/"+string(task.ID)+"/archive", nil)
	if archive.Code != http.StatusOK {
		t.Fatalf("archive status = %d body=%s", archive.Code, archive.Body.String())
	}
	var archived struct {
		Reminder domain.ReminderTask `json:"reminder"`
	}
	decodeBody(t, archive, &archived)
	if archived.Reminder.Status != domain.ReminderTaskStatusArchived {
		t.Fatalf("archived reminder = %#v", archived.Reminder)
	}

	defaultList := performJSON(t, handler, http.MethodGet, "/api/reminders", nil)
	if defaultList.Code != http.StatusOK {
		t.Fatalf("default list status = %d body=%s", defaultList.Code, defaultList.Body.String())
	}
	var defaultListed struct {
		Reminders []domain.ReminderTask `json:"reminders"`
	}
	decodeBody(t, defaultList, &defaultListed)
	if len(defaultListed.Reminders) != 0 {
		t.Fatalf("default list should hide archived reminders: %#v", defaultListed.Reminders)
	}

	includeArchived := performJSON(t, handler, http.MethodGet, "/api/reminders?includeArchived=true", nil)
	if includeArchived.Code != http.StatusOK {
		t.Fatalf("include archived status = %d body=%s", includeArchived.Code, includeArchived.Body.String())
	}
	var withArchived struct {
		Reminders []domain.ReminderTask `json:"reminders"`
	}
	decodeBody(t, includeArchived, &withArchived)
	if len(withArchived.Reminders) != 1 || withArchived.Reminders[0].Status != domain.ReminderTaskStatusArchived {
		t.Fatalf("include archived reminders = %#v", withArchived.Reminders)
	}

	activeTask := task
	activeTask.ID = "remtask-active-archive"
	activeTask.Status = domain.ReminderTaskStatusActive
	if err := server.store.CreateReminderTask(ctx, activeTask); err != nil {
		t.Fatal(err)
	}
	activeArchive := performJSON(t, handler, http.MethodPost, "/api/reminders/"+string(activeTask.ID)+"/archive", nil)
	if activeArchive.Code != http.StatusBadRequest {
		t.Fatalf("active archive status = %d body=%s", activeArchive.Code, activeArchive.Body.String())
	}
}

func TestReminderAPICreatesTasksForCompanyEmployees(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()
	ctx := context.Background()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:       "conv-reminder-create",
		Title:    "发布团队",
		ThreadID: "thread-reminder-create",
		TeamID:   "team-release",
		Participants: []domain.ConversationAgent{{
			ID: "agent-release", EmployeeID: "0007", Name: "张明", JoinedAt: now,
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := server.store.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	employee := domain.Employee{
		ID: "0007", ParticipantID: "agent-release", ConversationID: conversation.ID,
		TeamID: "team-release", TeamName: "发布团队", Name: "张明", Title: "发布经理",
		Status: domain.EmployeeStatusActive, CreatedAt: now, UpdatedAt: now,
	}
	if err := server.store.CreateEmployee(ctx, employee); err != nil {
		t.Fatal(err)
	}

	create := performJSON(t, handler, http.MethodPost, "/api/reminders", map[string]any{
		"message":          "检查发布进度",
		"targetEmployeeId": "0007",
		"scheduleType":     "interval",
		"intervalSeconds":  300,
		"repeatCount":      1,
	})
	if create.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", create.Code, create.Body.String())
	}
	var created struct {
		Reminder domain.ReminderTask `json:"reminder"`
	}
	decodeBody(t, create, &created)
	if created.Reminder.TargetEmployeeID != employee.ID ||
		created.Reminder.ConversationID != conversation.ID ||
		created.Reminder.TargetAgentID != "agent-release" ||
		created.Reminder.IntervalSeconds != 300 ||
		created.Reminder.RepeatCount != 1 {
		t.Fatalf("created reminder = %#v", created.Reminder)
	}

	cronCreate := performJSON(t, handler, http.MethodPost, "/api/reminders", map[string]any{
		"message":          "整理日报",
		"targetEmployeeId": "0007",
		"scheduleType":     "cron",
		"cronExpression":   "0 0 9 * * *",
		"repeatCount":      0,
	})
	if cronCreate.Code != http.StatusCreated {
		t.Fatalf("cron create status = %d body=%s", cronCreate.Code, cronCreate.Body.String())
	}
	var cronBody struct {
		Reminder domain.ReminderTask `json:"reminder"`
	}
	decodeBody(t, cronCreate, &cronBody)
	if cronBody.Reminder.TimeZone != domain.ReminderSystemTimeZone || cronBody.Reminder.RepeatCount != 0 {
		t.Fatalf("cron reminder = %#v", cronBody.Reminder)
	}

	for _, request := range []map[string]any{
		{"message": "", "targetEmployeeId": "0007", "scheduleType": "interval", "intervalSeconds": 1, "repeatCount": 1},
		{"message": "提醒", "targetEmployeeId": "missing", "scheduleType": "interval", "intervalSeconds": 1, "repeatCount": 1},
		{"message": "提醒", "targetEmployeeId": "0007", "scheduleType": "cron", "cronExpression": "bad", "repeatCount": 1},
		{"message": "提醒", "targetEmployeeId": "0007", "scheduleType": "cron", "cronExpression": "@daily", "timeZone": "Mars/Olympus", "repeatCount": 1},
		{"message": "提醒", "targetEmployeeId": "0007", "scheduleType": "interval", "intervalSeconds": 1, "repeatCount": -1},
	} {
		response := performJSON(t, handler, http.MethodPost, "/api/reminders", request)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("invalid create status = %d body=%s request=%#v", response.Code, response.Body.String(), request)
		}
	}
}

func TestReminderAPIResumeCronSkipsMissedOccurrences(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()
	ctx := context.Background()
	now := time.Now().UTC()
	task := domain.ReminderTask{
		ID:             "remtask-cron-resume",
		ConversationID: "conv-api",
		TargetAgentID:  "agent-api",
		Message:        "恢复 Cron",
		ScheduleType:   domain.ReminderScheduleCron,
		NextRemindAt:   now.Add(-24 * time.Hour),
		CronExpression: "@every 1h",
		TimeZone:       domain.ReminderSystemTimeZone,
		RepeatCount:    5,
		TriggerCount:   2,
		Status:         domain.ReminderTaskStatusPaused,
		CreatedAt:      now.Add(-48 * time.Hour),
		UpdatedAt:      now.Add(-24 * time.Hour),
	}
	if err := server.store.CreateReminderTask(ctx, task); err != nil {
		t.Fatal(err)
	}

	resume := performJSON(t, handler, http.MethodPost, "/api/reminders/"+string(task.ID)+"/resume", nil)
	if resume.Code != http.StatusOK {
		t.Fatalf("resume status = %d body=%s", resume.Code, resume.Body.String())
	}
	var body struct {
		Reminder domain.ReminderTask `json:"reminder"`
	}
	decodeBody(t, resume, &body)
	if body.Reminder.Status != domain.ReminderTaskStatusActive || !body.Reminder.NextRemindAt.After(now) || body.Reminder.TriggerCount != task.TriggerCount {
		t.Fatalf("resumed reminder = %#v", body.Reminder)
	}
}

func TestReminderAPIRejectsResumeAfterRepeatCountReached(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()
	ctx := context.Background()
	now := time.Now().UTC()
	task := domain.ReminderTask{
		ID:              "remtask-repeat-finished",
		ConversationID:  "conv-api",
		TargetAgentID:   "agent-api",
		Message:         "已经完成",
		ScheduleType:    domain.ReminderScheduleInterval,
		NextRemindAt:    now.Add(-time.Hour),
		IntervalSeconds: 10,
		RepeatCount:     1,
		TriggerCount:    1,
		Status:          domain.ReminderTaskStatusPaused,
		CreatedAt:       now.Add(-time.Hour),
		UpdatedAt:       now.Add(-time.Hour),
	}
	if err := server.store.CreateReminderTask(ctx, task); err != nil {
		t.Fatal(err)
	}

	resume := performJSON(t, handler, http.MethodPost, "/api/reminders/"+string(task.ID)+"/resume", nil)
	if resume.Code != http.StatusBadRequest || !strings.Contains(resume.Body.String(), "已经达到重复次数") {
		t.Fatalf("resume status = %d body=%s", resume.Code, resume.Body.String())
	}
}

func TestAddPendingInputUsesRequestedAgent(t *testing.T) {
	server := newTestServer()
	ctx := context.Background()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:       "conv-pending-agent",
		Title:    "待发送团队",
		ThreadID: "thread-pending-agent",
		Participants: []domain.ConversationAgent{
			{ID: "agent-a", Type: "001", Name: "甲", JoinedAt: now},
			{ID: "agent-b", Type: "001", Name: "乙", JoinedAt: now},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := server.store.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	if err := server.store.CreateRun(ctx, domain.Run{
		ID: "run-pending-agent", ConversationID: conversation.ID, AgentID: "agent-b",
		Status: domain.RunRunning, CreatedAt: now, StartedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	response := performJSON(t, server.Routes(), http.MethodPost, "/api/conversations/conv-pending-agent/pending-inputs", map[string]any{
		"agent_id": "agent-b",
		"content":  "插入当前运行",
	})

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	messages, err := server.store.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 0 {
		t.Fatalf("调整方向不能提前写入独立消息流：%#v", messages)
	}
	batch, err := server.store.ClaimAgentInboxMessages(ctx, conversation.ID, "agent-b", domain.AgentInboxModeSteer, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if len(batch.Entries) != 1 || batch.Entries[0].AgentID != "agent-b" || batch.Entries[0].Content != "插入当前运行" || batch.Entries[0].Source != domain.AgentInboxSourceHumanSteer {
		t.Fatalf("steer inbox = %#v", batch.Entries)
	}
	if err := server.store.AckAgentInboxClaim(ctx, batch.ClaimID); err != nil {
		t.Fatal(err)
	}
	otherBatch, err := server.store.ClaimAgentInboxMessages(ctx, conversation.ID, "agent-a", domain.AgentInboxModeSteer, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	other := otherBatch.Entries
	if len(other) != 0 {
		t.Fatalf("default agent inbox should be empty, got %#v", other)
	}
	page, err := server.store.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Turns) != 0 {
		t.Fatalf("调整方向不能创建新的排队 Turn：%#v", page.Turns)
	}
}

func TestAddPendingInputRejectsUnknownAgent(t *testing.T) {
	server := newTestServer()
	ctx := context.Background()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:       "conv-pending-unknown",
		Title:    "待发送团队",
		ThreadID: "thread-pending-unknown",
		Participants: []domain.ConversationAgent{
			{ID: "agent-a", Type: "001", Name: "甲", JoinedAt: now},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := server.store.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}

	response := performJSON(t, server.Routes(), http.MethodPost, "/api/conversations/conv-pending-unknown/pending-inputs", map[string]any{
		"agent_id": "missing-agent",
		"content":  "不会发送",
	})

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
}

func TestV1AddPendingInputUsesRequestedAgent(t *testing.T) {
	server := newTestServer()
	ctx := context.Background()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:       "conv-v1-pending-agent",
		Title:    "待发送团队",
		ThreadID: "thread-v1-pending-agent",
		Participants: []domain.ConversationAgent{
			{ID: "agent-a", Type: "001", Name: "甲", JoinedAt: now},
			{ID: "agent-b", Type: "001", Name: "乙", JoinedAt: now},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := server.store.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}

	response := performJSON(t, server.Routes(), http.MethodPost, "/v1/conversations/conv-v1-pending-agent/pending-inputs", map[string]any{
		"agent_id": "agent-b",
		"text":     "插入当前运行",
	})

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	messages, err := server.store.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].AgentID != "agent-b" || messages[0].Content[0].Text != "插入当前运行" || messages[0].TurnID == "" {
		t.Fatalf("messages = %#v", messages)
	}
}

func TestDeliverReminderUsesDirectSystemMessage(t *testing.T) {
	server := newTestServer()
	ctx := context.Background()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:       "conv-reminder-direct",
		Title:    "提醒团队",
		ThreadID: "thread-reminder-direct",
		Participants: []domain.ConversationAgent{
			{ID: "main", Type: "001", Name: "负责人", JoinedAt: now},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := server.store.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	server.gateway.StartRun = func(runID domain.ID, input runtime.RunInput) {
		if err := server.store.CreateRun(ctx, domain.Run{ID: runID, ConversationID: input.ConversationID, AgentID: string(input.AgentID), Status: domain.RunQueued, CreatedAt: now}); err != nil {
			t.Fatal(err)
		}
	}

	if err := server.DeliverReminder(ctx, conversation.ID, "main", "定时提醒：检查日报"); err != nil {
		t.Fatal(err)
	}
	messages, err := server.store.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 {
		t.Fatalf("messages = %#v", messages)
	}
	content := messages[0].Content[0].Text
	if !strings.HasPrefix(content, "<system message> 定时提醒：检查日报") {
		t.Fatalf("content = %q", content)
	}
	if strings.Contains(content, "agent_message_notice") || strings.Contains(content, `来自 ""`) {
		t.Fatalf("reminder should be direct system message: %q", content)
	}
}

func TestStartTrackedRunMarksReservationFailedWhenRuntimeCannotStart(t *testing.T) {
	server := newTestServer()
	server.runtime.LLM = nil
	ctx := context.Background()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:   "conv-start-failure",
		Kind: domain.ConversationKindCompany,
		Participants: []domain.ConversationAgent{{
			ID: "assistant", Type: "005", Name: "苏晚", Role: domain.EmployeeRoleExecutiveAssistant,
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := server.store.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	message := domain.Message{
		ID: "msg-start-failure", ConversationID: conversation.ID, AgentID: "assistant",
		Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "开始"}}, CreatedAt: now,
	}
	if err := server.store.AddMessage(ctx, message); err != nil {
		t.Fatal(err)
	}
	run := domain.Run{
		ID: "run-start-failure", ConversationID: conversation.ID, AgentID: "assistant",
		TurnID: message.ID, Status: domain.RunQueued, CreatedAt: now,
	}
	if err := server.store.CreateRun(ctx, run); err != nil {
		t.Fatal(err)
	}

	server.StartTrackedRun(run.ID, runtime.RunInput{
		RunID: run.ID, ConversationID: conversation.ID, AgentID: "assistant", MessageID: message.ID,
	})

	deadline := time.Now().Add(time.Second)
	for {
		stored, err := server.store.GetRun(ctx, run.ID)
		if err != nil {
			t.Fatal(err)
		}
		if stored.Status == domain.RunFailed {
			if stored.FinishedAt.IsZero() || stored.Error == "" {
				t.Fatalf("failed run = %#v", stored)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("run remained %s", stored.Status)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func mobileSecretaryTestRoutes(server *Server) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/mobile/secretary", server.handleMobileSecretary)
	mux.HandleFunc("POST /api/mobile/secretary/messages", server.handleMobileSecretaryMessage)
	return mux
}

func TestMobileSecretaryReturnsSnapshot(t *testing.T) {
	server := newTestServer()
	ctx := context.Background()
	now := time.Now().UTC()
	for _, conversation := range []domain.Conversation{
		{
			ID:    "conv-team",
			Kind:  domain.ConversationKindTeam,
			Title: "普通团队",
			Participants: []domain.ConversationAgent{{
				ID: "wrong-assistant", Name: "错误秘书", Role: domain.EmployeeRoleExecutiveAssistant,
			}},
			CreatedAt: now,
			UpdatedAt: now,
		},
		{
			ID:    "conv-company",
			Kind:  domain.ConversationKindCompany,
			Title: "董事长办公室",
			Participants: []domain.ConversationAgent{{
				ID: "assistant", Name: "苏晚", Title: "董事长秘书", Appearance: "assistant-01", Role: domain.EmployeeRoleExecutiveAssistant,
			}},
			CreatedAt: now,
			UpdatedAt: now,
		},
	} {
		if err := server.store.CreateConversation(ctx, conversation); err != nil {
			t.Fatalf("create conversation %s: %v", conversation.ID, err)
		}
	}
	for _, message := range []domain.Message{
		{ID: "msg-system", ConversationID: "conv-company", AgentID: "assistant", Role: domain.RoleSystem, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "系统指令"}}, CreatedAt: now},
		{ID: "msg-1", ConversationID: "conv-company", AgentID: "assistant", Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "整理今日待办"}}, CreatedAt: now.Add(time.Second)},
		{ID: "msg-tool", ConversationID: "conv-company", AgentID: "assistant", Role: domain.RoleTool, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "工具结果"}}, CreatedAt: now.Add(2 * time.Second)},
		{ID: "msg-2", ConversationID: "conv-company", AgentID: "assistant", Role: domain.RoleAssistant, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "已经整理完成"}}, CreatedAt: now.Add(3 * time.Second)},
	} {
		if err := server.store.AddMessage(ctx, message); err != nil {
			t.Fatalf("add message %s: %v", message.ID, err)
		}
	}
	if err := server.store.CreateRun(ctx, domain.Run{
		ID: "run-queued", ConversationID: "conv-company", AgentID: "assistant", TurnID: "msg-1", Status: domain.RunQueued, CreatedAt: now,
	}); err != nil {
		t.Fatalf("create run: %v", err)
	}

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/mobile/secretary", nil)
	mobileSecretaryTestRoutes(server).ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d body=%s", response.Code, http.StatusOK, response.Body.String())
	}
	var body struct {
		ConversationID string `json:"conversationId"`
		Secretary      struct {
			ID         string `json:"id"`
			Name       string `json:"name"`
			Title      string `json:"title"`
			Appearance string `json:"appearance"`
		} `json:"secretary"`
		Messages []struct {
			ID        string      `json:"id"`
			Role      domain.Role `json:"role"`
			Content   string      `json:"content"`
			CreatedAt time.Time   `json:"createdAt"`
		} `json:"messages"`
		IsRunning bool `json:"isRunning"`
	}
	decodeBody(t, response, &body)
	if body.ConversationID != "conv-company" {
		t.Fatalf("conversationId = %q", body.ConversationID)
	}
	if body.Secretary.ID != "assistant" || body.Secretary.Name != "苏晚" || body.Secretary.Title != "董事长秘书" || body.Secretary.Appearance != "assistant-01" {
		t.Fatalf("secretary = %#v", body.Secretary)
	}
	if len(body.Messages) != 2 {
		t.Fatalf("messages = %#v", body.Messages)
	}
	if body.Messages[0].ID != "msg-1" || body.Messages[0].Role != domain.RoleUser || body.Messages[0].Content != "整理今日待办" || body.Messages[0].CreatedAt.IsZero() {
		t.Fatalf("first message = %#v", body.Messages[0])
	}
	if body.Messages[1].ID != "msg-2" || body.Messages[1].Role != domain.RoleAssistant || body.Messages[1].Content != "已经整理完成" || body.Messages[1].CreatedAt.IsZero() {
		t.Fatalf("second message = %#v", body.Messages[1])
	}
	if !body.IsRunning {
		t.Fatal("isRunning = false, want true")
	}
}

func TestMobileSecretaryUsesNewestCompanyConversationForSnapshotAndPost(t *testing.T) {
	server := newTestServer()
	ctx := context.Background()
	now := time.Now().UTC()
	older := domain.Conversation{
		ID:    "conv-company-older",
		Kind:  domain.ConversationKindCompany,
		Title: "旧董事长办公室",
		Participants: []domain.ConversationAgent{{
			ID: "assistant-older", Name: "旧秘书", Title: "董事长秘书", Appearance: "style-01", Role: domain.EmployeeRoleExecutiveAssistant,
		}},
		CreatedAt: now.Add(-2 * time.Hour),
		UpdatedAt: now.Add(-time.Hour),
	}
	newer := domain.Conversation{
		ID:    "conv-company-newer",
		Kind:  domain.ConversationKindCompany,
		Title: "当前董事长办公室",
		Participants: []domain.ConversationAgent{{
			ID: "assistant-newer", Name: "当前秘书", Title: "董事长秘书", Appearance: "style-04", Role: domain.EmployeeRoleExecutiveAssistant,
		}},
		CreatedAt: now.Add(-time.Hour),
		UpdatedAt: now,
	}
	for _, conversation := range []domain.Conversation{newer, older} {
		if err := server.store.CreateConversation(ctx, conversation); err != nil {
			t.Fatal(err)
		}
	}
	for _, message := range []domain.Message{
		{ID: "msg-older", ConversationID: older.ID, AgentID: "assistant-older", Role: domain.RoleAssistant, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "旧会话消息"}}, CreatedAt: now.Add(-time.Hour)},
		{ID: "msg-newer", ConversationID: newer.ID, AgentID: "assistant-newer", Role: domain.RoleAssistant, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "当前会话消息"}}, CreatedAt: now},
	} {
		if err := server.store.AddMessage(ctx, message); err != nil {
			t.Fatal(err)
		}
	}
	orderedStore := &mobileSecretaryOrderedStore{
		Store:         server.store,
		conversations: []domain.Conversation{older, newer},
	}
	server.store = orderedStore
	server.gateway.Store = orderedStore

	getResponse := httptest.NewRecorder()
	getRequest := httptest.NewRequest(http.MethodGet, "/api/mobile/secretary", nil)
	mobileSecretaryTestRoutes(server).ServeHTTP(getResponse, getRequest)

	if getResponse.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want %d body=%s", getResponse.Code, http.StatusOK, getResponse.Body.String())
	}
	var snapshot struct {
		ConversationID string `json:"conversationId"`
		Secretary      struct {
			ID         string `json:"id"`
			Name       string `json:"name"`
			Appearance string `json:"appearance"`
			AvatarURL  string `json:"avatarUrl"`
		} `json:"secretary"`
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	decodeBody(t, getResponse, &snapshot)
	if snapshot.ConversationID != string(newer.ID) {
		t.Fatalf("conversationId = %q, want %q", snapshot.ConversationID, newer.ID)
	}
	if snapshot.Secretary.ID != "assistant-newer" || snapshot.Secretary.Name != "当前秘书" || snapshot.Secretary.Appearance != "assistant-01" || snapshot.Secretary.AvatarURL != "/assets/office-sprites/characters/assistant-01/standing/character-assistant-01-standing.png" {
		t.Fatalf("secretary = %#v", snapshot.Secretary)
	}
	if len(snapshot.Messages) != 1 || snapshot.Messages[0].ID != "msg-newer" {
		t.Fatalf("messages = %#v", snapshot.Messages)
	}

	var startedInput runtime.RunInput
	server.gateway.StartRun = func(_ domain.ID, input runtime.RunInput) {
		startedInput = input
	}
	postData, err := json.Marshal(map[string]string{"content": "发送到当前会话"})
	if err != nil {
		t.Fatal(err)
	}
	postResponse := httptest.NewRecorder()
	postRequest := httptest.NewRequest(http.MethodPost, "/api/mobile/secretary/messages", bytes.NewReader(postData))
	postRequest.Header.Set("Content-Type", "application/json")
	mobileSecretaryTestRoutes(server).ServeHTTP(postResponse, postRequest)

	if postResponse.Code != http.StatusAccepted {
		t.Fatalf("POST status = %d, want %d body=%s", postResponse.Code, http.StatusAccepted, postResponse.Body.String())
	}
	if startedInput.ConversationID != newer.ID || startedInput.AgentID != "assistant-newer" {
		t.Fatalf("started input = %#v", startedInput)
	}
	newerMessages, err := server.store.ListMessages(ctx, newer.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(newerMessages) != 2 || newerMessages[1].AgentID != "assistant-newer" || contentText(newerMessages[1].Content) != "发送到当前会话" {
		t.Fatalf("newer messages = %#v", newerMessages)
	}
	olderMessages, err := server.store.ListMessages(ctx, older.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(olderMessages) != 1 {
		t.Fatalf("older messages = %#v", olderMessages)
	}
}

func TestMobileSecretaryUsesConversationIDToBreakUpdatedAtTie(t *testing.T) {
	server := newTestServer()
	ctx := context.Background()
	now := time.Now().UTC()
	preferred := domain.Conversation{
		ID:           "conv-company-a",
		Kind:         domain.ConversationKindCompany,
		Participants: []domain.ConversationAgent{{ID: "assistant-a", Role: domain.EmployeeRoleExecutiveAssistant}},
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	other := domain.Conversation{
		ID:           "conv-company-z",
		Kind:         domain.ConversationKindCompany,
		Participants: []domain.ConversationAgent{{ID: "assistant-z", Role: domain.EmployeeRoleExecutiveAssistant}},
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	for _, conversation := range []domain.Conversation{other, preferred} {
		if err := server.store.CreateConversation(ctx, conversation); err != nil {
			t.Fatal(err)
		}
	}
	server.store = &mobileSecretaryOrderedStore{
		Store:         server.store,
		conversations: []domain.Conversation{other, preferred},
	}

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/mobile/secretary", nil)
	mobileSecretaryTestRoutes(server).ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d body=%s", response.Code, http.StatusOK, response.Body.String())
	}
	var body struct {
		ConversationID string `json:"conversationId"`
	}
	decodeBody(t, response, &body)
	if body.ConversationID != string(preferred.ID) {
		t.Fatalf("conversationId = %q, want %q", body.ConversationID, preferred.ID)
	}
}

type mobileSecretaryOrderedStore struct {
	store.Store
	conversations []domain.Conversation
}

func (s *mobileSecretaryOrderedStore) ListConversations(context.Context) ([]domain.Conversation, error) {
	return append([]domain.Conversation(nil), s.conversations...), nil
}

func TestMobileSecretaryReturnsNewest100MessagesChronologically(t *testing.T) {
	server := newTestServer()
	ctx := context.Background()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:    "conv-company-history",
		Kind:  domain.ConversationKindCompany,
		Title: "董事长办公室",
		Participants: []domain.ConversationAgent{{
			ID: "assistant-history", Name: "苏晚", Title: "董事长秘书", Role: domain.EmployeeRoleExecutiveAssistant,
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := server.store.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for index := 0; index < 105; index++ {
		role := domain.RoleUser
		if index%2 == 1 {
			role = domain.RoleAssistant
		}
		message := domain.Message{
			ID:             domain.ID(fmt.Sprintf("msg-%03d", index)),
			ConversationID: conversation.ID,
			AgentID:        "assistant-history",
			Role:           role,
			Content:        []domain.ContentBlock{{Type: domain.ContentText, Text: fmt.Sprintf("消息 %03d", index)}},
			CreatedAt:      now.Add(time.Duration(index) * time.Second),
		}
		if err := server.store.AddMessage(ctx, message); err != nil {
			t.Fatalf("add message %d: %v", index, err)
		}
		if index == 52 {
			for _, excluded := range []domain.Message{
				{ID: "msg-system-history", ConversationID: conversation.ID, AgentID: "assistant-history", Role: domain.RoleSystem, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "系统指令"}}, CreatedAt: now.Add(52*time.Second + time.Millisecond)},
				{ID: "msg-tool-history", ConversationID: conversation.ID, AgentID: "assistant-history", Role: domain.RoleTool, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "工具结果"}}, CreatedAt: now.Add(52*time.Second + 2*time.Millisecond)},
			} {
				if err := server.store.AddMessage(ctx, excluded); err != nil {
					t.Fatalf("add excluded message %s: %v", excluded.ID, err)
				}
			}
		}
	}

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/mobile/secretary", nil)
	mobileSecretaryTestRoutes(server).ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d body=%s", response.Code, http.StatusOK, response.Body.String())
	}
	var body struct {
		Messages []struct {
			ID        string    `json:"id"`
			CreatedAt time.Time `json:"createdAt"`
		} `json:"messages"`
	}
	decodeBody(t, response, &body)
	if len(body.Messages) != 100 {
		t.Fatalf("message count = %d, want 100", len(body.Messages))
	}
	for index, message := range body.Messages {
		wantID := fmt.Sprintf("msg-%03d", index+5)
		if message.ID != wantID {
			t.Fatalf("message %d id = %q, want %q", index, message.ID, wantID)
		}
		if index > 0 && message.CreatedAt.Before(body.Messages[index-1].CreatedAt) {
			t.Fatalf("messages not chronological at %d: %s before %s", index, message.CreatedAt, body.Messages[index-1].CreatedAt)
		}
	}
}

func TestMobileSecretarySortsOutOfOrderMessagesBeforeKeepingNewest100(t *testing.T) {
	server := newTestServer()
	ctx := context.Background()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:    "conv-company-out-of-order-history",
		Kind:  domain.ConversationKindCompany,
		Title: "董事长办公室",
		Participants: []domain.ConversationAgent{{
			ID: "assistant-out-of-order", Name: "苏晚", Title: "董事长秘书", Role: domain.EmployeeRoleExecutiveAssistant,
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := server.store.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for index := 101; index >= 0; index-- {
		role := domain.RoleUser
		if index%2 == 1 {
			role = domain.RoleAssistant
		}
		createdAt := now.Add(time.Duration(index) * time.Second)
		if index == 50 || index == 51 {
			createdAt = now.Add(50 * time.Second)
		}
		if err := server.store.AddMessage(ctx, domain.Message{
			ID:             domain.ID(fmt.Sprintf("msg-out-of-order-%03d", index)),
			ConversationID: conversation.ID,
			AgentID:        "assistant-out-of-order",
			Role:           role,
			Content:        []domain.ContentBlock{{Type: domain.ContentText, Text: fmt.Sprintf("消息 %03d", index)}},
			CreatedAt:      createdAt,
		}); err != nil {
			t.Fatalf("add message %d: %v", index, err)
		}
	}

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/mobile/secretary", nil)
	mobileSecretaryTestRoutes(server).ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d body=%s", response.Code, http.StatusOK, response.Body.String())
	}
	var body struct {
		Messages []struct {
			ID        string    `json:"id"`
			CreatedAt time.Time `json:"createdAt"`
		} `json:"messages"`
	}
	decodeBody(t, response, &body)
	if len(body.Messages) != 100 {
		t.Fatalf("message count = %d, want 100", len(body.Messages))
	}
	for index, message := range body.Messages {
		wantID := fmt.Sprintf("msg-out-of-order-%03d", index+2)
		if message.ID != wantID {
			t.Fatalf("message %d id = %q, want %q", index, message.ID, wantID)
		}
		if index > 0 {
			previous := body.Messages[index-1]
			if message.CreatedAt.Before(previous.CreatedAt) ||
				(message.CreatedAt.Equal(previous.CreatedAt) && message.ID < previous.ID) {
				t.Fatalf("messages not deterministically chronological at %d: %#v after %#v", index, message, previous)
			}
		}
	}
}

func TestMobileSecretaryAvatarURLUsesDirectOfficeStyle(t *testing.T) {
	agent := domain.ConversationAgent{
		ID:         "assistant-direct",
		Name:       "当前秘书",
		Title:      "董事长秘书",
		Appearance: "style-04",
		Role:       domain.EmployeeRoleExecutiveAssistant,
	}

	if got := mobileSecretaryAvatarURL(agent); got != "/assets/office-sprites/characters/style-04/standing/character-style-04-standing.png" {
		t.Fatalf("avatarUrl = %q", got)
	}
}

func TestMobileSecretaryAvatarURLFallsBackForCurrentAssistantFixture(t *testing.T) {
	profile := mobileSecretaryProfileSnapshot(t, domain.ConversationAgent{
		ID:         "assistant",
		Name:       "苏晚",
		Title:      "董事长秘书",
		Appearance: "assistant-01",
		Role:       domain.EmployeeRoleExecutiveAssistant,
	})

	if profile.Appearance != "assistant-01" {
		t.Fatalf("appearance = %q", profile.Appearance)
	}
	wantAvatarURL := "/assets/office-sprites/characters/assistant-01/standing/character-assistant-01-standing.png"
	if profile.AvatarURL != wantAvatarURL {
		t.Fatalf("avatarUrl = %q", profile.AvatarURL)
	}
}

type mobileSecretaryProfileTestResponse struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Title      string `json:"title"`
	Appearance string `json:"appearance"`
	AvatarURL  string `json:"avatarUrl"`
}

func mobileSecretaryProfileSnapshot(t *testing.T, participant domain.ConversationAgent) mobileSecretaryProfileTestResponse {
	t.Helper()
	server := newTestServer()
	ctx := context.Background()
	settings, err := server.store.GetSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.Company.Assistant = domain.AssistantProfile{
		AgentID:    "settings-assistant",
		Name:       "设置中的秘书",
		Title:      "设置岗位",
		Appearance: "style-08",
	}
	if err := server.store.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:           domain.ID("conv-" + participant.ID),
		Kind:         domain.ConversationKindCompany,
		Title:        "董事长办公室",
		Participants: []domain.ConversationAgent{participant},
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := server.store.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/mobile/secretary", nil)
	mobileSecretaryTestRoutes(server).ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Secretary mobileSecretaryProfileTestResponse `json:"secretary"`
	}
	decodeBody(t, response, &body)
	return body.Secretary
}

func TestMobileSecretaryRejectsBlankMessage(t *testing.T) {
	server := newTestServer()
	data, err := json.Marshal(map[string]string{"content": "  \n\t  "})
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/mobile/secretary/messages", bytes.NewReader(data))
	request.Header.Set("Content-Type", "application/json")

	mobileSecretaryTestRoutes(server).ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d body=%s", response.Code, http.StatusBadRequest, response.Body.String())
	}
	var body struct {
		Error string `json:"error"`
	}
	decodeBody(t, response, &body)
	if body.Error != "消息内容不能为空" {
		t.Fatalf("error = %q", body.Error)
	}
}

func TestMobileSecretaryRejectsOversizedMessage(t *testing.T) {
	server := newTestServer()
	data, err := json.Marshal(map[string]string{"content": strings.Repeat("x", 64<<10)})
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/mobile/secretary/messages", bytes.NewReader(data))
	request.Header.Set("Content-Type", "application/json")

	mobileSecretaryTestRoutes(server).ServeHTTP(response, request)

	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d body=%s", response.Code, http.StatusRequestEntityTooLarge, response.Body.String())
	}
	var body struct {
		Error string `json:"error"`
	}
	decodeBody(t, response, &body)
	if body.Error != "消息内容过大" {
		t.Fatalf("error = %q", body.Error)
	}
}

func TestMobileSecretaryCreatesUserMessageAndRun(t *testing.T) {
	server := newTestServer()
	ctx := context.Background()
	now := time.Now().UTC()
	settings, err := server.store.GetSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.Company.Assistant.ReasoningEffort = "high"
	if err := server.store.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	conversation := domain.Conversation{
		ID:    "conv-company",
		Kind:  domain.ConversationKindCompany,
		Title: "董事长办公室",
		Participants: []domain.ConversationAgent{
			{ID: "assistant", Name: "苏晚", Title: "董事长秘书", Role: domain.EmployeeRoleExecutiveAssistant},
			{ID: "leader", Name: "团队负责人", Role: domain.EmployeeRoleTeamLeader},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := server.store.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	var startedInput runtime.RunInput
	server.gateway.StartRun = func(runID domain.ID, input runtime.RunInput) {
		startedInput = input
		if err := server.store.CreateRun(ctx, domain.Run{
			ID:             runID,
			ConversationID: input.ConversationID,
			AgentID:        string(input.AgentID),
			TurnID:         input.TurnID,
			Status:         domain.RunQueued,
			CreatedAt:      now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	data, err := json.Marshal(map[string]string{"content": "  整理今日待办  "})
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/mobile/secretary/messages", bytes.NewReader(data))
	request.Header.Set("Content-Type", "application/json")

	mobileSecretaryTestRoutes(server).ServeHTTP(response, request)

	if response.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d body=%s", response.Code, http.StatusAccepted, response.Body.String())
	}
	var body struct {
		Message struct {
			ID             string      `json:"id"`
			ConversationID string      `json:"conversationId"`
			AgentID        string      `json:"agentId"`
			Role           domain.Role `json:"role"`
			Content        string      `json:"content"`
			CreatedAt      time.Time   `json:"createdAt"`
		} `json:"message"`
		Run *struct {
			ID             string           `json:"id"`
			ConversationID string           `json:"conversationId"`
			AgentID        string           `json:"agentId"`
			Status         domain.RunStatus `json:"status"`
		} `json:"run"`
	}
	decodeBody(t, response, &body)
	if body.Message.ID == "" || body.Message.ConversationID != "conv-company" || body.Message.AgentID != "assistant" || body.Message.Role != domain.RoleUser || body.Message.Content != "整理今日待办" || body.Message.CreatedAt.IsZero() {
		t.Fatalf("message = %#v", body.Message)
	}
	if body.Run == nil || body.Run.ID == "" || body.Run.ConversationID != "conv-company" || body.Run.AgentID != "assistant" || body.Run.Status != domain.RunQueued {
		t.Fatalf("run = %#v", body.Run)
	}
	if startedInput.ConversationID != "conv-company" || startedInput.AgentID != "assistant" || startedInput.MessageID != domain.ID(body.Message.ID) {
		t.Fatalf("started input = %#v", startedInput)
	}
	if startedInput.ReasoningEffort != "high" || startedInput.ToolPermissionMode != runtime.ToolPermissionFullAccess {
		t.Fatalf("run settings = reasoning %q permission %q", startedInput.ReasoningEffort, startedInput.ToolPermissionMode)
	}
	messages, err := server.store.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].AgentID != "assistant" || contentText(messages[0].Content) != "整理今日待办" {
		t.Fatalf("stored messages = %#v", messages)
	}
}

func TestMobileSecretaryRejectsMessageWhenSecretaryIsBusy(t *testing.T) {
	server := newTestServer()
	ctx := context.Background()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:    "conv-company-active",
		Kind:  domain.ConversationKindCompany,
		Title: "董事长办公室",
		Participants: []domain.ConversationAgent{{
			ID: "assistant-active", Name: "苏晚", Title: "董事长秘书", Role: domain.EmployeeRoleExecutiveAssistant,
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := server.store.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	activeRun := domain.Run{
		ID:             "run-active",
		ConversationID: conversation.ID,
		AgentID:        "assistant-active",
		TurnID:         "turn-original",
		Status:         domain.RunRunning,
		CreatedAt:      now,
		StartedAt:      now,
	}
	if err := server.store.CreateRun(ctx, activeRun); err != nil {
		t.Fatal(err)
	}
	startedNewRun := false
	server.gateway.StartRun = func(domain.ID, runtime.RunInput) {
		startedNewRun = true
	}
	data, err := json.Marshal(map[string]string{"content": "追加一项待办"})
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/mobile/secretary/messages", bytes.NewReader(data))
	request.Header.Set("Content-Type", "application/json")

	mobileSecretaryTestRoutes(server).ServeHTTP(response, request)

	if response.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d body=%s", response.Code, http.StatusConflict, response.Body.String())
	}
	var body struct {
		Error string `json:"error"`
	}
	decodeBody(t, response, &body)
	if body.Error != "秘书正在处理上一条消息，请稍后再发" {
		t.Fatalf("error = %q", body.Error)
	}
	if startedNewRun {
		t.Fatal("unexpected new run start")
	}
	queuedBatch, err := server.inbox.Claim(ctx, conversation.ID, "assistant-active", domain.AgentInboxModeQueued)
	if err != nil {
		t.Fatal(err)
	}
	queued := queuedBatch.Entries
	if len(queued) != 0 {
		t.Fatalf("queued messages = %#v", queued)
	}
	messages, err := server.store.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 0 {
		t.Fatalf("stored messages = %#v", messages)
	}
}

func TestWriteSSEUsesCompatEventName(t *testing.T) {
	response := httptest.NewRecorder()

	writeSSE(response, domain.Event{
		Sequence: 42,
		Type:     domain.EventToolFailed,
		RunID:    "run-1",
		Payload: map[string]any{
			"toolCallId":    "tool-1",
			"name":          "read",
			"resultSummary": "错误：boom",
		},
	})

	body := response.Body.String()
	if !strings.Contains(body, "event: tool.completed") {
		t.Fatalf("expected compat event name, got %q", body)
	}
	if strings.Contains(body, "event: tool.failed") {
		t.Fatalf("unexpected raw event name, got %q", body)
	}
	if !strings.Contains(body, `"displayName":"读取文件"`) || !strings.Contains(body, `"groupId":"workspace_read"`) {
		t.Fatalf("tool SSE missing catalog metadata: %q", body)
	}
	if !strings.Contains(body, "id: 42\n") {
		t.Fatalf("expected SSE reconnect cursor, got %q", body)
	}
}

func TestConversationEventCursorPrefersLastEventID(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/conversations/conv/events?after=12", nil)
	request.Header.Set("Last-Event-ID", "18")
	if cursor := conversationEventCursor(request, 12); cursor != 18 {
		t.Fatalf("cursor = %d, want 18", cursor)
	}
	request.Header.Set("Last-Event-ID", "8")
	if cursor := conversationEventCursor(request, 12); cursor != 12 {
		t.Fatalf("cursor = %d, want 12", cursor)
	}
}

func TestConversationEventStreamResumesAfterLastEventID(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	base := time.Date(2026, 8, 24, 18, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-sse-resume", Title: "SSE 重连", CreatedAt: base, UpdatedAt: base}
	if err := memory.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	turn := domain.ConversationTurn{ID: "turn-sse-resume", ConversationID: conversation.ID, AgentID: "agent-sse", Status: domain.RunCompleted, Source: domain.ConversationTurnSource{Kind: domain.ConversationTurnSourceHuman}, CreatedAt: base}
	message := domain.Message{ID: "msg-sse-resume", ConversationID: conversation.ID, AgentID: "agent-sse", Role: domain.RoleUser, TurnID: turn.ID, CreatedAt: base}
	if err := memory.CreateConversationTurnWithMessage(ctx, turn, message); err != nil {
		t.Fatal(err)
	}
	run := domain.Run{ID: "run-sse-resume", ConversationID: conversation.ID, AgentID: "agent-sse", TurnID: turn.ID, Status: domain.RunCompleted, CreatedAt: base}
	if err := memory.CreateRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	for index, text := range []string{"第一段", "第二段", "第三段"} {
		event := domain.Event{
			ID: domain.ID(fmt.Sprintf("event-sse-%d", index+1)), Type: domain.EventAssistantDelta,
			RunID: run.ID, ConversationID: conversation.ID, Payload: map[string]any{"text": text}, CreatedAt: base.Add(time.Duration(index+1) * time.Second),
		}
		if err := memory.AppendEvent(ctx, event); err != nil {
			t.Fatal(err)
		}
	}

	server := NewServer(memory, events.NewMemoryBus(), &runtime.Runtime{Store: memory}, permissions.NewInteractiveService())
	httpServer := httptest.NewServer(server.Routes())
	defer httpServer.Close()
	requestContext, cancel := context.WithCancel(context.Background())
	defer cancel()
	request, err := http.NewRequestWithContext(requestContext, http.MethodGet, httpServer.URL+"/api/conversations/"+string(conversation.ID)+"/events?after=0", nil)
	if err != nil {
		t.Fatal(err)
	}
	// 触发消息占用序号 1，前三个增量事件依次为 2、3、4；重连时只应补发序号 4。
	request.Header.Set("Last-Event-ID", "3")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	reader := bufio.NewReader(response.Body)
	var block strings.Builder
	for {
		line, readErr := reader.ReadString('\n')
		if readErr != nil {
			t.Fatal(readErr)
		}
		block.WriteString(line)
		if line == "\n" {
			break
		}
	}
	cancel()
	got := block.String()
	if !strings.Contains(got, "id: 4\n") || !strings.Contains(got, `"text":"第三段"`) {
		t.Fatalf("重连后未从下一条事件继续: %q", got)
	}
	if strings.Contains(got, `"text":"第一段"`) || strings.Contains(got, `"text":"第二段"`) {
		t.Fatalf("重连后重复补发旧事件: %q", got)
	}
}

func runGitCommand(t *testing.T, workspace string, args ...string) string {
	t.Helper()
	command := exec.Command("git", args...)
	command.Dir = workspace
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, string(output))
	}
	return string(output)
}

func TestMarkMessageNoticesReadCanClearAllUnread(t *testing.T) {
	server := newTestServer()
	ctx := context.Background()
	notices := []domain.MessageNotice{
		{
			ID:             "notice-unread-1",
			Scope:          domain.MessageNoticeScopeConversation,
			Kind:           domain.MessageNoticeKindDirectMessage,
			Status:         domain.MessageNoticeStatusUnread,
			ConversationID: "conv-1",
			TargetType:     domain.MessageNoticeTargetAgent,
			TargetID:       "agent-1",
			CreatedAt:      time.Now().UTC(),
		},
		{
			ID:         "notice-unread-2",
			Scope:      domain.MessageNoticeScopeCompany,
			Kind:       domain.MessageNoticeKindCompanyMessage,
			Status:     domain.MessageNoticeStatusUnread,
			TargetType: domain.MessageNoticeTargetCompanyCommunication,
			TargetID:   "company",
			CreatedAt:  time.Now().UTC(),
		},
		{
			ID:             "notice-read",
			Scope:          domain.MessageNoticeScopeConversation,
			Kind:           domain.MessageNoticeKindGroupMessage,
			Status:         domain.MessageNoticeStatusRead,
			ConversationID: "conv-2",
			TargetType:     domain.MessageNoticeTargetGroup,
			TargetID:       "group",
			CreatedAt:      time.Now().UTC(),
		},
	}
	for _, notice := range notices {
		if err := server.store.CreateMessageNotice(ctx, notice); err != nil {
			t.Fatal(err)
		}
	}

	response := performJSON(t, server.Routes(), http.MethodPost, "/api/message-notices/read", map[string]any{
		"status": "unread",
	})

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Updated int `json:"updated"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Updated != 2 {
		t.Fatalf("updated = %d, want 2", body.Updated)
	}
	summary, err := server.notices.Summary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if summary.TotalUnread != 0 {
		t.Fatalf("TotalUnread = %d, want 0", summary.TotalUnread)
	}
}

func TestAgentDefaultSettingsEndpointReturnsBundledDefaults(t *testing.T) {
	server := newTestServer()
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/settings/agents/defaults", nil)

	server.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	if !strings.Contains(body, `"settings"`) || !strings.Contains(body, `"id":"001"`) || !strings.Contains(body, `"name":"负责人"`) {
		t.Fatalf("defaults response missing bundled agent: %s", body)
	}
	if !strings.Contains(body, `"register_reminder"`) || strings.Contains(body, `"recall"`) {
		t.Fatalf("defaults response should include current bundled toolbox: %s", body)
	}
}

func TestToolOptionsIncludeCatalogMetadata(t *testing.T) {
	server := newTestServer()
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/tools", nil)

	server.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Tools []toolOptionPayload `json:"tools"`
	}
	decodeBody(t, response, &body)
	byName := map[string]toolOptionPayload{}
	for _, item := range body.Tools {
		byName[item.Name] = item
	}
	reminder := byName["register_reminder"]
	if reminder.DisplayName != "注册提醒" || reminder.GroupName != "定时提醒" || !reminder.SystemManaged {
		t.Fatalf("register_reminder metadata = %#v", reminder)
	}
	if got := fmt.Sprint(reminder.RequiredRoles); got != "[employee team_leader executive_assistant]" || fmt.Sprint(reminder.AllowedRoles) != "[employee team_leader executive_assistant]" {
		t.Fatalf("register_reminder roles = required %v allowed %v", reminder.RequiredRoles, reminder.AllowedRoles)
	}
	read := byName["read"]
	if read.SystemManaged || len(read.RequiredRoles) != 0 || len(read.AllowedRoles) != 0 {
		t.Fatalf("read should remain configurable: %#v", read)
	}
}

func TestToolOptionsExposeMemoryAsAvailabilityGatedSystemTools(t *testing.T) {
	server := newTestServer()
	server.runtime.Tools = tools.NewStaticRegistry(
		apiNamedTool("memory_list"),
		apiNamedTool("memory_read"),
		apiNamedTool("memory_search"),
	)

	readOptions := func() map[string]toolOptionPayload {
		t.Helper()
		response := httptest.NewRecorder()
		server.Routes().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/tools", nil))
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
		}
		var body struct {
			Tools []toolOptionPayload `json:"tools"`
		}
		decodeBody(t, response, &body)
		items := make(map[string]toolOptionPayload, len(body.Tools))
		for _, item := range body.Tools {
			items[item.Name] = item
		}
		return items
	}

	disabled := readOptions()
	for _, name := range []string{"memory_list", "memory_read", "memory_search"} {
		item := disabled[name]
		if item.GroupID != "memory" || item.GroupName != "记忆" || !item.SystemManaged {
			t.Fatalf("disabled memory tool %q metadata = %#v", name, item)
		}
		if item.Available || item.UnavailableReason != "长期记忆未开启" {
			t.Fatalf("disabled memory tool %q availability = %#v", name, item)
		}
		if len(item.RequiredRoles) != 3 || len(item.AllowedRoles) != 3 {
			t.Fatalf("memory tool %q roles = required %v allowed %v", name, item.RequiredRoles, item.AllowedRoles)
		}
	}
	if disabled["memory_list"].DisplayName != "查看记忆目录" || disabled["memory_search"].Description == "memory_search" {
		t.Fatalf("memory tool localized metadata missing: %#v", disabled)
	}

	_, err := server.store.UpdateSettings(context.Background(), func(settings domain.Settings) (domain.Settings, error) {
		settings.Company.LongMemory.Enabled = true
		return settings, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, item := range readOptions() {
		if !item.Available || item.UnavailableReason != "" {
			t.Fatalf("enabled memory tool %q availability = %#v", name, item)
		}
	}
}

func TestToolOptionsHideInstalledPluginTools(t *testing.T) {
	server := newTestServer()
	server.runtime.Tools = tools.NewStaticRegistry(tools.EchoTool{}, apiAskEchoTool{})
	_, err := server.store.UpdateSettings(context.Background(), func(settings domain.Settings) (domain.Settings, error) {
		settings.Plugins.Installations = []domain.PluginInstallation{{
			ID:           "fixture-plugin",
			Enabled:      true,
			MCPToolNames: []string{"ask_echo"},
		}}
		return settings, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	server.Routes().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/tools", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	if strings.Contains(response.Body.String(), `"name":"ask_echo"`) {
		t.Fatalf("插件工具不应出现在普通工具编辑器中: %s", response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"name":"echo"`) {
		t.Fatalf("内建工具应继续展示: %s", response.Body.String())
	}
}

func TestToolOptionsHideMCPTools(t *testing.T) {
	server := newTestServer()
	server.runtime.Tools = tools.NewStaticRegistry(tools.EchoTool{}, apiMCPTool("cua-driver__click"))

	response := httptest.NewRecorder()
	server.Routes().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/tools", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	if strings.Contains(response.Body.String(), `"name":"cua-driver__click"`) {
		t.Fatalf("MCP 工具不应出现在普通工具编辑器中: %s", response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"name":"echo"`) {
		t.Fatalf("内建工具应继续展示: %s", response.Body.String())
	}
}

func TestMobileToolOptionsHideMCPTools(t *testing.T) {
	server := newTestServer()
	server.runtime.Tools = tools.NewStaticRegistry(tools.EchoTool{}, apiMCPTool("cua-driver__click"))

	for _, item := range server.mobileToolOptions(false) {
		if item.Name == "cua-driver__click" {
			t.Fatalf("移动端普通工具配置不应包含 MCP 工具: %#v", item)
		}
	}
}

func TestTeamDefaultSettingsEndpointReturnsBundledDefaults(t *testing.T) {
	server := newTestServer()
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/settings/teams/defaults", nil)

	server.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	if !strings.Contains(body, `"settings"`) || !strings.Contains(body, `"id":"dev"`) || !strings.Contains(body, `"name":"内置团队"`) {
		t.Fatalf("defaults response missing bundled team: %s", body)
	}
	if !strings.Contains(body, `"leaderAgentType":"001"`) {
		t.Fatalf("defaults response should include current bundled team members: %s", body)
	}
}

func TestMessagePayloadOmitsReasoningContent(t *testing.T) {
	payload := messagePayload(domain.Message{
		ID:               "msg-1",
		ConversationID:   "conv-1",
		AgentID:          "main",
		Role:             domain.RoleAssistant,
		Content:          []domain.ContentBlock{{Type: domain.ContentText, Text: "answer"}},
		ReasoningContent: "thinking details",
		CreatedAt:        time.Now().UTC(),
	})
	if _, ok := payload["reasoningContent"]; ok {
		t.Fatalf("reasoningContent should not be user-visible: %#v", payload)
	}
}

func TestNewServerCancelsAbandonedRuns(t *testing.T) {
	memStore := store.NewMemoryStore()
	now := time.Now().UTC().Add(-time.Minute)
	conversation := domain.Conversation{ID: "conv-abandoned", Title: "测试会话", CreatedAt: now, UpdatedAt: now}
	if err := memStore.CreateConversation(context.Background(), conversation); err != nil {
		t.Fatalf("create conversation: %v", err)
	}
	run := domain.Run{
		ID:             "run-abandoned",
		ConversationID: conversation.ID,
		AgentID:        "agent-a",
		Status:         domain.RunRunning,
		CreatedAt:      now,
		StartedAt:      now,
	}
	if err := memStore.CreateRun(context.Background(), run); err != nil {
		t.Fatalf("create run: %v", err)
	}

	NewServer(memStore, events.NewMemoryBus(), &runtime.Runtime{}, permissions.NewInteractiveService())

	updated, err := memStore.GetRun(context.Background(), run.ID)
	if err != nil {
		t.Fatalf("get run: %v", err)
	}
	if updated.Status != domain.RunCancelled || updated.FinishedAt.IsZero() || !strings.Contains(updated.Error, "程序关闭") {
		t.Fatalf("run was not recovered as cancelled: %#v", updated)
	}
	events, err := memStore.ListRunEvents(context.Background(), run.ID)
	if err != nil {
		t.Fatalf("list events: %v", err)
	}
	if !hasEvent(events, domain.EventRunCancelled) {
		t.Fatalf("run.cancelled event missing: %#v", events)
	}
}

func TestCompanySettingsLockOwnerProfile(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()

	first := performJSON(t, handler, http.MethodPut, "/api/settings/company", domain.CompanySettings{
		Name:  "星河软件",
		Owner: domain.OwnerProfile{Name: "陆成", Title: "董事长", Description: "最终决策者", Appearance: "chairman-01"},
		Assistant: domain.AssistantProfile{
			AgentID:    "002",
			Name:       "林知夏",
			Title:      "董事长助理",
			Appearance: "assistant-01",
		},
	})
	if first.Code != http.StatusOK {
		t.Fatalf("first save status = %d body=%s", first.Code, first.Body.String())
	}
	var body struct {
		Settings domain.CompanySettings `json:"settings"`
	}
	decodeBody(t, first, &body)
	if !body.Settings.Owner.Locked || body.Settings.Assistant.Title != "董事长助理" {
		t.Fatalf("settings = %#v", body.Settings)
	}
	if body.Settings.Name != "星河软件" {
		t.Fatalf("company name = %q", body.Settings.Name)
	}

	second := performJSON(t, handler, http.MethodPut, "/api/settings/company", domain.CompanySettings{
		Name:  "星河软件",
		Owner: domain.OwnerProfile{Name: "新名字", Title: "董事长", Description: "最终决策者", Appearance: "chairman-01"},
		Assistant: domain.AssistantProfile{
			AgentID:    "002",
			Name:       "林知夏",
			Title:      "CEO",
			Appearance: "assistant-01",
		},
	})
	if second.Code != http.StatusBadRequest {
		t.Fatalf("second save status = %d body=%s", second.Code, second.Body.String())
	}
}

func TestUpdateCompanyNamePreservesLockedCompanySettings(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()
	company := domain.CompanySettings{
		Name:                "星河软件",
		DecorationTheme:     "seaside",
		ChairmanOfficeStyle: "style-02",
		ProjectOfficeStyle:  "style-03",
		DesktopPetAutoStart: true,
		Owner: domain.OwnerProfile{
			Name:        "陆成",
			Title:       "董事长",
			Description: "最终决策者",
			Appearance:  "chairman-02",
		},
		Assistant: domain.AssistantProfile{
			AgentID:         "005",
			Name:            "林知夏",
			Title:           "董事长助理",
			Age:             24,
			Appearance:      "assistant-03",
			ModelName:       "test/model",
			ReasoningEffort: "high",
			Enabled:         true,
			Generated:       true,
		},
	}
	created := performJSON(t, handler, http.MethodPut, "/api/settings/company", company)
	if created.Code != http.StatusOK {
		t.Fatalf("create company status = %d body=%s", created.Code, created.Body.String())
	}

	response := performJSON(t, handler, http.MethodPatch, "/api/settings/company/name", map[string]any{
		"name": "  新公司名称  ",
	})
	if response.Code != http.StatusOK {
		t.Fatalf("update company name status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Settings domain.CompanySettings `json:"settings"`
	}
	decodeBody(t, response, &body)
	if body.Settings.Name != "新公司名称" {
		t.Fatalf("company name = %q, want 新公司名称", body.Settings.Name)
	}
	if !body.Settings.Owner.Locked || body.Settings.Owner.Name != company.Owner.Name || body.Settings.Owner.Title != company.Owner.Title || body.Settings.Owner.Appearance != company.Owner.Appearance {
		t.Fatalf("owner profile changed unexpectedly: %#v", body.Settings.Owner)
	}
	if body.Settings.Assistant.Name != company.Assistant.Name || body.Settings.Assistant.Appearance != company.Assistant.Appearance || !body.Settings.Assistant.Generated {
		t.Fatalf("assistant profile changed unexpectedly: %#v", body.Settings.Assistant)
	}
	if body.Settings.DecorationTheme != company.DecorationTheme || body.Settings.ChairmanOfficeStyle != company.ChairmanOfficeStyle || body.Settings.ProjectOfficeStyle != company.ProjectOfficeStyle || !body.Settings.DesktopPetAutoStart {
		t.Fatalf("company appearance settings changed unexpectedly: %#v", body.Settings)
	}
	persisted, err := server.store.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if persisted.Company.Name != "新公司名称" || persisted.Company.Owner.Name != company.Owner.Name || persisted.Company.Assistant.Name != company.Assistant.Name {
		t.Fatalf("persisted company settings = %#v", persisted.Company)
	}
}

func TestUpdateCompanyNameRejectsBlankName(t *testing.T) {
	server := newTestServer()
	response := performJSON(t, server.Routes(), http.MethodPatch, "/api/settings/company/name", map[string]any{
		"name": "   ",
	})
	if response.Code != http.StatusBadRequest {
		t.Fatalf("update blank company name status = %d body=%s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "请输入公司名称") {
		t.Fatalf("body = %s, want blank company name message", response.Body.String())
	}
}

func TestCompanySettingsPersistsDesktopPetAutoStart(t *testing.T) {
	server := newTestServer()
	company := domain.DefaultSettings().Company
	company.DesktopPetAutoStart = true

	response := performJSON(t, server.Routes(), http.MethodPut, "/api/settings/company", company)
	if response.Code != http.StatusOK {
		t.Fatalf("save status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Settings domain.CompanySettings `json:"settings"`
	}
	decodeBody(t, response, &body)
	if !body.Settings.DesktopPetAutoStart {
		t.Fatalf("response settings = %#v", body.Settings)
	}
	persisted, err := server.store.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !persisted.Company.DesktopPetAutoStart {
		t.Fatalf("persisted settings = %#v", persisted.Company)
	}
}

func TestCompanySettingsLongMemoryOnlyTracksEnabledState(t *testing.T) {
	server := newTestServer()
	company := domain.DefaultSettings().Company
	company.LongMemory.Enabled = true

	first := performJSON(t, server.Routes(), http.MethodPut, "/api/settings/company", company)
	if first.Code != http.StatusOK {
		t.Fatalf("first enable status = %d body=%s", first.Code, first.Body.String())
	}
	var firstBody struct {
		Settings domain.CompanySettings `json:"settings"`
	}
	decodeBody(t, first, &firstBody)
	if !firstBody.Settings.LongMemory.Enabled {
		t.Fatalf("first enable settings = %#v", firstBody.Settings.LongMemory)
	}

	resave := performJSON(t, server.Routes(), http.MethodPut, "/api/settings/company", firstBody.Settings)
	var resaveBody struct {
		Settings domain.CompanySettings `json:"settings"`
	}
	decodeBody(t, resave, &resaveBody)
	if !resaveBody.Settings.LongMemory.Enabled {
		t.Fatalf("持续开启后设置 = %#v", resaveBody.Settings.LongMemory)
	}

	disabled := resaveBody.Settings
	disabled.LongMemory.Enabled = false
	disableResponse := performJSON(t, server.Routes(), http.MethodPut, "/api/settings/company", disabled)
	var disableBody struct {
		Settings domain.CompanySettings `json:"settings"`
	}
	decodeBody(t, disableResponse, &disableBody)
	if disableBody.Settings.LongMemory.Enabled {
		t.Fatalf("关闭后设置 = %#v", disableBody.Settings.LongMemory)
	}

	reenabled := disableBody.Settings
	reenabled.LongMemory.Enabled = true
	reenableResponse := performJSON(t, server.Routes(), http.MethodPut, "/api/settings/company", reenabled)
	var reenableBody struct {
		Settings domain.CompanySettings `json:"settings"`
	}
	decodeBody(t, reenableResponse, &reenableBody)
	if !reenableBody.Settings.LongMemory.Enabled {
		t.Fatalf("重新开启后设置 = %#v", reenableBody.Settings.LongMemory)
	}
}

func TestCompanyOwnerAppearanceCanChangeWhenOwnerProfileLocked(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()

	first := performJSON(t, handler, http.MethodPut, "/api/settings/company", domain.CompanySettings{
		Name:  "星河软件",
		Owner: domain.OwnerProfile{Name: "陆成", Title: "董事长", Description: "最终决策者", Appearance: "chairman-01"},
		Assistant: domain.AssistantProfile{
			AgentID:    "002",
			Name:       "林知夏",
			Title:      "董事长助理",
			Appearance: "assistant-01",
		},
	})
	if first.Code != http.StatusOK {
		t.Fatalf("first save status = %d body=%s", first.Code, first.Body.String())
	}

	update := performJSON(t, handler, http.MethodPatch, "/api/settings/company/owner/appearance", map[string]any{
		"appearance": "chairman-02",
	})
	if update.Code != http.StatusOK {
		t.Fatalf("update appearance status = %d body=%s", update.Code, update.Body.String())
	}
	var body struct {
		Settings domain.CompanySettings `json:"settings"`
	}
	decodeBody(t, update, &body)
	if body.Settings.Owner.Appearance != "chairman-02" {
		t.Fatalf("owner appearance = %q", body.Settings.Owner.Appearance)
	}
	if !body.Settings.Owner.Locked || body.Settings.Owner.Name != "陆成" || body.Settings.Owner.Title != "董事长" {
		t.Fatalf("owner profile changed unexpectedly: %#v", body.Settings.Owner)
	}
}

func TestGenerateAssistantCreatesCompanyConversation(t *testing.T) {
	memStore := store.NewMemoryStore()
	settings, err := memStore.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	settings.Model.DefaultModel = "test/model"
	settings.Agents.Items = []domain.AgentConfig{{ID: "005", Name: "董事长助理", Enabled: true, SystemPrompt: "你是董事长助理。", Toolbox: domain.AgentToolboxConfig{Tools: []string{"*"}, Skills: []string{"*"}}}}
	settings.Teams.Items = []domain.TeamConfig{{
		ID:              "company_office",
		Name:            "董事长办公室",
		Enabled:         true,
		LeaderAgentType: "005",
		AgentTypes:      []domain.TeamAgentConfig{{Type: "005", MaxCount: 1, AutoJoin: true}},
	}}
	if err := memStore.SaveSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
	bus := events.NewMemoryBus()
	rt := &runtime.Runtime{
		LLM: llm.FakeClient{Chunks: []llm.Chunk{
			{Type: llm.ChunkText, Text: `{"name":"许清禾","age":29,"appearance":"assistant-03","personality":{"summary":"冷静但会用短句催办。","traits":["冷静","直接"],"speakingStyle":"先结论后提醒。","workStyle":"整理风险和待办。","quirks":["喜欢把事项编号"],"boundaries":["不会替董事长配置模型"]}}`},
			{Type: llm.ChunkDone},
		}},
		Store:    memStore,
		Events:   bus,
		EventLog: memStore,
	}
	server := NewServer(memStore, bus, rt, permissions.NewInteractiveService())
	handler := server.Routes()
	workspace := t.TempDir()

	response := performJSON(t, handler, http.MethodPost, "/api/settings/company/assistant/generate", map[string]any{
		"workspace_path": workspace,
	})
	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Settings     domain.CompanySettings `json:"settings"`
		Conversation domain.Conversation    `json:"conversation"`
	}
	decodeBody(t, response, &body)
	if !body.Settings.Assistant.Generated || body.Settings.Assistant.Name != "许清禾" || body.Settings.Assistant.Title != "董事长助理" {
		t.Fatalf("assistant = %#v", body.Settings.Assistant)
	}
	if description := domain.AssistantPersonalityDescription(body.Settings.Assistant.Personality); description != "" {
		t.Fatalf("assistant personality should only persist in employee database: %q", description)
	}
	if body.Settings.Assistant.Appearance != "assistant-01" {
		t.Fatalf("assistant appearance = %q", body.Settings.Assistant.Appearance)
	}
	if body.Conversation.Kind != domain.ConversationKindCompany || len(body.Conversation.Participants) != 1 {
		t.Fatalf("conversation = %#v", body.Conversation)
	}
	if body.Conversation.WorkspacePath != workspace {
		t.Fatalf("workspace path = %q, want %q", body.Conversation.WorkspacePath, workspace)
	}
	assistant := body.Conversation.Participants[0]
	if assistant.Type != "005" || assistant.Name != "许清禾" {
		t.Fatalf("assistant participant = %#v", assistant)
	}
	if assistant.Appearance != "assistant-01" {
		t.Fatalf("assistant participant appearance = %q", assistant.Appearance)
	}
	if body.Conversation.Team.TemplateID != "company_office" || body.Conversation.Team.Name != "董事长办公室" {
		t.Fatalf("conversation team = %#v", body.Conversation.Team)
	}
	assistantEmployee, err := memStore.GetEmployee(context.Background(), domain.ID(assistant.EmployeeID))
	if err != nil {
		t.Fatalf("get assistant employee: %v", err)
	}
	if !strings.Contains(assistantEmployee.Personality, "冷静但会用短句催办。") ||
		!strings.Contains(assistantEmployee.Personality, "说话方式：先结论后提醒。") {
		t.Fatalf("assistant personality = %q", assistantEmployee.Personality)
	}

	second := performJSON(t, handler, http.MethodPost, "/api/settings/company/assistant/generate", map[string]any{
		"workspace_path": workspace,
	})
	if second.Code != http.StatusOK {
		t.Fatalf("second status = %d body=%s", second.Code, second.Body.String())
	}
	conversations, err := memStore.ListConversations(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(conversations) != 1 {
		t.Fatalf("conversations = %#v", conversations)
	}
}

func TestGenerateAssistantKeepsSelectedAppearance(t *testing.T) {
	memStore := store.NewMemoryStore()
	settings, err := memStore.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	settings.Model.DefaultModel = "test/model"
	settings.Company.Assistant.Appearance = "assistant-04"
	settings.Agents.Items = []domain.AgentConfig{{ID: "005", Name: "董事长助理", Enabled: true, SystemPrompt: "你是董事长助理。", Toolbox: domain.AgentToolboxConfig{Tools: []string{"*"}, Skills: []string{"*"}}}}
	settings.Teams.Items = []domain.TeamConfig{{
		ID:              "company_office",
		Name:            "董事长办公室",
		Enabled:         true,
		LeaderAgentType: "005",
		AgentTypes:      []domain.TeamAgentConfig{{Type: "005", MaxCount: 1, AutoJoin: true}},
	}}
	if err := memStore.SaveSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
	bus := events.NewMemoryBus()
	rt := &runtime.Runtime{
		LLM: llm.FakeClient{Chunks: []llm.Chunk{
			{Type: llm.ChunkText, Text: `{"name":"许清禾","age":29,"appearance":"assistant-03","personality":{"summary":"冷静但会用短句催办。","traits":["冷静","直接"],"speakingStyle":"先结论后提醒。","workStyle":"整理风险和待办。","quirks":["喜欢把事项编号"],"boundaries":["不会替董事长配置模型"]}}`},
			{Type: llm.ChunkDone},
		}},
		Store:    memStore,
		Events:   bus,
		EventLog: memStore,
	}
	server := NewServer(memStore, bus, rt, permissions.NewInteractiveService())
	handler := server.Routes()

	response := performJSON(t, handler, http.MethodPost, "/api/settings/company/assistant/generate", map[string]any{
		"workspace_path": t.TempDir(),
	})
	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Settings     domain.CompanySettings `json:"settings"`
		Conversation domain.Conversation    `json:"conversation"`
	}
	decodeBody(t, response, &body)
	if body.Settings.Assistant.Appearance != "assistant-04" {
		t.Fatalf("assistant appearance = %q, want assistant-04", body.Settings.Assistant.Appearance)
	}
	if got := body.Conversation.Participants[0].Appearance; got != "assistant-04" {
		t.Fatalf("assistant participant appearance = %q, want assistant-04", got)
	}
}

func TestDesktopPetOverviewBeforeAssistantGenerated(t *testing.T) {
	server := newTestServer()
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/desktop-pet/overview", nil)

	server.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("overview status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Overview desktopPetOverviewResponse `json:"overview"`
	}
	decodeBody(t, response, &body)
	if body.Overview.AssistantGenerated {
		t.Fatalf("assistantGenerated = true, want false")
	}
	if body.Overview.Status != "attention" || !strings.Contains(body.Overview.Headline, "生成董事长助理") {
		t.Fatalf("overview = %#v", body.Overview)
	}
}

func TestDesktopPetOverviewUsesCompanyAssistant(t *testing.T) {
	memStore := store.NewMemoryStore()
	seedAPITestSettings(t, memStore)
	settings, err := memStore.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	settings.Company.Assistant = domain.AssistantProfile{
		AgentID:    "005",
		Name:       "许清禾",
		Title:      "董事长助理",
		Appearance: "assistant-01",
		Generated:  true,
	}
	if err := memStore.SaveSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:        "company-1",
		Kind:      domain.ConversationKindCompany,
		Title:     "董事长办公室",
		CreatedAt: now,
		UpdatedAt: now,
		Participants: []domain.ConversationAgent{{
			ID:         "assistant-1",
			Type:       "005",
			Name:       "许清禾",
			Title:      "董事长助理",
			Appearance: "assistant-01",
			JoinedAt:   now,
		}},
	}
	conversation, err = employees.BindConversationParticipants(context.Background(), memStore, conversation, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := memStore.CreateConversation(context.Background(), conversation); err != nil {
		t.Fatal(err)
	}
	server := NewServer(memStore, events.NewMemoryBus(), &runtime.Runtime{Store: memStore}, permissions.NewInteractiveService())

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/desktop-pet/overview", nil)
	server.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("overview status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Overview desktopPetOverviewResponse `json:"overview"`
	}
	decodeBody(t, response, &body)
	if !body.Overview.AssistantGenerated || body.Overview.AssistantName != "许清禾" || body.Overview.ConversationID != "company-1" {
		t.Fatalf("overview = %#v", body.Overview)
	}
	if body.Overview.AssistantAppearance != domain.ExecutiveAssistantAppearance || body.Overview.Status != "idle" {
		t.Fatalf("overview = %#v", body.Overview)
	}
	if len(body.Overview.Bubbles) != 0 {
		t.Fatalf("没有 agent 消息时不应显示桌宠气泡：%#v", body.Overview.Bubbles)
	}
}

func TestDesktopPetOverviewResolvesOfficeAssistantAppearance(t *testing.T) {
	memStore := store.NewMemoryStore()
	seedAPITestSettings(t, memStore)
	settings, err := memStore.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	settings.Company.Assistant = domain.AssistantProfile{
		AgentID:    "005",
		Name:       "苏晚",
		Title:      "董事长助理",
		Appearance: "assistant-03",
		Generated:  true,
	}
	if err := memStore.SaveSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:        "company-1",
		Kind:      domain.ConversationKindCompany,
		Title:     "董事长办公室",
		CreatedAt: now,
		UpdatedAt: now,
		Participants: []domain.ConversationAgent{{
			ID:         "assistant-1",
			Type:       "005",
			Name:       "苏晚",
			Title:      "董事长助理",
			Appearance: "assistant-03",
			JoinedAt:   now,
		}},
	}
	if err := memStore.CreateConversation(context.Background(), conversation); err != nil {
		t.Fatal(err)
	}
	server := NewServer(memStore, events.NewMemoryBus(), &runtime.Runtime{Store: memStore}, permissions.NewInteractiveService())

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/desktop-pet/overview", nil)
	server.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("overview status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Overview desktopPetOverviewResponse `json:"overview"`
	}
	decodeBody(t, response, &body)
	if body.Overview.AssistantAppearance != "assistant-03" {
		t.Fatalf("assistantAppearance = %q, want assistant-03", body.Overview.AssistantAppearance)
	}
}

func TestDesktopPetOverviewReportsWorkingRun(t *testing.T) {
	memStore := store.NewMemoryStore()
	seedAPITestSettings(t, memStore)
	settings, err := memStore.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	settings.Company.Assistant = domain.AssistantProfile{
		AgentID:    "005",
		Name:       "许清禾",
		Title:      "董事长助理",
		Appearance: "assistant-01",
		Generated:  true,
	}
	if err := memStore.SaveSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:        "company-1",
		Kind:      domain.ConversationKindCompany,
		Title:     "董事长办公室",
		CreatedAt: now,
		UpdatedAt: now,
		Participants: []domain.ConversationAgent{{
			ID:         "assistant-1",
			Type:       "005",
			Name:       "许清禾",
			Title:      "董事长助理",
			Appearance: "assistant-01",
			JoinedAt:   now,
		}},
	}
	if err := memStore.CreateConversation(context.Background(), conversation); err != nil {
		t.Fatal(err)
	}
	server := NewServer(memStore, events.NewMemoryBus(), &runtime.Runtime{Store: memStore}, permissions.NewInteractiveService())
	if err := memStore.CreateRun(context.Background(), domain.Run{
		ID:             "run-working",
		ConversationID: "company-1",
		AgentID:        "assistant-1",
		Status:         domain.RunRunning,
		CreatedAt:      now,
		StartedAt:      now,
	}); err != nil {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/desktop-pet/overview", nil)
	server.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("overview status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Overview desktopPetOverviewResponse `json:"overview"`
	}
	decodeBody(t, response, &body)
	if body.Overview.Status != "working" || !strings.Contains(body.Overview.Headline, "正在处理") {
		t.Fatalf("overview = %#v", body.Overview)
	}
}

func TestDesktopPetOverviewShowsLatestAssistantMessageBody(t *testing.T) {
	memStore := store.NewMemoryStore()
	seedAPITestSettings(t, memStore)
	settings, err := memStore.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	settings.Company.Assistant = domain.AssistantProfile{
		AgentID:    "005",
		Name:       "苏晚",
		Title:      "董事长助理",
		Appearance: "assistant-01",
		Generated:  true,
	}
	if err := memStore.SaveSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:        "company-1",
		Kind:      domain.ConversationKindCompany,
		Title:     "董事长办公室",
		CreatedAt: now,
		UpdatedAt: now,
		Participants: []domain.ConversationAgent{{
			ID:         "assistant-1",
			Type:       "005",
			Name:       "苏晚",
			Title:      "董事长助理",
			Appearance: "assistant-01",
			JoinedAt:   now,
		}},
	}
	if err := memStore.CreateConversation(context.Background(), conversation); err != nil {
		t.Fatal(err)
	}
	if err := memStore.AddMessage(context.Background(), domain.Message{
		ID:             "msg-user",
		ConversationID: "company-1",
		AgentID:        "assistant-1",
		Role:           domain.RoleUser,
		Content:        []domain.ContentBlock{{Type: domain.ContentText, Text: "用户问题不应显示"}},
		CreatedAt:      now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := memStore.AddMessage(context.Background(), domain.Message{
		ID:               "msg-assistant",
		ConversationID:   "company-1",
		AgentID:          "assistant-1",
		Role:             domain.RoleAssistant,
		Content:          []domain.ContentBlock{{Type: domain.ContentText, Text: "这是应该完整显示在桌宠气泡详情里的 agent 消息正文，主气泡只展示摘要，鼠标悬停时需要显示这里的完整内容。"}},
		ReasoningContent: "这里是思考过程，不能显示",
		CreatedAt:        now.Add(time.Second),
	}); err != nil {
		t.Fatal(err)
	}
	server := NewServer(memStore, events.NewMemoryBus(), &runtime.Runtime{Store: memStore}, permissions.NewInteractiveService())

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/desktop-pet/overview", nil)
	server.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("overview status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Overview desktopPetOverviewResponse `json:"overview"`
	}
	decodeBody(t, response, &body)
	if len(body.Overview.Bubbles) != 1 {
		t.Fatalf("bubbles = %#v", body.Overview.Bubbles)
	}
	bubble := body.Overview.Bubbles[0]
	if bubble.Title != "苏晚" || bubble.Detail != "这是应该完整显示在桌宠气泡详情里的 agent 消息正文，主气泡只展示摘要，鼠标悬停时需要显示这里的完整内容。" {
		t.Fatalf("bubble = %#v", bubble)
	}
	if bubble.Content == bubble.Detail || !strings.HasSuffix(bubble.Content, "...") {
		t.Fatalf("bubble = %#v", bubble)
	}
	if !bubble.Closable {
		t.Fatalf("agent 消息气泡应支持关闭：%#v", bubble)
	}
	if strings.Contains(bubble.Detail, "思考") || strings.Contains(bubble.Detail, "用户问题") {
		t.Fatalf("气泡不应显示思考或用户消息：%#v", bubble)
	}
}

func TestDesktopPetOpenLaunchesSidecar(t *testing.T) {
	server := newTestServer()
	launched := false
	var launchedServerURL string
	server.launchDesktopPet = func(_ context.Context, serverURL string) error {
		launched = true
		launchedServerURL = serverURL
		return nil
	}

	response := performJSON(t, server.Routes(), http.MethodPost, "/api/desktop-pet/open", map[string]any{})
	if response.Code != http.StatusOK {
		t.Fatalf("open status = %d body=%s", response.Code, response.Body.String())
	}
	if !launched || launchedServerURL != "http://example.com" {
		t.Fatalf("launcher called=%v serverURL=%q", launched, launchedServerURL)
	}
	if !strings.Contains(response.Body.String(), "秘书桌宠已打开") {
		t.Fatalf("open body = %s", response.Body.String())
	}
}

func TestDesktopPetReplyRejectsEmptyText(t *testing.T) {
	server := newTestServer()
	response := performJSON(t, server.Routes(), http.MethodPost, "/api/desktop-pet/reply", map[string]any{"text": "  "})
	if response.Code != http.StatusBadRequest {
		t.Fatalf("reply status = %d body=%s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "请输入要发送给董事长助理的内容") {
		t.Fatalf("reply body = %s", response.Body.String())
	}
}

func TestDesktopPetReplyAddsMessageAndStartsRun(t *testing.T) {
	memStore := store.NewMemoryStore()
	seedAPITestSettings(t, memStore)
	settings, err := memStore.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	settings.Company.Owner = domain.OwnerProfile{Name: "路总", Title: "董事长", Locked: true}
	settings.Company.Assistant = domain.AssistantProfile{AgentID: "005", Name: "许清禾", Title: "董事长助理", Appearance: "assistant-01", Generated: true}
	if err := memStore.SaveSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:        "company-1",
		Kind:      domain.ConversationKindCompany,
		Title:     "董事长办公室",
		CreatedAt: now,
		UpdatedAt: now,
		Participants: []domain.ConversationAgent{{
			ID:         "assistant-1",
			Type:       "005",
			Name:       "许清禾",
			Title:      "董事长助理",
			Appearance: "assistant-01",
			JoinedAt:   now,
		}},
	}
	if err := memStore.CreateConversation(context.Background(), conversation); err != nil {
		t.Fatal(err)
	}
	bus := events.NewMemoryBus()
	rt := &runtime.Runtime{
		LLM:      llm.FakeClient{Chunks: []llm.Chunk{{Type: llm.ChunkText, Text: "收到"}, {Type: llm.ChunkDone}}},
		Store:    memStore,
		Events:   bus,
		EventLog: memStore,
		Limits:   runtime.Limits{MaxIterations: 2, MaxToolCalls: 2},
	}
	server := NewServer(memStore, bus, rt, permissions.NewInteractiveService())

	response := performJSON(t, server.Routes(), http.MethodPost, "/api/desktop-pet/reply", map[string]any{"text": "整理一下今天的风险"})
	if response.Code != http.StatusAccepted {
		t.Fatalf("reply status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Message domain.Message `json:"message"`
		RunID   domain.ID      `json:"runId"`
	}
	decodeBody(t, response, &body)
	if body.Message.ConversationID != "company-1" || body.Message.Role != domain.RoleUser || body.RunID == "" {
		t.Fatalf("reply body = %#v", body)
	}
	messages, err := memStore.ListMessages(context.Background(), "company-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) == 0 || contentText(messages[0].Content) != "整理一下今天的风险" {
		t.Fatalf("messages = %#v", messages)
	}
}

func TestDesktopPetReplySkipsToolPermission(t *testing.T) {
	memStore := store.NewMemoryStore()
	seedAPITestSettings(t, memStore)
	settings, err := memStore.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	settings.Company.Owner = domain.OwnerProfile{Name: "路总", Title: "董事长", Locked: true}
	settings.Company.Assistant = domain.AssistantProfile{AgentID: "005", Name: "许清禾", Title: "董事长助理", Appearance: "assistant-01", Generated: true}
	if err := memStore.SaveSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:        "company-1",
		Kind:      domain.ConversationKindCompany,
		Title:     "董事长办公室",
		CreatedAt: now,
		UpdatedAt: now,
		Participants: []domain.ConversationAgent{{
			ID:         "assistant-1",
			Type:       "005",
			Name:       "许清禾",
			Title:      "董事长助理",
			Appearance: "assistant-01",
			JoinedAt:   now,
		}},
	}
	conversation, err = employees.BindConversationParticipants(context.Background(), memStore, conversation, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := memStore.CreateConversation(context.Background(), conversation); err != nil {
		t.Fatal(err)
	}
	bus := events.NewMemoryBus()
	service := permissions.NewInteractiveService()
	rt := &runtime.Runtime{
		LLM: &apiScriptedClient{streams: [][]llm.Chunk{
			{
				{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
					ID:        "ask-1",
					Name:      "ask_echo",
					Arguments: map[string]any{"text": "ok"},
				}},
				{Type: llm.ChunkDone},
			},
			{{Type: llm.ChunkText, Text: "已完成"}, {Type: llm.ChunkDone}},
		}},
		Tools:       tools.NewStaticRegistry(apiAskEchoTool{}),
		Store:       memStore,
		Events:      bus,
		EventLog:    memStore,
		Permissions: service,
		Limits:      runtime.Limits{MaxIterations: 3, MaxToolCalls: 2},
	}
	server := NewServer(memStore, bus, rt, service)

	response := performJSON(t, server.Routes(), http.MethodPost, "/api/desktop-pet/reply", map[string]any{"text": "执行需要授权的工具"})
	if response.Code != http.StatusAccepted {
		t.Fatalf("reply status = %d body=%s", response.Code, response.Body.String())
	}
	waitToolCompletedWithoutPermission(t, service, bus)
}

func TestConversationMessageAndRun(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()

	created := performJSON(t, handler, http.MethodPost, "/v1/conversations", map[string]any{
		"title":          "测试会话",
		"creationMode":   "template",
		"teamTemplateId": "team",
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("create conversation status = %d", created.Code)
	}
	var createdBody struct {
		Conversation domain.Conversation `json:"conversation"`
	}
	decodeBody(t, created, &createdBody)

	messageResponse := performJSON(t, handler, http.MethodPost, "/v1/conversations/"+string(createdBody.Conversation.ID)+"/messages", map[string]any{
		"text": "你好",
	})
	if messageResponse.Code != http.StatusCreated {
		t.Fatalf("create message status = %d", messageResponse.Code)
	}
	var messageBody struct {
		Message domain.Message `json:"message"`
	}
	decodeBody(t, messageResponse, &messageBody)

	runResponse := performJSON(t, handler, http.MethodPost, "/v1/runs", map[string]any{
		"conversationId": createdBody.Conversation.ID,
		"messageId":      messageBody.Message.ID,
	})
	if runResponse.Code != http.StatusAccepted {
		t.Fatalf("create run status = %d", runResponse.Code)
	}
}

func TestCreateFreeTeamWithLeaderAndHireIndependentEmployees(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()
	created := performJSON(t, handler, http.MethodPost, "/api/conversations", map[string]any{
		"title":          "自由团队",
		"creation_mode":  "empty",
		"workspace_path": t.TempDir(),
	})
	if created.Code != http.StatusOK {
		t.Fatalf("create empty team status = %d body=%s", created.Code, created.Body.String())
	}
	var createdBody struct {
		Conversation domain.Conversation `json:"conversation"`
	}
	decodeBody(t, created, &createdBody)
	conversation := createdBody.Conversation
	if conversation.Team.TemplateID != "" || len(conversation.Participants) != 1 {
		t.Fatalf("free team = %#v", conversation)
	}
	leader := conversation.Participants[0]
	if leader.Type != domain.BuiltInTeamLeaderAgentID || !leader.IsLeader || leader.Role != domain.EmployeeRoleTeamLeader || leader.EmployeeID == "" {
		t.Fatalf("automatic leader = %#v", leader)
	}
	if conversation.TeamID == "" || conversation.GroupID == "" {
		t.Fatalf("empty team ids = team:%q group:%q", conversation.TeamID, conversation.GroupID)
	}
	if len(conversation.Team.AgentTypes) < 1 || conversation.Team.AgentTypes[0].Type != domain.BuiltInTeamLeaderAgentID || conversation.Team.AgentTypes[0].MaxCount != 1 {
		t.Fatalf("free team positions = %#v", conversation.Team.AgentTypes)
	}
	listed := performJSON(t, handler, http.MethodGet, "/api/conversations", nil)
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), `"role":"team_leader"`) {
		t.Fatalf("自由团队列表必须包含负责人，status=%d body=%s", listed.Code, listed.Body.String())
	}
	for _, position := range conversation.Team.AgentTypes {
		if position.Type == domain.BuiltInExecutiveAssistantAgentID {
			t.Fatalf("董事长助理不应进入普通团队岗位池: %#v", conversation.Team.AgentTypes)
		}
	}
	systemRoleDraft := performJSON(t, handler, http.MethodGet, "/api/conversations/"+string(conversation.ID)+"/employees/draft?template_id=001", nil)
	if systemRoleDraft.Code != http.StatusBadRequest {
		t.Fatalf("负责人岗位不应允许重复招聘，status=%d body=%s", systemRoleDraft.Code, systemRoleDraft.Body.String())
	}

	draft := performJSON(t, handler, http.MethodGet, "/api/conversations/"+string(conversation.ID)+"/employees/draft?template_id=004", nil)
	if draft.Code != http.StatusOK || !strings.Contains(draft.Body.String(), `"role":"employee"`) || !strings.Contains(draft.Body.String(), `"runtimeConfig"`) {
		t.Fatalf("employee draft status = %d body=%s", draft.Code, draft.Body.String())
	}

	first := performJSON(t, handler, http.MethodPost, "/api/conversations/"+string(conversation.ID)+"/employees", map[string]any{
		"source":      "template",
		"template_id": "004",
		"name":        "林舟",
		"gender":      "male",
		"appearance":  "style-01",
		"title":       "研发工程师",
		"description": "负责核心功能实现。",
		"personality": "专业稳重，先给结论再解释依据。",
	})
	if first.Code != http.StatusCreated {
		t.Fatalf("hire first employee status = %d body=%s", first.Code, first.Body.String())
	}
	var firstBody struct {
		Employee     domain.Employee          `json:"employee"`
		Participant  domain.ConversationAgent `json:"participant"`
		Conversation domain.Conversation      `json:"conversation"`
	}
	decodeBody(t, first, &firstBody)
	if firstBody.Employee.Role != domain.EmployeeRoleEmployee || firstBody.Participant.IsLeader {
		t.Fatalf("first employee role = %#v / %#v", firstBody.Employee, firstBody.Participant)
	}
	if firstBody.Employee.RuntimeConfig == nil || firstBody.Employee.RuntimeConfig.SystemPrompt == "" {
		t.Fatalf("first employee runtime config = %#v", firstBody.Employee.RuntimeConfig)
	}
	if firstBody.Employee.Personality != "专业稳重，先给结论再解释依据。" {
		t.Fatalf("first employee personality = %q", firstBody.Employee.Personality)
	}

	customConfig := domain.EmployeeRuntimeConfig{
		SystemPrompt:    "你负责用户研究。",
		ModelName:       "custom/model",
		ReasoningEffort: "high",
		Toolbox: domain.AgentToolboxConfig{
			Tools:              []string{"read", "send_message"},
			Skills:             []string{"agent-browser"},
			DisabledMCPServers: []string{"github"},
		},
	}
	second := performJSON(t, handler, http.MethodPost, "/api/conversations/"+string(conversation.ID)+"/employees", map[string]any{
		"source":         "custom",
		"name":           "沈禾",
		"gender":         "female",
		"appearance":     "style-02",
		"title":          "用户研究员",
		"description":    "研究用户问题。",
		"runtime_config": customConfig,
	})
	if second.Code != http.StatusCreated {
		t.Fatalf("hire custom employee status = %d body=%s", second.Code, second.Body.String())
	}
	var secondBody struct {
		Employee    domain.Employee          `json:"employee"`
		Participant domain.ConversationAgent `json:"participant"`
	}
	decodeBody(t, second, &secondBody)
	if secondBody.Employee.Role != domain.EmployeeRoleEmployee || secondBody.Participant.IsLeader {
		t.Fatalf("second employee role = %#v / %#v", secondBody.Employee, secondBody.Participant)
	}
	if secondBody.Employee.AgentType != "" || secondBody.Employee.RuntimeConfig == nil || secondBody.Employee.RuntimeConfig.ModelName != "custom/model" {
		t.Fatalf("custom employee config = %#v", secondBody.Employee)
	}

	duplicate := performJSON(t, handler, http.MethodPost, "/api/conversations/"+string(conversation.ID)+"/employees", map[string]any{
		"source":      "template",
		"template_id": "004",
		"name":        "沈禾",
		"gender":      "female",
		"appearance":  "style-02",
		"title":       "重复员工",
	})
	if duplicate.Code != http.StatusBadRequest || !strings.Contains(duplicate.Body.String(), "团队中已存在员工") {
		t.Fatalf("duplicate employee status = %d body=%s", duplicate.Code, duplicate.Body.String())
	}
}

func TestCreateConversationRequiresCreationMode(t *testing.T) {
	server := newTestServer()
	response := performJSON(t, server.Routes(), http.MethodPost, "/api/conversations", map[string]any{
		"title":          "缺少模式",
		"workspace_path": t.TempDir(),
	})
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "请选择空团队或团队模版") {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
}

func TestCompatConversationMessageAndRun(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()

	created := performJSON(t, handler, http.MethodPost, "/api/conversations", map[string]any{
		"title":            "测试团队",
		"creation_mode":    "template",
		"team_template_id": "team",
	})
	if created.Code != http.StatusOK {
		t.Fatalf("create compat conversation status = %d", created.Code)
	}
	var createdBody struct {
		Conversation map[string]any `json:"conversation"`
	}
	decodeBody(t, created, &createdBody)
	conversationID, _ := createdBody.Conversation["id"].(string)
	if conversationID == "" {
		t.Fatalf("conversation id is empty")
	}

	messageResponse := performJSON(t, handler, http.MethodPost, "/api/conversations/"+conversationID+"/messages", map[string]any{
		"content": "你好",
	})
	if messageResponse.Code != http.StatusOK {
		t.Fatalf("create compat message status = %d", messageResponse.Code)
	}
	var messageBody struct {
		Message map[string]any `json:"message"`
	}
	decodeBody(t, messageResponse, &messageBody)
	messageID, _ := messageBody.Message["id"].(string)
	if messageID == "" {
		t.Fatalf("message id is empty")
	}

	runResponse := performJSON(t, handler, http.MethodPost, "/api/conversations/"+conversationID+"/runs", map[string]any{
		"message_id": messageID,
	})
	if runResponse.Code != http.StatusOK {
		t.Fatalf("create compat run status = %d", runResponse.Code)
	}
	var runBody struct {
		Run map[string]any `json:"run"`
	}
	decodeBody(t, runResponse, &runBody)
	runID, _ := runBody.Run["id"].(string)
	if runID == "" {
		t.Fatalf("run id is empty")
	}

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		eventsResponse := httptest.NewRecorder()
		eventsRequest := httptest.NewRequest(http.MethodGet, "/v1/runs/"+runID+"/events?stream=false", nil)
		handler.ServeHTTP(eventsResponse, eventsRequest)
		if eventsResponse.Code == http.StatusOK && strings.Contains(eventsResponse.Body.String(), "run.completed") {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("compat run did not complete")
}

func TestCompatArchiveConversationLifecycle(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()
	created := performJSON(t, handler, http.MethodPost, "/api/conversations", map[string]any{
		"title":            "待归档团队",
		"creation_mode":    "template",
		"team_template_id": "team",
		"workspace_path":   t.TempDir(),
	})
	if created.Code != http.StatusOK {
		t.Fatalf("create status = %d body=%s", created.Code, created.Body.String())
	}
	var createdBody struct {
		Conversation domain.Conversation `json:"conversation"`
	}
	decodeBody(t, created, &createdBody)
	conversationID := createdBody.Conversation.ID
	participantCount := len(createdBody.Conversation.Participants)

	archived := performJSON(t, handler, http.MethodPost, "/api/conversations/"+string(conversationID)+"/archive", nil)
	if archived.Code != http.StatusOK || !strings.Contains(archived.Body.String(), `"archivedAt"`) {
		t.Fatalf("archive status = %d body=%s", archived.Code, archived.Body.String())
	}
	activeList := performJSON(t, handler, http.MethodGet, "/api/conversations", nil)
	if strings.Contains(activeList.Body.String(), string(conversationID)) {
		t.Fatalf("active list contains archived team: %s", activeList.Body.String())
	}
	archivedList := performJSON(t, handler, http.MethodGet, "/api/conversations?archived=only", nil)
	if archivedList.Code != http.StatusOK || !strings.Contains(archivedList.Body.String(), string(conversationID)) {
		t.Fatalf("archived list status = %d body=%s", archivedList.Code, archivedList.Body.String())
	}
	stored, err := server.store.GetConversation(context.Background(), conversationID)
	if err != nil || stored.ArchivedAt == nil || len(stored.Participants) != participantCount {
		t.Fatalf("archived conversation = %#v error=%v", stored, err)
	}

	restored := performJSON(t, handler, http.MethodPost, "/api/conversations/"+string(conversationID)+"/restore", nil)
	if restored.Code != http.StatusOK {
		t.Fatalf("restore status = %d body=%s", restored.Code, restored.Body.String())
	}
	activeList = performJSON(t, handler, http.MethodGet, "/api/conversations", nil)
	if !strings.Contains(activeList.Body.String(), string(conversationID)) {
		t.Fatalf("active list does not contain restored team: %s", activeList.Body.String())
	}
}

func TestCompatArchiveConversationProtectsCompanyOfficeAndActiveRuns(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()
	now := time.Now().UTC()
	company := domain.Conversation{ID: "conv-company-archive", Kind: domain.ConversationKindCompany, Title: "董事长办公室", CreatedAt: now, UpdatedAt: now}
	team := domain.Conversation{ID: "conv-running-archive", Kind: domain.ConversationKindTeam, Title: "运行中团队", CreatedAt: now, UpdatedAt: now}
	if err := server.store.CreateConversation(context.Background(), company); err != nil {
		t.Fatal(err)
	}
	if err := server.store.CreateConversation(context.Background(), team); err != nil {
		t.Fatal(err)
	}
	if err := server.store.CreateRun(context.Background(), domain.Run{ID: "run-archive-active", ConversationID: team.ID, AgentID: "agent", Status: domain.RunRunning, CreatedAt: now}); err != nil {
		t.Fatal(err)
	}

	protected := performJSON(t, handler, http.MethodPost, "/api/conversations/"+string(company.ID)+"/archive", nil)
	if protected.Code != http.StatusBadRequest || !strings.Contains(protected.Body.String(), "董事长办公室不能归档") {
		t.Fatalf("company archive status = %d body=%s", protected.Code, protected.Body.String())
	}
	blocked := performJSON(t, handler, http.MethodPost, "/api/conversations/"+string(team.ID)+"/archive", nil)
	if blocked.Code != http.StatusConflict || !strings.Contains(blocked.Body.String(), "等待授权") {
		t.Fatalf("active archive status = %d body=%s", blocked.Code, blocked.Body.String())
	}
}

func TestCompanyActiveRunsReturnsOnlyNonTerminalConversationIDs(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()
	ctx := context.Background()
	now := time.Now().UTC()
	activeConversation := domain.Conversation{ID: "conv-active-indicator", Kind: domain.ConversationKindTeam, Title: "运行中团队", CreatedAt: now, UpdatedAt: now}
	completedConversation := domain.Conversation{ID: "conv-completed-indicator", Kind: domain.ConversationKindTeam, Title: "已完成团队", CreatedAt: now, UpdatedAt: now}
	for _, conversation := range []domain.Conversation{activeConversation, completedConversation} {
		if err := server.store.CreateConversation(ctx, conversation); err != nil {
			t.Fatal(err)
		}
	}
	for _, run := range []domain.Run{
		{ID: "run-active-indicator", ConversationID: activeConversation.ID, AgentID: "agent-active", Status: domain.RunRunning, CreatedAt: now},
		{ID: "run-completed-indicator", ConversationID: completedConversation.ID, AgentID: "agent-completed", Status: domain.RunCompleted, CreatedAt: now},
	} {
		if err := server.store.CreateRun(ctx, run); err != nil {
			t.Fatal(err)
		}
	}

	response := performJSON(t, handler, http.MethodGet, "/api/company/active-runs", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		ConversationIDs []domain.ID `json:"conversationIds"`
	}
	decodeBody(t, response, &body)
	if len(body.ConversationIDs) != 1 || body.ConversationIDs[0] != activeConversation.ID {
		t.Fatalf("conversationIds = %#v", body.ConversationIDs)
	}
}

func TestCompatDeleteConversationDeletesTeamEmployees(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()
	memStore := server.store.(*store.MemoryStore)

	created := performJSON(t, handler, http.MethodPost, "/api/conversations", map[string]any{
		"title":            "待删除团队",
		"creation_mode":    "template",
		"team_template_id": "team",
		"workspace_path":   t.TempDir(),
	})
	if created.Code != http.StatusOK {
		t.Fatalf("create status = %d body=%s", created.Code, created.Body.String())
	}
	var createdBody struct {
		Conversation domain.Conversation `json:"conversation"`
	}
	decodeBody(t, created, &createdBody)
	conversation := createdBody.Conversation
	if len(conversation.Participants) == 0 || conversation.Participants[0].EmployeeID == "" {
		t.Fatalf("created participants = %#v", conversation.Participants)
	}
	employeeID := domain.ID(conversation.Participants[0].EmployeeID)

	deleted := performJSON(t, handler, http.MethodDelete, "/api/conversations/"+string(conversation.ID), nil)
	if deleted.Code != http.StatusOK || !strings.Contains(deleted.Body.String(), `"status":"deleted"`) {
		t.Fatalf("delete status = %d body=%s", deleted.Code, deleted.Body.String())
	}
	if _, err := memStore.GetConversation(context.Background(), conversation.ID); err == nil {
		t.Fatal("deleted conversation still exists")
	}
	if _, err := memStore.GetEmployee(context.Background(), employeeID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetEmployee(%s) error = %v", employeeID, err)
	}
}

func TestCompatDeleteConversationProtectsCompanyOffice(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()
	conversation := domain.Conversation{
		ID:        "conv-protected-company-office",
		Kind:      domain.ConversationKindCompany,
		Title:     "董事长办公室",
		TeamID:    "company-office",
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	if err := server.store.CreateConversation(context.Background(), conversation); err != nil {
		t.Fatal(err)
	}

	deleted := performJSON(t, handler, http.MethodDelete, "/api/conversations/"+string(conversation.ID), nil)
	if deleted.Code != http.StatusBadRequest || !strings.Contains(deleted.Body.String(), "不能删除董事长办公室") {
		t.Fatalf("delete status = %d body=%s", deleted.Code, deleted.Body.String())
	}
	if _, err := server.store.GetConversation(context.Background(), conversation.ID); err != nil {
		t.Fatalf("protected conversation was removed: %v", err)
	}
}

func TestCompatGetConversationTurnPage(t *testing.T) {
	server := newTestServer()
	ctx := context.Background()
	now := time.Date(2026, 6, 19, 8, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-turn-api", Title: "轮次分页", WorkspacePath: t.TempDir(), CreatedAt: now, UpdatedAt: now}
	if err := server.store.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for index := 1; index <= 4; index++ {
		turnID := domain.ID("turn-api-" + string(rune('0'+index)))
		userMessage := domain.Message{
			ID:             domain.ID("msg-api-user-" + string(rune('0'+index))),
			ConversationID: conversation.ID,
			AgentID:        "agent-main",
			Role:           domain.RoleUser,
			Content:        []domain.ContentBlock{{Type: domain.ContentText, Text: "第" + string(rune('0'+index)) + "轮"}},
			CreatedAt:      now.Add(time.Duration(index) * time.Minute),
		}
		turn := domain.ConversationTurn{ID: turnID, ConversationID: conversation.ID, AgentID: "agent-main", Status: domain.RunCompleted, Source: domain.ConversationTurnSource{Kind: domain.ConversationTurnSourceHuman, Channel: "chat", SourceMessageID: userMessage.ID}, CreatedAt: userMessage.CreatedAt}
		if err := server.store.CreateConversationTurnWithMessage(ctx, turn, userMessage); err != nil {
			t.Fatalf("CreateConversationTurnWithMessage(%s) error = %v", userMessage.ID, err)
		}
		run := domain.Run{
			ID:             domain.ID("run-api-" + string(rune('0'+index))),
			ConversationID: conversation.ID,
			AgentID:        "agent-main",
			TurnID:         turnID,
			Status:         domain.RunCompleted,
			CreatedAt:      userMessage.CreatedAt.Add(10 * time.Second),
		}
		if err := server.store.CreateRun(ctx, run); err != nil {
			t.Fatalf("CreateRun(%s) error = %v", run.ID, err)
		}
		if err := server.store.AppendEvent(ctx, domain.Event{ID: domain.ID("event-api-" + string(rune('0'+index))), RunID: run.ID, ConversationID: conversation.ID, Type: domain.EventRunCompleted, CreatedAt: run.CreatedAt.Add(10 * time.Second)}); err != nil {
			t.Fatalf("AppendEvent(%s) error = %v", run.ID, err)
		}
		if err := server.store.AddMessage(ctx, domain.Message{
			ID:             domain.ID("msg-api-assistant-" + string(rune('0'+index))),
			ConversationID: conversation.ID,
			AgentID:        "agent-main",
			Role:           domain.RoleAssistant,
			RunID:          run.ID,
			TurnID:         turnID,
			Content:        []domain.ContentBlock{{Type: domain.ContentText, Text: "回复"}},
			CreatedAt:      run.CreatedAt.Add(20 * time.Second),
		}); err != nil {
			t.Fatalf("Add assistant message: %v", err)
		}
	}
	oldRunning := domain.Run{ID: "run-api-old-running", ConversationID: conversation.ID, AgentID: "agent-main", TurnID: "turn-api-1", Status: domain.RunRunning, CreatedAt: now.Add(90 * time.Second)}
	if err := server.store.CreateRun(ctx, oldRunning); err != nil {
		t.Fatalf("CreateRun(%s) error = %v", oldRunning.ID, err)
	}
	activeTurn, err := server.store.GetConversationTurn(ctx, "turn-api-1")
	if err != nil {
		t.Fatal(err)
	}
	activeTurn.Status = domain.RunRunning
	if err := server.store.UpdateConversationTurn(ctx, activeTurn); err != nil {
		t.Fatal(err)
	}
	if err := server.store.AppendEvent(ctx, domain.Event{ID: "event-api-old-running", RunID: oldRunning.ID, ConversationID: conversation.ID, Type: domain.EventRunStarted, CreatedAt: oldRunning.CreatedAt.Add(time.Second)}); err != nil {
		t.Fatalf("AppendEvent(old running) error = %v", err)
	}

	response := performJSON(t, server.Routes(), http.MethodGet, "/api/conversations/conv-turn-api?turnLimit=2", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Turns       []conversationTurnTestPayload `json:"turns"`
		EventCursor int64                         `json:"eventCursor"`
		PageInfo    struct {
			OldestCursor  string `json:"oldestCursor"`
			HasMoreBefore bool   `json:"hasMoreBefore"`
			TurnLimit     int    `json:"turnLimit"`
		} `json:"pageInfo"`
	}
	decodeBody(t, response, &body)
	if got := turnIDsFromPayload(body.Turns); strings.Join(got, ",") != "turn-api-1,turn-api-3,turn-api-4" {
		t.Fatalf("turns = %v", got)
	}
	if !body.PageInfo.HasMoreBefore || body.PageInfo.OldestCursor == "" || body.PageInfo.TurnLimit != 2 || body.EventCursor == 0 {
		t.Fatalf("pageInfo = %#v", body.PageInfo)
	}
	assertPayloadRunsBelongToTurns(t, body.Turns)

	previous := performJSON(t, server.Routes(), http.MethodGet, "/api/conversations/conv-turn-api?turnLimit=2&before="+body.PageInfo.OldestCursor, nil)
	if previous.Code != http.StatusOK {
		t.Fatalf("previous status = %d body=%s", previous.Code, previous.Body.String())
	}
	var previousBody struct {
		Turns []conversationTurnTestPayload `json:"turns"`
	}
	decodeBody(t, previous, &previousBody)
	if got := turnIDsFromPayload(previousBody.Turns); strings.Join(got, ",") != "turn-api-1,turn-api-2" {
		t.Fatalf("previous turns = %v", got)
	}
	assertPayloadRunsBelongToTurns(t, previousBody.Turns)

	otherMessage := domain.Message{
		ID:             "msg-api-other-user",
		ConversationID: conversation.ID,
		AgentID:        "agent-other",
		Role:           domain.RoleUser,
		Content:        []domain.ContentBlock{{Type: domain.ContentText, Text: "其他员工的新消息"}},
		CreatedAt:      now.Add(10 * time.Minute),
	}
	if err := server.store.CreateConversationTurnWithMessage(ctx, domain.ConversationTurn{ID: "turn-api-other", ConversationID: conversation.ID, AgentID: "agent-other", Status: domain.RunCompleted, Source: domain.ConversationTurnSource{Kind: domain.ConversationTurnSourceAgent, Channel: "direct", SourceMessageID: otherMessage.ID}, CreatedAt: otherMessage.CreatedAt}, otherMessage); err != nil {
		t.Fatalf("Create other-agent turn: %v", err)
	}
	filtered := performJSON(t, server.Routes(), http.MethodGet, "/api/conversations/conv-turn-api?turnLimit=2&agentId=agent-main", nil)
	if filtered.Code != http.StatusOK {
		t.Fatalf("filtered status = %d body=%s", filtered.Code, filtered.Body.String())
	}
	var filteredBody struct {
		Turns []conversationTurnTestPayload `json:"turns"`
	}
	decodeBody(t, filtered, &filteredBody)
	if got := turnIDsFromPayload(filteredBody.Turns); strings.Join(got, ",") != "turn-api-1,turn-api-3,turn-api-4" {
		t.Fatalf("filtered turns = %v", got)
	}
	assertPayloadRunsBelongToTurns(t, filteredBody.Turns)
}

func TestCompatCreateConversationRejectsDuplicateTeamNameInSameWorkspace(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()
	workspace := t.TempDir()

	first := performJSON(t, handler, http.MethodPost, "/api/conversations", map[string]any{
		"title":            "支付重构团队",
		"creation_mode":    "template",
		"team_template_id": "team",
		"workspace_path":   workspace,
	})
	if first.Code != http.StatusOK {
		t.Fatalf("first create status = %d body=%s", first.Code, first.Body.String())
	}

	duplicate := performJSON(t, handler, http.MethodPost, "/api/conversations", map[string]any{
		"title":            "支付重构团队",
		"creation_mode":    "template",
		"team_template_id": "team",
		"workspace_path":   workspace,
	})
	if duplicate.Code != http.StatusConflict {
		t.Fatalf("duplicate create status = %d body=%s", duplicate.Code, duplicate.Body.String())
	}
	duplicateBody := duplicate.Body.String()
	if !strings.Contains(duplicateBody, "团队名称已存在：支付重构团队") {
		t.Fatalf("duplicate body = %s, want user-facing duplicate team name message", duplicateBody)
	}
	if strings.Contains(duplicateBody, workspace) {
		t.Fatalf("duplicate body leaks workspace path: %s", duplicateBody)
	}

	otherWorkspace := performJSON(t, handler, http.MethodPost, "/api/conversations", map[string]any{
		"title":            "支付重构团队",
		"creation_mode":    "template",
		"team_template_id": "team",
		"workspace_path":   t.TempDir(),
	})
	if otherWorkspace.Code != http.StatusOK {
		t.Fatalf("other workspace create status = %d body=%s", otherWorkspace.Code, otherWorkspace.Body.String())
	}
}

func TestCompatUpdateCompanyOfficeWorkspacePath(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()
	memStore := server.store.(*store.MemoryStore)
	workspace := t.TempDir()
	nextWorkspace := t.TempDir()
	conversation := domain.Conversation{
		ID:            "conv-company-workspace",
		Kind:          domain.ConversationKindCompany,
		Title:         "董事长办公室",
		ThreadID:      "thread-company-workspace",
		WorkspacePath: workspace,
		Team: domain.ConversationTeam{
			TemplateID: "company_office",
			Name:       "董事长办公室",
		},
		Participants: []domain.ConversationAgent{{
			ID:       "assistant-workspace",
			Type:     "executive_assistant",
			Name:     "苏晚",
			Title:    "董事长助理",
			JoinedAt: time.Now().UTC(),
		}},
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	if err := memStore.CreateConversation(context.Background(), conversation); err != nil {
		t.Fatal(err)
	}

	update := performJSON(t, handler, http.MethodPatch, "/api/conversations/"+string(conversation.ID)+"/workspace", map[string]any{
		"workspace_path": nextWorkspace,
	})
	if update.Code != http.StatusOK {
		t.Fatalf("update workspace status = %d body=%s", update.Code, update.Body.String())
	}
	var updateBody struct {
		Conversation domain.Conversation `json:"conversation"`
	}
	decodeBody(t, update, &updateBody)
	if updateBody.Conversation.WorkspacePath != nextWorkspace {
		t.Fatalf("workspace path = %q, want %q", updateBody.Conversation.WorkspacePath, nextWorkspace)
	}
}

func TestCompatUpdateWorkspacePathRejectsTeamConversation(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()

	created := performJSON(t, handler, http.MethodPost, "/api/conversations", map[string]any{
		"title":            "测试团队",
		"creation_mode":    "template",
		"team_template_id": "team",
		"workspace_path":   t.TempDir(),
	})
	if created.Code != http.StatusOK {
		t.Fatalf("create status = %d body=%s", created.Code, created.Body.String())
	}
	var createdBody struct {
		Conversation domain.Conversation `json:"conversation"`
	}
	decodeBody(t, created, &createdBody)

	update := performJSON(t, handler, http.MethodPatch, "/api/conversations/"+string(createdBody.Conversation.ID)+"/workspace", map[string]any{
		"workspace_path": t.TempDir(),
	})
	if update.Code != http.StatusBadRequest {
		t.Fatalf("update team workspace status = %d body=%s", update.Code, update.Body.String())
	}
	if !strings.Contains(update.Body.String(), "只能修改董事长办公室路径") {
		t.Fatalf("body = %s, want company office only message", update.Body.String())
	}
}

func TestCompatCreateConversationAllowsAutomaticTeamName(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()

	response := performJSON(t, handler, http.MethodPost, "/api/conversations", map[string]any{
		"title":            "  ",
		"creation_mode":    "template",
		"workspace_path":   t.TempDir(),
		"team_template_id": "team",
	})
	if response.Code != http.StatusOK {
		t.Fatalf("create status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Conversation domain.Conversation `json:"conversation"`
	}
	decodeBody(t, response, &body)
	if body.Conversation.Title != "团队1" || body.Conversation.Team.Name != "团队1" {
		t.Fatalf("automatic team name = title:%q team:%q", body.Conversation.Title, body.Conversation.Team.Name)
	}
	if body.Conversation.NameSource != domain.ConversationNameSourceAutoPending {
		t.Fatalf("name source = %q, want %q", body.Conversation.NameSource, domain.ConversationNameSourceAutoPending)
	}
}

func TestCompatCreateConversationPersistsAdditionalWorkspaceRoots(t *testing.T) {
	server := newTestServer()
	primary := t.TempDir()
	additional := []string{t.TempDir(), t.TempDir()}

	response := performJSON(t, server.Routes(), http.MethodPost, "/api/conversations", map[string]any{
		"title":            "多项目团队",
		"creation_mode":    "template",
		"workspace_path":   primary,
		"workspace_roots":  additional,
		"team_template_id": "team",
	})
	if response.Code != http.StatusOK {
		t.Fatalf("create status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Conversation domain.Conversation `json:"conversation"`
	}
	decodeBody(t, response, &body)
	if !reflect.DeepEqual(body.Conversation.WorkspaceRoots, additional) {
		t.Fatalf("workspace roots = %#v, want %#v", body.Conversation.WorkspaceRoots, additional)
	}
}

func TestAutomaticTeamNameGeneratedFromFirstUserMessage(t *testing.T) {
	server := newTestServer()
	server.runtime.DefaultModel = "test-model"
	server.runtime.LLM = llm.FakeClient{Chunks: []llm.Chunk{
		{Type: llm.ChunkText, Text: "登录体验优化团队"},
		{Type: llm.ChunkDone},
	}}
	handler := server.Routes()
	created := performJSON(t, handler, http.MethodPost, "/api/conversations", map[string]any{
		"title":            "",
		"creation_mode":    "template",
		"workspace_path":   t.TempDir(),
		"team_template_id": "team",
	})
	if created.Code != http.StatusOK {
		t.Fatalf("create status = %d body=%s", created.Code, created.Body.String())
	}
	var createdBody struct {
		Conversation domain.Conversation `json:"conversation"`
	}
	decodeBody(t, created, &createdBody)
	eventStream, cancelEvents := server.events.SubscribeConversation(createdBody.Conversation.ID)
	defer cancelEvents()
	message := performJSON(t, handler, http.MethodPost, "/api/conversations/"+string(createdBody.Conversation.ID)+"/messages", map[string]any{
		"content": "优化登录和注册流程，让新用户更快完成首次使用",
	})
	if message.Code != http.StatusOK {
		t.Fatalf("message status = %d body=%s", message.Code, message.Body.String())
	}
	deadline := time.After(time.Second)
	for {
		select {
		case event := <-eventStream:
			if event.Type != domain.EventConversationUpdated {
				continue
			}
			conversation, err := server.store.GetConversation(context.Background(), createdBody.Conversation.ID)
			if err != nil {
				t.Fatal(err)
			}
			if conversation.NameSource != domain.ConversationNameSourceAutoGenerated || conversation.Title != "登录体验优化团队" || conversation.Team.Name != "登录体验优化团队" {
				t.Fatalf("generated team name = source:%q title:%q team:%q", conversation.NameSource, conversation.Title, conversation.Team.Name)
			}
			return
		case <-deadline:
			t.Fatal("automatic team name was not generated")
		}
	}
}

func TestCompatCreateConversationRejectsCompanyOfficeTemplate(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()

	response := performJSON(t, handler, http.MethodPost, "/api/conversations", map[string]any{
		"title":            "新项目团队",
		"creation_mode":    "template",
		"workspace_path":   t.TempDir(),
		"team_template_id": "company_office",
	})
	if response.Code != http.StatusBadRequest {
		t.Fatalf("create status = %d body=%s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "创建团队不能选择隐藏团队模版") {
		t.Fatalf("body = %s, want hidden team template rejected message", response.Body.String())
	}
}

func TestSaveTeamSettingsRejectsHiddenDefaultTeam(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()

	response := performJSON(t, handler, http.MethodPut, "/api/settings/teams", domain.TeamSettings{
		DefaultTeamTemplateID: "company_office",
		Items: []domain.TeamConfig{
			{
				ID:              "team",
				Name:            "测试团队",
				Enabled:         true,
				LeaderAgentType: "001",
				AgentTypes:      []domain.TeamAgentConfig{{Type: "001", AutoJoin: true}},
			},
			{
				ID:              "company_office",
				Name:            "董事长办公室",
				Enabled:         true,
				LeaderAgentType: "005",
				AgentTypes:      []domain.TeamAgentConfig{{Type: "005", AutoJoin: true}},
			},
		},
	})
	if response.Code != http.StatusBadRequest {
		t.Fatalf("save status = %d body=%s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "default team template must be user visible") {
		t.Fatalf("body = %s, want hidden default team template rejected message", response.Body.String())
	}
}

func TestCompatProjectFilesCreateAndSave(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()
	workspace := t.TempDir()

	createDirectory := performJSON(t, handler, http.MethodPost, "/api/project-files", map[string]any{
		"workspace_path": workspace,
		"path":           "docs",
		"type":           "directory",
	})
	if createDirectory.Code != http.StatusOK {
		t.Fatalf("create directory status = %d body=%s", createDirectory.Code, createDirectory.Body.String())
	}
	if info, err := os.Stat(filepath.Join(workspace, "docs")); err != nil || !info.IsDir() {
		t.Fatalf("created directory info=%v err=%v", info, err)
	}

	createFile := performJSON(t, handler, http.MethodPost, "/api/project-files", map[string]any{
		"workspace_path": workspace,
		"path":           "docs/notes.txt",
		"type":           "file",
		"content":        "初始内容\n",
	})
	if createFile.Code != http.StatusOK {
		t.Fatalf("create file status = %d body=%s", createFile.Code, createFile.Body.String())
	}

	saveFile := performJSON(t, handler, http.MethodPut, "/api/project-files", map[string]any{
		"workspace_path": workspace,
		"path":           "docs/notes.txt",
		"content":        "更新内容\n",
	})
	if saveFile.Code != http.StatusOK {
		t.Fatalf("save file status = %d body=%s", saveFile.Code, saveFile.Body.String())
	}
	content, err := os.ReadFile(filepath.Join(workspace, "docs", "notes.txt"))
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if string(content) != "更新内容\n" {
		t.Fatalf("content = %q", string(content))
	}
	var body map[string]any
	decodeBody(t, saveFile, &body)
	if body["preview"] != "更新内容\n" {
		t.Fatalf("preview = %#v", body["preview"])
	}

	deleteFile := performJSON(t, handler, http.MethodDelete, "/api/project-files", map[string]any{
		"workspace_path": workspace,
		"path":           "docs/notes.txt",
	})
	if deleteFile.Code != http.StatusOK {
		t.Fatalf("delete file status = %d body=%s", deleteFile.Code, deleteFile.Body.String())
	}
	if _, err := os.Stat(filepath.Join(workspace, "docs", "notes.txt")); !os.IsNotExist(err) {
		t.Fatalf("deleted file should not exist, err=%v", err)
	}
}

func TestCompatProjectFilesRejectsOutsidePath(t *testing.T) {
	server := newTestServer()
	workspace := t.TempDir()

	response := performJSON(t, server.Routes(), http.MethodPost, "/api/project-files", map[string]any{
		"workspace_path": workspace,
		"path":           "../outside.txt",
		"type":           "file",
	})
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	if _, err := os.Stat(filepath.Join(workspace, "..", "outside.txt")); !os.IsNotExist(err) {
		t.Fatalf("outside file should not exist, err=%v", err)
	}
}

func TestCompatProjectFilesEmptyBodyReturnsFriendlyError(t *testing.T) {
	server := newTestServer()
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/project-files", nil)

	server.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	if strings.Contains(response.Body.String(), "EOF") {
		t.Fatalf("response should not expose EOF: %s", response.Body.String())
	}
}

func TestConversationFileReferenceReturnsNumberedContext(t *testing.T) {
	server := newTestServer()
	workspace := t.TempDir()
	if err := os.MkdirAll(filepath.Join(workspace, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	lines := make([]string, 300)
	for index := range lines {
		lines[index] = fmt.Sprintf("第 %d 行", index+1)
	}
	if err := os.WriteFile(filepath.Join(workspace, "src", "my file.ts"), []byte(strings.Join(lines, "\r\n")+"\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	conversation := domain.Conversation{ID: "conv-file-reference", WorkspacePath: workspace, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := server.store.CreateConversation(context.Background(), conversation); err != nil {
		t.Fatal(err)
	}

	response := performJSON(t, server.Routes(), http.MethodGet, "/api/conversations/conv-file-reference/file-reference?path=src%2Fmy%20file.ts&line=150", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	var payload projectFileReferencePayload
	decodeBody(t, response, &payload)
	if payload.Path != "src/my file.ts" || payload.RequestedLine != 150 || payload.TotalLines != 300 {
		t.Fatalf("payload = %#v", payload)
	}
	if payload.StartLine != 30 || payload.EndLine != 270 || len(payload.Lines) != 241 || !payload.Truncated {
		t.Fatalf("context range = %d-%d len=%d truncated=%t", payload.StartLine, payload.EndLine, len(payload.Lines), payload.Truncated)
	}
	if payload.Lines[120].Number != 150 || payload.Lines[120].Text != "第 150 行" {
		t.Fatalf("target line = %#v", payload.Lines[120])
	}
}

func TestConversationFileReferenceRejectsUnsafeOrInvalidTargets(t *testing.T) {
	server := newTestServer()
	workspace := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(workspace, "binary.bin"), []byte{'a', 0, 'b'}, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "short.txt"), []byte("只有一行\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("不能读取\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	symlinkAvailable := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(workspace, "outside-link.txt")) == nil
	conversation := domain.Conversation{ID: "conv-file-reference-invalid", WorkspacePath: workspace, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := server.store.CreateConversation(context.Background(), conversation); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		query  string
		status int
		text   string
	}{
		{name: "目录穿越", query: "path=..%2Fsecret.txt&line=1", status: http.StatusBadRequest, text: "不在当前工作区"},
		{name: "绝对路径", query: "path=%2Ftmp%2Fsecret.txt&line=1", status: http.StatusBadRequest, text: "不在当前工作区"},
		{name: "反斜杠路径", query: "path=src%5Csecret.txt&line=1", status: http.StatusBadRequest, text: "不在当前工作区"},
		{name: "二进制", query: "path=binary.bin&line=1", status: http.StatusUnsupportedMediaType, text: "不是可预览文本"},
		{name: "行号越界", query: "path=short.txt&line=2", status: http.StatusNotFound, text: "文件或行号已不存在"},
		{name: "非法行号", query: "path=short.txt&line=0", status: http.StatusBadRequest, text: "文件或行号已不存在"},
	}
	if symlinkAvailable {
		tests = append(tests, struct {
			name   string
			query  string
			status int
			text   string
		}{name: "符号链接越界", query: "path=outside-link.txt&line=1", status: http.StatusBadRequest, text: "不在当前工作区"})
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := performJSON(t, server.Routes(), http.MethodGet, "/api/conversations/conv-file-reference-invalid/file-reference?"+test.query, nil)
			if response.Code != test.status || !strings.Contains(response.Body.String(), test.text) {
				t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
			}
		})
	}
}

func TestConversationFileReferenceCapsLongText(t *testing.T) {
	server := newTestServer()
	workspace := t.TempDir()
	longLine := strings.Repeat("\t界", projectFileReferenceOutputLimit)
	if err := os.WriteFile(filepath.Join(workspace, "long.txt"), []byte(longLine+"\n第二行\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	conversation := domain.Conversation{ID: "conv-file-reference-long", WorkspacePath: workspace, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := server.store.CreateConversation(context.Background(), conversation); err != nil {
		t.Fatal(err)
	}

	response := performJSON(t, server.Routes(), http.MethodGet, "/api/conversations/conv-file-reference-long/file-reference?path=long.txt&line=1", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	var payload projectFileReferencePayload
	decodeBody(t, response, &payload)
	if !payload.Truncated || len(payload.Lines) == 0 || !utf8.ValidString(payload.Lines[0].Text) || len(response.Body.Bytes()) > projectFileReferenceOutputLimit {
		t.Fatalf("long reference should be safely truncated: body=%d payload=%#v", len(response.Body.Bytes()), payload)
	}
}

func TestCompatProjectStatusIncludesGitReviewChanges(t *testing.T) {
	server := newTestServer()
	workspace := t.TempDir()
	runGitCommand(t, workspace, "init")
	runGitCommand(t, workspace, "config", "user.email", "test@example.com")
	runGitCommand(t, workspace, "config", "user.name", "测试用户")
	if err := os.WriteFile(filepath.Join(workspace, "notes.txt"), []byte("第一版\n"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	runGitCommand(t, workspace, "add", "notes.txt")
	runGitCommand(t, workspace, "commit", "-m", "新增笔记")
	if err := os.WriteFile(filepath.Join(workspace, "notes.txt"), []byte("第一版\n第二版\n"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	runGitCommand(t, workspace, "add", "notes.txt")
	runGitCommand(t, workspace, "commit", "-m", "更新笔记")
	if err := os.WriteFile(filepath.Join(workspace, "notes.txt"), []byte("第一版\n第二版\n未提交\n"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/project-status?workspace_path="+workspace, nil)
	server.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	var body map[string]any
	decodeBody(t, response, &body)
	git, ok := body["git"].(map[string]any)
	if !ok {
		t.Fatalf("git payload = %#v", body["git"])
	}
	uncommitted, ok := git["uncommittedChanges"].([]any)
	if !ok || len(uncommitted) != 1 {
		t.Fatalf("uncommittedChanges = %#v", git["uncommittedChanges"])
	}
	uncommittedItem, ok := uncommitted[0].(map[string]any)
	if !ok {
		t.Fatalf("uncommitted item = %#v", uncommitted[0])
	}
	if uncommittedItem["source"] != "uncommitted" || uncommittedItem["path"] != filepath.Join(workspace, "notes.txt") {
		t.Fatalf("uncommitted item = %#v", uncommittedItem)
	}
	if diff, _ := uncommittedItem["diff"].(string); !strings.Contains(diff, "+未提交") {
		t.Fatalf("uncommitted diff = %q", diff)
	}
	commits, ok := git["commits"].([]any)
	if !ok || len(commits) == 0 {
		t.Fatalf("commits = %#v", git["commits"])
	}
	latestCommit, ok := commits[0].(map[string]any)
	if !ok {
		t.Fatalf("latest commit = %#v", commits[0])
	}
	if latestCommit["title"] != "更新笔记" {
		t.Fatalf("latest commit title = %#v", latestCommit["title"])
	}
	changes, ok := latestCommit["changes"].([]any)
	if !ok || len(changes) != 0 || latestCommit["changesLoaded"] != false {
		t.Fatalf("latest commit changes = %#v", latestCommit["changes"])
	}
	commitHash, _ := latestCommit["hash"].(string)
	detailResponse := httptest.NewRecorder()
	detailRequest := httptest.NewRequest(http.MethodGet, "/api/project-git/commit?workspace_path="+workspace+"&hash="+commitHash, nil)
	server.Routes().ServeHTTP(detailResponse, detailRequest)
	if detailResponse.Code != http.StatusOK {
		t.Fatalf("commit detail status = %d body=%s", detailResponse.Code, detailResponse.Body.String())
	}
	var detailBody map[string]any
	decodeBody(t, detailResponse, &detailBody)
	detailCommit, ok := detailBody["commit"].(map[string]any)
	if !ok || detailCommit["changesLoaded"] != true {
		t.Fatalf("commit detail = %#v", detailBody["commit"])
	}
	changes, ok = detailCommit["changes"].([]any)
	if !ok || len(changes) != 1 {
		t.Fatalf("commit detail changes = %#v", detailCommit["changes"])
	}
	commitChange, ok := changes[0].(map[string]any)
	if !ok {
		t.Fatalf("commit change = %#v", changes[0])
	}
	if commitChange["source"] != "commit" || commitChange["commitTitle"] != "更新笔记" {
		t.Fatalf("commit change = %#v", commitChange)
	}
	if diff, _ := commitChange["diff"].(string); !strings.Contains(diff, "+第二版") {
		t.Fatalf("commit diff = %q", diff)
	}
	branches, ok := git["branches"].([]any)
	if !ok || len(branches) == 0 {
		t.Fatalf("branches = %#v", git["branches"])
	}
}

func TestCompatProjectGitCanCommitSwitchAndPush(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()
	workspace := t.TempDir()
	runGitCommand(t, workspace, "init")
	runGitCommand(t, workspace, "config", "user.email", "test@example.com")
	runGitCommand(t, workspace, "config", "user.name", "测试用户")
	if err := os.WriteFile(filepath.Join(workspace, "notes.txt"), []byte("初始内容\n"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	runGitCommand(t, workspace, "add", "notes.txt")
	runGitCommand(t, workspace, "commit", "-m", "初始提交")
	initialBranch := strings.TrimSpace(runGitCommand(t, workspace, "branch", "--show-current"))
	runGitCommand(t, workspace, "branch", "feature")

	if err := os.WriteFile(filepath.Join(workspace, "notes.txt"), []byte("初始内容\n待提交内容\n"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	blockedSwitch := performJSON(t, handler, http.MethodPost, "/api/project-git/switch", map[string]any{
		"workspace_path": workspace,
		"branch":         "feature",
	})
	if blockedSwitch.Code != http.StatusConflict || !strings.Contains(blockedSwitch.Body.String(), "请先提交当前修改") {
		t.Fatalf("blocked switch status=%d body=%s", blockedSwitch.Code, blockedSwitch.Body.String())
	}

	commit := performJSON(t, handler, http.MethodPost, "/api/project-git/commit", map[string]any{
		"workspace_path": workspace,
		"message":        "保存工作区修改",
	})
	if commit.Code != http.StatusOK {
		t.Fatalf("commit status=%d body=%s", commit.Code, commit.Body.String())
	}
	if title := strings.TrimSpace(runGitCommand(t, workspace, "log", "-1", "--format=%s")); title != "保存工作区修改" {
		t.Fatalf("commit title = %q", title)
	}

	switchResponse := performJSON(t, handler, http.MethodPost, "/api/project-git/switch", map[string]any{
		"workspace_path": workspace,
		"branch":         "feature",
	})
	if switchResponse.Code != http.StatusOK {
		t.Fatalf("switch status=%d body=%s", switchResponse.Code, switchResponse.Body.String())
	}
	if branch := strings.TrimSpace(runGitCommand(t, workspace, "branch", "--show-current")); branch != "feature" {
		t.Fatalf("current branch = %q", branch)
	}

	remote := filepath.Join(t.TempDir(), "remote.git")
	command := exec.Command("git", "init", "--bare", remote)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git init --bare failed: %v\n%s", err, string(output))
	}
	runGitCommand(t, workspace, "remote", "add", "origin", remote)
	push := performJSON(t, handler, http.MethodPost, "/api/project-git/push", map[string]any{
		"workspace_path": workspace,
	})
	if push.Code != http.StatusOK {
		t.Fatalf("push status=%d body=%s", push.Code, push.Body.String())
	}
	if upstream := strings.TrimSpace(runGitCommand(t, workspace, "rev-parse", "--abbrev-ref", "@{upstream}")); upstream != "origin/feature" {
		t.Fatalf("upstream = %q initialBranch=%q", upstream, initialBranch)
	}
}

func TestCompatRunExplicitDefaultExternalWriteWaitsForApproval(t *testing.T) {
	memStore := store.NewMemoryStore()
	seedAPITestSettings(t, memStore)
	bus := events.NewMemoryBus()
	service := permissions.NewInteractiveService()
	externalPath := filepath.Join(t.TempDir(), "permission.txt")
	rt := &runtime.Runtime{
		LLM: llm.FakeClient{Chunks: []llm.Chunk{
			{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
				ID:        "write-1",
				Name:      "write",
				Arguments: map[string]any{"file_path": externalPath, "content": "blocked"},
			}},
			{Type: llm.ChunkDone},
		}},
		Tools:       tools.NewStaticRegistry(tools.WriteTool{}),
		Store:       memStore,
		Events:      bus,
		EventLog:    memStore,
		Permissions: service,
		Limits:      runtime.Limits{MaxIterations: 2, MaxToolCalls: 2},
	}
	server := NewServer(memStore, bus, rt, service)
	handler := server.Routes()
	workspacePath := t.TempDir()

	created := performJSON(t, handler, http.MethodPost, "/api/conversations", map[string]any{
		"title":            "权限测试团队",
		"creation_mode":    "template",
		"team_template_id": "team",
		"workspace_path":   workspacePath,
	})
	var createdBody struct {
		Conversation map[string]any `json:"conversation"`
	}
	decodeBody(t, created, &createdBody)
	conversationID, _ := createdBody.Conversation["id"].(string)
	messageResponse := performJSON(t, handler, http.MethodPost, "/api/conversations/"+conversationID+"/messages", map[string]any{
		"content":              "write",
		"tool_permission_mode": "default",
	})
	var messageBody struct {
		Message map[string]any `json:"message"`
		Run     map[string]any `json:"run"`
	}
	decodeBody(t, messageResponse, &messageBody)
	runID, _ := messageBody.Run["id"].(string)
	if runID == "" {
		t.Fatalf("message did not start run: %s", messageResponse.Body.String())
	}
	pending := waitPermissionForTool(t, service, "write-1")
	if items := service.List(); len(items) != 1 {
		t.Fatalf("pending permissions = %#v", items)
	}
	events := bus.Events()
	if !hasEvent(events, domain.EventToolPermissionRequired) {
		t.Fatalf("permission event not found: %#v", events)
	}
	if hasEvent(events, domain.EventToolCompleted) {
		t.Fatalf("tool should not complete before approval: %#v", events)
	}
	service.Resolve(pending.Request.ID, permissions.Decision{Allowed: false, Reason: "test done"})
	if _, err := os.Stat(externalPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("rejected tool created file, stat error = %v", err)
	}
	_ = performJSON(t, handler, http.MethodPost, "/api/runs/"+runID+"/cancel", map[string]any{})
}

func TestCompatMessageStartedRunCanBeCancelled(t *testing.T) {
	memStore := store.NewMemoryStore()
	seedAPITestSettings(t, memStore)
	bus := events.NewMemoryBus()
	rt := &runtime.Runtime{
		LLM:      blockingClient{},
		Store:    memStore,
		Events:   bus,
		EventLog: memStore,
		Limits:   runtime.Limits{MaxIterations: 2, MaxToolCalls: 2},
	}
	server := NewServer(memStore, bus, rt, permissions.NewInteractiveService())
	handler := server.Routes()

	created := performJSON(t, handler, http.MethodPost, "/api/conversations", map[string]any{
		"title":            "取消测试团队",
		"creation_mode":    "template",
		"team_template_id": "team",
	})
	var createdBody struct {
		Conversation map[string]any `json:"conversation"`
	}
	decodeBody(t, created, &createdBody)
	conversationID, _ := createdBody.Conversation["id"].(string)

	messageResponse := performJSON(t, handler, http.MethodPost, "/api/conversations/"+conversationID+"/messages", map[string]any{
		"content": "开始一个长任务",
	})
	if messageResponse.Code != http.StatusOK {
		t.Fatalf("create message status = %d body=%s", messageResponse.Code, messageResponse.Body.String())
	}
	var messageBody struct {
		Run map[string]any `json:"run"`
	}
	decodeBody(t, messageResponse, &messageBody)
	runID, _ := messageBody.Run["id"].(string)
	if runID == "" {
		t.Fatalf("run id is empty")
	}
	waitRun(t, memStore, domain.ID(runID))

	cancelResponse := performJSON(t, handler, http.MethodPost, "/api/runs/"+runID+"/cancel", map[string]any{})
	if cancelResponse.Code != http.StatusOK {
		t.Fatalf("cancel status = %d body=%s", cancelResponse.Code, cancelResponse.Body.String())
	}
	if !strings.Contains(cancelResponse.Body.String(), `"status":"cancelling"`) {
		t.Fatalf("cancel body = %s", cancelResponse.Body.String())
	}

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		events, err := memStore.ListRunEvents(context.Background(), domain.ID(runID))
		if err != nil {
			t.Fatal(err)
		}
		if hasEvent(events, domain.EventRunCancelled) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	events, _ := memStore.ListRunEvents(context.Background(), domain.ID(runID))
	t.Fatalf("run %s was not cancelled, events=%#v", runID, events)
}

func TestPermissionApprove(t *testing.T) {
	service := permissions.NewInteractiveService()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan permissions.Decision, 1)
	go func() {
		decision, _ := service.Decide(ctx, permissions.Request{
			ID:        "perm-1",
			RunID:     "run-1",
			CreatedAt: time.Now().UTC(),
		})
		done <- decision
	}()
	waitPermission(t, service, "perm-1")

	server := NewServer(store.NewMemoryStore(), events.NewMemoryBus(), &runtime.Runtime{}, service)
	summary := httptest.NewRecorder()
	server.Routes().ServeHTTP(summary, httptest.NewRequest(http.MethodGet, "/api/permissions/summary", nil))
	if summary.Code != http.StatusOK || !strings.Contains(summary.Body.String(), `"pendingCount":1`) {
		t.Fatalf("summary status=%d body=%s", summary.Code, summary.Body.String())
	}
	response := performJSON(t, server.Routes(), http.MethodPost, "/v1/permissions/perm-1/approve", map[string]any{"scope": "run"})
	if response.Code != http.StatusOK {
		t.Fatalf("approve status = %d", response.Code)
	}
	select {
	case decision := <-done:
		if !decision.Allowed || decision.Scope != domain.PermissionGrantRun {
			t.Fatalf("decision.Allowed = false")
		}
	case <-time.After(time.Second):
		t.Fatalf("permission decision timed out")
	}

	conflict := performJSON(t, server.Routes(), http.MethodPost, "/api/permissions/perm-1/reject", map[string]any{})
	if conflict.Code != http.StatusConflict {
		t.Fatalf("second permission action status = %d body=%s", conflict.Code, conflict.Body.String())
	}
	missing := performJSON(t, server.Routes(), http.MethodPost, "/api/permissions/missing/approve", map[string]any{})
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing permission action status = %d body=%s", missing.Code, missing.Body.String())
	}
	history := httptest.NewRecorder()
	server.Routes().ServeHTTP(history, httptest.NewRequest(http.MethodGet, "/api/permissions?state=handled", nil))
	if history.Code != http.StatusOK || !strings.Contains(history.Body.String(), `"status":"approved"`) || !strings.Contains(history.Body.String(), `"grantedScope":"run"`) {
		t.Fatalf("handled permissions status=%d body=%s", history.Code, history.Body.String())
	}
	invalidState := httptest.NewRecorder()
	server.Routes().ServeHTTP(invalidState, httptest.NewRequest(http.MethodGet, "/api/permissions?state=unknown", nil))
	if invalidState.Code != http.StatusBadRequest {
		t.Fatalf("invalid permission state status=%d body=%s", invalidState.Code, invalidState.Body.String())
	}
}

func TestPermissionApproveRejectsInvalidScope(t *testing.T) {
	service := permissions.NewInteractiveService()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_, _ = service.Decide(ctx, permissions.Request{ID: "perm-invalid-scope", RunID: "run-1", CreatedAt: time.Now().UTC()})
	}()
	waitPermission(t, service, "perm-invalid-scope")

	server := NewServer(store.NewMemoryStore(), events.NewMemoryBus(), &runtime.Runtime{}, service)
	response := performJSON(t, server.Routes(), http.MethodPost, "/api/permissions/perm-invalid-scope/approve", map[string]any{"scope": "forever"})
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid scope status=%d body=%s", response.Code, response.Body.String())
	}
	if pending := service.List(); len(pending) != 1 || pending[0].Request.ID != "perm-invalid-scope" {
		t.Fatalf("无效授权范围不应消费待审批记录: %#v", pending)
	}
}

func TestCompatPermissionReject(t *testing.T) {
	service := permissions.NewInteractiveService()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan permissions.Decision, 1)
	go func() {
		decision, _ := service.Decide(ctx, permissions.Request{
			ID:        "perm-compat",
			RunID:     "run-1",
			CreatedAt: time.Now().UTC(),
		})
		done <- decision
	}()
	waitPermission(t, service, "perm-compat")

	server := NewServer(store.NewMemoryStore(), events.NewMemoryBus(), &runtime.Runtime{}, service)
	listResponse := httptest.NewRecorder()
	listRequest := httptest.NewRequest(http.MethodGet, "/api/permissions", nil)
	server.Routes().ServeHTTP(listResponse, listRequest)
	if listResponse.Code != http.StatusOK || !strings.Contains(listResponse.Body.String(), "perm-compat") {
		t.Fatalf("list permissions failed status=%d body=%s", listResponse.Code, listResponse.Body.String())
	}

	response := performJSON(t, server.Routes(), http.MethodPost, "/api/permissions/perm-compat/reject", map[string]any{"reason": "不允许"})
	if response.Code != http.StatusOK {
		t.Fatalf("reject status = %d body=%s", response.Code, response.Body.String())
	}
	select {
	case decision := <-done:
		if decision.Allowed || decision.Reason != "不允许" {
			t.Fatalf("decision = %#v", decision)
		}
	case <-time.After(time.Second):
		t.Fatalf("permission decision timed out")
	}
}

func TestPermissionListIncludesDisplayContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	memStore := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID: "conv-permission", Title: "发布项目", ThreadID: "thread-permission", WorkspacePath: "/workspace/release-app",
		Team:         domain.ConversationTeam{Name: "发布团队"},
		Participants: []domain.ConversationAgent{{ID: "agent-release", EmployeeID: "0007", Name: "张明", Title: "发布经理", JoinedAt: now}},
		CreatedAt:    now, UpdatedAt: now,
	}
	if err := memStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	service := permissions.NewInteractiveService()
	go func() {
		_, _ = service.Decide(ctx, permissions.Request{
			ID: "perm-context", RunID: "run-context", ConversationID: conversation.ID, AgentID: "agent-release",
			ToolCall:      domain.ToolCall{ID: "call-context", Name: "shell", Arguments: map[string]any{"command": "make release"}},
			ToolSpec:      permissions.ToolSpec{Name: "shell", Description: "执行发布命令", PermissionMode: "ask"},
			WorkspacePath: conversation.WorkspacePath, CreatedAt: now,
		})
	}()
	waitPermission(t, service, "perm-context")
	server := NewServer(memStore, events.NewMemoryBus(), &runtime.Runtime{}, service)

	response := httptest.NewRecorder()
	server.Routes().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/permissions?state=pending", nil))
	body := response.Body.String()
	if response.Code != http.StatusOK || !strings.Contains(body, `"agentName":"张明"`) || !strings.Contains(body, `"teamName":"发布团队"`) || !strings.Contains(body, `"projectName":"release-app"`) {
		t.Fatalf("permission context status=%d body=%s", response.Code, body)
	}
	service.Resolve("perm-context", permissions.Decision{Allowed: false, Reason: "测试结束"})
}

func TestCompatSettingsPersist(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()

	modelResponse := performJSON(t, handler, http.MethodPut, "/api/settings/model", map[string]any{
		"provider_name":     "custom",
		"base_url":          "https://example.test/v1",
		"api_key":           "secret",
		"model":             "demo-model",
		"temperature":       0.2,
		"max_output_tokens": 1234,
	})
	if modelResponse.Code != http.StatusOK {
		t.Fatalf("save model settings status = %d body=%s", modelResponse.Code, modelResponse.Body.String())
	}
	var modelBody struct {
		Settings map[string]any `json:"settings"`
	}
	decodeBody(t, modelResponse, &modelBody)
	if got := modelBody.Settings["defaultModel"]; got != "custom/demo-model" {
		t.Fatalf("defaultModel = %v", got)
	}
	if got := modelBody.Settings["apiKey"]; got != "secret" {
		t.Fatalf("apiKey = %v", got)
	}
	secondModelResponse := performJSON(t, handler, http.MethodPut, "/api/settings/model", map[string]any{
		"provider_name": "deepseek",
		"base_url":      "https://api.deepseek.com/chat/completions",
		"model":         "deepseek-chat",
	})
	if secondModelResponse.Code != http.StatusOK {
		t.Fatalf("save second model settings status = %d body=%s", secondModelResponse.Code, secondModelResponse.Body.String())
	}
	settings, err := server.store.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if settings.Model.APIKey != "" {
		t.Fatalf("active provider inherited old api key")
	}
	if settings.Model.BaseURL != "https://api.deepseek.com/v1" {
		t.Fatalf("normalized base url = %q", settings.Model.BaseURL)
	}
	transcriptionResponse := performJSON(t, handler, http.MethodPut, "/api/settings/transcription", map[string]any{
		"api_key":      "speech-secret",
		"workspace_id": "dashscope-workspace",
		"model":        "paraformer-realtime-v2",
		"endpoint":     "wss://dashscope-workspace.cn-beijing.maas.aliyuncs.com/api-ws/v1/inference",
	})
	if transcriptionResponse.Code != http.StatusOK {
		t.Fatalf("save transcription settings status = %d body=%s", transcriptionResponse.Code, transcriptionResponse.Body.String())
	}
	var transcriptionBody struct {
		Settings map[string]any `json:"settings"`
	}
	decodeBody(t, transcriptionResponse, &transcriptionBody)
	if transcriptionBody.Settings["apiKey"] != "" || transcriptionBody.Settings["apiKeyConfigured"] != true {
		t.Fatalf("transcription payload leaked key or missing configured flag: %#v", transcriptionBody.Settings)
	}
	if transcriptionBody.Settings["workspaceId"] != "dashscope-workspace" || transcriptionBody.Settings["model"] != "paraformer-realtime-v2" {
		t.Fatalf("transcription payload = %#v", transcriptionBody.Settings)
	}

	preserveTranscriptionResponse := performJSON(t, handler, http.MethodPut, "/api/settings/transcription", map[string]any{
		"workspace_id": "dashscope-workspace-2",
		"model":        "paraformer-realtime-v2",
	})
	if preserveTranscriptionResponse.Code != http.StatusOK {
		t.Fatalf("preserve transcription key status = %d body=%s", preserveTranscriptionResponse.Code, preserveTranscriptionResponse.Body.String())
	}
	settings, err = server.store.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if settings.Transcription.APIKey != "speech-secret" || settings.Transcription.WorkspaceID != "dashscope-workspace-2" {
		t.Fatalf("transcription settings were not preserved: %#v", settings.Transcription)
	}

	speechResponse := performJSON(t, handler, http.MethodPut, "/api/settings/speech", map[string]any{
		"api_key":          "tts-secret",
		"workspace_id":     "dashscope-workspace",
		"model":            "qwen3-tts-flash",
		"voice":            "Cherry",
		"language":         "Chinese",
		"instructions":     "冷静、干练地朗读。",
		"endpoint":         "https://dashscope-workspace.cn-beijing.maas.aliyuncs.com/api/v1",
		"enabled":          true,
		"playback_mode":    "interrupt",
		"voice_input_mode": "always_on",
		"voice_send_mode":  "interrupt",
	})
	if speechResponse.Code != http.StatusOK {
		t.Fatalf("save speech settings status = %d body=%s", speechResponse.Code, speechResponse.Body.String())
	}
	var speechBody struct {
		Settings map[string]any `json:"settings"`
	}
	decodeBody(t, speechResponse, &speechBody)
	if speechBody.Settings["apiKey"] != "" || speechBody.Settings["apiKeyConfigured"] != true {
		t.Fatalf("speech payload leaked key or missing configured flag: %#v", speechBody.Settings)
	}
	if speechBody.Settings["model"] != "qwen3-tts-flash" || speechBody.Settings["voice"] != "Cherry" || speechBody.Settings["playbackMode"] != "interrupt" {
		t.Fatalf("speech payload = %#v", speechBody.Settings)
	}
	if speechBody.Settings["voiceInputMode"] != "always_on" {
		t.Fatalf("speech voice input mode = %#v", speechBody.Settings)
	}
	if speechBody.Settings["voiceSendMode"] != "interrupt" {
		t.Fatalf("speech voice send mode = %#v", speechBody.Settings)
	}

	preserveSpeechResponse := performJSON(t, handler, http.MethodPut, "/api/settings/speech", map[string]any{
		"workspace_id":     "dashscope-workspace-3",
		"model":            "qwen3-tts-flash",
		"voice":            "Cherry",
		"language":         "Chinese",
		"instructions":     "稳重地朗读。",
		"endpoint":         "https://dashscope-workspace.cn-beijing.maas.aliyuncs.com/api/v1",
		"enabled":          true,
		"playback_mode":    "interrupt",
		"voice_input_mode": "manual",
		"voice_send_mode":  "queue",
	})
	if preserveSpeechResponse.Code != http.StatusOK {
		t.Fatalf("preserve speech key status = %d body=%s", preserveSpeechResponse.Code, preserveSpeechResponse.Body.String())
	}
	settings, err = server.store.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if settings.TextToSpeech.APIKey != "tts-secret" || settings.TextToSpeech.WorkspaceID != "dashscope-workspace-3" || settings.TextToSpeech.PlaybackMode != "interrupt" || settings.TextToSpeech.VoiceInputMode != "manual" || settings.TextToSpeech.VoiceSendMode != "queue" {
		t.Fatalf("speech settings were not preserved: %#v", settings.TextToSpeech)
	}

	proxyResponse := performJSON(t, handler, http.MethodPut, "/api/settings/proxy", map[string]any{
		"http":     "http://127.0.0.1:8080",
		"https":    "http://127.0.0.1:8081",
		"no_proxy": []string{"localhost", "127.0.0.1"},
	})
	if proxyResponse.Code != http.StatusOK {
		t.Fatalf("save proxy status = %d", proxyResponse.Code)
	}

	mcpResponse := performJSON(t, handler, http.MethodPut, "/api/settings/mcp", map[string]any{
		"servers": []map[string]any{
			{
				"name":    "fs",
				"type":    "stdio",
				"command": "mcp-fs",
				"args":    []string{"."},
				"enabled": true,
			},
		},
	})
	if mcpResponse.Code != http.StatusOK {
		t.Fatalf("save mcp status = %d", mcpResponse.Code)
	}

	loadResponse := httptest.NewRecorder()
	loadRequest := httptest.NewRequest(http.MethodGet, "/api/settings/mcp", nil)
	handler.ServeHTTP(loadResponse, loadRequest)
	if loadResponse.Code != http.StatusOK || !strings.Contains(loadResponse.Body.String(), `"name":"fs"`) {
		t.Fatalf("load mcp failed status=%d body=%s", loadResponse.Code, loadResponse.Body.String())
	}
}

func TestCompatDeleteModelProvider(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()

	first := performJSON(t, handler, http.MethodPut, "/api/settings/model", map[string]any{
		"provider_name": "openai",
		"base_url":      "https://api.openai.com/v1",
		"api_key":       "openai-secret",
		"model":         "gpt-test",
	})
	if first.Code != http.StatusOK {
		t.Fatalf("save first provider status = %d body=%s", first.Code, first.Body.String())
	}
	second := performJSON(t, handler, http.MethodPut, "/api/settings/model", map[string]any{
		"provider_name": "deepseek",
		"base_url":      "https://api.deepseek.com/v1",
		"model":         "deepseek-chat",
	})
	if second.Code != http.StatusOK {
		t.Fatalf("save second provider status = %d body=%s", second.Code, second.Body.String())
	}

	deleted := performJSON(t, handler, http.MethodDelete, "/api/settings/model/providers/openai", map[string]any{})
	if deleted.Code != http.StatusOK {
		t.Fatalf("delete provider status = %d body=%s", deleted.Code, deleted.Body.String())
	}
	if strings.Contains(deleted.Body.String(), "openai-secret") {
		t.Fatalf("delete provider response leaked api key: %s", deleted.Body.String())
	}
	settings, err := server.store.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(settings.Model.Providers) != 1 || settings.Model.Providers[0].Name != "deepseek" {
		t.Fatalf("providers after delete = %#v", settings.Model.Providers)
	}

	last := performJSON(t, handler, http.MethodDelete, "/api/settings/model/providers/deepseek", map[string]any{})
	if last.Code != http.StatusBadRequest {
		t.Fatalf("delete last provider status = %d body=%s", last.Code, last.Body.String())
	}
}

func TestCompatModelProviderPersistsThroughConfigFile(t *testing.T) {
	dir := t.TempDir()
	stateRoot := filepath.Join(dir, "workspaces")
	configPath := filepath.Join(dir, "config.yaml")
	fileStore, err := store.NewJSONFileStoreWithConfig(stateRoot, configPath)
	if err != nil {
		t.Fatalf("NewJSONFileStoreWithConfig() error = %v", err)
	}
	server := NewServer(fileStore, events.NewMemoryBus(), &runtime.Runtime{}, permissions.NewInteractiveService())
	handler := server.Routes()

	saved := performJSON(t, handler, http.MethodPut, "/api/settings/model", map[string]any{
		"provider_name":     "deepseek",
		"base_url":          "https://api.deepseek.com/v1",
		"api_key":           "deepseek-secret",
		"model":             "deepseek-chat",
		"temperature":       0.8,
		"max_output_tokens": 8192,
	})
	if saved.Code != http.StatusOK {
		t.Fatalf("save provider status = %d body=%s", saved.Code, saved.Body.String())
	}

	reloadedStore, err := store.NewJSONFileStoreWithConfig(stateRoot, configPath)
	if err != nil {
		t.Fatalf("reload store error = %v", err)
	}
	reloadedServer := NewServer(reloadedStore, events.NewMemoryBus(), &runtime.Runtime{}, permissions.NewInteractiveService())
	loaded := httptest.NewRecorder()
	reloadedServer.Routes().ServeHTTP(loaded, httptest.NewRequest(http.MethodGet, "/api/settings/model", nil))
	if loaded.Code != http.StatusOK {
		t.Fatalf("load provider status = %d body=%s", loaded.Code, loaded.Body.String())
	}
	body := loaded.Body.String()
	for _, want := range []string{`"providerName":"deepseek"`, `"baseUrl":"https://api.deepseek.com/v1"`, `"model":"deepseek-chat"`, `"defaultModel":"deepseek/deepseek-chat"`, `"apiKeyConfigured":true`} {
		if !strings.Contains(body, want) {
			t.Fatalf("loaded settings missing %s: %s", want, body)
		}
	}
}

func TestCompatRenameModelProviderPreservesKey(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()

	existing := performJSON(t, handler, http.MethodPut, "/api/settings/model", map[string]any{
		"provider_name": "deepseek",
		"base_url":      "https://api.deepseek.com/v1",
		"api_key":       "deepseek-secret",
		"model":         "deepseek-chat",
	})
	if existing.Code != http.StatusOK {
		t.Fatalf("save existing provider status = %d body=%s", existing.Code, existing.Body.String())
	}
	first := performJSON(t, handler, http.MethodPut, "/api/settings/model", map[string]any{
		"provider_name": "custom",
		"base_url":      "https://example.test/v1",
		"api_key":       "custom-secret",
		"model":         "demo-model",
	})
	if first.Code != http.StatusOK {
		t.Fatalf("save provider status = %d body=%s", first.Code, first.Body.String())
	}
	renamed := performJSON(t, handler, http.MethodPut, "/api/settings/model", map[string]any{
		"provider_name":          "deepseek",
		"previous_provider_name": "custom",
		"base_url":               "https://api.deepseek.com/v1",
		"model":                  "deepseek-chat",
	})
	if renamed.Code != http.StatusOK {
		t.Fatalf("rename provider status = %d body=%s", renamed.Code, renamed.Body.String())
	}
	settings, err := server.store.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(settings.Model.Providers) != 1 {
		t.Fatalf("providers after rename = %#v", settings.Model.Providers)
	}
	var provider domain.ProviderSettings
	deepseekCount := 0
	for _, item := range settings.Model.Providers {
		if item.Name == "custom" {
			t.Fatalf("old provider still exists: %#v", settings.Model.Providers)
		}
		if item.Name == "deepseek" {
			deepseekCount++
			provider = item
		}
	}
	if deepseekCount != 1 {
		t.Fatalf("deepseek provider count = %d providers=%#v", deepseekCount, settings.Model.Providers)
	}
	if provider.Name != "deepseek" || provider.APIKey != "custom-secret" || !provider.Enabled {
		t.Fatalf("renamed provider = %#v", provider)
	}
	if settings.Model.DefaultModel != "deepseek/deepseek-chat" {
		t.Fatalf("default model = %q", settings.Model.DefaultModel)
	}
}

func TestCompatSaveInactiveProviderModels(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()

	active := performJSON(t, handler, http.MethodPut, "/api/settings/model", map[string]any{
		"provider_name": "glm",
		"base_url":      "https://open.bigmodel.cn/api/coding/paas/v4",
		"api_key":       "glm-secret",
		"model":         "glm-5",
		"models":        []string{"glm-5"},
	})
	if active.Code != http.StatusOK {
		t.Fatalf("save active provider status = %d body=%s", active.Code, active.Body.String())
	}
	inactive := performJSON(t, handler, http.MethodPut, "/api/settings/model", map[string]any{
		"provider_name":          "deepseek21",
		"previous_provider_name": "deepseek",
		"base_url":               "https://api.deepseek.com/v1",
		"api_key":                "deepseek-secret",
		"models":                 []string{"deepseek-chat"},
	})
	if inactive.Code != http.StatusOK {
		t.Fatalf("save inactive provider status = %d body=%s", inactive.Code, inactive.Body.String())
	}
	settings, err := server.store.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if settings.Model.DefaultModel != "glm/glm-5" {
		t.Fatalf("default model changed = %q", settings.Model.DefaultModel)
	}
	var saved domain.ProviderSettings
	for _, provider := range settings.Model.Providers {
		if provider.Name == "deepseek21" {
			saved = provider
		}
	}
	if saved.Name != "deepseek21" || saved.Enabled {
		t.Fatalf("inactive provider = %#v", saved)
	}
	if len(saved.Models) != 1 || saved.Models[0] != "deepseek-chat" {
		t.Fatalf("inactive provider models = %#v", saved.Models)
	}

	listed := httptest.NewRecorder()
	handler.ServeHTTP(listed, httptest.NewRequest(http.MethodGet, "/api/settings/models", nil))
	if listed.Code != http.StatusOK {
		t.Fatalf("list models status = %d body=%s", listed.Code, listed.Body.String())
	}
	body := listed.Body.String()
	for _, want := range []string{`"id":"glm/glm-5"`, `"id":"deepseek21/deepseek-chat"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("listed models missing %s: %s", want, body)
		}
	}

	payload := modelSettingsPayload(domain.ModelSettings{
		Providers: []domain.ProviderSettings{{
			Name:    "custom",
			BaseURL: "https://api.openai.com/v1",
			Models:  []string{"glm-5"},
		}},
	})
	providers, ok := payload["providers"].([]map[string]any)
	if !ok || len(providers) != 1 {
		t.Fatalf("payload providers = %#v", payload["providers"])
	}
}

func TestCompatSaveModelTypesPerModel(t *testing.T) {
	server := newTestServer()
	response := performJSON(t, server.Routes(), http.MethodPut, "/api/settings/model", map[string]any{
		"provider_name": "glm",
		"base_url":      "https://open.bigmodel.cn/api/coding/paas/v4",
		"api_key":       "glm-secret",
		"model":         "glm-5.3-flash",
		"default_model": "glm/glm-5.3-flash",
		"models":        []string{"glm-5.3-flash", "glm-text"},
		"providers": []map[string]any{{
			"name":       "glm",
			"baseUrl":    "https://open.bigmodel.cn/api/coding/paas/v4",
			"apiKey":     "glm-secret",
			"models":     []string{"glm-5.3-flash", "glm-text"},
			"modelTypes": map[string]string{"glm-5.3-flash": "multimodal", "glm-text": "text"},
			"enabled":    true,
		}},
	})
	if response.Code != http.StatusOK {
		t.Fatalf("save model types status = %d body=%s", response.Code, response.Body.String())
	}
	settings, err := server.store.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	provider := settings.Model.Providers[0]
	if provider.ModelTypes["glm-5.3-flash"] != domain.ModelTypeMultimodal || provider.ModelTypes["glm-text"] != domain.ModelTypeText {
		t.Fatalf("saved model types = %#v", provider.ModelTypes)
	}
	if !strings.Contains(response.Body.String(), `"modelTypes":{"glm-5.3-flash":"multimodal","glm-text":"text"}`) {
		t.Fatalf("response missing model types: %s", response.Body.String())
	}
}

func TestCompatListModelsPreservesNamespacedProviderModel(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()

	response := performJSON(t, handler, http.MethodPut, "/api/settings/model", map[string]any{
		"provider_name": "ollama",
		"base_url":      "http://127.0.0.1:11434/v1",
		"api_key":       "ollama",
		"model":         "openbmb/minicpm-v4.6:latest",
		"models":        []string{"openbmb/minicpm-v4.6:latest"},
	})
	if response.Code != http.StatusOK {
		t.Fatalf("save ollama provider status = %d body=%s", response.Code, response.Body.String())
	}

	listed := httptest.NewRecorder()
	handler.ServeHTTP(listed, httptest.NewRequest(http.MethodGet, "/api/settings/models", nil))
	if listed.Code != http.StatusOK {
		t.Fatalf("list models status = %d body=%s", listed.Code, listed.Body.String())
	}
	body := listed.Body.String()
	for _, want := range []string{
		`"id":"ollama/openbmb/minicpm-v4.6:latest"`,
		`"providerName":"ollama"`,
		`"modelId":"openbmb/minicpm-v4.6:latest"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("listed namespaced model missing %s: %s", want, body)
		}
	}
	if strings.Contains(body, `"providerName":"openbmb"`) {
		t.Fatalf("listed namespaced model used model namespace as provider: %s", body)
	}
}

func TestCompatCreateSelfReviewUsesRequestedAgent(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:       "conv-self-review",
		Title:    "测试会话",
		ThreadID: "thread-self-review",
		Team: domain.ConversationTeam{
			TemplateID:      "dev",
			Name:            "内置团队",
			LeaderAgentType: "main",
			AgentTypes:      []domain.TeamAgentConfig{{Type: "main"}, {Type: "general"}},
		},
		Participants: []domain.ConversationAgent{
			{ID: "main", Type: "main", Name: "Main", JoinedAt: now},
			{ID: "general-abc234", Type: "general", Name: "通用工程师", JoinedAt: now},
		},
		WorkspacePath: t.TempDir(),
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := server.store.CreateConversation(context.Background(), conversation); err != nil {
		t.Fatal(err)
	}

	response := performJSON(t, handler, http.MethodPost, "/api/conversations/conv-self-review/self-review", map[string]any{
		"agent_id": "general-abc234",
	})
	if response.Code != http.StatusOK {
		t.Fatalf("self review status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Run struct {
			AgentID string `json:"agentId"`
		} `json:"run"`
	}
	decodeBody(t, response, &body)
	if body.Run.AgentID != "general-abc234" {
		t.Fatalf("agent id = %q", body.Run.AgentID)
	}
}

func TestCompatSaveModelSettingsFallsBackWhenDefaultModelEmpty(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()

	response := performJSON(t, handler, http.MethodPut, "/api/settings/model", map[string]any{
		"provider_name": "custom",
		"base_url":      "https://example.test/v1",
		"api_key":       "secret",
		"model":         "demo-model",
		"default_model": "",
	})
	if response.Code != http.StatusOK {
		t.Fatalf("save model settings status = %d body=%s", response.Code, response.Body.String())
	}
	settings, err := server.store.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if settings.Model.DefaultModel != "custom/demo-model" {
		t.Fatalf("default model = %q", settings.Model.DefaultModel)
	}
	if settings.Model.ProviderName != "custom" || settings.Model.Model != "demo-model" {
		t.Fatalf("model selection = %#v", settings.Model)
	}
}

func TestCompatSaveModelSettingsUsesProviderDraftsForDefaultModel(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()

	initial := performJSON(t, handler, http.MethodPut, "/api/settings/model", map[string]any{
		"provider_name": "glm",
		"base_url":      "https://open.bigmodel.cn/api/coding/paas/v4",
		"api_key":       "glm-secret",
		"model":         "glm-5",
		"default_model": "glm/glm-5",
		"models":        []string{"glm-5"},
	})
	if initial.Code != http.StatusOK {
		t.Fatalf("save initial provider status = %d body=%s", initial.Code, initial.Body.String())
	}

	saved := performJSON(t, handler, http.MethodPut, "/api/settings/model", map[string]any{
		"provider_name":          "glm",
		"previous_provider_name": "glm",
		"base_url":               "https://open.bigmodel.cn/api/coding/paas/v4",
		"api_key":                "glm-secret",
		"model":                  "glm-5",
		"default_model":          "deepseek/deepseek-chat",
		"models":                 []string{"glm-5"},
		"providers": []map[string]any{
			{
				"name":             "glm",
				"baseUrl":          "https://open.bigmodel.cn/api/coding/paas/v4",
				"apiKey":           "glm-secret",
				"models":           []string{"glm-5"},
				"apiKeyConfigured": true,
				"enabled":          false,
			},
			{
				"name":             "deepseek",
				"baseUrl":          "https://api.deepseek.com/v1",
				"apiKey":           "deepseek-secret",
				"models":           []string{"deepseek-chat"},
				"apiKeyConfigured": true,
				"enabled":          true,
			},
		},
	})
	if saved.Code != http.StatusOK {
		t.Fatalf("save provider drafts status = %d body=%s", saved.Code, saved.Body.String())
	}
	settings, err := server.store.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if settings.Model.ProviderName != "deepseek" || settings.Model.Model != "deepseek-chat" || settings.Model.DefaultModel != "deepseek/deepseek-chat" {
		t.Fatalf("default model selection = %#v", settings.Model)
	}
	for _, provider := range settings.Model.Providers {
		if provider.Name == "deepseek" && (!provider.Enabled || len(provider.Models) != 1 || provider.Models[0] != "deepseek-chat") {
			t.Fatalf("deepseek provider = %#v", provider)
		}
		if provider.Name == "glm" && provider.Enabled {
			t.Fatalf("glm should not stay enabled: %#v", provider)
		}
	}
}

func TestCompatCatalogDiscovery(t *testing.T) {
	workspace := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeTestFile(t, filepath.Join(workspace, ".nocode", "skills", "review", "SKILL.md"), `---
name: code-review
description: 代码审查技能
user-invocable: false
disable-model-invocation: true
---
# Code Review
`)
	writeTestFile(t, filepath.Join(workspace, ".nocode", "skills", "design", "SKILL.md"), `---
name: design
description: 设计技能
---
# Design
`)
	writeTestFile(t, filepath.Join(workspace, ".nocode", "agents", "explore.md"), `---
name: Explore
description: 只读探索代码库。
---
你是只读探索子代理。
`)

	server := newTestServer()
	handler := server.Routes()

	skillsResponse := httptest.NewRecorder()
	skillsRequest := httptest.NewRequest(http.MethodGet, "/api/skills?workspace_path="+workspace, nil)
	handler.ServeHTTP(skillsResponse, skillsRequest)
	if skillsResponse.Code != http.StatusOK {
		t.Fatalf("skills status = %d body=%s", skillsResponse.Code, skillsResponse.Body.String())
	}
	var skillsBody struct {
		Skills []map[string]any `json:"skills"`
	}
	decodeBody(t, skillsResponse, &skillsBody)
	var projectSkill map[string]any
	var builtinSkill map[string]any
	var pptxCraftSkill map[string]any
	for _, skill := range skillsBody.Skills {
		if skill["name"] == "design" {
			projectSkill = skill
		}
		if skill["sourceLabel"] == "系统" {
			builtinSkill = skill
		}
		if skill["name"] == "pptx-craft" {
			pptxCraftSkill = skill
		}
	}
	if projectSkill == nil {
		t.Fatalf("project skill missing: %s", skillsResponse.Body.String())
	}
	if got := projectSkill["sourceLabel"]; got != "项目" {
		t.Fatalf("skill sourceLabel = %v", got)
	}
	if got := projectSkill["userInvocable"]; got != true {
		t.Fatalf("skill userInvocable = %v", got)
	}
	if builtinSkill == nil {
		t.Fatalf("builtin skill missing: %s", skillsResponse.Body.String())
	}
	if pptxCraftSkill == nil {
		t.Fatalf("pptx-craft builtin skill missing: %s", skillsResponse.Body.String())
	}
	if got := pptxCraftSkill["sourceLabel"]; got != "系统" {
		t.Fatalf("pptx-craft sourceLabel = %v", got)
	}

	agentsResponse := httptest.NewRecorder()
	agentsRequest := httptest.NewRequest(http.MethodGet, "/api/settings/agents", nil)
	handler.ServeHTTP(agentsResponse, agentsRequest)
	if agentsResponse.Code != http.StatusOK {
		t.Fatalf("agents status = %d body=%s", agentsResponse.Code, agentsResponse.Body.String())
	}
	toolsResponse := httptest.NewRecorder()
	toolsRequest := httptest.NewRequest(http.MethodGet, "/api/tools", nil)
	handler.ServeHTTP(toolsResponse, toolsRequest)
	if toolsResponse.Code != http.StatusOK || !strings.Contains(toolsResponse.Body.String(), `"name":"recruit_employee"`) || !strings.Contains(toolsResponse.Body.String(), `"name":"list_employees"`) || strings.Contains(toolsResponse.Body.String(), `"name":"list_agents"`) {
		t.Fatalf("tools status = %d body=%s", toolsResponse.Code, toolsResponse.Body.String())
	}

	createResponse := performJSON(t, handler, http.MethodPost, "/api/conversations", map[string]any{
		"title":            "工具测试团队",
		"creation_mode":    "template",
		"team_template_id": "team",
		"workspace_path":   workspace,
	})
	if createResponse.Code != http.StatusOK {
		t.Fatalf("create conversation status = %d body=%s", createResponse.Code, createResponse.Body.String())
	}

	rejectResponse := performJSON(t, handler, http.MethodPost, "/api/conversations", map[string]any{
		"title":            "缺失模板团队",
		"creation_mode":    "template",
		"team_template_id": "missing",
		"workspace_path":   workspace,
	})
	if rejectResponse.Code != http.StatusBadRequest {
		t.Fatalf("create conversation with missing agent status = %d body=%s", rejectResponse.Code, rejectResponse.Body.String())
	}
}

func TestCompatWorkspaceOptions(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()
	workspace := t.TempDir()

	created := performJSON(t, handler, http.MethodPost, "/api/conversations", map[string]any{
		"title":            "工作区测试团队",
		"creation_mode":    "template",
		"team_template_id": "team",
		"workspace_path":   workspace,
	})
	if created.Code != http.StatusOK {
		t.Fatalf("create conversation status = %d body=%s", created.Code, created.Body.String())
	}

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/workspace-options", nil)
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("workspace options status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Workspaces []map[string]string `json:"workspaces"`
	}
	decodeBody(t, response, &body)
	if len(body.Workspaces) < 2 {
		t.Fatalf("workspace options length = %d body=%s", len(body.Workspaces), response.Body.String())
	}
	if got := body.Workspaces[1]["path"]; got != workspace {
		t.Fatalf("workspace path = %q, want %q", got, workspace)
	}
}

func TestFireEmployeeRejectsExecutiveAssistant(t *testing.T) {
	server := newTestServer()
	now := time.Now().UTC()
	employee := domain.Employee{
		ID:             "emp-assistant",
		AgentType:      "executive_assistant",
		ParticipantID:  "executive_assistant",
		ConversationID: "conv-company",
		TeamID:         "company",
		TeamName:       "董事长办公室",
		Name:           "董事长助理",
		Title:          "董事长助理",
		Role:           domain.EmployeeRoleExecutiveAssistant,
		Status:         domain.EmployeeStatusActive,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := server.store.CreateEmployee(context.Background(), employee); err != nil {
		t.Fatalf("create employee: %v", err)
	}

	response := performJSON(t, server.Routes(), http.MethodDelete, "/api/employees/emp-assistant", map[string]any{})
	if response.Code != http.StatusBadRequest {
		t.Fatalf("delete assistant status = %d body=%s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "董事长助理不能被开除") {
		t.Fatalf("delete assistant body = %s", response.Body.String())
	}
	reloaded, err := server.store.GetEmployee(context.Background(), "emp-assistant")
	if err != nil {
		t.Fatalf("reload employee: %v", err)
	}
	if reloaded.Status != domain.EmployeeStatusActive {
		t.Fatalf("assistant status = %q, want active", reloaded.Status)
	}
}

func TestFireEmployeeRejectsTeamLeader(t *testing.T) {
	server := newTestServer()
	now := time.Now().UTC()
	employee := domain.Employee{
		ID:             "emp-leader",
		AgentType:      "001",
		ParticipantID:  "leader",
		ConversationID: "conv-team",
		TeamID:         "team",
		TeamName:       "测试团队",
		Name:           "团队负责人",
		Title:          "团队负责人",
		Role:           domain.EmployeeRoleTeamLeader,
		Status:         domain.EmployeeStatusActive,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := server.store.CreateEmployee(context.Background(), employee); err != nil {
		t.Fatalf("create employee: %v", err)
	}

	response := performJSON(t, server.Routes(), http.MethodDelete, "/api/employees/emp-leader", map[string]any{})
	if response.Code != http.StatusBadRequest {
		t.Fatalf("delete team leader status = %d body=%s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "团队负责人不能被开除") {
		t.Fatalf("delete team leader body = %s", response.Body.String())
	}
	reloaded, err := server.store.GetEmployee(context.Background(), "emp-leader")
	if err != nil {
		t.Fatalf("reload employee: %v", err)
	}
	if reloaded.Status != domain.EmployeeStatusActive {
		t.Fatalf("team leader status = %q, want active", reloaded.Status)
	}
}

func TestUpdateEmployeeAppearanceUpdatesEmployeeAndParticipant(t *testing.T) {
	server := newTestServer()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:       "conv-appearance",
		Title:    "形象测试团队",
		ThreadID: "thread-appearance",
		Team: domain.ConversationTeam{
			TemplateID:      "team",
			Name:            "测试团队",
			LeaderAgentType: "001",
		},
		Participants: []domain.ConversationAgent{{
			ID:         "agent-appearance",
			EmployeeID: "emp-appearance",
			Type:       "001",
			Name:       "测试员工",
			Role:       domain.EmployeeRoleEmployee,
			Appearance: "style-01",
			JoinedAt:   now,
		}},
		WorkspacePath:   t.TempDir(),
		ReasoningEffort: "medium",
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := server.store.CreateConversation(context.Background(), conversation); err != nil {
		t.Fatalf("create conversation: %v", err)
	}
	employee := domain.Employee{
		ID:             "emp-appearance",
		AgentType:      "001",
		ParticipantID:  "agent-appearance",
		ConversationID: "conv-appearance",
		TeamID:         "team",
		TeamName:       "测试团队",
		Name:           "测试员工",
		Title:          "工程师",
		Role:           domain.EmployeeRoleEmployee,
		Status:         domain.EmployeeStatusActive,
		Appearance:     "style-01",
		ModelName:      "provider/model-a",
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := server.store.CreateEmployee(context.Background(), employee); err != nil {
		t.Fatalf("create employee: %v", err)
	}

	response := performJSON(t, server.Routes(), http.MethodPatch, "/api/employees/emp-appearance", map[string]any{
		"appearance": "style-04",
	})
	if response.Code != http.StatusOK {
		t.Fatalf("patch employee status = %d body=%s", response.Code, response.Body.String())
	}

	reloaded, err := server.store.GetEmployee(context.Background(), "emp-appearance")
	if err != nil {
		t.Fatalf("reload employee: %v", err)
	}
	if reloaded.Appearance != "style-04" {
		t.Fatalf("employee appearance = %q, want style-04", reloaded.Appearance)
	}
	if reloaded.ModelName != "provider/model-a" {
		t.Fatalf("model name = %q, want provider/model-a", reloaded.ModelName)
	}
	updatedConversation, err := server.store.GetConversation(context.Background(), "conv-appearance")
	if err != nil {
		t.Fatalf("reload conversation: %v", err)
	}
	if updatedConversation.Participants[0].Appearance != "style-04" {
		t.Fatalf("participant appearance = %q, want style-04", updatedConversation.Participants[0].Appearance)
	}
}

func TestUpdateEmployeeCustomAppearanceImageOverridesAndClearsWithPreset(t *testing.T) {
	server := newTestServer()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:       "conv-custom-appearance",
		Title:    "自定义形象测试团队",
		ThreadID: "thread-custom-appearance",
		Participants: []domain.ConversationAgent{{
			ID:         "agent-custom-appearance",
			EmployeeID: "emp-custom-appearance",
			Type:       "001",
			Name:       "测试员工",
			Role:       domain.EmployeeRoleEmployee,
			Appearance: "style-01",
			JoinedAt:   now,
		}},
		WorkspacePath: t.TempDir(),
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := server.store.CreateConversation(context.Background(), conversation); err != nil {
		t.Fatalf("create conversation: %v", err)
	}
	if err := server.store.CreateEmployee(context.Background(), domain.Employee{
		ID:             "emp-custom-appearance",
		AgentType:      "001",
		ParticipantID:  "agent-custom-appearance",
		ConversationID: "conv-custom-appearance",
		Name:           "测试员工",
		Title:          "工程师",
		Role:           domain.EmployeeRoleEmployee,
		Status:         domain.EmployeeStatusActive,
		Appearance:     "style-01",
		CreatedAt:      now,
		UpdatedAt:      now,
	}); err != nil {
		t.Fatalf("create employee: %v", err)
	}
	image := "data:image/png;base64,iVBORw0KGgo="

	response := performJSON(t, server.Routes(), http.MethodPatch, "/api/employees/emp-custom-appearance", map[string]any{
		"custom_appearance_image": image,
	})
	if response.Code != http.StatusOK {
		t.Fatalf("patch custom appearance status = %d body=%s", response.Code, response.Body.String())
	}
	reloaded, err := server.store.GetEmployee(context.Background(), "emp-custom-appearance")
	if err != nil {
		t.Fatalf("reload employee: %v", err)
	}
	if reloaded.CustomAppearanceImage != image {
		t.Fatalf("employee custom image = %q", reloaded.CustomAppearanceImage)
	}
	updatedConversation, err := server.store.GetConversation(context.Background(), "conv-custom-appearance")
	if err != nil {
		t.Fatalf("reload conversation: %v", err)
	}
	if updatedConversation.Participants[0].CustomAppearanceImage != image {
		t.Fatalf("participant custom image = %q", updatedConversation.Participants[0].CustomAppearanceImage)
	}

	response = performJSON(t, server.Routes(), http.MethodPatch, "/api/employees/emp-custom-appearance", map[string]any{
		"appearance": "style-04",
	})
	if response.Code != http.StatusOK {
		t.Fatalf("patch preset appearance status = %d body=%s", response.Code, response.Body.String())
	}
	reloaded, err = server.store.GetEmployee(context.Background(), "emp-custom-appearance")
	if err != nil {
		t.Fatalf("reload employee after preset: %v", err)
	}
	if reloaded.Appearance != "style-04" || reloaded.CustomAppearanceImage != "" {
		t.Fatalf("employee appearance/custom = %q/%q", reloaded.Appearance, reloaded.CustomAppearanceImage)
	}
}

func TestUpdateEmployeeGenderUpdatesEmployeeParticipantAndDefaultAppearance(t *testing.T) {
	server := newTestServer()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:       "conv-gender",
		Title:    "性别测试团队",
		ThreadID: "thread-gender",
		Team: domain.ConversationTeam{
			TemplateID:      "team",
			Name:            "测试团队",
			LeaderAgentType: "001",
		},
		Participants: []domain.ConversationAgent{{
			ID:         "agent-gender",
			EmployeeID: "emp-gender",
			Type:       "001",
			Name:       "测试员工",
			Role:       domain.EmployeeRoleEmployee,
			Gender:     domain.EmployeeGenderMale,
			Appearance: "style-01",
			JoinedAt:   now,
		}},
		WorkspacePath:   t.TempDir(),
		ReasoningEffort: "medium",
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := server.store.CreateConversation(context.Background(), conversation); err != nil {
		t.Fatalf("create conversation: %v", err)
	}
	if err := server.store.CreateEmployee(context.Background(), domain.Employee{
		ID:             "emp-gender",
		AgentType:      "001",
		ParticipantID:  "agent-gender",
		ConversationID: "conv-gender",
		TeamID:         "team",
		TeamName:       "测试团队",
		Name:           "测试员工",
		Title:          "工程师",
		Role:           domain.EmployeeRoleEmployee,
		Status:         domain.EmployeeStatusActive,
		Gender:         domain.EmployeeGenderMale,
		Appearance:     "style-01",
		CreatedAt:      now,
		UpdatedAt:      now,
	}); err != nil {
		t.Fatalf("create employee: %v", err)
	}

	response := performJSON(t, server.Routes(), http.MethodPatch, "/api/employees/emp-gender", map[string]any{
		"gender": "female",
	})
	if response.Code != http.StatusOK {
		t.Fatalf("patch employee status = %d body=%s", response.Code, response.Body.String())
	}

	reloaded, err := server.store.GetEmployee(context.Background(), "emp-gender")
	if err != nil {
		t.Fatalf("reload employee: %v", err)
	}
	if reloaded.Gender != domain.EmployeeGenderFemale {
		t.Fatalf("employee gender = %q, want female", reloaded.Gender)
	}
	if reloaded.Appearance != "style-02" {
		t.Fatalf("employee appearance = %q, want first female appearance", reloaded.Appearance)
	}
	updatedConversation, err := server.store.GetConversation(context.Background(), "conv-gender")
	if err != nil {
		t.Fatalf("reload conversation: %v", err)
	}
	if updatedConversation.Participants[0].Gender != domain.EmployeeGenderFemale {
		t.Fatalf("participant gender = %q, want female", updatedConversation.Participants[0].Gender)
	}
	if updatedConversation.Participants[0].Appearance != "style-02" {
		t.Fatalf("participant appearance = %q, want style-02", updatedConversation.Participants[0].Appearance)
	}
	if !strings.Contains(response.Body.String(), `"gender":"female"`) {
		t.Fatalf("response should include gender: %s", response.Body.String())
	}
	drainedBatch, err := server.store.ClaimAgentInboxMessages(context.Background(), "conv-gender", "agent-gender", domain.AgentInboxModeSteer, time.Now().UTC())
	if err != nil {
		t.Fatalf("drain gender inbox: %v", err)
	}
	drained := drainedBatch.Entries
	if len(drained) != 1 {
		t.Fatalf("gender change inbox = %#v", drained)
	}
	if drained[0].Role != domain.RoleSystem || drained[0].Source != domain.AgentInboxSourceProfileChange || drained[0].Mode != domain.AgentInboxModeSteer {
		t.Fatalf("gender change inbox metadata = %#v", drained[0])
	}
	if !strings.Contains(drained[0].Content, "你的性别已经更改为“女”") {
		t.Fatalf("gender change inbox content = %q", drained[0].Content)
	}
}

func TestUpdateEmployeeNameUpdatesParticipantAndEnqueuesMemory(t *testing.T) {
	server := newTestServer()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:       "conv-rename",
		Title:    "改名测试团队",
		ThreadID: "thread-rename",
		Participants: []domain.ConversationAgent{{
			ID:         "agent-rename",
			EmployeeID: "emp-rename",
			Type:       "001",
			Name:       "旧名字",
			JoinedAt:   now,
		}},
		WorkspacePath: t.TempDir(),
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := server.store.CreateConversation(context.Background(), conversation); err != nil {
		t.Fatalf("create conversation: %v", err)
	}
	if err := server.store.CreateEmployee(context.Background(), domain.Employee{
		ID:             "emp-rename",
		AgentType:      "001",
		ParticipantID:  "agent-rename",
		ConversationID: "conv-rename",
		Name:           "旧名字",
		Title:          "工程师",
		Role:           domain.EmployeeRoleEmployee,
		Status:         domain.EmployeeStatusActive,
		CreatedAt:      now,
		UpdatedAt:      now,
	}); err != nil {
		t.Fatalf("create employee: %v", err)
	}

	response := performJSON(t, server.Routes(), http.MethodPatch, "/api/employees/emp-rename", map[string]any{
		"name": "新名字",
	})
	if response.Code != http.StatusOK {
		t.Fatalf("patch employee status = %d body=%s", response.Code, response.Body.String())
	}
	reloaded, err := server.store.GetEmployee(context.Background(), "emp-rename")
	if err != nil {
		t.Fatalf("reload employee: %v", err)
	}
	if reloaded.Name != "新名字" {
		t.Fatalf("employee name = %q, want 新名字", reloaded.Name)
	}
	updatedConversation, err := server.store.GetConversation(context.Background(), "conv-rename")
	if err != nil {
		t.Fatalf("reload conversation: %v", err)
	}
	if updatedConversation.Participants[0].Name != "新名字" {
		t.Fatalf("participant name = %q, want 新名字", updatedConversation.Participants[0].Name)
	}
	drainedBatch, err := server.store.ClaimAgentInboxMessages(context.Background(), "conv-rename", "agent-rename", domain.AgentInboxModeSteer, time.Now().UTC())
	if err != nil {
		t.Fatalf("drain name inbox: %v", err)
	}
	drained := drainedBatch.Entries
	if len(drained) != 1 {
		t.Fatalf("name change inbox = %#v", drained)
	}
	if drained[0].Role != domain.RoleSystem || drained[0].Source != domain.AgentInboxSourceProfileChange || drained[0].Mode != domain.AgentInboxModeSteer {
		t.Fatalf("name change inbox metadata = %#v", drained[0])
	}
	if !strings.Contains(drained[0].Content, "你的姓名已经更改为“新名字”") {
		t.Fatalf("name change inbox content = %q", drained[0].Content)
	}
}

func TestUpdateEmployeePersonalityPersistsInEmployeeRecord(t *testing.T) {
	server := newTestServer()
	now := time.Now().UTC()
	if err := server.store.CreateEmployee(context.Background(), domain.Employee{
		ID:        "emp-personality",
		AgentType: "001",
		Name:      "测试员工",
		Title:     "工程师",
		Role:      domain.EmployeeRoleEmployee,
		Status:    domain.EmployeeStatusActive,
		CreatedAt: now,
		UpdatedAt: now,
	}); err != nil {
		t.Fatalf("create employee: %v", err)
	}

	response := performJSON(t, server.Routes(), http.MethodPatch, "/api/employees/emp-personality", map[string]any{
		"personality": "  温和耐心，解释问题时先确认对方是否理解。  ",
	})
	if response.Code != http.StatusOK {
		t.Fatalf("patch personality status = %d body=%s", response.Code, response.Body.String())
	}
	reloaded, err := server.store.GetEmployee(context.Background(), "emp-personality")
	if err != nil {
		t.Fatalf("reload employee: %v", err)
	}
	if reloaded.Personality != "温和耐心，解释问题时先确认对方是否理解。" {
		t.Fatalf("employee personality = %q", reloaded.Personality)
	}
	if !strings.Contains(response.Body.String(), `"personality":"温和耐心，解释问题时先确认对方是否理解。"`) {
		t.Fatalf("response should include personality: %s", response.Body.String())
	}

	tooLong := performJSON(t, server.Routes(), http.MethodPatch, "/api/employees/emp-personality", map[string]any{
		"personality": strings.Repeat("性", maxEmployeePersonalityLength+1),
	})
	if tooLong.Code != http.StatusBadRequest || !strings.Contains(tooLong.Body.String(), "性格描述不能超过 500 个字") {
		t.Fatalf("too long personality status = %d body=%s", tooLong.Code, tooLong.Body.String())
	}
}

func TestListModelsIncludesReasoningEffortCapability(t *testing.T) {
	server := newTestServer()
	ctx := context.Background()
	settings, err := server.store.GetSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.Model.ProviderName = "openai"
	settings.Model.DefaultModel = "openai/gpt-5.2"
	settings.Model.Providers = []domain.ProviderSettings{{Name: "openai", Models: []string{"gpt-5.2", "gpt-4o"}, Enabled: true}}
	if err := server.store.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	server.Routes().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/settings/models", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	var payload struct {
		Models []struct {
			ID                      string `json:"id"`
			SupportsReasoningEffort bool   `json:"supportsReasoningEffort"`
		} `json:"models"`
	}
	decodeBody(t, response, &payload)
	capabilities := map[string]bool{}
	for _, model := range payload.Models {
		capabilities[model.ID] = model.SupportsReasoningEffort
	}
	if !capabilities["openai/gpt-5.2"] || capabilities["openai/gpt-4o"] {
		t.Fatalf("model capabilities = %#v", capabilities)
	}
}

func TestUpdateEmployeeReasoningEffortValidatesModelCapability(t *testing.T) {
	server := newTestServer()
	ctx := context.Background()
	settings, err := server.store.GetSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.Model.ProviderName = "openai"
	settings.Model.DefaultModel = "openai/gpt-5.2"
	settings.Model.Providers = []domain.ProviderSettings{{Name: "openai", Models: []string{"gpt-5.2", "gpt-4o"}, Enabled: true}}
	if err := server.store.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := server.store.CreateEmployee(ctx, domain.Employee{
		ID: "emp-reasoning", AgentType: "001", Name: "推理员工", Title: "工程师",
		Role: domain.EmployeeRoleEmployee, Status: domain.EmployeeStatusActive,
		RuntimeConfig: &domain.EmployeeRuntimeConfig{ModelName: "openai/gpt-5.2"},
		CreatedAt:     now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	response := performJSON(t, server.Routes(), http.MethodPatch, "/api/employees/emp-reasoning", map[string]any{
		"model_name": "openai/gpt-5.2", "reasoning_effort": "high",
	})
	if response.Code != http.StatusOK {
		t.Fatalf("patch reasoning status = %d body=%s", response.Code, response.Body.String())
	}
	reloaded, err := server.store.GetEmployee(ctx, "emp-reasoning")
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.RuntimeConfig == nil || reloaded.RuntimeConfig.ReasoningEffort != "high" {
		t.Fatalf("runtime config = %#v", reloaded.RuntimeConfig)
	}
	if !strings.Contains(response.Body.String(), `"reasoningEffort":"high"`) {
		t.Fatalf("response should include reasoning effort: %s", response.Body.String())
	}

	invalid := performJSON(t, server.Routes(), http.MethodPatch, "/api/employees/emp-reasoning", map[string]any{
		"reasoning_effort": "ultra",
	})
	if invalid.Code != http.StatusBadRequest || !strings.Contains(invalid.Body.String(), "思考强度仅支持") {
		t.Fatalf("invalid effort status = %d body=%s", invalid.Code, invalid.Body.String())
	}

	unsupported := performJSON(t, server.Routes(), http.MethodPatch, "/api/employees/emp-reasoning", map[string]any{
		"model_name": "openai/gpt-4o", "reasoning_effort": "medium",
	})
	if unsupported.Code != http.StatusBadRequest || !strings.Contains(unsupported.Body.String(), "当前模型不支持配置思考强度") {
		t.Fatalf("unsupported status = %d body=%s", unsupported.Code, unsupported.Body.String())
	}

	reloaded, err = server.store.GetEmployee(ctx, "emp-reasoning")
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.RuntimeConfig == nil || reloaded.RuntimeConfig.ModelName != "openai/gpt-5.2" || reloaded.RuntimeConfig.ReasoningEffort != "high" {
		t.Fatalf("rejected update must not mutate employee: %#v", reloaded.RuntimeConfig)
	}

	clearOnSwitch := performJSON(t, server.Routes(), http.MethodPatch, "/api/employees/emp-reasoning", map[string]any{
		"model_name": "openai/gpt-4o",
	})
	if clearOnSwitch.Code != http.StatusOK {
		t.Fatalf("switch model status = %d body=%s", clearOnSwitch.Code, clearOnSwitch.Body.String())
	}
	reloaded, err = server.store.GetEmployee(ctx, "emp-reasoning")
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.RuntimeConfig == nil || reloaded.RuntimeConfig.ModelName != "openai/gpt-4o" || reloaded.RuntimeConfig.ReasoningEffort != "" {
		t.Fatalf("runtime config after unsupported switch = %#v", reloaded.RuntimeConfig)
	}
}

func TestUpdateEmployeeAppearanceRejectsDifferentGenderAppearance(t *testing.T) {
	server := newTestServer()
	now := time.Now().UTC()
	if err := server.store.CreateEmployee(context.Background(), domain.Employee{
		ID:         "emp-gender-appearance",
		AgentType:  "001",
		Name:       "测试员工",
		Title:      "工程师",
		Role:       domain.EmployeeRoleEmployee,
		Status:     domain.EmployeeStatusActive,
		Gender:     domain.EmployeeGenderFemale,
		Appearance: "style-02",
		CreatedAt:  now,
		UpdatedAt:  now,
	}); err != nil {
		t.Fatalf("create employee: %v", err)
	}

	response := performJSON(t, server.Routes(), http.MethodPatch, "/api/employees/emp-gender-appearance", map[string]any{
		"appearance": "style-01",
	})
	if response.Code != http.StatusBadRequest {
		t.Fatalf("patch employee status = %d body=%s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "请选择同性别的员工形象") {
		t.Fatalf("response body = %s", response.Body.String())
	}
}

func TestUpdateEmployeeToolboxOverride(t *testing.T) {
	server := newTestServer()
	_, err := server.store.UpdateSettings(context.Background(), func(settings domain.Settings) (domain.Settings, error) {
		settings.Plugins.Installations = []domain.PluginInstallation{{
			ID: "company-plugin", Enabled: true,
			MCPToolNames: []string{"company_plugin_tool"},
			Skills:       []string{"company-plugin-skill"},
			MCPServers:   []string{"company-plugin-mcp"},
		}}
		return settings, nil
	})
	if err != nil {
		t.Fatalf("配置公司插件: %v", err)
	}
	now := time.Now().UTC()
	employee := domain.Employee{
		ID:            "emp-toolbox",
		AgentType:     "001",
		RuntimeConfig: testEmployeeRuntimeConfig(t, server.store, "001"),
		Name:          "测试员工",
		Title:         "工程师",
		Role:          domain.EmployeeRoleEmployee,
		Status:        domain.EmployeeStatusActive,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := server.store.CreateEmployee(context.Background(), employee); err != nil {
		t.Fatalf("create employee: %v", err)
	}

	response := performJSON(t, server.Routes(), http.MethodPatch, "/api/employees/emp-toolbox", map[string]any{
		"toolbox_override": map[string]any{
			"toolGroups":         []string{"local_perception", "workspace_read", "local_perception"},
			"tools":              []string{"read", "send_message", "team_task_accept", "company_team_task_create", "read"},
			"disabledTools":      []string{"write", "send_message", ""},
			"skills":             []string{"find-skills", ""},
			"disabledMcpServers": []string{"github", "gmail"},
		},
	})
	if response.Code != http.StatusOK {
		t.Fatalf("patch employee status = %d body=%s", response.Code, response.Body.String())
	}

	reloaded, err := server.store.GetEmployee(context.Background(), "emp-toolbox")
	if err != nil {
		t.Fatalf("reload employee: %v", err)
	}
	if reloaded.RuntimeConfig == nil {
		t.Fatalf("runtime config should be saved")
	}
	if got := strings.Join(reloaded.RuntimeConfig.Toolbox.ToolGroups, ","); got != "" {
		t.Fatalf("tool groups = %q", got)
	}
	if got := strings.Join(reloaded.RuntimeConfig.Toolbox.Tools, ","); got != "read,glob,grep,capture_screen,capture_camera" {
		t.Fatalf("tools = %q", got)
	}
	if got := strings.Join(reloaded.RuntimeConfig.Toolbox.DisabledTools, ","); got != "" {
		t.Fatalf("disabled tools = %q", got)
	}
	var updated struct {
		Employee struct {
			EffectiveToolbox domain.AgentToolboxConfig `json:"effectiveToolbox"`
			LockedToolNames  []string                  `json:"lockedToolNames"`
		} `json:"employee"`
	}
	decodeBody(t, response, &updated)
	if !sliceHas(updated.Employee.EffectiveToolbox.Tools, "send_message") || !sliceHas(updated.Employee.EffectiveToolbox.Tools, "team_task_claim") || !sliceHas(updated.Employee.EffectiveToolbox.Tools, "register_reminder") || !sliceHas(updated.Employee.EffectiveToolbox.Tools, "archive_reminder") {
		t.Fatalf("effective toolbox should restore employee tools: %#v", updated.Employee.EffectiveToolbox)
	}
	if !sliceHas(updated.Employee.EffectiveToolbox.Tools, "company_plugin_tool") || !sliceHas(updated.Employee.EffectiveToolbox.Skills, "company-plugin-skill") {
		t.Fatalf("effective toolbox should include company plugin capabilities: %#v", updated.Employee.EffectiveToolbox)
	}
	if sliceHas(updated.Employee.EffectiveToolbox.Tools, "team_task_accept") || sliceHas(updated.Employee.EffectiveToolbox.Tools, "company_team_task_create") {
		t.Fatalf("effective toolbox should reject elevated tools: %#v", updated.Employee.EffectiveToolbox)
	}
	if !sliceHas(updated.Employee.LockedToolNames, "send_message") || !sliceHas(updated.Employee.LockedToolNames, "team_task_claim") || !sliceHas(updated.Employee.LockedToolNames, "register_reminder") || !sliceHas(updated.Employee.LockedToolNames, "archive_reminder") {
		t.Fatalf("locked tools = %#v", updated.Employee.LockedToolNames)
	}
	if got := strings.Join(reloaded.RuntimeConfig.Toolbox.Skills, ","); got != "find-skills" {
		t.Fatalf("skills = %q", got)
	}
	if got := strings.Join(reloaded.RuntimeConfig.Toolbox.DisabledMCPServers, ","); got != "github,gmail" {
		t.Fatalf("disabled mcp servers = %q", got)
	}

	response = performJSON(t, server.Routes(), http.MethodPatch, "/api/employees/emp-toolbox", map[string]any{
		"use_default_toolbox": true,
	})
	if response.Code != http.StatusBadRequest {
		t.Fatalf("reset employee status = %d body=%s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "员工入职后使用独立能力配置") {
		t.Fatalf("reset employee body = %s", response.Body.String())
	}
}

func TestMobileCompanyMemberPayloadIncludesLockedReminderTools(t *testing.T) {
	employee := domain.Employee{
		ID: "employee-mobile", Role: domain.EmployeeRoleEmployee, Status: domain.EmployeeStatusActive,
		RuntimeConfig: &domain.EmployeeRuntimeConfig{Toolbox: domain.AgentToolboxConfig{DisabledTools: []string{"register_reminder", "archive_reminder"}}},
	}
	payload := mobileCompanyMemberPayload(employee, domain.PluginSettings{})
	for _, name := range []string{"register_reminder", "list_reminders", "cancel_reminder", "pause_reminder", "resume_reminder", "archive_reminder"} {
		if !sliceHas(payload.EffectiveToolbox.Tools, name) || !sliceHas(payload.LockedToolNames, name) {
			t.Fatalf("mobile payload missing locked reminder tool %s: %#v", name, payload)
		}
	}
}

func sliceHas(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func TestSkillPurchaseTargetUsesNocodeSkillDirs(t *testing.T) {
	workspace := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)

	projectWorkdir, projectPath, err := skillPurchaseTarget("project", workspace, "frontend")
	if err != nil {
		t.Fatal(err)
	}
	if projectWorkdir != filepath.Join(workspace, ".nocode") {
		t.Fatalf("project workdir = %q", projectWorkdir)
	}
	if projectPath != filepath.Join(workspace, ".nocode", "skills", "frontend") {
		t.Fatalf("project path = %q", projectPath)
	}

	companyWorkdir, companyPath, err := skillPurchaseTarget("company", "", "frontend")
	if err != nil {
		t.Fatal(err)
	}
	if companyWorkdir != filepath.Join(home, ".nocode") {
		t.Fatalf("company workdir = %q", companyWorkdir)
	}
	if companyPath != filepath.Join(home, ".nocode", "skills", "frontend") {
		t.Fatalf("company path = %q", companyPath)
	}
}

func TestDeleteSkillRemovesCompanyAndProjectSkillDirs(t *testing.T) {
	workspace := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)

	companySkillPath := filepath.Join(home, ".nocode", "skills", "company-skill", "SKILL.md")
	projectSkillPath := filepath.Join(workspace, ".nocode", "skills", "project-skill", "SKILL.md")
	writeTestFile(t, companySkillPath, `---
name: company-skill
description: 公司技能
---
# Company
`)
	writeTestFile(t, projectSkillPath, `---
name: project-skill
description: 项目技能
---
# Project
`)

	server := newTestServer()
	handler := server.Routes()

	companyDeleted := performJSON(t, handler, http.MethodDelete, "/api/skills", map[string]any{
		"name":   "company-skill",
		"source": "user",
	})
	if companyDeleted.Code != http.StatusOK {
		t.Fatalf("delete company skill status = %d body=%s", companyDeleted.Code, companyDeleted.Body.String())
	}
	if _, err := os.Stat(filepath.Dir(companySkillPath)); !os.IsNotExist(err) {
		t.Fatalf("company skill dir still exists or stat error = %v", err)
	}

	projectDeleted := performJSON(t, handler, http.MethodDelete, "/api/skills", map[string]any{
		"name":           "project-skill",
		"source":         "project",
		"workspace_path": workspace,
	})
	if projectDeleted.Code != http.StatusOK {
		t.Fatalf("delete project skill status = %d body=%s", projectDeleted.Code, projectDeleted.Body.String())
	}
	if _, err := os.Stat(filepath.Dir(projectSkillPath)); !os.IsNotExist(err) {
		t.Fatalf("project skill dir still exists or stat error = %v", err)
	}
}

func TestFetchClawhubSkillsUsesHTTPAPI(t *testing.T) {
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/skills" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if r.URL.Query().Get("sort") != "trending" || r.URL.Query().Get("limit") != "24" {
			t.Fatalf("query = %s", r.URL.RawQuery)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"items": []map[string]any{
				{
					"slug":        "github",
					"displayName": "Github",
					"summary":     "Interact with GitHub using the gh CLI.",
					"tags":        map[string]any{"latest": "1.0.0"},
					"stats":       map[string]any{"downloads": 184990, "installsAllTime": 4366, "installsCurrent": 4234, "stars": 618},
				},
			},
		})
	}))
	defer apiServer.Close()
	withTestClawhubAPI(t, apiServer)

	items, err := fetchClawhubSkills(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Slug != "github" || items[0].Version != "1.0.0" || items[0].Installs != 4234 {
		t.Fatalf("items = %#v", items)
	}
}

func TestSearchClawhubSkillsUsesHTTPAPI(t *testing.T) {
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/search" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if r.URL.Query().Get("q") != "browser" || r.URL.Query().Get("nonSuspiciousOnly") != "true" {
			t.Fatalf("query = %s", r.URL.RawQuery)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"results": []map[string]any{
				{
					"score":       3.03,
					"slug":        "agent-browser-cli",
					"displayName": "Agent Browser CLI",
					"summary":     "浏览器自动化",
					"ownerHandle": "josh",
				},
			},
		})
	}))
	defer apiServer.Close()
	withTestClawhubAPI(t, apiServer)

	items, err := fetchClawhubSkills(context.Background(), "browser")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Slug != "agent-browser-cli" || items[0].Owner != "josh" || items[0].Score != 3.03 {
		t.Fatalf("items = %#v", items)
	}
}

func TestPurchaseSkillInstallsDownloadedZipWithoutNpx(t *testing.T) {
	workspace := t.TempDir()
	t.Setenv("PATH", t.TempDir())
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/download" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if r.URL.Query().Get("slug") != "demo-skill" || r.URL.Query().Get("tag") != "latest" {
			t.Fatalf("query = %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write(testZipBytes(t, map[string]string{
			"SKILL.md":         "---\nname: demo-skill\ndescription: 示例技能\n---\n# Demo\n",
			"scripts/run.sh":   "#!/bin/sh\nexit 0\n",
			"skill-card.md":    "# Demo Card\n",
			"_meta.json":       `{"version":"1.0.0"}`,
			"nested/README.md": "说明\n",
		}))
	}))
	defer apiServer.Close()
	withTestClawhubAPI(t, apiServer)

	server := newTestServer()
	response := performJSON(t, server.Routes(), http.MethodPost, "/api/skill-market/purchase", map[string]any{
		"slug":           "demo-skill",
		"scope":          "project",
		"workspace_path": workspace,
	})
	if response.Code != http.StatusOK {
		t.Fatalf("purchase status = %d body=%s", response.Code, response.Body.String())
	}
	content, err := os.ReadFile(filepath.Join(workspace, ".nocode", "skills", "demo-skill", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "示例技能") {
		t.Fatalf("SKILL.md = %q", content)
	}
}

func TestPurchaseSkillUsesConfiguredProxy(t *testing.T) {
	workspace := t.TempDir()
	proxyHit := false
	proxyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHit = true
		if r.URL.Path != "/api/v1/download" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write(testZipBytes(t, map[string]string{
			"SKILL.md": "---\nname: proxy-skill\ndescription: 代理技能\n---\n# Proxy\n",
		}))
	}))
	defer proxyServer.Close()
	withTestClawhubBaseURL(t, "http://clawhub.test")

	server := newTestServer()
	handler := server.Routes()
	proxyResponse := performJSON(t, handler, http.MethodPut, "/api/settings/proxy", map[string]any{
		"http":     proxyServer.URL,
		"https":    proxyServer.URL,
		"no_proxy": []string{},
	})
	if proxyResponse.Code != http.StatusOK {
		t.Fatalf("save proxy status = %d body=%s", proxyResponse.Code, proxyResponse.Body.String())
	}

	response := performJSON(t, handler, http.MethodPost, "/api/skill-market/purchase", map[string]any{
		"slug":           "proxy-skill",
		"scope":          "project",
		"workspace_path": workspace,
	})
	if response.Code != http.StatusOK {
		t.Fatalf("purchase status = %d body=%s", response.Code, response.Body.String())
	}
	if !proxyHit {
		t.Fatal("expected configured proxy to receive ClawHub download request")
	}
}

func TestImportSkillZipInstallsCompanySkill(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	server := newTestServer()

	response := performMultipartSkillImport(t, server.Routes(), map[string]string{
		"scope": "company",
	}, "company-skill.zip", testZipBytes(t, map[string]string{
		"SKILL.md":       "---\nname: company-import\ndescription: 公司导入技能\n---\n# Company Import\n",
		"scripts/run.sh": "#!/bin/sh\nexit 0\n",
	}))
	if response.Code != http.StatusOK {
		t.Fatalf("import status = %d body=%s", response.Code, response.Body.String())
	}
	content, err := os.ReadFile(filepath.Join(home, ".nocode", "skills", "company-import", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "公司导入技能") {
		t.Fatalf("SKILL.md = %q", content)
	}
	if !strings.Contains(response.Body.String(), `"name":"company-import"`) {
		t.Fatalf("response body=%s", response.Body.String())
	}
}

func TestImportSkillZipInstallsProjectSkill(t *testing.T) {
	workspace := t.TempDir()
	server := newTestServer()

	response := performMultipartSkillImport(t, server.Routes(), map[string]string{
		"scope":          "project",
		"workspace_path": workspace,
	}, "project-skill.zip", testZipBytes(t, map[string]string{
		"SKILL.md": "---\nname: project-import\ndescription: 项目导入技能\n---\n# Project Import\n",
	}))
	if response.Code != http.StatusOK {
		t.Fatalf("import status = %d body=%s", response.Code, response.Body.String())
	}
	if _, err := os.Stat(filepath.Join(workspace, ".nocode", "skills", "project-import", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
}

func TestImportSkillZipRejectsExistingSkill(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeTestFile(t, filepath.Join(home, ".nocode", "skills", "existing-skill", "SKILL.md"), "---\nname: existing-skill\n---\n# Existing\n")
	server := newTestServer()

	response := performMultipartSkillImport(t, server.Routes(), map[string]string{
		"scope": "company",
	}, "existing.zip", testZipBytes(t, map[string]string{
		"SKILL.md": "---\nname: existing-skill\ndescription: 新内容\n---\n# New\n",
	}))
	if response.Code != http.StatusConflict {
		t.Fatalf("import status = %d body=%s", response.Code, response.Body.String())
	}
	content, err := os.ReadFile(filepath.Join(home, ".nocode", "skills", "existing-skill", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(content), "新内容") {
		t.Fatalf("existing skill was overwritten: %q", content)
	}
}

func TestImportSkillZipRejectsInvalidSkillName(t *testing.T) {
	server := newTestServer()
	response := performMultipartSkillImport(t, server.Routes(), map[string]string{
		"scope": "company",
	}, "bad.zip", testZipBytes(t, map[string]string{
		"SKILL.md": "---\nname: ../bad\ndescription: 错误技能\n---\n# Bad\n",
	}))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("import status = %d body=%s", response.Code, response.Body.String())
	}
}

func TestInstallClawhubSkillRejectsUnsafeZipPath(t *testing.T) {
	target := filepath.Join(t.TempDir(), "skills", "unsafe")
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write(testZipBytes(t, map[string]string{
			"SKILL.md": "../evil should not matter",
			"..\\evil": "owned",
		}))
	}))
	defer apiServer.Close()
	withTestClawhubAPI(t, apiServer)

	err := installClawhubSkill(context.Background(), "unsafe", target)
	if err == nil {
		t.Fatal("expected unsafe zip path error")
	}
	if _, statErr := os.Stat(filepath.Join(filepath.Dir(filepath.Dir(target)), "evil")); !os.IsNotExist(statErr) {
		t.Fatalf("unsafe file exists or stat error = %v", statErr)
	}
}

func withTestClawhubBaseURL(t *testing.T, baseURL string) {
	t.Helper()
	oldBaseURL := clawhubAPIBaseURL
	clawhubAPIBaseURL = baseURL
	t.Cleanup(func() {
		clawhubAPIBaseURL = oldBaseURL
	})
}

func withTestClawhubAPI(t *testing.T, server *httptest.Server) {
	t.Helper()
	oldBaseURL := clawhubAPIBaseURL
	oldClient := clawhubHTTPClient
	clawhubAPIBaseURL = server.URL
	clawhubHTTPClient = server.Client()
	t.Cleanup(func() {
		clawhubAPIBaseURL = oldBaseURL
		clawhubHTTPClient = oldClient
	})
}

func testZipBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for name, content := range files {
		writer, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(writer, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestCompatWeixinChannelState(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()

	listResponse := httptest.NewRecorder()
	listRequest := httptest.NewRequest(http.MethodGet, "/api/channels", nil)
	handler.ServeHTTP(listResponse, listRequest)
	if listResponse.Code != http.StatusOK || !strings.Contains(listResponse.Body.String(), `"id":"weixin"`) {
		t.Fatalf("list channels failed status=%d body=%s", listResponse.Code, listResponse.Body.String())
	}

	connectResponse := performJSON(t, handler, http.MethodPost, "/api/channels/weixin/connect", map[string]any{
		"bot_token": "token",
	})
	if connectResponse.Code != http.StatusOK {
		t.Fatalf("connect weixin status = %d body=%s", connectResponse.Code, connectResponse.Body.String())
	}
	if !strings.Contains(connectResponse.Body.String(), `"status":"connected"`) {
		t.Fatalf("connect response body=%s", connectResponse.Body.String())
	}
	if strings.Contains(connectResponse.Body.String(), "token") || strings.Contains(connectResponse.Body.String(), "session") {
		t.Fatalf("connect response leaked session secret: %s", connectResponse.Body.String())
	}

	disconnectResponse := performJSON(t, handler, http.MethodPost, "/api/channels/weixin/disconnect", map[string]any{})
	if disconnectResponse.Code != http.StatusOK {
		t.Fatalf("disconnect weixin status = %d body=%s", disconnectResponse.Code, disconnectResponse.Body.String())
	}
	if !strings.Contains(disconnectResponse.Body.String(), `"status":"disconnected"`) {
		t.Fatalf("disconnect response body=%s", disconnectResponse.Body.String())
	}
}

func TestCompatRuntimeEventsUsePayloadField(t *testing.T) {
	event := agentEventPayload(domain.Event{
		Type:  domain.EventRuntimeAutoCompactDone,
		RunID: "run-1",
		Payload: map[string]any{
			"strategy":    "heuristic_summary",
			"pre_tokens":  100,
			"post_tokens": 20,
		},
	})
	payload, ok := event["payload"].(map[string]any)
	if !ok {
		t.Fatalf("payload missing: %#v", event)
	}
	if payload["strategy"] != "heuristic_summary" {
		t.Fatalf("payload = %#v", payload)
	}
	if _, ok := event["strategy"]; ok {
		t.Fatalf("runtime payload was flattened: %#v", event)
	}
}

func TestCompatTokenUsagePayloadIsNotDoubleWrapped(t *testing.T) {
	event := agentEventPayload(domain.Event{
		Type:  domain.EventRuntimeTokenUsage,
		RunID: "run-1",
		Payload: map[string]any{
			"input_tokens":  100,
			"output_tokens": 20,
			"tokens_left":   880,
		},
	})
	payload, ok := event["payload"].(map[string]any)
	if !ok {
		t.Fatalf("payload missing: %#v", event)
	}
	if payload["input_tokens"] != 100 || payload["output_tokens"] != 20 || payload["tokens_left"] != 880 {
		t.Fatalf("payload = %#v", payload)
	}
	if _, ok := payload["payload"]; ok {
		t.Fatalf("token usage was double wrapped: %#v", payload)
	}
}

func TestCompatWeixinQRCodeLogin(t *testing.T) {
	var sawFetch bool
	var sawPoll bool
	ilink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ilink/bot/get_bot_qrcode":
			sawFetch = true
			if r.URL.Query().Get("bot_type") != "3" {
				t.Fatalf("bot_type = %q", r.URL.Query().Get("bot_type"))
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"errcode":            0,
				"qrcode_img_content": "https://example.test/login",
				"qrcode":             "qr-payload",
			})
		case "/ilink/bot/get_qrcode_status":
			sawPoll = true
			if r.URL.Query().Get("qrcode") != "qr-payload" {
				t.Fatalf("qrcode = %q", r.URL.Query().Get("qrcode"))
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"errcode":   0,
				"status":    2,
				"bot_token": "confirmed-token",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer ilink.Close()
	t.Setenv("ILINK_BASE_URL", ilink.URL)

	server := newTestServer()
	handler := server.Routes()
	connectResponse := performJSON(t, handler, http.MethodPost, "/api/channels/weixin/connect", map[string]any{})
	if connectResponse.Code != http.StatusOK {
		t.Fatalf("connect weixin status = %d body=%s", connectResponse.Code, connectResponse.Body.String())
	}
	body := connectResponse.Body.String()
	if !sawFetch || !strings.Contains(body, `"status":"pending"`) || !strings.Contains(body, `"qrPayload":"qr-payload"`) {
		t.Fatalf("connect response body=%s sawFetch=%v", body, sawFetch)
	}
	if strings.Contains(body, "session") {
		t.Fatalf("connect response leaked session: %s", body)
	}

	pollResponse := performJSON(t, handler, http.MethodPost, "/api/channels/weixin/poll-login", map[string]any{})
	if pollResponse.Code != http.StatusOK {
		t.Fatalf("poll weixin status = %d body=%s", pollResponse.Code, pollResponse.Body.String())
	}
	body = pollResponse.Body.String()
	if !sawPoll || !strings.Contains(body, `"status":"confirmed"`) || !strings.Contains(body, `"status":"connected"`) {
		t.Fatalf("poll response body=%s sawPoll=%v", body, sawPoll)
	}
	if strings.Contains(body, "confirmed-token") || strings.Contains(body, "session") {
		t.Fatalf("poll response leaked session secret: %s", body)
	}
}

func TestRestoreWeixinConnectionCompletesPendingQRCodeLogin(t *testing.T) {
	var sawPoll bool
	ilink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ilink/bot/get_qrcode_status":
			sawPoll = true
			if r.URL.Query().Get("qrcode") != "qr-payload" {
				t.Fatalf("qrcode = %q", r.URL.Query().Get("qrcode"))
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"errcode":   0,
				"status":    2,
				"bot_token": "restored-token",
			})
		case "/ilink/bot/getupdates":
			writeJSON(w, http.StatusOK, map[string]any{"errcode": 0, "get_updates_buf": ""})
		default:
			t.Fatalf("path = %s", r.URL.Path)
		}
	}))
	defer ilink.Close()
	t.Setenv("ILINK_BASE_URL", ilink.URL)

	server := newTestServer()
	settings, err := server.store.GetSettings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	settings.Channels.Connections = []domain.ChannelConnection{{
		ID:      "weixin",
		Label:   "微信机器人",
		Status:  "pending",
		Detail:  "请使用微信扫码确认登录。",
		Session: map[string]any{"qr_payload": "qr-payload"},
	}}
	if err := server.store.SaveSettings(t.Context(), settings); err != nil {
		t.Fatal(err)
	}
	poller := channels.NewWeixinPoller(server.store, channels.NewRouter(server.store, server.gateway), channels.WeixinClient{
		BaseURL:    ilink.URL,
		HTTPClient: http.DefaultClient,
	})
	server.SetWeixinPoller(poller)

	if !server.RestoreWeixinConnection(t.Context()) {
		t.Fatal("restore did not connect pending weixin login")
	}
	if !sawPoll {
		t.Fatal("restore did not poll existing qrcode")
	}
	settings, err = server.store.GetSettings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	connection := channels.PublicConnections(settings.Channels)[0]
	if connection.Status != "connected" {
		t.Fatalf("connection = %#v", connection)
	}
	if token := channels.WeixinBotToken(settings.Channels); token != "restored-token" {
		t.Fatalf("token = %q", token)
	}
	if !poller.Running() {
		t.Fatal("poller should start after restoring token")
	}
	poller.Stop()
}

func TestHandleUpdateConversationSidebarOrder(t *testing.T) {
	server := newTestServer()
	now := time.Now().UTC().Truncate(time.Second)
	for _, conversation := range []domain.Conversation{
		{ID: "sidebar-company", Kind: domain.ConversationKindCompany, Title: "董事长办公室", ThreadID: "thread-company", WorkspacePath: "/workspace/company", CreatedAt: now, UpdatedAt: now},
		{ID: "sidebar-team-a", Kind: domain.ConversationKindTeam, Title: "团队甲", ThreadID: "thread-a", WorkspacePath: "/workspace/a", CreatedAt: now, UpdatedAt: now.Add(-time.Hour)},
		{ID: "sidebar-team-b", Kind: domain.ConversationKindTeam, Title: "团队乙", ThreadID: "thread-b", WorkspacePath: "/workspace/b", CreatedAt: now, UpdatedAt: now.Add(-2 * time.Hour)},
	} {
		if err := server.store.CreateConversation(t.Context(), conversation); err != nil {
			t.Fatal(err)
		}
	}

	response := performJSON(t, server.Routes(), http.MethodPut, "/api/conversations/sidebar-order", map[string]any{
		"conversationIds": []string{"sidebar-team-b", "sidebar-company", "sidebar-team-a"},
	})
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}
	var payload struct {
		Conversations []domain.Conversation `json:"conversations"`
	}
	decodeBody(t, response, &payload)
	if len(payload.Conversations) != 3 ||
		payload.Conversations[0].SidebarOrder == nil || *payload.Conversations[0].SidebarOrder != 0 ||
		payload.Conversations[2].SidebarOrder == nil || *payload.Conversations[2].SidebarOrder != 2 {
		t.Fatalf("conversations = %#v", payload.Conversations)
	}
	reloaded, err := server.store.GetConversation(t.Context(), "sidebar-team-b")
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.SidebarOrder == nil || *reloaded.SidebarOrder != 0 || !reloaded.UpdatedAt.Equal(now.Add(-2*time.Hour)) {
		t.Fatalf("reloaded = %#v", reloaded)
	}

	duplicate := performJSON(t, server.Routes(), http.MethodPut, "/api/conversations/sidebar-order", map[string]any{
		"conversationIds": []string{"sidebar-team-a", "sidebar-team-a"},
	})
	if duplicate.Code != http.StatusBadRequest || !strings.Contains(duplicate.Body.String(), "重复团队") {
		t.Fatalf("duplicate status = %d body = %s", duplicate.Code, duplicate.Body.String())
	}
	missing := performJSON(t, server.Routes(), http.MethodPut, "/api/conversations/sidebar-order", map[string]any{
		"conversationIds": []string{"missing-team"},
	})
	if missing.Code != http.StatusBadRequest || !strings.Contains(missing.Body.String(), "已不存在") {
		t.Fatalf("missing status = %d body = %s", missing.Code, missing.Body.String())
	}
}

func TestHandleUpdateConversationTeam_Success(t *testing.T) {
	server := newTestServer()
	ctx := context.Background()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:       "conv-team-update",
		Title:    "团队岗位更新",
		ThreadID: "thread-team-update",
		Team: domain.ConversationTeam{
			TemplateID: "team",
			Name:       "测试团队",
			AgentTypes: []domain.TeamAgentConfig{{Type: "001", MaxCount: 2, AutoJoin: true}},
		},
		Participants: []domain.ConversationAgent{
			{ID: "agent-001-a", Type: "001", Name: "甲", JoinedAt: now},
			{ID: "agent-001-b", Type: "001", Name: "乙", JoinedAt: now},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := server.store.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}

	body := map[string]any{
		"agentTypes": []map[string]any{
			{"type": "001", "maxCount": 3, "autoJoin": true},
			{"type": "005", "maxCount": 1, "autoJoin": false},
		},
	}
	response := performJSON(t, server.Routes(), http.MethodPatch, "/api/conversations/conv-team-update/team", body)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}

	var payload struct {
		Conversation map[string]any `json:"conversation"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("Unmarshal error = %v", err)
	}

	team, ok := payload.Conversation["team"].(map[string]any)
	if !ok {
		t.Fatalf("conversation.team is not a map, got %T", payload.Conversation["team"])
	}
	agentTypes, ok := team["agentTypes"].([]any)
	if !ok {
		t.Fatalf("team.agentTypes is not a slice, got %T", team["agentTypes"])
	}
	if len(agentTypes) != 2 {
		t.Fatalf("len(agentTypes) = %d, want 2", len(agentTypes))
	}
	first := agentTypes[0].(map[string]any)
	if first["type"] != "001" {
		t.Fatalf("agentTypes[0].type = %v, want 001", first["type"])
	}
	second := agentTypes[1].(map[string]any)
	if second["type"] != "005" {
		t.Fatalf("agentTypes[1].type = %v, want 005", second["type"])
	}
}

func TestHandleUpdateConversationTeam_MaxCountTooLow(t *testing.T) {
	server := newTestServer()
	ctx := context.Background()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:       "conv-team-maxcount",
		Title:    "上限校验",
		ThreadID: "thread-maxcount",
		Team: domain.ConversationTeam{
			TemplateID: "team",
			Name:       "测试团队",
			AgentTypes: []domain.TeamAgentConfig{{Type: "001", MaxCount: 5, AutoJoin: true}},
		},
		Participants: []domain.ConversationAgent{
			{ID: "agent-a", Type: "001", Name: "甲", JoinedAt: now},
			{ID: "agent-b", Type: "001", Name: "乙", JoinedAt: now},
			{ID: "agent-c", Type: "001", Name: "丙", JoinedAt: now},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := server.store.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}

	body := map[string]any{
		"agentTypes": []map[string]any{
			{"type": "001", "maxCount": 2, "autoJoin": true},
		},
	}
	response := performJSON(t, server.Routes(), http.MethodPatch, "/api/conversations/conv-team-maxcount/team", body)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusBadRequest, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "001") {
		t.Fatalf("响应应包含岗位类型 001，实际 = %s", response.Body.String())
	}
}

func TestHandleUpdateConversationTeam_EmptyAgentTypes(t *testing.T) {
	server := newTestServer()
	ctx := context.Background()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:       "conv-team-empty",
		Title:    "空岗位列表",
		ThreadID: "thread-empty",
		Team: domain.ConversationTeam{
			TemplateID: "team",
			Name:       "测试团队",
			AgentTypes: []domain.TeamAgentConfig{{Type: "001", MaxCount: 1, AutoJoin: true}},
		},
		Participants: []domain.ConversationAgent{
			{ID: "agent-a", Type: "001", Name: "甲", JoinedAt: now},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := server.store.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}

	body := map[string]any{
		"agentTypes": []map[string]any{},
	}
	response := performJSON(t, server.Routes(), http.MethodPatch, "/api/conversations/conv-team-empty/team", body)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusBadRequest, response.Body.String())
	}
}

func TestHandleUpdateConversationTeam_NotFound(t *testing.T) {
	server := newTestServer()

	body := map[string]any{
		"agentTypes": []map[string]any{
			{"type": "001", "maxCount": 1, "autoJoin": true},
		},
	}
	response := performJSON(t, server.Routes(), http.MethodPatch, "/api/conversations/conv-nonexistent/team", body)
	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusNotFound, response.Body.String())
	}
}

func newTestServer() *Server {
	memStore := store.NewMemoryStore()
	seedAPITestSettings(nil, memStore)
	bus := events.NewMemoryBus()
	rt := &runtime.Runtime{
		LLM: llm.FakeClient{Chunks: []llm.Chunk{
			{Type: llm.ChunkText, Text: "ok"},
			{Type: llm.ChunkDone},
		}},
		Store:    memStore,
		Events:   bus,
		EventLog: memStore,
		Limits:   runtime.Limits{MaxIterations: 2, MaxToolCalls: 2},
	}
	return NewServer(memStore, bus, rt, permissions.NewInteractiveService())
}

func seedAPITestSettings(t *testing.T, memStore *store.MemoryStore) {
	if t != nil {
		t.Helper()
	}
	settings, err := memStore.GetSettings(context.Background())
	if err != nil {
		if t != nil {
			t.Fatal(err)
		}
		panic(err)
	}
	hiddenAgent := false
	settings.Agents.Items = []domain.AgentConfig{
		{ID: "001", Name: "负责人", Enabled: true, SystemPrompt: "你是负责人。", Toolbox: domain.AgentToolboxConfig{Tools: []string{"*"}, Skills: []string{"*"}}},
		{ID: "005", Name: "董事长助理", Enabled: true, UserVisible: &hiddenAgent, SystemPrompt: "你是董事长助理。", Toolbox: domain.AgentToolboxConfig{Tools: []string{"*"}, Skills: []string{"*"}}},
	}
	hidden := false
	settings.Teams.DefaultTeamTemplateID = "team"
	settings.Teams.Items = []domain.TeamConfig{
		{
			ID:              "team",
			Name:            "测试团队",
			Enabled:         true,
			LeaderAgentType: "001",
			AgentTypes:      []domain.TeamAgentConfig{{Type: "001", AutoJoin: true}},
		},
		{
			ID:              "company_office",
			Name:            "董事长办公室",
			Enabled:         true,
			UserVisible:     &hidden,
			LeaderAgentType: "005",
			AgentTypes:      []domain.TeamAgentConfig{{Type: "005", MaxCount: 1, AutoJoin: true}},
		},
	}
	if err := memStore.SaveSettings(context.Background(), settings); err != nil {
		if t != nil {
			t.Fatal(err)
		}
		panic(err)
	}
}

func testEmployeeRuntimeConfig(t *testing.T, st store.Store, templateID string) *domain.EmployeeRuntimeConfig {
	t.Helper()
	settings, err := st.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, config := range settings.Agents.Items {
		if config.ID == templateID {
			runtimeConfig := domain.RuntimeConfigFromAgentConfig(config)
			return &runtimeConfig
		}
	}
	t.Fatalf("missing Agent template %s", templateID)
	return nil
}

func performJSON(t *testing.T, handler http.Handler, method string, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	response := httptest.NewRecorder()
	request := httptest.NewRequest(method, path, bytes.NewReader(data))
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(response, request)
	return response
}

func performMultipartSkillImport(t *testing.T, handler http.Handler, fields map[string]string, filename string, zipContent []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatalf("WriteField() error = %v", err)
		}
	}
	fileWriter, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("CreateFormFile() error = %v", err)
	}
	if _, err := fileWriter.Write(zipContent); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/skills/import", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	handler.ServeHTTP(response, request)
	return response
}

func decodeBody(t *testing.T, response *httptest.ResponseRecorder, out any) {
	t.Helper()
	if err := json.Unmarshal(response.Body.Bytes(), out); err != nil {
		t.Fatalf("Unmarshal() error = %v body=%s", err, response.Body.String())
	}
}

type conversationTurnTestPayload struct {
	ID               string `json:"id"`
	TriggerMessageID string `json:"triggerMessageId"`
	Runs             []struct {
		ID     string `json:"id"`
		TurnID string `json:"turnId"`
	} `json:"runs"`
	Items []struct {
		Kind    string         `json:"kind"`
		Message map[string]any `json:"message"`
	} `json:"items"`
}

func turnIDsFromPayload(turns []conversationTurnTestPayload) []string {
	ids := make([]string, 0, len(turns))
	for _, turn := range turns {
		ids = append(ids, turn.ID)
	}
	return ids
}

func assertPayloadRunsBelongToTurns(t *testing.T, turns []conversationTurnTestPayload) {
	t.Helper()
	for _, turn := range turns {
		foundTrigger := false
		for _, item := range turn.Items {
			if item.Kind == string(domain.ConversationItemMessage) && item.Message["id"] == turn.TriggerMessageID {
				foundTrigger = true
			}
		}
		if !foundTrigger {
			t.Fatalf("turn %s is missing trigger message %s", turn.ID, turn.TriggerMessageID)
		}
		for _, run := range turn.Runs {
			if run.TurnID != turn.ID {
				t.Fatalf("run %s references turn %s, nested under %s", run.ID, run.TurnID, turn.ID)
			}
		}
	}
}

func waitPermission(t *testing.T, service *permissions.InteractiveService, id domain.ID) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		for _, item := range service.List() {
			if item.Request.ID == id {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("permission %s was not created", id)
}

func waitPermissionForTool(t *testing.T, service *permissions.InteractiveService, toolCallID domain.ID) permissions.Pending {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		for _, item := range service.List() {
			if item.Request.ToolCall.ID == toolCallID {
				return item
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("permission for tool %s was not created", toolCallID)
	return permissions.Pending{}
}

func waitRun(t *testing.T, memStore *store.MemoryStore, runID domain.ID) domain.Run {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		run, err := memStore.GetRun(context.Background(), runID)
		if err == nil {
			return run
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("run %s was not created", runID)
	return domain.Run{}
}

func hasEvent(events []domain.Event, eventType domain.EventType) bool {
	for _, event := range events {
		if event.Type == eventType {
			return true
		}
	}
	return false
}

func waitToolCompletedWithoutPermission(t *testing.T, service *permissions.InteractiveService, bus *events.MemoryBus) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if pending := service.List(); len(pending) > 0 {
			t.Fatalf("desktop pet reply should skip tool permission, pending=%#v", pending)
		}
		if hasEvent(bus.Events(), domain.EventToolCompleted) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("tool did not complete without permission; pending=%#v events=%#v", service.List(), bus.Events())
}

type apiAskEchoTool struct{}

type apiNamedTool string

type apiMCPTool string

func (tool apiNamedTool) Spec() tools.Spec {
	return tools.Spec{
		Name:           string(tool),
		Description:    string(tool),
		PermissionMode: tools.PermissionReadonly,
		Parameters:     map[string]any{"type": "object", "properties": map[string]any{}},
	}
}

func (tool apiNamedTool) Execute(_ context.Context, exec tools.Execution) (domain.ToolResult, error) {
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: string(tool)}, nil
}

func (tool apiMCPTool) Spec() tools.Spec {
	spec := apiNamedTool(tool).Spec()
	spec.Source = tools.ToolSourceMCP
	spec.CompanyWide = true
	spec.CompanyScope = "cua-driver"
	return spec
}

func (tool apiMCPTool) Execute(ctx context.Context, exec tools.Execution) (domain.ToolResult, error) {
	return apiNamedTool(tool).Execute(ctx, exec)
}

func (apiAskEchoTool) Spec() tools.Spec {
	return tools.Spec{
		Name:           "ask_echo",
		Description:    "测试用需要授权的回声工具。",
		PermissionMode: tools.PermissionAsk,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"text": map[string]any{"type": "string"},
			},
			"required": []string{"text"},
		},
	}
}

func (apiAskEchoTool) Execute(ctx context.Context, exec tools.Execution) (domain.ToolResult, error) {
	text, _ := exec.Call.Arguments["text"].(string)
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: text}, nil
}

type apiScriptedClient struct {
	streams [][]llm.Chunk
	calls   int
}

func (c *apiScriptedClient) Stream(ctx context.Context, req llm.Request) (llm.Stream, error) {
	if c.calls >= len(c.streams) {
		return llm.FakeClient{Chunks: []llm.Chunk{{Type: llm.ChunkDone}}}.Stream(ctx, req)
	}
	chunks := c.streams[c.calls]
	c.calls++
	return llm.FakeClient{Chunks: chunks}.Stream(ctx, req)
}

type blockingClient struct{}

func (blockingClient) Stream(ctx context.Context, req llm.Request) (llm.Stream, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return blockingStream{ctx: ctx}, nil
}

type blockingStream struct {
	ctx context.Context
}

func (s blockingStream) Recv() (llm.Chunk, error) {
	<-s.ctx.Done()
	return llm.Chunk{}, s.ctx.Err()
}

func (s blockingStream) Close() error {
	return nil
}

func writeTestFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
}
