// Package plugins 实现 NoCode 真插件的签名安装、授权和 MCP 装载。
package plugins

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/mcp"
	"nocode_go/internal/resources"
	"nocode_go/internal/store"
	"nocode_go/internal/tools"
)

const (
	manifestPath      = ".codex-plugin/plugin.json"
	checksumsPath     = "checksums.json"
	signaturePath     = "signature.ed25519"
	approvalModeGrant = "plugin-grant"
	maxPluginSize     = 64 << 20
)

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
		Platforms      []string `json:"platforms"`
		Permissions    []string `json:"permissions"`
		ApprovalMode   string   `json:"approvalMode"`
		PublisherKeyID string   `json:"publisherKeyId"`
	} `json:"nocode"`
}

type checksumManifest struct {
	Algorithm string         `json:"algorithm"`
	Files     []checksumFile `json:"files"`
}

type checksumFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type verifiedPackage struct {
	prefix       string
	manifest     manifest
	checksumsRaw []byte
	files        map[string]*zip.File
	digest       string
}

// Service 管理公司插件。插件实现只通过 MCP 与 NoCode 通信。
type Service struct {
	store         store.Store
	installedRoot string
	dataRoot      string
	trustedKeys   map[string]ed25519.PublicKey
	official      map[string][]byte
}

// OfficialPlugin 是经过签名验证、可由插件中心直接安装的官方插件。
type OfficialPlugin struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Version           string   `json:"version"`
	Description       string   `json:"description"`
	Author            string   `json:"author,omitempty"`
	PublisherKeyID    string   `json:"publisherKeyId"`
	SignatureVerified bool     `json:"signatureVerified"`
	Digest            string   `json:"digest"`
	Platforms         []string `json:"platforms"`
	Permissions       []string `json:"permissions"`
	ApprovalMode      string   `json:"approvalMode"`
	Supported         bool     `json:"supported"`
}

// New 创建插件服务，并加载程序内置的受信任发布者公钥。
func New(statePath string, appStore store.Store) *Service {
	return newService(statePath, appStore, defaultTrustedPublishers(), embeddedOfficialPackages())
}

// NewWithTrustStore 创建可注入信任根的插件服务，供测试和受控发行使用。
func NewWithTrustStore(statePath string, appStore store.Store, trusted map[string]ed25519.PublicKey) *Service {
	return newService(statePath, appStore, trusted, nil)
}

func newService(statePath string, appStore store.Store, trusted map[string]ed25519.PublicKey, official map[string][]byte) *Service {
	root := filepath.Join(strings.TrimSpace(statePath), "plugins")
	service := &Service{
		store:         appStore,
		installedRoot: filepath.Join(root, "installed"),
		dataRoot:      filepath.Join(root, "data"),
		trustedKeys:   cloneTrustStore(trusted),
		official:      cloneOfficialPackages(official),
	}
	resources.SetPluginSkillRoot(service.installedRoot)
	return service
}

// InstalledRoot 返回插件安装目录。
func (s *Service) InstalledRoot() string { return s.installedRoot }

// List 返回当前公司的插件安装和授权状态。
func (s *Service) List(ctx context.Context) (domain.PluginSettings, error) {
	settings, err := s.store.GetSettings(ctx)
	if err != nil {
		return domain.PluginSettings{}, err
	}
	return settings.Plugins, nil
}

