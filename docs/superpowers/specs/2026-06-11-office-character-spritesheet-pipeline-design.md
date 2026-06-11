# 像素办公室角色精灵表管线设计

## 目标

把像素办公室角色资产从零散单张 PNG 升级为专业游戏资产管线：每个形象维护一张连续动作源精灵表和一份 manifest，由脚本裁剪、校验并导出前端可播放的帧序列。最终覆盖普通员工、董事长助理、董事长全部 15 个形象，提高移动、工作、打瞌睡、被教育等动作的帧率和连贯性。

## 背景

当前资产以 `character-<appearance>-<pose>.png` 和 `workstation-<appearance>-<state>.png` 为主。这个模式能快速补图，但同一角色的不同动作经常来自不同生成批次，容易出现发型、比例、服装、脚底锚点和像素风格不连续的问题。后续继续逐张补图会扩大这种不一致。

已确认的形象集合：

- 普通员工：`style-01` 到 `style-08`
- 董事长助理：`assistant-01` 到 `assistant-04`
- 董事长：`chairman-01` 到 `chairman-03`

## 核心原则

- 同一形象的新增动作必须来自同一张源精灵表，不能再用不同批次的单张 PNG 拼动作。
- 源精灵表是美术主资产，裁剪后的单帧 PNG 或 atlas metadata 是前端消费产物。
- 每个动作必须有明确帧数、帧率、行列位置和脚底锚点。
- 入库前必须自动校验透明边距、帧尺寸、非透明边界、锚点稳定和必需动作完整性。
- 缺少某个真实动作时，只能回落到该形象自己的静态图或低帧动作，不能回落到其他形象或通用人物图。
- 前端动画选择必须按 `appearance + action + direction/state` 查找，不能在状态判断里直接引用通用角色图。

## 资产目录

新增源资产目录：

```text
web/public/assets/office-sprites/sheets/
```

每个形象包含：

```text
character-style-01-sheet.png
character-style-01-sheet.json
```

裁剪导出产物继续放在现有目录，保持前端静态资源路径简单：

```text
web/public/assets/office-sprites/character-style-01-walk-s-01.png
web/public/assets/office-sprites/character-style-01-walk-s-02.png
web/public/assets/office-sprites/character-style-01-working-01.png
```

后续如果 atlas 方案稳定，可以改为：

```text
web/public/assets/office-sprites/atlases/character-style-01.png
web/public/assets/office-sprites/atlases/character-style-01.json
```

首期优先导出单帧 PNG，降低前端改造风险。

## 精灵表规格

首期统一使用 `256x256` 单格，透明背景。每张源表宽度为 `6 * 256 = 1536`，高度按动作行数决定。每格主体居中，非透明像素距离格子四边至少 `24px`，整张表外边不允许有非透明像素贴边。

动作行规范：

| 行 | 动作 | 帧数 | 帧率 | 说明 |
|---|---|---:|---:|---|
| 0 | `idle` | 4 | 6 fps | 站立待机，轻微呼吸或眨眼 |
| 1 | `walk-s` | 6 | 10 fps | 向下/正面行走 |
| 2 | `walk-w` | 6 | 10 fps | 向左行走 |
| 3 | `walk-n` | 6 | 10 fps | 向上/背面行走 |
| 4 | `working` | 4 | 6 fps | 工作/敲键盘/专注动作 |
| 5 | `drowsy` | 4 | 4 fps | 打瞌睡，头部下沉或闭眼，不程序化画脸 |
| 6 | `scolded` | 4 | 8 fps | 被教育/挨批反应，身体轻微抖动或低头 |

`walk-e` 默认由 `walk-w` 水平镜像生成，除非 manifest 显式声明 `walk-e` 独立存在。

## Manifest 格式

```json
{
  "version": 1,
  "appearance": "style-01",
  "frameSize": 256,
  "padding": 24,
  "anchor": {
    "x": 128,
    "y": 220
  },
  "mirror": {
    "walk-e": "walk-w"
  },
  "actions": {
    "idle": { "row": 0, "frames": 4, "fps": 6 },
    "walk-s": { "row": 1, "frames": 6, "fps": 10 },
    "walk-w": { "row": 2, "frames": 6, "fps": 10 },
    "walk-n": { "row": 3, "frames": 6, "fps": 10 },
    "working": { "row": 4, "frames": 4, "fps": 6 },
    "drowsy": { "row": 5, "frames": 4, "fps": 4 },
    "scolded": { "row": 6, "frames": 4, "fps": 8 }
  }
}
```

字段说明：

