package api

import (
	"net/http"

	"nocode_go/internal/workspaces"
)

func (s *Server) handleCompatWorkspaceOptions(w http.ResponseWriter, r *http.Request) {
	options, err := workspaces.ListOptions(r.Context(), s.store)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"workspaces": options})
}

func (s *Server) handleCompatPickWorkspace(w http.ResponseWriter, r *http.Request) {
	var req compatPickWorkspaceRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	path, err := workspaces.PickDirectory(req.InitialPath)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if path == "" {
		writeJSON(w, http.StatusOK, map[string]any{"path": nil})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": path})
}
