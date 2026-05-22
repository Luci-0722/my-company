package resources

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBuiltinAgentsAvailable(t *testing.T) {
	want := map[string]bool{
		"Explore":         false,
		"Plan":            false,
		"general-purpose": false,
		"verification":    false,
	}
	definitions, err := DiscoverAgentDefinitions(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, definition := range definitions {
		if _, ok := want[definition.ID]; ok {
			if definition.Source != "builtin" {
				t.Fatalf("%s source = %q", definition.ID, definition.Source)
			}
			want[definition.ID] = true
		}
	}
	for id, found := range want {
		if !found {
			t.Fatalf("expected builtin agent %q in %#v", id, definitions)
		}
	}
}

func TestFindAgentDefinitionCaseInsensitive(t *testing.T) {
	definition, ok := FindAgentDefinition(t.TempDir(), "explore")
	if !ok {
		t.Fatal("expected case-insensitive Explore lookup")
	}
	if definition.ID != "Explore" {
		t.Fatalf("definition.ID = %q", definition.ID)
	}
}

func TestBuiltinAgentsAvailableOutsideRepoWorkingDirectory(t *testing.T) {
	t.Setenv("NOCODE_BUILTIN_DIR", filepath.Join(t.TempDir(), "missing"))
	t.Chdir(t.TempDir())

	definition, ok := FindAgentDefinition(t.TempDir(), "Explore")
	if !ok {
		t.Fatal("expected embedded Explore definition")
	}
	if definition.Source != "builtin" {
		t.Fatalf("Source = %q, want builtin", definition.Source)
	}
}

func TestAgentDefinitionParsesToolRestrictions(t *testing.T) {
	workspace := t.TempDir()
	path := filepath.Join(workspace, ".nocode", "agents", "worker.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`---
name: Worker
description: 执行任务
when_not_to_use: 不适合规划任务
allowed_tools: [read, grep]
disallowedTools: [write, edit, delegate_code]
---
你是 Worker。
`), 0o644); err != nil {
		t.Fatal(err)
	}

	definition, ok := FindAgentDefinition(workspace, "Worker")
	if !ok {
		t.Fatal("expected Worker definition")
	}
	if definition.WhenNotToUse != "不适合规划任务" {
		t.Fatalf("WhenNotToUse = %q", definition.WhenNotToUse)
	}
	if got := definition.AllowedTools; len(got) != 2 || got[0] != "read" || got[1] != "grep" {
		t.Fatalf("AllowedTools = %#v", got)
	}
	if got := definition.DisallowedTools; len(got) != 3 || got[0] != "write" || got[1] != "edit" || got[2] != "delegate_code" {
		t.Fatalf("DisallowedTools = %#v", got)
	}
}
