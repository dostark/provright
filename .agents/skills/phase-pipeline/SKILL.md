---
name: phase-pipeline
agent: general
tools:
  - read_file
  - run_command
  - subagent
scope: dev
title: "Provright Phase Pipeline (#phase-pipeline)"
description: "Run one complete Provright phase through a master orchestrator that launches fresh subagents for plan review, plan remediation, numbered steps, step review, security audit, phase code review, code remediation, closing, and optional process retrospective."
short_summary: "Orchestrate a full Provright phase through fresh subagents for cycled plan review, per-step implementation and review, phase code review, remediation, closing, and optional retrospective."
version: "0.1.0"
topics: ["provright", "workflow", "plan", "pipeline", "subagents"]
qwen_skill: phase-pipeline
---

# Phase Pipeline (#phase-pipeline)

Use this skill to run a complete Provright phase implementation loop. A Provright
phase improves the standalone Dafny verification gate, the conformance corpus,
the release tooling, or the reader-facing product documentation in `provright`,
with plans and evidence in the sibling `provright-dev-docs` repository.

The master orchestrator coordinates the loop and launches a fresh subagent for
every stage, every numbered step, and every review or remediation cycle. The
orchestrator does not implement code, edit the plan, review code, or commit
changes. Read-only `git status`, `git log`, and file reads are allowed for state
checks.

## Key points

- **Fresh subagent for every stage and step.** Launch a new subagent session for
  every plan review, plan remediation, plan re-review, numbered implementation
  step, step review, step security audit, step review repair, phase code review,
  code remediation, closing pass, and optional retrospective. Never reuse a
  subagent across two steps, stages, or cycles.
- **The master orchestrator only coordinates.** It selects the next stage,
  passes complete context, checks reports and repository state, tracks cycles,
  and escalates to the owner. It does not author code, edit plan text, review
  its own subagents' work, or commit repository changes.
- **Every implementation step verifies the previous step first.** Before editing
  Step N, the fresh implementer must verify Step N-1 against the plan's
  completed criteria, planned tests, recorded evidence and worktree commits. If
  verification fails, the implementer stops without editing Step N; the
  orchestrator repairs Step N-1 with a fresh subagent and relaunches a fresh
  Step N subagent.
- **Review every step before the next step starts.** A fresh read-only reviewer
  checks each step's diff, so a defect does not stay under later steps. This
  review does not replace the final phase code review.
- **One repository owns each change.** Product code, tests, workflow files and
  product docs live in `provright`. Phase plans, gap analysis, evidence and the
  phase registry live in `provright-dev-docs`. A subagent commits each
  repository separately with the `commit` skill; never mix planning files into a
  product commit or product files into a planning commit.
- **Run write-capable subagents sequentially.** Do not run two subagents that
  can modify the same worktree at the same time. Read-only reviewers may run in
  parallel only after the worktrees are clean and no writer is active.
- **Cap each loop at three cycles.** Count plan review rounds, step attempts,
  step review rounds, and phase code review rounds separately. Stop and ask the
  owner when a loop reaches three cycles without meeting its stop condition.
- **Stop for owner decisions.** Do not decide scope, requirement cost, accepted
  residual findings, publication, tags, consumer lock updates, merge, push,
  opening a pull request, or branch-protection changes. Ask the owner and resume
  only after the answer is recorded.
- **No push, pull request, merge, tag, release publication, or commit on
  `main`.** The pipeline ends with the closing commit on the phase branch and a
  report for the owner. Release publication and consumer lock updates require
  separate owner approval and offline verification evidence.
- **Protect Provright invariants.** The gate binary stays offline and
  stdlib-only Go; checks and profiles stay deterministic and fail-closed; corpus
  and release paths reject symlinks, traversal, duplicate keys, unknown fields,
  and unsafe archives; release archives, checks, signatures, SBOM, provenance
  and offline verification stay compatible with old releases unless a serious
  approved migration says otherwise.
- **Optional retrospective only for major process problems.** Run
  `self-improvement` only when a Stage 5 trigger is met or the owner requests
  it. Do not run it for ordinary phase-domain implementation findings.

## Roles and independence

