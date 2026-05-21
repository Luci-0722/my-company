package api

import (
	"context"
	"net/http"
	"sync"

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
	mux.HandleFunc("GET /api/permissions", s.handleListPermissions)
	mux.HandleFunc("POST /api/permissions/", s.handleCompatPermissionAction)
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
