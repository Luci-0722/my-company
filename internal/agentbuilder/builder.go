package agentbuilder

import (
	"context"
	"fmt"
	"strings"

	"nocode_go/internal/agentmanager"
	"nocode_go/internal/domain"
	"nocode_go/internal/store"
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
	configID := requestedID
	participant := findParticipant(conversation.Participants, requestedID)
	if participant != nil {
		configID = participant.Type
	}
	config, err := agentmanager.New(b.store).Resolve(ctx, configID, conversation.Team.LeaderAgentType)
	if err != nil {
		return domain.AgentConfig{}, err
	}
	if participant == nil {
		return config, nil
	}
	return b.applyParticipant(ctx, config, conversation, *participant), nil
}

func findParticipant(participants []domain.ConversationAgent, requestedID string) *domain.ConversationAgent {
	for index := range participants {
		if participants[index].ID == requestedID {
			return &participants[index]
		}
	}
	return nil
}

func (b Builder) applyParticipant(ctx context.Context, config domain.AgentConfig, conversation domain.Conversation, participant domain.ConversationAgent) domain.AgentConfig {
	config.ID = participant.ID
	if participant.Name != "" {
		config.Name = participant.Name
	}
	if participant.Description != "" {
		config.Description = participant.Description
	}
	var employee *domain.Employee
	if participant.EmployeeID != "" && b.store != nil {
		if loaded, err := b.store.GetEmployee(ctx, domain.ID(participant.EmployeeID)); err == nil {
			employee = &loaded
			if strings.TrimSpace(loaded.ModelName) != "" {
				config.ModelName = strings.TrimSpace(loaded.ModelName)
			}
			if loaded.ToolboxOverride != nil {
				config.Toolbox = *loaded.ToolboxOverride
			}
		}
	}
	config.SystemPrompt = injectParticipantPrompt(config.SystemPrompt, conversation, participant, employee)
	return config
}

func injectParticipantPrompt(base string, conversation domain.Conversation, participant domain.ConversationAgent, employee *domain.Employee) string {
	injection := renderParticipantPrompt(conversation, participant, employee)
	if injection == "" {
		return base
	}
	base = strings.TrimSpace(base)
	if base == "" {
		return injection
	}
	return injection + "\n\n" + base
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
