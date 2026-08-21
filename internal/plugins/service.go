// Package plugins 实现 NoCode 插件包的发现、安装、授权和运行时装载。
package plugins

import (
	"archive/zip"
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/mcp"
	"nocode_go/internal/resources"
	"nocode_go/internal/store"
	"nocode_go/internal/tools"
)

//go:embed all:bundled
var bundledFS embed.FS

const manifestPath = ".codex-plugin/plugin.json"

// CatalogItem 是插件中心展示的可安装插件。
type CatalogItem struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Version      string   `json:"version"`
	Description  string   `json:"description"`
	Author       string   `json:"author,omitempty"`
	Category     string   `json:"category,omitempty"`
	Capabilities []string `json:"capabilities"`
	Source       string   `json:"source"`
	Installed    bool     `json:"installed"`
}

type manifest struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
	Author      struct {
		Name string `json:"name"`
	} `json:"author"`
	Skills     string `json:"skills"`
	MCPServers string `json:"mcpServers"`
	Interface  struct {
		DisplayName  string   `json:"displayName"`
		Category     string   `json:"category"`
		Capabilities []string `json:"capabilities"`
	} `json:"interface"`
	NoCode struct {
		Tools      []string `json:"tools"`
		ToolGroups []string `json:"toolGroups"`
	} `json:"nocode"`
}

// Service 管理公司插件。安装状态由 Store 持久化，插件文件位于独立目录。
type Service struct {
	store         store.Store
	installedRoot string
}

// New 创建插件服务，并把插件技能目录接入资源发现。
func New(statePath string, store store.Store) *Service {
	root := filepath.Join(strings.TrimSpace(statePath), "plugins", "installed")
	service := &Service{store: store, installedRoot: root}
	resources.SetPluginSkillRoot(root)
	return service
}

// InstalledRoot 返回插件包安装目录。
func (s *Service) InstalledRoot() string { return s.installedRoot }

