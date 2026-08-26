package api

import (
	"fmt"
	"strings"

	"nocode_go/internal/clipboardfiles"
	"nocode_go/internal/domain"
)

const maxMessageAttachments = 6

// messageContent 为普通发送、等待输入和轮次重写构造同一份可信内容块。
func messageContent(text string, attachments []compatAttachment) ([]domain.ContentBlock, error) {
	if strings.TrimSpace(text) == "" && len(attachments) == 0 {
		return nil, fmt.Errorf("请输入消息内容或添加附件")
	}
	if len(attachments) > maxMessageAttachments {
		return nil, fmt.Errorf("每条消息最多添加 %d 个图片或文件附件", maxMessageAttachments)
	}
	content := make([]domain.ContentBlock, 0, len(attachments)+1)
	if text != "" {
		content = append(content, domain.ContentBlock{Type: domain.ContentText, Text: text})
	}
	seenPaths := make(map[string]struct{}, len(attachments))
	for _, attachment := range attachments {
		switch attachment.Type {
		case "image":
			if strings.TrimSpace(attachment.DataURL) == "" {
				return nil, fmt.Errorf("图片附件内容为空")
			}
			content = append(content, domain.ContentBlock{Type: domain.ContentImageURL, ImageURL: attachment.DataURL})
		case "local_file":
			file, err := clipboardfiles.Validate(attachment.Path)
			if err != nil {
				return nil, err
			}
			pathKey := clipboardfiles.PathKey(file.Path)
			if _, exists := seenPaths[pathKey]; exists {
				return nil, fmt.Errorf("同一个本地文件不能重复添加：%s", file.Name)
			}
			seenPaths[pathKey] = struct{}{}
			content = append(content, domain.ContentBlock{
				Type: domain.ContentLocalFilePath, FilePath: file.Path,
				FileName: file.Name, FileSizeBytes: file.SizeBytes,
			})
		default:
			return nil, fmt.Errorf("不支持的附件类型：%s", attachment.Type)
		}
	}
	return content, nil
}
