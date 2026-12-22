# My Company (MC)

My Company（MC）是一个用 Go 实现的本地多 Agent Runtime，也是一款可以真正干活的像素办公室游戏。你是公司的董事长，可以围绕本地项目组建团队、招聘 AI 员工、安排任务、查看工作状态和验收结果；员工则可以协作聊天、写代码、查资料、跑命令和修改文件。离开电脑后，还能用配套的 iPhone 手机秘书查看待办、接收提醒并继续下达指令。

> 当前代码入口、可执行文件名和环境变量仍沿用 `nocode` / `NOCODE_*` 命名，后续再单独做代码层改名。

## 效果预览

董事长办公室是公司的总入口：管理团队、处理待办和定时任务，也可以随时走进某个项目办公室。

![MC 董事长办公室](docs/images/mc-chairman-office.png)

每个项目团队都有自己的办公室。员工拥有独立形象、岗位和实时状态，会工作、思考、打瞌睡，也会在办公室里自由活动。

![MC 项目团队办公室](docs/images/mc-team-office.png)

公司成员页把组织目录、员工档案、聊天、能力配置和个人记忆放在一起。既可以单独找员工沟通，也能查看思考过程和工具权限。

![MC 员工聊天](docs/images/mc-member-chat.png)

![MC 员工档案](docs/images/mc-member-profile.png)

团队面板集中展示成员运行状态、Token 消耗、Git 状态，并提供审查、终端、项目文件和岗位管理入口。

![MC 团队项目概览](docs/images/mc-team-overview.png)

团队工作区提供独立“观测”页签，可以按员工筛选运行记录并展开 Trace；公司管理中的“运行诊断”还提供全公司 Metrics 与按需详情采集设置。

![MC 团队运行观测](web/public/assets/official-home/mc-team-observability.png)

公司管理覆盖公司资料与形象、模型、语音、岗位、团队模板、技能市场、网络代理、远程办公和 MCP。

![MC 公司管理](docs/images/mc-company-settings.png)

岗位不只是一个名称。你可以为不同岗位分别配置模型与思考强度、岗位要求、Tools、Skills 和 MCP，决定这类员工擅长什么、如何思考以及能够使用哪些工具。

![MC 岗位与员工能力配置](docs/images/mc-role-configuration.png)

团队也可以自由编制。团队模板可以保存协作说明、负责人和岗位组合，并设为新项目的默认团队；开发、研究、运营或监控团队都可以拥有不同的成员结构与工作方式。

![MC 团队模板配置](docs/images/mc-team-templates.png)

技能市场可以搜索和采购 Agent Skill。技能既可以安装到公司目录供所有项目复用，也可以只安装到当前项目目录。

![MC 技能市场](docs/images/mc-skill-marketplace.png)

## 手机秘书 App：离开电脑，公司继续运转

