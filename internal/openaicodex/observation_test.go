package openaicodex

import (
	"reflect"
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

func TestResponsesUsagePreservesMissingNullPartialAndExplicitZero(t *testing.T) {
	for _, test := range []struct {
		name string
		body string
		want map[string]int64
	}{
		{name: "缺少用量", body: `{"status":"completed"}`},
		{name: "空用量", body: `{"usage":null}`},
		{name: "空用量对象", body: `{"usage":{}}`},
		{name: "字段均为null", body: `{"usage":{"input_tokens":null,"output_tokens":null,"total_tokens":null,"input_tokens_details":{"cached_tokens":null},"output_tokens_details":{"reasoning_tokens":null}}}`},
		{name: "仅输入用量", body: `{"usage":{"input_tokens":12}}`, want: map[string]int64{"prompt_tokens": 12}},
		{name: "部分字段及空详情", body: `{"usage":{"input_tokens":12,"output_tokens":null,"input_tokens_details":null,"output_tokens_details":{}}}`, want: map[string]int64{"prompt_tokens": 12}},
		{name: "输入输出存在但详情未知", body: `{"usage":{"input_tokens":12,"output_tokens":3}}`, want: map[string]int64{"prompt_tokens": 12, "completion_tokens": 3}},
		{name: "明确零用量", body: `{"usage":{"input_tokens":0,"output_tokens":0,"total_tokens":0,"input_tokens_details":{"cached_tokens":0},"output_tokens_details":{"reasoning_tokens":0}}}`, want: map[string]int64{"prompt_tokens": 0, "completion_tokens": 0, "total_tokens": 0, "cache_read_input_tokens": 0, "reasoning_tokens": 0}},
		{name: "部分字段明确为零", body: `{"usage":{"input_tokens":0,"input_tokens_details":{"cached_tokens":0}}}`, want: map[string]int64{"prompt_tokens": 0, "cache_read_input_tokens": 0}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := parseResponsesUsage([]byte(test.body)); !reflect.DeepEqual(got, test.want) {
				t.Fatalf("usage=%#v want=%#v", got, test.want)
			}
			for _, event := range []string{"response.completed", "response.incomplete"} {
				stream := &responseStream{slots: map[int]*responseSlot{}}
				chunk, complete, err := stream.decode([]byte(`{"type":"` + event + `","response":` + test.body + `}`))
				if err != nil || !complete || chunk.Type != llm.ChunkDone || !reflect.DeepEqual(chunk.Usage, test.want) {
					t.Fatalf("event=%s chunk=%#v complete=%v err=%v", event, chunk, complete, err)
				}
			}
		})
	}
}
