---
name: next-phase
agent: general
tools:
  - read_file
  - search_files
  - patch_file
  - run_command
  - git_status
  - git_commit
scope: dev
title: "Provright Next Phase Selection (#next-phase)"
description: "Analyze provright-dev-docs/planning/ to pick the single most productive open Provright phase to implement next — verifies real completion state at the step level, checks dependencies, decision gates, risk, scope and environment executability, and keeps PHASE_REGISTRY.md current."
short_summary: "Pick the most productive open Provright phase from the sibling planning corpus by dependency, decision-gate, risk, scope and environment readiness, and update PHASE_REGISTRY.md."
version: "0.1.0"
topics: ["provright", "planning", "roadmap", "phase-selection", "dependencies", "workflow"]
qwen_skill: next-phase
---

```text
Key points

- Not this skill: executing a chosen phase (`next-steps`), reviewing a plan
  (`review-phase-plan`) or drafting new work (`plan`).

- Cheap path first: read `provright-dev-docs/planning/PHASE_REGISTRY.md`. It
  caches the status, dependency, risk and next-action verdict for open phases.
  Refresh only stale or missing rows.

- Never trust a plan's frontmatter `status:`, top `**Status:**` line or a
  checked box as proof of completion. Verify at the step level against the
  plan's planned tests, success criteria, evidence commands and the actual
  `provright` repository state.

- Check all gates before ranking: hard dependencies in `depends_on`, owner
  decisions in the plan's decision-gate section and decision register, and
  environment executability with a real command.

- Respect explicit `deferred`, `blocked` and owner-decision states in the
  registry. Do not promote a deferred phase without new evidence or an owner
  decision.

- Rank: dependency-unblocked and decision-free > bounded scope > low risk >
  environment-executable now > unblocks further phases.

- Deliver ONE top pick with evidence plus 2-3 runners-up, each with a reason it
  ranks lower. Never return a bare list.

- Update `PHASE_REGISTRY.md` before finishing and bump its version. The next
  run must be cheaper.

Canonical prompt (short):
"Read provright-dev-docs/planning/PHASE_REGISTRY.md, refresh any stale or
missing rows against the real phase plans and the provright repository
(step-level evidence, not status text), check dependencies, decision gates and
environment executability, rank the genuinely ready candidates, recommend one
top pick with evidence plus 2-3 ranked runners-up, and update the registry with
what changed."
```

## When to use

- The user asks a variant of "what should I build next" with no phase named.
- Before `plan` for new work, to confirm no drafted or unstarted phase covers
  it.
- After closing a phase or when the registry drifts, so the pickup order and
  status text stay accurate.
- When new demand, evidence or an owner decision may unblock a deferred phase.

## The registry: `provright-dev-docs/planning/PHASE_REGISTRY.md`

The registry indexes **open** Provright phases only: `draft`, `review`, `ready`,
`in_progress` and `blocked`. Completed, cancelled and superseded phases are
removed from the table and stay readable in their own plan files.

Each row names the phase file, status, hard dependencies, owning concept, risk
and a one-line next action. The registry also holds the pickup order and a
short status summary above the table.

A row is **stale** when:

- the plan frontmatter `status` or `depends_on` disagrees with the row;
- the plan's top `**Status:**` line, step evidence or completion checklist
  contradicts the row or the frontmatter;
- a listed dependency changed state or an owner decision gate in the plan or
  decision register changed;
- the registry summary or pickup order contradicts the open-phase table;
- the phase plan changed after the last registry audit.

When you refresh the registry, record the audit date in its prose as
`Last audited: YYYY-MM-DD` and bump its frontmatter `version`.

**Bootstrapping** (registry missing or badly out of date): list
`planning/phase-*.md`, classify each plan with the status rules in
`provright-dev-docs/planning/README.md`, drop completed, cancelled and
superseded phases, and write one row per open phase with the current pickup
order. Do not reuse retired phase numbers.

## Verify real state at the step level

Read the full phase plan and the relevant `provright` repository files. Do not
rely on a summary, status line or checked box.

A candidate is **ready** only when:

- its frontmatter `status` is `ready` or its body and evidence clearly support
  that state, and the status line agrees with the frontmatter;
