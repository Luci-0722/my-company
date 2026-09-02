package api

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/gateway"
	"nocode_go/internal/modelcatalog"
	"nocode_go/internal/resources"
	"nocode_go/internal/roletools"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
	"nocode_go/internal/toolcatalog"
	"nocode_go/internal/tools"
)

const mobileCompanyMessageLimit = 100

type mobileCompanyDirectoryResponse struct {
	CompanyName string                `json:"companyName"`
	Teams       []mobileCompanyTeam   `json:"teams"`
	Members     []mobileCompanyMember `json:"members"`
}

type mobileCompanyTeam struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Kind            string   `json:"kind"`
	ConversationID  string   `json:"conversationId"`
	GroupID         string   `json:"groupId,omitempty"`
	ProjectName     string   `json:"projectName"`
	MemberIDs       []string `json:"memberIds"`
	DefaultMemberID string   `json:"defaultMemberId,omitempty"`
}

type mobileCompanyMember struct {
	ID               string                     `json:"id"`
	AgentType        string                     `json:"agentType"`
	ParticipantID    string                     `json:"participantId"`
	ConversationID   string                     `json:"conversationId"`
	TeamID           string                     `json:"teamId"`
	TeamName         string                     `json:"teamName"`
	ProjectName      string                     `json:"projectName"`
	Name             string                     `json:"name"`
	Title            string                     `json:"title"`
	Role             domain.EmployeeRole        `json:"role"`
	Status           domain.EmployeeStatus      `json:"status"`
	Appearance       string                     `json:"appearance"`
	AvatarURL        string                     `json:"avatarUrl"`
	ModelName        string                     `json:"modelName"`
	Toolbox          *domain.AgentToolboxConfig `json:"toolboxOverride,omitempty"`
	EffectiveToolbox domain.AgentToolboxConfig  `json:"effectiveToolbox"`
	LockedToolNames  []string                   `json:"lockedToolNames"`
	Description      string                     `json:"description,omitempty"`
	Personality      string                     `json:"personality,omitempty"`
}

type mobileCompanyChatProfile struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Title      string `json:"title"`
	Kind       string `json:"kind"`
	Appearance string `json:"appearance,omitempty"`
}

type mobileCompanyConversationResponse struct {
	ConversationID string                   `json:"conversationId"`
	Target         mobileCompanyChatProfile `json:"target"`
	Messages       []mobileCompanyMessage   `json:"messages"`
	IsRunning      bool                     `json:"isRunning"`
}

type mobileCompanyMessage struct {
	ID         domain.ID   `json:"id"`
	Role       domain.Role `json:"role"`
	Content    string      `json:"content"`
	SenderName string      `json:"senderName,omitempty"`
	CreatedAt  time.Time   `json:"createdAt"`
}

type mobileCompanyMessageRequest struct {
	Content string `json:"content"`
}

type mobileCompanyMessageResponse struct {
	Message mobileSecretarySentMessage  `json:"message"`
	Run     *mobileSecretaryRunMetadata `json:"run,omitempty"`
}

type mobileMCPServerOption struct {
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}

type mobileEmployeeConfigurationResponse struct {
	Employee           mobileCompanyMember       `json:"employee"`
	DefaultModelName   string                    `json:"defaultModelName"`
	UsesDefaultToolbox bool                      `json:"usesDefaultToolbox"`
	Toolbox            domain.AgentToolboxConfig `json:"toolbox"`
	DefaultToolbox     domain.AgentToolboxConfig `json:"defaultToolbox"`
	LockedToolNames    []string                  `json:"lockedToolNames"`
	Models             []modelcatalog.Option     `json:"models"`
	Tools              []toolOptionPayload       `json:"tools"`
	Skills             []resources.SkillOption   `json:"skills"`
	MCPServers         []mobileMCPServerOption   `json:"mcpServers"`
}

type mobileEmployeeConfigurationRequest struct {
	ModelName       *string                    `json:"model_name"`
	UseDefault      *bool                      `json:"use_default_toolbox"`
	ToolboxOverride *domain.AgentToolboxConfig `json:"toolbox_override"`
}

