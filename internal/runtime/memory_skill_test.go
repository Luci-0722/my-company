package runtime

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildMemorySkillDraftFromCandidate(t *testing.T) {
	content := `# 前端验证流程

类型：skill
状态：active
candidate_for_skill_creator: true

## 适用场景
- 修改 React 页面或 CSS 后。

## 操作规则
- 先运行 npm build。
- 再用浏览器验证关键交互和布局。

## 来源记忆
- [[facts/frontend-qa.md]]

## 证据
- [[raw:msg-frontend-qa]]
`
	draft, ok, err := BuildMemorySkillDraft("skills/frontend-qa-workflow.md", content)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected candidate to build draft")
	}
	if draft.Name != "frontend-qa-workflow" {
		t.Fatalf("draft name = %q", draft.Name)
	}
	for _, want := range []string{
		"name: frontend-qa-workflow",
		"description:",
		"## 操作流程",
		"先运行 npm build",
		"[[facts/frontend-qa.md]]",
		"[[raw:msg-frontend-qa]]",
	} {
		if !strings.Contains(draft.Content, want) {
			t.Fatalf("draft missing %q:\n%s", want, draft.Content)
		}
	}
}

func TestBuildMemorySkillDraftRequiresSourceFactOrEpisode(t *testing.T) {
	_, ok, err := BuildMemorySkillDraft("skills/vague.md", `# 空泛技能

candidate_for_skill_creator: true

## 操作规则
- 做得更好。

## 来源记忆
- [[topics/work.md]]
`)
	if err == nil {
		t.Fatal("expected missing source error")
	}
	if ok {
		t.Fatal("invalid candidate should not build draft")
	}
}

func TestExportMemorySkillDraftsWritesSkillFiles(t *testing.T) {
	workspace := t.TempDir()
	memoryPath := filepath.Join(workspace, "memory")
	outputRoot := filepath.Join(workspace, "draft-skills")
	writeRuntimeTestFile(t, filepath.Join(memoryPath, "skills", "frontend-qa-workflow.md"), `# 前端验证流程

candidate_for_skill_creator: true

## 适用场景
- 修改 React 页面或 CSS 后。

## 操作规则
- 先运行 npm build。

## 来源记忆
- [[facts/frontend-qa.md]]
`)
	drafts, err := ExportMemorySkillDrafts(context.Background(), memoryPath, outputRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(drafts) != 1 {
		t.Fatalf("drafts = %#v", drafts)
	}
	data, err := os.ReadFile(filepath.Join(outputRoot, "frontend-qa-workflow", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "name: frontend-qa-workflow") || !strings.Contains(string(data), "先运行 npm build") {
		t.Fatalf("skill file content:\n%s", string(data))
	}
}
