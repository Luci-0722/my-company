//go:build !windows

package tools

import (
	"os/exec"
	"syscall"
)

func newShellCommand(command string) *exec.Cmd {
	return exec.Command("sh", "-lc", command)
}

func configureShellCommand(cmd *exec.Cmd) {
	// shell 命令可能启动后台子进程，放入新进程组后超时可以整体终止。
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func killShellCommand(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}
