package longmemory

import (
	"context"
	"fmt"
	"nocode_go/internal/extensions"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func (m *Manager) activeRoot(ctx context.Context) (string, error) {
	generation, err := m.store.ActiveGeneration(ctx)
	if err != nil {
		return "", err
	}
	root := filepath.Join(m.workspace.Root(), "generations", safeName(generation))
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	return resolved, nil
}

func validMemoryRelativePath(requested string) (string, bool) {
	requested = filepath.ToSlash(filepath.Clean(strings.TrimSpace(requested)))
	if requested == "." || filepath.IsAbs(requested) || requested == ".." || strings.HasPrefix(requested, "../") {
		return "", false
	}
	for _, part := range strings.Split(requested, "/") {
		if part == "" || strings.HasPrefix(part, ".") {
			return "", false
		}
	}
	allowed := requested == "MEMORY.md" || requested == "memory_summary.md" || requested == "raw_memories.md" ||
		strings.HasPrefix(requested, "rollout_summaries/") || strings.HasPrefix(requested, "skills/")
	return requested, allowed
}

func (m *Manager) ListMemoryFiles(ctx context.Context) ([]extensions.MemoryInspectionFile, error) {
	root, err := m.activeRoot(ctx)
	if err != nil {
		return nil, err
	}
	var files []extensions.MemoryInspectionFile
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("长期记忆 generation 不允许符号链接: %s", path)
		}
		if entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		relative, allowed := validMemoryRelativePath(relative)
		if !allowed {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		files = append(files, extensions.MemoryInspectionFile{Path: relative, Bytes: info.Size()})
		return nil
	})
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, err
}

func (m *Manager) ReadMemoryFile(ctx context.Context, requested string) (string, error) {
	relative, allowed := validMemoryRelativePath(requested)
	if !allowed {
		return "", fmt.Errorf("长期记忆文件路径无效")
	}
	root, err := m.activeRoot(ctx)
	if err != nil {
		return "", err
	}
	target := filepath.Join(root, filepath.FromSlash(relative))
	resolved, err := filepath.EvalSymlinks(target)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("长期记忆文件越过 generation")
	}
	return readBoundedTextFile(resolved, maxMemoryArtifactBytes)
}

func (m *Manager) SearchMemoryFiles(ctx context.Context, query, requested string, limit int) ([]extensions.MemoryInspectionMatch, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("搜索关键词不能为空")
	}
	if limit <= 0 || limit > 20 {
		limit = 8
	}
	files, err := m.ListMemoryFiles(ctx)
	if err != nil {
		return nil, err
	}
	requested = strings.TrimSpace(requested)
	var result []extensions.MemoryInspectionMatch
	for _, file := range files {
		if requested != "" && file.Path != requested && !strings.HasPrefix(file.Path, strings.TrimSuffix(requested, "/")+"/") {
			continue
		}
		if file.Path == "raw_memories.md" || file.Path == "memory_summary.md" {
			continue
		}
		content, err := m.ReadMemoryFile(ctx, file.Path)
		if err != nil {
			return nil, err
		}
		lines := strings.Split(content, "\n")
		for index, line := range lines {
			if !strings.Contains(strings.ToLower(line), strings.ToLower(query)) {
				continue
			}
			start, end := index-2, index+3
			if start < 0 {
				start = 0
			}
			if end > len(lines) {
				end = len(lines)
			}
			result = append(result, extensions.MemoryInspectionMatch{
				Path: file.Path, LineStart: start + 1, LineEnd: end,
				Snippet:          strings.Join(lines[start:end], "\n"),
				SourceRolloutIDs: sourceIDsForLine(file.Path, content, index+1),
			})
			if len(result) >= limit {
				return result, nil
			}
		}
	}
	return result, nil
}

// InspectMemory 汇总当前 generation、Phase 2 和导航预算状态。
func (m *Manager) InspectMemory(ctx context.Context) (extensions.MemoryInspectionOverview, error) {
	settings, err := m.source.GetSettings(ctx)
	if err != nil {
		return extensions.MemoryInspectionOverview{}, err
	}
	overview := extensions.MemoryInspectionOverview{Enabled: settings.Company.LongMemory.Enabled, SummaryBudget: 4000, Phase2Status: "idle"}
	m.mu.Lock()
	overview.ExtractionRunning = m.extractionRunning
	extractionError := m.extractionError
	m.mu.Unlock()
	rollouts, err := m.store.ListAllRollouts(ctx)
	if err != nil {
		return overview, err
	}
	overview.RolloutCount = len(rollouts)
	projects := map[string]bool{}
	for _, rollout := range rollouts {
		if strings.TrimSpace(rollout.WorkspacePath) != "" {
			projects[rollout.WorkspacePath] = true
		}
	}
	overview.ProjectCount = len(projects)
	if generation, publishedAt, err := m.store.ActiveGenerationInfo(ctx); err == nil {
		overview.ActiveGeneration = generation
		overview.LastPublishedAt = publishedAt
		if summary, readErr := m.ReadMemoryFile(ctx, "memory_summary.md"); readErr == nil {
			overview.SummaryTokens = len(summary)/4 + 1
		}
	} else if err != errNotFound {
		return overview, err
	}
	status, lastError, retryAfter, attempts, err := m.store.Phase2Status(ctx)
	if err != nil {
		return overview, err
	}
	if status != "" {
		overview.Phase2Status = status
	}
	overview.LastError, overview.RetryAfter, overview.AttemptCount = lastError, retryAfter, attempts
	if extractionError != "" {
		overview.Phase2Status = "failed"
		overview.LastError = extractionError
	}
	return overview, nil
}

// InspectMemoryAgentSession 返回最近一次 Phase 2 整理 Agent 会话。
func (m *Manager) InspectMemoryAgentSession(ctx context.Context) (extensions.MemoryAgentSession, error) {
	session, err := m.store.LatestPhase2AgentSession(ctx)
	if err == errNotFound {
		return extensions.MemoryAgentSession{}, nil
	}
	return session, err
}

var _ extensions.MemoryInspectionContributor = (*Manager)(nil)
var _ extensions.MemoryExtractionContributor = (*Manager)(nil)
var _ extensions.MemoryAgentInspectionContributor = (*Manager)(nil)

func sourceIDsForLine(path, content string, line int) []string {
	if strings.HasPrefix(path, "rollout_summaries/") {
		return []string{strings.TrimSuffix(filepath.Base(path), ".md")}
	}
	if path == "MEMORY.md" {
		lines := strings.Split(content, "\n")
		start, end := 0, len(lines)
		for index, value := range lines {
			if strings.HasPrefix(value, "# Task Group:") {
				if index+1 <= line {
					start = index
				} else {
					end = index
					break
				}
			}
		}
		var ids []string
		for _, match := range rolloutFilePattern.FindAllStringSubmatch(strings.Join(lines[start:end], "\n"), -1) {
			ids = append(ids, match[1])
		}
		return uniqueStrings(ids)
	}
	if strings.HasPrefix(path, "skills/") {
		fields := parseSimpleFrontmatter(content)
		return uniqueStrings(strings.FieldsFunc(fields["memory-source-rollout-ids"], func(r rune) bool { return r == ',' || r == '，' || r == ' ' }))
	}
	return nil
}
