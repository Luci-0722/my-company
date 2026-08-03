package tools

import "testing"

func TestIsUsableWindowsBashPathRejectsWSLLaunchers(t *testing.T) {
	blocked := []string{
		`C:\Windows\System32\bash.exe`,
		`C:\Windows\Sysnative\bash.exe`,
		`C:\Windows\SysWOW64\bash.exe`,
		`C:\Users\tester\AppData\Local\Microsoft\WindowsApps\bash.exe`,
	}
	for _, path := range blocked {
		if isUsableWindowsBashPath(path) {
			t.Fatalf("WSL 启动器不应作为 Bash 执行命令：%s", path)
		}
	}
}

func TestIsUsableWindowsBashPathAllowsRealShells(t *testing.T) {
	allowed := []string{
		`C:\Program Files\Git\bin\bash.exe`,
		`C:\Users\tester\scoop\apps\git\current\bin\bash.exe`,
		`D:\tools\msys64\usr\bin\bash.exe`,
	}
	for _, path := range allowed {
		if !isUsableWindowsBashPath(path) {
			t.Fatalf("真实 Bash 不应被过滤：%s", path)
		}
	}
}
