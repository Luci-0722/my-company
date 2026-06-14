#!/usr/bin/env python3
import argparse
import json
from pathlib import Path
from typing import Any

from PIL import Image, ImageDraw


def load_json(path: Path) -> dict[str, Any]:
    with path.open("r", encoding="utf-8") as file:
        return json.load(file)


def alpha_bbox(path: Path) -> tuple[int, int, int, int] | None:
    image = Image.open(path).convert("RGBA")
    return image.getchannel("A").point(lambda alpha: 255 if alpha > 8 else 0).getbbox()


def character_order(appearances: list[str]) -> list[str]:
    preferred = [
        "assistant-01",
        "assistant-02",
        "assistant-03",
        "assistant-04",
        "chairman-01",
        "chairman-02",
        "chairman-03",
    ] + [f"style-{index:02d}" for index in range(1, 9)]
    rank = {appearance: index for index, appearance in enumerate(preferred)}
    return sorted(appearances, key=lambda appearance: (rank.get(appearance, 999), appearance))


def character_frame_path(assets_dir: Path, appearance: str, action: str, frame_index: int) -> Path:
    key = f"character-{appearance}-{action}-{frame_index:02d}"
    return assets_dir / "characters" / appearance / action / f"{key}.png"


def frame_issues(
    bbox: tuple[int, int, int, int] | None,
    *,
    canvas_size: int,
    padding: int,
    target_bottom: int,
    min_height: int,
) -> list[str]:
    if bbox is None:
        return ["空白帧"]
    left, top, right, bottom = bbox
    issues: list[str] = []
    if min(left, top, canvas_size - right, canvas_size - bottom) < padding:
        issues.append("透明安全边距不足")
    if top < padding:
        issues.append("头顶过近或可能缺失")
    if bottom < target_bottom:
        issues.append("脚底偏高或下半身缺失")
    if bottom - top < min_height:
        issues.append("人物有效高度不足")
    return issues


def audit_frames(
    assets_dir: Path,
    manifest: dict[str, Any],
    *,
    padding: int,
    target_bottom: int,
    min_height: int,
) -> list[dict[str, Any]]:
    results: list[dict[str, Any]] = []
    for appearance in character_order(list(manifest.keys())):
        actions = manifest[appearance]
        for action in sorted(actions.keys()):
            if actions[action].get("flipX"):
                continue
            frame_count = len(actions[action].get("keys") or [])
            for frame_index in range(1, frame_count + 1):
                key = f"character-{appearance}-{action}-{frame_index:02d}"
                path = character_frame_path(assets_dir, appearance, action, frame_index)
                if not path.exists():
                    results.append({
                        "appearance": appearance,
                        "action": action,
                        "frame": frame_index,
                        "file": str(path),
                        "bbox": None,
                        "issues": ["缺少帧文件"],
                    })
                    continue
                with Image.open(path) as image:
                    width, height = image.size
                bbox = alpha_bbox(path)
                issues = frame_issues(
                    bbox,
                    canvas_size=width,
                    padding=padding,
                    target_bottom=target_bottom,
                    min_height=min_height,
                )
                results.append({
                    "appearance": appearance,
                    "action": action,
                    "frame": frame_index,
                    "file": str(path),
                    "size": [width, height],
                    "bbox": list(bbox) if bbox else None,
                    "issues": issues,
                })
    return results


def draw_contact_sheet(
    assets_dir: Path,
    results: list[dict[str, Any]],
    out_path: Path,
    *,
    padding: int,
    target_bottom: int,
) -> None:
    scale = 2
    cell_width = 580
    cell_height = 610
    columns = 3
    appearances = character_order(sorted({result["appearance"] for result in results}))
    rows = (len(appearances) + columns - 1) // columns
    sheet = Image.new("RGBA", (columns * cell_width, rows * cell_height), (238, 230, 210, 255))
    by_appearance = {result["appearance"]: result for result in results if result["action"] == "idle"}

    for index, appearance in enumerate(appearances):
        cell_x = (index % columns) * cell_width
        cell_y = (index // columns) * cell_height
        tile = Image.new("RGBA", (cell_width, cell_height), (238, 230, 210, 255))
        draw = ImageDraw.Draw(tile)
        result = by_appearance[appearance]
        image_path = Path(result["file"])
        draw.text((10, 8), appearance, fill=(20, 20, 20, 255))

        x0, y0 = 34, 42
        draw.rectangle((x0, y0, x0 + 256 * scale, y0 + 256 * scale), outline=(90, 75, 60, 255), width=2)
        for y, color in [
            (padding, (220, 120, 40, 255)),
            (target_bottom, (190, 45, 45, 255)),
            (256 - padding, (220, 120, 40, 255)),
        ]:
            draw.line((x0, y0 + y * scale, x0 + 256 * scale, y0 + y * scale), fill=color, width=1)
        for x in [padding, 256 - padding]:
            draw.line((x0 + x * scale, y0, x0 + x * scale, y0 + 256 * scale), fill=(160, 120, 40, 255), width=1)

        if image_path.exists():
            image = Image.open(image_path).convert("RGBA")
            tile.alpha_composite(image.resize((256 * scale, 256 * scale), Image.Resampling.NEAREST), (x0, y0))
        draw.text((10, 562), f"bbox={result.get('bbox')}", fill=(20, 20, 20, 255))
        issues = result.get("issues") or []
        draw.text(
            (10, 582),
            "、".join(issues) if issues else "边界通过",
            fill=(170, 35, 35, 255) if issues else (30, 120, 55, 255),
        )
        sheet.alpha_composite(tile, (cell_x, cell_y))

    out_path.parent.mkdir(parents=True, exist_ok=True)
    sheet.save(out_path)


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--assets-dir", default="web/public/assets/office-sprites")
    parser.add_argument("--manifest", default="web/public/assets/office-sprites/character-animation-manifest.json")
    parser.add_argument("--report", default="tmp/office-sprite-integrity-report.json")
    parser.add_argument("--contact-sheet", default="tmp/office-sprite-integrity-contact.png")
    parser.add_argument("--padding", type=int, default=24)
    parser.add_argument("--target-bottom", type=int, default=226)
    parser.add_argument("--min-height", type=int, default=190)
    args = parser.parse_args()

    assets_dir = Path(args.assets_dir)
    manifest = load_json(Path(args.manifest))
    results = audit_frames(
        assets_dir,
        manifest,
        padding=args.padding,
        target_bottom=args.target_bottom,
        min_height=args.min_height,
    )
    report_path = Path(args.report)
    report_path.parent.mkdir(parents=True, exist_ok=True)
    failed = [result for result in results if result["issues"]]
    report = {
        "summary": {
            "checked": len(results),
            "failed": len(failed),
            "passed": len(results) - len(failed),
            "padding": args.padding,
            "targetBottom": args.target_bottom,
            "minHeight": args.min_height,
        },
        "results": results,
    }
    report_path.write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    draw_contact_sheet(
        assets_dir,
        results,
        Path(args.contact_sheet),
        padding=args.padding,
        target_bottom=args.target_bottom,
    )
    print(f"审查完成: checked={len(results)} failed={len(failed)}")
    print(f"报告: {report_path}")
    print(f"审查图: {args.contact_sheet}")
    return 1 if failed else 0


if __name__ == "__main__":
    raise SystemExit(main())
