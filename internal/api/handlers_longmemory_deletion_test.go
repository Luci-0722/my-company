package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/extensions"
	"nocode_go/internal/permissions"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

type deletionTestExtension struct {
	request extensions.ConversationDeletionRequest
	err     error
}

func (*deletionTestExtension) ID() string { return "deletion-test" }

func (extension *deletionTestExtension) PrepareConversationDeletion(_ context.Context, request extensions.ConversationDeletionRequest) error {
	extension.request = request
	return extension.err
}

func TestDeleteConversationPassesExplicitForgetMemoryToExtension(t *testing.T) {
	stateStore := store.NewMemoryStore()
	conversation := domain.Conversation{
		ID: "conv-forget", Kind: domain.ConversationKindTeam, TeamID: "T0001",
		Title: "待删除团队", WorkspacePath: t.TempDir(), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if err := stateStore.CreateConversation(t.Context(), conversation); err != nil {
		t.Fatal(err)
	}
	extension := &deletionTestExtension{}
	registry := extensions.NewRegistry()
	if err := registry.Register(extension); err != nil {
		t.Fatal(err)
	}
	server := NewServer(stateStore, events.NewMemoryBus(), &runtime.Runtime{Store: stateStore, Extensions: registry}, permissions.NewInteractiveService())
	request := httptest.NewRequest(http.MethodDelete, "/api/conversations/conv-forget?forgetMemory=true", nil)
	response := httptest.NewRecorder()
	server.Routes().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if !extension.request.ForgetMemory || extension.request.Conversation.ID != conversation.ID {
		t.Fatalf("删除钩子没有收到显式遗忘请求: %#v", extension.request)
	}
	if _, err := stateStore.GetConversation(t.Context(), conversation.ID); err != store.ErrNotFound {
		t.Fatalf("会话未删除: %v", err)
	}
}

func TestDeleteConversationStopsWhenMemoryForgetFails(t *testing.T) {
	stateStore := store.NewMemoryStore()
	conversation := domain.Conversation{
		ID: "conv-forget-fail", Kind: domain.ConversationKindTeam, TeamID: "T0002",
		Title: "保留团队", WorkspacePath: t.TempDir(), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if err := stateStore.CreateConversation(t.Context(), conversation); err != nil {
		t.Fatal(err)
	}
	extension := &deletionTestExtension{err: fmt.Errorf("遗忘发布失败")}
	registry := extensions.NewRegistry()
	if err := registry.Register(extension); err != nil {
		t.Fatal(err)
	}
	server := NewServer(stateStore, events.NewMemoryBus(), &runtime.Runtime{Store: stateStore, Extensions: registry}, permissions.NewInteractiveService())
	request := httptest.NewRequest(http.MethodDelete, "/api/conversations/conv-forget-fail?forgetMemory=true", nil)
	response := httptest.NewRecorder()
	server.Routes().ServeHTTP(response, request)
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if _, err := stateStore.GetConversation(t.Context(), conversation.ID); err != nil {
		t.Fatalf("遗忘失败时不应删除原始会话: %v", err)
	}
}

var _ extensions.ConversationDeletionContributor = (*deletionTestExtension)(nil)
