# 公司作战地图与团队看板设计 QA

## 对照条件

- 参考稿：`/Users/lucheng/.codex/generated_images/019fcb84-c4ac-7780-b9c3-cca8d04b1d09/exec-c70777ea-d9c7-4ac5-898f-cd8d88e15810.png`
- 公司看板截图：`/Users/lucheng/.codex/visualizations/2026/08/10/team-task-board-company.png`
- 团队看板截图：`/Users/lucheng/.codex/visualizations/2026/08/10/team-task-board-team.png`
- 同屏对照图：`/Users/lucheng/.codex/visualizations/2026/08/10/team-task-board-comparison.png`
- 浏览器与视口：Codex 内置浏览器，1440 × 1024

## 检查结果

- P0：未发现。公司任务创建、自动派发、成员开始处理、提交结果与证据、董事长验收的主流程可完成。
- P1：未发现。董事长视图保持“团队行 × 状态列”，团队视图保持完整五列；团队隔离、分层验收和中文可关闭错误弹窗均已验证。
- P2：已修复同名团队难以辨识的问题，在团队行和选择器中显示稳定团队编号；已增加成员“确认开始处理”和“提交待验收”的明确操作入口。
- 视觉：沿用现有像素办公室的木质、纸张、暖色和硬边框语言；标题、工具栏、状态色、任务卡和空态层级清晰，无裁切、溢出或遮挡。
- 浏览器控制台：0 条 error，0 条 warn。
- 说明：对照稿使用高密度演示数据，实测截图使用当前真实数据，因此卡片密度不同，不属于布局偏差。

---

# Codex 风格 Git Diff 设计 QA

## 对比基准

- 视觉源：`/var/folders/hc/znk1yx_53q5c4r35l5zt4y440000gn/T/codex-clipboard-8572b44a-56ef-4f73-8357-1cd97045a5f7.png`
- 初始实现问题截图：`/var/folders/hc/znk1yx_53q5c4r35l5zt4y440000gn/T/codex-clipboard-8463b26b-4260-485f-bd7a-168735a8e953.png`
- 最终实现全图：`/Users/lucheng/.codex/visualizations/2026/08/07/019fd9b8-25b5-74d1-acec-16a5f8a5897a/codex-style-diff-final.png`
- 最终实现局部：`/Users/lucheng/.codex/visualizations/2026/08/07/019fd9b8-25b5-74d1-acec-16a5f8a5897a/codex-style-diff-final-region.png`
- 同图对比：`/Users/lucheng/.codex/visualizations/2026/08/07/019fd9b8-25b5-74d1-acec-16a5f8a5897a/codex-diff-final-comparison.png`
- 实现视口：1280 × 720 CSS px，devicePixelRatio 1
- 视觉源像素：1766 × 1336
- 实现全图像素：1280 × 720
- 实现局部像素：440 × 420
- 状态：公司通讯、公司内、开发团队、Git 未提交、首个文件 Diff 展开

## Findings

- 未发现仍需处理的 P0、P1 或 P2 问题。
- 结构化渲染已隐藏 `diff --git`、`index`、文件头和 hunk 头等原始补丁文本，只呈现代码行。
- 真实源码行号、浅绿新增块、浅红删除块、左侧语义色和“未修改行”分隔已经与 Codex 参考的核心层级一致。
- 文件摘要区新增 `+新增 / -删除` 统计，展开和收起仍保持可操作。

## 必查视觉表面

- 字体与排版：代码继续使用现有等宽字体；侧栏宽度只有约 420px，因此字号与可视行数比 Codex 主审查面板更紧凑，但没有换行破坏、重叠或错误截断。
- 间距与布局节奏：行号栏固定 52px，代码区保持连续行高；未修改区使用独立浅灰分隔条；文件摘要与 Diff 区之间没有多余补丁头。
- 色彩与视觉令牌：普通代码为白底，新增为浅绿、删除为浅红，行号和左侧语义线同步变色；对比度满足当前浅色办公室主题。
- 图片质量与资产：本组件不需要自定义图片资产；没有用占位图、CSS 图形或字符图标冒充参考图中的产品内容。
- 文案与内容：使用中文“× 行未修改”，并保留 `Diff`、新增/删除统计等开发者熟悉的术语。

## 交互与可访问性

- Diff 展开按钮使用 `aria-expanded` 和 `aria-controls` 表达状态，展开时显示“收起”。
- Diff 容器具有表格语义和文件路径标签；每个代码行包含新增、删除或未修改语义及旧/新行号说明。
- 未修改区当前只表示补丁中省略的上下文，不伪造可展开的完整文件内容，因此不提供无效点击控件。
- 最终浏览器检查确认原始补丁头数量为 0，新增 59 行、删除 20 行，并显示“70 行未修改”。
- 浏览器控制台无 error 或 warning。

## 构建与测试

- `npm --prefix web run build` 通过。
- `TeamHome.interaction.test.ts` 独立交互测试通过。
- 解析测试覆盖补丁头过滤、真实行号、新增/删除行和多个 hunk 之间的未修改区间。

## Comparison History

- 第一轮：初始实现直接展示深色原始 patch，并暴露 `diff --git`、`index` 和 `@@`；与 Codex 的结构化代码审查差异为 P1。
- 修正：新增统一 diff 解析，将补丁转换为代码行、行号和未修改区间；同时切换到 Codex 式浅色语义背景。
- 第二轮：结构已匹配，但文件头缺少变更统计，且展开状态仍使用装饰字符；属于 P2 细节偏差。
- 修正：补充 `+新增 / -删除` 统计，改成纯文字展开状态，移除无实际展开能力的装饰符号。
- 最终对照：无可执行的 P0、P1 或 P2 差异；侧栏宽度造成的密度差异属于预期产品约束。

## Follow-up Polish

- P3：如果后端以后提供提交前后完整文件内容，可把“未修改行”分隔升级为真正可展开的上下文控件。

final result: passed
