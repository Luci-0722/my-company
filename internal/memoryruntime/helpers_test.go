package memoryruntime

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"nocode_go/internal/llm"
)

type scriptedClient struct {
	streams  [][]llm.Chunk
	calls    int
	requests []llm.Request
}

func (c *scriptedClient) Stream(ctx context.Context, req llm.Request) (llm.Stream, error) {
	c.requests = append(c.requests, req)
	if c.calls >= len(c.streams) {
		return llm.FakeClient{Chunks: []llm.Chunk{{Type: llm.ChunkDone}}}.Stream(ctx, req)
	}
	chunks := c.streams[c.calls]
	c.calls++
	return llm.FakeClient{Chunks: chunks}.Stream(ctx, req)
}

func writeMemoryRuntimeTestFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
}
