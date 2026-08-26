package openai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"

	"nocode_go/internal/domain"
	"nocode_go/internal/llm"
)

const defaultBaseURL = "https://api.openai.com/v1"

// ImageInputCapabilityCache 在当前进程内记录端点与模型的图片输入能力。
// 缓存只记录供应商明确声明“不支持图片”的结果，应用重启后自动清空。
type ImageInputCapabilityCache struct {
	unsupported sync.Map
}

func (c *ImageInputCapabilityCache) isUnsupported(baseURL, model string) bool {
	if c == nil {
		return false
	}
	_, ok := c.unsupported.Load(imageInputCapabilityKey(baseURL, model))
	return ok
}

func (c *ImageInputCapabilityCache) markUnsupported(baseURL, model string) {
	if c == nil {
		return
	}
	c.unsupported.Store(imageInputCapabilityKey(baseURL, model), struct{}{})
}

func imageInputCapabilityKey(baseURL, model string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = defaultBaseURL
	}
	return base + "\x00" + strings.TrimSpace(model)
}

// Client 是基于 OpenAI Chat Completions streaming 的 LLM 适配器。
type Client struct {
	APIKey                 string
	BaseURL                string
	HTTPClient             *http.Client
	ImageInputCapabilities *ImageInputCapabilityCache
	DisableImageInput      bool
}

// Stream 发起一次 OpenAI 流式请求。
func (c Client) Stream(ctx context.Context, req llm.Request) (llm.Stream, error) {
	if strings.TrimSpace(c.APIKey) == "" {
		return nil, fmt.Errorf("openai api key is empty")
	}
	if c.ImageInputCapabilities.isUnsupported(c.BaseURL, req.Model) {
		c.DisableImageInput = true
	}
	body, err := json.Marshal(c.buildRequest(req))
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.chatCompletionsURL(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.APIKey)
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")

	client := c.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		bodyText := string(data)
		if c.shouldRetryWithoutImageInput(resp.StatusCode, bodyText, req) {
			if isModelImageInputUnsupported(bodyText) {
				c.ImageInputCapabilities.markUnsupported(c.BaseURL, req.Model)
			}
			next := c
			next.DisableImageInput = true
			return next.Stream(ctx, req)
		}
		return nil, fmt.Errorf("openai request failed: status=%d body=%s", resp.StatusCode, bodyText)
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	return &stream{
		body:    resp.Body,
		scanner: scanner,
		tools:   make(map[int]*toolAccumulator),
	}, nil
}

func (c Client) buildRequest(req llm.Request) chatRequest {
	return chatRequest{
		Model:           req.Model,
		ReasoningEffort: req.ReasoningEffort,
		Stream:          true,
		StreamOptions:   chatStreamOptions{IncludeUsage: true},
		Messages:        convertMessages(req.Messages, c.supportsImageInput()),
		Tools:           convertTools(req.Tools),
	}
}

func (c Client) supportsImageInput() bool {
	return !c.DisableImageInput
}

func (c Client) shouldRetryWithoutImageInput(status int, body string, req llm.Request) bool {
	if c.DisableImageInput || status != http.StatusBadRequest || !requestHasImageInput(req) {
		return false
	}
	lowered := strings.ToLower(body)
	return strings.Contains(lowered, "image_url") ||
		strings.Contains(lowered, "image input") ||
		strings.Contains(lowered, "multimodal") ||
		isModelImageInputUnsupported(lowered) ||
		(strings.Contains(lowered, "messages.content.type") && strings.Contains(lowered, "text"))
}

func isModelImageInputUnsupported(body string) bool {
	return strings.Contains(strings.ToLower(body), "does not support image")
}

func requestHasImageInput(req llm.Request) bool {
	for _, message := range req.Messages {
		for _, block := range message.Content {
			if block.Type == domain.ContentImageURL {
				return true
			}
		}
	}
	return false
}

func (c Client) chatCompletionsURL() string {
	base := strings.TrimRight(c.BaseURL, "/")
	if base == "" {
		base = defaultBaseURL
	}
	return base + "/chat/completions"
}

type stream struct {
	body    io.ReadCloser
	scanner *bufio.Scanner
	queue   []llm.Chunk
	tools   map[int]*toolAccumulator
	done    bool
}

