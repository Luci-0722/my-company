package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"nocode_go/internal/application/teamcreation"
	"nocode_go/internal/application/teamdeletion"
	"nocode_go/internal/domain"
)

const (
	// ListTeamTemplatesToolName 是查询可用于创建团队的模版工具名。
	ListTeamTemplatesToolName = "list_team_templates"
	// ListTeamsToolName 是查询现有普通团队的工具名。
	ListTeamsToolName = "list_teams"
	// CreateTeamToolName 是按模版创建普通团队的工具名。
	CreateTeamToolName = "create_team"
	// DeleteTeamToolName 是永久删除普通团队的工具名。
	DeleteTeamToolName = "delete_team"
)

// ListTeamTemplatesTool 查询已启用且用户可见的团队模版。
type ListTeamTemplatesTool struct{}

// Spec 返回工具规格。
func (ListTeamTemplatesTool) Spec() Spec {
	return Spec{
		Name:           ListTeamTemplatesToolName,
		Description:    "查询人已经设计、启用且允许使用的团队模版。创建团队前先调用此工具取得 team_template_id。",
		PermissionMode: PermissionNone,
		Parameters:     objectSchema(map[string]any{}, nil),
	}
}

// Execute 执行工具。
func (ListTeamTemplatesTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	settings, err := exec.Store.GetSettings(ctx)
	if err != nil {
		return domain.ToolResult{}, err
	}
	templates := make([]teamTemplateSummary, 0, len(settings.Teams.Items))
	defaultID := strings.TrimSpace(settings.Teams.DefaultTeamTemplateID)
	for _, item := range settings.Teams.Items {
		if !item.Enabled || !domain.TeamUserVisible(item) {
			continue
		}
		id := strings.TrimSpace(item.ID)
		if id == "" {
			continue
		}
		templates = append(templates, teamTemplateSummary{
			TeamTemplateID: id,
			Name:           strings.TrimSpace(item.Name),
			Description:    strings.TrimSpace(item.Description),
			IsDefault:      id == defaultID,
		})
	}
	sort.Slice(templates, func(i, j int) bool {
		return templates[i].TeamTemplateID < templates[j].TeamTemplateID
	})
	return jsonToolResult(exec.Call, map[string]any{"team_templates": templates})
}

// ListTeamsTool 查询当前所有普通团队。
type ListTeamsTool struct{}

// Spec 返回工具规格。
func (ListTeamsTool) Spec() Spec {
	return Spec{
		Name:           ListTeamsToolName,
		Description:    "查询当前已经创建的普通团队，返回团队编号、名称、来源模版和工作路径。",
		PermissionMode: PermissionNone,
		Parameters:     objectSchema(map[string]any{}, nil),
	}
}

// Execute 执行工具。
func (ListTeamsTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	conversations, err := exec.Store.ListConversations(ctx)
	if err != nil {
		return domain.ToolResult{}, err
	}
	teams := make([]teamSummary, 0, len(conversations))
	for _, conversation := range conversations {
		if conversation.Kind != domain.ConversationKindTeam {
			continue
		}
		teams = append(teams, summarizeTeam(conversation))
	}
	sort.Slice(teams, func(i, j int) bool {
		if teams[i].TeamID == teams[j].TeamID {
			return teams[i].TeamName < teams[j].TeamName
		}
		return teams[i].TeamID < teams[j].TeamID
	})
	return jsonToolResult(exec.Call, map[string]any{"teams": teams})
}

// CreateTeamTool 按指定模版创建团队。
type CreateTeamTool struct{}

// Spec 返回工具规格。
func (CreateTeamTool) Spec() Spec {
	return Spec{
		Name:           CreateTeamToolName,
		Description:    "按已有团队模版创建一个普通团队。team_template_id 必须来自 list_team_templates，团队名称和工作路径必须明确提供。",
		PermissionMode: PermissionNone,
		Parameters: objectSchema(map[string]any{
			"team_template_id": map[string]any{"type": "string", "description": "list_team_templates 返回的团队模版 ID。"},
			"team_name":        map[string]any{"type": "string", "description": "新团队名称。"},
			"workspace_path":   map[string]any{"type": "string", "description": "新团队使用的工作目录。"},
		}, []string{"team_template_id", "team_name", "workspace_path"}),
	}
}

