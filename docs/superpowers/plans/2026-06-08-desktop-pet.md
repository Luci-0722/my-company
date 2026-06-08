# 董事长助理桌面宠物 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 构建一个 macOS Apple Silicon 和 Windows x64 可运行的系统级董事长助理桌面宠物。

**Architecture:** nocode 主程序新增桌宠专用 HTTP/SSE 接口；`nocode-pet` 作为独立 Wails sidecar 进程运行透明置顶窗口，通过本地 API 读取助理概览、发送快速回复和打开主界面。桌宠 UI 与现有 Web 主界面分离，不做应用内浮层。

**Tech Stack:** Go 1.26、现有 `net/http` API、Wails v3、React/TypeScript/CSS、PNG 像素角色资产。

---

## File Structure

- Create `internal/api/handlers_desktop_pet.go`: 桌宠 overview、reply、events handler 和 payload 组装。
- Modify `internal/api/routes.go`: 注册 `/api/desktop-pet/*` 路由。
- Modify `internal/api/server_test.go`: 增加桌宠 API 的 httptest 覆盖。
- Create `internal/desktoppet/state.go`: 桌宠窗口位置、收起状态和屏幕钳制纯逻辑。
- Create `internal/desktoppet/state_test.go`: 测试窗口位置钳制和默认状态。
- Create `cmd/nocode-pet/main.go`: Wails 桌宠入口、命令行参数、本地状态读写。
- Create `cmd/nocode-pet/app.go`: 暴露给前端的 Go 绑定：读取概览、发送回复、打开主界面、保存窗口状态。
- Create `cmd/nocode-pet/frontend/*`: 独立桌宠 React 前端。
- Create `web/public/assets/desktop-pet/assistant-01-idle.png`: 第一版独立助理 PNG。
- Create `scripts/check_desktop_pet_assets.py`: 校验透明边界。
- Modify `web/package.json`: 增加桌宠前端构建脚本。
- Modify `README.md`: 增加桌宠启动说明。

## Task 1: Backend API Tests

**Files:**
- Modify: `internal/api/server_test.go`

- [ ] **Step 1: Write failing overview test for missing assistant**

Add this test near the company assistant tests:

```go
func TestDesktopPetOverviewBeforeAssistantGenerated(t *testing.T) {
	server := newTestServer()
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/desktop-pet/overview", nil)

	server.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("overview status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Overview desktopPetOverviewResponse `json:"overview"`
	}
	decodeBody(t, response, &body)
	if body.Overview.AssistantGenerated {
		t.Fatalf("assistantGenerated = true, want false")
	}
	if body.Overview.Status != "attention" || !strings.Contains(body.Overview.Headline, "生成董事长助理") {
		t.Fatalf("overview = %#v", body.Overview)
	}
}
```

- [ ] **Step 2: Write failing overview test for generated assistant**

```go
func TestDesktopPetOverviewUsesCompanyAssistant(t *testing.T) {
	memStore := store.NewMemoryStore()
	seedAPITestSettings(t, memStore)
	settings, err := memStore.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	settings.Company.Assistant = domain.AssistantProfile{
		AgentID:    "005",
		Name:       "许清禾",
		Title:      "董事长助理",
		Appearance: "assistant-01",
		Generated:  true,
	}
	if err := memStore.SaveSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:        "company-1",
		Kind:      domain.ConversationKindCompany,
		Title:     "董事长办公室",
		CreatedAt: now,
		UpdatedAt: now,
		Participants: []domain.ConversationAgent{{
			ID:         "assistant-1",
			Type:       "005",
			Name:       "许清禾",
			Title:      "董事长助理",
			Appearance: "assistant-01",
			JoinedAt:   now,
		}},
	}
	if err := memStore.CreateConversation(context.Background(), conversation); err != nil {
		t.Fatal(err)
	}
	server := NewServer(memStore, events.NewMemoryBus(), &runtime.Runtime{Store: memStore}, permissions.NewInteractiveService())

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/desktop-pet/overview", nil)
	server.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("overview status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Overview desktopPetOverviewResponse `json:"overview"`
	}
	decodeBody(t, response, &body)
	if !body.Overview.AssistantGenerated || body.Overview.AssistantName != "许清禾" || body.Overview.ConversationID != "company-1" {
		t.Fatalf("overview = %#v", body.Overview)
	}
	if body.Overview.AssistantAppearance != "assistant-01" || body.Overview.Status != "idle" {
		t.Fatalf("overview = %#v", body.Overview)
	}
}
```

