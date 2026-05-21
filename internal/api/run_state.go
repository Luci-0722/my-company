package api

import (
	"context"

	"nocode_go/internal/domain"
)

func (s *Server) setRunCancel(runID domain.ID, cancel context.CancelFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runCancels[runID] = cancel
}

func (s *Server) getRunCancel(runID domain.ID) context.CancelFunc {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runCancels[runID]
}

func (s *Server) clearRunCancel(runID domain.ID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.runCancels, runID)
}
