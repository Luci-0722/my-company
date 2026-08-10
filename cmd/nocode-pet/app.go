package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"nocode_go/internal/desktoppet"

	"github.com/wailsapp/wails/v3/pkg/application"
)

type PetApp struct {
	serverURL       string
	client          *http.Client
	mu              sync.RWMutex
	window          petWindow
	tracePath       string
	dragMu          sync.Mutex
	dragStop        chan struct{}
	mouseMu         sync.RWMutex
	mouseStop       chan struct{}
	mouseHit        petMouseHitState
	screenWorkAreas func() []desktoppet.ScreenBounds
}

const (
	petMethodCloseID          uint32 = 0x4E500001
	petMethodOpenMainID       uint32 = 0x4E500002
	petMethodTraceID          uint32 = 0x4E500003
	petMethodWindowPositionID uint32 = 0x4E500004
	petMethodMoveWindowToID   uint32 = 0x4E500005
	petMethodBeginDragID      uint32 = 0x4E500006
	petMethodEndDragID        uint32 = 0x4E500007
	petMethodReplyID          uint32 = 0x4E500008
	petMethodInteractionID    uint32 = 0x4E500009
)

func registerPetBindingMethodIDs() {
	application.RegisterBindingMethodID((*PetApp).Close, petMethodCloseID)
	application.RegisterBindingMethodID((*PetApp).OpenMain, petMethodOpenMainID)
	application.RegisterBindingMethodID((*PetApp).TraceInteraction, petMethodTraceID)
	application.RegisterBindingMethodID((*PetApp).WindowPosition, petMethodWindowPositionID)
	application.RegisterBindingMethodID((*PetApp).MoveWindowTo, petMethodMoveWindowToID)
	application.RegisterBindingMethodID((*PetApp).BeginWindowDrag, petMethodBeginDragID)
	application.RegisterBindingMethodID((*PetApp).EndWindowDrag, petMethodEndDragID)
	application.RegisterBindingMethodID((*PetApp).Reply, petMethodReplyID)
	application.RegisterBindingMethodID((*PetApp).SetInteractionState, petMethodInteractionID)
}

type petWindow interface {
	Position() (int, int)
	SetPosition(x int, y int)
	SetIgnoreMouseEvents(ignore bool) application.Window
}

type petMouseHitState struct {
	Reply       petHitRect
	Bubbles     petHitRect
	Detail      petHitRect
	ContextMenu petHitRect
	Character   petHitRect
}

type petHitRect struct {
	Left   int
	Top    int
	Right  int
	Bottom int
}

func (r petHitRect) contains(x int, y int) bool {
	return r.Right > r.Left &&
		r.Bottom > r.Top &&
		x >= r.Left && x <= r.Right &&
		y >= r.Top && y <= r.Bottom
}

var (
	currentSystemMousePosition = systemMousePosition
	currentSystemLeftMouseDown = systemLeftMouseDown
)

type petOverviewEnvelope struct {
	Overview PetOverview `json:"overview"`
}

type PetOverview struct {
	AssistantGenerated  bool        `json:"assistantGenerated"`
	AssistantName       string      `json:"assistantName"`
	AssistantTitle      string      `json:"assistantTitle"`
	AssistantAppearance string      `json:"assistantAppearance"`
	ConversationID      string      `json:"conversationId"`
	Status              string      `json:"status"`
	Headline            string      `json:"headline"`
	Summary             string      `json:"summary"`
	UnreadCount         int         `json:"unreadCount"`
	OpenURL             string      `json:"openURL"`
	Bubbles             []PetBubble `json:"bubbles"`
}

type PetBubble struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Content  string `json:"content"`
	Detail   string `json:"detail"`
	Status   string `json:"status"`
	Closable bool   `json:"closable"`
}

func NewPetApp(serverURL string) *PetApp {
	tracePath := ""
	if cacheDir, err := os.UserCacheDir(); err == nil {
		tracePath = filepath.Join(cacheDir, "nocode", "desktop-pet-interaction.log")
	}
	return &PetApp{
		serverURL:       strings.TrimRight(serverURL, "/"),
		client:          &http.Client{Timeout: 10 * time.Second},
		tracePath:       tracePath,
		screenWorkAreas: currentScreenWorkAreas,
	}
}

func currentScreenWorkAreas() []desktoppet.ScreenBounds {
	app := application.Get()
	if app == nil {
		return nil
	}
	screens := app.Screen.GetAll()
	workAreas := make([]desktoppet.ScreenBounds, 0, len(screens))
	for _, screen := range screens {
		if screen == nil || screen.WorkArea.Width <= 0 || screen.WorkArea.Height <= 0 {
			continue
		}
		workAreas = append(workAreas, desktoppet.ScreenBounds{
			X:      screen.WorkArea.X,
			Y:      screen.WorkArea.Y,
			Width:  screen.WorkArea.Width,
			Height: screen.WorkArea.Height,
		})
	}
	return workAreas
}

func (a *PetApp) Overview() (PetOverview, error) {
	response, err := a.client.Get(a.serverURL + "/api/desktop-pet/overview")
	if err != nil {
		return PetOverview{
			Status:   "error",
			Headline: "无法连接 nocode",
			Summary:  "请确认主程序已经启动。",
		}, nil
	}
	defer response.Body.Close()
	var envelope petOverviewEnvelope
	if err := json.NewDecoder(response.Body).Decode(&envelope); err != nil {
		return PetOverview{}, fmt.Errorf("读取桌宠状态失败")
	}
	return envelope.Overview, nil
}

func (a *PetApp) Reply(text string) error {
	body, _ := json.Marshal(map[string]string{"text": strings.TrimSpace(text)})
	response, err := a.client.Post(a.serverURL+"/api/desktop-pet/reply", "application/json", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("发送给董事长助理失败")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		var payload struct {
			Error string `json:"error"`
		}
		if err := json.NewDecoder(response.Body).Decode(&payload); err == nil && strings.TrimSpace(payload.Error) != "" {
			return fmt.Errorf("%s", payload.Error)
		}
		return fmt.Errorf("发送给董事长助理失败")
	}
	return nil
}

func (a *PetApp) SetInteractionState(
	replyLeft int, replyTop int, replyRight int, replyBottom int,
	bubbleLeft int, bubbleTop int, bubbleRight int, bubbleBottom int,
	detailLeft int, detailTop int, detailRight int, detailBottom int,
	contextMenuLeft int, contextMenuTop int, contextMenuRight int, contextMenuBottom int,
	characterLeft int, characterTop int, characterRight int, characterBottom int,
) {
	a.mouseMu.Lock()
	a.mouseHit = petMouseHitState{
		Reply:       petHitRect{Left: replyLeft, Top: replyTop, Right: replyRight, Bottom: replyBottom},
		Bubbles:     petHitRect{Left: bubbleLeft, Top: bubbleTop, Right: bubbleRight, Bottom: bubbleBottom},
		Detail:      petHitRect{Left: detailLeft, Top: detailTop, Right: detailRight, Bottom: detailBottom},
		ContextMenu: petHitRect{Left: contextMenuLeft, Top: contextMenuTop, Right: contextMenuRight, Bottom: contextMenuBottom},
		Character:   petHitRect{Left: characterLeft, Top: characterTop, Right: characterRight, Bottom: characterBottom},
	}
	a.mouseMu.Unlock()
}

func (a *PetApp) OpenMain(openURL string) {
	target := strings.TrimSpace(openURL)
	if target == "" {
		target = a.serverURL
	}
	_ = application.Get().Browser.OpenURL(target)
}

func (a *PetApp) BindWindow(window petWindow) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.window = window
	a.startMousePassthrough(window)
}

func (a *PetApp) WindowPosition() map[string]int {
	a.mu.RLock()
	window := a.window
	a.mu.RUnlock()
	if window == nil {
		a.traceInteraction("window-position-missing", nil)
		return map[string]int{"x": 0, "y": 0}
	}
	x, y := window.Position()
	return map[string]int{"x": x, "y": y}
}

