package observability

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestJSONEncodedToolSecretsNeverEnterDetailStorage(t *testing.T) {
	s := newTestService(t)
	_, span := s.Start(context.Background(), "tool.call", Meta{Kind: "tool", Capture: "detail"})
	span.Detail("tool.result", map[string]any{"text": `{"password":"SENTINEL_PASSWORD","api_key":"SENTINEL_APIKEY","nested":{"authorization":"Basic SENTINEL_AUTH","cookie":"SENTINEL_COOKIE"},"secret":"SENTINEL_ESCAPED\"VALUE","ok":"可以查看"}`})
	span.Detail("model.request", map[string]any{"arguments": `{"client_secret":"SENTINEL_CLIENT","refresh_token":"SENTINEL_REFRESH","private_key":"SENTINEL_PRIVATE"}`})
	span.End(Outcome{})
	flushTest(t, s)
	detail, err := s.SpanDetail(context.Background(), span.record.TraceID, span.record.SpanID)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(detail)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "SENTINEL_") || !strings.Contains(string(data), "可以查看") {
		t.Fatalf("JSON字符串未安全脱敏: %s", data)
	}
	var stored string
	if err := s.db.QueryRow("SELECT group_concat(value_json) FROM obs_details").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, "SENTINEL_") {
		t.Fatal("凭据不能先落盘再仅在响应时隐藏")
	}
}