func (s *Server) handleMobileCompanyDirectory(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("读取公司信息失败，请稍后重试"))
		return
	}
	conversations, err := s.store.ListConversations(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("读取团队目录失败，请稍后重试"))
		return
	}
	employees, err := s.store.ListEmployees(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("读取公司成员失败，请稍后重试"))
		return
	}

	activeConversations := make([]domain.Conversation, 0, len(conversations))
	activeConversationIDs := make(map[domain.ID]struct{}, len(conversations))
	for _, conversation := range conversations {
		if conversation.ArchivedAt != nil {
			continue
		}
		if conversation.Kind != domain.ConversationKindTeam && conversation.Kind != domain.ConversationKindCompany {
			continue
		}
		activeConversations = append(activeConversations, conversation)
		activeConversationIDs[conversation.ID] = struct{}{}
	}

	members := make([]mobileCompanyMember, 0, len(employees))
	membersByConversation := make(map[domain.ID][]mobileCompanyMember)
	for _, employee := range employees {
		if employee.Status != domain.EmployeeStatusActive || employee.ConversationID == "" || strings.TrimSpace(employee.ParticipantID) == "" {
			continue
		}
		if _, active := activeConversationIDs[employee.ConversationID]; !active {
			continue
		}
		member := mobileCompanyMemberPayload(employee, settings.Plugins)
		members = append(members, member)
		membersByConversation[employee.ConversationID] = append(membersByConversation[employee.ConversationID], member)
	}
	sort.Slice(members, func(i, j int) bool {
		if members[i].TeamName == members[j].TeamName {
			return members[i].Name < members[j].Name
		}
		return members[i].TeamName < members[j].TeamName
	})

	teams := make([]mobileCompanyTeam, 0, len(activeConversations))
	for _, conversation := range activeConversations {
		teamID := strings.TrimSpace(conversation.TeamID)
		if teamID == "" {
			teamID = string(conversation.ID)
		}
		teamName := strings.TrimSpace(conversation.Team.Name)
		if teamName == "" {
			teamName = strings.TrimSpace(conversation.Title)
		}
		if teamName == "" {
			teamName = "未命名团队"
		}
		teamMembers := append([]mobileCompanyMember(nil), membersByConversation[conversation.ID]...)
		sort.Slice(teamMembers, func(i, j int) bool {
			leftRank := mobileMemberRoleRank(teamMembers[i].Role)
			rightRank := mobileMemberRoleRank(teamMembers[j].Role)
			if leftRank != rightRank {
				return leftRank < rightRank
			}
			return teamMembers[i].Name < teamMembers[j].Name
		})
		memberIDs := make([]string, 0, len(teamMembers))
		for _, member := range teamMembers {
			memberIDs = append(memberIDs, member.ID)
		}
		defaultMemberID := ""
		if len(memberIDs) > 0 {
			defaultMemberID = memberIDs[0]
		}
		teams = append(teams, mobileCompanyTeam{
			ID:              teamID,
			Name:            teamName,
			Kind:            string(conversation.Kind),
			ConversationID:  string(conversation.ID),
			GroupID:         conversation.GroupID,
			ProjectName:     mobileProjectName(conversation.WorkspacePath),
			MemberIDs:       memberIDs,
			DefaultMemberID: defaultMemberID,
		})
	}
	sort.Slice(teams, func(i, j int) bool {
		if teams[i].Kind != teams[j].Kind {
			return teams[i].Kind == string(domain.ConversationKindCompany)
		}
		if teams[i].ProjectName == teams[j].ProjectName {
			return teams[i].Name < teams[j].Name
		}
		return teams[i].ProjectName < teams[j].ProjectName
	})

	companyName := strings.TrimSpace(settings.Company.Name)
	if companyName == "" {
		companyName = "我的公司"
	}
	writeJSON(w, http.StatusOK, mobileCompanyDirectoryResponse{
		CompanyName: companyName,
		Teams:       teams,
		Members:     members,
	})
}

func mobileMemberRoleRank(role domain.EmployeeRole) int {
	switch role {
	case domain.EmployeeRoleTeamLeader, domain.EmployeeRoleExecutiveAssistant:
		return 0
	default:
		return 1
	}
}

