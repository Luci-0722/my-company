package api

import (
	"errors"
	"net/http"
	"strings"

	"nocode_go/internal/domain"
)

var errInvalidMessageNoticeFilter = errors.New("请选择要标记已读的提醒范围")

func (s *Server) handleListMessageNotices(w http.ResponseWriter, r *http.Request) {
	notices, err := s.notices.List(r.Context(), messageNoticeFilterFromQuery(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notices": notices})
}

func (s *Server) handleMessageNoticeSummary(w http.ResponseWriter, r *http.Request) {
	summary, err := s.notices.Summary(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"summary": summary})
}

func (s *Server) handleMarkMessageNoticesRead(w http.ResponseWriter, r *http.Request) {
	var req markMessageNoticesReadRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	filter := domain.MessageNoticeFilter{
		Status:         domain.MessageNoticeStatus(strings.TrimSpace(req.Status)),
		Scope:          domain.MessageNoticeScope(strings.TrimSpace(req.Scope)),
		ConversationID: domain.ID(strings.TrimSpace(req.ConversationID)),
		RunID:          domain.ID(strings.TrimSpace(req.RunID)),
		AgentID:        strings.TrimSpace(req.AgentID),
		EmployeeID:     domain.ID(strings.TrimSpace(req.EmployeeID)),
		TargetType:     domain.MessageNoticeTargetType(strings.TrimSpace(req.TargetType)),
		TargetID:       strings.TrimSpace(req.TargetID),
	}
	for _, id := range req.IDs {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			filter.IDs = append(filter.IDs, domain.ID(trimmed))
		}
	}
	if messageNoticeFilterEmpty(filter) {
		writeError(w, http.StatusBadRequest, errInvalidMessageNoticeFilter)
		return
	}
	count, err := s.notices.MarkRead(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": count})
}

func messageNoticeFilterFromQuery(r *http.Request) domain.MessageNoticeFilter {
	query := r.URL.Query()
	filter := domain.MessageNoticeFilter{
		Status:         domain.MessageNoticeStatus(strings.TrimSpace(query.Get("status"))),
		Scope:          domain.MessageNoticeScope(strings.TrimSpace(query.Get("scope"))),
		ConversationID: domain.ID(strings.TrimSpace(query.Get("conversation_id"))),
		RunID:          domain.ID(strings.TrimSpace(query.Get("run_id"))),
		AgentID:        strings.TrimSpace(query.Get("agent_id")),
		EmployeeID:     domain.ID(strings.TrimSpace(query.Get("employee_id"))),
		TargetType:     domain.MessageNoticeTargetType(strings.TrimSpace(query.Get("target_type"))),
		TargetID:       strings.TrimSpace(query.Get("target_id")),
	}
	for _, id := range query["id"] {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			filter.IDs = append(filter.IDs, domain.ID(trimmed))
		}
	}
	return filter
}

func messageNoticeFilterEmpty(filter domain.MessageNoticeFilter) bool {
	return filter.Status == "" &&
		filter.Scope == "" &&
		filter.ConversationID == "" &&
		filter.RunID == "" &&
		filter.AgentID == "" &&
		filter.EmployeeID == "" &&
		filter.TargetType == "" &&
		filter.TargetID == "" &&
		len(filter.IDs) == 0
}
