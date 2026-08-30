package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"nocode_go/internal/domain"
	"nocode_go/internal/modelcatalog"
	"nocode_go/internal/roletools"
)

const (
	maxCustomAppearanceImageSize = 2 * 1024 * 1024
	maxEmployeePersonalityLength = 500
)

func (s *Server) handleListEmployees(w http.ResponseWriter, r *http.Request) {
	employees, err := s.store.ListEmployees(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	sort.Slice(employees, func(i, j int) bool {
		if employees[i].TeamName == employees[j].TeamName {
			return employees[i].Name < employees[j].Name
		}
		return employees[i].TeamName < employees[j].TeamName
	})
	items := make([]map[string]any, 0, len(employees))
	for _, employee := range employees {
		items = append(items, employeePayload(employee, settings.Plugins))
	}
	writeJSON(w, http.StatusOK, map[string]any{"employees": items})
}

func employeePayload(employee domain.Employee, pluginSettings domain.PluginSettings) map[string]any {
	var modelName string
	var reasoningEffort string
	var toolbox *domain.AgentToolboxConfig
	configuredToolbox := domain.AgentToolboxConfig{}
	if employee.RuntimeConfig != nil {
		modelName = employee.RuntimeConfig.ModelName
		reasoningEffort = employee.RuntimeConfig.ReasoningEffort
		cloned := employee.RuntimeConfig.Toolbox
		toolbox = &cloned
		configuredToolbox = cloned
	}
	configuredToolbox = domain.ApplyPluginCapabilities(configuredToolbox, pluginSettings)
	effectiveToolbox := roletools.EffectiveToolbox(configuredToolbox, employee.Role)
	return map[string]any{
		"id":                    employee.ID,
		"sourceTemplateId":      employee.AgentType,
		"runtimeConfig":         employee.RuntimeConfig,
		"participantId":         employee.ParticipantID,
		"conversationId":        employee.ConversationID,
		"workspacePath":         employee.WorkspacePath,
		"teamId":                employee.TeamID,
		"teamName":              employee.TeamName,
		"name":                  employee.Name,
		"title":                 employee.Title,
		"role":                  employee.Role,
		"status":                employee.Status,
		"appearance":            employee.Appearance,
		"customAppearanceImage": employee.CustomAppearanceImage,
		"gender":                employee.Gender,
		"personality":           employee.Personality,
		"modelName":             modelName,
		"reasoningEffort":       reasoningEffort,
		"toolboxOverride":       toolbox,
		"effectiveToolbox":      effectiveToolbox,
		"lockedToolNames":       roletools.LockedToolNames(employee.Role),
		"description":           employee.Description,
		"createdAt":             employee.CreatedAt,
		"updatedAt":             employee.UpdatedAt,
	}
}

func (s *Server) handleEmployeeAction(w http.ResponseWriter, r *http.Request) {
	prefix := "/api/employees/"
	if strings.HasPrefix(r.URL.Path, "/v1/employees/") {
		prefix = "/v1/employees/"
	}
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, prefix), "/")
	parts := strings.Split(rest, "/")
	if len(parts) == 0 || parts[0] == "" || len(parts) > 4 {
		http.NotFound(w, r)
		return
	}
	id, err := url.PathUnescape(parts[0])
	if err != nil || strings.TrimSpace(id) == "" {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet:
		http.NotFound(w, r)
	case http.MethodPatch:
		if len(parts) != 1 {
			http.NotFound(w, r)
			return
		}
		s.handleUpdateEmployeeModel(w, r, domain.ID(id))
	case http.MethodDelete:
		if len(parts) != 1 {
			http.NotFound(w, r)
			return
		}
		s.handleFireEmployee(w, r, domain.ID(id))
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handleUpdateEmployeeModel(w http.ResponseWriter, r *http.Request, id domain.ID) {
	var req updateEmployeeModelRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	employee, err := s.store.GetEmployee(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	now := time.Now().UTC()
	previousName := strings.TrimSpace(employee.Name)
	nameChanged := false
	previousGender := domain.NormalizeEmployeeGender(employee.Gender)
	genderChanged := false
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			writeError(w, http.StatusBadRequest, fmt.Errorf("请输入有效的员工姓名"))
			return
		}
		nameChanged = previousName != name
		employee.Name = name
	}
	if req.ModelName != nil || req.ReasoningEffort != nil {
		if employee.RuntimeConfig == nil {
			writeError(w, http.StatusConflict, fmt.Errorf("员工运行配置缺失，请先完成数据升级"))
			return
		}
		nextModelName := employee.RuntimeConfig.ModelName
		nextReasoningEffort := employee.RuntimeConfig.ReasoningEffort
		if req.ModelName != nil {
			nextModelName = strings.TrimSpace(*req.ModelName)
		}
		effectiveModel := employeeEffectiveModelName(settings.Model, nextModelName)
		if req.ReasoningEffort != nil {
			rawEffort := strings.TrimSpace(*req.ReasoningEffort)
			effort := normalizeEmployeeReasoningEffort(rawEffort)
			if rawEffort != "" && effort == "" {
				writeError(w, http.StatusBadRequest, fmt.Errorf("思考强度仅支持低、中、高、很高或继承默认"))
				return
			}
			if effort != "" && !modelcatalog.SupportsReasoningEffort(effectiveModel) {
				writeError(w, http.StatusBadRequest, fmt.Errorf("当前模型不支持配置思考强度，请选择继承默认"))
				return
			}
			nextReasoningEffort = effort
		} else if req.ModelName != nil && !modelcatalog.SupportsReasoningEffort(effectiveModel) {
			// 切换到不支持的模型时清除旧覆盖，避免下一次请求携带不兼容参数。
			nextReasoningEffort = ""
		}
		employee.RuntimeConfig.ModelName = nextModelName
		employee.RuntimeConfig.ReasoningEffort = nextReasoningEffort
	}
	if req.Gender != nil {
		gender := domain.NormalizeEmployeeGender(*req.Gender)
		if gender == "" {
			writeError(w, http.StatusBadRequest, fmt.Errorf("请选择有效的员工性别"))
			return
		}
		options := domain.EmployeeAppearanceOptionsForGender(employee.Role, employee.AgentType, gender)
		if len(options) == 0 {
			writeError(w, http.StatusBadRequest, fmt.Errorf("当前岗位没有可用的对应性别形象"))
			return
		}
		genderChanged = previousGender != gender
		employee.Gender = gender
		if !employeeAppearanceAllowed(employee.Role, employee.AgentType, employee.Gender, employee.Appearance) {
			employee.Appearance = options[0]
		}
	}
	if req.Personality != nil {
		personality, err := normalizeEmployeePersonality(*req.Personality)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		employee.Personality = personality
	}
	if req.Appearance != nil {
		appearance := strings.TrimSpace(*req.Appearance)
		gender := domain.NormalizeEmployeeGender(employee.Gender)
		if gender == "" {
			gender = domain.EmployeeGenderFromAppearance(appearance)
		}
		if !employeeAppearanceAllowed(employee.Role, employee.AgentType, gender, appearance) {
			writeError(w, http.StatusBadRequest, fmt.Errorf("请选择同性别的员工形象"))
			return
		}
		employee.Gender = gender
		employee.Appearance = appearance
		employee.CustomAppearanceImage = ""
	}
	if req.CustomAppearanceImage != nil {
		image := strings.TrimSpace(*req.CustomAppearanceImage)
		if image != "" {
			if err := validateCustomAppearanceImage(image); err != nil {
				writeError(w, http.StatusBadRequest, err)
				return
			}
		}
		employee.CustomAppearanceImage = image
	}
	if (req.Name != nil || req.Appearance != nil || req.CustomAppearanceImage != nil || req.Gender != nil) && employee.ConversationID != "" && strings.TrimSpace(employee.ParticipantID) != "" {
		if err := s.store.UpdateConversationParticipants(r.Context(), employee.ConversationID, func(conversation domain.Conversation) (domain.Conversation, error) {
			for index := range conversation.Participants {
				participant := &conversation.Participants[index]
				if participant.ID == employee.ParticipantID || participant.EmployeeID == string(employee.ID) {
					participant.Name = employee.Name
					participant.Appearance = employee.Appearance
					participant.CustomAppearanceImage = employee.CustomAppearanceImage
					participant.Gender = employee.Gender
				}
			}
			conversation.UpdatedAt = now
			return conversation, nil
		}); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	}
	if req.UseDefaultToolbox != nil && *req.UseDefaultToolbox {
		writeError(w, http.StatusBadRequest, fmt.Errorf("员工入职后使用独立能力配置，不能恢复为岗位模板"))
		return
	} else if req.ToolboxOverride != nil {
		if employee.RuntimeConfig == nil {
			writeError(w, http.StatusConflict, fmt.Errorf("员工运行配置缺失，请先完成数据升级"))
			return
		}
		toolbox := roletools.EditableToolbox(normalizeEmployeeToolboxOverride(*req.ToolboxOverride), employee.Role)
		employee.RuntimeConfig.Toolbox = toolbox
	}
	employee.UpdatedAt = now
	if err := s.store.UpdateEmployee(r.Context(), employee); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if nameChanged && employee.ConversationID != "" && strings.TrimSpace(employee.ParticipantID) != "" {
		if err := s.enqueueEmployeeNameChangeNotice(r.Context(), employee, now); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	}
	if genderChanged && employee.ConversationID != "" && strings.TrimSpace(employee.ParticipantID) != "" {
		if err := s.enqueueEmployeeGenderChangeNotice(r.Context(), employee, now); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"employee": employeePayload(employee, settings.Plugins)})
}

