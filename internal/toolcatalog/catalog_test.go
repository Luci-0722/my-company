package toolcatalog

import "testing"

func TestExpandToolsAddsGroupToolsAndRequiredTools(t *testing.T) {
	got := ExpandTools(Toolbox{
		ToolGroups: []string{"workspace_read"},
	})
	for _, want := range []string{"read", "glob", "grep", "send_message", "read_message", "list_positions", "list_employees", "register_reminder"} {
		if !contains(got, want) {
			t.Fatalf("expanded tools should include %q: %#v", want, got)
		}
	}
	if contains(got, "write") {
		t.Fatalf("workspace_read should not include write: %#v", got)
	}
}

func TestExpandToolsDoesNotDisableRequiredTools(t *testing.T) {
	got := ExpandTools(Toolbox{
		DisabledTools: []string{"send_message", "register_reminder"},
	})
	for _, want := range []string{"send_message", "register_reminder"} {
		if !contains(got, want) {
			t.Fatalf("required tool %q should not be disabled: %#v", want, got)
		}
	}
}

func TestExpandToolsAppliesDisabledToolsWhenWildcardIsConfigured(t *testing.T) {
	got := ExpandTools(Toolbox{
		Tools:         []string{"*"},
		DisabledTools: []string{"write"},
	})
	if contains(got, "*") {
		t.Fatalf("wildcard should be expanded when disabledTools are configured: %#v", got)
	}
	if contains(got, "write") {
		t.Fatalf("disabled non-required tool should be removed: %#v", got)
	}
	if !contains(got, "send_message") {
		t.Fatalf("required tool should remain enabled: %#v", got)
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

func TestTeamManagementGroupExpandsTeamTools(t *testing.T) {
	tools := ExpandTools(Toolbox{ToolGroups: []string{"team_management"}})
	for _, want := range []string{"list_team_templates", "list_teams", "create_team", "delete_team"} {
		if !contains(tools, want) {
			t.Fatalf("team_management tools = %#v, want %q", tools, want)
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
