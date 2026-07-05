package tools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"nocode_go/internal/chairmantodo"
	"nocode_go/internal/domain"
)

// ChairmanTodoListTool 读取全局董事长待办列表。
type ChairmanTodoListTool struct{}

// ChairmanTodoCreateTool 创建全局董事长待办。
type ChairmanTodoCreateTool struct{}

// ChairmanTodoUpdateTool 更新全局董事长待办。
type ChairmanTodoUpdateTool struct{}

// ChairmanTodoArchiveTool 归档全局董事长待办。
type ChairmanTodoArchiveTool struct{}

func (ChairmanTodoListTool) Spec() Spec {
	return Spec{
		Name:           "chairman_todo_list",
		Description:    "读取全局董事长待办列表。默认不返回已归档待办，可按状态、优先级或负责人筛选。",
		PermissionMode: PermissionReadonly,
		Parameters: objectSchema(map[string]any{
			"status":               map[string]any{"type": "string", "description": "可选：pending、in_progress、blocked、completed、archived"},
			"priority":             map[string]any{"type": "string", "description": "可选：low、normal、high、urgent"},
			"assignee_employee_id": map[string]any{"type": "string", "description": "可选：负责人或处理人的员工工号"},
			"include_archived":     map[string]any{"type": "boolean", "description": "是否包含已归档待办"},
		}, nil),
	}
}

func (ChairmanTodoListTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ToolResult{}, err
	}
	includeArchived, _ := boolArgAny(exec.Call.Arguments, "include_archived", "includeArchived")
	todos, err := chairmantodo.Service{Store: exec.Store}.List(ctx, domain.ChairmanTodoFilter{
		Status:             domain.ChairmanTodoStatus(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "status"))),
		Priority:           domain.ChairmanTodoPriority(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "priority"))),
		AssigneeEmployeeID: domain.ID(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "assignee_employee_id", "assigneeEmployeeId"))),
		IncludeArchived:    includeArchived,
	})
	if err != nil {
		return chairmanTodoToolResult(exec, err.Error(), true), nil
	}
	return chairmanTodoToolResult(exec, renderChairmanTodos(todos), false), nil
}

func (ChairmanTodoCreateTool) Spec() Spec {
	return Spec{
		Name:           "chairman_todo_create",
		Description:    "创建一条全局董事长待办，用于记录需要董事长确认、跟进或拍板的事项。",
		PermissionMode: PermissionNone,
		Parameters: objectSchema(map[string]any{
			"title":                   map[string]any{"type": "string", "description": "待办标题，必填"},
			"detail":                  map[string]any{"type": "string", "description": "待办详情"},
			"status":                  map[string]any{"type": "string", "description": "pending、in_progress、blocked、completed 或 archived"},
			"priority":                map[string]any{"type": "string", "description": "low、normal、high 或 urgent"},
			"assignee_employee_id":    map[string]any{"type": "string", "description": "负责人或处理人的员工工号"},
			"related_conversation_id": map[string]any{"type": "string", "description": "关联会话 ID"},
			"related_employee_id":     map[string]any{"type": "string", "description": "关联员工工号"},
			"tags":                    map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "标签列表"},
			"due_at":                  map[string]any{"type": "string", "description": "截止时间，RFC3339 格式，例如 2026-07-02T18:00:00+08:00"},
		}, []string{"title"}),
	}
}

func (ChairmanTodoCreateTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ToolResult{}, err
	}
	dueAt, err := chairmanTodoDueAt(exec.Call.Arguments)
	if err != nil {
		return chairmanTodoToolResult(exec, err.Error(), true), nil
	}
	todo, err := chairmantodo.Service{Store: exec.Store}.Create(ctx, chairmantodo.CreateInput{
		Title:                 stringArgAny(exec.Call.Arguments, "title"),
		Detail:                stringArgAny(exec.Call.Arguments, "detail"),
		Status:                domain.ChairmanTodoStatus(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "status"))),
		Priority:              domain.ChairmanTodoPriority(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "priority"))),
		AssigneeEmployeeID:    domain.ID(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "assignee_employee_id", "assigneeEmployeeId"))),
		RelatedConversationID: domain.ID(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "related_conversation_id", "relatedConversationId"))),
		RelatedEmployeeID:     domain.ID(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "related_employee_id", "relatedEmployeeId"))),
		Tags:                  chairmanTodoTags(exec.Call.Arguments["tags"]),
		Source:                domain.ChairmanTodoSourceTool,
		SourceAgentID:         domain.ID(exec.AgentConfig.ID),
		SourceEmployeeID:      domain.ID(exec.AgentConfig.ID),
		DueAt:                 dueAt,
	})
	if err != nil {
		return chairmanTodoToolResult(exec, err.Error(), true), nil
	}
	return chairmanTodoToolResult(exec, fmt.Sprintf("已加入董事长待办：%s（ID: %s）", todo.Title, todo.ID), false), nil
}

func (ChairmanTodoUpdateTool) Spec() Spec {
	return Spec{
		Name:           "chairman_todo_update",
		Description:    "更新一条全局董事长待办的标题、详情、状态、优先级、负责人、关联信息、标签或截止时间。",
		PermissionMode: PermissionNone,
		Parameters: objectSchema(map[string]any{
			"id":                      map[string]any{"type": "string", "description": "待办 ID，必填"},
			"title":                   map[string]any{"type": "string", "description": "待办标题"},
			"detail":                  map[string]any{"type": "string", "description": "待办详情"},
			"status":                  map[string]any{"type": "string", "description": "pending、in_progress、blocked、completed 或 archived"},
			"priority":                map[string]any{"type": "string", "description": "low、normal、high 或 urgent"},
			"assignee_employee_id":    map[string]any{"type": "string", "description": "负责人或处理人的员工工号"},
			"related_conversation_id": map[string]any{"type": "string", "description": "关联会话 ID"},
			"related_employee_id":     map[string]any{"type": "string", "description": "关联员工工号"},
			"tags":                    map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "标签列表"},
			"due_at":                  map[string]any{"type": "string", "description": "截止时间，RFC3339 格式"},
		}, []string{"id"}),
	}
}

func (ChairmanTodoUpdateTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ToolResult{}, err
	}
	id := domain.ID(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "id")))
	if id == "" {
		return chairmanTodoToolResult(exec, "缺少待办 ID", true), nil
	}
	input, err := chairmanTodoUpdateInput(exec.Call.Arguments)
	if err != nil {
		return chairmanTodoToolResult(exec, err.Error(), true), nil
	}
	todo, err := chairmantodo.Service{Store: exec.Store}.Update(ctx, id, input)
	if err != nil {
		return chairmanTodoToolResult(exec, err.Error(), true), nil
	}
	return chairmanTodoToolResult(exec, fmt.Sprintf("已更新董事长待办：%s（%s）", todo.Title, todo.Status), false), nil
}

func (ChairmanTodoArchiveTool) Spec() Spec {
	return Spec{
		Name:           "chairman_todo_archive",
		Description:    "归档一条全局董事长待办。归档后默认列表不会再显示它。",
		PermissionMode: PermissionNone,
		Parameters: objectSchema(map[string]any{
			"id": map[string]any{"type": "string", "description": "待办 ID，必填"},
		}, []string{"id"}),
	}
}

func (ChairmanTodoArchiveTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ToolResult{}, err
	}
	id := domain.ID(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "id")))
	if id == "" {
		return chairmanTodoToolResult(exec, "缺少待办 ID", true), nil
	}
	todo, err := chairmantodo.Service{Store: exec.Store}.Archive(ctx, id)
	if err != nil {
		return chairmanTodoToolResult(exec, err.Error(), true), nil
	}
	return chairmanTodoToolResult(exec, fmt.Sprintf("已归档董事长待办：%s", todo.Title), false), nil
}

func chairmanTodoToolResult(exec Execution, content string, isError bool) domain.ToolResult {
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: content, IsError: isError}
}

func chairmanTodoDueAt(args map[string]any) (*time.Time, error) {
	raw := strings.TrimSpace(stringArgAny(args, "due_at", "dueAt"))
	if raw == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, fmt.Errorf("due_at 格式无效，需要 RFC3339，例如 2026-07-02T18:00:00+08:00")
	}
	parsed = parsed.UTC()
	return &parsed, nil
}

func chairmanTodoTags(raw any) []string {
	switch typed := raw.(type) {
	case []string:
		return typed
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			out = append(out, fmt.Sprint(item))
		}
		return out
	case string:
		if strings.TrimSpace(typed) == "" {
			return nil
		}
		return strings.Split(typed, ",")
	default:
		return nil
	}
}

func chairmanTodoUpdateInput(args map[string]any) (chairmantodo.UpdateInput, error) {
	var input chairmantodo.UpdateInput
	if value, ok := stringPointerArg(args, "title"); ok {
		input.Title = value
	}
	if value, ok := stringPointerArg(args, "detail"); ok {
		input.Detail = value
	}
	if value, ok := stringPointerArg(args, "status"); ok {
		status := domain.ChairmanTodoStatus(strings.TrimSpace(*value))
		input.Status = &status
	}
	if value, ok := stringPointerArg(args, "priority"); ok {
		priority := domain.ChairmanTodoPriority(strings.TrimSpace(*value))
		input.Priority = &priority
	}
	if value, ok := stringPointerArg(args, "assignee_employee_id", "assigneeEmployeeId"); ok {
		id := domain.ID(strings.TrimSpace(*value))
		input.AssigneeEmployeeID = &id
	}
	if value, ok := stringPointerArg(args, "related_conversation_id", "relatedConversationId"); ok {
		id := domain.ID(strings.TrimSpace(*value))
		input.RelatedConversationID = &id
	}
	if value, ok := stringPointerArg(args, "related_employee_id", "relatedEmployeeId"); ok {
		id := domain.ID(strings.TrimSpace(*value))
		input.RelatedEmployeeID = &id
	}
	if _, ok := args["tags"]; ok {
		tags := chairmanTodoTags(args["tags"])
		input.Tags = &tags
	}
	if _, ok := args["due_at"]; ok {
		dueAt, err := chairmanTodoDueAt(args)
		if err != nil {
			return input, err
		}
		input.DueAt = dueAt
	}
	return input, nil
}

func stringPointerArg(args map[string]any, keys ...string) (*string, bool) {
	for _, key := range keys {
		value, ok := args[key]
		if !ok {
			continue
		}
		text := fmt.Sprint(value)
		return &text, true
	}
	return nil, false
}

func renderChairmanTodos(todos []domain.ChairmanTodo) string {
	if len(todos) == 0 {
		return "当前没有董事长待办。"
	}
	var builder strings.Builder
	builder.WriteString("董事长待办：")
	for _, todo := range todos {
		builder.WriteString("\n- [")
		builder.WriteString(string(todo.Status))
		builder.WriteString("] ")
		builder.WriteString(todo.Title)
		builder.WriteString("（ID: ")
		builder.WriteString(string(todo.ID))
		builder.WriteString("，优先级: ")
		builder.WriteString(string(todo.Priority))
		if todo.AssigneeEmployeeID != "" {
			builder.WriteString("，负责人: ")
			builder.WriteString(string(todo.AssigneeEmployeeID))
		}
		builder.WriteString("）")
	}
	return builder.String()
}
