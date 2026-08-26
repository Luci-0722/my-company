package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/permissions"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

func seedRewriteAPI(t *testing.T, ctx context.Context, mem *store.MemoryStore, conversationID, turnID domain.ID, newest bool) {
	t.Helper()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID: conversationID, Title: "重写测试", CreatedAt: now, UpdatedAt: now,
		Participants: []domain.ConversationAgent{{ID: "agent-1", Name: "员工一"}},
	}
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	msg := domain.Message{ID: domain.ID("msg-" + string(turnID)), Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "旧消息"}}, CreatedAt: now}
	turn := domain.ConversationTurn{
		ID: turnID, ConversationID: conversationID, AgentID: "agent-1",
		Source: domain.ConversationTurnSource{Kind: domain.ConversationTurnSourceHuman, Channel: "chat", SourceMessageID: msg.ID},
		Status: domain.RunCancelled, CreatedAt: now, FinishedAt: now,
	}
	if err := mem.CreateConversationTurnWithMessage(ctx, turn, msg); err != nil {
		t.Fatal(err)
	}
	runStatus := domain.RunCancelled
	if newest {
		// 追加一个更新的 turn，使旧 turn 非 latest。
		msg2 := domain.Message{ID: domain.ID("msg-newer-" + string(turnID)), Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "更新"}}, CreatedAt: now.Add(time.Hour)}
		turn2 := domain.ConversationTurn{
			ID: domain.ID("turn-newer-" + string(turnID)), ConversationID: conversationID, AgentID: "agent-1",
			Source: domain.ConversationTurnSource{Kind: domain.ConversationTurnSourceHuman, Channel: "chat", SourceMessageID: msg2.ID},
			Status: domain.RunCancelled, CreatedAt: now.Add(time.Hour), FinishedAt: now.Add(time.Hour),
		}
		if err := mem.CreateConversationTurnWithMessage(ctx, turn2, msg2); err != nil {
			t.Fatal(err)
		}
		return
	}
	if err := mem.CreateRun(ctx, domain.Run{ID: domain.ID("run-" + string(turnID)), ConversationID: conversationID, AgentID: "agent-1", TurnID: turnID, Status: runStatus, CreatedAt: now, FinishedAt: now}); err != nil {
		t.Fatal(err)
	}
}

func TestRewriteTurnHandlerSuccess(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	seedRewriteAPI(t, ctx, mem, "conv-rewrite-ok", "turn-old", false)
	server := NewServer(mem, events.NewMemoryBus(), &runtime.Runtime{Store: mem}, permissions.NewInteractiveService())
	started := false
	server.gateway.StartRun = func(domain.ID, runtime.RunInput) { started = true }

	response := performJSON(t, server.Routes(), http.MethodPost, "/api/conversations/conv-rewrite-ok/turns/turn-old/rewrite", map[string]any{
		"content":         "重写后的消息",
		"plugin_mentions": []any{},
		"attachments":     []any{map[string]any{"type": "image", "dataUrl": "data:image/png;base64,abc"}},
	})
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	var payload struct {
		Message map[string]any `json:"message"`
		Turn    map[string]any `json:"turn"`
		Run     map[string]any `json:"run"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if payload.Message == nil || payload.Turn == nil || payload.Run == nil {
		t.Fatalf("响应应含 message/turn/run，got %s", response.Body.String())
	}
	if !started {
		t.Fatal("应启动新 run")
	}
	// 新消息内容包含图片块与文本块。
	messages, _ := mem.ListMessages(ctx, "conv-rewrite-ok")
	found := false
	for _, m := range messages {
		if strings.Contains(textOfMessage(m), "重写后的消息") {
			found = true
			hasImage := false
			for _, block := range m.Content {
				if block.Type == domain.ContentImageURL {
					hasImage = true
				}
			}
			if !hasImage {
				t.Fatalf("新消息应保留图片块，got %#v", m.Content)
			}
		}
	}
	if !found {
		t.Fatalf("新消息应存在")
	}
}

func TestRewriteTurnHandlerRejectsNotLatest(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	seedRewriteAPI(t, ctx, mem, "conv-rewrite-notlatest", "turn-old", true)
	server := NewServer(mem, events.NewMemoryBus(), &runtime.Runtime{Store: mem}, permissions.NewInteractiveService())
	server.gateway.StartRun = func(domain.ID, runtime.RunInput) {}

	response := performJSON(t, server.Routes(), http.MethodPost, "/api/conversations/conv-rewrite-notlatest/turns/turn-old/rewrite", map[string]any{
		"content": "重写",
	})
	if response.Code != http.StatusConflict {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "仅能修改当前最新且已中断的用户消息") {
		t.Fatalf("应返回中文提示，got %s", response.Body.String())
	}
}

func TestRewriteTurnHandlerRejectsEmptyContent(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	seedRewriteAPI(t, ctx, mem, "conv-rewrite-empty", "turn-old", false)
	server := NewServer(mem, events.NewMemoryBus(), &runtime.Runtime{Store: mem}, permissions.NewInteractiveService())
	server.gateway.StartRun = func(domain.ID, runtime.RunInput) {}

	response := performJSON(t, server.Routes(), http.MethodPost, "/api/conversations/conv-rewrite-empty/turns/turn-old/rewrite", map[string]any{
		"content": "   ",
	})
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
}

func TestRewriteTurnHandlerAcceptsFileOnlyMessage(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	seedRewriteAPI(t, ctx, mem, "conv-rewrite-file", "turn-old", false)
	server := NewServer(mem, events.NewMemoryBus(), &runtime.Runtime{Store: mem}, permissions.NewInteractiveService())
	server.gateway.StartRun = func(domain.ID, runtime.RunInput) {}
	path := filepath.Join(t.TempDir(), "重写文件.md")
	if err := os.WriteFile(path, []byte("content"), 0o600); err != nil {
		t.Fatal(err)
	}

	response := performJSON(t, server.Routes(), http.MethodPost, "/api/conversations/conv-rewrite-file/turns/turn-old/rewrite", map[string]any{
		"content": "", "attachments": []any{map[string]any{"type": "local_file", "path": path}},
	})
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"type":"local_file"`) {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	messages, err := mem.ListMessages(ctx, "conv-rewrite-file")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, message := range messages {
		for _, block := range message.Content {
			found = found || block.Type == domain.ContentLocalFilePath && block.FilePath == path
		}
	}
	if !found {
		t.Fatalf("未持久化文件引用: %#v", messages)
	}
}

func textOfMessage(m domain.Message) string {
	for _, block := range m.Content {
		if block.Text != "" {
			return block.Text
		}
	}
	return ""
}
