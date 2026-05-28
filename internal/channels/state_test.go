package channels

import (
	"testing"

	"nocode_go/internal/domain"
)

func TestChannelBindingLifecycle(t *testing.T) {
	settings := domain.ChannelSettings{}
	var binding domain.ChannelBinding
	settings, binding = BindConversation(settings, "weixin", "chat-1", domain.ID("conv-1"), "/tmp/a")
	if binding.ChannelID != "weixin" || binding.ExternalChatID != "chat-1" || binding.ConversationID != "conv-1" {
		t.Fatalf("binding = %#v", binding)
	}
	if binding.CreatedAt == "" || binding.UpdatedAt == "" {
		t.Fatalf("binding timestamps missing: %#v", binding)
	}

	loaded, ok := GetBinding(settings, "weixin", "chat-1")
	if !ok || loaded != binding {
		t.Fatalf("loaded binding = %#v ok=%v", loaded, ok)
	}

	settings, updated := BindConversation(settings, "weixin", "chat-1", domain.ID("conv-2"), "/tmp/b")
	if len(settings.Bindings) != 1 {
		t.Fatalf("bindings length = %d", len(settings.Bindings))
	}
	if updated.CreatedAt != binding.CreatedAt {
		t.Fatalf("createdAt changed: old=%s new=%s", binding.CreatedAt, updated.CreatedAt)
	}
	if updated.ConversationID != "conv-2" || updated.WorkspacePath != "/tmp/b" {
		t.Fatalf("updated binding = %#v", updated)
	}
	settings = SaveBindingContextToken(settings, "weixin", "chat-1", "ctx-1")
	updated, ok = GetBinding(settings, "weixin", "chat-1")
	if !ok || updated.ContextToken != "ctx-1" {
		t.Fatalf("binding context token = %#v ok=%v", updated, ok)
	}

	byConversation, ok := GetBindingByConversation(settings, "conv-2")
	if !ok || byConversation.ExternalChatID != "chat-1" {
		t.Fatalf("binding by conversation = %#v ok=%v", byConversation, ok)
	}
}

func TestMarkSeenDeduplicatesChannelMessages(t *testing.T) {
	settings := domain.ChannelSettings{}
	var isNew bool
	settings, isNew = MarkSeen(settings, "weixin", "msg-1")
	if !isNew {
		t.Fatal("first message should be new")
	}
	if len(settings.SeenMessages) != 1 || settings.SeenMessages[0].SeenAt == "" {
		t.Fatalf("seen messages = %#v", settings.SeenMessages)
	}

	settings, isNew = MarkSeen(settings, "weixin", "msg-1")
	if isNew {
		t.Fatal("duplicate message should not be new")
	}
	if len(settings.SeenMessages) != 1 {
		t.Fatalf("duplicate changed seen messages: %#v", settings.SeenMessages)
	}
}
