# nocode Task War Room Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把 nocode 第一屏改造成像素办公室任务作战室，让当前任务、员工状态、通讯入口、交付状态和专业工具入口同时清晰可见。

**Architecture:** React 层负责 HUD、Dock、摘要面板和真实工作流入口；Phaser 层负责办公室背景、角色、物件、热点反馈和动画。实现不新增后端接口，所有摘要从现有 props 和 timeline items 派生。

**Tech Stack:** React 19、TypeScript、Phaser、Vite、CSS。

---

## 文件结构

- 修改 `web/src/components/PixelOfficeScene.tsx`
  - 派生任务、通讯、交付、员工、运行状态摘要。
  - 重排第一屏 HUD：任务白板、通讯站、交付台、专业 Dock。
  - 保留并复用现有任务面板、团队列表、员工详情卡、聊天覆盖层。
- 修改 `web/src/components/pixel-office/officeScene.ts`
  - 增强任务白板和办公室物件的悬停反馈。
  - 为任务白板增加更清晰的点击提示和轻量动效。
- 修改 `web/src/styles/pixel-office.css`
  - 新增任务作战室 HUD、交付台、通讯站、Dock 状态样式和响应式规则。
  - 调整员工详情卡与 Dock 的位置，避免互相遮挡。
- 验证 `npm --prefix web run build`。

## Task 1: React 作战室摘要与 HUD

**Files:**
- Modify: `web/src/components/PixelOfficeScene.tsx`

- [ ] **Step 1: 增加摘要派生数据**

在 `taskItems` 附近派生：

```ts
const fileChangeCount = items.filter((item) => item.kind === 'file').length;
const runningToolCount = items.filter((item) => item.kind === 'tool' && item.status === 'running').length;
const selfReviewRunning = items.some((item) => item.kind === 'self-review' && item.status === 'running');
const latestFileChange = [...items].reverse().find((item): item is Extract<TimelineItem, { kind: 'file' }> => item.kind === 'file');
const latestTool = [...items].reverse().find((item): item is Extract<TimelineItem, { kind: 'tool' }> => item.kind === 'tool');
const activeAgentCount = data.filter((item) => item.status === 'running' || item.status === 'working').length;
const totalPendingWork = activeAgentCount + pendingPermissionCount + runningToolCount + (selfReviewRunning ? 1 : 0);
```

同时从 `pendingPermissions` 派生 `pendingPermissionCount`，需要把 prop 从 `Props` 传入 `PixelOfficeScene` 的使用点时先确认现有 props 是否已具备。如果 `PixelOfficeScene` 当前没有该 prop，则第一阶段不引入新 prop，`pendingPermissionCount` 固定为 0，并在 UI 文案中避免显示审批数量。

- [ ] **Step 2: 重排顶部 HUD**

用三个语义区替换原来的公司卡、快捷操作和简单 Dock：

```tsx
<section className="pixel-office-war-room-hud" aria-label="任务作战室">
  <button type="button" className="pixel-office-mission-board" onClick={() => setTaskBoardOpen(true)}>
    ...
  </button>
  <button type="button" className="pixel-office-comms-station" onClick={officeKind === 'company' ? openCompanyChat : () => setTeamListOpen(true)}>
    ...
  </button>
  <button type="button" className="pixel-office-delivery-desk" onClick={() => onOpenConsoleTab(latestFileChange ? 'changes' : latestTool ? 'terminal' : 'overview')}>
    ...
  </button>
</section>
```

保留 `showReturnToOffice` 和“团队列表”能力，但把它们收进通讯站或顶部辅助动作里。

- [ ] **Step 3: 扩展专业 Dock**

团队办公室 Dock 显示概览、聊天、修改、终端、文件；公司办公室 Dock 显示公司通讯、员工管理、公司管理。每个按钮包含标题、说明和状态文本，未读徽标继续复用 `NoticeBadge`。