func mobileCompanyMemberPayload(employee domain.Employee, pluginSettings domain.PluginSettings) mobileCompanyMember {
	var modelName string
	var toolbox *domain.AgentToolboxConfig
	if employee.RuntimeConfig != nil {
		modelName = employee.RuntimeConfig.ModelName
		cloned := employee.RuntimeConfig.Toolbox
		toolbox = &cloned
	}
	return mobileCompanyMember{
		ID:               string(employee.ID),
		AgentType:        employee.AgentType,
		ParticipantID:    employee.ParticipantID,
		ConversationID:   string(employee.ConversationID),
		TeamID:           employee.TeamID,
		TeamName:         employee.TeamName,
		ProjectName:      mobileProjectName(employee.WorkspacePath),
		Name:             employee.Name,
		Title:            employee.Title,
		Role:             employee.Role,
		Status:           employee.Status,
		Appearance:       employee.Appearance,
		AvatarURL:        mobileEmployeeAvatarURL(employee.ID),
		ModelName:        modelName,
		Toolbox:          toolbox,
		EffectiveToolbox: roletools.EffectiveToolbox(domain.ApplyPluginCapabilities(configuredEmployeeToolbox(employee), pluginSettings), employee.Role),
		LockedToolNames:  roletools.LockedToolNames(employee.Role),
		Description:      employee.Description,
		Personality:      employee.Personality,
	}
}

func configuredEmployeeToolbox(employee domain.Employee) domain.AgentToolboxConfig {
	if employee.RuntimeConfig == nil {
		return domain.AgentToolboxConfig{}
	}
	return employee.RuntimeConfig.Toolbox
}

func mobileEmployeeAvatarURL(employeeID domain.ID) string {
	return fmt.Sprintf("/api/mobile/employees/%s/avatar", url.PathEscape(string(employeeID)))
}

func (s *Server) handleMobileEmployeeAvatar(w http.ResponseWriter, r *http.Request, employeeID domain.ID) {
	employee, err := s.store.GetEmployee(r.Context(), employeeID)
	if err != nil {
		writeMobileCompanyLookupError(w, err)
		return
	}
	if contentType, data, ok := mobileCustomAppearanceImage(employee.CustomAppearanceImage); ok {
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "private, max-age=300")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
		return
	}

	avatarURL := mobileSecretaryAvatarURL(domain.ConversationAgent{
		ID:         employee.ParticipantID,
		Name:       employee.Name,
		Appearance: employee.Appearance,
	})
	r.URL.Path = avatarURL
	s.handleMobileSecretaryAvatar(w, r)
}

func mobileCustomAppearanceImage(value string) (string, []byte, bool) {
	prefix, encoded, found := strings.Cut(strings.TrimSpace(value), ";base64,")
	if !found {
		return "", nil, false
	}
	contentType := strings.TrimPrefix(prefix, "data:")
	if contentType != "image/png" && contentType != "image/jpeg" {
		return "", nil, false
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data) == 0 {
		return "", nil, false
	}
	return contentType, data, true
}

func mobileProjectName(workspacePath string) string {
	cleaned := filepath.Clean(strings.TrimSpace(workspacePath))
	if cleaned == "." || cleaned == string(filepath.Separator) || cleaned == "" {
		return "公司"
	}
	name := filepath.Base(cleaned)
	if name == "." || name == string(filepath.Separator) || name == "" {
		return "公司"
	}
	return name
}

func (s *Server) handleMobileCompanyConversation(w http.ResponseWriter, r *http.Request, conversationID domain.ID, targetID string) {
	conversation, target, err := s.mobileCompanyTarget(r.Context(), conversationID, targetID)
	if err != nil {
		writeMobileCompanyLookupError(w, err)
		return
	}
	messages, err := s.store.ListMessages(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("读取会话消息失败，请稍后重试"))
		return
	}
	runs, err := s.store.ListRunsByConversation(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("读取会话状态失败，请稍后重试"))
		return
	}

	visibleMessages := mobileCompanyMessages(messages, targetID)
	if targetID == "group" {
		visibleMessages = append(visibleMessages, s.mobileGroupEventMessages(r.Context(), runs)...)
		sort.SliceStable(visibleMessages, func(i, j int) bool {
			if visibleMessages[i].CreatedAt.Equal(visibleMessages[j].CreatedAt) {
				return visibleMessages[i].ID < visibleMessages[j].ID
			}
			return visibleMessages[i].CreatedAt.Before(visibleMessages[j].CreatedAt)
		})
	}
	if len(visibleMessages) > mobileCompanyMessageLimit {
		visibleMessages = visibleMessages[len(visibleMessages)-mobileCompanyMessageLimit:]
	}

	writeJSON(w, http.StatusOK, mobileCompanyConversationResponse{
		ConversationID: string(conversation.ID),
		Target:         target,
		Messages:       visibleMessages,
		IsRunning:      mobileCompanyTargetIsRunning(runs, targetID),
	})
}

