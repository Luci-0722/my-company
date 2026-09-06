package configured

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"nocode_go/internal/domain"
	"nocode_go/internal/llm"
	"nocode_go/internal/observability"
	"nocode_go/internal/store"
)

func TestConfiguredObservationPersistsFinalUsageOnceAndSeparatesDetails(t *testing.T) {
	for _, capture := range []string{"summary", "detail"} {
		t.Run(capture, func(t *testing.T) {
			observer, err := observability.NewService(observability.DefaultConfig(filepath.Join(t.TempDir(), "obs.db")))
			if err != nil {
				t.Fatal(err)
			}
			defer observer.Close()
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
				requests.Add(1)
				if request.Header.Get("traceparent") != "" {
					t.Error("不应把内部追踪上下文发送至模型供应商")
				}
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprint(w, "data: {\"model\":\"actual-model\",\"choices\":[{\"delta\":{\"reasoning_content\":\"private reasoning\"}}]}\n\n")
				fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"safe response\"}}],\"usage\":{\"prompt_tokens\":9,\"completion_tokens\":2}}\n\n")
				fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n")
				fmt.Fprint(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":3,\"prompt_tokens_details\":{\"cached_tokens\":4},\"completion_tokens_details\":{\"reasoning_tokens\":1}}}\n\n")
				fmt.Fprint(w, "data: [DONE]\n\n")
			}))
			defer server.Close()
			memory := store.NewMemoryStore()
			settings := domain.DefaultSettings()
			settings.Model = domain.ModelSettings{DefaultModel: "test/model", Providers: []domain.ProviderSettings{{Name: "test", BaseURL: server.URL, APIKey: "private-api-key", Models: []string{"model"}, Enabled: true}}}
			if err := memory.SaveSettings(t.Context(), settings); err != nil {
				t.Fatal(err)
			}
			client := &Client{Store: memory, Observer: observer}
			ctx := observability.WithCapture(observability.WithPurpose(t.Context(), "model_probe"), capture)
			stream, err := client.Stream(ctx, llm.Request{Model: "test/model", Messages: []domain.Message{{Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "safe request"}}, ReasoningContent: "previous reasoning"}}})
			if err != nil {
				t.Fatal(err)
			}
			for {
				chunk, err := stream.Recv()
				if err != nil {
					t.Fatal(err)
				}
				if chunk.Type == llm.ChunkDone {
					break
				}
			}
			_ = stream.Close()
			_ = stream.Close()
			if requests.Load() != 1 {
				t.Fatalf("request repeated: %d", requests.Load())
			}
			if err := observer.Flush(t.Context()); err != nil {
				t.Fatal(err)
			}
			page, err := observer.QueryTraces(t.Context(), observability.TraceFilter{})
			if err != nil || len(page.Traces) != 1 {
				t.Fatalf("traces = %#v %v", page, err)
			}
			root := page.Traces[0]
			detail, err := observer.SpanDetail(t.Context(), root.TraceID, root.RootSpanID)
			if err != nil {
				t.Fatal(err)
			}
			span := detail.Span
			if span.Status != "succeeded" || span.Usage == nil || *span.Usage.InputTokens != 10 || *span.Usage.OutputTokens != 3 || *span.Usage.CacheReadTokens != 4 || *span.Usage.ReasoningTokens != 1 {
				t.Fatalf("final span = %#v", span)
			}
			if span.Attributes["gen_ai.response.model"] != "actual-model" || span.Attributes["nocode.first_output_ms"] == nil || span.Attributes["nocode.first_text_ms"] == nil {
				t.Fatalf("timing/model attributes = %#v", span.Attributes)
			}
			encoded, _ := json.Marshal(detail.Details)
			for _, forbidden := range []string{"private-api-key", "private reasoning", "previous reasoning"} {
				if strings.Contains(string(encoded), forbidden) {
					t.Fatalf("private detail retained: %s", encoded)
				}
			}
			if capture == "summary" && len(detail.Details) != 0 {
				t.Fatal("默认摘要不得保存模型正文")
			}
			if capture == "detail" && (!strings.Contains(string(encoded), "safe request") || !strings.Contains(string(encoded), "safe response")) {
				t.Fatalf("detail capture missing: %s", encoded)
			}
			metrics, err := observer.Metrics(t.Context(), observability.MetricFilter{})
			if err != nil {
				t.Fatal(err)
			}
			counts := map[string]float64{}
			for _, series := range metrics.Series {
				for _, point := range series.Points {
					counts[series.Name] += point.Sum
				}
			}
			if counts["nocode.llm.calls"] != 1 || counts["nocode.llm.tokens.input"] != 10 || counts["nocode.llm.tokens.output"] != 3 {
				t.Fatalf("metrics counted snapshots repeatedly: %#v", counts)
			}
		})
	}
}