// Recv 返回下一个 runtime chunk。
func (s *stream) Recv() (llm.Chunk, error) {
	if len(s.queue) > 0 {
		chunk := s.queue[0]
		s.queue = s.queue[1:]
		return chunk, nil
	}
	if s.done {
		return llm.Chunk{}, io.EOF
	}
	for s.scanner.Scan() {
		line := strings.TrimSpace(s.scanner.Text())
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			s.done = true
			return llm.Chunk{Type: llm.ChunkDone}, nil
		}
		chunk, ok, err := s.decode(data)
		if err != nil {
			return llm.Chunk{}, err
		}
		if ok {
			return chunk, nil
		}
	}
	if err := s.scanner.Err(); err != nil {
		return llm.Chunk{}, err
	}
	s.done = true
	return llm.Chunk{Type: llm.ChunkDone}, nil
}

// Close 关闭底层 HTTP 响应体。
func (s *stream) Close() error {
	return s.body.Close()
}

func (s *stream) decode(data string) (llm.Chunk, bool, error) {
	var chunk chatStreamChunk
	if err := json.Unmarshal([]byte(data), &chunk); err != nil {
		return llm.Chunk{}, false, err
	}
	if len(chunk.Choices) == 0 {
		if len(chunk.Usage) > 0 {
			return llm.Chunk{Type: llm.ChunkDone, Usage: chunk.Usage.asMap()}, true, nil
		}
		return llm.Chunk{}, false, nil
	}
	choice := chunk.Choices[0]
	if choice.Delta.ReasoningContent != "" {
		if choice.Delta.Content != "" {
			s.queue = append(s.queue, llm.Chunk{Type: llm.ChunkText, Text: choice.Delta.Content})
		}
		return llm.Chunk{Type: llm.ChunkThinking, Text: choice.Delta.ReasoningContent}, true, nil
	}
	if choice.Delta.Content != "" {
		return llm.Chunk{Type: llm.ChunkText, Text: choice.Delta.Content}, true, nil
	}
	for _, toolCall := range choice.Delta.ToolCalls {
		acc := s.tools[toolCall.Index]
		if acc == nil {
			acc = &toolAccumulator{}
			s.tools[toolCall.Index] = acc
		}
		if toolCall.ID != "" {
			acc.id = toolCall.ID
		}
		if toolCall.Function.Name != "" {
			acc.name = toolCall.Function.Name
		}
		acc.arguments.WriteString(toolCall.Function.Arguments)
	}
	if choice.FinishReason == "tool_calls" {
		indexes := make([]int, 0, len(s.tools))
		for index := range s.tools {
			indexes = append(indexes, index)
		}
		sort.Ints(indexes)
		for _, index := range indexes {
			acc := s.tools[index]
			call, err := acc.toolCall()
			if err != nil {
				return llm.Chunk{}, false, err
			}
			s.queue = append(s.queue, llm.Chunk{Type: llm.ChunkToolCall, ToolCall: &call})
		}
		s.tools = make(map[int]*toolAccumulator)
		if len(s.queue) == 0 {
			return llm.Chunk{}, false, nil
		}
		chunk := s.queue[0]
		s.queue = s.queue[1:]
		return chunk, true, nil
	}
	if choice.FinishReason != "" {
		return llm.Chunk{Type: llm.ChunkDone, Usage: chunk.Usage.asMap()}, true, nil
	}
	return llm.Chunk{}, false, nil
}

type toolAccumulator struct {
	id        string
	name      string
	arguments strings.Builder
}

func (a *toolAccumulator) toolCall() (domain.ToolCall, error) {
	args := map[string]any{}
	raw := strings.TrimSpace(a.arguments.String())
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &args); err != nil {
			return domain.ToolCall{}, err
		}
	}
	return domain.ToolCall{
		ID:        domain.ID(a.id),
		Name:      a.name,
		Arguments: args,
	}, nil
}

type chatRequest struct {
	Model           string            `json:"model"`
	ReasoningEffort string            `json:"reasoning_effort,omitempty"`
	Stream          bool              `json:"stream"`
	StreamOptions   chatStreamOptions `json:"stream_options,omitempty"`
	Messages        []chatMessage     `json:"messages"`
	Tools           []chatTool        `json:"tools,omitempty"`
}

type chatStreamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

type chatMessage struct {
	Role             string         `json:"role"`
	Content          any            `json:"content,omitempty"`
	ReasoningContent string         `json:"reasoning_content,omitempty"`
	ToolCallID       string         `json:"tool_call_id,omitempty"`
	ToolCalls        []chatToolCall `json:"tool_calls,omitempty"`
}

