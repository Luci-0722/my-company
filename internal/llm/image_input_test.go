package llm

import (
	"strings"
	"testing"

	"nocode_go/internal/domain"
)

func TestWithoutImageInputRemovesImagesWithoutMutatingOriginalRequest(t *testing.T) {
	req := Request{Messages: []domain.Message{{
		Role: domain.RoleUser,
		Content: []domain.ContentBlock{
			{Type: domain.ContentText, Text: "请看图"},
			{Type: domain.ContentImageURL, ImageURL: "data:image/png;base64,aaa"},
		},
	}}}

	next := WithoutImageInput(req)
	if len(req.Messages[0].Content) != 2 {
		t.Fatalf("原请求被修改：%#v", req.Messages[0].Content)
	}
	if len(next.Messages[0].Content) != 2 {
		t.Fatalf("文本请求内容 = %#v", next.Messages[0].Content)
	}
	for _, block := range next.Messages[0].Content {
		if block.Type == domain.ContentImageURL {
			t.Fatalf("文本请求仍包含图片：%#v", next.Messages[0].Content)
		}
	}
	if !strings.Contains(next.Messages[0].Content[1].Text, "模型类型设置为文本") {
		t.Fatalf("缺少图片省略说明：%#v", next.Messages[0].Content)
	}
}