| Role | Owning skill | Writes to repository? | Commits? | Fresh subagent needed for |
| --- | --- | --- | --- | --- |
| Master orchestrator | This skill | No | No | Current session only |
| Plan reviewer | [review-phase-plan](../review-phase-plan/SKILL.md) | Plan document only | Planning commit | Every review and re-review |
| Plan remediator | [remediate-plan-gaps](../remediate-plan-gaps/SKILL.md) | Plan document only | Planning commit | Every remediation pass |
| Step implementer | [next-steps](../next-steps/SKILL.md), [go-development](../go-development/SKILL.md), [go-tdd-workflow](../go-tdd-workflow/SKILL.md), [plan](../plan/SKILL.md), [doc](../doc/SKILL.md), [commit](../commit/SKILL.md) | Product code/tests/docs and plan evidence | Separate product and planning commits | Every numbered step and every repair attempt |
| Step reviewer | [review-code](../review-code/SKILL.md) | No | No | Every step review round |
| Step security reviewer | [audit-security](../audit-security/SKILL.md) | No | No | Every step whose review trigger applies |
| Step review repair | [fix-bug](../fix-bug/SKILL.md) | Product code/tests; plan evidence only when stale | Separate product and planning commits | Every repair pass |
| Phase code reviewer | [review-code](../review-code/SKILL.md) and [review-plan-code](../review-plan-code/SKILL.md) | No product code; plan findings and remediation steps only | Planning commit | Every phase code review round |
| Code remediator | [remediate-code-gaps](../remediate-code-gaps/SKILL.md) | Product code/tests/docs and plan evidence | Separate product and planning commits | Every remediation step and every repair attempt |
| Closing subagent | This skill, [next-steps](../next-steps/SKILL.md), [doc](../doc/SKILL.md), [commit](../commit/SKILL.md) | Plan and phase registry only | Planning commit | Every closing pass |
| Retro subagent | [self-improvement](../self-improvement/SKILL.md) | Agent guidance, optional enforcement tests, and plan retrospective | Separate product and planning commits | At most once when triggered |

Provright's post-implementation phase review skill is named
[review-plan-code](../review-plan-code/SKILL.md). It is the phase code reviewer
in this pipeline.

## Master orchestrator protocol

### Preflight

1. Identify the phase ID, plan path in
   `provright-dev-docs/planning/phase-NNN-<slug>.md`, product repository
   worktree, planning repository worktree, phase branch
   `feat/phase-NNN-<slug>` (or the owner-named phase branch), and current
   commits in both repositories.
2. Read [.agents/README.md](../../README.md) and the owning skill files. Confirm
   both worktrees have no unexplained staged or unstaged changes. If a worktree
   is dirty or the product repository is on `main`, stop and ask the owner.
3. Read the plan frontmatter, status line, step headings, planned tests,
   evidence commands and completion checklist. Record the original numbered step
   count and current plan version in the pipeline record.
4. Confirm the absence of secrets, generated release artifacts and local build
   output from the working trees. Confirm old release assets, design decisions
   and consumer locks are unchanged unless the plan or owner explicitly
   approves a change.
5. Maintain the pipeline record in session notes. For each subagent, record its
   role, stage or step, cycle number, new session ID, inputs, verdict, commits,
   gate results and open owner decisions. Do not create scratch files inside
   either repository.

### Subagent prompt contract

Every subagent prompt must contain all of these fields:

- Role and stage or step number, including the cycle number.
- Product repository path, planning repository path, phase branch, phase ID,
  plan path, and current commit hashes in both repositories.
- The exact skill files the subagent must read. Tell it to follow the owning
  skill and the Provright planning guideline
  `provright-dev-docs/planning/README.md`.
- Whether the subagent may write files and whether it must commit, and in which
  repository each commit belongs.
- Inputs from earlier subagents needed for the task: plan version, previous
  step commit and verification evidence, review findings, owner decisions, and
  current cycle count.
- For every step implementation or code remediation: the instruction to verify
  the previous numbered step first and to stop without editing when that
  verification fails.
- Required output fields: verdict or status, evidence and file paths, tests and
  gate results, commit SHAs, open findings with severity, owner decisions, and
  any blocker.
- The rule never to push, merge, open a pull request, tag, publish a release,
  update consumer locks, commit on `main`, or bypass a gate.

Do not pass hidden reasoning between subagents. Pass only reports, commits,
plan text and repository evidence.

### Report discipline

1. Check each report against both repositories before the next stage. Read
   `git log`, `git status` and the relevant plan lines. Do not edit files or
   rerun a subagent's review in place of the subagent.