// List 返回内置市场与当前安装、授权状态。
func (s *Service) List(ctx context.Context) ([]CatalogItem, domain.PluginSettings, error) {
	settings, err := s.store.GetSettings(ctx)
	if err != nil {
		return nil, domain.PluginSettings{}, err
	}
	installed := make(map[string]bool, len(settings.Plugins.Installations))
	for _, item := range settings.Plugins.Installations {
		installed[item.ID] = true
	}
	entries, err := fs.ReadDir(bundledFS, "bundled")
	if err != nil {
		return nil, domain.PluginSettings{}, err
	}
	items := make([]CatalogItem, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pluginManifest, err := readManifestFS(bundledFS, path.Join("bundled", entry.Name(), manifestPath))
		if err != nil {
			continue
		}
		items = append(items, catalogItem(pluginManifest, "bundled", installed[pluginManifest.Name]))
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	return items, settings.Plugins, nil
}

// InstallBundled 安装一个随 NoCode 发布的插件。
func (s *Service) InstallBundled(ctx context.Context, pluginID string) (domain.PluginInstallation, []tools.Tool, error) {
	pluginID, err := validPluginID(pluginID)
	if err != nil {
		return domain.PluginInstallation{}, nil, err
	}
	sourceRoot := path.Join("bundled", pluginID)
	pluginManifest, err := readManifestFS(bundledFS, path.Join(sourceRoot, manifestPath))
	if err != nil || pluginManifest.Name != pluginID {
		return domain.PluginInstallation{}, nil, fmt.Errorf("插件不存在")
	}
	if err := s.ensureNotInstalled(ctx, pluginID); err != nil {
		return domain.PluginInstallation{}, nil, err
	}
	target := filepath.Join(s.installedRoot, pluginID)
	if err := os.MkdirAll(s.installedRoot, 0o755); err != nil {
		return domain.PluginInstallation{}, nil, err
	}
	if err := os.RemoveAll(target); err != nil {
		return domain.PluginInstallation{}, nil, err
	}
	if err := copyEmbeddedDir(bundledFS, sourceRoot, target); err != nil {
		return domain.PluginInstallation{}, nil, err
	}
	installation, loadedTools, err := s.inspectInstalled(ctx, pluginManifest, target, "bundled")
	if err != nil {
		_ = os.RemoveAll(target)
		return domain.PluginInstallation{}, nil, err
	}
	if _, err := s.store.UpdateSettings(ctx, func(settings domain.Settings) (domain.Settings, error) {
		settings.Plugins.Installations = replaceInstallation(settings.Plugins.Installations, installation)
		return settings, nil
	}); err != nil {
		_ = os.RemoveAll(target)
		return domain.PluginInstallation{}, nil, err
	}
	return installation, loadedTools, nil
}

// InstallZip 从本地 ZIP 安装一个 Codex 结构插件包。
func (s *Service) InstallZip(ctx context.Context, raw []byte) (domain.PluginInstallation, []tools.Tool, error) {
	if len(raw) == 0 || len(raw) > 64<<20 {
		return domain.PluginInstallation{}, nil, fmt.Errorf("插件包为空或超过 64MB")
	}
	reader, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return domain.PluginInstallation{}, nil, fmt.Errorf("插件包不是有效 ZIP")
	}
	prefix, pluginManifest, err := manifestFromZip(reader)
	if err != nil {
		return domain.PluginInstallation{}, nil, err
	}
	pluginID, err := validPluginID(pluginManifest.Name)
	if err != nil {
		return domain.PluginInstallation{}, nil, err
	}
	if err := s.ensureNotInstalled(ctx, pluginID); err != nil {
		return domain.PluginInstallation{}, nil, err
	}
	target := filepath.Join(s.installedRoot, pluginID)
	if err := os.MkdirAll(s.installedRoot, 0o755); err != nil {
		return domain.PluginInstallation{}, nil, err
	}
	if err := os.RemoveAll(target); err != nil {
		return domain.PluginInstallation{}, nil, err
	}
	if err := extractPluginZip(reader, prefix, target); err != nil {
		_ = os.RemoveAll(target)
		return domain.PluginInstallation{}, nil, err
	}
	installation, loadedTools, err := s.inspectInstalled(ctx, pluginManifest, target, "zip")
	if err != nil {
		_ = os.RemoveAll(target)
		return domain.PluginInstallation{}, nil, err
	}
	if _, err := s.store.UpdateSettings(ctx, func(settings domain.Settings) (domain.Settings, error) {
		settings.Plugins.Installations = replaceInstallation(settings.Plugins.Installations, installation)
		return settings, nil
	}); err != nil {
		_ = os.RemoveAll(target)
		return domain.PluginInstallation{}, nil, err
	}
	return installation, loadedTools, nil
}

// Uninstall 卸载插件并删除它的全部授权。
func (s *Service) Uninstall(ctx context.Context, pluginID string) error {
	pluginID, err := validPluginID(pluginID)
	if err != nil {
		return err
	}
	if _, err := s.store.UpdateSettings(ctx, func(settings domain.Settings) (domain.Settings, error) {
		installations := settings.Plugins.Installations[:0]
		for _, item := range settings.Plugins.Installations {
			if item.ID != pluginID {
				installations = append(installations, item)
			}
		}
		grants := settings.Plugins.Grants[:0]
		for _, grant := range settings.Plugins.Grants {
			if grant.PluginID != pluginID {
				grants = append(grants, grant)
			}
		}
		settings.Plugins.Installations = installations
		settings.Plugins.Grants = grants
		return settings, nil
	}); err != nil {
		return err
	}
	return os.RemoveAll(filepath.Join(s.installedRoot, pluginID))
}

