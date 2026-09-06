package api

import (
	"context"
	"errors"
	"io/fs"
	"sync"
	"time"

	"nocode_go/internal/channels"
	"nocode_go/internal/clipboardfiles"
	"nocode_go/internal/cloudnode"
	"nocode_go/internal/desktoppet"
	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/gateway"
	"nocode_go/internal/notices"
	"nocode_go/internal/observability"
	"nocode_go/internal/openaicodex"
	"nocode_go/internal/permissions"
	"nocode_go/internal/plugins"
	"nocode_go/internal/runtime"
	"nocode_go/internal/socialattachment"
	"nocode_go/internal/store"
	"nocode_go/internal/tools"
)

// Server 承载 NoCode Go 后端的 HTTP API。
type Server struct {
	store                      store.Store
	events                     *events.MemoryBus
	permissions                *permissions.InteractiveService
	runtime                    *runtime.Runtime
	inbox                      runtime.AgentInbox
	gateway                    *gateway.Service
	notices                    notices.Service
	speechTranscriber          speechTranscriber
	speechSynthesizer          speechSynthesizer
	audioDevices               audioDeviceCatalog
	staticFiles                fs.FS
	weixinPoller               *channels.Poller
	cloudNodeManager           *cloudnode.Manager
	friendEvents               *localFriendEventBroker
	teamTaskEvents             *teamTaskEventBroker
	friendLoopOnce             sync.Once
	socialAttachmentCache      *socialattachment.Cache
	attachmentDownloads        map[string]struct{}
	secretaryDeliveries        map[string]struct{}
	teamNameGenerations        map[domain.ID]struct{}
	openAICodex                *openaicodex.Manager
	plugins                    *plugins.Service
	clipboardFiles             clipboardfiles.Reader
	mu                         sync.Mutex
	runCancels                 map[domain.ID]context.CancelFunc
	observability              *observability.Service
	observabilityCleanupCancel context.CancelFunc
	lifecycleContext           context.Context
	shuttingDown               bool
	runWorkers                 sync.WaitGroup

	launchDesktopPet func(context.Context, string) error
}

// SetPluginService 注入插件安装与公司级启用服务。
func (s *Server) SetPluginService(service *plugins.Service) {
	s.plugins = service
}

// NewServer 创建 HTTP API server。
func NewServer(store store.Store, events *events.MemoryBus, rt *runtime.Runtime, permissions *permissions.InteractiveService) *Server {
	if permissions != nil {
		permissions.AttachStore(store)
	}
	inbox := newAgentInbox(store, rt)
	noticeService := notices.Service{Store: store}
	messageGateway := &gateway.Service{Store: store, Events: events, Inbox: inbox, Runtime: rt, Notices: noticeService}
	server := &Server{
		store:               store,
		events:              events,
		permissions:         permissions,
		runtime:             rt,
		inbox:               inbox,
		gateway:             messageGateway,
		notices:             noticeService,
		runCancels:          make(map[domain.ID]context.CancelFunc),
		friendEvents:        newLocalFriendEventBroker(),
		teamTaskEvents:      newTeamTaskEventBroker(),
		attachmentDownloads: make(map[string]struct{}),
		secretaryDeliveries: make(map[string]struct{}),
		teamNameGenerations: make(map[domain.ID]struct{}),
		clipboardFiles:      clipboardfiles.SystemReader{},
	}
	server.launchDesktopPet = func(ctx context.Context, serverURL string) error {
		return desktoppet.Launch(ctx, desktoppet.LaunchOptions{ServerURL: serverURL})
	}
	if rt != nil {
		rt.Notices = noticeService
		rt.TeamTaskChanged = server.publishTeamTaskChanged
		rt.DispatchTeamTask = server.dispatchTeamTask
		rt.NotifyTeamTaskAssignee = server.notifyTeamTaskAssignee
	}
	messageGateway.StartRun = server.StartTrackedRun
	messageGateway.SocialGroupSender = server.sendSocialGroupSecretaryMessage
	if rt != nil && rt.Tools != nil {
		if registry, ok := rt.Tools.(tools.StaticRegistry); ok {
			rt.Tools = registry.With(
				tools.SendMessageTool{Gateway: messageGateway},
			)
		}
	}
	server.cancelAbandonedRuns(context.Background())
	server.resumeTeamTaskFlows(context.Background())
	return server
}

// SetClipboardFileReader 注入桌面文件剪贴板读取器，主要用于原生层测试。
func (s *Server) SetClipboardFileReader(reader clipboardfiles.Reader) {
	s.clipboardFiles = reader
}

