#!/usr/bin/env python3
"""从单张 Q 版角色底图生成角色动作帧、精灵表和 manifest。"""

from __future__ import annotations

import json
from dataclasses import dataclass
from pathlib import Path

from PIL import Image, ImageDraw, ImageFilter


REPO_ROOT = Path(__file__).resolve().parents[2]
ASSET_ROOT = REPO_ROOT / "web/public/assets/office-sprites"
BASE_DIR = ASSET_ROOT / "character-bases"
STATE_BASE_DIR = ASSET_ROOT / "character-state-bases"
CHARACTER_DIR = ASSET_ROOT / "characters"
SHEET_DIR = ASSET_ROOT / "sheets"
PUBLIC_MANIFEST_PATH = ASSET_ROOT / "character-animation-manifest.json"
WEB_MANIFEST_PATH = REPO_ROOT / "web/src/components/pixel-office/characterAnimationManifest.generated.json"

FRAME_SIZE = 256
STANDING_SIZE = 512
SHEET_COLUMNS = 6
SHEET_ROWS = 7
SHEET_ACTIONS = (
    ("idle", 4, 6),
    ("walk-s", 6, 10),
    ("walk-w", 6, 10),
    ("walk-n", 6, 10),
    ("working", 4, 6),
    ("drowsy", 4, 4),
    ("scolded", 4, 8),
)
@dataclass(frozen=True)
class CharacterSpec:
    appearance: str
    standing_height: int
    standing_bottom: int
    frame_height: int
    frame_bottom: int
    walk_shift: int
    idle_shift: int
    working_shift: int
    drowsy_shift: int
    scolded_shift: int


NEW_CHARACTERS = (
    CharacterSpec("chairman-04", 404, 464, 194, 228, 10, 2, 2, 5, 8),
    CharacterSpec("chairman-05", 404, 464, 194, 228, 8, 2, 1, 6, 7),
    CharacterSpec("chairman-06", 404, 464, 194, 228, 11, 3, 3, 5, 6),
    CharacterSpec("assistant-05", 398, 464, 190, 228, 10, 2, 2, 6, 7),
    CharacterSpec("assistant-06", 398, 464, 190, 228, 10, 3, 2, 6, 5),
    CharacterSpec("assistant-07", 398, 464, 190, 228, 9, 2, 2, 5, 6),
)


def ensure_dir(path: Path) -> None:
    path.mkdir(parents=True, exist_ok=True)


def trim_subject(image: Image.Image) -> Image.Image:
    alpha = image.getchannel("A")
    bbox = alpha.getbbox()
    if not bbox:
        raise ValueError("角色底图为空")
    return image.crop(bbox)


def fit_size(subject: Image.Image, target_height: int, max_width: int) -> tuple[int, int]:
    width, height = subject.size
    scale = min(target_height / height, max_width / width)
    return max(1, round(width * scale)), max(1, round(height * scale))


def render_subject(
    subject: Image.Image,
    canvas_size: int,
    target_height: int,
    target_bottom: int,
    *,
    x_offset: float = 0,
    y_offset: float = 0,
    scale: float = 1.0,
    rotate: float = 0.0,
    squash_x: float = 1.0,
    squash_y: float = 1.0,
    shadow_scale_x: float = 1.0,
    shadow_scale_y: float = 1.0,
) -> Image.Image:
    canvas = Image.new("RGBA", (canvas_size, canvas_size), (0, 0, 0, 0))
    max_width = canvas_size - 52
    width, height = fit_size(subject, round(target_height * scale), max_width)
    width = max(1, round(width * squash_x))
    height = max(1, round(height * squash_y))
    scaled = subject.resize((width, height), Image.Resampling.NEAREST)
    if rotate:
        scaled = scaled.rotate(rotate, resample=Image.Resampling.BICUBIC, expand=True)
    left = round((canvas_size - scaled.width) / 2 + x_offset)
    top = round(target_bottom - scaled.height + y_offset)
    shadow = Image.new("RGBA", (canvas_size, canvas_size), (0, 0, 0, 0))
    shadow_width = max(20, round(width * 0.48 * shadow_scale_x))
    shadow_height = max(8, round(target_height * 0.08 * shadow_scale_y))
    shadow_left = round((canvas_size - shadow_width) / 2 + x_offset)
    shadow_top = min(canvas_size - shadow_height - 8, round(target_bottom - shadow_height * 0.6))
    ImageDraw.Draw(shadow).ellipse(
        (shadow_left, shadow_top, shadow_left + shadow_width, shadow_top + shadow_height),
        fill=(20, 28, 30, 64),
    )
    shadow = shadow.filter(ImageFilter.BoxBlur(2))
    canvas.alpha_composite(shadow)
    canvas.alpha_composite(scaled, (left, top))
    return canvas


