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
      background: transparent;
      user-select: none;
    }
    body {
      --wails-draggable: drag;
    }
    .pet-root {
      position: relative;
      width: 520px;
      height: 330px;
    }
    .bubble {
      position: absolute;
      left: 8px;
      top: 8px;
      width: 438px;
      min-height: 154px;
      padding: 18px 24px 20px;
      border: 1px solid rgba(20, 25, 34, .12);
      border-radius: 28px;
      background: rgba(255, 255, 255, .96);
      box-shadow: 0 16px 36px rgba(22, 27, 38, .22), 0 2px 0 rgba(255, 255, 255, .8) inset;
      color: #20242d;
      box-sizing: border-box;
    }
    .bubble.hidden {
      display: none;
    }
    .headline {
      display: block;
      margin-right: 38px;
      font-size: 22px;
      line-height: 1.18;
      font-weight: 900;
      letter-spacing: 0;
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
    }
    .summary {
      margin: 7px 0 12px;
      max-height: 54px;
      overflow: hidden;
      color: #222733;
      font-size: 18px;
      line-height: 1.38;
      font-weight: 750;
    }
    .divider {
      height: 1px;
      background: #e9eaec;
      margin: 8px 0 14px;
    }
    .reply-row {
      display: flex;
      gap: 10px;
      --wails-draggable: no-drag;
    }
    .reply-row input {
      flex: 1;
      min-width: 0;
      height: 43px;
      padding: 0 14px;
      border: 2px solid #e6e7ea;
      border-radius: 14px;
      color: #2d333d;
      font: inherit;
      font-size: 18px;
      font-weight: 800;
      outline: none;
      box-sizing: border-box;
    }
    .reply-row input:focus {
      border-color: #9cb8ff;
      box-shadow: 0 0 0 3px rgba(77, 116, 255, .14);
    }
    .reply-row button,
    .toggle,
    .close-pet {
      border: 0;
      color: #fff;
      background: #9ea2a9;
      font: inherit;
      font-size: 17px;
      font-weight: 900;
      cursor: pointer;
      --wails-draggable: no-drag;
    }
    .reply-row button {
      width: 84px;
      border-radius: 22px;
    }
    .reply-row button:disabled {
      cursor: default;
      opacity: .55;
    }
    .toggle {
      position: absolute;
      right: 18px;
      top: 18px;
      width: 31px;
      height: 31px;
      border-radius: 999px;
      line-height: 31px;
      background: #fff;
      color: #7b8088;
      box-shadow: 0 4px 11px rgba(16, 20, 28, .16);
    }
    .close-pet {
      position: absolute;
      right: 56px;
      top: 18px;
      width: 31px;
      height: 31px;
      border-radius: 999px;
      line-height: 31px;
      background: #fff;
      color: #7b8088;
      box-shadow: 0 4px 11px rgba(16, 20, 28, .16);
    }
    .close-pet:hover,
    .toggle:hover {
      color: #20242d;
      background: #f4f5f7;
    }
    .pet {
      position: absolute;
      right: 22px;
      bottom: 4px;
      width: 156px;
      height: 156px;
      padding: 0;
      border: 0;
      background: transparent;
      cursor: pointer;
      --wails-draggable: no-drag;
      animation: idle 2.4s ease-in-out infinite;
    }
    .pet img {
      display: block;
      width: 156px;
      height: 156px;
      object-fit: contain;
      image-rendering: pixelated;
      filter: drop-shadow(0 9px 0 rgba(28, 49, 104, .22));
    }
    .pet-label {
      position: absolute;
      left: 28px;
      bottom: 20px;
      right: 28px;
      height: 24px;
      border-radius: 8px;
      color: #eef5ff;
      background: rgba(32, 68, 160, .5);
      text-align: center;
      font-size: 13px;
      line-height: 24px;
      font-weight: 900;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }
    .badge {
      position: absolute;
      right: 142px;
      bottom: 134px;
      min-width: 28px;
      height: 28px;
      padding: 0 7px;
      border-radius: 999px;
      background: #ffcf48;
      color: #1e2430;
      line-height: 28px;
      font-size: 14px;
      font-weight: 950;
      text-align: center;
      box-shadow: 0 4px 10px rgba(33, 28, 14, .22);
      box-sizing: border-box;
      display: none;
    }
    .attention .badge,
    .error .badge {
      display: block;
    }
    .error .badge {
      background: #ff6b5f;
      color: #fff;
    }
    .thinking .pet::before,
    .working .pet::before {
      position: absolute;
      right: -4px;
      top: 8px;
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
    .collapsed .bubble {
      display: none;
    }
    .collapsed .badge {
      display: block;
    }
    .error-modal {
      position: absolute;
      inset: 44px 34px auto;
      padding: 16px 18px;
      border-radius: 20px;
      background: rgba(255,255,255,.98);
      color: #2b1e1d;
      box-shadow: 0 16px 36px rgba(48, 20, 18, .22);
      display: none;
      --wails-draggable: no-drag;
    }
    .error-modal.visible {
      display: block;
    }
    .error-modal strong {
      display: block;
      font-size: 17px;
      margin-bottom: 8px;
    }
    .error-modal p {
      margin: 0 0 12px;
      font-size: 14px;
      line-height: 1.45;
    }
    .error-modal button {
      height: 32px;
      padding: 0 15px;
      border: 0;
      border-radius: 999px;
      color: #fff;
      background: #2c3038;
      font-weight: 900;
      cursor: pointer;
    }
    @keyframes idle {
      0%, 100% { transform: translateY(0); }
      50% { transform: translateY(-6px); }
    }
  </style>
</head>
<body>
  <main id="root" class="pet-root idle">
    <section class="bubble" id="bubble">
      <button class="close-pet" id="closePet" type="button" aria-label="关闭桌宠">×</button>
      <button class="toggle" id="toggle" type="button">⌄</button>
      <strong class="headline" id="headline">连接董事长助理</strong>
      <p class="summary" id="summary">正在读取 nocode 状态。</p>
      <div class="divider"></div>
      <div class="reply-row">
        <input id="reply" type="text" placeholder="回复" maxlength="240" />
        <button id="send" type="button">回复</button>
      </div>
    </section>
    <button class="pet" id="pet" type="button" aria-label="打开董事长办公室">
      <img id="petImage" alt="" />
      <span class="pet-label" id="petName">助理</span>
    </button>
    <span class="badge" id="badge">!</span>
    <section class="error-modal" id="errorModal" role="dialog" aria-label="桌宠错误提示">
      <strong>桌宠遇到问题</strong>
      <p id="errorText">请稍后再试。</p>
      <button id="closeError" type="button">知道了</button>
    </section>
  </main>
  <script>
    const serverURL = "{{SERVER_URL}}";
    const root = document.getElementById("root");
    const headline = document.getElementById("headline");
    const summary = document.getElementById("summary");
    const petName = document.getElementById("petName");
    const petImage = document.getElementById("petImage");
    const badge = document.getElementById("badge");
    const reply = document.getElementById("reply");
    const send = document.getElementById("send");
    const closePet = document.getElementById("closePet");
    const toggle = document.getElementById("toggle");
    const pet = document.getElementById("pet");
    const errorModal = document.getElementById("errorModal");
    const errorText = document.getElementById("errorText");
    const closeError = document.getElementById("closeError");
    let overview = null;
    let collapsed = false;

    function cleanStatus(value) {
      return ["idle", "attention", "thinking", "working", "error"].includes(value) ? value : "idle";
    }
    function render(next) {
      overview = next;
      const status = cleanStatus(next.status);
      root.className = "pet-root " + status + (collapsed ? " collapsed" : "");
      headline.textContent = next.headline || "董事长助理";
      summary.textContent = next.summary || "需要时我会在这里提醒你。";
      petName.textContent = next.assistantName || "助理";
      setPetImage(next.assistantAppearance || "assistant-01", status);
      const unread = Number(next.unreadCount || 0);
      badge.textContent = unread > 0 ? String(Math.min(unread, 99)) : "!";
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
    function showError(message) {
      errorText.textContent = message || "请稍后再试。";
      errorModal.classList.add("visible");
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
    async function sendReply() {
      const text = reply.value.trim();
      if (!text) {
        showError("请输入要发送给董事长助理的内容。");
        return;
      }
      send.disabled = true;
      try {
        const response = await fetch(serverURL + "/api/desktop-pet/reply", {
          method: "POST",
          headers: { "content-type": "application/json" },
          body: JSON.stringify({ text })
        });
        if (!response.ok) {
          let message = "发送给董事长助理失败。";
          try {
            const payload = await response.json();
            if (payload && payload.error) message = String(payload.error);
          } catch (_) {}
          throw new Error(message);
        }
        reply.value = "";
        await refresh();
      } catch (error) {
        showError(error.message);
      } finally {
        send.disabled = false;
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
    closePet.onclick = closeDesktopPet;
    toggle.onclick = () => {
      collapsed = !collapsed;
      toggle.textContent = collapsed ? "⌃" : "⌄";
      render(overview || {});
    };
    pet.onclick = openMain;
    send.onclick = sendReply;
    reply.addEventListener("keydown", (event) => {
      if (event.key === "Enter") sendReply();
    });
    closeError.onclick = () => errorModal.classList.remove("visible");
    refresh();
    setInterval(refresh, 5000);
  </script>
</body>
</html>`