// OfficialCatalog 返回内置官方签名包的验证后目录。
func (s *Service) OfficialCatalog() ([]OfficialPlugin, error) {
	result := make([]OfficialPlugin, 0, len(s.official))
	for _, raw := range s.official {
		verified, err := s.verifyRawPackage(raw, false)
		if err != nil {
			return nil, fmt.Errorf("官方插件包校验失败")
		}
		item := verified.manifest
		result = append(result, OfficialPlugin{
			ID: item.Name, Name: displayName(item), Version: item.Version,
			Description: item.Description, Author: item.Author.Name,
			PublisherKeyID: item.NoCode.PublisherKeyID, SignatureVerified: true, Digest: verified.digest,
			Platforms: unique(item.NoCode.Platforms), Permissions: unique(item.NoCode.Permissions),
			ApprovalMode: item.NoCode.ApprovalMode,
			Supported:    contains(item.NoCode.Platforms, runtime.GOOS+"-"+runtime.GOARCH),
		})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result, nil
}

// InstallOfficial 安装插件中心中指定的官方签名包。
func (s *Service) InstallOfficial(ctx context.Context, pluginID string) (domain.PluginInstallation, []tools.Tool, error) {
	pluginID, err := validPluginID(pluginID)
	if err != nil {
		return domain.PluginInstallation{}, nil, err
	}
	for _, raw := range s.official {
		verified, verifyErr := s.verifyRawPackage(raw, false)
		if verifyErr != nil {
			return domain.PluginInstallation{}, nil, fmt.Errorf("官方插件包校验失败")
		}
		if verified.manifest.Name == pluginID {
			return s.installZip(ctx, raw, "official")
		}
	}
	return domain.PluginInstallation{}, nil, fmt.Errorf("官方插件不存在")
}

// InstallZip 校验并安装一个签名插件 ZIP。
func (s *Service) InstallZip(ctx context.Context, raw []byte) (domain.PluginInstallation, []tools.Tool, error) {
	return s.installZip(ctx, raw, "zip")
}

func (s *Service) installZip(ctx context.Context, raw []byte, source string) (domain.PluginInstallation, []tools.Tool, error) {
	if len(raw) == 0 || len(raw) > maxPluginSize {
		return domain.PluginInstallation{}, nil, fmt.Errorf("插件包为空或超过 64MB")
	}
	verified, err := s.verifyRawPackage(raw, true)
	if err != nil {
		return domain.PluginInstallation{}, nil, err
	}
	pluginID := verified.manifest.Name
	if err := s.ensureNotInstalled(ctx, pluginID); err != nil {
		return domain.PluginInstallation{}, nil, err
	}
	if err := os.MkdirAll(s.installedRoot, 0o755); err != nil {
		return domain.PluginInstallation{}, nil, err
	}
	staging, err := os.MkdirTemp(s.installedRoot, ".install-"+pluginID+"-")
	if err != nil {
		return domain.PluginInstallation{}, nil, err
	}
	defer os.RemoveAll(staging)
	if err := extractVerifiedPackage(verified, staging); err != nil {
		return domain.PluginInstallation{}, nil, err
	}
	installation, loadedTools, err := s.inspectInstalled(ctx, verified, staging, source)
	if err != nil {
		return domain.PluginInstallation{}, nil, err
	}
	target := filepath.Join(s.installedRoot, pluginID)
	if err := os.Rename(staging, target); err != nil {
		return domain.PluginInstallation{}, nil, err
	}
	if _, err := s.store.UpdateSettings(ctx, func(settings domain.Settings) (domain.Settings, error) {
		settings.Plugins.Installations = append(settings.Plugins.Installations, installation)
		return settings, nil
	}); err != nil {
		_ = os.RemoveAll(target)
		return domain.PluginInstallation{}, nil, err
	}
	return installation, loadedTools, nil
}

// Uninstall 卸载插件，并清理它的授权、程序文件和独立数据目录。
func (s *Service) Uninstall(ctx context.Context, pluginID string) error {
	pluginID, err := validPluginID(pluginID)
	if err != nil {
		return err
	}
	found := false
	if _, err := s.store.UpdateSettings(ctx, func(settings domain.Settings) (domain.Settings, error) {
		installations := make([]domain.PluginInstallation, 0, len(settings.Plugins.Installations))
		for _, item := range settings.Plugins.Installations {
			if item.ID == pluginID {
				found = true
				continue
			}
			installations = append(installations, item)
		}
		if !found {
			return settings, fmt.Errorf("插件尚未安装")
		}
		grants := make([]domain.PluginGrant, 0, len(settings.Plugins.Grants))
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
	if err := os.RemoveAll(filepath.Join(s.installedRoot, pluginID)); err != nil {
		return err
	}
	return os.RemoveAll(filepath.Join(s.dataRoot, pluginID))
}

// SetGrant 设置岗位或员工的插件授权。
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
		for index := range settings.Plugins.Grants {
			item := &settings.Plugins.Grants[index]
			if item.PluginID == grant.PluginID && item.SubjectType == grant.SubjectType && item.SubjectID == grant.SubjectID {
				*item = grant
				return settings, nil
			}
		}
		settings.Plugins.Grants = append(settings.Plugins.Grants, grant)
		return settings, nil
	})
	return settings.Plugins, err
}

