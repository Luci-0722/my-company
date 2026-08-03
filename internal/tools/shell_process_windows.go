//go:build windows

package tools

import (
	"os"
	"os/exec"
	"path/filepath"
)

func newShellCommand(command string) *exec.Cmd {
	if shell, ok := findWindowsBash(); ok {
		return exec.Command(shell, "-lc", command)
	}
	if shell, ok := lookPath("powershell.exe"); ok {
		return exec.Command(shell, "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", command)
	}
	if shell, ok := lookPath("pwsh.exe"); ok {
		return exec.Command(shell, "-NoProfile", "-Command", command)
	}
	if shell, ok := lookPath("cmd.exe"); ok {
		return exec.Command(shell, "/C", command)
	}
	return exec.Command("cmd.exe", "/C", command)
}

func findWindowsBash() (string, bool) {
	candidates := []string{}
	if shell, ok := lookPath("bash.exe"); ok {
		candidates = append(candidates, shell)
	}
	if shell, ok := lookPath("bash"); ok {
		candidates = append(candidates, shell)
	}
	candidates = append(candidates, commonGitBashPaths()...)
	if shell, ok := lookPath("sh.exe"); ok {
		candidates = append(candidates, shell)
	}
	if shell, ok := lookPath("sh"); ok {
		candidates = append(candidates, shell)
	}
	for _, candidate := range candidates {
		if fileExists(candidate) && isUsableWindowsBashPath(candidate) {
			return candidate, true
		}
	}
	return "", false
}

func commonGitBashPaths() []string {
	roots := []string{
		os.Getenv("LOCALAPPDATA"),
		os.Getenv("ProgramFiles"),
		os.Getenv("ProgramFiles(x86)"),
	}
	paths := []string{}
	for _, root := range roots {
		if root == "" {
			continue
		}
		paths = append(paths,
			filepath.Join(root, "Programs", "Git", "bin", "bash.exe"),
			filepath.Join(root, "Programs", "Git", "usr", "bin", "bash.exe"),
			filepath.Join(root, "Git", "bin", "bash.exe"),
			filepath.Join(root, "Git", "usr", "bin", "bash.exe"),
		)
	}
	return paths
}

func lookPath(file string) (string, bool) {
	path, err := exec.LookPath(file)
	return path, err == nil
}

func fileExists(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func configureShellCommand(cmd *exec.Cmd) {}

func killShellCommand(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill()
}
