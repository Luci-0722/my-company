#!/usr/bin/env python3
import argparse
import json
from pathlib import Path
from typing import Any

from PIL import Image

REQUIRED_ACTIONS = ["idle", "walk-s", "walk-w", "walk-n", "working", "drowsy", "scolded"]


def load_manifest(path: Path) -> dict[str, Any]:
    with path.open("r", encoding="utf-8") as file:
        return json.load(file)


def validate_manifest(data: dict[str, Any]) -> list[str]:
    errors: list[str] = []
    if data.get("version") != 1:
        errors.append("manifest version 必须为 1")
    if not data.get("appearance"):
        errors.append("缺少 appearance")
    if data.get("frameSize") != 256:
        errors.append("frameSize 必须为 256")
    if not isinstance(data.get("padding"), int) or data.get("padding") < 0:
        errors.append("padding 必须为非负整数")
    anchor = data.get("anchor")
    if not isinstance(anchor, dict) or not isinstance(anchor.get("x"), int) or not isinstance(anchor.get("y"), int):
        errors.append("anchor 必须包含整数 x 和 y")
    actions = data.get("actions") or {}
    if not isinstance(actions, dict):
        errors.append("actions 必须是对象")
        actions = {}
    for action in REQUIRED_ACTIONS:
        if action not in actions:
            errors.append(f"缺少必需动作: {action}")
            continue
        config = actions[action]
        if not isinstance(config, dict):
            errors.append(f"{action} 配置必须是对象")
            continue
        if not isinstance(config.get("row"), int) or config.get("row") < 0:
            errors.append(f"{action} row 必须为非负整数")
        if not isinstance(config.get("frames"), int) or config.get("frames") <= 0:
            errors.append(f"{action} frames 必须为正整数")
        if not isinstance(config.get("fps"), int) or config.get("fps") <= 0:
            errors.append(f"{action} fps 必须为正整数")
    return errors


def validate_sheet_image(sheet_path: Path, data: dict[str, Any]) -> list[str]:
    errors: list[str] = []
    image = Image.open(sheet_path).convert("RGBA")
    frame_size = data["frameSize"]
    padding = data["padding"]
    actions = data["actions"]
    for action, config in actions.items():
        row = config["row"]
        for index in range(config["frames"]):
            crop = image.crop((
                index * frame_size,
                row * frame_size,
                (index + 1) * frame_size,
                (row + 1) * frame_size,
            ))
            bbox = crop.getchannel("A").getbbox()
            if bbox is None:
                errors.append(f"{action} 第 {index + 1} 帧为空白")
                continue
            left, top, right, bottom = bbox
            safe_padding = min(left, top, frame_size - right, frame_size - bottom)
            if safe_padding < padding:
                errors.append(f"{action} 第 {index + 1} 帧透明边距不足: {safe_padding}px")
    return errors


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--manifest", required=True)
    parser.add_argument("--sheet")
    args = parser.parse_args()
    manifest = load_manifest(Path(args.manifest))
    errors = validate_manifest(manifest)
    if args.sheet and not errors:
        errors.extend(validate_sheet_image(Path(args.sheet), manifest))
    if errors:
        for error in errors:
            print(error)
        return 1
    print("manifest 校验通过")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
