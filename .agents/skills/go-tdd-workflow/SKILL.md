---
name: go-tdd-workflow
agent: general
tools:
  - read_file
  - write_file
  - patch_file
  - search_files
  - run_command
scope: dev
title: "Provright Go TDD Workflow"
description: "Run RED, GREEN, REFACTOR and verification for Provright Go changes with focused tests and canary assertions."
short_summary: "Run test-first Go changes for Provright with assertion canaries and focused verification."
version: "0.1.0"
topics: ["provright", "go", "tdd", "testing"]
qwen_skill: go-tdd-workflow
---

# Provright Go TDD Workflow

Use this skill for a Provright behavior change, bug fix or refactor. Write the
test first, prove the assertion discriminates, implement minimally and verify
the real boundary before committing.

## Key points

- **Write the failing test before the implementation.** RED comes first.
- **A compile error is not enough.** An `undefined: Symbol` error proves only
  that the test is wired to a missing symbol. After GREEN, break the behavior
  once (a canary) and confirm the test fails for the intended reason; restore
  the code and rerun green.
- **Place tests in the owning boundary:**
  - package-owned tests in that package next to `_test.go` files;
  - cross-cutting release, corpus, security or integration checks in the owning
    package or root `tests/` when appropriate;
  - passive inputs in `testdata/` or a temporary directory.
- **Use Go test hygiene:** `t.TempDir()` for files, `t.Setenv()` for
  environment values, `t.Cleanup()` for teardown, `t.Helper()` for helpers and
  table-driven cases for families of inputs.
- **Assert the symptom and contract, not source constants.** Prefer observable
  exit codes, output, digests, files, validation errors and fresh-environment
  behavior. Do not pin an old phase document or historical plan status in a
  standing test.
- **Test hostile inputs at the real entry point.** For paths, symlinks,
  traversal, duplicate or unknown JSON fields, trailing data, malformed tokens,
  unsafe archive entries, oversized input, subprocess arguments and release
  verification failures, assert rejection with the documented reason and no
  partial output, escape or secret leak.
- **No real network or external tools in default tests.** Use existing
  fixtures, fake plugin DLLs, stub gate scripts and temporary directories. Live
  Dafny tests skip cleanly when `PROVRIGHT_DAFNY` or `PROVRIGHT_PLUGIN` is unset
  and read `PROVRIGHT_UPDATE=0` unless intentionally updating recordings.
- **Use `-count=1` for a fresh result.** Focused tests first; run the full
  repository gates after the focused test passes.
- **No GREEN after two attempts?** Revert to pre-RED, inspect the call site or
  use [plan](../plan/SKILL.md)/[review-code](../review-code/SKILL.md) before
  retrying. Do not stack speculative fixes.
- Coverage and LCOV measurement are manual-only under the project policy. Do
  not add them to automatic gates or commit hooks.

## Workflow

### RED

1. Read the phase step, owning contract and exact production call site.
2. Add the planned test or extend the owning `_test.go` file. Use an existing
   helper before writing a new setup path.
3. Run the focused test with `-count=1` and confirm it fails for the intended
   reason. Record the observed failure in the step evidence.

### GREEN

4. Implement the minimum source change that passes the focused test. Keep the
   change local, deterministic and within the package boundary.
5. Run the focused test again; it must pass.
6. Run a canary when the test could pass for the wrong reason: break the
   behavior once, observe the test fail, restore the behavior and rerun green.

### REFACTOR

7. Improve names, constants, helper boundaries and table structure while tests
   remain green. Do not change observable behavior or broaden scope.
8. Remove duplicate logic only when the shared helper belongs to the owning
   package and existing consumers remain clear.

### VERIFY

9. Trace new flags, fields, files, errors and outputs to a real consumer.
10. Add hostile-input or fresh-environment tests for security, parsing, path,
    archive, release or compatibility behavior touched by the change.
11. Run the focused package tests, then:

    ```bash
    gofmt -l .
    go vet ./...
    go build ./...
    go test ./... -count=1
    go mod tidy -diff
    ```

    For concurrency-sensitive code, run focused `go test -race` with explicit
    scheduling when needed. For release changes, run the relevant
    `go run ./cmd/releasebundle -verify <release-dir>` and focused release tests.
    For live Dafny cases, export `PROVRIGHT_DAFNY`, `PROVRIGHT_PLUGIN` and
    `PROVRIGHT_UPDATE=0`.

### DOC AND COMMIT

12. Update the phase plan's step status and planned-test evidence in
    `provright-dev-docs`. Update `README.md` or the owning `docs/` file through
    [doc](../doc/SKILL.md) when a reader-facing contract changes.
13. Commit product and planning changes separately with
    [commit](../commit/SKILL.md). Do not push, merge, tag or publish.

## Do / Don't

- ✅ Write the failing test before the implementation.
- ✅ Confirm RED for the intended reason and canary the assertion.
- ✅ Use existing helpers and table-driven cases.
- ✅ Add negative, hostile and fresh-environment tests where relevant.
- ✅ Run focused tests, then the required Go gates.
- ✅ Use `t.TempDir`, `t.Setenv` and `t.Cleanup` for isolation.
- ❌ Do not implement first and add tests afterward.
- ❌ Do not accept a compile failure as assertion coverage.
- ❌ Do not weaken, skip or delete a test to make a gate pass.
- ❌ Do not use a real network call or require live Dafny in default tests.
- ❌ Do not add coverage/LCOV to automatic gates.
- ❌ Do not pin historical phase state in a standing test.
- ❌ Do not push, merge, tag or publish without explicit owner approval.

## Related

- [Go development](../go-development/SKILL.md)
- [Next steps](../next-steps/SKILL.md)
- [Review code](../review-code/SKILL.md)
- [Audit security](../audit-security/SKILL.md)
- [Fix a bug](../fix-bug/SKILL.md)
- [Documentation](../doc/SKILL.md)
- [Commit](../commit/SKILL.md)
- [Phase pipeline](../phase-pipeline/SKILL.md)
- [Provright agent skills](../../README.md)
