// Package extensions 定义 NoCode 内部同进程扩展点。
//
// 扩展不是面向第三方二进制的 ABI。它只用于把长期记忆等内建能力从 runtime
// 中拆开，同时保持上下文贡献、系统工具和最终响应处理拥有统一生命周期。
package extensions

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/resources"
	"nocode_go/internal/tools"
)

// Contributor 是一个内建扩展的最小身份契约。
type Contributor interface {
	// ID 返回稳定且唯一的扩展标识。
	ID() string
}

// ContextRequest 描述一次 run 请求扩展上下文时可见的只读信息。
type ContextRequest struct {
	Conversation domain.Conversation
	Agent        domain.AgentConfig
	Settings     domain.Settings
}

// ContextContribution 是扩展向 run 注入的一段系统上下文。
type ContextContribution struct {
	Name string
	Text string
}

// ContextContributor 为 run 提供按需上下文。
type ContextContributor interface {
	Contributor
	ContributeContext(context.Context, ContextRequest) ([]ContextContribution, error)
}

// ThreadContextContributor 为一个内存 Session 提供只加载一次的线程上下文。
// Runtime 在 Session 首次运行或上下文压缩重建时读取，普通 run 不会重复调用。
type ThreadContextContributor interface {
	Contributor
	ContributeThreadContext(context.Context, ContextRequest) ([]ContextContribution, error)
}

// ToolRequest 描述一次 run 判断系统扩展工具是否可用时的环境。
type ToolRequest = ContextRequest

// ToolContributor 提供由系统管理、无需写入员工工具箱快照的内建工具。
type ToolContributor interface {
	Contributor
	Tools() []tools.Tool
	ToolEnabled(context.Context, ToolRequest, string) bool
}

// SkillRequest 描述一次 run 发现扩展 Skill 时可见的环境。
type SkillRequest = ContextRequest

// SkillContributor 提供由扩展生成、但仍受 Agent toolbox 授权约束的 Skill。
type SkillContributor interface {
	Contributor
	ContributeSkills(context.Context, SkillRequest) ([]resources.SkillEntry, error)
}

// AssistantResponseRequest 是最终 assistant 文本持久化前的处理请求。
type AssistantResponseRequest struct {
	Conversation domain.Conversation
	Agent        domain.AgentConfig
	Run          domain.Run
	Settings     domain.Settings
	Text         string
	// Final 表示文本会成为本次 run 的最终用户可见回答；只有最终回答可以产生使用记账。
	Final bool
}

// AssistantResponseProcessor 可以消费内部引用并返回用户可见文本。
type AssistantResponseProcessor interface {
	Contributor
	ProcessAssistantResponse(context.Context, AssistantResponseRequest) (string, error)
}

// AssistantStreamRequest 描述模型文本开始流式输出前的只读环境。
type AssistantStreamRequest struct {
	Conversation domain.Conversation
	Agent        domain.AgentConfig
	Run          domain.Run
	Settings     domain.Settings
}

// AssistantStreamFilter 对增量文本做有状态过滤，避免内部控制标记进入实时 UI。
type AssistantStreamFilter interface {
	Push(string) string
	Finish() string
}

// AssistantStreamContributor 为一次模型调用创建独立流过滤器。
type AssistantStreamContributor interface {
	Contributor
	NewAssistantStreamFilter(AssistantStreamRequest) AssistantStreamFilter
}

// ServiceContributor 拥有随主进程启动和停止的后台生命周期。
type ServiceContributor interface {
	Contributor
	Start(context.Context)
	Close() error
}

// InternalAgentRequest 描述扩展发起的无普通会话副作用 Agent 任务。
// 工具集合由调用方显式提供，Runtime 不会混入员工工具、插件、MCP 或其他扩展。
type InternalAgentRequest struct {
	Purpose         string
	WorkspacePath   string
	SystemPrompt    string
	Prompt          string
	Model           string
	ReasoningEffort string
	Timeout         time.Duration
	// MaxIterations 为 0 时不限制模型轮数。
	MaxIterations int
	// MaxModelRetries 为 0 时使用 Runtime 默认值，负数表示不重试。
	MaxModelRetries int
	// AutoCompact 允许内部任务在上下文达到 50% 时压缩旧工具循环。
	AutoCompact          bool
	KeepRecentModelCalls int
	ContextWindow        int
	Tools                []tools.Tool
	// Observe 接收内部 Agent 的可观测事件。观察器失败不得影响 Agent 执行。
	Observe func(InternalAgentEvent)
}