func (s *Server) handleMobileCompanyMessage(w http.ResponseWriter, r *http.Request, conversationID domain.ID, targetID string) {
	r.Body = http.MaxBytesReader(w, r.Body, mobileSecretaryRequestBodyLimit)
	var req mobileCompanyMessageRequest
	if err := readJSON(r, &req); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			writeError(w, http.StatusRequestEntityTooLarge, fmt.Errorf("消息内容过大"))
			return
		}
		writeError(w, http.StatusBadRequest, fmt.Errorf("消息格式不正确"))
		return
	}
	content := strings.TrimSpace(req.Content)
	if content == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("消息内容不能为空"))
		return
	}
	conversation, _, err := s.mobileCompanyTarget(r.Context(), conversationID, targetID)
	if err != nil {
		writeMobileCompanyLookupError(w, err)
		return
	}
	result, err := s.gateway.DeliverUserMessageWhenIdle(
		r.Context(),
		conversation.ID,
		targetID,
		[]domain.ContentBlock{{Type: domain.ContentText, Text: content}},
		conversation.ReasoningEffort,
		runtime.ToolPermissionFullAccess,
	)
	if err != nil {
		if errors.Is(err, gateway.ErrAgentBusy) {
			writeError(w, http.StatusConflict, fmt.Errorf("该成员正在处理上一条消息，请稍后再发"))
			return
		}
		writeError(w, http.StatusInternalServerError, fmt.Errorf("发送消息失败，请稍后重试"))
		return
	}
	response := mobileCompanyMessageResponse{
		Message: mobileSecretarySentMessage{
			ID:             result.Message.ID,
			ConversationID: result.Message.ConversationID,
			AgentID:        result.Message.AgentID,
			Role:           result.Message.Role,
			Content:        contentText(result.Message.Content),
			CreatedAt:      result.Message.CreatedAt,
		},
	}
	if result.RunID != "" {
		response.Run = &mobileSecretaryRunMetadata{
			ID:             result.RunID,
			ConversationID: conversation.ID,
			AgentID:        targetID,
			Status:         domain.RunQueued,
		}
	}
	writeJSON(w, http.StatusAccepted, response)
}

func (s *Server) mobileCompanyTarget(ctx context.Context, conversationID domain.ID, targetID string) (domain.Conversation, mobileCompanyChatProfile, error) {
	conversation, err := s.store.GetConversation(ctx, conversationID)
	if err != nil {
		return domain.Conversation{}, mobileCompanyChatProfile{}, err
	}
	targetID = strings.TrimSpace(targetID)
	if targetID == "group" {
		name := strings.TrimSpace(conversation.Team.Name)
		if name == "" {
			name = strings.TrimSpace(conversation.Title)
		}
		return conversation, mobileCompanyChatProfile{
			ID:    "group",
			Name:  name,
			Title: "团队群聊",
			Kind:  "group",
		}, nil
	}
	for _, participant := range conversation.Participants {
		if participant.ID != targetID {
			continue
		}
		return conversation, mobileCompanyChatProfile{
			ID:         participant.ID,
			Name:       participant.Name,
			Title:      participant.Title,
			Kind:       "member",
			Appearance: participant.Appearance,
		}, nil
	}
	return domain.Conversation{}, mobileCompanyChatProfile{}, store.ErrNotFound
}

