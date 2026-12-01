# Operating Environments

**Status:** Canonical. Documented under [#242](https://github.com/bdonaldharris/builder-garage/issues/242), following the [#219 discovery report](https://github.com/bdonaldharris/builder-garage/issues/219#issuecomment-7312195645) and the [#242 decision](https://github.com/bdonaldharris/builder-garage/issues/242#issuecomment-7312474817), which accepts this page's support position as product intent. It describes Builder Garage as of `staging` at `23f1f30afc68b93fcd34136668ee048c61c59a92`. Later updates: the `garage status` and `garage web` rows for [#243](https://github.com/bdonaldharris/builder-garage/issues/243), and "The controlling rule" and "Local history across environment changes" for [#249](https://github.com/bdonaldharris/builder-garage/issues/249).

Builder Garage is built around Git projects hosted on GitHub. This page says what works, and what doesn't, in four operating environments. It describes support under the current [responsibility floor](responsibility-floor.md). Reduced capability in an environment is never equivalent engineering assurance.

## The four environments

| Environment | What it is |
| --- | --- |
| **GitHub-integrated** | A Git project whose remote is on GitHub, the supported integrated forge. This is the full model. |
| **Unsupported remote forge** | A Git project hosted on another forge, such as GitLab, Bitbucket, Azure DevOps, or a self-hosted Git service. Builder Garage does not integrate with that forge. |
| **Local Git** | A Git project with no remote. |
| **No source control** | A project that is not in a Git repository. |

Hosting a project on another Git-based forge is not integration with that forge. GitHub remains the only supported integrated forge. Builder Garage offers no integration with other forges: no provider API support, authentication, or issue, merge-request, CI, or release automation. On another forge, you manage issues, merge requests, acceptance, and delivery there yourself, outside Builder Garage.

## The controlling rule

Responsibility-floor rule [F8](responsibility-floor.md#rules) requires workflow evidence to be durable on the governing GitHub issue or pull request. A conversation, a local file, or developer-local history is never the record, and no configuration can relax this.

So every workflow that must write a record needs a governing GitHub issue, and for integration a GitHub pull request:

- discovery (`engineering-discovery-workflow`);
- readiness, when its report is recorded (`implementation-readiness-workflow`);
- implementation and correction (`application-implementation-workflow`);
- independent review (`independent-implementation-review`);
- pull-request review and finalization (`integration-pr-review`);
- issue authoring (`issue-authoring-workflow`, and the authoring sections of the other skills).

Each of these first checks that the GitHub issue or pull request it must write to exists and can be read. Outside a GitHub-integrated project that check fails, so the workflow stops with its own defined stop, such as `MATERIAL BLOCKER`, before substantive work.

- Readiness checks only when its report will be recorded.
- Issue authoring checks that its sources can be read on GitHub and that its target is a GitHub repository.
- Independent review's check is its existing prerequisite: the Agent #1 record it reviews must already be on the governing issue or pull request.
- Pull-request review checks the governing issue, and the pull request once it exists. A pull request that doesn't exist yet is not a missing location, because opening it is that skill's work.
- The authoring sections of the other skills author only after their own skill's record is written.

Work that has no written and verified GitHub record is not a Builder Garage record.

[Developer-local history](../README.md#local-workflow-history) (`garage record`, `garage history`) is a private annotation, never evidence, in every environment.

## What works everywhere

These need no GitHub record:

- **Project configuration.** `garage init` and `garage config` (`validate`, `show`, `get`, `set`, `unset`, `add`, `remove`) work in all four environments, including a directory that is not in a Git repository. Guided `garage init` suggests the integration branch from `origin/HEAD` when there is one.
- **Skills and manuals.** `garage skills install` and `garage skills verify` work in all four environments. Installed skills stay current when a project later adopts Git or adds a remote.
- **Explanations, prompts, and spec drafts.** `implementation-knowledge-workflow`, `prompt-authoring-workflow`, and `project-spec-workflow`'s drafting produce output in the conversation, or in a file only when asked, and write no workflow record. Their limits by environment are in the table below.
- **`garage update check`** reports Builder Garage's own latest release, whatever environment the project is in.

## Capability support

- **Supported**: works as in the full model.
- **Conditional**: works within the stated condition.
- **Unavailable**: Builder Garage does not provide it in that environment. *(F8)* marks a capability unavailable because of the floor rule above.

| Capability | GitHub-integrated | Unsupported remote forge | Local Git | No source control |
| --- | --- | --- | --- | --- |
| Discovery and requirements analysis | Supported | Unavailable *(F8)*. An agent can investigate the repository, but discovery can't complete without its GitHub record. | Unavailable *(F8)*, as for an unsupported forge | Unavailable *(F8)*. An investigation also can't cite a revision, only the files as inspected. |
| Implementation | Supported | Unavailable *(F8)*. Changes can be made, but governed implementation needs the issue-recorded independent review. | Unavailable *(F8)*, as for an unsupported forge | Unavailable. There is no artifact identity and no rollback. |
| Independent review and inspection | Supported | Unavailable *(F8)*. The review contract and [artifact identity](review-evidence.md) need only local Git, but the review record needs GitHub. | Unavailable *(F8)*, as for an unsupported forge | Unavailable. An artifact can't be identified without Git ([F7](responsibility-floor.md#rules)). |
| Change tracking and comparison | Supported, including `garage status` | Conditional: Git diffs and artifact identity work. `garage status` is unavailable. | Conditional, as for an unsupported forge | Unavailable. Builder Garage does not replace source control. |
| Implementation isolation | Supported (branches, worktrees) | Supported (local branches, worktrees) | Supported (local branches, worktrees) | Unavailable |
| Evidence preservation | Supported (GitHub records) | Unavailable *(F8)*. Records in your forge are outside Builder Garage. | Unavailable *(F8)* | Unavailable *(F8)*, and `garage record` refuses to run |
| Human acceptance | Supported (on the pull request) | Conditional: you accept changes through your own forge's merge requests. Builder Garage records and recognizes none of it. | Unavailable *(F8)*: there is no venue for the record | Unavailable *(F8)* |
| Application documentation | Supported | Conditional: drafting works. Committing documentation is a change, so it follows Implementation. | Conditional, as for an unsupported forge | Conditional: drafting only, unversioned and unreviewed |
| Implementation knowledge artifacts | Supported | Supported, in the conversation, at a Git revision. Publishing is up to you. | Supported, as for an unsupported forge | Conditional: there is no revision, so an explanation covers only the unversioned files as inspected |
| Prompt authoring | Supported | Supported. References to your forge's items are plain text. | Conditional: there is no issue to route missing requirements to | Conditional, as for local Git |
| Shipping and delivery | Supported (pull request, integration branch, promotion) | Unavailable. You integrate, release, and deploy through your own forge. Builder Garage takes no part. | Unavailable *(F8)* | Unavailable |
| Historical analysis | Supported (GitHub records, Git history, local annotation) | Conditional: Git history, and local annotation, which is never evidence. Workflow history lives in your forge. | Conditional: Git history and local annotation. The annotation starts a new history file if a remote is added later. | Unavailable: `garage record` and `garage history` refuse to run |
| Recovery and rollback | Supported (Git) | Supported (Git) | Conditional: Git works, but with no remote there is no off-machine copy | Unavailable |

## Commands by environment

| Command | GitHub-integrated | Unsupported remote forge | Local Git | No source control |
| --- | --- | --- | --- | --- |
| `garage init`, `garage config` | Works | Works | Works | Works |
| `garage skills install`, `verify` | Works | Works | Works | Works |
| `garage record`, `garage history` | Works | Works | Works | Refuses: not inside a Git repository. `garage history list --all-local` still lists every local history file. |
| `garage status` | Works, with `gh` installed and authenticated. A GitHub Enterprise Server origin is read only when `gh`'s `GH_HOST` names its host. Builder Garage does not verify that the host is GitHub Enterprise Server. | Unavailable. It refuses the origin host before running `gh`, names the host, and reports that GitHub was not consulted. | Unavailable: the repository has no origin remote | Unavailable: not inside a Git repository |
| `garage web` | Works | Its local-history view works. Its status view is unavailable, and gives the same reason as `garage status`. | Its local-history view works. Its status view is unavailable. | It starts, but both views report that the project is not inside a Git repository |
| `garage update check` | Works | Works | Works | Works |

## Local history across environment changes

Local history is keyed to the repository's identity: the normalized URL of its `origin` remote. When there is no `origin`, the key is its Git common directory, which every worktree of one clone shares. Other remotes are never read.

The project therefore switches to a different local history file when:

- `origin` is added or removed. Removing it returns to the file keyed by the Git common directory;
- `origin` changes to a URL that normalizes differently, such as on a move to another forge.

Adding another remote, or changing `origin` between equivalent forms of the same URL, such as HTTPS and SSH, keeps the same file. Earlier events stay in their own file, which `garage history list --all-local` lists. Histories are never merged. A project with no source control records no local history.

None of this affects GitHub records, which are the only workflow evidence.

## What Builder Garage never does

Builder Garage never initializes source control, creates remotes, or publishes local content on its own. Moving between environments is your decision and your action.

In a GitHub-integrated project, the implementation workflow commits, pushes the issue branch, and opens a pull request only after independent review approves the change, as [application-implementation-workflow](../skills/application-implementation-workflow/SKILL.md#phase-4--commit-push-and-integration-pr) defines. That is workflow-authorized integration, not publication on Builder Garage's own initiative.
