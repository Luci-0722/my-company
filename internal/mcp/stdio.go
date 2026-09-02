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
	"strings"
	"sync"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/tools"
)

// LoadTools 从 MCP 设置中加载可用工具。
func LoadTools(ctx context.Context, settings domain.McpSettings) ([]tools.Tool, error) {
	return loadTools(ctx, settings, func(server domain.McpServerSettings) tools.PermissionMode {
		if strings.TrimSpace(server.PermissionMode) == string(tools.PermissionNone) {
			return tools.PermissionNone
		}
		return tools.PermissionAsk
	})
}

// LoadToolsWithPermission 从 MCP 设置加载工具，并统一指定宿主侧权限策略。
func LoadToolsWithPermission(ctx context.Context, settings domain.McpSettings, permissionMode tools.PermissionMode) ([]tools.Tool, error) {
	return loadTools(ctx, settings, func(domain.McpServerSettings) tools.PermissionMode {
		return permissionMode
	})
}

func loadTools(ctx context.Context, settings domain.McpSettings, permissionModeFor func(domain.McpServerSettings) tools.PermissionMode) ([]tools.Tool, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	var loaded []tools.Tool
	for _, server := range settings.Servers {
		if !server.Enabled {
			continue
		}
		toolDefs, client, err := connectServer(ctx, server)
		if err != nil {
			return loaded, err
		}
		permissionMode := permissionModeFor(server)
		for _, def := range toolDefs {
			loaded = append(loaded, Tool{
				server: server, definition: def, client: client, permissionMode: permissionMode,
			})
		}
	}
	return loaded, nil
}

// Tool 是一个 MCP 工具包装器。
type Tool struct {
	server         domain.McpServerSettings
	definition     toolDefinition
	client         serverClient
	permissionMode tools.PermissionMode
}

// Spec 返回模型可见工具规格。
func (t Tool) Spec() tools.Spec {
	return tools.Spec{
		Name:           mcpToolName(t.server.Name, t.definition.Name),
		Description:    t.definition.Description,
		Parameters:     t.definition.InputSchema,
		PermissionMode: t.permissionMode,
		Source:         tools.ToolSourceMCP,
		CompanyWide:    true,
		CompanyScope:   t.server.Name,
	}
}

// Execute 调用 MCP server 上的工具。
func (t Tool) Execute(ctx context.Context, exec tools.Execution) (domain.ToolResult, error) {
	result, err := t.client.callTool(ctx, t.definition.Name, exec.Call.Arguments, toolCallMetadata{
		RunID:          string(exec.RunID),
		ConversationID: string(exec.Conversation.ID),
	})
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

type serverClient interface {
	callTool(context.Context, string, map[string]any, toolCallMetadata) (toolCallResult, error)
}

type toolCallMetadata struct {
	RunID          string
	ConversationID string
}

func toolCallParams(name string, arguments map[string]any, metadata toolCallMetadata) map[string]any {
	nocode := map[string]any{}
	if metadata.RunID != "" {
		nocode["runId"] = metadata.RunID
	}
	if metadata.ConversationID != "" {
		nocode["conversationId"] = metadata.ConversationID
	}
	params := map[string]any{"name": name, "arguments": arguments}
	if len(nocode) > 0 {
		params["_meta"] = map[string]any{"nocode": nocode}
	}
	return params
}

func connectServer(ctx context.Context, server domain.McpServerSettings) ([]toolDefinition, serverClient, error) {
	if strings.TrimSpace(server.Command) != "" {
		client := &stdioClient{server: server, idleTimeout: 15 * time.Minute}
		definitions, err := client.listTools(ctx)
		return definitions, client, err
	}
	if strings.TrimSpace(server.URL) != "" && normalizedTransport(server.Type) == "http" {
		client := httpClient{server: server}
		definitions, err := client.listTools(ctx)
		return definitions, client, err
	}
	if strings.TrimSpace(server.URL) != "" && normalizedTransport(server.Type) == "sse" {
		client := sseClient{server: server}
		definitions, err := client.listTools(ctx)
		return definitions, client, err
	}
	return nil, nil, fmt.Errorf("unsupported MCP transport for server %s", server.Name)
}

type stdioClient struct {
	server      domain.McpServerSettings
	mu          sync.Mutex
	session     *stdioSession
	idleTimer   *time.Timer
	idleTimeout time.Duration
	idleVersion uint64
}

func (c *stdioClient) listTools(ctx context.Context) ([]toolDefinition, error) {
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

func (c *stdioClient) callTool(
	ctx context.Context,
	name string,
	arguments map[string]any,
	metadata toolCallMetadata,
) (toolCallResult, error) {
	raw, err := c.request(ctx, "tools/call", toolCallParams(name, arguments, metadata))
	if err != nil {
		return toolCallResult{}, err
	}
	return parseToolCallResult(raw)
}

func (c *stdioClient) request(ctx context.Context, method string, params any) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	if c.session == nil {
		session, err := c.start()
		if err != nil {
			return nil, err
		}
		c.session = session
		if _, err := c.requestLocked(ctx, "initialize", map[string]any{
			"protocolVersion": "2025-06-18",
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "nocode-go", "version": "0.1.0"},
		}); err != nil {
			c.closeLocked()
			return nil, err
		}
		if err := c.session.notify("notifications/initialized", map[string]any{}); err != nil {
			c.closeLocked()
			return nil, err
		}
	}
	raw, err := c.requestLocked(ctx, method, params)
	if err != nil {
		c.closeLocked()
		return nil, err
	}
	c.resetIdleTimerLocked()
	return raw, nil
}

