package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/httpclient"
	"nocode_go/internal/resources"
)

var (
	clawhubSkillSlugPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	clawhubAPIBaseURL       = "https://clawhub.ai"
	clawhubHTTPClient       = httpclient.New(domain.ProxySettings{}, 45*time.Second)
)

const (
	maxClawhubDownloadBytes = 25 << 20
	maxClawhubFileBytes     = 10 << 20
	maxClawhubZipFiles      = 512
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

func (s *Server) handleImportSkill(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxClawhubDownloadBytes)
	if err := r.ParseMultipartForm(maxClawhubDownloadBytes); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("导入文件过大或表单格式不正确"))
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请选择要导入的技能 zip 包"))
		return
	}
	defer file.Close()
	body, err := io.ReadAll(io.LimitReader(file, maxClawhubDownloadBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("读取导入文件失败"))
		return
	}
	if int64(len(body)) > maxClawhubDownloadBytes {
		writeError(w, http.StatusBadRequest, fmt.Errorf("导入文件过大"))
		return
	}
	slug, err := skillSlugFromZip(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	workdir, installPath, err := skillPurchaseTarget(r.FormValue("scope"), r.FormValue("workspace_path"), slug)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if _, err := os.Stat(installPath); err == nil {
		writeError(w, http.StatusConflict, fmt.Errorf("技能已存在，请先删除后再导入"))
		return
	}
	if err := os.MkdirAll(workdir, 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("创建技能目录失败：%w", err))
		return
	}
	if err := installSkillZipArchive(body, installPath); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	skills, err := resources.DiscoverSkills(r.FormValue("workspace_path"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"imported": true, "name": slug, "path": installPath, "skills": skills})
}

func (s *Server) handleSkillMarket(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("query"))
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	client, err := s.clawhubClient(ctx, 45*time.Second)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	items, err := fetchClawhubSkillsWithClient(ctx, client, query)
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
	client, err := s.clawhubClient(ctx, 90*time.Second)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	err = installClawhubSkillWithClient(ctx, client, slug, installPath)
	if err != nil {
		writeError(w, http.StatusBadGateway, fmt.Errorf("从 ClawHub 采购技能失败：%s", err))
		return
	}

	skills, err := resources.DiscoverSkills(payload.WorkspacePath)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"installed": true, "path": installPath, "skills": skills})
}

func (s *Server) clawhubClient(ctx context.Context, timeout time.Duration) (*http.Client, error) {
	settings, err := s.store.GetSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("读取代理设置失败：%w", err)
	}
	return httpclient.New(settings.Proxy, timeout), nil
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
	return fetchClawhubSkillsWithClient(ctx, clawhubHTTPClient, query)
}

func fetchClawhubSkillsWithClient(ctx context.Context, client *http.Client, query string) ([]clawhubSkillMarketItem, error) {
	if query == "" {
		items, err := fetchClawhubTrendingSkills(ctx, client, true)
		if err != nil {
			return nil, fmt.Errorf("读取 ClawHub 技能市场失败：%w", err)
		}
		if len(items) == 0 {
			items, err = fetchClawhubTrendingSkills(ctx, client, false)
			if err != nil {
				return nil, fmt.Errorf("读取 ClawHub 技能市场失败：%w", err)
			}
		}
		return items, nil
	}

	var payload struct {
		Results []struct {
			Score       float64 `json:"score"`
			Slug        string  `json:"slug"`
			DisplayName string  `json:"displayName"`
			Summary     string  `json:"summary"`
			Version     string  `json:"version"`
			OwnerHandle string  `json:"ownerHandle"`
		} `json:"results"`
	}
	if err := clawhubGetJSON(ctx, client, "/api/v1/search", map[string]string{
		"q":                 query,
		"limit":             "24",
		"nonSuspiciousOnly": "true",
	}, &payload); err != nil {
		return nil, fmt.Errorf("搜索 ClawHub 技能失败：%w", err)
	}
	items := make([]clawhubSkillMarketItem, 0, len(payload.Results))
	for _, item := range payload.Results {
		items = append(items, clawhubSkillMarketItem{
			Slug:        item.Slug,
			DisplayName: item.DisplayName,
			Summary:     item.Summary,
			Owner:       item.OwnerHandle,
			Version:     item.Version,
			Score:       item.Score,
			Security:    clawhubSkillSecurity{Status: "unknown"},
		})
	}
	return items, nil
}

