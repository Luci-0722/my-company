package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"nocode_go/internal/catalog"
	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/permissions"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

// Server 承载 NoCode Go 后端的 HTTP API。
type Server struct {
	store       store.Store
	events      *events.MemoryBus
	permissions *permissions.InteractiveService
	runtime     *runtime.Runtime
	mu          sync.Mutex
	runCancels  map[domain.ID]context.CancelFunc
}

// NewServer 创建 HTTP API server。
func NewServer(store store.Store, events *events.MemoryBus, runtime *runtime.Runtime, permissions *permissions.InteractiveService) *Server {
	return &Server{
		store:       store,
		events:      events,
		permissions: permissions,
		runtime:     runtime,
		runCancels:  make(map[domain.ID]context.CancelFunc),
	}
}

// Routes 返回 API 路由。
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.HandleFunc("GET /v1/conversations", s.handleListConversations)
	mux.HandleFunc("POST /v1/conversations", s.handleCreateConversation)
	mux.HandleFunc("GET /v1/conversations/", s.handleConversationAction)
	mux.HandleFunc("POST /v1/conversations/", s.handleConversationAction)
	mux.HandleFunc("POST /v1/runs", s.handleCreateRun)
	mux.HandleFunc("POST /v1/runs/", s.handleRunAction)
	mux.HandleFunc("GET /v1/runs/", s.handleRunAction)
	mux.HandleFunc("GET /v1/permissions", s.handleListPermissions)
	mux.HandleFunc("POST /v1/permissions/", s.handlePermissionAction)
	mux.HandleFunc("GET /api/settings/model", s.handleCompatModelSettings)
	mux.HandleFunc("PUT /api/settings/model", s.handleCompatSaveModelSettings)
	mux.HandleFunc("GET /api/settings/proxy", s.handleCompatProxySettings)
	mux.HandleFunc("PUT /api/settings/proxy", s.handleCompatSaveProxySettings)
	mux.HandleFunc("GET /api/settings/mcp", s.handleCompatMcpSettings)
	mux.HandleFunc("PUT /api/settings/mcp", s.handleCompatSaveMcpSettings)
	mux.HandleFunc("POST /api/settings/models/fetch", s.handleCompatFetchModels)
	mux.HandleFunc("GET /api/settings/models", s.handleCompatListModels)
	mux.HandleFunc("GET /api/agent-options", s.handleCompatAgentOptions)
	mux.HandleFunc("GET /api/skills", s.handleCompatSkills)
	mux.HandleFunc("GET /api/workspace-options", s.handleCompatWorkspaceOptions)
	mux.HandleFunc("POST /api/workspace-options/pick-directory", s.handleCompatPickWorkspace)
	mux.HandleFunc("GET /api/channels", s.handleCompatChannels)
	mux.HandleFunc("POST /api/channels/weixin/connect", s.handleCompatWeixin)
	mux.HandleFunc("POST /api/channels/weixin/disconnect", s.handleCompatWeixin)
	mux.HandleFunc("POST /api/channels/weixin/poll-login", s.handleCompatWeixinPoll)
	mux.HandleFunc("GET /api/conversations", s.handleCompatListConversations)
	mux.HandleFunc("POST /api/conversations", s.handleCompatCreateConversation)
	mux.HandleFunc("GET /api/conversations/", s.handleCompatConversationAction)
	mux.HandleFunc("POST /api/conversations/", s.handleCompatConversationAction)
	mux.HandleFunc("PATCH /api/conversations/", s.handleCompatConversationAction)
	mux.HandleFunc("DELETE /api/conversations/", s.handleCompatConversationAction)
	mux.HandleFunc("GET /api/runs/", s.handleCompatRunAction)
	mux.HandleFunc("POST /api/runs/", s.handleCompatRunAction)
	return withCORS(mux)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func (s *Server) handleCreateConversation(w http.ResponseWriter, r *http.Request) {
	var req createConversationRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:            domain.NewID("conv"),
		Title:         defaultString(req.Title, "新会话"),
		ThreadID:      domain.NewID("thread"),
		AgentType:     defaultString(req.AgentType, "main"),
		WorkspacePath: req.WorkspacePath,
		ModelName:     req.ModelName,
		CreatedAt:     now,
		UpdatedAt:     now,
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
	now := time.Now().UTC()
	message := domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: conversationID,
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
		RunID:           runID,
		ConversationID:  req.ConversationID,
		MessageID:       req.MessageID,
		ModelName:       req.ModelName,
		ReasoningEffort: req.ReasoningEffort,
	}
	runCtx, cancel := context.WithCancel(context.Background())
	s.setRunCancel(runID, cancel)
	go func() {
		defer s.clearRunCancel(runID)
		_, _ = s.runtime.Run(runCtx, input)
	}()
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