func (c *stdioClient) requestLocked(ctx context.Context, method string, params any) (json.RawMessage, error) {
	type response struct {
		value json.RawMessage
		err   error
	}
	done := make(chan response, 1)
	go func() {
		value, err := c.session.request(method, params)
		done <- response{value: value, err: err}
	}()
	select {
	case result := <-done:
		return result.value, result.err
	case <-ctx.Done():
		c.session.terminate()
		<-done
		return nil, ctx.Err()
	}
}

func (c *stdioClient) resetIdleTimerLocked() {
	if c.idleTimeout <= 0 {
		return
	}
	if c.idleTimer != nil {
		c.idleTimer.Stop()
	}
	c.idleVersion++
	version := c.idleVersion
	c.idleTimer = time.AfterFunc(c.idleTimeout, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.idleVersion != version {
			return
		}
		c.closeLocked()
	})
}

func (c *stdioClient) closeLocked() {
	c.idleVersion++
	if c.idleTimer != nil {
		c.idleTimer.Stop()
		c.idleTimer = nil
	}
	if c.session != nil {
		c.session.close()
		c.session = nil
	}
}

func (c *stdioClient) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closeLocked()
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

func (c httpClient) callTool(
	ctx context.Context,
	name string,
	arguments map[string]any,
	metadata toolCallMetadata,
) (toolCallResult, error) {
	if _, err := c.request(ctx, "initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "nocode-go", "version": "0.1.0"},
	}); err != nil {
		return toolCallResult{}, err
	}
	raw, err := c.request(ctx, "tools/call", toolCallParams(name, arguments, metadata))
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

func (c *stdioClient) start() (*stdioSession, error) {
	cmd := exec.Command(c.server.Command, c.server.Args...)
	if c.server.CWD != "" {
		cmd.Dir = c.server.CWD
	}
	cmd.Env = commandEnvironment(c.server)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr := bytes.Buffer{}
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &stdioSession{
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
	cmd    *exec.Cmd
	reader *bufio.Reader
	writer io.WriteCloser
	stderr *bytes.Buffer
	nextID int64
	wait   sync.Once
}

func (s *stdioSession) request(method string, params any) (json.RawMessage, error) {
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
	if err := s.writeMessage(payload); err != nil {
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

func (s *stdioSession) notify(method string, params any) error {
	payload, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"method":  method,
		"params":  params,
	})
	if err != nil {
		return err
	}
	return s.writeMessage(payload)
}

func (s *stdioSession) writeMessage(payload []byte) error {
	_, err := s.writer.Write(append(payload, '\n'))
	return err
}

func (s *stdioSession) close() {
	_ = s.writer.Close()
	s.waitForExit()
}

func (s *stdioSession) terminate() {
	_ = s.writer.Close()
	if s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
	s.waitForExit()
}

func (s *stdioSession) waitForExit() {
	s.wait.Do(func() {
		done := make(chan struct{})
		go func() {
			_ = s.cmd.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			if s.cmd.Process != nil {
				_ = s.cmd.Process.Kill()
			}
			<-done
		}
	})
}

func readFrame(reader *bufio.Reader) ([]byte, error) {
	for {
		line, err := reader.ReadBytes('\n')
		message := bytes.TrimSpace(line)
		if len(message) > 0 {
			return message, nil
		}
		if err != nil {
			return nil, err
		}
	}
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