def base_sequences(spec: CharacterSpec) -> dict[str, list[dict[str, float]]]:
    return {
        "idle": [
            {"y_offset": 0, "x_offset": 0, "scale": 1.0},
            {"y_offset": -spec.idle_shift, "x_offset": 1, "scale": 1.01},
            {"y_offset": 0, "x_offset": 0, "scale": 1.0},
            {"y_offset": -1, "x_offset": -1, "scale": 0.995},
        ],
        "walk-s": [
            {"x_offset": -spec.walk_shift, "y_offset": 0, "rotate": -4, "scale": 1.0, "shadow_scale_x": 1.1},
            {"x_offset": -spec.walk_shift / 2, "y_offset": -2, "rotate": -2, "scale": 1.01},
            {"x_offset": 0, "y_offset": 1, "rotate": 0, "scale": 0.995},
            {"x_offset": spec.walk_shift / 2, "y_offset": -2, "rotate": 2, "scale": 1.01},
            {"x_offset": spec.walk_shift, "y_offset": 0, "rotate": 4, "scale": 1.0, "shadow_scale_x": 1.1},
            {"x_offset": 0, "y_offset": 1, "rotate": 0, "scale": 0.995},
        ],
        "walk-w": [
            {"x_offset": -spec.walk_shift, "y_offset": 0, "rotate": -3, "scale": 1.0, "squash_x": 1.04},
            {"x_offset": -spec.walk_shift / 2, "y_offset": -2, "rotate": -1.5, "scale": 1.01},
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 0.995},
            {"x_offset": spec.walk_shift / 2, "y_offset": -2, "rotate": 1.5, "scale": 1.01},
            {"x_offset": spec.walk_shift, "y_offset": 0, "rotate": 3, "scale": 1.0, "squash_x": 1.04},
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 0.995},
        ],
        "walk-n": [
            {"x_offset": -spec.walk_shift * 0.6, "y_offset": -1, "rotate": -2, "scale": 0.985},
            {"x_offset": -spec.walk_shift * 0.3, "y_offset": -3, "rotate": -1, "scale": 0.99},
            {"x_offset": 0, "y_offset": -1, "rotate": 0, "scale": 0.985},
            {"x_offset": spec.walk_shift * 0.3, "y_offset": -3, "rotate": 1, "scale": 0.99},
            {"x_offset": spec.walk_shift * 0.6, "y_offset": -1, "rotate": 2, "scale": 0.985},
            {"x_offset": 0, "y_offset": -1, "rotate": 0, "scale": 0.985},
        ],
        "working": [
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": 1, "y_offset": -spec.working_shift, "rotate": -2.5, "scale": 1.0},
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": -1, "y_offset": -spec.working_shift + 1, "rotate": 2, "scale": 1.0},
        ],
        "drowsy": [
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": -1, "y_offset": spec.drowsy_shift, "rotate": -4, "scale": 0.995, "squash_y": 0.99},
            {"x_offset": -2, "y_offset": spec.drowsy_shift + 2, "rotate": -6, "scale": 0.99, "squash_y": 0.985},
            {"x_offset": -1, "y_offset": spec.drowsy_shift, "rotate": -4, "scale": 0.995, "squash_y": 0.99},
        ],
        "scolded": [
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": 2, "y_offset": spec.scolded_shift, "rotate": 5, "scale": 0.985},
            {"x_offset": 0, "y_offset": spec.scolded_shift + 1, "rotate": 3, "scale": 0.99},
            {"x_offset": -2, "y_offset": 0, "rotate": -2, "scale": 1.0},
        ],
    }


