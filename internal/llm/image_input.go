package llm

import (
	"fmt"

	"nocode_go/internal/domain"
)

// WithoutImageInput 返回不包含图片块的请求，用于显式配置为文本类型的模型。
func WithoutImageInput(req Request) Request {
	next := req
	next.Messages = make([]domain.Message, len(req.Messages))
	for index, message := range req.Messages {
		next.Messages[index] = message
		next.Messages[index].Content = make([]domain.ContentBlock, 0, len(message.Content))
		imageCount := 0
		for _, block := range message.Content {
			if block.Type == domain.ContentImageURL {
				imageCount++
				continue
			}
			next.Messages[index].Content = append(next.Messages[index].Content, block)
		}
		if imageCount > 0 {
			next.Messages[index].Content = append(next.Messages[index].Content, domain.ContentBlock{
				Type: domain.ContentText,
				Text: fmt.Sprintf("（该消息包含 %d 张图片；当前模型类型设置为文本，图片未发送。）", imageCount),
			})
		}
	}
	return next
}
