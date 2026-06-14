#!/usr/bin/env python3
import argparse
import json
from pathlib import Path
from typing import Any

from PIL import Image


ACTION_ORDER = ["idle", "walk-s", "walk-w", "walk-n", "working", "drowsy", "scolded"]


def load_json(path: Path) -> dict[str, Any]:
    with path.open("r", encoding="utf-8") as file:
        return json.load(file)


def parse_actions(value: str) -> list[str]:
    actions = [item.strip() for item in value.split(",") if item.strip()]
    unknown = [action for action in actions if action not in ACTION_ORDER]
    if unknown:
        raise ValueError(f"未知动作: {', '.join(unknown)}")
    return actions


def remove_green_background(image: Image.Image) -> Image.Image:
    image = image.convert("RGBA")
    pixels = image.load()
    for y in range(image.height):
        for x in range(image.width):
            red, green, blue, alpha = pixels[x, y]
            if alpha == 0:
                continue
            if green > 90 and green - max(red, blue) > 25:
                pixels[x, y] = (red, green, blue, 0)
            elif green > max(red, blue) + 12:
                pixels[x, y] = (red, max(red, blue), blue, alpha)
    return image


def keep_largest_alpha_component(image: Image.Image) -> Image.Image:
    image = image.convert("RGBA")
    alpha = image.getchannel("A")
    width, height = image.size
    seen = bytearray(width * height)
    alpha_values = alpha.tobytes()
    components: list[list[int]] = []

    for start, value in enumerate(alpha_values):
        if value <= 8 or seen[start]:
            continue
        stack = [start]
        seen[start] = 1
        component: list[int] = []
        while stack:
            current = stack.pop()
            component.append(current)
            x = current % width
            y = current // width
            neighbors = []
            if x > 0:
                neighbors.append(current - 1)
            if x < width - 1:
                neighbors.append(current + 1)
            if y > 0:
                neighbors.append(current - width)
            if y < height - 1:
                neighbors.append(current + width)
            for neighbor in neighbors:
                if not seen[neighbor] and alpha_values[neighbor] > 8:
                    seen[neighbor] = 1
                    stack.append(neighbor)
        components.append(component)

    if not components:
        return image
    keep = set(max(components, key=len))
    pixels = image.load()
    for index, value in enumerate(alpha_values):
        if value > 8 and index not in keep:
            pixels[index % width, index // width] = (*pixels[index % width, index // width][:3], 0)
    return image


def alpha_bbox(image: Image.Image) -> tuple[int, int, int, int]:
    bbox = image.getchannel("A").point(lambda alpha: 255 if alpha > 8 else 0).getbbox()
    if not bbox:
        raise ValueError("裁出的格子没有有效角色像素")
    return bbox


def fit_frame(
    image: Image.Image,
    *,
    frame_size: int,
    target_height: int,
    target_bottom: int,
    min_padding: int,
) -> Image.Image:
    bbox = alpha_bbox(image)
    subject = image.crop(bbox)
    width = round(subject.width * target_height / subject.height)
    height = target_height
    if width > frame_size - min_padding * 2:
        width = frame_size - min_padding * 2
        height = round(subject.height * width / subject.width)
    subject = subject.resize((width, height), Image.Resampling.LANCZOS)
    output = Image.new("RGBA", (frame_size, frame_size), (0, 0, 0, 0))
    x = (frame_size - width) // 2
    y = target_bottom - height
    output.alpha_composite(subject, (x, y))
    return output


def validate_source_cell(
    image: Image.Image,
    *,
    action: str,
    frame_index: int,
    min_height_ratio: float,
) -> None:
    left, top, right, bottom = alpha_bbox(image)
    min_height = image.height * min_height_ratio
    if bottom - top < min_height:
        raise ValueError(
            f"{action}-{frame_index + 1:02d} 源格子主体过小，可能只裁到残片: "
            f"bbox={(left, top, right, bottom)} cell={image.size} min_height={min_height:.1f}"
        )


def rebuild_sheet(assets_dir: Path, sheet_path: Path, manifest: dict[str, Any]) -> None:
    frame_size = manifest["frameSize"]
    rows = max(action["row"] for action in manifest["actions"].values()) + 1
    columns = max(action["frames"] for action in manifest["actions"].values())
    appearance = manifest["appearance"]
    sheet = Image.new("RGBA", (columns * frame_size, rows * frame_size), (0, 0, 0, 0))
    for action, config in manifest["actions"].items():
        for index in range(config["frames"]):
            frame_path = assets_dir / "characters" / appearance / action / f"character-{appearance}-{action}-{index + 1:02d}.png"
            frame = Image.open(frame_path).convert("RGBA")
            sheet.alpha_composite(frame, (index * frame_size, config["row"] * frame_size))
    sheet_path.parent.mkdir(parents=True, exist_ok=True)
    sheet.save(sheet_path)


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--appearance", required=True)
    parser.add_argument("--source", required=True)
    parser.add_argument("--sheet-manifest", required=True)
    parser.add_argument("--assets-dir", default="web/public/assets/office-sprites")
    parser.add_argument("--sheet", required=True)
    parser.add_argument("--columns", type=int, default=6)
    parser.add_argument("--rows", type=int, default=7)
    parser.add_argument("--actions", default=",".join(ACTION_ORDER))
    parser.add_argument("--source-action")
    parser.add_argument("--cell-inset", type=int, default=4)
    parser.add_argument("--min-source-height-ratio", type=float, default=0.42)
    parser.add_argument("--target-height", type=int, default=198)
    parser.add_argument("--target-bottom", type=int, default=226)
    args = parser.parse_args()

    manifest = load_json(Path(args.sheet_manifest))
    if manifest["appearance"] != args.appearance:
        raise ValueError(f"manifest appearance 不匹配: {manifest['appearance']} != {args.appearance}")

    frame_size = manifest["frameSize"]
    source = Image.open(args.source).convert("RGBA")
    cell_width = source.width / args.columns
    cell_height = source.height / args.rows
    assets_dir = Path(args.assets_dir)
    assets_dir.mkdir(parents=True, exist_ok=True)
    actions = parse_actions(args.actions)
    if args.source_action and len(actions) != 1:
        raise ValueError("--source-action 只适合一次裁一个动作")

    for action in actions:
        if action not in manifest["actions"]:
            continue
        config = manifest["actions"][action]
        row = 0 if args.source_action else config["row"]
        source_frame_count = args.columns
        if args.source_action and args.source_action != action:
            raise ValueError(f"--source-action 与 --actions 不一致: {args.source_action} != {action}")
        if source_frame_count < config["frames"]:
            raise ValueError(f"源图列数不足: {source_frame_count} < {config['frames']}")
        for index in range(config["frames"]):
            left = round(index * cell_width) + args.cell_inset
            top = round(row * cell_height) + args.cell_inset
            right = round((index + 1) * cell_width) - args.cell_inset
            bottom = round((row + 1) * cell_height) - args.cell_inset
            cell = source.crop((left, top, right, bottom))
            transparent = keep_largest_alpha_component(remove_green_background(cell))
            validate_source_cell(
                transparent,
                action=action,
                frame_index=index,
                min_height_ratio=args.min_source_height_ratio,
            )
            frame = fit_frame(
                transparent,
                frame_size=frame_size,
                target_height=args.target_height,
                target_bottom=args.target_bottom,
                min_padding=manifest["padding"],
            )
            frame_path = assets_dir / "characters" / args.appearance / action / f"character-{args.appearance}-{action}-{index + 1:02d}.png"
            frame_path.parent.mkdir(parents=True, exist_ok=True)
            frame.save(frame_path)

    rebuild_sheet(assets_dir, Path(args.sheet), manifest)
    print(f"已裁切完整角色精灵图: {args.appearance}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
