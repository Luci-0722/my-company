package tools

import (
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/httpclient"
	"nocode_go/internal/websearch"
)

// WebSearchTool 执行网页搜索并返回摘要。
type WebSearchTool struct{}

// Spec 返回工具规格。
func (WebSearchTool) Spec() Spec {
	return Spec{
		Name:           "web_search",
		Description:    "执行网页搜索并返回结果摘要。",
		PermissionMode: PermissionReadonly,
		Parameters: objectSchema(map[string]any{
			"query":       map[string]any{"type": "string", "description": "搜索关键词。"},
			"max_results": map[string]any{"type": "integer", "description": "最多返回多少条搜索结果，默认 5。"},
		}, []string{"query"}),
	}
}

// Execute 执行工具。
func (WebSearchTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if exec.Store == nil {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "联网搜索配置不可用。", IsError: true}, nil
	}
	settings, err := exec.Store.GetSettings(ctx)
	if err != nil {
		return domain.ToolResult{}, err
	}
	maxResults := intArg(exec.Call.Arguments, "max_results", settings.WebSearch.MaxResults)
	if maxResults <= 0 {
		maxResults = settings.WebSearch.MaxResults
	}
	if maxResults > 10 {
		maxResults = 10
	}
	provider, err := websearch.NewProvider(settings.WebSearch, exec.Proxy)
	if err != nil {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: websearch.UserMessage(err), IsError: true}, nil
	}
	providerConfig := settings.WebSearch.Providers[settings.WebSearch.Provider]
	results, err := provider.Search(ctx, websearch.Request{
		Query:       stringArg(exec.Call.Arguments, "query"),
		MaxResults:  maxResults,
		SearchDepth: providerConfig.SearchDepth,
	})
	if err != nil {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: websearch.UserMessage(err), IsError: true}, nil
	}
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: renderSearchResults(results)}, nil
}

// WebFetchTool 抓取网页正文并转成纯文本。
type WebFetchTool struct{}

// Spec 返回工具规格。
func (WebFetchTool) Spec() Spec {
	return Spec{
		Name:           "web_fetch",
		Description:    "抓取网页正文并转成纯文本。",
		PermissionMode: PermissionReadonly,
		Parameters: objectSchema(map[string]any{
			"url":       map[string]any{"type": "string", "description": "要抓取的网页 URL。"},
			"max_chars": map[string]any{"type": "integer", "description": "最多返回多少字符，默认 5000。"},
		}, []string{"url"}),
	}
}

// Execute 执行工具。
func (WebFetchTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	maxChars := intArg(exec.Call.Arguments, "max_chars", 5000)
	if maxChars <= 0 {
		maxChars = 5000
	}
	if maxChars > 20000 {
		maxChars = 20000
	}
	body, err := httpGet(ctx, stringArg(exec.Call.Arguments, "url"), exec.Proxy)
	if err != nil {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: fmt.Sprintf("错误：网页抓取失败: %s", err), IsError: true}, nil
	}
	text := stripHTML(body)
	if len(text) > maxChars {
		text = text[:maxChars]
	}
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: trimToolOutput(text, 64*1024)}, nil
}

func renderSearchResults(results []websearch.Result) string {
	if len(results) == 0 {
		return "没有找到匹配的网页结果。"
	}
	lines := make([]string, 0, len(results))
	for index, result := range results {
		lines = append(lines, fmt.Sprintf("%d. %s\n   URL: %s\n   摘要: %s", index+1, result.Title, result.URL, result.Snippet))
	}
	return trimToolOutput(strings.Join(lines, "\n"), 64*1024)
}

func httpGet(ctx context.Context, rawURL string, proxy domain.ProxySettings) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	request.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	request.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	response, err := httpclient.New(proxy, 15*time.Second).Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 2*1024*1024))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func stripHTML(text string) string {
	text = regexp.MustCompile(`(?is)<script.*?>.*?</script>`).ReplaceAllString(text, " ")
	text = regexp.MustCompile(`(?is)<style.*?>.*?</style>`).ReplaceAllString(text, " ")
	text = regexp.MustCompile(`(?s)<[^>]+>`).ReplaceAllString(text, " ")
	text = html.UnescapeString(text)
	text = strings.ReplaceAll(text, "\u00a0", " ")
	text = regexp.MustCompile(`\s+`).ReplaceAllString(text, " ")
	return strings.TrimSpace(text)
}
