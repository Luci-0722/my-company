# iPhone 董事长秘书连接指南

## 当前能力

iPhone 应用推荐通过 My Company Server 访问已经绑定的 Mac，公网能力只包括：

- 读取当前董事长秘书资料和最近 100 条聊天消息；
- 把一条文字消息交给当前董事长秘书处理；
- 读取当前秘书头像。

秘书姓名、职位和头像均取自当前公司会话中的 `executive_assistant`，不会在手机端写死。手机扫码取得的设备会话保存在 iOS Keychain；Mac 端不会通过公网中继暴露文件、终端、模型设置或其他管理接口。

iOS App 源码已经拆分到独立私有仓库 [Luci-0722/my-company-ios](https://github.com/Luci-0722/my-company-ios)。本文保留电脑端构建、移动入口和远程连接配置；App 自身的开发说明以独立仓库 README 为准。

## 云端公司访问

Mac 设置页的“远程办公”已经可以填写 My Company Server 地址、生成一次性二维码、轮询扫码结果，并把长期节点密钥保存到权限为 `0600` 的 `$HOME/.nocode/cloud-node.json`。绑定完成后，Mac 会主动建立 `my-company-node.v1` WSS 连接，自动维持心跳并在断线后重连；设置页会分别显示“公网在线”和“正在重连”。服务端协议维护在私有仓库 [Luci-0722/my-company-server](https://github.com/Luci-0722/my-company-server)。

云端只允许通过该连接读取秘书会话、发送秘书消息和读取当前秘书头像。本地执行器使用硬编码白名单，不会把云端请求交给通用路由，因此文件、终端、设置和管理接口都不会进入公网通道。

独立 iOS App 通过扫描 Mac 上的一次性二维码取得设备会话，不需要注册或登录。扫码后会自动加入该 Mac 对应的公司，并切换到云端访问模式；同一台手机继续扫描其他 Mac，可在公司列表中访问多个公司。此模式不需要 Tailscale、家庭网络端口转发或 Cloudflare Tunnel。

## 1. 构建 Mac 程序

Go 程序会内嵌前端产物，因此先构建前端：

```bash
npm --prefix web ci
npm --prefix web run build
GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build \
  -trimpath -ldflags="-s -w" \
  -o dist/darwin-arm64/nocode ./cmd/nocode
```

## 2. Xcode 模拟器验证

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

## 3. 安装到真机

1. 用数据线连接 iPhone，并在手机上选择信任此 Mac。
2. 在 Xcode 的 Settings > Accounts 登录 Apple ID。
3. 在独立 iOS 仓库根目录打开 `NocodeSecretary.xcodeproj`。
4. 在 Signing & Capabilities 中选择个人 Team，并保持 Bundle Identifier 唯一。
5. 在运行设备中选择已连接的 iPhone，点击 Run。

若 `xcrun xctrace list devices` 没有列出真机，或 `security find-identity -v -p codesigning` 没有可用身份，就不能宣称已安装到手机。

## 语音范围

本版本提供聊天输入框和麦克风入口，但尚未注册 Siri App Intent，因此 AirPods 上说“Hey Siri，苏晚……”不会直接发送。实现这一能力需要单独增加 App Intent、Siri 授权和真机语音验证；iOS 不允许第三方应用常驻后台监听自定义唤醒词“Hey 苏晚”。
