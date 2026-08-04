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

	"nocode_go/internal/application/teamcreation"
	"nocode_go/internal/domain"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

func (s *Server) handleCreateConversation(w http.ResponseWriter, r *http.Request) {
	var req createConversationRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	conversation, err := teamcreation.Create(r.Context(), s.store, teamcreation.Input{
		WorkspacePath:  req.WorkspacePath,
		TeamName:       req.Title,
		CreationMode:   req.CreationMode,
		TeamTemplateID: req.TeamTemplateID,
		Now:            time.Now().UTC(),
	})
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, teamcreation.ErrDuplicateTeamName) {
			status = http.StatusConflict
		}
		writeError(w, status, err)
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
	case r.Method == http.MethodGet && len(parts) == 3 && parts[1] == "employees" && parts[2] == "draft":
		s.handleConversationEmployeeDraft(w, r, domain.ID(parts[0]))
	case r.Method == http.MethodPost && len(parts) == 2 && parts[1] == "employees":
		s.handleCreateConversationEmployee(w, r, domain.ID(parts[0]))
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
	if len(conversation.Participants) == 0 {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请先为团队创建一名员工"))
		return
	}
	result, err := s.gateway.DeliverUserMessage(r.Context(), conversationID, conversationDefaultAgentID(conversation), []domain.ContentBlock{{Type: domain.ContentText, Text: req.Text}}, "", runtime.ToolPermissionFullAccess)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if err := autoUpdateConversationTitle(r.Context(), s.store, conversation, req.Text); err != nil {
		// 标题自动更新非关键路径，失败仅日志，不阻断响应
	}
	response := map[string]any{"message": result.Message, "turnId": result.TurnID}
	if result.RunID != "" {
		response["run"] = map[string]any{"id": result.RunID, "turnId": result.TurnID, "agentId": result.Message.AgentID, "status": domain.RunQueued}
	}
	writeJSON(w, http.StatusCreated, response)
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
	result, err := s.gateway.DeliverUserMessage(r.Context(), conversationID, agentID, []domain.ContentBlock{{Type: domain.ContentText, Text: req.Text}}, req.ReasoningEffort, req.ToolPermissionMode)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"message": result.Message, "turnId": result.TurnID, "runId": result.RunID})
}

func (s *Server) handleCreateRun(w http.ResponseWriter, r *http.Request) {
	var req createRunRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	turnID, err := s.turnIDForMessage(r.Context(), req.ConversationID, req.MessageID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	run, err := s.startOrGetTurnRun(r.Context(), turnID, req.ReasoningEffort, req.ToolPermissionMode)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"runId": run.ID, "turnId": turnID, "status": run.Status})
}

func (s *Server) startOrGetTurnRun(ctx context.Context, turnID domain.ID, reasoningEffort, toolPermissionMode string) (domain.Run, error) {
	turn, err := s.store.GetConversationTurn(ctx, turnID)
	if err != nil {
		return domain.Run{}, err
	}
	runs, err := s.store.ListRunsByConversation(ctx, turn.ConversationID)
	if err != nil {
		return domain.Run{}, err
	}
	for _, run := range runs {
		if run.TurnID == turnID {
			return run, nil
		}
	}
	if turn.Status != domain.RunQueued {
		return domain.Run{}, fmt.Errorf("会话轮次当前不可启动")
	}
	turn.ReasoningEffort = reasoningEffort
	turn.ToolPermissionMode = toolPermissionMode
	if err := s.store.UpdateConversationTurn(ctx, turn); err != nil {
		return domain.Run{}, err
	}
	runID, startedTurnID, err := s.gateway.StartNextTurn(ctx, turn.ConversationID, turn.AgentID)
	if err != nil {
		return domain.Run{}, err
	}
	if runID == "" || startedTurnID != turnID {
		return domain.Run{ConversationID: turn.ConversationID, AgentID: turn.AgentID, TurnID: turnID, Status: domain.RunQueued, CreatedAt: turn.CreatedAt}, nil
	}
	return s.store.GetRun(ctx, runID)
}

func (s *Server) turnIDForMessage(ctx context.Context, conversationID, messageID domain.ID) (domain.ID, error) {
	messages, err := s.store.ListMessages(ctx, conversationID)
	if err != nil {
		return "", err
	}
	for _, message := range messages {
		if message.ID == messageID && message.TurnID != "" {
			return message.TurnID, nil
		}
	}
	return "", fmt.Errorf("消息未关联会话轮次")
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

func (s *Server) streamConversationEvents(w http.ResponseWriter, r *http.Request, conversationID domain.ID, after int64) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("streaming unsupported"))
		return
	}

	// 先订阅再回放，配合持久化序号消除快照和 SSE 建连之间的事件缺口。
	ch, cancel := s.events.SubscribeConversation(conversationID)
	defer cancel()
	replay, err := s.store.ListConversationEventsAfter(r.Context(), conversationID, after)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	seen := make(map[domain.ID]bool, len(replay))
	cursor := after
	for _, event := range replay {
		seen[event.ID] = true
		writeSSE(w, event)
		if event.Sequence > cursor {
			cursor = event.Sequence
		}
	}
	flusher.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case event := <-ch:
			persisted, replayErr := s.store.ListConversationEventsAfter(r.Context(), conversationID, cursor)
			if replayErr != nil {
				return
			}
			persistedMessageIDs := make(map[domain.ID]bool)
			for _, persistedEvent := range persisted {
				if messageID := messageAddedEventID(persistedEvent); messageID != "" {
					persistedMessageIDs[messageID] = true
				}
				if !seen[persistedEvent.ID] {
					seen[persistedEvent.ID] = true
					writeSSE(w, persistedEvent)
				}
				if persistedEvent.Sequence > cursor {
					cursor = persistedEvent.Sequence
				}
			}
			messageAlreadyReplayed := false
			if messageID := messageAddedEventID(event); messageID != "" {
				messageAlreadyReplayed = persistedMessageIDs[messageID]
			}
			if !seen[event.ID] && !messageAlreadyReplayed {
				seen[event.ID] = true
				writeSSE(w, event)
			}
			flusher.Flush()
		}
	}
}

func messageAddedEventID(event domain.Event) domain.ID {
	if event.Type != domain.EventMessageAdded {
		return ""
	}
	payload, ok := event.Payload.(map[string]any)
	if !ok {
		return ""
	}
	switch message := payload["message"].(type) {
	case domain.Message:
		return message.ID
	case *domain.Message:
		return message.ID
	case map[string]any:
		id, _ := message["id"].(string)
		return domain.ID(id)
	default:
		return ""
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
