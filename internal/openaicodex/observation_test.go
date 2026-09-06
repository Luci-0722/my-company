package openaicodex

import (
	"testing"

	"nocode_go/internal/llm"
)

func TestObservationDetectsFunctionItemBeforeArgumentsComplete(t *testing.T) {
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
	stream := &responseStream{ctx: ctx, slots: map[int]*responseSlot{}}
	_, complete, err := stream.decode([]byte(`{"type":"response.output_item.added","output_index":0,"item":{"type":"function_call","call_id":"call-1","name":"test","arguments":""}}`))
	if err != nil || complete || outputs != 1 {
		t.Fatalf("first tool output: complete=%v count=%d err=%v", complete, outputs, err)
	}
	_, _, err = stream.decode([]byte(`{"type":"response.created","response":{"model":"actual-model"}}`))
	if err != nil || model != "actual-model" {
		t.Fatalf("response model: %q %v", model, err)
	}
}
