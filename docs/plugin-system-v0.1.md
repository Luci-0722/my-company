# NoCode 插件机制 v0.1

## 定义

插件是经过签名、可安装、可卸载、可授权的独立能力包。插件可以携带 Skill 和 MCP server，但不能引用 NoCode 内建工具组，也不能导入 NoCode 内部代码。

```text
my-plugin/
├── .codex-plugin/
│   └── plugin.json
├── skills/
│   └── example/SKILL.md
├── .mcp.json
├── checksums.json
└── signature.ed25519
```

插件安装后默认不授权。岗位授权动态作用于该岗位员工；员工显式授权覆盖岗位设置。插件 MCP 工具只有在员工获得插件授权后才会进入该员工的运行时工具箱。

## NoCode 扩展字段

```json
{
  "nocode": {
    "platforms": ["darwin-arm64"],
    "permissions": ["screen-recording", "accessibility"],
    "approvalMode": "plugin-grant",
    "publisherKeyId": "nocode-official-1"
  }
}
```

- `platforms`：插件支持的操作系统与架构。
- `permissions`：安装和授权页面需要展示的敏感系统权限。
- `approvalMode`：首版固定为 `plugin-grant`，表示管理员授予插件后，其工具调用不再逐次询问。
- `publisherKeyId`：用于验证 `signature.ed25519` 的受信任发布者公钥 ID。

## 安全边界

1. `checksums.json` 必须覆盖除签名和校验清单自身以外的全部文件。
2. `signature.ed25519` 是对 `checksums.json` 原始字节的 Ed25519 签名，使用 Base64 编码。
3. ZIP 不允许未签名文件、重复路径、越界路径或符号链接。
4. 本地 MCP 命令必须以 `./` 开头，并指向插件目录内已经签名的可执行文件。
5. NoCode 只向插件注入通用的 `PLUGIN_ROOT` 和 `PLUGIN_DATA`，不提供业务数据库或内部服务。
6. MCP 返回的图片只参与当前 run 的下一轮模型输入，不持久化到会话历史。

## 生命周期

```mermaid
flowchart LR
    A[本地签名 ZIP] --> B[签名/文件/平台校验]
    B --> C[独立插件目录]
    C --> D[发现 Skills]
    C --> E[启动 MCP 并发现工具]
    D --> F[公司插件库]
    E --> F
    F --> G[岗位授权]
    F --> H[员工例外]
    G --> I[员工运行时工具箱]
    H --> I
```

卸载会删除插件程序、独立数据目录以及全部岗位和员工授权，并立即重建运行时工具注册表。
