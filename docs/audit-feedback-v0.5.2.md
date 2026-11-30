# Builder Garage: test-drive feedback (v0.5.2)

Hey Donald, I took Builder Garage for a spin. I read the README, architecture, floor, extension-point registry and gate map. I then installed the v0.5.2 Windows release and ran it in a scratch repo (init, config, skills, record, history, status). I did not run the full Agent #1 / Agent #2 workflow with live agents, so everything below is about the CLI and the docs, not the skills in action.

## What worked well
- The release binary matched its published checksum, and `garage version` reported v0.5.2.
- `garage init` fails cleanly when required values are missing and writes nothing. With flags it produced a valid config.
- `config validate` output is excellent. It lists E1–E11 with "(default)" markers and says plainly what it does not certify.
- `config set` rejects an invalid branch name and an unknown setting, and the unknown-setting error lists every valid setting.
- `garage status 215` on a real PR clearly separates "checked" facts from "asserted" claims, and it flagged "human acceptance NOT EVIDENCED".
- `record` and `history` worked as documented, including the offline-only behavior.

## Findings

### 1. Placeholder and non-human authorities are accepted outside guided setup (enforcement)
- `garage config set change-acceptor ROLE --yes` succeeded. So did `garage config set change-acceptor "Claude bot" --yes`.
- Docs say `init` "rejects placeholder answers such as `ROLE`", and the registry says authorities are human (F9/F12).
- The check (`checkNotPlaceholder`, `internal/cli/init_guided.go:164`) is only applied in guided setup and to the automated reviewer name (`config.go:414`). `checkAuthority` (`config.go:444`) and `config set` don't use it.
- Suggestion: run the placeholder check inside `checkAuthority` so flags, `config set` and `config validate` all enforce it. A cheap heuristic warning for obvious bot names (bot, agent, claude, copilot, codex, `[bot]`) would be a start. It can't prove humanity, but it narrows the gap.
- I only tested `config set`. I didn't test `init --change-acceptor ROLE`, but the same gap is likely.

### 2. CI doesn't enforce the workflow gates (enforcement)
- CI runs `garage config validate`, but nothing in `.github/workflows/` calls `garage status`.
- `garage status` is read-only and prints "NOT EVIDENCED" with exit 0 for missing approval. Whether the review gates were met is only ever a report, never a failing check.
- The README says "Garage may validate declared values and the structure of recorded evidence", so an opt-in `garage status --check` (or `garage verify-pr N`) that exits non-zero when a required gate is unevidenced would fit that stance. It would still assign and invoke no agents, and a project could wire it up as a required status check.
- I couldn't confirm what branch rulesets enforce on the repo, so this is about the Garage tooling, not about GitHub settings.

### 3. `skills install` is hard to recover from when the target is a symlink or junction
- It refused with "...\skills is not a plain directory; Garage does not write through it". It names no fix, and the target was a user-home path. In my environment the harness home is a link, which is how Orca lays it out. Other people with dotfile managers or Windows junctions will hit the same thing.
- The refusal is a sensible safety rule. The message should say why and what to do next (resolve the link and target the real directory, or a `--allow-link` style opt-in).
- The "no skill targets" error suggests `garage init --skill-target HARNESS@VERSION@YYYY-MM-DD`. That works on an existing config, but `config add skill-target` is the more discoverable verb and `config show` says "Skills installed for: no agent tools". Pointing the error at both would help.

### 4. The `HARNESS@VERSION@DATE` target format is confusing, and Windows isn't confirmed (harness portability)
- `skill-installation.md` says harness behavior "was confirmed on macOS", not Linux or Windows. After install, `verify` warns "Unverified: installed version 2.1.296; behavior confirmed only with 1".
- What `VERSION` means isn't obvious from the flag help. I guessed `1` and then got the warning. Docs or help should say it's the harness's own `--version`, or `init` could fill it in by running the harness.
- Docs line up one way and the tool another: the collision table lists `claude-code` → "the project's `.claude/skills`" as an "other path", while the "Boundaries" section says "Only user scope is supported". Both can be true, but a reader building a mental model of project-embedded vs user-global installs will trip. One sentence on this would help.

### 5. Lightweight mode: the skills are heavy for small tasks
Words per skill file: application-implementation-workflow ~9.5k, integration-pr-review ~8.5k, independent-implementation-review ~8.4k, readiness ~3.7k, discovery ~2.9k, the three planner skills ~2k each.
- A single implement → review → PR pass loads about 26k words of instructions into agent context before any code is read.
- The only light path today is E4 small corrections. It's off by default and needs a human to classify each change.
- Ideas: (a) a short "core contract" summary at the top of each big skill that an agent can stop at for trivial work, with details loaded on demand; (b) split the big skills into `SKILL.md` plus referenced sections, since the gate-map anchors already exist; (c) a documented "tiny change" walkthrough showing the minimum records.
- This is a docs and structure observation. I haven't measured agent compliance, so I can't say the length hurts quality.

### 6. Small things
- The default integration branch is `staging`. A new project with only `main` gets "staging (default)" in `config show` and `status` until it sets `integration-branch main`. A prompt in `init`, or detecting the repo's default branch, would avoid a surprise.
- `garage record` wrote an event to the real user cache from a scratch repo with no `origin`, keyed by the git-dir hash. It's documented, but a note in the output would be nice (`recorded to <path>`, since `history path` already exists).
- `gh release download` hung for about two minutes on the 5 MB Windows zip before finishing, on my connection. It could be network, but it's a risk for the manual Windows path while the PowerShell installer is still pending.

## Related open issues (so these aren't duplicates)
#85 (manual copies in `skills verify`), #83 (`config show` completeness), #88 (concurrent skill-manifest updates), #204 (Warp as a harness), #221 (agent definitions vs role assignment). I didn't see an open issue for findings 1, 2, 3 or 5.

Happy to open issues or a PR for #1 (it looks like a small, well-bounded fix) if you'd like.
