package api

import (
	"context"
	"net/http"

	"nocode_go/internal/domain"
	"nocode_go/internal/mcp"
	"nocode_go/internal/tools"
)

func (s *Server) handleCompatMcpSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings.MCP})
}

func (s *Server) handleCompatSaveMcpSettings(w http.ResponseWriter, r *http.Request) {
	var req domain.McpSettings
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	nextMCP := normalizeMcpSettings(req)
	settings, err := s.store.UpdateSettings(r.Context(), func(settings domain.Settings) (domain.Settings, error) {
		settings.MCP = nextMCP
		return settings, nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.refreshRuntimeTools(r.Context(), settings.MCP)
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings.MCP})
}

func (s *Server) refreshRuntimeTools(ctx context.Context, mcpSettings domain.McpSettings) {
	if s.runtime == nil {
		return
	}
	registry := tools.NewStaticRegistry(tools.Builtins()...)
	if mcpTools, err := mcp.LoadTools(ctx, mcpSettings); err == nil {
		registry = registry.With(mcpTools...)
	}
	if s.plugins != nil {
		if pluginTools, err := s.plugins.RuntimeTools(ctx); err == nil {
			registry = registry.With(pluginTools...)
		}
	}
	s.runtime.Tools = registry
}
