# My Company (MC)

My Company（MC）是一个用 Go 实现的本地 Agent Runtime，内置网页端，可以把一个项目组织成像素办公室里的小团队。你是老板，可以招聘员工、安排任务、围观群聊、单独找人私聊，也可以让员工写代码、查资料、跑命令、改文件，甚至下班后拉他们玩谁是卧底、狼人杀、剧本杀。

> 当前代码入口、可执行文件名和环境变量仍沿用 `nocode` / `NOCODE_*` 命名，后续再单独做代码层改名。

## 效果预览

像素办公室里，每个员工都有自己的头像、岗位和工作状态：

![MC 像素办公室](docs/images/opc-office.png)

团队群聊可以让所有员工一起讨论需求、拆任务，也可以纯聊天整活：

![MC 团队聊天](docs/images/opc-chat.png)

项目概览会把会话、运行状态和工作区信息收在一个本地面板里：

![MC 项目概览](docs/images/opc-overview.png)

员工真的会动代码，文件修改会集中展示，方便老板验收：

![MC 文件修改](docs/images/opc-changes.png)

## 有意思的特点

- 像素办公室：不是冷冰冰的聊天框，而是一间能坐满员工的办公室；员工有姓名、岗位、头像和状态。
- 老板视角：你可以管理团队、催活、安排分工、要求复盘，也可以适度 PUA 员工，让他们承认这次 bug 确实离谱。
- 招聘员工：内置 `main`、`explorer`、`plan`、`verification`、`general-purpose` 等人才，Agent 可以按需要把新员工拉进当前会话。
- 群聊系统：员工可以把消息发到 `group`，所有成员和老板都能看到，适合开会、同步进展、互相吐槽。
- 私聊系统：员工也可以按姓名定向发消息，目标员工通过 `read_message` 读取完整内容，适合单独调查、背靠背评审和安排秘密任务。
- 自由聊天：员工不只会执行命令，也能在团队里自然接话、互相回应；你可以把它当成一个能干活的办公室群。
- 办公室游戏：让员工玩谁是卧底、狼人杀、剧本杀、投票淘汰、角色扮演都可以；群聊负责公开发言，私聊负责分发身份和线索。
- 真实工作流：同一个界面里可以看概览、聊天、文件修改、终端和项目文件；娱乐归娱乐，最后还是能回到写代码和改项目。
- 权限可控：写文件、执行 shell 等高风险动作默认需要批准；也可以在明确需要时开启本轮完全访问权限。
- 本地优先：配置、会话、消息、运行记录和工作区状态都在本机保存，适合个人项目和私有代码库。

## 快速开始

### Windows 直接运行

下载最新版一体化程序：

```text
https://github.com/Luci-0722/my-company/releases/latest/download/nocode.exe
```

建议放到固定目录，例如：

```powershell
mkdir C:\nocode
```

把 `nocode.exe` 放进 `C:\nocode` 后，在 PowerShell 中运行：

```powershell
cd C:\nocode
.\nocode.exe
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

首次运行会在用户 HOME 目录使用 `.nocode/config.yaml` 和 `.nocode/workspaces/`。其中 `config.yaml` 只保存模型、代理、MCP 和渠道等全局配置；会话、消息、run 和事件会按工作路径和会话 ID 保存到 `.nocode/workspaces/<workspace>/<conversation-id>/`。

## 配置模型

启动网页端后，进入设置面板配置模型供应商、Base URL、API Key 和默认模型。项目使用 OpenAI-compatible Chat Completions 接口，适合接入 OpenAI、DeepSeek、智谱 GLM、DashScope/百炼等兼容服务。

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
NOCODE_MOBILE_PORT       手机秘书受限入口端口，默认 8766，只监听 127.0.0.1
NOCODE_MODEL             默认模型，默认空，需要在设置中配置
NOCODE_CONFIG_PATH       YAML 配置文件路径，默认 $HOME/.nocode/config.yaml
NOCODE_STATE_PATH        JSON 运行状态目录，默认 $HOME/.nocode/workspaces
NOCODE_MAX_ITERATIONS    单次 run 最大模型轮次，默认不限制
NOCODE_MAX_TOOL_CALLS    单次 run 最大工具调用数，默认不限制
NOCODE_RUN_TIMEOUT       单次 run 超时时间，默认不限制
```

## 主要能力

- 一体化网页端：`nocode.exe` 同时提供后端 API 和前端页面。
- 会话管理：支持创建、切换、重命名和删除会话。
- 团队管理：支持配置团队、用户身份、协作协议、入口人才和可招聘人才。
- 员工协作：支持招聘 Agent、查看已加入成员、群聊广播、定向私聊和消息读取。
- 工作区选择：Agent 工具默认限制在工作区内执行。
- 模型配置：通过网页端保存 provider、base URL、API key 和模型参数。
- 工具调用：支持读写文件、精确编辑、目录列表、glob、grep、bash、网页搜索、网页抓取和待办列表。
- 权限审批：写文件、执行 bash 等高风险工具默认需要人工确认。
- 事件流：通过 SSE 推送模型输出、工具执行、权限等待和 run 状态。
- 微信渠道：保留兼容 API，可通过网页端进行连接管理。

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
- 当前仓库是私有仓库时，下载 Release 附件需要有对应 GitHub 访问权限。
