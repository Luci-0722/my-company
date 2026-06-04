package runtime

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	memoryStatusActive     = "active"
	memoryStatusCandidate  = "candidate"
	memoryStatusDormant    = "dormant"
	memoryStatusSuperseded = "superseded"
	memoryStatusStale      = "stale"
	memoryStatusMisleading = "misleading"
	memoryStatusConflicted = "conflicted"
)

// MemoryGovernanceConfig 控制遗忘曲线和自动归档策略。
type MemoryGovernanceConfig struct {
	Now             time.Time
	RecallHalfLife  time.Duration
	DormantAfter    time.Duration
	ArchiveFeedback int
}

// MemoryGovernanceReport 描述一次治理动作。
type MemoryGovernanceReport struct {
	Archived []string
	Skipped  []string
}

type memoryGovernanceMetadata struct {
	Status       string
	Positive     int
	Neutral      int
	Negative     int
	LastRecalled time.Time
}

func defaultMemoryGovernanceConfig(config MemoryGovernanceConfig) MemoryGovernanceConfig {
	if config.Now.IsZero() {
		config.Now = time.Now().UTC()
	}
	if config.RecallHalfLife <= 0 {
		config.RecallHalfLife = 30 * 24 * time.Hour
	}
	if config.DormantAfter <= 0 {
		config.DormantAfter = 120 * 24 * time.Hour
	}
	return config
}

func memorySearchGovernanceScore(document MemorySearchDocument, now time.Time) (float64, bool) {
	category := memoryPathCategory(document.Path)
	if category == "archive" || category == "history" {
		return 0, false
	}
	if category == "current" || category == "index" {
		return 1, true
	}
	meta := parseMemoryGovernanceMetadata(document.Content)
	switch meta.Status {
	case memoryStatusDormant, memoryStatusSuperseded, memoryStatusStale, memoryStatusMisleading:
		return 0, false
	case memoryStatusConflicted:
		return -6, true
	}
	config := defaultMemoryGovernanceConfig(MemoryGovernanceConfig{Now: now})
	score := 0.0
	if meta.Status == memoryStatusActive || meta.Status == "" {
		score += 1.5
	}
	if meta.Status == memoryStatusCandidate {
		score += 0.25
	}
	score += float64(meta.Positive) * 1.5
	score -= float64(meta.Neutral) * 0.8
	score -= float64(meta.Negative) * 3.0
	last := document.ModifiedAt
	if !meta.LastRecalled.IsZero() {
		last = meta.LastRecalled
	}
	if !last.IsZero() {
		retention := memoryRetention(config.Now.Sub(last), config.RecallHalfLife)
		score += retention
		score -= (1 - retention) * 1.2
	}
	return score, true
}

func memoryRetention(age time.Duration, halfLife time.Duration) float64 {
	if age <= 0 {
		return 1
	}
	if halfLife <= 0 {
		halfLife = 30 * 24 * time.Hour
	}
	return math.Pow(0.5, float64(age)/float64(halfLife))
}

func parseMemoryGovernanceMetadata(content string) memoryGovernanceMetadata {
	meta := memoryGovernanceMetadata{}
	for _, line := range strings.Split(content, "\n") {
		key, value, ok := splitMemoryMetadataLine(line)
		if !ok {
			continue
		}
		switch key {
		case "状态":
			meta.Status = strings.ToLower(strings.TrimSpace(value))
		case "正反馈":
			meta.Positive = parseMemoryInt(value)
		case "中性反馈", "召回":
			meta.Neutral = parseMemoryInt(value)
		case "负反馈":
			meta.Negative = parseMemoryInt(value)
		case "最后回忆":
			if parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(value)); err == nil {
				meta.LastRecalled = parsed
			}
		}
	}
	return meta
}

func splitMemoryMetadataLine(line string) (string, string, bool) {
	line = strings.TrimSpace(strings.TrimPrefix(line, "-"))
	for _, separator := range []string{"：", ":"} {
		if index := strings.Index(line, separator); index >= 0 {
			key := strings.TrimSpace(line[:index])
			value := strings.TrimSpace(line[index+len(separator):])
			if key != "" {
				return key, value, true
			}
		}
	}
	return "", "", false
}

var memoryIntPattern = regexp.MustCompile(`-?\d+`)

func parseMemoryInt(text string) int {
	match := memoryIntPattern.FindString(text)
	if match == "" {
		return 0
	}
	value, err := strconv.Atoi(match)
	if err != nil {
		return 0
	}
	return value
}

