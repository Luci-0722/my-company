package main

import (
	"context"
	"log"
	"net/http"

	"nocode_go/internal/api"
	"nocode_go/internal/channels"
	"nocode_go/internal/config"
	"nocode_go/internal/events"
	"nocode_go/internal/llm"
	openai "nocode_go/internal/llm/openai"
	"nocode_go/internal/mcp"
	"nocode_go/internal/permissions"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
	"nocode_go/internal/tools"
)

func main() {
	cfg := config.Load()
	appStore, err := store.NewJSONFileStore(cfg.StatePath)
	if err != nil {
		log.Fatal(err)
	}
	bus := events.NewMemoryBus()
	model := llm.Client(llm.FakeClient{Chunks: []llm.Chunk{
		{Type: llm.ChunkText, Text: "这是 NoCode Go runtime 的 fake 响应。"},
		{Type: llm.ChunkDone},
	}})
	if cfg.OpenAIAPIKey != "" {
		model = openai.Client{
			APIKey:  cfg.OpenAIAPIKey,
			BaseURL: cfg.OpenAIBaseURL,
		}
	}
	permissionService := permissions.NewInteractiveService()
	baseTools := tools.NewStaticRegistry(tools.Builtins()...)
	settings, _ := appStore.GetSettings(context.Background())
	if mcpTools, err := mcp.LoadTools(context.Background(), settings.MCP); err == nil {
		baseTools = baseTools.With(mcpTools...)
	}
	weixinClient := channels.NewWeixinClientFromEnv()
	rt := &runtime.Runtime{
		LLM:          model,
		Tools:        baseTools,
		Store:        appStore,
		Events:       bus,
		EventLog:     appStore,
		DefaultModel: cfg.DefaultModel,
		Permissions:  permissionService,
		Limits: runtime.Limits{
			MaxIterations: cfg.MaxIterations,
			MaxToolCalls:  cfg.MaxToolCalls,
			Timeout:       cfg.RunTimeout,
		},
	}
	rt.Outbound = channels.NewOutboundHook(appStore, weixinClient)
	server := api.NewServer(appStore, bus, rt, permissionService)
	channelRouter := channels.NewRouter(appStore, rt)
	weixinPoller := channels.NewWeixinPoller(appStore, channelRouter, weixinClient)
	server.SetWeixinPoller(weixinPoller)
	_ = weixinPoller.Start(context.Background())
	log.Println("NoCode Go backend listening on http://" + cfg.Addr())
	log.Fatal(http.ListenAndServe(cfg.Addr(), server.Routes()))
}
