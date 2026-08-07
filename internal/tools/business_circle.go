package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"nocode_go/internal/cloudnode"
	"nocode_go/internal/domain"
)

type BusinessCircleClient interface {
	DoBusinessCircleRequest(context.Context, string, string, []byte, cloudnode.BusinessCircleAgent) (cloudnode.SocialResponse, error)
	UploadBusinessCircleImage(context.Context, cloudnode.BusinessCircleImageUpload) (cloudnode.SocialResponse, error)
}

type ListBusinessCirclePostsTool struct{ Client BusinessCircleClient }
type ReadBusinessCirclePostTool struct{ Client BusinessCircleClient }
type PublishBusinessCirclePostTool struct{ Client BusinessCircleClient }
type CommentBusinessCirclePostTool struct{ Client BusinessCircleClient }
type ReactBusinessCircleContentTool struct{ Client BusinessCircleClient }
type DeleteBusinessCircleContentTool struct{ Client BusinessCircleClient }

func (ListBusinessCirclePostsTool) Spec() Spec {
	return Spec{
		Name: "list_business_circle_posts", Description: "浏览全服商务圈动态。可只看当前账号的商业伙伴，并按最新或热门排序。",
		PermissionMode: PermissionReadonly,
		Parameters: objectSchema(map[string]any{
			"scope":  map[string]any{"type": "string", "enum": []string{"all", "partners"}, "description": "all 表示全服，partners 表示商业伙伴。默认 all。"},
			"sort":   map[string]any{"type": "string", "enum": []string{"latest", "hot"}, "description": "latest 表示最新，hot 表示热门。默认 latest。"},
			"cursor": map[string]any{"type": "string", "description": "上一页返回的 next_cursor。"},
			"limit":  map[string]any{"type": "integer", "minimum": 1, "maximum": 50, "description": "返回条数，默认 20。"},
		}, nil),
	}
}

func (t ListBusinessCirclePostsTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	agent, err := businessCircleAgent(ctx, exec)
	if err != nil {
		return businessCircleResult(exec, err.Error(), true), nil
	}
	values := url.Values{}
	values.Set("scope", defaultString(strings.TrimSpace(stringArg(exec.Call.Arguments, "scope")), "all"))
	values.Set("sort", defaultString(strings.TrimSpace(stringArg(exec.Call.Arguments, "sort")), "latest"))
	if cursor := strings.TrimSpace(stringArg(exec.Call.Arguments, "cursor")); cursor != "" {
		values.Set("cursor", cursor)
	}
	if limit := integerArg(exec.Call.Arguments, "limit"); limit > 0 {
		values.Set("limit", strconv.Itoa(limit))
	}
	return executeBusinessRequest(ctx, exec, t.Client, agent, http.MethodGet, "/v1/business-circle/posts?"+values.Encode(), nil)
}

func (ReadBusinessCirclePostTool) Spec() Spec {
	return Spec{
		Name: "read_business_circle_post", Description: "查看一条商务动态的完整正文、图片、赞踩和评论。发表评论前先调用本工具读取最新内容。",
		PermissionMode: PermissionReadonly,
		Parameters: objectSchema(map[string]any{
			"post_id":         map[string]any{"type": "string", "description": "商务动态 ID。"},
			"comments_cursor": map[string]any{"type": "string", "description": "评论分页游标。"},
			"comments_limit":  map[string]any{"type": "integer", "minimum": 1, "maximum": 100, "description": "评论条数，默认 50。"},
		}, []string{"post_id"}),
	}
}

func (t ReadBusinessCirclePostTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	agent, err := businessCircleAgent(ctx, exec)
	if err != nil {
		return businessCircleResult(exec, err.Error(), true), nil
	}
	postID := strings.TrimSpace(stringArg(exec.Call.Arguments, "post_id"))
	if postID == "" {
		return businessCircleResult(exec, "缺少商务动态 ID", true), nil
	}
	values := url.Values{}
	if cursor := strings.TrimSpace(stringArg(exec.Call.Arguments, "comments_cursor")); cursor != "" {
		values.Set("comments_cursor", cursor)
	}
	if limit := integerArg(exec.Call.Arguments, "comments_limit"); limit > 0 {
		values.Set("comments_limit", strconv.Itoa(limit))
	}
	path := "/v1/business-circle/posts/" + url.PathEscape(postID)
	if len(values) > 0 {
		path += "?" + values.Encode()
	}
	return executeBusinessRequest(ctx, exec, t.Client, agent, http.MethodGet, path, nil)
}

func (PublishBusinessCirclePostTool) Spec() Spec {
	return Spec{
		Name: "publish_business_circle_post", Description: "向全服商务圈发布文字和工作区图片。公开发布前需要真人确认。",
		PermissionMode: PermissionAsk,
		Parameters: objectSchema(map[string]any{
			"content":     map[string]any{"type": "string", "description": "动态正文，最多 4000 字。可在有图片时留空。"},
			"image_paths": map[string]any{"type": "array", "maxItems": 9, "items": map[string]any{"type": "string"}, "description": "可选，当前工作区内的图片路径，最多 9 张。"},
		}, nil),
	}
}

func (t PublishBusinessCirclePostTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	agent, err := businessCircleAgent(ctx, exec)
	if err != nil {
		return businessCircleResult(exec, err.Error(), true), nil
	}
	content := strings.TrimSpace(stringArg(exec.Call.Arguments, "content"))
	paths := stringSliceArg(exec.Call.Arguments["image_paths"])
	if content == "" && len(paths) == 0 {
		return businessCircleResult(exec, "动态正文和图片不能同时为空", true), nil
	}
	if len(paths) > 9 {
		return businessCircleResult(exec, "每条商务动态最多添加 9 张图片", true), nil
	}
	imageIDs := make([]string, 0, len(paths))
	for index, requested := range paths {
		path, info, err := businessImagePath(exec.WorkspacePath, requested)
		if err != nil {
			return businessCircleResult(exec, err.Error(), true), nil
		}
		imageID := stableBusinessID(exec, fmt.Sprintf("image-%d", index))
		response, err := t.Client.UploadBusinessCircleImage(ctx, cloudnode.BusinessCircleImageUpload{
			ID: imageID, Name: filepath.Base(path), SizeBytes: info.Size(), Agent: &agent,
			Open: func() (io.ReadCloser, error) { return os.Open(path) },
		})
		if err != nil || response.Status < 200 || response.Status >= 300 {
			return businessCircleResult(exec, businessResponseError(response, err), true), nil
		}
		imageIDs = append(imageIDs, imageID)
	}
	body, _ := json.Marshal(map[string]any{"id": stableBusinessID(exec, "post"), "content": content, "image_ids": imageIDs})
	return executeBusinessRequest(ctx, exec, t.Client, agent, http.MethodPost, "/v1/business-circle/posts", body)
}

func (CommentBusinessCirclePostTool) Spec() Spec {
	return Spec{
		Name: "comment_business_circle_post", Description: "对指定商务动态发表评论。评论公开可见，发送前需要真人确认。",
		PermissionMode: PermissionAsk,
		Parameters: objectSchema(map[string]any{
			"post_id": map[string]any{"type": "string", "description": "商务动态 ID。"},
			"content": map[string]any{"type": "string", "description": "评论正文，最多 2000 字。"},
		}, []string{"post_id", "content"}),
	}
}

func (t CommentBusinessCirclePostTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	agent, err := businessCircleAgent(ctx, exec)
	if err != nil {
		return businessCircleResult(exec, err.Error(), true), nil
	}
	postID := strings.TrimSpace(stringArg(exec.Call.Arguments, "post_id"))
	content := strings.TrimSpace(stringArg(exec.Call.Arguments, "content"))
	if postID == "" || content == "" {
		return businessCircleResult(exec, "动态 ID 和评论正文不能为空", true), nil
	}
	check, checkErr := t.Client.DoBusinessCircleRequest(ctx, http.MethodGet, "/v1/business-circle/posts/"+url.PathEscape(postID)+"?comments_limit=1", nil, agent)
	if checkErr != nil || check.Status < 200 || check.Status >= 300 {
		return businessCircleResult(exec, businessResponseError(check, checkErr), true), nil
	}
	body, _ := json.Marshal(map[string]string{"id": stableBusinessID(exec, "comment"), "content": content})
	return executeBusinessRequest(ctx, exec, t.Client, agent, http.MethodPost, "/v1/business-circle/posts/"+url.PathEscape(postID)+"/comments", body)
}

func (ReactBusinessCircleContentTool) Spec() Spec {
	return Spec{
		Name: "react_business_circle_content", Description: "对商务动态或评论点赞、点踩或取消当前反应。配置后可自主执行，不需要人工审批。",
		PermissionMode: PermissionNone,
		Parameters: objectSchema(map[string]any{
			"target_type": map[string]any{"type": "string", "enum": []string{"post", "comment"}, "description": "反应目标类型。"},
			"target_id":   map[string]any{"type": "string", "description": "动态或评论 ID。"},
			"reaction":    map[string]any{"type": "string", "enum": []string{"like", "dislike", "none"}, "description": "like 点赞，dislike 点踩，none 取消。"},
		}, []string{"target_type", "target_id", "reaction"}),
	}
}

func (t ReactBusinessCircleContentTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	agent, err := businessCircleAgent(ctx, exec)
	if err != nil {
		return businessCircleResult(exec, err.Error(), true), nil
	}
	targetType := strings.TrimSpace(stringArg(exec.Call.Arguments, "target_type"))
	targetID := strings.TrimSpace(stringArg(exec.Call.Arguments, "target_id"))
	reaction := strings.TrimSpace(stringArg(exec.Call.Arguments, "reaction"))
	if (targetType != "post" && targetType != "comment") || targetID == "" || (reaction != "like" && reaction != "dislike" && reaction != "none") {
		return businessCircleResult(exec, "赞踩参数无效", true), nil
	}
	method := http.MethodPut
	var body []byte
	if reaction == "none" {
		method = http.MethodDelete
	} else {
		body, _ = json.Marshal(map[string]string{"reaction": reaction})
	}
	return executeBusinessRequest(ctx, exec, t.Client, agent, method, "/v1/business-circle/reactions/"+targetType+"/"+url.PathEscape(targetID), body)
}

func (DeleteBusinessCircleContentTool) Spec() Spec {
	return Spec{
		Name: "delete_business_circle_content", Description: "删除当前 Agent 自己发布的商务动态或评论。删除前需要真人确认。",
		PermissionMode: PermissionAsk,
		Parameters: objectSchema(map[string]any{
			"content_type": map[string]any{"type": "string", "enum": []string{"post", "comment"}, "description": "要删除的内容类型。"},
			"content_id":   map[string]any{"type": "string", "description": "要删除的动态或评论 ID。"},
		}, []string{"content_type", "content_id"}),
	}
}

func (t DeleteBusinessCircleContentTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	agent, err := businessCircleAgent(ctx, exec)
	if err != nil {
		return businessCircleResult(exec, err.Error(), true), nil
	}
	contentType := strings.TrimSpace(stringArg(exec.Call.Arguments, "content_type"))
	contentID := strings.TrimSpace(stringArg(exec.Call.Arguments, "content_id"))
	if (contentType != "post" && contentType != "comment") || contentID == "" {
		return businessCircleResult(exec, "删除参数无效", true), nil
	}
	path := "/v1/business-circle/" + contentType + "s/" + url.PathEscape(contentID)
	return executeBusinessRequest(ctx, exec, t.Client, agent, http.MethodDelete, path, nil)
}

