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
	"nocode_go/internal/domain"
	"nocode_go/internal/employees"
	"nocode_go/internal/groups"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
	"nocode_go/internal/teammanager"
	"nocode_go/internal/teams"
)

func (s *Server) handleCompatListConversations(w http.ResponseWriter, r *http.Request) {
	conversations, err := s.store.ListConversations(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	sort.Slice(conversations, func(i, j int) bool {
		return conversations[i].UpdatedAt.After(conversations[j].UpdatedAt)
	})
	items := make([]map[string]any, 0, len(conversations))
	for _, conversation := range conversations {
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
	teamName, err := validateCreateConversationTeamName(req.Title)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	workspacePath := defaultString(req.WorkspacePath, ".")
	teamConfig, err := teammanager.New(s.store).Resolve(r.Context(), req.TeamTemplateID)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("unknown team template: %s", req.TeamTemplateID))
		return
	}
	if err := validateCreateConversationTeamTemplate(teamConfig); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	now := time.Now().UTC()
	manager := teammanager.New(s.store)
	conversationTeam, err := manager.ConversationTeamFromConfig(r.Context(), teamConfig)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.ensureUniqueConversationTeamName(r.Context(), workspacePath, teamName, ""); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, errDuplicateTeamName) {
			status = http.StatusConflict
		}
		writeError(w, status, err)
		return
	}
	conversationTeam.Name = teamName
	participants, err := manager.InitialParticipants(r.Context(), conversationTeam, now)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	conversationID := domain.NewID("conv")
	conversation := domain.Conversation{
		ID:            conversationID,
		Kind:          domain.ConversationKindTeam,
		Title:         teamName,
		ThreadID:      domain.NewID("thread"),
		Team:          conversationTeam,
		Participants:  participants,
		WorkspacePath: workspacePath,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	conversation, err = groups.AssignConversationGroupID(r.Context(), s.store, conversation)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	conversation, err = teams.AssignTeamID(r.Context(), s.store, conversation)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	conversation, err = employees.BindConversationParticipants(r.Context(), s.store, conversation, now)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if err := s.store.CreateConversation(r.Context(), conversation); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversation": conversationPayload(conversation)})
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
		after, _ := strconv.Atoi(r.URL.Query().Get("after"))
		s.streamConversationEvents(w, r, conversationID, after)
	case r.Method == http.MethodDelete && len(parts) == 1:
		s.handleCompatDeleteConversation(w, r, conversationID)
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
	if turnLimit := parseTurnLimit(r); turnLimit > 0 {
		page, err := s.store.ListConversationTurnPage(r.Context(), conversationID, store.ConversationTurnPageOptions{
			Limit:  turnLimit,
			Before: r.URL.Query().Get("before"),
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, conversationTurnPagePayload(conversation, page))
		return
	}
	messages, err := s.store.ListMessages(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	runs, err := s.store.ListRunsByConversation(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	sort.Slice(runs, func(i, j int) bool {
		return runs[i].CreatedAt.Before(runs[j].CreatedAt)
	})
	messagePayloads := make([]map[string]any, 0, len(messages))
	for _, message := range messages {
		if message.Role == domain.RoleTool {
			continue
		}
		messagePayloads = append(messagePayloads, messagePayload(message))
	}
	runPayloads := make([]map[string]any, 0, len(runs))
	for _, run := range runs {
		events, _ := s.store.ListRunEvents(r.Context(), run.ID)
		runPayloads = append(runPayloads, runSnapshotPayload(run, events))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"conversation": conversationPayload(conversation),
		"messages":     messagePayloads,
		"runs":         runPayloads,
	})
}

func (s *Server) handleCompatDeleteConversation(w http.ResponseWriter, r *http.Request, conversationID domain.ID) {
	if err := s.store.DeleteConversation(r.Context(), conversationID); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if s.runtime != nil {
		s.runtime.DeleteSession(conversationID)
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
	conversation.Title = defaultString(req.Title, conversation.Title)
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
		Description           *string                   `json:"description,omitempty"`
		CollaborationProtocol *string                   `json:"collaborationProtocol,omitempty"`
		AgentTypes            []domain.TeamAgentConfig  `json:"agentTypes,omitempty"`
		RestoreDefaults       bool                      `json:"restoreDefaults,omitempty"`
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
	if strings.TrimSpace(req.Content) == "" && len(req.Attachments) == 0 {
		writeError(w, http.StatusBadRequest, fmt.Errorf("message content or image attachment is required"))
		return
	}
	content := []domain.ContentBlock{}
	if req.Content != "" {
		content = append(content, domain.ContentBlock{Type: domain.ContentText, Text: req.Content})
	}
	for _, attachment := range req.Attachments {
		if attachment.Type == "image" && attachment.DataURL != "" {
			content = append(content, domain.ContentBlock{Type: domain.ContentImageURL, ImageURL: attachment.DataURL})
		}
	}
	result, err := s.gateway.DeliverUserMessage(r.Context(), conversationID, agentID, content, req.ReasoningEffort, req.ToolPermissionMode)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if err := autoUpdateConversationTitle(r.Context(), s.store, conversation, req.Content); err != nil {
		// 标题自动更新非关键路径，失败仅日志，不阻断响应
	}
	response := map[string]any{"message": messagePayload(result.Message)}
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
	if strings.TrimSpace(req.Content) == "" && len(req.Attachments) == 0 {
		writeError(w, http.StatusBadRequest, fmt.Errorf("message content or image attachment is required"))
		return
	}
	content := []domain.ContentBlock{}
	if req.Content != "" {
		content = append(content, domain.ContentBlock{Type: domain.ContentText, Text: req.Content})
	}
	for _, attachment := range req.Attachments {
		if attachment.Type == "image" && attachment.DataURL != "" {
			content = append(content, domain.ContentBlock{Type: domain.ContentImageURL, ImageURL: attachment.DataURL})
		}
	}
	message := domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: conversationID,
		AgentID:        agentID,
		Role:           domain.RoleUser,
		Content:        content,
		CreatedAt:      time.Now().UTC(),
	}
	if err := s.inbox.Add(r.Context(), message); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": messagePayload(message)})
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
	runID := domain.NewID("run")
	agentID := req.AgentID
	if agentID == "" {
		agentID = domain.ID(conversationDefaultAgentID(conversation))
	}
	if !conversationHasAgent(conversation, string(agentID)) {
		writeError(w, http.StatusBadRequest, fmt.Errorf("Agent is not in this conversation: %s", agentID))
		return
	}
	input := runtime.RunInput{
		RunID:              runID,
		ConversationID:     conversationID,
		AgentID:            agentID,
		MessageID:          req.MessageID,
		ReasoningEffort:    req.ReasoningEffort,
		ToolPermissionMode: req.ToolPermissionMode,
	}
	s.StartTrackedRun(runID, input)
	writeJSON(w, http.StatusOK, map[string]any{"run": map[string]any{
		"id":             runID,
		"conversationId": conversationID,
		"agentId":        agentID,
		"status":         string(domain.RunQueued),
	}})
}

func (s *Server) handleCompatCreateSelfReview(w http.ResponseWriter, r *http.Request, conversationID domain.ID) {
	var req compatCreateSelfReviewRequest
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
	agentID := strings.TrimSpace(req.AgentID)
	if agentID == "" {
		agentID = conversationDefaultAgentID(conversation)
	}
	if !conversationHasAgent(conversation, agentID) {
		writeError(w, http.StatusBadRequest, fmt.Errorf("Agent is not in this conversation: %s", agentID))
		return
	}
	runID := domain.NewID("run")
	input := selfreview.Input{
		RunID:           runID,
		ConversationID:  conversationID,
		AgentID:         agentID,
		ReasoningEffort: req.ReasoningEffort,
		Prompt:          req.Prompt,
	}
	runCtx, cancel := context.WithCancel(context.Background())
	s.setRunCancel(runID, cancel)
	go func() {
		defer s.clearRunCancel(runID)
		_, _ = selfreview.Run(runCtx, s.runtime, input)
	}()
	writeJSON(w, http.StatusOK, map[string]any{"run": map[string]any{
		"id":             runID,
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
