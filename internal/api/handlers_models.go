package api

import (
	"net/http"
	"strings"

	"nocode_go/internal/modelcatalog"
)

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
