//go:build !windows

package tools

import (
	"os"
	"os/exec"
	"syscall"
)

func newShellCommand(command string) *exec.Cmd {
	cmd := exec.Command("sh", "-lc", command)
	// 非交互式 shell 没有真实终端，屏蔽 TERM/COLUMNS/LINES 避免分页器
	// 拿到错误屏幕尺寸报 "screen size is bogus"。显式设置 PAGER 让 git 等
	// 命令直接输出而不分页。
	cmd.Env = append(os.Environ(),
		"TERM=dumb",
		"PAGER=cat",
		"GIT_PAGER=cat",
		"COLUMNS=120",
		"LINES=40",
	)
	return cmd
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
