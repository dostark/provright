---
name: remediate-plan-gaps
agent: general
tools:
  - read_file
  - write_file
  - patch_file
  - search_files
  - run_command
scope: dev
title: "Remediate Provright Plan Gaps"
description: "Close gaps recorded in a Provright phase plan's Pre-Implementation Gap Analysis without editing product source."
short_summary: "Edit phase plan step definitions, tests and evidence to close review gaps, then self-verify and request re-review."
version: "0.1.0"
topics: ["provright", "planning", "gap-analysis", "remediation", "workflow"]
qwen_skill: remediate-plan-gaps
---

```text
Key points

- Consume the plan's `Pre-Implementation Gap Analysis` (or Phase 001 review
  findings) and close every open plan gap by editing the planning document.

- This skill edits only planning documents in `provright-dev-docs`; it does
  not implement product code or tests in `provright`.

- Work in severity order: 🔴 Critical → 🟡 Major → 🔵 Minor.

- Read each gap entry and Resolution before editing. Scope edits to exactly
  what the gap requires; do not add new features or unrelated cleanup.

- Close the whole class: fix every other instance of the same defect in the
  steps, contracts and tests you touch, and follow consumers whose obligations
  change.

- Ask every owner question for the round in one batch before editing. If a
  gap needs new scope or a new decision, stop and present options instead of
  filling it in silently.

- Self-verify every added or changed claim against the actual repository:
  paths, symbols, signatures, flags, schema values, test names and commands.
  An unverified claim stays `⛔ UNVERIFIED` and its gap stays open.

- Update planned tests first in the plan, then success criteria, evidence,
  implementation notes and completion checklist. Keep the step contract
  complete: files/symbols, planned tests, notes, criteria, evidence command.

- Bump the plan `version` and update its Status line/frontmatter. All gaps
  closed → status `review` and "🔁 Remediated — re-review required"; any gap
  remains open → status `draft` or `blocked` and "🚧 Gap Remediation In
  Progress".

- Update `PHASE_REGISTRY.md` in the same planning change. Do not set `ready`,
  `completed` or publication state; `review-phase-plan` or `review-plan-code`
  owns independent review verdicts.

Workflow
────────

1. Ingest
   - Read the phase plan in full, including its review findings and every
     open gap's Resolution.
   - Read each referenced product file/symbol and concept/decision entry.
   - List affected steps and consumers; resolve contradictory owner choices in
     one batch.

2. Edit the plan
   - Apply each Resolution to the owning step's Actions, planned tests,
     implementation notes or success criteria.
   - Add a new step only when required by the recorded gap or an owner
     decision; give it the full Provright step contract and planned tests.
   - Add a documentation/evidence update to the final step when a CLI, schema,
     release asset or security contract changes.
   - Update all consumers of a changed contract: planned tests, acceptance
     criteria, evidence commands, risks, compatibility rules and docs impact.
   - Keep examples, exact paths, commands and schema versions current.

3. Self-verify claims
   - Check every new/changed path, symbol, signature, command and expected
     result against the repository or an explicit planned step.
   - Verify TDD ordering is still test-first and that new negative/security
     cases have concrete assertions.
   - Re-check old release compatibility, fail-closed handling, deterministic
     output and no-secret constraints where relevant.
   - Verify Markdown links with a local link check.
   - Record one evidence line per closed gap in the planning record.

4. Finalize
   - Add/update a remediation record with gap ID, changed steps, evidence and
     status (Open / Closed).
   - Close the whole class and mark only verified gaps resolved.
   - Bump `version`, update `status`/Status line, and update
     `PHASE_REGISTRY.md` next action.
   - Commit the planning-document change separately from product commits using
     the planning repository convention; never push, merge or publish.

Output
──────

Report:

- Gaps closed and gaps still open, with IDs and reasons.
- Files/steps edited and owner decisions applied.
- Commands/checks run and observed results.
- Remaining unverified claims or next review request.

Do / Don't
──────────

- ✅ Read each gap and its evidence before editing.
- ✅ Edit only plan text, tests, evidence, risks or docs impact.
- ✅ Close all instances of a defect and follow affected consumers.
- ✅ Self-verify claims against source and run link checks.
- ✅ Leave the plan in `review`/`draft`/`blocked` status accurately.
- ❌ Edit product source, tests, workflows or release artifacts.
- ❌ Set a plan `ready` or `completed` without independent review.
- ❌ Add scope or make owner decisions silently.
- ❌ Mark a gap resolved without evidence or with `⛔ UNVERIFIED` claims.
- ❌ Commit product changes from a planning remediation task.
```

## See also

- `review-phase-plan` skill that produces plan gaps
- `plan` skill for plan structure and step contracts
- `next-steps` skill for implementation after re-review
- `review-plan-code` skill for post-implementation review
- `commit` skill for commit hygiene
