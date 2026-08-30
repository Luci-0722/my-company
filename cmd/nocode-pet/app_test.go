package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"nocode_go/internal/desktoppet"

	"github.com/wailsapp/wails/v3/pkg/application"
)

type fakePetWindow struct {
	mu                sync.Mutex
	x                 int
	y                 int
	ignoreMouseEvents bool
}

func (w *fakePetWindow) Position() (int, int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.x, w.y
}

func (w *fakePetWindow) SetPosition(x int, y int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.x = x
	w.y = y
}

func (w *fakePetWindow) SetIgnoreMouseEvents(ignore bool) application.Window {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ignoreMouseEvents = ignore
	return nil
}

func TestPetHTMLUsesAssistantPortraitCharacterAsset(t *testing.T) {
	html := petHTML("http://127.0.0.1:8765")
	for _, required := range []string{
		`const defaultAssistantAppearance = "assistant-01"`,
		`const allowedAssistantAppearances = new Set(["assistant-01", "assistant-02", "assistant-03", "assistant-04"])`,
		`overview && overview.assistantAppearance`,
		`/assets/office-sprites/character-bases/`,
		`assistant-01.png`,
	} {
		if !strings.Contains(html, required) {
			t.Fatalf("桌宠应按当前秘书形象选择精致立绘：%s", required)
		}
	}
	if strings.Contains(html, "/assets/office-sprites/characters/") {
		t.Fatal("桌宠不应再使用办公室 Q 版动作角色图")
	}
	if strings.Contains(html, "/assets/desktop-pet/assistant-01-idle.png") {
		t.Fatal("桌宠不应再写死旧桌宠单图")
	}
}

