# Stacked pull requests

**Status:** implemented under [#224](https://github.com/bdonaldharris/builder-garage/issues/224). **Not yet verified end to end.** The full stack lifecycle has not yet run in a live repository, and consumer-repository compatibility has not yet been verified. Until both are recorded on #224, the capability is not represented as fully operational for consumers ([#224 readiness](https://github.com/bdonaldharris/builder-garage/issues/224#issuecomment-7280099230), clarification 3).

A stack is a dependency-ordered initiative whose issues are implemented on protected stack branches outside the integration branch, and then integrated into it in order. Stacking is an optional capability for any project that adopts Builder Garage ([E12](extension-points.md#e12-stacked-pull-requests)). It is disabled by default. Work that is not enrolled in an active stack follows the ordinary destination rules: E1, or E11 for a designated hotfix.

A stack changes where pull requests go, never a gate. Every enrolled change keeps its readiness, its Agent #1 implementation record, its separately invoked Agent #2 review on the originating issue, any PR-review triggers, the required checks, the change acceptor's approval, artifact equivalence, and its Environment / Deployment Requirements.

The decisions behind this capability are the Workflow Owner's [scope clarification](https://github.com/bdonaldharris/builder-garage/issues/196#issuecomment-7279398893) and [decisions D1–D5](https://github.com/bdonaldharris/builder-garage/issues/223#issuecomment-7279774232), from [discovery #223](https://github.com/bdonaldharris/builder-garage/issues/223#issuecomment-7279487233).

## Configuration

A project lists its stacks in `.garage/config.yaml` (E12):

```yaml
project:
  stacks:
    - registry_issue: 240
      state: active          # active | suspended | completed
      registry_authorities:  # GitHub logins whose registry records count
        - octocat
```

Or, from the command line: `garage config add stack 240:active:octocat`.

- **`registry_issue`** is the issue that holds the stack's registry. Each issue may be configured once.
- **`state`:**
  - `active`: the stack grants destinations.
  - `suspended`: the stack's records are read as history only.
  - `completed`: the stack is not read.
- **`registry_authorities`** are the GitHub logins whose registry records count for this stack. A record counts only when its author is one of them and GitHub reports the author as an owner, member or collaborator. Association alone never counts (D2).
- **At most four stacks may be active or suspended** at once, so that `garage status` reads them all in its first query, keeping the [#137](https://github.com/bdonaldharris/builder-garage/issues/137#issuecomment-6992337101) limit of one query plus at most one follow-up. Completed stacks do not count toward the limit.

### Trusted configuration

A pull request must never be able to grant itself stack authority or eligibility (D2). So:

1. **The integration branch is the trusted source.** `garage status` reads `.garage/config.yaml` from the integration branch's tip on GitHub, in the same first query.
2. **The default branch anchors which branch that is.** Status also reads the default branch's configuration. It trusts the integration branch's copy only when the default branch's configuration names that same integration branch. A pull request that renames E1 to its own branch therefore gains nothing.
3. **The checkout's configuration chooses only what is read.** It must equal the trusted copy. When it differs, for example on the branch of a pull request that adds a stack, status grants no stack destination and reports why.
4. **A missing or unreadable trusted copy grants nothing.** Status reports stack membership as unknown, and undeclared pull requests into E1 keep every ordinary gate.

A stack is therefore enrolled, suspended, completed or changed only by a reviewed change to `.garage/config.yaml` that has merged into the integration branch. Agents determine enrollment and permitted targets from `garage status`, never from a checkout's own configuration file.

## The registry

The registry is the latest comment on the registry issue whose first line is `[WORKFLOW OWNER — STACK REGISTRY]`, by a configured registry authority, followed by one fenced YAML block:

```yaml
garage_stack: 2
program_issue: 240
repository: acme/app
entries:
  - issue: 241
    sequence: 1
    branch: stack-240/issue-241
    direct_prerequisite:
      branch: develop            # the integration branch
  - issue: 242
    sequence: 2
    branch: stack-240/issue-242
    direct_prerequisite:
      issue: 241
      branch: stack-240/issue-241
      pull_request: 250          # omitted until the predecessor's PR exists
```

- **`program_issue`** is the registry issue. **`repository`** is the repository the stack lives in.
- **The entries form one linear chain** (D3). The first entry depends on the integration branch. Each later entry depends directly on the entry before it. There is no dependency graph: independent work belongs in a separate stack, or in no stack.
- **Branches** are unique within the registry, and are never the integration branch, the release branch, or a `maintenance/` branch.
- **A later entry's `pull_request` may be omitted** until the predecessor's reviewed PR exists. An entry whose predecessor PR is unbound cannot use its stack destination, including for maintenance. To bind it, a registry authority publishes a new complete registry.
- **The registry records the branch plan only.** It does not assert that branches or PRs exist, or that protection is active.
- **One active stack per issue.** A governing issue may belong to at most one active stack. An issue that two active stacks enroll gets no stack destination from either. While another active stack's registry is unreadable, missing, or invalid, it cannot be known whether that stack also enrolls the issue, so no stack destination is granted either.

The latest counted record always governs. A registry is never edited: every change is a new complete record, so the history of the plan stays on the registry issue.

## Feature pull requests

### Before an implementation PR exists

Run `garage status <governing issue>` to determine trusted enrollment and the destination before starting implementation. It uses the same trusted configuration and authorized registry as PR status, matching the issue's number rather than references in its body. No early or draft PR is needed.

The report names the stack and lifecycle state, sequence, registered implementation branch, direct prerequisite and its bound PR when present. It distinguishes the **planned initial destination**, the registry's prerequisite branch, from the **currently permitted target** under mechanically verified stack routing conditions. The latter may change after a predecessor merges. A missing prerequisite binding, invalid or unreadable predecessor chain, untrusted configuration, invalid registry, or overlapping or unknown active membership grants no eligible stack destination and reports the reason. Suspended enrollment is history only; completed stacks are not read. Issues outside resolved active stacks retain ordinary behavior.

The report does not certify predecessor completion, independent approval, artifact availability or equivalence, live protection, or human authorization. Those procedural requirements and any issue-specific dependency or integration hold remain in force. A planned branch is not proof that the branch exists. A mechanically permitted target alone authorizes no implementation or integration.

Issue status reads the trusted configuration and registries in its primary query and any registered predecessor PRs in at most one shared follow-up, preserving the #137 read limit. It never fabricates the issue's future PR or requests missing PR numbers.

### After independent implementation approval

- **Branch and kind.** A feature branch starts from its registered direct prerequisite. Its PR is kind `implementation`, and names exactly its registered governing issue.
- **Target.** It targets the prerequisite's branch until the prerequisite PR merges. Afterward, its permitted target is the branch the prerequisite's change merged into, followed through any later merge of that branch, ending at E1.
- **Declaration.** The PR body carries this declaration, kept accurate through merge, because status reads only the current body:

  ````markdown
  ## Stack dependency

  ```yaml
  garage_stack: 2
  program_issue: 240
  sequence: 2
  direct_prerequisite_issue: 241    # 0 for the first entry
  direct_prerequisite_pr: 250       # 0 for the first entry
  target_branch: stack-240/issue-241
  ```
  ````

- **E1-targeting PRs.** When an active registry enrolls the governing issue, the declaration and every stack check apply even to a PR that targets E1.
- **Ref ownership.** A registered branch is that branch in the registry's repository. A same-named branch in a fork is a different branch.
- **Artifact identity.** For a stack PR, the evidence `integration_ref` is the current commit of the actual target branch, not E1. Retargeting, target movement and synchronization require recomputation. If equivalence with the latest applicable Agent #2 approval cannot be shown, minimum PR-review trigger 1 applies.

## Maintenance

Corrections and synchronizations of a stack branch use a temporary `maintenance/stack-<registry issue>/<name>` head into the entry's registered branch. The PR is kind `implementation` and governs only the entry's issue:

````markdown
## Stack maintenance

```yaml
garage_stack: 2
program_issue: 240
entry_issue: 242
purpose: synchronize          # correction | synchronize
upstream: develop             # correction: the entry's branch; synchronize: E1 or the direct predecessor's branch
upstream_pr: 0                # the direct predecessor's PR when propagating from it
target_branch: stack-240/issue-242
correction_record: <correction only: the issue's latest correction record>
agent2_disposition: <correction only: its approving Agent #2 disposition>
```
````

- **A correction** is performed and reviewed under the affected issue. It links that issue's latest correction record and the approving Agent #2 disposition of that correction.
- **A synchronization** comes only from E1, with `upstream_pr: 0`, or from the registered direct predecessor's branch, naming its PR.
- **Propagation.** When a predecessor changes, its current branch is propagated to the direct dependent through a maintenance PR, then downstream in order. A merge into E1 alone is not propagation.
- **Conflicts.** A conflict resolution that changes the artifact follows the ordinary equivalence and re-review rules.

## Protection

Before a stack branch becomes a direct-prerequisite target, a maintainer protects that exact ref (`refs/heads/<branch>`). The protection rule:

- has no bypass actors;
- requires a pull request, and allows merge commits only;
- requires the project's required checks;
- blocks force pushes, non-fast-forward updates and deletion;
- names the stack's exact refs, never a broad pattern that also protects unrelated branches.

The maintainer verifies the live rule and records the verification on the registry issue. `garage status` does not attest protection. Missing or changed protection is a material blocker for every PR that targets the branch. Changing repository settings always needs the project's own authorization.

## Completion

When every entry is integrated or otherwise dispositioned, a registry authority records the stack completion record on the registry issue (D5):

````markdown
[WORKFLOW OWNER — STACK COMPLETION]

```yaml
garage_stack_completion: 1
program_issue: 240
registry: <URL of the governing registry record>
entries:
  - issue: 241
    disposition: integrated   # integrated | withdrawn | carried-forward
    pull_request: 250
    merge_commit: <its merge commit, when integrated>
    review: <URL of its approving Agent #2 review>
integrated_into: develop
checks: <URL of the required-check evidence for the integrated result>
human_acceptance: <URL of the change acceptor's acceptance>
final_verification: <URL of the final integrated verification>
exceptions: none            # or what remains, and why
cleanup_eligible: true
```
````

The record establishes:

- the disposition of every registered entry;
- the dependency-ordered integration evidence;
- the review and re-review evidence;
- the required checks and human acceptance;
- the final integrated verification;
- any limitations or exceptions;
- whether cleanup is eligible.

**What completion allows.** Only once the record exists do the stack's temporary protections and branches become eligible for cleanup, and cleanup itself still needs separate explicit authorization. A completion record authorizes no release and no repository-settings change. After it, the stack is marked `completed` in configuration through a reviewed change, and Garage stops reading it.

The completion record is a durable record; Garage does not parse it, and no command or automated gate enforces it. A future change may add one if a need is shown.

## What `garage status` reports

| Situation | Report |
| --- | --- |
| No stacks configured | Ordinary rules. A stack declaration is refused: stacking is not enabled. |
| Trusted configuration missing, unreadable or different from the checkout's | Stack membership unknown; no stack destination; ordinary E1 gates for undeclared PRs into E1. |
| Declaration in an active stack, matching the registry and chain | Kind implementation, with a registered destination in that stack. |
| Undeclared PR whose issue an active stack enrolls | Not eligible: the declaration is required. |
| Issue enrolled in two active stacks | Not eligible. |
| Declaration in an active stack while another active stack's registry is unresolved | Not eligible: membership in the other stack is unknown. |
| Declaration in a suspended stack, matching the registry as recorded | Historical only. No stack destination. |
| Declaration naming a completed or unconfigured stack | Not eligible. |

## The #192 GitLab stack (historical)

Builder Garage's first stack was the GitLab initiative on [#192](https://github.com/bdonaldharris/builder-garage/issues/192), delivered by [#196](https://github.com/bdonaldharris/builder-garage/issues/196). The Workflow Owner [suspended](https://github.com/bdonaldharris/builder-garage/issues/192#issuecomment-7264595793) that initiative, and its records are frozen.

- **Format.** Its registry uses the historical `garage_stack: 1` format, marked `[WORKFLOW OWNER — GITLAB STACK REGISTRY]`. That format is read only on issue #192, with the rules it was recorded under:
  - six entries;
  - a merged prerequisite-change PR (#203, for #196);
  - `maintenance/stack-192/` maintenance heads.
- **Configuration.** Builder Garage's configuration lists #192 as `suspended`. Its registry and its pull requests' declarations (#206, #209, #211, #212, #213) are therefore reported as historically valid and grant nothing.
- **Nothing is changed.** Compatibility changes nothing on #192, its branches, its pull requests, or its temporary ruleset ([Repository configuration](repository-configuration.md#temporary-gitlab-stack-ruleset-historical)).