- [ ] **Step 3: Write failing reply tests**

```go
func TestDesktopPetReplyRejectsEmptyText(t *testing.T) {
	server := newTestServer()
	response := performJSON(t, server.Routes(), http.MethodPost, "/api/desktop-pet/reply", map[string]any{"text": "  "})
	if response.Code != http.StatusBadRequest {
		t.Fatalf("reply status = %d body=%s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "请输入要发送给董事长助理的内容") {
		t.Fatalf("reply body = %s", response.Body.String())
	}
}

func TestDesktopPetReplyAddsMessageAndStartsRun(t *testing.T) {
	memStore := store.NewMemoryStore()
	seedAPITestSettings(t, memStore)
	settings, err := memStore.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	settings.Company.Owner = domain.OwnerProfile{Name: "路总", Title: "董事长", Locked: true}
	settings.Company.Assistant = domain.AssistantProfile{AgentID: "005", Name: "许清禾", Title: "董事长助理", Appearance: "assistant-01", Generated: true}
	if err := memStore.SaveSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:        "company-1",
		Kind:      domain.ConversationKindCompany,
		Title:     "董事长办公室",
		CreatedAt: now,
		UpdatedAt: now,
		Participants: []domain.ConversationAgent{{ID: "assistant-1", Type: "005", Name: "许清禾", Title: "董事长助理", Appearance: "assistant-01", JoinedAt: now}},
	}
	if err := memStore.CreateConversation(context.Background(), conversation); err != nil {
		t.Fatal(err)
	}
	bus := events.NewMemoryBus()
	rt := &runtime.Runtime{
		LLM:      llm.FakeClient{Chunks: []llm.Chunk{{Type: llm.ChunkText, Text: "收到"}, {Type: llm.ChunkDone}}},
		Store:    memStore,
		Events:   bus,
		EventLog: memStore,
		Limits:   runtime.Limits{MaxIterations: 2, MaxToolCalls: 2},
	}
	server := NewServer(memStore, bus, rt, permissions.NewInteractiveService())

	response := performJSON(t, server.Routes(), http.MethodPost, "/api/desktop-pet/reply", map[string]any{"text": "整理一下今天的风险"})
	if response.Code != http.StatusAccepted {
		t.Fatalf("reply status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Message domain.Message `json:"message"`
		RunID   domain.ID      `json:"runId"`
	}
	decodeBody(t, response, &body)
	if body.Message.ConversationID != "company-1" || body.Message.Role != domain.RoleUser || body.RunID == "" {
		t.Fatalf("reply body = %#v", body)
	}
	messages, err := memStore.ListMessages(context.Background(), "company-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) == 0 || contentText(messages[0].Content) != "整理一下今天的风险" {
		t.Fatalf("messages = %#v", messages)
	}
}
```

- [ ] **Step 4: Run tests and verify red**

Run: `go test ./internal/api -run 'TestDesktopPet'`

Expected: FAIL because `desktopPetOverviewResponse` and handlers do not exist.

## Task 2: Backend API Implementation

**Files:**
- Create: `internal/api/handlers_desktop_pet.go`
- Modify: `internal/api/routes.go`

- [ ] **Step 1: Add desktop pet routes**

Add to `registerSettingsRoutes`:

```go
mux.HandleFunc("GET /api/desktop-pet/overview", s.handleDesktopPetOverview)
mux.HandleFunc("POST /api/desktop-pet/reply", s.handleDesktopPetReply)
mux.HandleFunc("GET /api/desktop-pet/events", s.handleDesktopPetEvents)
```