- `version`：manifest 结构版本，首期为 `1`。
- `appearance`：必须等于文件名里的形象 ID。
- `frameSize`：单格像素尺寸，首期固定为 `256`。
- `padding`：非透明像素到单格边缘的最低安全距离。
- `anchor`：脚底锚点，裁剪导出和前端视觉对齐都以它为准。
- `mirror`：声明可镜像复用的动作。
- `actions`：动作行、帧数和帧率。

## 生成策略

每个形象先基于该形象当前质量最高的 standing、walking 和 workstation 参考图生成完整源精灵表。提示词必须锁定同一角色身份：发型轮廓、年龄感、性别气质、服装、表情基调、桌面摆件和头身比例。状态变化只能改变姿态、表情和动作节奏，不能换人。

首批打样：

- `style-01`
- `style-02`

打样通过后按同一 prompt 模板扩展到剩余 13 个形象。

## 裁剪和校验脚本

新增脚本：

```text
scripts/office_spritesheets/export_character_sheet.py
scripts/office_spritesheets/validate_character_sheet.py
```

`validate_character_sheet.py` 负责：

- 读取 PNG 和 manifest。
- 校验表尺寸和动作行列是否匹配。
- 校验每个必需动作都存在。
- 校验每格非透明像素到边界的距离不小于 manifest `padding`。
- 校验同一动作内脚底锚点相对稳定，允许误差不超过 `6px`。
- 校验每格不是空白图。
- 输出中文错误信息，方便美术和开发定位。

`export_character_sheet.py` 负责：

- 从源表按 manifest 裁剪每帧。
- 去掉多余透明区域时保留统一画布和锚点，不硬裁人物边缘。
- 导出命名规范的单帧 PNG。
- 可选生成 `character-animation-manifest.json`，供前端加载动画序列。

## 前端播放协议

新增动画概念：

```ts
type CharacterAnimationAction =
  | 'idle'
  | 'walk-s'
  | 'walk-e'
  | 'walk-w'
  | 'walk-n'
  | 'working'
  | 'drowsy'
  | 'scolded';
```

前端根据 actor 当前状态选择 action：

- 移动中：`walk-<direction>`
- 站立/用户角色：`idle`
- 工作中：`working`
- 心情为 `打瞌睡`：`drowsy`
- 被教育窗口内：`scolded`

贴图选择顺序：

1. 优先使用 `appearance + action` 的高帧序列。
2. `walk-e` 可以使用 `walk-w` 镜像序列。
3. 如果动作缺失，回落到同一 `appearance` 的旧单帧图。
4. 如果同一 `appearance` 静态图也缺失，才回落到 `style-01-standing`，并在测试中覆盖这种兜底。

## 与旧资产关系

旧的单帧 PNG 暂时保留，作为未完成形象的回退资源。新增高帧动画不再直接手工追加 `character-style-02-walking-step.png` 这类孤立补帧；所有新增动作帧必须从源精灵表导出。

已经存在的 `style-02-walking-step` 可以保留，但后续 `style-02` 精灵表完成后应由 sheet 导出的序列替代它在前端的优先级。

## 测试和验收

工程验收：

- `npm --prefix web run build` 通过。
- `go test ./...` 在发布前通过。
- 精灵表校验脚本对首批形象返回成功。
- 前端测试覆盖动画序列选择、同形象回退、`walk-e` 镜像、打瞌睡和被教育动作选择。

美术验收：

- 同一形象所有动作看起来是同一个人。
- 行走循环脚步连续，没有明显跳帧、缩放抖动或脚底漂移。
- 工作和打瞌睡动作不是程序化涂脸，而是真实姿态帧。
- 被教育动作有连续反应，不再只是单张静态图。
- 非透明像素不贴边，主体安全边距达标。

## 实施顺序

1. 建立 manifest schema、校验脚本和导出脚本。
2. 前端增加高帧动画 manifest 加载和序列选择，保留旧图回退。
3. 生成并入库 `style-01`、`style-02` 源精灵表。
4. 裁剪导出首批帧并接入前端。
5. 浏览器验证办公室里移动、工作、打瞌睡、被教育动作。
6. 扩展到所有普通员工、助理和董事长形象。

## 风险和处理

- 生成模型可能让同一角色在一张表内漂移：先做 2 个角色打样，prompt 锁定身份，再批量扩展。
- 透明边缘可能有底色残留：导出前使用透明源图或专门去色脚本，校验透明边缘。
- 前端 atlas 改造风险较大：首期导出单帧 PNG，后续再切 atlas。
- 单张表一次生成失败成本高：允许同一角色按动作分组生成源行，但入库前必须拼成统一源表并通过连续性审查。
