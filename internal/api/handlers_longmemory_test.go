package api

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"nocode_go/internal/events"
	"nocode_go/internal/extensions"
	"nocode_go/internal/permissions"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

type testMemoryInspector struct{}

func (testMemoryInspector) ID() string { return "test-memory" }
func (testMemoryInspector) InspectMemory(context.Context) (extensions.MemoryInspectionOverview, error) {
	return extensions.MemoryInspectionOverview{Enabled: true, ActiveGeneration: "generation-a", SummaryTokens: 120, SummaryBudget: 4000}, nil
}
func (testMemoryInspector) ListMemoryFiles(context.Context) ([]extensions.MemoryInspectionFile, error) {
	return []extensions.MemoryInspectionFile{{Path: "MEMORY.md", Bytes: 12}}, nil
}
func (testMemoryInspector) ReadMemoryFile(context.Context, string) (string, error) {
	return "# Task Group: test", nil
}
func (testMemoryInspector) SearchMemoryFiles(context.Context, string, string, int) ([]extensions.MemoryInspectionMatch, error) {
	return []extensions.MemoryInspectionMatch{{Path: "MEMORY.md", LineStart: 1, LineEnd: 1, Snippet: "test"}}, nil
}

func TestLongMemoryInspectionAPI(t *testing.T) {
	registry := extensions.NewRegistry()
	if err := registry.Register(testMemoryInspector{}); err != nil {
		t.Fatal(err)
	}
	memory := store.NewMemoryStore()
	server := NewServer(memory, events.NewMemoryBus(), &runtime.Runtime{Store: memory, Extensions: registry}, permissions.NewInteractiveService())
	for _, testCase := range []struct {
		path, contains string
	}{
		{path: "/api/company/long-memory", contains: `"activeGeneration":"generation-a"`},
		{path: "/api/company/long-memory/file?path=MEMORY.md", contains: "# Task Group: test"},
		{path: "/api/company/long-memory/search?q=test", contains: `"lineStart":1`},
	} {
		response := performJSON(t, server.Routes(), http.MethodGet, testCase.path, nil)
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), testCase.contains) {
			t.Fatalf("%s status=%d body=%s", testCase.path, response.Code, response.Body.String())
		}
	}
}

var _ extensions.MemoryInspectionContributor = testMemoryInspector{}
