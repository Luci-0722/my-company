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
	raw, _ := exec.Call.Arguments["requested_permissions"].(map[string]any)
	if len(raw) == 0 {
		return nil, "", nil
	}
	requested := make([]domain.PermissionResource, 0)
	if entries, ok := raw["filesystem"].([]any); ok {
		for _, entry := range entries {
			item, ok := entry.(map[string]any)
			if !ok {
				return nil, "", fmt.Errorf("Bash 文件权限申请格式无效")
			}
			pathValue, _ := item["path"].(string)
			if strings.TrimSpace(pathValue) == "" {
				return nil, "", fmt.Errorf("Bash 文件权限申请缺少路径")
			}
			accessValue, _ := item["access"].(string)
			access := domain.PermissionFilesystemAccess(strings.TrimSpace(accessValue))
			if access != domain.PermissionFilesystemRead && access != domain.PermissionFilesystemWrite {
				return nil, "", fmt.Errorf("Bash 文件权限申请必须指定 read 或 write")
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
			recursive, _ := item["recursive"].(bool)
			requested = append(requested, filesystemPermission(target, access, recursive))
		}
	}
	if entries, ok := raw["network"].([]any); ok {
		for _, entry := range entries {
			value, ok := entry.(string)
			if !ok {
				return nil, "", fmt.Errorf("Bash 网络权限申请格式无效")
			}
			domainName, err := normalizePermissionDomain(value)
			if err != nil {
				return nil, "", err
			}
			requested = append(requested, domain.PermissionResource{Kind: domain.PermissionResourceNetwork, Domain: domainName})
		}
	}
	justification, _ := exec.Call.Arguments["justification"].(string)
	justification = strings.TrimSpace(justification)
	if len(requested) > 0 && justification == "" {
		justification = "运行命令需要访问当前沙箱边界之外的资源"
	}
	return missingPermissions(exec, requested), justification, nil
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
