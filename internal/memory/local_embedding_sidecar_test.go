package memory_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"nocode_go/internal/memory"
)

func TestSidecarLocalEmbeddingProviderUsesHelperProtocol(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("测试使用 POSIX shell helper，Windows 只做编译覆盖")
	}
	helperPath := writeSidecarHelperScript(t)
	provider := &memory.SidecarLocalEmbeddingProvider{
		RuntimeDir: t.TempDir(),
		ModelsDir:  t.TempDir(),
		HelperPath: helperPath,
	}
	client, metadata, err := provider.LocalEmbeddingClient(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if metadata.Model != "sidecar|BAAI/bge-small-zh-v1.5|v1" || metadata.Dimensions != 512 {
		t.Fatalf("metadata = %#v", metadata)
	}
	vectors, err := client.Embed(context.Background(), []string{"长期记忆", "召回"})
	if err != nil {
		t.Fatal(err)
	}
	if len(vectors) != 2 || len(vectors[0]) != 512 || vectors[0][0] != 1 || vectors[1][0] != 2 {
		t.Fatalf("vectors = %#v", vectors)
	}
}

func TestSidecarLocalEmbeddingProviderExtractsEmbeddedHelper(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("测试使用 POSIX shell helper，Windows 只做编译覆盖")
	}
	helperBytes := []byte(sidecarHelperScript)
	sum := sha256.Sum256(helperBytes)
	provider := &memory.SidecarLocalEmbeddingProvider{
		RuntimeDir:     t.TempDir(),
		ModelsDir:      t.TempDir(),
		EmbeddedHelper: helperBytes,
		HelperSHA256:   hex.EncodeToString(sum[:]),
	}
	client, metadata, err := provider.LocalEmbeddingClient(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if metadata.Model == "" || metadata.Dimensions != 512 {
		t.Fatalf("metadata = %#v", metadata)
	}
	vectors, err := client.Embed(context.Background(), []string{"内置 helper", "第二条"})
	if err != nil {
		t.Fatal(err)
	}
	if len(vectors) != 2 || len(vectors[0]) != 512 {
		t.Fatalf("vectors = %#v", vectors)
	}
	extractedPath := filepath.Join(provider.RuntimeDir, "v1", runtime.GOOS+"-"+runtime.GOARCH, "embedding-helper")
	if _, err := os.Stat(extractedPath); err != nil {
		t.Fatalf("helper not extracted: %v", err)
	}
}

func TestMemoryPackageBuildsForWindowsWithoutCGO(t *testing.T) {
	if testing.Short() {
		t.Skip("短测试跳过交叉编译检查")
	}
	outputPath := filepath.Join(t.TempDir(), "memory.test.exe")
	cmd := exec.Command("go", "test", "-c", "-o", outputPath, "./internal/memory")
	cmd.Dir = memoryTestRepoRoot(t)
	cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=0")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("windows cgo-free build failed:\n%s", output)
	}
}

func writeSidecarHelperScript(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "embedding-helper")
	if err := os.WriteFile(path, []byte(sidecarHelperScript), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

const sidecarHelperScript = `#!/bin/sh
while IFS= read -r line; do
  printf '{"id":"test","dimensions":512,"embeddings":['
  printf '['
  i=0
  while [ $i -lt 512 ]; do
    if [ $i -gt 0 ]; then printf ','; fi
    if [ $i -eq 0 ]; then printf '1'; else printf '0'; fi
    i=$((i+1))
  done
  printf '],['
  i=0
  while [ $i -lt 512 ]; do
    if [ $i -gt 0 ]; then printf ','; fi
    if [ $i -eq 0 ]; then printf '2'; else printf '0'; fi
    i=$((i+1))
  done
  printf ']]}\n'
done
`
