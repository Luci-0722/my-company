package memory

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/shota3506/onnxruntime-purego/onnxruntime"
	"github.com/sugarme/tokenizer"
	"github.com/sugarme/tokenizer/pretrained"
)

const (
	localEmbeddingModelURL     = "https://huggingface.co/sentence-transformers/all-MiniLM-L6-v2/resolve/main/onnx/model.onnx"
	localEmbeddingTokenizerURL = "https://huggingface.co/sentence-transformers/all-MiniLM-L6-v2/resolve/main/tokenizer.json"
)

func newDefaultLocalEmbeddingDelegate() LocalEmbeddingProvider {
	return &MiniLMLocalEmbeddingProvider{ModelsDir: defaultLocalEmbeddingModelsDir()}
}

// MiniLMLocalEmbeddingProvider 使用 all-MiniLM-L6-v2 和本地 ONNX Runtime 生成向量。
type MiniLMLocalEmbeddingProvider struct {
	ModelsDir string

	mu       sync.Mutex
	client   MemoryEmbeddingClient
	metadata LocalEmbeddingMetadata
}

func (p *MiniLMLocalEmbeddingProvider) LocalEmbeddingClient(ctx context.Context) (MemoryEmbeddingClient, LocalEmbeddingMetadata, error) {
	if err := ctx.Err(); err != nil {
		return nil, LocalEmbeddingMetadata{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.client != nil {
		return p.client, p.metadata, nil
	}
	modelsDir := strings.TrimSpace(p.ModelsDir)
	if modelsDir == "" {
		modelsDir = defaultLocalEmbeddingModelsDir()
	}
	runtimePath, err := ensureONNXRuntimeLibrary(ctx, modelsDir)
	if err != nil {
		return nil, LocalEmbeddingMetadata{}, err
	}
	modelPath, tokenizerPath, err := ensureMiniLMModelFiles(ctx, modelsDir)
	if err != nil {
		return nil, LocalEmbeddingMetadata{}, err
	}
	tokenizer, err := pretrained.FromFile(tokenizerPath)
	if err != nil {
		return nil, LocalEmbeddingMetadata{}, fmt.Errorf("failed to load tokenizer: %w", err)
	}
	runtime, err := onnxruntime.NewRuntime(runtimePath, 23)
	if err != nil {
		return nil, LocalEmbeddingMetadata{}, fmt.Errorf("failed to initialize onnx runtime: %w", err)
	}
	env, err := runtime.NewEnv("nocode-memory-embedding", onnxruntime.LoggingLevelWarning)
	if err != nil {
		_ = runtime.Close()
		return nil, LocalEmbeddingMetadata{}, fmt.Errorf("failed to initialize onnx environment: %w", err)
	}
	session, err := runtime.NewSession(env, modelPath, nil)
	if err != nil {
		env.Close()
		_ = runtime.Close()
		return nil, LocalEmbeddingMetadata{}, fmt.Errorf("failed to create session: %w", err)
	}
	p.client = &miniLMEmbeddingClient{runtime: runtime, env: env, tokenizer: *tokenizer, session: session}
	p.metadata = LocalEmbeddingMetadata{
		Model:      localEmbeddingRuntimeProviderName + "|" + defaultLocalEmbeddingModel + "|" + defaultONNXRuntimeVersion,
		Dimensions: defaultLocalEmbeddingDimensions,
	}
	return p.client, p.metadata, nil
}

type miniLMEmbeddingClient struct {
	mu        sync.Mutex
	runtime   *onnxruntime.Runtime
	env       *onnxruntime.Env
	tokenizer tokenizer.Tokenizer
	session   *onnxruntime.Session
}

func (c *miniLMEmbeddingClient) Embed(ctx context.Context, input []string) ([][]float64, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.mu.Lock()
	vectors32, err := c.computeBatch(ctx, input)
	c.mu.Unlock()
	if err != nil {
		return nil, err
	}
	vectors := make([][]float64, len(vectors32))
	for index, vector32 := range vectors32 {
		vector := make([]float64, len(vector32))
		for offset, value := range vector32 {
			vector[offset] = float64(value)
		}
		vectors[index] = vector
	}
	return vectors, nil
}

func (c *miniLMEmbeddingClient) computeBatch(ctx context.Context, sentences []string) ([][]float32, error) {
	if c.session == nil {
		return nil, fmt.Errorf("local embedding session is nil")
	}
	if len(sentences) == 0 {
		return nil, nil
	}
	inputBatch := make([]tokenizer.EncodeInput, 0, len(sentences))
	for _, sentence := range sentences {
		inputBatch = append(inputBatch, tokenizer.NewSingleEncodeInput(tokenizer.NewRawInputSequence(sentence)))
	}
	encodings, err := c.tokenizer.EncodeBatch(inputBatch, true)
	if err != nil {
		return nil, fmt.Errorf("failed to tokenize sentence: %w", err)
	}
	return c.computeBatchFromEncodings(ctx, encodings)
}

func (c *miniLMEmbeddingClient) computeBatchFromEncodings(ctx context.Context, encodings []tokenizer.Encoding) ([][]float32, error) {
	batchSize := len(encodings)
	if batchSize == 0 {
		return nil, nil
	}
	seqLength := len(encodings[0].Ids)
	inputShape := []int64{int64(batchSize), int64(seqLength)}
	inputIDsData := make([]int64, batchSize*seqLength)
	attentionMaskData := make([]int64, batchSize*seqLength)
	tokenTypeIDsData := make([]int64, batchSize*seqLength)
	for batchIndex := range batchSize {
		for tokenIndex, id := range encodings[batchIndex].Ids {
			inputIDsData[batchIndex*seqLength+tokenIndex] = int64(id)
		}
		for tokenIndex, mask := range encodings[batchIndex].AttentionMask {
			attentionMaskData[batchIndex*seqLength+tokenIndex] = int64(mask)
		}
		for tokenIndex, typeID := range encodings[batchIndex].TypeIds {
			tokenTypeIDsData[batchIndex*seqLength+tokenIndex] = int64(typeID)
		}
	}
	inputIDsTensor, err := onnxruntime.NewTensorValue(c.runtime, inputIDsData, inputShape)
	if err != nil {
		return nil, fmt.Errorf("failed creating input_ids tensor: %w", err)
	}
	defer inputIDsTensor.Close()
	attentionMaskTensor, err := onnxruntime.NewTensorValue(c.runtime, attentionMaskData, inputShape)
	if err != nil {
		return nil, fmt.Errorf("failed creating attention_mask tensor: %w", err)
	}
	defer attentionMaskTensor.Close()
	tokenTypeIDsTensor, err := onnxruntime.NewTensorValue(c.runtime, tokenTypeIDsData, inputShape)
	if err != nil {
		return nil, fmt.Errorf("failed creating token_type_ids tensor: %w", err)
	}
	defer tokenTypeIDsTensor.Close()
	outputs, err := c.session.Run(ctx, map[string]*onnxruntime.Value{
		"input_ids":      inputIDsTensor,
		"attention_mask": attentionMaskTensor,
		"token_type_ids": tokenTypeIDsTensor,
	}, onnxruntime.WithOutputNames("last_hidden_state"))
	if err != nil {
		return nil, fmt.Errorf("failed to run session: %w", err)
	}
	outputTensor := outputs["last_hidden_state"]
	if outputTensor == nil {
		for _, output := range outputs {
			outputTensor = output
			break
		}
	}
	for _, output := range outputs {
		defer output.Close()
	}
	if outputTensor == nil {
		return nil, fmt.Errorf("local embedding output tensor is missing")
	}
	flatOutput, shape, err := onnxruntime.GetTensorData[float32](outputTensor)
	if err != nil {
		return nil, fmt.Errorf("failed reading output tensor: %w", err)
	}
	expectedTotalSize := batchSize * seqLength * defaultLocalEmbeddingDimensions
	if len(flatOutput) != expectedTotalSize {
		return nil, fmt.Errorf("unexpected output tensor size: got %d want %d", len(flatOutput), expectedTotalSize)
	}
	if len(shape) != 3 || shape[0] != int64(batchSize) || shape[1] != int64(seqLength) || shape[2] != int64(defaultLocalEmbeddingDimensions) {
		return nil, fmt.Errorf("unexpected output tensor shape: got %v", shape)
	}
	results := make([][]float32, batchSize)
	for batchIndex := range batchSize {
		vector := make([]float32, defaultLocalEmbeddingDimensions)
		var tokenCount float32
		for tokenIndex := range seqLength {
			if attentionMaskData[batchIndex*seqLength+tokenIndex] == 0 {
				continue
			}
			tokenCount++
			tokenOffset := (batchIndex*seqLength + tokenIndex) * defaultLocalEmbeddingDimensions
			for dimension := range defaultLocalEmbeddingDimensions {
				vector[dimension] += flatOutput[tokenOffset+dimension]
			}
		}
		if tokenCount > 0 {
			for dimension := range defaultLocalEmbeddingDimensions {
				vector[dimension] /= tokenCount
			}
		}
		results[batchIndex] = vector
	}
	return results, nil
}

func ensureMiniLMModelFiles(ctx context.Context, modelsDir string) (string, string, error) {
	modelDir := filepath.Join(modelsDir, "models", defaultLocalEmbeddingModel)
	if err := os.MkdirAll(modelDir, 0o755); err != nil {
		return "", "", err
	}
	modelPath := filepath.Join(modelDir, "model.onnx")
	tokenizerPath := filepath.Join(modelDir, "tokenizer.json")
	if err := ensureDownloadedFile(ctx, localEmbeddingModelURL, modelPath, 1024*1024); err != nil {
		return "", "", err
	}
	if err := ensureDownloadedFile(ctx, localEmbeddingTokenizerURL, tokenizerPath, 64*1024); err != nil {
		return "", "", err
	}
	return modelPath, tokenizerPath, nil
}

func ensureONNXRuntimeLibrary(ctx context.Context, modelsDir string) (string, error) {
	if runtimePath := strings.TrimSpace(os.Getenv("ONNXRUNTIME_LIB_PATH")); runtimePath != "" {
		return runtimePath, nil
	}
	targetDir := filepath.Join(modelsDir, "onnxruntime", defaultONNXRuntimeVersion, runtime.GOOS+"-"+runtime.GOARCH)
	libName, err := onnxRuntimeLibraryName()
	if err != nil {
		return "", err
	}
	targetPath := filepath.Join(targetDir, libName)
	if _, err := os.Stat(targetPath); err == nil {
		return targetPath, nil
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return "", err
	}
	archivePath := filepath.Join(targetDir, onnxRuntimeArchiveName())
	if _, err := os.Stat(archivePath); err != nil {
		if err := downloadFile(ctx, onnxRuntimeDownloadURL(), archivePath); err != nil {
			return "", err
		}
	}
	if strings.HasSuffix(archivePath, ".zip") {
		if err := extractONNXRuntimeZip(archivePath, targetPath, libName); err != nil {
			return "", err
		}
	} else {
		if err := extractONNXRuntimeTarGz(archivePath, targetPath, libName); err != nil {
			return "", err
		}
	}
	return targetPath, nil
}

func ensureDownloadedFile(ctx context.Context, url string, path string, minSize int64) error {
	if stat, err := os.Stat(path); err == nil && stat.Size() >= minSize {
		return nil
	}
	return downloadFile(ctx, url, path)
}

func onnxRuntimeDownloadURL() string {
	return "https://github.com/microsoft/onnxruntime/releases/download/v" + defaultONNXRuntimeVersion + "/" + onnxRuntimeArchiveName()
}

func onnxRuntimeArchiveName() string {
	switch runtime.GOOS {
	case "darwin":
		if runtime.GOARCH == "arm64" {
			return "onnxruntime-osx-arm64-" + defaultONNXRuntimeVersion + ".tgz"
		}
		return "onnxruntime-osx-x86_64-" + defaultONNXRuntimeVersion + ".tgz"
	case "windows":
		return "onnxruntime-win-x64-" + defaultONNXRuntimeVersion + ".zip"
	default:
		return "onnxruntime-linux-x64-" + defaultONNXRuntimeVersion + ".tgz"
	}
}

func onnxRuntimeLibraryName() (string, error) {
	switch runtime.GOOS {
	case "darwin":
		return "libonnxruntime." + defaultONNXRuntimeVersion + ".dylib", nil
	case "windows":
		return "onnxruntime.dll", nil
	case "linux":
		return "libonnxruntime.so." + defaultONNXRuntimeVersion, nil
	default:
		return "", fmt.Errorf("unsupported local embedding runtime platform: %s/%s", runtime.GOOS, runtime.GOARCH)
	}
}

func downloadFile(ctx context.Context, url string, path string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("download local embedding dependency failed: status=%d", resp.StatusCode)
	}
	tmpPath := path + ".tmp"
	file, err := os.Create(tmpPath)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(file, resp.Body)
	closeErr := file.Close()
	if copyErr != nil {
		_ = os.Remove(tmpPath)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmpPath)
		return closeErr
	}
	return os.Rename(tmpPath, path)
}

func extractONNXRuntimeTarGz(archivePath string, targetPath string, libName string) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer file.Close()
	gzipReader, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer gzipReader.Close()
	reader := tar.NewReader(gzipReader)
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if header.Typeflag != tar.TypeReg || filepath.Base(header.Name) != libName {
			continue
		}
		return writeExtractedFile(reader, targetPath, os.FileMode(header.Mode))
	}
	return fmt.Errorf("onnxruntime library %s not found in archive", libName)
}

func extractONNXRuntimeZip(archivePath string, targetPath string, libName string) error {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer reader.Close()
	for _, file := range reader.File {
		if filepath.Base(file.Name) != libName {
			continue
		}
		input, err := file.Open()
		if err != nil {
			return err
		}
		defer input.Close()
		return writeExtractedFile(input, targetPath, file.Mode())
	}
	return fmt.Errorf("onnxruntime library %s not found in archive", libName)
}

func writeExtractedFile(input io.Reader, targetPath string, mode os.FileMode) error {
	tmpPath := targetPath + ".tmp"
	output, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(output, input)
	closeErr := output.Close()
	if copyErr != nil {
		_ = os.Remove(tmpPath)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmpPath)
		return closeErr
	}
	return os.Rename(tmpPath, targetPath)
}
