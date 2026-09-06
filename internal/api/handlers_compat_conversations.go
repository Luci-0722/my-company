package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"nocode_go/internal/application/selfreview"
	"nocode_go/internal/application/teamcreation"
	"nocode_go/internal/application/teamdeletion"
	"nocode_go/internal/domain"
	"nocode_go/internal/observability"
	"nocode_go/internal/store"
	"nocode_go/internal/teammanager"
)

func (s *Server) handleCompatListConversations(w http.ResponseWriter, r *http.Request) {
	conversations, err := s.store.ListConversations(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	archiveFilter := strings.TrimSpace(r.URL.Query().Get("archived"))
	sort.Slice(conversations, func(i, j int) bool {
		return conversations[i].UpdatedAt.After(conversations[j].UpdatedAt)
	})
	items := make([]map[string]any, 0, len(conversations))
	for _, conversation := range conversations {
		archived := conversation.ArchivedAt != nil
		if archiveFilter == "only" && !archived {
			continue
		}
		if archiveFilter != "only" && archiveFilter != "all" && archived {
			continue
		}
		items = append(items, conversationPayload(conversation))
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversations": items})
}

func (s *Server) handleCompatCreateConversation(w http.ResponseWriter, r *http.Request) {
	var req compatCreateConversationRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	workspacePath := defaultString(req.WorkspacePath, ".")
	conversation, err := teamcreation.Create(r.Context(), s.store, teamcreation.Input{
		WorkspacePath:      workspacePath,
		WorkspaceRoots:     req.WorkspaceRoots,
		TeamName:           req.Title,
		AllowAutomaticName: true,
		CreationMode:       req.CreationMode,
		TeamTemplateID:     req.TeamTemplateID,
		Now:                time.Now().UTC(),
	})
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, teamcreation.ErrDuplicateTeamName) {
			status = http.StatusConflict
		}
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversation": conversationPayload(conversation)})
}

func (s *Server) handleCompatUpdateConversationSidebarOrder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ConversationIDs []domain.ID `json:"conversationIds"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("排序请求格式无效"))
		return
	}
	if len(req.ConversationIDs) == 0 || len(req.ConversationIDs) > 1000 {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请选择需要排序的团队"))
		return
	}

	conversations, err := s.store.ListConversations(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	byID := make(map[domain.ID]domain.Conversation, len(conversations))
	for _, conversation := range conversations {
		byID[conversation.ID] = conversation
	}
	seen := make(map[domain.ID]struct{}, len(req.ConversationIDs))
	ordered := make([]domain.Conversation, 0, len(req.ConversationIDs))
	for index, conversationID := range req.ConversationIDs {
		if _, duplicated := seen[conversationID]; duplicated {
			writeError(w, http.StatusBadRequest, fmt.Errorf("排序列表包含重复团队"))
			return
		}
		conversation, ok := byID[conversationID]
		if !ok {
			writeError(w, http.StatusBadRequest, fmt.Errorf("排序中的团队已不存在"))
			return
		}
		seen[conversationID] = struct{}{}
		order := index
		conversation.SidebarOrder = &order
		ordered = append(ordered, conversation)
	}

	items := make([]map[string]any, 0, len(ordered))
	for _, conversation := range ordered {
		if err := s.store.UpdateConversation(r.Context(), conversation); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		items = append(items, conversationPayload(conversation))
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversations": items})
}

func (s *Server) handleCompatConversationAction(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/conversations/")
	if rest == r.URL.Path || rest == "" {
		http.NotFound(w, r)
		return
	}
	parts := strings.Split(rest, "/")
	conversationID := domain.ID(parts[0])
	switch {
	case r.Method == http.MethodGet && len(parts) == 1:
		s.handleCompatGetConversation(w, r, conversationID)
	case r.Method == http.MethodGet && len(parts) == 2 && parts[1] == "events":
		after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
		s.streamConversationEvents(w, r, conversationID, after)
	case r.Method == http.MethodDelete && len(parts) == 1:
		s.handleCompatDeleteConversation(w, r, conversationID)
	case r.Method == http.MethodPost && len(parts) == 2 && parts[1] == "archive":
		s.handleCompatArchiveConversation(w, r, conversationID)
	case r.Method == http.MethodPost && len(parts) == 2 && parts[1] == "restore":
		s.handleCompatRestoreConversation(w, r, conversationID)
	case r.Method == http.MethodPatch && len(parts) == 2 && parts[1] == "workspace":
		s.handleCompatUpdateConversationWorkspace(w, r, conversationID)
	case r.Method == http.MethodPatch && len(parts) == 2 && parts[1] == "team":
		s.handleCompatUpdateConversationTeam(w, r, conversationID)
	case r.Method == http.MethodPatch && len(parts) == 1:
		s.handleCompatRenameConversation(w, r, conversationID)
	case r.Method == http.MethodPost && len(parts) == 2 && parts[1] == "messages":
		s.handleCompatCreateMessage(w, r, conversationID)
	case r.Method == http.MethodPost && len(parts) == 2 && parts[1] == "pending-inputs":
		s.handleCompatCreatePendingInput(w, r, conversationID)
	case r.Method == http.MethodPost && len(parts) == 2 && parts[1] == "runs":
		s.handleCompatCreateRun(w, r, conversationID)
	case r.Method == http.MethodPost && len(parts) == 2 && parts[1] == "self-review":
		s.handleCompatCreateSelfReview(w, r, conversationID)
	case r.Method == http.MethodPost && len(parts) == 2 && parts[1] == "compress":
		s.handleCompatCreateContextCompression(w, r, conversationID)
	case r.Method == http.MethodGet && len(parts) == 3 && parts[1] == "employees" && parts[2] == "draft":
		s.handleConversationEmployeeDraft(w, r, conversationID)
	case r.Method == http.MethodPost && len(parts) == 2 && parts[1] == "employees":
		s.handleCreateConversationEmployee(w, r, conversationID)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handleCompatGetConversation(w http.ResponseWriter, r *http.Request, conversationID domain.ID) {
	conversation, err := s.store.GetConversation(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	page, err := s.store.ListConversationTurnPage(r.Context(), conversationID, store.ConversationTurnPageOptions{
		Limit:   parseTurnLimit(r),
		Before:  r.URL.Query().Get("before"),
		AgentID: strings.TrimSpace(r.URL.Query().Get("agentId")),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, conversationTurnPagePayload(conversation, page))
}

func (s *Server) handleCompatArchiveConversation(w http.ResponseWriter, r *http.Request, conversationID domain.ID) {
	conversation, err := s.store.GetConversation(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if conversation.Kind != domain.ConversationKindTeam {
		writeError(w, http.StatusBadRequest, fmt.Errorf("董事长办公室不能归档"))
		return
	}
	if conversation.ArchivedAt != nil {
		writeJSON(w, http.StatusOK, map[string]any{"conversation": conversationPayload(conversation)})
		return
	}
	runs, err := s.store.ListRunsByConversation(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	for _, run := range runs {
		if run.Status == domain.RunQueued || run.Status == domain.RunRunning || run.Status == domain.RunWaitingPermission {
			writeError(w, http.StatusConflict, fmt.Errorf("团队仍有员工正在工作或等待授权，请处理后再归档"))
			return
		}
	}
	now := time.Now().UTC()
	conversation.ArchivedAt = &now
	conversation.UpdatedAt = now
	if err := s.store.UpdateConversation(r.Context(), conversation); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversation": conversationPayload(conversation)})
}

func (s *Server) handleCompatRestoreConversation(w http.ResponseWriter, r *http.Request, conversationID domain.ID) {
	conversation, err := s.store.GetConversation(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if conversation.Kind != domain.ConversationKindTeam {
		writeError(w, http.StatusBadRequest, fmt.Errorf("董事长办公室不需要恢复"))
		return
	}
	if conversation.ArchivedAt == nil {
		writeJSON(w, http.StatusOK, map[string]any{"conversation": conversationPayload(conversation)})
		return
	}
	conversation.ArchivedAt = nil
	conversation.UpdatedAt = time.Now().UTC()
	if err := s.store.UpdateConversation(r.Context(), conversation); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversation": conversationPayload(conversation)})
}

func (s *Server) handleCompatDeleteConversation(w http.ResponseWriter, r *http.Request, conversationID domain.ID) {
	conversation, err := s.store.GetConversation(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if conversation.Kind != domain.ConversationKindTeam {
		writeError(w, http.StatusBadRequest, teamdeletion.ErrProtectedConversation)
		return
	}
	conversation, err = teamdeletion.DeleteByConversationID(r.Context(), s.store, conversationID)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		} else if errors.Is(err, teamdeletion.ErrProtectedConversation) {
			status = http.StatusBadRequest
		}
		writeError(w, status, err)
		return
	}
	if s.runtime != nil {
		s.runtime.DeleteSession(conversation.ID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "deleted"})
}

func (s *Server) handleCompatRenameConversation(w http.ResponseWriter, r *http.Request, conversationID domain.ID) {
	var req struct {
		Title string `json:"title"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	conversation, err := s.store.GetConversation(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	name := strings.TrimSpace(req.Title)
	if name == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请输入团队名称"))
		return
	}
	conversation.Title = name
	conversation.Team.Name = name
	conversation.NameSource = domain.ConversationNameSourceManual
	conversation.UpdatedAt = time.Now().UTC()
	if err := s.store.UpdateConversation(r.Context(), conversation); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversation": conversationPayload(conversation)})
}

