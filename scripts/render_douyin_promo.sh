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

media=(
  "docs/promo/my-company-douyin/clips/team-office.mp4"
  "docs/promo/my-company-douyin/clips/team-office.mp4"
  "docs/promo/my-company-douyin/clips/team-dashboard.mp4"
  "docs/promo/my-company-douyin/clips/team-dashboard.mp4"
  "docs/promo/my-company-douyin/clips/role-config.mp4"
  "docs/promo/my-company-douyin/clips/team-template.mp4"
  "docs/images/mc-mobile-secretary.png"
  "docs/promo/my-company-douyin/clips/skill-market.mp4"
)

types=(video video video video video video image video)

titles=(
  "一家真的会动起来的 AI 公司"
  "你就是董事长"
  "员工自己讨论、分工、执行"
  "所有产出集中验收"
  "员工能力自由组合"
  "团队编制自由决定"
  "把公司装进 iPhone"
  "把项目经营成一家公司"
)

captions=(
  $'不是聊天框\nAI 员工真的坐进办公室了'
  $'招聘员工 · 组建团队 · 安排任务\n把本地项目交给他们'
  $'工作 · 思考 · 走动\n团队会自己把事情推进下去'
  $'状态 · 文件 · 终端 · Git · Token\n随时切换，集中验收'
  $'模型 · 提示词 · Tools\nSkills · MCP 按岗位配置'
  $'谁负责 · 怎么协作 · 装什么技能\n全部由你决定'
  $'查待办 · 收提醒 · 看汇报\n离开电脑，公司也不停'
  $'My Company\n现在，招聘你的第一位 AI 员工'
)

default_durations=(4.2 5.4 5.2 5.8 5.4 5.0 5.8 4.8)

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

render_text_overlay() {
  local index="$1"
  local scene="$2"
  local caption_y="1480"
  if [[ "${types[$index]}" == "image" ]]; then
    caption_y="1640"
  fi
  "$PYTHON" "$ROOT/scripts/render_douyin_text_overlay.py" \
    --title "${titles[$index]}" \
    --caption "${captions[$index]}" \
    --caption-y "$caption_y" \
    --out "$WORK/overlay-$scene.png"
}

render_video_scene() {
  local index="$1"
  local scene="$2"
  local duration="$3"
  local source="$ROOT/${media[$index]}"
  local overlay_file="$WORK/overlay-$scene.png"
  local fade_out
  fade_out="$(awk -v d="$duration" 'BEGIN {printf "%.3f", d - 0.20}')"

  ffmpeg -hide_banner -loglevel error -y -stream_loop -1 -i "$source" -loop 1 -i "$overlay_file" -t "$duration" \
    -filter_complex "[0:v]split[bgsrc][fgsrc];[bgsrc]scale=1080:1920:force_original_aspect_ratio=increase,crop=1080:1920,gblur=sigma=34,eq=brightness=-0.42:saturation=0.78[bg];[fgsrc]scale=1020:-2[fg];[bg]drawbox=x=0:y=0:w=iw:h=ih:color=0x071019@0.30:t=fill[base];[base][fg]overlay=(W-w)/2:(H-h)/2-40:eval=frame[composite];[composite][1:v]overlay=0:0:eval=init,fade=t=in:st=0:d=0.20,fade=t=out:st=${fade_out}:d=0.20,format=yuv420p[v]" \
    -map "[v]" -an -r 30 -c:v libx264 -preset veryfast -crf 19 -movflags +faststart "$WORK/scenes/$scene.mp4"
}

render_image_scene() {
  local index="$1"
  local scene="$2"
  local duration="$3"
  local source="$ROOT/${media[$index]}"
  local overlay_file="$WORK/overlay-$scene.png"
  local fade_out
  fade_out="$(awk -v d="$duration" 'BEGIN {printf "%.3f", d - 0.20}')"

  ffmpeg -hide_banner -loglevel error -y -loop 1 -i "$source" -loop 1 -i "$overlay_file" -t "$duration" \
    -filter_complex "[0:v]split[bgsrc][fgsrc];[bgsrc]scale=1080:1920:force_original_aspect_ratio=increase,crop=1080:1920,gblur=sigma=36,eq=brightness=-0.46:saturation=0.72[bg];[fgsrc]scale=620:-2[fg];[bg]drawbox=x=0:y=0:w=iw:h=ih:color=0x071019@0.32:t=fill[base];[base][fg]overlay=(W-w)/2:300-24*t:eval=frame[composite];[composite][1:v]overlay=0:0:eval=init,fade=t=in:st=0:d=0.20,fade=t=out:st=${fade_out}:d=0.20,format=yuv420p[v]" \
    -map "[v]" -an -r 30 -c:v libx264 -preset veryfast -crf 19 -movflags +faststart "$WORK/scenes/$scene.mp4"
}

all_voice=true
durations=()
for i in "${!media[@]}"; do
  printf -v scene '%02d' "$((i + 1))"
  duration="$(duration_for_scene "$i")"
  durations+=("$duration")
  render_text_overlay "$i" "$scene"
  if [[ "${types[$i]}" == "video" ]]; then
    render_video_scene "$i" "$scene" "$duration"
  else
    render_image_scene "$i" "$scene" "$duration"
  fi
  printf "file '%s'\n" "$WORK/scenes/$scene.mp4" >>"$WORK/scenes.txt"
  if [[ ! -f "$VOICE_DIR/$scene.wav" ]]; then
    all_voice=false
  fi
done

ffmpeg -hide_banner -loglevel error -y -f concat -safe 0 -i "$WORK/scenes.txt" -c copy "$WORK/video-only.mp4"

if [[ "$all_voice" == true ]]; then
  for i in "${!media[@]}"; do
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