2. Reject an incomplete report. Launch a fresh subagent for the missing work and
   count the attempt. Do not silently fill gaps yourself.
3. If a subagent reports an owner decision or blocker, pause the pipeline and ask
   the owner. Record the answer, then launch a fresh subagent for the affected
   stage.
4. After any write-capable subagent, confirm both worktrees are clean and every
   reported commit exists before starting the next stage.

### Loop and stop rules

1. **Plan review loop:** at most three fresh review verdicts. If the third
   verdict still has open 🔴 Critical or 🟡 Major gaps, unresolved owner
   decisions, or is not ready for implementation, stop and report the remaining
   gaps and decisions.
2. **Step implementation loop:** at most three fresh attempts per numbered step,
   including previous-step verification failures and incomplete reports. At the
   cap, stop and report the failed step and evidence.
3. **Step review loop:** at most three fresh review rounds per numbered step. If
   the third round still reports a blocking finding, stop and report it.
4. **Phase code review loop:** at most three fresh code review rounds. If the
   third round still reports open blocking gaps or open review-code findings,
   stop and report them.
5. **Closing:** one fresh closing attempt. If a closing precondition fails,
   return to the phase code review loop with a fresh reviewer and count that
   round against the phase code review cap.
6. **Retrospective:** at most one run per phase, only when the Stage 5 trigger is
   met or the owner asks for it.

## Stage 1 — Cycled plan review

**Entry.** The phase has a plan document in
`provright-dev-docs/planning/`. The plan is not ready for implementation with no
open blocking gaps.

**Stop condition.** The latest fresh plan-reviewer verdict records the plan as
ready for implementation, with no open 🔴 Critical or 🟡 Major gaps, no
unresolved owner decisions, and updated plan status/frontmatter and
`PHASE_REGISTRY.md`.

1. Launch a fresh **plan-reviewer** subagent. Tell it to read and follow
   [review-phase-plan](../review-phase-plan/SKILL.md). It must read the actual
   `provright` source, tests, workflows, docs and planning sources, write its gap
   analysis and version/status edits into the plan as the skill requires,
   update `provright-dev-docs/planning/PHASE_REGISTRY.md`, commit the planning
   changes per [commit](../commit/SKILL.md), and report the verdict, open gaps,
   owner decisions and commit SHAs.
2. If the verdict is ready and no owner decision is open, go to Stage 2.
3. If an owner decision is open, ask the owner and pause. After the answer,
   launch a fresh **plan-remediator** subagent to apply the recorded decision
   and then a fresh re-reviewer.
4. If gaps are open, launch a fresh **plan-remediator** subagent. Tell it to read
   and follow [remediate-plan-gaps](../remediate-plan-gaps/SKILL.md). It must
   close only the recorded gaps, validate plan links and claims, commit the
   planning changes per [commit](../commit/SKILL.md), and report each gap's
   status and changed sections.
5. Launch a fresh **plan re-reviewer** subagent to re-review the remediated plan
   under [review-phase-plan](../review-phase-plan/SKILL.md). It must verify every
   resolution in the plan text, validate claims against the product repository,
   update the plan version/status and registry, commit its planning changes, and
   report the new verdict. Count this verdict as the next cycle.
6. Repeat from step 4 while blocking gaps remain and the cycle count is below
   three. Keep every review, remediation and re-review in a new subagent.

## Stage 2 — Step-by-step implementation

**Entry.** The plan is ready and the latest plan-reviewer report has no open
owner decision. Determine the ordered numbered steps from the plan. Do not skip,
merge or reorder steps.

**Per-step protocol.** For Step `N` from 1 through the last planned step:

1. Launch a fresh **step implementer** subagent for Step `N`. Tell it to read
   [next-steps](../next-steps/SKILL.md),
   [go-development](../go-development/SKILL.md),
   [go-tdd-workflow](../go-tdd-workflow/SKILL.md), [plan](../plan/SKILL.md),
   [doc](../doc/SKILL.md) and [commit](../commit/SKILL.md), plus any domain
   detail named by the step or plan.
2. Require the subagent to verify Step `N-1` before it edits Step `N`:
   - Read Step `N-1`'s planned tests, success criteria, evidence commands,
     implementation notes and completion lines in the plan.
   - Confirm every criterion and test is marked done with the expected file or
     command evidence, and no unimplemented step item remains open.
   - Re-run the focused tests and evidence commands named by Step `N-1` when
     practical, and inspect the commits in both repositories.
   - Confirm both worktrees are clean.
   - Report `previous_step: PASSED` with the commands and evidence, or
     `previous_step: FAILED` with the failing criterion, test or commit.
   - For Step 1, verify the plan is ready, the base commit is the expected clean
     base, and both worktrees are clean instead of verifying Step 0.
