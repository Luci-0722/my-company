package configured

import (
	"context"
	"errors"
	"io"
	"reflect"
	"strings"
	"sync"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/llm"
	"nocode_go/internal/observability"
)

const finalUsageTimeout = 500 * time.Millisecond
const capturedOutputLimit = 256 * 1024

// observedStream 的底层 Recv 始终只有一个调用者；尾部 usage 在相同读取者内补齐。
type observedStream struct {
	stream            llm.Stream
	ctx               context.Context
	parentCtx         context.Context
	cancel            context.CancelFunc
	span              *observability.Span
	mu                sync.Mutex
	recvMu            sync.Mutex
	closeOnce         sync.Once
	ended             bool
	done              bool
	started           time.Time
	transportAttempts int
	firstOutput       bool
	firstText         bool
	usage             map[string]int64
	text              strings.Builder
	toolCalls         []domain.ToolCall
	truncated         bool
	capture           bool
}

func (s *observedStream) requestStarted(body any) {
	s.mu.Lock()
	s.started = time.Now()
	s.transportAttempts++
	attempt := s.transportAttempts
	s.mu.Unlock()
	s.span.SetAttributes(map[string]any{"nocode.transport_attempts": attempt})
	s.span.Event("model.transport_started", map[string]any{"nocode.attempt": attempt})
	if s.capture {
		s.span.Detail("model.request", withoutPrivateModelFields(body))
	}
}

func (s *observedStream) outputReceived(kind llm.ChunkType) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return
	}
	attrs := map[string]any{}
	if !s.firstOutput {
		s.firstOutput = true
		attrs["nocode.first_output_ms"] = float64(time.Since(s.started).Microseconds()) / 1000
	}
	if kind == llm.ChunkText && !s.firstText {
		s.firstText = true
		attrs["nocode.first_text_ms"] = float64(time.Since(s.started).Microseconds()) / 1000
	}
	if len(attrs) > 0 {
		s.span.SetAttributes(attrs)
	}
}

func (s *observedStream) collect(chunk llm.Chunk) {
	if chunk.Text != "" || chunk.ToolCall != nil {
		s.outputReceived(chunk.Type)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return
	}
	for key, value := range chunk.Usage {
		if value >= 0 {
			s.usage[key] = value
		}
	}
	if !s.capture {
		return
	}
	if chunk.Type == llm.ChunkText {
		remaining := capturedOutputLimit - s.text.Len()
		if len(chunk.Text) > remaining {
			s.truncated = true
		}
		if remaining > 0 {
			s.text.WriteString(chunk.Text[:min(len(chunk.Text), remaining)])
		}
	}
	if chunk.ToolCall != nil && len(s.toolCalls) < 128 {
		s.toolCalls = append(s.toolCalls, *chunk.ToolCall)
	}
}

func (s *observedStream) Recv() (llm.Chunk, error) {
	s.recvMu.Lock()
	defer s.recvMu.Unlock()
	s.mu.Lock()
	done := s.done || s.ended
	s.mu.Unlock()
	if done {
		return llm.Chunk{}, io.EOF
	}
	chunk, err := s.stream.Recv()
	if err != nil {
		if errors.Is(err, io.EOF) {
			s.finish("succeeded", nil)
		} else {
			s.Fail(err)
		}
		return chunk, err
	}
	s.collect(chunk)
	if chunk.Type != llm.ChunkDone {
		return chunk, nil
	}
	// 只在内容完成后启动计时器；取消 HTTP 请求让同一读取者退出，不创建第二个 Recv。
	timer := time.AfterFunc(finalUsageTimeout, func() { s.cancel(); s.closeUnderlying() })
	for {
		tail, readErr := s.stream.Recv()
		if readErr != nil {
			break
		}
		s.collect(tail)
		if s.ctx.Err() != nil {
			break
		}
	}
	timer.Stop()
	if err := s.parentCtx.Err(); err != nil {
		s.Fail(err)
		return llm.Chunk{}, err
	}
	s.mu.Lock()
	chunk.Usage = make(map[string]int64, len(s.usage))
	for key, value := range s.usage {
		chunk.Usage[key] = value
	}
	s.done = true
	s.mu.Unlock()
	s.finish("succeeded", nil)
	return chunk, nil
}

func (s *observedStream) Fail(err error) {
	if err == nil {
		return
	}
	status := "failed"
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		status = "cancelled"
	}
	s.finish(status, err)
}

func (s *observedStream) Close() error {
	if err := s.ctx.Err(); err != nil {
		s.Fail(err)
	} else {
		s.finish("interrupted", nil)
	}
	s.cancel()
	s.closeUnderlying()
	return nil
}

func (s *observedStream) closeUnderlying() {
	s.closeOnce.Do(func() {
		if s.stream != nil {
			_ = s.stream.Close()
		}
	})
}

