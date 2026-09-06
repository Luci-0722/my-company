package configured

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/httpclient"
	"nocode_go/internal/llm"
	openai "nocode_go/internal/llm/openai"
	"nocode_go/internal/logging"
	"nocode_go/internal/modelcatalog"
	"nocode_go/internal/observability"
	"nocode_go/internal/openaicodex"
	"nocode_go/internal/store"
)

// Client 根据持久化模型设置为每次请求解析真实供应商客户端。
type Client struct {
	Store       store.Store
	OpenAICodex llm.Client
	Observer    *observability.Service
}

// Stream 按 provider/model 解析配置，并发起真实模型请求。
func (c *Client) Stream(ctx context.Context, req llm.Request) (llm.Stream, error) {
	requestedModel := req.Model
	if c.Store == nil {
		return nil, fmt.Errorf("model settings store is not configured")
	}
	settings, err := c.Store.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	resolved, err := Resolve(settings.Model, req.Model)
	if err != nil {
		return nil, err
	}
	req.Model = resolved.Model
	if resolved.ModelType == domain.ModelTypeText {
		req = llm.WithoutImageInput(req)
	}
	if req.ReasoningEffort != "" && !modelcatalog.SupportsReasoningEffort(resolved.ProviderName+"/"+resolved.Model) {
		// 不支持标准 reasoning_effort 的模型安全回退为供应商默认行为。
		req.ReasoningEffort = ""
	}
	start := time.Now()
	logger := logging.Component("llm").With(
		"provider", resolved.ProviderName,
		"model", resolved.Model,
		"base_url_host", baseURLHost(resolved.BaseURL),
		"messages", len(req.Messages),
		"tools", len(req.Tools),
		"reasoning_effort", req.ReasoningEffort,
	)
	var stream llm.Stream
	// 先验证本地配置，避免把未发送的请求计入供应商请求数。
	if resolved.ProviderName == openaicodex.ProviderName {
		if c.OpenAICodex == nil {
			return nil, fmt.Errorf("openai codex oauth manager is not configured")
		}
	} else {
		resolved.APIKey = resolveAPIKey(resolved)
		if strings.TrimSpace(resolved.APIKey) == "" {
			return nil, fmt.Errorf("model api key is not configured for provider %q", resolved.ProviderName)
		}
	}
	parentCtx := ctx
	ctx, span := c.Observer.Start(ctx, "gen_ai.request", observability.Meta{Kind: "model", Attributes: map[string]any{
		"gen_ai.provider.name": resolved.ProviderName, "gen_ai.request.model": resolved.Model,
		"nocode.requested_model": requestedModel, "gen_ai.operation.name": "chat",
		"nocode.message_count": len(req.Messages), "nocode.tool_count": len(req.Tools),
	}})
	ctx, cancel := context.WithCancel(ctx)
	if fields := strings.Split(observability.Traceparent(ctx), "-"); len(fields) == 4 {
		logger = logger.With("trace_id", fields[1], "span_id", fields[2])
	}
	observed := &observedStream{ctx: ctx, parentCtx: parentCtx, cancel: cancel, span: span, started: time.Now(), usage: map[string]int64{}, capture: observability.CaptureFromContext(ctx) == "detail"}
	ctx = llm.WithObservationHooks(ctx, llm.ObservationHooks{
		RequestStarted: observed.requestStarted, OutputReceived: observed.outputReceived,
		ResponseModel: func(model string) { span.SetAttributes(map[string]any{"gen_ai.response.model": model}) },
	})
	if resolved.ProviderName == openaicodex.ProviderName {
		stream, err = c.OpenAICodex.Stream(ctx, req)
	} else {
		stream, err = openai.Client{
			APIKey:     resolved.APIKey,
			BaseURL:    resolved.BaseURL,
			HTTPClient: httpclient.New(settings.Proxy, 0),
		}.Stream(ctx, req)
	}
	if err != nil {
		observed.Fail(err)
		cancel()
		logger.Error("模型流创建失败", logging.DurationMS(start), logging.ErrorAttr(err))
		return nil, err
	}
	logger.Info("模型流已创建", logging.DurationMS(start))
	span.SetAttributes(map[string]any{"nocode.headers_ms": float64(time.Since(observed.started).Microseconds()) / 1000})
	observed.stream = stream
	return observed, nil
}

// ResolvedModel 是一次模型请求最终使用的供应商参数。
type ResolvedModel struct {
	ProviderName string
	Model        string
	ModelType    domain.ModelType
	BaseURL      string
	APIKey       string
}

