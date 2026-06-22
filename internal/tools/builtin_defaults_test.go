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
