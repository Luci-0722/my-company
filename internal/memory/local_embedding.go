package memory

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"nocode_go/internal/domain"
)

const (
	defaultLocalEmbeddingModel          = "BAAI/bge-small-zh-v1.5"
	defaultLocalEmbeddingDimensions     = 512
	localEmbeddingRuntimeProviderName   = "sidecar"
	defaultLocalEmbeddingSidecarVersion = "v1"
)

var defaultLocalEmbeddingProvider = &AsyncLocalEmbeddingProvider{
	Delegate: newDefaultLocalEmbeddingDelegate(),
	Timeout:  defaultLocalEmbeddingInitTimeout(),
}

// LocalEmbeddingMetadata 描述本地向量化模型的缓存身份。
type LocalEmbeddingMetadata struct {
	Model      string
	Dimensions int
}

// LocalEmbeddingProvider 创建或复用本地向量化客户端。
type LocalEmbeddingProvider interface {
	LocalEmbeddingClient(ctx context.Context) (MemoryEmbeddingClient, LocalEmbeddingMetadata, error)
}

// AsyncLocalEmbeddingProvider 在后台初始化本地模型；未就绪时让调用方快速降级。
type AsyncLocalEmbeddingProvider struct {
	Delegate LocalEmbeddingProvider
	Timeout  time.Duration

	mu           sync.Mutex
	client       MemoryEmbeddingClient
	metadata     LocalEmbeddingMetadata
	initializing bool
	ready        chan struct{}
	lastErr      error
}

func (p *AsyncLocalEmbeddingProvider) LocalEmbeddingClient(ctx context.Context) (MemoryEmbeddingClient, LocalEmbeddingMetadata, error) {
	if err := ctx.Err(); err != nil {
		return nil, LocalEmbeddingMetadata{}, err
	}
	if p.Delegate == nil {
		return nil, LocalEmbeddingMetadata{}, fmt.Errorf("local embedding provider is nil")
	}
	p.mu.Lock()
	if p.client != nil {
		client := p.client
		metadata := p.metadata
		p.mu.Unlock()
		return client, metadata, nil
	}
	ready := p.ready
	if !p.initializing {
		ready = make(chan struct{})
		p.ready = ready
		p.initializing = true
		p.lastErr = nil
		go p.initialize(ready)
	}
	p.mu.Unlock()

	timeout := p.Timeout
	if timeout <= 0 {
		timeout = time.Second
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return nil, LocalEmbeddingMetadata{}, ctx.Err()
	case <-timer.C:
		return nil, LocalEmbeddingMetadata{}, fmt.Errorf("local embedding initialization is not ready")
	case <-ready:
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.client != nil {
			return p.client, p.metadata, nil
		}
		if p.lastErr != nil {
			return nil, LocalEmbeddingMetadata{}, p.lastErr
		}
		return nil, LocalEmbeddingMetadata{}, fmt.Errorf("local embedding initialization failed")
	}
}

func (p *AsyncLocalEmbeddingProvider) initialize(ready chan struct{}) {
	client, metadata, err := p.Delegate.LocalEmbeddingClient(context.Background())
	p.mu.Lock()
	defer p.mu.Unlock()
	if err != nil {
		p.lastErr = err
		p.ready = nil
	} else {
		p.client = client
		p.metadata = metadata
	}
	p.initializing = false
	close(ready)
}

func DefaultLocalEmbeddingProvider() LocalEmbeddingProvider {
	if localEmbeddingDisabled() || defaultLocalEmbeddingProvider.Delegate == nil {
		return nil
	}
	return defaultLocalEmbeddingProvider
}

// StartLocalEmbeddingWarmup 在后台预热本地向量化模型。
func StartLocalEmbeddingWarmup(ctx context.Context) bool {
	return StartLocalEmbeddingWarmupWithProvider(ctx, DefaultLocalEmbeddingProvider())
}

func StartLocalEmbeddingWarmupForSettings(ctx context.Context, settings domain.EmbeddingSettings) bool {
	return StartLocalEmbeddingWarmupForSettingsWithProvider(ctx, settings, DefaultLocalEmbeddingProvider())
}

func StartLocalEmbeddingWarmupForSettingsWithProvider(ctx context.Context, settings domain.EmbeddingSettings, provider LocalEmbeddingProvider) bool {
	if embeddingSettingsConfigured(settings) || environmentEmbeddingConfigured() {
		return false
	}
	return StartLocalEmbeddingWarmupWithProvider(ctx, provider)
}

func StartLocalEmbeddingWarmupWithProvider(ctx context.Context, provider LocalEmbeddingProvider) bool {
	if ctx == nil {
		ctx = context.Background()
	}
	if provider == nil || ctx.Err() != nil {
		return false
	}
	go func() {
		_, _, _ = provider.LocalEmbeddingClient(ctx)
	}()
	return true
}

func embeddingSettingsConfigured(settings domain.EmbeddingSettings) bool {
	return strings.TrimSpace(settings.APIKey) != "" && strings.TrimSpace(settings.Model) != ""
}

func environmentEmbeddingConfigured() bool {
	return firstNonEmpty(
		os.Getenv("NOCODE_MEMORY_EVAL_EMBED_API_KEY"),
		os.Getenv("NOCODE_MEMORY_EMBEDDING_API_KEY"),
		os.Getenv("DASHSCOPE_API_KEY"),
		os.Getenv("BAILIAN_API_KEY"),
	) != ""
}

func localEmbeddingDisabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("NOCODE_MEMORY_LOCAL_EMBEDDING"))) {
	case "0", "false", "off", "disabled", "disable", "no":
		return true
	default:
		return false
	}
}

func defaultLocalEmbeddingModelsDir() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return filepath.Join(".nocode", "models", "embedding")
	}
	return filepath.Join(home, ".nocode", "models", "embedding")
}

func defaultLocalEmbeddingInitTimeout() time.Duration {
	value := strings.TrimSpace(os.Getenv("NOCODE_MEMORY_LOCAL_EMBEDDING_TIMEOUT_SECONDS"))
	if value == "" {
		return time.Second
	}
	seconds, err := strconv.Atoi(value)
	if err != nil || seconds <= 0 {
		return time.Second
	}
	return time.Duration(seconds) * time.Second
}
