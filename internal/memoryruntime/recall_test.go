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