func (a *PetApp) MoveWindowTo(x int, y int) {
	a.mu.RLock()
	window := a.window
	a.mu.RUnlock()
	if window == nil {
		a.traceInteraction("move-window-missing", map[string]any{"x": x, "y": y})
		return
	}
	beforeX, beforeY := window.Position()
	anchorX, anchorY, anchorOK := currentSystemMousePosition()
	appliedX, appliedY := a.setWindowPosition(window, x, y, anchorX, anchorY, anchorOK)
	afterX, afterY := window.Position()
	a.traceInteraction("move-window-applied", map[string]any{
		"fromX":    beforeX,
		"fromY":    beforeY,
		"toX":      x,
		"toY":      y,
		"appliedX": appliedX,
		"appliedY": appliedY,
		"afterX":   afterX,
		"afterY":   afterY,
	})
}

func (a *PetApp) setWindowPosition(window petWindow, requestedX int, requestedY int, anchorX int, anchorY int, anchorOK bool) (int, int) {
	if !anchorOK {
		anchorX = requestedX + petWindowWidth/2
		anchorY = requestedY + petWindowHeight/2
	}
	state := desktoppet.WindowState{WindowX: requestedX, WindowY: requestedY}
	if a.screenWorkAreas != nil {
		state = desktoppet.ClampWindowPositionToScreens(
			state,
			a.screenWorkAreas(),
			desktoppet.WindowSize{Width: petWindowWidth, Height: petWindowHeight},
			desktoppet.ScreenPoint{X: anchorX, Y: anchorY},
		)
	}
	window.SetPosition(state.WindowX, state.WindowY)
	return state.WindowX, state.WindowY
}

func (a *PetApp) placeWindowAtStartup(screen desktoppet.ScreenBounds) {
	a.mu.RLock()
	window := a.window
	a.mu.RUnlock()
	if window == nil {
		return
	}
	state := desktoppet.DefaultWindowState(
		screen,
		desktoppet.WindowSize{Width: petWindowWidth, Height: petWindowHeight},
	)
	appliedX, appliedY := a.setWindowPosition(
		window,
		state.WindowX,
		state.WindowY,
		screen.X+screen.Width/2,
		screen.Y+screen.Height/2,
		true,
	)
	a.traceInteraction("window-startup-position-applied", map[string]any{
		"x": appliedX,
		"y": appliedY,
	})
}

func (a *PetApp) BeginWindowDrag(screenX int, screenY int) {
	a.mu.RLock()
	window := a.window
	a.mu.RUnlock()
	if window == nil {
		a.traceInteraction("backend-drag-missing-window", map[string]any{"screenX": screenX, "screenY": screenY})
		return
	}

	if mouseX, mouseY, ok := currentSystemMousePosition(); ok {
		screenX = mouseX
		screenY = mouseY
	}
	windowX, windowY := window.Position()
	stop := a.replaceBackendDrag()
	a.traceInteraction("backend-drag-start", map[string]any{
		"screenX": screenX,
		"screenY": screenY,
		"windowX": windowX,
		"windowY": windowY,
	})
	go a.runBackendDrag(stop, window, screenX, screenY, windowX, windowY)
}

func (a *PetApp) EndWindowDrag() {
	a.dragMu.Lock()
	a.stopBackendDragLocked()
	a.dragMu.Unlock()
	a.traceInteraction("backend-drag-end-request", nil)
}

func (a *PetApp) replaceBackendDrag() chan struct{} {
	a.dragMu.Lock()
	defer a.dragMu.Unlock()
	a.stopBackendDragLocked()
	stop := make(chan struct{})
	a.dragStop = stop
	return stop
}

func (a *PetApp) stopBackendDragLocked() {
	if a.dragStop == nil {
		return
	}
	close(a.dragStop)
	a.dragStop = nil
}

func (a *PetApp) clearBackendDrag(stop chan struct{}) {
	a.dragMu.Lock()
	defer a.dragMu.Unlock()
	if a.dragStop == stop {
		a.dragStop = nil
	}
}

func (a *PetApp) runBackendDrag(stop chan struct{}, window petWindow, startMouseX int, startMouseY int, startWindowX int, startWindowY int) {
	defer a.clearBackendDrag(stop)
	ticker := time.NewTicker(16 * time.Millisecond)
	defer ticker.Stop()
	startedAt := time.Now()
	loggedFirstMove := false
	lastX := startWindowX
	lastY := startWindowY
	lastRequestedX := startWindowX
	lastRequestedY := startWindowY

	for {
		select {
		case <-stop:
			a.traceInteraction("backend-drag-stopped", map[string]any{"x": lastX, "y": lastY})
			return
		case <-ticker.C:
			mouseX, mouseY, ok := currentSystemMousePosition()
			if !ok {
				continue
			}
			if time.Since(startedAt) > 150*time.Millisecond && !currentSystemLeftMouseDown() {
				a.traceInteraction("backend-drag-mouse-up", map[string]any{"x": lastX, "y": lastY})
				return
			}
			if time.Since(startedAt) > 10*time.Second {
				a.traceInteraction("backend-drag-timeout", map[string]any{"x": lastX, "y": lastY})
				return
			}
			nextX := startWindowX + mouseX - startMouseX
			nextY := startWindowY + mouseY - startMouseY
			if nextX == lastRequestedX && nextY == lastRequestedY {
				continue
			}
			lastRequestedX = nextX
			lastRequestedY = nextY
			appliedX, appliedY := a.setWindowPosition(window, nextX, nextY, mouseX, mouseY, true)
			if appliedX == lastX && appliedY == lastY {
				continue
			}
			lastX = appliedX
			lastY = appliedY
			if !loggedFirstMove && absInt(appliedX-startWindowX)+absInt(appliedY-startWindowY) > 2 {
				loggedFirstMove = true
				afterX, afterY := window.Position()
				a.traceInteraction("backend-drag-first-move", map[string]any{
					"toX":      nextX,
					"toY":      nextY,
					"appliedX": appliedX,
					"appliedY": appliedY,
					"afterX":   afterX,
					"afterY":   afterY,
				})
			}
		}
	}
}

func (a *PetApp) startMousePassthrough(window petWindow) {
	a.mouseMu.Lock()
	if a.mouseStop != nil {
		close(a.mouseStop)
	}
	stop := make(chan struct{})
	a.mouseStop = stop
	a.mouseMu.Unlock()

	window.SetIgnoreMouseEvents(true)
	go a.runMousePassthrough(stop, window)
}

func (a *PetApp) runMousePassthrough(stop chan struct{}, window petWindow) {
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()

	lastIgnore := true
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			mouseX, mouseY, ok := currentSystemMousePosition()
			if !ok {
				continue
			}
			windowX, windowY := window.Position()
			ignore := !a.acceptsMouseAt(windowX, windowY, mouseX, mouseY)
			if a.backendDragActive() {
				ignore = false
			}
			if ignore == lastIgnore {
				continue
			}
			lastIgnore = ignore
			window.SetIgnoreMouseEvents(ignore)
		}
	}
}

func (a *PetApp) backendDragActive() bool {
	a.dragMu.Lock()
	defer a.dragMu.Unlock()
	return a.dragStop != nil
}