func (s *Server) handleCompatUpdateConversationWorkspace(w http.ResponseWriter, r *http.Request, conversationID domain.ID) {
	var req compatUpdateConversationWorkspaceRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	workspacePath, err := resolveOfficeWorkspacePath(req.WorkspacePath)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	conversation, err := s.store.GetConversation(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if conversation.Kind != domain.ConversationKindCompany {
		writeError(w, http.StatusBadRequest, fmt.Errorf("只能修改董事长办公室路径"))
		return
	}
	conversation.WorkspacePath = workspacePath
	conversation.UpdatedAt = time.Now().UTC()
	if err := s.store.UpdateConversation(r.Context(), conversation); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversation": conversationPayload(conversation)})
}

func (s *Server) handleCompatUpdateConversationTeam(w http.ResponseWriter, r *http.Request, conversationID domain.ID) {
	var req struct {
		Description           *string                  `json:"description,omitempty"`
		CollaborationProtocol *string                  `json:"collaborationProtocol,omitempty"`
		AgentTypes            []domain.TeamAgentConfig `json:"agentTypes,omitempty"`
		RestoreDefaults       bool                     `json:"restoreDefaults,omitempty"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	conversation, err := s.store.GetConversation(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}

	if req.Description == nil && req.CollaborationProtocol == nil && len(req.AgentTypes) == 0 && !req.RestoreDefaults {
		writeError(w, http.StatusBadRequest, fmt.Errorf("没有需要更新的字段"))
		return
	}

	if req.RestoreDefaults {
		if strings.TrimSpace(conversation.Team.TemplateID) == "" {
			writeError(w, http.StatusBadRequest, fmt.Errorf("自由创建的团队没有模版默认值"))
			return
		}
		manager := teammanager.New(s.store)
		config, err := manager.Resolve(r.Context(), conversation.Team.TemplateID)
		if err != nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("template not found: %s", conversation.Team.TemplateID))
			return
		}
		templateTeam, err := manager.ConversationTeamFromConfig(r.Context(), config)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		err = s.store.UpdateConversationParticipants(r.Context(), conversationID, func(c domain.Conversation) (domain.Conversation, error) {
			c.Team.Description = templateTeam.Description
			c.Team.CollaborationProtocol = templateTeam.CollaborationProtocol
			c.Team.LeaderAgentType = templateTeam.LeaderAgentType
			c.Team.AgentTypes = templateTeam.AgentTypes
			c.UpdatedAt = time.Now().UTC()
			return c, nil
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		conversation, err = s.store.GetConversation(r.Context(), conversationID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"conversation": conversationPayload(conversation)})
		return
	}

	if req.Description != nil || req.CollaborationProtocol != nil || len(req.AgentTypes) > 0 {
		if len(req.AgentTypes) > 0 {
			for _, item := range req.AgentTypes {
				if item.MaxCount > 0 {
					count := 0
					for _, p := range conversation.Participants {
						if p.Type == strings.TrimSpace(item.Type) {
							count++
						}
					}
					if count > item.MaxCount {
						writeError(w, http.StatusBadRequest, fmt.Errorf("岗位 %s 当前有 %d 人，不能将上限设为 %d", item.Type, count, item.MaxCount))
						return
					}
				}
			}
		}
		err = s.store.UpdateConversationParticipants(r.Context(), conversationID, func(c domain.Conversation) (domain.Conversation, error) {
			if req.Description != nil {
				c.Team.Description = *req.Description
			}
			if req.CollaborationProtocol != nil {
				c.Team.CollaborationProtocol = *req.CollaborationProtocol
			}
			if len(req.AgentTypes) > 0 {
				c.Team.AgentTypes = req.AgentTypes
			}
			c.UpdatedAt = time.Now().UTC()
			return c, nil
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	}

	conversation, err = s.store.GetConversation(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversation": conversationPayload(conversation)})
}

func (s *Server) handleCompatCreateMessage(w http.ResponseWriter, r *http.Request, conversationID domain.ID) {
	var req compatCreateMessageRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var valid bool
	r, valid = requestDiagnostics(w, r, req.Diagnostics)
	if !valid {
		return
	}
	conversation, err := s.store.GetConversation(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	agentID := defaultString(req.AgentID, conversationDefaultAgentID(conversation))
	if agentID != "group" && !conversationHasAgent(conversation, agentID) {
		writeError(w, http.StatusBadRequest, fmt.Errorf("Agent is not in this conversation: %s", agentID))
		return
	}
	content, err := messageContent(req.Content, req.Attachments)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	pluginMentions, err := s.validatePluginMentions(r.Context(), req.PluginMentions)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	result, err := s.gateway.DeliverUserMessageWithPluginMentions(r.Context(), conversationID, agentID, content, pluginMentions, req.ReasoningEffort, req.ToolPermissionMode)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.scheduleAutomaticTeamName(conversationID, req.Content)
	response := map[string]any{
		"message": messagePayload(result.Message),
		"turn": map[string]any{
			"id": result.TurnID, "conversationId": conversationID, "agentId": agentID, "status": string(domain.RunQueued),
		},
	}
	if result.RunID != "" {
		response["run"] = map[string]any{
			"id":             result.RunID,
			"conversationId": conversationID,
			"agentId":        agentID,
			"status":         string(domain.RunQueued),
		}
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleCompatCreatePendingInput(w http.ResponseWriter, r *http.Request, conversationID domain.ID) {
	var req compatCreatePendingInputRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var valid bool
	r, valid = requestDiagnostics(w, r, req.Diagnostics)
	if !valid {
		return
	}
	conversation, err := s.store.GetConversation(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	agentID := defaultString(req.AgentID, conversationDefaultAgentID(conversation))
	if agentID != "group" && !conversationHasAgent(conversation, agentID) {
		writeError(w, http.StatusBadRequest, fmt.Errorf("Agent is not in this conversation: %s", agentID))
		return
	}
	content, err := messageContent(req.Content, req.Attachments)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	pluginMentions, err := s.validatePluginMentions(r.Context(), req.PluginMentions)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	result, err := s.gateway.DeliverUserSteerInputWithPluginMentions(r.Context(), conversationID, agentID, content, pluginMentions, req.ToolPermissionMode)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": messagePayload(result.Message), "turnId": result.TurnID, "runId": result.RunID})
}

func (s *Server) validatePluginMentions(ctx context.Context, mentions []domain.PluginMention) ([]domain.PluginMention, error) {
	if len(mentions) == 0 {
		return nil, nil
	}
	if s.plugins == nil {
		return nil, fmt.Errorf("插件服务尚未启用，请移除插件引用后重试")
	}
	return s.plugins.ValidateMentions(ctx, mentions)
}

func (s *Server) handleCompatCreateRun(w http.ResponseWriter, r *http.Request, conversationID domain.ID) {
	var req compatCreateRunRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	conversation, err := s.store.GetConversation(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if req.ReasoningEffort != "" {
		conversation.ReasoningEffort = req.ReasoningEffort
	}
	_ = s.store.UpdateConversation(r.Context(), conversation)
	agentID := req.AgentID
	if agentID == "" {
		agentID = domain.ID(conversationDefaultAgentID(conversation))
	}
	if !conversationHasAgent(conversation, string(agentID)) {
		writeError(w, http.StatusBadRequest, fmt.Errorf("Agent is not in this conversation: %s", agentID))
		return
	}
	if req.MessageID == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("message_id is required"))
		return
	}
	turnID, err := s.turnIDForMessage(r.Context(), conversationID, req.MessageID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	run, err := s.startOrGetTurnRun(r.Context(), turnID, req.ReasoningEffort, req.ToolPermissionMode)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"run": map[string]any{
		"id":             run.ID,
		"conversationId": conversationID,
		"agentId":        agentID,
		"turnId":         turnID,
		"status":         string(run.Status),
	}})
}

func (s *Server) handleCompatCreateSelfReview(w http.ResponseWriter, r *http.Request, conversationID domain.ID) {
	var req compatCreateSelfReviewRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var valid bool
	r, valid = requestDiagnostics(w, r, req.Diagnostics)
	if !valid {
		return
	}
	conversation, err := s.store.GetConversation(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if req.ReasoningEffort != "" {
		conversation.ReasoningEffort = req.ReasoningEffort
	}
	_ = s.store.UpdateConversation(r.Context(), conversation)
	agentID := strings.TrimSpace(req.AgentID)
	if agentID == "" {
		agentID = conversationDefaultAgentID(conversation)
	}
	if !conversationHasAgent(conversation, agentID) {
		writeError(w, http.StatusBadRequest, fmt.Errorf("Agent is not in this conversation: %s", agentID))
		return
	}
	runs, err := s.store.ListRunsByConversation(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	for _, existing := range runs {
		if existing.AgentID != agentID {
			continue
		}
		switch existing.Status {
		case domain.RunQueued, domain.RunRunning, domain.RunWaitingPermission, domain.RunCancelling:
			writeError(w, http.StatusConflict, fmt.Errorf("该员工正在工作，请稍后再试"))
			return
		}
	}
	runID := domain.NewID("run")
	now := time.Now().UTC()
	trigger := domain.Message{ID: domain.NewID("msg"), ConversationID: conversationID, AgentID: agentID, Role: domain.RoleSystem, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "<system message> 用户启动了会话自审。"}}, ContextOnly: true, CreatedAt: now}
	turn := domain.ConversationTurn{
		ID: domain.NewID("turn"), ConversationID: conversationID, AgentID: agentID, TriggerMessageID: trigger.ID,
		Source: domain.ConversationTurnSource{Kind: domain.ConversationTurnSourceSystemAction, Channel: "self_review", SourceMessageID: trigger.ID},
		Status: domain.RunRunning, ReasoningEffort: req.ReasoningEffort, CreatedAt: now, StartedAt: now,
		Diagnostics: req.Diagnostics.Normalized(), TraceOrigin: domain.TraceOrigin{Traceparent: observability.Traceparent(r.Context())},
	}
	if err := s.store.CreateConversationTurnWithMessage(r.Context(), turn, trigger); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	input := selfreview.Input{
		RunID:            runID,
		TurnID:           turn.ID,
		TriggerMessageID: trigger.ID,
		ConversationID:   conversationID,
		AgentID:          agentID,
		ReasoningEffort:  req.ReasoningEffort,
		Prompt:           req.Prompt,
	}
	s.startManagedRun(runID, turn.TraceOrigin, func(runCtx context.Context) {
		defer s.wakeNextTurnWhileRunning(conversationID, agentID)
		_, _ = selfreview.Run(runCtx, s.runtime, input)
	})
	writeJSON(w, http.StatusOK, map[string]any{"run": map[string]any{
		"id":             runID,
		"conversationId": conversationID,
		"agentId":        agentID,
		"status":         string(domain.RunQueued),
	}})
}

func (s *Server) handleCompatCreateContextCompression(w http.ResponseWriter, r *http.Request, conversationID domain.ID) {
	var req compatCreateContextCompressionRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var valid bool
	r, valid = requestDiagnostics(w, r, req.Diagnostics)
	if !valid {
		return
	}
	if s.runtime == nil {
		writeError(w, http.StatusServiceUnavailable, fmt.Errorf("上下文压缩服务暂不可用"))
		return
	}
	conversation, err := s.store.GetConversation(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	agentID := strings.TrimSpace(req.AgentID)
	if agentID == "" || agentID == "group" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请先选择需要压缩上下文的员工"))
		return
	}
	if !conversationHasAgent(conversation, agentID) {
		writeError(w, http.StatusBadRequest, fmt.Errorf("当前会话中没有这个员工"))
		return
	}
	runs, err := s.store.ListRunsByConversation(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	for _, existing := range runs {
		if existing.AgentID != agentID {
			continue
		}
		switch existing.Status {
		case domain.RunQueued, domain.RunRunning, domain.RunWaitingPermission, domain.RunCancelling:
			writeError(w, http.StatusConflict, fmt.Errorf("该员工正在工作，请稍后再试"))
			return
		}
	}
	now := time.Now().UTC()
	trigger := domain.Message{ID: domain.NewID("msg"), ConversationID: conversationID, AgentID: agentID, Role: domain.RoleSystem, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "<system message> 用户启动了手动上下文压缩。"}}, ContextOnly: true, CreatedAt: now}
	turn := domain.ConversationTurn{
		ID: domain.NewID("turn"), ConversationID: conversationID, AgentID: agentID, TriggerMessageID: trigger.ID,
		Source: domain.ConversationTurnSource{Kind: domain.ConversationTurnSourceSystemAction, Channel: "context_compression", SourceMessageID: trigger.ID},
		Status: domain.RunRunning, ReasoningEffort: req.ReasoningEffort, CreatedAt: now, StartedAt: now,
		Diagnostics: req.Diagnostics.Normalized(), TraceOrigin: domain.TraceOrigin{Traceparent: observability.Traceparent(r.Context())},
	}
	if err := s.store.CreateConversationTurnWithMessage(r.Context(), turn, trigger); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	run := domain.Run{
		ID:             domain.NewID("run"),
		ConversationID: conversationID,
		AgentID:        agentID,
		TurnID:         turn.ID,
		Status:         domain.RunQueued,
		CreatedAt:      now,
		Diagnostics:    turn.Diagnostics, TraceOrigin: turn.TraceOrigin,
	}
	if err := s.store.CreateRun(r.Context(), run); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.startManagedRun(run.ID, turn.TraceOrigin, func(runCtx context.Context) {
		defer s.wakeNextTurnWhileRunning(conversationID, agentID)
		_, _ = s.runtime.CompressAgentContext(runCtx, run, req.ReasoningEffort)
	})
	writeJSON(w, http.StatusOK, map[string]any{"run": map[string]any{
		"id":             run.ID,
		"conversationId": conversationID,
		"agentId":        agentID,
		"status":         string(domain.RunQueued),
	}})
}

func (s *Server) handleCompatRunAction(w http.ResponseWriter, r *http.Request) {
	id, action, ok := splitNestedPath(r.URL.Path, "/api/runs/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	switch {
	case r.Method == http.MethodPost && action == "cancel":
		cancel := s.getRunCancel(domain.ID(id))
		if cancel != nil {
			cancel()
			writeJSON(w, http.StatusOK, map[string]any{"run": map[string]any{"id": id, "status": string(domain.RunCancelling)}})
			return
		}
		run, err := s.store.GetRun(r.Context(), domain.ID(id))
		if err != nil {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"run": map[string]any{"id": run.ID, "status": run.Status}})
	case r.Method == http.MethodGet && action == "events":
		after, _ := strconv.Atoi(r.URL.Query().Get("after"))
		s.streamRunEvents(w, r, domain.ID(id), after)
	default:
		http.NotFound(w, r)
	}
}
