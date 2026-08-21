package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/tools"
)

// LoadTools 从 MCP 设置中加载可用工具。
func LoadTools(ctx context.Context, settings domain.McpSettings) ([]tools.Tool, error) {
	return LoadToolsWithPermission(ctx, settings, tools.PermissionAsk)
}

// LoadToolsWithPermission 从 MCP 设置加载工具，并统一指定宿主侧权限策略。
func LoadToolsWithPermission(ctx context.Context, settings domain.McpSettings, permissionMode tools.PermissionMode) ([]tools.Tool, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	var loaded []tools.Tool
	for _, server := range settings.Servers {
		if !server.Enabled {
			continue
		}
		toolDefs, err := listServerTools(ctx, server)
		if err != nil {
			return loaded, err
		}
		for _, def := range toolDefs {
			loaded = append(loaded, Tool{server: server, definition: def, permissionMode: permissionMode})
		}
	}
	return loaded, nil
}

// Tool 是一个 MCP 工具包装器。
type Tool struct {
	server         domain.McpServerSettings
	definition     toolDefinition
	permissionMode tools.PermissionMode
}

// Spec 返回模型可见工具规格。
func (t Tool) Spec() tools.Spec {
	return tools.Spec{
		Name:           mcpToolName(t.server.Name, t.definition.Name),
		Description:    t.definition.Description,
		Parameters:     t.definition.InputSchema,
		PermissionMode: t.permissionMode,
	}
}

// Execute 调用 MCP server 上的工具。
func (t Tool) Execute(ctx context.Context, exec tools.Execution) (domain.ToolResult, error) {
	result, err := callServerTool(ctx, t.server, t.definition.Name, exec.Call.Arguments)
	if err != nil {
		return domain.ToolResult{}, err
	}
	return domain.ToolResult{
		ToolCallID:             exec.Call.ID,
		Name:                   exec.Call.Name,
		Content:                result.Text,
		TransientContentBlocks: result.Images,
		IsError:                result.IsError,
	}, nil
}

func listServerTools(ctx context.Context, server domain.McpServerSettings) ([]toolDefinition, error) {
	if strings.TrimSpace(server.Command) != "" {
		return stdioClient{server: server}.listTools(ctx)
	}
	if strings.TrimSpace(server.URL) != "" && normalizedTransport(server.Type) == "http" {
		return httpClient{server: server}.listTools(ctx)
	}
	if strings.TrimSpace(server.URL) != "" && normalizedTransport(server.Type) == "sse" {
		return sseClient{server: server}.listTools(ctx)
	}
	return nil, nil
}

func callServerTool(ctx context.Context, server domain.McpServerSettings, name string, arguments map[string]any) (toolCallResult, error) {
	if strings.TrimSpace(server.Command) != "" {
		return stdioClient{server: server}.callTool(ctx, name, arguments)
	}
	if strings.TrimSpace(server.URL) != "" && normalizedTransport(server.Type) == "http" {
		return httpClient{server: server}.callTool(ctx, name, arguments)
	}
	if strings.TrimSpace(server.URL) != "" && normalizedTransport(server.Type) == "sse" {
		return sseClient{server: server}.callTool(ctx, name, arguments)
	}
	return toolCallResult{}, fmt.Errorf("unsupported MCP transport for server %s", server.Name)
}

type stdioClient struct {
	server domain.McpServerSettings
}

