package tools

import (
	"context"
	"fmt"
	"strings"

	"nocode_go/internal/domain"
	"nocode_go/internal/resources"
)

// InvokeSkillTool 加载并返回技能说明正文。
type InvokeSkillTool struct{}

// Spec 返回工具规格。
func (InvokeSkillTool) Spec() Spec {
	return Spec{
		Name:           "invoke_skill",
		Description:    "按名称加载一个技能。当用户使用 /<skill-name> 或你判断某个技能与当前任务相关时使用。",
		PermissionMode: PermissionReadonly,
		Parameters: objectSchema(map[string]any{
			"skill_name": map[string]any{"type": "string", "description": "要加载的技能名称。"},
			"skill_args": map[string]any{"type": "string", "description": "传给技能的可选参数或用户意图。"},
		}, []string{"skill_name"}),
	}
}

// Execute 执行工具。
func (InvokeSkillTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ToolResult{}, err
	}
	skillName := strings.TrimSpace(stringArg(exec.Call.Arguments, "skill_name"))
	if skillName == "" {
		return domain.ToolResult{}, fmt.Errorf("skill_name is required")
	}
	entries := exec.SkillEntries
	if entries == nil {
		var err error
		entries, err = resources.DiscoverSkillEntries(exec.WorkspacePath)
		if err != nil {
			return domain.ToolResult{}, err
		}
	}
	allowed := make(map[string]bool, len(exec.AgentConfig.Toolbox.Skills))
	for _, name := range exec.AgentConfig.Toolbox.Skills {
		allowed[strings.TrimSpace(name)] = true
	}
	// 单元测试和内部直接调用没有 Agent 身份；正式 runtime 始终携带 AgentConfig。
	if strings.TrimSpace(exec.AgentConfig.ID) == "" {
		allowed["*"] = true
	}
	for _, entry := range entries {
		if !entry.UserInvocable {
			continue
		}
		if entry.DisableModelInvocation && !containsExplicitSkill(exec.ExplicitSkillNames, entry.Name) {
			continue
		}
		if entry.Name != skillName || (!allowed["*"] && !allowed[entry.Name]) {
			continue
		}
		content := buildSkillInvocation(entry, stringArg(exec.Call.Arguments, "skill_args"))
		return domain.ToolResult{
			ToolCallID: exec.Call.ID,
			Name:       exec.Call.Name,
			Content:    content,
		}, nil
	}
	available := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.UserInvocable {
			continue
		}
		if allowed["*"] || allowed[entry.Name] {
			available = append(available, entry.Name)
		}
	}
	return domain.ToolResult{}, fmt.Errorf("skill %q not found; available skills: %s", skillName, strings.Join(available, ", "))
}

func containsExplicitSkill(names []string, target string) bool {
	for _, name := range names {
		if strings.TrimSpace(name) == target {
			return true
		}
	}
	return false
}

func buildSkillInvocation(entry resources.SkillEntry, skillArgs string) string {
	var builder strings.Builder
	builder.WriteString("[skill: ")
	builder.WriteString(entry.Name)
	builder.WriteString("]")
	if len(entry.AllowedTools) > 0 {
		builder.WriteString("\n[Allowed tools: ")
		builder.WriteString(strings.Join(entry.AllowedTools, ", "))
		builder.WriteString("]")
	}
	if strings.TrimSpace(skillArgs) != "" {
		builder.WriteString("\n[Arguments]\n")
		builder.WriteString(strings.TrimSpace(skillArgs))
	}
	builder.WriteString("\n\n")
	builder.WriteString(strings.TrimSpace(entry.MarkdownContent))
	return builder.String()
}
