package longmemory

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	memoryItemMarker    = "<!-- memory-item: "
	memorySummaryMarker = "<!-- memory-summary: "
)

type artifactMetadata struct {
	ID                    string   `json:"id"`
	Scope                 Scope    `json:"scope"`
	WorkspacePath         string   `json:"workspace_path,omitempty"`
	SourceRolloutIDs      []string `json:"source_rollout_ids"`
	SupersededRolloutIDs  []string `json:"superseded_rollout_ids,omitempty"`
	DirectHumanMessageIDs []string `json:"direct_human_message_ids,omitempty"`
}

// parseMemoryArtifact 把 MEMORY.md 的机器可校验元数据和正文块解析为当前语义视图。
func parseMemoryArtifact(content string, known map[string]Rollout, now time.Time) ([]MemoryItem, error) {
	return parseArtifactBlocks(content, memoryItemMarker, known, now, true)
}

// parseSummaryArtifact 解析 memory_summary.md。summary 的每个导航块也必须携带来源，
// 这样项目过滤和显式忘记不需要依赖数据库里的语义正文。
func parseSummaryArtifact(content string, known map[string]Rollout, now time.Time) ([]MemoryItem, error) {
	if !strings.HasPrefix(content, "v1\n") && strings.TrimSpace(content) != "v1" {
		return nil, fmt.Errorf("memory_summary.md 第一行必须是 v1")
	}
	return parseArtifactBlocks(content, memorySummaryMarker, known, now, false)
}

