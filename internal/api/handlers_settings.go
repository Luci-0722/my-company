package api

import (
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"nocode_go/internal/domain"
	"nocode_go/internal/modelcatalog"
	"nocode_go/internal/tools"
)

func (s *Server) handleCompatModelSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": modelSettingsPayload(settings.Model)})
}

func (s *Server) handleCompanySettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings.Company})
}

func (s *Server) handleSaveCompanySettings(w http.ResponseWriter, r *http.Request) {
	var req domain.CompanySettings
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	req.Owner.Name = strings.TrimSpace(req.Owner.Name)
	req.Owner.Title = strings.TrimSpace(req.Owner.Title)
	req.Owner.Description = strings.TrimSpace(req.Owner.Description)
	req.Owner.Appearance = strings.TrimSpace(req.Owner.Appearance)
	req.Assistant.AgentID = strings.TrimSpace(req.Assistant.AgentID)
	req.Assistant.Name = strings.TrimSpace(req.Assistant.Name)
	req.Assistant.Title = strings.TrimSpace(req.Assistant.Title)
	req.Assistant.Appearance = strings.TrimSpace(req.Assistant.Appearance)
	req.Assistant.ModelName = strings.TrimSpace(req.Assistant.ModelName)
	req.Assistant.ReasoningEffort = normalizeReasoningEffort(req.Assistant.ReasoningEffort)
	if req.Owner.Title == "" {
		req.Owner.Title = "董事长"
	}
	if req.Owner.Appearance == "" {
		req.Owner.Appearance = "style-01"
	}
	if req.Assistant.AgentID == "" {
		req.Assistant.AgentID = "executive_assistant"
	}
	req.Assistant.Title = "董事长助理"
	if req.Assistant.Appearance == "" {
		req.Assistant.Appearance = "assistant-01"
	}
	if req.Owner.Name != "" {
		req.Owner.Locked = true
	}
	settings, err := s.store.UpdateSettings(r.Context(), func(settings domain.Settings) (domain.Settings, error) {
		if settings.Company.Owner.Locked && !sameOwnerProfile(settings.Company.Owner, req.Owner) {
			return domain.Settings{}, fmt.Errorf("董事长档案已锁定，不能修改")
		}
		settings.Company = req
		return settings, nil
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings.Company})
}

func (s *Server) handleAgentSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings.Agents})
}

func (s *Server) handleSaveAgentSettings(w http.ResponseWriter, r *http.Request) {
	var req domain.AgentSettings
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if len(req.Items) == 0 {
		writeError(w, http.StatusBadRequest, fmt.Errorf("at least one Agent is required"))
		return
	}
	seen := map[string]bool{}
	for index := range req.Items {
		item := &req.Items[index]
		item.ID = strings.TrimSpace(item.ID)
		item.Name = strings.TrimSpace(item.Name)
		item.Appearance = strings.TrimSpace(item.Appearance)
		if item.ID == "" || item.Name == "" {
			writeError(w, http.StatusBadRequest, fmt.Errorf("Agent id and name are required"))
			return
		}
		if seen[item.ID] {
			writeError(w, http.StatusBadRequest, fmt.Errorf("duplicate Agent id: %s", item.ID))
			return
		}
		seen[item.ID] = true
		if item.BuiltIn {
			continue
		}
		item.PromptSources = []domain.PromptSource{{Path: "AGENTS.md", Enabled: true}}
	}
	settings, err := s.store.UpdateSettings(r.Context(), func(settings domain.Settings) (domain.Settings, error) {
		settings.Agents = req
		return settings, nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings.Agents})
}

func (s *Server) handleTeamSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings.Teams})
}

