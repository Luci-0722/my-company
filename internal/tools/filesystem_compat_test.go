package tools

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
)

func TestBuiltinsIncludePythonToolNames(t *testing.T) {
	registry := NewStaticRegistry(Builtins()...)
	for _, name := range []string{"invite_agent", "list_agent_types", "list_agent_invited", "send_message_to_agent", "read_agent_message", "read", "write", "edit", "glob", "grep", "bash"} {
		if _, ok := registry.Get(name); !ok {
			t.Fatalf("expected builtin tool %q", name)
		}
	}
	for _, name := range []string{"read_file", "write_file", "shell"} {
		if _, ok := registry.Get(name); ok {
			t.Fatalf("unexpected legacy builtin tool %q", name)
		}
	}
}

func TestBashToolDoesNotWaitForBackgroundChildStdout(t *testing.T) {
	workspace := t.TempDir()
	started := time.Now()

	result, err := BashTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:        "call-bash",
			Name:      "bash",
			Arguments: map[string]any{"command": "sleep 5 & echo done", "timeout": 1},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(started); elapsed > 3*time.Second {
		t.Fatalf("bash tool waited for background child stdout, elapsed=%s result=%q", elapsed, result.Content)
	}
	if !strings.Contains(result.Content, "done") {
		t.Fatalf("expected command output, got %q", result.Content)
	}
}

func TestBashToolStoresLargeOutputInTempFile(t *testing.T) {
	workspace := t.TempDir()
	result, err := (BashTool{}).Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:        "call-bash-large",
			Name:      "bash",
			Arguments: map[string]any{"command": "yes large-output | head -n 10000", "timeout": 10},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "完整输出已保存到:") || !strings.Contains(result.Content, "[输出结尾]") {
		t.Fatalf("expected temp file notice, got %q", result.Content)
	}
	path := strings.TrimSpace(result.Content[strings.Index(result.Content, "完整输出已保存到:")+len("完整输出已保存到:"):])
	if newline := strings.IndexByte(path, '\n'); newline >= 0 {
		path = strings.TrimSpace(path[:newline])
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read temp output: %v", err)
	}
	if len(data) <= readToolOutputLimit {
		t.Fatalf("temp output too small: %d", len(data))
	}
}

func TestBashToolLargeOutputShowsHeadAndTail(t *testing.T) {
	workspace := t.TempDir()
	result, err := (BashTool{}).Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:        "call-bash-head-tail",
			Name:      "bash",
			Arguments: map[string]any{"command": "printf 'FIRST-LINE\\n'; yes middle-output | head -n 10000; printf 'LAST-LINE\\n'", "timeout": 10},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "FIRST-LINE") {
		t.Fatalf("expected head content, got %q", result.Content)
	}
	if !strings.Contains(result.Content, "LAST-LINE") {
		t.Fatalf("expected tail content, got %q", result.Content)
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
	if !strings.Contains(result.Content, "     2\tbeta") {
		t.Fatalf("expected numbered beta line, got %q", result.Content)
	}
	if strings.Contains(result.Content, "2:") {
		t.Fatalf("expected read output without line refs by default, got %q", result.Content)
	}
	if !strings.Contains(result.Content, "显示第 2-2 行") {
		t.Fatalf("expected range suffix, got %q", result.Content)
	}
}

func TestReadToolIncludesLineRefsWhenRequested(t *testing.T) {
	workspace := t.TempDir()
	writeTestFile(t, workspace, "notes.txt", "alpha\nbeta\n")

	result, err := ReadTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-read-refs",
			Name: "read",
			Arguments: map[string]any{
				"file_path":    "notes.txt",
				"include_refs": true,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`(?m)^     1:[0-9a-f]{4}\talpha$`).MatchString(result.Content) {
		t.Fatalf("expected line ref prefix, got %q", result.Content)
	}
}

func TestReadToolAllowsAbsolutePathOutsideWorkspace(t *testing.T) {
	workspace := t.TempDir()
	outside := t.TempDir()
	writeTestFile(t, outside, "notes.txt", "outside\n")

	result, err := (ReadTool{}).Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:        "call-read-outside",
			Name:      "read",
			Arguments: map[string]any{"file_path": filepath.Join(outside, "notes.txt")},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "\toutside") {
		t.Fatalf("expected outside file content, got %q", result.Content)
	}
}