MC 配套独立的 iPhone 手机秘书，App 源码维护在 [Luci-0722/my-company-ios](https://github.com/Luci-0722/my-company-ios)。完成“远程办公”配对后，只要 Mac 端在线，你就能随时联系董事长助理，不必为了看一次进度重新回到电脑前。

<p align="center">
  <img src="docs/images/mc-mobile-secretary.png" alt="MC iPhone 手机秘书" width="420">
</p>

- 随时交代工作：直接给董事长助理发消息，继续在电脑上尚未完成的对话。
- 快速掌握公司：通过“查看今日待办”“汇报公司动态”“继续上次”等常用交代，一键获取关键状态。
- 主动接收提醒：定时任务、员工结果和团队汇报都会汇入董事长助理会话，重要事情不必一直盯着办公室页面。
- 扫码连接：在公司管理的“远程办公”中生成一次性二维码，iPhone 扫码即可绑定云端公司。
- 受限云端能力：公网中继只开放董事长助理对话及所需头像资源，不开放本地文件、终端或管理接口。
- 云端节点通道：Mac 主动连接 My Company Server，不需要开放家庭公网入站端口；云端只可中继秘书会话、消息和头像。

Mac 常驻 WSS 通道、云端中继服务和 iOS 云端公司模式已经接通。手机扫描 Mac 上的一次性二维码后即可通过公网联系本机秘书，不需要注册登录，也不需要配置 Tailscale、家庭网络端口转发或 Cloudflare Tunnel。配置见 [iPhone 董事长秘书连接指南](docs/mobile-secretary-setup.md)。

## 有意思的特点

- 双层像素办公室：董事长办公室负责公司级入口，每个项目团队拥有独立办公室；角色会根据工作、思考、休息等状态播放不同动作。
- 老板视角：你可以管理团队、催活、安排分工、要求复盘，也可以适度 PUA 员工，让他们承认这次 bug 确实离谱。
- 员工档案：为员工设置姓名、性别、岗位、团队和形象，并分别管理聊天与个人记忆。
- 自定义员工能力：每个岗位都可以独立配置岗位要求、模型、思考强度、Tools、Skills 和 MCP，招聘后即可获得对应能力组合。
- 自定义团队：通过团队模板保存协作说明、负责人和岗位编制，可以为不同类型的项目组建不同团队。
- 招聘员工：从已配置的岗位中快速组建团队，Agent 也可以按任务需要招聘新成员。
- 群聊与私聊：既能让团队共同讨论需求、拆分任务和同步进展，也能单独找某位员工调查、评审或追问结果。
- 自由聊天：员工不只会执行命令，也能在团队里自然接话、互相回应；你可以把它当成一个能干活的办公室群。
- 可视化工作流：在团队面板查看运行状态、Token 消耗和 Git 状态，并从审查、终端、项目文件等入口验收真实产出。
- 本地运行观测：按团队和员工查看运行记录、Trace 瀑布、模型与工具节点，使用 Metrics 比较延迟和 Token 趋势；默认只保存结构化摘要。
- 办公室游戏：让员工玩谁是卧底、狼人杀、剧本杀、投票淘汰、角色扮演都可以；群聊负责公开发言，私聊负责分发身份和线索。
- 权限可控：新任务默认使用完全访问权限，也可以切换为审批模式，让写文件、执行 shell 等高风险动作逐次等待确认。
- 桌面与移动端：网页端负责完整的公司经营和项目管理，iPhone 手机秘书负责查看待办与公司动态、接收定时提醒和远程下达指令。
- 技能市场：可以从 ClawHub 搜索和采购 Agent Skill，并选择安装到公司级或项目级目录。
- 自定义公司：可以配置公司资料、办公室装修、模型、语音、岗位、团队模板、代理、远程渠道和 MCP 服务。
- 本地优先：配置、会话、消息、运行记录和工作区状态都在本机保存，适合个人项目和私有代码库。

## 快速开始

[GitHub Release 下载页](https://github.com/Luci-0722/my-company/releases/latest) 提供 Windows 和 macOS 安装包、SHA-256 校验文件以及随包分发的第三方组件源码。

### Windows 安装

从 GitHub Release 下载 Windows x64 安装程序：

```text
https://github.com/Luci-0722/my-company/releases/download/v1.5.1/MyCompany-Setup-v1.5.1-windows-amd64.exe
```

双击安装后，从桌面或开始菜单打开“My Company”。主程序会自动打开本地管理页面，桌宠组件会随安装程序一起安装，不需要单独下载。当前安装程序尚未配置 Windows 代码签名；如果 SmartScreen 弹出保护提示，请选择“更多信息 → 仍要运行”。

### macOS 安装

从 GitHub Release 下载 Apple Silicon 版本：

```text
https://github.com/Luci-0722/my-company/releases/download/v1.5.1/MyCompany-v1.5.1-macos-arm64.dmg
```

打开 DMG 后，把 `My Company.app` 拖入“应用程序”。当前公开安装包尚未完成 Apple Developer ID 签名和公证。首次打开时，如果 macOS 提示无法验证开发者，请先核对 Release 中的 SHA-256 校验文件。确认下载来源可信后，可在“系统设置 → 隐私与安全性”中选择“仍要打开”。详见 [Apple 官方说明](https://support.apple.com/zh-cn/102445)。安装包已包含桌宠组件。

如果需要手动启动 Windows 版主程序，可以进入默认安装目录：

```powershell
cd "$env:LOCALAPPDATA\Programs\My Company"
.\MyCompany.exe
```

看到下面日志表示启动成功：

```text
NoCode Go backend listening on http://127.0.0.1:8765
```

然后打开浏览器访问：

```text
http://127.0.0.1:8765/
```

服务状态检查地址：

```text
http://127.0.0.1:8765/health
```

首次运行会在用户 HOME 目录使用 `.nocode/config.yaml` 和 `.nocode/workspaces/`。其中 `config.yaml` 只保存模型、联网搜索、代理、MCP 和渠道等全局配置；会话、消息、run 和事件会按工作路径和会话 ID 保存到 `.nocode/workspaces/<workspace>/<conversation-id>/`。

## 配置模型

启动网页端后，进入设置面板配置模型供应商、Base URL、API Key 和默认模型。项目使用 OpenAI-compatible Chat Completions 接口，适合接入 OpenAI、DeepSeek、智谱 GLM、DashScope/百炼等兼容服务。

员工使用 `web_search` 前，需要在“公司管理 → 公司网络 → 联网搜索”中选择 Tavily 或 Brave，并配置对应服务的 API Key。两个服务的密钥独立保存，切换服务不会覆盖另一份配置。搜索工具只返回结构化标题、URL 和摘要，读取已知网页仍由 `web_fetch` 负责。

也可以通过环境变量调整默认启动参数：

```powershell
$env:NOCODE_PORT="9000"
$env:NOCODE_STATE_PATH="$env:USERPROFILE\.nocode\workspaces"
.\nocode.exe
```

常用环境变量：

```text
NOCODE_HOST              HTTP 监听地址，默认 127.0.0.1
NOCODE_PORT              HTTP 监听端口，默认 8765
NOCODE_CLOUD_SERVER_URL  云端控制面地址，应用已内置正式地址，仅供开发和私有部署覆盖
NOCODE_CLOUD_NODE_PATH   云端节点凭据文件，默认 $HOME/.nocode/cloud-node.json
NOCODE_MODEL             默认模型，默认空，需要在设置中配置
NOCODE_CONFIG_PATH       YAML 配置文件路径，默认 $HOME/.nocode/config.yaml
NOCODE_STATE_PATH        JSON 运行状态目录，默认 $HOME/.nocode/workspaces
NOCODE_MAX_ITERATIONS    单次 run 最大模型轮次，默认不限制
NOCODE_MAX_TOOL_CALLS    单次 run 最大工具调用数，默认不限制
NOCODE_RUN_TIMEOUT       单次 run 超时时间，默认不限制
```

## 主要能力

- 一体化网页端：`nocode.exe` 同时提供后端 API、像素办公室和公司管理页面。
- 会话管理：支持创建、切换、重命名和删除会话。
- 公司管理：支持配置公司资料、董事长形象、办公室装修、模型、语音、网络代理和外部服务。
- 岗位配置：支持为岗位分别配置模型、思考强度、岗位要求、Tools、Skills 和 MCP。
- 团队管理：支持自定义团队模板、负责人、岗位组合、协作协议和项目工作区。
- 员工协作：支持招聘 Agent、查看已加入成员、群聊广播、定向私聊和消息读取。
- 员工档案：支持员工形象、基础资料、模型能力、工具权限和个人记忆管理。
- 项目面板：支持查看员工运行状态、Token 消耗、Git 状态、审查、终端和项目文件。
- 工作区选择：Agent 工具默认限制在工作区内执行。
- 模型配置：通过网页端保存 provider、base URL、API key 和模型参数。
- 工具调用：支持读写文件、精确编辑、目录列表、glob、grep、bash、网页搜索、网页抓取和待办列表。
- 权限模式：支持完全访问和逐次审批两种模式，新任务默认使用完全访问权限。
- 审批中心：全公司逐次审批请求统一进入待审批和已处理列表，记录申请人、团队、工具参数与最终决定；运行中的权限闸门仅保存在内存中。
- 事件流：通过 SSE 推送模型输出、工具执行、权限等待和 run 状态。
- 运行观测：提供团队员工筛选、Trace 瀑布、节点详情、自动更新、公司 Metrics 和下一次消息详情采集。
- 远程办公：支持 iPhone 手机秘书扫码配对和微信等外部渠道，由网页端统一管理连接。
- MCP 与技能：支持连接外部 MCP 工具服务，并通过技能市场采购公司级或项目级 Agent Skill。

## 从源码运行

需要安装：

- Go 1.26 或更高版本
- Node.js 20 或更高版本
- npm

克隆仓库：

```bash
git clone https://github.com/Luci-0722/my-company.git
cd my-company
```

安装前端依赖并构建：

```bash
cd web
npm ci
npm run build
cd ..
```

运行后端和内嵌前端：

```bash
go run ./cmd/nocode
```

打开：

```text
http://127.0.0.1:8765/
```

启动主程序后，可以单独启动董事长助理桌面宠物：

```bash
go run ./cmd/nocode-pet --server http://127.0.0.1:8765
```

## 本地开发

开发时直接启动 Go 服务即可，服务会使用已构建的内嵌前端：

```bash
go run ./cmd/nocode
```

默认地址：

```text
http://127.0.0.1:8765/
```

常用覆盖项：

```bash
NOCODE_PORT=18765 go run ./cmd/nocode
NOCODE_CONFIG_PATH=/path/to/.nocode/config.yaml go run ./cmd/nocode
```

## 构建可执行程序

先构建前端：

```bash
cd web
npm ci
npm run build
cd ..
```

当前维护的发布平台为 Windows x64 和 macOS Apple Silicon。程序已内置对应平台的 `ripgrep`，无需用户额外安装 `rg`。

构建 Windows x64：

```bash
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o dist/windows-amd64/nocode.exe ./cmd/nocode
```

构建 macOS Apple Silicon：

```bash
GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o dist/darwin-arm64/nocode ./cmd/nocode
```

构建 Windows x64 桌面宠物：

```bash
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/windows-amd64/nocode-pet.exe ./cmd/nocode-pet
```

构建 macOS Apple Silicon 桌面宠物：

```bash
GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o dist/darwin-arm64/nocode-pet ./cmd/nocode-pet
```

生成的程序位于：

```text
dist/windows-amd64/nocode.exe
dist/darwin-arm64/nocode
dist/windows-amd64/nocode-pet.exe
dist/darwin-arm64/nocode-pet
```

正式发布时在 macOS 上运行统一打包脚本：

```bash
./scripts/release/build-release.sh 1.5.1
```

脚本会完成前端构建、Go 测试、四个二进制编译，并生成用户只需下载一次的安装包：

```text
dist/releases/v1.5.1/MyCompany-Setup-v1.5.1-windows-amd64.exe
dist/releases/v1.5.1/MyCompany-v1.5.1-macos-arm64.dmg
dist/releases/v1.5.1/SHA256SUMS.txt
```

## 项目结构

```text
cmd/nocode          程序入口
cmd/nocode-pet      董事长助理系统桌面宠物入口
internal/api        HTTP API、SSE、兼容路由和静态资源服务
internal/runtime    Agent loop、工具执行和事件生成
internal/llm        模型客户端边界和 OpenAI-compatible 适配
internal/tools      内建工具注册与实现
internal/store      JSON 文件持久化
internal/domain     核心领域类型
web                 React 网页端源码
docs                架构和协议文档
```

更详细的 runtime 设计见：

```text
docs/go-runtime-architecture.md
```

## 注意事项

- 默认只监听 `127.0.0.1`，适合本机使用。
- 如果要给局域网其他机器访问，请显式设置 `NOCODE_HOST=0.0.0.0`，并注意 API key 和工作区文件安全。
- `dist/`、`web/dist/` 和 `web/node_modules/` 默认不提交到 Git，只在构建和发布时生成。
## 开源许可

本项目原创代码采用 [MIT 许可证](LICENSE)。第三方组件及资源遵循各自的许可证和署名要求，相关声明随源码和安装包提供。
