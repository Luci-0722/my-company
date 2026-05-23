package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nocode_go/internal/domain"
)

func BenchmarkReadLargeFileRange(b *testing.B) {
	workspace := b.TempDir()
	var builder strings.Builder
	for i := 0; i < 50000; i++ {
		builder.WriteString("line ")
		builder.WriteString(fmt.Sprint(i))
		builder.WriteString(" ")
		builder.WriteString(strings.Repeat("x", 80))
		builder.WriteByte('\n')
	}
	writeBenchmarkFile(b, workspace, "large.txt", builder.String())
	call := domain.ToolCall{
		ID:   "bench-read",
		Name: "read",
		Arguments: map[string]any{
			"file_path": "large.txt",
			"offset":    float64(25000),
			"limit":     float64(200),
		},
	}
	exec := Execution{WorkspacePath: workspace, Call: call}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := (ReadTool{}).Execute(context.Background(), exec); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBashLargeOutput(b *testing.B) {
	workspace := b.TempDir()
	call := domain.ToolCall{
		ID:   "bench-bash",
		Name: "bash",
		Arguments: map[string]any{
			"command": "yes benchmark-output | head -n 20000",
			"timeout": float64(10),
		},
	}
	exec := Execution{WorkspacePath: workspace, Call: call}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := (BashTool{}).Execute(context.Background(), exec); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGrepManyMatches(b *testing.B) {
	workspace := b.TempDir()
	var builder strings.Builder
	for i := 0; i < 20000; i++ {
		builder.WriteString("needle line ")
		builder.WriteString(fmt.Sprint(i))
		builder.WriteByte('\n')
	}
	writeBenchmarkFile(b, workspace, "src/data.txt", builder.String())
	call := domain.ToolCall{
		ID:   "bench-grep",
		Name: "grep",
		Arguments: map[string]any{
			"pattern":     "needle",
			"path":        ".",
			"file_glob":   "*.txt",
			"max_matches": float64(200),
		},
	}
	exec := Execution{WorkspacePath: workspace, Call: call}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := (GrepTool{}).Execute(context.Background(), exec); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGlobLargeTree(b *testing.B) {
	workspace := b.TempDir()
	for i := 0; i < 3000; i++ {
		ext := "txt"
		if i%3 == 0 {
			ext = "go"
		}
		writeBenchmarkFile(b, workspace, fmt.Sprintf("src/pkg%02d/file%04d.%s", i%50, i, ext), "package main\n")
	}
	call := domain.ToolCall{
		ID:        "bench-glob",
		Name:      "glob",
		Arguments: map[string]any{"pattern": "**/*.go"},
	}
	exec := Execution{WorkspacePath: workspace, Call: call}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := (GlobTool{}).Execute(context.Background(), exec); err != nil {
			b.Fatal(err)
		}
	}
}

func writeBenchmarkFile(b *testing.B, workspace string, name string, content string) {
	b.Helper()
	path := filepath.Join(workspace, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		b.Fatal(err)
	}
}
