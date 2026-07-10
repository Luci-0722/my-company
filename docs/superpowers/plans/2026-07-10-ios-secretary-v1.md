# iOS 手机秘书 v1 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 构建可安装的 iPhone SwiftUI 应用，通过受保护的 HTTPS 地址向 Mac 上的董事长秘书发送文本消息并读取回复。

**Architecture:** Mac 后端新增一组只暴露秘书会话的 `/api/mobile/secretary` 接口，并用独立 Bearer Token 鉴权；它复用现有 company conversation 和 gateway，不开放文件、终端与设置 API。iPhone 应用把服务地址和凭据保存在本机，前台轮询会话快照，并通过同一接口发送文本。Cloudflare Tunnel 只负责把本机 `127.0.0.1:8765` 转成 HTTPS，不保存 nocode 数据。

**Tech Stack:** Go 1.26、`net/http`、现有 store/gateway/runtime；Swift 6、SwiftUI、URLSession、Security Keychain、XCTest、Xcode 26。

---

### Task 1: Mac 端移动访问鉴权配置

**Files:**
- Modify: `internal/config/config.go`
- Modify: `cmd/nocode/main.go`
- Modify: `internal/api/server.go`
- Test: `internal/config/config_test.go`
- Test: `internal/api/server_test.go`

- [ ] **Step 1: 写失败测试，要求配置读取移动访问令牌**

```go
func TestLoadReadsMobileAccessToken(t *testing.T) {
	t.Setenv("NOCODE_MOBILE_ACCESS_TOKEN", "mobile-secret")
	if got := Load().MobileAccessToken; got != "mobile-secret" {
		t.Fatalf("MobileAccessToken = %q", got)
	}
}
```

- [ ] **Step 2: 运行配置测试并确认因字段不存在而失败**

Run: `go test ./internal/config -run TestLoadReadsMobileAccessToken -count=1`

Expected: FAIL，提示 `Config` 没有 `MobileAccessToken`。

- [ ] **Step 3: 添加配置字段与 Server 注入入口**

```go
type Config struct {
	MobileAccessToken string
}

func (s *Server) SetMobileAccessToken(token string) {
	s.mobileAccessToken = strings.TrimSpace(token)
}
```

`cmd/nocode/main.go` 在创建 Server 后调用：

```go
server.SetMobileAccessToken(cfg.MobileAccessToken)
```

- [ ] **Step 4: 运行配置和 API 包测试**

Run: `go test ./internal/config ./internal/api -count=1`

Expected: PASS。

- [ ] **Step 5: 提交配置改动**

```bash
git add internal/config/config.go internal/config/config_test.go internal/api/server.go cmd/nocode/main.go
git commit -m "feat(mobile): add mobile access token config"
```

### Task 2: 受保护的秘书快照与发消息 API

**Files:**
- Create: `internal/api/handlers_mobile_secretary.go`
- Modify: `internal/api/routes.go`
- Modify: `internal/api/server_test.go`

- [ ] **Step 1: 写失败测试，未配置令牌时返回 503**

```go
func TestMobileSecretaryRequiresConfiguredToken(t *testing.T) {
	server := newTestServer()
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/mobile/secretary", nil)
	server.Routes().ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
}
```

- [ ] **Step 2: 运行测试并确认路由不存在导致失败**

Run: `go test ./internal/api -run TestMobileSecretaryRequiresConfiguredToken -count=1`

Expected: FAIL，实际状态不是 503。

- [ ] **Step 3: 实现 Bearer Token 中间件**

```go
func (s *Server) mobileAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.mobileAccessToken == "" {
			writeError(w, http.StatusServiceUnavailable, errors.New("手机访问尚未在 Mac 上启用"))
			return
		}
		provided := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if subtle.ConstantTimeCompare([]byte(provided), []byte(s.mobileAccessToken)) != 1 {
			writeError(w, http.StatusUnauthorized, errors.New("手机访问凭据无效"))
			return
		}
		next.ServeHTTP(w, r)
	})
}
```

- [ ] **Step 4: 写失败测试，合法令牌只能读取 company 秘书消息**

```go
conversation := domain.Conversation{
	ID: "conv-company", Kind: domain.ConversationKindCompany,
	Participants: []domain.ConversationAgent{{
		ID: "assistant", Type: "005", Name: "苏晚",
		Role: domain.EmployeeRoleExecutiveAssistant,
	}},
}
if err := server.store.CreateConversation(t.Context(), conversation); err != nil {
	t.Fatal(err)
}
for _, message := range []domain.Message{
	{ID: "user", ConversationID: conversation.ID, Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "整理待办"}}},
	{ID: "assistant", ConversationID: conversation.ID, AgentID: "assistant", Role: domain.RoleAssistant, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "收到"}}},
	{ID: "tool", ConversationID: conversation.ID, AgentID: "assistant", Role: domain.RoleTool, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "内部结果"}}},
} {
	if err := server.store.AddMessage(t.Context(), message); err != nil { t.Fatal(err) }
}
request.Header.Set("Authorization", "Bearer mobile-secret")
```

