package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

func (s *Server) handleListReminders(w http.ResponseWriter, r *http.Request) {
	filter := domain.ReminderTaskFilter{
		Status:           domain.ReminderTaskStatus(strings.TrimSpace(r.URL.Query().Get("status"))),
		ConversationID:   domain.ID(strings.TrimSpace(r.URL.Query().Get("conversationId"))),
		TargetAgentID:    strings.TrimSpace(r.URL.Query().Get("targetAgentId")),
		TargetEmployeeID: domain.ID(strings.TrimSpace(r.URL.Query().Get("targetEmployeeId"))),
		IncludeArchived:  r.URL.Query().Get("includeArchived") == "true",
	}
	tasks, err := s.store.ListReminderTasks(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reminders": tasks})
}

func (s *Server) handleReminderAction(w http.ResponseWriter, r *http.Request) {
	id, action, ok := splitNestedPath(r.URL.Path, "/api/reminders/")
	if !ok {
		writeError(w, http.StatusBadRequest, errors.New("缺少提醒任务 ID 或操作"))
		return
	}
	switch action {
	case "pause":
		s.updateReminderStatus(w, r, domain.ID(id), domain.ReminderTaskStatusPaused)
	case "cancel":
		s.updateReminderStatus(w, r, domain.ID(id), domain.ReminderTaskStatusCancelled)
	case "resume":
		s.resumeReminder(w, r, domain.ID(id))
	case "archive":
		s.archiveReminder(w, r, domain.ID(id))
	default:
		writeError(w, http.StatusNotFound, errors.New("提醒任务操作不存在"))
	}
}

func (s *Server) updateReminderStatus(w http.ResponseWriter, r *http.Request, id domain.ID, status domain.ReminderTaskStatus) {
	task, err := s.store.GetReminderTask(r.Context(), id)
	if err != nil {
		writeReminderError(w, err)
		return
	}
	task.Status = status
	task.UpdatedAt = time.Now().UTC()
	if err := s.store.UpdateReminderTask(r.Context(), task); err != nil {
		writeReminderError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reminder": task})
}

func (s *Server) resumeReminder(w http.ResponseWriter, r *http.Request, id domain.ID) {
	task, err := s.store.GetReminderTask(r.Context(), id)
	if err != nil {
		writeReminderError(w, err)
		return
	}
	if task.Status != domain.ReminderTaskStatusPaused {
		writeError(w, http.StatusBadRequest, errors.New("只有已暂停的提醒任务可以恢复"))
		return
	}
	now := time.Now().UTC()
	task.Status = domain.ReminderTaskStatusActive
	if !task.NextRemindAt.After(now) {
		if task.ScheduleType == domain.ReminderScheduleInterval {
			task.NextRemindAt = nextReminderTaskIntervalTime(task.NextRemindAt, task.IntervalSeconds, now)
		} else {
			task.NextRemindAt = now
		}
	}
	task.UpdatedAt = now
	if err := s.store.UpdateReminderTask(r.Context(), task); err != nil {
		writeReminderError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reminder": task})
}

func (s *Server) archiveReminder(w http.ResponseWriter, r *http.Request, id domain.ID) {
	task, err := s.store.GetReminderTask(r.Context(), id)
	if err != nil {
		writeReminderError(w, err)
		return
	}
	if task.Status != domain.ReminderTaskStatusCompleted && task.Status != domain.ReminderTaskStatusCancelled {
		writeError(w, http.StatusBadRequest, errors.New("只能关闭已完成或已取消的提醒任务"))
		return
	}
	task.Status = domain.ReminderTaskStatusArchived
	task.UpdatedAt = time.Now().UTC()
	if err := s.store.UpdateReminderTask(r.Context(), task); err != nil {
		writeReminderError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reminder": task})
}

func writeReminderError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, errors.New("提醒任务不存在"))
		return
	}
	writeError(w, http.StatusBadRequest, err)
}

func nextReminderTaskIntervalTime(previous time.Time, intervalSeconds int, now time.Time) time.Time {
	if intervalSeconds <= 0 {
		return now
	}
	next := previous
	if next.IsZero() {
		next = now
	}
	interval := time.Duration(intervalSeconds) * time.Second
	for !next.After(now) {
		next = next.Add(interval)
	}
	return next
}