- [ ] **Step 4: 运行类型检查构建**

Run: `npm --prefix web run build`

Expected: build 成功，TypeScript 不报错。

- [ ] **Step 5: 提交**

```bash
git add web/src/components/PixelOfficeScene.tsx
git commit -m "feat: add office war room hud"
```

## Task 2: CSS 布局与响应式

**Files:**
- Modify: `web/src/styles/pixel-office.css`

- [ ] **Step 1: 添加作战室 HUD 样式**

新增 `.pixel-office-war-room-hud`、`.pixel-office-mission-board`、`.pixel-office-comms-station`、`.pixel-office-delivery-desk`、`.pixel-office-hud-kicker`、`.pixel-office-hud-stat` 等样式。风格保持像素办公室材质，但信息对齐更接近专业工具。

- [ ] **Step 2: 调整 Dock 样式**

让 `.pixel-office-control-dock` 支持更多按钮、短状态和横向滚动；按钮宽度稳定，文字不溢出。

- [ ] **Step 3: 调整员工详情卡位置**

避免 `.pixel-office-detail` 与底部 Dock 重叠，桌面端放在右侧中下，窄屏改为底部 Dock 上方。

- [ ] **Step 4: 添加响应式规则**

在 `max-width: 980px` 和 `max-width: 680px` 下让 HUD 从三列变为横向滚动或垂直紧凑布局，保证按钮文字不挤出。

- [ ] **Step 5: 验证构建并提交**

Run: `npm --prefix web run build`

Expected: build 成功。

```bash
git add web/src/styles/pixel-office.css
git commit -m "style: refine office war room layout"
```

## Task 3: Phaser 场景热点反馈

**Files:**
- Modify: `web/src/components/pixel-office/officeScene.ts`

- [ ] **Step 1: 增强任务白板内容**

在 `createTaskBoard()` 中把静态清单改为更像作战白板的像素元素：标题“任务白板”、副标题“点击查看当前目标”、三张便签和底部状态条。

- [ ] **Step 2: 增强任务白板交互反馈**

悬停时增加描边/发光像素、轻微上浮；点击时保留现有缩放反馈并打开任务面板。

- [ ] **Step 3: 增强办公设备反馈**

在 `createPlacedAmenity()` 中保留拖拽能力，同时悬停时出现设备名称气泡或轻微高亮；点击未拖动时仍触发附近员工休息行为或显示轻量提示，不改变已有拖拽保存逻辑。

- [ ] **Step 4: 验证构建并提交**

Run: `npm --prefix web run build`

Expected: build 成功。

```bash
git add web/src/components/pixel-office/officeScene.ts
git commit -m "feat: enrich office scene hotspots"
```

## Task 4: 运行体验验证

**Files:**
- No planned source edits unless verification finds issues.

- [ ] **Step 1: 构建前端**

Run: `npm --prefix web run build`

Expected: build 成功。

- [ ] **Step 2: 如有可用后端，启动本地服务并检查页面**

Run: `go run ./cmd/nocode`

Expected: 服务监听本地地址，页面可打开。若环境缺少模型配置，可只验证首屏渲染、按钮不重叠和控制台无前端启动错误。

- [ ] **Step 3: 修复验证发现的问题**

如发现文字溢出、遮挡或构建错误，修正对应文件并重新运行 `npm --prefix web run build`。

- [ ] **Step 4: 提交验证修复**

如果有修复：

```bash
git add web/src/components/PixelOfficeScene.tsx web/src/components/pixel-office/officeScene.ts web/src/styles/pixel-office.css
git commit -m "fix: polish office war room experience"
```

## 自审

- 设计规格中的五个工作区均有任务覆盖。
- 未新增后端接口，数据来自现有 props 和 timeline items。
- 没有要求新增或修改角色 PNG，不触碰角色脸部程序化补丁。
- 每个独立实现阶段都有构建验证和提交步骤。
