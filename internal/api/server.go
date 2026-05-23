package api

import (
	"context"
	"io/fs"
	"sync"

	"nocode_go/internal/channels"
	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/gateway"
	"nocode_go/internal/permissions"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

// Server 承载 NoCode Go 后端的 HTTP API。
type Server struct {
	store        store.Store
	events       *events.MemoryBus
	permissions  *permissions.InteractiveService
	runtime      *runtime.Runtime
	inbox        *runtime.MemoryAgentInbox
	gateway      *gateway.Service
	staticFiles  fs.FS
	weixinPoller *channels.Poller
	mu           sync.Mutex
	runCancels   map[domain.ID]context.CancelFunc
}

// NewServer 创建 HTTP API server。
func NewServer(store store.Store, events *events.MemoryBus, rt *runtime.Runtime, permissions *permissions.InteractiveService) *Server {
	inbox := newAgentInbox(rt)
	messageGateway := &gateway.Service{Store: store, Events: events, Inbox: inbox, Runtime: rt}
	if rt != nil {
		rt.DeliverAgentMessage = func(ctx context.Context, conversationID domain.ID, sourceRunID domain.ID, fromAgent domain.AgentConfig, targetAgentID string, content string) (domain.ID, domain.ID, error) {
			result, err := messageGateway.DeliverAgentMessage(ctx, conversationID, sourceRunID, fromAgent, targetAgentID, content)
			return result.MessageID, result.RunID, err
		}
	}
	return &Server{
		store:       store,
		events:      events,
		permissions: permissions,
		runtime:     rt,
		inbox:       inbox,
		gateway:     messageGateway,
		runCancels:  make(map[domain.ID]context.CancelFunc),
	}
}

func newAgentInbox(rt *runtime.Runtime) *runtime.MemoryAgentInbox {
	inbox := runtime.NewMemoryAgentInbox()
	if rt != nil {
		rt.Inbox = inbox
	}
	return inbox
}

// SetWeixinPoller 注入微信消息轮询服务。
func (s *Server) SetWeixinPoller(poller *channels.Poller) {
	s.weixinPoller = poller
}

// SetStaticFiles 注入前端构建产物，用于一体化可执行文件。
func (s *Server) SetStaticFiles(files fs.FS) {
	s.staticFiles = files
}