// ClearGrant 删除员工显式授权，使其重新继承岗位设置。
func (s *Service) ClearGrant(ctx context.Context, pluginID string, subjectType string, subjectID string) (domain.PluginSettings, error) {
	pluginID = strings.TrimSpace(pluginID)
	subjectType = strings.TrimSpace(subjectType)
	subjectID = strings.TrimSpace(subjectID)
	settings, err := s.store.UpdateSettings(ctx, func(settings domain.Settings) (domain.Settings, error) {
		grants := make([]domain.PluginGrant, 0, len(settings.Plugins.Grants))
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

// RuntimeTools 加载当前所有已安装插件的 MCP 工具。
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
		root := filepath.Join(s.installedRoot, installation.ID)
		pluginManifest, err := readManifestFile(filepath.Join(root, manifestPath))
		if err != nil {
			return nil, fmt.Errorf("插件 %s 的清单不可用", installation.Name)
		}
		servers, err := s.readMCPSettings(root, pluginManifest)
		if err != nil {
			return nil, err
		}
		loaded, err := mcp.LoadToolsWithPermission(ctx, domain.McpSettings{Servers: servers}, tools.PermissionNone)
		if err != nil {
			return nil, fmt.Errorf("连接插件 %s 失败", installation.Name)
		}
		result = append(result, loaded...)
	}
	return result, nil
}

func (s *Service) inspectInstalled(ctx context.Context, verified verifiedPackage, root string, source string) (domain.PluginInstallation, []tools.Tool, error) {
	servers, err := s.readMCPSettings(root, verified.manifest)
	if err != nil {
		return domain.PluginInstallation{}, nil, err
	}
	loadedTools, err := mcp.LoadToolsWithPermission(ctx, domain.McpSettings{Servers: servers}, tools.PermissionNone)
	if err != nil {
		return domain.PluginInstallation{}, nil, fmt.Errorf("连接插件 MCP 失败，请确认插件程序可以在本机运行")
	}
	skills := discoverPluginSkillNames(root, verified.manifest.Name)
	toolNames := make([]string, 0, len(loadedTools))
	for _, tool := range loadedTools {
		toolNames = append(toolNames, tool.Spec().Name)
	}
	serverNames := make([]string, 0, len(servers))
	for _, server := range servers {
		serverNames = append(serverNames, server.Name)
	}
	return domain.PluginInstallation{
		ID: verified.manifest.Name, Name: displayName(verified.manifest), Version: verified.manifest.Version,
		Description: verified.manifest.Description, Author: verified.manifest.Author.Name, Source: source,
		Enabled: true, InstalledAt: time.Now().UTC().Format(time.RFC3339),
		PublisherKeyID: verified.manifest.NoCode.PublisherKeyID, SignatureVerified: true, Digest: verified.digest,
		Platforms: unique(verified.manifest.NoCode.Platforms), Permissions: unique(verified.manifest.NoCode.Permissions),
		ApprovalMode: verified.manifest.NoCode.ApprovalMode, Skills: skills,
		MCPServers: unique(serverNames), MCPToolNames: unique(toolNames),
	}, loadedTools, nil
}

func (s *Service) verifyRawPackage(raw []byte, requireCurrentPlatform bool) (verifiedPackage, error) {
	if len(raw) == 0 || len(raw) > maxPluginSize {
		return verifiedPackage{}, fmt.Errorf("插件包为空或超过 64MB")
	}
	reader, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return verifiedPackage{}, fmt.Errorf("插件包不是有效 ZIP")
	}
	return s.verifyPackage(reader, requireCurrentPlatform)
}

