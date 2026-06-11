# 像素办公室角色精灵表管线 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 建立专业角色精灵表管线，让所有办公室形象逐步使用连续动作帧，提高移动、工作、打瞌睡、被教育动作的连贯性和帧率。

**Architecture:** 先把动画资产协议从 `officeScene.ts` 抽成可测试模块，再新增 Python 精灵表校验/导出脚本，最后让 Phaser 场景按 `appearance + action` 播放高帧序列并保留同角色旧图回退。美术源资产以 `sheets/*.png + sheets/*.json` 为主，导出产物继续放在 `web/public/assets/office-sprites/`。

**Tech Stack:** TypeScript、React/Vite、Phaser、Python 3、Pillow、PNG 静态资源。

---

## 文件结构

- 创建 `web/src/components/pixel-office/officeSpriteAnimations.ts`：角色动画动作、序列注册、帧选择、镜像规则和回退逻辑。
- 修改 `web/src/components/pixel-office/officeScene.ts`：调用新模块，减少场景文件内的资产选择逻辑。
- 修改 `web/src/components/pixel-office/officeScene.spriteActions.interaction.test.ts`：覆盖高帧动画序列和旧图回退。
- 创建 `scripts/office_spritesheets/validate_character_sheet.py`：校验源精灵表和 manifest。
- 创建 `scripts/office_spritesheets/export_character_sheet.py`：从源精灵表裁剪导出单帧 PNG。
- 创建 `web/public/assets/office-sprites/sheets/`：放源精灵表和 manifest。
- 创建 `web/public/assets/office-sprites/character-animation-manifest.json`：前端可加载的导出帧清单。

---

### Task 1: 抽出动画选择模块

**Files:**
- Create: `web/src/components/pixel-office/officeSpriteAnimations.ts`
- Modify: `web/src/components/pixel-office/officeScene.ts`
- Test: `web/src/components/pixel-office/officeScene.spriteActions.interaction.test.ts`

- [ ] **Step 1: 写失败测试**

在 `web/src/components/pixel-office/officeScene.spriteActions.interaction.test.ts` 中新增导入：

```ts
import {
  characterActionFromPose,
  characterAnimationTextureKeys,
  frameKeyAtTime,
} from './officeSpriteAnimations';
```

新增断言：

```ts
if (characterActionFromPose('walking-s') !== 'walk-s') {
  throw new Error('walking-s 姿态必须映射到 walk-s 动画动作');
}

if (characterActionFromPose('scolded') !== 'scolded') {
  throw new Error('被教育姿态必须映射到 scolded 动画动作');
}

const style01WalkFrames = characterAnimationTextureKeys('style-01', 'walk-s');
if (style01WalkFrames.length < 2 || style01WalkFrames.some((key) => !key.startsWith('character-style-01-'))) {
  throw new Error('高帧行走序列必须只使用该角色自己的贴图');
}

if (frameKeyAtTime(['a', 'b', 'c'], 0, 0, 100) !== 'a') {
  throw new Error('动画第 0ms 应选择第 1 帧');
}

if (frameKeyAtTime(['a', 'b', 'c'], 101, 0, 100) !== 'b') {
  throw new Error('动画超过单帧时长后应切到下一帧');
}
```

- [ ] **Step 2: 运行测试确认失败**

Run:

```bash
npm --prefix web run build
```

Expected: TypeScript 报错，提示 `officeSpriteAnimations` 或新导出函数不存在。

- [ ] **Step 3: 创建最小实现**

创建 `web/src/components/pixel-office/officeSpriteAnimations.ts`：

