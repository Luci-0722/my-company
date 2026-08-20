package tools

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"nocode_go/internal/application/teamcreation"
	"nocode_go/internal/application/teamdeletion"
	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

func TestTeamManagementToolSpecs(t *testing.T) {
	for _, tool := range []Tool{ListTeamTemplatesTool{}, ListTeamsTool{}} {
		spec := tool.Spec()
		if spec.PermissionMode != PermissionNone {
			t.Fatalf("tool %s permission = %q", spec.Name, spec.PermissionMode)
		}
		if required, ok := spec.Parameters["required"]; ok {
			t.Fatalf("tool %s should not require parameters: %#v", spec.Name, required)
		}
	}
	spec := (CreateTeamTool{}).Spec()
	required, _ := spec.Parameters["required"].([]string)
	want := []string{"team_template_id", "team_name", "workspace_path"}
	if !reflect.DeepEqual(required, want) {
		t.Fatalf("create_team required = %#v, want %#v", required, want)
	}
	deleteSpec := (DeleteTeamTool{}).Spec()
	deleteRequired, _ := deleteSpec.Parameters["required"].([]string)
	if !reflect.DeepEqual(deleteRequired, []string{"team_id"}) {
		t.Fatalf("delete_team required = %#v", deleteRequired)
	}
	if deleteSpec.PermissionMode != PermissionAsk {
		t.Fatalf("delete_team permission = %q", deleteSpec.PermissionMode)
	}
}

