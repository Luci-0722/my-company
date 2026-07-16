# iPhone 董事长秘书连接指南

## 当前能力

iPhone 应用推荐通过 My Company Server 访问已经绑定的 Mac，公网能力只包括：

- 读取当前董事长秘书资料和最近 100 条聊天消息；
- 把一条文字消息交给当前董事长秘书处理；
- 读取当前秘书头像。

秘书姓名、职位和头像均取自当前公司会话中的 `executive_assistant`，不会在手机端写死。云端登录令牌保存在 iOS Keychain；Mac 端不会通过公网中继暴露文件、终端、模型设置或其他管理接口。

iOS App 源码已经拆分到独立私有仓库 [Luci-0722/my-company-ios](https://github.com/Luci-0722/my-company-ios)。本文保留电脑端构建、移动入口和远程连接配置；App 自身的开发说明以独立仓库 README 为准。

## 云端公司访问

Mac 设置页的“远程办公”已经可以填写 My Company Server 地址、生成一次性绑定码、轮询确认结果，并把长期节点密钥保存到权限为 `0600` 的 `$HOME/.nocode/cloud-node.json`。绑定完成后，Mac 会主动建立 `my-company-node.v1` WSS 连接，自动维持心跳并在断线后重连；设置页会分别显示“公网在线”和“正在重连”。服务端协议维护在私有仓库 [Luci-0722/my-company-server](https://github.com/Luci-0722/my-company-server)。

云端只允许通过该连接读取秘书会话、发送秘书消息和读取当前秘书头像。本地执行器使用硬编码白名单，不会把云端请求交给通用路由，因此文件、终端、设置和管理接口都不会进入公网通道。

独立 iOS App 已经实现邮箱密码注册登录、会话刷新、公司创建与选择、绑定码确认和云端秘书访问，入口位于 **连接设置 > 云端账号与公司**。选择在线的已绑定公司并点击“使用此公司访问秘书”后，App 会切换到云端模式；此模式不需要 Tailscale、家庭网络端口转发或 Cloudflare Tunnel。

下面第 2 至第 4 节只描述旧版受限直连，保留给本地联调和故障排查。正常公网使用可以跳过这些步骤。

## 1. 构建 Mac 程序

Go 程序会内嵌前端产物，因此先构建前端：

```bash
npm --prefix web ci
npm --prefix web run build
GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build \
  -trimpath -ldflags="-s -w" \
  -o dist/darwin-arm64/nocode ./cmd/nocode
```

## 2. 启用旧版手机直连（可选）

首次使用时生成独立令牌，并存入仅当前用户可读的文件：

```bash
mkdir -p "$HOME/.nocode"
umask 077
openssl rand -hex 32 > "$HOME/.nocode/mobile-access-token"
```

启动 Mac 程序：

```bash
export NOCODE_MOBILE_ACCESS_TOKEN="$(cat "$HOME/.nocode/mobile-access-token")"
NOCODE_HOST=127.0.0.1 NOCODE_PORT=8765 NOCODE_MOBILE_PORT=8766 \
  dist/darwin-arm64/nocode
```

`8765` 是完整的本地管理界面；`8766` 固定监听回环地址，只注册手机秘书 API 和头像白名单。不要把令牌写进 Git、聊天记录或截图。令牌变更后，需要在 iPhone 设置页重新填写。

## 3. 旧版直连的临时公网验证（可选）

Quick Tunnel 适合首次联调，公网地址会在进程重启后改变：

```bash
cloudflared tunnel --url http://127.0.0.1:8766
```

终端会输出一个 `https://*.trycloudflare.com` 地址。将它填入 iPhone 的“服务器地址”，将 `$HOME/.nocode/mobile-access-token` 的内容填入“手机访问令牌”。Quick Tunnel 仍由 nocode 的 Bearer Token 保护，但不适合作为长期固定地址。

## 4. 旧版直连的固定域名配置（可选）

长期使用应创建 Cloudflare Named Tunnel，并把固定域名路由到 `http://127.0.0.1:8766`。不要把 Tunnel 指向 `8765`，否则会把本地管理、文件和终端接口一并暴露。随后在 Cloudflare Access 中为该域名建立应用和 Service Token。

iPhone 设置页对应填写：

- 服务器地址：固定的 `https://` 域名。
- 手机访问令牌：`NOCODE_MOBILE_ACCESS_TOKEN` 的值。
- Cloudflare Client ID：Service Token 的 Client ID。
- Cloudflare Client Secret：Service Token 的 Client Secret。

只有 Mac 开机、nocode 正在运行且 `cloudflared` 服务在线时，手机才能收到秘书回复。Named Tunnel 的账号登录、域名和 Access 策略属于个人 Cloudflare 配置，不应提交到仓库。

## 5. Xcode 模拟器验证

先克隆并进入独立 iOS 仓库：

```bash
git clone https://github.com/Luci-0722/my-company-ios.git
cd my-company-ios
```

再从仓库根目录运行测试和构建：

```bash
xcodebuild test \
  -project NocodeSecretary.xcodeproj \
  -scheme NocodeSecretary \
  -destination 'platform=iOS Simulator,name=NoCode Secretary QA'

xcodebuild build \
  -project NocodeSecretary.xcodeproj \
  -scheme NocodeSecretary \
  -destination 'platform=iOS Simulator,name=NoCode Secretary QA' \
  -derivedDataPath /tmp/nocode-secretary-derived

xcrun simctl install booted \
  /tmp/nocode-secretary-derived/Build/Products/Debug-iphonesimulator/NocodeSecretary.app
xcrun simctl launch booted com.luci.nocode.secretary
```

## 6. 安装到真机

1. 用数据线连接 iPhone，并在手机上选择信任此 Mac。
2. 在 Xcode 的 Settings > Accounts 登录 Apple ID。
3. 在独立 iOS 仓库根目录打开 `NocodeSecretary.xcodeproj`。
4. 在 Signing & Capabilities 中选择个人 Team，并保持 Bundle Identifier 唯一。
5. 在运行设备中选择已连接的 iPhone，点击 Run。

若 `xcrun xctrace list devices` 没有列出真机，或 `security find-identity -v -p codesigning` 没有可用身份，就不能宣称已安装到手机。

## 语音范围

本版本提供聊天输入框和麦克风入口，但尚未注册 Siri App Intent，因此 AirPods 上说“Hey Siri，苏晚……”不会直接发送。实现这一能力需要单独增加 App Intent、Siri 授权和真机语音验证；iOS 不允许第三方应用常驻后台监听自定义唤醒词“Hey 苏晚”。