func (c stdioClient) listTools(ctx context.Context) ([]toolDefinition, error) {
	session, err := c.start(ctx)
	if err != nil {
		return nil, err
	}
	defer session.close()
	if _, err := session.request(ctx, "initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "nocode-go", "version": "0.1.0"},
	}); err != nil {
		return nil, err
	}
	raw, err := session.request(ctx, "tools/list", map[string]any{})
	if err != nil {
		return nil, err
	}
	var result struct {
		Tools []toolDefinition `json:"tools"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, err
	}
	return result.Tools, nil
}

func (c stdioClient) callTool(ctx context.Context, name string, arguments map[string]any) (toolCallResult, error) {
	session, err := c.start(ctx)
	if err != nil {
		return toolCallResult{}, err
	}
	defer session.close()
	if _, err := session.request(ctx, "initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "nocode-go", "version": "0.1.0"},
	}); err != nil {
		return toolCallResult{}, err
	}
	raw, err := session.request(ctx, "tools/call", map[string]any{
		"name":      name,
		"arguments": arguments,
	})
	if err != nil {
		return toolCallResult{}, err
	}
	return parseToolCallResult(raw)
}

type httpClient struct {
	server domain.McpServerSettings
}

func (c httpClient) listTools(ctx context.Context) ([]toolDefinition, error) {
	if _, err := c.request(ctx, "initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "nocode-go", "version": "0.1.0"},
	}); err != nil {
		return nil, err
	}
	raw, err := c.request(ctx, "tools/list", map[string]any{})
	if err != nil {
		return nil, err
	}
	var result struct {
		Tools []toolDefinition `json:"tools"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, err
	}
	return result.Tools, nil
}

func (c httpClient) callTool(ctx context.Context, name string, arguments map[string]any) (toolCallResult, error) {
	if _, err := c.request(ctx, "initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "nocode-go", "version": "0.1.0"},
	}); err != nil {
		return toolCallResult{}, err
	}
	raw, err := c.request(ctx, "tools/call", map[string]any{
		"name":      name,
		"arguments": arguments,
	})
	if err != nil {
		return toolCallResult{}, err
	}
	return parseToolCallResult(raw)
}

func (c httpClient) request(ctx context.Context, method string, params any) (json.RawMessage, error) {
	payload, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  method,
		"params":  params,
	})
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.server.URL, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	for key, value := range headerPairs(c.server) {
		request.Header.Set(key, value)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(response.Body)
		return nil, fmt.Errorf("mcp http %s failed: %s %s", method, response.Status, strings.TrimSpace(string(body)))
	}
	var rpc rpcResponse
	if err := json.NewDecoder(response.Body).Decode(&rpc); err != nil {
		return nil, err
	}
	if rpc.Error != nil {
		return nil, fmt.Errorf("mcp %s failed: %s", method, rpc.Error.Message)
	}
	return rpc.Result, nil
}

type toolCallResult struct {
	Text    string
	Images  []domain.ContentBlock
	IsError bool
}