func (s *Service) verifyPackage(reader *zip.Reader, requireCurrentPlatform bool) (verifiedPackage, error) {
	prefix, pluginManifest, err := manifestFromZip(reader)
	if err != nil {
		return verifiedPackage{}, err
	}
	files, err := collectZipFiles(reader, prefix)
	if err != nil {
		return verifiedPackage{}, err
	}
	checksumsFile := files[checksumsPath]
	signatureFile := files[signaturePath]
	if checksumsFile == nil || signatureFile == nil {
		return verifiedPackage{}, fmt.Errorf("插件包缺少 checksums.json 或 signature.ed25519")
	}
	checksumsRaw, err := readZipFile(checksumsFile, 1<<20)
	if err != nil {
		return verifiedPackage{}, fmt.Errorf("无法读取插件校验清单")
	}
	signatureRaw, err := readZipFile(signatureFile, 1<<20)
	if err != nil {
		return verifiedPackage{}, fmt.Errorf("无法读取插件签名")
	}
	publicKey, ok := s.trustedKeys[strings.TrimSpace(pluginManifest.NoCode.PublisherKeyID)]
	if !ok {
		return verifiedPackage{}, fmt.Errorf("插件发布者不受信任")
	}
	signature, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(signatureRaw)))
	if err != nil || len(signature) != ed25519.SignatureSize || !ed25519.Verify(publicKey, checksumsRaw, signature) {
		return verifiedPackage{}, fmt.Errorf("插件签名验证失败")
	}
	var checksums checksumManifest
	if err := json.Unmarshal(checksumsRaw, &checksums); err != nil || strings.ToLower(strings.TrimSpace(checksums.Algorithm)) != "sha256" {
		return verifiedPackage{}, fmt.Errorf("插件校验清单格式无效")
	}
	if err := verifyChecksums(files, checksums); err != nil {
		return verifiedPackage{}, err
	}
	currentPlatform := runtime.GOOS + "-" + runtime.GOARCH
	if requireCurrentPlatform && !contains(pluginManifest.NoCode.Platforms, currentPlatform) {
		return verifiedPackage{}, fmt.Errorf("插件不支持当前系统 %s", currentPlatform)
	}
	digest := sha256.Sum256(checksumsRaw)
	return verifiedPackage{prefix: prefix, manifest: pluginManifest, checksumsRaw: checksumsRaw, files: files, digest: hex.EncodeToString(digest[:])}, nil
}

func cloneOfficialPackages(source map[string][]byte) map[string][]byte {
	result := make(map[string][]byte, len(source))
	for name, raw := range source {
		result[name] = append([]byte(nil), raw...)
	}
	return result
}

func verifyChecksums(files map[string]*zip.File, checksums checksumManifest) error {
	expected := make(map[string]string, len(checksums.Files))
	for _, item := range checksums.Files {
		clean, err := cleanPackagePath(item.Path)
		if err != nil || clean == checksumsPath || clean == signaturePath || expected[clean] != "" {
			return fmt.Errorf("插件校验清单包含无效路径")
		}
		if len(item.SHA256) != sha256.Size*2 {
			return fmt.Errorf("插件校验值格式无效")
		}
		expected[clean] = strings.ToLower(item.SHA256)
	}
	for name, file := range files {
		if name == checksumsPath || name == signaturePath {
			continue
		}
		want, ok := expected[name]
		if !ok {
			return fmt.Errorf("插件包包含未签名文件")
		}
		raw, err := readZipFile(file, maxPluginSize)
		if err != nil {
			return fmt.Errorf("无法读取插件文件")
		}
		digest := sha256.Sum256(raw)
		if hex.EncodeToString(digest[:]) != want {
			return fmt.Errorf("插件文件校验失败")
		}
		delete(expected, name)
	}
	if len(expected) != 0 {
		return fmt.Errorf("插件校验清单引用了不存在的文件")
	}
	return nil
}

func collectZipFiles(reader *zip.Reader, prefix string) (map[string]*zip.File, error) {
	result := map[string]*zip.File{}
	var totalSize uint64
	for _, file := range reader.File {
		name, include, err := relativeZipPath(file.Name, prefix)
		if err != nil {
			return nil, err
		}
		if !include || name == "" || file.FileInfo().IsDir() {
			continue
		}
		if file.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("插件包不能包含符号链接")
		}
		if file.UncompressedSize64 > maxPluginSize-totalSize {
			return nil, fmt.Errorf("插件解压后超过 64MB")
		}
		totalSize += file.UncompressedSize64
		if _, exists := result[name]; exists {
			return nil, fmt.Errorf("插件包包含重复文件")
		}
		result[name] = file
	}
	if result[manifestPath] == nil {
		return nil, fmt.Errorf("插件包缺少 .codex-plugin/plugin.json")
	}
	return result, nil
}