def action_sequences(spec: CharacterSpec) -> dict[str, list[dict[str, float]]]:
    sequences = base_sequences(spec)
    if spec.appearance == "chairman-04":
        sequences["idle"] = [
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": 1, "y_offset": -2, "rotate": 1.2, "scale": 1.01},
            {"x_offset": 0, "y_offset": -1, "rotate": 0, "scale": 1.005},
            {"x_offset": -1, "y_offset": 0, "rotate": -1.2, "scale": 0.998},
        ]
        sequences["drowsy"] = [
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": -3, "y_offset": 5, "rotate": -5, "scale": 0.994, "squash_y": 0.988},
            {"x_offset": -4, "y_offset": 7, "rotate": -8, "scale": 0.99, "squash_y": 0.982},
            {"x_offset": -2, "y_offset": 4, "rotate": -4, "scale": 0.995},
        ]
    elif spec.appearance == "chairman-05":
        sequences["idle"] = [
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": 0, "y_offset": -1, "rotate": -0.8, "scale": 1.005},
            {"x_offset": 1, "y_offset": 0, "rotate": 0.8, "scale": 1.0},
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 0.998},
        ]
        sequences["walk-s"] = [
            {"x_offset": -7, "y_offset": 0, "rotate": -2.5, "scale": 1.0},
            {"x_offset": -3, "y_offset": -1, "rotate": -1.2, "scale": 1.005},
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": 3, "y_offset": -1, "rotate": 1.2, "scale": 1.005},
            {"x_offset": 7, "y_offset": 0, "rotate": 2.5, "scale": 1.0},
            {"x_offset": 1, "y_offset": 0, "rotate": 0, "scale": 1.0},
        ]
        sequences["scolded"] = [
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": 3, "y_offset": 5, "rotate": 3.5, "scale": 0.99},
            {"x_offset": 1, "y_offset": 6, "rotate": 2.2, "scale": 0.992},
            {"x_offset": -1, "y_offset": 1, "rotate": -1, "scale": 1.0},
        ]
    elif spec.appearance == "chairman-06":
        sequences["idle"] = [
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": 2, "y_offset": -3, "rotate": 1.8, "scale": 1.015},
            {"x_offset": 0, "y_offset": -1, "rotate": 0, "scale": 1.006},
            {"x_offset": -2, "y_offset": -2, "rotate": -1.8, "scale": 1.01},
        ]
        sequences["walk-s"] = [
            {"x_offset": -11, "y_offset": -1, "rotate": -5.5, "scale": 1.015},
            {"x_offset": -5, "y_offset": -4, "rotate": -2.5, "scale": 1.02},
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": 5, "y_offset": -4, "rotate": 2.5, "scale": 1.02},
            {"x_offset": 11, "y_offset": -1, "rotate": 5.5, "scale": 1.015},
            {"x_offset": 0, "y_offset": 1, "rotate": 0, "scale": 1.0},
        ]
        sequences["working"] = [
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": 2, "y_offset": -4, "rotate": -3.5, "scale": 1.01},
            {"x_offset": -1, "y_offset": -1, "rotate": 1.2, "scale": 1.0},
            {"x_offset": -2, "y_offset": -3, "rotate": 2.4, "scale": 1.008},
        ]
    elif spec.appearance == "assistant-05":
        sequences["idle"] = [
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": 1, "y_offset": -1, "rotate": 0.8, "scale": 1.006},
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": -1, "y_offset": 0, "rotate": -0.8, "scale": 0.998},
        ]
        sequences["walk-s"] = [
            {"x_offset": -12, "y_offset": 0, "rotate": -6, "scale": 1.01},
            {"x_offset": -6, "y_offset": -3, "rotate": -2.8, "scale": 1.016},
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": 6, "y_offset": -3, "rotate": 2.8, "scale": 1.016},
            {"x_offset": 12, "y_offset": 0, "rotate": 6, "scale": 1.01},
            {"x_offset": 0, "y_offset": 1, "rotate": 0, "scale": 0.998},
        ]
        sequences["working"] = [
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": 2, "y_offset": -2, "rotate": -3.2, "scale": 1.008},
            {"x_offset": 0, "y_offset": -1, "rotate": 0.5, "scale": 1.002},
            {"x_offset": -2, "y_offset": -1, "rotate": 2.6, "scale": 1.006},
        ]
        sequences["drowsy"] = [
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": -2, "y_offset": 4, "rotate": -4.5, "scale": 0.992},
            {"x_offset": -3, "y_offset": 8, "rotate": -7.5, "scale": 0.985, "squash_y": 0.98},
            {"x_offset": -1, "y_offset": 5, "rotate": -4, "scale": 0.99},
        ]
    elif spec.appearance == "assistant-06":
        sequences["idle"] = [
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": 2, "y_offset": -2, "rotate": 1.5, "scale": 1.012},
            {"x_offset": 0, "y_offset": -1, "rotate": 0, "scale": 1.004},
            {"x_offset": -2, "y_offset": -1, "rotate": -1.6, "scale": 1.008},
        ]
        sequences["walk-s"] = [
            {"x_offset": -9, "y_offset": 0, "rotate": -4.2, "scale": 1.008},
            {"x_offset": -4, "y_offset": -4, "rotate": -2.2, "scale": 1.014},
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": 4, "y_offset": -4, "rotate": 2.2, "scale": 1.014},
            {"x_offset": 9, "y_offset": 0, "rotate": 4.2, "scale": 1.008},
            {"x_offset": 1, "y_offset": 1, "rotate": 0, "scale": 1.0},
        ]
        sequences["working"] = [
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": 2, "y_offset": -3, "rotate": -2.2, "scale": 1.01},
            {"x_offset": 1, "y_offset": -1, "rotate": 0.8, "scale": 1.003},
            {"x_offset": -2, "y_offset": -2, "rotate": 2.5, "scale": 1.008},
        ]
        sequences["drowsy"] = [
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": -2, "y_offset": 5, "rotate": -3.4, "scale": 0.994},
            {"x_offset": -3, "y_offset": 9, "rotate": -5.2, "scale": 0.989, "squash_y": 0.983},
            {"x_offset": -1, "y_offset": 6, "rotate": -3.1, "scale": 0.994},
        ]
        sequences["scolded"] = [
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": 1, "y_offset": 4, "rotate": 3.2, "scale": 0.992},
            {"x_offset": 0, "y_offset": 6, "rotate": 2, "scale": 0.988, "squash_y": 0.985},
            {"x_offset": -1, "y_offset": 2, "rotate": -1.2, "scale": 0.996},
        ]
    elif spec.appearance == "assistant-07":
        sequences["idle"] = [
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": 1, "y_offset": -1, "rotate": 0.6, "scale": 1.004},
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": -1, "y_offset": 0, "rotate": -0.6, "scale": 0.999},
        ]
        sequences["walk-s"] = [
            {"x_offset": -8, "y_offset": 0, "rotate": -3.5, "scale": 1.0},
            {"x_offset": -4, "y_offset": -2, "rotate": -1.6, "scale": 1.008},
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": 4, "y_offset": -2, "rotate": 1.6, "scale": 1.008},
            {"x_offset": 8, "y_offset": 0, "rotate": 3.5, "scale": 1.0},
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 0.998},
        ]
        sequences["working"] = [
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": 1, "y_offset": -2, "rotate": -1.6, "scale": 1.003},
            {"x_offset": 0, "y_offset": -1, "rotate": 0.6, "scale": 1.0},
            {"x_offset": -1, "y_offset": -2, "rotate": 1.6, "scale": 1.003},
        ]
        sequences["drowsy"] = [
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": -1, "y_offset": 3, "rotate": -2.5, "scale": 0.996},
            {"x_offset": -1, "y_offset": 6, "rotate": -4.5, "scale": 0.99},
            {"x_offset": 0, "y_offset": 4, "rotate": -2.5, "scale": 0.995},
        ]
        sequences["scolded"] = [
            {"x_offset": 0, "y_offset": 0, "rotate": 0, "scale": 1.0},
            {"x_offset": 1, "y_offset": 5, "rotate": 2.4, "scale": 0.99},
            {"x_offset": 0, "y_offset": 7, "rotate": 1.6, "scale": 0.989},
            {"x_offset": -1, "y_offset": 2, "rotate": -0.8, "scale": 0.997},
        ]
    return sequences