func newAgentInbox(store store.Store, rt *runtime.Runtime) runtime.AgentInbox {
	inbox := runtime.NewStoreAgentInbox(store)
	if rt != nil {
		rt.Inbox = inbox
	}
	return inbox
}

// SetCloudNodeManager 注入云端节点绑定管理器。
func (s *Server) SetCloudNodeManager(manager *cloudnode.Manager) {
	s.cloudNodeManager = manager
	if manager != nil {
		if s.runtime != nil && s.runtime.Tools != nil {
			if registry, ok := s.runtime.Tools.(tools.StaticRegistry); ok {
				s.runtime.Tools = registry.With(
					tools.ListBusinessCirclePostsTool{Client: manager},
					tools.ReadBusinessCirclePostTool{Client: manager},
					tools.PublishBusinessCirclePostTool{Client: manager},
					tools.CommentBusinessCirclePostTool{Client: manager},
					tools.ReactBusinessCircleContentTool{Client: manager},
					tools.DeleteBusinessCircleContentTool{Client: manager},
				)
			}
		}
		s.startFriendEventLoop()
		s.resumeSocialAttachmentDownloads()
	}
}

// SetSocialAttachmentCache 注入在线聊天附件的应用私有缓存。
func (s *Server) SetSocialAttachmentCache(cache *socialattachment.Cache) {
	s.socialAttachmentCache = cache
}

// SetWeixinPoller 注入微信消息轮询服务。
func (s *Server) SetWeixinPoller(poller *channels.Poller) {
	s.weixinPoller = poller
}

// SetStaticFiles 注入前端构建产物，用于一体化可执行文件。
func (s *Server) SetStaticFiles(files fs.FS) {
	s.staticFiles = files
}

// SetOpenAICodexManager 注入 ChatGPT OAuth 与 Codex Responses 管理器。
func (s *Server) SetOpenAICodexManager(manager *openaicodex.Manager) {
	s.openAICodex = manager
}

// MessageGateway 返回全局共享的消息投递网关。
func (s *Server) MessageGateway() *gateway.Service {
	return s.gateway
}

func (s *Server) StartTrackedRun(runID domain.ID, input runtime.RunInput) {
	if s == nil || s.runtime == nil {
		return
	}
	if input.RunID == "" {
		input.RunID = runID
	}
	s.startManagedRun(input.RunID, input.TraceOrigin, func(runCtx context.Context) {
		defer func() {
			s.wakeNextTurnWhileRunning(input.ConversationID, string(input.AgentID))
		}()
		run, err := s.runtime.Run(runCtx, input)
		if err == nil && run.Status == domain.RunCompleted {
			go func(runID domain.ID) {
				_ = s.pushRunSpeechAudio(context.Background(), runID)
			}(run.ID)
		} else if err != nil {
			_ = s.finishUnstartedRun(context.Background(), input.RunID, err)
		}
	})
}

func (s *Server) finishUnstartedRun(ctx context.Context, runID domain.ID, runErr error) error {
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	switch run.Status {
	case domain.RunCompleted, domain.RunCancelled, domain.RunFailed:
		return nil
	}
	eventType := domain.EventRunFailed
	errorPrefix := "运行启动失败: "
	if errors.Is(runErr, context.Canceled) {
		run.Status = domain.RunCancelled
		eventType = domain.EventRunCancelled
		errorPrefix = "运行已取消: "
	} else {
		run.Status = domain.RunFailed
	}
	run.FinishedAt = time.Now().UTC()
	run.Error = errorPrefix + runErr.Error()
	if err := s.store.UpdateRun(ctx, run); err != nil {
		return err
	}
	if run.TurnID != "" {
		turn, turnErr := s.store.GetConversationTurn(ctx, run.TurnID)
		if turnErr != nil {
			return turnErr
		}
		turn.Status, turn.FinishedAt, turn.Error = run.Status, run.FinishedAt, run.Error
		if err := s.store.UpdateConversationTurn(ctx, turn); err != nil {
			return err
		}
	}
	event := domain.Event{
		ID:             domain.NewID("evt"),
		Type:           eventType,
		RunID:          run.ID,
		ConversationID: run.ConversationID,
		Payload:        map[string]any{"error": runErr.Error()},
		CreatedAt:      time.Now().UTC(),
	}
	if err := s.store.AppendEvent(ctx, event); err != nil {
		return err
	}
	if s.events != nil {
		return s.events.Publish(ctx, event)
	}
	return nil
}

func (s *Server) DeliverReminder(ctx context.Context, conversationID domain.ID, targetAgentID string, text string) error {
	_, err := s.gateway.DeliverScheduledMessageToAgent(ctx, conversationID, targetAgentID, text)
	return err
}
