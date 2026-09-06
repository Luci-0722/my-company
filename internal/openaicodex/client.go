package openaicodex

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"

	"nocode_go/internal/domain"
	"nocode_go/internal/llm"
)

const (
	messagePhaseMetadataKey = "openai_codex_message_phase"
)

// Stream 使用 ChatGPT Codex Responses SSE 发起模型请求。
func (m *Manager) Stream(ctx context.Context, request llm.Request) (llm.Stream, error) {
	credential, err := m.Credential(ctx, false)
	if err != nil {
		if errors.Is(err, ErrCredentialNotFound) {
			return nil, userError("login_required", "请先在模型设置中登录 ChatGPT。", http.StatusUnauthorized, err)
		}
		return nil, err
	}
	return m.startStream(ctx, request, credential, true)
}

func (m *Manager) startStream(ctx context.Context, request llm.Request, credential Credential, allowRefresh bool) (llm.Stream, error) {
	payload, err := buildResponsesRequest(request)
	if err != nil {
		return nil, userError("request_invalid", "Codex 请求内容无法处理，请检查当前会话。", http.StatusBadRequest, err)
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, m.backendURL+"/codex/responses", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	m.applyHeaders(httpRequest, credential)
	httpRequest.Header.Set("Content-Type", "application/json")
	httpRequest.Header.Set("Accept", "text/event-stream")
	httpRequest.Header.Set("OpenAI-Beta", "responses=experimental")
	if payload.PromptCacheKey != "" {
		httpRequest.Header.Set("session-id", payload.PromptCacheKey)
	}

	llm.ObserveRequest(ctx, payload)
	response, err := m.httpClient(ctx).Do(httpRequest)
	if err != nil {
		return nil, userError("request_failed", "无法连接 Codex 服务，请检查网络后重试。", http.StatusBadGateway, err)
	}
	if response.StatusCode == http.StatusUnauthorized && allowRefresh {
		response.Body.Close()
		refreshed, refreshErr := m.Credential(ctx, true)
		if refreshErr != nil {
			return nil, refreshErr
		}
		return m.startStream(ctx, request, refreshed, false)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		defer response.Body.Close()
		data, _ := io.ReadAll(io.LimitReader(response.Body, 64*1024))
		return nil, responseError(response.StatusCode, data)
	}
	m.updateRateLimits(response.Header)
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	return &responseStream{ctx: ctx, body: response.Body, scanner: scanner, slots: make(map[int]*responseSlot)}, nil
}

type responsesRequest struct {
	Model             string         `json:"model"`
	Store             bool           `json:"store"`
	Stream            bool           `json:"stream"`
	Instructions      string         `json:"instructions"`
	Input             []any          `json:"input"`
	Text              map[string]any `json:"text"`
	Include           []string       `json:"include"`
	PromptCacheKey    string         `json:"prompt_cache_key,omitempty"`
	ToolChoice        string         `json:"tool_choice"`
	ParallelToolCalls bool           `json:"parallel_tool_calls"`
	Tools             []any          `json:"tools,omitempty"`
	Reasoning         map[string]any `json:"reasoning,omitempty"`
}

func buildResponsesRequest(request llm.Request) (responsesRequest, error) {
	instructions := make([]string, 0, 2)
	input := make([]any, 0, len(request.Messages)*2)
	for index, message := range request.Messages {
		switch message.Role {
		case domain.RoleSystem:
			if text := messageText(message); text != "" {
				instructions = append(instructions, text)
			}
		case domain.RoleUser:
			content := convertUserContent(message.Content)
			if len(content) > 0 {
				input = append(input, map[string]any{"role": "user", "content": content})
			}
		case domain.RoleAssistant:
			if raw := strings.TrimSpace(message.ProviderMetadata[llm.ProviderMetadataOpenAICodexReasoningItems]); raw != "" {
				var reasoningItems []any
				if json.Unmarshal([]byte(raw), &reasoningItems) == nil {
					input = append(input, reasoningItems...)
				}
			}
			if text := messageText(message); text != "" {
				item := map[string]any{
					"type": "message", "role": "assistant", "status": "completed",
					"id":      fmt.Sprintf("msg_nocode_%d", index),
					"content": []any{map[string]any{"type": "output_text", "text": text, "annotations": []any{}}},
				}
				if phase := strings.TrimSpace(message.ProviderMetadata[messagePhaseMetadataKey]); phase != "" {
					item["phase"] = phase
				}
				input = append(input, item)
			}
			for _, call := range message.ToolCalls {
				callID, itemID := splitToolCallID(string(call.ID))
				arguments, err := json.Marshal(call.Arguments)
				if err != nil {
					return responsesRequest{}, err
				}
				item := map[string]any{"type": "function_call", "call_id": callID, "name": call.Name, "arguments": string(arguments)}
				if strings.HasPrefix(itemID, "fc_") {
					item["id"] = itemID
				}
				input = append(input, item)
			}
		case domain.RoleTool:
			if message.ToolResult == nil {
				continue
			}
			callID, _ := splitToolCallID(string(message.ToolResult.ToolCallID))
			input = append(input, map[string]any{"type": "function_call_output", "call_id": callID, "output": message.ToolResult.Content})
		}
	}
	if len(instructions) == 0 {
		instructions = append(instructions, "You are a helpful assistant.")
	}
	tools := make([]any, 0, len(request.Tools))
	for _, tool := range request.Tools {
		parameters := tool.Parameters
		if parameters == nil {
			parameters = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		tools = append(tools, map[string]any{
			"type": "function", "name": tool.Name, "description": tool.Description,
			"parameters": parameters, "strict": nil,
		})
	}
	result := responsesRequest{
		Model: request.Model, Store: false, Stream: true, Instructions: strings.Join(instructions, "\n\n"), Input: input,
		Text: map[string]any{"verbosity": "low"}, Include: []string{"reasoning.encrypted_content"},
		PromptCacheKey: promptCacheKey(request.Messages), ToolChoice: "auto", ParallelToolCalls: true, Tools: tools,
	}
	if effort := strings.TrimSpace(request.ReasoningEffort); effort != "" && effort != "off" {
		result.Reasoning = map[string]any{"effort": effort, "summary": "auto"}
	}
	return result, nil
}

func convertUserContent(blocks []domain.ContentBlock) []any {
	content := make([]any, 0, len(blocks))
	for _, block := range blocks {
		switch block.Type {
		case domain.ContentText:
			if block.Text != "" {
				content = append(content, map[string]any{"type": "input_text", "text": block.Text})
			}
		case domain.ContentImageURL:
			if block.ImageURL != "" {
				content = append(content, map[string]any{"type": "input_image", "detail": "auto", "image_url": block.ImageURL})
			}
		}
	}
	if localFiles := llm.LocalFileContext(blocks); localFiles != "" {
		content = append(content, map[string]any{"type": "input_text", "text": localFiles})
	}
	return content
}

func messageText(message domain.Message) string {
	var text strings.Builder
	for _, block := range message.Content {
		if block.Type == domain.ContentText {
			text.WriteString(block.Text)
		}
	}
	return text.String()
}

var cacheKeyCleaner = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

func promptCacheKey(messages []domain.Message) string {
	for _, message := range messages {
		if message.ConversationID == "" {
			continue
		}
		key := "nocode_" + string(message.ConversationID) + "_" + message.AgentID
		key = cacheKeyCleaner.ReplaceAllString(key, "_")
		if len(key) > 64 {
			key = key[:64]
		}
		return strings.TrimRight(key, "_")
	}
	return ""
}

func splitToolCallID(value string) (string, string) {
	parts := strings.SplitN(value, "|", 2)
	callID := strings.TrimSpace(parts[0])
	if callID == "" {
		callID = "call_nocode"
	}
	if len(parts) == 2 {
		return callID, strings.TrimSpace(parts[1])
	}
	return callID, ""
}

type responseSlot struct {
	Type      string
	ID        string
	Phase     string
	CallID    string
	Name      string
	Arguments strings.Builder
}

type responseStream struct {
	ctx          context.Context
	body         io.ReadCloser
	scanner      *bufio.Scanner
	slots        map[int]*responseSlot
	queue        []llm.Chunk
	reasoning    []json.RawMessage
	messagePhase string
	terminal     bool
}

func (s *responseStream) Recv() (llm.Chunk, error) {
	if len(s.queue) > 0 {
		chunk := s.queue[0]
		s.queue = s.queue[1:]
		return chunk, nil
	}
	if s.terminal {
		return llm.Chunk{}, io.EOF
	}
	for s.scanner.Scan() {
		line := strings.TrimSpace(s.scanner.Text())
		if line == "" || strings.HasPrefix(line, ":") || !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			if !s.terminal {
				return llm.Chunk{}, userError("stream_incomplete", "Codex 响应提前结束，请重试。", http.StatusBadGateway, nil)
			}
			return llm.Chunk{}, io.EOF
		}
		chunk, ok, err := s.decode([]byte(data))
		if err != nil {
			return llm.Chunk{}, err
		}
		if ok {
			return chunk, nil
		}
	}
	if err := s.scanner.Err(); err != nil {
		return llm.Chunk{}, userError("stream_read_failed", "Codex 流式响应中断，请重试。", http.StatusBadGateway, err)
	}
	if !s.terminal {
		return llm.Chunk{}, userError("stream_incomplete", "Codex 响应提前结束，请重试。", http.StatusBadGateway, nil)
	}
	return llm.Chunk{}, io.EOF
}

func (s *responseStream) Close() error { return s.body.Close() }

func (s *responseStream) decode(data []byte) (llm.Chunk, bool, error) {
	var envelope struct {
		Type        string          `json:"type"`
		OutputIndex int             `json:"output_index"`
		Delta       string          `json:"delta"`
		Arguments   string          `json:"arguments"`
		Message     string          `json:"message"`
		Code        string          `json:"code"`
		Item        json.RawMessage `json:"item"`
		Response    json.RawMessage `json:"response"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return llm.Chunk{}, false, userError("stream_format_changed", "Codex 响应格式已经变化，请更新应用后重试。", http.StatusBadGateway, err)
	}
	if s.ctx != nil && len(envelope.Response) > 0 {
		var response struct {
			Model string `json:"model"`
		}
		if json.Unmarshal(envelope.Response, &response) == nil {
			llm.ObserveResponseModel(s.ctx, response.Model)
		}
	}
	switch envelope.Type {
	case "response.output_item.added":
		var item struct {
			Type      string `json:"type"`
			ID        string `json:"id"`
			Phase     string `json:"phase"`
			CallID    string `json:"call_id"`
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		}
		if json.Unmarshal(envelope.Item, &item) != nil {
			return llm.Chunk{}, false, nil
		}
		slot := &responseSlot{Type: item.Type, ID: item.ID, Phase: item.Phase, CallID: item.CallID, Name: item.Name}
		slot.Arguments.WriteString(item.Arguments)
		s.slots[envelope.OutputIndex] = slot
		if s.ctx != nil && item.Type == "function_call" {
			llm.ObserveOutput(s.ctx, llm.ChunkToolCall)
		}
	case "response.reasoning_summary_text.delta", "response.reasoning_text.delta":
		if envelope.Delta != "" {
			return llm.Chunk{Type: llm.ChunkThinking, Text: envelope.Delta}, true, nil
		}
	case "response.reasoning_summary_part.done":
		return llm.Chunk{Type: llm.ChunkThinking, Text: "\n\n"}, true, nil
	case "response.output_text.delta", "response.refusal.delta":
		if envelope.Delta != "" {
			return llm.Chunk{Type: llm.ChunkText, Text: envelope.Delta}, true, nil
		}
	case "response.function_call_arguments.delta":
		if s.ctx != nil && envelope.Delta != "" {
			llm.ObserveOutput(s.ctx, llm.ChunkToolCall)
		}
		if slot := s.slots[envelope.OutputIndex]; slot != nil {
			slot.Arguments.WriteString(envelope.Delta)
		}
	case "response.function_call_arguments.done":
		if slot := s.slots[envelope.OutputIndex]; slot != nil && envelope.Arguments != "" {
			slot.Arguments.Reset()
			slot.Arguments.WriteString(envelope.Arguments)
		}
	case "response.output_item.done":
		return s.finishItem(envelope.OutputIndex, envelope.Item)
	case "response.completed", "response.incomplete":
		if reasoning := reasoningItemsFromResponse(envelope.Response); len(reasoning) > 0 {
			s.reasoning = reasoning
		}
		usage := parseResponsesUsage(envelope.Response)
		metadata := map[string]string{}
		if len(s.reasoning) > 0 {
			if raw, err := json.Marshal(s.reasoning); err == nil {
				metadata[llm.ProviderMetadataOpenAICodexReasoningItems] = string(raw)
			}
		}
		if s.messagePhase == "" {
			s.messagePhase = messagePhaseFromResponse(envelope.Response)
		}
		if s.messagePhase != "" {
			metadata[messagePhaseMetadataKey] = s.messagePhase
		}
		s.terminal = true
		return llm.Chunk{Type: llm.ChunkDone, Usage: usage, Metadata: metadata}, true, nil
	case "response.failed":
		return llm.Chunk{}, false, userError("response_failed", "Codex 无法完成本次回复，请稍后重试。", http.StatusBadGateway, nil)
	case "error":
		return llm.Chunk{}, false, userError("stream_error", "Codex 返回了错误，请稍后重试。", http.StatusBadGateway, fmt.Errorf("%s: %s", envelope.Code, envelope.Message))
	}
	return llm.Chunk{}, false, nil
}

func (s *responseStream) finishItem(index int, raw json.RawMessage) (llm.Chunk, bool, error) {
	var item struct {
		Type      string `json:"type"`
		ID        string `json:"id"`
		Phase     string `json:"phase"`
		CallID    string `json:"call_id"`
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	}
	if err := json.Unmarshal(raw, &item); err != nil {
		return llm.Chunk{}, false, userError("stream_format_changed", "Codex 响应格式已经变化，请更新应用后重试。", http.StatusBadGateway, err)
	}
	if item.Type == "reasoning" {
		s.reasoning = append(s.reasoning, append(json.RawMessage(nil), raw...))
		delete(s.slots, index)
		return llm.Chunk{}, false, nil
	}
	if item.Type == "message" {
		if item.Phase == "" {
			if slot := s.slots[index]; slot != nil {
				item.Phase = slot.Phase
			}
		}
		if item.Phase != "" {
			s.messagePhase = item.Phase
		}
		delete(s.slots, index)
		return llm.Chunk{}, false, nil
	}
	if item.Type != "function_call" {
		delete(s.slots, index)
		return llm.Chunk{}, false, nil
	}
	slot := s.slots[index]
	if slot != nil {
		if item.ID == "" {
			item.ID = slot.ID
		}
		if item.CallID == "" {
			item.CallID = slot.CallID
		}
		if item.Name == "" {
			item.Name = slot.Name
		}
		if item.Arguments == "" {
			item.Arguments = slot.Arguments.String()
		}
	}
	delete(s.slots, index)
	arguments := map[string]any{}
	if strings.TrimSpace(item.Arguments) != "" {
		if err := json.Unmarshal([]byte(item.Arguments), &arguments); err != nil {
			return llm.Chunk{}, false, userError("tool_arguments_invalid", "Codex 返回了无法识别的工具参数。", http.StatusBadGateway, err)
		}
	}
	id := item.CallID
	if id == "" {
		id = fmt.Sprintf("call_nocode_%d", index)
	}
	if item.ID != "" {
		id += "|" + item.ID
	}
	call := domain.ToolCall{ID: domain.ID(id), Name: item.Name, Arguments: arguments}
	return llm.Chunk{Type: llm.ChunkToolCall, ToolCall: &call}, true, nil
}

func messagePhaseFromResponse(raw json.RawMessage) string {
	var response struct {
		Output []struct {
			Type  string `json:"type"`
			Phase string `json:"phase"`
		} `json:"output"`
	}
	if json.Unmarshal(raw, &response) != nil {
		return ""
	}
	for index := len(response.Output) - 1; index >= 0; index-- {
		item := response.Output[index]
		if item.Type == "message" && item.Phase != "" {
			return item.Phase
		}
	}
	return ""
}

func reasoningItemsFromResponse(raw json.RawMessage) []json.RawMessage {
	var response struct {
		Output []json.RawMessage `json:"output"`
	}
	if json.Unmarshal(raw, &response) != nil {
		return nil
	}
	items := make([]json.RawMessage, 0)
	for _, item := range response.Output {
		var kind struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(item, &kind) == nil && kind.Type == "reasoning" {
			items = append(items, append(json.RawMessage(nil), item...))
		}
	}
	return items
}

func parseResponsesUsage(raw json.RawMessage) map[string]int64 {
	var response struct {
		Usage *struct {
			InputTokens  *int64 `json:"input_tokens"`
			OutputTokens *int64 `json:"output_tokens"`
			TotalTokens  *int64 `json:"total_tokens"`
			InputDetails struct {
				CachedTokens *int64 `json:"cached_tokens"`
			} `json:"input_tokens_details"`
			OutputDetails struct {
				ReasoningTokens *int64 `json:"reasoning_tokens"`
			} `json:"output_tokens_details"`
		} `json:"usage"`
	}
	if json.Unmarshal(raw, &response) != nil || response.Usage == nil {
		return nil
	}
	// 供应商没有返回的字段保持未知；明确返回的 0 仍然是已知用量。
	usage := make(map[string]int64)
	for _, field := range []struct {
		key   string
		value *int64
	}{
		{"prompt_tokens", response.Usage.InputTokens},
		{"completion_tokens", response.Usage.OutputTokens},
		{"total_tokens", response.Usage.TotalTokens},
		{"cache_read_input_tokens", response.Usage.InputDetails.CachedTokens},
		{"reasoning_tokens", response.Usage.OutputDetails.ReasoningTokens},
	} {
		if field.value != nil {
			usage[field.key] = *field.value
		}
	}
	if len(usage) == 0 {
		return nil
	}
	return usage
}

func responseError(status int, data []byte) error {
	var payload struct {
		Error struct {
			Code     string `json:"code"`
			Type     string `json:"type"`
			Message  string `json:"message"`
			PlanType string `json:"plan_type"`
			ResetsAt int64  `json:"resets_at"`
		} `json:"error"`
	}
	_ = json.Unmarshal(data, &payload)
	code := payload.Error.Code
	if code == "" {
		code = payload.Error.Type
	}
	if status == http.StatusUnauthorized {
		return userError("login_expired", "ChatGPT 登录已失效，请重新登录。", status, nil)
	}
	if status == http.StatusTooManyRequests || strings.Contains(strings.ToLower(code), "usage_limit") || strings.Contains(strings.ToLower(code), "rate_limit") {
		message := "Codex 订阅额度已用完，请等待额度恢复。"
		if payload.Error.ResetsAt > 0 {
			message = "Codex 订阅额度已用完，恢复后可以继续使用。"
		}
		return userError("usage_limit_reached", message, status, nil)
	}
	if status == http.StatusBadRequest {
		return userError("request_rejected", "Codex 无法处理当前请求，可能是模型或协议已经变化。", status, nil)
	}
	return userError("backend_error", "Codex 服务暂时不可用，请稍后重试。", status, nil)
}
