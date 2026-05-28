package resources

import (
	"os"
	"path/filepath"
)

func resolveWorkspace(workspacePath string) (string, error) {
	if workspacePath == "" {
		workspacePath = "."
	}
	return filepath.Abs(workspacePath)
}

func projectConfigDirs(workspace string, name string) []string {
	var dirs []string
	current := workspace
	for {
		dir := filepath.Join(current, ".nocode", name)
		if stat, err := os.Stat(dir); err == nil && stat.IsDir() {
			dirs = append(dirs, dir)
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		current = parent
	}
	return dirs
}

func builtinDirs(name string) []string {
	candidates := []string{}
	if env := os.Getenv("NOCODE_BUILTIN_DIR"); env != "" {
		candidates = append(candidates, filepath.Join(env, name))
	}
	if cwd, err := os.Getwd(); err == nil {
		for _, dir := range ancestorDirs(cwd) {
			candidates = append(candidates, filepath.Join(dir, name))
		}
	}
	executable, err := os.Executable()
	if err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(executable), name))
	}

	var existing []string
	seen := map[string]bool{}
	for _, candidate := range candidates {
		abs, err := filepath.Abs(candidate)
		if err != nil || seen[abs] {
			continue
		}
		seen[abs] = true
		if stat, err := os.Stat(abs); err == nil && stat.IsDir() {
			existing = append(existing, abs)
		}
	}
	return existing
}

func ancestorDirs(dir string) []string {
	var dirs []string
	current := dir
	for {
		dirs = append(dirs, current)
		parent := filepath.Dir(current)
		if parent == current {
			return dirs
		}
		current = parent
	}
}

func sourceLabel(source string) string {
	switch source {
	case "project":
		return "项目"
	case "user":
		return "个人"
	case "builtin":
		return "系统"
	default:
		return source
	}
}