func (s *Server) handleCompatListConversations(w http.ResponseWriter, r *http.Request) {
	conversations, err := s.store.ListConversations(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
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
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:            domain.NewID("conv"),
		Title:         defaultString(req.Title, "新会话"),
		ThreadID:      domain.NewID("thread"),
		AgentType:     defaultString(req.AgentType, "main"),
		WorkspacePath: defaultString(req.WorkspacePath, "."),
		CreatedAt:     now,
		UpdatedAt:     now,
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
	case r.Method == http.MethodDelete && len(parts) == 1:
		s.handleCompatDeleteConversation(w, r, conversationID)
	case r.Method == http.MethodPatch && len(parts) == 1:
		s.handleCompatRenameConversation(w, r, conversationID)
	case r.Method == http.MethodPost && len(parts) == 2 && parts[1] == "messages":
		s.handleCompatCreateMessage(w, r, conversationID)
	case r.Method == http.MethodPost && len(parts) == 2 && parts[1] == "runs":
		s.handleCompatCreateRun(w, r, conversationID)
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

func (s *Server) handleCompatCreateMessage(w http.ResponseWriter, r *http.Request, conversationID domain.ID) {
	var req compatCreateMessageRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if _, err := s.store.GetConversation(r.Context(), conversationID); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if strings.TrimSpace(req.Content) == "" && len(req.Attachments) == 0 {
		writeError(w, http.StatusBadRequest, fmt.Errorf("message content or image attachment is required"))
		return
	}
	now := time.Now().UTC()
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
		Role:           domain.RoleUser,
		Content:        content,
		CreatedAt:      now,
	}
	if err := s.store.AddMessage(r.Context(), message); err != nil {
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
	if req.ModelName != "" {
		conversation.ModelName = req.ModelName
	}
	if req.ReasoningEffort != "" {
		conversation.ReasoningEffort = req.ReasoningEffort
	}
	_ = s.store.UpdateConversation(r.Context(), conversation)
	runID := domain.NewID("run")
	input := runtime.RunInput{
		RunID:           runID,
		ConversationID:  conversationID,
		MessageID:       req.MessageID,
		ModelName:       req.ModelName,
		ReasoningEffort: req.ReasoningEffort,
	}
	runCtx, cancel := context.WithCancel(context.Background())
	s.setRunCancel(runID, cancel)
	go func() {
		defer s.clearRunCancel(runID)
		_, _ = s.runtime.Run(runCtx, input)
	}()
	writeJSON(w, http.StatusOK, map[string]any{"run": map[string]any{
		"id":             runID,
		"conversationId": conversationID,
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

func (s *Server) handleCompatModelSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": modelSettingsPayload(settings.Model)})
}

func (s *Server) handleCompatSaveModelSettings(w http.ResponseWriter, r *http.Request) {
	var req compatSaveModelSettingsRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	providerName := defaultString(req.ProviderName, "custom")
	model := strings.TrimSpace(req.Model)
	if model == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("model is required"))
		return
	}
	settings.Model.ProviderName = providerName
	settings.Model.BaseURL = strings.TrimSpace(req.BaseURL)
	settings.Model.Model = model
	settings.Model.DefaultModel = providerName + "/" + model
	if req.Temperature != nil {
		settings.Model.Temperature = *req.Temperature
	}
	if req.MaxOutputTokens != nil {
		settings.Model.MaxOutputTokens = *req.MaxOutputTokens
	}
	if strings.TrimSpace(req.APIKey) != "" {
		settings.Model.APIKey = strings.TrimSpace(req.APIKey)
	}
	settings.Model.Providers = mergeProvider(settings.Model.Providers, domain.ProviderSettings{
		Name:             providerName,
		BaseURL:          settings.Model.BaseURL,
		APIKeyConfigured: settings.Model.APIKey != "",
		Enabled:          true,
	})
	if err := s.store.SaveSettings(r.Context(), settings); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.runtime.DefaultModel = settings.Model.DefaultModel
	writeJSON(w, http.StatusOK, map[string]any{"settings": modelSettingsPayload(settings.Model)})
}

func (s *Server) handleCompatProxySettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings.Proxy})
}

