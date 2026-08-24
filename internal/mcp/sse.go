package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"nocode_go/internal/domain"
)

type sseClient struct {
	server domain.McpServerSettings
}

func (c sseClient) listTools(ctx context.Context) ([]toolDefinition, error) {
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

func (c sseClient) callTool(
	ctx context.Context,
	name string,
	arguments map[string]any,
	metadata toolCallMetadata,
) (toolCallResult, error) {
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
	raw, err := session.request(ctx, "tools/call", toolCallParams(name, arguments, metadata))
	if err != nil {
		return toolCallResult{}, err
	}
	return parseToolCallResult(raw)
}

func (c sseClient) start(ctx context.Context) (*sseSession, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.server.URL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "text/event-stream")
	for key, value := range headerPairs(c.server) {
		request.Header.Set(key, value)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		defer response.Body.Close()
		body, _ := io.ReadAll(response.Body)
		return nil, fmt.Errorf("mcp sse connect failed: %s %s", response.Status, strings.TrimSpace(string(body)))
	}
	session := &sseSession{
		server:   c.server,
		response: response,
		reader:   bufio.NewReader(response.Body),
		nextID:   1,
	}
	for {
		event, err := session.readEvent()
		if err != nil {
			session.close()
			return nil, err
		}
		if event.Name == "endpoint" && strings.TrimSpace(event.Data) != "" {
			endpoint, err := resolveSSEEndpoint(c.server.URL, event.Data)
			if err != nil {
				session.close()
				return nil, err
			}
			session.endpoint = endpoint
			return session, nil
		}
	}
}

type sseSession struct {
	server   domain.McpServerSettings
	endpoint string
	response *http.Response
	reader   *bufio.Reader
	nextID   int64
}

func (s *sseSession) request(ctx context.Context, method string, params any) (json.RawMessage, error) {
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
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	for key, value := range headerPairs(s.server) {
		request.Header.Set(key, value)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(response.Body)
		return nil, fmt.Errorf("mcp sse %s failed: %s %s", method, response.Status, strings.TrimSpace(string(body)))
	}
	if response.Header.Get("Content-Type") != "" && strings.Contains(response.Header.Get("Content-Type"), "application/json") {
		var rpc rpcResponse
		if err := json.NewDecoder(response.Body).Decode(&rpc); err != nil {
			return nil, err
		}
		if rpc.Error != nil {
			return nil, fmt.Errorf("mcp %s failed: %s", method, rpc.Error.Message)
		}
		return rpc.Result, nil
	}
	for {
		event, err := s.readEvent()
		if err != nil {
			return nil, err
		}
		if event.Data == "" {
			continue
		}
		var rpc rpcResponse
		if err := json.Unmarshal([]byte(event.Data), &rpc); err != nil {
			continue
		}
		if rpc.ID == nil || *rpc.ID != id {
			continue
		}
		if rpc.Error != nil {
			return nil, fmt.Errorf("mcp %s failed: %s", method, rpc.Error.Message)
		}
		return rpc.Result, nil
	}
}

func (s *sseSession) readEvent() (sseEvent, error) {
	return readSSEEvent(s.reader)
}

func (s *sseSession) close() {
	if s.response != nil && s.response.Body != nil {
		_ = s.response.Body.Close()
	}
}

type sseEvent struct {
	Name string
	Data string
}

func readSSEEvent(reader *bufio.Reader) (sseEvent, error) {
	var event sseEvent
	var data []string
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return sseEvent{}, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			event.Data = strings.Join(data, "\n")
			return event, nil
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		name, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		value = strings.TrimPrefix(value, " ")
		switch name {
		case "event":
			event.Name = value
		case "data":
			data = append(data, value)
		}
	}
}

func resolveSSEEndpoint(base string, endpoint string) (string, error) {
	baseURL, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	endpointURL, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil {
		return "", err
	}
	return baseURL.ResolveReference(endpointURL).String(), nil
}
