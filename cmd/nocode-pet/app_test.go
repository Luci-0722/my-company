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

func TestPetHTMLHasCloseControl(t *testing.T) {
	html := petHTML("http://127.0.0.1:8765")
	if !strings.Contains(html, `id="closePet"`) {
		t.Fatal("桌宠页面应提供关闭按钮")
	}
	if !strings.Contains(html, "wails.Call.PetApp.Close") {
		t.Fatal("关闭按钮应调用桌宠 Go service 退出进程")
	}
}
