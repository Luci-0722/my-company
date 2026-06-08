package desktoppet

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestCandidateExecutablePathsPreferMainBinaryDirectory(t *testing.T) {
	paths := CandidateExecutablePaths(
		filepath.Join("dist", "darwin-arm64", "nocode"),
		"/repo",
		"darwin",
		"arm64",
	)
	want := filepath.Join("dist", "darwin-arm64", "nocode-pet")
	if len(paths) == 0 || paths[0] != want {
		t.Fatalf("paths = %#v, want first %q", paths, want)
	}
}

func TestCandidateExecutablePathsUseWindowsSuffix(t *testing.T) {
	paths := CandidateExecutablePaths(
		filepath.Join("dist", "windows-amd64", "nocode.exe"),
		"/repo",
		"windows",
		"amd64",
	)
	want := filepath.Join("dist", "windows-amd64", "nocode-pet.exe")
	if len(paths) == 0 || paths[0] != want {
		t.Fatalf("paths = %#v, want first %q", paths, want)
	}
}

func TestLaunchKeepsSinglePetPerBackendProcess(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("该测试使用 POSIX shell 脚本模拟桌宠进程")
	}
	resetActiveLaunchForTest()
	t.Cleanup(resetActiveLaunchForTest)

	tempDir := t.TempDir()
	countPath := filepath.Join(tempDir, "count.txt")
	scriptPath := filepath.Join(tempDir, "nocode-pet")
	t.Setenv("NOCODE_PET_TEST_COUNT", countPath)
	script := "#!/bin/sh\n" +
		"echo start >> \"$NOCODE_PET_TEST_COUNT\"\n" +
		"sleep 0.2\n"
	if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	options := LaunchOptions{ExecutablePath: scriptPath, ServerURL: "http://127.0.0.1:8765"}
	if err := Launch(context.Background(), options); err != nil {
		t.Fatalf("第一次启动桌宠失败：%v", err)
	}
	if err := Launch(context.Background(), options); err != nil {
		t.Fatalf("重复启动桌宠失败：%v", err)
	}
	content := waitLaunchCount(t, countPath, 1)
	if starts := strings.Count(content, "start"); starts != 1 {
		t.Fatalf("同一后端进程重复打开不应启动多个桌宠，启动次数=%d 日志=%q", starts, string(content))
	}

	time.Sleep(300 * time.Millisecond)
	if err := Launch(context.Background(), options); err != nil {
		t.Fatalf("桌宠退出后再次启动失败：%v", err)
	}
	content = waitLaunchCount(t, countPath, 2)
	if starts := strings.Count(content, "start"); starts != 2 {
		t.Fatalf("桌宠退出后应允许再次打开，启动次数=%d 日志=%q", starts, string(content))
	}
}

func waitLaunchCount(t *testing.T, countPath string, want int) string {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	var content []byte
	for time.Now().Before(deadline) {
		content, _ = os.ReadFile(countPath)
		if strings.Count(string(content), "start") >= want {
			return string(content)
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("等待桌宠模拟进程启动次数超时，want=%d log=%q", want, string(content))
	return ""
}

func resetActiveLaunchForTest() {
	activeLaunch.mu.Lock()
	defer activeLaunch.mu.Unlock()
	activeLaunch.done = nil
}
