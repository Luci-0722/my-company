# 办公室 Q 版角色精灵图重画规范

## 当前问题

当前 Q 版角色精灵图存在系统性完整性问题，不适合继续靠前端参数或脚本拉伸修补：

- 多数角色脚底停在 256 画布的 y=220 附近，视觉上腿短或下半身缺失。
- 全量检查 `idle / walk-s / walk-w / walk-n / working / drowsy / scolded` 的全部导出帧，共 510 帧，旧资产全部未达到完整性门槛。
- 程序拉伸腿部会破坏像素比例、衣服褶皱和动作连续性，不能作为正式资产修复方式。

## 重画目标

每个角色必须重新绘制一套独立 Q 版动作精灵图。场景人物使用 Q 版像素小人，工卡和资料照保留精致立绘风格。

每个角色必须包含以下动作：

- `idle`：4 帧
- `walk-s`：6 帧
- `walk-w`：6 帧
- `walk-n`：6 帧
- `working`：4 帧
- `drowsy`：4 帧
- `scolded`：4 帧

## 画布和边界

- 单帧尺寸固定为 `256x256` 透明 PNG。
- 主体完整居中，不能贴边。
- 非透明像素必须保留至少 `24px` 透明安全边距。
- 头顶非透明像素建议位于 `y >= 28`。
- 脚底非透明像素建议位于 `y = 226` 附近。
- 人物有效高度建议 `>= 190px`。
- 不能为了满足 bbox 用程序硬拉、硬裁或补丁式绘制身体部位。

## 视觉要求

- 必须看到完整头发、完整脚部和鞋子。
- 下半身比例要自然，不能只有半截腿。
- 同一角色所有动作必须保持同一个人，包括发型、脸型、服装颜色、年龄感和气质。
- 行走动作可以有手脚摆动，但身体高度和脚底位置不能大幅跳动。
- 不能用旧立绘直接缩放或局部变形冒充 Q 版动作帧。

## 生成提示词约束

每个角色独立生成，不使用多人合图裁剪。

推荐提示词要点：

```text
Create a complete chibi pixel art office character sprite on a 256x256 transparent canvas.
Full body must be visible from top of hair to shoes, with complete legs and feet.
Keep at least 24 px transparent padding on every edge.
Place the feet near y=226, head top near y=28-36, centered at x=128.
Cute high quality pixel illustration, soft edges, detailed hair and office outfit.
Do not crop the head, hair, legs, shoes, hands, or clothing.
Do not use a half-body portrait composition.
Do not place the character too low or too high.
No shadow, no background, no text.
```

## 入库验收

入库前必须运行：

```bash
/Users/lucheng/.cache/codex-runtimes/codex-primary-runtime/dependencies/python/bin/python3 scripts/office_spritesheets/audit_character_integrity.py
```

验收输出：

- `tmp/office-sprite-integrity-report.json`
- `tmp/office-sprite-integrity-contact.png`

任一帧出现以下问题时不得入库：

- `头顶过近或可能缺失`
- `脚底偏高或下半身缺失`
- `人物有效高度不足`
- `透明安全边距不足`
- `缺少帧文件`

## 当前基线

旧资产审查结果为：

```text
checked=510 failed=510
```

这意味着当前 Q 版角色动作帧应作为待替换基线，不应继续做局部修补。

重画完成后的验收目标为：

```text
checked=510 failed=0
```