// SetGrant 设置岗位或员工的插件开关。
func (s *Service) SetGrant(ctx context.Context, grant domain.PluginGrant) (domain.PluginSettings, error) {
	grant.PluginID = strings.TrimSpace(grant.PluginID)
	grant.SubjectType = strings.TrimSpace(grant.SubjectType)
	grant.SubjectID = strings.TrimSpace(grant.SubjectID)
	if grant.PluginID == "" || grant.SubjectID == "" || (grant.SubjectType != domain.PluginSubjectPosition && grant.SubjectType != domain.PluginSubjectEmployee) {
		return domain.PluginSettings{}, fmt.Errorf("插件授权目标无效")
	}
	settings, err := s.store.UpdateSettings(ctx, func(settings domain.Settings) (domain.Settings, error) {
		installed := false
		for _, item := range settings.Plugins.Installations {
			if item.ID == grant.PluginID {
				installed = true
				break
			}
		}
		if !installed {
			return settings, fmt.Errorf("插件尚未安装")
		}
		updated := false
		for index := range settings.Plugins.Grants {
			item := &settings.Plugins.Grants[index]
			if item.PluginID == grant.PluginID && item.SubjectType == grant.SubjectType && item.SubjectID == grant.SubjectID {
				*item = grant
				updated = true
				break
			}
		}
		if !updated {
			settings.Plugins.Grants = append(settings.Plugins.Grants, grant)
		}
		return settings, nil
	})
	return settings.Plugins, err
}

// ClearGrant 删除一个员工显式开关，使其重新继承岗位授权。
func (s *Service) ClearGrant(ctx context.Context, pluginID string, subjectType string, subjectID string) (domain.PluginSettings, error) {
	pluginID = strings.TrimSpace(pluginID)
	subjectType = strings.TrimSpace(subjectType)
	subjectID = strings.TrimSpace(subjectID)
	settings, err := s.store.UpdateSettings(ctx, func(settings domain.Settings) (domain.Settings, error) {
		grants := settings.Plugins.Grants[:0]
		for _, grant := range settings.Plugins.Grants {
			if grant.PluginID == pluginID && grant.SubjectType == subjectType && grant.SubjectID == subjectID {
				continue
			}
			grants = append(grants, grant)
		}
		settings.Plugins.Grants = grants
		return settings, nil
	})
	return settings.Plugins, err
}

// RuntimeTools 加载当前所有已启用插件的 MCP 工具。
func (s *Service) RuntimeTools(ctx context.Context) ([]tools.Tool, error) {
	settings, err := s.store.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	var result []tools.Tool
	for _, installation := range settings.Plugins.Installations {
		if !installation.Enabled {
			continue
		}
		pluginManifest, err := readManifestFile(filepath.Join(s.installedRoot, installation.ID, manifestPath))
		if err != nil {
			continue
		}
		servers, err := readMCPSettings(filepath.Join(s.installedRoot, installation.ID), pluginManifest)
		if err != nil {
			return nil, err
		}
		loaded, err := mcp.LoadTools(ctx, domain.McpSettings{Servers: servers})
		if err != nil {
			return nil, err
		}
		result = append(result, loaded...)
	}
	return result, nil
}

func (s *Service) inspectInstalled(ctx context.Context, pluginManifest manifest, root string, source string) (domain.PluginInstallation, []tools.Tool, error) {
	servers, err := readMCPSettings(root, pluginManifest)
	if err != nil {
		return domain.PluginInstallation{}, nil, err
	}
	loadedTools, err := mcp.LoadTools(ctx, domain.McpSettings{Servers: servers})
	if err != nil {
		return domain.PluginInstallation{}, nil, fmt.Errorf("连接插件 MCP 失败: %w", err)
	}
	skills := discoverPluginSkillNames(root, pluginManifest.Name)
	toolNames := make([]string, 0, len(loadedTools))
	for _, tool := range loadedTools {
		toolNames = append(toolNames, tool.Spec().Name)
	}
	serverNames := make([]string, 0, len(servers))
	for _, server := range servers {
		serverNames = append(serverNames, server.Name)
	}
	return domain.PluginInstallation{
		ID: pluginManifest.Name, Name: displayName(pluginManifest), Version: pluginManifest.Version,
		Description: pluginManifest.Description, Author: pluginManifest.Author.Name, Source: source,
		Enabled: true, InstalledAt: time.Now().UTC().Format(time.RFC3339), Skills: skills,
		MCPServers: serverNames, Tools: unique(pluginManifest.NoCode.Tools), ToolGroups: unique(pluginManifest.NoCode.ToolGroups),
		MCPToolNames: unique(toolNames),
	}, loadedTools, nil
}

