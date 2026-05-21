package domain

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
)

// NewID 生成带前缀的随机 ID。
func NewID(prefix string) ID {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	if prefix = strings.TrimSpace(prefix); prefix == "" {
		return ID(hex.EncodeToString(b[:]))
	}
	return ID(prefix + "-" + hex.EncodeToString(b[:]))
}

