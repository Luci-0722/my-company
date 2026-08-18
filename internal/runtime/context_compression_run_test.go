package runtime

import "testing"

func TestContextCompressionEventPayloadKeepsSnapshotSeparateFromTurnUsage(t *testing.T) {
	payload := contextCompressionEventPayload("agent-1", ContextCompressionResult{
		Changed:                true,
		PreTokens:              1_084_001,
		PostTokens:             3_462,
		SummarizedMessageCount: 3_845,
		ContextWindow:          1_048_576,
	}, manualContextCompressionKeepRecentModelCalls)

	if _, exists := payload["input_tokens"]; exists {
		t.Fatal("压缩后的上下文大小不能标记为本轮输入 token")
	}
	if _, exists := payload["output_tokens"]; exists {
		t.Fatal("上下文压缩快照不能伪造本轮输出 token")
	}
	if got := payload["postTokens"]; got != 3_462 {
		t.Fatalf("压缩后上下文 token = %v, want 3462", got)
	}
	if got := payload["tokens_left"]; got != 1_045_114 {
		t.Fatalf("剩余上下文 token = %v, want 1045114", got)
	}
}
