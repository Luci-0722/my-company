package main

import (
	"strings"
	"testing"
)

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
	if strings.Contains(html, `<button`) {
		t.Fatal("桌宠人物不应用 button 承载，避免按钮原生白底和焦点边框")
	}
	if !strings.Contains(html, `id="petImage"`) {
		t.Fatal("桌宠页面应保留人物图片")
	}
	if !strings.Contains(html, `/wails/runtime.js`) {
		t.Fatal("桌宠页面应显式加载 Wails runtime")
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
		`mousedown`,
		`mousemove`,
		`mouseup`,
		`wails.Window.Position`,
		`wails.Window.SetPosition`,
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
		t.Fatal("桌宠移动应使用 Wails 原生窗口拖拽，不应再调用 MoveBy")
	}
}

func TestPetHTMLHandlesClicksWithoutBrowserDefaults(t *testing.T) {
	html := petHTML("http://127.0.0.1:8765")
	for _, required := range []string{
		`wails.Call.PetApp.OpenMain`,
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
