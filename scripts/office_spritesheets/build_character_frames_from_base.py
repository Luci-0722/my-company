#!/usr/bin/env python3
import argparse
import json
from pathlib import Path
from typing import Any

from PIL import Image


ACTION_VARIANTS: dict[str, list[tuple[int, int]]] = {
    "idle": [(0, 0), (0, 1), (0, 0), (0, 1)],
    "walk-s": [(0, 0), (1, 1), (0, 0), (-1, 1), (0, 0), (1, 1)],
    "walk-w": [(0, 0), (-1, 1), (0, 0), (1, 1), (0, 0), (-1, 1)],
    "walk-n": [(0, 0), (1, 1), (0, 0), (-1, 1), (0, 0), (1, 1)],
    "working": [(0, 0), (0, 1), (0, 0), (0, 1)],
    "drowsy": [(0, 1), (0, 2), (0, 1), (0, 2)],
    "scolded": [(-1, 0), (1, 0), (-1, 0), (1, 0)],
}


def load_json(path: Path) -> dict[str, Any]:
    with path.open("r", encoding="utf-8") as file:
        return json.load(file)


def shifted_frame(base: Image.Image, offset_x: int, offset_y: int) -> Image.Image:
    output = Image.new("RGBA", base.size, (0, 0, 0, 0))
    output.alpha_composite(base, (offset_x, offset_y))
    return output


def character_frame_path(assets_dir: Path, appearance: str, action: str, index: int) -> Path:
    return assets_dir / "characters" / appearance / action / f"character-{appearance}-{action}-{index + 1:02d}.png"


def rebuild_sheet(assets_dir: Path, sheet_path: Path, manifest: dict[str, Any]) -> None:
    frame_size = manifest["frameSize"]
    rows = max(action["row"] for action in manifest["actions"].values()) + 1
    columns = max(action["frames"] for action in manifest["actions"].values())
    appearance = manifest["appearance"]
    sheet = Image.new("RGBA", (columns * frame_size, rows * frame_size), (0, 0, 0, 0))
    for action, config in manifest["actions"].items():
        for index in range(config["frames"]):
            frame_path = character_frame_path(assets_dir, appearance, action, index)
            frame = Image.open(frame_path).convert("RGBA")
            sheet.alpha_composite(frame, (index * frame_size, config["row"] * frame_size))
    sheet.save(sheet_path)


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--appearance", required=True)
    parser.add_argument("--base", required=True)
    parser.add_argument("--assets-dir", default="web/public/assets/office-sprites")
    parser.add_argument("--sheet-manifest", required=True)
    parser.add_argument("--sheet", required=True)
    args = parser.parse_args()

    assets_dir = Path(args.assets_dir)
    assets_dir.mkdir(parents=True, exist_ok=True)
    manifest = load_json(Path(args.sheet_manifest))
    if manifest["appearance"] != args.appearance:
        raise ValueError(f"manifest appearance 不匹配: {manifest['appearance']} != {args.appearance}")

    base = Image.open(args.base).convert("RGBA")
    if base.size != (manifest["frameSize"], manifest["frameSize"]):
        raise ValueError(f"base 尺寸必须是 {manifest['frameSize']}x{manifest['frameSize']}: {base.size}")

    for action, config in manifest["actions"].items():
        variants = ACTION_VARIANTS.get(action)
        if not variants:
            raise ValueError(f"缺少动作偏移配置: {action}")
        for index in range(config["frames"]):
            offset_x, offset_y = variants[index % len(variants)]
            frame = shifted_frame(base, offset_x, offset_y)
            frame_path = character_frame_path(assets_dir, args.appearance, action, index)
            frame_path.parent.mkdir(parents=True, exist_ok=True)
            frame.save(frame_path)

    rebuild_sheet(assets_dir, Path(args.sheet), manifest)
    print(f"已从完整 base 生成角色动作帧: {args.appearance}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
