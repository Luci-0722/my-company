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

func TestDefaultWindowStateUsesAbsoluteWorkAreaOrigin(t *testing.T) {
	got := DefaultWindowState(ScreenBounds{X: -1920, Y: 25, Width: 1920, Height: 1055}, WindowSize{Width: 450, Height: 310})
	if got.WindowX != -482 || got.WindowY != 738 {
		t.Fatalf("state = %#v", got)
	}
}

func TestClampWindowPositionToScreensUsesAnchorScreen(t *testing.T) {
	screens := []ScreenBounds{
		{X: 0, Y: 25, Width: 1440, Height: 875},
		{X: 1440, Y: 0, Width: 1920, Height: 1080},
	}
	size := WindowSize{Width: 450, Height: 310}

	got := ClampWindowPositionToScreens(WindowState{WindowX: 1232, WindowY: 813}, screens, size, ScreenPoint{X: 1439, Y: 899})
	if got.WindowX != 990 || got.WindowY != 590 {
		t.Fatalf("主屏边界限制错误：state = %#v", got)
	}

	got = ClampWindowPositionToScreens(WindowState{WindowX: 1232, WindowY: 813}, screens, size, ScreenPoint{X: 1440, Y: 899})
	if got.WindowX != 1440 || got.WindowY != 770 {
		t.Fatalf("副屏边界限制错误：state = %#v", got)
	}
}

func TestClampWindowPositionToScreensSupportsNegativeCoordinates(t *testing.T) {
	screens := []ScreenBounds{
		{X: -1920, Y: -120, Width: 1920, Height: 1080},
		{X: 0, Y: 25, Width: 1440, Height: 875},
	}
	got := ClampWindowPositionToScreens(
		WindowState{WindowX: -2200, WindowY: -500},
		screens,
		WindowSize{Width: 450, Height: 310},
		ScreenPoint{X: -100, Y: 0},
	)
	if got.WindowX != -1920 || got.WindowY != -120 {
		t.Fatalf("负坐标屏幕边界限制错误：state = %#v", got)
	}
}

func TestClampWindowPositionToScreensUsesNearestWorkAreaOutsideScreens(t *testing.T) {
	screens := []ScreenBounds{
		{X: 0, Y: 25, Width: 1440, Height: 875},
		{X: 1600, Y: 0, Width: 1920, Height: 1080},
	}
	got := ClampWindowPositionToScreens(
		WindowState{WindowX: 1500, WindowY: 900},
		screens,
		WindowSize{Width: 450, Height: 310},
		ScreenPoint{X: 1575, Y: 900},
	)
	if got.WindowX != 1600 || got.WindowY != 770 {
		t.Fatalf("屏幕间隙应选择最近工作区：state = %#v", got)
	}
}
