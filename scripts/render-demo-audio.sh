#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
tts="$root/.paro/tts-venv/bin/edge-tts"
ffmpeg="$root/.paro/demo-tools/node_modules/ffmpeg-static/ffmpeg"
video="$root/artifacts/demo/jarvis-demo.webm"
audio="$root/artifacts/demo/jarvis-demo-narration.mp3"
captions="$root/artifacts/demo/jarvis-demo-captions.srt"
output="$root/artifacts/demo/jarvis-demo.mp4"

if [ ! -x "$tts" ]; then
	echo "edge-tts is missing; follow docs/demo-video.md" >&2
	exit 1
fi
if [ ! -x "$ffmpeg" ]; then
	echo "ffmpeg-static is missing; follow docs/demo-video.md" >&2
	exit 1
fi
if [ ! -f "$video" ]; then
	echo "record $video first" >&2
	exit 1
fi

"$tts" \
	--voice "${JARVIS_DEMO_VOICE:-en-US-GuyNeural}" \
	--rate "${JARVIS_DEMO_VOICE_RATE:-+28%}" \
	--file "$root/docs/demo-narration.txt" \
	--write-media "$audio" \
	--write-subtitles "$captions"

"$ffmpeg" -loglevel warning -y \
	-i "$video" -i "$audio" -i "$captions" \
	-map 0:v:0 -map 1:a:0 -map 2:0 \
	-c:v libx264 -preset medium -crf 20 -pix_fmt yuv420p \
	-c:a aac -b:a 128k -c:s mov_text \
	-metadata:s:a:0 language=eng -metadata:s:s:0 language=eng \
	-movflags +faststart "$output"

echo "$output"