func (s *Server) handleCompatSaveProxySettings(w http.ResponseWriter, r *http.Request) {
	var req compatSaveProxySettingsRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	settings.Proxy = domain.ProxySettings{
		HTTP:    strings.TrimSpace(req.HTTP),
		HTTPS:   strings.TrimSpace(req.HTTPS),
		NoProxy: cleanStringList(req.NoProxy),
	}
	if err := s.store.SaveSettings(r.Context(), settings); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings.Proxy})
}

func (s *Server) handleCompatMcpSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings.MCP})
}

func (s *Server) handleCompatSaveMcpSettings(w http.ResponseWriter, r *http.Request) {
	var req domain.McpSettings
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	settings.MCP = normalizeMcpSettings(req)
	if err := s.store.SaveSettings(r.Context(), settings); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings.MCP})
}

func (s *Server) handleCompatFetchModels(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"models": []map[string]any{{"id": "gpt-5.4", "display_name": "gpt-5.4"}}})
}

func (s *Server) handleCompatListModels(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	modelID := defaultString(settings.Model.DefaultModel, "openai/gpt-5.4")
	parts := strings.SplitN(modelID, "/", 2)
	providerName := settings.Model.ProviderName
	rawModelID := settings.Model.Model
	if len(parts) == 2 {
		providerName = parts[0]
		rawModelID = parts[1]
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": []map[string]any{{"id": modelID, "display_name": modelID, "providerName": providerName, "modelId": rawModelID}}})
}

func (s *Server) handleCompatAgentOptions(w http.ResponseWriter, r *http.Request) {
	agents, err := catalog.DiscoverAgentOptions(workspacePathFromRequest(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"agents": agents})
}

func (s *Server) handleCompatSkills(w http.ResponseWriter, r *http.Request) {
	skills, err := catalog.DiscoverSkills(workspacePathFromRequest(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"skills": skills})
}

func (s *Server) handleCompatWorkspaceOptions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"workspaces": []map[string]string{{"path": ".", "label": "."}}})
}

func (s *Server) handleCompatPickWorkspace(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"path": nil})
}

func (s *Server) handleCompatChannels(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"channels": []any{}})
}

func (s *Server) handleCompatWeixin(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"channel": channelPayload("disconnected"), "status": map[string]any{"status": "unavailable"}})
}

func (s *Server) handleCompatWeixinPoll(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"channel": channelPayload("disconnected"), "status": map[string]any{"status": "unavailable"}})
}

