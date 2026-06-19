package memory

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// SidecarLocalEmbeddingProvider 通过独立 helper 进程提供本地向量化能力。
type SidecarLocalEmbeddingProvider struct {
	RuntimeDir     string
	ModelsDir      string
	HelperPath     string
	EmbeddedHelper []byte
	HelperSHA256   string

	mu       sync.Mutex
	client   MemoryEmbeddingClient
	metadata LocalEmbeddingMetadata
}

func newDefaultLocalEmbeddingDelegate() LocalEmbeddingProvider {
	return &SidecarLocalEmbeddingProvider{
		RuntimeDir:     defaultLocalEmbeddingRuntimeDir(),
		ModelsDir:      defaultLocalEmbeddingModelsDir(),
		EmbeddedHelper: localEmbeddingSidecarHelperBytes,
		HelperSHA256:   localEmbeddingSidecarHelperSHA256,
	}
}

func (p *SidecarLocalEmbeddingProvider) LocalEmbeddingClient(ctx context.Context) (MemoryEmbeddingClient, LocalEmbeddingMetadata, error) {
	if err := ctx.Err(); err != nil {
		return nil, LocalEmbeddingMetadata{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.client != nil {
		return p.client, p.metadata, nil
	}
	helperPath, err := p.ensureHelper(ctx)
	if err != nil {
		return nil, LocalEmbeddingMetadata{}, err
	}
	modelsDir := strings.TrimSpace(p.ModelsDir)
	if modelsDir == "" {
		modelsDir = defaultLocalEmbeddingModelsDir()
	}
	if err := os.MkdirAll(modelsDir, 0o755); err != nil {
		return nil, LocalEmbeddingMetadata{}, err
	}
	client, err := startSidecarEmbeddingClient(ctx, helperPath, modelsDir)
	if err != nil {
		return nil, LocalEmbeddingMetadata{}, err
	}
	p.client = client
	p.metadata = LocalEmbeddingMetadata{
		Model:      localEmbeddingRuntimeProviderName + "|" + defaultLocalEmbeddingModel + "|" + defaultLocalEmbeddingSidecarVersion,
		Dimensions: defaultLocalEmbeddingDimensions,
	}
	return p.client, p.metadata, nil
}

func (p *SidecarLocalEmbeddingProvider) ensureHelper(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if helperPath := strings.TrimSpace(p.HelperPath); helperPath != "" {
		return helperPath, nil
	}
	if helperPath := strings.TrimSpace(os.Getenv("NOCODE_MEMORY_EMBEDDING_HELPER")); helperPath != "" {
		return helperPath, nil
	}
	if len(p.EmbeddedHelper) == 0 {
		return "", fmt.Errorf("local embedding sidecar helper is not bundled")
	}
	runtimeDir := strings.TrimSpace(p.RuntimeDir)
	if runtimeDir == "" {
		runtimeDir = defaultLocalEmbeddingRuntimeDir()
	}
	targetDir := filepath.Join(runtimeDir, defaultLocalEmbeddingSidecarVersion, runtime.GOOS+"-"+runtime.GOARCH)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return "", err
	}
	targetPath := filepath.Join(targetDir, sidecarHelperExecutableName())
	if helperFileMatches(targetPath, p.HelperSHA256) {
		return targetPath, nil
	}
	if err := verifyHelperBytes(p.EmbeddedHelper, p.HelperSHA256); err != nil {
		return "", err
	}
	tmpPath := targetPath + ".tmp"
	if err := os.WriteFile(tmpPath, p.EmbeddedHelper, 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(tmpPath, targetPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return targetPath, nil
}

type sidecarEmbeddingClient struct {
	mu        sync.Mutex
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	stdout    *bufio.Reader
	modelsDir string
	nextID    int64
}

type sidecarEmbeddingRequest struct {
	ID        string   `json:"id"`
	Method    string   `json:"method"`
	Model     string   `json:"model"`
	ModelsDir string   `json:"models_dir"`
	Input     []string `json:"input"`
}

type sidecarEmbeddingResponse struct {
	ID         string      `json:"id"`
	Dimensions int         `json:"dimensions"`
	Embeddings [][]float64 `json:"embeddings"`
	Error      string      `json:"error"`
}

func startSidecarEmbeddingClient(ctx context.Context, helperPath string, modelsDir string) (*sidecarEmbeddingClient, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cmd := exec.Command(helperPath)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &sidecarEmbeddingClient{
		cmd:       cmd,
		stdin:     stdin,
		stdout:    bufio.NewReader(stdout),
		modelsDir: modelsDir,
	}, nil
}

func (c *sidecarEmbeddingClient) Embed(ctx context.Context, input []string) ([][]float64, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(input) == 0 {
		return nil, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.nextID++
	requestID := fmt.Sprintf("embed-%d", c.nextID)
	request := sidecarEmbeddingRequest{
		ID:        requestID,
		Method:    "embed",
		Model:     defaultLocalEmbeddingModel,
		ModelsDir: c.modelsDir,
		Input:     input,
	}
	data, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	if _, err := c.stdin.Write(append(data, '\n')); err != nil {
		return nil, err
	}
	line, err := c.stdout.ReadBytes('\n')
	if err != nil {
		return nil, err
	}
	var response sidecarEmbeddingResponse
	if err := json.Unmarshal(line, &response); err != nil {
		return nil, err
	}
	if response.Error != "" {
		return nil, fmt.Errorf("local embedding sidecar failed: %s", response.Error)
	}
	if response.Dimensions != 0 && response.Dimensions != defaultLocalEmbeddingDimensions {
		return nil, fmt.Errorf("local embedding sidecar dimensions mismatch: got %d want %d", response.Dimensions, defaultLocalEmbeddingDimensions)
	}
	if len(response.Embeddings) != len(input) {
		return nil, fmt.Errorf("local embedding sidecar vector count mismatch: got %d want %d", len(response.Embeddings), len(input))
	}
	for index, vector := range response.Embeddings {
		if len(vector) != defaultLocalEmbeddingDimensions {
			return nil, fmt.Errorf("local embedding sidecar vector %d dimensions mismatch: got %d want %d", index, len(vector), defaultLocalEmbeddingDimensions)
		}
	}
	return response.Embeddings, nil
}

func helperFileMatches(path string, expectedSHA256 string) bool {
	if strings.TrimSpace(expectedSHA256) == "" {
		_, err := os.Stat(path)
		return err == nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return helperBytesSHA256(data) == strings.ToLower(strings.TrimSpace(expectedSHA256))
}

func verifyHelperBytes(data []byte, expectedSHA256 string) error {
	if strings.TrimSpace(expectedSHA256) == "" {
		return nil
	}
	if got := helperBytesSHA256(data); got != strings.ToLower(strings.TrimSpace(expectedSHA256)) {
		return fmt.Errorf("local embedding helper sha256 mismatch: got %s want %s", got, expectedSHA256)
	}
	return nil
}

func helperBytesSHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func sidecarHelperExecutableName() string {
	if runtime.GOOS == "windows" {
		return "embedding-helper.exe"
	}
	return "embedding-helper"
}

func defaultLocalEmbeddingRuntimeDir() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return filepath.Join(".nocode", "embedding-runtime")
	}
	return filepath.Join(home, ".nocode", "embedding-runtime")
}
