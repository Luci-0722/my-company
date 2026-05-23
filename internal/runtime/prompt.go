package runtime

import (
	"fmt"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"time"

	"nocode_go/internal/domain"
)

const (
	maxInstructionFileChars  = 4000
	maxTotalInstructionChars = 12000
)

type instructionFile struct {
	path    string
	content string
}

func buildAgentSystemPrompt(workspacePath string, config domain.AgentConfig) string {
	sections := []string{strings.TrimSpace(config.SystemPrompt), buildEnvironmentSection(workspacePath)}
	if files := loadAgentPromptSources(workspacePath); len(files) > 0 {
		sections = append(sections, renderInstructionFiles(files))
	}
	return strings.Join(nonEmptySections(sections), "\n\n")
}

func loadAgentPromptSources(workspacePath string) []instructionFile {
	workspace, err := filepath.Abs(workspacePath)
	if err != nil || strings.TrimSpace(workspacePath) == "" {
		workspace, _ = os.Getwd()
	}
	path := filepath.Join(workspace, "AGENTS.md")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	content := strings.TrimSpace(string(data))
	if content == "" {
		return nil
	}
	return []instructionFile{{path: path, content: content}}
}

func buildEnvironmentSection(workspacePath string) string {
	workspace, err := filepath.Abs(workspacePath)
	if err != nil || strings.TrimSpace(workspacePath) == "" {
		workspace, _ = os.Getwd()
	}
	return strings.Join([]string{
		"# 环境上下文",
		fmt.Sprintf(" - 工作目录: %s", workspace),
		fmt.Sprintf(" - 日期: %s", time.Now().Format(time.DateOnly)),
		fmt.Sprintf(" - 平台: %s %s", goruntime.GOOS, goruntime.GOARCH),
	}, "\n")
}

func discoverInstructionFiles(workspacePath string) []instructionFile {
	workspace, err := filepath.Abs(workspacePath)
	if err != nil || strings.TrimSpace(workspacePath) == "" {
		workspace, _ = os.Getwd()
	}
	var dirs []string
	for current := workspace; ; current = filepath.Dir(current) {
		dirs = append(dirs, current)
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
	}
	reverseStrings(dirs)

	var files []instructionFile
	for _, dir := range dirs {
		for _, candidate := range []string{
			filepath.Join(dir, "Agent.md"),
			filepath.Join(dir, "AGENTS.md"),
			filepath.Join(dir, "claude.md"),
			filepath.Join(dir, "CLAUDE.md"),
			filepath.Join(dir, ".claude", "CLAUDE.md"),
			filepath.Join(dir, ".claude", "instructions.md"),
		} {
			data, err := os.ReadFile(candidate)
			if err != nil {
				continue
			}
			content := strings.TrimSpace(string(data))
			if content != "" {
				files = append(files, instructionFile{path: candidate, content: content})
			}
		}
	}
	return dedupeInstructionFiles(files)
}

func renderInstructionFiles(files []instructionFile) string {
	sections := []string{"# Claude instructions"}
	remaining := maxTotalInstructionChars
	for _, file := range files {
		if remaining <= 0 {
			sections = append(sections, "_Additional instruction content omitted after reaching the prompt budget._")
			break
		}
		rendered := truncatePromptText(collapseBlankLines(file.content), min(maxInstructionFileChars, remaining))
		remaining -= len(rendered)
		sections = append(sections, "## "+filepath.Base(file.path), rendered)
	}
	return strings.Join(sections, "\n\n")
}

func dedupeInstructionFiles(files []instructionFile) []instructionFile {
	seen := map[string]bool{}
	deduped := make([]instructionFile, 0, len(files))
	for _, file := range files {
		normalized := collapseBlankLines(file.content)
		if seen[normalized] {
			continue
		}
		seen[normalized] = true
		deduped = append(deduped, file)
	}
	return deduped
}

func collapseBlankLines(content string) string {
	lines := strings.Split(content, "\n")
	out := make([]string, 0, len(lines))
	previousBlank := false
	for _, raw := range lines {
		line := strings.TrimRight(raw, " \t\r")
		blank := strings.TrimSpace(line) == ""
		if blank && previousBlank {
			continue
		}
		out = append(out, line)
		previousBlank = blank
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

func truncatePromptText(content string, limit int) string {
	content = strings.TrimSpace(content)
	if len(content) <= limit {
		return content
	}
	return strings.TrimRight(content[:limit], " \t\r\n") + "\n\n[truncated]"
}

func nonEmptySections(sections []string) []string {
	out := make([]string, 0, len(sections))
	for _, section := range sections {
		if strings.TrimSpace(section) != "" {
			out = append(out, section)
		}
	}
	return out
}

func reverseStrings(items []string) {
	for left, right := 0, len(items)-1; left < right; left, right = left+1, right-1 {
		items[left], items[right] = items[right], items[left]
	}
}