func (s *Server) handleSaveTeamSettings(w http.ResponseWriter, r *http.Request) {
	var req domain.TeamSettings
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(req.DefaultTeamID) == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("defaultTeamId is required"))
		return
	}
	if len(req.Items) == 0 {
		writeError(w, http.StatusBadRequest, fmt.Errorf("at least one Team is required"))
		return
	}
	currentSettings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	agentIDs := map[string]bool{}
	for _, agent := range currentSettings.Agents.Items {
		if agent.Enabled {
			agentIDs[agent.ID] = true
		}
	}
	seen := map[string]bool{}
	hasDefault := false
	for index := range req.Items {
		item := &req.Items[index]
		item.ID = strings.TrimSpace(item.ID)
		item.Name = strings.TrimSpace(item.Name)
		item.DefaultAgentType = strings.TrimSpace(item.DefaultAgentType)
		item.CollaborationProtocol = strings.TrimSpace(item.CollaborationProtocol)
		item.UserIdentity.Name = strings.TrimSpace(item.UserIdentity.Name)
		item.UserIdentity.Role = strings.TrimSpace(item.UserIdentity.Role)
		item.UserIdentity.Description = strings.TrimSpace(item.UserIdentity.Description)
		if item.ID == "" || item.Name == "" {
			writeError(w, http.StatusBadRequest, fmt.Errorf("Team id and name are required"))
			return
		}
		if seen[item.ID] {
			writeError(w, http.StatusBadRequest, fmt.Errorf("duplicate Team id: %s", item.ID))
			return
		}
		seen[item.ID] = true
		if item.ID == req.DefaultTeamID {
			hasDefault = true
			item.Enabled = true
		}
		if item.BuiltIn {
			continue
		}
		if len(item.AgentTypes) == 0 {
			writeError(w, http.StatusBadRequest, fmt.Errorf("Team must contain at least one recruitable Agent type: %s", item.ID))
			return
		}
		memberSeen := map[string]bool{}
		hasEntry := false
		for memberIndex := range item.AgentTypes {
			agentType := strings.TrimSpace(item.AgentTypes[memberIndex].Type)
			item.AgentTypes[memberIndex].Type = agentType
			if agentType == "" || !agentIDs[agentType] {
				writeError(w, http.StatusBadRequest, fmt.Errorf("unknown Agent type in Team %s: %s", item.ID, agentType))
				return
			}
			if memberSeen[agentType] {
				writeError(w, http.StatusBadRequest, fmt.Errorf("duplicate Agent type in Team %s: %s", item.ID, agentType))
				return
			}
			memberSeen[agentType] = true
			if agentType == item.DefaultAgentType {
				hasEntry = true
			}
		}
		if !hasEntry {
			writeError(w, http.StatusBadRequest, fmt.Errorf("Team default Agent type is not recruitable: %s", item.DefaultAgentType))
			return
		}
	}
	if !hasDefault {
		writeError(w, http.StatusBadRequest, fmt.Errorf("default Team not found: %s", req.DefaultTeamID))
		return
	}
	settings, err := s.store.UpdateSettings(r.Context(), func(settings domain.Settings) (domain.Settings, error) {
		settings.Teams = req
		return settings, nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings.Teams})
}

