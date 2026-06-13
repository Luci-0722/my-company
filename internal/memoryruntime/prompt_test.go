package memoryruntime

import (
	"strings"
	"testing"
)

func TestMarkdownMemoryAgentPromptAllowsMemoryGraphToGrowNaturally(t *testing.T) {
	prompt := markdownMemoryAgentPrompt()
	for _, want := range []string{
		"目录可以按记忆自然生长",
		"不要因为预设目录强行写入无关模板页",
		"优先更新最相关的已有页面；没有合适页面时再新建",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("Memory Agent prompt 缺少自然生长约束 %q:\n%s", want, prompt)
		}
	}
}
