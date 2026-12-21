# Provright agent skills

This directory holds the Provright delivery skills. They are written for the
product repository, not for the sibling planning corpus.

| Skill | Purpose |
| --- | --- |
| [`phase-pipeline`](skills/phase-pipeline/SKILL.md) | Orchestrate a full phase through fresh subagents for plan review, implementation, step review, code review, remediation, closing and optional retrospective. |
| [`next-phase`](skills/next-phase/SKILL.md) | Pick the most productive open Provright phase from the sibling planning corpus and keep `PHASE_REGISTRY.md` current. |
| [`plan`](skills/plan/SKILL.md) | Draft a phase plan in the sibling planning corpus. |
| [`review-phase-plan`](skills/review-phase-plan/SKILL.md) | Review a draft phase plan for gaps before implementation. |
| [`remediate-plan-gaps`](skills/remediate-plan-gaps/SKILL.md) | Close phase-plan gaps by editing the planning document. |
| [`next-steps`](skills/next-steps/SKILL.md) | Execute one phase plan step at a time with TDD. |
| [`go-development`](skills/go-development/SKILL.md) | Develop Provright Go code under its package boundaries, invariants and gate commands. |
| [`go-tdd-workflow`](skills/go-tdd-workflow/SKILL.md) | Run RED, GREEN, REFACTOR and verification for Provright Go changes. |
| [`review-code`](skills/review-code/SKILL.md) | Review changes for correctness, security, tests and conventions. |
| [`audit-security`](skills/audit-security/SKILL.md) | Audit gate, corpus, plugin, release tooling and workflows for security and trust-boundary gaps. |
| [`fix-bug`](skills/fix-bug/SKILL.md) | Fix a bug or review finding with a regression test first, a minimal fix, Go gates and a structured commit. |
| [`review-plan-code`](skills/review-plan-code/SKILL.md) | Review implemented phase code against its plan and append remediation steps. |
| [`remediate-code-gaps`](skills/remediate-code-gaps/SKILL.md) | Close post-implementation review gaps in source and tests with TDD. |
| [`commit`](skills/commit/SKILL.md) | Create disciplined, validated commits. |
| [`doc`](skills/doc/SKILL.md) | Update reader-facing product documentation safely. |
| [`self-improvement`](skills/self-improvement/SKILL.md) | Patch Provright guidance from repeated task friction and run the terminal phase retrospective. |

Use `next-phase` to choose the next open phase from the sibling planning
registry before drafting new work. Read the `plan` skill first for a new phase.
Review the draft plan with `review-phase-plan`, close plan gaps with
`remediate-plan-gaps`, and implement one plan step at a time with `next-steps`.
Use `review-code` for general code quality, `audit-security` for
security-sensitive boundaries, `fix-bug` for focused step repairs,
`review-plan-code` to compare implementation against the phase plan, and
`remediate-code-gaps` to close post-implementation findings. Use
`go-development` and `go-tdd-workflow` for Go code changes, `phase-pipeline` to
orchestrate the complete loop with fresh subagents, and `self-improvement` for
guidance patches and the optional phase retrospective. Use the `commit` skill
before every commit and the `doc` skill when a reader-facing contract changes.

Do not add generated release assets, local build output or secrets here. Do not
copy the parent Exaix workflow or its TypeScript tooling into this repository.
