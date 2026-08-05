package socialattachment

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const MaxFileBytes int64 = 50 << 20

// CachedFile 是应用私有附件缓存中的一份已校验文件。
type CachedFile struct {
	Path      string
	SizeBytes int64
	SHA256    string
	MediaType string
	Kind      string
}

// Cache 使用内容哈希保存附件，避免把外部文件写进项目工作区。
type Cache struct {
	root string
}

func NewCache(root string) (*Cache, error) {
	root = filepath.Clean(strings.TrimSpace(root))
	if root == "" || root == "." {
		return nil, errors.New("附件缓存目录无效")
	}
	if err := os.MkdirAll(filepath.Join(root, "incoming"), 0o700); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(root, "blobs"), 0o700); err != nil {
		return nil, err
	}
	return &Cache{root: root}, nil
}

func (c *Cache) Save(ctx context.Context, source io.Reader) (CachedFile, error) {
	return c.save(ctx, source, 0, "")
}

func (c *Cache) SaveExpected(ctx context.Context, source io.Reader, expectedSize int64, expectedSHA256 string) (CachedFile, error) {
	return c.save(ctx, source, expectedSize, strings.ToLower(strings.TrimSpace(expectedSHA256)))
}

func (c *Cache) save(ctx context.Context, source io.Reader, expectedSize int64, expectedSHA256 string) (CachedFile, error) {
	temporary, err := os.CreateTemp(filepath.Join(c.root, "incoming"), ".attachment-*")
	if err != nil {
		return CachedFile{}, err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	defer temporary.Close()

	hash := sha256.New()
	limited := &io.LimitedReader{R: source, N: MaxFileBytes + 1}
	buffered := bufio.NewReader(limited)
	peek, _ := buffered.Peek(512)
	mediaType := http.DetectContentType(peek)
	size, err := io.Copy(io.MultiWriter(temporary, hash), buffered)
	if err != nil {
		return CachedFile{}, err
	}
	if err := ctx.Err(); err != nil {
		return CachedFile{}, err
	}
	if size < 1 || size > MaxFileBytes {
		return CachedFile{}, errors.New("单个附件不能超过 50MB")
	}
	digest := hex.EncodeToString(hash.Sum(nil))
	if expectedSize > 0 && size != expectedSize {
		return CachedFile{}, errors.New("附件大小校验失败")
	}
	if expectedSHA256 != "" && digest != expectedSHA256 {
		return CachedFile{}, errors.New("附件完整性校验失败")
	}
	target := filepath.Join(c.root, "blobs", digest[:2], digest)
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return CachedFile{}, err
	}
	if err := temporary.Sync(); err != nil {
		return CachedFile{}, err
	}
	if err := temporary.Close(); err != nil {
		return CachedFile{}, err
	}
	if _, err := os.Stat(target); errors.Is(err, os.ErrNotExist) {
		if err := os.Rename(temporaryPath, target); err != nil {
			return CachedFile{}, err
		}
	}
	kind := "file"
	switch mediaType {
	case "image/png", "image/jpeg", "image/webp", "image/gif":
		kind = "image"
	}
	return CachedFile{Path: target, SizeBytes: size, SHA256: digest, MediaType: mediaType, Kind: kind}, nil
}

func (c *Cache) Open(path string) (*os.File, error) {
	root, err := filepath.Abs(filepath.Join(c.root, "blobs"))
	if err != nil {
		return nil, err
	}
	target, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	relative, err := filepath.Rel(root, target)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("附件路径不在应用缓存中")
	}
	return os.Open(target)
}
