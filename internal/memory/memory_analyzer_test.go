package memory

import (
	"slices"
	"strings"
	"testing"
)

func TestMemoryAnalyzerKeepsDomainTermsAndCodeTokens(t *testing.T) {
	analyzer := NewMemoryAnalyzer("长期记忆系统\nMemory Agent\ncurrent.md\nmessage_id\nread_raw_messages")
	tokens := analyzer.Analyze("Memory Agent 会读取 current.md，并通过 message_id 调用 read_raw_messages 查证长期记忆系统。")
	for _, want := range []string{"memory agent", "current.md", "message_id", "read_raw_messages", "长期记忆系统"} {
		if !slices.Contains(tokens, want) {
			t.Fatalf("tokens missing %q: %#v", want, tokens)
		}
	}
}

func TestCJKBigramAnalyzerFallbackKeepsRecallWindows(t *testing.T) {
	tokens := (CJKBigramAnalyzer{}).Analyze("记忆图谱")
	for _, want := range []string{"记忆图谱", "记忆", "忆图", "图谱"} {
		if !slices.Contains(tokens, want) {
			t.Fatalf("fallback tokens missing %q: %#v", want, tokens)
		}
	}
}

func TestMemoryAnalyzerCapsSingleTokenFrequency(t *testing.T) {
	analyzer := NewMemoryAnalyzer("记忆图")
	tokens := analyzer.Analyze(strings.Repeat("记忆图 ", memoryAnalyzerMaxTokenFrequency+10))
	count := 0
	for _, token := range tokens {
		if token == "记忆图" {
			count++
		}
	}
	if count != memoryAnalyzerMaxTokenFrequency {
		t.Fatalf("记忆图 count = %d, want %d; tokens=%#v", count, memoryAnalyzerMaxTokenFrequency, tokens)
	}
}
