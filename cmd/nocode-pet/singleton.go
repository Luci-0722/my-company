package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var (
	errPetInstanceAlreadyRunning = errors.New("桌宠已经运行")
	currentProcessRunning        = processRunning
	currentPetLockBaseDir        = defaultPetLockBaseDir
	currentPetProcessRunning     = petProcessRunning
)

type petInstanceLock struct {
	path string
	file *os.File
}

type petInstanceLockInfo struct {
	PID       int    `json:"pid"`
	ServerURL string `json:"serverURL"`
	CreatedAt string `json:"createdAt"`
}

func acquirePetInstanceLock(serverURL string) (*petInstanceLock, error) {
	if currentPetProcessRunning(serverURL) {
		return nil, errPetInstanceAlreadyRunning
	}
	path, err := petInstanceLockPath(serverURL)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("创建桌宠锁目录失败：%w", err)
	}
	for attempt := 0; attempt < 2; attempt++ {
		file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			info := petInstanceLockInfo{
				PID:       os.Getpid(),
				ServerURL: strings.TrimSpace(serverURL),
				CreatedAt: time.Now().Format(time.RFC3339Nano),
			}
			if encodeErr := json.NewEncoder(file).Encode(info); encodeErr != nil {
				_ = file.Close()
				_ = os.Remove(path)
				return nil, fmt.Errorf("写入桌宠锁失败：%w", encodeErr)
			}
			return &petInstanceLock{path: path, file: file}, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("创建桌宠锁失败：%w", err)
		}
		removed, removeErr := removeStalePetInstanceLock(path)
		if removeErr != nil {
			return nil, removeErr
		}
		if !removed {
			return nil, errPetInstanceAlreadyRunning
		}
	}
	return nil, errPetInstanceAlreadyRunning
}

func petInstanceLockPath(serverURL string) (string, error) {
	cacheDir := currentPetLockBaseDir()
	sum := sha256.Sum256([]byte(strings.TrimSpace(serverURL)))
	key := hex.EncodeToString(sum[:])[:16]
	return filepath.Join(cacheDir, "nocode", "desktop-pet-"+key+".lock"), nil
}

func defaultPetLockBaseDir() string {
	cacheDir, err := os.UserCacheDir()
	if err != nil || strings.TrimSpace(cacheDir) == "" {
		return os.TempDir()
	}
	return cacheDir
}

func removeStalePetInstanceLock(path string) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return true, nil
		}
		return false, fmt.Errorf("读取桌宠锁失败：%w", err)
	}
	var info petInstanceLockInfo
	if err := json.Unmarshal(data, &info); err != nil || info.PID <= 0 {
		return false, nil
	}
	if currentProcessRunning(info.PID) {
		return false, nil
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("清理桌宠旧锁失败：%w", err)
	}
	return true, nil
}

func (l *petInstanceLock) Release() {
	if l == nil {
		return
	}
	if l.file != nil {
		_ = l.file.Close()
	}
	if l.path != "" {
		_ = os.Remove(l.path)
	}
}
