package runtime

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"nocode_go/internal/domain"
)

// MemoryHistoryEntry 描述一次 Memory Agent 对记忆书的整理、回忆或评价记录。
type MemoryHistoryEntry struct {
	Time       time.Time
	Kind       string
	RunID      string
	Summary    string
	Details    []string
	Nodes      []string
	RawMessage []string
}

const memoryHistoryMonthlySplitBytes = 256 * 1024

func ensureMemoryGraph(ctx context.Context, workspacePath string, now time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	memoryPath := filepath.Join(workspacePath, "memory")
	for _, dir := range []string{
		memoryPath,
		filepath.Join(memoryPath, "topics"),
		filepath.Join(memoryPath, "episodes"),
		filepath.Join(memoryPath, "facts"),
		filepath.Join(memoryPath, "skills"),
		filepath.Join(memoryPath, "history"),
		filepath.Join(memoryPath, "archive"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	for path, content := range memoryGraphInitialFiles(now) {
		fullPath := filepath.Join(memoryPath, filepath.FromSlash(path))
		if _, err := os.Stat(fullPath); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return err
		}
		if err := os.WriteFile(fullPath, []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func memoryGraphInitialFiles(now time.Time) map[string]string {
	month := now.UTC().Format("2006-01")
	return map[string]string{
		"index.md": `# 记忆索引

## 当前头脑
- [[current.md]]

## 主题
- [[topics/people.md]]
- [[topics/work.md]]
- [[topics/preferences.md]]
- [[topics/communication.md]]
- [[topics/relationships.md]]
- [[topics/project-rules.md]]
- [[topics/memory-architecture.md]]

## 事实
- [[facts/user-preferences.md]]
- [[facts/project-rules.md]]
- [[facts/collaboration-rules.md]]
- [[facts/memory-current-head.md]]

## 技能
- [[skills/chinese-comments-and-docs.md]]
- [[skills/frontend-qa-workflow.md]]
- [[skills/memory-graph-maintenance.md]]

## 历程
- [[history/` + month + `.md]]

## 归档
- [[archive/dormant.md]]
- [[archive/superseded.md]]
`,
		"current.md": `# 当前头脑

## 当前任务

## 已确定

## 待确认

## 短期工作痕迹

## 回忆线索
- [[index.md]]
`,
		"topics/people.md":              memoryTopicTemplate("人和身份"),
		"topics/work.md":                memoryTopicTemplate("工作内容"),
		"topics/preferences.md":         memoryTopicTemplate("偏好"),
		"topics/communication.md":       memoryTopicTemplate("沟通方式"),
		"topics/relationships.md":       memoryTopicTemplate("关系"),
		"topics/project-rules.md":       memoryTopicTemplate("项目规则"),
		"topics/memory-architecture.md": memoryTopicTemplate("记忆系统结构"),
		"facts/user-preferences.md":     memoryFactTemplate("用户偏好"),
		"facts/project-rules.md":        memoryFactTemplate("项目规则"),
		"facts/collaboration-rules.md":  memoryFactTemplate("协作规则"),
		"facts/memory-current-head.md":  memoryFactTemplate("当前头脑规则"),
		"skills/chinese-comments-and-docs.md": `# 中文注释和文档规范

类型：skill
状态：candidate

## 适用场景

## 操作规则

## 来源记忆

## 证据
`,
		"skills/frontend-qa-workflow.md":     memorySkillTemplate("前端验证流程"),
		"skills/memory-graph-maintenance.md": memorySkillTemplate("记忆图维护"),
		"history/" + month + ".md":           "# " + month + " 记忆历程\n\n",
		"archive/dormant.md":                 "# 休眠记忆索引\n\n",
		"archive/superseded.md":              "# 已取代记忆索引\n\n",
	}
}

func memoryTopicTemplate(title string) string {
	return fmt.Sprintf(`# %s

类型：topic
状态：active

## 关联主题

## 相关事件

## 沉淀事实

## 可复用技能

## 证据
`, title)
}

func memoryFactTemplate(title string) string {
	return fmt.Sprintf(`# %s

类型：fact
状态：candidate

## 关联主题
- [[index.md]]

## 证据

## 冲突

## 取代
`, title)
}

func memorySkillTemplate(title string) string {
	return fmt.Sprintf(`# %s

类型：skill
状态：candidate

## 适用场景

## 操作规则

## 来源记忆

## 证据
`, title)
}

func appendMemoryHistory(workspacePath string, entry MemoryHistoryEntry) error {
	when := entry.Time
	if when.IsZero() {
		when = time.Now().UTC()
	}
	historyPath, heading, err := memoryHistoryTargetPath(workspacePath, when)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(historyPath), 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(historyPath); os.IsNotExist(err) {
		if err := os.WriteFile(historyPath, []byte("# "+heading+" 记忆历程\n\n"), 0o644); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	content := formatMemoryHistoryEntry(entry, when)
	file, err := os.OpenFile(historyPath, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = file.WriteString(content)
	return err
}

func memoryHistoryTargetPath(workspacePath string, when time.Time) (string, string, error) {
	month := when.UTC().Format("2006-01")
	monthlyPath := filepath.Join(workspacePath, "memory", "history", month+".md")
	info, err := os.Stat(monthlyPath)
	if err == nil && info.Size() > memoryHistoryMonthlySplitBytes {
		day := when.UTC().Format("2006-01-02")
		return filepath.Join(workspacePath, "memory", "history", day+".md"), day, nil
	}
	if err != nil && !os.IsNotExist(err) {
		return "", "", err
	}
	return monthlyPath, month, nil
}

func appendMemoryValidationHistory(ctx context.Context, workspacePath string, runID domain.ID) error {
	report, err := ValidateMemoryGraph(ctx, filepath.Join(workspacePath, "memory"))
	if err != nil {
		return err
	}
	if len(report.Issues) == 0 {
		return nil
	}
	details := make([]string, 0, len(report.Issues)+1)
	details = append(details, fmt.Sprintf("结构问题数：%d", len(report.Issues)))
	for _, issue := range report.Issues {
		details = append(details, issue)
	}
	return appendMemoryHistory(workspacePath, MemoryHistoryEntry{
		Time:    time.Now().UTC(),
		Kind:    "validation",
		RunID:   string(runID),
		Summary: "Memory Agent 校验记忆图结构",
		Details: details,
		Nodes:   []string{"current.md", "index.md"},
	})
}

func formatMemoryHistoryEntry(entry MemoryHistoryEntry, when time.Time) string {
	kind := entry.Kind
	if kind == "" {
		kind = "memory"
	}
	summary := entry.Summary
	if summary == "" {
		summary = "Memory Agent 更新记忆。"
	}
	out := fmt.Sprintf("## %s %s\n\n- 类型：%s\n", when.UTC().Format(time.RFC3339), summary, kind)
	if entry.RunID != "" {
		out += "- run_id：" + entry.RunID + "\n"
	}
	for _, detail := range entry.Details {
		out += "- " + detail + "\n"
	}
	if len(entry.Nodes) > 0 {
		out += "\n### 相关节点\n"
		for _, node := range entry.Nodes {
			out += "- [[" + node + "]]\n"
		}
	}
	if len(entry.RawMessage) > 0 {
		out += "\n### 证据\n"
		for _, id := range entry.RawMessage {
			out += "- [[raw:" + id + "]]\n"
		}
	}
	return out + "\n"
}
