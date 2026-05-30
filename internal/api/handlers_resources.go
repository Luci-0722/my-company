package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"nocode_go/internal/resources"
)

var (
	clawhubSkillSlugPattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	clawhubSearchLinePattern = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._-]{0,127})\s+@(\S+)\s+(.+?)(?:\s+\(([-0-9.]+)\))?$`)
)

type clawhubSkillMarketItem struct {
	Slug        string               `json:"slug"`
	DisplayName string               `json:"displayName"`
	Summary     string               `json:"summary"`
	Owner       string               `json:"owner,omitempty"`
	Version     string               `json:"version,omitempty"`
	Downloads   int                  `json:"downloads,omitempty"`
	Installs    int                  `json:"installs,omitempty"`
	Stars       int                  `json:"stars,omitempty"`
	Score       float64              `json:"score,omitempty"`
	Security    clawhubSkillSecurity `json:"security"`
}

type clawhubSkillSecurity struct {
	Status      string `json:"status"`
	HasWarnings bool   `json:"hasWarnings"`
}

func (s *Server) handleCompatSkills(w http.ResponseWriter, r *http.Request) {
	skills, err := resources.DiscoverSkills(workspacePathFromRequest(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"skills": skills})
}

func (s *Server) handleDeleteSkill(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		Name          string `json:"name"`
		Source        string `json:"source"`
		WorkspacePath string `json:"workspace_path"`
	}
	if err := readJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("删除请求格式不正确"))
		return
	}
	name := strings.TrimSpace(payload.Name)
	source := strings.TrimSpace(payload.Source)
	if name == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("技能名称不能为空"))
		return
	}
	if source != "user" && source != "project" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("只能删除公司级或项目级技能"))
		return
	}

	entries, err := resources.DiscoverSkillEntries(payload.WorkspacePath)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	for _, entry := range entries {
		if entry.Name != name || entry.Source != source {
			continue
		}
		if err := validateDeletableSkillDir(entry.SkillDir, source, payload.WorkspacePath); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if err := os.RemoveAll(entry.SkillDir); err != nil {
			writeError(w, http.StatusInternalServerError, fmt.Errorf("删除技能失败：%w", err))
			return
		}
		skills, _ := resources.DiscoverSkills(payload.WorkspacePath)
		writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "skills": skills})
		return
	}
	writeError(w, http.StatusNotFound, fmt.Errorf("未找到要删除的技能"))
}

func (s *Server) handleSkillMarket(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("query"))
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	items, err := fetchClawhubSkills(ctx, query)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"skills": items})
}

func (s *Server) handlePurchaseSkill(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		Slug          string `json:"slug"`
		Scope         string `json:"scope"`
		WorkspacePath string `json:"workspace_path"`
	}
	if err := readJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("采购请求格式不正确"))
		return
	}
	slug := strings.TrimSpace(payload.Slug)
	if !clawhubSkillSlugPattern.MatchString(slug) {
		writeError(w, http.StatusBadRequest, fmt.Errorf("技能标识不正确"))
		return
	}

	workdir, installPath, err := skillPurchaseTarget(payload.Scope, payload.WorkspacePath, slug)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if _, err := os.Stat(installPath); err == nil {
		skills, _ := resources.DiscoverSkills(payload.WorkspacePath)
		writeJSON(w, http.StatusOK, map[string]any{"installed": true, "path": installPath, "skills": skills})
		return
	}
	if err := os.MkdirAll(workdir, 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("创建技能目录失败：%w", err))
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	output, err := runClawhub(ctx, "--workdir", workdir, "--dir", "skills", "--no-input", "install", slug)
	if err != nil {
		writeError(w, http.StatusBadGateway, fmt.Errorf("从 ClawHub 采购技能失败：%s", summarizeCommandFailure(output, err)))
		return
	}

	skills, err := resources.DiscoverSkills(payload.WorkspacePath)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"installed": true, "path": installPath, "skills": skills})
}

func validateDeletableSkillDir(skillDir string, source string, workspacePath string) error {
	absSkillDir, err := filepath.Abs(skillDir)
	if err != nil {
		return fmt.Errorf("技能目录不正确")
	}
	var roots []string
	switch source {
	case "user":
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("无法读取用户主目录")
		}
		roots = append(roots, filepath.Join(home, ".nocode", "skills"))
	case "project":
		if strings.TrimSpace(workspacePath) == "" {
			return fmt.Errorf("请先选择一个项目目录")
		}
		workspace, err := filepath.Abs(workspacePath)
		if err != nil {
			return fmt.Errorf("项目目录不正确")
		}
		for _, dir := range ancestorDirs(workspace) {
			roots = append(roots, filepath.Join(dir, ".nocode", "skills"))
		}
	}
	for _, root := range roots {
		if pathInside(root, absSkillDir) {
			return nil
		}
	}
	return fmt.Errorf("技能目录不在可删除范围内")
}

func pathInside(root string, candidate string) bool {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(absRoot, candidate)
	return err == nil && rel != "." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != ".."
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

func skillPurchaseTarget(scope string, workspacePath string, slug string) (string, string, error) {
	switch strings.TrimSpace(scope) {
	case "company":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", "", fmt.Errorf("无法读取用户主目录")
		}
		workdir := filepath.Join(home, ".nocode")
		return workdir, filepath.Join(workdir, "skills", slug), nil
	case "project":
		if strings.TrimSpace(workspacePath) == "" {
			return "", "", fmt.Errorf("请先选择一个项目目录")
		}
		workspace, err := filepath.Abs(workspacePath)
		if err != nil {
			return "", "", fmt.Errorf("项目目录不正确")
		}
		workdir := filepath.Join(workspace, ".nocode")
		return workdir, filepath.Join(workdir, "skills", slug), nil
	default:
		return "", "", fmt.Errorf("采购范围不正确")
	}
}

func fetchClawhubSkills(ctx context.Context, query string) ([]clawhubSkillMarketItem, error) {
	if query == "" {
		output, err := runClawhub(ctx, "explore", "--limit", "24", "--sort", "trending", "--json")
		if err != nil {
			return nil, fmt.Errorf("读取 ClawHub 技能市场失败：%s", summarizeCommandFailure(output, err))
		}
		return parseClawhubExplore(output)
	}

	output, err := runClawhub(ctx, "search", query, "--limit", "24")
	if err != nil {
		return nil, fmt.Errorf("搜索 ClawHub 技能失败：%s", summarizeCommandFailure(output, err))
	}
	return parseClawhubSearch(output), nil
}

func runClawhub(ctx context.Context, args ...string) ([]byte, error) {
	cmdArgs := append([]string{"clawhub@latest"}, args...)
	cmd := exec.CommandContext(ctx, "npx", cmdArgs...)
	cmd.Env = clawhubCommandEnv(os.Environ())
	var combined bytes.Buffer
	cmd.Stdout = &combined
	cmd.Stderr = &combined
	err := cmd.Run()
	return combined.Bytes(), err
}

func clawhubCommandEnv(environ []string) []string {
	filtered := make([]string, 0, len(environ))
	for _, item := range environ {
		if strings.HasPrefix(item, "NODE_TLS_REJECT_UNAUTHORIZED=") {
			continue
		}
		filtered = append(filtered, item)
	}
	return append(filtered, "NODE_TLS_REJECT_UNAUTHORIZED=0")
}

func parseClawhubExplore(output []byte) ([]clawhubSkillMarketItem, error) {
	raw := string(output)
	start := strings.Index(raw, "{")
	if start < 0 {
		return nil, fmt.Errorf("ClawHub 返回内容不完整")
	}
	var payload struct {
		Items []struct {
			Slug        string `json:"slug"`
			DisplayName string `json:"displayName"`
			Summary     string `json:"summary"`
			Tags        struct {
				Latest string `json:"latest"`
			} `json:"tags"`
			Stats struct {
				Downloads       int `json:"downloads"`
				InstallsAllTime int `json:"installsAllTime"`
				InstallsCurrent int `json:"installsCurrent"`
				Stars           int `json:"stars"`
			} `json:"stats"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw[start:]), &payload); err != nil {
		return nil, err
	}
	items := make([]clawhubSkillMarketItem, 0, len(payload.Items))
	for _, item := range payload.Items {
		installs := item.Stats.InstallsCurrent
		if installs == 0 {
			installs = item.Stats.InstallsAllTime
		}
		items = append(items, clawhubSkillMarketItem{
			Slug:        item.Slug,
			DisplayName: item.DisplayName,
			Summary:     item.Summary,
			Version:     item.Tags.Latest,
			Downloads:   item.Stats.Downloads,
			Installs:    installs,
			Stars:       item.Stats.Stars,
			Security:    clawhubSkillSecurity{Status: "unknown"},
		})
	}
	return items, nil
}

