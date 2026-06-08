//go:build windows

package main

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
)

func processRunning(pid int) bool {
	if pid <= 0 {
		return false
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	_ = process.Release()
	return true
}

func petProcessRunning(serverURL string) bool {
	output, err := exec.Command("wmic", "process", "where", "name='nocode-pet.exe'", "get", "ProcessId,CommandLine", "/FORMAT:LIST").Output()
	if err != nil {
		return false
	}
	currentPID := os.Getpid()
	targetServer := strings.TrimSpace(serverURL)
	var commandLine string
	for _, line := range strings.Split(string(output), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "CommandLine=") {
			commandLine = strings.TrimPrefix(line, "CommandLine=")
			continue
		}
		if !strings.HasPrefix(line, "ProcessId=") {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimPrefix(line, "ProcessId="))
		if err != nil || pid == currentPID {
			commandLine = ""
			continue
		}
		if strings.Contains(commandLine, "nocode-pet") && strings.Contains(commandLine, targetServer) {
			return true
		}
		commandLine = ""
	}
	return false
}
