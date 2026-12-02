# Workbench

Reusable skills, workflows, tools, and engineering procedures live at the Workbench.

## Current canonical artifacts

Engineering skills currently remain in [`../skills/`](../skills/) to preserve existing installation paths, references, and invocation contracts. This shop area organizes how those procedures are discovered and used; it does not duplicate their authoritative contents.

- [Application implementation](../skills/application-implementation-workflow/SKILL.md)
- [Engineering discovery](../skills/engineering-discovery-workflow/SKILL.md)
- [Implementation knowledge](../skills/implementation-knowledge-workflow/SKILL.md), with the shared [evidence-grounding procedure](../docs/evidence-grounding.md)
- [Implementation readiness](../skills/implementation-readiness-workflow/SKILL.md)
  - [Readiness report template](../skills/implementation-readiness-workflow/templates/readiness-report.md): an optional starting point for planning a change, with the sections of the skill's [readiness output](../skills/implementation-readiness-workflow/SKILL.md#readiness-output). Filling it in is not a readiness assessment.
- [Independent implementation review](../skills/independent-implementation-review/SKILL.md)
- [Integration PR review](../skills/integration-pr-review/SKILL.md)
- [Issue authoring](../skills/issue-authoring-workflow/SKILL.md)
- [Project spec](../skills/project-spec-workflow/SKILL.md)
  - [Project spec template](../skills/project-spec-workflow/templates/project-spec.md): an optional starting point for a project's specification, with the sections of the skill's [spec output](../skills/project-spec-workflow/SKILL.md#spec-output). Filling it in is not an accepted spec. See [Project specs](../docs/project-specs.md).
- [Prompt authoring](../skills/prompt-authoring-workflow/SKILL.md)

Follow the canonical skill contracts, not a summary here.

## Boundary

The Workbench owns *how* engineering work is done. It does not decide who performs the work ([Crew](../crew/)), whether the result is correct ([Inspection](../inspection/)), or how accepted work is integrated and promoted ([Shipping](../shipping/)).

## Status

This directory contains documentation only. The Workbench's content today is the set of skills listed above; no tooling has been implemented. See the [architectural direction](../docs/architecture.md).
