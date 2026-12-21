---
name: self-improvement
agent: general
tools:
  - read_file
  - write_file
  - patch_file
  - search_files
  - run_command
  - git_status
  - git_commit
scope: dev
title: "Improve Provright Agent Guidance"
description: "Patch Provright skills and planning guidance when a repeated task or phase loop exposes a guidance gap, and run the terminal phase-loop retrospective."
short_summary: "Patch Provright agent guidance with minimal validated updates and record the terminal phase retrospective."
version: "0.1.0"
topics: ["provright", "workflow", "guidance", "retrospective"]
qwen_skill: self-improvement
---

# Improve Provright Agent Guidance

Use this skill in two modes:

1. **Instruction adequacy check** before or during a task: check whether Provright
   guidance covers the task and its verification. If not, patch the smallest
   owning instruction, validate the change, then continue the task.
2. **Phase-loop retrospective** after `review-plan-code` and
   `remediate-code-gaps` close, and before the pipeline is reported complete:
   review the completed loop and fix the guidance defects it exposed.

The retrospective makes the next Provright phase easier. It must end with real
patches or an explicit disposition for every finding, never a summary alone.

## Key points

- Keep guidance updates grounded in a path, command, checklist or concrete test.
  Do not add speculative "nice to have" prose.
- Treat a guidance change like code: minimal diff, clear success test and a
  regression check where the repository can enforce it.
- Search the existing skill and document text before proposing a patch. A rule
  that already covers the finding is an execution miss, not a proposal: mark it
  `REJECTED` and cite the file and section.
- Keep Provright guidance aligned with Provright's purpose: a standalone Dafny
  verification gate, conformance corpus, deterministic release tooling and
  offline verification. Do not copy the parent Exaix workflow, Deno/TypeScript
  tooling, layer rules, step-manifest machinery or private repository references
  into Provright guidance.
- Keep product docs free of internal phase numbers, decision IDs, private
  paths and unreviewed customer data.
- Run the retrospective in two passes: propose findings first, then patch the
  non-decision findings after any owner answers. If the owner asks for proposals
  only, stop after the first pass.
- Any correction the owner makes during the retrospective is a finding against
  this skill. Give it `PATCHED`, `DEFERRED`, `REJECTED`, `DECISION` or `PENDING`
  like every other finding.
- In `provright`, `.agents/skills/` is the canonical guidance tree; update
  `.agents/README.md` when a skill is added or its role changes. Planning
  history and phase decisions live in the sibling `provright-dev-docs`
  repository, not in `.agents/`.

## Instruction adequacy check

Use this before a multi-step or unfamiliar change.

1. **Classify the task:** reference gate, conformance runner, corpus,
   releasebundler, documentation, skill/guidance, security review, or phase
   planning.
2. **Read the owning guidance:** [.agents/README.md](../../README.md), the
   relevant skill under `.agents/skills/`, the phase plan in
   `provright-dev-docs/planning/`, and the owning product section in
   `README.md` or `docs/`.
3. **Check adequacy:** the guidance states the owning files or package, the
   invariant that must not change, the focused test and repository gates, and
   the documentation/evidence requirement.
4. **Patch only if inadequate:** use the Doc Patch Loop below, then resume the
   primary task. Do not turn a one-off execution miss into a duplicate rule.

## Phase-loop retrospective

Run this once per phase when triggered. Do not run it before
`review-plan-code` and `remediate-code-gaps` are closed; a later review can
reopen the phase and invalidate an early retrospective.

### Triggers

Run the retrospective only when one of these conditions is true:

- A post-implementation finding came from missing plan/evidence guidance that a
  required review or verification check should have caught.
- Two or more post-implementation findings share a process-level guidance gap
  rather than one phase-specific implementation detail.
- The owner explicitly requests the retrospective.

Do not run it for ordinary phase-domain bugs, isolated test edge cases or one
technical correction.

### Step 1 — Gather evidence

Read:

- the phase plan in `provright-dev-docs/planning/`, including its review
  findings, remediation steps, acceptance criteria and completion checklist;
- the session record: skill invocations, failed commands, blocked or reverted
  commits, gate failures, re-reads and assumptions that caused rework;
- `git log` in `provright` and `provright-dev-docs` for the phase;
- every skipped live or environment-gated test, stale evidence claim or
  unavailable check related to the phase;
- the plan review findings and the post-implementation findings.

Group escaped findings by process class: contract, failure mode, test coverage,
documentation, release/trust evidence or verification cost. Name the process
step that let each class through before listing individual session friction.

### Step 2 — Answer four questions

Give one honest answer to each:

1. **Session issues:** What slowed the session — failed commands, blocked or
   reverted commits, gate surprises or wrong assumptions that cost rework?
2. **Confusing guidance:** Which skill, prompt or document wording took effort
   to understand? Name the exact file and wording.
3. **Final thoughts:** What about the phase process did the other questions
   miss?
4. **Minor items:** Which small inconsistencies, stale cross-links or nits
   remain?

### Step 3 — Route every finding

Validate each finding against the existing corpus before proposing a patch. Do
not duplicate an existing rule. Classify the finding and give it one disposition:
`PATCHED`, `DEFERRED`, `REJECTED`, `DECISION` or `PENDING`.

- **Skill defect:** patch the owning `.agents/skills/<name>/SKILL.md`.
- **Discovery or role defect:** update `.agents/README.md` and the affected
  skill links.
