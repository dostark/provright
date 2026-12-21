---
name: fix-bug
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
title: "Fix a Provright Bug (#fix-bug)"
description: "Fix a Provright bug, failing test or review finding with a failing regression test first, a minimal root-cause fix and clean commits."
short_summary: "Provright bug-fix workflow: reproduce, add regression test, fix minimally, run Go gates, update evidence and commit."
version: "0.1.0"
topics: ["provright", "bug-fix", "tdd", "regression", "root-cause", "workflow"]
qwen_skill: fix-bug
---

# Fix a Provright Bug (#fix-bug)

Use this skill for a Provright bug, failing test, step review repair or narrow
review finding. Write the regression test first, fix only the root cause, run
the Go gates, update the owning plan evidence when needed, and commit with the
`commit` skill.

## Key points

- **Never fix before a failing regression test.** RED must come first and must
  fail for the intended reason, not just fail to compile.
- Fix the root cause, not the symptom. Keep the diff minimal and within the
  finding or bug report.
- Preserve Provright invariants: offline deterministic gate, stdlib-only Go for
  `cmd/provright` and `internal/gate`, strict JSON/TAR parsing, fail-closed
  verification, safe paths, deterministic release output and explicit trust
  roots.
- For hard or intermittent bugs, record one symptom-specific reproduction and
  rank falsifiable causes. Probe one cause at a time. If reproduction is
  impossible, record the evidence and do not apply a speculative fix.
- For performance bugs, compare identical workloads in the same environment.
  Record uncertainty instead of claiming causality from an unmatched run.
- Use focused tests during RED, GREEN and fixes. Run the full gates before the
  commit. Never weaken or delete a test to make a gate pass.
- Keep product and planning commits separate. Update plan evidence or status in
  `provright-dev-docs` only when the fix changes a cited test, evidence or
  criterion, and commit that repository separately.
- If the fix needs new scope, a plan redesign or an owner decision, stop and
  escalate instead of silently widening the change.
- Do not push, merge, open a pull request, tag, publish a release, update a
  consumer lock or commit on `main`.

## Workflow

### REPRODUCE

1. Read the bug report, failing test output or review finding in full, including
   the file, symbol, line, expected behavior and observed behavior.
2. Locate the owning Go source and `_test.go` files. Read the callers and the
   relevant step in `provright-dev-docs/planning/`.
3. Confirm the symptom with the narrowest useful command, for example:

   ```bash
   go test ./path/to/package -run '<TestName>' -count=1
   go vet ./path/to/package
   ```

4. Find the root cause by reading the source and boundary code, not only the
   stack trace. State the cause in one concrete sentence before editing.

### HARD-BUG DIAGNOSIS (optional)

Use this only when the cause is unclear or the failure is intermittent.

- Record the expected result and the exact reported symptom.
- Run one bounded command that asserts that symptom. Record input, fixture,
  seed, time, environment and execution limits; redact secrets and private
  paths.
- Reduce the reproduction while the same failure remains.
- Rank plausible causes and give each a testable prediction. Test one
  prediction at a time and record the observation that rejects disproved causes.
- For intermittent failures, record attempts and failures before and after the
  fix. A sample with no failures does not prove the failure is impossible.
- Remove temporary instrumentation before committing.

### REGRESSION TEST (RED)

5. Add a named test in the owning package that reproduces the minimized symptom
   at the real failing boundary. Use existing helpers and fixtures; put passive
   inputs under `testdata` or a temporary directory.
6. Name the test after the component and intended behavior, for example
   `TestFixReleaseBundleRejectsDuplicateTrustRootKey`.
7. Run the focused test and confirm it fails before the fix:

   ```bash
   go test ./path/to/package -run '<RegressionTest>' -count=1
   ```

### FIX (GREEN)

8. Make the minimum source change that passes the regression test. Do not add
   unrelated refactors or features.
