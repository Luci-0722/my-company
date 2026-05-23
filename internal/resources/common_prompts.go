package resources

import (
	"embed"
	"io/fs"
	"sort"
	"strings"
)

// embeddedBundledPrompts 保存所有 Agent 共享的内置提示词片段。
//
//go:embed bundled_prompts/*.md
var embeddedBundledPrompts embed.FS

// CommonAgentPromptSections 返回所有 Agent 都需要合并的公共提示词片段。
func CommonAgentPromptSections() []string {
	paths, err := fs.Glob(embeddedBundledPrompts, "bundled_prompts/*.md")
	if err != nil {
		return nil
	}
	sort.Strings(paths)
	sections := make([]string, 0, len(paths))
	for _, path := range paths {
		data, err := embeddedBundledPrompts.ReadFile(path)
		if err != nil {
			continue
		}
		content := strings.TrimSpace(string(data))
		if content != "" {
			sections = append(sections, content)
		}
	}
	return sections
}