func TestPetHTMLRendersCharacterAndBubblesWithoutPanel(t *testing.T) {
	html := petHTML("http://127.0.0.1:8765")
	for _, forbidden := range []string{`class="pet-label"`, `id="closePet"`} {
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
	for _, required := range []string{`id="bubbleStack"`, `id="bubbleDetail"`, `overviewBubbles`, `Array.isArray(next.bubbles)`, `slice(0, 3)`, `className = "bubble-close"`, `nocode.pet.hiddenBubbles`, `persistHiddenBubbleIds()`, `class="bubble-detail-popover"`, `white-space: pre-wrap`, `cleanDetailText(item.detail)`, `showBubbleDetail(item, card)`, `pointerenter`, `mouseenter`, `bubble-detail-open`} {
		if !strings.Contains(html, required) {
			t.Fatalf("桌宠缺少气泡展示能力：%s", required)
		}
	}
	for _, required := range []string{`assistant-01.png`, `setCharacterPose("standing")`, `characterSrc()`, `petImage.src = stateSrc`} {
		if !strings.Contains(html, required) {
			t.Fatalf("桌宠应默认使用秘书形象：%s", required)
		}
	}
	for _, required := range []string{
		`class="run-indicator"`,
		`.working .run-indicator`,
		`.thinking .run-indicator`,
		`@keyframes run-alert`,
		`replyPending = true`,
		`replyPendingBubbleSignature = bubbleIDSignature(overview || {})`,
		`root.className = rootClass("working")`,
		`function displayStatus(next)`,
	} {
		if !strings.Contains(html, required) {
			t.Fatalf("桌宠缺少消息运行中的感叹号反馈：%s", required)
		}
	}
	if strings.Contains(html, `需要时我会在这里提醒你。`) || strings.Contains(html, `overview-`) {
		t.Fatal("桌宠没有 agent 消息时不应回落显示默认气泡")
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
	for _, required := range []string{`id="replyForm"`, `id="replyClose"`, `id="replyInput"`, `id="replySend"`, `main.PetApp.Reply`, `0x4E500008`} {
		if !strings.Contains(html, required) {
			t.Fatalf("桌宠缺少消息发送入口：%s", required)
		}
	}
	for _, required := range []string{`opacity: 0`, `.reply-open .reply-form`, `.reply-close`, `setReplyOpen(true)`, `reply-closed`, `left-click-reply-open`} {
		if !strings.Contains(html, required) {
			t.Fatalf("桌宠发送框应默认隐藏并由左键人物打开：%s", required)
		}
	}
	for _, required := range []string{`id="petContextMenu"`, `id="petContextClose"`, `关闭秘书桌宠`, `showPetContextMenu(event)`, `hidePetContextMenu()`} {
		if !strings.Contains(html, required) {
			t.Fatalf("桌宠应支持右键秘书弹出操作菜单：%s", required)
		}
	}
}

func TestPetReplyInputHasNoLengthLimitAndGrowsWithContent(t *testing.T) {
	html := petHTML("http://127.0.0.1:8765")
	for _, required := range []string{
		`<textarea id="replyInput" rows="1" autocomplete="off" placeholder="发给助理"></textarea>`,
		`.reply-form textarea`,
		`function resizeReplyInput()`,
		`replyInput.scrollHeight`,
		`replyInput.addEventListener("input"`,
		`event.key === "Enter" && !event.shiftKey && !composing`,
	} {
		if !strings.Contains(html, required) {
			t.Fatalf("桌宠输入框应解除长度限制并随内容自动增高：%s", required)
		}
	}
	for _, forbidden := range []string{`maxlength=`, `.reply-form input`} {
		if strings.Contains(html, forbidden) {
			t.Fatalf("桌宠输入框不应保留单行或长度限制：%s", forbidden)
		}
	}
}

func TestPetReplyInputDoesNotSubmitIMEConfirmation(t *testing.T) {
	html := petHTML("http://127.0.0.1:8765")
	for _, required := range []string{
		`let replyInputComposing = false`,
		`replyInput.addEventListener("compositionstart"`,
		`replyInput.addEventListener("compositionend"`,
		`const composing = event.isComposing || replyInputComposing || event.keyCode === 229`,
		`replyCompositionEndTimer = setTimeout(() => {`,
	} {
		if !strings.Contains(html, required) {
			t.Fatalf("桌宠输入法确认候选词时不应发送消息：%s", required)
		}
	}
}

func TestPetReplyInputHasVoiceRecordingEntry(t *testing.T) {
	html := petHTML("http://127.0.0.1:8765")
	for _, required := range []string{
		`id="replyVoice"`,
		`class="reply-voice"`,
		`aria-label="语音输入"`,
		`voice-mic-icon`,
		`voice-stop-icon`,
		`replyVoice.addEventListener("pointerdown"`,
		`replyVoice.addEventListener("click"`,
		`voice-pointer-down`,
		`z-index: 110`,
		`voice-control-layout`,
		`document.elementFromPoint(centerX, centerY)`,
		`if (voiceState !== "idle") return`,
		`toggleVoiceRecording`,
		`navigator.mediaDevices`,
		`getUserMedia`,
		`/api/audio/transcriptions/stream`,
		`new WebSocket(serverURL + "/api/audio/transcriptions/stream")`,
		`setVoiceState`,
		`voice-recording`,
		`voice-transcribing`,
		`await context.resume()`,
	} {
		if !strings.Contains(html, required) {
			t.Fatalf("桌宠输入区应提供话筒录音入口：%s", required)
		}
	}
}

func TestPetVoiceTranscriptionFillsInputWithoutAutoSend(t *testing.T) {
	html := petHTML("http://127.0.0.1:8765")
	for _, required := range []string{
		`appendVoiceTranscript`,
		`replyInput.value = appendVoiceTranscript(replyInput.value, recognizedText)`,
		`resizeReplyInput()`,
		`voice-transcribed`,
		`type: "stop"`,
		`type: "cancel"`,
	} {
		if !strings.Contains(html, required) {
			t.Fatalf("桌宠语音转写应回填输入框且不自动发送：%s", required)
		}
	}
	if strings.Contains(html, `recognizedText)`+"\n"+`      await callPet("Reply"`) {
		t.Fatal("桌宠语音转写完成后不应自动发送消息")
	}
}

func TestPetEmptyVoiceInputEndsSilently(t *testing.T) {
	html := petHTML("http://127.0.0.1:8765")
	for _, required := range []string{
		`function isEmptyVoiceInputError(caught)`,
		`message.includes("没有识别到语音内容")`,
		`message.includes("没有录到语音内容")`,
		`if (isEmptyVoiceInputError(caught)) return ""`,
		`traceInteraction("voice-empty", {})`,
	} {
		if !strings.Contains(html, required) {
			t.Fatalf("桌宠没有录到或识别到语音时应静默结束：%s", required)
		}
	}
}

func TestPetVoiceErrorsUseClosableChineseDialog(t *testing.T) {
	html := petHTML("http://127.0.0.1:8765")
	for _, required := range []string{
		`id="replyErrorModal"`,
		`id="replyErrorMessage"`,
		`id="replyErrorDismiss"`,
		`role="alertdialog"`,
		`>知道了</button>`,
		`showVoiceError`,
		`hideVoiceError`,
		`safeUserError`,
		`unionHitBounds`,
	} {
		if !strings.Contains(html, required) {
			t.Fatalf("桌宠语音错误应以可关闭中文弹窗提示：%s", required)
		}
	}
	for _, forbidden := range []string{`Error: `, `err.Error()`, `debug`} {
		if strings.Contains(html, forbidden) {
			t.Fatalf("桌宠语音错误弹窗不应透出后端内部错误细节：%s", forbidden)
		}
	}
}

func TestPetHTMLRendersBubbleMarkdownSafely(t *testing.T) {
	html := petHTML("http://127.0.0.1:8765")
	for _, required := range []string{
		`function renderMarkdownInline`,
		`function renderMarkdownBlock`,
		`function renderMarkdownTable`,
		`document.createTextNode`,
		`strong`,
		`code`,
		`table`,
		`thead`,
		`tbody`,
		`bubble-markdown`,
		`bubble-markdown-table`,
		`appendMarkdownInline(title, item.title)`,
		`appendMarkdownInline(content, item.content)`,
		`appendMarkdownBlock(bubbleDetail, detailText)`,
		`const belowTop = stackBottom + gap`,
		`const aboveBottom = stackTop - gap`,
	} {
		if !strings.Contains(html, required) {
			t.Fatalf("桌宠缺少安全 Markdown 渲染能力：%s", required)
		}
	}
	for _, forbidden := range []string{
		`bubbleDetail.textContent = detailText`,
		`title.textContent = item.title`,
		`content.textContent = item.content`,
		`.innerHTML = detailText`,
		`.innerHTML = item.content`,
		`card.title = detailText`,
	} {
		if strings.Contains(html, forbidden) {
			t.Fatalf("桌宠不应直接输出 Markdown 正文：%s", forbidden)
		}
	}
}

func TestPetBubbleDetailDoesNotBlockBubbleClose(t *testing.T) {
	html := petHTML("http://127.0.0.1:8765")
	for _, required := range []string{
		"overflow: visible;\n      z-index: 90;",
		`const visibleBottom = Math.min(root.clientHeight, window.innerHeight || root.clientHeight) - edgeInset`,
		`const bubbleRects = Array.from(bubbleStack.querySelectorAll(".bubble"))`,
		`const belowTop = stackBottom + gap`,
		`const aboveBottom = stackTop - gap`,
		`close.addEventListener("pointerenter", hideBubbleDetail)`,
		`close.addEventListener("mouseenter", hideBubbleDetail)`,
	} {
		if !strings.Contains(html, required) {
			t.Fatalf("桌宠详情不能遮挡气泡关闭按钮：%s", required)
		}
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
		`0x4E500006`,
		`0x4E500007`,
		`main.PetApp.WindowPosition`,
		`main.PetApp.MoveWindowTo`,
		`main.PetApp.BeginWindowDrag`,
		`main.PetApp.EndWindowDrag`,
		`main.PetApp.Reply`,
		`main.PetApp.SetInteractionState`,
		`syncInteractionState()`,
		`hasVisibleBubbles()`,
		`function elementHitBounds(element, active)`,
		`const replyFocusWithin = replyForm.matches(":focus-within")`,
		`const replyVisuallyInteractive = replyStyle.pointerEvents !== "none"`,
		`const replyInteractive = replyOpen || replyFocusWithin || replyVisuallyInteractive`,
		`replyForm.addEventListener("focusin"`,
		`const bubbleBounds = elementHitBounds(bubbleStack, hasVisibleBubbles())`,
		`bubbleBounds.left, bubbleBounds.top, bubbleBounds.right, bubbleBounds.bottom`,
		`if (interactionSyncInFlight)`,
		`interactionSyncQueued = true`,
		`interactionSyncInFlight = false`,
		`syncInteractionState();`,
		`new EventSource(serverURL + "/api/desktop-pet/events")`,
		`desktop_pet.updated`,
		`events-error`,
		`backend-drag-start-error`,
		`EndWindowDrag`,
		`move-window-confirmed`,
		`pet.addEventListener("wheel"`,
		`localStorage.setItem("nocode.pet.scale"`,
		`--pet-scale`,
		`--wails-draggable: no-drag`,
	} {
		if !strings.Contains(html, required) {
			t.Fatalf("桌宠缺少鼠标互动或方向行走能力：%s", required)
		}
	}
	for _, forbidden := range []string{`walking-e`, `walking-w`, `walking-n`, `walking-s`, `setWalkingPose(`} {
		if strings.Contains(html, forbidden) {
			t.Fatalf("桌宠移动时不应切换到 Q 版动作图：%s", forbidden)
		}
	}
	if strings.Contains(html, `pet.onclick = openMain`) {
		t.Fatal("桌宠不能用简单 onclick 打开主界面，否则会和拖拽冲突")
	}
	if strings.Contains(html, `wails.Call.PetApp.MoveBy`) {
		t.Fatal("桌宠移动应使用 MoveWindowTo 自定义窗口移动，不应再调用 MoveBy")
	}
	if strings.Contains(html, `window.wails.Window.SetPosition`) {
		t.Fatal("桌宠前端不能绕过后端屏幕边界直接设置窗口位置")
	}
	if strings.Contains(html, `--wails-draggable: drag`) || strings.Contains(html, `wails:drag`) {
		t.Fatal("桌宠不应再启用 Wails 原生拖拽，避免 runtime 抢占自定义窗口移动事件")
	}
	if strings.Contains(html, `setInterval(refresh, 5000)`) {
		t.Fatal("桌宠不应只依赖 5 秒轮询刷新气泡，应优先使用事件流同步")
	}
}

func TestPetHTMLSyncsCharacterAlphaHitBounds(t *testing.T) {
	html := petHTML("http://127.0.0.1:8765")
	for _, required := range []string{
		`petImage.crossOrigin = "anonymous"`,
		`function updateCharacterAlphaBounds()`,
		`context.getImageData(`,
		`function characterHitBounds()`,
		`const fallback = elementWidth > 0 && elementHeight > 0`,
		`return fallback;`,
		`interaction-bounds`,
		`characterAlphaReady: Boolean(characterAlphaBounds)`,
		`function positionBubbleStack()`,
		`Math.round(characterTop - bubbleHeight - gap)`,
		`bubbleStack.style.top = top + "px"`,
		`positionBubbleStack();`,
		`function positionReplyFormNearCharacter()`,
		`Math.round(bounds.left - formWidth - gap)`,
		`Math.round(bounds.bottom - formHeight)`,
		`replyForm.style.left = left + "px"`,
		`positionReplyFormNearCharacter();`,
		`petImage.naturalWidth`,
		`characterBounds.left, characterBounds.top, characterBounds.right, characterBounds.bottom`,
		`petImage.addEventListener("load", updateCharacterAlphaBounds)`,
		`applyPetScale(petScale + delta);` + "\n" + `      syncInteractionState();`,
	} {
		if !strings.Contains(html, required) {
			t.Fatalf("桌宠缺少透明像素有效区域同步：%s", required)
		}
	}
}

func TestPetHTMLHandlesClicksWithoutBrowserDefaults(t *testing.T) {
	html := petHTML("http://127.0.0.1:8765")
	for _, required := range []string{
		`main.PetApp.OpenMain`,
		`main.PetApp.TraceInteraction`,
		`event.button === 2`,
		`right-click-menu-open`,
		`right-click-close`,
		`closeDesktopPet();`,
		`petContextClose.addEventListener("click"`,
		`pet.addEventListener("click"`,
		`suppressNextClick`,
		`replyInput.focus()`,
		`role="button"`,
		`.pet:focus`,
		`outline: none`,
		`appearance: none`,
	} {
		if !strings.Contains(html, required) {
			t.Fatalf("桌宠缺少点击交互或焦点线处理：%s", required)
		}
	}
	if strings.Contains(html, `right-click-ignored`) {
		t.Fatal("桌宠右键不应再忽略关闭请求")
	}
	if !strings.Contains(html, `pet.addEventListener("contextmenu", (event) => {
      showPetContextMenu(event);
    });`) {
		t.Fatal("桌宠右键只能打开菜单，不能直接关闭")
	}
}

func TestPetWindowSizedForBubblesAndCharacter(t *testing.T) {
	options := petWindowOptions(10, 20, "http://127.0.0.1:8765")
	if options.Width < 440 || options.Height < 300 {
		t.Fatalf("桌宠窗口尺寸不足以展示气泡和人物：%dx%d", options.Width, options.Height)
	}
	if options.Width > 470 || options.Height > 330 {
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

func TestPetAppMoveWindowToClampsToMouseScreenWorkArea(t *testing.T) {
	oldMousePosition := currentSystemMousePosition
	defer func() {
		currentSystemMousePosition = oldMousePosition
	}()
	currentSystemMousePosition = func() (int, int, bool) {
		return 1439, 899, true
	}

	app := NewPetApp("http://127.0.0.1:8765")
	app.tracePath = ""
	app.screenWorkAreas = func() []desktoppet.ScreenBounds {
		return []desktoppet.ScreenBounds{{X: 0, Y: 25, Width: 1440, Height: 875}}
	}
	window := &fakePetWindow{x: 942, y: 326}
	app.BindWindow(window)

	app.MoveWindowTo(1232, 813)
	if window.x != 990 || window.y != 590 {
		t.Fatalf("窗口应限制在鼠标所在屏幕工作区：got (%d,%d), want (990,590)", window.x, window.y)
	}
}

func TestPetAppPlacesWindowUsingRuntimePrimaryWorkArea(t *testing.T) {
	workArea := desktoppet.ScreenBounds{X: 0, Y: 33, Width: 1470, Height: 923}
	app := NewPetApp("http://127.0.0.1:8765")
	app.tracePath = ""
	app.screenWorkAreas = func() []desktoppet.ScreenBounds {
		return []desktoppet.ScreenBounds{workArea}
	}
	window := &fakePetWindow{x: 958, y: 558}
	app.BindWindow(window)

	app.placeWindowAtStartup(workArea)
	if window.x != 988 || window.y != 614 {
		t.Fatalf("启动后应使用运行时主屏工作区定位：got (%d,%d), want (988,614)", window.x, window.y)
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

func TestPetAppMouseHitTestIgnoresTransparentWindowArea(t *testing.T) {
	app := NewPetApp("http://127.0.0.1:8765")
	setState := func(reply petHitRect, bubbles petHitRect, detail petHitRect, contextMenu petHitRect, character petHitRect) {
		app.SetInteractionState(
			reply.Left, reply.Top, reply.Right, reply.Bottom,
			bubbles.Left, bubbles.Top, bubbles.Right, bubbles.Bottom,
			detail.Left, detail.Top, detail.Right, detail.Bottom,
			contextMenu.Left, contextMenu.Top, contextMenu.Right, contextMenu.Bottom,
			character.Left, character.Top, character.Right, character.Bottom,
		)
	}
	if app.acceptsMouseAt(100, 200, 450, 350) {
		t.Fatal("人物有效区域尚未同步时应保持鼠标穿透")
	}
	setState(petHitRect{}, petHitRect{}, petHitRect{}, petHitRect{}, petHitRect{Left: 320, Top: 90, Right: 380, Bottom: 300})

	if app.acceptsMouseAt(100, 200, 350, 250) {
		t.Fatal("旧固定命中盒内的人物透明边距不应拦截底层窗口点击")
	}
	if !app.acceptsMouseAt(100, 200, 450, 350) {
		t.Fatal("鼠标位于人物区域时应恢复桌宠交互")
	}
	if app.acceptsMouseAt(100, 200, 500, 350) {
		t.Fatal("人物有效区域右侧的透明区域不应拦截底层窗口点击")
	}
	setState(petHitRect{}, petHitRect{}, petHitRect{}, petHitRect{}, petHitRect{Left: 350, Top: 70, Right: 410, Bottom: 300})
	if app.acceptsMouseAt(100, 200, 430, 350) || !app.acceptsMouseAt(100, 200, 490, 350) {
		t.Fatal("人物缩放后应使用最新同步的有效区域")
	}

	window := &fakePetWindow{ignoreMouseEvents: true}
	app.window = window
	setState(
		petHitRect{Left: 8, Top: 254, Right: 264, Bottom: 296},
		petHitRect{},
		petHitRect{},
		petHitRect{},
		petHitRect{Left: 320, Top: 90, Right: 380, Bottom: 300},
	)
	if !app.acceptsMouseAt(100, 200, 120, 470) {
		t.Fatal("桌宠输入框打开后，输入区应可交互")
	}
	window.mu.Lock()
	ignoreMouseEvents := window.ignoreMouseEvents
	window.mu.Unlock()
	if ignoreMouseEvents {
		t.Fatal("输入框打开后应立即关闭原生窗口鼠标穿透")
	}
	if !app.acceptsMouseAt(100, 200, 390, 470) {
		t.Fatal("鼠标从人物移向输入按钮时，输入框与人物之间的透明窄缝应保持可交互")
	}
	if !app.acceptsMouseAt(100, 200, 390, 420) {
		t.Fatal("输入框打开期间整个桌宠窗口都应保持可交互，避免按钮点击穿透到后层窗口")
	}
	setState(petHitRect{}, petHitRect{}, petHitRect{}, petHitRect{}, petHitRect{Left: 320, Top: 90, Right: 380, Bottom: 300})
	if app.acceptsMouseAt(100, 200, 390, 420) {
		t.Fatal("输入框关闭后，人物之外的透明区域应恢复鼠标穿透")
	}

	setState(
		petHitRect{},
		petHitRect{Left: 8, Top: 122, Right: 368, Bottom: 192},
		petHitRect{},
		petHitRect{},
		petHitRect{Left: 320, Top: 210, Right: 380, Bottom: 300},
	)
	if !app.acceptsMouseAt(100, 200, 120, 350) {
		t.Fatal("气泡随人物下移后，无需先点击人物也应可交互")
	}
	if app.acceptsMouseAt(100, 200, 120, 230) {
		t.Fatal("气泡移动后不应继续使用旧的顶部固定命中区")
	}
	if app.acceptsMouseAt(100, 200, 120, 450) {
		t.Fatal("只有气泡时，左下透明区域仍应穿透")
	}
}

func TestPetAppReplyPostsTrimmedMessage(t *testing.T) {
	var gotPath string
	var gotText string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		var payload struct {
			Text string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("解析回复请求失败：%v", err)
		}
		gotText = payload.Text
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	app := NewPetApp(server.URL)
	if err := app.Reply("  你好，安排一下会议  "); err != nil {
		t.Fatalf("发送桌宠消息失败：%v", err)
	}
	if gotPath != "/api/desktop-pet/reply" {
		t.Fatalf("回复 API 路径不正确：got %q", gotPath)
	}
	if gotText != "你好，安排一下会议" {
		t.Fatalf("回复内容未正确裁剪：got %q", gotText)
	}
}

func TestPetAppBackendDragMovesWindowFromSystemMouse(t *testing.T) {
	oldMousePosition := currentSystemMousePosition
	oldLeftMouseDown := currentSystemLeftMouseDown
	defer func() {
		currentSystemMousePosition = oldMousePosition
		currentSystemLeftMouseDown = oldLeftMouseDown
	}()

	var mouseMu sync.Mutex
	mouseX := 300
	mouseY := 400
	currentSystemMousePosition = func() (int, int, bool) {
		mouseMu.Lock()
		defer mouseMu.Unlock()
		return mouseX, mouseY, true
	}
	currentSystemLeftMouseDown = func() bool {
		return true
	}

	app := NewPetApp("http://127.0.0.1:8765")
	app.tracePath = filepath.Join(t.TempDir(), "desktop-pet-interaction.log")
	window := &fakePetWindow{x: 100, y: 200}
	app.BindWindow(window)

	app.BeginWindowDrag(0, 0)
	mouseMu.Lock()
	mouseX = 326
	mouseY = 419
	mouseMu.Unlock()
	defer app.EndWindowDrag()

	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		x, y := window.Position()
		if x == 126 && y == 219 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	x, y := window.Position()
	t.Fatalf("后端拖动没有按系统鼠标位移移动窗口：got (%d,%d), want (126,219)", x, y)
}

func TestPetAppBackendDragClampsToMouseScreenWorkArea(t *testing.T) {
	oldMousePosition := currentSystemMousePosition
	oldLeftMouseDown := currentSystemLeftMouseDown
	defer func() {
		currentSystemMousePosition = oldMousePosition
		currentSystemLeftMouseDown = oldLeftMouseDown
	}()

	var mouseMu sync.Mutex
	mouseX := 1300
	mouseY := 500
	currentSystemMousePosition = func() (int, int, bool) {
		mouseMu.Lock()
		defer mouseMu.Unlock()
		return mouseX, mouseY, true
	}
	currentSystemLeftMouseDown = func() bool {
		return true
	}

	app := NewPetApp("http://127.0.0.1:8765")
	app.tracePath = ""
	app.screenWorkAreas = func() []desktoppet.ScreenBounds {
		return []desktoppet.ScreenBounds{{X: 0, Y: 25, Width: 1440, Height: 875}}
	}
	window := &fakePetWindow{x: 900, y: 300}
	app.BindWindow(window)

	app.BeginWindowDrag(0, 0)
	mouseMu.Lock()
	mouseX = 1439
	mouseY = 899
	mouseMu.Unlock()
	defer app.EndWindowDrag()

	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		x, y := window.Position()
		if x == 990 && y == 590 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	x, y := window.Position()
	t.Fatalf("后端拖动应限制在鼠标所在屏幕工作区：got (%d,%d), want (990,590)", x, y)
}
