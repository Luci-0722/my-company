package longmemory

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	taskGroupHeadingPattern = regexp.MustCompile(`(?m)^# Task Group:\s*(.+?)\s*$`)
	scopeLinePattern        = regexp.MustCompile(`(?m)^scope:\s*(project|boss_preference)\s*$`)
	appliesToLinePattern    = regexp.MustCompile(`(?m)^applies_to:\s*(.+?)\s*$`)
	rolloutFilePattern      = regexp.MustCompile(`rollout_summaries/([A-Za-z0-9][A-Za-z0-9._-]*)\.md`)
)

// parseMemoryArtifact 解析 Codex 风格的纯 Markdown Task Group。
// 来源关系来自可读的 rollout_summary_files，而不是隐藏 JSON 注释。
func parseMemoryArtifact(content string, known map[string]Rollout, now time.Time) ([]MemoryItem, error) {
	matches := taskGroupHeadingPattern.FindAllStringSubmatchIndex(content, -1)
	if len(matches) == 0 {
		if strings.TrimSpace(content) == "" || strings.TrimSpace(content) == "# NoCode Long-term Memory" {
			return nil, nil
		}
		return nil, fmt.Errorf("MEMORY.md 缺少 # Task Group")
	}
	seen := map[string]bool{}
	items := make([]MemoryItem, 0, len(matches))
	for index, match := range matches {
		end := len(content)
		if index+1 < len(matches) {
			end = matches[index+1][0]
		}
		body := strings.TrimSpace(content[match[0]:end])
		title := strings.TrimSpace(content[match[2]:match[3]])
		id := safeName(title)
		if id == "" {
			sum := sha256.Sum256([]byte(title))
			id = fmt.Sprintf("task-%x", sum[:6])
		}
		if seen[id] {
			return nil, fmt.Errorf("MEMORY.md Task Group 标题为空或重复: %s", title)
		}
		seen[id] = true
		scopeMatch := scopeLinePattern.FindStringSubmatch(body)
		if len(scopeMatch) != 2 {
			return nil, fmt.Errorf("Task Group %s 缺少有效 scope", title)
		}
		scope := Scope(scopeMatch[1])
		appliesMatch := appliesToLinePattern.FindStringSubmatch(body)
		workspace := ""
		if len(appliesMatch) == 2 {
			workspace = strings.TrimSpace(appliesMatch[1])
		}
		if scope == ScopeProject && workspace == "" {
			return nil, fmt.Errorf("项目 Task Group %s 缺少 applies_to", title)
		}
		refs := rolloutFilePattern.FindAllStringSubmatch(body, -1)
		var sourceIDs []string
		for _, ref := range refs {
			rolloutID := strings.TrimSpace(ref[1])
			if _, ok := known[rolloutID]; !ok {
				return nil, fmt.Errorf("Task Group %s 引用了未知 rollout %s", title, rolloutID)
			}
			sourceIDs = append(sourceIDs, rolloutID)
		}
		sourceIDs = uniqueStrings(sourceIDs)
		if len(sourceIDs) == 0 {
			return nil, fmt.Errorf("Task Group %s 缺少 rollout_summary_files 来源", title)
		}
		var directHumanIDs []string
		if scope == ScopeBossPreference {
			for _, rolloutID := range sourceIDs {
				rollout := known[rolloutID]
				if !rollout.HasDirectHuman || len(rollout.DirectHumanMessageIDs) == 0 {
					return nil, fmt.Errorf("老板偏好 Task Group %s 的来源 %s 缺少真人证据", title, rolloutID)
				}
				directHumanIDs = append(directHumanIDs, rollout.DirectHumanMessageIDs...)
			}
		}
		items = append(items, MemoryItem{
			ID: id, Scope: scope, WorkspacePath: workspace, Content: body,
			SourceRolloutIDs: sourceIDs, DirectHumanMessageIDs: uniqueStrings(directHumanIDs),
			CreatedAt: now, UpdatedAt: now,
		})
	}
	return items, nil
}

// validateSummaryArtifact 校验全局导航格式、token 预算和 Task Group 覆盖。
func validateSummaryArtifact(content string, items []MemoryItem) error {
	if !strings.HasPrefix(content, "v1\n") && strings.TrimSpace(content) != "v1" {
		return fmt.Errorf("memory_summary.md 第一行必须是 v1")
	}
	if len(content)/4+1 > 4000 {
		return fmt.Errorf("memory_summary.md 超过 4000 tokens")
	}
	lower := strings.ToLower(content)
	for _, item := range items {
		title := taskGroupTitle(item)
		if title != "" && !strings.Contains(lower, strings.ToLower(title)) {
			return fmt.Errorf("memory_summary.md 未覆盖 Task Group %s", title)
		}
	}
	return nil
}

func taskGroupTitle(item MemoryItem) string {
	return strings.TrimSpace(strings.TrimPrefix(strings.SplitN(item.Content, "\n", 2)[0], "# Task Group:"))
}

func renderMemoryArtifact(items []MemoryItem) string {
	items = append([]MemoryItem(nil), items...)
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Scope != items[j].Scope {
			return items[i].Scope < items[j].Scope
		}
		if items[i].WorkspacePath != items[j].WorkspacePath {
			return items[i].WorkspacePath < items[j].WorkspacePath
		}
		return items[i].ID < items[j].ID
	})
	var builder strings.Builder
	for _, item := range items {
		content := strings.TrimSpace(item.Content)
		if strings.HasPrefix(content, "# Task Group:") {
			lines := strings.SplitN(content, "\n", 2)
			rest := ""
			if len(lines) == 2 {
				rest = strings.TrimSpace(lines[1])
			}
			content = lines[0] + "\n\nscope: " + string(item.Scope) + "\n"
			if item.Scope == ScopeProject {
				content += "applies_to: " + item.WorkspacePath + "\n"
			}
			content += "\n" + rest
		} else {
			content = "# Task Group: " + item.ID + "\n\nscope: " + string(item.Scope) + "\n"
			if item.Scope == ScopeProject {
				content += "applies_to: " + item.WorkspacePath + "\n"
			}
			content += "\n## Reusable knowledge\n\n" + strings.TrimSpace(item.Content)
		}
		if len(rolloutFilePattern.FindAllStringSubmatch(content, -1)) == 0 {
			content += "\n\n## Task 1: Consolidated memory\n\n### rollout_summary_files\n\n"
			for _, sourceID := range item.SourceRolloutIDs {
				content += "- rollout_summaries/" + sourceID + ".md\n"
			}
		}
		builder.WriteString(content + "\n\n")
	}
	return builder.String()
}

func renderSummaryArtifact(items []MemoryItem) string {
	var builder strings.Builder
	builder.WriteString("v1\n\n## User Profile\n\n## User preferences\n\n## General Tips\n\n## What's in Memory\n")
	for _, item := range items {
		title := taskGroupTitle(item)
		if title == "" {
			title = item.ID
		}
		project := item.WorkspacePath
		if item.Scope == ScopeBossPreference {
			project = "Boss preferences"
		}
		builder.WriteString("\n### " + project + "\n\n- " + title + "\n")
	}
	return builder.String()
}

func knownRollouts(rollouts []Rollout) map[string]Rollout {
	result := make(map[string]Rollout, len(rollouts))
	for _, rollout := range rollouts {
		result[rollout.ID] = rollout
	}
	return result
}