9. Keep error handling explicit: wrap errors with context where the caller
   inspects them, do not swallow security-path errors, and never panic on
   expected invalid input.
10. Keep paths bounded and safe; use `filepath` for host paths and `path` for
    archive-internal names. Keep subprocess arguments explicit with no shell.
11. Run the regression test again and confirm it passes:

    ```bash
    go test ./path/to/package -run '<RegressionTest>' -count=1
    ```

### GATES

12. Run the focused package tests:

    ```bash
    go test ./path/to/package -count=1
    ```

13. Run the repository gates:

    ```bash
    gofmt -l .
    go vet ./...
    go build ./...
    go test ./... -count=1
    ```

14. For concurrency-sensitive fixes, run the focused race test with explicit
    scheduling, for example `go test -race ./path/to/package -count=1`. For
    release or release-tooling fixes, run the relevant
    `go run ./cmd/releasebundle -verify <release-dir>` and focused release tests.
    For live Dafny cases, use `PROVRIGHT_DAFNY`, `PROVRIGHT_PLUGIN` and
    `PROVRIGHT_UPDATE=0` as the existing tests require.
15. Fix the first failing gate and rerun it. Do not bypass a hook or gate.

### DOC AND EVIDENCE

16. Update `README.md` or the owning `docs/` file through
    [doc](../doc/SKILL.md) when a reader-facing command, flag, output, asset or
    security contract changes.
17. Update the phase plan evidence or status in `provright-dev-docs` when the
    fix closes a step review finding, changes a cited test name or criterion, or
    affects the plan's completion checklist. Keep unverified items open.

### COMMIT

18. Use [commit](../commit/SKILL.md). Type is normally `fix(<scope>): ...`;
    include `what`, `rationale`, `tests`, `who` and `impact`.
19. Commit product changes in `provright` and planning evidence in
    `provright-dev-docs` separately. Do not push, merge, tag or publish.

## Output format

1. **Reproduction** — command, observed symptom, controls and bounds.
2. **Rejected causes** — ranked hypotheses and the observation that rejected
   each, when the bug was hard or intermittent.
3. **Root cause** — why the confirmed cause explains the symptom.
4. **Regression test** — file path and test name.
5. **Fix summary** — what changed and why it resolves the root cause.
6. **Original-scenario verification** — the reproduction result after the fix.
7. **Residual uncertainty** — intermittent frequency or unmatched measurements.
8. **Gate results** — focused tests, format, vet, build, full tests and any
   release or live checks, with exact commands and outcomes.
9. **Commit SHAs** — product and planning commits, if any.

## Do / Don't

- ✅ Write the regression test before the fix. RED first.
- ✅ Confirm RED fails for the intended reason.
- ✅ Fix only the root cause; keep the diff minimal.
- ✅ Use existing helpers, constants and fixtures.
- ✅ Run the required Go gates before committing.
- ✅ Update docs and plan evidence truthfully when the contract or test changes.
- ✅ Use [commit](../commit/SKILL.md) and keep repository commits separate.
- ❌ Fix without a regression test.
- ❌ Refactor unrelated code in the same commit.
- ❌ Weaken assertions or suppress a failing test.
- ❌ Skip gates or use `git commit --no-verify`.
- ❌ Claim a test or command passed without running it.
- ❌ Patch from a hypothesis when reproduction is unavailable.
- ❌ Add external modules to the gate or network access to offline checks.
- ❌ Push, merge, open a pull request, tag, publish or update consumer locks
  without explicit owner approval.

## Related

- [Next steps](../next-steps/SKILL.md)
- [Commit](../commit/SKILL.md)
- [Security audit](../audit-security/SKILL.md)
- [Review code](../review-code/SKILL.md)
- [Review implementation against a plan](../review-plan-code/SKILL.md)
- [Remediate code gaps](../remediate-code-gaps/SKILL.md)
- [Documentation](../doc/SKILL.md)
- [Phase pipeline](../phase-pipeline/SKILL.md)
