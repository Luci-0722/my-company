package plugins

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"nocode_go/internal/domain"
	"nocode_go/internal/resources"
	"nocode_go/internal/store"
)

func TestBundledPluginInstallGrantAndUninstall(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	service := New(t.TempDir(), memory)

	catalog, initial, err := service.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog) != 3 || len(initial.Installations) != 0 {
		t.Fatalf("初始插件中心内容错误: catalog=%d settings=%#v", len(catalog), initial)
	}

	installation, loadedTools, err := service.InstallBundled(ctx, "developer-tools")
	if err != nil {
		t.Fatal(err)
	}
	if installation.ID != "developer-tools" || len(installation.Skills) != 1 || len(installation.ToolGroups) != 3 || len(loadedTools) != 0 {
		t.Fatalf("安装结果错误: %#v", installation)
	}
	if _, err := os.Stat(filepath.Join(service.InstalledRoot(), "developer-tools", manifestPath)); err != nil {
		t.Fatalf("插件文件未落盘: %v", err)
	}

	entries, err := resources.DiscoverSkillEntries(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	foundSkill := false
	for _, entry := range entries {
		if entry.Name == "developer-tools:code-change" && entry.Source == "plugin:developer-tools" {
			foundSkill = true
		}
	}
	if !foundSkill {
		t.Fatalf("未发现插件 Skill: %#v", entries)
	}

	pluginSettings, err := service.SetGrant(ctx, domain.PluginGrant{PluginID: installation.ID, SubjectType: domain.PluginSubjectPosition, SubjectID: "001", Enabled: true})
	if err != nil || len(pluginSettings.Grants) != 1 {
		t.Fatalf("保存授权失败: settings=%#v err=%v", pluginSettings, err)
	}
	pluginSettings, err = service.ClearGrant(ctx, installation.ID, domain.PluginSubjectPosition, "001")
	if err != nil || len(pluginSettings.Grants) != 0 {
		t.Fatalf("清除授权失败: settings=%#v err=%v", pluginSettings, err)
	}

	if err := service.Uninstall(ctx, installation.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(service.InstalledRoot(), installation.ID)); !os.IsNotExist(err) {
		t.Fatalf("插件目录仍然存在: %v", err)
	}
	settings, err := memory.GetSettings(ctx)
	if err != nil || len(settings.Plugins.Installations) != 0 {
		t.Fatalf("插件安装状态未清除: %#v err=%v", settings.Plugins, err)
	}
}
