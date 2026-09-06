package configured

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"nocode_go/internal/llm"
)

type observedTestStream struct {
	chunks     []llm.Chunk
	closed     chan struct{}
	closeOnce  sync.Once
	block      bool
	active     atomic.Int32
	concurrent atomic.Bool
}

func (s *observedTestStream) Recv() (llm.Chunk, error) {
	if s.active.Add(1) != 1 {
		s.concurrent.Store(true)
	}
	defer s.active.Add(-1)
	if len(s.chunks) > 0 {
		chunk := s.chunks[0]
		s.chunks = s.chunks[1:]
		return chunk, nil
	}
	if s.block {
		<-s.closed
	}
	return llm.Chunk{}, io.EOF
}
func (s *observedTestStream) Close() error { s.closeOnce.Do(func() { close(s.closed) }); return nil }

func testObservedStream(ctx context.Context, source llm.Stream) *observedStream {
	child, cancel := context.WithCancel(ctx)
	return &observedStream{stream: source, ctx: child, parentCtx: ctx, cancel: cancel, usage: map[string]int64{}, started: time.Now()}
}

func TestObservedStreamMergesFinalUsageAndEndsOnce(t *testing.T) {
	source := &observedTestStream{closed: make(chan struct{}), chunks: []llm.Chunk{
		{Type: llm.ChunkText, Text: "hello", Usage: map[string]int64{"prompt_tokens": 10}},
		{Type: llm.ChunkDone, Usage: map[string]int64{"completion_tokens": 2}},
		{Type: llm.ChunkDone, Usage: map[string]int64{"prompt_tokens": 12, "completion_tokens": 3, "cached_tokens": 4}},
	}}
	stream := testObservedStream(t.Context(), source)
	if chunk, err := stream.Recv(); err != nil || chunk.Text != "hello" {
		t.Fatalf("first chunk: %#v %v", chunk, err)
	}
	chunk, err := stream.Recv()
	if err != nil || chunk.Type != llm.ChunkDone || chunk.Usage["prompt_tokens"] != 12 || chunk.Usage["completion_tokens"] != 3 {
		t.Fatalf("merged usage: %#v %v", chunk, err)
	}
	_ = stream.Close()
	_ = stream.Close()
	if _, err := stream.Recv(); !errors.Is(err, io.EOF) {
		t.Fatalf("ended stream: %v", err)
	}
	if source.concurrent.Load() {
		t.Fatal("供应商被并发 Recv")
	}
	u := normalizedUsage(stream.usage)
	if *u.InputTokens != 12 || *u.OutputTokens != 3 || *u.CacheReadTokens != 4 || u.ReasoningTokens != nil {
		t.Fatalf("usage: %#v", u)
	}
}

func TestObservedStreamFinalUsageTimeoutHasOneReader(t *testing.T) {
	source := &observedTestStream{closed: make(chan struct{}), block: true, chunks: []llm.Chunk{{Type: llm.ChunkDone}}}
	stream := testObservedStream(t.Context(), source)
	started := time.Now()
	chunk, err := stream.Recv()
	if err != nil || chunk.Type != llm.ChunkDone {
		t.Fatalf("tail timeout should retain completed response: %#v %v", chunk, err)
	}
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("tail wait exceeded bound: %v", elapsed)
	}
	if source.concurrent.Load() || source.active.Load() != 0 {
		t.Fatal("尾部补读产生遗留或并发读取者")
	}
	if normalizedUsage(stream.usage) != nil {
		t.Fatal("缺失 usage 不能伪造零用量")
	}
}

func TestObservedStreamCancellationAndExternalFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	source := &observedTestStream{closed: make(chan struct{}), chunks: []llm.Chunk{{Type: llm.ChunkDone}}}
	stream := testObservedStream(ctx, source)
	cancel()
	if _, err := stream.Recv(); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel error: %v", err)
	}
	llm.FailStream(stream, errors.New("timeout"))
	_ = stream.Close()
	if !stream.ended {
		t.Fatal("stream should be terminal")
	}
}

func TestModelDetailExcludesReasoningMediaAndBoundsAllocation(t *testing.T) {
	value := map[string]any{
		"reasoning_content": "private thoughts", "providerMetadata": map[string]any{"encrypted": "opaque"},
		"messages": []any{map[string]any{"content": "hello", "image_url": "data:image/png;base64,private"}},
		"input":    []any{map[string]any{"type": "reasoning", "summary": []any{map[string]any{"text": "private summary"}}, "encrypted_content": "private encrypted"}},
	}
	encoded, err := json.Marshal(withoutPrivateModelFields(value))
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"private thoughts", "private summary", "private encrypted", "opaque", "data:image", "image_url"} {
		if strings.Contains(string(encoded), secret) {
			t.Fatalf("private payload retained: %s", encoded)
		}
	}
	if !strings.Contains(string(encoded), "hello") {
		t.Fatal("safe text lost")
	}
	oversized := withoutPrivateModelFields(map[string]any{"content": strings.Repeat("x", 2*capturedOutputLimit)})
	encoded, err = json.Marshal(oversized)
	if err != nil || len(encoded) > capturedOutputLimit+128 {
		t.Fatalf("capture cap: %d %v", len(encoded), err)
	}
}

func TestNormalizedUsageUnknownIsNotZero(t *testing.T) {
	u := normalizedUsage(map[string]int64{"input_tokens": 0, "completion_tokens": -1})
	if u.InputTokens == nil || *u.InputTokens != 0 || u.OutputTokens != nil || u.CacheReadTokens != nil {
		t.Fatalf("known zero vs unknown: %#v", u)
	}
}