func employeeEffectiveModelName(settings domain.ModelSettings, employeeModel string) string {
	if model := strings.TrimSpace(employeeModel); model != "" {
		return model
	}
	if model := strings.TrimSpace(settings.DefaultModel); model != "" {
		return model
	}
	providerName := strings.TrimSpace(settings.ProviderName)
	modelID := strings.TrimSpace(settings.Model)
	if providerName == "" || modelID == "" {
		return ""
	}
	return providerName + "/" + modelID
}

func normalizeEmployeeReasoningEffort(value string) string {
	switch strings.TrimSpace(value) {
	case "low", "medium", "high", "xhigh":
		return strings.TrimSpace(value)
	default:
		return ""
	}
}

func normalizeEmployeePersonality(value string) (string, error) {
	value = strings.TrimSpace(value)
	if utf8.RuneCountInString(value) > maxEmployeePersonalityLength {
		return "", fmt.Errorf("性格描述不能超过 %d 个字", maxEmployeePersonalityLength)
	}
	return value, nil
}

func (s *Server) enqueueEmployeeNameChangeNotice(ctx context.Context, employee domain.Employee, now time.Time) error {
	name := strings.TrimSpace(employee.Name)
	if name == "" {
		return nil
	}
	return s.store.EnqueueAgentInboxMessage(ctx, domain.AgentInboxMessage{
		ConversationID: employee.ConversationID,
		AgentID:        employee.ParticipantID,
		EmployeeID:     employee.ID,
		Role:           domain.RoleSystem,
		Content:        fmt.Sprintf("<system message> 你的姓名已经更改为“%s”。", name),
		Source:         domain.AgentInboxSourceProfileChange,
		Mode:           domain.AgentInboxModeSteer,
		AvailableAt:    now,
		CreatedAt:      now,
		Metadata: map[string]any{
			"field":      "name",
			"employeeId": string(employee.ID),
			"name":       name,
		},
	})
}

