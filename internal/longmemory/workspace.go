package longmemory

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Workspace 管理长期记忆 Markdown、staging 和按代次发布目录。
// runtime 只通过 memory.db 的 active_generation 读取完整一代，根目录文件只是便于人工查看的镜像。
type Workspace struct {
	root string
}

// NewWorkspace 创建长期记忆文件工作区。
func NewWorkspace(root string) (*Workspace, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil, fmt.Errorf("长期记忆目录不能为空")
	}
	for _, directory := range []string{root, filepath.Join(root, "staging"), filepath.Join(root, "generations"), filepath.Join(root, "rollout_summaries")} {
		if err := os.MkdirAll(directory, 0755); err != nil {
			return nil, err
		}
	}
	return &Workspace{root: root}, nil
}

// Root 返回长期记忆根目录。
func (w *Workspace) Root() string { return w.root }

// PreparePhase2Staging 复制上一成功代次，机械同步本次 Phase 1 输入并生成有界 diff。
func (w *Workspace) PreparePhase2Staging(ctx context.Context, store *Store, jobID string, rollouts []Rollout) (string, string, error) {
	jobID = safeName(jobID)
	if jobID == "" {
		return "", "", fmt.Errorf("Phase 2 job ID 不能为空")
	}
	stagePath := filepath.Join(w.root, "staging", "phase2-global")
	active, activeErr := store.ActiveGeneration(ctx)
	if activeErr != nil && activeErr != errNotFound {
		return "", "", activeErr
	}
	basePath := ""
	if activeErr == nil {
		basePath = filepath.Join(w.root, "generations", safeName(active))
	}
	markerPath := filepath.Join(stagePath, ".phase2_base_generation")
	marker, _ := os.ReadFile(markerPath)
	if strings.TrimSpace(string(marker)) != active {
		if err := os.RemoveAll(stagePath); err != nil {
			return "", "", err
		}
	}
	if _, err := os.Stat(stagePath); os.IsNotExist(err) {
		if err := os.Mkdir(stagePath, 0755); err != nil {
			return "", "", err
		}
		if basePath != "" {
			if err := copyTree(basePath, stagePath); err != nil {
				return "", "", err
			}
		}
		if err := os.WriteFile(markerPath, []byte(active), 0644); err != nil {
			return "", "", err
		}
	}
	before := map[string]string{}
	if basePath != "" {
		var err error
		before, err = snapshotTextTree(basePath)
		if err != nil {
			return "", "", err
		}
	}
	if err := os.Remove(filepath.Join(stagePath, "phase2_workspace_diff.md")); err != nil && !os.IsNotExist(err) {
		return "", "", err
	}
	if _, err := os.Stat(filepath.Join(stagePath, "MEMORY.md")); os.IsNotExist(err) {
		if err := os.WriteFile(filepath.Join(stagePath, "MEMORY.md"), []byte("# NoCode Long-term Memory\n"), 0644); err != nil {
			return "", "", err
		}
	}
	if _, err := os.Stat(filepath.Join(stagePath, "memory_summary.md")); os.IsNotExist(err) {
		if err := os.WriteFile(filepath.Join(stagePath, "memory_summary.md"), []byte("v1\n\n# Memory Navigation\n"), 0644); err != nil {
			return "", "", err
		}
	}
	if err := os.WriteFile(filepath.Join(stagePath, "raw_memories.md"), []byte(renderRawMemories(rollouts)), 0644); err != nil {
		return "", "", err
	}
	rolloutDir := filepath.Join(stagePath, "rollout_summaries")
	if err := os.RemoveAll(rolloutDir); err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(rolloutDir, 0755); err != nil {
		return "", "", err
	}
	for _, rollout := range rollouts {
		if err := os.WriteFile(filepath.Join(rolloutDir, rolloutSummaryFileName(rollout)), []byte(renderRolloutSummary(rollout)), 0644); err != nil {
			return "", "", err
		}
	}
	if err := os.MkdirAll(filepath.Join(stagePath, "skills"), 0755); err != nil {
		return "", "", err
	}
	after, err := snapshotTextTree(stagePath)
	if err != nil {
		return "", "", err
	}
	diff := renderWorkspaceDiff(before, after)
	if err := os.WriteFile(filepath.Join(stagePath, "phase2_workspace_diff.md"), []byte(diff), 0644); err != nil {
		return "", "", err
	}
	return stagePath, diff, nil
}

