---
name: next-steps
agent: general
tools:
  - read_file
  - write_file
  - patch_file
  - run_command
  - git_status
  - git_commit
scope: dev
title: "Provright Next Steps"
description: "Implement a Provright phase plan one step at a time with TDD and evidence."
short_summary: "Implement a Provright phase plan one step at a time with TDD and evidence."
version: "0.1.0"
topics: ["provright", "workflow", "tdd", "planning"]
qwen_skill: next-steps
---

```text
Key points

- Work through one phase plan step at a time. Never skip ahead.

- Before starting Step N, verify that Step N-1 is complete in the plan and
  evidence, and rerun its focused tests. Stop without editing Step N when that
  verification fails; the phase pipeline repairs the previous step first.

- Each step is RED → GREEN → VERIFY → REFACTOR → CI → DOC.

- Use focused tests first: `go test ./path/to/package -count=1`.

- Confirm RED for the intended reason before writing source.

- A test that was written but never run does not count.

- Use `-count=1` when you need a fresh Go test result.

- Use the phase plan and `provright-dev-docs/planning/PHASE_REGISTRY.md` as the
  status source, not chat memory.

- Update the phase plan in the same change that closes a step.

- Do not claim completion while a criterion, test or gate is unchecked or
  unverifiable.

- Keep temporary output outside the repository or under a dedicated build
  directory; do not commit generated artifacts.

Workflow per step
─────────────────

PREVIOUS STEP CHECK
  0. Before editing Step N, verify Step N-1:
     - every planned test, success criterion and completion item in Step N-1 is
       marked done with real file or command evidence;
     - no required item in Step N-1 is still open;
     - the cited focused tests and evidence commands still pass when rerun;
     - both the `provright` and `provright-dev-docs` worktrees are clean and
       contain the reported commits.
     For Step 1, confirm the plan is ready, the base commit is the expected
     clean base, and both worktrees are clean. If verification fails, stop
     without editing Step N and report the failed item.

RED
  1. Read the step's goal, files/symbols, planned tests, implementation notes,
     success criteria and evidence command.
  2. Cross-check the phase plan status and the repository's recent commits
     before starting work.
  3. Add the planned test or fixture next to the package under test.
  4. Confirm RED by running the focused test with `-count=1`.

GREEN
  5. Implement the minimum change that makes the planned test pass.
  6. Keep behavior local and deterministic. Do not add a feature not named by
     the step.
  7. Run the focused test again.

VERIFY
  8. Trace every new field, flag or output to a real consumer.
  9. Confirm security-relevant behavior with a hostile input test when the step
     touches paths, archives, subprocesses, parsing or trust decisions.
 10. Confirm the plan's success criteria with observable evidence, not a
     code-level claim.

REFACTOR
 11. Improve names, constants and table structure while tests remain green.
 12. Remove duplicate logic only when it does not change behavior.

CI
 13. Run the focused package tests.
 14. Run `go vet ./...`.
 15. Run `go test ./... -count=1` before the step's commit.
 16. Run `go build ./...`.
 17. If release assets or tooling changed, run
     `go run ./cmd/releasebundle -verify <release-dir>`.
 18. Fix the first failing gate. Do not bypass it.

DOC
 19. Update the phase plan's step status and planned-test evidence.
 20. Update `README.md` only when a reader-facing contract changed.
 21. Keep package contracts in Go doc comments.

Commit
 22. Use the `commit` skill. Keep one logical change per commit.
```

Phase completion gate
─────────────────────

Do not mark a phase completed from chat memory or a completed final step alone.
Verify all of these against the plan and repositories:

- every planned step, planned test, acceptance criterion and completion
  checklist item is marked done with recorded evidence;
- required focused tests, full gates, release checks and live checks where
  applicable passed and are recorded; skipped checks have an explicit reason and
  owner disposition;
- affected product docs, concept docs and decision-register entries are updated;
- no open 🔴 Critical or 🟡 Major review finding or unresolved owner decision
  remains;
- old release assets, receipts, compatibility paths and consumer locks are
  unchanged unless a separate approved decision changes them;
- the plan frontmatter `status: completed` and top status line match, and the
  phase is removed from the open-phase table and pickup order in
  `provright-dev-docs/planning/PHASE_REGISTRY.md`.

Use [doc](../doc/SKILL.md) for product docs and [commit](../commit/SKILL.md) for
the closing commits. Do not edit product source during the closing pass.

## See also

- `plan` skill for creating the phase plan
- `review-phase-plan` skill for pre-implementation plan review
- `review-code` skill for code quality review
- `review-plan-code` skill for post-implementation phase review
- `remediate-plan-gaps` skill for plan gap remediation
- `remediate-code-gaps` skill for post-implementation remediation
- `phase-pipeline` skill for full phase orchestration
- `commit` skill for commit discipline
- `doc` skill for reader-facing changes