```ts
import type { CharacterPose } from './officeScene';

export type CharacterAnimationAction =
  | 'idle'
  | 'walk-s'
  | 'walk-e'
  | 'walk-w'
  | 'walk-n'
  | 'working'
  | 'drowsy'
  | 'scolded';

export type CharacterAnimationDefinition = {
  keys: string[];
  fps: number;
  flipX?: boolean;
};

const legacyAnimationFrames: Record<string, Partial<Record<CharacterAnimationAction, CharacterAnimationDefinition>>> = {
  'style-01': {
    'walk-s': { keys: ['character-style-01-walking-s', 'character-style-01-walking-step'], fps: 10 },
    'walk-w': { keys: ['character-style-01-walking-w', 'character-style-01-walking-step'], fps: 10 },
    'walk-e': { keys: ['character-style-01-walking-e', 'character-style-01-walking-step'], fps: 10 },
    'walk-n': { keys: ['character-style-01-walking-n', 'character-style-01-walking-step'], fps: 10 },
    scolded: { keys: ['character-style-01-scolded', 'character-style-01-standing'], fps: 8 },
  },
  'style-02': {
    'walk-s': { keys: ['character-style-02-walking-s', 'character-style-02-walking-step'], fps: 10 },
    'walk-w': { keys: ['character-style-02-walking-w', 'character-style-02-walking-step'], fps: 10 },
    'walk-e': { keys: ['character-style-02-walking-e', 'character-style-02-walking-step'], fps: 10 },
    'walk-n': { keys: ['character-style-02-walking-n', 'character-style-02-walking-step'], fps: 10 },
  },
};

export function characterActionFromPose(pose: CharacterPose): CharacterAnimationAction {
  if (pose === 'scolded') return 'scolded';
  if (pose.endsWith('-s')) return 'walk-s';
  if (pose.endsWith('-e')) return 'walk-e';
  if (pose.endsWith('-w')) return 'walk-w';
  if (pose.endsWith('-n')) return 'walk-n';
  if (pose === 'walking' || pose === 'walking-step') return 'walk-s';
  return 'idle';
}

export function characterAnimationTextureKeys(appearance: string, action: CharacterAnimationAction) {
  return legacyAnimationFrames[appearance]?.[action]?.keys ?? [`character-${appearance}-standing`];
}

export function characterAnimationDefinition(appearance: string, action: CharacterAnimationAction): CharacterAnimationDefinition {
  return legacyAnimationFrames[appearance]?.[action] ?? { keys: characterAnimationTextureKeys(appearance, action), fps: 6 };
}

export function frameKeyAtTime(keys: string[], time: number, phase: number, frameMs: number) {
  if (keys.length <= 1) return keys[0];
  return keys[Math.floor(time / frameMs + phase) % keys.length];
}
```

- [ ] **Step 4: 接入 `officeScene.ts`**

在 `officeScene.ts` 中导入：

```ts
import {
  characterActionFromPose,
  characterAnimationDefinition,
  frameKeyAtTime,
} from './officeSpriteAnimations';
```

将角色贴图选择处改为：

```ts
const action = characterActionFromPose(pose);
const animation = characterAnimationDefinition(agentAppearance(actor.datum.agent, index), action);
actor.sprite.setTexture(frameKeyAtTime(animation.keys, this.time.now, actor.phase, 1000 / animation.fps));
```

保留现有 `characterImageFlipX` 和 `characterSpriteVisual`，避免本任务同时重写视觉边界。

- [ ] **Step 5: 运行验证**

Run:

```bash
npm --prefix web run build
```

Expected: build 通过。

- [ ] **Step 6: 提交**

```bash
git add web/src/components/pixel-office/officeSpriteAnimations.ts web/src/components/pixel-office/officeScene.ts web/src/components/pixel-office/officeScene.spriteActions.interaction.test.ts
git commit -m "feat: extract office sprite animation selection"
```

---

### Task 2: 实现精灵表 manifest 校验脚本

**Files:**
- Create: `scripts/office_spritesheets/validate_character_sheet.py`
- Create: `scripts/office_spritesheets/fixtures/valid-style-01-sheet.json`
- Create: `scripts/office_spritesheets/fixtures/invalid-missing-action.json`

- [ ] **Step 1: 写失败测试命令**

先创建 fixture JSON：

```json
{
  "version": 1,
  "appearance": "style-01",
  "frameSize": 256,
  "padding": 24,
  "anchor": { "x": 128, "y": 220 },
  "mirror": { "walk-e": "walk-w" },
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

再创建缺动作 fixture，删除 `drowsy`。

运行：

```bash
/Users/lucheng/.cache/codex-runtimes/codex-primary-runtime/dependencies/python/bin/python3 scripts/office_spritesheets/validate_character_sheet.py --manifest scripts/office_spritesheets/fixtures/invalid-missing-action.json
```

Expected: 失败，并输出中文错误 `缺少必需动作: drowsy`。

- [ ] **Step 2: 写脚本最小实现**

创建 `scripts/office_spritesheets/validate_character_sheet.py`：

```python
#!/usr/bin/env python3
import argparse
import json
from pathlib import Path

