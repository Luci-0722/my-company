package longmemory

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"nocode_go/internal/domain"
	"nocode_go/internal/tools"
)

type phase2Tool struct {
	inner tools.Tool
	write bool
}

func (tool phase2Tool) Spec() tools.Spec { return tool.inner.Spec() }

func (tool phase2Tool) Execute(ctx context.Context, exec tools.Execution) (domain.ToolResult, error) {
	if tool.write {
		requested, _ := exec.Call.Arguments["file_path"].(string)
		if !phase2WritablePath(requested) {
			return domain.ToolResult{}, fmt.Errorf("Phase 2 只允许修改 MEMORY.md、memory_summary.md 和 skills/**")
		}
	}
	return tool.inner.Execute(ctx, exec)
}

func phase2WritablePath(requested string) bool {
	requested = filepath.ToSlash(filepath.Clean(strings.TrimSpace(requested)))
	if requested == "." || filepath.IsAbs(requested) || requested == ".." || strings.HasPrefix(requested, "../") {
		return false
	}
	return requested == "MEMORY.md" || requested == "memory_summary.md" || strings.HasPrefix(requested, "skills/")
}

func phase2Tools() []tools.Tool {
	return []tools.Tool{
		phase2Tool{inner: tools.ReadTool{}},
		phase2Tool{inner: tools.GlobTool{}},
		phase2Tool{inner: tools.GrepTool{}},
		phase2Tool{inner: tools.WriteTool{}, write: true},
		phase2Tool{inner: tools.EditTool{}, write: true},
	}
}

var _ tools.Tool = phase2Tool{}
