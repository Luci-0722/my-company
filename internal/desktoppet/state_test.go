package desktoppet

import "testing"

func TestClampWindowPositionKeepsPetVisible(t *testing.T) {
	got := ClampWindowPosition(WindowState{WindowX: 5000, WindowY: -200}, ScreenBounds{Width: 1440, Height: 900}, WindowSize{Width: 520, Height: 330})
	if got.WindowX != 920 || got.WindowY != 0 {
		t.Fatalf("state = %#v", got)
	}
}

func TestDefaultWindowStateUsesBottomRight(t *testing.T) {
	got := DefaultWindowState(ScreenBounds{Width: 1440, Height: 900}, WindowSize{Width: 520, Height: 330})
	if got.WindowX != 888 || got.WindowY != 538 || got.Collapsed {
		t.Fatalf("state = %#v", got)
	}
}
