package longmemory

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStoreKeepsLatestStableRolloutAndDeduplicatesUsage(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	rollout := Rollout{
		ID: "rollout-old", ConversationID: "conv", AgentID: "agent", WorkspacePath: "/project",
		FromMessageID: "msg-1", ThroughMessageID: "msg-2", ThroughMessageTime: now.Add(-60 * 24 * time.Hour),
		RawMemory: "详细 Phase 1 结果", RolloutSummary: "批次摘要", RolloutSlug: "memory-design",
		HasDirectHuman: true, DirectHumanMessageIDs: []string{"msg-1"},
		CreatedAt: now.Add(-60 * 24 * time.Hour), SourceUpdatedAt: now,
	}
	if saved, err := store.SaveRollout(t.Context(), rollout, 0); err != nil || !saved {
		t.Fatal(err)
	}
	stored, err := store.Rollout(t.Context(), rollout.ID)
	if err != nil || stored.SourceRevision != 1 || stored.RawMemory != rollout.RawMemory {
		t.Fatalf("首次 Stage 1 输出错误: %#v, %v", stored, err)
	}
	rollout.RawMemory = "更新后的详细结果"
	rollout.ThroughMessageID = "msg-3"
	rollout.ThroughMessageTime = now.Add(time.Minute)
	rollout.SourceUpdatedAt = now.Add(time.Minute)
	if saved, err := store.SaveRollout(t.Context(), rollout, stored.SourceRevision); err != nil || !saved {
		t.Fatalf("更新稳定 rollout: saved=%v err=%v", saved, err)
	}
	updated, err := store.RolloutForStream(t.Context(), "conv", "agent")
	if err != nil || updated.ID != rollout.ID || updated.SourceRevision != 2 || updated.RawMemory != rollout.RawMemory {
		t.Fatalf("稳定 rollout 未原位更新: %#v, %v", updated, err)
	}
	if err := store.MarkRolloutsUsed(t.Context(), []string{rollout.ID, rollout.ID}, "run-1", now); err != nil {
		t.Fatal(err)
	}
	if err := store.MarkRolloutsUsed(t.Context(), []string{rollout.ID}, "run-1", now); err != nil {
		t.Fatal(err)
	}
	updated, _ = store.Rollout(t.Context(), rollout.ID)
	if updated.UsageCount != 1 {
		t.Fatalf("同一 run 中的重复引用只能计数一次: %d", updated.UsageCount)
	}
}

func TestWorkspaceMemoryMarkdownContainsSourceRolloutIDs(t *testing.T) {
	workspace, err := NewWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	rollout := Rollout{ID: "rollout-a", RolloutSlug: "long-memory", RawMemory: "详细结果", RolloutSummary: "摘要", CreatedAt: now}
	rollout.DirectHumanMessageIDs = []string{"msg-human"}
	rollout.HasDirectHuman = true
	item := MemoryItem{ID: "memory-a", Scope: ScopeBossPreference, Content: "老板偏好新架构", SourceRolloutIDs: []string{"rollout-a"}, DirectHumanMessageIDs: []string{"msg-human"}, UpdatedAt: now, CreatedAt: now}
	generationPath, err := workspace.StageGeneration("generation-a", []Rollout{rollout}, []MemoryItem{item}, "- 新架构")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(generationPath, "MEMORY.md"))
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	if strings.Contains(content, "<!-- memory-item:") || !strings.Contains(content, "# Task Group: memory-a") || !strings.Contains(content, "rollout_summaries/rollout-a.md") {
		t.Fatalf("MEMORY.md 缺少来源关系: %s", content)
	}
}
