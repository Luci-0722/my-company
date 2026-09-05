package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nocode_go/internal/domain"
)

func TestBashRejectsMalformedPermissionArgumentsBeforeExecution(t *testing.T) {
	tests := []struct {
		name      string
		requested any
		field     string
	}{
		{
			name: "真实调用中的数组包装",
			requested: []any{map[string]any{"filesystem": []any{map[string]any{
				"path": "/external/project", "access": "read", "recursive": true,
			}}}},
			field: "requested_permissions",
		},
		{name: "权限对象为空值", requested: nil, field: "requested_permissions"},
		{name: "文件权限不是数组", requested: map[string]any{"filesystem": map[string]any{"path": ".", "access": "read"}}, field: "requested_permissions.filesystem"},
		{name: "文件权限项不是对象", requested: map[string]any{"filesystem": []any{"."}}, field: "requested_permissions.filesystem[0]"},
		{name: "工作区内的递归字段类型错误", requested: map[string]any{"filesystem": []any{map[string]any{"path": ".", "access": "read", "recursive": "true"}}}, field: "requested_permissions.filesystem[0].recursive"},
		{name: "文件路径类型错误", requested: map[string]any{"filesystem": []any{map[string]any{"path": 1, "access": "read"}}}, field: "requested_permissions.filesystem[0].path"},
		{name: "读写类型错误", requested: map[string]any{"filesystem": []any{map[string]any{"path": ".", "access": "readwrite"}}}, field: "requested_permissions.filesystem[0].access"},
		{name: "网络权限不是数组", requested: map[string]any{"network": "example.com"}, field: "requested_permissions.network"},
		{name: "网络域名不是字符串", requested: map[string]any{"network": []any{true}}, field: "requested_permissions.network[0]"},
		{name: "权限对象包含未知字段", requested: map[string]any{"networks": []any{"example.com"}}, field: "requested_permissions.networks"},
		{name: "文件权限包含未知字段", requested: map[string]any{"filesystem": []any{map[string]any{"path": ".", "access": "read", "recusive": true}}}, field: "requested_permissions.filesystem[0].recusive"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			workspace := t.TempDir()
			_, err := (BashTool{}).Execute(t.Context(), Execution{
				WorkspacePath: workspace, ToolPermissionMode: ToolPermissionDefault,
				Call: domain.ToolCall{ID: "malformed-permission", Name: "bash", Arguments: map[string]any{
					"command": "printf executed > should-not-exist.txt", "requested_permissions": test.requested,
				}},
			})
			if _, statErr := os.Stat(filepath.Join(workspace, "should-not-exist.txt")); !os.IsNotExist(statErr) {
				t.Fatalf("参数不合法时命令仍然执行了: %v", statErr)
			}
			if err == nil || !strings.Contains(err.Error(), test.field) || !strings.Contains(err.Error(), "命令尚未执行") {
				t.Fatalf("应返回具体字段的参数错误，got %v", err)
			}
			if _, _, required := RequiredPermissions(err); required {
				t.Fatal("不合法的权限参数不能进入审批流程")
			}
		})
	}
}

func TestBashRejectsMalformedJustificationBeforeExecution(t *testing.T) {
	workspace := t.TempDir()
	_, err := (BashTool{}).Execute(t.Context(), Execution{
		WorkspacePath: workspace, ToolPermissionMode: ToolPermissionDefault,
		Call: domain.ToolCall{ID: "malformed-justification", Name: "bash", Arguments: map[string]any{
			"command": "printf executed > should-not-exist.txt", "justification": []any{"需要检查文件"},
		}},
	})
	if _, statErr := os.Stat(filepath.Join(workspace, "should-not-exist.txt")); !os.IsNotExist(statErr) {
		t.Fatalf("用途说明格式不合法时命令仍然执行了: %v", statErr)
	}
	if err == nil || !strings.Contains(err.Error(), "justification") || !strings.Contains(err.Error(), "命令尚未执行") {
		t.Fatalf("应返回用途说明的参数错误，got %v", err)
	}
}