- every hard dependency is genuinely complete, not merely labelled complete;
- no owner decision gate in the plan's `## 10. Open questions and decision
  gates` section, `Authority` section or the decision register is open;
- the planned tests, success criteria, evidence commands and completion
  checklist match the current repository state.

For an `in_progress` or claimed `completed` plan, confirm:

- every required step, planned test, success criterion and completion
  checklist item is marked done with real file or command evidence;
- cited tests, paths and commands exist and pass when rerun for the evidence
  that matters to selection;
- no open 🔴 Critical or 🟡 Major review finding, unresolved owner decision or
  skipped required gate remains without an owner disposition;
- the product repository commits contain the referenced code, tests, docs and
  fixtures;
- a completed plan satisfies the planning guideline's completion rule and is
  removed from the open-phase table and pickup order.

Use the planning guideline in `provright-dev-docs/planning/README.md` for the
authoritative status values, required plan sections, step contract and
completion rule. Treat "zero boxes checked" and "no checkboxes in the plan" as
different signals.

## Decision gates and completed work

- Read `provright-dev-docs/dev/Provright_Glossary_and_Decision_Register.md` and
  the plan's authority and decision-gate sections. An open `DG-OD-*` decision
  or owner release-profile decision blocks implementation. A phase that only
  needs a decision is a **decision request**, not a ready implementation pick.
- Read the owning concept documents in `provright-dev-docs/dev/` when the plan
  depends on concept intent, scope or acceptance.
- Completed plans stay in the planning repository as records. If a supposedly
  completed plan still carries unchecked required items, open critical or major
  findings, or skipped gates without disposition, report the drift instead of
  treating it as closed. Route it to `review-plan-code` or `self-improvement`
  status hygiene; do not rewrite history or count it as open work.
- Deferred items named in product docs, concept docs or decisions stay
  deferred until a plan or owner decision changes them. Do not invent a phase
  for them in this skill; use `plan` when the owner asks.

## Environment executability

Check with real commands. Do not infer from the plan text.

- Go work: run `go version` and confirm the pinned Go toolchain required by the
  planning baseline.
- Plugin and Dafny work: check the pinned Dafny binary and `FormalGateFacts.dll`
  availability with `PROVRIGHT_DAFNY`, `PROVRIGHT_PLUGIN`, `command -v dafny`,
  `dotnet --version` or the built plugin path in `.build/provright-plugin/`.
- Live corpus or CLI tests: check whether the Dafny and plugin variables are
  set and the binaries exist. Name a skip reason plainly.
- Release, signing or attestation work: check whether the required owner
  decision, signing key or KMS configuration and workflow permissions are
  available. Check presence only; never print secret values.
- External component evaluation or network-dependent work: state whether the
  required source access, pinned revisions and network are available.
- Record the exact commands and observed results. A phase that needs an absent
  resource is still valid work, but its row must state the blocker.

## Procedure

1. **Read the registry** (bootstrap if absent).
2. **Find drift**: compare `planning/phase-*.md` with the registry rows and
   pickup order. Reconcile missing rows, removed phases and changed statuses.
3. **Refresh stale rows** with the step-level verification checklist above.
4. **Resolve the dependency graph**: confirm each hard dependency and decision
   gate in the plan frontmatter, plan sections and decision register.
5. **Check environment executability** for viable candidates with real
   commands, variable checks and file checks.
6. **Respect deferral**: keep explicitly deferred phases deferred unless new
   demand, evidence or an owner decision justifies changing their state.
7. **Rank** open, unblocked candidates: decision-free readiness, bounded scope,
   low risk, environment-executable now, then phases that unblock or support
   further phases. Use the registry pickup order as a prior, not as proof.
8. **Recommend** one top pick with full evidence: phase number and title, plan
   path, verified state, dependency and decision status, risk and scope, and
   environment check results. Add 2-3 runners-up, each with the reason it ranks
   lower. If no candidate is ready, say so and name the blocker or owner
   decision; point to `plan` or the decision owner.
9. **Update the registry**: refresh touched rows, keep only open phases, update
   the pickup order and summary prose, record `Last audited: YYYY-MM-DD`, and
   bump the frontmatter `version`. Check all relative Markdown links.
10. **Commit** the planning change in `provright-dev-docs` separately per the
    `commit` skill when the task includes committing. Do not edit product
    source or tests, and do not push or merge.

## Do / Don't

- ✅ Read `PHASE_REGISTRY.md` before scanning every plan.
- ✅ Verify step-level evidence and repository state before trusting a row.
- ✅ Check decision gates in the plan and decision register.
- ✅ Check environment executability with real commands, not inference.
- ✅ Keep deferred, blocked and owner-decision states honest.
- ✅ Name the tradeoff for every runner-up.
- ✅ Update the registry and bump its version before finishing, even when
  nothing else changed.
- ✅ Keep the final recommendation to one top pick plus 2-3 runners-up.
- ❌ Recommend a phase whose hard dependency or owner decision is open.
- ❌ Treat a status line, frontmatter value or checked box as proof.
- ❌ Treat "zero steps checked" and "no checkboxes in the doc" as the same
  signal.
- ❌ Silently un-defer a phase or invent scope in this skill.
- ❌ Edit product source, tests or phase-plan scope while selecting a phase.
- ❌ Drop a completed phase's residual findings without reporting them.
- ❌ Hand back a candidate list without the reason each candidate ranks there.
- ❌ Push, merge, tag or publish without explicit owner approval.

## Examples

- Session: asked which open Provright phase to implement next. Read
  `PHASE_REGISTRY.md`, confirmed the adoption-focused drafts had no hard
  dependencies or open owner decisions, checked Go and Dafny tool availability
  with real commands, recommended a bounded onboarding/docs phase, ranked a
  release-simplification phase lower because it needs an owner release-profile
  decision, and updated the registry audit date and pickup order.

## See also

- [Provright agent skills](../../README.md)
- [Self improvement](../self-improvement/SKILL.md)
- [Plan](../plan/SKILL.md)
- [Review phase plan](../review-phase-plan/SKILL.md)
- [Next steps](../next-steps/SKILL.md)
- [Review plan code](../review-plan-code/SKILL.md)
- [Commit](../commit/SKILL.md)
