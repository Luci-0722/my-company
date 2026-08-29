package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

func TestBuiltinsIncludePythonToolNames(t *testing.T) {
	registry := NewStaticRegistry(Builtins()...)
	for _, name := range []string{"recruit_employee", "list_positions", "list_employees", "read_employee", "send_message", "read", "write", "edit", "glob", "grep", "bash"} {
		if _, ok := registry.Get(name); !ok {
			t.Fatalf("expected builtin tool %q", name)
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

func TestReadToolOnlyAllowsExplicitReferencedPathOutsideWorkspace(t *testing.T) {
	ctx := context.Background()
	workspace := t.TempDir()
	external := t.TempDir()
	referencedPath := filepath.Join(external, "授权文件.txt")
	siblingPath := filepath.Join(external, "未授权文件.txt")
	writeTestFile(t, external, "授权文件.txt", "allowed\n")
	writeTestFile(t, external, "未授权文件.txt", "blocked\n")
	memory := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := domain.Conversation{ID: "conv-read-reference", WorkspacePath: workspace, CreatedAt: now, UpdatedAt: now}
	if err := memory.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	message := domain.Message{
		ID: "msg-file-reference", ConversationID: conversation.ID, Role: domain.RoleUser, CreatedAt: now,
		Content: []domain.ContentBlock{{Type: domain.ContentLocalFilePath, FilePath: referencedPath, FileName: filepath.Base(referencedPath)}},
	}
	if err := memory.AddMessage(ctx, message); err != nil {
		t.Fatal(err)
	}
	execution := Execution{WorkspacePath: workspace, Conversation: conversation, Store: memory, ToolPermissionMode: "default"}
	execution.Call = domain.ToolCall{ID: "read-allowed", Name: "read", Arguments: map[string]any{"file_path": referencedPath}}
	result, err := (ReadTool{}).Execute(ctx, execution)
	if err != nil || !strings.Contains(result.Content, "allowed") {
		t.Fatalf("result=%#v err=%v", result, err)
	}
	execution.Call = domain.ToolCall{ID: "read-blocked", Name: "read", Arguments: map[string]any{"file_path": siblingPath}}
	if _, err := (ReadTool{}).Execute(ctx, execution); err == nil || !strings.Contains(err.Error(), "不是当前会话明确附带") {
		t.Fatalf("err=%v", err)
	}
}

func TestWriteToolAllowsExplicitAdditionalWorkspaceRoot(t *testing.T) {
	primary := t.TempDir()
	additional := t.TempDir()
	target := filepath.Join(additional, "generated", "result.txt")
	execution := Execution{
		WorkspacePath:      primary,
		WorkspaceRoots:     []string{additional},
		ToolPermissionMode: "default",
		Call: domain.ToolCall{
			ID:   "write-additional-root",
			Name: "write",
			Arguments: map[string]any{
				"file_path": target,
				"content":   "跨项目写入",
			},
		},
	}

	if _, err := (WriteTool{}).Execute(context.Background(), execution); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "跨项目写入" {
		t.Fatalf("content = %q", data)
	}
}

func TestFullAccessFileToolsCanOperateOutsideWorkspace(t *testing.T) {
	workspace := t.TempDir()
	external := t.TempDir()
	sourcePath := filepath.Join(external, "source.txt")
	writeTestFile(t, external, "source.txt", "hello outside\n")
	relativeSource, err := filepath.Rel(workspace, sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	baseExecution := Execution{WorkspacePath: workspace, ToolPermissionMode: ToolPermissionFullAccess}

	readExecution := baseExecution
	readExecution.Call = domain.ToolCall{ID: "read-outside", Name: "read", Arguments: map[string]any{"file_path": relativeSource}}
	readResult, err := (ReadTool{}).Execute(context.Background(), readExecution)
	if err != nil || !strings.Contains(readResult.Content, "hello outside") {
		t.Fatalf("read result=%#v err=%v", readResult, err)
	}
	readDirectoryExecution := baseExecution
	readDirectoryExecution.Call = domain.ToolCall{ID: "read-outside-directory", Name: "read", Arguments: map[string]any{"file_path": external}}
	directoryResult, err := (ReadTool{}).Execute(context.Background(), readDirectoryExecution)
	if err != nil || !strings.Contains(directoryResult.Content, filepath.ToSlash(sourcePath)) {
		t.Fatalf("read directory result=%#v err=%v", directoryResult, err)
	}

	writtenPath := filepath.Join(external, "nested", "written.txt")
	writeExecution := baseExecution
	writeExecution.Call = domain.ToolCall{ID: "write-outside", Name: "write", Arguments: map[string]any{"file_path": writtenPath, "content": "before"}}
	if _, err := (WriteTool{}).Execute(context.Background(), writeExecution); err != nil {
		t.Fatal(err)
	}

	editExecution := baseExecution
	editExecution.Call = domain.ToolCall{ID: "edit-outside", Name: "edit", Arguments: map[string]any{
		"file_path": writtenPath, "old_string": "before", "new_string": "after", "match_mode": "exact",
	}}
	if result, err := (EditTool{}).Execute(context.Background(), editExecution); err != nil || result.IsError {
		t.Fatalf("edit result=%#v err=%v", result, err)
	}
	if data, err := os.ReadFile(writtenPath); err != nil || string(data) != "after" {
		t.Fatalf("written data=%q err=%v", data, err)
	}

	grepExecution := baseExecution
	grepExecution.Call = domain.ToolCall{ID: "grep-outside", Name: "grep", Arguments: map[string]any{
		"pattern": "hello outside", "path": external, "file_glob": "*.txt", "output_mode": "content",
	}}
	grepResult, err := (GrepTool{}).Execute(context.Background(), grepExecution)
	if err != nil || !strings.Contains(grepResult.Content, "source.txt") {
		t.Fatalf("grep result=%#v err=%v", grepResult, err)
	}

	globExecution := baseExecution
	globExecution.Call = domain.ToolCall{ID: "glob-outside", Name: "glob", Arguments: map[string]any{"path": external, "pattern": "**/*.txt"}}
	globResult, err := (GlobTool{}).Execute(context.Background(), globExecution)
	if err != nil || !strings.Contains(globResult.Content, filepath.ToSlash(writtenPath)) {
		t.Fatalf("glob result=%#v err=%v", globResult, err)
	}
}

func TestRestrictedFileToolsRejectOutsideWorkspace(t *testing.T) {
	workspace := t.TempDir()
	external := t.TempDir()
	target := filepath.Join(external, "outside.txt")
	writeTestFile(t, external, "outside.txt", "outside\n")
	baseExecution := Execution{WorkspacePath: workspace, ToolPermissionMode: "default"}

	toolCalls := []struct {
		name string
		call domain.ToolCall
		run  func(Execution) error
	}{
		{name: "read", call: domain.ToolCall{ID: "read-restricted", Name: "read", Arguments: map[string]any{"file_path": target}}, run: func(exec Execution) error {
			_, err := (ReadTool{}).Execute(context.Background(), exec)
			return err
		}},
		{name: "write", call: domain.ToolCall{ID: "write-restricted", Name: "write", Arguments: map[string]any{"file_path": target, "content": "changed"}}, run: func(exec Execution) error {
			_, err := (WriteTool{}).Execute(context.Background(), exec)
			return err
		}},
		{name: "edit", call: domain.ToolCall{ID: "edit-restricted", Name: "edit", Arguments: map[string]any{"file_path": target, "old_string": "outside", "new_string": "changed"}}, run: func(exec Execution) error {
			_, err := (EditTool{}).Execute(context.Background(), exec)
			return err
		}},
		{name: "grep", call: domain.ToolCall{ID: "grep-restricted", Name: "grep", Arguments: map[string]any{"pattern": "outside", "path": external}}, run: func(exec Execution) error {
			_, err := (GrepTool{}).Execute(context.Background(), exec)
			return err
		}},
		{name: "glob", call: domain.ToolCall{ID: "glob-restricted", Name: "glob", Arguments: map[string]any{"pattern": "*.txt", "path": external}}, run: func(exec Execution) error {
			_, err := (GlobTool{}).Execute(context.Background(), exec)
			return err
		}},
	}
	for _, testCase := range toolCalls {
		t.Run(testCase.name, func(t *testing.T) {
			execution := baseExecution
			execution.Call = testCase.call
			if err := testCase.run(execution); err == nil || !strings.Contains(err.Error(), "授权") {
				t.Fatalf("err=%v, want authorized-root rejection", err)
			}
		})
	}
}

func TestReadToolDirectoryReturnsRecoverableListing(t *testing.T) {
	workspace := t.TempDir()
	writeTestFile(t, workspace, "memory/index.md", "# 索引\n")
	writeTestFile(t, workspace, "memory/current.md", "# 当前\n")
	writeTestFile(t, workspace, "memory/facts/user.md", "# 用户\n")

	result, err := ReadTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:        "call-read-dir",
			Name:      "read",
			Arguments: map[string]any{"file_path": "memory"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"这是目录，不是文件",
		"memory/current.md",
		"memory/index.md",
		"memory/facts/user.md",
	} {
		if !strings.Contains(result.Content, want) {
			t.Fatalf("directory listing missing %q:\n%s", want, result.Content)
		}
	}
}

func TestEditToolSpecOmitsLineNumber(t *testing.T) {
	properties, ok := EditTool{}.Spec().Parameters["properties"].(map[string]any)
	if !ok {
		t.Fatalf("edit tool properties = %#v", EditTool{}.Spec().Parameters["properties"])
	}
	if _, exists := properties["line_number"]; exists {
		t.Fatalf("edit tool should not expose line_number: %#v", properties)
	}
}

func TestReadToolNewEditBasicExactMatch(t *testing.T) {
	workspace := t.TempDir()
	writeTestFile(t, workspace, "app.txt", "hello world\nhello codex\n")

	result, err := EditTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-edit",
			Name: "edit",
			Arguments: map[string]any{
				"file_path":  "app.txt",
				"old_string": "hello world",
				"new_string": "hi world",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("expected edit success, got %q", result.Content)
	}
	content, err := os.ReadFile(filepath.Join(workspace, "app.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(content); got != "hi world\nhello codex\n" {
		t.Fatalf("unexpected content: %q", got)
	}
}

func TestEditToolTrailingWhitespaceMatch(t *testing.T) {
	workspace := t.TempDir()
	writeTestFile(t, workspace, "test.txt", "hello world\n")

	result, err := EditTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-edit",
			Name: "edit",
			Arguments: map[string]any{
				"file_path":  "test.txt",
				"old_string": "hello world ",
				"new_string": "hi world",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("expected L2 match success, got %q", result.Content)
	}
	if !strings.Contains(result.Content, "L2") {
		t.Fatalf("expected L2 match indicator, got %q", result.Content)
	}
}

func TestEditToolIndentInsensitiveMatch(t *testing.T) {
	workspace := t.TempDir()
	writeTestFile(t, workspace, "indent.txt", "\tprint(1)\n\tprint(2)\n")

	result, err := EditTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-edit",
			Name: "edit",
			Arguments: map[string]any{
				"file_path":  "indent.txt",
				"old_string": "    print(1)",
				"new_string": "    print(99)",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("expected L4 indent match success, got %q", result.Content)
	}
	if !strings.Contains(result.Content, "L4") {
		t.Fatalf("expected L4 match indicator, got %q", result.Content)
	}
	content, err := os.ReadFile(filepath.Join(workspace, "indent.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(content); got != "\tprint(99)\n\tprint(2)\n" {
		t.Fatalf("expected preserved tab indent, got %q", got)
	}
}

func TestEditToolL4MatchAtNonFirstLine(t *testing.T) {
	workspace := t.TempDir()
	writeTestFile(t, workspace, "nonfirst.txt", "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Println(1)\n\tfmt.Println(2)\n}\n")

	result, err := EditTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-edit",
			Name: "edit",
			Arguments: map[string]any{
				"file_path":  "nonfirst.txt",
				"old_string": "    fmt.Println(1)",
				"new_string": "    fmt.Println(99)",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("expected L4 match at non-first line, got %q", result.Content)
	}
	content, err := os.ReadFile(filepath.Join(workspace, "nonfirst.txt"))
	if err != nil {
		t.Fatal(err)
	}
	expected := "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Println(99)\n\tfmt.Println(2)\n}\n"
	if got := string(content); got != expected {
		t.Fatalf("expected %q, got %q", expected, got)
	}
}

func TestEditToolConsecutiveEditsDoNotDependOnLineNumbers(t *testing.T) {
	workspace := t.TempDir()
	writeTestFile(t, workspace, "app.go", "package app\n\nfunc first() {}\n\nfunc second() {}\n")

	first, err := EditTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-edit-first",
			Name: "edit",
			Arguments: map[string]any{
				"file_path":  "app.go",
				"old_string": "package app",
				"new_string": "// 由测试插入的说明\n// 用于改变后续内容的行号\npackage app",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.IsError {
		t.Fatalf("first edit failed: %q", first.Content)
	}

	second, err := EditTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-edit-second",
			Name: "edit",
			Arguments: map[string]any{
				"file_path":  "app.go",
				"old_string": "func second() {}",
				"new_string": "func second() {\n\tprintln(\"ok\")\n}",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.IsError {
		t.Fatalf("second edit failed after earlier line shift: %q", second.Content)
	}
	content, err := os.ReadFile(filepath.Join(workspace, "app.go"))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(content); !strings.Contains(got, "// 用于改变后续内容的行号\npackage app") || !strings.Contains(got, "func second() {\n\tprintln(\"ok\")\n}") {
		t.Fatalf("unexpected content after consecutive edits: %q", got)
	}
}

func TestEditToolReplaceAll(t *testing.T) {
	workspace := t.TempDir()
	writeTestFile(t, workspace, "rep.txt", "x = 1\ny = 2\nx = 1\n")

	result, err := EditTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-edit",
			Name: "edit",
			Arguments: map[string]any{
				"file_path":   "rep.txt",
				"old_string":  "x = 1",
				"new_string":  "x = 99",
				"replace_all": true,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("expected replace_all success, got %q", result.Content)
	}
	content, err := os.ReadFile(filepath.Join(workspace, "rep.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(content); got != "x = 99\ny = 2\nx = 99\n" {
		t.Fatalf("expected both occurrences replaced, got %q", got)
	}
}

func TestEditToolMultipleMatchesNoLineNumberError(t *testing.T) {
	workspace := t.TempDir()
	writeTestFile(t, workspace, "multi.txt", "x = 1\nx = 1\nx = 1\n")

	result, err := EditTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-edit",
			Name: "edit",
			Arguments: map[string]any{
				"file_path":  "multi.txt",
				"old_string": "x = 1",
				"new_string": "x = 99",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError {
		t.Fatalf("expected multiple match error, got %q", result.Content)
	}
	if !strings.Contains(result.Content, "3 处匹配") {
		t.Fatalf("expected '3 处匹配' in error, got %q", result.Content)
	}
}

func TestEditToolBinaryFileRejected(t *testing.T) {
	workspace := t.TempDir()
	binaryContent := []byte{0x00, 0x01, 0x02}
	if err := os.WriteFile(filepath.Join(workspace, "binary.bin"), binaryContent, 0644); err != nil {
		t.Fatal(err)
	}

	result, err := EditTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-edit",
			Name: "edit",
			Arguments: map[string]any{
				"file_path":  "binary.bin",
				"old_string": "abc",
				"new_string": "xyz",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError {
		t.Fatalf("expected binary file rejection, got %q", result.Content)
	}
	if !strings.Contains(result.Content, "二进制") {
		t.Fatalf("expected binary file error, got %q", result.Content)
	}
}

func TestEditToolFileNotFound(t *testing.T) {
	workspace := t.TempDir()
	result, err := EditTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-edit",
			Name: "edit",
			Arguments: map[string]any{
				"file_path":  "nonexist.txt",
				"old_string": "abc",
				"new_string": "xyz",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError {
		t.Fatalf("expected file not found error, got %q", result.Content)
	}
}

func TestEditToolEmptyOldStringError(t *testing.T) {
	workspace := t.TempDir()
	writeTestFile(t, workspace, "test.txt", "content\n")
	result, err := EditTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-edit",
			Name: "edit",
			Arguments: map[string]any{
				"file_path":  "test.txt",
				"old_string": "",
				"new_string": "new",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError {
		t.Fatalf("expected empty old_string error, got %q", result.Content)
	}
}

func TestEditToolReplaceAllDisabledOnL3Plus(t *testing.T) {
	workspace := t.TempDir()
	writeTestFile(t, workspace, "test.txt", "print(1)\nprint(1)\n")

	// Use unicode curly quotes in old_string to force L3
	oldStr := "print(" + "\u201c" + "1" + "\u201d" + ")"
	result, err := EditTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-edit",
			Name: "edit",
			Arguments: map[string]any{
				"file_path":   "test.txt",
				"old_string":  oldStr,
				"new_string":  "print(99)",
				"replace_all": true,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError {
		t.Fatalf("expected replace_all on L3 disabled error, got %q", result.Content)
	}
}

func TestEditToolDeleteByEmptyNewString(t *testing.T) {
	workspace := t.TempDir()
	writeTestFile(t, workspace, "del.txt", "a\nb\nc\n")

	result, err := EditTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-edit-delete",
			Name: "edit",
			Arguments: map[string]any{
				"file_path":  "del.txt",
				"old_string": "b",
				"new_string": "",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("expected delete success, got %q", result.Content)
	}
	content, err := os.ReadFile(filepath.Join(workspace, "del.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(content); got != "a\n\nc\n" {
		t.Fatalf("expected a\\n\\nc\\n, got %q", got)
	}
}

func TestEditToolMultiLineEdit(t *testing.T) {
	workspace := t.TempDir()
	writeTestFile(t, workspace, "multi.txt", "a\nb\nc\nd\ne\n")

	result, err := EditTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-edit-multi",
			Name: "edit",
			Arguments: map[string]any{
				"file_path":  "multi.txt",
				"old_string": "b\nc\nd",
				"new_string": "x\ny\nz",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("expected multi-line edit success, got %q", result.Content)
	}
	content, err := os.ReadFile(filepath.Join(workspace, "multi.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(content); got != "a\nx\ny\nz\ne\n" {
		t.Fatalf("expected a\\nx\\ny\\nz\\ne\\n, got %q", got)
	}
}

func TestEditToolExactModeNoDowngradeOnWhitespace(t *testing.T) {
	workspace := t.TempDir()
	writeTestFile(t, workspace, "test.txt", "hello world\n")

	result, err := EditTool{}.Execute(context.Background(), Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:   "call-edit",
			Name: "edit",
			Arguments: map[string]any{
				"file_path":  "test.txt",
				"old_string": "hello world ",
				"new_string": "hi world",
				"match_mode": "exact",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError {
		t.Fatalf("expected exact mode error on whitespace mismatch, got %q", result.Content)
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