解码响应后断言秘书姓名为“苏晚”、消息数量为 2，且响应正文不包含“内部结果”。

- [ ] **Step 5: 实现 GET `/api/mobile/secretary`**

```go
type mobileSecretarySnapshot struct {
	ConversationID domain.ID                `json:"conversationId"`
	Secretary      mobileSecretaryProfile   `json:"secretary"`
	Messages       []mobileSecretaryMessage `json:"messages"`
	IsRunning      bool                     `json:"isRunning"`
}
```

从 `ListConversations` 中选择 `ConversationKindCompany`，从参与者中选择 `executive_assistant`，最多返回最近 100 条 user/assistant 文本消息。

- [ ] **Step 6: 写失败测试，POST 会把文本交给秘书 gateway**

请求体使用 `{"content":"整理今日待办"}`；断言返回 202、持久化 user 消息，并创建 queued run。空白文本必须返回 400。

- [ ] **Step 7: 实现 POST `/api/mobile/secretary/messages`**

```go
type mobileSecretaryMessageRequest struct {
	Content string `json:"content"`
}

result, err := s.gateway.DeliverUserMessage(
	r.Context(), conversation.ID, assistant.ID,
	[]domain.ContentBlock{{Type: domain.ContentText, Text: content}},
	assistantSettings.ReasoningEffort, "",
)
```

- [ ] **Step 8: 运行 API 测试并提交**

Run: `go test ./internal/api -run MobileSecretary -count=1`

Expected: PASS。

```bash
git add internal/api/handlers_mobile_secretary.go internal/api/routes.go internal/api/server_test.go
git commit -m "feat(mobile): expose protected secretary chat api"
```

### Task 3: Swift 网络模型与凭据存储

**Files:**
- Create: `ios/NocodeSecretary/NocodeSecretary/Models.swift`
- Create: `ios/NocodeSecretary/NocodeSecretary/SecretaryAPIClient.swift`
- Create: `ios/NocodeSecretary/NocodeSecretary/KeychainStore.swift`
- Create: `ios/NocodeSecretary/NocodeSecretary/ConnectionStore.swift`
- Create: `ios/NocodeSecretary/NocodeSecretaryTests/SecretaryAPIClientTests.swift`
- Create: `ios/NocodeSecretary/NocodeSecretary.xcodeproj/project.pbxproj`

- [ ] **Step 1: 建立 Xcode 工程与失败的 URLRequest 测试**

```swift
func testSnapshotRequestAddsBearerAndCloudflareHeaders() throws {
    let config = ConnectionConfiguration(
        serverURL: URL(string: "https://secretary.example.com")!,
        mobileToken: "mobile-token",
        cloudflareClientID: "client-id",
        cloudflareClientSecret: "client-secret"
    )
    let request = try SecretaryAPIClient.makeRequest(path: "/api/mobile/secretary", configuration: config)
    XCTAssertEqual(request.value(forHTTPHeaderField: "Authorization"), "Bearer mobile-token")
    XCTAssertEqual(request.value(forHTTPHeaderField: "CF-Access-Client-Id"), "client-id")
    XCTAssertEqual(request.value(forHTTPHeaderField: "CF-Access-Client-Secret"), "client-secret")
}
```

- [ ] **Step 2: 运行 iOS 单测并确认类型不存在而失败**

Run: `xcodebuild test -project ios/NocodeSecretary/NocodeSecretary.xcodeproj -scheme NocodeSecretary -destination 'platform=iOS Simulator,name=iPhone 17 Pro'`

Expected: FAIL，提示 `ConnectionConfiguration` 或 `SecretaryAPIClient` 不存在。

- [ ] **Step 3: 实现 Codable 模型、请求构造和中文错误解析**

```swift
struct SecretarySnapshot: Decodable {
    let conversationId: String
    let secretary: SecretaryProfile
    let messages: [ChatMessage]
    let isRunning: Bool
}

enum APIError: LocalizedError {
    case invalidConfiguration
    case server(String)
    case invalidResponse
}
```

- [ ] **Step 4: 使用 Keychain 保存三个敏感凭据**

`serverURL` 存入 `UserDefaults`；mobile token、Cloudflare Client ID、Cloudflare Client Secret 使用 `kSecClassGenericPassword` 保存，读取失败时返回空字符串，不把凭据写入日志。

- [ ] **Step 5: 运行 iOS 单测并提交**

Run: `xcodebuild test -project ios/NocodeSecretary/NocodeSecretary.xcodeproj -scheme NocodeSecretary -destination 'platform=iOS Simulator,name=iPhone 17 Pro'`

Expected: PASS。

```bash
git add ios/NocodeSecretary
git commit -m "feat(ios): add secretary api client"
```

### Task 4: SwiftUI 秘书聊天界面

