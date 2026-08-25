package longmemory

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"nocode_go/internal/domain"
	"nocode_go/internal/extensions"
	"nocode_go/internal/tools"
)

type memoryListTool struct{ manager *Manager }
type memorySearchTool struct{ manager *Manager }
type memoryReadTool struct{ manager *Manager }

func (m *Manager) Tools() []tools.Tool {
	return []tools.Tool{memoryListTool{manager: m}, memorySearchTool{manager: m}, memoryReadTool{manager: m}}
}

func (m *Manager) ToolEnabled(ctx context.Context, request extensions.ToolRequest, name string) bool {
	if !request.Settings.Company.LongMemory.Enabled || (name != MemoryListToolName && name != MemorySearchToolName && name != MemoryReadToolName) {
		return false
	}
	suspended, err := m.store.RecallSuspended(ctx)
	return err == nil && !suspended
}

func (memoryListTool) Spec() tools.Spec {
	return tools.Spec{
		Name: MemoryListToolName, Description: "列出全公司当前长期记忆 generation 中可读取的 Markdown 文件。",
		PermissionMode: tools.PermissionReadonly,
		Parameters:     map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false},
	}
}

func (tool memoryListTool) Execute(ctx context.Context, exec tools.Execution) (domain.ToolResult, error) {
	files, err := tool.manager.ListMemoryFiles(ctx)
	if err != nil {
		return domain.ToolResult{}, err
	}
	data, _ := json.Marshal(map[string]any{"files": files, "scope": "global"})
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: string(data)}, nil
}

func (memorySearchTool) Spec() tools.Spec {
	return tools.Spec{
		Name:           MemorySearchToolName,
		Description:    "搜索全公司共享的 MEMORY.md、rollout summaries 和记忆 Skill。搜索不会增加使用次数。",
		PermissionMode: tools.PermissionReadonly,
		Parameters: map[string]any{
			"type": "object", "properties": map[string]any{
				"query": map[string]any{"type": "string", "description": "主题、决定、偏好或关键词。"},
				"path":  map[string]any{"type": "string", "description": "可选的安全相对文件或目录路径。"},
				"limit": map[string]any{"type": "integer", "minimum": 1, "maximum": 20},
			}, "required": []string{"query"}, "additionalProperties": false,
		},
	}
}

func (tool memorySearchTool) Execute(ctx context.Context, exec tools.Execution) (domain.ToolResult, error) {
	query, _ := exec.Call.Arguments["query"].(string)
	path, _ := exec.Call.Arguments["path"].(string)
	matches, err := tool.manager.SearchMemoryFiles(ctx, query, path, intArgument(exec.Call.Arguments["limit"]))
	if err != nil {
		return domain.ToolResult{}, err
	}
	data, _ := json.Marshal(map[string]any{
		"matches": matches,
		"notice":  "只有最终回答实际使用详细记忆时才附加 memory_read 返回的隐藏引用；仅搜索到不计 usage_count。",
	})
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: string(data)}, nil
}

func (memoryReadTool) Spec() tools.Spec {
	return tools.Spec{
		Name:           MemoryReadToolName,
		Description:    "按安全相对路径和行范围读取全公司长期记忆文件，并返回可用于最终回答记账的 rollout 来源。",
		PermissionMode: tools.PermissionReadonly,
		Parameters: map[string]any{
			"type": "object", "properties": map[string]any{
				"path":       map[string]any{"type": "string", "description": "memory_list 或 memory_search 返回的相对路径。"},
				"line_start": map[string]any{"type": "integer", "minimum": 1},
				"line_end":   map[string]any{"type": "integer", "minimum": 1},
			}, "required": []string{"path"}, "additionalProperties": false,
		},
	}
}

func (tool memoryReadTool) Execute(ctx context.Context, exec tools.Execution) (domain.ToolResult, error) {
	path, _ := exec.Call.Arguments["path"].(string)
	content, err := tool.manager.ReadMemoryFile(ctx, path)
	if err != nil {
		return domain.ToolResult{}, err
	}
	lines := strings.Split(content, "\n")
	start, end := intArgument(exec.Call.Arguments["line_start"]), intArgument(exec.Call.Arguments["line_end"])
	if start <= 0 {
		start = 1
	}
	if end <= 0 || end > len(lines) {
		end = len(lines)
	}
	if end < start || end-start > 199 {
		return domain.ToolResult{}, fmt.Errorf("memory_read 每次最多读取 200 行，且 line_end 不能小于 line_start")
	}
	selected := strings.Join(lines[start-1:end], "\n")
	ids := sourceIDsForLine(path, content, start)
	data, _ := json.Marshal(map[string]any{
		"path": path, "line_start": start, "line_end": end, "content": selected,
		"source_rollout_ids": ids,
		"citation":           memoryCitation(path, start, end, ids),
	})
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: string(data)}, nil
}

func memoryCitation(path string, start, end int, ids []string) string {
	if len(ids) == 0 {
		return ""
	}
	return fmt.Sprintf("<oai-mem-citation>\n<citation_entries>\n%s:%d-%d|note=[used long memory]\n</citation_entries>\n<rollout_ids>\n%s\n</rollout_ids>\n</oai-mem-citation>", path, start, end, strings.Join(ids, "\n"))
}

func intArgument(value any) int {
	switch typed := value.(type) {
	case int:
		return typed
	case float64:
		return int(typed)
	case json.Number:
		value, _ := typed.Int64()
		return int(value)
	default:
		return 0
	}
}

var _ extensions.ToolContributor = (*Manager)(nil)
var _ tools.Tool = memoryListTool{}
var _ tools.Tool = memorySearchTool{}
var _ tools.Tool = memoryReadTool{}
