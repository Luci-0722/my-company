//go:build windows

package tools

import (
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32DLL           = windows.NewLazySystemDLL("user32.dll")
	enumDisplayMonitors = user32DLL.NewProc("EnumDisplayMonitors")
	getMonitorInfo      = user32DLL.NewProc("GetMonitorInfoW")
)

type windowsRect struct {
	left   int32
	top    int32
	right  int32
	bottom int32
}

type windowsMonitorInfo struct {
	size    uint32
	monitor windowsRect
	work    windowsRect
	flags   uint32
}

func init() {
	windowsDisplayBounds = enumerateWindowsDisplayBounds
}

func enumerateWindowsDisplayBounds(target int) (displayBounds, error) {
	var monitors []displayBounds
	callback := windows.NewCallback(func(monitor, _, _, _ uintptr) uintptr {
		info := windowsMonitorInfo{size: uint32(unsafe.Sizeof(windowsMonitorInfo{}))}
		result, _, _ := getMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info)))
		if result == 0 {
			return 1
		}
		monitors = append(monitors, displayBounds{
			x:      int(info.monitor.left),
			y:      int(info.monitor.top),
			width:  int(info.monitor.right - info.monitor.left),
			height: int(info.monitor.bottom - info.monitor.top),
		})
		return 1
	})
	result, _, callErr := enumDisplayMonitors.Call(0, 0, callback, 0)
	if result == 0 {
		if callErr != syscall.Errno(0) {
			return displayBounds{}, fmt.Errorf("枚举 Windows 显示器失败")
		}
		return displayBounds{}, fmt.Errorf("没有发现 Windows 显示器")
	}
	if target < 1 || target > len(monitors) {
		return displayBounds{}, fmt.Errorf("屏幕编号不存在")
	}
	return monitors[target-1], nil
}