// PublishStaging 以目录 rename 把校验成功的 staging 发布为不可变 generation。
func (w *Workspace) PublishStaging(stagePath, generationID string) (string, error) {
	generationID = safeName(generationID)
	if generationID == "" || filepath.Dir(filepath.Clean(stagePath)) != filepath.Join(w.root, "staging") {
		return "", fmt.Errorf("Phase 2 staging 或 generation 无效")
	}
	_ = os.Remove(filepath.Join(stagePath, "phase2_workspace_diff.md"))
	_ = os.Remove(filepath.Join(stagePath, ".phase2_base_generation"))
	target := filepath.Join(w.root, "generations", generationID)
	if err := os.Rename(stagePath, target); err != nil {
		return "", err
	}
	return target, nil
}

// RestorePublishedStaging 在数据库切换失败时把尚未生效的 generation 放回可恢复 staging。
func (w *Workspace) RestorePublishedStaging(generationPath, baseGeneration string) error {
	stagePath := filepath.Join(w.root, "staging", "phase2-global")
	if err := os.RemoveAll(stagePath); err != nil {
		return err
	}
	if err := os.Rename(generationPath, stagePath); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(stagePath, ".phase2_base_generation"), []byte(baseGeneration), 0644)
}

// PruneGenerations 只保留明确列出的当前代与上一成功代。
func (w *Workspace) PruneGenerations(keep ...string) error {
	allowed := map[string]bool{}
	for _, generation := range keep {
		if generation = safeName(generation); generation != "" {
			allowed[generation] = true
		}
	}
	entries, err := os.ReadDir(filepath.Join(w.root, "generations"))
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() && !allowed[entry.Name()] {
			if err := os.RemoveAll(filepath.Join(w.root, "generations", entry.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

// StageGeneration 在 staging 中生成一代完整文件，然后以目录 rename 发布为不可变 generation。
func (w *Workspace) StageGeneration(generationID string, rollouts []Rollout, items []MemoryItem, _ string) (string, error) {
	if w == nil {
		return "", fmt.Errorf("长期记忆工作区未初始化")
	}
	generationID = safeName(generationID)
	if generationID == "" {
		return "", fmt.Errorf("generation ID 不能为空")
	}
	stagePath := filepath.Join(w.root, "staging", generationID)
	if err := os.Mkdir(stagePath, 0755); err != nil {
		return "", err
	}
	failed := true
	defer func() {
		if failed {
			_ = os.RemoveAll(stagePath)
		}
	}()
	rolloutDirectory := filepath.Join(stagePath, "rollout_summaries")
	if err := os.MkdirAll(rolloutDirectory, 0755); err != nil {
		return "", err
	}
	files := map[string]string{
		"MEMORY.md":         renderMemoryArtifact(items),
		"memory_summary.md": renderSummaryArtifact(items),
		"raw_memories.md":   renderRawMemories(rollouts),
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(stagePath, name), []byte(content), 0644); err != nil {
			return "", err
		}
	}
	for _, rollout := range rollouts {
		name := rolloutSummaryFileName(rollout)
		if err := os.WriteFile(filepath.Join(rolloutDirectory, name), []byte(renderRolloutSummary(rollout)), 0644); err != nil {
			return "", err
		}
	}
	generationPath := filepath.Join(w.root, "generations", generationID)
	if err := os.Rename(stagePath, generationPath); err != nil {
		return "", err
	}
	failed = false
	return generationPath, nil
}

// MaterializeGeneration 把当前生效代次镜像到根目录，方便用户和诊断工具查看。
// runtime 不依赖这些镜像，因此多个文件之间不需要承担状态源职责。
func (w *Workspace) MaterializeGeneration(generationID string) error {
	generationPath := filepath.Join(w.root, "generations", safeName(generationID))
	for _, name := range []string{"MEMORY.md", "memory_summary.md", "raw_memories.md"} {
		data, err := os.ReadFile(filepath.Join(generationPath, name))
		if err != nil {
			return err
		}
		if err := atomicWriteFile(filepath.Join(w.root, name), data, 0644); err != nil {
			return err
		}
	}
	targetRollouts := filepath.Join(w.root, "rollout_summaries")
	if err := os.RemoveAll(targetRollouts); err != nil {
		return err
	}
	if err := os.MkdirAll(targetRollouts, 0755); err != nil {
		return err
	}
	entries, err := os.ReadDir(filepath.Join(generationPath, "rollout_summaries"))
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(generationPath, "rollout_summaries", entry.Name()))
		if err != nil {
			return err
		}
		if err := atomicWriteFile(filepath.Join(targetRollouts, entry.Name()), data, 0644); err != nil {
			return err
		}
	}
	targetSkills := filepath.Join(w.root, "skills")
	if err := os.RemoveAll(targetSkills); err != nil {
		return err
	}
	if sourceSkills := filepath.Join(generationPath, "skills"); directoryExists(sourceSkills) {
		if err := copyTree(sourceSkills, targetSkills); err != nil {
			return err
		}
	} else if err := os.MkdirAll(targetSkills, 0755); err != nil {
		return err
	}
	return nil
}

// ReadActiveFile 根据 memory.db 生效代次读取正式文件，避免看到半发布状态。
func (w *Workspace) ReadActiveFile(ctx context.Context, store *Store, name string) (string, error) {
	switch name {
	case "MEMORY.md", "memory_summary.md", "raw_memories.md":
	default:
		return "", fmt.Errorf("不允许读取长期记忆文件 %q", name)
	}
	generationID, err := store.ActiveGeneration(ctx)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(filepath.Join(w.root, "generations", safeName(generationID), name))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func renderRawMemories(rollouts []Rollout) string {
	var builder strings.Builder
	builder.WriteString("# Raw Memories\n\n")
	builder.WriteString("这里保存 Phase 1 的详细提炼结果，不是原始聊天记录。\n")
	for _, rollout := range rollouts {
		builder.WriteString("\n## " + rollout.RolloutSlug + "\n\n")
		builder.WriteString("- rollout_id: " + rollout.ID + "\n")
		builder.WriteString(fmt.Sprintf("- source_revision: %d\n", rollout.SourceRevision))
		builder.WriteString("- workspace: " + rollout.WorkspacePath + "\n")
		builder.WriteString("- messages: " + rollout.FromMessageID + " ... " + rollout.ThroughMessageID + "\n\n")
		builder.WriteString(strings.TrimSpace(rollout.RawMemory) + "\n")
	}
	return builder.String()
}

func renderRolloutSummary(rollout Rollout) string {
	directHumanMessageIDs := "无"
	if rollout.HasDirectHuman && len(rollout.DirectHumanMessageIDs) > 0 {
		directHumanMessageIDs = strings.Join(rollout.DirectHumanMessageIDs, ", ")
	}
	return fmt.Sprintf("# %s\n\n- rollout_id: %s\n- conversation_id: %s\n- agent_id: %s\n- workspace: %s\n- messages: %s ... %s\n- boss_preference_eligible: %t\n- direct_human_message_ids: %s\n\n%s\n",
		rollout.RolloutSlug, rollout.ID, rollout.ConversationID, rollout.AgentID, rollout.WorkspacePath,
		rollout.FromMessageID, rollout.ThroughMessageID, rollout.HasDirectHuman && len(rollout.DirectHumanMessageIDs) > 0,
		directHumanMessageIDs, strings.TrimSpace(rollout.RolloutSummary))
}

func rolloutSummaryFileName(rollout Rollout) string {
	return safeName(rollout.ID) + ".md"
}

func safeName(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var builder strings.Builder
	lastDash := false
	for _, current := range value {
		valid := current >= 'a' && current <= 'z' || current >= '0' && current <= '9'
		if valid {
			builder.WriteRune(current)
			lastDash = false
			continue
		}
		if !lastDash && builder.Len() > 0 {
			builder.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(builder.String(), "-")
}

func atomicWriteFile(path string, data []byte, mode os.FileMode) error {
	temporary, err := os.CreateTemp(filepath.Dir(path), ".memory-*.tmp")
	if err != nil {
		return err
	}
	temporaryName := temporary.Name()
	defer os.Remove(temporaryName)
	if err := temporary.Chmod(mode); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryName, path)
}

func directoryExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func copyTree(source, target string) error {
	return filepath.WalkDir(source, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("长期记忆工作区不允许符号链接: %s", path)
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		destination := filepath.Join(target, relative)
		if entry.IsDir() {
			return os.MkdirAll(destination, 0755)
		}
		input, err := os.Open(path)
		if err != nil {
			return err
		}
		output, err := os.OpenFile(destination, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0644)
		if err != nil {
			_ = input.Close()
			return err
		}
		_, copyErr := io.Copy(output, input)
		inputErr := input.Close()
		outputErr := output.Close()
		if copyErr != nil {
			return copyErr
		}
		if inputErr != nil {
			return inputErr
		}
		if outputErr != nil {
			return outputErr
		}
		return nil
	})
}

func snapshotTextTree(root string) (map[string]string, error) {
	result := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("长期记忆工作区不允许符号链接: %s", path)
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if filepath.Base(relative) == "phase2_workspace_diff.md" {
			return nil
		}
		if filepath.Base(relative) == ".phase2_base_generation" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		result[filepath.ToSlash(relative)] = string(data)
		return nil
	})
	return result, err
}

