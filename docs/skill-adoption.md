# Builder Garage Skill Adoption Profile

Builder Garage adopts the nine canonical engineering [skills](../skills/) it publishes, as its own engineering workflow. This profile makes that adoption explicit, points to Builder Garage's configured choices, and records the other project choices that qualify the skill text. The skills themselves are not repeated here.

The skills are framework artifacts that any project can adopt. This profile is Builder Garage's adoption record as a project. Builder Garage's adoption of the Go Manual is recorded separately, in the [Go Manual profile](go-manual.md).

## Adopted skills

| Skill | Shorthand |
| --- | --- |
| [engineering-discovery-workflow](../skills/engineering-discovery-workflow/SKILL.md) | `eng-discovery` |
| [implementation-readiness-workflow](../skills/implementation-readiness-workflow/SKILL.md) | `readiness-workflow` |
| [application-implementation-workflow](../skills/application-implementation-workflow/SKILL.md) | `implement-workflow` |
| [independent-implementation-review](../skills/independent-implementation-review/SKILL.md) | `indep-review` |
| [integration-pr-review](../skills/integration-pr-review/SKILL.md) | `pr-review` |
| [issue-authoring-workflow](../skills/issue-authoring-workflow/SKILL.md) | `author-issue` |
| [project-spec-workflow](../skills/project-spec-workflow/SKILL.md) | `spec-design` |
| [prompt-authoring-workflow](../skills/prompt-authoring-workflow/SKILL.md) | `prompt-author` |
| [implementation-knowledge-workflow](../skills/implementation-knowledge-workflow/SKILL.md) | `impl-knowledge` |

