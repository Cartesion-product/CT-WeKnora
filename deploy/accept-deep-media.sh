#!/usr/bin/env bash
# Offline acceptance for the video deep parse mode: proves the image can run the
# pinned rea-video with no network (models baked in, OCR bundled), and that the
# loopback VLM proxy injects enable_thinking=false on every call.
# Run it inside the built image with the network cut off (see deploy/README.ct.md,
# "Video deep analysis"). It does not call any real model.
set -uo pipefail
W=/work
mkdir -p "$W" && cd "$W"
export HOME=/tmp/home GOCACHE=/tmp/gocache GOFLAGS=-buildvcs=false GOPROXY=off CGO_ENABLED=1 CGO_CFLAGS=-Wno-deprecated-declarations
mkdir -p "$HOME" "$GOCACHE"

echo "== 0. 网络确实是断的"
if curl -s -m 4 -o /dev/null https://github.com; then echo "FAIL: network reachable"; exit 2; else echo "ok: github.com unreachable"; fi

echo "== 1. 生成样片 (3 段硬切: 文字幻灯片 / testsrc2 / mandelbrot, 带音轨)"
/opt/rea-video/venv/bin/python - <<'PY'
from PIL import Image, ImageDraw, ImageFont
im = Image.new("RGB", (1280, 720), (24, 40, 90))
d = ImageDraw.Draw(im)
f = ImageFont.load_default(size=96)
d.text((120, 240), "DEEP ANALYSIS DEMO", font=f, fill=(255, 255, 255))
im.save("/work/slide.png")
PY
ffmpeg -y -v error -loop 1 -t 4 -i slide.png \
  -f lavfi -t 4 -i "testsrc2=size=1280x720:rate=30" \
  -f lavfi -t 4 -i "mandelbrot=size=1280x720:rate=30" \
  -f lavfi -t 12 -i "sine=frequency=440:sample_rate=44100" \
  -filter_complex "[0:v]scale=1280:720,fps=30,format=yuv420p[a];[1:v]fps=30,format=yuv420p[b];[2:v]fps=30,format=yuv420p[c];[a][b][c]concat=n=3:v=1:a=0[v]" \
  -map "[v]" -map 3:a -c:v libx264 -preset veryfast -c:a aac -shortest sample.mp4 || { echo "FAIL: ffmpeg"; exit 3; }
ffprobe -v error -show_entries format=duration:stream=codec_name,width,height -of compact sample.mp4

echo "== 2. rea-video 直接跑 (无模型, 只验证不联网): 只用镜像内的 YuNet 与 OCR"
rm -rf out_cli && mkdir out_cli
REA_VIDEO_MODELS=/opt/rea-video/models PYTHONUNBUFFERED=1 \
  rea-video decompose sample.mp4 -o out_cli --no-stems --no-asr --no-speakers --no-whole --no-moments --lang zh --workers 2 > cli.log 2>&1
echo "exit=$?"
grep -inE "download|checksum|haar|no face detector|failed|Traceback|Error" cli.log | head -10 || true
python3 - <<'PY'
import json,os
p="/work/out_cli/breakdown.json"
print("breakdown.json:", os.path.getsize(p) if os.path.exists(p) else "MISSING")
if os.path.exists(p):
    b=json.load(open(p))
    shots=b.get("shots") or []
    print("shots:", len(shots), [round(s.get("start",0),1) for s in shots])
PY

echo "== 3. Go 端到端: 真实 rea-video + 真实回环代理 + 假模型端点"
cd /source
REA_VIDEO_MODELS_DIR=/opt/rea-video/models REA_E2E_VIDEO=/work/sample.mp4 \
  go test ./internal/media -tags e2e -run TestE2E -count=1 -v 2>&1 | tail -25
