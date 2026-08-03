package workspaces

import (
	"strings"
	"testing"
)

func TestWindowsDirectoryPickerScriptKeepsDialogInFront(t *testing.T) {
	script := windowsDirectoryPickerScript(`C:\Users\tester\project`)
	checks := []string{
		"$owner.TopMost = $true",
		"$owner.ShowInTaskbar = $false",
		"$dialog.ShowDialog($owner)",
		"$dialog.Dispose()",
		`$dialog.SelectedPath = 'C:\Users\tester\project'`,
	}
	for _, expected := range checks {
		if !strings.Contains(script, expected) {
			t.Fatalf("Windows 目录选择脚本缺少 %q", expected)
		}
	}
}

func TestPowershellStringEscapesSingleQuote(t *testing.T) {
	if got := powershellString(`C:\Users\O'Brien`); got != `'C:\Users\O''Brien'` {
		t.Fatalf("PowerShell 路径转义错误：%s", got)
	}
}