// Resolve 从前端模型设置中解析 provider/model。
func Resolve(settings domain.ModelSettings, requested string) (ResolvedModel, error) {
	target := strings.TrimSpace(requested)
	if target == "" {
		target = strings.TrimSpace(settings.DefaultModel)
	}
	if target == "" && settings.ProviderName != "" && settings.Model != "" {
		target = settings.ProviderName + "/" + settings.Model
	}
	providerName, modelID, err := parseModelName(target)
	if err != nil {
		return ResolvedModel{}, err
	}
	provider, ok := findProvider(settings, providerName)
	if !ok {
		return ResolvedModel{}, fmt.Errorf("provider %q not found in model settings", providerName)
	}
	apiKey := provider.APIKey
	if apiKey == "" && provider.Name == settings.ProviderName {
		apiKey = settings.APIKey
	}
	baseURL := modelcatalog.NormalizeBaseURL(provider.BaseURL)
	if baseURL == "" && provider.Name == "openai" {
		baseURL = "https://api.openai.com/v1"
	}
	return ResolvedModel{
		ProviderName: provider.Name,
		Model:        modelID,
		ModelType:    domain.NormalizeModelType(provider.ModelTypes[modelID]),
		BaseURL:      baseURL,
		APIKey:       strings.TrimSpace(apiKey),
	}, nil
}

func parseModelName(modelName string) (string, string, error) {
	parts := strings.SplitN(strings.TrimSpace(modelName), "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("model name must be provider/model, got %q", modelName)
	}
	return parts[0], parts[1], nil
}

func findProvider(settings domain.ModelSettings, providerName string) (domain.ProviderSettings, bool) {
	for _, provider := range settings.Providers {
		if provider.Name == providerName {
			return provider, true
		}
	}
	if settings.ProviderName == providerName {
		return domain.ProviderSettings{
			Name:             settings.ProviderName,
			BaseURL:          settings.BaseURL,
			APIKey:           settings.APIKey,
			APIKeyConfigured: settings.APIKey != "",
			Enabled:          true,
		}, true
	}
	return domain.ProviderSettings{}, false
}

func resolveAPIKey(model ResolvedModel) string {
	provider := providerFromBaseURL(model.BaseURL)
	if provider == "" {
		provider = strings.ToLower(model.ProviderName)
	}
	if strings.TrimSpace(model.APIKey) != "" {
		return strings.TrimSpace(model.APIKey)
	}
	for _, envName := range primaryEnvCandidates(provider) {
		if value := strings.TrimSpace(os.Getenv(envName)); value != "" {
			return value
		}
	}
	if value := strings.TrimSpace(os.Getenv("NOCODE_API_KEY")); value != "" {
		return value
	}
	if isLocalBaseURL(model.BaseURL) {
		return "ollama"
	}
	return ""
}

func primaryEnvCandidates(provider string) []string {
	switch provider {
	case "anthropic":
		return []string{"ANTHROPIC_API_KEY", "DASHSCOPE_API_KEY", "BAILIAN_API_KEY"}
	case "dashscope":
		return []string{"DASHSCOPE_API_KEY", "BAILIAN_API_KEY"}
	case "zhipu":
		return []string{"ZHIPU_API_KEY"}
	case "deepseek":
		return []string{"DEEPSEEK_API_KEY"}
	case "openai":
		return []string{"OPENAI_API_KEY"}
	default:
		return []string{"DASHSCOPE_API_KEY", "BAILIAN_API_KEY", "ANTHROPIC_API_KEY", "OPENAI_API_KEY", "ZHIPU_API_KEY", "DEEPSEEK_API_KEY", "OLLAMA_API_KEY"}
	}
}

func providerFromBaseURL(baseURL string) string {
	parsed, err := url.Parse(modelcatalog.NormalizeBaseURL(baseURL))
	if err != nil {
		return ""
	}
	host := strings.ToLower(parsed.Hostname())
	path := strings.ToLower(parsed.Path)
	switch {
	case strings.Contains(host, "anthropic.com"):
		return "anthropic"
	case strings.Contains(host, "dashscope.aliyuncs.com") && (strings.Contains(path, "claude-code-proxy") || strings.Contains(path, "/apps/anthropic")):
		return "anthropic"
	case strings.Contains(host, "dashscope.aliyuncs.com"):
		return "dashscope"
	case strings.Contains(host, "bigmodel.cn"):
		return "zhipu"
	case strings.Contains(host, "deepseek.com"):
		return "deepseek"
	case strings.Contains(host, "openai.com"):
		return "openai"
	default:
		return ""
	}
}

func isLocalBaseURL(baseURL string) bool {
	parsed, err := url.Parse(modelcatalog.NormalizeBaseURL(baseURL))
	if err != nil {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	return host == "localhost" || host == "127.0.0.1" || host == "0.0.0.0"
}

func baseURLHost(baseURL string) string {
	parsed, err := url.Parse(modelcatalog.NormalizeBaseURL(baseURL))
	if err != nil {
		return ""
	}
	return strings.ToLower(parsed.Hostname())
}
