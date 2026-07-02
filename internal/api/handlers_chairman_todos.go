package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"nocode_go/internal/chairmantodo"
	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

type chairmanTodoRequest struct {
	Title                 string                      `json:"title"`
	Detail                string                      `json:"detail"`
	Status                domain.ChairmanTodoStatus   `json:"status"`
	Priority              domain.ChairmanTodoPriority `json:"priority"`
	AssigneeEmployeeID    domain.ID                   `json:"assigneeEmployeeId"`
	RelatedConversationID domain.ID                   `json:"relatedConversationId"`
	RelatedEmployeeID     domain.ID                   `json:"relatedEmployeeId"`
	Tags                  []string                    `json:"tags"`
	DueAt                 *time.Time                  `json:"dueAt"`
}

type chairmanTodoUpdateRequest struct {
	Title                 *string                      `json:"title"`
	Detail                *string                      `json:"detail"`
	Status                *domain.ChairmanTodoStatus   `json:"status"`
	Priority              *domain.ChairmanTodoPriority `json:"priority"`
	AssigneeEmployeeID    *domain.ID                   `json:"assigneeEmployeeId"`
	RelatedConversationID *domain.ID                   `json:"relatedConversationId"`
	RelatedEmployeeID     *domain.ID                   `json:"relatedEmployeeId"`
	Tags                  *[]string                    `json:"tags"`
	DueAt                 *time.Time                   `json:"dueAt"`
}

func (s *Server) handleListChairmanTodos(w http.ResponseWriter, r *http.Request) {
	filter := domain.ChairmanTodoFilter{
		Status:             domain.ChairmanTodoStatus(strings.TrimSpace(r.URL.Query().Get("status"))),
		Priority:           domain.ChairmanTodoPriority(strings.TrimSpace(r.URL.Query().Get("priority"))),
		AssigneeEmployeeID: domain.ID(strings.TrimSpace(r.URL.Query().Get("assigneeEmployeeId"))),
		IncludeArchived:    r.URL.Query().Get("includeArchived") == "true",
	}
	todos, err := chairmantodo.Service{Store: s.store}.List(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"todos": todos})
}

func (s *Server) handleCreateChairmanTodo(w http.ResponseWriter, r *http.Request) {
	var req chairmanTodoRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	todo, err := chairmantodo.Service{Store: s.store}.Create(r.Context(), chairmantodo.CreateInput{
		Title:                 req.Title,
		Detail:                req.Detail,
		Status:                req.Status,
		Priority:              req.Priority,
		AssigneeEmployeeID:    req.AssigneeEmployeeID,
		RelatedConversationID: req.RelatedConversationID,
		RelatedEmployeeID:     req.RelatedEmployeeID,
		Tags:                  req.Tags,
		Source:                domain.ChairmanTodoSourceUser,
		DueAt:                 req.DueAt,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"todo": todo})
}

func (s *Server) handleChairmanTodoAction(w http.ResponseWriter, r *http.Request) {
	id := domain.ID(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/chairman-todos/"), "/"))
	if id == "" {
		writeError(w, http.StatusBadRequest, errors.New("缺少待办 ID"))
		return
	}
	switch r.Method {
	case http.MethodPatch:
		s.handleUpdateChairmanTodo(w, r, id)
	case http.MethodDelete:
		s.handleArchiveChairmanTodo(w, r, id)
	default:
		writeError(w, http.StatusMethodNotAllowed, errors.New("不支持的待办操作"))
	}
}

func (s *Server) handleUpdateChairmanTodo(w http.ResponseWriter, r *http.Request, id domain.ID) {
	var req chairmanTodoUpdateRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	todo, err := chairmantodo.Service{Store: s.store}.Update(r.Context(), id, chairmantodo.UpdateInput{
		Title:                 req.Title,
		Detail:                req.Detail,
		Status:                req.Status,
		Priority:              req.Priority,
		AssigneeEmployeeID:    req.AssigneeEmployeeID,
		RelatedConversationID: req.RelatedConversationID,
		RelatedEmployeeID:     req.RelatedEmployeeID,
		Tags:                  req.Tags,
		DueAt:                 req.DueAt,
	})
	if err != nil {
		writeChairmanTodoError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"todo": todo})
}

func (s *Server) handleArchiveChairmanTodo(w http.ResponseWriter, r *http.Request, id domain.ID) {
	todo, err := chairmantodo.Service{Store: s.store}.Archive(r.Context(), id)
	if err != nil {
		writeChairmanTodoError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"todo": todo})
}

func writeChairmanTodoError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, errors.New("待办不存在"))
		return
	}
	writeError(w, http.StatusBadRequest, err)
}