REQUIRED_ACTIONS = ["idle", "walk-s", "walk-w", "walk-n", "working", "drowsy", "scolded"]


def load_manifest(path: Path) -> dict:
    with path.open("r", encoding="utf-8") as file:
        return json.load(file)


def validate_manifest(data: dict) -> list[str]:
    errors: list[str] = []
    if data.get("version") != 1:
        errors.append("manifest version 必须为 1")
    if not data.get("appearance"):
        errors.append("缺少 appearance")
    if data.get("frameSize") != 256:
        errors.append("frameSize 必须为 256")
    actions = data.get("actions") or {}
    for action in REQUIRED_ACTIONS:
        if action not in actions:
            errors.append(f"缺少必需动作: {action}")
    return errors


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--manifest", required=True)
    args = parser.parse_args()
    errors = validate_manifest(load_manifest(Path(args.manifest)))
    if errors:
        for error in errors:
            print(error)
        return 1
    print("manifest 校验通过")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
```

- [ ] **Step 3: 运行红绿验证**

Run:

```bash
/Users/lucheng/.cache/codex-runtimes/codex-primary-runtime/dependencies/python/bin/python3 scripts/office_spritesheets/validate_character_sheet.py --manifest scripts/office_spritesheets/fixtures/invalid-missing-action.json
/Users/lucheng/.cache/codex-runtimes/codex-primary-runtime/dependencies/python/bin/python3 scripts/office_spritesheets/validate_character_sheet.py --manifest scripts/office_spritesheets/fixtures/valid-style-01-sheet.json
```

Expected: 第一个失败，第二个通过。

- [ ] **Step 4: 提交**

```bash
git add scripts/office_spritesheets
git commit -m "feat: validate office character spritesheet manifests"
```

---

### Task 3: 增加 PNG 精灵表边界校验

**Files:**
- Modify: `scripts/office_spritesheets/validate_character_sheet.py`
- Create: `scripts/office_spritesheets/fixtures/make_fixture_sheets.py`
- Create generated fixtures under `scripts/office_spritesheets/fixtures/generated/`

- [ ] **Step 1: 生成测试用 PNG**

创建 `make_fixture_sheets.py`，用 Pillow 生成两张透明 PNG：

```python
#!/usr/bin/env python3
from pathlib import Path
from PIL import Image, ImageDraw

OUT = Path(__file__).parent / "generated"
OUT.mkdir(parents=True, exist_ok=True)

def draw_sheet(path: Path, touch_edge: bool) -> None:
    image = Image.new("RGBA", (1536, 1792), (0, 0, 0, 0))
    draw = ImageDraw.Draw(image)
    for row in range(7):
        frames = 4 if row in (0, 4, 5, 6) else 6
        for col in range(frames):
            x0 = col * 256 + (0 if touch_edge and row == 5 and col == 0 else 80)
            y0 = row * 256 + 64
            draw.rectangle([x0, y0, x0 + 80, y0 + 150], fill=(120, 80, 40, 255))
    image.save(path)

draw_sheet(OUT / "valid-style-01-sheet.png", False)
draw_sheet(OUT / "invalid-touch-edge-sheet.png", True)
```

- [ ] **Step 2: 扩展校验脚本**

新增参数：

```python
parser.add_argument("--sheet")
```

新增校验：

```python
from PIL import Image

def validate_sheet_image(sheet_path: Path, data: dict) -> list[str]:
    errors: list[str] = []
    image = Image.open(sheet_path).convert("RGBA")
    frame_size = data["frameSize"]
    padding = data["padding"]
    for action, config in data["actions"].items():
        row = config["row"]
        for index in range(config["frames"]):
            crop = image.crop((index * frame_size, row * frame_size, (index + 1) * frame_size, (row + 1) * frame_size))
            bbox = crop.getchannel("A").getbbox()
            if bbox is None:
                errors.append(f"{action} 第 {index + 1} 帧为空白")
                continue
            left, top, right, bottom = bbox
            safe = min(left, top, frame_size - right, frame_size - bottom)
            if safe < padding:
                errors.append(f"{action} 第 {index + 1} 帧透明边距不足: {safe}px")
    return errors
