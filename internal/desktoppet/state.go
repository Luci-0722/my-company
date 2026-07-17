package desktoppet

// WindowState 保存桌宠窗口位置和展示状态。
type WindowState struct {
	WindowX   int    `json:"windowX"`
	WindowY   int    `json:"windowY"`
	Collapsed bool   `json:"collapsed"`
	ServerURL string `json:"serverURL"`
}

type ScreenBounds struct {
	X      int
	Y      int
	Width  int
	Height int
}

type WindowSize struct {
	Width  int
	Height int
}

// ScreenPoint 表示桌面坐标系中的一个点。
type ScreenPoint struct {
	X int
	Y int
}

func DefaultWindowState(screen ScreenBounds, size WindowSize) WindowState {
	return ClampWindowPosition(WindowState{
		WindowX: screen.X + screen.Width - size.Width - 32,
		WindowY: screen.Y + screen.Height - size.Height - 32,
	}, screen, size)
}

func ClampWindowPosition(state WindowState, screen ScreenBounds, size WindowSize) WindowState {
	maxX := screen.X + screen.Width - size.Width
	maxY := screen.Y + screen.Height - size.Height
	if maxX < screen.X {
		maxX = screen.X
	}
	if maxY < screen.Y {
		maxY = screen.Y
	}
	state.WindowX = clampInt(state.WindowX, screen.X, maxX)
	state.WindowY = clampInt(state.WindowY, screen.Y, maxY)
	return state
}

// ClampWindowPositionToScreens 按锚点所在或距离最近的显示器工作区限制窗口位置。
func ClampWindowPositionToScreens(state WindowState, screens []ScreenBounds, size WindowSize, anchor ScreenPoint) WindowState {
	var target ScreenBounds
	var targetDistance int64
	found := false
	for _, screen := range screens {
		if screen.Width <= 0 || screen.Height <= 0 {
			continue
		}
		distance := pointDistanceSquared(anchor, screen)
		if !found || distance < targetDistance {
			target = screen
			targetDistance = distance
			found = true
		}
	}
	if !found {
		return state
	}
	return ClampWindowPosition(state, target, size)
}

func pointDistanceSquared(point ScreenPoint, screen ScreenBounds) int64 {
	minX := screen.X
	minY := screen.Y
	maxX := screen.X + screen.Width - 1
	maxY := screen.Y + screen.Height - 1
	deltaX := axisDistance(point.X, minX, maxX)
	deltaY := axisDistance(point.Y, minY, maxY)
	return int64(deltaX)*int64(deltaX) + int64(deltaY)*int64(deltaY)
}

func axisDistance(value int, min int, max int) int {
	if value < min {
		return min - value
	}
	if value > max {
		return value - max
	}
	return 0
}

func clampInt(value int, min int, max int) int {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}