func (s *Server) enqueueEmployeeGenderChangeNotice(ctx context.Context, employee domain.Employee, now time.Time) error {
	label := domain.EmployeeGenderLabel(employee.Gender)
	if label == "" {
		return nil
	}
	return s.store.EnqueueAgentInboxMessage(ctx, domain.AgentInboxMessage{
		ConversationID: employee.ConversationID,
		AgentID:        employee.ParticipantID,
		EmployeeID:     employee.ID,
		Role:           domain.RoleSystem,
		Content:        fmt.Sprintf("<system message> 你的性别已经更改为“%s”。", label),
		Source:         domain.AgentInboxSourceProfileChange,
		Mode:           domain.AgentInboxModeSteer,
		AvailableAt:    now,
		CreatedAt:      now,
		Metadata: map[string]any{
			"field":      "gender",
			"employeeId": string(employee.ID),
			"gender":     string(employee.Gender),
		},
	})
}

func normalizeEmployeeToolboxOverride(toolbox domain.AgentToolboxConfig) domain.AgentToolboxConfig {
	return domain.AgentToolboxConfig{
		ToolGroups:         uniqueTrimmedStrings(toolbox.ToolGroups),
		Tools:              uniqueTrimmedStrings(toolbox.Tools),
		DisabledTools:      uniqueTrimmedStrings(toolbox.DisabledTools),
		Skills:             uniqueTrimmedStrings(toolbox.Skills),
		DisabledMCPServers: uniqueTrimmedStrings(toolbox.DisabledMCPServers),
	}
}

func uniqueTrimmedStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func employeeAppearanceAllowed(role domain.EmployeeRole, agentType string, gender domain.EmployeeGender, appearance string) bool {
	if appearance == "" {
		return false
	}
	for _, option := range domain.EmployeeAppearanceOptionsForGender(role, agentType, gender) {
		if appearance == option {
			return true
		}
	}
	return false
}

func validateCustomAppearanceImage(value string) error {
	if len(value) > maxCustomAppearanceImageSize {
		return fmt.Errorf("自定义形象图片不能超过 2MB")
	}
	if !strings.HasPrefix(value, "data:image/") || !strings.Contains(value, ";base64,") {
		return fmt.Errorf("请选择有效的图片文件")
	}
	return nil
}

func (s *Server) handleFireEmployee(w http.ResponseWriter, r *http.Request, id domain.ID) {
	employee, err := s.store.GetEmployee(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if protectedEmployeeRole(employee.Role) {
		writeError(w, http.StatusBadRequest, fmt.Errorf("%s不能被开除", employeeRoleName(employee.Role)))
		return
	}
	now := time.Now().UTC()
	employee.Status = domain.EmployeeStatusInactive
	employee.UpdatedAt = now
	if employee.ConversationID != "" && employee.ParticipantID != "" {
		err = s.store.UpdateConversationParticipants(r.Context(), employee.ConversationID, func(conversation domain.Conversation) (domain.Conversation, error) {
			next := conversation.Participants[:0]
			for _, participant := range conversation.Participants {
				if participant.ID == employee.ParticipantID || participant.EmployeeID == string(employee.ID) {
					continue
				}
				next = append(next, participant)
			}
			conversation.Participants = next
			conversation.UpdatedAt = now
			return conversation, nil
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	}
	if err := s.store.UpdateEmployee(r.Context(), employee); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if s.runtime != nil {
		s.runtime.DeleteSession(employee.ConversationID)
	}
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"employee": employeePayload(employee, settings.Plugins)})
}

func protectedEmployeeRole(role domain.EmployeeRole) bool {
	return role == domain.EmployeeRoleChairman ||
		role == domain.EmployeeRoleExecutiveAssistant ||
		role == domain.EmployeeRoleTeamLeader
}

func employeeRoleName(role domain.EmployeeRole) string {
	switch role {
	case domain.EmployeeRoleChairman:
		return "董事长"
	case domain.EmployeeRoleExecutiveAssistant:
		return "董事长助理"
	case domain.EmployeeRoleTeamLeader:
		return "团队负责人"
	default:
		return "该员工"
	}
}
