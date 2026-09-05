package tools

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"nocode_go/internal/domain"
)

func requestedBashPermissions(exec Execution) ([]domain.PermissionResource, string, error) {
	if exec.FullAccessEnabled() {
		return nil, "", nil
	}
	justification := ""
	if value, exists := exec.Call.Arguments["justification"]; exists {
		var ok bool
		justification, ok = value.(string)
		if !ok {
			return nil, "", bashPermissionArgumentError("justification", "必须是字符串")
		}
		justification = strings.TrimSpace(justification)
	}
	value, exists := exec.Call.Arguments["requested_permissions"]
	if !exists {
		return nil, "", nil
	}
	raw, ok := value.(map[string]any)
	if !ok || raw == nil {
		return nil, "", bashPermissionArgumentError("requested_permissions", `必须是对象，不能用数组包装；正确结构为 {"filesystem":[{"path":"/path/to/project","access":"read","recursive":true}],"network":[]}`)
	}
	for key := range raw {
		if key != "filesystem" && key != "network" {
			return nil, "", bashPermissionArgumentError("requested_permissions."+key, "不是已定义字段；可用字段为 filesystem 和 network")
		}
	}
	requested := make([]domain.PermissionResource, 0)
	if value, exists := raw["filesystem"]; exists {
		entries, ok := value.([]any)
		if !ok {
			return nil, "", bashPermissionArgumentError("requested_permissions.filesystem", "必须是数组")
		}
		for index, entry := range entries {
			field := fmt.Sprintf("requested_permissions.filesystem[%d]", index)
			item, ok := entry.(map[string]any)
			if !ok || item == nil {
				return nil, "", bashPermissionArgumentError(field, "必须是对象")
			}
			for key := range item {
				if key != "path" && key != "access" && key != "recursive" {
					return nil, "", bashPermissionArgumentError(field+"."+key, "不是已定义字段；可用字段为 path、access 和 recursive")
				}
			}
			pathValue, ok := item["path"].(string)
			if !ok || strings.TrimSpace(pathValue) == "" {
				return nil, "", bashPermissionArgumentError(field+".path", "必须是非空路径字符串")
			}
			accessValue, _ := item["access"].(string)
			access := domain.PermissionFilesystemAccess(accessValue)
			if access != domain.PermissionFilesystemRead && access != domain.PermissionFilesystemWrite {
				return nil, "", bashPermissionArgumentError(field+".access", "必须是 read 或 write")
			}
			recursive := false
			if value, exists := item["recursive"]; exists {
				recursive, ok = value.(bool)
				if !ok {
					return nil, "", bashPermissionArgumentError(field+".recursive", "必须是布尔值 true 或 false")
				}
			}
			roots, err := canonicalWorkspaceRoots(exec.WorkspacePath, nil)
			if err != nil {
				return nil, "", err
			}
			candidate := strings.TrimSpace(pathValue)
			if !filepath.IsAbs(candidate) {
				candidate = filepath.Join(roots[0], candidate)
			}
			target, err := canonicalWorkspaceTarget(candidate)
			if err != nil {
				return nil, "", err
			}
			if _, err := resolveWorkspacePath(exec.WorkspacePath, exec.WorkspaceRoots, target); err == nil {
				continue
			}
			requested = append(requested, filesystemPermission(target, access, recursive))
		}
	}
	if value, exists := raw["network"]; exists {
		entries, ok := value.([]any)
		if !ok {
			return nil, "", bashPermissionArgumentError("requested_permissions.network", "必须是域名字符串数组")
		}
		for index, entry := range entries {
			field := fmt.Sprintf("requested_permissions.network[%d]", index)
			value, ok := entry.(string)
			if !ok {
				return nil, "", bashPermissionArgumentError(field, "必须是域名字符串")
			}
			domainName, err := normalizePermissionDomain(value)
			if err != nil {
				return nil, "", bashPermissionArgumentError(field, err.Error())
			}
			requested = append(requested, domain.PermissionResource{Kind: domain.PermissionResourceNetwork, Domain: domainName})
		}
	}
	if len(requested) > 0 && justification == "" {
		justification = "运行命令需要访问当前沙箱边界之外的资源"
	}
	return missingPermissions(exec, requested), justification, nil
}

// bashPermissionArgumentError 让模型区分格式错误与权限被拒绝；格式错误绝不执行命令。
func bashPermissionArgumentError(field string, reason string) error {
	return fmt.Errorf("Bash 参数错误：%s %s。命令尚未执行，请按工具 schema 修正后重新调用", field, reason)
}

