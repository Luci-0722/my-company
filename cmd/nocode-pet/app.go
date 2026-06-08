package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

type PetApp struct {
	serverURL string
	client    *http.Client
}

type petOverviewEnvelope struct {
	Overview PetOverview `json:"overview"`
}

type PetOverview struct {
	AssistantGenerated  bool   `json:"assistantGenerated"`
	AssistantName       string `json:"assistantName"`
	AssistantTitle      string `json:"assistantTitle"`
	AssistantAppearance string `json:"assistantAppearance"`
	ConversationID      string `json:"conversationId"`
	Status              string `json:"status"`
	Headline            string `json:"headline"`
	Summary             string `json:"summary"`
	UnreadCount         int    `json:"unreadCount"`
	OpenURL             string `json:"openURL"`
}

func NewPetApp(serverURL string) *PetApp {
	return &PetApp{
		serverURL: strings.TrimRight(serverURL, "/"),
		client:    &http.Client{Timeout: 10 * time.Second},
	}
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

func (a *PetApp) OpenMain(openURL string) {
	target := strings.TrimSpace(openURL)
	if target == "" {
		target = a.serverURL
	}
	_ = application.Get().Browser.OpenURL(target)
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
      width: 220px;
      height: 260px;
      background: transparent !important;
    }
    .pet {
      position: absolute;
      inset: 0;
      width: 220px;
      height: 260px;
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
      width: 220px;
      height: 260px;
      object-fit: contain;
      image-rendering: pixelated;
      pointer-events: none;
      filter: drop-shadow(0 9px 0 rgba(28, 49, 104, .22));
    }
    @keyframes idle {
      0%, 100% { transform: translateY(0); }
      50% { transform: translateY(-6px); }
    }
  </style>
</head>
<body>
  <main id="root" class="pet-root idle">
    <div class="pet" id="pet" role="button" aria-label="打开董事长办公室" title="左键打开，右键关闭">
      <img id="petImage" alt="" />
    </div>
  </main>
  <script>
    const serverURL = "{{SERVER_URL}}";
    const root = document.getElementById("root");
    const petImage = document.getElementById("petImage");
    const pet = document.getElementById("pet");
    let overview = null;
    let currentAppearance = "style-01";
    let currentPose = "standing";
    let dragState = null;
    let suppressNextClick = false;
    const walkingPoses = {
      e: "walking-e",
      w: "walking-w",
      n: "walking-n",
      s: "walking-s",
    };

    function cleanStatus(value) {
      return ["idle", "attention", "thinking", "working", "error"].includes(value) ? value : "idle";
    }
    function render(next) {
      overview = next;
      const status = cleanStatus(next.status);
      root.className = "pet-root " + status + (dragState && dragState.active ? " dragging" : "");
      currentAppearance = resolveOfficeAppearance(next.assistantAppearance || "style-01");
      if (!dragState || !dragState.active) {
        setCharacterPose("standing");
      }
    }
    function resolveOfficeAppearance(appearance) {
      const safeAppearance = String(appearance || "style-01").replace(/[^a-zA-Z0-9_-]/g, "") || "style-01";
      return /^style-0[1-8]$/.test(safeAppearance) ? safeAppearance : "style-01";
    }
    function characterSrc(appearance, pose) {
      return serverURL + "/assets/office-sprites/character-" + appearance + "-" + pose + ".png";
    }
    function setCharacterPose(pose) {
      currentPose = pose;
      const fallbackSrc = serverURL + "/assets/office-sprites/character-style-01-standing.png";
      const stateSrc = characterSrc(currentAppearance, pose);
      petImage.onerror = () => {
        if (petImage.src !== fallbackSrc) {
          petImage.src = fallbackSrc;
        }
      };
      petImage.src = stateSrc;
    }
    function directionFromDelta(deltaX, deltaY) {
      if (Math.abs(deltaX) >= Math.abs(deltaY)) {
        return deltaX >= 0 ? "e" : "w";
      }
      return deltaY >= 0 ? "s" : "n";
    }
    function setWalkingPose(deltaX, deltaY) {
      const direction = directionFromDelta(deltaX, deltaY);
      setCharacterPose(walkingPoses[direction] || "walking-s");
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
    async function openMain() {
      const target = (overview && overview.openURL) || serverURL;
      try {
        await wails.Call.PetApp.OpenMain(target);
      } catch (_) {
        window.open(target, "_blank");
      }
    }
    async function closeDesktopPet() {
      try {
        await wails.Call.PetApp.Close();
      } catch (_) {
        window.close();
      }
    }
    async function readWindowPosition() {
      if (!window.wails || !wails.Window || !wails.Window.Position) {
        throw new Error("窗口运行时未就绪");
      }
      const position = await wails.Window.Position();
      return { x: Math.round(position.x || 0), y: Math.round(position.y || 0) };
    }
    function moveWindowTo(x, y) {
      if (!window.wails || !wails.Window || !wails.Window.SetPosition) return;
      void wails.Window.SetPosition(Math.round(x), Math.round(y)).catch(() => {});
    }
    function finishDrag() {
      if (!dragState) return;
      suppressNextClick = dragState.moved;
      dragState = null;
      root.classList.remove("dragging");
      if (currentPose !== "standing") {
        setCharacterPose("standing");
      }
    }
    pet.addEventListener("mousedown", (event) => {
      if (event.button === 2) {
        event.preventDefault();
        closeDesktopPet();
        return;
      }
      if (event.button !== 0) return;
      event.preventDefault();
      dragState = {
        active: true,
        startX: event.screenX,
        startY: event.screenY,
        lastX: event.screenX,
        lastY: event.screenY,
        windowX: 0,
        windowY: 0,
        ready: false,
        moved: false,
      };
      root.classList.add("dragging");
      readWindowPosition().then((position) => {
        if (!dragState) return;
        dragState.windowX = position.x;
        dragState.windowY = position.y;
        dragState.ready = true;
      }).catch(() => {});
    });
    window.addEventListener("mousemove", (event) => {
      if (!dragState || !dragState.active) return;
      const deltaX = Math.round(event.screenX - dragState.lastX);
      const deltaY = Math.round(event.screenY - dragState.lastY);
      const totalX = event.screenX - dragState.startX;
      const totalY = event.screenY - dragState.startY;
      if (deltaX === 0 && deltaY === 0) return;
      dragState.lastX = event.screenX;
      dragState.lastY = event.screenY;
      if (Math.abs(totalX) + Math.abs(totalY) > 3) {
        dragState.moved = true;
      }
      if (!dragState.moved) return;
      setWalkingPose(totalX, totalY);
      if (dragState.ready) {
        moveWindowTo(dragState.windowX + totalX, dragState.windowY + totalY);
      }
    });
    window.addEventListener("mouseup", finishDrag);
    window.addEventListener("blur", () => {
      if (!dragState) return;
      dragState = null;
      root.classList.remove("dragging");
      setCharacterPose("standing");
    });
    pet.addEventListener("click", (event) => {
      event.preventDefault();
      if (suppressNextClick) {
        suppressNextClick = false;
        return;
      }
      openMain();
    });
    pet.addEventListener("contextmenu", (event) => {
      event.preventDefault();
      closeDesktopPet();
    });
    refresh();
    setInterval(refresh, 5000);
  </script>
</body>
</html>`