**Files:**
- Create: `ios/NocodeSecretary/NocodeSecretary/NocodeSecretaryApp.swift`
- Create: `ios/NocodeSecretary/NocodeSecretary/SecretaryViewModel.swift`
- Create: `ios/NocodeSecretary/NocodeSecretary/ChatView.swift`
- Create: `ios/NocodeSecretary/NocodeSecretary/ConnectionSettingsView.swift`
- Create: `ios/NocodeSecretary/NocodeSecretary/Assets.xcassets/Contents.json`
- Create: `ios/NocodeSecretary/NocodeSecretary/Info.plist`
- Create: `ios/NocodeSecretary/NocodeSecretaryTests/SecretaryViewModelTests.swift`

- [ ] **Step 1: 写失败测试，发送成功后清空输入并刷新快照**

```swift
@MainActor
func testSendClearsDraftAndRefreshesSnapshot() async {
    let service = FakeSecretaryService()
    service.snapshot = .fixture(messages: [.assistant("收到")])
    let viewModel = SecretaryViewModel(service: service)
    viewModel.draft = "整理今日待办"

    await viewModel.send()

    XCTAssertEqual(service.sentContents, ["整理今日待办"])
    XCTAssertEqual(viewModel.draft, "")
    XCTAssertEqual(viewModel.messages.map(\.content), ["收到"])
}
```

测试文件内的 `FakeSecretaryService` 实现 `fetchSnapshot()` 和 `send(content:)`，只记录调用参数并返回预设快照。

- [ ] **Step 2: 运行测试并确认 ViewModel 不存在而失败**

Run: `xcodebuild test -project ios/NocodeSecretary/NocodeSecretary.xcodeproj -scheme NocodeSecretary -destination 'platform=iOS Simulator,name=iPhone 17 Pro'`

Expected: FAIL。

- [ ] **Step 3: 实现 ViewModel 前台轮询**

首次进入立即加载；发送时禁止空文本和重复提交；当 `isRunning` 为 true 时每 2 秒刷新，离开页面取消 Task；错误使用可关闭的中文 alert。

- [ ] **Step 4: 实现聊天主屏和连接设置页**

主屏保持预览稿的信息层级：顶部显示秘书姓名、职位和 `Mac 远程在线`；中部显示 user/assistant 气泡；底部使用输入框、语音占位按钮和发送按钮。首次没有配置时自动展示设置页，设置页提供服务器地址、手机访问令牌及两个可选 Cloudflare Access 字段，并有“测试连接”按钮。

- [ ] **Step 5: 运行测试、构建并提交**

Run: `xcodebuild test -project ios/NocodeSecretary/NocodeSecretary.xcodeproj -scheme NocodeSecretary -destination 'platform=iOS Simulator,name=iPhone 17 Pro'`

Run: `xcodebuild build -project ios/NocodeSecretary/NocodeSecretary.xcodeproj -scheme NocodeSecretary -destination 'platform=iOS Simulator,name=iPhone 17 Pro'`

Expected: 两条命令均退出 0。

```bash
git add ios/NocodeSecretary
git commit -m "feat(ios): build secretary chat interface"
```

### Task 5: 远程运行与安装验证

**Files:**
- Create: `docs/mobile-secretary-setup.md`
- Modify: `.gitignore`

- [ ] **Step 1: 文档化 Mac 启动命令**

```bash
export NOCODE_MOBILE_ACCESS_TOKEN="$(openssl rand -hex 32)"
NOCODE_HOST=127.0.0.1 NOCODE_PORT=8765 dist/darwin-arm64/nocode
cloudflared tunnel --url http://127.0.0.1:8765
```

文档说明正式长期使用时应改成 named tunnel，并在 Cloudflare Access 中使用 Service Token；iPhone 将对应 Client ID/Secret 填入设置页。

- [ ] **Step 2: 在模拟器启动并截图验证**

Run: `xcrun simctl boot 'iPhone 17 Pro'`

Run: `xcodebuild build -project ios/NocodeSecretary/NocodeSecretary.xcodeproj -scheme NocodeSecretary -destination 'platform=iOS Simulator,name=iPhone 17 Pro' -derivedDataPath /tmp/nocode-secretary-derived`

Run: `xcrun simctl install booted /tmp/nocode-secretary-derived/Build/Products/Debug-iphonesimulator/NocodeSecretary.app`

Run: `xcrun simctl launch booted com.luci.nocode.secretary`

- [ ] **Step 3: 检查已连接真机和签名身份**

Run: `xcrun xctrace list devices`

Run: `security find-identity -v -p codesigning`

若存在真机和开发证书，则使用对应 `DEVELOPMENT_TEAM` 执行 device build、install、launch；若缺少任一项，记录精确阻塞条件，不宣称已安装。

- [ ] **Step 4: 完整验证并提交文档**

Run: `npm --prefix web run build`

Run: `go test ./...`

Run: `xcodebuild test -project ios/NocodeSecretary/NocodeSecretary.xcodeproj -scheme NocodeSecretary -destination 'platform=iOS Simulator,name=iPhone 17 Pro'`

```bash
git add .gitignore docs/mobile-secretary-setup.md
git commit -m "docs(mobile): add remote setup and install guide"
```
