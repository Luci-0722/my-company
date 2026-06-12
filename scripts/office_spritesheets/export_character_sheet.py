#!/usr/bin/env python3
import argparse
import json
from pathlib import Path
from typing import Any

from PIL import Image


def load_json(path: Path) -> dict[str, Any]:
    if not path.exists():
        return {}
    with path.open("r", encoding="utf-8") as file:
        return json.load(file)


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--manifest", required=True)
    parser.add_argument("--sheet", required=True)
    parser.add_argument("--out", required=True)
    parser.add_argument("--frontend-manifest")
    args = parser.parse_args()

    manifest_path = Path(args.manifest)
    sheet_path = Path(args.sheet)
    out_dir = Path(args.out)
    out_dir.mkdir(parents=True, exist_ok=True)

    data = load_json(manifest_path)
    image = Image.open(sheet_path).convert("RGBA")
    appearance = data["appearance"]
    frame_size = data["frameSize"]
    manifest_out = out_dir / "character-animation-manifest.json"
    exported = load_json(manifest_out)
    exported[appearance] = {}

    for action, config in data["actions"].items():
        keys: list[str] = []
        for index in range(config["frames"]):
            frame = image.crop((
                index * frame_size,
                config["row"] * frame_size,
                (index + 1) * frame_size,
                (config["row"] + 1) * frame_size,
            ))
            texture_key = f"character-{appearance}-{action}-{index + 1:02d}"
            frame.save(out_dir / f"{texture_key}.png")
            keys.append(texture_key)
        exported[appearance][action] = {
            "fps": config["fps"],
            "keys": keys,
        }

    # 镜像动作不重复导出 PNG，只在前端 manifest 中复用源动作帧并标记水平翻转。
    for target_action, source_action in data.get("mirror", {}).items():
        source = exported[appearance].get(source_action)
        if not source:
            raise ValueError(f"镜像动作 {target_action} 引用的源动作不存在: {source_action}")
        exported[appearance][target_action] = {
            "fps": source["fps"],
            "keys": source["keys"],
            "flipX": True,
        }

    manifest_out.write_text(json.dumps(exported, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    if args.frontend_manifest:
        frontend_manifest_out = Path(args.frontend_manifest)
        frontend_manifest_out.parent.mkdir(parents=True, exist_ok=True)
        frontend_manifest_out.write_text(json.dumps(exported, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"导出完成: {appearance}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
