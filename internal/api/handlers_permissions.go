package api

import (
	"io"
	"net/http"

	"nocode_go/internal/domain"
	"nocode_go/internal/permissions"
	"nocode_go/internal/store"
)

func (s *Server) handleListPermissions(w http.ResponseWriter, r *http.Request) {
	if s.permissions == nil {
		writeJSON(w, http.StatusOK, map[string]any{"permissions": []permissions.Pending{}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"permissions": s.permissions.List()})
}

func (s *Server) handlePermissionAction(w http.ResponseWriter, r *http.Request) {
	id, action, ok := splitNestedPath(r.URL.Path, "/v1/permissions/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.resolvePermission(w, r, id, action)
}

func (s *Server) handleCompatPermissionAction(w http.ResponseWriter, r *http.Request) {
	id, action, ok := splitNestedPath(r.URL.Path, "/api/permissions/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.resolvePermission(w, r, id, action)
}

func (s *Server) resolvePermission(w http.ResponseWriter, r *http.Request, id string, action string) {
	if s.permissions == nil {
		writeError(w, http.StatusNotFound, store.ErrNotFound)
		return
	}
	var req permissionDecisionRequest
	if err := readJSON(r, &req); err != nil && err != io.EOF {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	decision := permissions.Decision{Reason: req.Reason}
	switch action {
	case "approve":
		decision.Allowed = true
	case "reject":
		decision.Allowed = false
		if decision.Reason == "" {
			decision.Reason = "用户拒绝执行工具"
		}
	default:
		http.NotFound(w, r)
		return
	}
	if !s.permissions.Resolve(domain.ID(id), decision) {
		writeError(w, http.StatusNotFound, store.ErrNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"permissionId": id, "decision": decision})
}
