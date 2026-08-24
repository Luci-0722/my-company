package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"nocode_go/internal/domain"
)

type teamTaskEvent struct {
	Type           string          `json:"type"`
	Task           domain.TeamTask `json:"task"`
	ConversationID domain.ID       `json:"conversationId"`
	TeamID         string          `json:"teamId"`
	CreatedAt      time.Time       `json:"createdAt"`
}

type teamTaskEventBroker struct {
	mu          sync.Mutex
	subscribers map[chan teamTaskEvent]struct{}
}

func newTeamTaskEventBroker() *teamTaskEventBroker {
	return &teamTaskEventBroker{subscribers: make(map[chan teamTaskEvent]struct{})}
}

func (b *teamTaskEventBroker) publish(task domain.TeamTask) {
	if b == nil {
		return
	}
	event := teamTaskEvent{Type: "team_task.changed", Task: task, ConversationID: task.ConversationID, TeamID: task.TeamID, CreatedAt: time.Now().UTC()}
	b.mu.Lock()
	defer b.mu.Unlock()
	for subscriber := range b.subscribers {
		select {
		case subscriber <- event:
		default:
		}
	}
}

func (b *teamTaskEventBroker) subscribe() (<-chan teamTaskEvent, func()) {
	ch := make(chan teamTaskEvent, 64)
	b.mu.Lock()
	b.subscribers[ch] = struct{}{}
	b.mu.Unlock()
	return ch, func() {
		b.mu.Lock()
		delete(b.subscribers, ch)
		b.mu.Unlock()
	}
}

func (s *Server) serveTeamTaskEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("当前环境不支持任务实时刷新"))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	ch, cancel := s.teamTaskEvents.subscribe()
	defer cancel()
	fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case event := <-ch:
			data, _ := json.Marshal(event)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event.Type, data)
			flusher.Flush()
		case <-time.After(20 * time.Second):
			fmt.Fprint(w, ": keepalive\n\n")
			flusher.Flush()
		}
	}
}

func (s *Server) publishTeamTaskChanged(_ context.Context, task domain.TeamTask) {
	if s != nil && s.teamTaskEvents != nil {
		s.teamTaskEvents.publish(task)
	}
	if s != nil && task.Status == domain.TeamTaskStatusBlocked {
		s.notifyTeamTaskLeaderForBlockedTask(context.Background(), task)
		s.wakeExecutiveAssistantForBlockedTask(context.Background(), task)
	}
	if s != nil && task.DispatchStatus == domain.TeamTaskDispatchFailed {
		s.notifyTeamTaskLeaderForDispatchFailure(context.Background(), task)
	}
}
