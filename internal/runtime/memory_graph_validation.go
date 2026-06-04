package runtime

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// MemoryValidationReport 描述记忆图结构校验结果。
type MemoryValidationReport struct {
	Issues []string
}

var memoryRawRefPattern = regexp.MustCompile(`\[\[raw:[^\]]+\]\]`)
var memorySourceRefPattern = regexp.MustCompile(`\[\[(facts|episodes)/[^\]]+\.md\]\]`)

func ValidateMemoryGraph(ctx context.Context, memoryPath string) (MemoryValidationReport, error) {
	report := MemoryValidationReport{}
	err := filepath.WalkDir(memoryPath, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".md" {
			return nil
		}
		contentBytes, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(memoryPath, path)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		validateMemoryPage(relative, string(contentBytes), &report)
		return nil
	})
	if err != nil {
		return MemoryValidationReport{}, err
	}
	return report, nil
}

func validateMemoryPage(path string, content string, report *MemoryValidationReport) {
	validateMemoryTransitionStatus(path, content, report)
	switch memoryPathCategory(path) {
	case "current":
		validateCurrentMemoryPage(content, report)
	case "fact":
		if memoryValidationRequiresEvidence(content) && !memoryRawRefPattern.MatchString(content) {
			report.Issues = append(report.Issues, path+" active fact 缺少 raw 证据")
		}
	case "skill":
		if memoryValidationRequiresEvidence(content) {
			if !memorySourceRefPattern.MatchString(content) {
				report.Issues = append(report.Issues, path+" active skill 缺少 fact 或 episode 来源")
			}
			if !memorySectionHasBullet(content, "操作规则") {
				report.Issues = append(report.Issues, path+" active skill 缺少可执行操作规则")
			}
		}
	}
}

func validateMemoryTransitionStatus(path string, content string, report *MemoryValidationReport) {
	status := parseMemoryGovernanceMetadata(content).Status
	switch status {
	case memoryStatusConflicted:
		if !memorySectionHasBullet(content, "冲突") {
			report.Issues = append(report.Issues, path+" conflicted 记忆缺少 ## 冲突说明")
		}
	case memoryStatusSuperseded:
		if !memorySectionHasBullet(content, "取代") {
			report.Issues = append(report.Issues, path+" superseded 记忆缺少 ## 取代说明")
		}
	}
}

func validateCurrentMemoryPage(content string, report *MemoryValidationReport) {
	for _, heading := range []string{"当前任务", "已确定", "待确认", "短期工作痕迹", "回忆线索"} {
		if !strings.Contains(content, "## "+heading) {
			report.Issues = append(report.Issues, "current.md 缺少 ## "+heading)
		}
	}
	recallSection := memoryMarkdownSection(content, "回忆线索")
	if strings.TrimSpace(recallSection) != "" && !strings.Contains(recallSection, "[[") {
		report.Issues = append(report.Issues, "current.md 回忆线索缺少记忆链接")
	}
}

func memoryValidationRequiresEvidence(content string) bool {
	status := parseMemoryGovernanceMetadata(content).Status
	return status == "" || status == memoryStatusActive || status == memoryStatusConflicted
}

func memorySectionHasBullet(content string, heading string) bool {
	section := memoryMarkdownSection(content, heading)
	for _, line := range strings.Split(section, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "- ") && len(strings.TrimSpace(strings.TrimPrefix(trimmed, "- "))) >= 4 {
			return true
		}
	}
	return false
}

func memoryMarkdownSection(content string, heading string) string {
	marker := "## " + heading
	start := strings.Index(content, marker)
	if start < 0 {
		return ""
	}
	after := content[start+len(marker):]
	next := strings.Index(after, "\n## ")
	if next >= 0 {
		after = after[:next]
	}
	return after
}
