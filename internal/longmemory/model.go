package longmemory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"nocode_go/internal/domain"
	"nocode_go/internal/llm"
)

func complete(ctx context.Context, client llm.Client, modelName, reasoningEffort, systemPrompt, userPrompt string) (string, error) {
	if client == nil {
		return "", fmt.Errorf("长期记忆缺少模型客户端")
	}
	stream, err := client.Stream(ctx, llm.Request{
		Model:           strings.TrimSpace(modelName),
		ReasoningEffort: strings.TrimSpace(reasoningEffort),
		Messages: []domain.Message{
			{ID: "longmemory-system", Role: domain.RoleSystem, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: systemPrompt}}},
			{ID: "longmemory-input", Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: userPrompt}}},
		},
	})
	if err != nil {
		return "", err
	}
	defer stream.Close()
	var builder strings.Builder
	for {
		chunk, err := recvMemoryChunk(ctx, stream)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", err
		}
		if chunk.Type == llm.ChunkText {
			builder.WriteString(chunk.Text)
		}
		if chunk.Type == llm.ChunkDone {
			break
		}
	}
	return strings.TrimSpace(builder.String()), nil
}

func recvMemoryChunk(ctx context.Context, stream llm.Stream) (llm.Chunk, error) {
	type result struct {
		chunk llm.Chunk
		err   error
	}
	done := make(chan result, 1)
	go func() {
		chunk, err := stream.Recv()
		done <- result{chunk: chunk, err: err}
	}()
	select {
	case <-ctx.Done():
		_ = stream.Close()
		return llm.Chunk{}, ctx.Err()
	case value := <-done:
		return value.chunk, value.err
	}
}

func decodeJSONObject(text string, target any) error {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "```") {
		lines := strings.Split(text, "\n")
		if len(lines) >= 3 {
			lines = lines[1 : len(lines)-1]
			text = strings.TrimSpace(strings.Join(lines, "\n"))
		}
	}
	start := strings.IndexByte(text, '{')
	end := strings.LastIndexByte(text, '}')
	if start < 0 || end < start {
		return fmt.Errorf("模型没有返回 JSON 对象")
	}
	decoder := json.NewDecoder(strings.NewReader(text[start : end+1]))
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("解析模型 JSON 失败: %w", err)
	}
	return nil
}
