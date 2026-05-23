package main

import (
	"context"
	"log"
	"net/http"
	"path/filepath"

	"nocode_go/internal/api"
	"nocode_go/internal/channels"
	"nocode_go/internal/config"
	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/llm/configured"
	"nocode_go/internal/mcp"
	"nocode_go/internal/permissions"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
	"nocode_go/internal/tools"
	"nocode_go/web"
)

func main() {
	cfg := config.Load()
	appStore, err := store.NewSQLiteStoreWithConfig(filepath.Join(cfg.StatePath, "state.db"), cfg.ConfigPath)
	if err != nil {
		log.Fatal(err)
	}
	defer appStore.Close()
	log.Printf("NoCode config path: %s", cfg.ConfigPath)
	log.Printf("NoCode workspace state path: %s", cfg.StatePath)
	bus := events.NewMemoryBus()
	model := configured.Client{Store: appStore}
	permissionService := permissions.NewInteractiveService()
	baseTools := tools.NewStaticRegistry(tools.Builtins()...)
	settings, _ := appStore.GetSettings(context.Background())
	if mcpTools, err := mcp.LoadTools(context.Background(), settings.MCP); err == nil {
		baseTools = baseTools.With(mcpTools...)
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
		Limits: runtime.Limits{
			MaxIterations: cfg.MaxIterations,
			MaxToolCalls:  cfg.MaxToolCalls,
			Timeout:       cfg.RunTimeout,
		},
	}
	rt.Outbound = channels.NewOutboundHook(appStore, weixinClient)
	server := api.NewServer(appStore, bus, rt, permissionService)
	server.SetStaticFiles(web.Files())
		channelRouter := channels.NewRouter(appStore, rt)
		channelRouter.StartRun = server.StartTrackedRun
		weixinPoller := channels.NewWeixinPoller(appStore, channelRouter, weixinClient)
	server.SetWeixinPoller(weixinPoller)
	_ = weixinPoller.Start(context.Background())
	log.Println("NoCode Go backend listening on http://" + cfg.Addr())
	log.Fatal(http.ListenAndServe(cfg.Addr(), server.Routes()))
}

func defaultModel(settings domain.ModelSettings, fallback string) string {
	if settings.DefaultModel != "" {
		return settings.DefaultModel
	}
	return fallback
}
