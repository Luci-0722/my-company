package teammanager

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"
	"time"

	"nocode_go/internal/agentmanager"
	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

// Manager 负责读取和实例化团队配置。
type Manager struct {
	store store.Store
}

// New 创建团队配置管理器。
func New(store store.Store) Manager {
	return Manager{store: store}
}

// Resolve 返回请求的团队模板；requestedTemplateID 为空时使用用户默认团队模板。
func (m Manager) Resolve(ctx context.Context, requestedTemplateID string) (domain.TeamConfig, error) {
	settings, err := m.settings(ctx)
	if err != nil {
		return domain.TeamConfig{}, err
	}
	teamTemplateID := strings.TrimSpace(requestedTemplateID)
	if teamTemplateID == "" {
		teamTemplateID = strings.TrimSpace(settings.Teams.DefaultTeamTemplateID)
	}
	return findEnabled(settings.Teams.Items, teamTemplateID)
}

// ExistsEnabled 判断指定团队模板是否已启用。
func (m Manager) ExistsEnabled(ctx context.Context, teamTemplateID string) bool {
	_, err := m.Resolve(ctx, teamTemplateID)
	return err == nil
}

// ConversationTeamFromConfig 按团队配置创建会话团队快照。
func (m Manager) ConversationTeamFromConfig(ctx context.Context, config domain.TeamConfig) (domain.ConversationTeam, error) {
	if strings.TrimSpace(config.ID) == "" {
		return domain.ConversationTeam{}, fmt.Errorf("team template id is required")
	}
	agentManager := agentmanager.New(m.store)
	agentTypes := make([]domain.TeamAgentConfig, 0, len(config.AgentTypes))
	seen := map[string]bool{}
	for _, member := range config.AgentTypes {
		agentType := strings.TrimSpace(member.Type)
		if agentType == "" || seen[agentType] {
			continue
		}
		seen[agentType] = true
		agentConfig, err := agentManager.FindEnabled(ctx, agentType)
		if err != nil {
			return domain.ConversationTeam{}, fmt.Errorf("unknown Agent type in team %s: %s", config.ID, agentType)
		}
		agentTypes = append(agentTypes, domain.TeamAgentConfig{Type: agentConfig.ID, MaxCount: member.MaxCount, InitialCount: member.InitialCount, AutoJoin: member.AutoJoin})
	}
	if len(agentTypes) == 0 {
		return domain.ConversationTeam{}, fmt.Errorf("team has no enabled Agent: %s", config.ID)
	}
	leaderAgentType := strings.TrimSpace(config.LeaderAgentType)
	if leaderAgentType == "" {
		leaderAgentType = agentTypes[0].Type
	}
	if !hasAgentType(agentTypes, leaderAgentType) {
		return domain.ConversationTeam{}, fmt.Errorf("team leader Agent type is not recruitable: %s", leaderAgentType)
	}
	return domain.ConversationTeam{
		TemplateID:            config.ID,
		Name:                  config.Name,
		Description:           config.Description,
		CollaborationProtocol: config.CollaborationProtocol,
		LeaderAgentType:       leaderAgentType,
		AgentTypes:            agentTypes,
	}, nil
}

// InitialParticipants 按团队配置创建会话初始参与者，团队负责人始终自动招聘。
func (m Manager) InitialParticipants(ctx context.Context, team domain.ConversationTeam, now time.Time) ([]domain.ConversationAgent, error) {
	orderedTypes := initialAgentTypes(team)
	if len(orderedTypes) == 0 {
		return nil, fmt.Errorf("team has no leader Agent: %s", team.TemplateID)
	}
	agentManager := agentmanager.New(m.store)
	participants := make([]domain.ConversationAgent, 0, len(orderedTypes))
	leaderAssigned := false
	for _, agentType := range orderedTypes {
		config, err := agentManager.FindEnabled(ctx, agentType)
		if err != nil {
			return nil, err
		}
		participant := NewParticipant(config, participants, now)
		if agentType == team.LeaderAgentType && !leaderAssigned {
			participant.IsLeader = true
			leaderAssigned = true
		}
		participants = append(participants, participant)
	}
	return participants, nil
}

// NewParticipant 从 Agent 类型配置招聘一个新的会话参与者。
func NewParticipant(config domain.AgentConfig, existing []domain.ConversationAgent, now time.Time) domain.ConversationAgent {
	appearance := randomOfficeAppearance()
	return domain.ConversationAgent{
		ID:          shortParticipantID(config.ID),
		Type:        config.ID,
		Name:        uniqueParticipantName(existing),
		Title:       config.Name,
		Description: config.Description,
		Appearance:  appearance,
		Gender:      domain.EmployeeGenderFromAppearance(appearance),
		JoinedAt:    now,
	}
}

func (m Manager) settings(ctx context.Context) (domain.Settings, error) {
	if m.store == nil {
		return domain.Settings{}, fmt.Errorf("missing store")
	}
	return m.store.GetSettings(ctx)
}

