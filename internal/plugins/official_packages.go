package plugins

import (
	"embed"
	"path/filepath"
)

// officialPackageFiles 保存由独立插件仓库产出的官方签名包。
// NoCode 只携带发布包，不包含插件源码或实现逻辑。
//
//go:embed official/*.zip
var officialPackageFiles embed.FS

func embeddedOfficialPackages() map[string][]byte {
	entries, err := officialPackageFiles.ReadDir("official")
	if err != nil {
		return map[string][]byte{}
	}
	result := make(map[string][]byte, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".zip" {
			continue
		}
		raw, err := officialPackageFiles.ReadFile("official/" + entry.Name())
		if err == nil {
			result[entry.Name()] = raw
		}
	}
	return result
}