func parseArtifactBlocks(content, marker string, known map[string]Rollout, now time.Time, requireTaskGroup bool) ([]MemoryItem, error) {
	var result []MemoryItem
	remaining := content
	seen := map[string]bool{}
	for {
		start := strings.Index(remaining, marker)
		if start < 0 {
			break
		}
		remaining = remaining[start+len(marker):]
		end := strings.Index(remaining, " -->")
		if end < 0 {
			return nil, fmt.Errorf("长期记忆元数据标记没有闭合")
		}
		var metadata artifactMetadata
		if err := json.Unmarshal([]byte(remaining[:end]), &metadata); err != nil {
			return nil, fmt.Errorf("解析长期记忆元数据失败: %w", err)
		}
		remaining = remaining[end+4:]
		next := strings.Index(remaining, marker)
		body := remaining
		if next >= 0 {
			body = remaining[:next]
		}
		body = strings.TrimSpace(body)
		metadata.ID = strings.TrimSpace(metadata.ID)
		metadata.WorkspacePath = strings.TrimSpace(metadata.WorkspacePath)
		metadata.SourceRolloutIDs = uniqueStrings(metadata.SourceRolloutIDs)
		metadata.SupersededRolloutIDs = uniqueStrings(metadata.SupersededRolloutIDs)
		metadata.DirectHumanMessageIDs = uniqueStrings(metadata.DirectHumanMessageIDs)
		if metadata.ID == "" || body == "" || len(metadata.SourceRolloutIDs) == 0 {
			return nil, fmt.Errorf("长期记忆块缺少 id、正文或 active source")
		}
		if seen[metadata.ID] {
			return nil, fmt.Errorf("长期记忆块 ID 重复: %s", metadata.ID)
		}
		seen[metadata.ID] = true
		if requireTaskGroup && !strings.Contains(body, "# Task Group:") {
			return nil, fmt.Errorf("MEMORY.md 块 %s 缺少 # Task Group", metadata.ID)
		}
		if metadata.Scope != ScopeProject && metadata.Scope != ScopeBossPreference {
			return nil, fmt.Errorf("长期记忆块 %s scope 无效", metadata.ID)
		}
		if metadata.Scope == ScopeProject && metadata.WorkspacePath == "" {
			return nil, fmt.Errorf("项目记忆块 %s 缺少 workspace_path", metadata.ID)
		}
		if metadata.Scope == ScopeBossPreference {
			metadata.WorkspacePath = ""
		}
		for _, rolloutID := range append(append([]string(nil), metadata.SourceRolloutIDs...), metadata.SupersededRolloutIDs...) {
			rollout, ok := known[rolloutID]
			if !ok {
				return nil, fmt.Errorf("长期记忆块 %s 引用了未知 rollout %s", metadata.ID, rolloutID)
			}
			if metadata.Scope == ScopeProject && strings.TrimSpace(rollout.WorkspacePath) != metadata.WorkspacePath {
				return nil, fmt.Errorf("项目记忆块 %s 引用了其他项目 rollout %s", metadata.ID, rolloutID)
			}
		}
		if metadata.Scope == ScopeBossPreference {
			allowedHumanIDs := map[string]bool{}
			for _, rolloutID := range metadata.SourceRolloutIDs {
				for _, messageID := range known[rolloutID].DirectHumanMessageIDs {
					allowedHumanIDs[messageID] = true
				}
			}
			if len(metadata.DirectHumanMessageIDs) == 0 {
				return nil, fmt.Errorf("老板偏好块 %s 缺少直接真人 message ID", metadata.ID)
			}
			for _, messageID := range metadata.DirectHumanMessageIDs {
				if !allowedHumanIDs[messageID] {
					return nil, fmt.Errorf("老板偏好块 %s 引用了未知真人消息 %s", metadata.ID, messageID)
				}
			}
		}
		result = append(result, MemoryItem{
			ID: metadata.ID, Scope: metadata.Scope, WorkspacePath: metadata.WorkspacePath,
			Content: body, SourceRolloutIDs: metadata.SourceRolloutIDs,
			SupersededRolloutIDs:  metadata.SupersededRolloutIDs,
			DirectHumanMessageIDs: metadata.DirectHumanMessageIDs,
			CreatedAt:             now, UpdatedAt: now,
		})
		if next < 0 {
			break
		}
		remaining = remaining[next:]
	}
	return result, nil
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
	builder.WriteString("# NoCode Long-term Memory\n\n")
	for _, item := range items {
		metadata := artifactMetadata{
			ID: item.ID, Scope: item.Scope, WorkspacePath: item.WorkspacePath,
			SourceRolloutIDs:      item.SourceRolloutIDs,
			SupersededRolloutIDs:  item.SupersededRolloutIDs,
			DirectHumanMessageIDs: item.DirectHumanMessageIDs,
		}
		data, _ := json.Marshal(metadata)
		builder.WriteString(memoryItemMarker + string(data) + " -->\n")
		content := strings.TrimSpace(item.Content)
		if !strings.Contains(content, "# Task Group:") {
			content = "# Task Group: " + item.ID + "\n\n" + content
		}
		builder.WriteString(content + "\n\n")
	}
	return builder.String()
}

func renderSummaryArtifact(items []MemoryItem) string {
	var builder strings.Builder
	builder.WriteString("v1\n\n# Memory Navigation\n\n")
	for _, item := range items {
		metadata := artifactMetadata{
			ID: item.ID, Scope: item.Scope, WorkspacePath: item.WorkspacePath,
			SourceRolloutIDs:      item.SourceRolloutIDs,
			DirectHumanMessageIDs: item.DirectHumanMessageIDs,
		}
		data, _ := json.Marshal(metadata)
		builder.WriteString(memorySummaryMarker + string(data) + " -->\n")
		content := strings.TrimSpace(item.Content)
		if runes := []rune(content); len(runes) > 240 {
			content = string(runes[:240]) + "…"
		}
		builder.WriteString(content + "\n\n")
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

func accessibleMemoryItems(items []MemoryItem, workspacePath string) []MemoryItem {
	workspacePath = strings.TrimSpace(workspacePath)
	var result []MemoryItem
	for _, item := range items {
		if item.Scope == ScopeBossPreference || (item.Scope == ScopeProject && strings.TrimSpace(item.WorkspacePath) == workspacePath) {
			result = append(result, item)
		}
	}
	return result
}
