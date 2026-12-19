---
name: remediate-code-gaps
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
title: "Remediate Provright Code Gaps"
description: "Close post-implementation review findings in Provright source and tests with TDD, evidence and clean commits."
short_summary: "Consume post-implementation review remediation steps, implement each fix test-first, run gates, update plan evidence, and commit."
version: "0.1.0"
topics: ["provright", "remediation", "tdd", "review", "workflow"]
qwen_skill: remediate-code-gaps
---

```text
Key points

- Consume the phase plan's Post-Implementation Review Findings and numbered
  remediation steps. Close only the gaps explicitly listed; no extra polish,
  refactors or features.

- Work on the product repository feature branch cut from `main`. Do not push,
  merge, publish, tag or update consumer lock files unless separately approved.

- Source and planning documents live in separate repositories: edit code and
  tests in `provright`; edit plan evidence/status only in `provright-dev-docs`.
  Commit each repository separately.

- TDD for every behavior change: read the source and test, add or strengthen
  a test that fails for the intended reason, confirm RED with `-count=1`, make
  the minimal fix, then rerun the test.

- Preserve assertions and failure messages when changing tests. Never weaken or
  delete a test to make a gate pass.

- For security-relevant gaps, add the hostile-input or tamper test that proves
  the control: paths/symlinks, archives, strict JSON/TAR parsing, bounds,
  digests, signatures, trust roots, revocation/rotation, SBOM/provenance,
  subprocesses, secrets or workflow isolation.

- Run the focused test after each gap, then the relevant gates:
  `gofmt -l .`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`.
  For release changes also run `go run ./cmd/releasebundle -verify <dir>` and
  the relevant reproducible/signing/offline tests.

- Treat a failing gate as a blocker. Report skipped checks and do not mark a
  gap closed while a required test or gate is unverified.

- Do not rewrite remediation step Actions or add new scope. If closing a gap
  needs a new product decision or broader design change, stop and escalate with
  options.

Workflow per remediation step
─────────────────────────────

1. Read the plan finding, remediation step, linked gap IDs, and affected
   source/test/workflow/docs files.
2. Verify the baseline: run the focused test (and the reproduction from the
   finding if present) and record the observed failure.
3. RED: add or strengthen the named planned test (or the closest missing
   negative assertion if the finding proves the planned test was too weak).
   Run it with `-count=1` and confirm it fails for the intended reason.
4. GREEN: implement the minimum source change that closes the gap. Keep
   behavior deterministic, fail-closed, bounded and consistent with existing
   package boundaries and constants.
5. REFACTOR only within the touched gap if needed; keep tests green and do not
   change behavior beyond the finding.
6. Verify the exact review finding is closed; if not, return to the test or
   implementation.
7. Run focused tests, then `gofmt -l .`, `go vet ./...`, `go build ./...` and
   `go test ./... -count=1` (plus release/doc checks when applicable).
8. Update the planning document for the closed gap:
   - mark only verified planned tests/criteria/evidence and state the exact
     commands and observed results;
   - keep unverified or blocked items marked open;
   - leave the plan status accurate (`in_progress`, `blocked`, or re-review
     required state) and update `PHASE_REGISTRY.md` next action;
   - do not set the phase `completed` or remove the registry row until an
     independent `review-plan-code` re-review passes.
9. Commit using the `commit` skill:
   - product commit: one logical remediation change (or grouped gap fixes that
     touch the same files) with `what`, `rationale`, `tests`, `who`, `impact`;
   - planning commit: `docs(planning): ...` with updated evidence/status;
   - keep planning files out of the product commit and product files out of
     the planning commit.
10. Re-run the gates after the final fix and before claiming completion.

Security and compatibility rules
────────────────────────────────

- Keep `cmd/provright` and `internal/gate` offline and stdlib-only Go.
- Keep release tooling deterministic, bounded and fail-closed; verify path and
  archive safety, symlink rejection, duplicate-key/trailing JSON rejection,
  exact file sets and digest/signature/trust-root binding.
- Never commit secrets, private keys, host paths or generated release/build
  artifacts. Use temporary fixture keys/tests only.
- Preserve old release assets and checksums compatibility where the plan
  requires it; never overwrite old release receipts or consumer locks.
- Keep product documentation aligned when a flag, asset, schema, report or
  security contract changes; check local links.

Output
──────

Report:

- Findings/gaps closed and the source/test/plan files changed.
- Commands run and exact results (including failed/skipped checks, if any).
- Commit hashes for product and planning repositories.
- Any open, blocked or escalated finding with required next action.

Do / Don't
──────────

- ✅ Work one review remediation step/gap pack at a time, test-first.
- ✅ Use temporary fixtures and existing test helpers; no production shortcuts.
- ✅ Run the focused test and full required gates before closing a gap.
- ✅ Update plan evidence truthfully and keep product/docs commits separate.
- ✅ Keep old release compatibility and local/publication boundaries intact.
- ❌ Fix unrelated code, redesign APIs or add features not named by the gap.
- ❌ Weaken tests, skip gates, or claim a fix without running tests.
- ❌ Commit secrets, generated artifacts, release archives or machine paths.
- ❌ Push, merge, publish, tag or update consumer lock files without explicit approval.
- ❌ Mark a phase complete before independent re-review and required docs.
```

## See also

- `review-plan-code` skill that records findings and remediation steps
- `review-code` skill for code-quality and security review
- `next-steps` skill for normal plan-step execution
- `commit` skill for commit messages and validation
- `doc` skill for reader-facing documentation changes
