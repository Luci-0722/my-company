# Chairman Patrol Interactions Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 实现董事长在办公室巡场时的门口导航和靠近员工轻量互动。

**Architecture:** Phaser 层负责检测董事长位置、门口区域和员工距离，并通过回调通知 React 打开办公室导航。React 层负责导航弹窗和办公室列表，复用现有 `onSelectConversation`、`onCreateConversation` 和团队列表数据。

**Tech Stack:** React、TypeScript、Phaser、Vite。

---

## 文件结构

- 修改 `web/src/components/pixel-office/officeScene.ts`
  - 新增门口区域常量、靠近距离和冷却时间常量。
  - 在 `OfficeScenePayload` 增加 `onOpenOfficeNavigator`。
  - 在 `update()` 中检测董事长靠近门和靠近员工。
  - 复用现有 `showActorSelfTalk()` 生成员工气泡。
- 修改 `web/src/components/PixelOfficeScene.tsx`
  - 新增办公室导航弹窗状态。
  - 把 `onOpenOfficeNavigator` 传给 Phaser。
  - 渲染可关闭的办公室导航弹窗，列出董事长办公室和团队办公室。
- 修改 `web/src/styles/pixel-office.css`
  - 新增办公室导航弹窗样式。
- 验证 `npm --prefix web run build`。

## Task 1: Phaser 门口和员工靠近检测

**Files:**
- Modify: `web/src/components/pixel-office/officeScene.ts`

- [ ] **Step 1: 增加类型和常量**

新增：

```ts
export const OFFICE_DOOR_ZONE = { x: 44, y: 86, width: 116, height: 196 };
export const OFFICE_DOOR_STAY_MS = 600;
export const EMPLOYEE_PROXIMITY_DISTANCE = 118;
export const EMPLOYEE_PROXIMITY_COOLDOWN_MS = 9000;
```

在 `OfficeScenePayload` 增加：

```ts
onOpenOfficeNavigator: () => void;
```

- [ ] **Step 2: 增加 Scene 状态**

新增字段：

```ts
private onOpenOfficeNavigator: () => void = () => undefined;
private doorEnteredAt = 0;
private doorNavigatorOpen = false;
private employeeInteractionCooldown = new Map<string, number>();
```

并在 `applyPayload()` 赋值 `this.onOpenOfficeNavigator = payload.onOpenOfficeNavigator ?? this.onOpenOfficeNavigator;`。

- [ ] **Step 3: 实现检测方法**

新增 `updateOfficeDoorProximity(time)` 和 `updateEmployeeProximity(time)`，在 `update()` 中调用。门口检测只对 `datum.isUser` 的董事长角色生效。员工靠近检测跳过董事长自己，并复用 `showActorSelfTalk(employee, line)`。

- [ ] **Step 4: 构建验证**

Run: `npm --prefix web run build`

Expected: 构建成功。

## Task 2: React 办公室导航弹窗

**Files:**
- Modify: `web/src/components/PixelOfficeScene.tsx`
- Modify: `web/src/styles/pixel-office.css`

- [ ] **Step 1: 新增弹窗状态和打开回调**

在 `PixelOfficeScene` 中新增：

```ts
const [officeNavigatorOpen, setOfficeNavigatorOpen] = useState(false);
```

传给 `OfficeScene` 和 `refresh()`：

```ts
onOpenOfficeNavigator: () => setOfficeNavigatorOpen(true),
```

- [ ] **Step 2: 渲染弹窗**

弹窗标题为“办公室导航”。包含：

- 董事长办公室按钮：如果存在 company conversation，点击 `onSelectConversation(companyOfficeConversation.id)`。
- 团队办公室列表：复用 `projectGroups`。
- 创建团队按钮：调用 `onCreateConversation()`。
- 关闭按钮。

- [ ] **Step 3: 样式**

新增 `.pixel-office-navigator-modal`、`.pixel-office-navigator-card`、`.pixel-office-navigator-list` 样式，保持紧凑，不遮挡太多场景。

- [ ] **Step 4: 构建验证**

Run: `npm --prefix web run build`

Expected: 构建成功。

## Task 3: 提交

**Files:**
- Modify: `web/src/components/pixel-office/officeScene.ts`
- Modify: `web/src/components/PixelOfficeScene.tsx`
- Modify: `web/src/styles/pixel-office.css`

- [ ] **Step 1: 检查状态**

Run: `git status --short`

Expected: 只包含上述三个源文件和本计划文档。

- [ ] **Step 2: 提交实现**

```bash
git add web/src/components/pixel-office/officeScene.ts web/src/components/PixelOfficeScene.tsx web/src/styles/pixel-office.css
git commit -m "feat: add chairman patrol interactions"
```

## 自审

- 覆盖门口导航、办公室切换、员工靠近气泡。
- 不新增后端接口。
- 不新增角色资产。
- 不改变现有员工点击详情卡行为。
- 构建验证作为完成门槛。
