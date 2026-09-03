package llm

import (
	"context"

	"nocode_go/internal/domain"
)

const (
	// ProviderMetadataOpenAICodexReasoningItems 保存 Responses API 要求在后续请求中回放的加密推理项。
	ProviderMetadataOpenAICodexReasoningItems = "openai_codex_reasoning_items"
)

// ToolSpec 描述一个可以暴露给模型的工具。
type ToolSpec struct {
	// Name 是模型可见的函数或工具名称。
	Name string `json:"name"`
	// Description 说明模型应在何时以及如何使用该工具。
	Description string `json:"description"`
	// Parameters 是工具参数的 JSON Schema。
	Parameters map[string]any `json:"parameters"`
}

// Request 是使用 runtime 原生类型表达的模型调用请求。
type Request struct {
	// Model 是供应商侧的模型 ID。
	Model string `json:"model"`
	// ReasoningEffort 是供应商侧可选的推理强度。
	ReasoningEffort string `json:"reasoningEffort,omitempty"`
	// Messages 是模型可见的对话记录。
	Messages []domain.Message `json:"messages"`
	// Tools 是本次请求可用的工具规格列表。
	Tools []ToolSpec `json:"tools,omitempty"`
}

// ChunkType 标识流式模型输出的类型。
type ChunkType string

const (
	// ChunkText 承载 assistant 文本。
	ChunkText ChunkType = "text"
	// ChunkThinking 承载推理或思考文本。
	ChunkThinking ChunkType = "thinking"
	// ChunkToolCall 承载完整或增量的工具调用请求。
	ChunkToolCall ChunkType = "tool_call"
	// ChunkDone 标记模型流结束。
	ChunkDone ChunkType = "done"
)

// Chunk 是流式模型响应中的一个输出项。
type Chunk struct {
	// Type 决定当前 chunk 中哪些载荷字段有效。
	Type ChunkType `json:"type"`
	// Text 保存 assistant 文本或思考文本。
	Text string `json:"text,omitempty"`
	// ToolCall 保存模型请求的工具调用。
	ToolCall *domain.ToolCall `json:"toolCall,omitempty"`
	// Usage 保存供应商返回的 token 统计。
	Usage map[string]int64 `json:"usage,omitempty"`
	// Metadata 保存供应商特有的流式注解。
	Metadata map[string]string `json:"metadata,omitempty"`
}

// Stream 表示一个正在进行的流式模型响应。
type Stream interface {
	// Recv 返回下一个 chunk；流结束或失败时返回错误。
	Recv() (Chunk, error)
	// Close 释放该流关联的供应商资源。
	Close() error
}

// Client 是 runtime 使用的模型适配器边界。
type Client interface {
	// Stream 发起一次流式模型请求。
	Stream(ctx context.Context, req Request) (Stream, error)
}
