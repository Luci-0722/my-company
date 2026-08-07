package tools

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/cloudnode"
	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

func TestBusinessCircleToolPermissions(t *testing.T) {
	if got := (ListBusinessCirclePostsTool{}).Spec().PermissionMode; got != PermissionReadonly {
		t.Fatalf("list permission = %q", got)
	}
	if got := (PublishBusinessCirclePostTool{}).Spec().PermissionMode; got != PermissionAsk {
		t.Fatalf("publish permission = %q", got)
	}
	if got := (CommentBusinessCirclePostTool{}).Spec().PermissionMode; got != PermissionAsk {
		t.Fatalf("comment permission = %q", got)
	}
	if got := (ReactBusinessCircleContentTool{}).Spec().PermissionMode; got != PermissionNone {
		t.Fatalf("react permission = %q", got)
	}
	if got := (DeleteBusinessCircleContentTool{}).Spec().PermissionMode; got != PermissionAsk {
		t.Fatalf("delete permission = %q", got)
	}
}

func TestBusinessCircleToolsResolveEmployeeIdentityAndUploadWorkspaceImage(t *testing.T) {
	exec := businessCircleTestExecution(t)
	client := &businessCircleTestClient{response: cloudnode.SocialResponse{Status: 201, Body: []byte(`{"data":{"post":{"id":"post-1"}}}`)}}
	imagePath := filepath.Join(exec.WorkspacePath, "launch.png")
	if err := os.WriteFile(imagePath, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	exec.Call = domain.ToolCall{
		ID: "call-publish", Name: "publish_business_circle_post",
		Arguments: map[string]any{"content": "新品发布", "image_paths": []any{"launch.png"}},
	}
	result, err := (PublishBusinessCirclePostTool{Client: client}).Execute(context.Background(), exec)
	if err != nil || result.IsError {
		t.Fatalf("result = %#v err=%v", result, err)
	}
	if client.agent.EmployeeID != "0007" || client.agent.Name != "林知夏" || client.agent.Title != "董事长秘书" {
		t.Fatalf("agent = %#v", client.agent)
	}
	if client.upload == nil || client.upload.Agent == nil || client.upload.Agent.EmployeeID != "0007" {
		t.Fatalf("upload = %#v", client.upload)
	}
	if client.method != "POST" || client.path != "/v1/business-circle/posts" || !strings.Contains(string(client.body), `"content":"新品发布"`) {
		t.Fatalf("request = %s %s %s", client.method, client.path, client.body)
	}
}

func TestBusinessCirclePublishRejectsImageOutsideWorkspace(t *testing.T) {
	exec := businessCircleTestExecution(t)
	outside := filepath.Join(t.TempDir(), "outside.png")
	if err := os.WriteFile(outside, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	exec.Call = domain.ToolCall{ID: "call-outside", Name: "publish_business_circle_post", Arguments: map[string]any{"image_paths": []any{outside}}}
	result, err := (PublishBusinessCirclePostTool{Client: &businessCircleTestClient{}}).Execute(context.Background(), exec)
	if err != nil || !result.IsError || !strings.Contains(result.Content, "必须位于当前工作区") {
		t.Fatalf("result = %#v err=%v", result, err)
	}
}

func TestBusinessCircleReactionUsesAutonomousMutation(t *testing.T) {
	exec := businessCircleTestExecution(t)
	client := &businessCircleTestClient{response: cloudnode.SocialResponse{Status: 204}}
	exec.Call = domain.ToolCall{ID: "call-react", Name: "react_business_circle_content", Arguments: map[string]any{
		"target_type": "comment", "target_id": "comment-1", "reaction": "dislike",
	}}
	result, err := (ReactBusinessCircleContentTool{Client: client}).Execute(context.Background(), exec)
	if err != nil || result.IsError || client.method != "PUT" || !strings.Contains(string(client.body), "dislike") {
		t.Fatalf("result=%#v request=%s %s err=%v", result, client.method, client.body, err)
	}
}

func TestBusinessCircleCommentRechecksPostBeforePublishing(t *testing.T) {
	exec := businessCircleTestExecution(t)
	client := &businessCircleTestClient{response: cloudnode.SocialResponse{Status: 200, Body: []byte(`{"data":{}}`)}}
	exec.Call = domain.ToolCall{ID: "call-comment", Name: "comment_business_circle_post", Arguments: map[string]any{
		"post_id": "post-1", "content": "期待合作",
	}}
	result, err := (CommentBusinessCirclePostTool{Client: client}).Execute(context.Background(), exec)
	if err != nil || result.IsError {
		t.Fatalf("result=%#v err=%v", result, err)
	}
	if len(client.calls) != 2 || client.calls[0] != "GET /v1/business-circle/posts/post-1?comments_limit=1" || client.calls[1] != "POST /v1/business-circle/posts/post-1/comments" {
		t.Fatalf("calls = %#v", client.calls)
	}
}

func businessCircleTestExecution(t *testing.T) Execution {
	t.Helper()
	st := store.NewMemoryStore()
	now := time.Now().UTC()
	employee := domain.Employee{
		ID: "0007", ParticipantID: "assistant-1", ConversationID: "conversation-1",
		Name: "林知夏", Title: "董事长秘书", Appearance: "assistant-01",
		Role: domain.EmployeeRoleExecutiveAssistant, Status: domain.EmployeeStatusActive,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := st.CreateEmployee(context.Background(), employee); err != nil {
		t.Fatal(err)
	}
	conversation := domain.Conversation{ID: "conversation-1", CreatedAt: now, UpdatedAt: now, Participants: []domain.ConversationAgent{{
		ID: "assistant-1", Name: employee.Name, EmployeeID: string(employee.ID), Role: employee.Role,
	}}}
	if err := st.CreateConversation(context.Background(), conversation); err != nil {
		t.Fatal(err)
	}
	return Execution{
		Conversation: conversation, AgentConfig: domain.AgentConfig{ID: "assistant-1", Name: employee.Name},
		WorkspacePath: t.TempDir(), Store: st, RunID: "run-1",
	}
}

type businessCircleTestClient struct {
	method   string
	path     string
	body     []byte
	agent    cloudnode.BusinessCircleAgent
	upload   *cloudnode.BusinessCircleImageUpload
	response cloudnode.SocialResponse
	calls    []string
}

func (c *businessCircleTestClient) DoBusinessCircleRequest(_ context.Context, method, path string, body []byte, agent cloudnode.BusinessCircleAgent) (cloudnode.SocialResponse, error) {
	c.method, c.path, c.body, c.agent = method, path, append([]byte(nil), body...), agent
	c.calls = append(c.calls, method+" "+path)
	return c.response, nil
}

func (c *businessCircleTestClient) UploadBusinessCircleImage(_ context.Context, input cloudnode.BusinessCircleImageUpload) (cloudnode.SocialResponse, error) {
	copied := input
	c.upload = &copied
	content, err := input.Open()
	if err != nil {
		return cloudnode.SocialResponse{}, err
	}
	_, _ = io.Copy(io.Discard, content)
	_ = content.Close()
	return cloudnode.SocialResponse{Status: 201, Body: []byte(`{"data":{"image":{"id":"image-1"}}}`)}, nil
}
