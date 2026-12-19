---
name: review-code
agent: general
tools:
  - read_file
  - search_files
  - run_command
  - git_status
scope: dev
title: "Review Provright Code"
description: "Review Provright changes for correctness, security, tests, architecture and conventions."
short_summary: "Review Provright changes for correctness, security, tests, architecture and conventions."
version: "0.1.0"
topics: ["provright", "review", "quality", "security", "workflow"]
qwen_skill: review-code
---

```text
Key points

- Review the actual changed files and surrounding code, not only the diff or
  chat summary.

- Read the relevant phase plan step, concept document and owning skill when the
  change claims to implement one.

- Ground findings in Provright contracts: stdlib-only gate binary, fail-closed
  verification, reproducible releases, safe archive handling, pinned toolchains,
  and explicit offline trust roots.

- Every new behavior path needs a runnable test and a negative or tamper test
  when it touches paths, archives, parsing, subprocesses, secrets or trust
  decisions.

- Report only actionable findings with file, symbol or line, failure mode,
  evidence and severity. Do not emit vague style preferences.

- Use severity: 🔴 Critical, 🟡 Major, 🔵 Minor. Fail-open security or integrity
  behavior is Critical.

- Do not edit source during a review unless the user explicitly asks for fixes.

Review phases
─────────────

1. Scope and intent
   - Does the change match the request or the named phase step?
   - Are unrelated files, generated artifacts, release archives, secrets or
     machine-specific paths included?
   - Are old release artifacts, receipts and consumer locks preserved unless
     publication was explicitly approved?

2. Correctness and Go quality
   - Are error paths handled with context and no silent swallow?
   - Are return values, cleanup and deferred closes checked?
   - Is behavior deterministic (sorted output, no map iteration order, fixed
     epoch and stable JSON/tar encoding)?
   - Are bounds, sizes, counts and resource limits enforced?
   - Is `filepath` used for host paths and `path` for archive-internal names?
   - Are subprocesses invoked with explicit argument vectors and no shell?
   - Does the gate binary remain stdlib-only Go with no external modules?

3. Security and trust boundaries
   - Reject path traversal, absolute paths, symlinks, hard links, non-regular
     entries and duplicate archive entries.
   - Parse external JSON strictly with unknown fields and trailing data
     rejected; validate required fields, schemas and bounds.
   - Never trust an unverified digest, signature, manifest, SBOM or provenance
     file. Check the explicit trust root, identity/issuer, revocation and
     subject bindings.
   - Keep offline verification free of network access and independent of the
     original build environment.
   - Keep signing keys and credentials out of repository files, pull-request
     jobs, logs, errors, receipts and artifacts. Only the protected signing
     job may receive signing secrets.
   - Verify reproducibility and attestation invariants when release tooling
     changes: clean rebuild equality, pinned Go/.NET/Dafny inputs, SBOM and
     provenance digests, and signatures that do not alter base artifacts.
   - Check workflow permissions, trigger conditions, protected environments,
     `persist-credentials: false`, tag-only signing/publishing and fail-closed
     handling of untrusted events.
   - Confirm hostile inputs have focused tests proving rejection.

4. Architecture and conventions
   - Match the existing package layout and boundaries: `cmd/provright` is the
     reference gate, `cmd/releasebundle` is release tooling, `internal/` holds
     shared contracts, and `plugin/` is the deterministic fact extractor.
   - Keep public contracts in Go doc comments and preserve documented CLI flags
     and output formats unless the change explicitly updates the contract.
   - Prefer existing helpers and constants over duplicate logic or magic
     values.
   - Keep changes local and minimal; flag speculative abstractions or
     unrelated refactors.

5. Tests and evidence
   - Map each planned test to real code and confirm it would fail before the
     fix when the phase plan requires TDD.
   - Check positive, negative, edge, hostile, and fresh-machine cases relevant
     to the change.
   - Do not accept weakened assertions, skipped required checks or tests that
     only restate source constants.
   - Run focused tests with `-count=1`; run repository gates when practical:
     `gofmt -l .`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`.
   - For release changes, verify a signed or reproducer fixture offline and
     preserve temp cleanup.

6. Documentation and release hygiene
   - Reader-facing command, flag, output, asset or security contract changes
     must update `README.md` or the owning `docs/` file in the same change.
   - Product docs must not name development phases or decision IDs.
   - Check every local Markdown link.
   - Keep `docs/dependencies.md` pins and release notes accurate when toolchain
     or release identity changes.
   - Confirm no generated archives, keys, reports or build output are staged.

7. Validation and report
   - Re-run the focused test for each finding you claim is failing, or state
     that you reviewed statically and did not run it.
   - Order findings by severity, then by file.
   - Finish with the exact commands run and their observed results.

Report shape
────────────

## Findings

| # | Severity | Location | Finding |
| - | -------- | -------- | ------- |
| 1 | 🔴 Critical | `cmd/releasebundle/offline.go:verifyOfflineRelease` | <failure mode and evidence> |

Use `No findings.` when the change passes review.

## Open questions

- <question or "None.">

## Validation run

- `<command>` — <observed result>

Do / Don't
──────────

- ✅ Read the changed files, callers and tests before reporting.
- ✅ Quote the exact symbol or line and explain the concrete failure.
- ✅ Focus on correctness, security, tests, compatibility and conventions.
- ✅ Separate blocking findings from minor suggestions.
- ✅ Verify every suspected bug before calling it a finding.
- ❌ Edit source while reviewing without an explicit request.
- ❌ Report generic taste, formatting preferences or speculative refactors.
- ❌ Approve new behavior with no test for its failure path.
- ❌ Treat a planned test name or status as evidence that it ran.
- ❌ Claim a command passed without running it.
```

## See also

- `plan` skill for phase plans
- `next-steps` skill for step-by-step implementation
- `commit` skill for commit discipline
- `doc` skill for reader-facing documentation
