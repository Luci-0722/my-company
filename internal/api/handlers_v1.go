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

	"nocode_go/internal/domain"
	"nocode_go/internal/employees"
	"nocode_go/internal/groups"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
	"nocode_go/internal/teammanager"
	"nocode_go/internal/teams"
)

func (s *Server) handleCreateConversation(w http.ResponseWriter, r *http.Request) {
	var req createConversationRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	teamName, err := validateCreateConversationTeamName(req.Title)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	now := time.Now().UTC()
	teamConfig, err := teammanager.New(s.store).Resolve(r.Context(), req.TeamTemplateID)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("unknown team template: %s", req.TeamTemplateID))
		return
	}
	if err := validateCreateConversationTeamTemplate(teamConfig); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	manager := teammanager.New(s.store)
	conversationTeam, err := manager.ConversationTeamFromConfig(r.Context(), teamConfig)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.ensureUniqueConversationTeamName(r.Context(), req.WorkspacePath, teamName, ""); err != nil {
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
		WorkspacePath: req.WorkspacePath,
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
	writeJSON(w, http.StatusCreated, map[string]any{"conversation": conversation})
}

func (s *Server) handleListConversations(w http.ResponseWriter, r *http.Request) {
	conversations, err := s.store.ListConversations(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	sort.Slice(conversations, func(i, j int) bool {
		return conversations[i].UpdatedAt.After(conversations[j].UpdatedAt)
	})
	writeJSON(w, http.StatusOK, map[string]any{"conversations": conversations})
}

func (s *Server) handleConversationAction(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/v1/conversations/")
	if rest == r.URL.Path || rest == "" {
		http.NotFound(w, r)
		return
	}
	parts := strings.Split(rest, "/")
	switch {
	case r.Method == http.MethodGet && len(parts) == 1 && parts[0] != "":
		s.handleGetConversation(w, r, domain.ID(parts[0]))
	case r.Method == http.MethodPost && len(parts) == 2 && parts[1] == "messages":
		s.handleAddMessage(w, r, domain.ID(parts[0]))
	case r.Method == http.MethodPost && len(parts) == 2 && parts[1] == "pending-inputs":
		s.handleAddPendingInput(w, r, domain.ID(parts[0]))
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handleGetConversation(w http.ResponseWriter, r *http.Request, conversationID domain.ID) {
	conversation, err := s.store.GetConversation(r.Context(), conversationID)
	if err != nil {
		status := http.StatusInternalServerError
		if err == store.ErrNotFound {
			status = http.StatusNotFound
		}
		writeError(w, status, err)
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
	writeJSON(w, http.StatusOK, map[string]any{
		"conversation": conversation,
		"messages":     messages,
	})
}

func (s *Server) handleAddMessage(w http.ResponseWriter, r *http.Request, conversationID domain.ID) {
	var req createMessageRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	conversation, err := s.store.GetConversation(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	now := time.Now().UTC()
	message := domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: conversationID,
		AgentID:        conversationDefaultAgentID(conversation),
		Role:           domain.RoleUser,
		Content:        []domain.ContentBlock{{Type: domain.ContentText, Text: req.Text}},
		CreatedAt:      now,
	}
	if err := s.store.AddMessage(r.Context(), message); err != nil {
		status := http.StatusInternalServerError
		if err == store.ErrNotFound {
			status = http.StatusNotFound
		}
		writeError(w, status, err)
		return
	}
	if err := autoUpdateConversationTitle(r.Context(), s.store, conversation, req.Text); err != nil {
		// 标题自动更新非关键路径，失败仅日志，不阻断响应
	}
	writeJSON(w, http.StatusCreated, map[string]any{"message": message})
}

func (s *Server) handleAddPendingInput(w http.ResponseWriter, r *http.Request, conversationID domain.ID) {
	var req createPendingInputRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(req.Text) == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("message text is required"))
		return
	}
	conversation, err := s.store.GetConversation(r.Context(), conversationID)
	if err != nil {
		status := http.StatusInternalServerError
		if err == store.ErrNotFound {
			status = http.StatusNotFound
		}
		writeError(w, status, err)
		return
	}
	agentID := strings.TrimSpace(req.AgentID)
	if agentID == "" {
		agentID = conversationDefaultAgentID(conversation)
	}
	if !conversationHasAgent(conversation, agentID) {
		writeError(w, http.StatusBadRequest, fmt.Errorf("Agent is not in this conversation: %s", agentID))
		return
	}
	message := domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: conversationID,
		AgentID:        agentID,
		Role:           domain.RoleUser,
		Content:        []domain.ContentBlock{{Type: domain.ContentText, Text: req.Text}},
		CreatedAt:      time.Now().UTC(),
	}
	if err := s.inbox.Add(r.Context(), message); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"message": message})
}