func (s *observedStream) finish(status string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return
	}
	s.ended = true
	if s.capture {
		s.span.Detail("model.response", map[string]any{"text": s.text.String(), "toolCalls": s.toolCalls, "truncated": s.truncated})
	}
	s.span.SetAttributes(map[string]any{"nocode.request_duration_ms": float64(time.Since(s.started).Microseconds()) / 1000, "nocode.usage_available": len(s.usage) > 0})
	outcome := observability.Outcome{Status: status, Usage: normalizedUsage(s.usage)}
	if err != nil {
		outcome.ErrorType = "provider"
		if errors.Is(err, context.Canceled) {
			outcome.ErrorType = "cancelled"
		}
		if errors.Is(err, context.DeadlineExceeded) {
			outcome.ErrorType = "timeout"
		}
	}
	s.span.End(outcome)
}

func normalizedUsage(values map[string]int64) *observability.Usage {
	if len(values) == 0 {
		return nil
	}
	return &observability.Usage{
		InputTokens:     usageValue(values, "input_tokens", "prompt_tokens"),
		OutputTokens:    usageValue(values, "output_tokens", "completion_tokens"),
		CacheReadTokens: usageValue(values, "cache_read_input_tokens", "cached_tokens", "cache_read_tokens", "prompt_cache_hit_tokens"),
		ReasoningTokens: usageValue(values, "reasoning_tokens"),
	}
}

func usageValue(values map[string]int64, keys ...string) *int64 {
	for _, key := range keys {
		if value, ok := values[key]; ok && value >= 0 {
			return &value
		}
	}
	return nil
}

// 供应商推理回放、图片/音频和文件载荷不进入诊断副本；其余内容仍由 Detail 统一脱敏。
func withoutPrivateModelFields(value any) any {
	budget := capturedOutputLimit
	return copyModelFields(reflect.ValueOf(value), &budget, 0)
}

func privateModelField(key string) bool {
	lower := strings.ToLower(key)
	return strings.Contains(lower, "reasoning") || strings.Contains(lower, "encrypted") || strings.Contains(lower, "thinking") || strings.Contains(lower, "metadata") || strings.Contains(lower, "image") || strings.Contains(lower, "audio") || strings.Contains(lower, "file")
}

func copyModelFields(value reflect.Value, budget *int, depth int) any {
	if !value.IsValid() {
		return nil
	}
	if *budget <= 0 || depth > 16 {
		return "[已截断]"
	}
	for value.Kind() == reflect.Interface || value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil
		}
		value = value.Elem()
	}
	switch value.Kind() {
	case reflect.String:
		text := value.String()
		if strings.HasPrefix(text, "data:") {
			return "[已省略媒体内容]"
		}
		length := min(len(text), *budget)
		*budget -= length
		return text[:length]
	case reflect.Struct:
		out := map[string]any{}
		for index := 0; index < value.NumField() && *budget > 0; index++ {
			field := value.Type().Field(index)
			if field.PkgPath != "" {
				continue
			}
			key := strings.Split(field.Tag.Get("json"), ",")[0]
			if key == "-" {
				continue
			}
			if key == "" {
				key = field.Name
			}
			if privateModelField(key) {
				continue
			}
			*budget -= len(key) + 8
			out[key] = copyModelFields(value.Field(index), budget, depth+1)
		}
		return out
	case reflect.Map:
		if value.Type().Key().Kind() == reflect.String {
			kind := value.MapIndex(reflect.ValueOf("type").Convert(value.Type().Key()))
			if kind.IsValid() {
				for kind.Kind() == reflect.Interface && !kind.IsNil() {
					kind = kind.Elem()
				}
				if kind.Kind() == reflect.String && kind.String() == "reasoning" {
					return "[推理项目不采集]"
				}
			}
		}
		out := map[string]any{}
		iterator := value.MapRange()
		for iterator.Next() && *budget > 0 && len(out) < 256 {
			if iterator.Key().Kind() != reflect.String {
				continue
			}
			key := iterator.Key().String()
			if privateModelField(key) {
				continue
			}
			*budget -= len(key) + 8
			out[key] = copyModelFields(iterator.Value(), budget, depth+1)
		}
		return out
	case reflect.Slice, reflect.Array:
		if value.Type().Elem().Kind() == reflect.Uint8 {
			return "[已省略二进制内容]"
		}
		out := []any{}
		for index := 0; index < value.Len() && index < 1024 && *budget > 0; index++ {
			*budget -= 8
			out = append(out, copyModelFields(value.Index(index), budget, depth+1))
		}
		return out
	case reflect.Bool:
		*budget -= 8
		return value.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		*budget -= 24
		return value.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		*budget -= 24
		return value.Uint()
	case reflect.Float32, reflect.Float64:
		*budget -= 24
		return value.Float()
	default:
		return nil
	}
}
