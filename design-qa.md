# 公司通讯团队侧栏设计 QA

## 对比基准

- 视觉源：`/Users/lucheng/.codex/generated_images/019fd9b8-25b5-74d1-acec-16a5f8a5897a/exec-e08ac685-05e9-495f-aa72-6b987525251f.png`
- 实现截图：`/Users/lucheng/.codex/visualizations/2026/08/07/019fd9b8-25b5-74d1-acec-16a5f8a5897a/company-communication-team-sidebar-implementation.png`
- 全屏对比：`/Users/lucheng/.codex/visualizations/2026/08/07/019fd9b8-25b5-74d1-acec-16a5f8a5897a/company-communication-team-sidebar-comparison.png`
- 右侧栏局部对比：`/Users/lucheng/.codex/visualizations/2026/08/07/019fd9b8-25b5-74d1-acec-16a5f8a5897a/company-communication-team-sidebar-focused-comparison.png`
- 视口：1440 × 1024 CSS px
- 视觉源像素：1487 × 1058，等比缩放并居中补齐为 1440 × 1024 后比较
- 实现像素：1440 × 1024，devicePixelRatio 1
- 状态：团队办公室打开“公司通讯”，公司内通讯，开发团队群聊，右侧“状态”页签展开

## 全屏对比结论

- 信息架构与视觉源一致：左侧团队和成员目录、中间聊天、右侧独立团队工作区。
- 右侧栏与聊天之间有明确分隔，默认常驻，可拖动调整宽度，也可收起为窄轨入口。
- 实现沿用现有公司装饰主题、真实员工头像和实时团队数据，没有复制视觉稿中的虚构状态或另造一套 UI 皮肤。
- 公司内/公司外切换、返回办公室、聊天输入区均保持在原有位置，没有被侧栏遮挡。

## 局部对比结论

- 字体与排版：标题、页签、团队摘要、成员姓名、岗位、任务、状态和待处理信息层级完整；字号与现有公司通讯页面一致。
- 间距与布局节奏：右栏采用连续面板和行分隔，没有卡片套卡片；成员行密度适合长列表。
- 色彩与视觉令牌：使用现有装饰主题变量、状态色和边框颜色；选中页签沿用主题强调色。
- 图片质量与资产：团队图标和员工头像均使用现有像素资产，没有 CSS 拼图、占位图或伪造图标。
- 文案与内容：页签为“状态 / 文件 / 终端”，团队、项目、成员状态和待审批数量均来自当前会话数据。

## 对比历史

### 第一次对比

- [P2] 空闲员工任务行为空白。
  - 证据：`company-communication-team-sidebar-focused-comparison-before-task-fallback.png` 中实现侧成员行只有岗位与状态，视觉上像任务数据缺失。
  - 修复：当运行记录没有可展示任务时，明确显示“等待任务”。

### 修复后对比

- 证据：`company-communication-team-sidebar-focused-comparison.png` 中六名成员均显示“等待任务”，任务层级与视觉源一致。
- 未发现仍需处理的 P0、P1 或 P2 问题。

## 交互与控制台检查

- 已验证公司通讯入口只保留“公司通讯 / 公司管理”，不再显示独立“团队管理”。
- 已验证右侧“文件”和“终端”页签加载真实工作区，并可切回“状态”。
- 已验证收起、重新展开和拖动改变侧栏宽度。
- 已验证从 nocode_go 切换到 relay-claw-new 后，右栏项目上下文同步更新。
- 已验证 820 × 900 视口无横向溢出，侧栏以覆盖层展示，收起后聊天输入区仍可见。
- 最终浏览器会话无 error 或 warning 控制台日志。

## 后续微调

- 视觉稿的外框装饰强度高于当前产品主题；本次保留现有主题系统，未将生成稿的重装饰边框硬编码进公司通讯页面。

final result: passed
