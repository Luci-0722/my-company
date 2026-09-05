package tools

import (
	"context"
	"strings"

	"nocode_go/internal/domain"
	"nocode_go/internal/resources"
	"nocode_go/internal/store"
	"nocode_go/internal/teamtask"
)

// PermissionMode 描述工具默认的授权要求。
type PermissionMode string

// ToolSource 描述工具由哪类能力提供方注册。
type ToolSource string

const (
	// PermissionNone 表示工具无需授权即可执行。
	PermissionNone PermissionMode = "none"
	// PermissionAsk 表示 runtime 执行前需要询问用户。
	PermissionAsk PermissionMode = "ask"
	// PermissionReadonly 表示工具预期不会修改工作区状态。
	PermissionReadonly PermissionMode = "readonly"
	// ToolPermissionDefault 表示文件工具只能访问授权项目目录。
	ToolPermissionDefault = "default"
	// ToolPermissionFullAccess 表示文件工具可访问当前系统用户有权限访问的任意路径。
	ToolPermissionFullAccess = "full_access"
	// ToolSourceMCP 表示工具由 MCP 服务动态注册。
	ToolSourceMCP ToolSource = "mcp"
)

// Spec 是 runtime 和模型可见的工具描述。
type Spec struct {
	// Name 是工具注册表中的唯一键。
	Name string `json:"name"`
	// Description 向模型说明工具行为。
	Description string `json:"description"`
	// Parameters 是可接受参数的 JSON Schema。
	Parameters map[string]any `json:"parameters"`
	// PermissionMode 声明默认授权策略。
	PermissionMode PermissionMode `json:"permissionMode"`
	// Source 标识工具来源；空值表示应用内建或内部扩展工具。
	Source ToolSource `json:"-"`
	// CompanyWide 表示工具由公司级配置统一启用，对所有员工 Agent 可见。
	CompanyWide bool `json:"-"`
	// CompanyScope 标识员工可单独关闭的公司级能力来源，例如 MCP server 名。
	CompanyScope string `json:"-"`
}

// Execution 包含一次工具调用所需的运行时上下文。
type Execution struct {
	// Call 是模型请求的工具调用。
	Call domain.ToolCall
	// Conversation 是本次工具调用所在会话。
	Conversation domain.Conversation
	// AgentConfig 是发起工具调用的 Agent 配置。
	AgentConfig domain.AgentConfig
	// WorkspacePath 是工具可以操作的根目录。
	WorkspacePath string
	// WorkspaceRoots 是除主工作目录外，当前会话明确授权的项目根目录。
	WorkspaceRoots []string
	// SkillEntries 是本次 run 冻结的 Skill 集合，包含项目、用户、内置和扩展 Skill。
	SkillEntries []resources.SkillEntry
	// ExplicitSkillNames 是触发本次 run 的真人消息用 /name 明确调用的 Skill。
	ExplicitSkillNames []string
	// ToolPermissionMode 是当前 run 的工具授权策略，供工具启动后续 run 时继承。
	ToolPermissionMode string
	// PermissionGrants 是当前工具调用已经获得的精确资源授权快照。
	PermissionGrants []domain.PermissionResource
	// RunID 将工具事件和输出关联到当前 run。
	RunID domain.ID
	// Proxy 保存工具发起网络请求时应使用的应用代理配置。
	Proxy domain.ProxySettings
	// Store 提供需要访问会话、消息和设置的工具使用。
	Store store.Store
	// PublishEvent 发布工具产生的运行时事件。
	PublishEvent func(ctx context.Context, eventType domain.EventType, runID domain.ID, payload any) error
	// DeleteSession 清理已经删除的团队会话对应的运行时 Session。
	DeleteSession func(conversationID domain.ID)
	// TeamTaskChanged 通知前端重新读取看板。
	TeamTaskChanged func(ctx context.Context, task domain.TeamTask)
	// DispatchTeamTask 派发任务并启动目标 Agent。
	DispatchTeamTask func(ctx context.Context, task domain.TeamTask, request teamtask.DispatchRequest) (domain.TeamTask, error)
	// NotifyTeamTaskAssignee 向任务当前负责人投递看板变更消息。
	NotifyTeamTaskAssignee func(ctx context.Context, task domain.TeamTask, actorEmployeeID domain.ID, content string) error
}

// FullAccessEnabled 返回本次工具调用是否使用完全访问权限；空值和未知值保持现有的完全访问默认值。
func (e Execution) FullAccessEnabled() bool {
	return strings.TrimSpace(e.ToolPermissionMode) != ToolPermissionDefault
}

// Tool 是 agent 可使用的可执行能力。
type Tool interface {
	// Spec 返回工具元数据和参数 schema。
	Spec() Spec
	// Execute 执行工具并返回模型可见的输出。
	Execute(ctx context.Context, exec Execution) (domain.ToolResult, error)
}

// Registry 保存 runtime 可用的全部工具。
type Registry interface {
	// List 返回所有已注册工具的规格。
	List() []Spec
	// Get 根据名称返回工具。
	Get(name string) (Tool, bool)
}
