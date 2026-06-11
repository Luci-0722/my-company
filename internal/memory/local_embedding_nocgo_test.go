//go:build !cgo

package memory_test

import (
	"testing"

	"nocode_go/internal/memory"
)

func TestDefaultLocalEmbeddingProviderExistsWithoutCGO(t *testing.T) {
	t.Setenv("NOCODE_MEMORY_LOCAL_EMBEDDING", "on")
	if provider := memory.DefaultLocalEmbeddingProvider(); provider == nil {
		t.Fatal("默认本地向量化 provider 在 CGO=0 构建中不应该为空")
	}
}
