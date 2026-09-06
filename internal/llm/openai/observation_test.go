package openai

import (
	"encoding/json"
	"testing"

	"nocode_go/internal/llm"
)

func TestObserveFirstToolDeltaBeforeFullCall(t *testing.T) {
	outputs := 0
	model := ""
	ctx := llm.WithObservationHooks(t.Context(), llm.ObservationHooks{
		OutputReceived: func(kind llm.ChunkType) {
			if kind == llm.ChunkToolCall {
				outputs++
			}
		},
		ResponseModel: func(value string) { model = value },
	})
	reader := &stream{ctx: ctx, tools: map[int]*toolAccumulator{}}
	_, complete, err := reader.decode(`{"model":"actual-model","choices":[{"delta":{"tool_calls":[{"index":0,"id":"call-1","function":{"name":"test","arguments":"{"}}]}}]}`)
	if err != nil || complete || outputs != 1 || model != "actual-model" {
		t.Fatalf("early tool delta: complete=%v outputs=%d model=%q err=%v", complete, outputs, model, err)
	}
}

func TestReasoningUsageIsAnOutputSubset(t *testing.T) {
	var usage usageMap
	if err := json.Unmarshal([]byte(`{"prompt_tokens":100,"completion_tokens":20,"completion_tokens_details":{"reasoning_tokens":12}}`), &usage); err != nil {
		t.Fatal(err)
	}
	if usage["completion_tokens"] != 20 || usage["reasoning_tokens"] != 12 {
		t.Fatalf("usage = %#v", usage)
	}
}