func TestReadToolTruncationReportsNextOffset(t *testing.T) {
	workspace := t.TempDir()
	var builder strings.Builder
	for i := 1; i <= 300; i++ {
		builder.WriteString(strings.Repeat("x", 400))
		builder.WriteByte('\n')
	}
	writeTestFile(t, workspace, "large.txt", builder.String())

	result, err := ReadTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-read-large",
			Name: "read",
			Arguments: map[string]any{
				"file_path": "large.txt",
				"offset":    float64(1),
				"limit":     float64(300),
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "输出已截断") {
		t.Fatalf("expected truncation notice, got %q", result.Content)
	}
	if !strings.Contains(result.Content, "继续读取请设置 offset=") {
		t.Fatalf("expected next offset hint, got %q", result.Content)
	}
	if !strings.Contains(result.Content, "原请求第 1-300 行，共 300 行") {
		t.Fatalf("expected requested range metadata, got %q", result.Content)
	}
	if len(result.Content) > readToolOutputLimit+256 {
		t.Fatalf("result too large: %d", len(result.Content))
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

	// Read file to get line hashes
	readResult, err := ReadTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-read",
			Name: "read",
			Arguments: map[string]any{
				"file_path":    "src/app.txt",
				"include_refs": true,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Parse line 1 hash from read output: "     1:xxxx\thello world"
	readLines := strings.Split(readResult.Content, "\n")
	line1Parts := strings.SplitN(readLines[0], "\t", 2)
	refParts := strings.SplitN(line1Parts[0], ":", 2)
	hash1 := refParts[1]

	// Edit line 1 using line_ref
	result, err := EditTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-edit",
			Name: "edit",
			Arguments: map[string]any{
				"file_path": "src/app.txt",
				"line_ref":  "1:" + hash1,
				"new_text":  "hi world",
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
	if got := string(content); got != "hi world\nhello codex\n" {
		t.Fatalf("unexpected content: %q", got)
	}
}

func TestEditToolHashMismatchError(t *testing.T) {
	workspace := t.TempDir()
	_, err := WriteTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:        "call-write",
			Name:      "write",
			Arguments: map[string]any{"file_path": "test.txt", "content": "line one\n"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := EditTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-edit-bad",
			Name: "edit",
			Arguments: map[string]any{
				"file_path": "test.txt",
				"line_ref":  "1:0000",
				"new_text":  "changed",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError {
		t.Fatalf("expected hash mismatch error")
	}
	if !strings.Contains(result.Content, "哈希不匹配") {
		t.Fatalf("expected mismatch message, got %q", result.Content)
	}
}

func TestEditToolRangeRef(t *testing.T) {
	workspace := t.TempDir()
	writeTestFile(t, workspace, "multi.txt", "a\nb\nc\nd\ne\n")

	// Read to get hashes for lines 2-4
	readResult, err := ReadTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-read",
			Name: "read",
			Arguments: map[string]any{
				"file_path":    "multi.txt",
				"include_refs": true,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	readLines := strings.Split(readResult.Content, "\n")
	getHash := func(lineIdx int) string {
		parts := strings.SplitN(readLines[lineIdx], "\t", 2)
		refParts := strings.SplitN(parts[0], ":", 2)
		return refParts[1]
	}

	hash2 := getHash(1) // line 2 (0-indexed)
	hash4 := getHash(3) // line 4

	lineRef := "2:" + hash2 + "-4:" + hash4
	result, err := EditTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-edit-range",
			Name: "edit",
			Arguments: map[string]any{
				"file_path": "multi.txt",
				"line_ref":  lineRef,
				"new_text":  "x\ny\nz",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("expected range edit success, got %q", result.Content)
	}

	content, err := os.ReadFile(filepath.Join(workspace, "multi.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(content); got != "a\nx\ny\nz\ne\n" {
		t.Fatalf("unexpected content: %q", got)
	}
}

func TestEditToolDeleteLineWithEmptyNewText(t *testing.T) {
	workspace := t.TempDir()
	writeTestFile(t, workspace, "del.txt", "a\nb\nc\n")

	readResult, _ := ReadTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call:          domain.ToolCall{ID: "r1", Name: "read", Arguments: map[string]any{"file_path": "del.txt", "include_refs": true}},
	})
	readLines := strings.Split(readResult.Content, "\n")
	getHash := func(lineIdx int) string {
		parts := strings.SplitN(readLines[lineIdx], "\t", 2)
		refParts := strings.SplitN(parts[0], ":", 2)
		return refParts[1]
	}

	result, err := EditTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "e1",
			Name: "edit",
			Arguments: map[string]any{
				"file_path": "del.txt",
				"line_ref":  "2:" + getHash(1),
				"new_text":  "",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("expected success: %q", result.Content)
	}
	content, _ := os.ReadFile(filepath.Join(workspace, "del.txt"))
	if got := string(content); got != "a\nc\n" {
		t.Fatalf("expected a\\nc\\n, got %q", got)
	}
}

func TestEditToolDeleteRangeWithEmptyNewText(t *testing.T) {
	workspace := t.TempDir()
	writeTestFile(t, workspace, "delrange.txt", "a\nb\nc\nd\ne\n")

	readResult, _ := ReadTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call:          domain.ToolCall{ID: "r1", Name: "read", Arguments: map[string]any{"file_path": "delrange.txt", "include_refs": true}},
	})
	readLines := strings.Split(readResult.Content, "\n")
	getHash := func(lineIdx int) string {
		parts := strings.SplitN(readLines[lineIdx], "\t", 2)
		refParts := strings.SplitN(parts[0], ":", 2)
		return refParts[1]
	}

	result, err := EditTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "e1",
			Name: "edit",
			Arguments: map[string]any{
				"file_path": "delrange.txt",
				"line_ref":  "2:" + getHash(1) + "-4:" + getHash(3),
				"new_text":  "",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("expected success: %q", result.Content)
	}
	content, _ := os.ReadFile(filepath.Join(workspace, "delrange.txt"))
	if got := string(content); got != "a\ne\n" {
		t.Fatalf("expected a\\ne\\n, got %q", got)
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

	filesResult, err := GrepTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-grep-files",
			Name: "grep",
			Arguments: map[string]any{
				"pattern":     "package",
				"file_glob":   "*.go",
				"output_mode": "files_with_matches",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(filesResult.Content) != "src/app.go" {
		t.Fatalf("expected only matching go file, got %q", filesResult.Content)
	}

	countResult, err := GrepTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-grep-count",
			Name: "grep",
			Arguments: map[string]any{
				"pattern":     "main",
				"file_glob":   "*.go",
				"output_mode": "count",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(countResult.Content, "src/app.go:2") {
		t.Fatalf("expected count result, got %q", countResult.Content)
	}
}

func TestNormalizeRipgrepWindowsPaths(t *testing.T) {
	if got := normalizeRipgrepLine(`src\app.go:2:func main() {}`, grepOptions{OutputMode: "content"}); got != "src/app.go:2: func main() {}" {
		t.Fatalf("content line = %q", got)
	}
	if got := normalizeRipgrepLine(`src\app.go`, grepOptions{OutputMode: "files_with_matches"}); got != "src/app.go" {
		t.Fatalf("file line = %q", got)
	}
	if got := normalizeRipgrepLine(`src\app.go:2`, grepOptions{OutputMode: "count"}); got != "src/app.go:2" {
		t.Fatalf("count line = %q", got)
	}
	if got := normalizeRipgrepLine(`src\app.go-2-func main() {}`, grepOptions{OutputMode: "content", ContextLines: 1}); got != "src/app.go-2-func main() {}" {
		t.Fatalf("context line = %q", got)
	}
}

func TestGrepToolReportsMissingPathBeforeRipgrep(t *testing.T) {
	workspace := t.TempDir()
	result, err := (GrepTool{}).Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-grep-missing",
			Name: "grep",
			Arguments: map[string]any{
				"pattern": "needle",
				"path":    "missing",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "搜索路径不存在") {
		t.Fatalf("expected missing path message, got %q", result.Content)
	}
}

func TestGrepToolTreatsDashPrefixedPatternAsPattern(t *testing.T) {
	workspace := t.TempDir()
	writeTestFile(t, workspace, "web/src/styles.css", ":root {\n  --surface: #fff;\n}\n")

	result, err := (GrepTool{}).Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-grep-dash-pattern",
			Name: "grep",
			Arguments: map[string]any{
				"pattern":     "--surface|--canvas|--border|--text|theme|:root|body",
				"path":        "web/src",
				"file_glob":   "styles.css",
				"output_mode": "content",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "web/src/styles.css:2:  --surface: #fff;") {
		t.Fatalf("expected dash-prefixed pattern match, got %q", result.Content)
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