func fetchClawhubTrendingSkills(ctx context.Context, client *http.Client, nonSuspiciousOnly bool) ([]clawhubSkillMarketItem, error) {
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
	params := map[string]string{
		"limit": "24",
		"sort":  "trending",
	}
	if nonSuspiciousOnly {
		params["nonSuspiciousOnly"] = "true"
	}
	if err := clawhubGetJSON(ctx, client, "/api/v1/skills", params, &payload); err != nil {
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

func clawhubGetJSON(ctx context.Context, client *http.Client, endpoint string, params map[string]string, out any) error {
	body, err := clawhubGetBytes(ctx, client, endpoint, params, maxClawhubDownloadBytes)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("ClawHub 返回内容无法解析")
	}
	return nil
}

func installClawhubSkill(ctx context.Context, slug string, installPath string) error {
	return installClawhubSkillWithClient(ctx, clawhubHTTPClient, slug, installPath)
}

func installClawhubSkillWithClient(ctx context.Context, client *http.Client, slug string, installPath string) error {
	body, err := clawhubGetBytes(ctx, client, "/api/v1/download", map[string]string{
		"slug": slug,
		"tag":  "latest",
	}, maxClawhubDownloadBytes)
	if err != nil {
		return err
	}
	return installSkillZipArchive(body, installPath)
}

func skillSlugFromZip(body []byte) (string, error) {
	reader, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return "", fmt.Errorf("技能包不是有效 zip")
	}
	if len(reader.File) == 0 || len(reader.File) > maxClawhubZipFiles {
		return "", fmt.Errorf("技能包文件数量不正确")
	}
	for _, file := range reader.File {
		name, err := normalizedSkillZipName(file.Name)
		if err != nil {
			return "", err
		}
		if file.FileInfo().IsDir() || name != "SKILL.md" {
			continue
		}
		if file.UncompressedSize64 > maxClawhubFileBytes {
			return "", fmt.Errorf("技能包内 SKILL.md 过大")
		}
		content, err := readSkillZipFile(file)
		if err != nil {
			return "", err
		}
		slug := skillSlugFromMarkdown(string(content))
		if !clawhubSkillSlugPattern.MatchString(slug) {
			return "", fmt.Errorf("SKILL.md 中的 name 不正确")
		}
		return slug, nil
	}
	return "", fmt.Errorf("技能包缺少根目录 SKILL.md")
}

func skillSlugFromMarkdown(markdown string) string {
	text := strings.TrimSpace(markdown)
	if !strings.HasPrefix(text, "---") {
		return ""
	}
	rest := text[3:]
	close := strings.Index(rest, "\n---")
	if close < 0 {
		return ""
	}
	for _, line := range strings.Split(rest[:close], "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok || strings.TrimSpace(key) != "name" {
			continue
		}
		return strings.Trim(strings.TrimSpace(value), `"'`)
	}
	return ""
}

func installSkillZipArchive(body []byte, installPath string) error {
	reader, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return fmt.Errorf("技能包不是有效 zip")
	}
	if len(reader.File) == 0 || len(reader.File) > maxClawhubZipFiles {
		return fmt.Errorf("技能包文件数量不正确")
	}

	parent := filepath.Dir(installPath)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("创建技能目录失败：%w", err)
	}
	tmpDir, err := os.MkdirTemp(parent, "."+filepath.Base(installPath)+".tmp-")
	if err != nil {
		return fmt.Errorf("创建临时技能目录失败：%w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = os.RemoveAll(tmpDir)
		}
	}()

	hasSkillMD := false
	for _, file := range reader.File {
		name, err := normalizedSkillZipName(file.Name)
		if err != nil {
			return err
		}
		if name == "" {
			continue
		}
		destination, err := safeSkillZipDestination(tmpDir, name)
		if err != nil {
			return err
		}
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(destination, 0o755); err != nil {
				return fmt.Errorf("创建技能子目录失败：%w", err)
			}
			continue
		}
		if file.UncompressedSize64 > maxClawhubFileBytes {
			return fmt.Errorf("技能包内文件过大：%s", name)
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			return fmt.Errorf("创建技能子目录失败：%w", err)
		}
		if err := extractClawhubZipFile(file, destination); err != nil {
			return err
		}
		if name == "SKILL.md" {
			hasSkillMD = true
		}
	}
	if !hasSkillMD {
		return fmt.Errorf("技能包缺少根目录 SKILL.md")
	}
	if err := os.Rename(tmpDir, installPath); err != nil {
		return fmt.Errorf("写入技能目录失败：%w", err)
	}
	committed = true
	return nil
}