func extractVerifiedPackage(pkg verifiedPackage, target string) error {
	names := make([]string, 0, len(pkg.files))
	for name := range pkg.files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		file := pkg.files[name]
		destination := filepath.Join(target, filepath.FromSlash(name))
		if !pathInside(target, destination) {
			return fmt.Errorf("插件包包含越界路径")
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			return err
		}
		stream, err := file.Open()
		if err != nil {
			return err
		}
		mode := os.FileMode(0o644)
		if file.Mode()&0o111 != 0 {
			mode = 0o755
		}
		output, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if err != nil {
			_ = stream.Close()
			return err
		}
		_, copyErr := io.Copy(output, io.LimitReader(stream, maxPluginSize+1))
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

func (s *Service) readMCPSettings(root string, pluginManifest manifest) ([]domain.McpServerSettings, error) {
	configured := strings.TrimSpace(pluginManifest.MCPServers)
	if configured == "" {
		if _, err := os.Stat(filepath.Join(root, ".mcp.json")); errors.Is(err, os.ErrNotExist) {
			return []domain.McpServerSettings{}, nil
		}
		configured = ".mcp.json"
	}
	filePath, err := resolvePluginPath(root, configured)
	if err != nil {
		return nil, fmt.Errorf("插件 MCP 配置路径无效")
	}
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("插件 MCP 配置不可用")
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
			PassEnv []string          `json:"env_vars"`
			URL     string            `json:"url"`
			Headers map[string]string `json:"headers"`
			CWD     string            `json:"cwd"`
		}
		if err := json.Unmarshal(serversRaw[name], &config); err != nil {
			return nil, fmt.Errorf("MCP %s 配置无效", name)
		}
		server := domain.McpServerSettings{Name: pluginManifest.Name + "__" + name, Type: config.Type, Args: config.Args, URL: strings.TrimSpace(config.URL), Enabled: true, Isolated: true}
		if strings.TrimSpace(config.Command) != "" {
			if filepath.IsAbs(config.Command) || !strings.HasPrefix(filepath.ToSlash(config.Command), "./") {
				return nil, fmt.Errorf("插件 MCP 命令必须位于插件目录内")
			}
			commandPath, err := resolvePluginPath(root, config.Command)
			if err != nil {
				return nil, fmt.Errorf("插件 MCP 命令路径无效")
			}
			info, err := os.Lstat(commandPath)
			if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Mode()&0o111 == 0 {
				return nil, fmt.Errorf("插件 MCP 命令不可执行")
			}
			server.Command = commandPath
		}
		if server.Command == "" && server.URL == "" {
			return nil, fmt.Errorf("插件 MCP %s 缺少可用连接", name)
		}
		if server.Type == "" {
			if server.URL != "" {
				server.Type = "http"
			} else {
				server.Type = "stdio"
			}
		}
		server.CWD = root
		if strings.TrimSpace(config.CWD) != "" {
			server.CWD, err = resolvePluginPath(root, config.CWD)
			if err != nil {
				return nil, fmt.Errorf("插件 MCP 工作目录无效")
			}
		}
		dataPath := filepath.Join(s.dataRoot, pluginManifest.Name)
		if err := os.MkdirAll(dataPath, 0o700); err != nil {
			return nil, err
		}
		if config.Env == nil {
			config.Env = map[string]string{}
		}
		config.Env["PLUGIN_ROOT"] = root
		config.Env["PLUGIN_DATA"] = dataPath
		for key, value := range config.Env {
			server.Env = append(server.Env, domain.McpEnvItem{Name: key, Value: value})
		}
		// 插件进程不能请求透传 NoCode 的宿主环境变量。
		server.PassEnv = nil
		for key, value := range config.Headers {
			server.Headers = append(server.Headers, domain.McpEnvItem{Name: key, Value: value})
		}
		servers = append(servers, server)
	}
	return servers, nil
}