// InternalAgentEvent 是内部 Agent 可安全展示的模型与工具事件，不包含模型隐藏推理。
type InternalAgentEvent struct {
	Type       string         `json:"type"`
	Iteration  int            `json:"iteration,omitempty"`
	Text       string         `json:"text,omitempty"`
	ToolCallID string         `json:"toolCallId,omitempty"`
	ToolName   string         `json:"toolName,omitempty"`
	Arguments  map[string]any `json:"arguments,omitempty"`
	IsError    bool           `json:"isError,omitempty"`
	CreatedAt  time.Time      `json:"createdAt"`
}

// InternalAgentResult 保存内部 Agent 的最终文本和资源使用规模。
type InternalAgentResult struct {
	Text        string
	Iterations  int
	ToolCalls   int
	Compactions int
}

// InternalAgentRunner 是 Extension 可以复用的受限 Runtime Agent 执行边界。
type InternalAgentRunner interface {
	RunInternalAgent(context.Context, InternalAgentRequest) (InternalAgentResult, error)
}

// MemoryInspectionOverview 是公司管理页使用的只读长期记忆状态。
type MemoryInspectionOverview struct {
	Enabled           bool      `json:"enabled"`
	ExtractionRunning bool      `json:"extractionRunning"`
	ActiveGeneration  string    `json:"activeGeneration,omitempty"`
	LastPublishedAt   time.Time `json:"lastPublishedAt,omitempty"`
	Phase2Status      string    `json:"phase2Status"`
	LastError         string    `json:"lastError,omitempty"`
	RetryAfter        time.Time `json:"retryAfter,omitempty"`
	AttemptCount      int       `json:"attemptCount"`
	RolloutCount      int       `json:"rolloutCount"`
	ProjectCount      int       `json:"projectCount"`
	SummaryTokens     int       `json:"summaryTokens"`
	SummaryBudget     int       `json:"summaryBudget"`
}

// MemoryExtractionStart 描述一次主动长期记忆整理是否新建了后台任务。
type MemoryExtractionStart struct {
	Started bool `json:"started"`
	Running bool `json:"running"`
}

type MemoryInspectionFile struct {
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
}

type MemoryInspectionMatch struct {
	Path             string   `json:"path"`
	LineStart        int      `json:"lineStart"`
	LineEnd          int      `json:"lineEnd"`
	Snippet          string   `json:"snippet"`
	SourceRolloutIDs []string `json:"sourceRolloutIds,omitempty"`
}

// MemoryAgentSessionEvent 是整理 Agent 会话中的一条持久化事件。
type MemoryAgentSessionEvent struct {
	Sequence   int            `json:"sequence"`
	Type       string         `json:"type"`
	Iteration  int            `json:"iteration,omitempty"`
	Text       string         `json:"text,omitempty"`
	ToolCallID string         `json:"toolCallId,omitempty"`
	ToolName   string         `json:"toolName,omitempty"`
	Arguments  map[string]any `json:"arguments,omitempty"`
	IsError    bool           `json:"isError,omitempty"`
	CreatedAt  time.Time      `json:"createdAt"`
}

// MemoryAgentSession 是最近一次 Phase 2 整理 Agent 的可观测会话。
type MemoryAgentSession struct {
	ID          string                    `json:"id"`
	Status      string                    `json:"status"`
	Model       string                    `json:"model"`
	StartedAt   time.Time                 `json:"startedAt"`
	FinishedAt  time.Time                 `json:"finishedAt,omitempty"`
	Iterations  int                       `json:"iterations"`
	ToolCalls   int                       `json:"toolCalls"`
	Compactions int                       `json:"compactions"`
	Error       string                    `json:"error,omitempty"`
	Events      []MemoryAgentSessionEvent `json:"events"`
}

// MemoryInspectionContributor 为 HTTP/UI 提供只读检查能力，不暴露具体 longmemory 包。
type MemoryInspectionContributor interface {
	Contributor
	InspectMemory(context.Context) (MemoryInspectionOverview, error)
	ListMemoryFiles(context.Context) ([]MemoryInspectionFile, error)
	ReadMemoryFile(context.Context, string) (string, error)
	SearchMemoryFiles(context.Context, string, string, int) ([]MemoryInspectionMatch, error)
}

// MemoryExtractionContributor 提供用户主动触发长期记忆整理的能力。
type MemoryExtractionContributor interface {
	Contributor
	StartMemoryExtraction(context.Context) (MemoryExtractionStart, error)
}

