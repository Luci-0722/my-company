# 运行诊断图标生成记录

- 方式：内置 imagegen，未使用 CLI/API 回退。
- 参考：用户提供的运行诊断入口截图，以及 `settings-nav` 中的 `model.png`、`mcp.png`、`long-memory.png`。
- 目标：与相邻入口一致的暖色复古像素插画，使用诊断显示器、链路条形图、性能波形和放大镜表达用途；不修改布局及文案。
- 交付：`web/public/assets/settings-nav/observability.png`，等比导出为 96 × 87，保留真实 alpha。可见像素边界为 `(16,7)—(82,77)`，未贴边。
- 旧线框 SVG 已移除，可从 Git 历史恢复。

## 原始生成提示词

以下保留实际发送的英文提示词，便于复现：

```text
Use case: style-transfer. Edit target: Image 1 contains the current plain outline icon for the Chinese settings item '运行诊断'. Replace that icon with a richly drawn pixel-art icon matching Images 2, 3 and 4, which are STYLE REFERENCES from the adjacent settings menu. Deliver ONLY the isolated replacement icon, not the screenshot, not the label, not a UI card. Subject: one compact warm beige retro computer diagnostic monitor in slight three-quarter/isometric view, dark muted teal screen showing three clear horizontal trace bars and a tiny mint/amber performance waveform, with a small brass-rim magnifying glass integrated at the lower right. Match the reference icons' chunky 1990s game pixel clusters, crisp stair-step contours, dark brown outlines, cream highlights, ochre/brass edges, desaturated teal/olive accents and tactile shaded office-machine detail. Cohesive single object silhouette readable when displayed at 44–64 px; no overly fine text or decorative clutter. Square transparent PNG, centered with 10 percent transparent safety margins on all four sides; genuine alpha transparency, no white backdrop, no fake checkerboard, no colored tile, no letters, no logos. Keep the visual mass similar to the reference icons. This is a colored pixel illustration, not a flat vector line icon, not glossy 3D.
```

## 透明背景修正提示词

首轮输出为不透明棋盘格背景，因此没有直接接入。以下修正后，经文件 alpha 与边界检查再导出：

```text
Use case: background-extraction. Preserve this exact pixel-art retro diagnostic computer and magnifying glass unchanged. Remove the entire white/light-gray checkerboard background and replace it with GENUINE ALPHA TRANSPARENCY in the exported PNG. The checkerboard in the source is unwanted painted pixels, NOT part of the object. Output must be RGBA with transparent pixels (alpha=0) surrounding the icon; do not render any checkerboard, white rectangle, backdrop or floor. Keep the complete device and magnifier, their existing pixel contours/colors and transparent safety margins. Deliver an isolated transparent game UI icon, no text. Preserve subject only.
```