- [ ] **Step 2: Implement handler file**

Create `internal/api/handlers_desktop_pet.go` with Chinese comments and user-facing Chinese errors:

```go
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

type desktopPetStatus string

const (
	desktopPetStatusIdle      desktopPetStatus = "idle"
	desktopPetStatusAttention desktopPetStatus = "attention"
	desktopPetStatusThinking  desktopPetStatus = "thinking"
	desktopPetStatusWorking   desktopPetStatus = "working"
	desktopPetStatusError     desktopPetStatus = "error"
)

type desktopPetOverviewResponse struct {
	AssistantGenerated  bool             `json:"assistantGenerated"`
	AssistantAgentID    string           `json:"assistantAgentId"`
	AssistantName       string           `json:"assistantName"`
	AssistantTitle      string           `json:"assistantTitle"`
	AssistantAppearance string           `json:"assistantAppearance"`
	ConversationID      domain.ID        `json:"conversationId"`
	Status              desktopPetStatus `json:"status"`
	Headline            string           `json:"headline"`
	Summary             string           `json:"summary"`
	UnreadCount         int              `json:"unreadCount"`
	OpenURL             string           `json:"openURL"`
}

type desktopPetReplyRequest struct {
	Text string `json:"text"`
}

func (s *Server) handleDesktopPetOverview(w http.ResponseWriter, r *http.Request) {
	overview, err := s.desktopPetOverview(r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("读取桌宠状态失败"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"overview": overview})
}

func (s *Server) handleDesktopPetReply(w http.ResponseWriter, r *http.Request) {
	var req desktopPetReplyRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请求格式不正确"))
		return
	}
	text := strings.TrimSpace(req.Text)
	if text == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请输入要发送给董事长助理的内容"))
		return
	}
	overview, err := s.desktopPetOverview(r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("读取董事长助理状态失败"))
		return
	}
	if !overview.AssistantGenerated || overview.ConversationID == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请先在主界面生成董事长助理"))
		return
	}
	conversation, err := s.store.GetConversation(r.Context(), overview.ConversationID)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请先在主界面生成董事长助理"))
		return
	}
	now := time.Now().UTC()
	message := domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: conversation.ID,
		AgentID:        conversationDefaultAgentID(conversation),
		Role:           domain.RoleUser,
		Content:        []domain.ContentBlock{{Type: domain.ContentText, Text: text}},
		CreatedAt:      now,
	}
	if err := s.store.AddMessage(r.Context(), message); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("发送给董事长助理失败"))
		return
	}
	runID := domain.NewID("run")
	s.StartTrackedRun(runID, runtime.RunInput{
		RunID:          runID,
		ConversationID: conversation.ID,
		AgentID:        message.AgentID,
		MessageID:      message.ID,
	})
	writeJSON(w, http.StatusAccepted, map[string]any{"message": message, "runId": runID})
}

func (s *Server) handleDesktopPetEvents(w http.ResponseWriter, r *http.Request) {
	overview, err := s.desktopPetOverview(r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("读取桌宠状态失败"))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("当前环境不支持桌宠事件流"))
		return
	}
	writeDesktopPetSSE(w, overview)
	flusher.Flush()
	if overview.ConversationID == "" || s.events == nil {
		return
	}
	ch, cancel := s.events.SubscribeConversation(overview.ConversationID)
	defer cancel()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ch:
			next, err := s.desktopPetOverview(r)
			if err != nil {
				next = overview
				next.Status = desktopPetStatusError
				next.Headline = "桌宠状态更新失败"
				next.Summary = "请打开主界面查看详情。"
			}
			writeDesktopPetSSE(w, next)
			flusher.Flush()
		}
	}
}

func writeDesktopPetSSE(w http.ResponseWriter, overview desktopPetOverviewResponse) {
	data, _ := json.Marshal(map[string]any{"type": "desktop_pet.updated", "overview": overview})
	fmt.Fprintf(w, "event: desktop_pet.updated\n")
	fmt.Fprintf(w, "data: %s\n\n", data)
}

func (s *Server) desktopPetOverview(r *http.Request) (desktopPetOverviewResponse, error) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		return desktopPetOverviewResponse{}, err
	}
	assistant := settings.Company.Assistant
	if !assistant.Generated {
		return desktopPetOverviewResponse{
			AssistantGenerated:  false,
			AssistantName:       "董事长助理",
			AssistantTitle:      "董事长助理",
			AssistantAppearance: "assistant-01",
			Status:              desktopPetStatusAttention,
			Headline:            "请先生成董事长助理",
			Summary:             "打开主界面完成董事长助理生成后，我会在桌面提醒你。",
			OpenURL:             requestBaseURL(r),
		}, nil
	}
	conversation, agent := findDesktopPetAssistantConversation(r.Context(), s.store, assistant)
	overview := desktopPetOverviewResponse{
		AssistantGenerated:  true,
		AssistantAgentID:    string(agent.ID),
		AssistantName:       firstNonEmpty(agent.Name, assistant.Name, "董事长助理"),
		AssistantTitle:      firstNonEmpty(agent.Title, assistant.Title, "董事长助理"),
		AssistantAppearance: firstNonEmpty(agent.Appearance, assistant.Appearance, "assistant-01"),
		ConversationID:      conversation.ID,
		Status:              desktopPetStatusIdle,
		Headline:            "暂无待处理事项",
		Summary:             "需要时我会在这里提醒你。",
		OpenURL:             requestBaseURL(r),
	}
	if conversation.ID != "" {
		overview.OpenURL = fmt.Sprintf("%s?conversation=%s", requestBaseURL(r), conversation.ID)
	}
	if conversation.ID == "" {
		overview.Status = desktopPetStatusAttention
		overview.Headline = "请先生成董事长助理"
		overview.Summary = "还没有找到董事长办公室会话，请回到主界面检查。"
	}
	return overview, nil
}

func findDesktopPetAssistantConversation(ctx context.Context, st store.Store, assistant domain.AssistantProfile) (domain.Conversation, domain.ConversationAgent) {
	conversations, err := st.ListConversations(ctx)
	if err != nil {
		return domain.Conversation{}, domain.ConversationAgent{}
	}
	for _, conversation := range conversations {
		if conversation.Kind != domain.ConversationKindCompany {
			continue
		}
		for _, participant := range conversation.Participants {
			if assistant.AgentID != "" && (participant.ID == domain.ID(assistant.AgentID) || participant.Type == assistant.AgentID) {
				return conversation, participant
			}
			if participant.Title == "董事长助理" {
				return conversation, participant
			}
		}
	}
	return domain.Conversation{}, domain.ConversationAgent{}
}

func requestBaseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	host := r.Host
	if host == "" {
		host = "127.0.0.1"
	}
	return scheme + "://" + host
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
```

