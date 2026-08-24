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
	models := []modelcatalog.Option{}
	if settings.Model.DefaultModel != "" {
		models = appendModelOption(settings.Model.ProviderName, models, settings.Model.DefaultModel)
	}
	for _, provider := range settings.Model.Providers {
		for _, model := range provider.Models {
			models = appendModelOption(provider.Name, models, model)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": models})
}

func appendModelOption(providerName string, base []modelcatalog.Option, model string) []modelcatalog.Option {
	model = strings.TrimSpace(model)
	if model == "" {
		return base
	}
	rawModelID := model
	optionID := model
	if providerName != "" {
		prefix := providerName + "/"
		if strings.HasPrefix(optionID, prefix) {
			rawModelID = strings.TrimPrefix(optionID, prefix)
		} else {
			optionID = prefix + optionID
		}
	} else if parts := strings.SplitN(optionID, "/", 2); len(parts) == 2 {
		providerName = strings.TrimSpace(parts[0])
		rawModelID = strings.TrimSpace(parts[1])
	}
	return mergeModelOptions(providerName, base, []modelcatalog.Option{{
		ID:           optionID,
		DisplayName:  optionID,
		ProviderName: providerName,
		ModelID:      rawModelID,
	}})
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
		if option.ProviderName != "" {
			prefix := option.ProviderName + "/"
			if option.ModelID == "" {
				option.ModelID = option.ID
				if strings.HasPrefix(option.ModelID, prefix) {
					option.ModelID = strings.TrimPrefix(option.ModelID, prefix)
				}
			}
			if !strings.HasPrefix(option.ID, prefix) {
				option.ID = prefix + option.ModelID
			}
		} else if option.ModelID == "" {
			option.ModelID = option.ID
		}
		if option.DisplayName == "" {
			option.DisplayName = option.ID
		}
		option.SupportsReasoningEffort = modelcatalog.SupportsReasoningEffort(option.ID)
		if seen[option.ID] {
			continue
		}
		seen[option.ID] = true
		out = append(out, option)
	}
	return out
}
