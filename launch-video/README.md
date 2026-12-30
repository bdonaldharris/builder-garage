# Builder Garage films

| Files | Length | Covers |
| --- | --- | --- |
| `builder-garage-full.mp4`, `-vertical` | 71.5 s | The five areas, project settings, and the command-line tool: setup, dashboard, status, history |
| `builder-garage-overview.mp4`, `-vertical` | 39 s | The five areas and project settings |
| `builder-garage-launch*.mp4` | 33 s | The first cut: one change, end to end |

Landscape is 1920x1080 and vertical is 1080x1920, all at 60 fps.

## Full and overview films

- `garage.js`: the picture for every cut. `L(a, b)` picks the landscape or vertical value. `HOLDS` lengthens scenes in the full film.
- `voice.py`: narration (`FULL`, `GARAGE`) and start times. `mix.py` lowers the music under it.
- `full_score.py`, `garage_score.py`: music and effects, synthesised on the same clock. No samples.
- `captures/`: screenshots of `garage web`.
- `./build-film.sh full` or `short` rebuilds both shapes. Add `audio` to redo only the sound.
- `CUT=vertical node render.mjs 12.5` writes a single frame to `build/`.

### What is real and what is staged

- Real: logo, tagline, the five areas, skill names, Technician and authority names, manuals, the review questions and marker, the no-self-review rule, and the harness names.
- Real, on a sample project: the dashboard captures are Garage v0.9.0, unedited except that the local folder path is hidden. The history rows are `garage history list` output without timestamps, from sample events.
- Real, trimmed and shortened: the install output, and `garage status` for issues #292 and #270 of this repository, read on 2026-12-30. Issue #270 was open then.
- Staged: the opening work items, the setting values, the review answers and the shipping gates are illustrations. Builder Garage does not run agents.

## First cut

From `film.js`, `film-vertical.js` and `score.py`. Rebuild with `./build.sh`, `./build.sh vertical`, then `./voiceover.sh`. Its code change, defect and merge card are invented; the terminal commands are real, with trimmed output.

## Credits

Fonts: Archivo, Inter, JetBrains Mono (SIL Open Font License 1.1). Narration: synthetic voice `af_heart` from Kokoro-82M (Apache 2.0).
