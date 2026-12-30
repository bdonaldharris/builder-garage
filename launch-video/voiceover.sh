#!/bin/sh
# Add narration to the first cut (film.js, film-vertical.js). Run ./build.sh and ./build.sh vertical first.
# Needs uv, and in models/: kokoro-v1.0.fp16.onnx and voices-v1.0.bin from
# https://github.com/thewh1teagle/kokoro-onnx/releases/tag/model-files-v1.0
# Another voice: ./voiceover.sh am_michael
set -e
cd "$(dirname "$0")"
[ -d .venv-voice ] || { uv venv -q -p python3.12 .venv-voice; uv pip install -q -p .venv-voice/bin/python kokoro-onnx==0.7.0; }
.venv-voice/bin/python voice.py first "${1:-af_heart}"
.venv/bin/python mix.py first
for f in builder-garage-launch builder-garage-launch-vertical; do
  ffmpeg -y -loglevel error -i $f.mp4 -i build/score-vo.wav -map 0:v -map 1:a -c:v copy \
    -af "volume=1.6dB,alimiter=limit=0.8:level=false" -ar 48000 -c:a aac -b:a 256k -movflags +faststart $f-voiceover.mp4
done
