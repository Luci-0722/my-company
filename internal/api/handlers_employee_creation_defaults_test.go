package api

import (
	"strings"
	"testing"
)

func TestCustomEmployeeDefaultToolsRemainEditableDefaults(t *testing.T) {
	config := customEmployeeDefaultConfig()
	want := "send_message,read_messages,list_positions,list_employees,register_reminder"
	if got := strings.Join(config.Toolbox.Tools, ","); got != want {
		t.Fatalf("custom employee default tools = %q, want %q", got, want)
	}
	if len(config.Toolbox.ToolGroups) != 0 || len(config.Toolbox.DisabledTools) != 0 {
		t.Fatalf("custom employee defaults should not contain forced groups or disables: %#v", config.Toolbox)
	}
}
