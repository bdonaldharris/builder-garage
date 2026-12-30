#!/bin/sh
# ./build.sh rebuilds builder-garage-launch.mp4; ./build.sh vertical rebuilds the 9:16 cut.
# Needs Node 20+, Python 3, ffmpeg.
# Set CHROME to a Chrome/Chromium binary, or first run: npx playwright-core install chromium-headless-shell
set -e
cd "$(dirname "$0")"; mkdir -p build
[ -d node_modules ] || npm ci --ignore-scripts
[ -d .venv ] || { python3 -m venv .venv; .venv/bin/pip -q install numpy; }
.venv/bin/python score.py
export CUT=first; if [ "$1" = vertical ]; then export CUT=first-vertical; P=v-; O=-vertical; fi
node render.mjs
ffmpeg -y -loglevel error -i build/${P}picture.mp4 -i build/score.wav -map 0:v -map 1:a -c:v copy \
  -af "volume=-1dB,alimiter=limit=0.8:level=false" -ar 48000 -c:a aac -b:a 256k -movflags +faststart builder-garage-launch$O.mp4
