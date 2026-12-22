package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"nocode_go/internal/api"
	"nocode_go/internal/channels"
	"nocode_go/internal/cloudnode"
	"nocode_go/internal/config"
	"nocode_go/internal/desktoppet"
	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/extensions"
	"nocode_go/internal/httpclient"
	"nocode_go/internal/llm/configured"
	"nocode_go/internal/logging"
	"nocode_go/internal/longmemory"
	"nocode_go/internal/mcp"
	"nocode_go/internal/observability"
	"nocode_go/internal/openaicodex"
	"nocode_go/internal/permissions"
	"nocode_go/internal/plugins"
	"nocode_go/internal/reminder"
	"nocode_go/internal/runtime"
	"nocode_go/internal/socialattachment"
	"nocode_go/internal/store"
	"nocode_go/internal/tools"
	"nocode_go/web"
)

var distributionMode = "cli"

var releaseVersion = "dev"

func main() {
	os.Exit(runMain())
}

// runMain 让错误退出也执行收尾，先停止业务再刷新观测，最后关闭数据库。
func runMain() int {
	appCtx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	cfg := config.Load()
	logger := logging.Setup(logging.Config{Level: cfg.LogLevel, Format: cfg.LogFormat})
	appStore, err := store.NewSQLiteStoreWithConfig(filepath.Join(cfg.StatePath, "state.db"), cfg.ConfigPath)
	if err != nil {
		logger.Error("初始化状态存储失败", logging.ErrorAttr(err))
		return 1
	}
	defer appStore.Close()
	logger.Info("NoCode 配置已加载",
		"config_path", cfg.ConfigPath,
		"state_path", cfg.StatePath,
		"log_level", cfg.LogLevel,
		"log_format", cfg.LogFormat,
	)
	bus := events.NewMemoryBus()
	codexManager := openaicodex.NewManager(openaicodex.NewKeyringStore(), func(ctx context.Context) *http.Client {
		current, err := appStore.GetSettings(ctx)
		if err != nil {
			return http.DefaultClient
		}
		return httpclient.New(current.Proxy, 0)
	}, releaseVersion)
	permissionService := permissions.NewInteractiveService()
	pluginService := plugins.New(cfg.StatePath, appStore)
	settings, _ := appStore.GetSettings(context.Background())
	obsSettings := domain.NormalizeObservabilitySettings(settings.Observability)
	obsConfig := observability.DefaultConfig(filepath.Join(cfg.StatePath, "observability.db"))
	obsConfig.Version = releaseVersion
	obsConfig.Enabled = obsSettings.Enabled != nil && *obsSettings.Enabled
	obsConfig.RemoteEnabled = obsSettings.RemoteEnabled
	obsConfig.DetailRetentionDays = obsSettings.DetailRetentionDays
	obsConfig.TraceRetentionDays = obsSettings.TraceRetentionDays
	obsConfig.MetricRetentionDays = obsSettings.MetricRetentionDays
	obsConfig.MaxStorageMiB = obsSettings.MaxStorageMiB
	observer, obsErr := observability.NewService(obsConfig)
	if obsErr != nil {
		logger.Warn("本地运行诊断暂时不可用，业务继续运行")
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := observer.Shutdown(ctx); err != nil {
			logger.Warn("运行诊断未能完全刷新，部分记录可能缺失")
		}
	}()
	model := &configured.Client{Store: appStore, OpenAICodex: codexManager, Observer: observer}
	extensionRegistry := extensions.NewRegistry()
	memoryConfig := longmemory.DefaultConfig()
	memoryConfig.ModelName = defaultModel(settings.Model, cfg.DefaultModel)
	memoryManager, err := longmemory.NewManager(cfg.StatePath, appStore, model, memoryConfig, logger)
	if err != nil {
		logger.Error("初始化长期记忆失败", logging.ErrorAttr(err))
		return 1
	}
	memoryManager.Observer = observer
	if err := extensionRegistry.Register(memoryManager); err != nil {
		logger.Error("注册长期记忆扩展失败", logging.ErrorAttr(err))
		return 1
	}
	defer func() {
		if err := extensionRegistry.Close(); err != nil {
			logger.Warn("关闭内部扩展失败", logging.ErrorAttr(err))
		}
	}()
	extensionTools, err := extensionRegistry.Tools()
	if err != nil {
		logger.Error("加载扩展工具失败", logging.ErrorAttr(err))
		return 1
	}
	baseTools := tools.NewStaticRegistry(tools.Builtins()...).With(extensionTools...)
	if mcpTools, err := mcp.LoadTools(context.Background(), settings.MCP); err == nil {
		baseTools = baseTools.With(mcpTools...)
	} else {
		logger.Warn("加载 MCP 工具失败", logging.ErrorAttr(err))
	}
	if pluginTools, err := pluginService.RuntimeTools(context.Background()); err == nil {
		baseTools = baseTools.With(pluginTools...)
	} else {
		logger.Warn("加载插件 MCP 工具失败", logging.ErrorAttr(err))
	}
	weixinClient := channels.NewWeixinClientFromEnv()
	rt := &runtime.Runtime{
		Observer:               observer,
		LLM:                    model,
		Tools:                  baseTools,
		Store:                  appStore,
		Events:                 bus,
		EventLog:               appStore,
		DefaultModel:           defaultModel(settings.Model, cfg.DefaultModel),
		DefaultReasoningEffort: settings.Model.DefaultReasoningEffort,
		Permissions:            permissionService,
		ContextManager: runtime.DefaultContextManager{
			Compression: runtime.ContextCompressionConfig{
				TriggerTokenPercent:        0.50,
				KeepRecentModelCalls:       10,
				MicroPruneMinSavingsTokens: 3000,
				LLMSummaryMaxRetries:       2,
			},
		},
		Extensions: extensionRegistry,
		Limits: runtime.Limits{
			MaxIterations: cfg.MaxIterations,
			MaxToolCalls:  cfg.MaxToolCalls,
			Timeout:       cfg.RunTimeout,
		},
	}
	memoryManager.SetInternalAgentRunner(rt)
	rt.Outbound = channels.NewOutboundHook(appStore, weixinClient)
	server := api.NewServer(appStore, bus, rt, permissionService)
	server.SetLifecycleContext(appCtx)
	server.SetObservability(observer)
	defer func() {
		stopSignals()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.ShutdownTrackedRuns(ctx)
		server.StopObservabilityCleanup()
	}()
	server.SetPluginService(pluginService)
	server.SetOpenAICodexManager(codexManager)
	attachmentCache, err := socialattachment.NewCache(filepath.Join(cfg.StatePath, "social-attachments"))
	if err != nil {
		logger.Error("初始化在线附件缓存失败", logging.ErrorAttr(err))
		return 1
	}
	server.SetSocialAttachmentCache(attachmentCache)
	cloudNodeManager := cloudnode.NewManager(cfg.CloudNodePath, cfg.CloudServerURL)
	server.SetCloudNodeManager(cloudNodeManager)
	cloudNodeConnector := cloudnode.NewConnector(cloudNodeManager, server.HandleCloudNodeRequest, logger)
	server.SetStaticFiles(web.Files())
	channelRouter := channels.NewRouter(appStore, server.MessageGateway())
	weixinPoller := channels.NewWeixinPoller(appStore, channelRouter, weixinClient)
	server.SetWeixinPoller(weixinPoller)
	_ = server.RestoreWeixinConnection(appCtx)
	remindScanner := &reminder.Scanner{
		Store: appStore,
		SendMessage: func(ctx context.Context, conversationID domain.ID, agentID string, text string) error {
			return server.DeliverReminder(ctx, conversationID, agentID, text)
		},
	}
	remindScanner.Start(appCtx)
	logger.Info("提醒扫描器已启动，周期 1 秒")
	extensionRegistry.Start(appCtx)
	logger.Info("内部扩展已启动", "long_memory_idle_hours", memoryConfig.IdleAfter.Hours())
	go cloudNodeConnector.Run(appCtx)
	errCh := make(chan error, 1)
	mainListener, err := net.Listen("tcp", cfg.Addr())
	if err != nil {
		logger.Error("NoCode Go 后端监听失败", logging.ErrorAttr(err))
		return 1
	}
	httpServer := &http.Server{Handler: server.Routes(), ReadHeaderTimeout: 10 * time.Second}
	defer func() {
		stopSignals()
		// 长连接会阻止 Shutdown，先关闭连接；业务执行使用独立应用上下文。
		_ = httpServer.Close()
	}()
	logger.Info("NoCode Go 后端开始监听", slog.String("addr", "http://"+cfg.Addr()))
	go func() {
		errCh <- fmt.Errorf("主服务监听失败: %w", httpServer.Serve(mainListener))
	}()
	if err := startDesktopPetAutomatically(context.Background(), settings.Company, desktopPetServerURL(cfg.Host, cfg.Port), desktoppet.Launch); err != nil {
		logger.Warn("自动启动秘书桌宠失败", logging.ErrorAttr(err))
	} else if settings.Company.DesktopPetAutoStart {
		logger.Info("秘书桌宠已自动启动")
	}
	if distributionMode == "desktop" {
		appURL := desktopPetServerURL(cfg.Host, cfg.Port)
		if err := runDesktopWindow(appCtx, appURL); err != nil {
			logger.Error("桌面窗口启动失败", logging.ErrorAttr(err), "version", releaseVersion)
			return 1
		}
		return 0
	}
	select {
	case <-appCtx.Done():
		return 0
	case err := <-errCh:
		if err != nil {
			logger.Error("NoCode Go 后端监听失败", logging.ErrorAttr(err))
			return 1
		}
	}
	return 0
}

func defaultModel(settings domain.ModelSettings, fallback string) string {
	if settings.DefaultModel != "" {
		return settings.DefaultModel
	}
	return fallback
}

// startDesktopPetAutomatically 根据公司设置在主服务就绪后启动桌宠。
func startDesktopPetAutomatically(
	ctx context.Context,
	settings domain.CompanySettings,
	serverURL string,
	launch func(context.Context, desktoppet.LaunchOptions) error,
) error {
	if !settings.DesktopPetAutoStart {
		return nil
	}
	return launch(ctx, desktoppet.LaunchOptions{ServerURL: serverURL})
}

// desktopPetServerURL 返回桌宠可访问的本地主服务地址。
func desktopPetServerURL(host string, port string) string {
	host = strings.Trim(strings.TrimSpace(host), "[]")
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, strings.TrimSpace(port))
}
