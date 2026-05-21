package catalog

import "testing"

func TestBuiltinExploreAgentAvailable(t *testing.T) {
	definition, ok := FindAgentDefinition(t.TempDir(), "Explore")
	if !ok {
		t.Fatal("expected builtin Explore agent")
	}
	if definition.ID != "Explore" {
		t.Fatalf("definition.ID = %q", definition.ID)
	}
	if definition.Source != "builtin" {
		t.Fatalf("definition.Source = %q", definition.Source)
	}
}

func TestFindAgentDefinitionCaseInsensitive(t *testing.T) {
	definition, ok := FindAgentDefinition(t.TempDir(), "explore")
	if !ok {
		t.Fatal("expected case-insensitive Explore lookup")
	}
	if definition.ID != "Explore" {
		t.Fatalf("definition.ID = %q", definition.ID)
	}
}
