package resources

import (
	"embed"
	"strings"
)

// embeddedMemoryDictionary 保存内置记忆搜索词典，确保发布版二进制不依赖外部词典文件。
//
//go:embed memory_dict/domain.txt
var embeddedMemoryDictionary embed.FS

// MemoryDomainDictionary 返回记忆搜索领域词典内容。
func MemoryDomainDictionary() string {
	data, err := embeddedMemoryDictionary.ReadFile("memory_dict/domain.txt")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}
