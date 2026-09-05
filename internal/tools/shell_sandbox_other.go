//go:build !darwin

package tools

import (
	"context"
	"fmt"
	"os/exec"
)

func newExecutionShellCommand(_ context.Context, command string, execCtx Execution, _ string) (*exec.Cmd, func(), error) {
	if !execCtx.FullAccessEnabled() {
		return nil, nil, fmt.Errorf("受限 Bash 沙箱目前仅支持 macOS")
	}
	return newShellCommand(command), func() {}, nil
}
