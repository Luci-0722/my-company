package runtime

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// MemorySkillDraft 是从 memory/skills 节点转化出的可安装技能草稿。
type MemorySkillDraft struct {
	Name        string
	Description string
	Content     string
	SourcePath  string
}

// ExportMemorySkillDrafts 把记忆里的 skill candidate 导出为标准 SKILL.md 草稿。
func ExportMemorySkillDrafts(ctx context.Context, memoryPath string, outputRoot string) ([]MemorySkillDraft, error) {
	candidates, err := FindMemorySkillCandidates(ctx, memoryPath)
	if err != nil {
		return nil, err
	}
	selected := make(map[string]memorySkillDraftCandidate)
	for _, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		draft, ok, err := BuildMemorySkillDraft(candidate.Path, candidate.Content)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		existing, exists := selected[draft.Name]
		if exists && !candidate.ModifiedAt.After(existing.ModifiedAt) {
			continue
		}
		selected[draft.Name] = memorySkillDraftCandidate{Draft: draft, ModifiedAt: candidate.ModifiedAt}
	}
	names := make([]string, 0, len(selected))
	for name := range selected {
		names = append(names, name)
	}
	sort.Strings(names)
	drafts := make([]MemorySkillDraft, 0, len(names))
	for _, name := range names {
		draft := selected[name].Draft
		targetDir := filepath.Join(outputRoot, draft.Name)
		if err := os.MkdirAll(targetDir, 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(targetDir, "SKILL.md"), []byte(draft.Content), 0o644); err != nil {
			return nil, err
		}
		drafts = append(drafts, draft)
	}
	return drafts, nil
}

type memorySkillDraftCandidate struct {
	Draft      MemorySkillDraft
	ModifiedAt time.Time
}

// FindMemorySkillCandidates 读取 memory/skills 下标记为 candidate_for_skill_creator 的页面。
func FindMemorySkillCandidates(ctx context.Context, memoryPath string) ([]MemorySearchDocument, error) {
	documents, err := loadMemorySearchDocuments(ctx, memoryPath)
	if err != nil {
		return nil, err
	}
	candidates := make([]MemorySearchDocument, 0)
	for _, document := range documents {
		if memoryPathCategory(document.Path) != "skill" {
			continue
		}
		if !memorySkillCandidateMarker(document.Content) {
			continue
		}
		candidates = append(candidates, document)
	}
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].Path < candidates[j].Path
	})
	return candidates, nil
}

// BuildMemorySkillDraft 把单个 memory skill 页面转成标准 SKILL.md 内容。
func BuildMemorySkillDraft(sourcePath string, content string) (MemorySkillDraft, bool, error) {
	if !memorySkillCandidateMarker(content) {
		return MemorySkillDraft{}, false, nil
	}
	title := firstMarkdownHeading(content)
	if title == "" {
		title = strings.TrimSuffix(filepath.Base(sourcePath), filepath.Ext(sourcePath))
	}
	sections := markdownSections(content)
	rules := sections["操作规则"]
	sources := sections["来源记忆"]
	if strings.TrimSpace(rules) == "" {
		return MemorySkillDraft{}, false, fmt.Errorf("memory skill %s 缺少操作规则", sourcePath)
	}
	if !strings.Contains(sources, "[[facts/") && !strings.Contains(sources, "[[episodes/") {
		return MemorySkillDraft{}, false, fmt.Errorf("memory skill %s 缺少 fact 或 episode 来源", sourcePath)
	}
	name := memorySkillSlug(title)
	description := memorySkillDescription(title, sections["适用场景"])
	body := renderMemorySkillDraft(title, description, rules, sections["适用场景"], sources, sections["证据"])
	return MemorySkillDraft{
		Name:        name,
		Description: description,
		Content:     body,
		SourcePath:  sourcePath,
	}, true, nil
}

func memorySkillCandidateMarker(content string) bool {
	for _, line := range strings.Split(content, "\n") {
		key, value, ok := splitMemoryMetadataLine(line)
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.ToLower(strings.TrimSpace(value))
		if key == "candidate_for_skill_creator" || key == "skill_creator候选" {
			return value == "true" || value == "yes" || value == "1" || value == "是"
		}
	}
	return false
}

func firstMarkdownHeading(content string) string {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "# "))
		}
	}
	return ""
}

func markdownSections(content string) map[string]string {
	sections := map[string]string{}
	current := ""
	var builder strings.Builder
	flush := func() {
		if current != "" {
			sections[current] = strings.TrimSpace(builder.String())
		}
		builder.Reset()
	}
	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "## ") {
			flush()
			current = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "## "))
			continue
		}
		if current != "" {
			builder.WriteString(line)
			builder.WriteByte('\n')
		}
	}
	flush()
	return sections
}

var memorySkillSlugPattern = regexp.MustCompile(`[^a-z0-9]+`)

func memorySkillSlug(title string) string {
	text := strings.ToLower(strings.TrimSpace(title))
	replacements := map[string]string{
		"前端": "frontend",
		"验证": "qa",
		"流程": "workflow",
		"记忆": "memory",
		"维护": "maintenance",
		"中文": "chinese",
		"注释": "comments",
		"文档": "docs",
	}
	for old, replacement := range replacements {
		text = strings.ReplaceAll(text, old, "-"+replacement+"-")
	}
	text = memorySkillSlugPattern.ReplaceAllString(text, "-")
	text = strings.Trim(text, "-")
	if text == "" {
		return "memory-skill"
	}
	return text
}

func memorySkillDescription(title string, scenarios string) string {
	scenario := firstMeaningfulMarkdownLine(scenarios)
	if scenario == "" {
		return fmt.Sprintf("Use when the task matches the remembered workflow: %s.", title)
	}
	return fmt.Sprintf("Use when %s", strings.TrimRight(scenario, "。.!！"))
}

func firstMeaningfulMarkdownLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(line, "-"))
		if line != "" {
			return line
		}
	}
	return ""
}

func renderMemorySkillDraft(title string, description string, rules string, scenarios string, sources string, evidence string) string {
	lines := []string{
		"---",
		"name: " + memorySkillSlug(title),
		"description: " + yamlSingleLine(description),
		"---",
		"",
		"# " + title,
		"",
	}
	if strings.TrimSpace(scenarios) != "" {
		lines = append(lines, "## 适用场景", "", strings.TrimSpace(scenarios), "")
	}
	lines = append(lines, "## 操作流程", "", strings.TrimSpace(rules), "")
	lines = append(lines, "## 来源记忆", "", strings.TrimSpace(sources), "")
	if strings.TrimSpace(evidence) != "" {
		lines = append(lines, "## 证据", "", strings.TrimSpace(evidence), "")
	}
	return strings.Join(lines, "\n")
}

func yamlSingleLine(text string) string {
	text = strings.ReplaceAll(text, "\n", " ")
	text = strings.ReplaceAll(text, `"`, `\"`)
	return `"` + strings.TrimSpace(text) + `"`
}