```

- [ ] **Step 3: 运行验证**

Run:

```bash
/Users/lucheng/.cache/codex-runtimes/codex-primary-runtime/dependencies/python/bin/python3 scripts/office_spritesheets/fixtures/make_fixture_sheets.py
/Users/lucheng/.cache/codex-runtimes/codex-primary-runtime/dependencies/python/bin/python3 scripts/office_spritesheets/validate_character_sheet.py --manifest scripts/office_spritesheets/fixtures/valid-style-01-sheet.json --sheet scripts/office_spritesheets/fixtures/generated/invalid-touch-edge-sheet.png
/Users/lucheng/.cache/codex-runtimes/codex-primary-runtime/dependencies/python/bin/python3 scripts/office_spritesheets/validate_character_sheet.py --manifest scripts/office_spritesheets/fixtures/valid-style-01-sheet.json --sheet scripts/office_spritesheets/fixtures/generated/valid-style-01-sheet.png
```

Expected: 边界不足图失败，合法图通过。

- [ ] **Step 4: 提交**

```bash
git add scripts/office_spritesheets
git commit -m "feat: validate office character sheet frame bounds"
```

---

### Task 4: 实现精灵表导出脚本

**Files:**
- Create: `scripts/office_spritesheets/export_character_sheet.py`
- Modify: `scripts/office_spritesheets/fixtures/make_fixture_sheets.py`

- [ ] **Step 1: 写失败验证**

Run:

```bash
rm -rf tmp/office-sheet-export-test
/Users/lucheng/.cache/codex-runtimes/codex-primary-runtime/dependencies/python/bin/python3 scripts/office_spritesheets/export_character_sheet.py \
  --manifest scripts/office_spritesheets/fixtures/valid-style-01-sheet.json \
  --sheet scripts/office_spritesheets/fixtures/generated/valid-style-01-sheet.png \
  --out tmp/office-sheet-export-test