3. If the subagent reports `previous_step: FAILED`, it must stop without editing
   Step `N`. The orchestrator launches a fresh **step repair** subagent to fix
   Step `N-1` through [fix-bug](../fix-bug/SKILL.md) with a failing test first
   and clean commits, then launches a new fresh Step `N` subagent to verify Step
   `N-1` again. Count the attempt. At three attempts, stop and ask the owner.
4. When previous-step verification passes, the same Step `N` subagent
   implements Step `N` through RED → GREEN → VERIFY → REFACTOR → CI → DOC as
   [next-steps](../next-steps/SKILL.md) requires. It must:
   - Mark every met planned test, success criterion and checklist item complete
     with the expected evidence; leave no required step item open.
   - Update `provright-dev-docs/planning/PHASE_REGISTRY.md` when the plan status
     or next action changes.
   - Run focused tests, `gofmt -l .`, `go vet ./...`, `go build ./...` and
     `go test ./... -count=1`; when release assets or release tooling change,
     also run the relevant `go run ./cmd/releasebundle` verification and tests;
     when docs change, check relative Markdown links.
   - Commit product code/tests/docs in `provright` and plan/evidence/registry
     changes in `provright-dev-docs` separately through the `commit` skill.
   - Return `previous_step: PASSED`, step status, test and gate results, planned
     test and evidence paths, commit SHAs in both repositories, and any blocker.
5. The orchestrator checks that Step `N` has no open required item, the reported
   commits exist, and both worktrees are clean. Otherwise it launches a fresh
   Step `N` repair subagent and counts an attempt. At three attempts, stop and
   report.
6. Run the step review below. Start Step `N+1` only after Step `N` has no open
   blocking finding. Give the Step `N+1` implementer the final review verdict and
   any repair commits.
7. After the last planned step, do not skip the phase code review stage. The next
   fresh reviewers verify the final step and the complete tree.

### Step review

Run this for every numbered step, including the last step.

1. Launch a fresh **step reviewer** subagent. Give it the base and head commits
   for Step `N`, including any repair commits. Tell it to read and follow
   [review-code](../review-code/SKILL.md) on that diff and to check the step
   against its plan step, concept rules and Provright invariants.
   - Missing work that a later step owns is not a finding.
   - Use the implementer's gate results as evidence. Run only the focused tests
     and checks that a finding needs.
   - Severity uses Provright's review scale: 🔴 Critical, 🟡 Major, 🔵 Minor.
2. Launch a fresh **step security reviewer** subagent when Step `N` touches
   external input, a file path, archive handling, JSON/TAR parsing, subprocesses,
   network or download behavior, secrets, signing or trust roots, release
   reproducibility or workflows, or when the step reviewer reports a
   security-relevant concern. Tell it to read and follow
   [audit-security](../audit-security/SKILL.md) on the Step `N` diff. It reports
   findings only; it must not edit source or plan files. It can run in parallel
   with the step reviewer after the worktrees are clean.
3. Both reviewers are read-only. Each returns a verdict and findings with
   severity, file, symbol or line, failure mode and evidence.
4. 🔴 Critical and 🟡 Major findings block Step `N+1`. Record 🔵 Minor findings
   in the pipeline record and give them to the phase code reviewer in Stage 3.
5. If the correct fix needs a change to the plan's scope, design or criteria,
   pause and ask the owner.
6. For blocking findings, launch one fresh **step review repair** subagent. Tell
   it to read and follow [fix-bug](../fix-bug/SKILL.md). It must verify each
   finding against the code before it edits, change only what the findings need,
   and run the required gates.
   - For a behavior defect, write the failing test first. For a missing test,
     show that the new test fails when the behavior is broken.
   - Commit product changes in `provright` with [commit](../commit/SKILL.md), and
     update plan evidence in `provright-dev-docs` with a separate planning
     commit when a cited test, path or criterion changed.
   - Report each finding as fixed or rejected with evidence, gate results and
     commit SHAs.
7. Launch new reviewers for the next round. A rejected finding stays open until
   a new reviewer accepts the evidence or the owner accepts it.

