package teamcreation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"nocode_go/internal/agentmanager"
	"nocode_go/internal/domain"
	"nocode_go/internal/employees"
	"nocode_go/internal/groups"
	"nocode_go/internal/store"
	"nocode_go/internal/teammanager"
	"nocode_go/internal/teams"
)

const (
	// CreationModeEmpty 表示创建没有初始成员的空团队。
	CreationModeEmpty = "empty"
	// CreationModeTemplate 表示按已有团队模版创建团队。
	CreationModeTemplate = "template"
)

var (
	// ErrDuplicateTeamName 表示同一工作区已经存在同名团队。
	ErrDuplicateTeamName = errors.New("团队名称已存在")
	// ErrTeamNameRequired 表示创建团队时没有提供团队名称。
	ErrTeamNameRequired = errors.New("请输入团队名称")
	// ErrHiddenTeamTemplateForbidden 表示请求使用了不对用户开放的团队模版。
	ErrHiddenTeamTemplateForbidden = errors.New("创建团队不能选择隐藏团队模版")
)

// Input 描述一次团队创建请求。
type Input struct {
	WorkspacePath  string
	WorkspaceRoots []string
	TeamName       string
	// AllowAutomaticName 允许名称为空时先生成临时编号，随后由模型根据首条用户消息命名。
	AllowAutomaticName bool
	CreationMode       string
	TeamTemplateID     string
	Now                time.Time
}

// Create 使用统一的团队创建流程生成并持久化团队会话。
func Create(ctx context.Context, st store.Store, input Input) (domain.Conversation, error) {
	if st == nil {
		return domain.Conversation{}, fmt.Errorf("缺少团队存储")
	}
	teamName := strings.TrimSpace(input.TeamName)
	nameSource := domain.ConversationNameSourceManual
	if teamName == "" {
		if !input.AllowAutomaticName {
			return domain.Conversation{}, ErrTeamNameRequired
		}
		var err error
		teamName, err = NextAutomaticTeamName(ctx, st)
		if err != nil {
			return domain.Conversation{}, err
		}
		nameSource = domain.ConversationNameSourceAutoPending
	}
	mode, err := NormalizeCreationMode(input.CreationMode)
	if err != nil {
		return domain.Conversation{}, err
	}
	workspacePath := strings.TrimSpace(input.WorkspacePath)
	if err := EnsureUniqueTeamName(ctx, st, workspacePath, teamName); err != nil {
		return domain.Conversation{}, err
	}

	now := input.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	manager := teammanager.New(st)
	var conversationTeam domain.ConversationTeam
	if mode == CreationModeTemplate {
		teamTemplateID := strings.TrimSpace(input.TeamTemplateID)
		if teamTemplateID == "" {
			return domain.Conversation{}, fmt.Errorf("请选择团队模版")
		}
		teamConfig, err := manager.Resolve(ctx, teamTemplateID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return domain.Conversation{}, fmt.Errorf("未知团队模版: %s", teamTemplateID)
			}
			return domain.Conversation{}, err
		}
		if !domain.TeamUserVisible(teamConfig) {
			return domain.Conversation{}, ErrHiddenTeamTemplateForbidden
		}
		conversationTeam, err = manager.ConversationTeamFromConfig(ctx, teamConfig)
		if err != nil {
			return domain.Conversation{}, err
		}
	} else {
		settings, err := st.GetSettings(ctx)
		if err != nil {
			return domain.Conversation{}, err
		}
		agentTypes := make([]domain.TeamAgentConfig, 0, len(settings.Agents.Items)+1)
		for _, config := range settings.Agents.Items {
			agentType := strings.TrimSpace(config.ID)
			if !domain.AgentRecruitableByTeamLeader(config) {
				continue
			}
			agentTypes = append(agentTypes, domain.TeamAgentConfig{Type: agentType})
		}
		conversationTeam = domain.ConversationTeam{Name: teamName, AgentTypes: agentTypes}
	}
	if _, err := agentmanager.New(st).FindEnabled(ctx, domain.BuiltInTeamLeaderAgentID); err != nil {
		return domain.Conversation{}, fmt.Errorf("内置负责人岗位当前不可用")
	}
	conversationTeam = withMandatoryTeamLeader(conversationTeam)
	participants, err := manager.InitialParticipants(ctx, conversationTeam, now)
	if err != nil {
		return domain.Conversation{}, err
	}

	conversationTeam.Name = teamName
	conversation := domain.Conversation{
		ID:             domain.NewID("conv"),
		Kind:           domain.ConversationKindTeam,
		Title:          teamName,
		NameSource:     nameSource,
		ThreadID:       domain.NewID("thread"),
		Team:           conversationTeam,
		Participants:   participants,
		WorkspacePath:  workspacePath,
		WorkspaceRoots: append([]string(nil), input.WorkspaceRoots...),
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	conversation, err = groups.AssignConversationGroupID(ctx, st, conversation)
	if err != nil {
		return domain.Conversation{}, err
	}
	conversation, err = teams.AssignTeamID(ctx, st, conversation)
	if err != nil {
		return domain.Conversation{}, err
	}
	conversation, err = employees.BindConversationParticipants(ctx, st, conversation, now)
	if err != nil {
		return domain.Conversation{}, err
	}
	if err := st.CreateConversation(ctx, conversation); err != nil {
		return domain.Conversation{}, err
	}
	return conversation, nil
}

