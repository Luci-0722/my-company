package memory_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/memory"
)

func TestLocalEmbeddingPerformanceEvaluationSmoke(t *testing.T) {
	report := runLocalEmbeddingPerformanceEvaluation(t, localEmbeddingPerformanceEvaluationOptions{
		UseFakeProvider: true,
		Iterations:      2,
	})
	for _, want := range []string{"本地 embedding 性能评测", "冷启动初始化", "首次下载", "缓存后推理", "磁盘占用"} {
		if !strings.Contains(report.Markdown, want) {
			t.Fatalf("report missing %q:\n%s", want, report.Markdown)
		}
	}
}

func TestLocalEmbeddingPerformanceEvaluationReport(t *testing.T) {
	if os.Getenv("NOCODE_MEMORY_LOCAL_EMBEDDING_EVAL") != "1" {
		t.Skip("set NOCODE_MEMORY_LOCAL_EMBEDDING_EVAL=1 to write the local embedding performance report")
	}
	modelsDir := strings.TrimSpace(os.Getenv("NOCODE_MEMORY_LOCAL_EMBEDDING_MODELS_DIR"))
	if modelsDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			t.Fatal(err)
		}
		modelsDir = filepath.Join(home, ".nocode", "models", "embedding")
	}
	report := runLocalEmbeddingPerformanceEvaluation(t, localEmbeddingPerformanceEvaluationOptions{
		ModelsDir:  modelsDir,
		Iterations: 5,
	})
	path := os.Getenv("NOCODE_MEMORY_LOCAL_EMBEDDING_REPORT")
	if strings.TrimSpace(path) == "" {
		path = filepath.Join(memoryTestRepoRoot(t), "docs", "memory-evaluation", "2026-06-14-local-embedding.md")
	} else if !filepath.IsAbs(path) {
		path = filepath.Join(memoryTestRepoRoot(t), path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(report.Markdown), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Log("\n" + report.Markdown)
}

type localEmbeddingPerformanceEvaluationOptions struct {
	UseFakeProvider bool
	ModelsDir       string
	Iterations      int
}

type localEmbeddingPerformanceEvaluationReport struct {
	Mode             string
	ModelsDir        string
	Model            string
	Dimensions       int
	ColdInit         time.Duration
	FirstDownload    time.Duration
	DiskSizeBefore   int64
	DiskSizeAfter    int64
	InferenceSamples []time.Duration
	Markdown         string
}

func runLocalEmbeddingPerformanceEvaluation(t *testing.T, options localEmbeddingPerformanceEvaluationOptions) localEmbeddingPerformanceEvaluationReport {
	t.Helper()
	if options.Iterations <= 0 {
		t.Fatal("iterations must be positive")
	}
	modelsDir := strings.TrimSpace(options.ModelsDir)
	if modelsDir == "" {
		modelsDir = t.TempDir()
	}
	sizeBefore := directorySize(t, modelsDir)
	provider := localEmbeddingPerformanceProvider(options, modelsDir)
	initStartedAt := time.Now()
	client, metadata, err := provider.LocalEmbeddingClient(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	coldInit := time.Since(initStartedAt)
	sizeAfter := directorySize(t, modelsDir)
	samples := make([]time.Duration, 0, options.Iterations)
	for index := 0; index < options.Iterations; index++ {
		startedAt := time.Now()
		vectors, err := client.Embed(context.Background(), []string{
			"长期记忆系统需要评估本地向量化 fallback 的性能。",
			"Memory Agent 会把 Markdown 记忆页作为个人记忆书维护。",
			"如果用户没有配置远程 embedding，系统应使用本地模型兜底。",
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(vectors) != 3 || len(vectors[0]) != metadata.Dimensions {
			t.Fatalf("vectors = %d, dimensions = %d, metadata = %#v", len(vectors), len(vectors[0]), metadata)
		}
		samples = append(samples, time.Since(startedAt))
	}
	report := localEmbeddingPerformanceEvaluationReport{
		Mode:             localEmbeddingPerformanceMode(options),
		ModelsDir:        modelsDir,
		Model:            metadata.Model,
		Dimensions:       metadata.Dimensions,
		ColdInit:         coldInit,
		FirstDownload:    firstDownloadDuration(sizeBefore, sizeAfter, coldInit),
		DiskSizeBefore:   sizeBefore,
		DiskSizeAfter:    sizeAfter,
		InferenceSamples: samples,
	}
	report.Markdown = renderLocalEmbeddingPerformanceEvaluationReport(report)
	return report
}

func localEmbeddingPerformanceProvider(options localEmbeddingPerformanceEvaluationOptions, modelsDir string) memory.LocalEmbeddingProvider {
	if options.UseFakeProvider {
		return &fakeMeasuredLocalEmbeddingProvider{modelsDir: modelsDir}
	}
	return &memory.SidecarLocalEmbeddingProvider{ModelsDir: modelsDir}
}

func localEmbeddingPerformanceMode(options localEmbeddingPerformanceEvaluationOptions) string {
	if options.UseFakeProvider {
		return "fake-smoke"
	}
	return "real-sidecar-bge-small-zh"
}

func firstDownloadDuration(sizeBefore int64, sizeAfter int64, coldInit time.Duration) time.Duration {
	if sizeBefore == 0 && sizeAfter > 0 {
		return coldInit
	}
	return 0
}

func renderLocalEmbeddingPerformanceEvaluationReport(report localEmbeddingPerformanceEvaluationReport) string {
	lines := []string{
		"# 本地 embedding 性能评测",
		"",
		"## 方法",
		"",
		"- 使用 `LocalEmbeddingProvider` 的真实调用边界，覆盖初始化、模型文件落盘和向量推理。",
		"- 默认 smoke 使用 fake provider，不访问网络；设置 `NOCODE_MEMORY_LOCAL_EMBEDDING_EVAL=1` 后使用真实 MiniLM + ONNX Runtime。",
		"- 首次下载耗时只有在评测开始前模型目录为空、结束后目录产生文件时记录；否则视为已命中本地缓存。",
		"",
		"## 结果",
		"",
		fmt.Sprintf("- 模式：%s", report.Mode),
		fmt.Sprintf("- 模型目录：%s", report.ModelsDir),
		fmt.Sprintf("- 模型身份：%s", report.Model),
		fmt.Sprintf("- 向量维度：%d", report.Dimensions),
		fmt.Sprintf("- 冷启动初始化：%s", report.ColdInit.Round(time.Millisecond)),
		fmt.Sprintf("- 首次下载：%s", report.FirstDownload.Round(time.Millisecond)),
		fmt.Sprintf("- 磁盘占用：%s -> %s", formatBytes(report.DiskSizeBefore), formatBytes(report.DiskSizeAfter)),
		fmt.Sprintf("- 缓存后推理 p50：%s", percentileDuration(report.InferenceSamples, 0.50).Round(time.Millisecond)),
		fmt.Sprintf("- 缓存后推理 p95：%s", percentileDuration(report.InferenceSamples, 0.95).Round(time.Millisecond)),
		"",
		"## 结论",
		"",
		"- 该报告用于观察未配置远程 embedding 时，本地 fallback 的启动成本和稳定推理成本。",
		"- 如果切换本地模型、ONNX Runtime 版本或模型目录，应重新生成本报告。",
	}
	return strings.Join(lines, "\n") + "\n"
}

func directorySize(t *testing.T, path string) int64 {
	t.Helper()
	var total int64
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return 0
		}
		t.Fatal(err)
	}
	err := filepath.WalkDir(path, func(itemPath string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return total
}

func formatBytes(value int64) string {
	const unit = 1024
	if value < unit {
		return fmt.Sprintf("%d B", value)
	}
	divisor := int64(unit)
	exponent := 0
	for next := value / unit; next >= unit; next /= unit {
		divisor *= unit
		exponent++
	}
	return fmt.Sprintf("%.1f %ciB", float64(value)/float64(divisor), "KMGTPE"[exponent])
}

type fakeMeasuredLocalEmbeddingProvider struct {
	modelsDir string
	client    memory.MemoryEmbeddingClient
}

func (p *fakeMeasuredLocalEmbeddingProvider) LocalEmbeddingClient(ctx context.Context) (memory.MemoryEmbeddingClient, memory.LocalEmbeddingMetadata, error) {
	if err := ctx.Err(); err != nil {
		return nil, memory.LocalEmbeddingMetadata{}, err
	}
	if p.client == nil {
		if err := os.MkdirAll(filepath.Join(p.modelsDir, "models", "fake-local-embedding"), 0o755); err != nil {
			return nil, memory.LocalEmbeddingMetadata{}, err
		}
		if err := os.WriteFile(filepath.Join(p.modelsDir, "models", "fake-local-embedding", "model.bin"), []byte(strings.Repeat("x", 4096)), 0o644); err != nil {
			return nil, memory.LocalEmbeddingMetadata{}, err
		}
		time.Sleep(2 * time.Millisecond)
		p.client = fakeMeasuredLocalEmbeddingClient{}
	}
	return p.client, memory.LocalEmbeddingMetadata{Model: "fake-local-embedding", Dimensions: 4}, nil
}

type fakeMeasuredLocalEmbeddingClient struct{}

func (fakeMeasuredLocalEmbeddingClient) Embed(ctx context.Context, input []string) ([][]float64, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	time.Sleep(time.Millisecond)
	vectors := make([][]float64, len(input))
	for index := range input {
		vectors[index] = []float64{1, float64(index + 1), 0.5, 0.25}
	}
	return vectors, nil
}