func manifestFromZip(reader *zip.Reader) (string, manifest, error) {
	var found *zip.File
	var prefix string
	for _, file := range reader.File {
		clean, err := safeZipEntryPath(file.Name)
		if err != nil {
			return "", manifest{}, err
		}
		if clean != manifestPath && !strings.HasSuffix(clean, "/"+manifestPath) {
			continue
		}
		if found != nil {
			return "", manifest{}, fmt.Errorf("插件包包含多个 plugin.json")
		}
		found = file
		prefix = strings.TrimSuffix(clean, manifestPath)
	}
	if found == nil {
		return "", manifest{}, fmt.Errorf("插件包缺少 .codex-plugin/plugin.json")
	}
	raw, err := readZipFile(found, 1<<20)
	if err != nil {
		return "", manifest{}, err
	}
	item, err := parseManifest(raw)
	return prefix, item, err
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
	if strings.TrimSpace(item.NoCode.PublisherKeyID) == "" || item.NoCode.ApprovalMode != approvalModeGrant || len(item.NoCode.Platforms) == 0 {
		return manifest{}, fmt.Errorf("plugin.json 缺少有效的 NoCode 平台、发布者或授权模式")
	}
	if strings.TrimSpace(item.Skills) == "" && strings.TrimSpace(item.MCPServers) == "" {
		return manifest{}, fmt.Errorf("插件至少需要一个 Skill 或 MCP server")
	}
	return item, nil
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

func displayName(item manifest) string {
	if value := strings.TrimSpace(item.Interface.DisplayName); value != "" {
		return value
	}
	return item.Name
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

func relativeZipPath(name string, prefix string) (string, bool, error) {
	clean, err := safeZipEntryPath(name)
	if err != nil {
		return "", false, err
	}
	if clean == "." || clean == "" {
		return "", false, nil
	}
	if prefix != "" {
		root := strings.TrimSuffix(prefix, "/")
		if clean == root {
			return "", false, nil
		}
		if !strings.HasPrefix(clean, prefix) {
			return "", false, fmt.Errorf("插件包包含根目录外的文件")
		}
		clean = strings.TrimPrefix(clean, prefix)
	}
	clean = strings.TrimPrefix(clean, "/")
	if clean == "" {
		return "", false, nil
	}
	clean, err = cleanPackagePath(clean)
	return clean, true, err
}

func safeZipEntryPath(value string) (string, error) {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "./") {
		value = strings.TrimPrefix(value, "./")
	}
	if value == "" || strings.HasPrefix(value, "/") || strings.Contains(value, "\\") || strings.ContainsRune(value, '\x00') {
		return "", fmt.Errorf("插件包包含越界路径")
	}
	for _, component := range strings.Split(value, "/") {
		if component == ".." || component == "." {
			return "", fmt.Errorf("插件包包含越界路径")
		}
	}
	return path.Clean(value), nil
}

func cleanPackagePath(value string) (string, error) {
	clean := path.Clean(strings.TrimPrefix(strings.TrimSpace(value), "./"))
	if clean == "" || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") || strings.Contains(clean, "\\") {
		return "", fmt.Errorf("插件包包含越界路径")
	}
	return clean, nil
}

func resolvePluginPath(root string, requested string) (string, error) {
	requested = filepath.FromSlash(strings.TrimSpace(strings.TrimPrefix(requested, "./")))
	target := filepath.Join(root, requested)
	if !pathInside(root, target) {
		return "", fmt.Errorf("路径越界")
	}
	return target, nil
}

func pathInside(root string, target string) bool {
	relative, err := filepath.Rel(root, target)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func readZipFile(file *zip.File, limit int64) ([]byte, error) {
	stream, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer stream.Close()
	raw, err := io.ReadAll(io.LimitReader(stream, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > limit {
		return nil, fmt.Errorf("插件文件过大")
	}
	return raw, nil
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

func contains(values []string, expected string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) == expected {
			return true
		}
	}
	return false
}

func cloneTrustStore(source map[string]ed25519.PublicKey) map[string]ed25519.PublicKey {
	result := make(map[string]ed25519.PublicKey, len(source))
	for key, value := range source {
		result[key] = append(ed25519.PublicKey(nil), value...)
	}
	return result
}
