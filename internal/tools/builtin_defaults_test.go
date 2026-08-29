package tools

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"nocode_go/internal/toolcatalog"
)

func TestResolveWorkspacePathAllowsExplicitAdditionalRoot(t *testing.T) {
	primary := t.TempDir()
	additional := t.TempDir()
	target := filepath.Join(additional, "nested", "notes.txt")

	resolved, err := resolveWorkspacePath(primary, []string{additional}, target)
	if err != nil {
		t.Fatal(err)
	}
	want, err := canonicalWorkspaceTarget(target)
	if err != nil {
		t.Fatal(err)
	}
	if resolved != want {
		t.Fatalf("resolved path = %q, want %q", resolved, want)
	}
}

func TestResolveWorkspacePathRejectsParentTraversal(t *testing.T) {
	primary := t.TempDir()
	if _, err := resolveWorkspacePath(primary, nil, filepath.Join("..", "outside.txt")); err == nil {
		t.Fatal("expected parent traversal to be rejected")
	}
}

func TestResolveWorkspacePathRejectsSymlinkEscape(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 创建软链接通常需要额外权限")
	}
	primary := t.TempDir()
	outside := t.TempDir()
	link := filepath.Join(primary, "outside-link")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}

	if _, err := resolveWorkspacePath(primary, nil, filepath.Join(link, "new.txt")); err == nil {
		t.Fatal("expected symlink escape to be rejected")
	}
}

func TestCatalogToolsAreRegisteredBuiltins(t *testing.T) {
	registered := map[string]bool{}
	for _, tool := range Builtins() {
		registered[tool.Spec().Name] = true
	}
	for _, meta := range toolcatalog.Tools() {
		if !registered[meta.Name] {
			t.Fatalf("catalog tool %q is not registered in tools.Builtins()", meta.Name)
		}
	}
}

func TestLocalPerceptionToolsAreRegisteredBuiltins(t *testing.T) {
	registered := map[string]bool{}
	for _, tool := range Builtins() {
		registered[tool.Spec().Name] = true
	}
	for _, name := range []string{"capture_screen", "capture_camera"} {
		if !registered[name] {
			t.Fatalf("local perception tool %q is not registered in tools.Builtins()", name)
		}
	}
}

func TestTeamManagementToolsAreRegisteredBuiltins(t *testing.T) {
	registered := map[string]bool{}
	for _, tool := range Builtins() {
		registered[tool.Spec().Name] = true
	}
	for _, name := range []string{ListTeamTemplatesToolName, ListTeamsToolName, CreateTeamToolName, DeleteTeamToolName} {
		if !registered[name] {
			t.Fatalf("team management tool %q is not registered in tools.Builtins()", name)
		}
	}
}