func mobileCompanyMessages(messages []domain.Message, targetID string) []mobileCompanyMessage {
	out := make([]mobileCompanyMessage, 0, len(messages))
	for _, message := range messages {
		if message.AgentID != targetID || (message.Role != domain.RoleUser && message.Role != domain.RoleAssistant) {
			continue
		}
		content := strings.TrimSpace(contentText(message.Content))
		if content == "" {
			continue
		}
		out = append(out, mobileCompanyMessage{
			ID:        message.ID,
			Role:      message.Role,
			Content:   content,
			CreatedAt: message.CreatedAt,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out
}

func (s *Server) mobileGroupEventMessages(ctx context.Context, runs []domain.Run) []mobileCompanyMessage {
	seen := map[string]bool{}
	out := make([]mobileCompanyMessage, 0)
	for _, run := range runs {
		events, err := s.store.ListRunEvents(ctx, run.ID)
		if err != nil {
			continue
		}
		for _, event := range events {
			payload, ok := event.Payload.(map[string]any)
			if !ok || event.Type != domain.EventAgentMessageDelivered || fmt.Sprint(payload["scope"]) != "group" {
				continue
			}
			fromID := strings.TrimSpace(fmt.Sprint(payload["fromAgentId"]))
			if fromID == "" || fromID == "user" {
				continue
			}
			content := strings.TrimSpace(fmt.Sprint(payload["content"]))
			if content == "" {
				continue
			}
			messageID := strings.TrimSpace(fmt.Sprint(payload["groupMessageId"]))
			if messageID == "" {
				messageID = string(event.ID)
			}
			if seen[messageID] {
				continue
			}
			seen[messageID] = true
			out = append(out, mobileCompanyMessage{
				ID:         domain.ID(messageID),
				Role:       domain.RoleAssistant,
				Content:    content,
				SenderName: strings.TrimSpace(fmt.Sprint(payload["fromAgentName"])),
				CreatedAt:  event.CreatedAt,
			})
		}
	}
	return out
}

func mobileCompanyTargetIsRunning(runs []domain.Run, targetID string) bool {
	for _, run := range runs {
		if targetID != "group" && run.AgentID != targetID {
			continue
		}
		if run.Status == domain.RunQueued || run.Status == domain.RunRunning || run.Status == domain.RunWaitingPermission {
			return true
		}
	}
	return false
}

func (s *Server) handleMobileEmployeeConfiguration(w http.ResponseWriter, r *http.Request, employeeID domain.ID) {
	if r.Method == http.MethodPatch {
		s.handleMobileUpdateEmployeeConfiguration(w, r, employeeID)
		return
	}
	configuration, err := s.mobileEmployeeConfiguration(r.Context(), employeeID)
	if err != nil {
		writeMobileCompanyLookupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, configuration)
}

func (s *Server) handleMobileUpdateEmployeeConfiguration(w http.ResponseWriter, r *http.Request, employeeID domain.ID) {
	var req mobileEmployeeConfigurationRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("能力配置格式不正确"))
		return
	}
	if req.ModelName == nil && req.UseDefault == nil && req.ToolboxOverride == nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("没有需要更新的配置"))
		return
	}
	employee, err := s.store.GetEmployee(r.Context(), employeeID)
	if err != nil {
		writeMobileCompanyLookupError(w, err)
		return
	}
	if employee.RuntimeConfig == nil {
		writeError(w, http.StatusConflict, fmt.Errorf("员工运行配置缺失，请先完成数据升级"))
		return
	}
	if req.ModelName != nil {
		employee.RuntimeConfig.ModelName = strings.TrimSpace(*req.ModelName)
	}
	if req.UseDefault != nil && *req.UseDefault {
		writeError(w, http.StatusBadRequest, fmt.Errorf("员工入职后使用独立能力配置，不能恢复为岗位模板"))
		return
	} else if req.ToolboxOverride != nil {
		toolbox := roletools.EditableToolbox(normalizeEmployeeToolboxOverride(*req.ToolboxOverride), employee.Role)
		employee.RuntimeConfig.Toolbox = toolbox
	}
	employee.UpdatedAt = time.Now().UTC()
	if err := s.store.UpdateEmployee(r.Context(), employee); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("保存成员能力配置失败，请稍后重试"))
		return
	}
	configuration, err := s.mobileEmployeeConfiguration(r.Context(), employeeID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("读取更新后的能力配置失败，请稍后重试"))
		return
	}
	writeJSON(w, http.StatusOK, configuration)
}