func (s *Server) handleListPermissions(w http.ResponseWriter, r *http.Request) {
	if s.permissions == nil {
		writeJSON(w, http.StatusOK, map[string]any{"permissions": []permissions.Pending{}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"permissions": s.permissions.List()})
}

func (s *Server) handlePermissionAction(w http.ResponseWriter, r *http.Request) {
	id, action, ok := splitNestedPath(r.URL.Path, "/v1/permissions/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if s.permissions == nil {
		writeError(w, http.StatusNotFound, store.ErrNotFound)
		return
	}
	var req permissionDecisionRequest
	if err := readJSON(r, &req); err != nil && err != io.EOF {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	decision := permissions.Decision{Reason: req.Reason}
	switch action {
	case "approve":
		decision.Allowed = true
	case "reject":
		decision.Allowed = false
		if decision.Reason == "" {
			decision.Reason = "用户拒绝执行工具"
		}
	default:
		http.NotFound(w, r)
		return
	}
	if !s.permissions.Resolve(domain.ID(id), decision) {
		writeError(w, http.StatusNotFound, store.ErrNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"permissionId": id, "decision": decision})
}

type createConversationRequest struct {
	Title         string `json:"title"`
	AgentType     string `json:"agentType"`
	WorkspacePath string `json:"workspacePath"`
	ModelName     string `json:"modelName"`
}

type createMessageRequest struct {
	Text string `json:"text"`
}

type createRunRequest struct {
	ConversationID  domain.ID `json:"conversationId"`
	MessageID       domain.ID `json:"messageId"`
	ModelName       string    `json:"modelName"`
	ReasoningEffort string    `json:"reasoningEffort"`
}

type permissionDecisionRequest struct {
	Reason string `json:"reason"`
}

type compatSaveModelSettingsRequest struct {
	ProviderName    string   `json:"provider_name"`
	BaseURL         string   `json:"base_url"`
	APIKey          string   `json:"api_key"`
	Model           string   `json:"model"`
	Temperature     *float64 `json:"temperature"`
	MaxOutputTokens *int     `json:"max_output_tokens"`
}

type compatSaveProxySettingsRequest struct {
	HTTP    string   `json:"http"`
	HTTPS   string   `json:"https"`
	NoProxy []string `json:"no_proxy"`
}

type compatCreateConversationRequest struct {
	Title         string `json:"title"`
	AgentType     string `json:"agent_type"`
	WorkspacePath string `json:"workspace_path"`
}

type compatCreateRunRequest struct {
	MessageID       domain.ID `json:"message_id"`
	ModelName       string    `json:"model_name"`
	ReasoningEffort string    `json:"reasoning_effort"`
}

type compatCreateMessageRequest struct {
	Content     string                  `json:"content"`
	Attachments []compatImageAttachment `json:"attachments"`
}

type compatImageAttachment struct {
	Type     string `json:"type"`
	MimeType string `json:"mimeType"`
	DataURL  string `json:"dataUrl"`
	Name     string `json:"name"`
}

func readJSON(r *http.Request, out any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(out)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]any{"error": err.Error()})
}

func writeSSE(w http.ResponseWriter, event domain.Event) {
	data, _ := json.Marshal(agentEventPayload(event))
	fmt.Fprintf(w, "event: %s\n", event.Type)
	fmt.Fprintf(w, "data: %s\n\n", data)
}

func conversationPayload(conversation domain.Conversation) map[string]any {
	return map[string]any{
		"id":              conversation.ID,
		"title":           conversation.Title,
		"threadId":        conversation.ThreadID,
		"agentType":       defaultString(conversation.AgentType, "main"),
		"workspacePath":   conversation.WorkspacePath,
		"modelName":       conversation.ModelName,
		"reasoningEffort": conversation.ReasoningEffort,
		"createdAt":       conversation.CreatedAt,
		"updatedAt":       conversation.UpdatedAt,
	}
}

func messagePayload(message domain.Message) map[string]any {
	return map[string]any{
		"id":             message.ID,
		"conversationId": message.ConversationID,
		"role":           message.Role,
		"content":        contentText(message.Content),
		"attachments":    imageAttachments(message.Content),
		"createdAt":      message.CreatedAt,
		"runId":          emptyIDAsNil(message.RunID),
	}
}

func runSnapshotPayload(run domain.Run, events []domain.Event) map[string]any {
	eventPayloads := make([]map[string]any, 0, len(events))
	for _, event := range events {
		eventPayloads = append(eventPayloads, agentEventPayload(event))
	}
	return map[string]any{
		"id":             run.ID,
		"conversationId": run.ConversationID,
		"userMessageId":  run.UserMessageID,
		"status":         run.Status,
		"events":         eventPayloads,
	}
}

func agentEventPayload(event domain.Event) map[string]any {
	payload := map[string]any{
		"type":  event.Type,
		"runId": event.RunID,
	}
	if extra, ok := event.Payload.(map[string]any); ok {
		for key, value := range extra {
			payload[key] = value
		}
	}
	switch event.Type {
	case domain.EventToolCompleted:
		if _, ok := payload["resultSummary"]; !ok {
			payload["resultSummary"] = payload["content"]
		}
	case domain.EventToolFailed:
		payload["type"] = "tool.completed"
		if _, ok := payload["resultSummary"]; !ok {
			payload["resultSummary"] = payload["content"]
		}
	case domain.EventFileChanged:
		payload["changeType"] = "modified"
		payload["summary"] = "文件已修改"
	case domain.EventRunFailed:
		if _, ok := payload["error"]; !ok {
			payload["error"] = "run failed"
		}
	}
	return payload
}