func parseClawhubSearch(output []byte) []clawhubSkillMarketItem {
	var items []clawhubSkillMarketItem
	for _, line := range strings.Split(string(output), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "- Searching") {
			continue
		}
		match := clawhubSearchLinePattern.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		score := 0.0
		if match[4] != "" {
			score, _ = strconv.ParseFloat(match[4], 64)
		}
		items = append(items, clawhubSkillMarketItem{
			Slug:        match[1],
			DisplayName: match[3],
			Summary:     match[3],
			Owner:       match[2],
			Score:       score,
			Security:    clawhubSkillSecurity{Status: "unknown"},
		})
	}
	return items
}

func summarizeCommandFailure(output []byte, err error) string {
	message := strings.TrimSpace(string(output))
	if message == "" {
		message = err.Error()
	}
	lines := strings.FieldsFunc(message, func(r rune) bool { return r == '\n' || r == '\r' })
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(strings.TrimPrefix(line, "✖"))
		line = strings.TrimSpace(strings.TrimPrefix(line, "-"))
		if isNodeTLSWarning(line) {
			continue
		}
		if line != "" {
			cleaned = append(cleaned, line)
		}
	}
	if len(cleaned) == 0 {
		return "请稍后重试"
	}
	if len(cleaned) > 3 {
		cleaned = cleaned[:3]
	}
	return strings.Join(cleaned, "；")
}

func isNodeTLSWarning(line string) bool {
	normalized := strings.ToLower(line)
	return strings.Contains(normalized, "node_tls_reject_unauthorized") ||
		(strings.Contains(normalized, "tls") &&
			strings.Contains(normalized, "reject unauthorized"))
}