func (s *Server) mobileEmployeeConfiguration(ctx context.Context, employeeID domain.ID) (mobileEmployeeConfigurationResponse, error) {
	employee, err := s.store.GetEmployee(ctx, employeeID)
	if err != nil {
		return mobileEmployeeConfigurationResponse{}, err
	}
	settings, err := s.store.GetSettings(ctx)
	if err != nil {
		return mobileEmployeeConfigurationResponse{}, err
	}
	if employee.RuntimeConfig == nil {
		return mobileEmployeeConfigurationResponse{}, fmt.Errorf("员工运行配置缺失")
	}
	toolbox := roletools.EffectiveToolbox(domain.ApplyPluginCapabilities(employee.RuntimeConfig.Toolbox, settings.Plugins), employee.Role)

	models := []modelcatalog.Option{}
	if settings.Model.DefaultModel != "" {
		models = appendModelOption(settings.Model.ProviderName, models, settings.Model.DefaultModel)
	}
	for _, provider := range settings.Model.Providers {
		for _, model := range provider.Models {
			models = appendModelOption(provider.Name, models, model)
		}
	}
	toolOptions := s.mobileToolOptions(settings.Company.LongMemory.Enabled)
	skills, err := resources.DiscoverSkills(employee.WorkspacePath)
	if err != nil {
		skills = []resources.SkillOption{}
	}
	mcpServers := make([]mobileMCPServerOption, 0, len(settings.MCP.Servers))
	for _, server := range settings.MCP.Servers {
		if strings.TrimSpace(server.Name) == "" {
			continue
		}
		mcpServers = append(mcpServers, mobileMCPServerOption{Name: server.Name, Enabled: server.Enabled})
	}
	sort.Slice(mcpServers, func(i, j int) bool { return mcpServers[i].Name < mcpServers[j].Name })

	return mobileEmployeeConfigurationResponse{
		Employee:           mobileCompanyMemberPayload(employee, settings.Plugins),
		DefaultModelName:   "",
		UsesDefaultToolbox: false,
		Toolbox:            toolbox,
		DefaultToolbox:     domain.AgentToolboxConfig{},
		LockedToolNames:    roletools.LockedToolNames(employee.Role),
		Models:             models,
		Tools:              toolOptions,
		Skills:             skills,
		MCPServers:         mcpServers,
	}, nil
}

func (s *Server) mobileToolOptions(longMemoryEnabled bool) []toolOptionPayload {
	groupsByID := map[string]toolcatalog.ToolGroup{}
	for _, group := range toolcatalog.Groups() {
		groupsByID[group.ID] = group
	}
	var specs []tools.Spec
	if s.runtime != nil && s.runtime.Tools != nil {
		specs = s.runtime.Tools.List()
	} else {
		specs = tools.NewStaticRegistry(tools.Builtins()...).List()
	}
	sort.Slice(specs, func(i, j int) bool { return specs[i].Name < specs[j].Name })
	items := make([]toolOptionPayload, 0, len(specs))
	for _, spec := range specs {
		if spec.Source == tools.ToolSourceMCP {
			continue
		}
		items = append(items, toolOptionFromSpec(spec, groupsByID, longMemoryEnabled))
	}
	return items
}

func writeMobileCompanyLookupError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, fmt.Errorf("公司成员或会话不存在"))
		return
	}
	writeError(w, http.StatusInternalServerError, fmt.Errorf("读取公司通讯信息失败，请稍后重试"))
}

func mobileCompanyConversationRoute(requestPath string) (domain.ID, string, bool) {
	prefix := "/api/mobile/conversations/"
	rest := strings.TrimPrefix(requestPath, prefix)
	if rest == requestPath || rest == "" {
		return "", "", false
	}
	parts := strings.Split(rest, "/")
	if len(parts) < 3 || len(parts) > 4 || parts[1] != "targets" || (len(parts) == 4 && parts[3] != "messages") {
		return "", "", false
	}
	conversationID, err := url.PathUnescape(parts[0])
	if err != nil || strings.TrimSpace(conversationID) == "" {
		return "", "", false
	}
	targetID, err := url.PathUnescape(parts[2])
	if err != nil || strings.TrimSpace(targetID) == "" {
		return "", "", false
	}
	return domain.ID(conversationID), targetID, true
}

func mobileEmployeeConfigurationRoute(requestPath string) (domain.ID, bool) {
	prefix := "/api/mobile/employees/"
	rest := strings.TrimPrefix(requestPath, prefix)
	parts := strings.Split(rest, "/")
	if rest == requestPath || len(parts) != 2 || parts[1] != "configuration" {
		return "", false
	}
	employeeID, err := url.PathUnescape(parts[0])
	if err != nil || strings.TrimSpace(employeeID) == "" {
		return "", false
	}
	return domain.ID(employeeID), true
}

func mobileEmployeeAvatarRoute(requestPath string) (domain.ID, bool) {
	prefix := "/api/mobile/employees/"
	rest := strings.TrimPrefix(requestPath, prefix)
	parts := strings.Split(rest, "/")
	if rest == requestPath || len(parts) != 2 || parts[1] != "avatar" {
		return "", false
	}
	employeeID, err := url.PathUnescape(parts[0])
	if err != nil || strings.TrimSpace(employeeID) == "" {
		return "", false
	}
	return domain.ID(employeeID), true
}