func memoryPathCategory(path string) string {
	path = strings.Trim(filepath.ToSlash(path), "/")
	switch {
	case path == "current.md":
		return "current"
	case path == "index.md":
		return "index"
	case strings.HasPrefix(path, "history/"):
		return "history"
	case strings.HasPrefix(path, "archive/"):
		return "archive"
	case strings.HasPrefix(path, "topics/"):
		return "topic"
	case strings.HasPrefix(path, "episodes/"):
		return "episode"
	case strings.HasPrefix(path, "facts/"):
		return "fact"
	case strings.HasPrefix(path, "skills/"):
		return "skill"
	default:
		return "memory"
	}
}

// ApplyMemoryGovernance 根据遗忘曲线把低价值旧记忆标记为 dormant 并写入 archive 索引。
func ApplyMemoryGovernance(ctx context.Context, memoryPath string, config MemoryGovernanceConfig) (MemoryGovernanceReport, error) {
	config = defaultMemoryGovernanceConfig(config)
	report := MemoryGovernanceReport{}
	documents, err := loadMemorySearchDocuments(ctx, memoryPath)
	if err != nil {
		return report, err
	}
	sort.Slice(documents, func(i, j int) bool {
		return documents[i].Path < documents[j].Path
	})
	for _, document := range documents {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		if !memoryGovernanceCanArchive(document) {
			report.Skipped = append(report.Skipped, document.Path)
			continue
		}
		meta := parseMemoryGovernanceMetadata(document.Content)
		if meta.Status == memoryStatusDormant {
			report.Skipped = append(report.Skipped, document.Path)
			continue
		}
		last := document.ModifiedAt
		if !meta.LastRecalled.IsZero() {
			last = meta.LastRecalled
		}
		if last.IsZero() || config.Now.Sub(last) < config.DormantAfter {
			report.Skipped = append(report.Skipped, document.Path)
			continue
		}
		feedback := meta.Positive - meta.Neutral - meta.Negative*2
		if feedback > config.ArchiveFeedback {
			report.Skipped = append(report.Skipped, document.Path)
			continue
		}
		if err := markMemoryDocumentDormant(filepath.Join(memoryPath, filepath.FromSlash(document.Path)), document.Content); err != nil {
			return report, err
		}
		if err := appendMemoryArchiveIndex(memoryPath, "dormant.md", document.Path, config.Now); err != nil {
			return report, err
		}
		report.Archived = append(report.Archived, document.Path)
	}
	return report, nil
}

func memoryGovernanceCanArchive(document MemorySearchDocument) bool {
	switch memoryPathCategory(document.Path) {
	case "current", "index", "history", "archive":
		return false
	}
	meta := parseMemoryGovernanceMetadata(document.Content)
	return meta.Status == "" || meta.Status == memoryStatusActive || meta.Status == memoryStatusCandidate || meta.Status == memoryStatusConflicted
}

func markMemoryDocumentDormant(path string, content string) error {
	lines := strings.Split(content, "\n")
	for index, line := range lines {
		key, _, ok := splitMemoryMetadataLine(line)
		if ok && key == "状态" {
			lines[index] = replaceMemoryStatusLine(line, memoryStatusDormant)
			return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644)
		}
	}
	insertAt := 1
	if len(lines) < insertAt {
		insertAt = len(lines)
	}
	next := append([]string{}, lines[:insertAt]...)
	next = append(next, "", "状态："+memoryStatusDormant)
	next = append(next, lines[insertAt:]...)
	return os.WriteFile(path, []byte(strings.Join(next, "\n")), 0o644)
}

func replaceMemoryStatusLine(line string, status string) string {
	prefix := ""
	if strings.HasPrefix(strings.TrimSpace(line), "-") {
		prefix = "- "
	}
	return prefix + "状态：" + status
}

func appendMemoryArchiveIndex(memoryPath string, indexName string, nodePath string, now time.Time) error {
	archivePath := filepath.Join(memoryPath, "archive", indexName)
	if err := os.MkdirAll(filepath.Dir(archivePath), 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(archivePath); os.IsNotExist(err) {
		if err := os.WriteFile(archivePath, []byte("# 休眠记忆索引\n\n"), 0o644); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	content, err := os.ReadFile(archivePath)
	if err != nil {
		return err
	}
	link := "[[" + filepath.ToSlash(nodePath) + "]]"
	if strings.Contains(string(content), link) {
		return nil
	}
	file, err := os.OpenFile(archivePath, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = file.WriteString(fmt.Sprintf("- %s 归档于 %s\n", link, now.UTC().Format(time.RFC3339)))
	return err
}