## Stage 3 — Cycled phase code review

**Entry.** Every numbered implementation step is committed and has passed its
step review, and both worktrees are clean.

**Stop condition.** The latest fresh **code reviewer** verdict is `No findings.`
with no open finding not explicitly accepted and recorded by the owner, and the
latest fresh **phase code reviewer** verdict has no open 🔴 Critical or 🟡 Major
gap, no open required criterion and no pending remediation step.

1. Launch a fresh **code reviewer** subagent. Tell it to read and follow
   [review-code](../review-code/SKILL.md) on the full phase diff from the base
   commit. Give it the 🔵 Minor findings from the step reviews.
   It is read-only: it must not edit source or plan files. It returns its
   verdict, findings with severity, file, symbol or line, evidence, and the
   commands it ran.
2. Launch a fresh **phase code reviewer** subagent. Tell it to read and follow
   [review-plan-code](../review-plan-code/SKILL.md), using the separate
   `review-code` report as delegated generic quality input. It must:
   - Derive required outcomes independently and verify the plan's claims against
     real Provright code, tests, workflows, docs, release evidence and fresh
     gate output.
   - Write findings and any numbered remediation steps into the plan as the
     skill requires; update plan version/status and `PHASE_REGISTRY.md`; commit
     only the planning changes per [commit](../commit/SKILL.md).
   - Return the verdict, gap summary, evidence, commit SHAs and owner decisions.
   - Never approve a phase while a blocking review finding or required outcome
     remains open.
3. If both reports meet the stop condition, go to Stage 4.
4. If an owner decision is open, pause and ask the owner. After the answer,
   apply it through a fresh remediation subagent and start a fresh review round.
5. If gaps or open review findings exist, launch fresh **code remediator**
   subagents for the plan's numbered remediation steps in order. Give each
   remediation step its own fresh subagent. Tell it to read and follow
   [remediate-code-gaps](../remediate-code-gaps/SKILL.md), verify the previous
   numbered remediation step evidence first, edit only the named gap scope, run
   focused tests and the required gates, mark the remediation step criteria and
   tests done, and commit product and planning changes separately per
   [commit](../commit/SKILL.md).
6. After all remediation steps commit, start a new phase code review round with
   a fresh code reviewer and a fresh phase code reviewer. Count the round. At
   three rounds without the stop condition, stop and report the open gaps and
   owner decisions.

## Stage 4 — Phase closing

**Entry.** The latest Stage 3 reports meet the stop condition and both phase
branches are clean.

1. Launch one fresh **closing** subagent. Tell it to read this skill, the phase
   completion gate in [next-steps](../next-steps/SKILL.md),
   [doc](../doc/SKILL.md), [commit](../commit/SKILL.md), and
   `provright-dev-docs/planning/README.md`.
2. The closing subagent verifies the completion rule from the planning
   guideline:
   - Every planned step, planned test, acceptance criterion and completion
     checklist item is marked done with recorded evidence.
   - Required focused tests, full gates, release verification and live checks
     where applicable passed and are recorded; skipped checks have an explicit
     reason and owner disposition.
   - Affected product documentation is updated; concept documents and the
     decision register are updated when the design changed.
   - Both repositories are on the expected phase branches with clean worktrees.
   - No open 🔴 Critical or 🟡 Major finding, no owner decision and no residual
     obligation remains. Old release assets, receipts, compatibility paths and
     consumer locks are unchanged unless explicitly approved.
   - The phase does not claim publication, tag push, merge, consumer lock
     update or other external action that lacks separate owner approval.
   If a precondition fails, stop without closing and report it so the
   orchestrator returns to the phase code review loop.
3. Apply the closing document state per
   `provright-dev-docs/planning/README.md` and the plan's own status convention:
   - Mark every requirement complete and record final evidence commands and
     outcomes in the plan.
   - Set frontmatter `status: completed` and update the top prose status line and
     plan version in the same change.
   - Remove the completed phase row from the open-phase table and pickup order
     in `provright-dev-docs/planning/PHASE_REGISTRY.md`; bump the registry
     version and dependency markers as required.
   - Preserve historical decisions and old release records; do not edit product
     source code during closing. If required product docs are missing, stop and
     report the gap for remediation instead of editing product code here.
4. Run local Markdown link checks for changed planning docs, `git diff --check`,
   and any plan or documentation checks the planning repository provides. Fix
   planning failures before committing or stop and report a blocker.
