//go:build (!darwin && !windows) || (darwin && !cgo)

package main

func systemMousePosition() (int, int, bool) {
	return 0, 0, false
}

func systemLeftMouseDown() bool {
	return false
}
