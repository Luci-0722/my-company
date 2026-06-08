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
