#!/bin/sh
# Build the narrated film from garage.js, landscape and vertical.
#   ./build-film.sh full          71.5 s: five areas plus the command-line tool -> builder-garage-full*.mp4
#   ./build-film.sh short         39 s: five areas only                         -> builder-garage-overview*.mp4
#   ./build-film.sh full audio    keep the rendered picture, redo narration and mix
# Needs Node 20+, Python 3, ffmpeg, uv, a Chrome/Chromium binary in CHROME, and the Kokoro files in models/ (see voiceover.sh).
set -e
cd "$(dirname "$0")"; mkdir -p build
case "${1:-full}" in
  full) A=full; SCORE=full_score.py; L=landscape; V=vertical; PL=f-; PV=fv-; OUT=builder-garage-full;;
  short) A=garage; SCORE=garage_score.py; L=short; V=short-vertical; PL=g-; PV=gv-; OUT=builder-garage-overview;;
  *) echo "usage: $0 full|short [audio]" >&2; exit 2;;
esac
[ -d node_modules ] || npm ci --ignore-scripts
[ -d .venv ] || { python3 -m venv .venv; .venv/bin/pip -q install numpy; }
[ -d .venv-voice ] || { uv venv -q -p python3.12 .venv-voice; uv pip install -q -p .venv-voice/bin/python kokoro-onnx==0.7.0; }
.venv/bin/python $SCORE
.venv-voice/bin/python voice.py $A
.venv/bin/python mix.py $A
[ "$2" = audio ] || { CUT=$L node render.mjs; CUT=$V node render.mjs; }
mux(){ ffmpeg -y -loglevel error -i "build/$1picture.mp4" -i build/score-$A-vo.wav -map 0:v -map 1:a -c:v copy \
  -af "volume=1.6dB,alimiter=limit=0.8:level=false" -ar 48000 -c:a aac -b:a 256k -movflags +faststart "$2"; }
mux $PL $OUT.mp4
mux $PV $OUT-vertical.mp4
