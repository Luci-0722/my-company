package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"nocode_go/internal/domain"
	"nocode_go/internal/tools"
)

func TestLoadToolsAndCallStdioServer(t *testing.T) {
	command := os.Args[0]
	args := []string{"-test.run=TestMCPHelperProcess", "--"}
	settings := domain.McpSettings{Servers: []domain.McpServerSettings{{
		Name:    "local",
		Command: command,
		Args:    args,
		Enabled: true,
		Env:     []domain.McpEnvItem{{Name: "GO_WANT_HELPER_PROCESS", Value: "1"}},
	}}}

	loaded, err := LoadTools(context.Background(), settings)
	if err != nil {
		t.Fatalf("LoadTools() error = %v", err)
	}
	if len(loaded) != 1 {
		t.Fatalf("tools length = %d", len(loaded))
	}
	spec := loaded[0].Spec()
	if spec.Name != "local__echo" {
		t.Fatalf("tool name = %q", spec.Name)
	}
	result, err := loaded[0].Execute(context.Background(), tools.Execution{
		Call: domain.ToolCall{
			ID:        "tool-1",
			Name:      spec.Name,
			Arguments: map[string]any{"text": "hello"},
		},
	})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result.Content != "echo: hello" {
		t.Fatalf("content = %q", result.Content)
	}
}

func TestMCPHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}
	reader := bufio.NewReader(os.Stdin)
	for {
		raw, err := readFrame(reader)
		if err != nil {
			os.Exit(0)
		}
		var request struct {
			ID     int64           `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal(raw, &request); err != nil {
			os.Exit(2)
		}
		var result any
		switch request.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": "2024-11-05", "capabilities": map[string]any{}, "serverInfo": map[string]any{"name": "test"}}
		case "tools/list":
			result = map[string]any{"tools": []map[string]any{{
				"name":        "echo",
				"description": "Echo text.",
				"inputSchema": map[string]any{
					"type":       "object",
					"properties": map[string]any{"text": map[string]any{"type": "string"}},
				},
			}}}
		case "tools/call":
			var params struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			}
			_ = json.Unmarshal(request.Params, &params)
			result = map[string]any{"content": []map[string]any{{"type": "text", "text": "echo: " + strings.TrimSpace(fmt.Sprint(params.Arguments["text"]))}}}
		default:
			result = map[string]any{}
		}
		writeHelperResponse(request.ID, result)
	}
}

func writeHelperResponse(id int64, result any) {
	payload, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
	fmt.Fprintf(os.Stdout, "Content-Length: %d\r\n\r\n%s", len(payload), payload)
}

func TestCommandContextAvailable(t *testing.T) {
	if _, err := exec.LookPath(os.Args[0]); err != nil {
		t.Fatalf("test binary missing: %v", err)
	}
}