func (s *Server) handleCreateRun(w http.ResponseWriter, r *http.Request) {
	var req createRunRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	runID := domain.NewID("run")
	input := runtime.RunInput{
		RunID:              runID,
		ConversationID:     req.ConversationID,
		AgentID:            req.AgentID,
		MessageID:          req.MessageID,
		ReasoningEffort:    req.ReasoningEffort,
		ToolPermissionMode: req.ToolPermissionMode,
	}
	s.StartTrackedRun(runID, input)
	writeJSON(w, http.StatusAccepted, map[string]any{"runId": runID})
}

func (s *Server) handleRunAction(w http.ResponseWriter, r *http.Request) {
	id, action, ok := splitNestedPath(r.URL.Path, "/v1/runs/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	switch action {
	case "state":
		if r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		s.handleGetRun(w, r, domain.ID(id))
	case "events":
		if r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("stream") == "false" {
			s.handleListRunEvents(w, r, domain.ID(id))
			return
		}
		s.handleStreamRunEvents(w, r, domain.ID(id))
	case "cancel":
		if r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		s.handleCancelRun(w, r, domain.ID(id))
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handleGetRun(w http.ResponseWriter, r *http.Request, runID domain.ID) {
	run, err := s.store.GetRun(r.Context(), runID)
	if err != nil {
		status := http.StatusInternalServerError
		if err == store.ErrNotFound {
			status = http.StatusNotFound
		}
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"run": run})
}

func (s *Server) handleCancelRun(w http.ResponseWriter, r *http.Request, runID domain.ID) {
	cancel := s.getRunCancel(runID)
	if cancel == nil {
		writeError(w, http.StatusNotFound, store.ErrNotFound)
		return
	}
	cancel()
	writeJSON(w, http.StatusAccepted, map[string]any{"runId": runID, "status": "cancelling"})
}

func (s *Server) handleListRunEvents(w http.ResponseWriter, r *http.Request, runID domain.ID) {
	events, err := s.store.ListRunEvents(r.Context(), runID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": events})
}

func (s *Server) handleStreamRunEvents(w http.ResponseWriter, r *http.Request, runID domain.ID) {
	s.streamRunEvents(w, r, runID, 0)
}

func (s *Server) streamRunEvents(w http.ResponseWriter, r *http.Request, runID domain.ID, after int) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("streaming unsupported"))
		return
	}

	replay, err := s.store.ListRunEvents(r.Context(), runID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if after > len(replay) {
		after = len(replay)
	}
	for _, event := range replay[after:] {
		writeSSE(w, event)
	}
	flusher.Flush()

	ch, cancel := s.events.Subscribe(runID)
	defer cancel()
	for {
		select {
		case <-r.Context().Done():
			return
		case event := <-ch:
			writeSSE(w, event)
			flusher.Flush()
		}
	}
}

func (s *Server) streamConversationEvents(w http.ResponseWriter, r *http.Request, conversationID domain.ID, after int) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("streaming unsupported"))
		return
	}

	replay, err := s.conversationEvents(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if after > len(replay) {
		after = len(replay)
	}
	for _, event := range replay[after:] {
		writeSSE(w, event)
	}
	flusher.Flush()

	ch, cancel := s.events.SubscribeConversation(conversationID)
	defer cancel()
	for {
		select {
		case <-r.Context().Done():
			return
		case event := <-ch:
			writeSSE(w, event)
			flusher.Flush()
		}
	}
}

func (s *Server) conversationEvents(ctx context.Context, conversationID domain.ID) ([]domain.Event, error) {
	runs, err := s.store.ListRunsByConversation(ctx, conversationID)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Event, 0)
	for _, run := range runs {
		events, err := s.store.ListRunEvents(ctx, run.ID)
		if err != nil {
			return nil, err
		}
		for _, event := range events {
			if event.ConversationID == "" {
				event.ConversationID = conversationID
			}
			out = append(out, event)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out, nil
}

func parseTurnLimit(r *http.Request) int {
	raw := strings.TrimSpace(r.URL.Query().Get("turnLimit"))
	if raw == "" {
		return 0
	}
	limit, err := strconv.Atoi(raw)
	if err != nil || limit <= 0 {
		return 0
	}
	return limit
}

// autoUpdateConversationTitle 在第一条用户消息到达时将会话标题设为消息内容。
// 只在标题仍为默认值"新会话"时生效，避免覆盖用户自定义标题。
func autoUpdateConversationTitle(ctx context.Context, store store.Store, conversation domain.Conversation, text string) error {
	if conversation.Title != "新会话" || text == "" {
		return nil
	}
	title := strings.TrimSpace(text)
	if idx := strings.IndexAny(title, "\n\r"); idx >= 0 {
		title = title[:idx]
	}
	if len([]rune(title)) > 80 {
		title = string([]rune(title)[:80]) + "…"
	}
	if title == "" {
		return nil
	}
	conversation.Title = title
	conversation.UpdatedAt = time.Now().UTC()
	return store.UpdateConversation(ctx, conversation)
}
