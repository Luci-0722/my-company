package memory

import (
	"slices"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/resources"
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

func TestMemoryAnalyzerDictionaryQualityGate(t *testing.T) {
	startedAt := time.Now()
	analyzer := NewMemoryAnalyzer(resources.MemoryDomainDictionary())
	elapsed := time.Since(startedAt)
	if elapsed > 10*time.Second {
		t.Fatalf("Analyzer 初始化耗时 %s，超过词典加载上限", elapsed)
	}

	gseAnalyzer, ok := analyzer.(GSEMemoryAnalyzer)
	if !ok || gseAnalyzer.segmenter.Dict == nil {
		t.Fatalf("Analyzer 没有加载 GSE 嵌入词典：%T", analyzer)
	}
	if tokenCount := gseAnalyzer.segmenter.Dict.NumTokens(); tokenCount < 100000 {
		t.Fatalf("GSE 词典词条数 = %d，低于基础中文词典预期", tokenCount)
	}
	if domainCount := len(parseMemoryDomainTerms(resources.MemoryDomainDictionary())); domainCount < 20 {
		t.Fatalf("领域词典词条数 = %d，低于记忆系统检索保护预期", domainCount)
	}

	tokens := analyzer.Analyze("Memory Agent 需要从 current.md 沿记忆图召回用户喜欢橙子的 raw message 证据。")
	for _, want := range []string{"memory agent", "current.md", "记忆图", "raw message", "橙子"} {
		if !slices.Contains(tokens, want) {
			t.Fatalf("词典质量样例缺少 %q: %#v", want, tokens)
		}
	}
	t.Logf("Analyzer 词典加载耗时 %s，GSE 词条数 %d，领域词条数 %d", elapsed, gseAnalyzer.segmenter.Dict.NumTokens(), len(gseAnalyzer.domainTerms))
}
