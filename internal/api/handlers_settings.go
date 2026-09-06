package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/employees"
	"nocode_go/internal/groups"
	"nocode_go/internal/llm"
	"nocode_go/internal/modelcatalog"
	"nocode_go/internal/observability"
	"nocode_go/internal/openaicodex"
	"nocode_go/internal/resources"
	"nocode_go/internal/roletools"
	"nocode_go/internal/teammanager"
	"nocode_go/internal/teams"
	"nocode_go/internal/toolcatalog"
	"nocode_go/internal/tools"
	"nocode_go/internal/websearch"
)

const companyOfficeTeamID = "company_office"

type toolOptionPayload struct {
	Name              string                `json:"name"`
	DisplayName       string                `json:"displayName"`
	Description       string                `json:"description"`
	PermissionMode    string                `json:"permissionMode"`
	GroupID           string                `json:"groupId"`
	GroupName         string                `json:"groupName"`
	GroupDescription  string                `json:"groupDescription"`
	SystemManaged     bool                  `json:"systemManaged"`
	RequiredRoles     []domain.EmployeeRole `json:"requiredRoles,omitempty"`
	AllowedRoles      []domain.EmployeeRole `json:"allowedRoles,omitempty"`
	Available         bool                  `json:"available"`
	UnavailableReason string                `json:"unavailableReason,omitempty"`
}

func (s *Server) handleCompatModelSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": modelSettingsPayload(settings.Model)})
}

func (s *Server) handleCompatTranscriptionSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": transcriptionSettingsPayload(settings.Transcription)})
}

func (s *Server) handleCompatTextToSpeechSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": textToSpeechSettingsPayload(settings.TextToSpeech)})
}