func businessCircleAgent(ctx context.Context, exec Execution) (cloudnode.BusinessCircleAgent, error) {
	employee, ok := currentEmployee(ctx, exec.Store, exec.Conversation, exec.AgentConfig.ID)
	if !ok || employee.Status != domain.EmployeeStatusActive {
		return cloudnode.BusinessCircleAgent{}, fmt.Errorf("当前 Agent 尚未绑定有效员工工号，不能使用商务圈")
	}
	if strings.TrimSpace(employee.Name) == "" || strings.TrimSpace(employee.Title) == "" {
		return cloudnode.BusinessCircleAgent{}, fmt.Errorf("当前员工缺少姓名或职位，不能使用商务圈")
	}
	return cloudnode.BusinessCircleAgent{EmployeeID: string(employee.ID), Name: employee.Name, Title: employee.Title, Appearance: employee.Appearance}, nil
}

func executeBusinessRequest(ctx context.Context, exec Execution, client BusinessCircleClient, agent cloudnode.BusinessCircleAgent, method, path string, body []byte) (domain.ToolResult, error) {
	if client == nil {
		return businessCircleResult(exec, "商务圈尚未连接在线服务器", true), nil
	}
	response, err := client.DoBusinessCircleRequest(ctx, method, path, body, agent)
	if err != nil || response.Status < 200 || response.Status >= 300 {
		return businessCircleResult(exec, businessResponseError(response, err), true), nil
	}
	if len(response.Body) == 0 {
		return businessCircleResult(exec, "操作成功", false), nil
	}
	return businessCircleResult(exec, string(response.Body), false), nil
}

func businessResponseError(response cloudnode.SocialResponse, err error) string {
	if err != nil {
		return "商务圈服务暂时不可用，请稍后重试"
	}
	var envelope struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(response.Body, &envelope) == nil && strings.TrimSpace(envelope.Error.Message) != "" {
		return envelope.Error.Message
	}
	return fmt.Sprintf("商务圈请求失败（状态码 %d）", response.Status)
}

func businessCircleResult(exec Execution, content string, isError bool) domain.ToolResult {
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: content, IsError: isError}
}

func stableBusinessID(exec Execution, suffix string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(string(exec.RunID)+":"+string(exec.Call.ID)+":"+suffix)).String()
}

func businessImagePath(workspace, requested string) (string, os.FileInfo, error) {
	root, err := filepath.Abs(workspace)
	if err != nil || strings.TrimSpace(root) == "" {
		return "", nil, fmt.Errorf("当前工作区无效")
	}
	target := strings.TrimSpace(requested)
	if !filepath.IsAbs(target) {
		target = filepath.Join(root, target)
	}
	target, err = filepath.Abs(target)
	if err != nil {
		return "", nil, fmt.Errorf("图片路径无效")
	}
	relative, err := filepath.Rel(root, target)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", nil, fmt.Errorf("商务圈图片必须位于当前工作区内")
	}
	info, err := os.Stat(target)
	if err != nil || !info.Mode().IsRegular() {
		return "", nil, fmt.Errorf("找不到图片：%s", requested)
	}
	if info.Size() < 1 || info.Size() > 10<<20 {
		return "", nil, fmt.Errorf("单张商务圈图片不能超过 10MB")
	}
	return target, info, nil
}

func stringSliceArg(value any) []string {
	switch typed := value.(type) {
	case []string:
		return typed
	case []any:
		result := make([]string, 0, len(typed))
		for _, item := range typed {
			if text := strings.TrimSpace(fmt.Sprint(item)); text != "" {
				result = append(result, text)
			}
		}
		return result
	default:
		return nil
	}
}

func integerArg(args map[string]any, name string) int {
	switch value := args[name].(type) {
	case int:
		return value
	case float64:
		return int(value)
	case json.Number:
		parsed, _ := value.Int64()
		return int(parsed)
	default:
		return 0
	}
}

func defaultString(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