// MemoryAgentInspectionContributor 提供最近一次整理 Agent 会话的只读检查能力。
type MemoryAgentInspectionContributor interface {
	Contributor
	InspectMemoryAgentSession(context.Context) (MemoryAgentSession, error)
}

// Registry 保存所有同进程内建扩展。
type Registry struct {
	mu           sync.RWMutex
	contributors []Contributor
	ids          map[string]struct{}
}

// NewRegistry 创建空扩展注册表。
func NewRegistry() *Registry {
	return &Registry{ids: map[string]struct{}{}}
}

// Register 注册一个内建扩展。重复 ID 会返回错误。
func (r *Registry) Register(contributor Contributor) error {
	if r == nil || contributor == nil {
		return fmt.Errorf("扩展不能为空")
	}
	id := strings.TrimSpace(contributor.ID())
	if id == "" {
		return fmt.Errorf("扩展 ID 不能为空")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.ids[id]; exists {
		return fmt.Errorf("扩展 %q 已注册", id)
	}
	r.ids[id] = struct{}{}
	r.contributors = append(r.contributors, contributor)
	return nil
}

// ContributeContext 按注册顺序聚合上下文贡献。
func (r *Registry) ContributeContext(ctx context.Context, request ContextRequest) ([]ContextContribution, error) {
	contributors := r.snapshot()
	var result []ContextContribution
	for _, contributor := range contributors {
		provider, ok := contributor.(ContextContributor)
		if !ok {
			continue
		}
		items, err := provider.ContributeContext(ctx, request)
		if err != nil {
			return nil, fmt.Errorf("扩展 %s 组装上下文失败: %w", contributor.ID(), err)
		}
		for _, item := range items {
			item.Name = strings.TrimSpace(item.Name)
			item.Text = strings.TrimSpace(item.Text)
			if item.Name != "" && item.Text != "" {
				result = append(result, item)
			}
		}
	}
	return result, nil
}

// ContributeThreadContext 按注册顺序聚合 Session 级线程上下文贡献。
func (r *Registry) ContributeThreadContext(ctx context.Context, request ContextRequest) ([]ContextContribution, error) {
	contributors := r.snapshot()
	var result []ContextContribution
	for _, contributor := range contributors {
		provider, ok := contributor.(ThreadContextContributor)
		if !ok {
			continue
		}
		items, err := provider.ContributeThreadContext(ctx, request)
		if err != nil {
			return nil, fmt.Errorf("扩展 %s 组装线程上下文失败: %w", contributor.ID(), err)
		}
		for _, item := range items {
			item.Name = strings.TrimSpace(item.Name)
			item.Text = strings.TrimSpace(item.Text)
			if item.Name != "" && item.Text != "" {
				result = append(result, item)
			}
		}
	}
	return result, nil
}

// ContributeSkills 聚合扩展提供的 Skill 定义。
func (r *Registry) ContributeSkills(ctx context.Context, request SkillRequest) ([]resources.SkillEntry, error) {
	contributors := r.snapshot()
	var result []resources.SkillEntry
	seen := map[string]bool{}
	for _, contributor := range contributors {
		provider, ok := contributor.(SkillContributor)
		if !ok {
			continue
		}
		items, err := provider.ContributeSkills(ctx, request)
		if err != nil {
			return nil, fmt.Errorf("扩展 %s 组装 Skill 失败: %w", contributor.ID(), err)
		}
		for _, item := range items {
			item.Name = strings.TrimSpace(item.Name)
			if item.Name == "" || seen[item.Name] {
				continue
			}
			seen[item.Name] = true
			result = append(result, item)
		}
	}
	return result, nil
}

// Tools 返回所有扩展工具，用于合并进 runtime 工具注册表。
func (r *Registry) Tools() ([]tools.Tool, error) {
	contributors := r.snapshot()
	seen := map[string]string{}
	var result []tools.Tool
	for _, contributor := range contributors {
		provider, ok := contributor.(ToolContributor)
		if !ok {
			continue
		}
		for _, tool := range provider.Tools() {
			if tool == nil {
				continue
			}
			name := strings.TrimSpace(tool.Spec().Name)
			if name == "" {
				return nil, fmt.Errorf("扩展 %s 提供了空名称工具", contributor.ID())
			}
			if owner, exists := seen[name]; exists {
				return nil, fmt.Errorf("扩展工具 %q 同时由 %s 和 %s 提供", name, owner, contributor.ID())
			}
			seen[name] = contributor.ID()
			result = append(result, tool)
		}
	}
	return result, nil
}

// EnabledToolNames 返回当前 run 可使用的扩展系统工具名。
func (r *Registry) EnabledToolNames(ctx context.Context, request ToolRequest) map[string]bool {
	result := map[string]bool{}
	for _, contributor := range r.snapshot() {
		provider, ok := contributor.(ToolContributor)
		if !ok {
			continue
		}
		for _, tool := range provider.Tools() {
			if tool == nil {
				continue
			}
			name := strings.TrimSpace(tool.Spec().Name)
			if name != "" && provider.ToolEnabled(ctx, request, name) {
				result[name] = true
			}
		}
	}
	return result
}

// ProcessAssistantResponse 依次运行最终响应处理器。
func (r *Registry) ProcessAssistantResponse(ctx context.Context, request AssistantResponseRequest) (string, error) {
	text := request.Text
	for _, contributor := range r.snapshot() {
		processor, ok := contributor.(AssistantResponseProcessor)
		if !ok {
			continue
		}
		request.Text = text
		next, err := processor.ProcessAssistantResponse(ctx, request)
		if err != nil {
			return "", fmt.Errorf("扩展 %s 处理最终响应失败: %w", contributor.ID(), err)
		}
		text = next
	}
	return text, nil
}

// NewAssistantStreamFilter 聚合扩展提供的增量文本过滤器。
func (r *Registry) NewAssistantStreamFilter(request AssistantStreamRequest) AssistantStreamFilter {
	var filters []AssistantStreamFilter
	for _, contributor := range r.snapshot() {
		provider, ok := contributor.(AssistantStreamContributor)
		if !ok {
			continue
		}
		if filter := provider.NewAssistantStreamFilter(request); filter != nil {
			filters = append(filters, filter)
		}
	}
	if len(filters) == 0 {
		return nil
	}
	return &streamFilterChain{filters: filters}
}

type streamFilterChain struct {
	filters []AssistantStreamFilter
}

func (c *streamFilterChain) Push(text string) string {
	for _, filter := range c.filters {
		text = filter.Push(text)
	}
	return text
}

func (c *streamFilterChain) Finish() string {
	var output strings.Builder
	for index, filter := range c.filters {
		text := filter.Finish()
		for next := index + 1; next < len(c.filters); next++ {
			text = c.filters[next].Push(text)
		}
		output.WriteString(text)
	}
	return output.String()
}

// Start 启动所有后台扩展服务。
func (r *Registry) Start(ctx context.Context) {
	for _, contributor := range r.snapshot() {
		if service, ok := contributor.(ServiceContributor); ok {
			service.Start(ctx)
		}
	}
}

// Close 按注册逆序关闭后台扩展服务。
func (r *Registry) Close() error {
	contributors := r.snapshot()
	var failures []string
	for index := len(contributors) - 1; index >= 0; index-- {
		service, ok := contributors[index].(ServiceContributor)
		if !ok {
			continue
		}
		if err := service.Close(); err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", contributors[index].ID(), err))
		}
	}
	if len(failures) > 0 {
		sort.Strings(failures)
		return fmt.Errorf("关闭扩展失败: %s", strings.Join(failures, "; "))
	}
	return nil
}

func (r *Registry) snapshot() []Contributor {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]Contributor(nil), r.contributors...)
}

// MemoryInspector 返回已注册的长期记忆只读检查扩展。
func (r *Registry) MemoryInspector() MemoryInspectionContributor {
	for _, contributor := range r.snapshot() {
		if inspector, ok := contributor.(MemoryInspectionContributor); ok {
			return inspector
		}
	}
	return nil
}

// MemoryExtractor 返回已注册的长期记忆主动整理扩展。
func (r *Registry) MemoryExtractor() MemoryExtractionContributor {
	for _, contributor := range r.snapshot() {
		if extractor, ok := contributor.(MemoryExtractionContributor); ok {
			return extractor
		}
	}
	return nil
}

// MemoryAgentInspector 返回已注册的整理 Agent 会话检查扩展。
func (r *Registry) MemoryAgentInspector() MemoryAgentInspectionContributor {
	for _, contributor := range r.snapshot() {
		if inspector, ok := contributor.(MemoryAgentInspectionContributor); ok {
			return inspector
		}
	}
	return nil
}