func (s *Server) handleCompatSaveTranscriptionSettings(w http.ResponseWriter, r *http.Request) {
	var req compatSaveTranscriptionSettingsRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	next := domain.TranscriptionSettings{
		APIKey:      strings.TrimSpace(req.APIKey),
		WorkspaceID: strings.TrimSpace(req.WorkspaceID),
		Model:       strings.TrimSpace(req.Model),
		Endpoint:    strings.TrimSpace(req.Endpoint),
	}
	if next.Model == "" {
		next.Model = domain.DefaultSettings().Transcription.Model
	}
	settings, err := s.store.UpdateSettings(r.Context(), func(settings domain.Settings) (domain.Settings, error) {
		if next.APIKey == "" {
			next.APIKey = strings.TrimSpace(settings.Transcription.APIKey)
		}
		next.APIKeyConfigured = next.APIKey != ""
		settings.Transcription = next
		return settings, nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": transcriptionSettingsPayload(settings.Transcription)})
}

func (s *Server) handleCompatSaveTextToSpeechSettings(w http.ResponseWriter, r *http.Request) {
	var req compatSaveTextToSpeechSettingsRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	defaults := domain.DefaultSettings().TextToSpeech
	next := domain.TextToSpeechSettings{
		APIKey:         strings.TrimSpace(req.APIKey),
		WorkspaceID:    strings.TrimSpace(req.WorkspaceID),
		Model:          strings.TrimSpace(req.Model),
		Voice:          strings.TrimSpace(req.Voice),
		Language:       strings.TrimSpace(req.Language),
		Instructions:   strings.TrimSpace(req.Instructions),
		Endpoint:       strings.TrimSpace(req.Endpoint),
		Enabled:        req.Enabled,
		PlaybackMode:   domain.NormalizeTextToSpeechPlaybackMode(domain.TextToSpeechPlaybackMode(strings.TrimSpace(req.PlaybackMode))),
		VoiceInputMode: domain.NormalizeTextToSpeechVoiceInputMode(domain.TextToSpeechVoiceInputMode(strings.TrimSpace(req.VoiceInputMode))),
		VoiceSendMode:  domain.NormalizeTextToSpeechVoiceSendMode(domain.TextToSpeechVoiceSendMode(strings.TrimSpace(req.VoiceSendMode))),
	}
	if next.Model == "" {
		next.Model = defaults.Model
	}
	if next.Voice == "" {
		next.Voice = defaults.Voice
	}
	if next.Language == "" {
		next.Language = defaults.Language
	}
	if next.Instructions == "" {
		next.Instructions = defaults.Instructions
	}
	settings, err := s.store.UpdateSettings(r.Context(), func(settings domain.Settings) (domain.Settings, error) {
		if next.APIKey == "" {
			next.APIKey = strings.TrimSpace(settings.TextToSpeech.APIKey)
		}
		next.APIKeyConfigured = next.APIKey != ""
		settings.TextToSpeech = next
		return settings, nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": textToSpeechSettingsPayload(settings.TextToSpeech)})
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
	req.Name = strings.TrimSpace(req.Name)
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
	req.LongMemory.ExtractModelName = strings.TrimSpace(req.LongMemory.ExtractModelName)
	req.LongMemory.ConsolidationModelName = strings.TrimSpace(req.LongMemory.ConsolidationModelName)
	if req.Owner.Title == "" {
		req.Owner.Title = "董事长"
	}
	if req.Owner.Name != "" && req.Name == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请先填写公司名称"))
		return
	}
	req.Owner.Appearance = domain.NormalizeChairmanAppearance(req.Owner.Appearance)
	req.Assistant.Title = "董事长助理"
	req.Assistant.Appearance = domain.NormalizeExecutiveAssistantAppearance(req.Assistant.Appearance)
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

func (s *Server) handleUpdateCompanyName(w http.ResponseWriter, r *http.Request) {
	var req updateCompanyNameRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请输入公司名称"))
		return
	}
	settings, err := s.store.UpdateSettings(r.Context(), func(settings domain.Settings) (domain.Settings, error) {
		settings.Company.Name = name
		return settings, nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings.Company})
}

func (s *Server) handleUpdateCompanyOwnerAppearance(w http.ResponseWriter, r *http.Request) {
	var req updateCompanyOwnerAppearanceRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	appearance := domain.NormalizeChairmanAppearance(strings.TrimSpace(req.Appearance))
	settings, err := s.store.UpdateSettings(r.Context(), func(settings domain.Settings) (domain.Settings, error) {
		settings.Company.Owner.Appearance = appearance
		return settings, nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings.Company})
}

func (s *Server) handleGenerateAssistant(w http.ResponseWriter, r *http.Request) {
	var req generateAssistantRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	workspacePath, err := resolveOfficeWorkspacePath(req.WorkspacePath)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if strings.TrimSpace(settings.Model.DefaultModel) == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请先配置默认模型"))
		return
	}
	if settings.Company.Assistant.Generated {
		conversation, ensureErr := s.ensureAssistantConversation(r.Context(), settings.Company.Assistant, workspacePath)
		if ensureErr == nil {
			settings, err = s.clearStoredAssistantPersonality(r.Context())
			if err != nil {
				writeError(w, http.StatusInternalServerError, err)
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"settings":     settings.Company,
			"conversation": conversation,
		})
		return
	}
	profile, err := s.generateAssistantProfile(r.Context(), settings)
	if err != nil {
		profile = fallbackAssistantProfile()
	}
	selectedAppearance := domain.NormalizeExecutiveAssistantAppearance(settings.Company.Assistant.Appearance)
	profile.AgentID = strings.TrimSpace(settings.Company.Assistant.AgentID)
	profile.Title = "董事长助理"
	profile.Enabled = true
	profile.Generated = true
	profile.Appearance = selectedAppearance
	settings, err = s.store.UpdateSettings(r.Context(), func(settings domain.Settings) (domain.Settings, error) {
		if settings.Company.Assistant.Generated {
			return settings, nil
		}
		settings.Company.Assistant = profile
		return settings, nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	conversation, err := s.ensureAssistantConversation(r.Context(), settings.Company.Assistant, workspacePath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	settings, err = s.clearStoredAssistantPersonality(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"settings":     settings.Company,
		"conversation": conversation,
	})
}

func resolveOfficeWorkspacePath(rawPath string) (string, error) {
	path := strings.TrimSpace(rawPath)
	if path == "" {
		return "", fmt.Errorf("请选择董事长办公室的工作路径")
	}
	workspace, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("工作路径无法解析")
	}
	info, err := os.Stat(workspace)
	if err != nil {
		return "", fmt.Errorf("工作路径不存在或无法访问")
	}
	if !info.IsDir() {
		return "", fmt.Errorf("工作路径必须是文件夹")
	}
	return workspace, nil
}

func (s *Server) handleAgentSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings.Agents})
}