test -f tmp/office-sheet-export-test/character-style-01-walk-s-01.png
test -f tmp/office-sheet-export-test/character-style-01-drowsy-04.png
test -f tmp/office-sheet-export-test/character-animation-manifest.json
```

Expected: 脚本不存在，命令失败。

- [ ] **Step 2: 写导出脚本**

创建 `export_character_sheet.py`：

```python
#!/usr/bin/env python3
import argparse
import json
from pathlib import Path
from PIL import Image


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--manifest", required=True)
    parser.add_argument("--sheet", required=True)
    parser.add_argument("--out", required=True)
    args = parser.parse_args()

    manifest_path = Path(args.manifest)
    sheet_path = Path(args.sheet)
    out_dir = Path(args.out)
    out_dir.mkdir(parents=True, exist_ok=True)

    data = json.loads(manifest_path.read_text(encoding="utf-8"))
    image = Image.open(sheet_path).convert("RGBA")
    appearance = data["appearance"]
    frame_size = data["frameSize"]
    exported: dict[str, dict[str, object]] = {appearance: {}}

    for action, config in data["actions"].items():
        keys: list[str] = []
        for index in range(config["frames"]):
            frame = image.crop((index * frame_size, config["row"] * frame_size, (index + 1) * frame_size, (config["row"] + 1) * frame_size))
            name = f"character-{appearance}-{action}-{index + 1:02d}.png"
            frame.save(out_dir / name)
            keys.append(f"character-{appearance}-{action}-{index + 1:02d}")
        exported[appearance][action] = {"fps": config["fps"], "keys": keys}

    (out_dir / "character-animation-manifest.json").write_text(json.dumps(exported, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"导出完成: {appearance}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
```

- [ ] **Step 3: 运行验证**

Run:

```bash
rm -rf tmp/office-sheet-export-test
/Users/lucheng/.cache/codex-runtimes/codex-primary-runtime/dependencies/python/bin/python3 scripts/office_spritesheets/export_character_sheet.py \
  --manifest scripts/office_spritesheets/fixtures/valid-style-01-sheet.json \
  --sheet scripts/office_spritesheets/fixtures/generated/valid-style-01-sheet.png \
  --out tmp/office-sheet-export-test
test -f tmp/office-sheet-export-test/character-style-01-walk-s-01.png
test -f tmp/office-sheet-export-test/character-style-01-drowsy-04.png
test -f tmp/office-sheet-export-test/character-animation-manifest.json
```

Expected: 所有文件存在。

- [ ] **Step 4: 提交**

```bash
git add scripts/office_spritesheets
git commit -m "feat: export office character spritesheet frames"
```

---

### Task 5: 前端读取导出动画 manifest

**Files:**
- Create: `web/src/components/pixel-office/characterAnimationManifest.ts`
- Modify: `web/src/components/pixel-office/officeSpriteAnimations.ts`
- Test: `web/src/components/pixel-office/officeScene.spriteActions.interaction.test.ts`

- [ ] **Step 1: 写失败测试**

在测试中新增：

```ts
import { mergeCharacterAnimationManifest } from './characterAnimationManifest';
```

新增断言：

```ts
const merged = mergeCharacterAnimationManifest({
  'style-01': {
    'walk-s': { fps: 10, keys: ['character-style-01-walk-s-01', 'character-style-01-walk-s-02'] },
  },
});

const manifestFrames = characterAnimationTextureKeys('style-01', 'walk-s', merged);
if (manifestFrames[0] !== 'character-style-01-walk-s-01') {
  throw new Error('sheet manifest 动画帧必须优先于旧单帧回退');
}
```

- [ ] **Step 2: 创建 manifest 类型模块**

```ts
import type { CharacterAnimationAction, CharacterAnimationDefinition } from './officeSpriteAnimations';

export type CharacterAnimationManifest = Record<string, Partial<Record<CharacterAnimationAction, CharacterAnimationDefinition>>>;

export function mergeCharacterAnimationManifest(manifest: CharacterAnimationManifest): CharacterAnimationManifest {
  return manifest;
}
```

- [ ] **Step 3: 修改 `officeSpriteAnimations.ts`**

把函数签名改为：

```ts
export function characterAnimationTextureKeys(
  appearance: string,
  action: CharacterAnimationAction,
  manifest: CharacterAnimationManifest = {},
) {
  return manifest[appearance]?.[action]?.keys
    ?? legacyAnimationFrames[appearance]?.[action]?.keys
    ?? [`character-${appearance}-standing`];
}
```

`characterAnimationDefinition` 同样优先读 manifest。

- [ ] **Step 4: 运行验证**

Run:

```bash
npm --prefix web run build
```

Expected: build 通过。

- [ ] **Step 5: 提交**

```bash
git add web/src/components/pixel-office/characterAnimationManifest.ts web/src/components/pixel-office/officeSpriteAnimations.ts web/src/components/pixel-office/officeScene.spriteActions.interaction.test.ts
git commit -m "feat: load exported office character animations"
```

---

### Task 6: 接入 Phaser 预加载和播放 manifest 动画

**Files:**
- Modify: `web/src/components/pixel-office/officeScene.ts`
- Modify: `web/src/components/pixel-office/officeSpriteAnimations.ts`
- Modify: `web/public/assets/office-sprites/character-animation-manifest.json`

- [ ] **Step 1: 创建空 manifest**

```json
{}
```

保存为：

```text
web/public/assets/office-sprites/character-animation-manifest.json
```

- [ ] **Step 2: 修改 preload**

在 `preload()` 中增加：

```ts
this.load.json('character-animation-manifest', '/assets/office-sprites/character-animation-manifest.json');
```

- [ ] **Step 3: 修改 create**

在 `create()` 中读取：

```ts
this.characterAnimationManifest = mergeCharacterAnimationManifest(
  this.cache.json.get('character-animation-manifest') || {},
);
```

`OfficeScene` 增加私有字段：

```ts
private characterAnimationManifest: CharacterAnimationManifest = {};
```

- [ ] **Step 4: 修改贴图预加载**

根据 manifest 额外加载所有导出帧；如果 Phaser preload 阶段无法读取 JSON，则改为在 TypeScript 里静态导入 generated manifest。首期推荐静态导入以避免异步加载顺序问题：

```ts
import characterAnimationManifestJson from '../../../public/assets/office-sprites/character-animation-manifest.json';
```

如果 Vite 不允许从 public 静态导入，则把 manifest 移到：

```text
web/src/components/pixel-office/characterAnimationManifest.generated.json
```

并由导出脚本同步写入两个位置。

- [ ] **Step 5: 运行验证**

Run:

```bash
npm --prefix web run build
```

Expected: build 通过，Vite 能包含 manifest。

- [ ] **Step 6: 提交**

```bash
git add web/src/components/pixel-office web/public/assets/office-sprites/character-animation-manifest.json
git commit -m "feat: play office character animation manifests"
```

---

### Task 7: 生成并接入 `style-01`、`style-02` 首批源精灵表

**Files:**
- Create: `web/public/assets/office-sprites/sheets/character-style-01-sheet.png`
- Create: `web/public/assets/office-sprites/sheets/character-style-01-sheet.json`
- Create: `web/public/assets/office-sprites/sheets/character-style-02-sheet.png`
- Create: `web/public/assets/office-sprites/sheets/character-style-02-sheet.json`
- Create: exported `web/public/assets/office-sprites/character-style-01-*.png`
- Create: exported `web/public/assets/office-sprites/character-style-02-*.png`
- Modify: `web/public/assets/office-sprites/character-animation-manifest.json`

- [ ] **Step 1: 生成 `style-01` 源表**

使用 imagegen，参考：

```text
web/public/assets/office-sprites/character-style-01-standing.png
web/public/assets/office-sprites/character-style-01-walking.png
web/public/assets/office-sprites/office-character-style-reference.png
```

提示词必须包含：

```text
生成一张 7 行 x 6 列的像素办公室角色源精灵表。每格 256x256，透明背景，角色为 style-01，同一人、同一发型、同一服装、同一头身比例。动作行依次为 idle 4 帧、walk-s 6 帧、walk-w 6 帧、walk-n 6 帧、working 4 帧、drowsy 4 帧、scolded 4 帧。未使用格保持透明。每格主体居中，脚底锚点稳定，非透明像素距离格子边缘至少 24px。
```

- [ ] **Step 2: 生成 `style-02` 源表**

参考：

```text
web/public/assets/office-sprites/character-style-02-standing.png
web/public/assets/office-sprites/character-style-02-walking.png
web/public/assets/office-sprites/office-character-style-reference.png
```

提示词必须锁定 `style-02` 的长卷棕发、米色西装、白衬衫、棕色鞋。

- [ ] **Step 3: 写 manifest**

两份 manifest 使用同一结构，只改 `appearance`。

- [ ] **Step 4: 校验源表**

Run:

```bash
/Users/lucheng/.cache/codex-runtimes/codex-primary-runtime/dependencies/python/bin/python3 scripts/office_spritesheets/validate_character_sheet.py --manifest web/public/assets/office-sprites/sheets/character-style-01-sheet.json --sheet web/public/assets/office-sprites/sheets/character-style-01-sheet.png
/Users/lucheng/.cache/codex-runtimes/codex-primary-runtime/dependencies/python/bin/python3 scripts/office_spritesheets/validate_character_sheet.py --manifest web/public/assets/office-sprites/sheets/character-style-02-sheet.json --sheet web/public/assets/office-sprites/sheets/character-style-02-sheet.png
```

Expected: 两个都通过。

- [ ] **Step 5: 导出帧**

Run:

```bash
/Users/lucheng/.cache/codex-runtimes/codex-primary-runtime/dependencies/python/bin/python3 scripts/office_spritesheets/export_character_sheet.py --manifest web/public/assets/office-sprites/sheets/character-style-01-sheet.json --sheet web/public/assets/office-sprites/sheets/character-style-01-sheet.png --out web/public/assets/office-sprites
/Users/lucheng/.cache/codex-runtimes/codex-primary-runtime/dependencies/python/bin/python3 scripts/office_spritesheets/export_character_sheet.py --manifest web/public/assets/office-sprites/sheets/character-style-02-sheet.json --sheet web/public/assets/office-sprites/sheets/character-style-02-sheet.png --out web/public/assets/office-sprites
```

- [ ] **Step 6: 运行前端构建**

Run:

```bash
npm --prefix web run build
```

Expected: build 通过。

- [ ] **Step 7: 提交**

```bash
git add web/public/assets/office-sprites scripts/office_spritesheets
git commit -m "feat: add first office character spritesheets"
```

---

### Task 8: 浏览器验证办公室动画

**Files:**
- No required code files unless visual QA exposes bugs.

- [ ] **Step 1: 启动 dev server**

Run:

```bash
npm --prefix web run dev -- --port 5173
```

- [ ] **Step 2: 用 Browser 打开**

Open:

```text
http://127.0.0.1:5173
```

- [ ] **Step 3: 验证动作**

观察：

- `style-01` 或 `style-02` 移动时行走循环至少 4 帧可见。
- 打瞌睡时使用 `drowsy` 序列，不再只显示静态工位图。
- 被教育时播放 `scolded` 序列。
- 人物脚底不明显漂移，尺寸不跳。

- [ ] **Step 4: 如果有问题，修复并重测**

修复范围限制在：

```text
web/src/components/pixel-office/officeScene.ts
web/src/components/pixel-office/officeSpriteAnimations.ts
web/public/assets/office-sprites/sheets/
```

- [ ] **Step 5: 提交修复**

```bash
git add web/src/components/pixel-office web/public/assets/office-sprites
git commit -m "fix: stabilize office character spritesheet playback"
```

---

### Task 9: 扩展到全部 15 个形象

**Files:**
- Add sheets, manifests, exported frames for:
  - `style-03` 到 `style-08`
  - `assistant-01` 到 `assistant-04`
  - `chairman-01` 到 `chairman-03`
- Modify: `web/public/assets/office-sprites/character-animation-manifest.json`

- [ ] **Step 1: 按角色分批生成**

每批最多 3 个形象，避免一次提交过大：

```text
批次 1: style-03, style-04, style-05
批次 2: style-06, style-07, style-08
批次 3: assistant-01, assistant-02, assistant-03
批次 4: assistant-04, chairman-01, chairman-02
批次 5: chairman-03
```

- [ ] **Step 2: 每批校验**

对每个形象运行：

```bash
/Users/lucheng/.cache/codex-runtimes/codex-primary-runtime/dependencies/python/bin/python3 scripts/office_spritesheets/validate_character_sheet.py --manifest <manifest> --sheet <sheet>
```

- [ ] **Step 3: 每批导出**

对每个形象运行：

```bash
/Users/lucheng/.cache/codex-runtimes/codex-primary-runtime/dependencies/python/bin/python3 scripts/office_spritesheets/export_character_sheet.py --manifest <manifest> --sheet <sheet> --out web/public/assets/office-sprites
```

- [ ] **Step 4: 每批构建**

Run:

```bash
npm --prefix web run build
```

Expected: build 通过。

- [ ] **Step 5: 每批提交**

```bash
git add web/public/assets/office-sprites
git commit -m "feat: add office spritesheets batch <n>"
```

---

### Task 10: 完成审计

**Files:**
- No new files required.

- [ ] **Step 1: 列出全部形象**

Run:

```bash
python3 - <<'PY'
appearances = [*(f"style-{i:02d}" for i in range(1, 9)), *(f"assistant-{i:02d}" for i in range(1, 5)), *(f"chairman-{i:02d}" for i in range(1, 4))]
for item in appearances:
    print(item)
PY
```

- [ ] **Step 2: 检查每个形象 sheet 和 manifest 存在**

Run:

```bash
for id in style-01 style-02 style-03 style-04 style-05 style-06 style-07 style-08 assistant-01 assistant-02 assistant-03 assistant-04 chairman-01 chairman-02 chairman-03; do
  test -f "web/public/assets/office-sprites/sheets/character-$id-sheet.png" || exit 1
  test -f "web/public/assets/office-sprites/sheets/character-$id-sheet.json" || exit 1
done
```

- [ ] **Step 3: 检查每个形象必需动作导出帧存在**

Run:

```bash
for id in style-01 style-02 style-03 style-04 style-05 style-06 style-07 style-08 assistant-01 assistant-02 assistant-03 assistant-04 chairman-01 chairman-02 chairman-03; do
  for action in idle walk-s walk-w walk-n working drowsy scolded; do
    test -f "web/public/assets/office-sprites/character-$id-$action-01.png" || exit 1
  done
done
```

- [ ] **Step 4: 全量校验**

Run:

```bash
for id in style-01 style-02 style-03 style-04 style-05 style-06 style-07 style-08 assistant-01 assistant-02 assistant-03 assistant-04 chairman-01 chairman-02 chairman-03; do
  /Users/lucheng/.cache/codex-runtimes/codex-primary-runtime/dependencies/python/bin/python3 scripts/office_spritesheets/validate_character_sheet.py \
    --manifest "web/public/assets/office-sprites/sheets/character-$id-sheet.json" \
    --sheet "web/public/assets/office-sprites/sheets/character-$id-sheet.png" || exit 1
done
```

- [ ] **Step 5: 构建**

Run:

```bash
npm --prefix web run build
```

Expected: build 通过。

- [ ] **Step 6: 记录未完成风险**

如果任何形象未完成，不允许标记总目标完成；继续补齐对应形象或明确记录阻塞原因。