func (s *Server) handleToolOptions(w http.ResponseWriter, r *http.Request) {
	type toolOption struct {
		Name           string `json:"name"`
		Description    string `json:"description"`
		PermissionMode string `json:"permissionMode"`
	}
	var items []toolOption
	if s.runtime != nil && s.runtime.Tools != nil {
		specs := s.runtime.Tools.List()
		sort.Slice(specs, func(i, j int) bool {
			return specs[i].Name < specs[j].Name
		})
		for _, spec := range specs {
			items = append(items, toolOption{Name: spec.Name, Description: spec.Description, PermissionMode: string(spec.PermissionMode)})
		}
	} else {
		specs := tools.NewStaticRegistry(tools.Builtins()...).List()
		sort.Slice(specs, func(i, j int) bool {
			return specs[i].Name < specs[j].Name
		})
		for _, spec := range specs {
			items = append(items, toolOption{Name: spec.Name, Description: spec.Description, PermissionMode: string(spec.PermissionMode)})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tools": items})
}

func (s *Server) handleCompatSaveModelSettings(w http.ResponseWriter, r *http.Request) {
	var req compatSaveModelSettingsRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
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
	defaultModelProvided := req.DefaultModel != nil
	defaultModel := ""
	if req.DefaultModel != nil {
		defaultModel = strings.TrimSpace(*req.DefaultModel)
	}
	enableProvider := model != ""
	settings, err := s.store.UpdateSettings(r.Context(), func(settings domain.Settings) (domain.Settings, error) {
		if req.Temperature != nil {
			settings.Model.Temperature = *req.Temperature
		}
		if req.MaxOutputTokens != nil {
			settings.Model.MaxOutputTokens = *req.MaxOutputTokens
		}
		settings.Model.DefaultReasoningEffort = normalizeReasoningEffort(req.DefaultReasoningEffort)
		apiKey := strings.TrimSpace(req.APIKey)
		if apiKey == "" && previousProviderName != providerName {
			apiKey = providerAPIKey(settings.Model.Providers, previousProviderName)
		}
		if apiKey == "" {
			apiKey = providerAPIKey(settings.Model.Providers, providerName)
		}
		baseProviders := settings.Model.Providers
		if req.Providers != nil {
			baseProviders = cleanProviderSettings(req.Providers)
		}
		settings.Model.Providers = mergeProvider(baseProviders, previousProviderName, domain.ProviderSettings{
			Name:             providerName,
			BaseURL:          baseURL,
			APIKey:           apiKey,
			Models:           models,
			APIKeyConfigured: apiKey != "",
			Enabled:          enableProvider,
		})
		if defaultModelProvided && defaultModel != "" {
			settings.Model.DefaultModel = defaultModel
		} else if enableProvider {
			settings.Model.DefaultModel = providerName + "/" + model
		}
		applyDefaultModelSelection(&settings.Model)
		return settings, nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.runtime.DefaultModel = settings.Model.DefaultModel
	s.runtime.DefaultReasoningEffort = settings.Model.DefaultReasoningEffort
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
	settings, err := s.store.UpdateSettings(r.Context(), func(settings domain.Settings) (domain.Settings, error) {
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
			return domain.Settings{}, fmt.Errorf("at least one provider is required")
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
			return domain.Settings{}, fmt.Errorf("provider %q not found", providerName)
		}
		if deletedActive || !hasEnabledProvider(nextProviders) {
			nextProviders[0].Enabled = true
			settings.Model.ProviderName = nextProviders[0].Name
			settings.Model.BaseURL = nextProviders[0].BaseURL
			settings.Model.APIKey = nextProviders[0].APIKey
			if len(nextProviders[0].Models) > 0 {
				settings.Model.Model = nextProviders[0].Models[0]
				settings.Model.DefaultModel = nextProviders[0].Name + "/" + settings.Model.Model
			} else {
				settings.Model.Model = ""
				settings.Model.DefaultModel = ""
			}
			for i := 1; i < len(nextProviders); i++ {
				nextProviders[i].Enabled = false
			}
		}
		settings.Model.Providers = nextProviders
		return settings, nil
	})
	if err != nil {
		status := http.StatusInternalServerError
		if strings.Contains(err.Error(), "not found") {
			status = http.StatusNotFound
		} else if strings.Contains(err.Error(), "at least one provider") {
			status = http.StatusBadRequest
		}
		writeError(w, status, err)
		return
	}
	if s.runtime != nil {
		s.runtime.DefaultModel = settings.Model.DefaultModel
		s.runtime.DefaultReasoningEffort = settings.Model.DefaultReasoningEffort
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": modelSettingsPayload(settings.Model)})
}

func applyDefaultModelSelection(settings *domain.ModelSettings) {
	if settings == nil {
		return
	}
	providerName, modelName := splitDefaultModel(settings.DefaultModel)
	if providerName == "" || modelName == "" {
		return
	}
	for index := range settings.Providers {
		settings.Providers[index].Enabled = settings.Providers[index].Name == providerName
		if settings.Providers[index].Name == providerName {
			settings.ProviderName = providerName
			settings.BaseURL = settings.Providers[index].BaseURL
			settings.Model = modelName
			settings.APIKey = settings.Providers[index].APIKey
			if !containsString(settings.Providers[index].Models, modelName) {
				settings.Providers[index].Models = append(settings.Providers[index].Models, modelName)
			}
		}
	}
}

func cleanProviderSettings(providers []domain.ProviderSettings) []domain.ProviderSettings {
	out := make([]domain.ProviderSettings, 0, len(providers))
	seen := map[string]bool{}
	for _, provider := range providers {
		provider.Name = strings.TrimSpace(provider.Name)
		if provider.Name == "" || seen[provider.Name] {
			continue
		}
		seen[provider.Name] = true
		provider.BaseURL = modelcatalog.NormalizeBaseURL(provider.BaseURL)
		provider.APIKey = strings.TrimSpace(provider.APIKey)
		provider.Models = cleanStringList(provider.Models)
		provider.APIKeyConfigured = provider.APIKeyConfigured || provider.APIKey != ""
		out = append(out, provider)
	}
	return out
}

func splitDefaultModel(value string) (string, string) {
	parts := strings.SplitN(strings.TrimSpace(value), "/", 2)
	if len(parts) != 2 {
		return "", ""
	}
	return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
}

func normalizeReasoningEffort(value string) string {
	switch strings.TrimSpace(value) {
	case "low", "medium", "high":
		return strings.TrimSpace(value)
	default:
		return ""
	}
}

func sameOwnerProfile(left domain.OwnerProfile, right domain.OwnerProfile) bool {
	return strings.TrimSpace(left.Name) == strings.TrimSpace(right.Name) &&
		strings.TrimSpace(left.Title) == strings.TrimSpace(right.Title) &&
		strings.TrimSpace(left.Description) == strings.TrimSpace(right.Description) &&
		strings.TrimSpace(left.Appearance) == strings.TrimSpace(right.Appearance)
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
	nextProxy := domain.ProxySettings{
		HTTP:    strings.TrimSpace(req.HTTP),
		HTTPS:   strings.TrimSpace(req.HTTPS),
		NoProxy: cleanStringList(req.NoProxy),
	}
	settings, err := s.store.UpdateSettings(r.Context(), func(settings domain.Settings) (domain.Settings, error) {
		settings.Proxy = nextProxy
		return settings, nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings.Proxy})
}