func (s *Server) handleDefaultAgentSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"settings": domain.AgentSettings{Items: resources.BuiltInAgentConfigs()}})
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
		if !isNumericID(item.ID) {
			writeError(w, http.StatusBadRequest, fmt.Errorf("岗位编号必须是纯数字: %s", item.ID))
			return
		}
		if seen[item.ID] {
			writeError(w, http.StatusBadRequest, fmt.Errorf("duplicate Agent id: %s", item.ID))
			return
		}
		seen[item.ID] = true
		if !item.BuiltIn {
			item.PromptSources = []domain.PromptSource{{Path: "AGENTS.md", Enabled: true}}
		}
		item.Toolbox = roletools.EditableToolbox(item.Toolbox, domain.EmployeeRoleEmployee)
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

func isNumericID(value string) bool {
	if value == "" {
		return false
	}
	for _, ch := range value {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}

func (s *Server) handleTeamSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings.Teams})
}

func (s *Server) handleDefaultTeamSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"settings": domain.TeamSettings{Items: resources.BuiltInTeamConfigs()}})
}

func (s *Server) handleSaveTeamSettings(w http.ResponseWriter, r *http.Request) {
	var req domain.TeamSettings
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(req.DefaultTeamTemplateID) == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("default team template id is required"))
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
	teamVisibilityDefaults := map[string]*bool{}
	for _, team := range currentSettings.Teams.Items {
		teamVisibilityDefaults[team.ID] = team.UserVisible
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
		item.LeaderAgentType = strings.TrimSpace(item.LeaderAgentType)
		item.CollaborationProtocol = strings.TrimSpace(item.CollaborationProtocol)
		if item.UserVisible == nil {
			item.UserVisible = teamVisibilityDefaults[item.ID]
		}
		if item.ID == "" || item.Name == "" {
			writeError(w, http.StatusBadRequest, fmt.Errorf("Team id and name are required"))
			return
		}
		if seen[item.ID] {
			writeError(w, http.StatusBadRequest, fmt.Errorf("duplicate Team id: %s", item.ID))
			return
		}
		seen[item.ID] = true
		if item.ID == req.DefaultTeamTemplateID {
			if !domain.TeamUserVisible(*item) {
				writeError(w, http.StatusBadRequest, fmt.Errorf("default team template must be user visible: %s", req.DefaultTeamTemplateID))
				return
			}
			hasDefault = true
			item.Enabled = true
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
			if agentType == item.LeaderAgentType {
				hasEntry = true
			}
		}
		if !hasEntry {
			writeError(w, http.StatusBadRequest, fmt.Errorf("Team leader Agent type is not recruitable: %s", item.LeaderAgentType))
			return
		}
	}
	if !hasDefault {
		writeError(w, http.StatusBadRequest, fmt.Errorf("default team template not found: %s", req.DefaultTeamTemplateID))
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
	var items []toolOptionPayload
	pluginToolNames := map[string]bool{}
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	for _, installation := range settings.Plugins.Installations {
		for _, name := range installation.MCPToolNames {
			pluginToolNames[strings.TrimSpace(name)] = true
		}
	}
	groupsByID := map[string]toolcatalog.ToolGroup{}
	for _, group := range toolcatalog.Groups() {
		groupsByID[group.ID] = group
	}
	if s.runtime != nil && s.runtime.Tools != nil {
		specs := s.runtime.Tools.List()
		sort.Slice(specs, func(i, j int) bool {
			return specs[i].Name < specs[j].Name
		})
		for _, spec := range specs {
			if spec.Source == tools.ToolSourceMCP {
				continue
			}
			if pluginToolNames[spec.Name] {
				continue
			}
			items = append(items, toolOptionFromSpec(spec, groupsByID, settings.Company.LongMemory.Enabled))
		}
	} else {
		specs := tools.NewStaticRegistry(tools.Builtins()...).List()
		sort.Slice(specs, func(i, j int) bool {
			return specs[i].Name < specs[j].Name
		})
		for _, spec := range specs {
			items = append(items, toolOptionFromSpec(spec, groupsByID, settings.Company.LongMemory.Enabled))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tools": items})
}

func toolOptionFromSpec(spec tools.Spec, groupsByID map[string]toolcatalog.ToolGroup, longMemoryEnabled bool) toolOptionPayload {
	meta := toolcatalog.Meta(spec.Name)
	group := groupsByID[meta.GroupID]
	displayName := strings.TrimSpace(meta.DisplayName)
	if displayName == "" {
		displayName = spec.Name
	}
	description := strings.TrimSpace(meta.Description)
	if description == "" {
		description = spec.Description
	}
	payload := toolOptionPayload{
		Name:             spec.Name,
		DisplayName:      displayName,
		Description:      description,
		PermissionMode:   string(spec.PermissionMode),
		GroupID:          meta.GroupID,
		GroupName:        group.Name,
		GroupDescription: group.Description,
		Available:        true,
	}
	if meta.GroupID == "memory" && !longMemoryEnabled {
		payload.Available = false
		payload.UnavailableReason = "长期记忆未开启"
	}
	if policy, ok := roletools.Lookup(spec.Name); ok {
		payload.SystemManaged = true
		payload.RequiredRoles = policy.RequiredRoles
		payload.AllowedRoles = policy.AllowedRoles
	}
	return payload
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
	if requestUsesOpenAICodex(providerName, model, defaultModel, req.Providers) {
		allowed, validateErr := s.openAICodexAllowedModels(r.Context())
		if validateErr != nil {
			writeError(w, http.StatusBadRequest, validateErr)
			return
		}
		if validateErr = validateOpenAICodexModels(providerName, model, models, defaultModel, req.Providers, allowed); validateErr != nil {
			writeError(w, http.StatusBadRequest, validateErr)
			return
		}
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
		modelTypes := providerModelTypes(baseProviders, providerName)
		if modelTypes == nil && previousProviderName != providerName {
			modelTypes = providerModelTypes(baseProviders, previousProviderName)
		}
		authType := providerAuthType(baseProviders, providerName)
		if providerName == openaicodex.ProviderName {
			authType = openaicodex.AuthType
			baseURL = "https://chatgpt.com/backend-api"
			apiKey = ""
		}
		settings.Model.Providers = mergeProvider(baseProviders, previousProviderName, domain.ProviderSettings{
			Name:             providerName,
			AuthType:         authType,
			BaseURL:          baseURL,
			APIKey:           apiKey,
			Models:           models,
			ModelTypes:       modelTypes,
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

func requestUsesOpenAICodex(providerName, model, defaultModel string, providers []domain.ProviderSettings) bool {
	if providerName == openaicodex.ProviderName && strings.TrimSpace(model) != "" {
		return true
	}
	defaultProvider, _ := splitDefaultModel(defaultModel)
	if defaultProvider == openaicodex.ProviderName {
		return true
	}
	for _, provider := range providers {
		if strings.TrimSpace(provider.Name) == openaicodex.ProviderName && provider.Enabled && len(cleanStringList(provider.Models)) > 0 {
			return true
		}
	}
	return false
}

func (s *Server) openAICodexAllowedModels(ctx context.Context) (map[string]bool, error) {
	if s.openAICodex == nil {
		return nil, fmt.Errorf("当前环境无法使用 ChatGPT 订阅模型")
	}
	status := s.openAICodex.Status(ctx)
	if !status.Authenticated {
		if status.Error != "" {
			return nil, errors.New(status.Error)
		}
		return nil, fmt.Errorf("请先登录 ChatGPT，再保存 Codex 模型")
	}
	models, _ := s.openAICodex.Models(ctx)
	allowed := make(map[string]bool, len(models))
	for _, item := range models {
		if id := strings.TrimSpace(item.ID); id != "" {
			allowed[id] = true
		}
	}
	if len(allowed) == 0 {
		return nil, fmt.Errorf("当前没有可用的 Codex 模型")
	}
	return allowed, nil
}

func validateOpenAICodexModels(providerName, model string, models []string, defaultModel string, providers []domain.ProviderSettings, allowed map[string]bool) error {
	validate := func(value string) error {
		value = strings.TrimSpace(value)
		if value != "" && !allowed[value] {
			return fmt.Errorf("Codex 模型 %s 不在当前账号的可用目录中", value)
		}
		return nil
	}
	if providerName == openaicodex.ProviderName {
		if err := validate(model); err != nil {
			return err
		}
		for _, item := range models {
			if err := validate(item); err != nil {
				return err
			}
		}
	}
	defaultProvider, defaultName := splitDefaultModel(defaultModel)
	if defaultProvider == openaicodex.ProviderName {
		if err := validate(defaultName); err != nil {
			return err
		}
	}
	for _, provider := range providers {
		if strings.TrimSpace(provider.Name) != openaicodex.ProviderName {
			continue
		}
		for _, item := range provider.Models {
			if err := validate(item); err != nil {
				return err
			}
		}
	}
	return nil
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
		provider.AuthType = strings.TrimSpace(provider.AuthType)
		if provider.Name == openaicodex.ProviderName {
			provider.AuthType = openaicodex.AuthType
			provider.BaseURL = "https://chatgpt.com/backend-api"
			provider.APIKey = ""
			provider.APIKeyConfigured = false
		}
		provider.Models = cleanStringList(provider.Models)
		cleanedModelTypes := make(map[string]domain.ModelType, len(provider.ModelTypes))
		for _, model := range provider.Models {
			if modelType, ok := provider.ModelTypes[model]; ok {
				cleanedModelTypes[model] = domain.NormalizeModelType(modelType)
			}
		}
		if len(cleanedModelTypes) == 0 {
			provider.ModelTypes = nil
		} else {
			provider.ModelTypes = cleanedModelTypes
		}
		provider.APIKeyConfigured = provider.APIKeyConfigured || provider.APIKey != ""
		out = append(out, provider)
	}
	return out
}

func providerModelTypes(providers []domain.ProviderSettings, providerName string) map[string]domain.ModelType {
	for _, provider := range providers {
		if provider.Name == providerName {
			return cloneModelTypes(provider.ModelTypes)
		}
	}
	return nil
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

func (s *Server) generateAssistantProfile(ctx context.Context, settings domain.Settings) (domain.AssistantProfile, error) {
	ctx = observability.WithPurpose(ctx, "assistant_profile")
	if s.runtime == nil || s.runtime.LLM == nil {
		return domain.AssistantProfile{}, fmt.Errorf("missing model runtime")
	}
	request := llm.Request{
		Model:           settings.Model.DefaultModel,
		ReasoningEffort: settings.Model.DefaultReasoningEffort,
		Messages: []domain.Message{
			{
				ID:        "assistant-profile-system",
				Role:      domain.RoleSystem,
				Content:   []domain.ContentBlock{{Type: domain.ContentText, Text: assistantProfileSystemPrompt()}},
				CreatedAt: time.Now().UTC(),
			},
			{
				ID:        "assistant-profile-user",
				Role:      domain.RoleUser,
				Content:   []domain.ContentBlock{{Type: domain.ContentText, Text: assistantProfileUserPrompt(settings.Company.Owner)}},
				CreatedAt: time.Now().UTC(),
			},
		},
	}
	stream, err := s.runtime.LLM.Stream(ctx, request)
	if err != nil {
		return domain.AssistantProfile{}, err
	}
	defer stream.Close()
	var builder strings.Builder
	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			return domain.AssistantProfile{}, err
		}
		if chunk.Type == llm.ChunkText {
			builder.WriteString(chunk.Text)
		}
		if chunk.Type == llm.ChunkDone {
			break
		}
	}
	profile, err := parseAssistantProfileJSON(builder.String())
	if err != nil {
		return domain.AssistantProfile{}, err
	}
	if strings.TrimSpace(profile.Name) == "" {
		return domain.AssistantProfile{}, fmt.Errorf("assistant name is required")
	}
	if profile.Age < 18 || profile.Age > 65 {
		return domain.AssistantProfile{}, fmt.Errorf("assistant age out of range")
	}
	if strings.TrimSpace(profile.Personality.Summary) == "" {
		return domain.AssistantProfile{}, fmt.Errorf("assistant personality summary is required")
	}
	profile.Appearance = domain.NormalizeExecutiveAssistantAppearance(profile.Appearance)
	profile.Raw = map[string]interface{}{"generatedText": builder.String()}
	return profile, nil
}

func assistantProfileSystemPrompt() string {
	return strings.Join([]string{
		"你要为一个公司经营游戏生成一个董事长助理角色档案。",
		"必须只输出 JSON，不要 Markdown，不要代码块，不要解释。",
		"硬性规则：职位必须是董事长助理；角色只能提醒董事长、整理状态、向团队 leader 传话、接收 leader 汇报。",
		"她不能创建团队、修改团队配置、配置模型、招聘员工或替董事长做最终决策。",
		"性格要随机、有趣、有明显差异，但工作可靠、边界清晰。",
		"JSON 字段：name:string, age:number, appearance:string, personality:{summary:string, traits:string[], speakingStyle:string, workStyle:string, quirks:string[], boundaries:string[]}",
	}, "\n")
}

func assistantProfileUserPrompt(owner domain.OwnerProfile) string {
	ownerName := strings.TrimSpace(owner.Name)
	if ownerName == "" {
		ownerName = "董事长"
	}
	ownerTitle := strings.TrimSpace(owner.Title)
	if ownerTitle == "" {
		ownerTitle = "董事长"
	}
	return fmt.Sprintf("董事长称呼：%s\n董事长职位：%s\n请生成一位全新的董事长助理。appearance 必须从这些值里选择一个：%s。", ownerName, ownerTitle, strings.Join(domain.ExecutiveAssistantAppearances, ", "))
}

func parseAssistantProfileJSON(text string) (domain.AssistantProfile, error) {
	cleaned := strings.TrimSpace(text)
	cleaned = strings.TrimPrefix(cleaned, "```json")
	cleaned = strings.TrimPrefix(cleaned, "```")
	cleaned = strings.TrimSuffix(cleaned, "```")
	start := strings.Index(cleaned, "{")
	end := strings.LastIndex(cleaned, "}")
	if start < 0 || end < start {
		return domain.AssistantProfile{}, fmt.Errorf("assistant profile json not found")
	}
	cleaned = cleaned[start : end+1]
	var profile domain.AssistantProfile
	if err := json.Unmarshal([]byte(cleaned), &profile); err != nil {
		return domain.AssistantProfile{}, err
	}
	return profile, nil
}

func fallbackAssistantProfile() domain.AssistantProfile {
	return domain.AssistantProfile{
		Name:       "林知夏",
		Title:      "董事长助理",
		Age:        27,
		Appearance: domain.ExecutiveAssistantAppearance,
		Personality: domain.AssistantPersonality{
			Summary:       "冷静专业，偶尔用轻微吐槽提醒董事长别拖延。",
			Traits:        []string{"细致", "克制", "可靠"},
			SpeakingStyle: "先给结论，再列下一步。",
			WorkStyle:     "习惯整理待办、风险和需要董事长拍板的事项。",
			Quirks:        []string{"会把复杂事项压缩成短清单"},
			Boundaries:    []string{"不会替董事长创建团队", "不会直接修改模型配置", "不会替董事长做最终决策"},
		},
		Enabled:   true,
		Generated: true,
	}
}

func (s *Server) ensureAssistantConversation(ctx context.Context, assistant domain.AssistantProfile, workspacePath string) (domain.Conversation, error) {
	conversations, err := s.store.ListConversations(ctx)
	if err != nil {
		return domain.Conversation{}, err
	}
	assistantID := strings.TrimSpace(assistant.AgentID)
	if assistantID == "" {
		assistantID, err = s.resolveAssistantPositionID(ctx, assistant)
		if err != nil {
			return domain.Conversation{}, err
		}
	}
	for _, conversation := range conversations {
		if conversation.Kind != domain.ConversationKindCompany {
			continue
		}
		for _, participant := range conversation.Participants {
			if participant.ID == assistantID || participant.Type == assistantID {
				if err := s.saveGeneratedAssistantPersonality(ctx, conversation, assistant.Personality); err != nil {
					return domain.Conversation{}, err
				}
				return conversation, nil
			}
		}
	}
	workspacePath = strings.TrimSpace(workspacePath)
	now := time.Now().UTC()
	name := strings.TrimSpace(assistant.Name)
	if name == "" {
		name = "董事长助理"
	}
	manager := teammanager.New(s.store)
	teamConfig, err := manager.Resolve(ctx, companyOfficeTeamID)
	if err != nil {
		return domain.Conversation{}, fmt.Errorf("董事长办公室团队模板不可用: %w", err)
	}
	conversationTeam, err := manager.ConversationTeamFromConfig(ctx, teamConfig)
	if err != nil {
		return domain.Conversation{}, err
	}
	participants, err := manager.InitialParticipants(ctx, conversationTeam, now)
	if err != nil {
		return domain.Conversation{}, err
	}
	if len(participants) != 1 || participants[0].Type != assistantID {
		return domain.Conversation{}, fmt.Errorf("董事长办公室团队模板必须只包含董事长助理岗位")
	}
	participants[0].Name = name
	participants[0].Title = assistant.Title
	participants[0].Description = assistant.Title
	participants[0].Appearance = domain.NormalizeExecutiveAssistantAppearance(assistant.Appearance)
	participants[0].Gender = domain.EmployeeGenderFromAppearance(participants[0].Appearance)
	participants[0].JoinedAt = now
	conversation := domain.Conversation{
		ID:            domain.NewID("conv"),
		Kind:          domain.ConversationKindCompany,
		Title:         conversationTeam.Name,
		ThreadID:      domain.NewID("thread"),
		WorkspacePath: workspacePath,
		Team:          conversationTeam,
		Participants:  participants,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	conversation, err = groups.AssignConversationGroupID(ctx, s.store, conversation)
	if err != nil {
		return domain.Conversation{}, err
	}
	conversation, err = teams.AssignTeamID(ctx, s.store, conversation)
	if err != nil {
		return domain.Conversation{}, err
	}
	conversation, err = employees.BindConversationParticipants(ctx, s.store, conversation, now)
	if err != nil {
		return domain.Conversation{}, err
	}
	if err := s.saveGeneratedAssistantPersonality(ctx, conversation, assistant.Personality); err != nil {
		return domain.Conversation{}, err
	}
	if err := s.store.CreateConversation(ctx, conversation); err != nil {
		return domain.Conversation{}, err
	}
	return conversation, nil
}

func (s *Server) clearStoredAssistantPersonality(ctx context.Context) (domain.Settings, error) {
	return s.store.UpdateSettings(ctx, func(settings domain.Settings) (domain.Settings, error) {
		settings.Company.Assistant.Personality = domain.AssistantPersonality{}
		return settings, nil
	})
}

func (s *Server) saveGeneratedAssistantPersonality(ctx context.Context, conversation domain.Conversation, personality domain.AssistantPersonality) error {
	description := domain.AssistantPersonalityDescription(personality)
	if description == "" {
		return nil
	}
	for _, participant := range conversation.Participants {
		if participant.Role != domain.EmployeeRoleExecutiveAssistant || strings.TrimSpace(participant.EmployeeID) == "" {
			continue
		}
		employee, err := s.store.GetEmployee(ctx, domain.ID(participant.EmployeeID))
		if err != nil {
			return fmt.Errorf("读取董事长助理员工档案失败: %w", err)
		}
		employee.Personality = description
		employee.UpdatedAt = time.Now().UTC()
		if err := s.store.UpdateEmployee(ctx, employee); err != nil {
			return fmt.Errorf("保存董事长助理性格失败: %w", err)
		}
		return nil
	}
	return fmt.Errorf("董事长助理缺少员工档案")
}

func (s *Server) resolveAssistantPositionID(ctx context.Context, assistant domain.AssistantProfile) (string, error) {
	settings, err := s.store.GetSettings(ctx)
	if err != nil {
		return "", err
	}
	title := strings.TrimSpace(assistant.Title)
	if title == "" {
		title = "董事长助理"
	}
	for _, item := range settings.Agents.Items {
		if item.Enabled && strings.TrimSpace(item.Name) == title {
			return item.ID, nil
		}
	}
	return "", fmt.Errorf("请先创建并启用“%s”岗位", title)
}

func (s *Server) handleCompatProxySettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings.Proxy})
}

func (s *Server) handleWebSearchSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": webSearchSettingsPayload(settings.WebSearch)})
}

func (s *Server) handleSaveWebSearchSettings(w http.ResponseWriter, r *http.Request) {
	var req saveWebSearchSettingsRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	nextProvider := strings.ToLower(strings.TrimSpace(req.Provider))
	if nextProvider == "" {
		nextProvider = domain.DefaultSettings().WebSearch.Provider
	}
	if !supportedWebSearchProvider(nextProvider) {
		writeError(w, http.StatusBadRequest, fmt.Errorf("暂不支持该搜索服务"))
		return
	}
	settings, err := s.store.UpdateSettings(r.Context(), func(settings domain.Settings) (domain.Settings, error) {
		next := domain.WebSearchSettings{
			Provider:   nextProvider,
			MaxResults: req.MaxResults,
			Providers:  make(map[string]domain.WebSearchProviderSettings, 2),
		}
		for _, providerID := range []string{"tavily", "brave"} {
			current := settings.WebSearch.Providers[providerID]
			requested, supplied := req.Providers[providerID]
			if supplied {
				if apiKey := strings.TrimSpace(requested.APIKey); apiKey != "" {
					current.APIKey = apiKey
				}
				if providerID == "tavily" {
					current.SearchDepth = strings.ToLower(strings.TrimSpace(requested.SearchDepth))
				}
			}
			next.Providers[providerID] = current
		}
		settings.WebSearch = next
		return settings, nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": webSearchSettingsPayload(settings.WebSearch)})
}

func (s *Server) handleTestWebSearchSettings(w http.ResponseWriter, r *http.Request) {
	var req testWebSearchSettingsRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	candidate := settings.WebSearch
	providerID := strings.ToLower(strings.TrimSpace(req.Provider))
	if providerID == "" {
		providerID = candidate.Provider
	}
	if !supportedWebSearchProvider(providerID) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "暂不支持该搜索服务"})
		return
	}
	candidate.Provider = providerID
	providerConfig := candidate.Providers[providerID]
	if apiKey := strings.TrimSpace(req.APIKey); apiKey != "" {
		providerConfig.APIKey = apiKey
	}
	if searchDepth := strings.ToLower(strings.TrimSpace(req.SearchDepth)); searchDepth != "" {
		providerConfig.SearchDepth = searchDepth
	}
	candidate.Providers[providerID] = providerConfig
	provider, err := websearch.NewProvider(candidate, settings.Proxy)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": websearch.UserMessage(err)})
		return
	}
	results, err := provider.Search(r.Context(), websearch.Request{Query: "OpenAI", MaxResults: 1, SearchDepth: providerConfig.SearchDepth})
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": websearch.UserMessage(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "resultCount": len(results)})
}