5. Commit planning changes separately per [commit](../commit/SKILL.md). Do not
   push or merge. Return closing commits, validator results, final plan
   version/status, registry version and remaining owner actions.

## Stage 5 — Optional self-improvement retrospective

Evaluate the trigger after Stage 4, using the final review findings and the
pipeline record.

Run the retrospective only when one of these conditions is true:

- A post-implementation finding came from missing plan/evidence guidance that a
  required review or verification check should have caught.
- Two or more post-implementation findings share a process-level guidance gap
  rather than a single phase-specific implementation detail.
- The owner explicitly requests the retrospective.

Do not run the retrospective for ordinary phase-domain bugs, isolated test edge
cases or one technical correction inside a step.

If triggered, launch one fresh **retro** subagent. Tell it to read and follow
[self-improvement](../self-improvement/SKILL.md). It must run the two-pass
retrospective, ask the owner about every DECISION finding through the
orchestrator, apply minimal validated guidance patches to `.agents/skills/` or
`.agents/README.md`, run link and documentation checks plus Go tests when
enforcement code changes, append a short `## Retrospective (self-improvement-retro)`
section to the phase plan, and commit guidance and planning changes separately
per [commit](../commit/SKILL.md). It must not edit production code except for a
separate tooling step required by the skill. The orchestrator pauses for owner
decisions and records each finding disposition.

If not triggered, skip the stage and record
`retro: skipped — trigger not met` in the final report. Never invent a
retrospective run or patch.

## Do / Don't

- ✅ Launch a new subagent session for every plan review, plan remediation, step,
  step review, step review repair, phase code review round, remediation step,
  closing and triggered retrospective.
- ✅ Tell every step implementer and code remediator to verify the previous
  numbered step before editing.
- ✅ Let the subagent that changes files own its commits; commit product and
  planning repositories separately with [commit](../commit/SKILL.md).
- ✅ Run write-capable subagents sequentially and check both worktrees after
  each report.
- ✅ Pause for owner decisions, blockers and loop-cap escalation.
- ✅ Keep plans, commits, gates and owner actions traceable in the orchestrator
  report.
- ✅ Keep old release compatibility, offline verification, deterministic output
  and the stdlib-only gate boundary intact.
- ❌ Do not let the orchestrator implement, edit, review or commit.
- ❌ Do not reuse a subagent for another step, stage or cycle.
- ❌ Do not let a step subagent skip verification of the previous step.
- ❌ Do not start the next step while a step review has an open blocking finding.
- ❌ Do not treat a passed step review as a substitute for Stage 3.
- ❌ Do not enter closing with an open blocking gap, open finding, open owner
  decision or unchecked required item.
- ❌ Do not run the retrospective for ordinary phase-specific findings.
- ❌ Do not push, open a pull request, merge, tag, publish, change protection,
  update consumer locks or commit on `main`.

## Output format

The master orchestrator's final report must list:

1. Phase, plan path, branches, final plan version and status.
2. Review verdicts and outcome, or the blocking findings if the pipeline stopped.
3. Each stage and numbered step with cycle count and fresh subagent session ID,
   and for each step the review verdict, findings and repair commits.
4. Commits in `provright` and `provright-dev-docs`.
5. Gate and test evidence, including any failed or skipped check.
6. Owner decisions and remaining owner actions (push, PR, merge, publication,
   consumer lock update).
7. `retro: run` with its result or `retro: skipped — trigger not met`.

## Related

- [Review phase plan](../review-phase-plan/SKILL.md)
- [Remediate plan gaps](../remediate-plan-gaps/SKILL.md)
- [Plan](../plan/SKILL.md)
- [Next steps](../next-steps/SKILL.md)
- [Go development](../go-development/SKILL.md)
- [Go TDD workflow](../go-tdd-workflow/SKILL.md)
- [Review code](../review-code/SKILL.md)
- [Security audit](../audit-security/SKILL.md)
- [Fix a bug](../fix-bug/SKILL.md)
- [Review implementation against a plan](../review-plan-code/SKILL.md)
- [Remediate code gaps](../remediate-code-gaps/SKILL.md)
- [Commit](../commit/SKILL.md)
- [Documentation](../doc/SKILL.md)
- [Self improvement](../self-improvement/SKILL.md)
- [Provright agent skills](../../README.md)
