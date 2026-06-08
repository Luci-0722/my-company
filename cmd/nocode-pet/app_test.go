package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakePetWindow struct {
	x int
	y int
}

func (w *fakePetWindow) Position() (int, int) {
	return w.x, w.y
}

func (w *fakePetWindow) SetPosition(x int, y int) {
	w.x = x
	w.y = y
}

func TestPetHTMLUsesOfficeCharacterAssets(t *testing.T) {
	html := petHTML("http://127.0.0.1:8765")
	if !strings.Contains(html, "/assets/office-sprites/character-") {
		t.Fatal("桌宠应使用前端办公室角色贴图")
	}
	if strings.Contains(html, "/assets/desktop-pet/") {
		t.Fatal("桌宠运行时不应使用独立桌宠角色贴图")
	}
}

func TestPetHTMLRendersCharacterAndBubblesWithoutPanel(t *testing.T) {
	html := petHTML("http://127.0.0.1:8765")
	for _, forbidden := range []string{`id="reply"`, `id="send"`, `class="pet-label"`, `id="closePet"`} {
		if strings.Contains(html, forbidden) {
			t.Fatalf("桌宠不应恢复输入框或旧界面元素 %s", forbidden)
		}
	}
	if strings.Contains(html, `<button class="pet"`) {
		t.Fatal("桌宠人物不应用 button 承载，避免按钮原生白底和焦点边框")
	}
	if !strings.Contains(html, `id="petImage"`) {
		t.Fatal("桌宠页面应保留人物图片")
	}
	for _, required := range []string{`id="bubbleStack"`, `overviewBubbles`, `headline`, `summary`, `slice(0, 3)`} {
		if !strings.Contains(html, required) {
			t.Fatalf("桌宠缺少气泡展示能力：%s", required)
		}
	}
	if strings.Contains(html, `id="bubbleToggle"`) || strings.Contains(html, `class="bubble-toggle"`) {
		t.Fatal("桌宠不应显示额外的圆形箭头按钮")
	}
	if !strings.Contains(html, `/wails/runtime.js`) {
		t.Fatal("桌宠页面应显式加载 Wails runtime")
	}
	if !strings.Contains(html, `main.PetApp.Close`) {
		t.Fatal("桌宠应保留关闭能力")
	}
	if !strings.Contains(html, "contextmenu") {
		t.Fatal("桌宠应支持右键关闭")
	}
}

func TestPetHTMLSupportsMouseInteractionAndWalking(t *testing.T) {
	html := petHTML("http://127.0.0.1:8765")
	for _, required := range []string{
		`pointerdown`,
		`pointermove`,
		`pointerup`,
		`mousedown`,
		`mousemove`,
		`mouseup`,
		`setPointerCapture`,
		`wails.Call.ByID`,
		`wails.Call.ByName`,
		`petMethodIDs`,
		`0x4E500004`,
		`0x4E500005`,
		`main.PetApp.WindowPosition`,
		`main.PetApp.MoveWindowTo`,
		`move-window-confirmed`,
		`--wails-draggable: no-drag`,
		`walking-e`,
		`walking-w`,
		`walking-n`,
		`walking-s`,
	} {
		if !strings.Contains(html, required) {
			t.Fatalf("桌宠缺少鼠标互动或方向行走能力：%s", required)
		}
	}
	if strings.Contains(html, `pet.onclick = openMain`) {
		t.Fatal("桌宠不能用简单 onclick 打开主界面，否则会和拖拽冲突")
	}
	if strings.Contains(html, `wails.Call.PetApp.MoveBy`) {
		t.Fatal("桌宠移动应使用 MoveWindowTo 自定义窗口移动，不应再调用 MoveBy")
	}
	if strings.Contains(html, `--wails-draggable: drag`) || strings.Contains(html, `wails:drag`) {
		t.Fatal("桌宠不应再启用 Wails 原生拖拽，避免 runtime 抢占自定义窗口移动事件")
	}
}

func TestPetHTMLHandlesClicksWithoutBrowserDefaults(t *testing.T) {
	html := petHTML("http://127.0.0.1:8765")
	for _, required := range []string{
		`main.PetApp.OpenMain`,
		`main.PetApp.TraceInteraction`,
		`event.button === 2`,
		`closeDesktopPet();`,
		`pet.addEventListener("click"`,
		`suppressNextClick`,
		`role="button"`,
		`.pet:focus`,
		`outline: none`,
		`appearance: none`,
	} {
		if !strings.Contains(html, required) {
			t.Fatalf("桌宠缺少点击交互或焦点线处理：%s", required)
		}
	}
}

func TestPetWindowSizedForBubblesAndCharacter(t *testing.T) {
	options := petWindowOptions(10, 20, "http://127.0.0.1:8765")
	if options.Width < 480 || options.Height < 280 {
		t.Fatalf("桌宠窗口尺寸不足以展示气泡和人物：%dx%d", options.Width, options.Height)
	}
	if options.Width > 520 || options.Height > 320 {
		t.Fatalf("桌宠窗口不应占据过高的透明鼠标区域：%d", options.Height)
	}
	if options.BackgroundColour.Alpha != 0 {
		t.Fatal("桌宠窗口背景应保持透明")
	}
}

func TestPetAppMoveWindowToUsesBoundWindow(t *testing.T) {
	app := NewPetApp("http://127.0.0.1:8765")
	app.tracePath = ""
	window := &fakePetWindow{x: 100, y: 200}
	app.BindWindow(window)

	position := app.WindowPosition()
	if position["x"] != 100 || position["y"] != 200 {
		t.Fatalf("窗口初始位置不正确：got (%d,%d)", position["x"], position["y"])
	}

	app.MoveWindowTo(132, 215)
	if window.x != 132 || window.y != 215 {
		t.Fatalf("窗口移动位置不正确：got (%d,%d)", window.x, window.y)
	}
}

func TestPetAppMoveWindowToTracesAppliedPosition(t *testing.T) {
	app := NewPetApp("http://127.0.0.1:8765")
	app.tracePath = filepath.Join(t.TempDir(), "desktop-pet-interaction.log")
	window := &fakePetWindow{x: 100, y: 200}
	app.BindWindow(window)

	app.MoveWindowTo(132, 215)

	content, err := os.ReadFile(app.tracePath)
	if err != nil {
		t.Fatalf("读取桌宠移动日志失败：%v", err)
	}
	logText := string(content)
	for _, required := range []string{`move-window-applied`, `"fromX":100`, `"fromY":200`, `"toX":132`, `"toY":215`, `"afterX":132`, `"afterY":215`} {
		if !strings.Contains(logText, required) {
			t.Fatalf("桌宠移动日志缺少 %s，日志：%s", required, logText)
		}
	}
}
