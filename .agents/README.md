# Provright agent skills

This directory holds the Provright delivery skills. They are written for the
product repository, not for the sibling planning corpus.

| Skill | Purpose |
| --- | --- |
| [`plan`](skills/plan/SKILL.md) | Draft a phase plan in the sibling planning corpus. |
| [`review-phase-plan`](skills/review-phase-plan/SKILL.md) | Review a draft phase plan for gaps before implementation. |
| [`remediate-plan-gaps`](skills/remediate-plan-gaps/SKILL.md) | Close phase-plan gaps by editing the planning document. |
| [`next-steps`](skills/next-steps/SKILL.md) | Execute one phase plan step at a time with TDD. |
| [`review-code`](skills/review-code/SKILL.md) | Review changes for correctness, security, tests and conventions. |
| [`review-plan-code`](skills/review-plan-code/SKILL.md) | Review implemented phase code against its plan and append remediation steps. |
| [`remediate-code-gaps`](skills/remediate-code-gaps/SKILL.md) | Close post-implementation review gaps in source and tests with TDD. |
| [`commit`](skills/commit/SKILL.md) | Create disciplined, validated commits. |
| [`doc`](skills/doc/SKILL.md) | Update reader-facing product documentation safely. |

Read the `plan` skill first for a new phase. Review the draft plan with
`review-phase-plan`, close plan gaps with `remediate-plan-gaps`, and implement
one plan step at a time with `next-steps`. Use `review-code` for general code
quality, `review-plan-code` to compare implementation against the phase plan,
and `remediate-code-gaps` to close post-implementation findings. Use the
`commit` skill before every commit. Use the `doc` skill when a reader-facing
contract changes.

Do not add generated release assets, local build output or secrets here. Do not
copy the parent Exaix workflow or its TypeScript tooling into this repository.
