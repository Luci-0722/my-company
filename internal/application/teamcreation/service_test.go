package teamcreation

import (
	"testing"

	"nocode_go/internal/domain"
)

func TestWithMandatoryTeamLeaderNormalizesSystemRoles(t *testing.T) {
	team := withMandatoryTeamLeader(domain.ConversationTeam{
		LeaderAgentType: "002",
		AgentTypes: []domain.TeamAgentConfig{
			{Type: "001", MaxCount: 9},
			{Type: "005", AutoJoin: true},
			{Type: "004"},
			{Type: "002", AutoJoin: true},
		},
	})
	if team.LeaderAgentType != domain.BuiltInTeamLeaderAgentID {
		t.Fatalf("leaderAgentType = %q", team.LeaderAgentType)
	}
	if len(team.AgentTypes) != 3 {
		t.Fatalf("agentTypes = %#v", team.AgentTypes)
	}
	leader := team.AgentTypes[0]
	if leader.Type != domain.BuiltInTeamLeaderAgentID || leader.MaxCount != 1 || leader.InitialCount != 1 || !leader.AutoJoin {
		t.Fatalf("leader position = %#v", leader)
	}
	if team.AgentTypes[1].Type != "004" || team.AgentTypes[2].Type != "002" {
		t.Fatalf("ordinary positions = %#v", team.AgentTypes[1:])
	}
}
