package main

import (
	"strings"
	"testing"
)

type fakePetWindow struct {
	x int
	y int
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

func TestPetHTMLRendersOnlyCharacter(t *testing.T) {
	html := petHTML("http://127.0.0.1:8765")
	for _, forbidden := range []string{`class="bubble"`, `id="reply"`, `id="send"`, `class="pet-label"`, `id="closePet"`} {
		if strings.Contains(html, forbidden) {
			t.Fatalf("单人物桌宠不应包含界面元素 %s", forbidden)
		}
	}
	if !strings.Contains(html, `id="petImage"`) {
		t.Fatal("桌宠页面应保留人物图片")
	}
	if !strings.Contains(html, "wails.Call.PetApp.Close") {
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
		`wails.Call.PetApp.MoveBy`,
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
}

func TestPetHTMLHandlesClicksWithoutBrowserDefaults(t *testing.T) {
	html := petHTML("http://127.0.0.1:8765")
	for _, required := range []string{
		`wails.Call.PetApp.OpenMain`,
		`event.button === 2`,
		`closeDesktopPet();`,
		`.pet:focus`,
		`outline: none`,
	} {
		if !strings.Contains(html, required) {
			t.Fatalf("桌宠缺少点击交互或焦点线处理：%s", required)
		}
	}
}

func TestPetAppMoveByUsesBoundWindow(t *testing.T) {
	app := NewPetApp("http://127.0.0.1:8765")
	window := &fakePetWindow{}
	app.BindWindow(window, 100, 200)

	app.MoveBy(12, -8)
	if window.x != 112 || window.y != 192 {
		t.Fatalf("第一次移动位置不正确：got (%d,%d)", window.x, window.y)
	}

	app.MoveBy(-5, 3)
	if window.x != 107 || window.y != 195 {
		t.Fatalf("第二次移动位置不正确：got (%d,%d)", window.x, window.y)
	}
}
