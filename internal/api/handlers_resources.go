package api

import (
	"net/http"

	"opc/internal/resources"
)

func (s *Server) handleCompatSkills(w http.ResponseWriter, r *http.Request) {
	skills, err := resources.DiscoverSkills(workspacePathFromRequest(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"skills": skills})
}
