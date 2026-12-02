# Governance

Builder Garage is an open-source project released under the [MIT License](LICENSE). It is **maintainer-led and community-contributed**: anyone may propose and contribute changes, and maintainers decide what the project accepts.

This document describes who holds decision authority, how decisions are made, what review a change requires, and how this document changes. The contribution procedure itself is in [CONTRIBUTING.md](CONTRIBUTING.md).

## Roles

### Lead maintainer

The project founder, B Donald Harris ([@bdonaldharris](https://github.com/bdonaldharris)), is the initial lead maintainer. The lead maintainer:

- holds final decision authority over the project, including its direction, scope, standards, and governance;
- appoints and removes maintainers;
- decides any question on which maintainers do not reach agreement.

### Maintainers

Maintainers are appointed by the lead maintainer. They participate in reviews and project decisions, triage issues, and approve pull requests. The lead maintainer is also a maintainer.

Current maintainers:

- B Donald Harris ([@bdonaldharris](https://github.com/bdonaldharris)) — lead maintainer

### Workflow Owner

The Workflow Owner is the human authority for workflow decisions that belong to a person rather than to an agent. The canonical skills call this role the workflow owner. For Builder Garage, the Workflow Owner is currently the lead maintainer.

The Workflow Owner is the human authority that accepts product intent for Builder Garage. See [Product-intent acceptance](#product-intent-acceptance).

Builder Garage's project configuration records these human authorities at extension point [E8](docs/extension-points.md#e8-human-authorities), in [`.garage/config.yaml`](.garage/config.yaml). The configured value is authoritative, and this section explains it. Whether a configured authority is human is a governance responsibility; Garage's validation does not certify it.

### Contributors

Anyone who opens an issue, takes part in a discussion, performs a review, or submits a change is a contributor. No prior standing is required.

## Decision-making

Decisions are made in the open, on the GitHub issue or pull request they concern, so that the reasoning stays with the record of the change.

1. Maintainers seek agreement through discussion on the governing issue or pull request.
2. Where maintainers do not agree, the lead maintainer decides.
3. The lead maintainer's decision is final.

Architecture is evolutionary. Detailed design decisions are made within the lifecycle of the change that needs them, as described in [docs/architecture.md](docs/architecture.md), rather than settled in advance.

## Review requirements

A substantive change passes two distinct gates. They answer different questions, and neither substitutes for the other.

| Gate | Question it answers | Performed by | When | Recorded |
| --- | --- | --- | --- | --- |
| **Independent engineering review** | Is the change correct for its issue? | A reviewer independent of the implementation; need not be a maintainer | After implementation, before the change is proposed for integration | On the originating issue |
| **Maintainer approval** | Does the project accept the change? | A maintainer | On the pull request, before merge | As an approving review on the pull request, except as described under [Pull requests authored by a sole maintainer](#pull-requests-authored-by-a-sole-maintainer) |

- The implementer of a change never performs its independent engineering review. Corrections made in response to review findings are independently re-reviewed before the change proceeds.
- Independent approval permits a change to be proposed as a pull request. It does not authorize merge. A change may be committed and pushed to a branch before review only to make it available for review, and it is not proposed until it is approved. Opening a pull request, including a draft, proposes it.
- Maintainer approval does not stand in for a missing independent engineering review.
- The record on the originating issue is the authoritative record of the independent engineering review. A review of the pull request, where one is required, supplements it and never replaces it. Review authority comes from the reviewer's independence and role, not from the tool used, and no GitHub-hosted agent reviewer or vendor integration is required.

The independent review procedure and its review contract are defined by the [independent-implementation-review](skills/independent-implementation-review/SKILL.md) skill. This document does not restate them.

### Product-intent acceptance

Independent engineering review checks a change against its written issue. Whether the result is what was intended for its user is a human judgment, made as part of the project's acceptance of the change. For Builder Garage, the [Workflow Owner](#workflow-owner) is the human authority that accepts product intent.

This adds no gate and changes no skill. The review contract is unchanged. Intent that the issue states is checked by independent review. Intent that the issue does not state is the Workflow Owner's to judge, not the reviewer's.

A pull request that adds or changes a project spec under `docs/specs/` states product intent itself. Accepting it includes the Workflow Owner's acceptance of that intent, with no separate gate ([Project specs](docs/project-specs.md), [#149 decision](https://github.com/bdonaldharris/builder-garage/issues/149#issuecomment-7010610605), item 3).

When a change affects something a user sees or uses, and inspecting it is practical, the Workflow Owner inspects the result in that form before accepting it. Examples are the rendered page rather than its Markdown source, or a command's actual output. This applies only when that condition holds. It is not a step every change must complete.

### Pull requests authored by a sole maintainer

GitHub does not allow the author of a pull request to submit an approving review of it. While the lead maintainer is the only maintainer, maintainer approval of a pull request the lead maintainer authored cannot be recorded as an approving review. Until another authorized maintainer is available, such a pull request proceeds as follows:

- Independent engineering review remains mandatory. This section does not change when it is required, who may perform it, or where it is recorded.
- Maintainer acceptance remains a separate decision. Independent engineering approval does not imply it.
- After independent engineering approval, the lead maintainer records explicit project acceptance in a structured maintainer-acceptance comment on the pull request, described below.
- That comment is documented project acceptance. It is not a GitHub approving review, and it does not satisfy a branch protection rule or ruleset that requires an approving review.
- The repository's rules must therefore permit this workflow, and must do so without weakening independent engineering verification. See [docs/repository-configuration.md](docs/repository-configuration.md#sole-maintainer).

This applies only to pull requests authored by the sole maintainer. Pull requests from other contributors receive the maintainer's approving review as usual. An approving GitHub review remains the standard record of acceptance whenever one can be given.

#### The maintainer-acceptance comment

The comment is a top-level comment in the pull request's conversation, not a review and not a comment on an issue. Its first line is exactly:

```text
[MAINTAINER — ACCEPTANCE]
```

A fenced YAML block follows, with exactly these fields:

```yaml
garage_acceptance: 1
pull_request: <the pull request number>
head: <the full SHA of the accepted commit>
accepted_by: <the accepting maintainer's GitHub login>
acceptance: accepted
recorded_by: human      # human | agent_on_behalf
```

- **Identity.** `accepted_by` is the pull request author's login, and the comment is posted from that same authenticated account.
- **Head.** The comment accepts the commit it names. After a new commit is pushed, the acceptance applies to the earlier commit only, and acceptance of the new head is recorded again.
- **Agent-assisted recording.** An agent may post the comment on the maintainer's behalf only after the maintainer explicitly accepts the identified pull request and commit. It sets `recorded_by: agent_on_behalf`, and the comment states, after the block, that it was posted on the maintainer's behalf following their authorization. An agent never determines, infers, or grants acceptance itself.
- **Earlier comments.** Acceptance recorded as a free-text comment before this format was defined remains valid under the procedure in effect when it was recorded. It is not reinterpreted or invalidated.

`garage status` reports a well-formed comment as evidence of human acceptance when the GitHub data shows the following:
- it names the pull request;
- its author's association counts (owner, member, or collaborator);
- its posting account, `accepted_by`, and the pull request author are one login.

It labels the posting identity as checked, and the authorization behind an agent-posted comment as asserted. It flags a comment edited after posting. It reports why a malformed or mismatched comment is not evidence. Status does not establish that the author is the only maintainer, that they hold change-acceptor authority, or that an agent was authorized. It reports evidence, not compliance. These rules are the [#262 decisions](https://github.com/bdonaldharris/builder-garage/issues/262#issuecomment-7330022408).

Once additional authorized maintainers are available, a maintainer-authored pull request receives approval from another maintainer under the normal process.

## Changes to `staging` and `main`

Builder Garage integrates on `staging` and releases from `main` ([ADR 0004](docs/adr/0004-release-promotion.md)):

- **`staging`** is the integration branch ([E1](docs/extension-points.md#e1-integration-branch)). Implementation pull requests target `staging`, except for an issue enrolled in an active [stack](#stacked-pull-requests).
- **`main`** is the default branch, the public released-code branch, and the release branch ([E11](docs/extension-points.md#e11-release-branch)). It changes only through the promotion of a release candidate, or the pull request of a hotfix-designated issue (below). Releases follow the [release runbook](docs/release-runbook.md).
- **Both change only through pull requests,** merged with merge commits. No one pushes to either directly, including maintainers.
- **A pull request merges only** after maintainer approval and after all required checks pass.
- **An issue integrated into `staging` stays open until its release is promoted.** GitHub closes an issue on merge only into the default branch, so the promotion pull request closes the release's member issues.

The canonical [integration-pr-review](skills/integration-pr-review/SKILL.md) skill opens an integration pull request against the integration branch configured at E1 in [`.garage/config.yaml`](.garage/config.yaml): `staging`, which is also the canonical default. For a hotfix-designated issue, it targets the release branch configured at E11 instead; an issue enrolled in an active [stack](#stacked-pull-requests) targets its registered stack target. Builder Garage applies that workflow's review, validation, and authorization requirements in full. These scoped destinations change the target only. They do not change or relax any gate the skill defines.

The human approval that skill requires before merge is the maintainer approval described under [Review requirements](#review-requirements).

How far the repository's settings currently enforce these rules is recorded in [docs/repository-configuration.md](docs/repository-configuration.md).

## Hotfixes and staging synchronization

Builder Garage configures `staging` as its integration branch and `main` as its release branch ([E11](docs/extension-points.md#e11-release-branch)), since the cutover tracked by [#140](https://github.com/bdonaldharris/builder-garage/issues/140). This section governs how a hotfix reaches `main` and returns to `staging`. The [release runbook](docs/release-runbook.md#hotfixes) gives the steps.

It carries out decision 6 of the [release-promotion decision](https://github.com/bdonaldharris/builder-garage/issues/120#issuecomment-6962490422), as clarified by the [hotfix-synchronization amendment](https://github.com/bdonaldharris/builder-garage/issues/120#issuecomment-6984649202) and the [D-A and D-E decisions](https://github.com/bdonaldharris/builder-garage/issues/120#issuecomment-6984929399).

A hotfix and its staging synchronization are separate artifacts, with separate records.

### The hotfix

- **Entry.** A defect in the latest release that cannot wait for the next promotion. Security fixes are the canonical case.
- **Designation.** The Workflow Owner designates the issue with a [hotfix-designation record](https://github.com/bdonaldharris/builder-garage/issues/139#issuecomment-6989280538) on it, as the [registry](docs/extension-points.md#e11-release-branch) defines. A label is never a designation, and an agent never designates an issue.
- **Branch and pull request.** The hotfix branch starts from `main`, and its pull request targets `main` with `Closes #N`. It merges with a merge commit.
- **Review.** Every gate applies unchanged, including issue-recorded independent review and maintainer approval.
- **Release.** The hotfix is released as `main`'s next patch version, through the normal tag, dry-run, and release steps. It may be released without waiting for conflicts in `staging`.

### The staging synchronization

Immediately after the hotfix merges, it is synchronized from `main` into `staging`:

- **Clean.** A `main` → `staging` pull request that merges without conflict, by merge commit. It is linked from the hotfix issue as that hotfix's synchronization.
- **Conflicted.** A distinct change, not administrative cleanup within the already-reviewed hotfix:
  - **The synchronization issue.** A new issue, linked to the hotfix issue, records:
    - the conflict;
    - the resolution decision;
    - the resulting behavior in `staging`;
    - the original hotfix it preserves;
    - validation evidence;
    - the independent-review disposition.
  - **The branch.** A short-lived `backmerge/vX.Y.Z` branch, cut from `staging`, into which `main` is merged and the conflict resolved. Its pull request targets `staging`, so the ordinary workflow applies.
  - **Behavior.** The hotfix's required behavior is preserved in the upcoming release, even if the `staging` implementation differs or needs an additional correction.
  - **Review.** The synchronization is independently reviewed and validated before it merges. It is never folded into the hotfix's review.

**Provenance is not behavior.** After the synchronization, `main` is an ancestor of `staging`. That ancestry is provenance only. The synchronization's review and tests establish that the hotfix's behavior is preserved.

### Release gating

- The next release issue lists every relevant hotfix and synchronization issue.
- No release candidate is cut or promoted unless `staging` incorporates every hotfix currently on `main`.
- **A hotfix after a release candidate is cut,** under a different version: synchronize it, abandon that candidate, and cut the next candidate sequence number.
- **Version collision.** If a hotfix is released under the version an open release candidate targets:
  1. Abandon that candidate.
  2. Close its release issue as superseded by the hotfix release.
  3. Open a new release issue for the next valid Semantic Versioning release, carrying forward the unreleased accepted work.
  4. Cut its first candidate as `release/vNEXT-rc.1`.

  A released version is never reused as another release candidate.

## Stacked pull requests

A dependency-ordered initiative may be implemented as a stack: its issues are developed on protected stack branches outside `staging`, then integrated into `staging` in order. Stacking is optional, configured at [E12](docs/extension-points.md#e12-stacked-pull-requests), and the procedure is in [Stacked pull requests](docs/stacked-pull-requests.md). The capability is **not yet verified end to end** ([#224](https://github.com/bdonaldharris/builder-garage/issues/224)).

- **Authorization.** The Workflow Owner authorizes a stack. A stack is enrolled, suspended or completed only by a reviewed change to `.garage/config.yaml` merged into `staging`, the trusted configuration. Its registry, on its registry issue, counts only when one of its configured registry authorities wrote it. A pull request's declaration, label or branch name never grants a stack destination.
- **Shape.** A stack is one linear chain. A governing issue belongs to at most one active stack. Work not enrolled in an active stack follows the ordinary rules above.
- **Gates.** A stack changes destinations only. Every enrolled change keeps its independent review on the originating issue, the PR-review triggers, the required checks, the maintainer's approval, artifact equivalence against its actual target, and its Environment / Deployment Requirements.
- **Protection and maintenance.** Stack branches are protected with no bypass before they become targets. They change only through pull requests: feature PRs, and maintenance PRs for corrections and synchronization.
- **Completion.** A stack completion record on the registry issue precedes any cleanup of its protections and branches. Cleanup needs separate authorization, and completion authorizes no release.

**Builder Garage's stacks.** The [#224 manual stack](https://github.com/bdonaldharris/builder-garage/issues/224#issuecomment-7288141769) enrolls TypeScript → React → Next.js (#90 → #91 → #92) as active, effective only after the configuration change is reviewed and merged into `staging`. Determine current enrollment and permitted destinations from trusted `garage status`; configuration enrollment establishes neither branch protection nor implementation approval. Full lifecycle and consumer-repository compatibility verification remain outstanding on #224. The [#192](https://github.com/bdonaldharris/builder-garage/issues/192) GitLab stack remains suspended. Its frozen registry and its pull requests' declarations are read as history, under the historical format they were recorded in, and grant no destination ([decision D4](https://github.com/bdonaldharris/builder-garage/issues/223#issuecomment-7279774232)). The [scoped-exception decision](https://github.com/bdonaldharris/builder-garage/issues/192#issuecomment-7086004624) that restricted stacking to #192 was superseded on that point by the Workflow Owner's [scope clarification](https://github.com/bdonaldharris/builder-garage/issues/196#issuecomment-7279398893).

## Conduct and security

Maintainers are responsible for enforcing the [Code of Conduct](CODE_OF_CONDUCT.md). Vulnerability reports are handled as described in [SECURITY.md](SECURITY.md).

## Licensing

Builder Garage is licensed under the [MIT License](LICENSE), which permits use, modification, and redistribution, including in proprietary derivative works, provided the copyright and permission notices are preserved. Contributions are accepted under the same license.

## Changing this document

Governance changes follow the normal contribution process: an issue describing the proposed change and its reasons, followed by a pull request. The originating issue is the place for community comment. A governance change requires the lead maintainer's approval.
