# NoCode 文档索引

本目录集中存放 NoCode 项目的架构说明、功能设计、测试报告与历史记录。本 README 是唯一入口索引；新增文档时请按分类归入子目录或在本表登记。

维护约定：
- 架构与现行设计文档放在根目录，并在下方表格登记一句话摘要。
- 一次性调查/排查/测试报告放在「调查与测试」类，保留结论即可。
- 已交付功能的历史 design/plan 归入 `superpowers/`，不再重复登记内容。
- 视觉素材与原型（截图、宣传片、设计 mock）放入对应子目录，不入正文表格。

---

## 一、核心架构与运行原理（现行有效）

| 文档 | 内容 |
|---|---|
| [go-runtime-architecture.md](go-runtime-architecture.md) | Go Runtime 整体架构：Agent 运行生命周期、任务调度、工具调用与权限链路 |
| [frontend-backend-communication-architecture.md](frontend-backend-communication-architecture.md) | 前后端通信架构：SSE/WebSocket 通道、反代注意事项 |
| [agent-mailbox-runtime-inbox.md](agent-mailbox-runtime-inbox.md) | Agent Mailbox 与运行时 Inbox：跨会话消息投递、steer/silent 模式 |
| [logging.md](logging.md) | 日志治理规范 |
| [observability.md](observability.md) | 运行观测使用指南：团队记录、Trace 瀑布、公司 Metrics、隐私与采集设置 |
| [long-memory.md](long-memory.md) | 长期记忆的设计与运行流程 |
| [plugin-system-v0.1.md](plugin-system-v0.1.md) | 插件机制 v0.1 |

## 二、岗位 / 团队 / 公司消息体系

| 文档 | 内容 |
|---|---|
| [position-configuration.md](position-configuration.md) | 岗位配置模型（资源驱动，无内置岗位） |
| [team-configuration.md](team-configuration.md) | 团队配置模型 |
| [company-assistant-management-channel.md](company-assistant-management-channel.md) | 董事长助理公司消息通道：公司化改造、团队 leader 标记、跨会话消息 |
| [company-employee-message-routing.md](company-employee-message-routing.md) | 员工目录与公司消息路由 |
| [company-communication-notification-todo.md](company-communication-notification-todo.md) | 公司通讯与消息提醒的第一阶段设计 |
| [minimal-team-creation-flow.md](minimal-team-creation-flow.md) | 极简化新建团队的用户流程 |
| [mobile-secretary-setup.md](mobile-secretary-setup.md) | iPhone 董事长秘书连接指南 |

## 三、员工 Agent 能力与配置

| 文档 | 内容 |
|---|---|
| [agent-system-prompt.md](agent-system-prompt.md) | 岗位系统提示词体系 |
| [agent-runtime-performance-report.md](agent-runtime-performance-report.md) | Agent Runtime 性能优化报告 |
| [employee-reasoning-effort.md](employee-reasoning-effort.md) | 员工级模型思考强度（reasoningEffort）配置说明 |
| employee-reasoning-effort-{backend,frontend}-investigation.md | 思考强度配置后端/前端链路调查 |
| [employee-reasoning-effort-test-report.md](employee-reasoning-effort-test-report.md) | 思考强度配置与运行时链路测试报告 |
| [agent-interview-qa.md](agent-interview-qa.md) | Agent 岗位面试题库（员工能力考察参考） |
| [agent-job-readiness-todo.md](agent-job-readiness-todo.md) | Agent 开发岗位作品增强 TODO |
| [skill-market.md](skill-market.md) | 技能市场设计 |

## 四、像素办公室与小游戏

| 文档 | 内容 |
|---|---|
| [blackjack-design.md](blackjack-design.md) | 21 点 Web 游戏界面与交互方案 |
| [blackjack-test-report.md](blackjack-test-report.md) | 21 点核心玩法测试报告 |
| [minesweeper-design.md](minesweeper-design.md) | 扫雷 Web 游戏界面与交互方案 |
| [minesweeper-test-report.md](minesweeper-test-report.md) | 扫雷核心玩法测试报告 |
| [background-music-design.md](background-music-design.md) | 背景音乐设计 |
| [character-asset-inventory.md](character-asset-inventory.md) | 角色像素资产清单与边界校验要求 |
| [office-character-full-spritesheet-spec.md](office-character-full-spritesheet-spec.md) | 办公室角色完整精灵表规范 |
| [office-character-sprite-redraw-spec.md](office-character-sprite-redraw-spec.md) | 办公室 Q 版角色精灵图重画规范 |
| [frontend-image-preview.md](frontend-image-preview.md) | 前端图片预览说明 |

## 五、调查、排查与测试记录（一次性结论）

| 文档 | 内容 |
|---|---|
| [codex-persistent-goal-research.md](codex-persistent-goal-research.md) | OpenAI Codex Persistent mode（/goal）技术调研 |
| [computer-use-mcp-exposure-investigation.md](computer-use-mcp-exposure-investigation.md) | computer use MCP 工具未暴露到 Agent 的排查 |
| [kanban-dynamic-adjustment-test.md](kanban-dynamic-adjustment-test.md) | 看板动态调整能力测试报告 |

## 六、外部集成与专项实现

| 文档 | 内容 |
|---|---|
| [wemeeting-audio-routing.md](wemeeting-audio-routing.md) | WeMeeting 与 NoCode 双向音频路由 |
| [wemeeting-nocode-audio-implementation.md](wemeeting-nocode-audio-implementation.md) | WeMeeting + NoCode 会议听说实现方案 |

## 七、历史设计与实施计划（已交付功能，存档用）

- `superpowers/specs/` — 各功能的设计稿：董事长巡场互动、任务作战室、桌面宠物、办公室角色精灵表管线、持久化 Agent Inbox、会话轮次分页、餐饮点菜展示页。
- `superpowers/plans/` — 对应功能的实施计划（含 iOS 秘书 v1）。
- `design-mocks/` — 早期静态 UI 原型：员工管理、员工能力配置、界面治理、项目成员详情、项目办公室入口。

## 八、视觉素材与媒体

| 目录 | 内容 |
|---|---|
| `images/` | 产品截图（README 与对外材料引用） |
| `promo/` | 抖音宣传片（mp4、封面、旁白脚本与分镜 clip） |
| `examples/` | 示例图（任务分发示意） |

---

## 已清理内容（2026-09-02）

以下内容已删除（git 历史可恢复）：
- 5 篇 `arch_report_*.html` 早期架构报告（主题已由现行 md 文档覆盖）。
- `boss-desktop-concept.png/.svg` 老板桌面概念稿（无引用）。
- `ai_for_kids_article.html`、`ai_for_kids_explainer.mp4`、`video-assets/`（与项目无关的少儿 AI 课素材）。
- `.DS_Store` 系统垃圾文件。
