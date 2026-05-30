package tools

import (
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/httpclient"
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
	maxResults := intArg(exec.Call.Arguments, "max_results", 5)
	if maxResults <= 0 {
		maxResults = 5
	}
	if maxResults > 10 {
		maxResults = 10
	}
	content, err := webSearch(ctx, stringArg(exec.Call.Arguments, "query"), maxResults, exec.Proxy)
	if err != nil {
		return domain.ToolResult{}, err
	}
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: content}, nil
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

type todoItem struct {
	Content string `json:"content"`
	Status  string `json:"status"`
}

var todoState = struct {
	sync.Mutex
	byRun map[domain.ID][]todoItem
}{byRun: map[domain.ID][]todoItem{}}

// TodoWriteTool 更新当前 run 的待办事项。
type TodoWriteTool struct{}

// Spec 返回工具规格。
func (TodoWriteTool) Spec() Spec {
	return Spec{
		Name:           "todo_write",
		Description:    "更新当前会话的待办事项。",
		PermissionMode: PermissionNone,
		Parameters: objectSchema(map[string]any{
			"todos": map[string]any{
				"type":        "array",
				"description": "待办事项列表。",
				"items": objectSchema(map[string]any{
					"content": map[string]any{"type": "string", "description": "待办事项内容。"},
					"status":  map[string]any{"type": "string", "description": "pending、in_progress 或 completed。"},
				}, []string{"content"}),
			},
		}, []string{"todos"}),
	}
}

// Execute 执行工具。
func (TodoWriteTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ToolResult{}, err
	}
	items := parseTodoItems(exec.Call.Arguments["todos"])
	todoState.Lock()
	todoState.byRun[exec.RunID] = items
	todoState.Unlock()
	if len(items) == 0 {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "待办列表已清空。"}, nil
	}
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: renderTodos("待办列表已更新：", items)}, nil
}

// TodoReadTool 读取当前 run 的待办事项。
type TodoReadTool struct{}

// Spec 返回工具规格。
func (TodoReadTool) Spec() Spec {
	return Spec{
		Name:           "todo_read",
		Description:    "读取当前会话的待办事项。",
		PermissionMode: PermissionReadonly,
		Parameters:     objectSchema(map[string]any{}, nil),
	}
}

// Execute 执行工具。
func (TodoReadTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ToolResult{}, err
	}
	todoState.Lock()
	items := append([]todoItem(nil), todoState.byRun[exec.RunID]...)
	todoState.Unlock()
	content := "当前没有待办事项。"
	if len(items) > 0 {
		content = renderTodos("", items)
	}
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: content}, nil
}

func webSearch(ctx context.Context, query string, maxResults int, proxy domain.ProxySettings) (string, error) {
	if strings.TrimSpace(query) == "" {
		return "", fmt.Errorf("query is required")
	}
	searchURL := "https://www.bing.com/search?q=" + url.QueryEscape(query) + "&count=10"
	body, err := httpGet(ctx, searchURL, proxy)
	if err != nil {
		return fmt.Sprintf("错误：网页搜索失败: %s", err), nil
	}
	// 按 <li class="b_algo"> 切分每个搜索结果
	parts := regexp.MustCompile(`(?s)<li class="b_algo"[^>]*>.*?</li>`).FindAllString(body, -1)
	results := []string{}
	for _, part := range parts {
		// 提取标题
		titleMatch := regexp.MustCompile(`(?s)<h2[^>]*><a[^>]*>(.*?)</a>`).FindStringSubmatch(part)
		if len(titleMatch) < 2 {
			continue
		}
		title := stripHTML(titleMatch[1])

		// 提取显示 URL（<cite> 标签内）
		urlMatch := regexp.MustCompile(`(?s)<cite>(.*?)</cite>`).FindStringSubmatch(part)
		if len(urlMatch) < 2 {
			continue
		}
		href := stripHTML(urlMatch[1])
		href = strings.ReplaceAll(href, " › ", "/")
		href = strings.ReplaceAll(href, " > ", "/")

		// 提取摘要
		snippetMatch := regexp.MustCompile(`(?s)<p[^>]*class="b_lineclamp[23]"[^>]*>(.*?)</p>`).FindStringSubmatch(part)
		snippet := ""
		if len(snippetMatch) >= 2 {
			snippet = stripHTML(snippetMatch[1])
		}

		results = append(results, fmt.Sprintf("- %s\n  URL: %s\n  摘要: %s", title, href, snippet))
		if len(results) >= maxResults {
			break
		}
	}
	if len(results) == 0 {
		return "未解析到搜索结果。", nil
	}
	return trimToolOutput(strings.Join(results, "\n"), 64*1024), nil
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

func parseTodoItems(raw any) []todoItem {
	rawItems, ok := raw.([]any)
	if !ok {
		return nil
	}
	items := make([]todoItem, 0, len(rawItems))
	for _, rawItem := range rawItems {
		itemMap, ok := rawItem.(map[string]any)
		if !ok {
			continue
		}
		content := strings.TrimSpace(stringArg(itemMap, "content"))
		if content == "" {
			continue
		}
		status := stringArg(itemMap, "status")
		if status != "in_progress" && status != "completed" {
			status = "pending"
		}
		items = append(items, todoItem{Content: content, Status: status})
	}
	return items
}

func renderTodos(prefix string, items []todoItem) string {
	lines := []string{}
	if prefix != "" {
		lines = append(lines, prefix)
	}
	for _, item := range items {
		mark := map[string]string{"pending": "□", "in_progress": "◐", "completed": "■"}[item.Status]
		if mark == "" {
			mark = "□"
		}
		lines = append(lines, fmt.Sprintf("- %s %s", mark, item.Content))
	}
	return strings.Join(lines, "\n")
}
