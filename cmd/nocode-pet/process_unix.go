//go:build !windows

package main

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

func processRunning(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

func petProcessRunning(serverURL string) bool {
	output, err := exec.Command("ps", "-axo", "pid=,command=").Output()
	if err != nil {
		return false
	}
	currentPID := os.Getpid()
	targetServer := strings.TrimSpace(serverURL)
	for _, line := range strings.Split(string(output), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil || pid == currentPID {
			continue
		}
		command := strings.TrimSpace(strings.TrimPrefix(line, fields[0]))
		if strings.Contains(command, "nocode-pet") && strings.Contains(command, targetServer) {
			return true
		}
	}
	return false
}
