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

type memorySearchTool struct{ manager *Manager }
type memoryReadTool struct{ manager *Manager }

// Tools 返回长期记忆系统工具；它们由 Extension API 按公司开关启用。
func (m *Manager) Tools() []tools.Tool {
	return []tools.Tool{memorySearchTool{manager: m}, memoryReadTool{manager: m}}
}

// ToolEnabled 只在长期记忆开启时暴露系统工具。
func (m *Manager) ToolEnabled(_ context.Context, request extensions.ToolRequest, name string) bool {
	return request.Settings.Company.LongMemory.Enabled && (name == MemorySearchToolName || name == MemoryReadToolName)
}

func (memorySearchTool) Spec() tools.Spec {
	return tools.Spec{
		Name:           MemorySearchToolName,
		Description:    "搜索当前项目长期记忆和全局老板偏好。搜索和读取不会增加使用次数；只有最终回答实际引用才会记账。",
		PermissionMode: tools.PermissionReadonly,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{"type": "string", "description": "要查找的主题、决定、偏好或关键词。"},
				"limit": map[string]any{"type": "integer", "minimum": 1, "maximum": 20, "description": "最多返回条数，默认 8。"},
			},
			"required": []string{"query"}, "additionalProperties": false,
		},
	}
}

func (tool memorySearchTool) Execute(ctx context.Context, exec tools.Execution) (domain.ToolResult, error) {
	query, _ := exec.Call.Arguments["query"].(string)
	limit := intArgument(exec.Call.Arguments["limit"])
	results, err := tool.manager.Search(ctx, exec.WorkspacePath, query, limit)
	if err != nil {
		return domain.ToolResult{}, err
	}
	type item struct {
		MemoryItemID     string   `json:"memory_item_id"`
		Scope            Scope    `json:"scope"`
		WorkspacePath    string   `json:"workspace_path,omitempty"`
		Content          string   `json:"content"`
		SourceRolloutIDs []string `json:"active_source_rollout_ids"`
		Score            int      `json:"score"`
	}
	payload := struct {
		Results []item `json:"results"`
		Notice  string `json:"notice"`
	}{Notice: "只有最终回答实际使用这些记忆时，才在回答末尾添加 <!--longmemory-rollouts: 对应 active_source_rollout_ids-->。"}
	for _, result := range results {
		payload.Results = append(payload.Results, item{
			MemoryItemID: result.Item.ID, Scope: result.Item.Scope, WorkspacePath: result.Item.WorkspacePath,
			Content: result.Item.Content, SourceRolloutIDs: result.Item.SourceRolloutIDs, Score: result.Score,
		})
	}
	data, _ := json.Marshal(payload)
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: string(data)}, nil
}

func (memoryReadTool) Spec() tools.Spec {
	return tools.Spec{
		Name:           MemoryReadToolName,
		Description:    "读取一条已整理长期记忆，或沿来源 rollout 查看 Phase 1 的 raw_memory 和本批次摘要。",
		PermissionMode: tools.PermissionReadonly,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"memory_item_id": map[string]any{"type": "string", "description": "memory_search 返回的记忆条目 ID。"},
				"rollout_id":     map[string]any{"type": "string", "description": "记忆条目的 active source rollout ID。"},
			},
			"additionalProperties": false,
		},
	}
}

func (tool memoryReadTool) Execute(ctx context.Context, exec tools.Execution) (domain.ToolResult, error) {
	itemID, _ := exec.Call.Arguments["memory_item_id"].(string)
	rolloutID, _ := exec.Call.Arguments["rollout_id"].(string)
	itemID = strings.TrimSpace(itemID)
	rolloutID = strings.TrimSpace(rolloutID)
	if itemID == "" && rolloutID == "" {
		return domain.ToolResult{}, fmt.Errorf("memory_item_id 和 rollout_id 至少填写一个")
	}
	if rolloutID != "" {
		accessible, err := tool.manager.store.AccessibleRolloutIDs(ctx, exec.WorkspacePath, []string{rolloutID})
		if err != nil {
			return domain.ToolResult{}, err
		}
		if len(accessible) == 0 {
			return domain.ToolResult{}, fmt.Errorf("该 rollout 不属于当前项目可访问记忆")
		}
		rollout, err := tool.manager.store.Rollout(ctx, rolloutID)
		if err != nil {
			return domain.ToolResult{}, err
		}
		if strings.TrimSpace(rollout.WorkspacePath) != strings.TrimSpace(exec.WorkspacePath) {
			return domain.ToolResult{}, fmt.Errorf("为避免跨项目暴露详细材料，只能在来源项目中读取 rollout raw_memory")
		}
		payload := map[string]any{
			"rollout_id": rollout.ID, "workspace_path": rollout.WorkspacePath,
			"rollout_summary": rollout.RolloutSummary, "raw_memory": rollout.RawMemory,
			"message_range": map[string]string{"from": rollout.FromMessageID, "through": rollout.ThroughMessageID},
			"notice":        "这是 Phase 1 详细提炼结果，不是原始聊天；需要核对原话时应继续回到对应 message 范围。",
		}
		data, _ := json.Marshal(payload)
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: string(data)}, nil
	}
	item, err := tool.manager.readMemoryItem(ctx, exec.WorkspacePath, itemID)
	if err != nil {
		return domain.ToolResult{}, err
	}
	data, _ := json.Marshal(map[string]any{
		"memory_item_id": item.ID, "scope": item.Scope, "workspace_path": item.WorkspacePath,
		"content": item.Content, "active_source_rollout_ids": item.SourceRolloutIDs,
		"superseded_rollout_ids": item.SupersededRolloutIDs,
	})
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: string(data)}, nil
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
var _ tools.Tool = memorySearchTool{}
var _ tools.Tool = memoryReadTool{}
