# NoCode 插件机制 v0.1

## 目标

插件是一个可安装、可卸载、可授权的员工能力包。它负责组合能力，不替代 Skill 市场：

- Skill 市场继续采购单个 Skill。
- 插件可以同时携带 Skills、MCP 服务和 NoCode 内置工具组。
- 插件安装到公司能力库后，默认不授权给任何人。
- 岗位授权动态作用于该岗位员工；员工可以显式开启或关闭，也可以恢复继承岗位。

## 包结构

NoCode 兼容 Codex 插件的核心目录结构：

```text
my-plugin/
├── .codex-plugin/
│   └── plugin.json
├── skills/
│   └── example/
│       └── SKILL.md
└── .mcp.json
```

`plugin.json` 至少需要 `name`、`version` 和 `description`。NoCode 增加可选的 `nocode` 字段，用来组合程序内已经注册的工具：

```json
{
  "name": "developer-tools",
  "version": "0.1.0",
  "description": "开发能力包",
  "skills": "./skills/",
  "nocode": {
    "toolGroups": ["workspace_read", "workspace_write", "command"],
    "tools": []
  }
}
```

插件 Skill 在运行时使用 `<plugin-id>:<skill-name>` 命名，避免不同插件之间名称冲突。插件 MCP 服务使用 `<plugin-id>__<server-name>` 命名，其工具继续使用 MCP 的 `<server>__<tool>` 规则。

## 生命周期

```mermaid
flowchart LR
    A[内置市场或本地 ZIP] --> B[校验 plugin.json 和路径]
    B --> C[解压到独立插件目录]
    C --> D[发现 Skills]
    C --> E[加载 MCP 工具]
    C --> F[记录 NoCode 工具组]
    D --> G[公司能力库]
    E --> G
    F --> G
    G --> H[岗位授权]
    G --> I[员工例外]
    H --> J[每次运行动态合并]
    I --> J
```

安装记录保存在公司配置中，插件文件放在状态目录的 `plugins/installed/<plugin-id>`。卸载时同时删除安装记录、包文件和全部授权。

## 授权计算

一次员工运行按下面顺序生成最终工具箱：

1. 读取员工入职时冻结的岗位运行配置。
2. 读取当前公司的插件安装与授权状态。
3. 员工存在显式插件开关时使用员工值，否则使用岗位值。
4. 合并插件的工具组、工具、Skill 和 MCP 工具名。
5. 最后应用负责人、普通员工、董事长助理等系统权限策略。

因此岗位插件授权不会被员工入职快照冻结，同时插件也不能绕过系统角色策略。`invoke_skill` 执行时会再次检查员工的 Skill 白名单，避免模型直接填写未授权 Skill 名称绕过授权。

## v0.1 已实现

- 内置插件市场和三个示例插件：开发工具、联网研究、本机视觉。
- 本地 ZIP 导入。
- 安装、卸载和安装状态持久化。
- 岗位授权、员工显式覆盖、恢复岗位继承。
- 插件 Skills 的自动发现与命名空间。
- 插件 MCP 的启动加载和安装后热加载。
- NoCode 内置工具及工具组的插件化组合。
- 公司管理中的插件中心。

## 后续边界

以下能力不在 v0.1：

- 在线插件市场、签名、版本更新和依赖解析。
- OAuth/App 连接管理。
- Windows 与 macOS 的 Computer Use 专用宿主。
- 插件 MCP 进程的长期托管、健康检查和自动重启。
- 把现有工具配置入口立即删除；当前先支持通过插件增量授权，再分批迁移。

迁移现有工具时，应先建立对应插件并验证岗位授权结果，再从岗位默认工具箱中移除直接配置，避免同一版本同时改变安装机制和员工既有行为。