func contentText(blocks []domain.ContentBlock) string {
	var builder strings.Builder
	for _, block := range blocks {
		if block.Type == domain.ContentText {
			builder.WriteString(block.Text)
		}
	}
	return builder.String()
}

func imageAttachments(blocks []domain.ContentBlock) []map[string]any {
	attachments := []map[string]any{}
	for _, block := range blocks {
		if block.Type != domain.ContentImageURL {
			continue
		}
		attachments = append(attachments, map[string]any{
			"type":     "image",
			"mimeType": "image/*",
			"dataUrl":  block.ImageURL,
		})
	}
	return attachments
}

func modelSettingsPayload(settings domain.ModelSettings) map[string]any {
	if settings.ProviderName == "" {
		settings = domain.DefaultSettings().Model
	}
	providers := settings.Providers
	if len(providers) == 0 {
		providers = []domain.ProviderSettings{{
			Name:             settings.ProviderName,
			BaseURL:          settings.BaseURL,
			APIKeyConfigured: settings.APIKey != "",
			Enabled:          true,
		}}
	}
	return map[string]any{
		"providerName":     settings.ProviderName,
		"baseUrl":          settings.BaseURL,
		"model":            settings.Model,
		"defaultModel":     settings.DefaultModel,
		"apiKeyConfigured": settings.APIKey != "",
		"temperature":      settings.Temperature,
		"maxOutputTokens":  settings.MaxOutputTokens,
		"providers":        providers,
	}
}

func mergeProvider(providers []domain.ProviderSettings, next domain.ProviderSettings) []domain.ProviderSettings {
	out := make([]domain.ProviderSettings, 0, len(providers)+1)
	found := false
	for _, provider := range providers {
		provider.Enabled = provider.Name == next.Name
		if provider.Name == next.Name {
			provider = next
			found = true
		}
		out = append(out, provider)
	}
	if !found {
		out = append(out, next)
	}
	return out
}

func cleanStringList(items []string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		if cleaned := strings.TrimSpace(item); cleaned != "" {
			out = append(out, cleaned)
		}
	}
	return out
}

func normalizeMcpSettings(settings domain.McpSettings) domain.McpSettings {
	servers := make([]domain.McpServerSettings, 0, len(settings.Servers))
	for _, server := range settings.Servers {
		server.Name = strings.TrimSpace(server.Name)
		if server.Name == "" {
			continue
		}
		server.Type = strings.TrimSpace(server.Type)
		if server.Type == "" {
			server.Type = "stdio"
		}
		server.Args = cleanStringList(server.Args)
		server.PassEnv = cleanStringList(server.PassEnv)
		servers = append(servers, server)
	}
	return domain.McpSettings{Servers: servers}
}

func channelPayload(status string) map[string]any {
	return map[string]any{
		"id":        "weixin",
		"label":     "微信",
		"status":    status,
		"detail":    "Go 后端暂未实现微信通道",
		"qrUrl":     "",
		"qrPayload": "",
		"updatedAt": time.Now().UTC(),
	}
}

func emptyIDAsNil(id domain.ID) any {
	if id == "" {
		return nil
	}
	return id
}

func splitNestedPath(path string, prefix string) (string, string, bool) {
	rest := strings.TrimPrefix(path, prefix)
	if rest == path || rest == "" {
		return "", "", false
	}
	parts := strings.Split(rest, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func defaultString(value string, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func workspacePathFromRequest(r *http.Request) string {
	query := r.URL.Query()
	for _, key := range []string{"workspace_path", "workspacePath", "workspace"} {
		if value := strings.TrimSpace(query.Get(key)); value != "" {
			return value
		}
	}
	return "."
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) setRunCancel(runID domain.ID, cancel context.CancelFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runCancels[runID] = cancel
}

func (s *Server) getRunCancel(runID domain.ID) context.CancelFunc {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runCancels[runID]
}

func (s *Server) clearRunCancel(runID domain.ID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.runCancels, runID)
}