Builder Garage keeps no project spec of its own yet. That is deferred under the [#149 decision](https://github.com/bdonaldharris/builder-garage/issues/149#issuecomment-7010610605), item 8.

**Revision adopted.** The skills carry no version label today. Builder Garage adopts them as they exist on its integration branch, `staging`, where changes to them land; `main` holds the released ones. A specific revision is identified by commit: the skills at the commit that contains a given change are the ones that governed it. Agents should run copies that match `staging`. `garage skills install` installs the skills a `garage` binary embeds, each marked with its revision, and `garage skills verify` checks installed copies against them ([Skill installation](skill-installation.md)).

## Configuration

Builder Garage's configured choices are recorded in [`.garage/config.yaml`](../.garage/config.yaml), which is their sole canonical source ([Project configuration](configuration.md)). Run `garage config validate` to see each configured value, and the default that applies where none is configured. This profile explains those choices; it does not restate or redefine them.

The file was first generated, not hand-authored, by a noninteractive `garage init` run from the repository root ([#35 decision](https://github.com/bdonaldharris/builder-garage/issues/35#issuecomment-6842152164), item 5). It is maintained with Garage's own tools: `garage init`, `garage config`, and the `garage web` Configuration view, never by hand. CI checks only that it is valid ([#260 decision](https://github.com/bdonaldharris/builder-garage/issues/260#issuecomment-7324884617)). The command below generated the configuration as it stood when that decision was made. It is kept as an example of a noninteractive setup and is not updated when the file changes. For example, it still names `#24` as the suggestions backlog, which has since moved to GitHub Discussions ([#299](https://github.com/bdonaldharris/builder-garage/issues/299)). Run `garage config show` or `garage config validate` for the current values.

```sh
garage init \
  --integration-branch staging \
  --small-corrections enabled \
  --small-corrections-without-issue \
  --small-correction-classifier maintainer \
  --discovery implementer-judgment \
  --suggestions-backlog "#24" \
  --workflow-owner "lead maintainer" \
  --change-acceptor maintainer \
  --product-intent-acceptor "Workflow Owner" \
  --manual go@0.1 \
  --release-branch main \
  --stack 192:suspended:bdonaldharris \
  --stack 224:active:bdonaldharris \
  --skill-target claude-code@2.1.277@2026-11-12 \
  --skill-target codex@0.137.0@2026-11-12 \
  --skill-target copilot-cli@1.0.93-1@2026-11-12
```

The canonical skills read these values from the configuration, at the extension points they cite ([How the skills read the configuration](configuration.md#how-the-skills-read-the-configuration)). An agent needs a `garage` binary built from this repository on its `PATH` to resolve them; [`install.sh`](../README.md#install-from-source) builds and installs one. The table explains what each configured choice means for Builder Garage.

| Configured choice | What it means here | Source |
| --- | --- | --- |
| Integration branch ([E1](extension-points.md#e1-integration-branch)) | `staging`. Implementation pull requests target it, and review records resolve it as their `integration_ref`. This changes the destination only, not any gate. | [GOVERNANCE: Changes to `staging` and `main`](../GOVERNANCE.md#changes-to-staging-and-main), [ADR 0004](adr/0004-release-promotion.md) |
| Automated reviewer ([E3](extension-points.md#e3-automated-reviewer)) | None is configured, so the canonical default applies: no automated reviewer. No pull-request review is requested from one, and its absence establishes nothing. If any automated reviewer does report findings on a PR head, they still fire minimum PR-review trigger 2. No tool establishes review authority. | [#52](https://github.com/bdonaldharris/builder-garage/issues/52), [#22 decision](https://github.com/bdonaldharris/builder-garage/issues/22#issuecomment-6830592571) (item 3), [#7 decision](https://github.com/bdonaldharris/builder-garage/issues/7#issuecomment-6817635061) (item 5) |
| Small corrections ([E4](extension-points.md#e4-small-correction-entry-path)) | A small correction that changes no meaning, such as a typo, broken link, or formatting, may be proposed as a pull request without an issue, and does not require independent review. Only the configured classifier, a human authority, decides that a change is a small correction; an agent never does ([F5](responsibility-floor.md#rules)). Maintainer approval is still required. | [CONTRIBUTING: Small corrections](../CONTRIBUTING.md#small-corrections), [pull request template](../.github/PULL_REQUEST_TEMPLATE.md), [#16 decision](https://github.com/bdonaldharris/builder-garage/issues/16#issuecomment-6836671788) (item 1) |
| Discovery ([E5](extension-points.md#e5-discovery-applicability)) | The implementer decides whether discovery is needed, and the Workflow Owner may require it. | [#16 decision](https://github.com/bdonaldharris/builder-garage/issues/16#issuecomment-6836671788) (item 5), [CONTRIBUTING: Discover when warranted](../CONTRIBUTING.md#2-discover-when-warranted) |
| Suggestions backlog ([E7](extension-points.md#e7-improvement-suggestions-backlog)) | Non-blocking review observations and dogfooding friction go to GitHub Discussions, in the configured category whose `applies_when` fits: `suggestions` for improvement observations, usability concerns, and enhancement ideas; `explorations` for research observations, architectural considerations, and discovery candidates; and `bugs` for non-blocking suspected defects. The Questions, Announcements, and Show and tell categories are for the community and are not destinations. A discussion authorizes nothing until the Workflow Owner promotes it into a separately scoped issue, and blocking findings stay on the governing issue or pull request. Suggestions recorded earlier stay on [#24](https://github.com/bdonaldharris/builder-garage/issues/24), the historical record. | [#22 decision](https://github.com/bdonaldharris/builder-garage/issues/22#issuecomment-6830592571) (item 5), [D1 on #290](https://github.com/bdonaldharris/builder-garage/issues/290#issuecomment-7491753430), [CONTRIBUTING: Suggestions, explorations, defects, and questions](../CONTRIBUTING.md#suggestions-explorations-defects-and-questions) |
| Human authorities ([E8](extension-points.md#e8-human-authorities)) | The configured roles are explained in [GOVERNANCE: Workflow Owner](../GOVERNANCE.md#workflow-owner) and [GOVERNANCE: Review requirements](../GOVERNANCE.md#review-requirements). | [#8 decision](https://github.com/bdonaldharris/builder-garage/issues/8#issuecomment-6817923896) (item 1), #18 |
| Release branch ([E11](extension-points.md#e11-release-branch)) | `main`. Only a hotfix-designated issue branches from it and targets it, and a release candidate is promoted into it. Every gate still applies. | [D-A decision on #120](https://github.com/bdonaldharris/builder-garage/issues/120#issuecomment-6984929399), [GOVERNANCE: Hotfixes and staging synchronization](../GOVERNANCE.md#hotfixes-and-staging-synchronization) |
| Stacked pull requests ([E12](extension-points.md#e12-stacked-pull-requests)) | #224 enrolls the TypeScript → React → Next.js initiative (#90 → #91 → #92) as `active`, with `bdonaldharris` as its registry authority. Enrollment takes effect only after this configuration is reviewed and merged into `staging`; determine current eligibility with `garage status`. #192, the GitLab initiative, remains `suspended`: its frozen records are history and grant no destination. | [#224 registry](https://github.com/bdonaldharris/builder-garage/issues/224#issuecomment-7288141769); [stack-aware dependency decision](https://github.com/bdonaldharris/builder-garage/issues/224#issuecomment-7288327216); [decision D4 on #223](https://github.com/bdonaldharris/builder-garage/issues/223#issuecomment-7279774232); [Stacked pull requests](stacked-pull-requests.md) |
| Skill targets ([tooling](tooling-configuration.md)) | The harness targets Builder Garage's maintainer uses, as confirmed by the #37 load test. They grant no workflow authority. | [#37 decision](https://github.com/bdonaldharris/builder-garage/issues/37#issuecomment-6837792244) |

## Other project deltas

These choices qualify the skill text but are not extension-point values.

| Area | Builder Garage choice | Source |
| --- | --- | --- |
| Implementation-review evidence | Agent #2's implementation review is recorded on the originating issue before the change is proposed as a pull request. That record is authoritative, and it governs whether the implementation may advance. | [GOVERNANCE: Review requirements](../GOVERNANCE.md#review-requirements), [CONTRIBUTING: Obtain independent review](../CONTRIBUTING.md#4-obtain-independent-review), [#22 decision](https://github.com/bdonaldharris/builder-garage/issues/22#issuecomment-6830592571) (items 1–2) |
| PR-review condition | An Agent #2 PR review is required when either canonical minimum trigger applies: the PR cannot be shown to be artifact-equivalent to the change Agent #2 approved, or an optional automated reviewer has reported findings on the current PR head. Added triggers are configured at [E2](extension-points.md#e2-additional-pr-review-triggers). The PR review is supplemental to the authoritative issue-recorded implementation review; it does not replace it. When no trigger applies, a Builder Garage PR proceeds on the issue-recorded review, recorded artifact equivalence, CI, and maintainer approval. | [#26 maintainer decision](https://github.com/bdonaldharris/builder-garage/issues/26#issuecomment-6834102663), [#27 maintainer decision](https://github.com/bdonaldharris/builder-garage/issues/27#issuecomment-6833011353), [#22 decision](https://github.com/bdonaldharris/builder-garage/issues/22#issuecomment-6830592571) (item 2), [integration-pr-review: PR-review triggers](../skills/integration-pr-review/SKILL.md#pr-review-triggers) |

## What this adoption does and does not show

Builder Garage's use of its own skills is single-project evidence. It shows that the skills can be carried out end to end in this repository, and it surfaces friction, which is recorded in the configured [GitHub Discussions categories](../CONTRIBUTING.md#suggestions-explorations-defects-and-questions). Friction recorded before the switch stays on [#24](https://github.com/bdonaldharris/builder-garage/issues/24). It does not show that the skills suit other projects. Builder Garage has one maintainer and one stack, and no production deployment, user interface, or database, so several skill sections are not exercised here.

## Changing this profile

This profile changes through the normal [contribution process](../CONTRIBUTING.md). A change to a canonical skill is a framework change, made in its own change. Updating this profile to reflect it is a separate adoption step.
