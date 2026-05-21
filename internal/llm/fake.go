package llm

import (
	"context"
	"io"
)

// FakeClient 是用于测试 runtime loop 的脚本化模型客户端。
type FakeClient struct {
	Chunks []Chunk
}

// Stream 返回预设的 chunk 序列。
func (c FakeClient) Stream(ctx context.Context, req Request) (Stream, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	chunks := append([]Chunk(nil), c.Chunks...)
	if len(chunks) == 0 || chunks[len(chunks)-1].Type != ChunkDone {
		chunks = append(chunks, Chunk{Type: ChunkDone})
	}
	return &fakeStream{ctx: ctx, chunks: chunks}, nil
}

type fakeStream struct {
	ctx    context.Context
	chunks []Chunk
	index  int
}

// Recv 返回下一个预设 chunk。
func (s *fakeStream) Recv() (Chunk, error) {
	if err := s.ctx.Err(); err != nil {
		return Chunk{}, err
	}
	if s.index >= len(s.chunks) {
		return Chunk{}, io.EOF
	}
	chunk := s.chunks[s.index]
	s.index++
	return chunk, nil
}

// Close 关闭 fake stream。
func (s *fakeStream) Close() error {
	return nil
}

