package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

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
	for _, event := range replay {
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
	data, _ := json.Marshal(event)
	fmt.Fprintf(w, "event: %s\n", event.Type)
	fmt.Fprintf(w, "data: %s\n\n", data)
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
