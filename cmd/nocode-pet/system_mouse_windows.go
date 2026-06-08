//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

type systemMousePoint struct {
	X int32
	Y int32
}

var (
	user32               = syscall.NewLazyDLL("user32.dll")
	procGetCursorPos     = user32.NewProc("GetCursorPos")
	procGetAsyncKeyState = user32.NewProc("GetAsyncKeyState")
)

func systemMousePosition() (int, int, bool) {
	var point systemMousePoint
	result, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&point)))
	if result == 0 {
		return 0, 0, false
	}
	return int(point.X), int(point.Y), true
}

func systemLeftMouseDown() bool {
	result, _, _ := procGetAsyncKeyState.Call(0x01)
	return result&0x8000 != 0
}
