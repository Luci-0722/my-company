package api

import (
	"net/http"

	"nocode_go/internal/catalog"
)

func (s *Server) handleCompatAgentOptions(w http.ResponseWriter, r *http.Request) {
	agents, err := catalog.DiscoverAgentOptions(workspacePathFromRequest(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"agents": agents})
}

func (s *Server) handleCompatSkills(w http.ResponseWriter, r *http.Request) {
	skills, err := catalog.DiscoverSkills(workspacePathFromRequest(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"skills": skills})
}
