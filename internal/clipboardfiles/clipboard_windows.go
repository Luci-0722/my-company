//go:build windows

package clipboardfiles

import (
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

const (
	clipboardFormatFileDrop = 15
	dragQueryFileCount      = 0xffffffff
	clipboardOpenAttempts   = 8
)

var (
	user32Clipboard       = syscall.NewLazyDLL("user32.dll")
	shell32Clipboard      = syscall.NewLazyDLL("shell32.dll")
	procOpenClipboard     = user32Clipboard.NewProc("OpenClipboard")
	procCloseClipboard    = user32Clipboard.NewProc("CloseClipboard")
	procGetClipboardData  = user32Clipboard.NewProc("GetClipboardData")
	procIsFormatAvailable = user32Clipboard.NewProc("IsClipboardFormatAvailable")
	procDragQueryFileW    = shell32Clipboard.NewProc("DragQueryFileW")
)

func platformClipboardSupported() bool {
	return true
}

func readPlatformClipboardPaths() ([]string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := openClipboardWithRetry(); err != nil {
		return nil, err
	}
	defer procCloseClipboard.Call()

	available, _, _ := procIsFormatAvailable.Call(clipboardFormatFileDrop)
	if available == 0 {
		return []string{}, nil
	}
	dropHandle, _, callErr := procGetClipboardData.Call(clipboardFormatFileDrop)
	if dropHandle == 0 {
		return nil, fmt.Errorf("读取资源管理器剪贴板失败: %v", callErr)
	}
	count, _, _ := procDragQueryFileW.Call(dropHandle, dragQueryFileCount, 0, 0)
	paths := make([]string, 0, int(count))
	for index := uintptr(0); index < count; index++ {
		length, _, _ := procDragQueryFileW.Call(dropHandle, index, 0, 0)
		if length == 0 {
			continue
		}
		buffer := make([]uint16, int(length)+1)
		written, _, _ := procDragQueryFileW.Call(dropHandle, index, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
		if written == 0 {
			continue
		}
		paths = append(paths, syscall.UTF16ToString(buffer))
	}
	return paths, nil
}

func openClipboardWithRetry() error {
	var callErr error
	for attempt := 0; attempt < clipboardOpenAttempts; attempt++ {
		opened, _, err := procOpenClipboard.Call(0)
		if opened != 0 {
			return nil
		}
		callErr = err
		time.Sleep(time.Duration(attempt+1) * 10 * time.Millisecond)
	}
	return fmt.Errorf("系统剪贴板正被其他程序占用: %v", callErr)
}
