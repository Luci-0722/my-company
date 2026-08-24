package modelcatalog

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// Option 是旧前端模型下拉框使用的模型记录。
type Option struct {
	ID                      string `json:"id"`
	DisplayName             string `json:"display_name"`
	ProviderName            string `json:"providerName,omitempty"`
	ModelID                 string `json:"modelId,omitempty"`
	SupportsReasoningEffort bool   `json:"supportsReasoningEffort"`
}

// FetchOptions 从模型供应商接口拉取可用模型列表。
func FetchOptions(ctx context.Context, client *http.Client, providerName string, baseURL string, apiKey string) ([]Option, error) {
	normalized := NormalizeBaseURL(baseURL)
	if normalized == "" {
		return nil, fmt.Errorf("base_url is required")
	}

	providerType := detectProviderType(normalized)
	var endpoint string
	headers := http.Header{}
	switch providerType {
	case "anthropic":
		endpoint = strings.TrimRight(normalized, "/") + "/v1/models"
		headers.Set("x-api-key", apiKey)
		headers.Set("anthropic-version", "2023-06-01")
	case "ollama":
		endpoint = strings.TrimSuffix(strings.TrimRight(normalized, "/"), "/v1") + "/api/tags"
		if apiKey != "" && apiKey != "ollama" {
			headers.Set("Authorization", "Bearer "+apiKey)
		}
	default:
		endpoint = strings.TrimRight(normalized, "/") + "/models"
		if apiKey != "" {
			headers.Set("Authorization", "Bearer "+apiKey)
		}
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	for key, values := range headers {
		for _, value := range values {
			request.Header.Add(key, value)
		}
	}

	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("fetch models from %s failed: %w", endpoint, err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("fetch models failed: %s", response.Status)
	}

	var payload map[string]any
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return nil, err
	}
	return parseOptions(providerName, providerType, payload), nil
}

// NormalizeBaseURL 将误填的完整接口地址裁剪为模型供应商基地址。
func NormalizeBaseURL(baseURL string) string {
	raw := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if raw == "" {
		return ""
	}
	for _, suffix := range []string{"/chat/completions", "/responses", "/v1/messages", "/messages"} {
		if strings.HasSuffix(strings.ToLower(raw), suffix) {
			raw = raw[:len(raw)-len(suffix)]
			break
		}
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return raw
	}
	if parsed.Path == "" && !strings.Contains(parsed.Host, "anthropic.com") && !strings.Contains(parsed.Host, "bigmodel.cn") {
		return raw + "/v1"
	}
	return raw
}

func detectProviderType(baseURL string) string {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return "openai_compat"
	}
	host := strings.ToLower(parsed.Hostname())
	switch {
	case strings.Contains(host, "anthropic.com"):
		return "anthropic"
	case host == "localhost" || host == "127.0.0.1" || host == "0.0.0.0":
		return "ollama"
	default:
		return "openai_compat"
	}
}

func parseOptions(providerName string, providerType string, payload map[string]any) []Option {
	rawItems := payload["data"]
	if providerType == "ollama" {
		rawItems = payload["models"]
	}
	items, _ := rawItems.([]any)
	options := make([]Option, 0, len(items))
	for _, item := range items {
		obj, ok := item.(map[string]any)
		if !ok {
			continue
		}
		id := stringValue(obj["id"])
		if providerType == "ollama" {
			id = stringValue(obj["name"])
		}
		if id == "" {
			continue
		}
		displayName := stringValue(obj["display_name"])
		if displayName == "" {
			displayName = id
		}
		qualifiedModel := id
		if providerName != "" && !strings.HasPrefix(qualifiedModel, providerName+"/") {
			qualifiedModel = providerName + "/" + qualifiedModel
		}
		options = append(options, Option{
			ID:                      id,
			DisplayName:             displayName,
			ProviderName:            providerName,
			ModelID:                 id,
			SupportsReasoningEffort: SupportsReasoningEffort(qualifiedModel),
		})
	}
	return options
}

func stringValue(value any) string {
	text, _ := value.(string)
	return strings.TrimSpace(text)
}
