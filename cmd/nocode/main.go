package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"

	"nocode_go/internal/api"
	"nocode_go/internal/channels"
	"nocode_go/internal/cloudnode"
	"nocode_go/internal/config"
	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/llm/configured"
	"nocode_go/internal/logging"
	"nocode_go/internal/mcp"
	"nocode_go/internal/memory"
	"nocode_go/internal/memoryruntime"
	"nocode_go/internal/permissions"
	"nocode_go/internal/reminder"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
	"nocode_go/internal/tools"
	"nocode_go/web"
)

func main() {
	cfg := config.Load()
	logger := logging.Setup(logging.Config{Level: cfg.LogLevel, Format: cfg.LogFormat})
	appStore, err := store.NewSQLiteStoreWithConfig(filepath.Join(cfg.StatePath, "state.db"), cfg.ConfigPath)
	if err != nil {
		logger.Error("初始化状态存储失败", logging.ErrorAttr(err))
		os.Exit(1)
	}
	defer appStore.Close()
	logger.Info("NoCode 配置已加载",
		"config_path", cfg.ConfigPath,
		"state_path", cfg.StatePath,
		"log_level", cfg.LogLevel,
		"log_format", cfg.LogFormat,
	)
	bus := events.NewMemoryBus()
	model := configured.Client{Store: appStore}
	permissionService := permissions.NewInteractiveService()
	baseTools := tools.NewStaticRegistry(tools.Builtins()...)
	settings, _ := appStore.GetSettings(context.Background())
	if mcpTools, err := mcp.LoadTools(context.Background(), settings.MCP); err == nil {
		baseTools = baseTools.With(mcpTools...)
	} else {
		logger.Warn("加载 MCP 工具失败", logging.ErrorAttr(err))
	}
	if memory.StartLocalEmbeddingWarmupForSettings(context.Background(), settings.Model.Embedding) {
		logger.Info("本地向量化模型开始后台预热")
	}
	weixinClient := channels.NewWeixinClientFromEnv()
	rt := &runtime.Runtime{
		LLM:                    model,
		Tools:                  baseTools,
		Store:                  appStore,
		Events:                 bus,
		EventLog:               appStore,
		DefaultModel:           defaultModel(settings.Model, cfg.DefaultModel),
		DefaultReasoningEffort: settings.Model.DefaultReasoningEffort,
		Permissions:            permissionService,
		MemoryAgentCompact: memory.CompactConfig{
			Enabled:              true,
			KeepRecentModelCalls: 10,
		},
		ContextManager: runtime.DefaultContextManager{
			Compression: runtime.ContextCompressionConfig{
				TriggerTokenPercent: 0.50,
			},
		},
		Limits: runtime.Limits{
			MaxIterations: cfg.MaxIterations,
			MaxToolCalls:  cfg.MaxToolCalls,
			Timeout:       cfg.RunTimeout,
		},
	}
	rt.Memory = memoryruntime.RuntimeBackedMemoryAgent{Runtime: rt}
	if registry, ok := rt.Tools.(tools.StaticRegistry); ok {
		rt.Tools = registry.With(runtime.RecallTool{Runtime: rt})
	}
	rt.Outbound = channels.NewOutboundHook(appStore, weixinClient)
	server := api.NewServer(appStore, bus, rt, permissionService)
	cloudNodeManager := cloudnode.NewManager(cfg.CloudNodePath, cfg.CloudServerURL)
	server.SetCloudNodeManager(cloudNodeManager)
	cloudNodeConnector := cloudnode.NewConnector(cloudNodeManager, server.HandleCloudNodeRequest, logger)
	server.SetMobileAccessToken(cfg.MobileAccessToken)
	server.SetMobilePairingConfig(cfg.MobileHost, cfg.MobilePort, cfg.MobilePublicURL)
	server.SetStaticFiles(web.Files())
	channelRouter := channels.NewRouter(appStore, server.MessageGateway())
	weixinPoller := channels.NewWeixinPoller(appStore, channelRouter, weixinClient)
	server.SetWeixinPoller(weixinPoller)
	_ = server.RestoreWeixinConnection(context.Background())
	remindScanner := &reminder.Scanner{
		Store: appStore,
		SendMessage: func(ctx context.Context, conversationID domain.ID, agentID string, text string) error {
			return server.DeliverReminder(ctx, conversationID, agentID, text)
		},
	}
	remindScanner.Start(context.Background())
	logger.Info("提醒扫描器已启动，周期 1 秒")
	go cloudNodeConnector.Run(context.Background())
	errCh := make(chan error, 2)
	logger.Info("NoCode Go 后端开始监听", slog.String("addr", "http://"+cfg.Addr()))
	go func() {
		errCh <- fmt.Errorf("主服务监听失败: %w", http.ListenAndServe(cfg.Addr(), server.Routes()))
	}()
	if cfg.MobileAccessToken != "" {
		logger.Info("手机秘书远程入口开始监听", slog.String("addr", "http://"+cfg.MobileAddr()))
		go func() {
			errCh <- fmt.Errorf("手机秘书入口监听失败: %w", http.ListenAndServe(cfg.MobileAddr(), server.MobileRoutes()))
		}()
	}
	if err := <-errCh; err != nil {
		logger.Error("NoCode Go 后端监听失败", logging.ErrorAttr(err))
		os.Exit(1)
	}
}

func defaultModel(settings domain.ModelSettings, fallback string) string {
	if settings.DefaultModel != "" {
		return settings.DefaultModel
	}
	return fallback
}
