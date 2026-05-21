package api

import (
	"context"
	"io/fs"
	"sync"

	"nocode_go/internal/channels"
	"nocode_go/internal/domain"
	"nocode_go/internal/events"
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
	staticFiles  fs.FS
	weixinPoller *channels.Poller
	mu           sync.Mutex
	runCancels   map[domain.ID]context.CancelFunc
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

// SetWeixinPoller 注入微信消息轮询服务。
func (s *Server) SetWeixinPoller(poller *channels.Poller) {
	s.weixinPoller = poller
}

// SetStaticFiles 注入前端构建产物，用于一体化可执行文件。
func (s *Server) SetStaticFiles(files fs.FS) {
	s.staticFiles = files
}
