package toolcatalog

import "testing"

func TestExpandToolsAddsOnlyConfiguredGroupTools(t *testing.T) {
	got := ExpandTools(Toolbox{
		ToolGroups: []string{"workspace_read"},
	})
	for _, want := range []string{"read", "glob", "grep"} {
		if !contains(got, want) {
			t.Fatalf("expanded tools should include %q: %#v", want, got)
		}
	}
	for _, unwanted := range []string{"write", "send_message", "register_reminder"} {
		if contains(got, unwanted) {
			t.Fatalf("workspace_read should not include %q: %#v", unwanted, got)
		}
	}
}

func TestExpandToolsDisablesAnyConfiguredTool(t *testing.T) {
	got := ExpandTools(Toolbox{
		ToolGroups:    []string{"team", "reminder_task"},
		DisabledTools: []string{"send_message", "register_reminder"},
	})
	for _, disabled := range []string{"send_message", "register_reminder"} {
		if contains(got, disabled) {
			t.Fatalf("disabled tool %q should be removed: %#v", disabled, got)
		}
	}
	if !contains(got, "list_reminders") {
		t.Fatalf("other configured group tools should remain enabled: %#v", got)
	}
}

func TestExpandToolsAppliesDisabledToolsWhenWildcardIsConfigured(t *testing.T) {
	got := ExpandTools(Toolbox{
		Tools:         []string{"*"},
		DisabledTools: []string{"write", "send_message"},
	})
	if contains(got, "*") {
		t.Fatalf("wildcard should be expanded when disabledTools are configured: %#v", got)
	}
	if contains(got, "write") {
		t.Fatalf("disabled tool should be removed: %#v", got)
	}
	if contains(got, "send_message") {
		t.Fatalf("disabled team tool should be removed: %#v", got)
	}
}

func TestExpandToolsKeepsWildcardWhenNothingIsDisabled(t *testing.T) {
	got := ExpandTools(Toolbox{Tools: []string{"*"}})
	if len(got) != 1 || got[0] != "*" {
		t.Fatalf("wildcard should be preserved without disabledTools: %#v", got)
	}
}

func TestLocalPerceptionGroupExpandsCaptureTools(t *testing.T) {
	tools := ExpandTools(Toolbox{ToolGroups: []string{"local_perception"}})
	for _, want := range []string{"capture_screen", "capture_camera"} {
		if !contains(tools, want) {
			t.Fatalf("local_perception tools = %#v, want %q", tools, want)
		}
	}
}

func TestAudioRecordingGroupExpandsRecordingTools(t *testing.T) {
	tools := ExpandTools(Toolbox{ToolGroups: []string{"audio_recording"}})
	for _, want := range []string{"start_audio_recording", "audio_recording_status", "stop_audio_recording", "read_audio_transcript"} {
		if !contains(tools, want) {
			t.Fatalf("audio_recording tools = %#v, want %q", tools, want)
		}
	}
}

func TestAudioSpeakingGroupExpandsSpeakText(t *testing.T) {
	tools := ExpandTools(Toolbox{ToolGroups: []string{"audio_speaking"}})
	if !contains(tools, "speak_text") {
		t.Fatalf("audio_speaking tools = %#v", tools)
	}
}

func TestMemoryToolsHaveDedicatedExtensionManagedGroup(t *testing.T) {
	for _, name := range []string{"memory_list", "memory_read", "memory_search"} {
		meta := Meta(name)
		if meta.GroupID != "memory" || !meta.ExtensionManaged || meta.DisplayName == name || meta.Description == name {
			t.Fatalf("memory tool %q metadata = %#v", name, meta)
		}
	}
}

func TestTeamManagementGroupExpandsTeamTools(t *testing.T) {
	tools := ExpandTools(Toolbox{ToolGroups: []string{"team_management"}})
	for _, want := range []string{"list_team_templates", "list_teams", "create_team", "delete_team"} {
		if !contains(tools, want) {
			t.Fatalf("team_management tools = %#v, want %q", tools, want)
		}
	}
}

func TestTeamBoardManageGroupExpandsDynamicUpdateTools(t *testing.T) {
	tools := ExpandTools(Toolbox{ToolGroups: []string{"team_board_manage"}})
	for _, want := range []string{"team_task_manage_create", "team_task_update", "team_task_dependencies_update", "team_task_assign"} {
		if !contains(tools, want) {
			t.Fatalf("team_board_manage tools = %#v, want %q", tools, want)
		}
	}
}

func TestTeamGroupExpandsEmployeeStatusTool(t *testing.T) {
	tools := ExpandTools(Toolbox{ToolGroups: []string{"team"}})
	for _, want := range []string{"list_employees", "read_employee", "send_message"} {
		if !contains(tools, want) {
			t.Fatalf("team tools = %#v, want %q", tools, want)
		}
	}
}

func TestLocalPerceptionToolsAreOptional(t *testing.T) {
	tools := ExpandTools(Toolbox{})
	for _, unexpected := range []string{"capture_screen", "capture_camera"} {
		if contains(tools, unexpected) {
			t.Fatalf("default tools = %#v, should not include %q", tools, unexpected)
		}
	}
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
