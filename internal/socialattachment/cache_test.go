package socialattachment

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestCacheSavesContentAddressedFileAndVerifiesHash(t *testing.T) {
	cache, err := NewCache(filepath.Join(t.TempDir(), "attachments"))
	if err != nil {
		t.Fatal(err)
	}
	first, err := cache.Save(context.Background(), bytes.NewReader([]byte("hello attachment")))
	if err != nil {
		t.Fatal(err)
	}
	second, err := cache.SaveExpected(context.Background(), bytes.NewReader([]byte("hello attachment")), first.SizeBytes, first.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	if first.Path != second.Path || first.Kind != "file" {
		t.Fatalf("缓存没有按内容复用: first=%#v second=%#v", first, second)
	}
	content, err := os.ReadFile(first.Path)
	if err != nil || string(content) != "hello attachment" {
		t.Fatalf("缓存正文错误: %q err=%v", content, err)
	}
	if _, err := cache.SaveExpected(context.Background(), bytes.NewReader([]byte("changed")), 7, first.SHA256); err == nil {
		t.Fatal("哈希不一致应被拒绝")
	}
}

func TestCacheRefusesPathsOutsideBlobRoot(t *testing.T) {
	root := t.TempDir()
	cache, err := NewCache(filepath.Join(root, "attachments"))
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "outside.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.Open(outside); err == nil {
		t.Fatal("缓存不应打开根目录外文件")
	}
}
