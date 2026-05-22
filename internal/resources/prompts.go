package resources

import (
	"embed"
	"strings"
)

// embeddedBundledPrompts 保存内置提示词，确保发布版二进制不依赖外部文件。
//
//go:embed bundled_prompts/*.md
var embeddedBundledPrompts embed.FS

// MainSystemPrompt 返回主 Agent 的静态系统提示词。
func MainSystemPrompt() string {
	data, err := embeddedBundledPrompts.ReadFile("bundled_prompts/main_system.md")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}
