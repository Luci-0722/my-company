package memoryruntime

import (
	"strings"
	"testing"
)

func TestMarkdownMemoryRecallPromptTreatsSearchAsClues(t *testing.T) {
	prompt := markdownMemoryRecallPrompt()
	for _, want := range []string{
		"search_memory 返回的是候选线索",
		"不能直接当结论",
		"category、status、raw_refs",
		"核查 raw evidence",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("recall prompt missing %q:\n%s", want, prompt)
		}
	}
}

func TestMemoryPromptsRequireExactRawMessageIDs(t *testing.T) {
	prompts := map[string]string{
		"organize": markdownMemoryAgentPrompt(),
		"recall":   markdownMemoryRecallPrompt(),
		"review":   markdownMemoryImpactReviewPrompt(),
	}
	for name, prompt := range prompts {
		for _, want := range []string{
			"message_id 必须逐字复制",
			"不能把连字符改成下划线",
			"不能改大小写",
			"不能省略前缀",
		} {
			if !strings.Contains(prompt, want) {
				t.Fatalf("%s prompt missing %q:\n%s", name, want, prompt)
			}
		}
	}
}
