package tools

import (
	"testing"

	"nocode_go/internal/resources"
)

func TestManagedBuiltInTeamToolsAreRegisteredBuiltins(t *testing.T) {
	registered := map[string]bool{}
	for _, tool := range Builtins() {
		registered[tool.Spec().Name] = true
	}
	for _, name := range resources.ManagedBuiltInTeamTools() {
		if !registered[name] {
			t.Fatalf("managed built-in team tool %q is not registered in tools.Builtins()", name)
		}
	}
}