- **General process defect:** patch the owning skill with guidance that applies
  to every Provright phase; route domain-specific details to the phase plan's
  Retrospective or the owning product document.
- **Recurring-friction gap:** add or extend a Go test when the repository can
  enforce the rule. Keep the test cheap and deterministic.
- **Tooling or infrastructure defect:** create a bounded fix step with a failing
  test first; keep its retrospective row `PENDING` until it lands.
- **Plan or evidence example:** add a concrete path and command that removed the
  ambiguity; do not paste a whole session log.
- **Process-level gap with no file to patch:** record it in the phase plan's
  Retrospective with the owner who decides it.
- **`DECISION`:** a fix that adds work to every later phase or has real
  alternatives is the owner's choice. Present options and costs; do not patch
  until the owner answers. Record the choice and date in the phase Retrospective
  or owning planning note.
- **Escaped finding that no check missed:** add the missing check to the owning
  review or verification skill. It cannot be `REJECTED` or `DEFERRED` without
  an owner decision.

### Step 4 — Patch, validate and record

1. Apply the smallest patch per finding. Keep general skills general and do not
   rewrite a whole skill to fix one friction point.
2. Validate guidance changes:
   - run `git diff --check`;
   - check that every relative Markdown link in changed `.agents/` and product
     docs resolves;
   - run `go test ./... -count=1` when a Go test or executable example changed;
   - check that `.agents/README.md` lists every skill and role correctly;
   - confirm no phase numbers, decision IDs, private paths or secrets leaked
     into product docs.
3. Reconcile the phase document and registry:
   - verify every step, planned test, acceptance criterion and completion
     checklist item has real evidence;
   - update both frontmatter `status:` and the prose status line when the phase
     is actually complete, following
     `provright-dev-docs/planning/README.md`;
   - remove a completed phase from the open-phase table and pickup order in
     `PHASE_REGISTRY.md` and bump its version;
   - search the registry for stale occurrences before declaring it done.
4. Append a short `## Retrospective (self-improvement-retro)` section to the
   phase planning document containing the four condensed answers, a findings
   table (`Finding | Fix | Status`) and one sentence on what the next phase
   should do differently.
5. Commit guidance changes in `provright` with [commit](../commit/SKILL.md) and
   planning retrospective changes in `provright-dev-docs` with a separate
   planning commit. Do not push or merge.

## Doc patch loop

When guidance is inadequate during a task:

1. List the missing or ambiguous instruction, not a vague desire.
2. Choose the smallest owning file: an existing skill section, the skill chain
   in `.agents/README.md`, or a product document for reader-facing behavior.
3. Apply the minimal patch using imperative, concrete wording and a command or
   path that exists.
4. Validate the changed links and `git diff --check`; run Go tests when the
   guidance change adds or changes executable examples or enforcement.
5. Resume the primary task and cite the patch in the task report.

## Gap taxonomy

Look for:

- missing concrete commands or file paths;
- missing invariants for gate, corpus, plugin, release or workflow boundaries;
- missing negative or hostile-input tests;
- missing evidence or docs update requirements;
- stale paths, flags, schemas or tool names;
- skill workflow links that omit the preceding or following stage;
- duplicate or contradictory guidance across skills;
- phase-document or registry status that is stale or inconsistent with evidence;
- parent Exaix workflow or TypeScript-specific instructions copied into
  Provright by mistake.

## Output format

Report:

- Findings table: `Finding | Disposition (PATCHED/DEFERRED/REJECTED/DECISION/PENDING) | File or rationale`.
- Owner questions and answers.
- Changed files and commits in `provright` and `provright-dev-docs`.
- Validation commands and observed results, including skipped checks.
- Retrospective status: `run` or `skipped — trigger not met`.

## Do / Don't

- ✅ Ground every patch in a real command, path, test or observed failure.
- ✅ Validate findings against existing guidance before proposing a patch.
- ✅ Ask the owner before patching a `DECISION` finding.
- ✅ Keep `.agents/` skills general and Provright-focused.
- ✅ Update both plan frontmatter and prose status plus `PHASE_REGISTRY.md` when
  closing.
- ✅ Keep product and planning commits separate.
- ❌ Do not declare a retrospective complete without dispositions for findings.
- ❌ Do not rewrite a skill wholesale to fix one friction point.
- ❌ Do not add parent Exaix workflow, Deno/TypeScript or layer guidance.
- ❌ Do not add phase numbers or decision IDs to product docs.
- ❌ Do not trust a plan's prose status before checking step and test evidence.
- ❌ Do not push, merge, tag or publish without explicit owner approval.

## Related

- [Phase pipeline](../phase-pipeline/SKILL.md)
- [Plan](../plan/SKILL.md)
- [Review phase plan](../review-phase-plan/SKILL.md)
- [Next steps](../next-steps/SKILL.md)
- [Review code](../review-code/SKILL.md)
- [Audit security](../audit-security/SKILL.md)
- [Fix a bug](../fix-bug/SKILL.md)
- [Review implementation against a plan](../review-plan-code/SKILL.md)
- [Remediate code gaps](../remediate-code-gaps/SKILL.md)
- [Commit](../commit/SKILL.md)
- [Documentation](../doc/SKILL.md)
- [Provright agent skills](../../README.md)
