package runtime

import (
	"path/filepath"
	"strings"
	"sync"

	"nocode_go/internal/domain"
)

type runPermissionGrantSet struct {
	mu        sync.Mutex
	resources []domain.PermissionResource
}

func (r *Runtime) permissionGrantsForRun(runID domain.ID) []domain.PermissionResource {
	if r == nil || runID == "" {
		return nil
	}
	value, ok := r.runPermissionGrants.Load(runID)
	if !ok {
		return nil
	}
	set := value.(*runPermissionGrantSet)
	set.mu.Lock()
	defer set.mu.Unlock()
	return append([]domain.PermissionResource(nil), set.resources...)
}

func (r *Runtime) addRunPermissionGrants(runID domain.ID, resources []domain.PermissionResource) {
	if r == nil || runID == "" || len(resources) == 0 {
		return
	}
	value, _ := r.runPermissionGrants.LoadOrStore(runID, &runPermissionGrantSet{})
	set := value.(*runPermissionGrantSet)
	set.mu.Lock()
	set.resources = mergePermissionResources(set.resources, resources)
	set.mu.Unlock()
}

func (r *Runtime) hasRunToolGrant(runID domain.ID, toolName string) bool {
	for _, grant := range r.permissionGrantsForRun(runID) {
		if grant.Kind == domain.PermissionResourceTool && grant.Tool == toolName {
			return true
		}
	}
	return false
}

func mergePermissionResources(current []domain.PermissionResource, added []domain.PermissionResource) []domain.PermissionResource {
	result := append([]domain.PermissionResource(nil), current...)
	for _, candidate := range added {
		found := false
		for index, existing := range result {
			if permissionResourceKey(existing) != permissionResourceKey(candidate) {
				continue
			}
			if candidate.Recursive {
				result[index].Recursive = true
			}
			found = true
			break
		}
		if !found {
			result = append(result, candidate)
		}
	}
	return result
}

func permissionResourceKey(resource domain.PermissionResource) string {
	switch resource.Kind {
	case domain.PermissionResourceTool:
		return "tool:" + resource.Tool
	case domain.PermissionResourceFilesystem:
		return "filesystem:" + string(resource.Access) + ":" + filepath.Clean(resource.Path)
	case domain.PermissionResourceNetwork:
		return "network:" + strings.ToLower(strings.TrimSpace(resource.Domain))
	default:
		return string(resource.Kind)
	}
}
