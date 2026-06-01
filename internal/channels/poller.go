package channels

import (
	"context"
	"sync"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/logging"
	"nocode_go/internal/store"
)

const defaultWeixinIdleDelay = time.Second
const defaultWeixinErrorBackoff = 3 * time.Second
const defaultWeixinMaxErrorBackoff = time.Minute

// Poller 持续拉取微信入站消息并交给 Router。
type Poller struct {
	store           store.Store
	router          *Router
	client          WeixinClient
	workspacePath   string
	idleDelay       time.Duration
	errorBackoff    time.Duration
	maxErrorBackoff time.Duration

	mu      sync.Mutex
	cancel  context.CancelFunc
	running bool
}

// PollerOption 调整微信轮询服务配置。
type PollerOption func(*Poller)

// WithPollerWorkspace 设置新建渠道会话时使用的 workspace。
func WithPollerWorkspace(workspacePath string) PollerOption {
	return func(p *Poller) {
		p.workspacePath = workspacePath
	}
}

// WithPollerDelays 设置空轮询和错误退避延迟，主要用于测试。
func WithPollerDelays(idleDelay time.Duration, errorBackoff time.Duration, maxErrorBackoff time.Duration) PollerOption {
	return func(p *Poller) {
		p.idleDelay = idleDelay
		p.errorBackoff = errorBackoff
		p.maxErrorBackoff = maxErrorBackoff
	}
}

// NewWeixinPoller 创建微信消息轮询服务。
func NewWeixinPoller(store store.Store, router *Router, client WeixinClient, options ...PollerOption) *Poller {
	poller := &Poller{
		store:           store,
		router:          router,
		client:          client,
		idleDelay:       defaultWeixinIdleDelay,
		errorBackoff:    defaultWeixinErrorBackoff,
		maxErrorBackoff: defaultWeixinMaxErrorBackoff,
	}
	for _, option := range options {
		option(poller)
	}
	return poller
}

// Start 启动后台轮询；没有 bot token 或已经运行时返回 false。
func (p *Poller) Start(ctx context.Context) bool {
	if !p.hasBotToken(ctx) {
		logging.Component("channel").Debug("微信轮询未启动，缺少 bot token", "channel", weixinID)
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.running {
		logging.Component("channel").Debug("微信轮询已经运行", "channel", weixinID)
		return false
	}
	runCtx, cancel := context.WithCancel(ctx)
	p.cancel = cancel
	p.running = true
	go p.loop(runCtx)
	logging.Component("channel").Info("微信轮询已启动", "channel", weixinID)
	return true
}

// Stop 停止后台轮询。
func (p *Poller) Stop() {
	p.mu.Lock()
	cancel := p.cancel
	p.cancel = nil
	p.running = false
	p.mu.Unlock()
	if cancel != nil {
		cancel()
		logging.Component("channel").Info("微信轮询正在停止", "channel", weixinID)
	}
}

// Running 返回轮询是否正在运行。
func (p *Poller) Running() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.running
}

// FetchOnce 拉取并路由一轮微信更新。
func (p *Poller) FetchOnce(ctx context.Context) (int, bool, error) {
	settings, err := p.store.GetSettings(ctx)
	if err != nil {
		return 0, false, err
	}
	botToken := WeixinBotToken(settings.Channels)
	if botToken == "" {
		return 0, false, nil
	}
	updates, err := p.client.FetchUpdates(ctx, botToken, WeixinUpdateCursor(settings.Channels))
	if err != nil {
		return 0, false, err
	}
	if updates.SessionExpired {
		logging.Component("channel").Warn("微信会话已过期", "channel", weixinID)
		if _, err := p.store.UpdateSettings(ctx, func(settings domain.Settings) (domain.Settings, error) {
			settings.Channels = ExpireWeixinSession(settings.Channels)
			return settings, nil
		}); err != nil {
			return 0, true, err
		}
		return 0, true, nil
	}
	if _, err := p.store.UpdateSettings(ctx, func(settings domain.Settings) (domain.Settings, error) {
		settings.Channels = SaveWeixinUpdateCursor(settings.Channels, updates.Cursor)
		return settings, nil
	}); err != nil {
		return 0, false, err
	}
	for _, message := range updates.Messages {
		result, err := p.router.RouteMessage(ctx, message, p.workspacePath)
		if err != nil {
			return 0, false, err
		}
		if result.ReplyText != "" {
			if err := p.client.SendReply(ctx, botToken, message.Source.ExternalChatID, message.ContextToken, result.ReplyText); err != nil {
				logging.Component("channel").Warn("微信命令回复发送失败",
					"channel", weixinID,
					"result_kind", result.Kind,
					logging.ErrorAttr(err),
				)
			}
		}
	}
	if len(updates.Messages) > 0 {
		logging.Component("channel").Info("微信消息拉取完成", "channel", weixinID, "messages", len(updates.Messages))
	}
	return len(updates.Messages), false, nil
}

func (p *Poller) hasBotToken(ctx context.Context) bool {
	settings, err := p.store.GetSettings(ctx)
	if err != nil {
		return false
	}
	return WeixinBotToken(settings.Channels) != ""
}

func (p *Poller) loop(ctx context.Context) {
	defer p.markStopped()
	consecutiveErrors := 0
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		count, expired, err := p.FetchOnce(ctx)
		if expired {
			return
		}
		if err != nil {
			consecutiveErrors++
			delay := p.backoff(consecutiveErrors)
			logging.Component("channel").Warn("微信轮询失败，准备退避重试",
				"channel", weixinID,
				"consecutive_errors", consecutiveErrors,
				"backoff_ms", delay.Milliseconds(),
				logging.ErrorAttr(err),
			)
			if !sleepContext(ctx, delay) {
				return
			}
			continue
		}
		consecutiveErrors = 0
		if count == 0 && p.idleDelay > 0 {
			if !sleepContext(ctx, p.idleDelay) {
				return
			}
		}
	}
}

func (p *Poller) markStopped() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.running = false
	p.cancel = nil
}

func (p *Poller) backoff(consecutiveErrors int) time.Duration {
	backoff := p.errorBackoff
	if backoff <= 0 {
		backoff = defaultWeixinErrorBackoff
	}
	for i := 1; i < consecutiveErrors; i++ {
		backoff *= 2
	}
	maxBackoff := p.maxErrorBackoff
	if maxBackoff <= 0 {
		maxBackoff = defaultWeixinMaxErrorBackoff
	}
	if backoff > maxBackoff {
		return maxBackoff
	}
	return backoff
}

func sleepContext(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