func (s *Server) handleRevealWebSearchAPIKey(w http.ResponseWriter, r *http.Request) {
	if !localSettingsOrigin(r.Header.Get("Origin")) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "只能在本机应用中查看搜索密钥"})
		return
	}
	var req revealWebSearchAPIKeyRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	providerID := strings.ToLower(strings.TrimSpace(req.Provider))
	if !supportedWebSearchProvider(providerID) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "暂不支持该搜索服务"})
		return
	}
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"apiKey": settings.WebSearch.Providers[providerID].APIKey})
}

func localSettingsOrigin(origin string) bool {
	origin = strings.TrimSpace(origin)
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil {
		return false
	}
	switch strings.ToLower(parsed.Hostname()) {
	case "localhost", "127.0.0.1", "::1":
		return parsed.Scheme == "http" || parsed.Scheme == "https"
	default:
		return false
	}
}

func webSearchSettingsPayload(settings domain.WebSearchSettings) map[string]any {
	providers := make(map[string]any, 2)
	for _, providerID := range []string{"tavily", "brave"} {
		config := settings.Providers[providerID]
		payload := map[string]any{
			"apiKeyConfigured": config.APIKeyConfigured || strings.TrimSpace(config.APIKey) != "",
		}
		if providerID == "tavily" {
			payload["searchDepth"] = config.SearchDepth
		}
		providers[providerID] = payload
	}
	return map[string]any{
		"provider":   settings.Provider,
		"maxResults": settings.MaxResults,
		"providers":  providers,
	}
}

func supportedWebSearchProvider(provider string) bool {
	return provider == "tavily" || provider == "brave"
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

func providerAuthType(providers []domain.ProviderSettings, providerName string) string {
	for _, provider := range providers {
		if provider.Name == providerName {
			return strings.TrimSpace(provider.AuthType)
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