type chatToolCall struct {
	ID       string           `json:"id"`
	Type     string           `json:"type"`
	Function chatToolFunction `json:"function"`
}

type chatToolFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type chatTool struct {
	Type     string             `json:"type"`
	Function chatToolDefinition `json:"function"`
}

type chatToolDefinition struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
}

type chatStreamChunk struct {
	Usage   usageMap `json:"usage,omitempty"`
	Choices []struct {
		Delta struct {
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
			ToolCalls        []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Type     string `json:"type"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
}

type usageMap map[string]int64

func (u *usageMap) UnmarshalJSON(data []byte) error {
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	out := make(map[string]int64)
	for key, raw := range fields {
		var number json.Number
		if err := json.Unmarshal(raw, &number); err == nil {
			if value, err := number.Int64(); err == nil {
				out[key] = value
				continue
			}
			if value, err := strconv.ParseFloat(number.String(), 64); err == nil {
				out[key] = int64(value)
			}
		}
	}
	if _, exists := out["cache_read_input_tokens"]; !exists {
		if value, ok := out["prompt_cache_hit_tokens"]; ok {
			out["cache_read_input_tokens"] = value
		} else if raw, ok := fields["prompt_tokens_details"]; ok {
			var details struct {
				CachedTokens *int64 `json:"cached_tokens"`
			}
			if err := json.Unmarshal(raw, &details); err == nil && details.CachedTokens != nil {
				out["cache_read_input_tokens"] = *details.CachedTokens
			}
		}
	}
	*u = out
	return nil
}

func (u usageMap) asMap() map[string]int64 {
	if len(u) == 0 {
		return nil
	}
	out := make(map[string]int64, len(u))
	for key, value := range u {
		out[key] = value
	}
	return out
}

func convertMessages(messages []domain.Message, supportsImageInput bool) []chatMessage {
	out := make([]chatMessage, 0, len(messages))
	for _, message := range messages {
		item := chatMessage{
			Role:             string(message.Role),
			ReasoningContent: message.ReasoningContent,
		}
		if message.Role == domain.RoleTool && message.ToolResult != nil {
			item.Content = message.ToolResult.Content
			item.ToolCallID = string(message.ToolResult.ToolCallID)
		} else {
			item.Content = convertContent(message.Content, supportsImageInput)
		}
		for _, call := range message.ToolCalls {
			args, _ := json.Marshal(call.Arguments)
			item.ToolCalls = append(item.ToolCalls, chatToolCall{
				ID:   string(call.ID),
				Type: "function",
				Function: chatToolFunction{
					Name:      call.Name,
					Arguments: string(args),
				},
			})
		}
		out = append(out, item)
	}
	return out
}

func convertContent(blocks []domain.ContentBlock, supportsImageInput bool) any {
	parts := make([]map[string]any, 0, len(blocks))
	var text strings.Builder
	imageCount := 0
	for _, block := range blocks {
		switch block.Type {
		case domain.ContentText:
			text.WriteString(block.Text)
		case domain.ContentImageURL:
			imageCount++
			if !supportsImageInput {
				continue
			}
			parts = append(parts, map[string]any{
				"type":      "image_url",
				"image_url": map[string]any{"url": block.ImageURL},
			})
		}
	}
	if localFiles := llm.LocalFileContext(blocks); localFiles != "" {
		if text.Len() > 0 {
			text.WriteString("\n\n")
		}
		text.WriteString(localFiles)
	}
	if imageCount > 0 && !supportsImageInput {
		if text.Len() > 0 {
			text.WriteString("\n\n")
		}
		text.WriteString(fmt.Sprintf("（此处有 %d 张图片，当前模型不支持图片输入，已省略。）", imageCount))
	}
	if len(parts) == 0 {
		return text.String()
	}
	if text.Len() > 0 {
		parts = append([]map[string]any{{"type": "text", "text": text.String()}}, parts...)
	}
	return parts
}

func convertTools(specs []llm.ToolSpec) []chatTool {
	out := make([]chatTool, 0, len(specs))
	for _, spec := range specs {
		out = append(out, chatTool{
			Type: "function",
			Function: chatToolDefinition{
				Name:        spec.Name,
				Description: spec.Description,
				Parameters:  spec.Parameters,
			},
		})
	}
	return out
}