func renderWorkspaceDiff(before, after map[string]string) string {
	paths := map[string]bool{}
	for path := range before {
		paths[path] = true
	}
	for path := range after {
		paths[path] = true
	}
	ordered := make([]string, 0, len(paths))
	for path := range paths {
		ordered = append(ordered, path)
	}
	sort.Strings(ordered)
	type change struct{ path, status string }
	var changes []change
	for _, path := range ordered {
		oldText, oldExists := before[path]
		newText, newExists := after[path]
		if oldExists && newExists && oldText == newText {
			continue
		}
		status := "M"
		if !oldExists {
			status = "A"
		} else if !newExists {
			status = "D"
		}
		changes = append(changes, change{path: path, status: status})
	}
	var builder strings.Builder
	builder.WriteString("# Phase 2 Workspace Diff\n\n## Change Manifest\n\n")
	if len(changes) == 0 {
		builder.WriteString("工作区输入没有变化。\n")
		return builder.String()
	}
	for _, current := range changes {
		builder.WriteString("- " + current.status + " " + current.path + "\n")
	}
	builder.WriteString("\n## Detailed Changes\n\n")
	for _, current := range changes {
		path, status := current.path, current.status
		oldText, oldExists := before[path]
		newText, newExists := after[path]
		builder.WriteString("### " + status + " " + path + "\n\n```diff\n")
		if oldExists {
			builder.WriteString("--- a/" + path + "\n")
			appendDiffLines(&builder, "-", oldText, 240)
		}
		if newExists {
			builder.WriteString("+++ b/" + path + "\n")
			appendDiffLines(&builder, "+", newText, 240)
		}
		builder.WriteString("```\n\n")
		if builder.Len() > 256*1024 {
			builder.WriteString("后续详细片段因大小限制已省略；完整路径仍在 Change Manifest 中，请按需读取对应文件。\n")
			break
		}
	}
	return builder.String()
}

func appendDiffLines(builder *strings.Builder, prefix, content string, limit int) {
	lines := strings.Split(content, "\n")
	if len(lines) > limit {
		lines = lines[:limit]
	}
	for _, line := range lines {
		builder.WriteString(prefix + line + "\n")
	}
	if len(strings.Split(content, "\n")) > limit {
		builder.WriteString(prefix + "... [truncated]\n")
	}
}
