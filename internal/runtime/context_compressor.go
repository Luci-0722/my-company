package runtime

import (
	"context"

	"nocode_go/internal/domain"
)

// ContextCompressor 负责在模型调用前压缩和裁剪上下文消息。
type ContextCompressor interface {
	Compress(ctx context.Context, runtime *Runtime, state *domain.AgentState, messages []domain.Message) ([]domain.Message, error)
}

// DefaultContextCompressor 按固定顺序执行摘要压缩和工具结果裁剪。
type DefaultContextCompressor struct{}

// Compress 返回经过上下文压缩策略处理后的模型消息视图。
func (c DefaultContextCompressor) Compress(ctx context.Context, runtime *Runtime, state *domain.AgentState, messages []domain.Message) ([]domain.Message, error) {
	out, err := c.memoryAgentMessages(ctx, runtime, state, messages)
	if err != nil {
		return nil, err
	}
	out, err = c.autoCompactMessages(ctx, runtime, state, out)
	if err != nil {
		return nil, err
	}
	out, err = c.microcompactMessages(ctx, runtime, state, out)
	if err != nil {
		return nil, err
	}
	return out, nil
}
