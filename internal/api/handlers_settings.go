package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"nocode_go/internal/catalog"
	"nocode_go/internal/channels"
	"nocode_go/internal/domain"
	"nocode_go/internal/mcp"
	"nocode_go/internal/modelcatalog"
	"nocode_go/internal/tools"
	"nocode_go/internal/workspaces"
)

func (s *Server) handleCompatModelSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": modelSettingsPayload(settings.Model)})
}

func (s *Server) handleCompatSaveModelSettings(w http.ResponseWriter, r *http.Request) {
	var req compatSaveModelSettingsRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	providerName := defaultString(req.ProviderName, "custom")
	model := strings.TrimSpace(req.Model)
	if model == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("model is required"))
		return
	}
	settings.Model.ProviderName = providerName
	settings.Model.BaseURL = strings.TrimSpace(req.BaseURL)
	settings.Model.Model = model
	settings.Model.DefaultModel = providerName + "/" + model
	if req.Temperature != nil {
		settings.Model.Temperature = *req.Temperature
	}
	if req.MaxOutputTokens != nil {
		settings.Model.MaxOutputTokens = *req.MaxOutputTokens
	}
	if strings.TrimSpace(req.APIKey) != "" {
		settings.Model.APIKey = strings.TrimSpace(req.APIKey)
	}
	settings.Model.Providers = mergeProvider(settings.Model.Providers, domain.ProviderSettings{
		Name:             providerName,
		BaseURL:          settings.Model.BaseURL,
		APIKeyConfigured: settings.Model.APIKey != "",
		Enabled:          true,
	})
	if err := s.store.SaveSettings(r.Context(), settings); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.runtime.DefaultModel = settings.Model.DefaultModel
	writeJSON(w, http.StatusOK, map[string]any{"settings": modelSettingsPayload(settings.Model)})
}

func (s *Server) handleCompatProxySettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings.Proxy})
}

func (s *Server) handleCompatSaveProxySettings(w http.ResponseWriter, r *http.Request) {
	var req compatSaveProxySettingsRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	settings.Proxy = domain.ProxySettings{
		HTTP:    strings.TrimSpace(req.HTTP),
		HTTPS:   strings.TrimSpace(req.HTTPS),
		NoProxy: cleanStringList(req.NoProxy),
	}
	if err := s.store.SaveSettings(r.Context(), settings); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings.Proxy})
}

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
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	settings.MCP = normalizeMcpSettings(req)
	if err := s.store.SaveSettings(r.Context(), settings); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.refreshRuntimeTools(r.Context(), settings.MCP)
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings.MCP})
}

func (s *Server) handleCompatFetchModels(w http.ResponseWriter, r *http.Request) {
	var req compatFetchModelsRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	providerName := defaultString(req.ProviderName, "custom")
	models, err := modelcatalog.FetchOptions(r.Context(), providerName, req.BaseURL, req.APIKey)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": models})
}

func (s *Server) handleCompatListModels(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	modelID := defaultString(settings.Model.DefaultModel, "openai/gpt-5.4")
	parts := strings.SplitN(modelID, "/", 2)
	providerName := settings.Model.ProviderName
	rawModelID := settings.Model.Model
	if len(parts) == 2 {
		providerName = parts[0]
		rawModelID = parts[1]
	}
	models := []modelcatalog.Option{{
		ID:           modelID,
		DisplayName:  modelID,
		ProviderName: providerName,
		ModelID:      rawModelID,
	}}
	if settings.Model.BaseURL != "" {
		fetched, err := modelcatalog.FetchOptions(r.Context(), providerName, settings.Model.BaseURL, settings.Model.APIKey)
		if err == nil {
			models = mergeModelOptions(providerName, models, fetched)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": models})
}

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

func (s *Server) handleCompatChannels(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"channels": channels.PublicConnections(settings.Channels)})
}

func (s *Server) handleCompatWeixin(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	switch {
	case strings.HasSuffix(r.URL.Path, "/connect"):
		var req compatConnectWeixinRequest
		if err := readJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		settings.Channels = channels.ConnectWeixin(r.Context(), settings.Channels, req.BotToken)
	case strings.HasSuffix(r.URL.Path, "/disconnect"):
		settings.Channels = channels.DisconnectWeixin(settings.Channels)
		if s.weixinPoller != nil {
			s.weixinPoller.Stop()
		}
	}
	if err := s.store.SaveSettings(r.Context(), settings); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.startWeixinPollerIfConnected()
	connection := channels.PublicConnections(settings.Channels)[0]
	writeJSON(w, http.StatusOK, map[string]any{"channel": connection})
}

func (s *Server) handleCompatWeixinPoll(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	next, status := channels.PollWeixinLogin(r.Context(), settings.Channels)
	settings.Channels = next
	if err := s.store.SaveSettings(r.Context(), settings); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.startWeixinPollerIfConnected()
	connection := channels.PublicConnections(settings.Channels)[0]
	writeJSON(w, http.StatusOK, map[string]any{"channel": connection, "status": status})
}

func (s *Server) startWeixinPollerIfConnected() {
	if s.weixinPoller == nil {
		return
	}
	_ = s.weixinPoller.Start(context.Background())
}

func mergeModelOptions(providerName string, base []modelcatalog.Option, fetched []modelcatalog.Option) []modelcatalog.Option {
	out := make([]modelcatalog.Option, 0, len(base)+len(fetched))
	seen := map[string]bool{}
	for _, option := range append(base, fetched...) {
		if option.ID == "" {
			continue
		}
		if option.ProviderName == "" {
			option.ProviderName = providerName
		}
		if option.ModelID == "" {
			option.ModelID = option.ID
		}
		if !strings.Contains(option.ID, "/") && option.ProviderName != "" {
			option.ID = option.ProviderName + "/" + option.ID
		}
		if option.DisplayName == "" {
			option.DisplayName = option.ID
		}
		if seen[option.ID] {
			continue
		}
		seen[option.ID] = true
		out = append(out, option)
	}
	return out
}

func (s *Server) refreshRuntimeTools(ctx context.Context, mcpSettings domain.McpSettings) {
	if s.runtime == nil {
		return
	}
	registry := tools.NewStaticRegistry(tools.Builtins()...)
	if mcpTools, err := mcp.LoadTools(ctx, mcpSettings); err == nil {
		registry = registry.With(mcpTools...)
	}
	s.runtime.Tools = registry
}