func findEnabled(teams []domain.TeamConfig, teamTemplateID string) (domain.TeamConfig, error) {
	teamTemplateID = strings.TrimSpace(teamTemplateID)
	for _, team := range teams {
		if team.ID == teamTemplateID && team.Enabled {
			return team, nil
		}
	}
	return domain.TeamConfig{}, store.ErrNotFound
}

func hasAgentType(agentTypes []domain.TeamAgentConfig, agentType string) bool {
	agentType = strings.TrimSpace(agentType)
	for _, item := range agentTypes {
		if item.Type == agentType {
			return true
		}
	}
	return false
}

func initialAgentTypes(team domain.ConversationTeam) []string {
	ordered := make([]string, 0, len(team.AgentTypes))
	leaderAgentType := strings.TrimSpace(team.LeaderAgentType)
	if leaderAgentType != "" {
		ordered = append(ordered, leaderAgentType)
	}
	for _, item := range team.AgentTypes {
		agentType := strings.TrimSpace(item.Type)
		if agentType == "" || !item.AutoJoin {
			continue
		}
		count := item.InitialCount
		if count <= 0 {
			count = 1
		}
		if agentType == leaderAgentType {
			count--
		}
		for index := 0; index < count; index++ {
			ordered = append(ordered, agentType)
		}
	}
	return ordered
}

func shortParticipantID(agentType string) string {
	const alphabet = "23456789abcdefghijkmnpqrstuvwxyz"
	var builder strings.Builder
	builder.Grow(6)
	limit := big.NewInt(int64(len(alphabet)))
	for builder.Len() < 6 {
		index, err := rand.Int(rand.Reader, limit)
		if err != nil {
			panic(err)
		}
		builder.WriteByte(alphabet[index.Int64()])
	}
	agentType = strings.TrimSpace(agentType)
	if agentType == "" {
		return builder.String()
	}
	return agentType + "-" + builder.String()
}

func uniqueParticipantName(existing []domain.ConversationAgent) string {
	used := make(map[string]bool, len(existing))
	for _, participant := range existing {
		used[strings.TrimSpace(participant.Name)] = true
	}
	for attempts := 0; attempts < len(participantNames)*2; attempts++ {
		name := participantNames[randomIndex(len(participantNames))]
		if !used[name] {
			return name
		}
	}
	for index := 1; ; index++ {
		name := fmt.Sprintf("成员%d", index)
		if !used[name] {
			return name
		}
	}
}

func randomIndex(length int) int {
	if length <= 1 {
		return 0
	}
	index, err := rand.Int(rand.Reader, big.NewInt(int64(length)))
	if err != nil {
		panic(err)
	}
	return int(index.Int64())
}

func randomOfficeAppearance() string {
	return officeAppearances[randomIndex(len(officeAppearances))]
}

var officeAppearances = []string{
	"style-01",
	"style-02",
	"style-03",
	"style-04",
	"style-05",
	"style-06",
	"style-07",
	"style-08",
}

var participantNames = []string{
	"林舟", "许然", "沈知", "陆衡", "周屿", "陈序", "顾言", "叶澜",
	"宋临", "韩越", "秦川", "程一", "苏简", "姜宁", "唐亦", "温言",
	"梁辰", "何安", "赵禾", "方远", "夏清", "江晚", "罗森", "白景",
	"林澈", "许知", "沈砚", "陆遥", "周眠", "陈越", "顾南", "叶序",
	"宋禾", "韩舟", "秦野", "程澈", "苏眠", "姜越", "唐宁", "温澈",
	"梁序", "何舟", "赵远", "方知", "夏禾", "江澈", "罗予", "白宁",
	"谢迟", "魏然", "薛青", "孟舟", "邵临", "贺远", "傅安", "戴序",
	"钟澈", "乔一", "严知", "尹川", "邱禾", "黎序", "段宁", "夏予",
	"陆青", "沈禾", "许舟", "林远", "周安", "陈澈", "顾眠", "叶川",
	"宋予", "韩知", "秦序", "程野", "苏澈", "姜舟", "唐远", "温宁",
	"梁予", "何澈", "赵青", "方眠", "谢知", "魏舟", "薛远", "孟宁",
	"邵禾", "贺川", "傅序", "戴安", "钟予", "乔澈", "严舟", "尹远",
	"邱宁", "黎禾", "段澈", "夏序", "陆予", "沈青", "许安", "林眠",
	"周澈", "陈知", "顾舟", "叶远", "宋安", "韩眠", "秦禾", "程宁",
	"苏予", "姜澈", "唐知", "温舟", "梁远", "何眠", "赵序", "方安",
	"谢禾", "魏澈", "薛予", "孟远", "邵宁", "贺知", "傅舟", "戴澈",
	"钟安", "乔眠", "严禾", "尹序", "邱远", "黎知", "段舟", "夏宁",
}