func catalogItem(item manifest, source string, installed bool) CatalogItem {
	capabilities := append([]string(nil), item.Interface.Capabilities...)
	if item.Skills != "" {
		capabilities = append(capabilities, "Skills")
	}
	if item.MCPServers != "" {
		capabilities = append(capabilities, "MCP")
	}
	if len(item.NoCode.Tools)+len(item.NoCode.ToolGroups) > 0 {
		capabilities = append(capabilities, "NoCode Tools")
	}
	return CatalogItem{ID: item.Name, Name: displayName(item), Version: item.Version, Description: item.Description, Author: item.Author.Name, Category: item.Interface.Category, Capabilities: unique(capabilities), Source: source, Installed: installed}
}

func displayName(item manifest) string {
	if value := strings.TrimSpace(item.Interface.DisplayName); value != "" {
		return value
	}
	return item.Name
}

func readManifestFS(source fs.FS, name string) (manifest, error) {
	raw, err := fs.ReadFile(source, name)
	if err != nil {
		return manifest{}, err
	}
	return parseManifest(raw)
}

func readManifestFile(name string) (manifest, error) {
	raw, err := os.ReadFile(name)
	if err != nil {
		return manifest{}, err
	}
	return parseManifest(raw)
}

func parseManifest(raw []byte) (manifest, error) {
	var item manifest
	if err := json.Unmarshal(raw, &item); err != nil {
		return manifest{}, fmt.Errorf("plugin.json 格式无效")
	}
	if _, err := validPluginID(item.Name); err != nil || strings.TrimSpace(item.Version) == "" || strings.TrimSpace(item.Description) == "" {
		return manifest{}, fmt.Errorf("plugin.json 缺少有效的 name、version 或 description")
	}
	return item, nil
}

func validPluginID(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || value == "." || value == ".." || strings.ContainsAny(value, `/\\`) {
		return "", fmt.Errorf("插件 ID 无效")
	}
	for _, char := range value {
		if !((char >= 'a' && char <= 'z') || (char >= '0' && char <= '9') || char == '-' || char == '_') {
			return "", fmt.Errorf("插件 ID 只能包含小写字母、数字、横线和下划线")
		}
	}
	return value, nil
}

func copyEmbeddedDir(source fs.FS, sourceRoot string, targetRoot string) error {
	return fs.WalkDir(source, sourceRoot, func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative := strings.TrimPrefix(strings.TrimPrefix(name, sourceRoot), "/")
		if relative == "" {
			return nil
		}
		target := filepath.Join(targetRoot, filepath.FromSlash(relative))
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		raw, err := fs.ReadFile(source, name)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, raw, 0o644)
	})
}

func discoverPluginSkillNames(root string, pluginID string) []string {
	entries, err := os.ReadDir(filepath.Join(root, "skills"))
	if err != nil {
		return []string{}
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, pluginID+":"+entry.Name())
		}
	}
	sort.Strings(names)
	return unique(names)
}

