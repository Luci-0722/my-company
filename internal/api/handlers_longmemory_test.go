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

type testMemoryInspector struct {
	started bool
}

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
func (inspector *testMemoryInspector) StartMemoryExtraction(context.Context) (extensions.MemoryExtractionStart, error) {
	inspector.started = true
	return extensions.MemoryExtractionStart{Started: true, Running: true}, nil
}
func (testMemoryInspector) InspectMemoryAgentSession(context.Context) (extensions.MemoryAgentSession, error) {
	return extensions.MemoryAgentSession{ID: "memory-job-a", Status: "running", Model: "provider/model-a", Iterations: 2}, nil
}

func TestLongMemoryInspectionAPI(t *testing.T) {
	registry := extensions.NewRegistry()
	inspector := &testMemoryInspector{}
	if err := registry.Register(inspector); err != nil {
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
		{path: "/api/company/long-memory/agent-session", contains: `"model":"provider/model-a"`},
	} {
		response := performJSON(t, server.Routes(), http.MethodGet, testCase.path, nil)
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), testCase.contains) {
			t.Fatalf("%s status=%d body=%s", testCase.path, response.Code, response.Body.String())
		}
	}
	response := performJSON(t, server.Routes(), http.MethodPost, "/api/company/long-memory/extract", nil)
	if response.Code != http.StatusAccepted || !inspector.started || !strings.Contains(response.Body.String(), `"running":true`) {
		t.Fatalf("start status=%d started=%v body=%s", response.Code, inspector.started, response.Body.String())
	}
	settingsResponse := performJSON(t, server.Routes(), http.MethodPatch, "/api/company/long-memory/settings", map[string]any{
		"extractModelName": "provider/model-extract", "consolidationModelName": "provider/model-consolidation",
	})
	if settingsResponse.Code != http.StatusOK ||
		!strings.Contains(settingsResponse.Body.String(), `"extractModelName":"provider/model-extract"`) ||
		!strings.Contains(settingsResponse.Body.String(), `"consolidationModelName":"provider/model-consolidation"`) {
		t.Fatalf("settings status=%d body=%s", settingsResponse.Code, settingsResponse.Body.String())
	}
	partialResponse := performJSON(t, server.Routes(), http.MethodPatch, "/api/company/long-memory/settings", map[string]any{"extractModelName": "provider/model-extract-2"})
	if partialResponse.Code != http.StatusOK ||
		!strings.Contains(partialResponse.Body.String(), `"extractModelName":"provider/model-extract-2"`) ||
		!strings.Contains(partialResponse.Body.String(), `"consolidationModelName":"provider/model-consolidation"`) {
		t.Fatalf("partial settings status=%d body=%s", partialResponse.Code, partialResponse.Body.String())
	}
}

var _ extensions.MemoryInspectionContributor = (*testMemoryInspector)(nil)
var _ extensions.MemoryExtractionContributor = (*testMemoryInspector)(nil)
var _ extensions.MemoryAgentInspectionContributor = (*testMemoryInspector)(nil)