func clawhubGetBytes(ctx context.Context, client *http.Client, endpoint string, params map[string]string, maxBytes int64) ([]byte, error) {
	requestURL := clawhubRequestURL(endpoint, params)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return nil, fmt.Errorf("ClawHub 请求地址不正确")
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("无法连接 ClawHub：%w", err)
	}
	defer response.Body.Close()
	body, readErr := io.ReadAll(io.LimitReader(response.Body, maxBytes+1))
	if readErr != nil {
		return nil, fmt.Errorf("读取 ClawHub 响应失败")
	}
	if int64(len(body)) > maxBytes {
		return nil, fmt.Errorf("ClawHub 响应过大")
	}
	if response.StatusCode == http.StatusTooManyRequests {
		retryAfter := strings.TrimSpace(response.Header.Get("Retry-After"))
		if retryAfter != "" {
			return nil, fmt.Errorf("ClawHub 请求过于频繁，请 %s 秒后重试", retryAfter)
		}
		return nil, fmt.Errorf("ClawHub 请求过于频繁，请稍后重试")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		message := strings.TrimSpace(string(body))
		if message == "" {
			message = response.Status
		}
		return nil, fmt.Errorf("ClawHub 返回错误：%s", firstLine(message))
	}
	return body, nil
}

func clawhubRequestURL(endpoint string, params map[string]string) string {
	query := url.Values{}
	for key, value := range params {
		query.Set(key, value)
	}
	requestURL := strings.TrimRight(clawhubAPIBaseURL, "/") + endpoint
	if len(query) > 0 {
		requestURL += "?" + query.Encode()
	}
	return requestURL
}

func normalizedSkillZipName(name string) (string, error) {
	normalized := strings.TrimSpace(strings.ReplaceAll(filepath.ToSlash(name), "\\", "/"))
	if normalized == "" {
		return "", nil
	}
	if strings.HasPrefix(normalized, "/") || strings.Contains(normalized, ":") {
		return "", fmt.Errorf("技能包包含不安全路径：%s", name)
	}
	for _, segment := range strings.Split(normalized, "/") {
		if segment == ".." {
			return "", fmt.Errorf("技能包包含不安全路径：%s", name)
		}
	}
	cleaned := path.Clean(normalized)
	if cleaned == "." {
		return "", nil
	}
	return cleaned, nil
}

func safeSkillZipDestination(root string, name string) (string, error) {
	destination := filepath.Join(root, filepath.FromSlash(name))
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("技能目录不正确")
	}
	absDestination, err := filepath.Abs(destination)
	if err != nil {
		return "", fmt.Errorf("技能文件路径不正确")
	}
	if !pathInside(absRoot, absDestination) && absRoot != absDestination {
		return "", fmt.Errorf("技能包包含不安全路径：%s", name)
	}
	return destination, nil
}

func extractClawhubZipFile(file *zip.File, destination string) error {
	content, err := readSkillZipFile(file)
	if err != nil {
		return err
	}
	mode := file.Mode().Perm()
	if mode == 0 {
		mode = 0o644
	}
	target, err := os.OpenFile(destination, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return fmt.Errorf("写入技能文件失败：%w", err)
	}
	defer target.Close()
	if _, err := target.Write(content); err != nil {
		return fmt.Errorf("写入技能文件失败：%w", err)
	}
	return nil
}

func readSkillZipFile(file *zip.File) ([]byte, error) {
	source, err := file.Open()
	if err != nil {
		return nil, fmt.Errorf("读取技能文件失败：%w", err)
	}
	defer source.Close()
	content, err := io.ReadAll(io.LimitReader(source, maxClawhubFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取技能文件失败：%w", err)
	}
	if int64(len(content)) > maxClawhubFileBytes {
		return nil, fmt.Errorf("技能包内文件过大：%s", file.Name)
	}
	return content, nil
}

func firstLine(message string) string {
	lines := strings.FieldsFunc(message, func(r rune) bool { return r == '\n' || r == '\r' })
	if len(lines) == 0 {
		return "请稍后重试"
	}
	return strings.TrimSpace(lines[0])
}