// PermissionRequiredError 表示工具在产生副作用前发现缺少精确的资源授权。
// Runtime 捕获该错误后可以发起审批，并且只重试当前工具调用一次。
type PermissionRequiredError struct {
	Resources     []domain.PermissionResource
	Justification string
}

// Error 返回不会暴露内部实现细节的模型可见错误。
func (e *PermissionRequiredError) Error() string {
	if e == nil || len(e.Resources) == 0 {
		return "当前操作需要额外权限"
	}
	return "当前操作需要访问工作区边界外的资源"
}

// RequiredPermissions 从错误链中读取工具声明的最小资源权限。
func RequiredPermissions(err error) ([]domain.PermissionResource, string, bool) {
	var required *PermissionRequiredError
	if !errors.As(err, &required) || required == nil || len(required.Resources) == 0 {
		return nil, "", false
	}
	return append([]domain.PermissionResource(nil), required.Resources...), required.Justification, true
}

func filesystemPermission(path string, access domain.PermissionFilesystemAccess, recursive bool) domain.PermissionResource {
	return domain.PermissionResource{
		Kind:      domain.PermissionResourceFilesystem,
		Path:      filepath.Clean(path),
		Access:    access,
		Recursive: recursive,
	}
}

func hasFilesystemPermission(exec Execution, target string, access domain.PermissionFilesystemAccess) bool {
	cleanTarget := canonicalPermissionPath(target)
	for _, grant := range exec.PermissionGrants {
		if grant.Kind != domain.PermissionResourceFilesystem || grant.Access != access {
			continue
		}
		cleanGrant := canonicalPermissionPath(grant.Path)
		if cleanTarget == cleanGrant || grant.Recursive && pathWithinRoot(cleanGrant, cleanTarget) {
			return true
		}
	}
	return false
}

func missingPermissions(exec Execution, requested []domain.PermissionResource) []domain.PermissionResource {
	missing := make([]domain.PermissionResource, 0, len(requested))
	for _, resource := range requested {
		matched := false
		for _, grant := range exec.PermissionGrants {
			if permissionResourceCovers(grant, resource) {
				matched = true
				break
			}
		}
		if !matched {
			missing = append(missing, resource)
		}
	}
	return missing
}

func permissionResourceCovers(grant domain.PermissionResource, requested domain.PermissionResource) bool {
	if grant.Kind != requested.Kind {
		return false
	}
	switch requested.Kind {
	case domain.PermissionResourceTool:
		return grant.Tool == requested.Tool
	case domain.PermissionResourceFilesystem:
		if grant.Access != requested.Access {
			return false
		}
		grantPath := canonicalPermissionPath(grant.Path)
		requestedPath := canonicalPermissionPath(requested.Path)
		if grantPath == requestedPath {
			return !requested.Recursive || grant.Recursive
		}
		return grant.Recursive && pathWithinRoot(grantPath, requestedPath)
	case domain.PermissionResourceNetwork:
		return domainPermissionMatches(grant.Domain, requested.Domain)
	default:
		return false
	}
}

func canonicalPermissionPath(value string) string {
	if canonical, err := canonicalWorkspaceTarget(value); err == nil {
		return canonical
	}
	return filepath.Clean(value)
}

func domainPermissionMatches(grant string, requested string) bool {
	grant = strings.ToLower(strings.TrimSpace(grant))
	requested = strings.ToLower(strings.TrimSpace(requested))
	if grant == "*" {
		return requested != ""
	}
	if strings.HasPrefix(grant, "*.") {
		suffix := strings.TrimPrefix(grant, "*")
		return strings.HasSuffix(requested, suffix) && requested != strings.TrimPrefix(suffix, ".")
	}
	return grant != "" && grant == requested
}

func normalizePermissionDomain(value string) (string, error) {
	domainName := strings.ToLower(strings.TrimSpace(value))
	if domainName == "*" {
		return domainName, nil
	}
	wildcard := strings.HasPrefix(domainName, "*.")
	host := strings.TrimPrefix(domainName, "*.")
	if host == "" || strings.ContainsAny(host, "/:@ \\") || strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") {
		return "", fmt.Errorf("网络授权域名无效")
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" {
			return "", fmt.Errorf("网络授权域名无效")
		}
	}
	if wildcard {
		return "*." + host, nil
	}
	return host, nil
}
