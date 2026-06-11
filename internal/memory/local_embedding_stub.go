//go:build !cgo

package memory

func newDefaultLocalEmbeddingDelegate() LocalEmbeddingProvider {
	return nil
}
