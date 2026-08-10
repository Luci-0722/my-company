package agentbuilder

import (
	"context"
	"fmt"
	"strings"

	"nocode_go/internal/agentmanager"
	"nocode_go/internal/domain"
	"nocode_go/internal/store"
	"nocode_go/internal/toolcatalog"
)

// Builder 把全局 Agent 类型配置和会话内 Agent 实例组装成运行时配置。
type Builder struct {
	store store.Store
}

// New 创建 Agent builder。
func New(store store.Store) Builder {
	return Builder{store: store}
}

// Resolve 返回会话中指定 Agent 的运行时配置。
func (b Builder) Resolve(ctx context.Context, conversation domain.Conversation, requestedID string) (domain.AgentConfig, error) {
	participant := findParticipant(conversation.Participants, requestedID)
	if participant == nil {
		return agentmanager.New(b.store).Resolve(ctx, requestedID, conversation.Team.LeaderAgentType)
	}
	if b.store == nil || strings.TrimSpace(participant.EmployeeID) == "" {
		return domain.AgentConfig{}, fmt.Errorf("员工 %s 缺少独立运行配置", participant.ID)
	}
	employee, err := b.store.GetEmployee(ctx, domain.ID(participant.EmployeeID))
	if err != nil {
		return domain.AgentConfig{}, fmt.Errorf("读取员工 %s 的独立运行配置: %w", participant.EmployeeID, err)
	}
	if employee.RuntimeConfig == nil {
		return domain.AgentConfig{}, fmt.Errorf("员工 %s 缺少独立运行配置", employee.ID)
	}
	config := employee.RuntimeConfig.AgentConfig(participant.ID, participant.Name, participant.Description)
	return applyParticipant(config, conversation, *participant, &employee), nil
}

func findParticipant(participants []domain.ConversationAgent, requestedID string) *domain.ConversationAgent {
	for index := range participants {
		if participants[index].ID == requestedID {
			return &participants[index]
		}
	}
	return nil
}

func applyParticipant(config domain.AgentConfig, conversation domain.Conversation, participant domain.ConversationAgent, employee *domain.Employee) domain.AgentConfig {
	config.ID = participant.ID
	if participant.Name != "" {
		config.Name = participant.Name
	}
	if participant.Description != "" {
		config.Description = participant.Description
	}
	role := participant.Role
	if employee != nil && employee.Role != "" {
		role = employee.Role
	}
	config.Toolbox = ensureTeamBoardToolbox(config.Toolbox, role)
	config.SystemPrompt = injectParticipantPrompt(config.SystemPrompt, conversation, participant, employee)
	return config
}

// ensureTeamBoardToolbox 把团队看板作为在职团队成员的基础能力。
// 个人能力配置仍可控制其他工具，但不能移除完成团队协作闭环所需的看板工具。
func ensureTeamBoardToolbox(toolbox domain.AgentToolboxConfig, role domain.EmployeeRole) domain.AgentToolboxConfig {
	requiredGroups := map[string]bool{}
	switch role {
	case domain.EmployeeRoleEmployee:
		requiredGroups["team_board_work"] = true
	case domain.EmployeeRoleTeamLeader:
		requiredGroups["team_board_work"] = true
		requiredGroups["team_board_manage"] = true
	case domain.EmployeeRoleExecutiveAssistant:
		requiredGroups["team_board_work"] = true
		requiredGroups["company_board"] = true
	default:
		return toolbox
	}

	for _, groupID := range []string{"team_board_work", "team_board_manage", "company_board"} {
		if !requiredGroups[groupID] || containsString(toolbox.ToolGroups, groupID) {
			continue
		}
		toolbox.ToolGroups = append(toolbox.ToolGroups, groupID)
	}

	if len(toolbox.DisabledTools) == 0 {
		return toolbox
	}
	disabled := make([]string, 0, len(toolbox.DisabledTools))
	for _, toolName := range toolbox.DisabledTools {
		if requiredGroups[toolcatalog.Meta(toolName).GroupID] {
			continue
		}
		disabled = append(disabled, toolName)
	}
	toolbox.DisabledTools = disabled
	return toolbox
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) == target {
			return true
		}
	}
	return false
}

func injectParticipantPrompt(base string, conversation domain.Conversation, participant domain.ConversationAgent, employee *domain.Employee) string {
	sections := make([]string, 0, 2)
	if identity := renderParticipantPrompt(conversation, participant, employee); identity != "" {
		sections = append(sections, identity)
	}
	if personality := renderEmployeePersonalityPrompt(employee); personality != "" {
		sections = append(sections, personality)
	}
	injection := strings.Join(sections, "\n\n")
	if injection == "" {
		return base
	}
	base = strings.TrimSpace(base)
	if base == "" {
		return injection
	}
	return injection + "\n\n" + base
}

func renderEmployeePersonalityPrompt(employee *domain.Employee) string {
	if employee == nil {
		return ""
	}
	personality := strings.TrimSpace(employee.Personality)
	if personality == "" {
		return ""
	}
	return strings.Join([]string{
		"# 性格",
		"以下内容只描述你的表达和工作风格，不改变岗位职责、权限、安全边界或必须遵守的规则。",
		personality,
	}, "\n")
}

func renderParticipantPrompt(conversation domain.Conversation, participant domain.ConversationAgent, employee *domain.Employee) string {
	name := strings.TrimSpace(participant.Name)
	id := strings.TrimSpace(participant.ID)
	agentType := strings.TrimSpace(participant.Type)
	description := strings.TrimSpace(participant.Description)
	teamID := strings.TrimSpace(conversation.Team.TemplateID)
	teamName := strings.TrimSpace(conversation.Team.Name)
	employeeID := strings.TrimSpace(participant.EmployeeID)
	title := ""
	role := ""
	gender := ""
	if employee != nil {
		employeeID = strings.TrimSpace(string(employee.ID))
		title = strings.TrimSpace(employee.Title)
		role = strings.TrimSpace(string(employee.Role))
		gender = domain.EmployeeGenderLabel(employee.Gender)
	}
	if name == "" && id == "" && agentType == "" && description == "" && teamID == "" && teamName == "" && employeeID == "" && title == "" && role == "" && gender == "" {
		return ""
	}
	lines := []string{
		"# 当前 Agent 身份",
		"你当前在会话中的身份如下。回复、协作和接收其他 Agent 消息时必须使用该身份；不要把自己误认为用户或其他 Agent。",
	}
	if name != "" {
		lines = append(lines, fmt.Sprintf("- 姓名：%s", name))
	}
	if id != "" {
		lines = append(lines, fmt.Sprintf("- 会话内 ID：%s", id))
	}
	if employeeID != "" {
		lines = append(lines, fmt.Sprintf("- 员工工号：%s", employeeID))
	}
	if agentType != "" {
		lines = append(lines, fmt.Sprintf("- Agent 类型：%s", agentType))
	}
	if title != "" {
		lines = append(lines, fmt.Sprintf("- 岗位：%s", title))
	}
	if gender != "" {
		lines = append(lines, fmt.Sprintf("- 性别：%s", gender))
	}
	if role != "" {
		lines = append(lines, fmt.Sprintf("- 权限角色：%s", role))
	}
	if teamName != "" {
		lines = append(lines, fmt.Sprintf("- 所属团队：%s", teamName))
	}
	if teamID != "" {
		lines = append(lines, fmt.Sprintf("- 团队 ID：%s", teamID))
	}
	if description != "" {
		lines = append(lines, fmt.Sprintf("- 介绍：%s", description))
	}
	return strings.Join(lines, "\n")
}
