package llm

import (
	"strings"
	"testing"

	"nocode_go/internal/domain"
)

func TestLocalFileContextEscapesMetadataWithoutReadingContent(t *testing.T) {
	context := LocalFileContext([]domain.ContentBlock{{
		Type: domain.ContentLocalFilePath, FilePath: "/tmp/quote\"\nfile.txt", FileName: "quote\".txt", FileSizeBytes: 123,
	}})
	if !strings.Contains(context, `"path":"/tmp/quote\"\nfile.txt"`) || !strings.Contains(context, `"sizeBytes":123`) {
		t.Fatalf("context=%q", context)
	}
	if strings.Contains(context, "FILE_SECRET_CONTENT") || !strings.Contains(context, "先使用只读工具") {
		t.Fatalf("context=%q", context)
	}
}
