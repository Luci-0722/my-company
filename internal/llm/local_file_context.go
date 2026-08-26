package llm

import (
	"encoding/json"
	"strings"

	"nocode_go/internal/domain"
)

type localFilePromptReference struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	SizeBytes int64  `json:"sizeBytes"`
}

// LocalFileContext 将路径元数据编码为模型可识别的只读引用，不读取或嵌入文件内容。
func LocalFileContext(blocks []domain.ContentBlock) string {
	references := make([]localFilePromptReference, 0)
	for _, block := range blocks {
		if block.Type != domain.ContentLocalFilePath || strings.TrimSpace(block.FilePath) == "" {
			continue
		}
		references = append(references, localFilePromptReference{
			Path: block.FilePath, Name: block.FileName, SizeBytes: block.FileSizeBytes,
		})
	}
	if len(references) == 0 {
		return ""
	}
	encoded, err := json.Marshal(references)
	if err != nil {
		return ""
	}
	return "用户从桌面输入框粘贴了以下本地文件引用。需要文件内容时，先使用只读工具读取对应的精确绝对路径；未读取前不要声称已经查看，也不要据此访问父目录或写入文件。\n<local_file_references>" + string(encoded) + "</local_file_references>"
}