func TestListTeamTemplatesFiltersHiddenAndDisabledTemplates(t *testing.T) {
	ctx := context.Background()
	st := teamManagementStore(t, ctx)
	result, err := (ListTeamTemplatesTool{}).Execute(ctx, Execution{
		Store: st,
		Call:  domain.ToolCall{ID: "call-list-templates", Name: ListTeamTemplatesToolName, Arguments: map[string]any{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Templates []teamTemplateSummary `json:"team_templates"`
	}
	if err := json.Unmarshal([]byte(result.Content), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Templates) != 1 {
		t.Fatalf("templates = %#v", payload.Templates)
	}
	template := payload.Templates[0]
	if template.TeamTemplateID != "dev" || template.Name != "开发团队模版" || !template.IsDefault {
		t.Fatalf("template = %#v", template)
	}
}

func TestListTeamsOnlyReturnsOrdinaryTeamConversations(t *testing.T) {
	ctx := context.Background()
	st := teamManagementStore(t, ctx)
	now := time.Now().UTC()
	for _, conversation := range []domain.Conversation{
		{ID: "conv-team", TeamID: "T0002", Kind: domain.ConversationKindTeam, Team: domain.ConversationTeam{TemplateID: "dev", Name: "空团队"}, WorkspacePath: "/work/team", CreatedAt: now, UpdatedAt: now},
		{ID: "conv-company", TeamID: "T0001", Kind: domain.ConversationKindCompany, Team: domain.ConversationTeam{TemplateID: "company_office", Name: "董事长办公室"}, WorkspacePath: "/work/company", CreatedAt: now, UpdatedAt: now},
		{ID: "conv-legacy", TeamID: "T0003", Team: domain.ConversationTeam{TemplateID: "dev", Name: "未标记会话"}, WorkspacePath: "/work/legacy", CreatedAt: now, UpdatedAt: now},
	} {
		if err := st.CreateConversation(ctx, conversation); err != nil {
			t.Fatal(err)
		}
	}
	result, err := (ListTeamsTool{}).Execute(ctx, Execution{
		Store: st,
		Call:  domain.ToolCall{ID: "call-list-teams", Name: ListTeamsToolName, Arguments: map[string]any{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Teams []teamSummary `json:"teams"`
	}
	if err := json.Unmarshal([]byte(result.Content), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Teams) != 1 || payload.Teams[0].TeamID != "T0002" || payload.Teams[0].TeamName != "空团队" {
		t.Fatalf("teams = %#v", payload.Teams)
	}
}

func TestCreateTeamUsesTemplateWithoutCallerIdentityCheck(t *testing.T) {
	ctx := context.Background()
	st := teamManagementStore(t, ctx)
	exec := Execution{
		Store:       st,
		AgentConfig: domain.AgentConfig{ID: "ordinary-worker", Name: "普通员工"},
		Call: domain.ToolCall{ID: "call-create-team", Name: CreateTeamToolName, Arguments: map[string]any{
			"team_template_id": "dev",
			"team_name":        "支付重构团队",
			"workspace_path":   "/work/payment",
		}},
	}
	result, err := (CreateTeamTool{}).Execute(ctx, exec)
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Team teamSummary `json:"team"`
	}
	if err := json.Unmarshal([]byte(result.Content), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Team.TeamID == "" || payload.Team.TeamName != "支付重构团队" || payload.Team.TeamTemplateID != "dev" || payload.Team.WorkspacePath != "/work/payment" {
		t.Fatalf("team = %#v", payload.Team)
	}
	conversations, err := st.ListConversations(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(conversations) != 1 {
		t.Fatalf("conversations = %#v", conversations)
	}
	conversation := conversations[0]
	if conversation.GroupID == "" || len(conversation.Participants) != 2 || conversation.Participants[0].Type != domain.BuiltInTeamLeaderAgentID || !conversation.Participants[0].IsLeader || conversation.Participants[0].EmployeeID == "" || conversation.Participants[1].IsLeader {
		t.Fatalf("conversation = %#v", conversation)
	}
	employees, err := st.ListEmployees(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(employees) != 2 || employees[0].TeamID != conversation.TeamID || employees[0].Role != domain.EmployeeRoleTeamLeader || employees[1].Role != domain.EmployeeRoleEmployee {
		t.Fatalf("employees = %#v", employees)
	}
}

func TestCreateTeamValidatesRequiredFieldsAndTemplate(t *testing.T) {
	ctx := context.Background()
	for _, test := range []struct {
		name      string
		arguments map[string]any
		want      string
	}{
		{name: "template", arguments: map[string]any{"team_name": "团队", "workspace_path": "/work"}, want: "请选择团队模版"},
		{name: "name", arguments: map[string]any{"team_template_id": "dev", "workspace_path": "/work"}, want: "请输入团队名称"},
		{name: "workspace", arguments: map[string]any{"team_template_id": "dev", "team_name": "团队"}, want: "请输入团队工作路径"},
		{name: "unknown", arguments: map[string]any{"team_template_id": "missing", "team_name": "团队", "workspace_path": "/work"}, want: "未知团队模版: missing"},
		{name: "hidden", arguments: map[string]any{"team_template_id": "company_office", "team_name": "团队", "workspace_path": "/work"}, want: "创建团队不能选择隐藏团队模版"},
	} {
		t.Run(test.name, func(t *testing.T) {
			st := teamManagementStore(t, ctx)
			_, err := (CreateTeamTool{}).Execute(ctx, Execution{
				Store: st,
				Call:  domain.ToolCall{ID: "call-create", Name: CreateTeamToolName, Arguments: test.arguments},
			})
			if err == nil || err.Error() != test.want {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestCreateTeamRejectsDuplicateNameInSameWorkspace(t *testing.T) {
	ctx := context.Background()
	st := teamManagementStore(t, ctx)
	call := domain.ToolCall{ID: "call-create", Name: CreateTeamToolName, Arguments: map[string]any{
		"team_template_id": "dev",
		"team_name":        "重复团队",
		"workspace_path":   "/work/project",
	}}
	if _, err := (CreateTeamTool{}).Execute(ctx, Execution{Store: st, Call: call}); err != nil {
		t.Fatal(err)
	}
	_, err := (CreateTeamTool{}).Execute(ctx, Execution{Store: st, Call: call})
	if !errors.Is(err, teamcreation.ErrDuplicateTeamName) {
		t.Fatalf("error = %v", err)
	}
}

func TestDeleteTeamDeletesHistoryEmployeesAndClearsSession(t *testing.T) {
	ctx := context.Background()
	st := teamManagementStore(t, ctx)
	createCall := domain.ToolCall{ID: "call-create", Name: CreateTeamToolName, Arguments: map[string]any{
		"team_template_id": "dev", "team_name": "待删除团队", "workspace_path": "/work/delete",
	}}
	if _, err := (CreateTeamTool{}).Execute(ctx, Execution{Store: st, Call: createCall}); err != nil {
		t.Fatal(err)
	}
	conversations, err := st.ListConversations(ctx)
	if err != nil || len(conversations) != 1 {
		t.Fatalf("conversations = %#v, error = %v", conversations, err)
	}
	target := conversations[0]
	var deletedSessionID domain.ID
	result, err := (DeleteTeamTool{}).Execute(ctx, Execution{
		Store:         st,
		Conversation:  domain.Conversation{ID: "conv-company", Kind: domain.ConversationKindCompany},
		AgentConfig:   domain.AgentConfig{ID: "ordinary-worker", Name: "普通员工"},
		DeleteSession: func(conversationID domain.ID) { deletedSessionID = conversationID },
		Call:          domain.ToolCall{ID: "call-delete", Name: DeleteTeamToolName, Arguments: map[string]any{"team_id": target.TeamID}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Deleted bool        `json:"deleted"`
		Team    teamSummary `json:"team"`
	}
	if err := json.Unmarshal([]byte(result.Content), &payload); err != nil {
		t.Fatal(err)
	}
	if !payload.Deleted || payload.Team.TeamID != target.TeamID || deletedSessionID != target.ID {
		t.Fatalf("payload = %#v, deleted session = %q", payload, deletedSessionID)
	}
	if _, err := st.GetConversation(ctx, target.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetConversation() error = %v", err)
	}
	employees, err := st.ListEmployees(ctx)
	if err != nil || len(employees) != 0 {
		t.Fatalf("employees = %#v, error = %v", employees, err)
	}
}

func TestDeleteTeamRejectsMissingProtectedAndCurrentTeam(t *testing.T) {
	ctx := context.Background()
	t.Run("missing id", func(t *testing.T) {
		_, err := (DeleteTeamTool{}).Execute(ctx, Execution{Store: teamManagementStore(t, ctx), Call: domain.ToolCall{Name: DeleteTeamToolName, Arguments: map[string]any{}}})
		if !errors.Is(err, teamdeletion.ErrTeamIDRequired) {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("unknown team", func(t *testing.T) {
		_, err := (DeleteTeamTool{}).Execute(ctx, Execution{Store: teamManagementStore(t, ctx), Call: domain.ToolCall{Name: DeleteTeamToolName, Arguments: map[string]any{"team_id": "T9999"}}})
		if !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("company office", func(t *testing.T) {
		st := teamManagementStore(t, ctx)
		now := time.Now().UTC()
		if err := st.CreateConversation(ctx, domain.Conversation{ID: "conv-company", TeamID: "T0001", Kind: domain.ConversationKindCompany, Team: domain.ConversationTeam{Name: "董事长办公室"}, CreatedAt: now, UpdatedAt: now}); err != nil {
			t.Fatal(err)
		}
		_, err := (DeleteTeamTool{}).Execute(ctx, Execution{Store: st, Call: domain.ToolCall{Name: DeleteTeamToolName, Arguments: map[string]any{"team_id": "T0001"}}})
		if !errors.Is(err, teamdeletion.ErrProtectedConversation) {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("current team", func(t *testing.T) {
		st := teamManagementStore(t, ctx)
		now := time.Now().UTC()
		conversation := domain.Conversation{ID: "conv-team", TeamID: "T0002", Kind: domain.ConversationKindTeam, Team: domain.ConversationTeam{Name: "当前团队"}, CreatedAt: now, UpdatedAt: now}
		if err := st.CreateConversation(ctx, conversation); err != nil {
			t.Fatal(err)
		}
		_, err := (DeleteTeamTool{}).Execute(ctx, Execution{Store: st, Conversation: conversation, Call: domain.ToolCall{Name: DeleteTeamToolName, Arguments: map[string]any{"team_id": "T0002"}}})
		if err == nil || err.Error() != "不能在当前团队会话中删除自身团队，请从其他会话执行" {
			t.Fatalf("error = %v", err)
		}
	})
}

func teamManagementStore(t *testing.T, ctx context.Context) *store.MemoryStore {
	t.Helper()
	st := store.NewMemoryStore()
	visible := true
	hidden := false
	settings := domain.DefaultSettings()
	settings.Agents.Items = []domain.AgentConfig{{
		ID: "leader", Name: "负责人", Enabled: true, UserVisible: &visible,
	}}
	settings.Teams = domain.TeamSettings{
		DefaultTeamTemplateID: "dev",
		Items: []domain.TeamConfig{
			{ID: "dev", Name: "开发团队模版", Description: "负责研发交付", Enabled: true, UserVisible: &visible, LeaderAgentType: "leader", AgentTypes: []domain.TeamAgentConfig{{Type: "leader", InitialCount: 1, AutoJoin: true}}},
			{ID: "company_office", Name: "董事长办公室", Enabled: true, UserVisible: &hidden, LeaderAgentType: "leader", AgentTypes: []domain.TeamAgentConfig{{Type: "leader", InitialCount: 1, AutoJoin: true}}},
			{ID: "disabled", Name: "停用模版", Enabled: false, UserVisible: &visible, LeaderAgentType: "leader", AgentTypes: []domain.TeamAgentConfig{{Type: "leader", InitialCount: 1, AutoJoin: true}}},
		},
	}
	if err := st.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	return st
}