func parseToolCallResult(raw json.RawMessage) (toolCallResult, error) {
	var result struct {
		Content []struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			Data     string `json:"data"`
			MIMEType string `json:"mimeType"`
		} `json:"content"`
		StructuredContent json.RawMessage `json:"structuredContent"`
		IsError           bool            `json:"isError"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return toolCallResult{}, err
	}
	var builder strings.Builder
	images := make([]domain.ContentBlock, 0, len(result.Content))
	for _, item := range result.Content {
		switch item.Type {
		case "text":
			if item.Text == "" {
				continue
			}
			if builder.Len() > 0 {
				builder.WriteString("\n")
			}
			builder.WriteString(item.Text)
		case "image":
			mimeType := strings.ToLower(strings.TrimSpace(item.MIMEType))
			if len(images) >= 4 || len(item.Data) > 24<<20 || !strings.HasPrefix(mimeType, "image/") {
				continue
			}
			if _, err := base64.StdEncoding.DecodeString(item.Data); err != nil {
				continue
			}
			images = append(images, domain.ContentBlock{Type: domain.ContentImageURL, ImageURL: "data:" + mimeType + ";base64," + item.Data})
		}
	}
	structured := bytes.TrimSpace(result.StructuredContent)
	if len(structured) > 0 && string(structured) != "null" && string(structured) != "{}" {
		var formatted bytes.Buffer
		if json.Indent(&formatted, structured, "", "  ") == nil {
			if builder.Len() > 0 {
				builder.WriteString("\n\n结构化结果：\n")
			}
			builder.Write(formatted.Bytes())
		}
	}
	text := builder.String()
	if result.IsError && strings.TrimSpace(text) == "" {
		text = "插件工具执行失败。"
	}
	return toolCallResult{Text: text, Images: images, IsError: result.IsError}, nil
}

func (c stdioClient) start(ctx context.Context) (*stdioSession, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	cmd := exec.CommandContext(ctx, c.server.Command, c.server.Args...)
	if c.server.CWD != "" {
		cmd.Dir = c.server.CWD
	}
	cmd.Env = commandEnvironment(c.server)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	stderr := bytes.Buffer{}
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, err
	}
	return &stdioSession{
		cancel: cancel,
		cmd:    cmd,
		reader: bufio.NewReader(stdout),
		writer: stdin,
		stderr: &stderr,
		nextID: 1,
	}, nil
}

func commandEnvironment(server domain.McpServerSettings) []string {
	if server.Isolated {
		values := make([]string, 0, len(server.Env))
		for _, item := range server.Env {
			if item.Name != "" {
				values = append(values, item.Name+"="+item.Value)
			}
		}
		return values
	}
	return append(os.Environ(), envPairs(server)...)
}

type stdioSession struct {
	cancel context.CancelFunc
	cmd    *exec.Cmd
	reader *bufio.Reader
	writer io.WriteCloser
	stderr *bytes.Buffer
	nextID int64
}

func (s *stdioSession) request(ctx context.Context, method string, params any) (json.RawMessage, error) {
	id := s.nextID
	s.nextID++
	payload, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	})
	if err != nil {
		return nil, err
	}
	if _, err := fmt.Fprintf(s.writer, "Content-Length: %d\r\n\r\n%s", len(payload), payload); err != nil {
		return nil, err
	}
	for {
		raw, err := readFrame(s.reader)
		if err != nil {
			return nil, fmt.Errorf("%w: %s", err, s.stderr.String())
		}
		var response rpcResponse
		if err := json.Unmarshal(raw, &response); err != nil {
			return nil, err
		}
		if response.ID == nil || *response.ID != id {
			continue
		}
		if response.Error != nil {
			return nil, fmt.Errorf("mcp %s failed: %s", method, response.Error.Message)
		}
		return response.Result, nil
	}
}

func (s *stdioSession) close() {
	_ = s.writer.Close()
	s.cancel()
	_ = s.cmd.Wait()
}

func readFrame(reader *bufio.Reader) ([]byte, error) {
	contentLength := 0
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		name, value, ok := strings.Cut(line, ":")
		if ok && strings.EqualFold(strings.TrimSpace(name), "content-length") {
			contentLength, _ = strconv.Atoi(strings.TrimSpace(value))
		}
	}
	if contentLength <= 0 {
		return nil, fmt.Errorf("missing content-length")
	}
	body := make([]byte, contentLength)
	_, err := io.ReadFull(reader, body)
	return body, err
}

type rpcResponse struct {
	ID     *int64          `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type toolDefinition struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func envPairs(server domain.McpServerSettings) []string {
	values := make([]string, 0, len(server.Env)+len(server.PassEnv))
	for _, item := range server.Env {
		if item.Name != "" {
			values = append(values, item.Name+"="+item.Value)
		}
	}
	for _, name := range server.PassEnv {
		if value, ok := os.LookupEnv(name); ok {
			values = append(values, name+"="+value)
		}
	}
	return values
}

func headerPairs(server domain.McpServerSettings) map[string]string {
	headers := map[string]string{}
	for _, item := range server.Headers {
		if item.Name != "" {
			headers[item.Name] = item.Value
		}
	}
	for _, item := range server.EnvHeaders {
		if item.Name == "" || item.Value == "" {
			continue
		}
		if value, ok := os.LookupEnv(item.Value); ok && value != "" {
			headers[item.Name] = value
		}
	}
	if server.BearerTokenEnv != "" {
		if value, ok := os.LookupEnv(server.BearerTokenEnv); ok && value != "" {
			headers["Authorization"] = "Bearer " + value
		}
	}
	return headers
}

func normalizedTransport(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case "streamable_http", "streaming_http":
		return "http"
	case "eventsource":
		return "sse"
	default:
		return value
	}
}

var unsafeToolNameChars = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

func mcpToolName(serverName string, toolName string) string {
	serverName = unsafeToolNameChars.ReplaceAllString(strings.TrimSpace(serverName), "_")
	toolName = unsafeToolNameChars.ReplaceAllString(strings.TrimSpace(toolName), "_")
	return serverName + "__" + toolName
}
