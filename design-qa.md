# 公司通讯团队工具栏设计 QA

## 对比基准

- 视觉源：`/var/folders/hc/znk1yx_53q5c4r35l5zt4y440000gn/T/codex-clipboard-5b19f6a5-d0f7-42ba-ae47-b8281375a1db.png`
- 实现截图：`/Users/lucheng/.codex/visualizations/2026/08/07/019fd9b8-25b5-74d1-acec-16a5f8a5897a/company-communication-team-tool-rail-final.png`
- 向左展开截图：`/Users/lucheng/.codex/visualizations/2026/08/07/019fd9b8-25b5-74d1-acec-16a5f8a5897a/company-communication-team-tool-rail-open-left.png`
- 工具栏局部：`/Users/lucheng/.codex/visualizations/2026/08/07/019fd9b8-25b5-74d1-acec-16a5f8a5897a/company-communication-team-tool-rail-focused.png`
- 同图对比：`/Users/lucheng/.codex/visualizations/2026/08/07/019fd9b8-25b5-74d1-acec-16a5f8a5897a/company-communication-team-tool-rail-comparison.png`
- 实现视口：1280 × 720 CSS px，devicePixelRatio 1
- 视觉源像素：192 × 1790
- 实现全图像素：1280 × 720
- 实现工具栏像素：64 × 632；同图对比时按高度等比放大并居中到 192 × 1790
- 状态：公司通讯、公司内、开发团队群聊，团队内容区收起，右侧工具栏常驻

## Findings

- 未发现仍需处理的 P0、P1 或 P2 问题。
- 视觉源显示旧设计只有一个“团队”入口并留下大量无效空白；实现按用户指定改为“状态 / 文件 / 终端”三个直接入口，信息密度与 Codex 式右侧工具栏一致。
- 三个入口均使用独立生成的像素 PNG，不使用文字字符、CSS 图形或通用占位图标。

## 必查视觉表面

- 字体与排版：沿用现有公司通讯字体、字重和 10px 工具栏标签；三个标签均可完整显示，没有截断或换行。
- 间距与布局节奏：工具栏固定 64px，图标与文字纵向排列；入口之间使用 2px 间距，收起时聊天区获得剩余宽度。
- 色彩与视觉令牌：按钮背景、边框、悬停和选中状态均复用办公室主题变量；新图标沿用暖金、奶油、深棕和藏蓝配色。
- 图片质量与资产：三张图标均为 256 × 256 透明 PNG，透明角有效，主体居中并保留安全边距；在 38px 显示尺寸下仍可辨识。
- 文案与内容：入口直接标记为“状态 / 文件 / 终端”，删除含糊的二级“团队”入口。

## 交互与响应式

- 点击“文件”会展开真实项目文件区，再次点击会收起。
- 点击“终端”会展开真实项目终端；“状态”同样打开团队状态区。
- 内容面板固定从最右侧工具栏的左边展开，工具栏始终贴在窗口右侧。
- 当前入口使用 `aria-pressed` 表示选中；再次点击当前入口可关闭内容区。
- 820 × 900 视口下 `scrollWidth = innerWidth = 820`，无横向溢出，工具栏保持 64px。
- 浏览器日志只有 Vite、React DevTools 和 Phaser 的开发信息，无 error 或 warning。

## 构建与测试说明

- 当前主工作区已直接通过 `npm --prefix web run build`。
- 团队工具栏与团队上下文的交互测试已单独通过。

## Comparison History

- 第一轮即满足用户指定结构，未发现需要返工的 P0、P1 或 P2 差异。
- 同图证据左侧为旧单一“团队”入口，右侧为新的三个独立工具入口。

## Follow-up Polish

- 无阻塞项。

final result: passed