// withMandatoryTeamLeader 把内置负责人固定为唯一负责人，并保留其他岗位的招聘配置。
func withMandatoryTeamLeader(team domain.ConversationTeam) domain.ConversationTeam {
	agentTypes := make([]domain.TeamAgentConfig, 0, len(team.AgentTypes)+1)
	agentTypes = append(agentTypes, domain.TeamAgentConfig{
		Type:         domain.BuiltInTeamLeaderAgentID,
		MaxCount:     1,
		InitialCount: 1,
		AutoJoin:     true,
	})
	for _, item := range team.AgentTypes {
		agentType := strings.TrimSpace(item.Type)
		if agentType == "" || agentType == domain.BuiltInTeamLeaderAgentID || agentType == domain.BuiltInExecutiveAssistantAgentID {
			continue
		}
		item.Type = agentType
		agentTypes = append(agentTypes, item)
	}
	team.LeaderAgentType = domain.BuiltInTeamLeaderAgentID
	team.AgentTypes = agentTypes
	return team
}

// NextAutomaticTeamName 按当前普通团队数量生成全公司不重复的临时名称。
func NextAutomaticTeamName(ctx context.Context, st store.Store) (string, error) {
	conversations, err := st.ListConversations(ctx)
	if err != nil {
		return "", err
	}
	used := make(map[string]bool, len(conversations))
	teamCount := 0
	for _, conversation := range conversations {
		if conversation.Kind == domain.ConversationKindCompany {
			continue
		}
		teamCount++
		used[strings.TrimSpace(conversation.Team.Name)] = true
	}
	for number := teamCount + 1; ; number++ {
		name := fmt.Sprintf("团队%d", number)
		if !used[name] {
			return name, nil
		}
	}
}

// NormalizeCreationMode 校验团队创建模式。
func NormalizeCreationMode(value string) (string, error) {
	mode := strings.TrimSpace(value)
	switch mode {
	case CreationModeEmpty, CreationModeTemplate:
		return mode, nil
	default:
		return "", fmt.Errorf("请选择空团队或团队模版")
	}
}

// ValidateTeamName 校验并标准化团队名称。
func ValidateTeamName(requestedName string) (string, error) {
	name := strings.TrimSpace(requestedName)
	if name == "" {
		return "", ErrTeamNameRequired
	}
	return name, nil
}

// EnsureUniqueTeamName 保证同一工作区内不存在同名普通团队。
func EnsureUniqueTeamName(ctx context.Context, st store.Store, workspacePath string, teamName string) error {
	workspacePath = strings.TrimSpace(workspacePath)
	name := strings.TrimSpace(teamName)
	if name == "" {
		return nil
	}
	conversations, err := st.ListConversations(ctx)
	if err != nil {
		return err
	}
	for _, conversation := range conversations {
		if conversation.Kind == domain.ConversationKindCompany {
			continue
		}
		if strings.TrimSpace(conversation.WorkspacePath) == workspacePath && strings.TrimSpace(conversation.Team.Name) == name {
			return fmt.Errorf("%w：%s", ErrDuplicateTeamName, name)
		}
	}
	return nil
}
