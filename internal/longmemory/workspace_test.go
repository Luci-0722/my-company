package longmemory

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWorkspaceDiffManifestAlwaysListsEveryChangedPath(t *testing.T) {
	before := map[string]string{}
	after := map[string]string{}
	for index := 0; index < 300; index++ {
		path := "rollout_summaries/rollout-" + strings.Repeat("x", 8) + "-" + formatTestIndex(index) + ".md"
		after[path] = strings.Repeat("detail\n", 300)
	}
	diff := renderWorkspaceDiff(before, after)
	last := "rollout_summaries/rollout-xxxxxxxx-299.md"
	if !strings.Contains(diff, "- A "+last) {
		t.Fatalf("完整 Change Manifest 遗漏最后路径")
	}
	if !strings.Contains(diff, "后续详细片段因大小限制已省略") {
		t.Fatalf("测试没有覆盖详细 diff 截断")
	}
}

func TestPreparePhase2StagingKeepsFailedAttemptEdits(t *testing.T) {
	root := t.TempDir()
	store, err := OpenStore(filepath.Join(root, "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	workspace, err := NewWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	rollout := Rollout{ID: "rollout-a", RolloutSlug: "a", RawMemory: "raw", RolloutSummary: "summary", SourceRevision: 1, SourceUpdatedAt: now}
	item := MemoryItem{ID: "memory-a", Scope: ScopeProject, WorkspacePath: "/project", Content: "knowledge", SourceRolloutIDs: []string{rollout.ID}}
	if _, err := workspace.StageGeneration("generation-a", []Rollout{rollout}, []MemoryItem{item}, ""); err != nil {
		t.Fatal(err)
	}
	if err := store.PublishGeneration(context.Background(), "generation-a", []Rollout{rollout}, now); err != nil {
		t.Fatal(err)
	}
	stage, _, err := workspace.PreparePhase2Staging(context.Background(), store, "attempt-a", []Rollout{rollout})
	if err != nil {
		t.Fatal(err)
	}
	partial := "# Task Group: partial-edit\n\nscope: project\napplies_to: /project\n"
	if err := os.WriteFile(filepath.Join(stage, "MEMORY.md"), []byte(partial), 0644); err != nil {
		t.Fatal(err)
	}
	stage, diff, err := workspace.PreparePhase2Staging(context.Background(), store, "attempt-b", []Rollout{rollout})
	if err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(stage, "MEMORY.md"))
	if err != nil || string(content) != partial {
		t.Fatalf("失败尝试编辑没有保留: content=%q err=%v", content, err)
	}
	if !strings.Contains(diff, "- M MEMORY.md") {
		t.Fatalf("恢复 diff 没有呈现上次编辑: %s", diff)
	}
}

func TestRenderRolloutSummaryExposesBossPreferenceEvidence(t *testing.T) {
	withEvidence := renderRolloutSummary(Rollout{
		ID: "rollout-a", RolloutSlug: "a", RolloutSummary: "summary",
		HasDirectHuman: true, DirectHumanMessageIDs: []string{"msg-user-a", "msg-user-b"},
	})
	if !strings.Contains(withEvidence, "boss_preference_eligible: true") ||
		!strings.Contains(withEvidence, "direct_human_message_ids: msg-user-a, msg-user-b") {
		t.Fatalf("摘要未暴露真人证据: %s", withEvidence)
	}

	withoutEvidence := renderRolloutSummary(Rollout{ID: "rollout-b", RolloutSlug: "b", RolloutSummary: "summary"})
	if !strings.Contains(withoutEvidence, "boss_preference_eligible: false") ||
		!strings.Contains(withoutEvidence, "direct_human_message_ids: 无") {
		t.Fatalf("摘要未明确标记无真人证据: %s", withoutEvidence)
	}
}

func formatTestIndex(index int) string {
	return string(rune('0'+index/100)) + string(rune('0'+index/10%10)) + string(rune('0'+index%10))
}