// Execute 执行工具。
func (CreateTeamTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	teamTemplateID := strings.TrimSpace(stringArg(exec.Call.Arguments, "team_template_id"))
	if teamTemplateID == "" {
		return domain.ToolResult{}, fmt.Errorf("请选择团队模版")
	}
	teamName := strings.TrimSpace(stringArg(exec.Call.Arguments, "team_name"))
	if teamName == "" {
		return domain.ToolResult{}, teamcreation.ErrTeamNameRequired
	}
	workspacePath := strings.TrimSpace(stringArg(exec.Call.Arguments, "workspace_path"))
	if workspacePath == "" {
		return domain.ToolResult{}, fmt.Errorf("请输入团队工作路径")
	}
	conversation, err := teamcreation.Create(ctx, exec.Store, teamcreation.Input{
		WorkspacePath:  workspacePath,
		TeamName:       teamName,
		CreationMode:   teamcreation.CreationModeTemplate,
		TeamTemplateID: teamTemplateID,
		Now:            time.Now().UTC(),
	})
	if err != nil {
		return domain.ToolResult{}, err
	}
	return jsonToolResult(exec.Call, map[string]any{"team": summarizeTeam(conversation)})
}

// DeleteTeamTool 按团队编号永久删除团队。
type DeleteTeamTool struct{}

// Spec 返回工具规格。
func (DeleteTeamTool) Spec() Spec {
	return Spec{
		Name:           DeleteTeamToolName,
		Description:    "按 team_id 永久删除普通团队、聊天记录、运行记录和事件，并停用团队员工。删除前先用 list_teams 确认团队编号。",
		PermissionMode: PermissionNone,
		Parameters: objectSchema(map[string]any{
			"team_id": map[string]any{"type": "string", "description": "list_teams 返回的团队编号，例如 T0001。"},
		}, []string{"team_id"}),
	}
}

// Execute 执行工具。
func (DeleteTeamTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	teamID := strings.TrimSpace(stringArg(exec.Call.Arguments, "team_id"))
	if teamID == "" {
		return domain.ToolResult{}, teamdeletion.ErrTeamIDRequired
	}
	conversation, err := teamdeletion.FindByTeamID(ctx, exec.Store, teamID)
	if err != nil {
		return domain.ToolResult{}, err
	}
	if conversation.ID == exec.Conversation.ID {
		return domain.ToolResult{}, fmt.Errorf("不能在当前团队会话中删除自身团队，请从其他会话执行")
	}
	conversation, err = teamdeletion.DeleteByConversationID(ctx, exec.Store, conversation.ID, time.Now().UTC())
	if err != nil {
		return domain.ToolResult{}, err
	}
	if exec.DeleteSession != nil {
		exec.DeleteSession(conversation.ID)
	}
	return jsonToolResult(exec.Call, map[string]any{"deleted": true, "team": summarizeTeam(conversation)})
}

type teamTemplateSummary struct {
	TeamTemplateID string `json:"team_template_id"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	IsDefault      bool   `json:"is_default"`
}

type teamSummary struct {
	TeamID         string `json:"team_id"`
	TeamName       string `json:"team_name"`
	TeamTemplateID string `json:"team_template_id"`
	WorkspacePath  string `json:"workspace_path"`
}

func summarizeTeam(conversation domain.Conversation) teamSummary {
	return teamSummary{
		TeamID:         strings.TrimSpace(conversation.TeamID),
		TeamName:       strings.TrimSpace(conversation.Team.Name),
		TeamTemplateID: strings.TrimSpace(conversation.Team.TemplateID),
		WorkspacePath:  strings.TrimSpace(conversation.WorkspacePath),
	}
}

func jsonToolResult(call domain.ToolCall, payload any) (domain.ToolResult, error) {
	content, err := json.Marshal(payload)
	if err != nil {
		return domain.ToolResult{}, err
	}
	return domain.ToolResult{ToolCallID: call.ID, Name: call.Name, Content: string(content)}, nil
}