- [ ] **Step 3: Run backend tests**

Run: `go test ./internal/api -run 'TestDesktopPet'`

Expected: PASS.

- [ ] **Step 4: Commit backend API**

Run:

```bash
git add internal/api/handlers_desktop_pet.go internal/api/routes.go internal/api/server_test.go
git commit -m "feat: add desktop pet api"
```

## Task 3: Desktop Pet State Logic

**Files:**
- Create: `internal/desktoppet/state.go`
- Create: `internal/desktoppet/state_test.go`

- [ ] **Step 1: Write failing state tests**

```go
package desktoppet

import "testing"

func TestClampWindowPositionKeepsPetVisible(t *testing.T) {
	got := ClampWindowPosition(WindowState{WindowX: 5000, WindowY: -200}, ScreenBounds{Width: 1440, Height: 900}, WindowSize{Width: 520, Height: 330})
	if got.WindowX != 920 || got.WindowY != 0 {
		t.Fatalf("state = %#v", got)
	}
}

func TestDefaultWindowStateUsesBottomRight(t *testing.T) {
	got := DefaultWindowState(ScreenBounds{Width: 1440, Height: 900}, WindowSize{Width: 520, Height: 330})
	if got.WindowX != 888 || got.WindowY != 538 || got.Collapsed {
		t.Fatalf("state = %#v", got)
	}
}
```

