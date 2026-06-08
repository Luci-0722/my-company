package desktoppet

// WindowState 保存桌宠窗口位置和展示状态。
type WindowState struct {
	WindowX   int    `json:"windowX"`
	WindowY   int    `json:"windowY"`
	Collapsed bool   `json:"collapsed"`
	ServerURL string `json:"serverURL"`
}

type ScreenBounds struct {
	Width  int
	Height int
}

type WindowSize struct {
	Width  int
	Height int
}

func DefaultWindowState(screen ScreenBounds, size WindowSize) WindowState {
	return ClampWindowPosition(WindowState{
		WindowX: screen.Width - size.Width - 32,
		WindowY: screen.Height - size.Height - 32,
	}, screen, size)
}

func ClampWindowPosition(state WindowState, screen ScreenBounds, size WindowSize) WindowState {
	maxX := screen.Width - size.Width
	maxY := screen.Height - size.Height
	if maxX < 0 {
		maxX = 0
	}
	if maxY < 0 {
		maxY = 0
	}
	state.WindowX = clampInt(state.WindowX, 0, maxX)
	state.WindowY = clampInt(state.WindowY, 0, maxY)
	return state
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
