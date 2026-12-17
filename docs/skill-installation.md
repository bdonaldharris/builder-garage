# Skill Installation

**Status:** Canonical. Implemented under [#38](https://github.com/bdonaldharris/builder-garage/issues/38), following the [#38 maintainer decision](https://github.com/bdonaldharris/builder-garage/issues/38#issuecomment-6853389714), the [#15 decision](https://github.com/bdonaldharris/builder-garage/issues/15#issuecomment-6837361506), and the [#37 decision](https://github.com/bdonaldharris/builder-garage/issues/37#issuecomment-6837792244).

`garage skills install` installs or updates the canonical [skills](../skills/) at a project's declared harness targets, together with the [manuals](../manuals/) the project adopts ([#60 decision](https://github.com/bdonaldharris/builder-garage/issues/60#issuecomment-6860594142)). `garage skills verify` checks them, read-only.

## What Garage installs, and where

- **Embedded skills.** The canonical skills are embedded in the `garage` binary when it is built. Installing and verifying fetch nothing at run time.
- **Declared targets only.** Both commands run only from a project whose `.garage/config.yaml` is valid, and act only on the skill targets it declares ([Tooling configuration](tooling-configuration.md)). `--target HARNESS` limits a command to some of them.
- **Paths.** Each target's directory is resolved from its confirmed path rule: the harness's override variable when it is set, otherwise the default under the home directory.

  | Harness | Directory |
  | --- | --- |
  | `claude-code` | `$CLAUDE_CONFIG_DIR/skills`, or `~/.claude/skills` |
  | `codex` | `$CODEX_HOME/skills`, or `~/.codex/skills` |
  | `copilot-cli` | `$COPILOT_HOME/skills`, or `~/.copilot/skills` |
  | `cursor` | `~/.cursor/skills` (no override) |
  | `warp-desktop` | `~/.warp/skills` (no override) |
  | `copilot-app` | `.github/skills` in the current project (no override) |

- **What Garage writes.** Garage writes only one directory per canonical skill, `<target>/<skill>/`, and one per delivered manual, `<target>/builder-garage-manual-<name>/`. It never changes or removes anything else in a target, such as `synced/`, `.trash/`, `.system/`, or another tool's skills.
- **Its own state.** Garage keeps its manifest and backups under the user configuration directory (`os.UserConfigDir()`), in `builder-garage/`:
  - macOS: `~/Library/Application Support/builder-garage/`
  - Linux: `$XDG_CONFIG_HOME/builder-garage/`, or `~/.config/builder-garage/`
  - Windows: `%AppData%\builder-garage\`

  The cache directory is not used, so backups survive. This state is never kept inside a project or a skill target.

## Revision

Each installed `SKILL.md` carries `metadata.garage-revision` in its frontmatter. Garage adds it when it installs; the canonical source never contains it.

- **A clean build** carries the full commit SHA it was built from, taken from the version-control metadata Go embeds at build time.
- **Any other build** is refused: one built from a working tree with local modifications, or with no version-control metadata.
- **`--development`** permits a refused build. The skills are then marked as development and unversioned, with `garage-revision: "development+sha256:<skill-set digest>"`.

## Digests

A digest is written `sha256:<64 hex>`. It is the SHA-256 of one line per file, in path order. Each line is the file's slash-separated path, a NUL byte, the lowercase hex SHA-256 of its bytes, and a newline.

- **A skill's digest** covers every file in its directory, by path within that directory. The manifest records the digest of the bytes as installed, including the added revision.
- **The skill-set digest** covers every embedded file of every skill, each by `<skill>/<path>`, and every embedded manual, by `manuals/<file>`. A development revision is bound to it, so it changes whenever a skill or a manual does.

## Status

`verify` reports each canonical skill at each target as one of:

| Status | Meaning |
| --- | --- |
| **Current** | Installed by Garage, unmodified, from this binary's revision |
| **Stale** | Installed by Garage, unmodified, from another revision. Stale makes no claim about whether that revision is older or newer. |
| **Modified** | Installed by Garage, then changed. This is drift. |
| **Missing** | Installed by Garage, then removed |
| **Unmanaged** | Present, but not installed by Garage. A copy is never adopted, even when its bytes match. |
| **Not installed** | Absent |

It also reports:

- **Extra.** A skill that Garage manages at the target but that is no longer canonical. It is left in place.
- **Collision.** A skill of the same name in another path the harness reads. In Claude Code and Copilot it can shadow the managed copy. In Codex both copies are shown. The paths checked are those #37 established:

  | Harness | Other paths checked |
  | --- | --- |
  | `claude-code` | the project's `.claude/skills` |
  | `codex` | `~/.agents/skills`, and the project's `.agents/skills` and `.codex/skills` |
  | `copilot-cli` | `~/.agents/skills` (only when `COPILOT_HOME` is unset or `~/.copilot`), and the project's `.github/skills`, `.agents/skills`, and `.claude/skills` |
  | `warp-desktop` | `~/.agents/skills`, the home roots of the other supported harnesses, and the project's documented harness skill roots |

- **Coexisting.** Builder Garage is meant to serve several agent harnesses in one environment. Where one harness also reads another's skill root — Warp desktop and Cursor read the home roots of the other supported harnesses — a same-named skill that is a *Garage-managed copy identical to what this target would install* is coexistence, not a blocking collision: it is reported but does not refuse the install. A managed copy that is modified or at a different revision, and any copy Garage does not manage, is still a collision. So an existing Garage installation for one harness never, by itself, prevents installing another.

- **Harness version.** Garage runs each harness's `--version`. A version that differs from the target's `confirmed_version`, or that cannot be determined, is reported as **Unverified**. That is a warning, separate from skill integrity: the harness's behavior is not confirmed until it is re-tested.

### Cursor collision coverage

For Cursor, Garage manages only `~/.cursor/skills`. Before installing or
verifying it scans for same-named canonical skills in that root (including
nested copies), `~/.agents/skills`, `~/.claude/skills`, `~/.codex/skills`,
and `.cursor/skills`, `.agents/skills`, `.claude/skills`, and `.codex/skills`
at the project directory containing `.garage/config.yaml` and below it.
`.git` internals are excluded. This deliberately includes nested dependency
directories, so it can take longer in large projects.

The project directory and each user root are separate traversal boundaries.
Garage deduplicates resolved directories and does not follow a directory
symlink outside its boundary. Such skipped locations, and Cursor sources
outside the local boundary (for example ancestor workspaces or non-local
sources), are reported as coverage limitations only. A candidate root or
`SKILL.md` that cannot be safely inspected is incomplete coverage: install
refuses and verify fails. A missing optional root is normal. A clean result
means only no detected same-name collision in the inspected scope; it does
not prove that Cursor has no other effective instruction.

### Warp desktop identity

Warp desktop is supported on macOS, Windows, and Linux. Garage manages its
user-scoped `~/.warp/skills` root and does not use the standalone Warp Agent
CLI as a desktop identity or version proxy. Until Warp exposes a stable desktop
metadata probe across all three platforms, install and verify report this
target as **Unverified** with that reason.

Every collision names its skill and path. A Garage installation for a peer
harness is identified as such: when its copy is identical to what Warp would
install it is reported as coexisting and does not block, and when it diverges
it remains a collision. Garage never removes, overwrites, adopts, or relocates
a conflicting copy.

`verify` exits successfully only when every canonical skill and every manual the project adopts is Current at every selected target, with no Extra skill, no leftover modified manual, and no collision. It writes nothing.

## Manuals

Each manual the project adopts (E10) is delivered as its own skill, `builder-garage-manual-<name>`. Its `SKILL.md` carries the manual's text under a frontmatter that names it, says that it applies only in a project whose configuration adopts it, and records `metadata.garage-manual` and `metadata.garage-manual-version`. Being installed never makes a manual apply.

Skill targets are per user, and shared by every project installed from. The manifest records, for each delivered manual, the projects that adopt it. Worktrees and clones of one repository count as one project.

| When `install` runs in a project that… | It… |
| --- | --- |
| adopts a manual | installs or updates it, like a canonical skill, and records the project. A Modified or Unmanaged copy needs `--replace builder-garage-manual-<name>`, after a backup. |
| does not adopt a manual that another project still adopts | leaves it unchanged, and drops only this project's association |
| does not adopt a manual that no other project adopts | removes it, if it is unmodified. A modified copy is kept and reported. |

`verify` reports each adopted manual's status, marks a manual installed only for other projects as informational, and reports a configured version that differs from the delivered one. It also reports a modified manual that no project adopts any longer. That is a problem to resolve by hand.

## Installing and updating

`install` is safe to run again: when every skill is Current, it changes nothing.

It plans every selected target first. It refuses, and writes nothing, when any of these holds:

- **A blocking collision exists.** There is no override; resolve it by hand. A coexisting Garage-managed peer copy identical to what the target would install does not block.
- **A Modified or Unmanaged copy would be replaced without consent.** `--replace SKILL` consents for that skill. The existing copy is then backed up first, under `skill-backups/<UTC time>/<harness>/<skill>/`, and replaced.
- **A copy cannot be backed up safely**, because it contains a symbolic link or another entry that is not a regular file.
- **The build is not clean**, and `--development` is not given.

Otherwise, Not installed and Missing skills are written, and Stale skills are updated without consent, because they are unmodified Garage installs. Each skill directory is checked again immediately before it is changed. If it changed after planning, Garage stops without changing it.

## Manifest and ownership

The manifest, `skills-manifest.json`, records each target directory Garage manages. For each one it records:

- the harness;
- the source project: its repository key and path;
- when the last installation ran, and with which `garage` version;
- the revision, whether it was a development install, and the skill-set digest;
- for each skill, its revision and installed digest, and, for a manual, the projects that adopt it.

The manifest is version 2. A version 1 manifest is read, and written as version 2 by the next installation.

Ownership is per target directory. The last installation owns it, from whichever project it ran in, and `verify` shows which project that was. An invalid manifest is reported, and never silently replaced.

## Boundaries

- Installing or verifying skills writes no GitHub state. It does not assign, invoke, wait for, or poll agents, and it does not advance workflow.
- A Current result shows only that an installed copy matches this binary's embedded skills. It is not evidence that any workflow step happened.
- Local harness targets remain user-scoped. The `copilot-app` target is project-scoped because the app consumes repository skills from `.github/skills`; its manifest and backups remain user-global.
- The harness behavior behind the paths and collisions was confirmed on macOS by #37. Behavior on Linux and Windows has not been confirmed.