- [ ] **Step 2: Run tests and verify red**

Run: `go test ./internal/desktoppet`

Expected: FAIL because package does not exist.

- [ ] **Step 3: Implement state logic**

```go
package desktoppet

type WindowState struct {
	WindowX   int    `json:"windowX"`
	WindowY   int    `json:"windowY"`
	Collapsed bool   `json:"collapsed"`
	ServerURL string `json:"serverURL"`
}

type ScreenBounds struct {
	Width  int
	Height int
}

type WindowSize struct {
	Width  int
	Height int
}

func DefaultWindowState(screen ScreenBounds, size WindowSize) WindowState {
	return ClampWindowPosition(WindowState{
		WindowX: screen.Width - size.Width - 32,
		WindowY: screen.Height - size.Height - 32,
	}, screen, size)
}

func ClampWindowPosition(state WindowState, screen ScreenBounds, size WindowSize) WindowState {
	maxX := screen.Width - size.Width
	maxY := screen.Height - size.Height
	if maxX < 0 {
		maxX = 0
	}
	if maxY < 0 {
		maxY = 0
	}
	state.WindowX = clampInt(state.WindowX, 0, maxX)
	state.WindowY = clampInt(state.WindowY, 0, maxY)
	return state
}

func clampInt(value int, min int, max int) int {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}
```

- [ ] **Step 4: Run tests**

Run: `go test ./internal/desktoppet`

Expected: PASS.

- [ ] **Step 5: Commit state package**

```bash
git add internal/desktoppet
git commit -m "feat: add desktop pet window state"
```

## Task 4: Desktop Pet Client Skeleton

**Files:**
- Create: `cmd/nocode-pet/main.go`
- Create: `cmd/nocode-pet/app.go`
- Create: `cmd/nocode-pet/frontend/package.json`
- Create: `cmd/nocode-pet/frontend/src/App.tsx`
- Create: `cmd/nocode-pet/frontend/src/main.tsx`
- Create: `cmd/nocode-pet/frontend/src/styles.css`

- [ ] **Step 1: Add Wails dependency**

Run:

```bash
go get github.com/wailsapp/wails/v3
```

Expected: `go.mod` and `go.sum` update with Wails v3 packages.

- [ ] **Step 2: Create Go app binding**

`cmd/nocode-pet/app.go` exposes methods:

```go
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

type PetApp struct {
	serverURL string
	client    *http.Client
}

type PetOverviewEnvelope struct {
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
	return &PetApp{serverURL: strings.TrimRight(serverURL, "/"), client: &http.Client{Timeout: 10 * time.Second}}
}

func (a *PetApp) Overview() (PetOverview, error) {
	response, err := a.client.Get(a.serverURL + "/api/desktop-pet/overview")
	if err != nil {
		return PetOverview{Status: "error", Headline: "无法连接 nocode", Summary: "请确认主程序已经启动。"}, nil
	}
	defer response.Body.Close()
	var envelope PetOverviewEnvelope
	if err := json.NewDecoder(response.Body).Decode(&envelope); err != nil {
		return PetOverview{}, fmt.Errorf("读取桌宠状态失败")
	}
	return envelope.Overview, nil
}

func (a *PetApp) Reply(text string) error {
	body, _ := json.Marshal(map[string]string{"text": text})
	response, err := a.client.Post(a.serverURL+"/api/desktop-pet/reply", "application/json", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("发送给董事长助理失败")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("发送给董事长助理失败")
	}
	return nil
}

func (a *PetApp) OpenMain(openURL string) error {
	target := strings.TrimSpace(openURL)
	if target == "" {
		target = a.serverURL
	}
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", target).Start()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", target).Start()
	default:
		return fmt.Errorf("当前系统暂不支持打开主界面")
	}
}
```

