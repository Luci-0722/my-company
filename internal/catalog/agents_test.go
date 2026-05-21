package catalog

import "testing"

func TestBuiltinAgentsAvailable(t *testing.T) {
	want := map[string]bool{
		"Explore":         false,
		"Plan":            false,
		"general-purpose": false,
		"verification":    false,
	}
	definitions, err := DiscoverAgentDefinitions(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, definition := range definitions {
		if _, ok := want[definition.ID]; ok {
			if definition.Source != "builtin" {
				t.Fatalf("%s source = %q", definition.ID, definition.Source)
			}
			want[definition.ID] = true
		}
	}
	for id, found := range want {
		if !found {
			t.Fatalf("expected builtin agent %q in %#v", id, definitions)
		}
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