func readMCPSettings(root string, pluginManifest manifest) ([]domain.McpServerSettings, error) {
	configured := strings.TrimSpace(pluginManifest.MCPServers)
	if configured == "" {
		if _, err := os.Stat(filepath.Join(root, ".mcp.json")); errors.Is(err, os.ErrNotExist) {
			return []domain.McpServerSettings{}, nil
		}
		configured = ".mcp.json"
	}
	filePath := filepath.Join(root, filepath.Clean(configured))
	if relative, err := filepath.Rel(root, filePath); err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("插件 MCP 路径越界")
	}
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	var envelope struct {
		MCPServers map[string]json.RawMessage `json:"mcpServers"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, fmt.Errorf(".mcp.json 格式无效")
	}
	serversRaw := envelope.MCPServers
	if serversRaw == nil {
		if err := json.Unmarshal(raw, &serversRaw); err != nil {
			return nil, fmt.Errorf(".mcp.json 格式无效")
		}
	}
	names := make([]string, 0, len(serversRaw))
	for name := range serversRaw {
		names = append(names, name)
	}
	sort.Strings(names)
	servers := make([]domain.McpServerSettings, 0, len(names))
	for _, name := range names {
		var config struct {
			Type    string            `json:"type"`
			Command string            `json:"command"`
			Args    []string          `json:"args"`
			Env     map[string]string `json:"env"`
			URL     string            `json:"url"`
			Headers map[string]string `json:"headers"`
			CWD     string            `json:"cwd"`
		}
		if err := json.Unmarshal(serversRaw[name], &config); err != nil {
			return nil, fmt.Errorf("MCP %s 配置无效", name)
		}
		server := domain.McpServerSettings{Name: pluginManifest.Name + "__" + name, Type: config.Type, Command: config.Command, Args: config.Args, URL: config.URL, Enabled: true}
		if server.Type == "" {
			if server.URL != "" {
				server.Type = "http"
			} else {
				server.Type = "stdio"
			}
		}
		server.CWD = root
		if strings.TrimSpace(config.CWD) != "" {
			server.CWD = filepath.Join(root, filepath.Clean(config.CWD))
		}
		for key, value := range config.Env {
			server.Env = append(server.Env, domain.McpEnvItem{Name: key, Value: value})
		}
		for key, value := range config.Headers {
			server.Headers = append(server.Headers, domain.McpEnvItem{Name: key, Value: value})
		}
		servers = append(servers, server)
	}
	return servers, nil
}

func replaceInstallation(items []domain.PluginInstallation, next domain.PluginInstallation) []domain.PluginInstallation {
	for index := range items {
		if items[index].ID == next.ID {
			items[index] = next
			return items
		}
	}
	return append(items, next)
}

func (s *Service) ensureNotInstalled(ctx context.Context, pluginID string) error {
	settings, err := s.store.GetSettings(ctx)
	if err != nil {
		return err
	}
	for _, installation := range settings.Plugins.Installations {
		if installation.ID == pluginID {
			return fmt.Errorf("插件已经安装，请先卸载当前版本")
		}
	}
	return nil
}

func unique(values []string) []string {
	seen := map[string]bool{}
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" && !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	return result
}

func manifestFromZip(reader *zip.Reader) (string, manifest, error) {
	for _, file := range reader.File {
		clean := path.Clean(strings.TrimPrefix(file.Name, "./"))
		if clean != manifestPath && !strings.HasSuffix(clean, "/"+manifestPath) {
			continue
		}
		stream, err := file.Open()
		if err != nil {
			return "", manifest{}, err
		}
		raw, readErr := io.ReadAll(io.LimitReader(stream, 1<<20))
		_ = stream.Close()
		if readErr != nil {
			return "", manifest{}, readErr
		}
		item, err := parseManifest(raw)
		if err != nil {
			return "", manifest{}, err
		}
		return strings.TrimSuffix(clean, manifestPath), item, nil
	}
	return "", manifest{}, fmt.Errorf("插件包缺少 .codex-plugin/plugin.json")
}

func extractPluginZip(reader *zip.Reader, prefix string, target string) error {
	for _, file := range reader.File {
		clean := path.Clean(strings.TrimPrefix(file.Name, "./"))
		if prefix != "" {
			if !strings.HasPrefix(clean, prefix) {
				continue
			}
			clean = strings.TrimPrefix(clean, prefix)
		}
		clean = strings.TrimPrefix(clean, "/")
		if clean == "" || clean == "." {
			continue
		}
		destination := filepath.Join(target, filepath.FromSlash(clean))
		relative, err := filepath.Rel(target, destination)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return fmt.Errorf("插件包包含越界路径")
		}
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(destination, 0o755); err != nil {
				return err
			}
			continue
		}
		if file.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("插件包不能包含符号链接")
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			return err
		}
		stream, err := file.Open()
		if err != nil {
			return err
		}
		output, err := os.OpenFile(destination, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if err != nil {
			_ = stream.Close()
			return err
		}
		_, copyErr := io.Copy(output, io.LimitReader(stream, 64<<20))
		closeErr := output.Close()
		_ = stream.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}
