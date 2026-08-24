package plugins

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	"nocode_go/internal/domain"
	"nocode_go/internal/resources"
	"nocode_go/internal/store"
	"nocode_go/internal/tools"
)

func TestSignedPluginInstallAndUninstall(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	stateRoot := t.TempDir()
	service := NewWithTrustStore(stateRoot, memory, map[string]ed25519.PublicKey{"test-publisher": publicKey})
	raw := buildSignedPlugin(t, privateKey, pluginFixture{ID: "fixture-plugin", Platform: runtime.GOOS + "-" + runtime.GOARCH})

	installation, loadedTools, err := service.InstallZip(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	if installation.ID != "fixture-plugin" || !installation.SignatureVerified || installation.PublisherKeyID != "test-publisher" || len(installation.Skills) != 1 || len(loadedTools) != 0 {
		t.Fatalf("安装结果错误: %#v", installation)
	}
	if installation.ApprovalMode != approvalModeGrant || installation.Digest == "" {
		t.Fatalf("签名或执行模式快照缺失: %#v", installation)
	}
	if _, err := os.Stat(filepath.Join(service.InstalledRoot(), installation.ID, manifestPath)); err != nil {
		t.Fatalf("插件文件未落盘: %v", err)
	}

	entries, err := resources.DiscoverSkillEntries(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	foundSkill := false
	for _, entry := range entries {
		if entry.Name == "fixture-plugin:workflow" && entry.Source == "plugin:fixture-plugin" {
			foundSkill = true
		}
	}
	if !foundSkill {
		t.Fatalf("未发现插件 Skill: %#v", entries)
	}

	dataPath := filepath.Join(service.dataRoot, installation.ID)
	if err := os.MkdirAll(dataPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataPath, "state.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := service.Uninstall(ctx, installation.ID); err != nil {
		t.Fatal(err)
	}
	for _, removed := range []string{filepath.Join(service.InstalledRoot(), installation.ID), dataPath} {
		if _, err := os.Stat(removed); !os.IsNotExist(err) {
			t.Fatalf("卸载后路径仍存在: %s err=%v", removed, err)
		}
	}
	settings, err := memory.GetSettings(ctx)
	if err != nil || len(settings.Plugins.Installations) != 0 {
		t.Fatalf("插件状态未清理: %#v err=%v", settings.Plugins, err)
	}
}

func TestPluginMentionCatalogAndValidation(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	service := NewWithTrustStore(t.TempDir(), memory, map[string]ed25519.PublicKey{"test-publisher": publicKey})
	if _, _, err := service.InstallZip(ctx, buildSignedPlugin(t, privateKey, pluginFixture{ID: "fixture-plugin", Platform: runtime.GOOS + "-" + runtime.GOARCH})); err != nil {
		t.Fatal(err)
	}

	catalog, err := service.MentionCatalog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog) != 1 || catalog[0].ID != "fixture-plugin" || len(catalog[0].Skills) != 1 || catalog[0].Skills[0].Name != "fixture-plugin:workflow" {
		t.Fatalf("候选目录错误: %#v", catalog)
	}
	validated, err := service.ValidateMentions(ctx, []domain.PluginMention{
		{Kind: domain.PluginMentionPlugin, PluginID: "fixture-plugin", PluginName: "伪造名称"},
		{Kind: domain.PluginMentionSkill, PluginID: "fixture-plugin", PluginName: "伪造名称", SkillName: "fixture-plugin:workflow"},
		{Kind: domain.PluginMentionPlugin, PluginID: "fixture-plugin", PluginName: "重复"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(validated) != 2 || validated[0].PluginName != "测试插件" || validated[1].SkillName != "fixture-plugin:workflow" {
		t.Fatalf("结构化引用没有按顺序规范化并去重: %#v", validated)
	}
	if _, err := service.ValidateMentions(ctx, []domain.PluginMention{{Kind: domain.PluginMentionSkill, PluginID: "fixture-plugin", SkillName: "fixture-plugin:forged"}}); err == nil || !strings.Contains(err.Error(), "Skill") {
		t.Fatalf("伪造 Skill 没有被拒绝: %v", err)
	}
	if err := service.Uninstall(ctx, "fixture-plugin"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ValidateMentions(ctx, []domain.PluginMention{{Kind: domain.PluginMentionPlugin, PluginID: "fixture-plugin"}}); err == nil || !strings.Contains(err.Error(), "卸载") {
		t.Fatalf("已卸载插件没有被拒绝: %v", err)
	}
}

func TestPluginRejectsTamperingAndUnknownPublisher(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	service := NewWithTrustStore(t.TempDir(), store.NewMemoryStore(), map[string]ed25519.PublicKey{"test-publisher": publicKey})

	tampered := buildSignedPlugin(t, privateKey, pluginFixture{ID: "tampered", Platform: runtime.GOOS + "-" + runtime.GOARCH, TamperAfterSign: true})
	if _, _, err := service.InstallZip(context.Background(), tampered); err == nil || !strings.Contains(err.Error(), "校验失败") {
		t.Fatalf("篡改包没有被拒绝: %v", err)
	}

	unknown := buildSignedPlugin(t, privateKey, pluginFixture{ID: "unknown", Platform: runtime.GOOS + "-" + runtime.GOARCH, Publisher: "other-publisher"})
	if _, _, err := service.InstallZip(context.Background(), unknown); err == nil || !strings.Contains(err.Error(), "发布者不受信任") {
		t.Fatalf("未知发布者没有被拒绝: %v", err)
	}
}

func TestPluginRejectsUnsupportedPlatformAndExternalCommand(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	service := NewWithTrustStore(t.TempDir(), store.NewMemoryStore(), map[string]ed25519.PublicKey{"test-publisher": publicKey})

	unsupported := buildSignedPlugin(t, privateKey, pluginFixture{ID: "wrong-platform", Platform: "unsupported-platform"})
	if _, _, err := service.InstallZip(context.Background(), unsupported); err == nil || !strings.Contains(err.Error(), "不支持当前系统") {
		t.Fatalf("错误平台没有被拒绝: %v", err)
	}

	external := buildSignedPlugin(t, privateKey, pluginFixture{ID: "external-command", Platform: runtime.GOOS + "-" + runtime.GOARCH, MCPCommand: "/bin/sh"})
	if _, _, err := service.InstallZip(context.Background(), external); err == nil || !strings.Contains(err.Error(), "必须位于插件目录内") {
		t.Fatalf("外部 MCP 命令没有被拒绝: %v", err)
	}
}

func TestPluginRejectsSymlink(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw := buildSignedPlugin(t, privateKey, pluginFixture{ID: "symlink", Platform: runtime.GOOS + "-" + runtime.GOARCH, AddSymlink: true})
	service := NewWithTrustStore(t.TempDir(), store.NewMemoryStore(), map[string]ed25519.PublicKey{"test-publisher": publicKey})
	if _, _, err := service.InstallZip(context.Background(), raw); err == nil || !strings.Contains(err.Error(), "符号链接") {
		t.Fatalf("符号链接没有被拒绝: %v", err)
	}
}

func TestPluginRejectsTraversalAndUnsignedRootFile(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	service := NewWithTrustStore(t.TempDir(), store.NewMemoryStore(), map[string]ed25519.PublicKey{"test-publisher": publicKey})
	for name, entry := range map[string]string{
		"path traversal": "../escape",
		"root file":      "unsigned-outside-root.txt",
	} {
		t.Run(name, func(t *testing.T) {
			raw := buildSignedPlugin(t, privateKey, pluginFixture{
				ID: "safe-root", Platform: runtime.GOOS + "-" + runtime.GOARCH,
				RootPrefix: "safe-root/", ExtraEntry: entry,
			})
			if _, _, err := service.InstallZip(context.Background(), raw); err == nil {
				t.Fatalf("危险 ZIP 条目没有被拒绝: %s", entry)
			}
		})
	}
}

func TestExternalSignedPackageWhenProvided(t *testing.T) {
	packagePath := strings.TrimSpace(os.Getenv("NOCODE_PLUGIN_TEST_PACKAGE"))
	if packagePath == "" {
		t.Skip("未提供外部签名插件包")
	}
	raw, err := os.ReadFile(packagePath)
	if err != nil {
		t.Fatal(err)
	}
	service := New(t.TempDir(), store.NewMemoryStore())
	installation, loadedTools, err := service.InstallZip(context.Background(), raw)
	if err != nil {
		t.Fatal(err)
	}
	if !installation.SignatureVerified || len(installation.MCPToolNames) == 0 || len(loadedTools) == 0 {
		t.Fatalf("外部插件没有提供经过验证的 MCP 工具: %#v", installation)
	}
}

func TestEmbeddedOfficialCatalogAndInstall(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	service := New(t.TempDir(), memory)

	catalog, err := service.OfficialCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog) == 0 {
		t.Fatal("官方插件目录为空")
	}
	var supported *OfficialPlugin
	for index := range catalog {
		item := &catalog[index]
		if !item.SignatureVerified || item.PublisherKeyID == "" || item.Digest == "" {
			t.Fatalf("官方插件缺少签名信息: %#v", item)
		}
		if item.Supported && supported == nil {
			supported = item
		}
	}
	if supported == nil {
		t.Skipf("官方插件暂不支持测试平台 %s-%s", runtime.GOOS, runtime.GOARCH)
	}

	installation, loadedTools, err := service.InstallOfficial(ctx, supported.ID)
	if err != nil {
		t.Fatal(err)
	}
	if installation.Source != "official" || !installation.SignatureVerified || len(loadedTools) == 0 {
		t.Fatalf("官方插件安装结果错误: %#v tools=%d", installation, len(loadedTools))
	}
	for _, loaded := range loadedTools {
		if loaded.Spec().PermissionMode != tools.PermissionNone {
			t.Fatalf("官方插件工具不应触发逐次审批: %#v", loaded.Spec())
		}
	}
	settings, err := memory.GetSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(settings.Plugins.Installations) != 1 || !settings.Plugins.Installations[0].Enabled {
		t.Fatalf("官方插件安装后应对公司启用: %#v", settings.Plugins.Installations)
	}
	if _, _, err := service.InstallOfficial(ctx, "missing-official-plugin"); err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Fatalf("不存在的官方插件没有被拒绝: %v", err)
	}
}

type pluginFixture struct {
	ID              string
	Platform        string
	Publisher       string
	MCPCommand      string
	TamperAfterSign bool
	AddSymlink      bool
	RootPrefix      string
	ExtraEntry      string
}

func buildSignedPlugin(t *testing.T, privateKey ed25519.PrivateKey, fixture pluginFixture) []byte {
	t.Helper()
	publisher := fixture.Publisher
	if publisher == "" {
		publisher = "test-publisher"
	}
	manifestValue := map[string]any{
		"name": fixture.ID, "version": "0.1.0", "description": "测试插件",
		"author": map[string]any{"name": "NoCode Test"}, "skills": "./skills/",
		"interface": map[string]any{"displayName": "测试插件", "category": "Test", "capabilities": []string{"Read"}},
		"nocode": map[string]any{
			"platforms": []string{fixture.Platform}, "permissions": []string{"screen-recording"},
			"approvalMode": approvalModeGrant, "publisherKeyId": publisher,
		},
	}
	files := map[string][]byte{
		"skills/workflow/SKILL.md": []byte("---\nname: workflow\ndescription: 测试工作流。\n---\n\n执行测试。\n"),
	}
	if fixture.MCPCommand != "" {
		manifestValue["mcpServers"] = "./.mcp.json"
		mcpRaw, err := json.Marshal(map[string]any{"mcpServers": map[string]any{"fixture": map[string]any{"command": fixture.MCPCommand}}})
		if err != nil {
			t.Fatal(err)
		}
		files[".mcp.json"] = mcpRaw
	}
	manifestRaw, err := json.MarshalIndent(manifestValue, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	files[manifestPath] = manifestRaw

	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	checksums := checksumManifest{Algorithm: "sha256", Files: make([]checksumFile, 0, len(names))}
	for _, name := range names {
		digest := sha256.Sum256(files[name])
		checksums.Files = append(checksums.Files, checksumFile{Path: name, SHA256: hex.EncodeToString(digest[:])})
	}
	checksumsRaw, err := json.Marshal(checksums)
	if err != nil {
		t.Fatal(err)
	}
	files[checksumsPath] = checksumsRaw
	files[signaturePath] = []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(privateKey, checksumsRaw)))
	if fixture.TamperAfterSign {
		files["skills/workflow/SKILL.md"] = append(files["skills/workflow/SKILL.md"], []byte("篡改")...)
	}

	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	names = names[:0]
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		header := &zip.FileHeader{Name: fixture.RootPrefix + name, Method: zip.Deflate}
		header.SetMode(0o644)
		entry, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(files[name]); err != nil {
			t.Fatal(err)
		}
	}
	if fixture.AddSymlink {
		header := &zip.FileHeader{Name: "unsafe-link", Method: zip.Store}
		header.SetMode(os.ModeSymlink | 0o777)
		entry, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte("/tmp/target")); err != nil {
			t.Fatal(err)
		}
	}
	if fixture.ExtraEntry != "" {
		header := &zip.FileHeader{Name: fixture.ExtraEntry, Method: zip.Deflate}
		header.SetMode(0o644)
		entry, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte("unsigned")); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}
