#!/usr/bin/env bash

set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
WORK="$ROOT/tmp/douyin-promo"
VOICE_DIR="$WORK/voice"
OUTPUT="$ROOT/docs/promo/my-company-douyin.mp4"
COVER="$ROOT/docs/promo/my-company-douyin-cover.png"
PYTHON="${CODEX_PYTHON:-/Users/lucheng/.cache/codex-runtimes/codex-primary-runtime/dependencies/python/bin/python3}"
VOICE_SPEED="${VOICE_SPEED:-1.15}"

mkdir -p "$WORK/scenes" "$(dirname "$OUTPUT")"
rm -f "$WORK/scenes"/*.mp4 "$WORK/scenes.txt" "$WORK/audio.txt" "$WORK/voice-track.wav"

images=(
  "docs/images/mc-chairman-office.png"
  "docs/images/mc-chairman-office.png"
  "docs/images/mc-team-office.png"
  "docs/images/mc-member-chat.png"
  "docs/images/mc-role-configuration.png"
  "docs/images/mc-team-templates.png"
  "docs/images/mc-skill-marketplace.png"
  "docs/images/mc-team-overview.png"
  "docs/images/mc-mobile-secretary.png"
  "docs/images/mc-chairman-office.png"
)

titles=(
  "AI 员工真的坐进办公室了"
  "把项目变成一家公司"
  "像经营游戏一样带团队"
  "每名员工都有自己的记忆"
  "员工能力自由组合"
  "团队模板自由编制"
  "给公司安装新技能"
  "所有产出集中验收"
  "把公司装进 iPhone"
  "招聘你的第一位 AI 员工"
)

captions=(
  $'如果 AI 员工真的坐进办公室\n会发生什么？'
  $'把一个本地项目\n直接变成一家会运转的 AI 公司'
  $'招聘员工 · 组建团队 · 安排任务\n看着他们工作、思考，偶尔打个瞌睡'
  $'独立档案 · 聊天 · 记忆\n团队自己讨论、分工、执行'
  $'模型 · 岗位要求 · Tools\nSkills · MCP 都能自由配置'
  $'开发 · 测试 · 研究\n每个项目都有自己的团队编制'
  $'从技能市场直接安装\n给全公司，或者只给当前项目'
  $'代码 · 终端 · Git · Token\n不是陪聊，是真的干活'
  $'查待办 · 收提醒 · 看汇报\n离开电脑，公司也不停'
  $'把一个项目经营成一家公司\nMy Company'
)

default_durations=(4.2 5.4 6.8 6.2 4.8 5.8 5.4 6.4 7.4 6.4)

duration_for_scene() {
  local index="$1"
  local id
  printf -v id '%02d' "$((index + 1))"
  local voice="$VOICE_DIR/$id.wav"
  if [[ -f "$voice" ]]; then
    ffprobe -v error -show_entries format=duration -of default=noprint_wrappers=1:nokey=1 "$voice" \
      | awk -v speed="$VOICE_SPEED" '{printf "%.3f", $1 / speed + 0.45}'
  else
    printf '%s' "${default_durations[$index]}"
  fi
}

render_scene() {
  local index="$1"
  local image="$ROOT/${images[$index]}"
  local scene
  printf -v scene '%02d' "$((index + 1))"
  local duration="$2"
  local overlay_file="$WORK/overlay-$scene.png"

  local fade_out
  fade_out="$(awk -v d="$duration" 'BEGIN {printf "%.3f", d - 0.25}')"
  local foreground_scale="960"
  local foreground_y="(H-h)/2"
  local caption_y="1480"
  if [[ "$scene" == "09" ]]; then
    foreground_scale="560"
    foreground_y="300"
    caption_y="1540"
  fi

  "$PYTHON" "$ROOT/scripts/render_douyin_text_overlay.py" \
    --title "${titles[$index]}" \
    --caption "${captions[$index]}" \
    --caption-y "$caption_y" \
    --out "$overlay_file"

  ffmpeg -hide_banner -loglevel error -y -loop 1 -i "$image" -loop 1 -i "$overlay_file" -t "$duration" \
    -filter_complex "[0:v]scale=1080:1920:force_original_aspect_ratio=increase,crop=1080:1920,gblur=sigma=32,eq=brightness=-0.38:saturation=0.78[bg];[0:v]scale=${foreground_scale}:-2[fg];[bg]drawbox=x=0:y=0:w=iw:h=ih:color=0x071019@0.24:t=fill[base];[base][fg]overlay=(W-w)/2:${foreground_y}:eval=init[composite];[composite][1:v]overlay=0:0:eval=init,fade=t=in:st=0:d=0.25,fade=t=out:st=${fade_out}:d=0.25,format=yuv420p[v]" \
    -map "[v]" -an -r 30 -c:v libx264 -preset veryfast -crf 19 -movflags +faststart "$WORK/scenes/$scene.mp4"

  printf "file '%s'\n" "$WORK/scenes/$scene.mp4" >>"$WORK/scenes.txt"
}

all_voice=true
durations=()
for i in "${!images[@]}"; do
  duration="$(duration_for_scene "$i")"
  durations+=("$duration")
  render_scene "$i" "$duration"
  printf -v id '%02d' "$((i + 1))"
  if [[ ! -f "$VOICE_DIR/$id.wav" ]]; then
    all_voice=false
  fi
done

ffmpeg -hide_banner -loglevel error -y -f concat -safe 0 -i "$WORK/scenes.txt" -c copy "$WORK/video-only.mp4"

if [[ "$all_voice" == true ]]; then
  for i in "${!images[@]}"; do
    printf -v id '%02d' "$((i + 1))"
    padded="$WORK/voice-$id.wav"
    ffmpeg -hide_banner -loglevel error -y -i "$VOICE_DIR/$id.wav" \
      -af "atempo=${VOICE_SPEED},adelay=150,apad" -t "${durations[$i]}" -ar 48000 -ac 1 "$padded"
    printf "file '%s'\n" "$padded" >>"$WORK/audio.txt"
  done
  ffmpeg -hide_banner -loglevel error -y -f concat -safe 0 -i "$WORK/audio.txt" -c:a pcm_s16le "$WORK/voice-track.wav"
  ffmpeg -hide_banner -loglevel error -y -i "$WORK/video-only.mp4" -i "$WORK/voice-track.wav" \
    -map 0:v:0 -map 1:a:0 -c:v copy -af "loudnorm=I=-16:TP=-1.5:LRA=11" \
    -c:a aac -b:a 192k -ar 48000 -shortest -movflags +faststart "$OUTPUT"
else
  ffmpeg -hide_banner -loglevel error -y -i "$WORK/video-only.mp4" \
    -f lavfi -i anullsrc=channel_layout=stereo:sample_rate=48000 \
    -map 0:v:0 -map 1:a:0 -c:v copy -c:a aac -b:a 128k -shortest -movflags +faststart "$OUTPUT"
  echo "提示：未找到完整百炼旁白，当前输出为静音预览。" >&2
fi

ffmpeg -hide_banner -loglevel error -y -ss 1 -i "$OUTPUT" -frames:v 1 "$COVER"
echo "已生成 $OUTPUT"
echo "已生成 $COVER"
