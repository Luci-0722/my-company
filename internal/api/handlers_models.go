package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"nocode_go/internal/httpclient"
	"nocode_go/internal/modelcatalog"
)

func (s *Server) handleCompatFetchModels(w http.ResponseWriter, r *http.Request) {
	var req compatFetchModelsRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	providerName := defaultString(req.ProviderName, "custom")
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	models, err := modelcatalog.FetchOptions(ctx, httpclient.New(settings.Proxy, 15*time.Second), providerName, req.BaseURL, req.APIKey)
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
	modelID := strings.TrimSpace(settings.Model.DefaultModel)
	parts := strings.SplitN(modelID, "/", 2)
	providerName := settings.Model.ProviderName
	rawModelID := settings.Model.Model
	if len(parts) == 2 {
		providerName = parts[0]
		rawModelID = parts[1]
	}
	models := []modelcatalog.Option{}
	if modelID != "" {
		models = append(models, modelcatalog.Option{
			ID:           modelID,
			DisplayName:  modelID,
			ProviderName: providerName,
			ModelID:      rawModelID,
		})
	}
	for _, provider := range settings.Model.Providers {
		if provider.BaseURL == "" {
			continue
		}
		key := provider.APIKey
		if provider.Name == settings.Model.ProviderName && key == "" {
			key = settings.Model.APIKey
		}
		fetched, err := modelcatalog.FetchOptions(r.Context(), httpclient.New(settings.Proxy, 15*time.Second), provider.Name, provider.BaseURL, key)
		if err == nil {
			models = mergeModelOptions(provider.Name, models, fetched)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": models})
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
