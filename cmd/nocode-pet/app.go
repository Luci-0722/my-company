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
      --wails-draggable: drag;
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
      background: transparent !important;
      cursor: pointer;
      --wails-draggable: no-drag;
      animation: idle 2.4s ease-in-out infinite;
    }
    .pet img {
      display: block;
      width: 220px;
      height: 260px;
      object-fit: contain;
      image-rendering: pixelated;
      filter: drop-shadow(0 9px 0 rgba(28, 49, 104, .22));
    }
    .thinking .pet::before,
    .working .pet::before {
      position: absolute;
      right: 16px;
      top: 18px;
      padding: 5px 9px;
      border-radius: 999px;
      color: #27303c;
      background: rgba(255,255,255,.96);
      box-shadow: 0 5px 13px rgba(16, 20, 28, .15);
      font-size: 17px;
      font-weight: 950;
      line-height: 1;
    }
    .thinking .pet::before {
      content: "...";
    }
    .working .pet::before {
      content: ">";
    }
    @keyframes idle {
      0%, 100% { transform: translateY(0); }
      50% { transform: translateY(-6px); }
    }
  </style>
</head>
<body>
  <main id="root" class="pet-root idle">
    <button class="pet" id="pet" type="button" aria-label="打开董事长办公室" title="左键打开，右键关闭">
      <img id="petImage" alt="" />
    </button>
  </main>
  <script>
    const serverURL = "{{SERVER_URL}}";
    const root = document.getElementById("root");
    const petImage = document.getElementById("petImage");
    const pet = document.getElementById("pet");
    let overview = null;

    function cleanStatus(value) {
      return ["idle", "attention", "thinking", "working", "error"].includes(value) ? value : "idle";
    }
    function render(next) {
      overview = next;
      const status = cleanStatus(next.status);
      root.className = "pet-root " + status;
      setPetImage(next.assistantAppearance || "assistant-01", status);
    }
    function setPetImage(appearance, status) {
      const safeAppearance = String(appearance || "style-01").replace(/[^a-zA-Z0-9_-]/g, "") || "style-01";
      const officeAppearance = /^style-0[1-8]$/.test(safeAppearance) ? safeAppearance : "style-01";
      const fallbackSrc = serverURL + "/assets/office-sprites/character-style-01-standing.png";
      const stateSrc = serverURL + "/assets/office-sprites/character-" + officeAppearance + "-standing.png";
      petImage.onerror = () => {
        if (petImage.src !== fallbackSrc) {
          petImage.src = fallbackSrc;
        }
      };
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
    function openMain() {
      const target = (overview && overview.openURL) || serverURL;
      window.open(target, "_blank");
    }
    async function closeDesktopPet() {
      try {
        await wails.Call.PetApp.Close();
      } catch (_) {
        window.close();
      }
    }
    pet.onclick = openMain;
    pet.addEventListener("contextmenu", (event) => {
      event.preventDefault();
      closeDesktopPet();
    });
    refresh();
    setInterval(refresh, 5000);
  </script>
</body>
</html>`