def action_params(spec: CharacterSpec, action: str, index: int) -> dict[str, float]:
    sequences = action_sequences(spec)
    if action not in sequences:
        raise KeyError(action)
    return sequences[action][index]


def frame_bbox(image: Image.Image) -> tuple[int, int, int, int] | None:
    return image.getchannel("A").getbbox()


def enforce_margin(image: Image.Image, appearance: str, frame_name: str, minimum: int) -> None:
    bbox = frame_bbox(image)
    if not bbox:
        raise ValueError(f"{appearance} {frame_name} 为空图")
    left, top, right, bottom = bbox
    margins = (
        left,
        top,
        image.width - right,
        image.height - bottom,
    )
    if min(margins) < minimum:
        raise ValueError(f"{appearance} {frame_name} 安全边距不足: {margins}")


def write_png(path: Path, image: Image.Image) -> None:
    ensure_dir(path.parent)
    image.save(path)


def standing_path(appearance: str) -> Path:
    return CHARACTER_DIR / appearance / "standing" / f"character-{appearance}-standing.png"


def action_frame_path(appearance: str, action: str, index: int) -> Path:
    return CHARACTER_DIR / appearance / action / f"character-{appearance}-{action}-{index:02d}.png"


def load_action_subject(spec: CharacterSpec, action: str, standing_subject: Image.Image) -> Image.Image:
    candidates = [
        STATE_BASE_DIR / spec.appearance / f"{action}.png",
    ]
    if action in {"walk-w", "walk-n"}:
        candidates.append(STATE_BASE_DIR / spec.appearance / "walk-s.png")
    if action == "idle":
        candidates.append(STATE_BASE_DIR / spec.appearance / "standing.png")
    for candidate in candidates:
        if candidate.exists():
            return trim_subject(Image.open(candidate).convert("RGBA"))
    return standing_subject


