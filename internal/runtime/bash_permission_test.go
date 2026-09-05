package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/llm/openai"
	"nocode_go/internal/permissions"
	"nocode_go/internal/store"
	"nocode_go/internal/tools"
)

func TestBashMalformedPermissionsReturnToModelBeforeCorrectedApproval(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("本测试验证 macOS 沙箱中的审批后执行")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	st := store.NewMemoryStore()
	conversation, userMessage := seedConversation(t, ctx, st)
	conversation.WorkspacePath = t.TempDir()
	if err := st.UpdateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	externalFile := filepath.Join(t.TempDir(), "external.txt")
	writeRuntimeTestFile(t, externalFile, "approved")
	marker := filepath.Join(conversation.WorkspacePath, "permission-marker.txt")
	requested := map[string]any{"filesystem": []any{map[string]any{"path": externalFile, "access": "read"}}}

	// 通过真实 HTTP 适配器模拟模型先返回错误数组，再按工具错误改为对象。
	toolResponse := func(id string, permissionValue any) string {
		args, err := json.Marshal(map[string]any{
			"command":               fmt.Sprintf("printf started > permission-marker.txt; cat %q", externalFile),
			"requested_permissions": permissionValue, "justification": "读取工作区外的测试文件",
		})
		if err != nil {
			t.Fatal(err)
		}
		chunk, err := json.Marshal(map[string]any{"choices": []any{map[string]any{
			"delta": map[string]any{"tool_calls": []any{map[string]any{
				"index": 0, "id": id, "type": "function",
				"function": map[string]any{"name": "bash", "arguments": string(args)},
			}}},
			"finish_reason": "tool_calls",
		}}})
		if err != nil {
			t.Fatal(err)
		}
		return "data: " + string(chunk) + "\n\ndata: [DONE]\n\n"
	}
	malformedResponse := toolResponse("call-malformed", []any{requested})
	correctedResponse := toolResponse("call-corrected", requested)
	wantSchema, err := json.Marshal((tools.BashTool{}).Spec().Parameters)
	if err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Tools []struct {
				Function struct {
					Name       string          `json:"name"`
					Parameters json.RawMessage `json:"parameters"`
				} `json:"function"`
			} `json:"tools"`
			Messages []struct {
				ToolCallID string `json:"tool_call_id"`
				Content    any    `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("模型请求解码失败: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if len(request.Tools) != 1 || request.Tools[0].Function.Name != "bash" || !bytes.Equal(request.Tools[0].Function.Parameters, wantSchema) {
			t.Error("工具 schema 在 HTTP 请求中发生改变")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		switch requests.Add(1) {
		case 1:
			fmt.Fprint(w, malformedResponse)
		case 2:
			foundError := false
			for _, message := range request.Messages {
				if message.ToolCallID == "call-malformed" {
					content, _ := message.Content.(string)
					foundError = strings.Contains(content, "requested_permissions") && strings.Contains(content, "命令尚未执行")
				}
			}
			if !foundError {
				t.Error("参数错误没有反馈给模型")
			}
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Errorf("模型纠正参数前命令已执行: %v", err)
			}
			fmt.Fprint(w, correctedResponse)
		default:
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"done\"}}]}\n\ndata: [DONE]\n\n")
		}
	}))
	defer server.Close()
	service := permissions.NewInteractiveService()
	service.AttachStore(st)
	bus := events.NewMemoryBus()
	rt := Runtime{
		LLM: openai.Client{APIKey: "test", BaseURL: server.URL}, Tools: tools.NewStaticRegistry(tools.BashTool{}),
		Store: st, Events: bus, Permissions: service, Limits: Limits{MaxIterations: 4, MaxToolCalls: 4},
	}
	done := make(chan error, 1)
	go func() {
		_, err := rt.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID, ToolPermissionMode: ToolPermissionDefault})
		done <- err
	}()
	permissionPoll := time.NewTicker(10 * time.Millisecond)
	defer permissionPoll.Stop()
	for len(service.List()) == 0 {
		select {
		case err := <-done:
			t.Fatalf("创建审批前运行已结束: %v", err)
		case <-ctx.Done():
			t.Fatal("等待审批超时")
		case <-permissionPoll.C:
		}
	}
	records, err := st.ListPermissionRecords(ctx, domain.PermissionRecordStatePending)
	if err != nil || len(records) != 1 || records[0].Request.ToolCall.ID != "call-corrected" {
		t.Fatalf("仅正确格式应创建待审批记录: records=%#v err=%v", records, err)
	}
	if !hasRuntimeEvent(bus.Events(), domain.EventToolPermissionRequired) {
		t.Fatal("没有发出前端所需的待审批事件")
	}
	runs, err := st.ListRunsByConversation(ctx, conversation.ID)
	if err != nil || len(runs) != 1 || runs[0].Status != domain.RunWaitingPermission {
		t.Fatalf("运行未进入待审批状态: runs=%#v err=%v", runs, err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("批准之前命令已执行: %v", err)
	}
	if _, err := service.ResolveRecord(ctx, records[0].Request.ID, permissions.Decision{Allowed: true, Scope: domain.PermissionGrantOnce}); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("批准后运行未完成")
	}
	if got := readMemoryEvalFile(t, marker); got != "started" {
		t.Fatalf("批准后没有执行命令: %q", got)
	}
	messages, err := st.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	results := map[domain.ID]domain.ToolResult{}
	for _, message := range messages {
		if message.ToolResult != nil {
			results[message.ToolResult.ToolCallID] = *message.ToolResult
		}
	}
	if result := results["call-malformed"]; !result.IsError || !strings.Contains(result.Content, "命令尚未执行") {
		t.Fatalf("错误调用结果不正确: %#v", result)
	}
	if result := results["call-corrected"]; result.IsError || !strings.Contains(result.Content, "approved") {
		t.Fatalf("批准后未能读取外部文件: %#v", result)
	}
	if got := requests.Load(); got != 3 {
		t.Fatalf("模型请求次数=%d，期望 3", got)
	}
}
