package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"nocode_go/internal/agentmanager"
	"nocode_go/internal/domain"
	"nocode_go/internal/employees"
	"nocode_go/internal/teammanager"
)

const (
	employeeCreationSourceTemplate = "template"
	employeeCreationSourceCustom   = "custom"
)

type createConversationEmployeeRequest struct {
	Source        string                        `json:"source"`
	TemplateID    string                        `json:"template_id"`
	Name          string                        `json:"name"`
	Gender        domain.EmployeeGender         `json:"gender"`
	Appearance    string                        `json:"appearance"`
	Title         string                        `json:"title"`
	Description   string                        `json:"description"`
	Personality   string                        `json:"personality"`
	RuntimeConfig *domain.EmployeeRuntimeConfig `json:"runtime_config"`
}

func (s *Server) handleConversationEmployeeDraft(w http.ResponseWriter, r *http.Request, conversationID domain.ID) {
	conversation, err := s.store.GetConversation(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusNotFound, fmt.Errorf("团队不存在"))
		return
	}
	if conversation.Kind == domain.ConversationKindCompany {
		writeError(w, http.StatusBadRequest, fmt.Errorf("董事长办公室不能添加普通员工"))
		return
	}
	templateID := strings.TrimSpace(r.URL.Query().Get("template_id"))
	config := customEmployeeDefaultConfig()
	if templateID != "" {
		loaded, err := agentmanager.New(s.store).FindEnabled(r.Context(), templateID)
		if err != nil || !domain.AgentRecruitableByTeamLeader(loaded) {
			writeError(w, http.StatusBadRequest, fmt.Errorf("所选岗位模版当前不可用"))
			return
		}
		config = loaded
	}
	participant := teammanager.NewParticipant(config, conversation.Participants, time.Now().UTC())
	role := domain.EmployeeRoleEmployee
	if len(conversation.Participants) == 0 {
		role = domain.EmployeeRoleTeamLeader
	}
	runtimeConfig := domain.RuntimeConfigFromAgentConfig(config)
	writeJSON(w, http.StatusOK, map[string]any{
		"draft": map[string]any{
			"name":          participant.Name,
			"gender":        participant.Gender,
			"appearance":    participant.Appearance,
			"title":         config.Name,
			"description":   config.Description,
			"personality":   "",
			"role":          role,
			"runtimeConfig": runtimeConfig,
		},
	})
}

func (s *Server) handleCreateConversationEmployee(w http.ResponseWriter, r *http.Request, conversationID domain.ID) {
	var req createConversationEmployeeRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	conversation, err := s.store.GetConversation(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusNotFound, fmt.Errorf("团队不存在"))
		return
	}
	if conversation.Kind == domain.ConversationKindCompany {
		writeError(w, http.StatusBadRequest, fmt.Errorf("董事长办公室不能添加普通员工"))
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请输入员工姓名"))
		return
	}
	gender := domain.NormalizeEmployeeGender(req.Gender)
	if gender == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请选择员工性别"))
		return
	}
	source := strings.TrimSpace(req.Source)
	var config domain.AgentConfig
	var sourceTemplateID string
	switch source {
	case employeeCreationSourceTemplate:
		sourceTemplateID = strings.TrimSpace(req.TemplateID)
		loaded, err := agentmanager.New(s.store).FindEnabled(r.Context(), sourceTemplateID)
		if err != nil || !domain.AgentRecruitableByTeamLeader(loaded) {
			writeError(w, http.StatusBadRequest, fmt.Errorf("所选岗位模版当前不可用"))
			return
		}
		config = loaded
	case employeeCreationSourceCustom:
		if req.RuntimeConfig == nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("请配置员工的模型、提示词和工具能力"))
			return
		}
		if strings.TrimSpace(req.RuntimeConfig.SystemPrompt) == "" {
			writeError(w, http.StatusBadRequest, fmt.Errorf("请输入员工系统提示词"))
			return
		}
		config = req.RuntimeConfig.AgentConfig(string(domain.NewID("custom")), strings.TrimSpace(req.Title), strings.TrimSpace(req.Description))
	default:
		writeError(w, http.StatusBadRequest, fmt.Errorf("请选择从岗位模版创建或自定义员工"))
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = strings.TrimSpace(config.Name)
	}
	if title == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请输入员工岗位"))
		return
	}
	personality, err := normalizeEmployeePersonality(req.Personality)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	role := domain.EmployeeRoleEmployee
	if len(conversation.Participants) == 0 {
		role = domain.EmployeeRoleTeamLeader
	}
	appearance := strings.TrimSpace(req.Appearance)
	options := domain.EmployeeAppearanceOptionsForGender(role, config.ID, gender)
	if appearance == "" && len(options) > 0 {
		appearance = options[0]
	}
	if !containsEmployeeAppearance(options, appearance) {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请选择与员工性别匹配的形象"))
		return
	}
	participant, employee, updated, err := employees.HireEmployee(r.Context(), s.store, conversationID, employees.HireInput{
		Config:           config,
		SourceTemplateID: sourceTemplateID,
		Name:             name,
		Title:            title,
		Description:      strings.TrimSpace(req.Description),
		Personality:      personality,
		Gender:           gender,
		Appearance:       appearance,
		Now:              time.Now().UTC(),
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.AddMessage(r.Context(), domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: conversationID,
		AgentID:        participant.ID,
		Role:           domain.RoleSystem,
		Content:        []domain.ContentBlock{{Type: domain.ContentText, Text: fmt.Sprintf("<system message> 你已加入团队。你的姓名：%s，岗位：%s。", participant.Name, participant.Title)}},
		ContextOnly:    true,
		CreatedAt:      time.Now().UTC(),
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"employee":     employeePayload(employee, settings.Plugins),
		"participant":  participant,
		"conversation": conversationPayload(updated),
	})
}

func customEmployeeDefaultConfig() domain.AgentConfig {
	return domain.AgentConfig{
		ID:           "custom-draft",
		Name:         "新员工",
		Description:  "根据岗位职责完成任务，并主动与主管和同事协作。",
		Enabled:      true,
		SystemPrompt: "你是团队中的员工。根据岗位职责完成任务，主动向主管同步进度；需要其他员工看到或处理的内容，使用团队消息工具发送。",
		Toolbox: domain.AgentToolboxConfig{
			Tools: []string{"send_message", "read_messages", "list_positions", "list_employees", "register_reminder"},
		},
	}
}

func containsEmployeeAppearance(options []string, value string) bool {
	for _, option := range options {
		if option == value {
			return true
		}
	}
	return false
}
