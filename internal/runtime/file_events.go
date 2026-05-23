package runtime

import (
	"fmt"
	"strings"

	"nocode_go/internal/domain"
)

func fileChangePayload(runID domain.ID, call domain.ToolCall, result domain.ToolResult) map[string]any {
	path := strings.TrimSpace(stringMapArg(call.Arguments, "path", "file_path", "filePath"))
	content := stringMapArg(call.Arguments, "content")
	if content == "" && call.Name == "edit" {
		oldText := stringMapArg(call.Arguments, "old_text")
		newText := stringMapArg(call.Arguments, "new_text")
		content = newText
		return map[string]any{
			"runId":      runID,
			"toolCallId": call.ID,
			"path":       path,
			"changeType": "edited",
			"summary":    summaryText(result.Content, 500),
			"diff":       snippetDiff(path, oldText, newText, 240),
		}
	}
	return map[string]any{
		"runId":      runID,
		"toolCallId": call.ID,
		"path":       path,
		"changeType": "created_or_modified",
		"summary":    summaryText(result.Content, 500),
		"diff":       unifiedDiff(path, "", content, 240),
	}
}

func snippetDiff(path string, oldText string, newText string, maxLines int) string {
	if strings.TrimSpace(path) == "" {
		return ""
	}
	lines := []string{
		fmt.Sprintf("diff --git a/%s b/%s", path, path),
		fmt.Sprintf("--- a/%s", path),
		fmt.Sprintf("+++ b/%s", path),
		"@@ -1 +1 @@",
	}
	oldLines := strings.Split(oldText, "\n")
	newLines := strings.Split(newText, "\n")
	for _, line := range oldLines {
		if line != "" || len(oldLines) > 1 {
			lines = append(lines, "-"+line)
		}
	}
	for _, line := range newLines {
		if line != "" || len(newLines) > 1 {
			lines = append(lines, "+"+line)
		}
	}
	if len(lines) > maxLines {
		lines = append(lines[:maxLines], "... (diff preview truncated)")
	}
	return strings.Join(lines, "\n")
}

func summaryText(value string, limit int) string {
	value = strings.TrimSpace(value)
	if len(value) <= limit {
		return value
	}
	return strings.TrimSpace(value[:limit]) + "..."
}

func unifiedDiff(path string, before string, after string, maxLines int) string {
	if strings.TrimSpace(path) == "" || after == "" {
		return ""
	}
	lines := []string{
		fmt.Sprintf("diff --git a/%s b/%s", path, path),
		fmt.Sprintf("--- a/%s", path),
		fmt.Sprintf("+++ b/%s", path),
	}
	beforeLines := strings.Split(before, "\n")
	afterLines := strings.Split(after, "\n")
	if len(beforeLines) == 1 && beforeLines[0] == "" {
		beforeLines = nil
	}
	for _, line := range beforeLines {
		lines = append(lines, "-"+line)
	}
	for _, line := range afterLines {
		if line == "" && len(afterLines) == 1 {
			continue
		}
		lines = append(lines, "+"+line)
	}
	if len(lines) > maxLines {
		lines = append(lines[:maxLines], "... (diff preview truncated)")
	}
	return strings.Join(lines, "\n")
}
