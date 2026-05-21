package api

import (
	"fmt"
	"net/http"
	"strings"

	"nocode_go/internal/domain"
	"nocode_go/internal/modelcatalog"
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
	settings.Model.BaseURL = modelcatalog.NormalizeBaseURL(req.BaseURL)
	settings.Model.Model = model
	settings.Model.DefaultModel = providerName + "/" + model
	if req.Temperature != nil {
		settings.Model.Temperature = *req.Temperature
	}
	if req.MaxOutputTokens != nil {
		settings.Model.MaxOutputTokens = *req.MaxOutputTokens
	}
	apiKey := strings.TrimSpace(req.APIKey)
	if apiKey == "" {
		apiKey = providerAPIKey(settings.Model.Providers, providerName)
	}
	settings.Model.APIKey = apiKey
	settings.Model.Providers = mergeProvider(settings.Model.Providers, domain.ProviderSettings{
		Name:             providerName,
		BaseURL:          settings.Model.BaseURL,
		APIKey:           apiKey,
		APIKeyConfigured: apiKey != "",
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

func providerAPIKey(providers []domain.ProviderSettings, providerName string) string {
	for _, provider := range providers {
		if provider.Name == providerName {
			return strings.TrimSpace(provider.APIKey)
		}
	}
	return ""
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
