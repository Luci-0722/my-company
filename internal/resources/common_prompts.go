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

// CommonAgentPromptSections 返回所有 Agent 都需要合并的公共提示词片段（不过滤）。
func CommonAgentPromptSections() []string {
	return CommonAgentPromptSectionsFor("")
}

// CommonAgentPromptSectionsFor 返回指定岗位适用的公共提示词片段。
// 公共文件在 frontmatter 中用 appliesTo 声明适用范围：
//   - appliesTo: all          — 所有岗位都适用
//   - appliesTo: 001,003      — 仅指定岗位适用
//   无 appliesTo 字段         — 视为适用所有岗位
// agentID 为空时返回所有公共片段。
func CommonAgentPromptSectionsFor(agentID string) []string {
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
		fm, body := parseFrontmatter(string(data))
		body = strings.TrimSpace(body)
		if body == "" {
			continue
		}
		if agentID == "" {
			// 不过滤，全部返回
			sections = append(sections, body)
			continue
		}
		appliesTo := strings.TrimSpace(fm.get("appliesTo"))
		if appliesTo == "" || appliesTo == "all" {
			sections = append(sections, body)
			continue
		}
		for _, id := range strings.Split(appliesTo, ",") {
			if strings.TrimSpace(id) == agentID {
				sections = append(sections, body)
				break
			}
		}
	}
	return sections
}
