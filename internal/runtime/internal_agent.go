package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/extensions"
	"nocode_go/internal/llm"
	"nocode_go/internal/tools"
)

// RunInternalAgent 运行一个不进入普通会话、事件流和 Extension 生命周期的受限 Agent。
// 调用方必须显式提供全部工具；该方法不会混入 Runtime 的全局工具注册表。
func (r *Runtime) RunInternalAgent(ctx context.Context, request extensions.InternalAgentRequest) (extensions.InternalAgentResult, error) {
	if r == nil || r.LLM == nil {
		return extensions.InternalAgentResult{}, ErrMissingDependency
	}
	if request.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, request.Timeout)
		defer cancel()
	}
	maxIterations := request.MaxIterations
	if maxIterations <= 0 {
		maxIterations = 20
	}
	model := strings.TrimSpace(request.Model)
	if model == "" {
		model = strings.TrimSpace(r.DefaultModel)
	}
	toolByName := map[string]tools.Tool{}
	var toolSpecs []tools.Spec
	for _, tool := range request.Tools {
		if tool == nil {
			continue
		}
		name := strings.TrimSpace(tool.Spec().Name)
		if name == "" {
			return extensions.InternalAgentResult{}, fmt.Errorf("内部 Agent 工具名称不能为空")
		}
		if _, exists := toolByName[name]; exists {
			return extensions.InternalAgentResult{}, fmt.Errorf("内部 Agent 工具重复: %s", name)
		}
		toolByName[name] = tool
		toolSpecs = append(toolSpecs, tool.Spec())
	}
	messages := []domain.Message{
		{ID: "internal-agent-system", Role: domain.RoleSystem, Content: textContent(request.SystemPrompt)},
		{ID: "internal-agent-input", Role: domain.RoleUser, Content: textContent(request.Prompt)},
	}
	result := extensions.InternalAgentResult{}
	for iteration := 1; iteration <= maxIterations; iteration++ {
		result.Iterations = iteration
		turn, err := runInternalModelTurn(ctx, r.LLM, llm.Request{
			Model: model, ReasoningEffort: strings.TrimSpace(request.ReasoningEffort),
			Messages: messages, Tools: llmToolSpecs(toolSpecs),
		})
		if err != nil {
			return result, err
		}
		assistant := domain.Message{
			ID: domain.NewID("internal-msg"), Role: domain.RoleAssistant,
			Content: textContent(turn.Text), ToolCalls: turn.ToolCalls, CreatedAt: time.Now().UTC(),
		}
		messages = append(messages, assistant)
		if len(turn.ToolCalls) == 0 {
			result.Text = strings.TrimSpace(turn.Text)
			return result, nil
		}
		result.ToolCalls += len(turn.ToolCalls)
		for _, call := range turn.ToolCalls {
			tool, ok := toolByName[call.Name]
			if !ok {
				return result, fmt.Errorf("内部 Agent 请求了未授权工具 %q", call.Name)
			}
			toolResult, err := tool.Execute(ctx, tools.Execution{
				Call: call, WorkspacePath: request.WorkspacePath,
				AgentConfig:        domain.AgentConfig{ID: "internal:" + strings.TrimSpace(request.Purpose)},
				ToolPermissionMode: ToolPermissionFullAccess,
			})
			if err != nil {
				toolResult = domain.ToolResult{ToolCallID: call.ID, Name: call.Name, Content: err.Error(), IsError: true}
			}
			if toolResult.ToolCallID == "" {
				toolResult.ToolCallID = call.ID
			}
			if toolResult.Name == "" {
				toolResult.Name = call.Name
			}
			messages = append(messages, domain.Message{
				ID: domain.NewID("internal-msg"), Role: domain.RoleTool,
				ToolResult: &toolResult, CreatedAt: time.Now().UTC(),
			})
		}
	}
	return result, ErrMaxIterations
}

func runInternalModelTurn(ctx context.Context, client llm.Client, request llm.Request) (modelTurn, error) {
	stream, err := client.Stream(ctx, request)
	if err != nil {
		return modelTurn{}, err
	}
	defer stream.Close()
	var text strings.Builder
	var toolCalls []domain.ToolCall
	for {
		chunk, err := recvModelChunk(ctx, stream, streamChunkIdleTimeout)
		if errors.Is(err, io.EOF) {
			return modelTurn{Text: text.String(), ToolCalls: toolCalls}, nil
		}
		if err != nil {
			return modelTurn{}, err
		}
		switch chunk.Type {
		case llm.ChunkText:
			text.WriteString(chunk.Text)
		case llm.ChunkToolCall:
			if chunk.ToolCall != nil {
				toolCalls = append(toolCalls, *chunk.ToolCall)
			}
		case llm.ChunkDone:
			return modelTurn{Text: text.String(), ToolCalls: toolCalls}, nil
		}
	}
}

var _ extensions.InternalAgentRunner = (*Runtime)(nil)
