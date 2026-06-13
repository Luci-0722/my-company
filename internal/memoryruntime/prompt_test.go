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

func TestMarkdownMemoryAgentPromptAvoidsDirectoryAndPhantomTemplateReads(t *testing.T) {
	prompt := markdownMemoryAgentPrompt()
	for _, want := range []string{
		"read 只能读取具体 .md 文件，不能读取 memory/facts、memory/skills 这类目录",
		"初始 facts/ 和 skills/ 可能为空；不要尝试读取不存在的预设模板页",
		"新建页面不需要先 read 这个尚不存在的目标文件",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("Memory Agent prompt 缺少目录读取约束 %q:\n%s", want, prompt)
		}
	}
}

func TestMarkdownMemoryRecallPromptRequiresRawWikiEvidence(t *testing.T) {
	prompt := markdownMemoryRecallPrompt()
	for _, want := range []string{
		"## 证据 必须逐条列出 `[[raw:<message_id原文>]]`",
		"不能只写 message_id 普通文本",
		"如果无法核验证据，必须写入 ## 不确定",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("Memory Recall prompt 缺少证据输出约束 %q:\n%s", want, prompt)
		}
	}
}
