package tools

import (
	"testing"

	"nocode_go/internal/toolcatalog"
)

func TestRequiredTeamToolsAreRegisteredBuiltins(t *testing.T) {
	registered := map[string]bool{}
	for _, tool := range Builtins() {
		registered[tool.Spec().Name] = true
	}
	for _, name := range toolcatalog.RequiredTools() {
		if !registered[name] {
			t.Fatalf("required team tool %q is not registered in tools.Builtins()", name)
		}
	}
}

func TestLocalPerceptionToolsAreRegisteredBuiltins(t *testing.T) {
	registered := map[string]bool{}
	for _, tool := range Builtins() {
		registered[tool.Spec().Name] = true
	}
	for _, name := range []string{"capture_screen", "capture_camera"} {
		if !registered[name] {
			t.Fatalf("local perception tool %q is not registered in tools.Builtins()", name)
		}
	}
}

func TestTeamManagementToolsAreRegisteredBuiltins(t *testing.T) {
	registered := map[string]bool{}
	for _, tool := range Builtins() {
		registered[tool.Spec().Name] = true
	}
	for _, name := range []string{ListTeamTemplatesToolName, ListTeamsToolName, CreateTeamToolName, DeleteTeamToolName} {
		if !registered[name] {
			t.Fatalf("team management tool %q is not registered in tools.Builtins()", name)
		}
	}
}