def generate_character(spec: CharacterSpec) -> dict[str, dict[str, object]]:
    base_path = BASE_DIR / f"{spec.appearance}.png"
    base = Image.open(base_path).convert("RGBA")
    subject = trim_subject(base)

    standing = render_subject(
        subject,
        STANDING_SIZE,
        spec.standing_height,
        spec.standing_bottom,
    )
    enforce_margin(standing, spec.appearance, "standing", 24)
    write_png(standing_path(spec.appearance), standing)

    manifest_entry: dict[str, dict[str, object]] = {}
    sheet = Image.new("RGBA", (FRAME_SIZE * SHEET_COLUMNS, FRAME_SIZE * SHEET_ROWS), (0, 0, 0, 0))
    for row, (action, frames, fps) in enumerate(SHEET_ACTIONS):
        action_subject = load_action_subject(spec, action, subject)
        keys = []
        for index in range(frames):
            frame = render_subject(
                action_subject,
                FRAME_SIZE,
                spec.frame_height,
                spec.frame_bottom,
                **action_params(spec, action, index),
            )
            enforce_margin(frame, spec.appearance, f"{action}-{index + 1:02d}", 12)
            frame_path = action_frame_path(spec.appearance, action, index + 1)
            write_png(frame_path, frame)
            column = index
            sheet.alpha_composite(frame, (column * FRAME_SIZE, row * FRAME_SIZE))
            keys.append(f"character-{spec.appearance}-{action}-{index + 1:02d}")
        manifest_entry[action] = {"fps": fps, "keys": keys}

    sheet_path = SHEET_DIR / f"character-{spec.appearance}-sheet.png"
    write_png(sheet_path, sheet)
    sheet_meta = {
        "version": 1,
        "appearance": spec.appearance,
        "frameSize": FRAME_SIZE,
        "padding": 24,
        "anchor": {"x": 128, "y": 220},
        "mirror": {"walk-e": "walk-w"},
        "actions": {
            name: {"row": row, "frames": frames, "fps": fps}
            for row, (name, frames, fps) in enumerate(SHEET_ACTIONS)
        },
    }
    (SHEET_DIR / f"character-{spec.appearance}-sheet.json").write_text(
        json.dumps(sheet_meta, ensure_ascii=False, indent=2) + "\n",
        encoding="utf-8",
    )
    manifest_entry["walk-e"] = manifest_entry["walk-w"]
    return manifest_entry


def load_existing_manifest() -> dict[str, dict[str, object]]:
    if not PUBLIC_MANIFEST_PATH.exists():
        return {}
    return json.loads(PUBLIC_MANIFEST_PATH.read_text(encoding="utf-8"))


def main() -> None:
    ensure_dir(CHARACTER_DIR)
    ensure_dir(SHEET_DIR)
    manifest = load_existing_manifest()
    for spec in NEW_CHARACTERS:
        manifest[spec.appearance] = generate_character(spec)
    content = json.dumps(manifest, ensure_ascii=False, indent=2) + "\n"
    PUBLIC_MANIFEST_PATH.write_text(content, encoding="utf-8")
    WEB_MANIFEST_PATH.write_text(content, encoding="utf-8")


if __name__ == "__main__":
    main()
