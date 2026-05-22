package api

import (
	"fmt"
	"net/http"
	"net/url"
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
	providerName := strings.TrimSpace(defaultString(req.ProviderName, "custom"))
	previousProviderName := strings.TrimSpace(req.PreviousProviderName)
	if previousProviderName == "" {
		previousProviderName = providerName
	}
	model := strings.TrimSpace(req.Model)
	baseURL := modelcatalog.NormalizeBaseURL(req.BaseURL)
	models := cleanStringList(req.Models)
	if model != "" && !containsString(models, model) {
		models = append(models, model)
	}
	enableProvider := model != ""
	if enableProvider {
		settings.Model.ProviderName = providerName
		settings.Model.BaseURL = baseURL
		settings.Model.Model = model
		settings.Model.DefaultModel = providerName + "/" + model
	}
	if req.Temperature != nil {
		settings.Model.Temperature = *req.Temperature
	}
	if req.MaxOutputTokens != nil {
		settings.Model.MaxOutputTokens = *req.MaxOutputTokens
	}
	apiKey := strings.TrimSpace(req.APIKey)
	if apiKey == "" && previousProviderName != providerName {
		apiKey = providerAPIKey(settings.Model.Providers, previousProviderName)
	}
	if apiKey == "" {
		apiKey = providerAPIKey(settings.Model.Providers, providerName)
	}
	if enableProvider {
		settings.Model.APIKey = apiKey
	}
	settings.Model.Providers = mergeProvider(settings.Model.Providers, previousProviderName, domain.ProviderSettings{
		Name:             providerName,
		BaseURL:          baseURL,
		APIKey:           apiKey,
		Models:           models,
		APIKeyConfigured: apiKey != "",
		Enabled:          enableProvider,
	})
	if err := s.store.SaveSettings(r.Context(), settings); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.runtime.DefaultModel = settings.Model.DefaultModel
	writeJSON(w, http.StatusOK, map[string]any{"settings": modelSettingsPayload(settings.Model)})
}

func (s *Server) handleCompatDeleteModelProvider(w http.ResponseWriter, r *http.Request) {
	providerName := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/settings/model/providers/"))
	if decoded, err := url.PathUnescape(providerName); err == nil {
		providerName = strings.TrimSpace(decoded)
	}
	if providerName == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("provider name is required"))
		return
	}
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	providers := settings.Model.Providers
	if len(providers) == 0 && settings.Model.ProviderName != "" {
		providers = []domain.ProviderSettings{{
			Name:             settings.Model.ProviderName,
			BaseURL:          settings.Model.BaseURL,
			APIKey:           settings.Model.APIKey,
			APIKeyConfigured: settings.Model.APIKey != "",
			Enabled:          true,
		}}
	}
	if len(providers) <= 1 {
		writeError(w, http.StatusBadRequest, fmt.Errorf("at least one provider is required"))
		return
	}

	nextProviders := make([]domain.ProviderSettings, 0, len(providers)-1)
	deletedActive := settings.Model.ProviderName == providerName
	found := false
	for _, provider := range providers {
		if provider.Name == providerName {
			found = true
			deletedActive = deletedActive || provider.Enabled
			continue
		}
		nextProviders = append(nextProviders, provider)
	}
	if !found {
		writeError(w, http.StatusNotFound, fmt.Errorf("provider %q not found", providerName))
		return
	}
	if deletedActive || !hasEnabledProvider(nextProviders) {
		nextProviders[0].Enabled = true
		settings.Model.ProviderName = nextProviders[0].Name
		settings.Model.BaseURL = nextProviders[0].BaseURL
		settings.Model.APIKey = nextProviders[0].APIKey
		if settings.Model.Model != "" {
			settings.Model.DefaultModel = nextProviders[0].Name + "/" + settings.Model.Model
		}
		for i := 1; i < len(nextProviders); i++ {
			nextProviders[i].Enabled = false
		}
	}
	settings.Model.Providers = nextProviders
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

func hasEnabledProvider(providers []domain.ProviderSettings) bool {
	for _, provider := range providers {
		if provider.Enabled {
			return true
		}
	}
	return false
}

func providerAPIKey(providers []domain.ProviderSettings, providerName string) string {
	for _, provider := range providers {
		if provider.Name == providerName {
			return strings.TrimSpace(provider.APIKey)
		}
	}
	return ""
}

func containsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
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
