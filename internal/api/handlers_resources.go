package api

import (
	"net/http"

	"nocode_go/internal/resources"
)

func (s *Server) handleCompatAgentOptions(w http.ResponseWriter, r *http.Request) {
	agents, err := resources.DiscoverAgentOptions(workspacePathFromRequest(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"agents": agents})
}

func (s *Server) handleCompatSkills(w http.ResponseWriter, r *http.Request) {
	skills, err := resources.DiscoverSkills(workspacePathFromRequest(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"skills": skills})
}