- [ ] **Step 3: Create Wails main**

Create `cmd/nocode-pet/main.go` with a fixed `520x330` window, `Frameless: true`, `AlwaysOnTop: true`, `DisableResize: true`, `BackgroundColour: application.NewRGB(0, 0, 0)` and `BackgroundType: application.BackgroundTypeTransparent`. If the installed Wails v3 module uses a different constructor name for transparent background, replace only those two transparent-background fields with the names from `go doc github.com/wailsapp/wails/v3/pkg/application.WebviewWindowOptions`; keep the same required behavior.

- [ ] **Step 4: Create pet React UI**

The UI renders a white rounded message card, Chinese text, a single-line reply input, closeable Chinese error modal, collapse button, and assistant image from `/assets/desktop-pet/assistant-01-idle.png`.

- [ ] **Step 5: Build skeleton on current platform**

Run:

```bash
go test ./cmd/nocode-pet ./internal/desktoppet
```

Expected: PASS.

- [ ] **Step 6: Commit skeleton**

```bash
git add go.mod go.sum cmd/nocode-pet internal/desktoppet
git commit -m "feat: add desktop pet client"
```

## Task 5: Asset Generation and Validation

**Files:**
- Create: `web/public/assets/desktop-pet/assistant-01-idle.png`
- Create: `scripts/check_desktop_pet_assets.py`

- [ ] **Step 1: Generate one independent assistant PNG**

Use image generation to create a single transparent PNG-style asset. Prompt constraints:

```text
高质量可爱办公室像素插画风格的董事长助理桌面宠物，单人全身小角色，年轻专业女性助理气质，柔和蓝灰职业装，手持小文件夹，表情冷静友好，透明背景安全边距充足，主体居中，不要文字，不要多人合图，不要桌面背景。
```

- [ ] **Step 2: Validate transparent border**

Create script that opens every `web/public/assets/desktop-pet/*.png` and fails if any non-transparent pixel touches the canvas border or the nearest non-transparent pixel is under 30px from any edge.

- [ ] **Step 3: Run validation**

Run:

```bash
python3 scripts/check_desktop_pet_assets.py
```

Expected: PASS.

- [ ] **Step 4: Commit asset**

```bash
git add web/public/assets/desktop-pet scripts/check_desktop_pet_assets.py
git commit -m "feat: add assistant desktop pet asset"
```

## Task 6: Release Build Wiring

**Files:**
- Modify: `README.md`

- [ ] **Step 1: Document pet launch**

Add this Chinese README section:

````markdown
## 桌面宠物

启动主程序后，可以单独启动董事长助理桌面宠物：

```bash
dist/darwin-arm64/nocode-pet --server http://127.0.0.1:8080
```

Windows：

```powershell
dist\windows-amd64\nocode-pet.exe --server http://127.0.0.1:8080
```
````

- [ ] **Step 2: Verify build commands**

Run:

```bash
go test ./...
npm --prefix web run build
GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o dist/darwin-arm64/nocode-pet ./cmd/nocode-pet
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/windows-amd64/nocode-pet.exe ./cmd/nocode-pet
```

Expected: all commands exit 0.

- [ ] **Step 3: Commit docs/build wiring**

```bash
git add README.md
git commit -m "docs: document desktop pet launch"
```

## Self-Review

- Spec coverage: covers system-level sidecar, macOS/Windows target, overview/reply/events API, state persistence logic, independent asset, validation, and release commands.
- Placeholder scan: no TBD/TODO placeholders remain. The only external API caveat is limited to Wails transparent-background field names, with a concrete `go doc` command and unchanged required behavior.
- Type consistency: backend payload uses `desktopPetOverviewResponse`; client payload mirrors JSON field names; state package uses `WindowState`, `ScreenBounds`, and `WindowSize`.
