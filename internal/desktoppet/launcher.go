package desktoppet

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
)

// LaunchOptions 控制桌宠 sidecar 的启动参数。
type LaunchOptions struct {
	ServerURL      string
	ExecutablePath string
	WorkingDir     string
}

var activeLaunch petLaunchState

type petLaunchState struct {
	mu   sync.Mutex
	done <-chan struct{}
}

// CandidateExecutablePaths 返回可能的桌宠可执行文件位置。
func CandidateExecutablePaths(executablePath string, workingDir string, goos string, goarch string) []string {
	name := "nocode-pet"
	if goos == "windows" {
		name += ".exe"
	}
	candidates := make([]string, 0, 3)
	if executablePath != "" {
		candidates = append(candidates, filepath.Join(filepath.Dir(executablePath), name))
	}
	if workingDir != "" {
		candidates = append(candidates,
			filepath.Join(workingDir, "dist", goos+"-"+goarch, name),
			filepath.Join(workingDir, name),
		)
	}
	return uniquePaths(candidates)
}

// Launch 查找并异步启动秘书桌宠进程。
func Launch(ctx context.Context, options LaunchOptions) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("启动桌宠请求已取消")
	}
	done := make(chan struct{})
	if !activeLaunch.reserve(done) {
		return nil
	}
	started := false
	defer func() {
		if !started {
			activeLaunch.clear(done)
			close(done)
		}
	}()
	petPath := options.ExecutablePath
	workingDir := options.WorkingDir
	if workingDir == "" {
		if cwd, err := os.Getwd(); err == nil {
			workingDir = cwd
		}
	}
	if petPath == "" {
		executablePath, _ := os.Executable()
		resolved, err := findExecutable(CandidateExecutablePaths(executablePath, workingDir, runtime.GOOS, runtime.GOARCH))
		if err != nil {
			return err
		}
		petPath = resolved
	}
	args := []string{}
	if options.ServerURL != "" {
		args = append(args, "--server", options.ServerURL)
	}
	cmd := exec.Command(petPath, args...)
	cmd.Dir = filepath.Dir(petPath)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动桌宠进程失败")
	}
	started = true
	go func() {
		_ = cmd.Wait()
		activeLaunch.clear(done)
		close(done)
	}()
	return nil
}

func (s *petLaunchState) reserve(done <-chan struct{}) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.done != nil {
		select {
		case <-s.done:
			s.done = nil
		default:
			return false
		}
	}
	s.done = done
	return true
}

func (s *petLaunchState) clear(done <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.done == done {
		s.done = nil
	}
}

func findExecutable(candidates []string) (string, error) {
	for _, candidate := range candidates {
		info, err := os.Stat(candidate)
		if err != nil || info.IsDir() {
			continue
		}
		return candidate, nil
	}
	return "", fmt.Errorf("没有找到 nocode-pet 可执行文件，请先构建桌宠程序")
}

func uniquePaths(paths []string) []string {
	seen := make(map[string]bool, len(paths))
	result := make([]string, 0, len(paths))
	for _, path := range paths {
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		result = append(result, path)
	}
	return result
}
