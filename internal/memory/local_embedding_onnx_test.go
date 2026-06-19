//go:build nocode_onnx_inprocess

package memory_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"nocode_go/internal/memory"
)

func TestMiniLMLocalEmbeddingProviderSmoke(t *testing.T) {
	if os.Getenv("NOCODE_RUN_LOCAL_EMBEDDING_SMOKE") != "1" {
		t.Skip("设置 NOCODE_RUN_LOCAL_EMBEDDING_SMOKE=1 后运行真实本地模型 smoke test")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	provider := &memory.MiniLMLocalEmbeddingProvider{
		ModelsDir: filepath.Join(home, ".nocode", "models", "embedding"),
	}
	client, metadata, err := provider.LocalEmbeddingClient(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	vectors, err := client.Embed(context.Background(), []string{"长期记忆系统", "用户喜欢吃水果"})
	if err != nil {
		t.Fatal(err)
	}
	if metadata.Model == "" || metadata.Dimensions != 384 {
		t.Fatalf("metadata = %#v", metadata)
	}
	if len(vectors) != 2 || len(vectors[0]) != 384 || len(vectors[1]) != 384 {
		t.Fatalf("vector dimensions = %d/%d, vectors=%#v", len(vectors[0]), len(vectors[1]), vectors)
	}
}
