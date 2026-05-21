package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nocode_go/internal/domain"
)

func TestBuiltinsIncludePythonToolNames(t *testing.T) {
	registry := NewStaticRegistry(Builtins()...)
	for _, name := range []string{"read", "write", "edit", "glob", "grep", "bash", "read_file", "write_file", "shell"} {
		if _, ok := registry.Get(name); !ok {
			t.Fatalf("expected builtin tool %q", name)
		}
	}
}

func TestReadToolReturnsNumberedRange(t *testing.T) {
	workspace := t.TempDir()
	writeTestFile(t, workspace, "notes.txt", "alpha\nbeta\ngamma\n")

	result, err := ReadTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-read",
			Name: "read",
			Arguments: map[string]any{
				"file_path": "notes.txt",
				"offset":    float64(2),
				"limit":     float64(1),
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "2\tbeta") {
		t.Fatalf("expected numbered beta line, got %q", result.Content)
	}
	if !strings.Contains(result.Content, "显示第 2-2 行") {
		t.Fatalf("expected range suffix, got %q", result.Content)
	}
}

func TestWriteAndEditToolsModifyWorkspaceFiles(t *testing.T) {
	workspace := t.TempDir()
	_, err := WriteTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:        "call-write",
			Name:      "write",
			Arguments: map[string]any{"file_path": "src/app.txt", "content": "hello world\nhello codex\n"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := EditTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-edit",
			Name: "edit",
			Arguments: map[string]any{
				"file_path": "src/app.txt",
				"old_text":  "hello",
				"new_text":  "hi",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError {
		t.Fatalf("expected ambiguous edit to be marked error")
	}

	result, err = EditTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-edit-all",
			Name: "edit",
			Arguments: map[string]any{
				"file_path":   "src/app.txt",
				"old_text":    "hello",
				"new_text":    "hi",
				"replace_all": true,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("expected edit success, got %q", result.Content)
	}
	content, err := os.ReadFile(filepath.Join(workspace, "src/app.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(content); got != "hi world\nhi codex\n" {
		t.Fatalf("unexpected content: %q", got)
	}
}

func TestGlobAndGrepSearchWorkspace(t *testing.T) {
	workspace := t.TempDir()
	writeTestFile(t, workspace, "src/app.go", "package main\nfunc main() {}\n")
	writeTestFile(t, workspace, "README.md", "hello\n")

	globResult, err := GlobTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call:          domain.ToolCall{ID: "call-glob", Name: "glob", Arguments: map[string]any{"pattern": "**/*.go"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(globResult.Content, "src/app.go") {
		t.Fatalf("expected glob result to include src/app.go, got %q", globResult.Content)
	}

	grepResult, err := GrepTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-grep",
			Name: "grep",
			Arguments: map[string]any{
				"pattern":     "func main",
				"file_glob":   "*.go",
				"output_mode": "content",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(grepResult.Content, "src/app.go:2: func main() {}") {
		t.Fatalf("expected grep match, got %q", grepResult.Content)
	}
}

func TestListDirSupportsRecursiveAndLimit(t *testing.T) {
	workspace := t.TempDir()
	writeTestFile(t, workspace, "src/app.go", "package main\n")
	writeTestFile(t, workspace, "src/nested/lib.go", "package nested\n")

	result, err := ListDirTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-list",
			Name: "list_dir",
			Arguments: map[string]any{
				"path":        ".",
				"recursive":   true,
				"max_entries": float64(2),
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "src/") {
		t.Fatalf("expected recursive listing to include src directory, got %q", result.Content)
	}
	if !strings.Contains(result.Content, "结果已截断") {
		t.Fatalf("expected limit suffix, got %q", result.Content)
	}
}

func writeTestFile(t *testing.T, workspace string, rel string, content string) {
	t.Helper()
	path := filepath.Join(workspace, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}
