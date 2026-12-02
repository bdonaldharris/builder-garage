# Evidence Grounding

**Status:** Canonical. Defined under [#238](https://github.com/bdonaldharris/builder-garage/issues/238), following the [#218 discovery report](https://github.com/bdonaldharris/builder-garage/issues/218#issuecomment-7296412285), the [shared #217/#218 decision](https://github.com/bdonaldharris/builder-garage/issues/218#issuecomment-7296654025) (reciprocal on [#217](https://github.com/bdonaldharris/builder-garage/issues/217#issuecomment-7296654503)), the [#218 decision](https://github.com/bdonaldharris/builder-garage/issues/218#issuecomment-7296675708) (D4), and the [#218 follow-up decision](https://github.com/bdonaldharris/builder-garage/issues/218#issuecomment-7296835922) (item 3).

Skills that describe software, such as what it is meant to do, how it is built, and why, share one evidence vocabulary and claim-grounding procedure. The procedure is the "Evidence grounding" section, which appears identically in each skill that uses it, and a test keeps the copies byte for byte identical. The skill section governs; this document summarizes it and does not restate it in full.

## Who carries it

| Skill | Technician |
| --- | --- |
| [implementation-knowledge-workflow](../skills/implementation-knowledge-workflow/SKILL.md) | `knowledge` |

#218 owns the procedure. #217's later documentation skill carries the same section unchanged, and does not define its own vocabulary.

## Summary

- **Six categories.** Each substantive claim is Intended, Implemented, Verified, Documented rationale, Inference, or Unavailable, with the meanings recorded in the shared decision.
- **Checked and asserted.** The existing distinction between checked facts and asserted claims is kept. An independent review verdict is an asserted disposition: its existence and its link to an artifact may be checked, but it is never presented as proven behavior.
- **Grounding requirements.** Claims rest on identifiable evidence at an identified revision. Intended behavior is kept apart from the implementation. Rationale is never invented, and inference is never presented as fact. Limits and incomplete coverage are stated. Every audience gets the same evidentiary standard. Related claims may be grouped under one category.

## What does not change

- The `garage-evidence` format and [Review evidence](review-evidence.md) are unchanged. An artifact grounded under this procedure is not a workflow record, and carries no evidence or authoring block.
- The discovery and review contracts are unchanged. Discovery's separation of evidence from interpretation, and the [Evidence-bounded claims](principles.md) principle, are reused, not redefined.
