# Provright agent skills

This directory holds the Provright delivery skills. They are written for the
product repository, not for the sibling planning corpus.

| Skill | Purpose |
| --- | --- |
| [`plan`](skills/plan/SKILL.md) | Draft a phase plan in the sibling planning corpus. |
| [`next-steps`](skills/next-steps/SKILL.md) | Execute one phase plan step at a time with TDD. |
| [`review-code`](skills/review-code/SKILL.md) | Review changes for correctness, security, tests and conventions. |
| [`commit`](skills/commit/SKILL.md) | Create disciplined, validated commits. |
| [`doc`](skills/doc/SKILL.md) | Update reader-facing product documentation safely. |

Read the `plan` skill first for a new phase. Use the `next-steps` skill to
implement one plan step at a time. Use the `review-code` skill to review a
change before committing or publishing it. Use the `commit` skill before every
commit. Use the `doc` skill when a reader-facing contract changes.

Do not add generated release assets, local build output or secrets here. Do not
copy the parent Exaix workflow or its TypeScript tooling into this repository.
