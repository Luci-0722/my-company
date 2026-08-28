package api

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
)

func TestMessageContentAcceptsFileOnlyAndUsesObservedMetadata(t *testing.T) {
	path := filepath.Join(t.TempDir(), "报表.csv")
	if err := os.WriteFile(path, []byte("a,b\n1,2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	content, err := messageContent("", []compatAttachment{{Type: "local_file", Path: path, Name: "伪造名称", SizeBytes: 999}})
	if err != nil {
		t.Fatal(err)
	}
	if len(content) != 1 || content[0].Type != domain.ContentLocalFilePath {
		t.Fatalf("content=%#v", content)
	}
	if content[0].FilePath != path || content[0].FileName != "报表.csv" || content[0].FileSizeBytes != 8 {
		t.Fatalf("block=%#v", content[0])
	}
}

func TestMessageContentRejectsDeletedDuplicateAndTooManyFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gone.txt")
	if _, err := messageContent("", []compatAttachment{{Type: "local_file", Path: path}}); err == nil || !strings.Contains(err.Error(), "移动或删除") {
		t.Fatalf("deleted err=%v", err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := messageContent("", []compatAttachment{{Type: "local_file", Path: path}, {Type: "local_file", Path: path}}); err == nil || !strings.Contains(err.Error(), "不能重复") {
		t.Fatalf("duplicate err=%v", err)
	}
	attachments := make([]compatAttachment, maxMessageAttachments+1)
	for index := range attachments {
		attachments[index] = compatAttachment{Type: "image", DataURL: "data:image/png;base64,a"}
	}
	if _, err := messageContent("", attachments); err == nil || !strings.Contains(err.Error(), "最多") {
		t.Fatalf("limit err=%v", err)
	}
}

func TestCompatCreateAndPendingInputPersistFileOnlyMessages(t *testing.T) {
	server := newTestServer()
	ctx := context.Background()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID: "conv-local-file", Title: "文件消息", Participants: []domain.ConversationAgent{{ID: "agent-file", Name: "文件员工"}},
		CreatedAt: now, UpdatedAt: now,
	}
	if err := server.store.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "输入文件.txt")
	if err := os.WriteFile(path, []byte("file body"), 0o600); err != nil {
		t.Fatal(err)
	}
	attachment := map[string]any{"type": "local_file", "path": path, "name": "输入文件.txt", "sizeBytes": 9}
	for _, route := range []string{"messages", "pending-inputs"} {
		response := performJSON(t, server.Routes(), http.MethodPost, "/api/conversations/conv-local-file/"+route, map[string]any{
			"agent_id": "agent-file", "content": "", "attachments": []any{attachment},
		})
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"type":"local_file"`) || !strings.Contains(response.Body.String(), path) {
			t.Fatalf("route=%s status=%d body=%s", route, response.Code, response.Body.String())
		}
	}
	messages, err := server.store.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	fileMessages := 0
	for _, message := range messages {
		for _, block := range message.Content {
			if block.Type == domain.ContentLocalFilePath && block.FilePath == path {
				fileMessages++
			}
		}
	}
	if fileMessages != 1 {
		t.Fatalf("普通文件消息应持久化一次，fileMessages=%d messages=%#v", fileMessages, messages)
	}
	batch, err := server.store.ClaimAgentInboxMessages(ctx, conversation.ID, "agent-file", domain.AgentInboxModeSteer, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if len(batch.Entries) != 1 || len(batch.Entries[0].ContentBlocks) != 1 {
		t.Fatalf("pending file steer=%#v", batch.Entries)
	}
	block := batch.Entries[0].ContentBlocks[0]
	if block.Type != domain.ContentLocalFilePath || block.FilePath != path {
		t.Fatalf("pending file block=%#v", block)
	}
	if err := server.store.AckAgentInboxClaim(ctx, batch.ClaimID); err != nil {
		t.Fatal(err)
	}
}