func (a *PetApp) acceptsMouseAt(windowX int, windowY int, mouseX int, mouseY int) bool {
	localX := mouseX - windowX
	localY := mouseY - windowY
	if localX < 0 || localY < 0 || localX > petWindowWidth || localY > petWindowHeight {
		return false
	}

	a.mouseMu.RLock()
	state := a.mouseHit
	a.mouseMu.RUnlock()

	return state.Reply.contains(localX, localY) ||
		state.Bubbles.contains(localX, localY) ||
		state.Detail.contains(localX, localY) ||
		state.ContextMenu.contains(localX, localY) ||
		state.Character.contains(localX, localY)
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

func (a *PetApp) TraceInteraction(event string, dataJSON string) {
	var data any
	trimmed := strings.TrimSpace(dataJSON)
	if trimmed != "" {
		if err := json.Unmarshal([]byte(trimmed), &data); err != nil {
			data = map[string]any{"raw": trimmed}
		}
	}
	a.traceInteraction(event, data)
}

func (a *PetApp) traceInteraction(event string, data any) {
	if a.tracePath == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(a.tracePath), 0o755); err != nil {
		return
	}
	file, err := os.OpenFile(a.tracePath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer file.Close()
	line, err := json.Marshal(map[string]any{
		"time":  time.Now().Format(time.RFC3339Nano),
		"event": strings.TrimSpace(event),
		"data":  data,
	})
	if err != nil {
		return
	}
	_, _ = file.Write(append(line, '\n'))
}

func (a *PetApp) Close() {
	application.Get().Quit()
}

func petHTML(serverURL string) string {
	escapedServerURL := template.JSEscapeString(strings.TrimRight(serverURL, "/"))
	return strings.ReplaceAll(petHTMLTemplate, "{{SERVER_URL}}", escapedServerURL)
}

const petHTMLTemplate = `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>董事长助理桌宠</title>
  <script type="module" src="/wails/runtime.js"></script>
  <style>
    :root {
      color-scheme: light;
      font-family: "PingFang SC", "Microsoft YaHei", system-ui, sans-serif;
    }
    html, body {
      width: 100%;
      height: 100%;
      margin: 0;
      overflow: hidden;
      background: transparent !important;
      user-select: none;
    }
    body {
      --wails-draggable: no-drag;
    }
    .pet-root {
      position: relative;
      width: 450px;
      height: 310px;
      --pet-scale: 1.24;
      background: transparent !important;
      pointer-events: none;
    }
    .bubble-stack {
      position: absolute;
      left: 8px;
      top: 8px;
      width: 360px;
      max-height: 78px;
      display: flex;
      flex-direction: column;
      gap: 4px;
      pointer-events: auto;
      cursor: grab;
      --wails-draggable: no-drag;
      overflow: visible;
      z-index: 90;
    }
    .bubble-stack.collapsed {
      display: none;
    }
    .bubble {
      position: relative;
      min-height: 44px;
      padding: 8px 34px 8px 14px;
      box-sizing: border-box;
      border: 1px solid rgba(215, 218, 224, .92);
      border-radius: 18px;
      background: rgba(255, 255, 255, .96);
      color: #20242d;
      box-shadow: 0 8px 18px rgba(18, 24, 38, .12);
      overflow: visible;
    }
    .bubble-title {
      display: block;
      margin: 0 0 2px;
      max-width: 292px;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
      font-size: 16px;
      line-height: 1.16;
      font-weight: 850;
    }
    .bubble-content {
      display: -webkit-box;
      margin: 0;
      max-width: 294px;
      overflow: hidden;
      -webkit-box-orient: vertical;
      -webkit-line-clamp: 1;
      font-size: 14px;
      line-height: 1.2;
      font-weight: 650;
    }
    .bubble-status {
      position: absolute;
      right: 14px;
      top: 14px;
      width: 14px;
      height: 14px;
      border-radius: 50%;
      border: 2px solid rgba(92, 96, 105, .82);
      border-top-color: transparent;
      box-sizing: border-box;
    }
    .bubble.working .bubble-status,
    .bubble.thinking .bubble-status {
      animation: spin .9s linear infinite;
    }
    .bubble-close {
      position: absolute;
      left: 16px;
      top: 12px;
      width: 22px;
      height: 22px;
      border: 0;
      padding: 0;
      background: transparent;
      color: #252a34;
      font-size: 25px;
      line-height: 20px;
      cursor: pointer;
      --wails-draggable: no-drag;
      z-index: 1;
    }
    .bubble.has-close {
      padding-left: 48px;
    }
    .bubble-detail-popover {
      position: absolute;
      left: 8px;
      top: 78px;
      width: 360px;
      max-height: 178px;
      overflow-y: auto;
      box-sizing: border-box;
      padding: 12px 14px;
      border: 1px solid rgba(205, 210, 218, .96);
      border-radius: 16px;
      background: rgba(255, 255, 255, .98);
      color: #20242d;
      box-shadow: 0 14px 30px rgba(18, 24, 38, .18);
      opacity: 0;
      transform: translateY(-4px);
      pointer-events: none;
      transition: opacity .12s ease, transform .12s ease;
      z-index: 80;
      white-space: pre-wrap;
      word-break: break-word;
      font-size: 14px;
      line-height: 1.45;
      font-weight: 600;
      --wails-draggable: no-drag;
    }
    .bubble-detail-popover.visible {
      opacity: 1;
      transform: translateY(0);
      pointer-events: auto;
    }
    .bubble-markdown {
      white-space: normal;
      overflow-wrap: anywhere;
    }
    .bubble-markdown > :first-child {
      margin-top: 0;
    }
    .bubble-markdown > :last-child {
      margin-bottom: 0;
    }
    .bubble-markdown p,
    .bubble-markdown ul,
    .bubble-markdown ol,
    .bubble-markdown table {
      margin: 0 0 .58em;
    }
    .bubble-markdown ul,
    .bubble-markdown ol {
      padding-left: 1.25em;
    }
    .bubble-markdown li + li {
      margin-top: .18em;
    }
    .bubble-markdown code {
      border: 1px solid rgba(86, 96, 116, .24);
      border-radius: 5px;
      background: rgba(32, 36, 45, .07);
      padding: 0 .24em;
      font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
      font-size: .88em;
    }
    .bubble-markdown a {
      color: #315f9c;
      text-decoration: underline;
      text-underline-offset: 2px;
    }
    .bubble-markdown-table {
      width: 100%;
      border-collapse: collapse;
      display: block;
      overflow-x: auto;
      font-size: 13px;
    }
    .bubble-markdown-table th,
    .bubble-markdown-table td {
      border: 1px solid rgba(86, 96, 116, .22);
      padding: 4px 6px;
      text-align: left;
      vertical-align: top;
    }
    .bubble-markdown-table th {
      background: rgba(32, 36, 45, .06);
      font-weight: 850;
    }
    .pet {
      position: absolute;
      right: 10px;
      bottom: 0;
      width: calc(142px * var(--pet-scale));
      height: calc(176px * var(--pet-scale));
      padding: 0;
      border: 0;
      outline: none;
      appearance: none;
      -webkit-appearance: none;
      background: transparent !important;
      background-color: transparent !important;
      cursor: pointer;
      --wails-draggable: no-drag;
      touch-action: none;
      -webkit-tap-highlight-color: transparent;
      animation: idle 2.4s ease-in-out infinite;
      pointer-events: auto;
    }
    .pet:focus,
    .pet:focus-visible,
    .pet:active {
      outline: none;
      box-shadow: none;
    }
    .pet::-moz-focus-inner {
      border: 0;
      padding: 0;
    }
    .dragging .pet {
      cursor: grabbing;
      animation: none;
    }
    .pet img {
      display: block;
      width: 100%;
      height: 100%;
      object-fit: contain;
      image-rendering: pixelated;
      pointer-events: none;
      filter: drop-shadow(0 9px 0 rgba(28, 49, 104, .22));
    }
    .run-indicator {
      position: absolute;
      left: 10px;
      top: 24px;
      z-index: 2;
      color: #e24b2d;
      font-family: "Courier New", ui-monospace, monospace;
      font-size: 34px;
      line-height: 1;
      font-weight: 950;
      text-shadow:
        2px 0 0 #8e291c,
        0 2px 0 #8e291c,
        2px 2px 0 rgba(255, 239, 181, .92);
      opacity: 0;
      transform: translateY(5px) scale(.72);
      transform-origin: 50% 100%;
      pointer-events: none;
    }
    .working .run-indicator,
    .thinking .run-indicator {
      opacity: 1;
      animation: run-alert .82s steps(2, end) infinite;
    }
    .pet-context-menu {
      position: absolute;
      left: 0;
      top: 0;
      min-width: 148px;
      padding: 4px;
      box-sizing: border-box;
      border: 1px solid rgba(205, 210, 218, .96);
      border-radius: 8px;
      background: rgba(255, 255, 255, .98);
      box-shadow: 0 8px 18px rgba(18, 24, 38, .16);
      opacity: 0;
      pointer-events: none;
      z-index: 120;
      --wails-draggable: no-drag;
    }
    .pet-context-menu.visible {
      opacity: 1;
      pointer-events: auto;
    }
    .pet-context-menu button {
      width: 100%;
      height: 32px;
      border: 0;
      border-radius: 6px;
      padding: 0 10px;
      background: transparent;
      color: #20242d;
      cursor: pointer;
      font-family: inherit;
      font-size: 14px;
      font-weight: 700;
      text-align: left;
      --wails-draggable: no-drag;
    }
    .pet-context-menu button:hover,
    .pet-context-menu button:focus-visible {
      outline: none;
      background: rgba(143, 163, 216, .18);
    }
    .reply-form {
      position: absolute;
      left: 8px;
      bottom: 14px;
      width: 256px;
      min-height: 42px;
      max-height: 142px;
      display: flex;
      align-items: flex-end;
      gap: 8px;
      padding: 5px;
      box-sizing: border-box;
      border: 1px solid rgba(215, 218, 224, .92);
      border-radius: 18px;
      background: rgba(255, 255, 255, .94);
      box-shadow: 0 8px 18px rgba(18, 24, 38, .12);
      opacity: 0;
      transform: translateY(8px) scale(.98);
      pointer-events: none;
      transition: opacity .14s ease, transform .14s ease;
      --wails-draggable: no-drag;
    }
    .reply-open .reply-form,
    .reply-form:focus-within {
      opacity: 1;
      transform: translateY(0) scale(1);
      pointer-events: auto;
    }
    .reply-form textarea {
      width: 0;
      flex: 1;
      min-height: 30px;
      max-height: 120px;
      border: 0;
      outline: none;
      padding: 5px 8px;
      box-sizing: border-box;
      background: transparent;
      color: #20242d;
      font-size: 15px;
      line-height: 20px;
      font-weight: 650;
      font-family: inherit;
      resize: none;
      overflow-y: hidden;
      --wails-draggable: no-drag;
    }
    .reply-form textarea::placeholder {
      color: rgba(87, 93, 105, .58);
    }
    .reply-close {
      width: 26px;
      height: 30px;
      border: 0;
      border-radius: 13px;
      background: transparent;
      color: rgba(72, 78, 88, .76);
      font-size: 22px;
      line-height: 28px;
      font-weight: 650;
      font-family: inherit;
      cursor: pointer;
      --wails-draggable: no-drag;
    }
    .reply-form button[type="submit"] {
      width: 56px;
      height: 30px;
      border: 0;
      border-radius: 14px;
      background: #8fa3d8;
      color: #fff;
      font-size: 14px;
      font-weight: 800;
      font-family: inherit;
      cursor: pointer;
      --wails-draggable: no-drag;
    }
    .reply-form button[type="submit"]:disabled {
      cursor: default;
      background: rgba(143, 163, 216, .62);
    }
    @keyframes idle {
      0%, 100% { transform: translateY(0); }
      50% { transform: translateY(-6px); }
    }
    @keyframes spin {
      to { transform: rotate(360deg); }
    }
    @keyframes run-alert {
      0%, 100% { transform: translateY(4px) scale(.92); }
      50% { transform: translateY(-3px) scale(1.06); }
    }
  </style>
</head>
<body>
  <main id="root" class="pet-root idle">
    <section class="bubble-stack" id="bubbleStack" aria-label="桌宠提醒"></section>
    <aside class="bubble-detail-popover" id="bubbleDetail" aria-hidden="true"></aside>
    <form class="reply-form" id="replyForm" aria-label="给董事长助理发送消息">
      <button class="reply-close" id="replyClose" type="button" aria-label="关闭输入框">×</button>
      <textarea id="replyInput" rows="1" autocomplete="off" placeholder="发给助理"></textarea>
      <button id="replySend" type="submit">发送</button>
    </form>
    <div class="pet" id="pet" role="button" aria-label="和董事长助理对话" title="拖动移动，左键对话">
      <span class="run-indicator" aria-hidden="true">!</span>
      <img id="petImage" alt="" />
    </div>
    <div class="pet-context-menu" id="petContextMenu" role="menu" aria-hidden="true">
      <button id="petContextClose" type="button" role="menuitem">关闭秘书桌宠</button>
    </div>
  </main>
  <script>
    const serverURL = "{{SERVER_URL}}";
    const root = document.getElementById("root");
    const bubbleStack = document.getElementById("bubbleStack");
    const bubbleDetail = document.getElementById("bubbleDetail");
    const replyForm = document.getElementById("replyForm");
    const replyClose = document.getElementById("replyClose");
    const replyInput = document.getElementById("replyInput");
    const replySend = document.getElementById("replySend");
    const petImage = document.getElementById("petImage");
    const pet = document.getElementById("pet");
    const petContextMenu = document.getElementById("petContextMenu");
    const petContextClose = document.getElementById("petContextClose");
    petImage.crossOrigin = "anonymous";
    let overview = null;
    let currentPose = "standing";
    let dragState = null;
    let suppressNextClick = false;
    let tracedFirstMove = false;
    let replyOpen = false;
    let eventSource = null;
    let refreshTimer = null;
    let reconnectTimer = null;
    let lastBubbleSignature = "";
    let petScale = 1.24;
    let bubbleDetailTimer = null;
    let characterAlphaBounds = null;
    let replyPending = false;
    let replyPendingBubbleSignature = "";
    let interactionSyncInFlight = false;
    let interactionSyncQueued = false;
    let replyInputComposing = false;
    let replyCompositionEndTimer = null;
    const defaultAssistantAppearance = "assistant-01";
    const allowedAssistantAppearances = new Set(["assistant-01", "assistant-02", "assistant-03", "assistant-04"]);
    const assistantPortraitRoot = "/assets/office-sprites/character-bases/";
    const defaultAssistantPortraitPath = "/assets/office-sprites/character-bases/assistant-01.png";
    const hiddenBubbleIds = new Set(readHiddenBubbleIds());
    const petMethods = {
      Close: "main.PetApp.Close",
      OpenMain: "main.PetApp.OpenMain",
      TraceInteraction: "main.PetApp.TraceInteraction",
      WindowPosition: "main.PetApp.WindowPosition",
      MoveWindowTo: "main.PetApp.MoveWindowTo",
      BeginWindowDrag: "main.PetApp.BeginWindowDrag",
      EndWindowDrag: "main.PetApp.EndWindowDrag",
      Reply: "main.PetApp.Reply",
      SetInteractionState: "main.PetApp.SetInteractionState",
    };
    const petMethodIDs = {
      Close: 0x4E500001,
      OpenMain: 0x4E500002,
      TraceInteraction: 0x4E500003,
      WindowPosition: 0x4E500004,
      MoveWindowTo: 0x4E500005,
      BeginWindowDrag: 0x4E500006,
      EndWindowDrag: 0x4E500007,
      Reply: 0x4E500008,
      SetInteractionState: 0x4E500009,
    };

    function callPet(method, ...args) {
      const serviceName = petMethods[method] || "main.PetApp." + method;
      const methodID = petMethodIDs[method];
      if (window.wails && window.wails.Call && typeof window.wails.Call.ByName === "function") {
        if (Number.isFinite(methodID) && typeof window.wails.Call.ByID === "function") {
          return window.wails.Call.ByID(methodID, ...args).catch((error) => {
            return window.wails.Call.ByName(serviceName, ...args).catch(() => {
              throw error;
            });
          });
        }
        return window.wails.Call.ByName(serviceName, ...args);
      }
      const call = window.wails && window.wails.Call;
      const service = call && call.PetApp;
      if (service && typeof service[method] === "function") {
        return service[method](...args);
      }
      return Promise.reject(new Error("Wails service runtime unavailable"));
    }
    function whenWailsReady(callback) {
      let attempts = 0;
      const check = () => {
        if (window.wails && window.wails.Call && (window.wails.Call.ByID || window.wails.Call.ByName)) {
          callback();
          return;
        }
        attempts += 1;
        if (attempts <= 100) {
          setTimeout(check, 50);
        }
      };
      check();
    }
    function hasVisibleBubbles() {
      return bubbleStack.children.length > 0 && !bubbleStack.classList.contains("collapsed");
    }
    function updateCharacterAlphaBounds() {
      characterAlphaBounds = null;
      const width = petImage.naturalWidth;
      const height = petImage.naturalHeight;
      if (width <= 0 || height <= 0) {
        syncInteractionState();
        return;
      }
      try {
        const canvas = document.createElement("canvas");
        canvas.width = width;
        canvas.height = height;
        const context = canvas.getContext("2d", { willReadFrequently: true });
        if (!context) {
          syncInteractionState();
          return;
        }
        context.drawImage(petImage, 0, 0, width, height);
        const pixels = context.getImageData(0, 0, width, height).data;
        let left = width;
        let top = height;
        let right = -1;
        let bottom = -1;
        for (let y = 0; y < height; y += 1) {
          for (let x = 0; x < width; x += 1) {
            if (pixels[(y * width + x) * 4 + 3] === 0) continue;
            left = Math.min(left, x);
            top = Math.min(top, y);
            right = Math.max(right, x);
            bottom = Math.max(bottom, y);
          }
        }
        if (right >= left && bottom >= top) {
          characterAlphaBounds = { left, top, right: right + 1, bottom: bottom + 1 };
        }
      } catch (_) {
        characterAlphaBounds = null;
      }
      syncInteractionState();
    }
    function characterHitBounds() {
      const alpha = characterAlphaBounds;
      const naturalWidth = petImage.naturalWidth;
      const naturalHeight = petImage.naturalHeight;
      const elementWidth = petImage.clientWidth;
      const elementHeight = petImage.clientHeight;
      if (!alpha || naturalWidth <= 0 || naturalHeight <= 0 || elementWidth <= 0 || elementHeight <= 0) {
        return { left: 0, top: 0, right: 0, bottom: 0 };
      }
      const imageScale = Math.min(elementWidth / naturalWidth, elementHeight / naturalHeight);
      const renderedWidth = naturalWidth * imageScale;
      const renderedHeight = naturalHeight * imageScale;
      const contentLeft = pet.offsetLeft + petImage.offsetLeft + (elementWidth - renderedWidth) / 2;
      const contentTop = pet.offsetTop + petImage.offsetTop + (elementHeight - renderedHeight) / 2;
      const padding = 3;
      const idleLift = 6;
      return {
        left: clamp(Math.floor(contentLeft + alpha.left * imageScale - padding), 0, root.clientWidth),
        top: clamp(Math.floor(contentTop + alpha.top * imageScale - padding - idleLift), 0, root.clientHeight),
        right: clamp(Math.ceil(contentLeft + alpha.right * imageScale + padding), 0, root.clientWidth),
        bottom: clamp(Math.ceil(contentTop + alpha.bottom * imageScale + padding), 0, root.clientHeight),
      };
    }
    function positionBubbleStack() {
      if (!hasVisibleBubbles()) return;
      const bubbleHeight = bubbleStack.offsetHeight;
      if (bubbleHeight <= 0) return;
      const bounds = characterHitBounds();
      const characterTop = bounds.bottom > bounds.top ? bounds.top : pet.offsetTop;
      const gap = 8;
      const top = clamp(
        Math.round(characterTop - bubbleHeight - gap),
        8,
        Math.max(8, root.clientHeight - bubbleHeight - 8),
      );
      bubbleStack.style.top = top + "px";
    }
    function positionReplyFormNearCharacter() {
      const bounds = characterHitBounds();
      const formWidth = replyForm.offsetWidth;
      const formHeight = replyForm.offsetHeight;
      if (bounds.bottom <= bounds.top || formWidth <= 0 || formHeight <= 0) return;
      const gap = 8;
      const left = clamp(
        Math.round(bounds.left - formWidth - gap),
        8,
        Math.max(8, root.clientWidth - formWidth - 8),
      );
      const top = clamp(
        Math.round(bounds.bottom - formHeight),
        8,
        Math.max(8, root.clientHeight - formHeight - 8),
      );
      replyForm.style.left = left + "px";
      replyForm.style.top = top + "px";
      replyForm.style.bottom = "auto";
    }
    function resizeReplyInput() {
      const maxHeight = 120;
      replyInput.style.height = "auto";
      const nextHeight = Math.min(replyInput.scrollHeight, maxHeight);
      replyInput.style.height = nextHeight + "px";
      replyInput.style.overflowY = replyInput.scrollHeight > maxHeight ? "auto" : "hidden";
    }
    function elementHitBounds(element, active) {
      if (!active) {
        return { left: 0, top: 0, right: 0, bottom: 0 };
      }
      const rootRect = root.getBoundingClientRect();
      const rect = element.getBoundingClientRect();
      return {
        left: clamp(Math.floor(rect.left - rootRect.left), 0, root.clientWidth),
        top: clamp(Math.floor(rect.top - rootRect.top), 0, root.clientHeight),
        right: clamp(Math.ceil(rect.right - rootRect.left), 0, root.clientWidth),
        bottom: clamp(Math.ceil(rect.bottom - rootRect.top), 0, root.clientHeight),
      };
    }
    function syncInteractionState() {
      if (interactionSyncInFlight) {
        interactionSyncQueued = true;
        return;
      }
      positionBubbleStack();
      positionReplyFormNearCharacter();
      const detailOpen = bubbleDetail.classList.contains("visible");
      const contextMenuOpen = petContextMenu.classList.contains("visible");
      const replyBounds = elementHitBounds(replyForm, replyOpen);
      const bubbleBounds = elementHitBounds(bubbleStack, hasVisibleBubbles());
      const detailBounds = elementHitBounds(bubbleDetail, detailOpen);
      const contextMenuBounds = elementHitBounds(petContextMenu, contextMenuOpen);
      const characterBounds = characterHitBounds();
      interactionSyncInFlight = true;
      void callPet(
        "SetInteractionState",
        replyBounds.left, replyBounds.top, replyBounds.right, replyBounds.bottom,
        bubbleBounds.left, bubbleBounds.top, bubbleBounds.right, bubbleBounds.bottom,
        detailBounds.left, detailBounds.top, detailBounds.right, detailBounds.bottom,
        contextMenuBounds.left, contextMenuBounds.top, contextMenuBounds.right, contextMenuBounds.bottom,
        characterBounds.left, characterBounds.top, characterBounds.right, characterBounds.bottom,
      ).catch((error) => {
        traceInteraction("interaction-state-error", { message: String(error) });
      }).finally(() => {
        interactionSyncInFlight = false;
        if (!interactionSyncQueued) return;
        interactionSyncQueued = false;
        syncInteractionState();
      });
    }
    function cleanStatus(value) {
      return ["idle", "attention", "thinking", "working", "error"].includes(value) ? value : "idle";
    }
    function clamp(value, min, max) {
      return Math.min(max, Math.max(min, value));
    }
    function readPetScale() {
      try {
        const value = Number(localStorage.getItem("nocode.pet.scale"));
        return Number.isFinite(value) ? clamp(value, .9, 1.45) : 1.24;
      } catch (_) {
        return 1.24;
      }
    }
    function applyPetScale(nextScale) {
      petScale = clamp(nextScale, .9, 1.45);
      root.style.setProperty("--pet-scale", String(petScale));
      try {
        localStorage.setItem("nocode.pet.scale", String(petScale));
      } catch (_) {}
    }
    function adjustPetScale(delta) {
      applyPetScale(petScale + delta);
      syncInteractionState();
      traceInteraction("pet-scale-changed", { scale: petScale });
    }
    function rootClass(status) {
      return "pet-root " + cleanStatus(status) + (dragState && dragState.active ? " dragging" : "") + (replyOpen ? " reply-open" : "");
    }
    function bubbleIDSignature(next) {
      const items = Array.isArray(next && next.bubbles) ? next.bubbles : [];
      return JSON.stringify(items.map((item) => cleanText(item && item.id)));
    }
    function displayStatus(next) {
      const status = cleanStatus(next && next.status);
      if (!replyPending) return status;
      if (status === "working" || status === "thinking") {
        replyPending = false;
        return status;
      }
      if (status === "attention" || status === "error") {
        replyPending = false;
        return status;
      }
      if (status === "idle" && bubbleIDSignature(next) !== replyPendingBubbleSignature) {
        replyPending = false;
        return status;
      }
      return "working";
    }
    function setReplyOpen(open) {
      replyOpen = open;
      const status = displayStatus(overview || {});
      root.className = rootClass(status);
      syncInteractionState();
      if (open) {
        replyInput.focus();
      }
    }
    function render(next) {
      overview = next;
      const status = displayStatus(next);
      root.className = rootClass(status);
      renderBubbles(next);
      if (!dragState || !dragState.active) {
        setCharacterPose("standing");
      }
    }
    function cleanText(value) {
      return String(value || "").replace(/\s+/g, " ").trim();
    }
    function cleanDetailText(value) {
      return String(value || "").replace(/\r\n?/g, "\n").replace(/[ \t]+\n/g, "\n").trim();
    }
    function appendText(parent, text) {
      if (text) {
        parent.appendChild(document.createTextNode(text));
      }
    }
    function appendMarkdownInline(parent, text) {
      parent.replaceChildren();
      const source = String(text || "");
      const pattern = new RegExp("(\\*\\*([^*]+)\\*\\*|\\x60([^\\x60]+)\\x60|\\[([^\\]]+)\\]\\(([^)\\s]+)\\))", "g");
      let position = 0;
      let match = pattern.exec(source);
      while (match) {
        appendText(parent, source.slice(position, match.index));
        if (match[2]) {
          const strong = document.createElement("strong");
          appendText(strong, match[2]);
          parent.appendChild(strong);
        } else if (match[3]) {
          const code = document.createElement("code");
          appendText(code, match[3]);
          parent.appendChild(code);
        } else if (match[4]) {
          const link = document.createElement("a");
          const href = String(match[5] || "").trim();
          appendText(link, match[4]);
          if (/^(https?:|mailto:)/i.test(href)) {
            link.href = href;
            link.target = "_blank";
            link.rel = "noreferrer";
          }
          parent.appendChild(link);
        }
        position = match.index + match[0].length;
        match = pattern.exec(source);
      }
      appendText(parent, source.slice(position));
    }
    function renderMarkdownInline(text) {
      const span = document.createElement("span");
      appendMarkdownInline(span, text);
      return span;
    }
    function markdownTableCells(line) {
      return String(line || "").trim().replace(/^\|/, "").replace(/\|$/, "").split("|").map((cell) => cell.trim());
    }
    function isMarkdownTableSeparator(line) {
      const cells = markdownTableCells(line);
      return cells.length > 1 && cells.every((cell) => /^:?-{3,}:?$/.test(cell));
    }
    function isMarkdownTableRow(line) {
      return /^\s*\|.+\|\s*$/.test(String(line || ""));
    }
    function renderMarkdownTable(headerLine, bodyLines) {
      const table = document.createElement("table");
      table.className = "bubble-markdown-table";
      const thead = document.createElement("thead");
      const headRow = document.createElement("tr");
      for (const cell of markdownTableCells(headerLine)) {
        const th = document.createElement("th");
        appendMarkdownInline(th, cell);
        headRow.appendChild(th);
      }
      thead.appendChild(headRow);
      table.appendChild(thead);
      const tbody = document.createElement("tbody");
      for (const line of bodyLines) {
        const row = document.createElement("tr");
        for (const cell of markdownTableCells(line)) {
          const td = document.createElement("td");
          appendMarkdownInline(td, cell);
          row.appendChild(td);
        }
        tbody.appendChild(row);
      }
      table.appendChild(tbody);
      return table;
    }
    function renderMarkdownBlock(text) {
      const root = document.createElement("div");
      root.className = "bubble-markdown";
      const lines = String(text || "").replace(/\r\n?/g, "\n").split("\n");
      let index = 0;
      while (index < lines.length) {
        const line = lines[index];
        if (!line.trim()) {
          index += 1;
          continue;
        }
        if (isMarkdownTableRow(line) && isMarkdownTableSeparator(lines[index + 1] || "")) {
          const bodyLines = [];
          index += 2;
          while (index < lines.length && isMarkdownTableRow(lines[index])) {
            bodyLines.push(lines[index]);
            index += 1;
          }
          root.appendChild(renderMarkdownTable(line, bodyLines));
          continue;
        }
        const unordered = line.match(/^\s*[-+*]\s+(.+)$/);
        const ordered = line.match(/^\s*\d+[.)]\s+(.+)$/);
        if (unordered || ordered) {
          const list = document.createElement(ordered ? "ol" : "ul");
          while (index < lines.length) {
            const itemMatch = ordered
              ? lines[index].match(/^\s*\d+[.)]\s+(.+)$/)
              : lines[index].match(/^\s*[-+*]\s+(.+)$/);
            if (!itemMatch) break;
            const li = document.createElement("li");
            appendMarkdownInline(li, itemMatch[1]);
            list.appendChild(li);
            index += 1;
          }
          root.appendChild(list);
          continue;
        }
        const paragraphLines = [line.trim()];
        index += 1;
        while (index < lines.length && lines[index].trim() && !isMarkdownTableRow(lines[index]) && !/^\s*(?:[-+*]|\d+[.)])\s+/.test(lines[index])) {
          paragraphLines.push(lines[index].trim());
          index += 1;
        }
        const paragraph = document.createElement("p");
        appendMarkdownInline(paragraph, paragraphLines.join(" "));
        root.appendChild(paragraph);
      }
      return root;
    }
    function appendMarkdownBlock(parent, text) {
      parent.replaceChildren(renderMarkdownBlock(text));
    }
    function readHiddenBubbleIds() {
      try {
        const parsed = JSON.parse(localStorage.getItem("nocode.pet.hiddenBubbles") || "[]");
        return Array.isArray(parsed) ? parsed.map((item) => String(item)) : [];
      } catch (_) {
        return [];
      }
    }
    function persistHiddenBubbleIds() {
      try {
        localStorage.setItem("nocode.pet.hiddenBubbles", JSON.stringify(Array.from(hiddenBubbleIds).slice(-20)));
      } catch (_) {}
    }
    function overviewBubbles(next) {
      const items = Array.isArray(next.bubbles) ? next.bubbles : [];
      const normalized = items.map((item, index) => ({
        id: cleanText(item.id) || "bubble-" + index,
        title: cleanText(item.title),
        content: cleanText(item.content),
        detail: cleanDetailText(item.detail) || cleanDetailText(item.content),
        status: cleanStatus(item.status),
        closable: item.closable !== false,
      })).filter((item) => item.title || item.content || item.detail);
      return normalized.slice(0, 3);
    }
    function hideBubbleDetail() {
      if (bubbleDetailTimer) {
        clearTimeout(bubbleDetailTimer);
        bubbleDetailTimer = null;
      }
      bubbleDetail.classList.remove("visible");
      bubbleDetail.setAttribute("aria-hidden", "true");
      syncInteractionState();
    }
    function scheduleHideBubbleDetail() {
      if (bubbleDetailTimer) {
        clearTimeout(bubbleDetailTimer);
      }
      bubbleDetailTimer = setTimeout(hideBubbleDetail, 120);
    }
    function showBubbleDetail(item, card) {
      const detailText = [item.title, item.detail].filter(Boolean).join("\n");
      if (!detailText) {
        hideBubbleDetail();
        return;
      }
      if (bubbleDetailTimer) {
        clearTimeout(bubbleDetailTimer);
        bubbleDetailTimer = null;
      }
      appendMarkdownBlock(bubbleDetail, detailText);
      bubbleDetail.setAttribute("aria-hidden", "false");
      bubbleDetail.style.maxHeight = "";
      const rootRect = root.getBoundingClientRect();
      const cardRect = card.getBoundingClientRect();
      const left = clamp(cardRect.left - rootRect.left, 8, 82);
      const edgeInset = 8;
      const gap = 6;
      const detailHeight = bubbleDetail.offsetHeight;
      const visibleBottom = Math.min(root.clientHeight, window.innerHeight || root.clientHeight) - edgeInset;
      const bubbleRects = Array.from(bubbleStack.querySelectorAll(".bubble"))
        .map((bubble) => bubble.getBoundingClientRect());
      const stackTop = Math.min(cardRect.top, ...bubbleRects.map((rect) => rect.top)) - rootRect.top;
      const stackBottom = Math.max(cardRect.bottom, ...bubbleRects.map((rect) => rect.bottom)) - rootRect.top;
      const belowTop = stackBottom + gap;
      const aboveBottom = stackTop - gap;
      const belowSpace = Math.max(0, visibleBottom - belowTop);
      const aboveSpace = Math.max(0, aboveBottom - edgeInset);
      const placeBelow = belowSpace >= detailHeight || belowSpace >= aboveSpace;
      const availableHeight = placeBelow ? belowSpace : aboveSpace;
      if (availableHeight <= 0) {
        hideBubbleDetail();
        return;
      }
      bubbleDetail.style.maxHeight = Math.max(1, Math.floor(Math.min(detailHeight, availableHeight))) + "px";
      const top = placeBelow
        ? belowTop
        : aboveBottom - bubbleDetail.offsetHeight;
      bubbleDetail.style.left = left + "px";
      bubbleDetail.style.top = top + "px";
      bubbleDetail.classList.add("visible");
      syncInteractionState();
      traceInteraction("bubble-detail-open", { id: item.id, detailLength: detailText.length });
    }
    function renderBubbles(next) {
      const allItems = overviewBubbles(next);
      const signature = JSON.stringify(allItems.map((item) => [item.id, item.title, item.content, item.detail, item.status]));
      if (signature !== lastBubbleSignature) {
        const currentIDs = new Set(allItems.map((item) => item.id));
        for (const id of Array.from(hiddenBubbleIds)) {
          if (!currentIDs.has(id)) {
            hiddenBubbleIds.delete(id);
          }
        }
        persistHiddenBubbleIds();
        lastBubbleSignature = signature;
      }
      const items = allItems.filter((item) => !hiddenBubbleIds.has(item.id));
      bubbleStack.innerHTML = "";
      bubbleStack.classList.toggle("collapsed", items.length === 0);
      if (items.length === 0) {
        hideBubbleDetail();
      }
      for (const item of items) {
        const card = document.createElement("article");
        card.className = "bubble " + item.status + (item.closable ? " has-close" : "");
        if (item.closable) {
          const close = document.createElement("button");
          close.className = "bubble-close";
          close.type = "button";
          close.setAttribute("aria-label", "关闭提醒");
          close.textContent = "×";
          close.addEventListener("pointerenter", hideBubbleDetail);
          close.addEventListener("mouseenter", hideBubbleDetail);
          close.addEventListener("mouseover", (event) => {
            event.stopPropagation();
            hideBubbleDetail();
          });
          close.addEventListener("click", (event) => {
            event.stopPropagation();
            hiddenBubbleIds.add(item.id);
            persistHiddenBubbleIds();
            hideBubbleDetail();
            renderBubbles(overview || {});
          });
          card.appendChild(close);
        }
        const title = document.createElement("strong");
        title.className = "bubble-title bubble-markdown";
        appendMarkdownInline(title, item.title);
        const content = document.createElement("p");
        content.className = "bubble-content bubble-markdown";
        appendMarkdownInline(content, item.content);
        const status = document.createElement("span");
        status.className = "bubble-status";
        status.setAttribute("aria-hidden", "true");
        card.append(title, content, status);
        const openDetail = () => showBubbleDetail(item, card);
        card.addEventListener("pointerenter", openDetail);
        card.addEventListener("mouseenter", openDetail);
        card.addEventListener("mouseover", openDetail);
        card.addEventListener("pointerleave", scheduleHideBubbleDetail);
        card.addEventListener("mouseleave", scheduleHideBubbleDetail);
        card.addEventListener("focusin", openDetail);
        card.addEventListener("focusout", scheduleHideBubbleDetail);
        card.addEventListener("click", (event) => {
          event.preventDefault();
          if (suppressNextClick) {
            suppressNextClick = false;
            return;
          }
          openMain();
        });
        bubbleStack.appendChild(card);
      }
      syncInteractionState();
    }
    function characterSrc() {
      const candidate = String((overview && overview.assistantAppearance) || "").trim();
      const appearance = allowedAssistantAppearances.has(candidate) ? candidate : defaultAssistantAppearance;
      return serverURL + assistantPortraitRoot + appearance + ".png";
    }
    function defaultCharacterSrc() {
      return serverURL + defaultAssistantPortraitPath;
    }
    function setCharacterPose(pose) {
      currentPose = pose;
      const stateSrc = characterSrc();
      const fallbackSrc = defaultCharacterSrc();
      petImage.style.transform = "";
      petImage.onerror = () => {
        characterAlphaBounds = null;
        syncInteractionState();
        if (!petImage.src.endsWith(defaultAssistantPortraitPath)) {
          petImage.src = fallbackSrc;
        }
      };
      if (petImage.src === stateSrc && petImage.complete && petImage.naturalWidth > 0) {
        if (!characterAlphaBounds) updateCharacterAlphaBounds();
        return;
      }
      characterAlphaBounds = null;
      syncInteractionState();
      petImage.src = stateSrc;
    }
    async function refresh() {
      try {
        const response = await fetch(serverURL + "/api/desktop-pet/overview");
        if (!response.ok) throw new Error("读取桌宠状态失败");
        const payload = await response.json();
        render(payload.overview || {});
      } catch (error) {
        render({ status: "error", headline: "无法连接 nocode", summary: "请确认主程序已经启动。", assistantName: "助理" });
      }
    }
    function startPolling() {
      if (refreshTimer) return;
      refreshTimer = setInterval(refresh, 10000);
    }
    function stopPolling() {
      if (!refreshTimer) return;
      clearInterval(refreshTimer);
      refreshTimer = null;
    }
    function connectEvents() {
      if (!window.EventSource || eventSource) {
        startPolling();
        return;
      }
      try {
        eventSource = new EventSource(serverURL + "/api/desktop-pet/events");
      } catch (error) {
        traceInteraction("events-connect-error", { message: String(error) });
        startPolling();
        return;
      }
      eventSource.addEventListener("desktop_pet.updated", (event) => {
        stopPolling();
        try {
          const payload = JSON.parse(event.data || "{}");
          if (payload.overview) {
            render(payload.overview);
          }
        } catch (error) {
          traceInteraction("events-parse-error", { message: String(error) });
        }
      });
      eventSource.onerror = () => {
        traceInteraction("events-error", {});
        if (eventSource) {
          eventSource.close();
          eventSource = null;
        }
        startPolling();
        clearTimeout(reconnectTimer);
        reconnectTimer = setTimeout(connectEvents, 3000);
      };
    }
    async function openMain() {
      const target = (overview && overview.openURL) || serverURL;
      try {
        await callPet("OpenMain", target);
      } catch (_) {
        window.open(target, "_blank");
      }
    }
    async function closeDesktopPet() {
      try {
        await callPet("Close");
      } catch (_) {
        window.close();
      }
    }
    function hidePetContextMenu() {
      petContextMenu.classList.remove("visible");
      petContextMenu.setAttribute("aria-hidden", "true");
      syncInteractionState();
    }
    function showPetContextMenu(event) {
      event.preventDefault();
      const rootRect = root.getBoundingClientRect();
      const menuWidth = 156;
      const menuHeight = 42;
      const x = clamp(event.clientX - rootRect.left, 4, rootRect.width - menuWidth - 4);
      const y = clamp(event.clientY - rootRect.top, 4, rootRect.height - menuHeight - 4);
      petContextMenu.style.left = Math.round(x) + "px";
      petContextMenu.style.top = Math.round(y) + "px";
      petContextMenu.classList.add("visible");
      petContextMenu.setAttribute("aria-hidden", "false");
      syncInteractionState();
      traceInteraction("right-click-menu-open", {});
    }
    async function sendReply() {
      const text = cleanText(replyInput.value);
      if (!text) {
        replyInput.focus();
        return;
      }
      replyPending = true;
      replyPendingBubbleSignature = bubbleIDSignature(overview || {});
      root.className = rootClass("working");
      replySend.disabled = true;
      replyInput.disabled = true;
      try {
        await callPet("Reply", text);
        traceInteraction("reply-sent", { length: text.length });
        replyInput.value = "";
        resizeReplyInput();
        replyInput.placeholder = "发给助理";
        setReplyOpen(false);
        await refresh();
      } catch (error) {
        replyPending = false;
        root.className = rootClass(displayStatus(overview || {}));
        traceInteraction("reply-error", { message: String(error) });
        replyInput.placeholder = "发送失败，请重试";
      } finally {
        replySend.disabled = false;
        replyInput.disabled = false;
        if (replyOpen) {
          replyInput.focus();
        }
      }
    }
    function traceInteraction(event, data) {
      let payload = "{}";
      try {
        payload = JSON.stringify(data || {});
      } catch (_) {}
      void callPet("TraceInteraction", event, payload).catch(() => {});
    }
    async function readWindowPosition() {
      try {
        const position = await callPet("WindowPosition");
        return { x: Math.round(position.x || 0), y: Math.round(position.y || 0) };
      } catch (error) {
        if (window.wails && window.wails.Window && window.wails.Window.Position) {
          const position = await window.wails.Window.Position();
          return { x: Math.round(position.x || 0), y: Math.round(position.y || 0) };
        }
        throw error;
      }
    }
    function moveWindowTo(x, y) {
      const nextX = Math.round(x);
      const nextY = Math.round(y);
      void callPet("MoveWindowTo", nextX, nextY).then(() => {
        return readWindowPosition().then((position) => {
          traceInteraction("move-window-confirmed", {
            requestedX: nextX,
            requestedY: nextY,
            x: position.x,
            y: position.y,
          });
        });
      }).catch((error) => {
        traceInteraction("move-window-service-error", { message: String(error) });
      });
    }
    function finishDrag() {
      if (!dragState) return;
      suppressNextClick = dragState.moved;
      traceInteraction("drag-end", {
        input: dragState.input,
        moved: dragState.moved,
        totalX: dragState.totalX,
        totalY: dragState.totalY,
      });
      void callPet("EndWindowDrag").catch(() => {});
      if (dragState.input === "pointer") {
        try {
          dragState.handle.releasePointerCapture(dragState.pointerId);
        } catch (_) {}
      }
      dragState = null;
      root.classList.remove("dragging");
      root.className = rootClass(overview ? overview.status : "idle");
      if (currentPose !== "standing") {
        setCharacterPose("standing");
      }
    }
    function startDrag(event, handle, input) {
      if (dragState && dragState.active) return;
      if (event.button === 2) {
        return;
      }
      if (event.button !== 0) return;
      if (event.target && event.target.closest && event.target.closest(".bubble-close, .reply-form")) return;
      hidePetContextMenu();
      event.preventDefault();
      tracedFirstMove = false;
      dragState = {
        active: true,
        input,
        pointerId: event.pointerId,
        handle,
        startX: event.screenX,
        startY: event.screenY,
        lastX: event.screenX,
        lastY: event.screenY,
        totalX: 0,
        totalY: 0,
        windowX: 0,
        windowY: 0,
        ready: false,
        moved: false,
      };
      root.classList.add("dragging");
      if (input === "pointer") {
        try {
          handle.setPointerCapture(event.pointerId);
        } catch (_) {}
      }
      traceInteraction("drag-start", { input, screenX: event.screenX, screenY: event.screenY });
      void callPet("BeginWindowDrag", Math.round(event.screenX), Math.round(event.screenY)).catch((error) => {
        traceInteraction("backend-drag-start-error", { message: String(error) });
      });
      readWindowPosition().then((position) => {
        if (!dragState) return;
        dragState.windowX = position.x;
        dragState.windowY = position.y;
        dragState.ready = true;
        traceInteraction("drag-position-ready", position);
        if (dragState.moved) {
          moveWindowTo(dragState.windowX + dragState.totalX, dragState.windowY + dragState.totalY);
        }
      }).catch((error) => {
        traceInteraction("drag-position-error", { message: String(error) });
      });
    }
    function continueDrag(event) {
      if (!dragState || !dragState.active) return;
      if (dragState.input === "pointer" && event.type.indexOf("pointer") === 0 && event.pointerId !== dragState.pointerId) return;
      event.preventDefault();
      let deltaX = Math.round(event.screenX - dragState.lastX);
      let deltaY = Math.round(event.screenY - dragState.lastY);
      if (deltaX === 0 && Math.round(event.movementX || 0) !== 0) {
        deltaX = Math.round(event.movementX);
      }
      if (deltaY === 0 && Math.round(event.movementY || 0) !== 0) {
        deltaY = Math.round(event.movementY);
      }
      if (deltaX === 0 && deltaY === 0) return;
      dragState.lastX = event.screenX;
      dragState.lastY = event.screenY;
      dragState.totalX += deltaX;
      dragState.totalY += deltaY;
      if (Math.abs(dragState.totalX) + Math.abs(dragState.totalY) > 3) {
        dragState.moved = true;
      }
      if (!dragState.moved) return;
      if (!tracedFirstMove) {
        tracedFirstMove = true;
        traceInteraction("drag-first-move", {
          deltaX,
          deltaY,
          totalX: dragState.totalX,
          totalY: dragState.totalY,
          input: dragState.input,
          ready: dragState.ready,
        });
      }
      if (dragState.ready) {
        moveWindowTo(dragState.windowX + dragState.totalX, dragState.windowY + dragState.totalY);
      }
    }
    petImage.addEventListener("load", updateCharacterAlphaBounds);
    pet.addEventListener("pointerdown", (event) => startDrag(event, pet, "pointer"));
    bubbleStack.addEventListener("pointerdown", (event) => startDrag(event, bubbleStack, "pointer"));
    pet.addEventListener("mousedown", (event) => startDrag(event, pet, "mouse"));
    bubbleStack.addEventListener("mousedown", (event) => startDrag(event, bubbleStack, "mouse"));
    window.addEventListener("pointermove", continueDrag);
    window.addEventListener("mousemove", continueDrag);
    window.addEventListener("pointerup", finishDrag);
    window.addEventListener("mouseup", finishDrag);
    window.addEventListener("pointercancel", finishDrag);
    window.addEventListener("blur", () => {
      hidePetContextMenu();
      if (!dragState) return;
      traceInteraction("drag-blur", { moved: dragState.moved, totalX: dragState.totalX, totalY: dragState.totalY });
      void callPet("EndWindowDrag").catch(() => {});
      dragState = null;
      root.classList.remove("dragging");
      root.className = rootClass(overview ? overview.status : "idle");
      setCharacterPose("standing");
    });
    pet.addEventListener("click", (event) => {
      event.preventDefault();
      if (suppressNextClick) {
        suppressNextClick = false;
        return;
      }
      traceInteraction("left-click-reply-open", {});
      setReplyOpen(true);
    });
    pet.addEventListener("wheel", (event) => {
      event.preventDefault();
      adjustPetScale(event.deltaY < 0 ? .06 : -.06);
    }, { passive: false });
    pet.addEventListener("contextmenu", (event) => {
      showPetContextMenu(event);
    });
    window.addEventListener("contextmenu", (event) => {
      event.preventDefault();
      if (!event.target || !event.target.closest || !event.target.closest(".pet, .pet-context-menu")) {
        hidePetContextMenu();
      }
    });
    window.addEventListener("pointerdown", (event) => {
      if (event.target && event.target.closest && event.target.closest(".pet-context-menu")) return;
      if (event.button === 2) return;
      hidePetContextMenu();
    });
    window.addEventListener("keydown", (event) => {
      if (event.key === "Escape") {
        hidePetContextMenu();
      }
    });
    petContextClose.addEventListener("click", (event) => {
      event.preventDefault();
      event.stopPropagation();
      traceInteraction("right-click-close", {});
      hidePetContextMenu();
      void closeDesktopPet();
    });
    replyForm.addEventListener("submit", (event) => {
      event.preventDefault();
      void sendReply();
    });
    replyClose.addEventListener("click", (event) => {
      event.preventDefault();
      event.stopPropagation();
      traceInteraction("reply-closed", {});
      setReplyOpen(false);
      replyClose.blur();
      replyInput.blur();
    });
    bubbleDetail.addEventListener("pointerenter", () => {
      if (bubbleDetailTimer) {
        clearTimeout(bubbleDetailTimer);
        bubbleDetailTimer = null;
      }
    });
    bubbleDetail.addEventListener("mouseenter", () => {
      if (bubbleDetailTimer) {
        clearTimeout(bubbleDetailTimer);
        bubbleDetailTimer = null;
      }
    });
    bubbleDetail.addEventListener("pointerleave", scheduleHideBubbleDetail);
    bubbleDetail.addEventListener("mouseleave", scheduleHideBubbleDetail);
    replyInput.addEventListener("keydown", (event) => {
      if (event.key === "Escape") {
        event.preventDefault();
        setReplyOpen(false);
        return;
      }
      const composing = event.isComposing || replyInputComposing || event.keyCode === 229;
      if (event.key === "Enter" && !event.shiftKey && !composing) {
        event.preventDefault();
        void sendReply();
      }
    });
    replyInput.addEventListener("compositionstart", () => {
      if (replyCompositionEndTimer) {
        clearTimeout(replyCompositionEndTimer);
        replyCompositionEndTimer = null;
      }
      replyInputComposing = true;
    });
    replyInput.addEventListener("compositionend", () => {
      replyCompositionEndTimer = setTimeout(() => {
        replyInputComposing = false;
        replyCompositionEndTimer = null;
      }, 0);
    });
    replyInput.addEventListener("input", () => {
      resizeReplyInput();
      syncInteractionState();
    });
    whenWailsReady(() => {
      traceInteraction("pet-boot", {
        byID: Boolean(window.wails && window.wails.Call && window.wails.Call.ByID),
        byName: Boolean(window.wails && window.wails.Call && window.wails.Call.ByName),
        nativeInvoke: Boolean(window._wails && window._wails.invoke),
        width: window.innerWidth,
        height: window.innerHeight,
      });
      readWindowPosition().then((position) => {
        traceInteraction("pet-boot-position", position);
      }).catch((error) => {
        traceInteraction("pet-boot-position-error", { message: String(error) });
      });
      syncInteractionState();
    });
    applyPetScale(readPetScale());
    refresh();
    connectEvents();
  </script>
</body>
</html>`
