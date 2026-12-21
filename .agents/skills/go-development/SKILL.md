---
name: go-development
agent: general
tools:
  - read_file
  - write_file
  - patch_file
  - search_files
  - run_command
scope: dev
title: "Provright Go Development"
description: "Develop Provright Go code under its gate, corpus, release-tooling and deterministic output conventions."
short_summary: "Develop Provright Go packages under its production boundaries, invariants and gate commands."
version: "0.1.0"
topics: ["provright", "go", "development", "gates", "invariants"]
qwen_skill: go-development
---

# Provright Go Development

Use this skill for Go source changes in `provright`. The product is a standalone,
offline Dafny verification gate and escape corpus. Its credibility depends on
deterministic, fail-closed behavior and on keeping the gate small and dependency
free.

## Key points

- **TDD-first:** add or update a failing Go test before a behavior change. A
  compile error proves only that a symbol is missing; confirm the assertion fails
  for the intended reason.
- **Own the boundary:** keep each change in its owning area:
  - `cmd/provright` and `internal/gate`: reference gate, rules, Dafny runner and
    facts consumption;
  - `cmd/provright-corpus` and `internal/corpus`: black-box runner, portable
    corpus, manifests, validation and materialization;
  - `cmd/releasebundle`: deterministic release bundles, verification, signing,
    attestations and reproducibility;
  - `internal/profiles`, `internal/facts`, `internal/strictjson`: shared closed
    contracts used across the gate, corpus and release tooling;
  - `plugin/`: deterministic, decision-free `.NET` fact extractor source;
  - `corpus/`: portable allow/reject conformance fixtures;
  - `docs/` and `README.md`: reader-facing product documentation.
- **Preserve invariants:**
  - `cmd/provright` and `internal/gate` remain offline and stdlib-only Go.
  - Checks and profiles remain deterministic and fail closed.
  - Rules consume validated typed facts; raw JSON cannot bypass invariants.
  - External JSON and archives use strict decoding: reject duplicate keys,
    unknown fields, trailing data, traversal, symlinks, non-regular entries and
    unbounded reads.
  - Subprocesses use explicit argument vectors; never pass user data through a
    shell.
  - Release output is deterministic, staged, path-safe and atomically moved into
    place only after complete output.
  - Secrets, private keys, host paths and generated artifacts never enter source,
    logs, errors, receipts or releases.
- **Use errors as values:** return errors with useful context, wrap errors when
  callers inspect them, clean temporary files on every path and never panic on
  expected invalid input.
- **Name constants and limits:** no unexplained literals for sizes, modes,
  limits, timeouts, schema versions or fixed filenames. Reuse existing
  constants and helpers before creating new ones.
- **Keep public contracts explicit:** preserve documented CLI flags, exit codes,
  output shape, corpus schemas and release asset names unless the phase plan
  changes them. Update the owning docs in the same change through
  [doc](../doc/SKILL.md).
- **Use the repository gates:** focused package tests, `gofmt -l .`,
  `go vet ./...`, `go build ./...`, `go test ./... -count=1`,
  `go mod tidy -diff`, and release verification when release assets or tooling
  change. A green focused test alone is not complete.

## Workflow

1. Read the owning phase step, the relevant concept rule and the source and tests
   at the production call site.
2. Identify what changes for a caller, contributor or operator. If a reader-facing
   contract changes, read [doc](../doc/SKILL.md) and name the owning document.
3. Write the focused failing test first (or apply
   [go-tdd-workflow](../go-tdd-workflow/SKILL.md)).
4. Implement the smallest deterministic change that passes it.
5. Trace every new flag, field, file, digest or output to a real consumer.
6. Add hostile or tamper coverage when the change touches paths, archives,
   JSON/TAR parsing, subprocesses, bounds, secrets, signing, trust roots or
   release reproducibility.
7. Run the focused tests, then the full Go gates. When release tooling changes,
   run `go run ./cmd/releasebundle -verify <release-dir>` on the relevant
   fixture and focused release tests. When a change affects Dafny integration,
   run the relevant live test with `PROVRIGHT_DAFNY`, `PROVRIGHT_PLUGIN` and
   `PROVRIGHT_UPDATE=0`.
8. Check local Markdown links when docs changed, update plan evidence in
   `provright-dev-docs` separately, and commit using
   [commit](../commit/SKILL.md).

## Do / Don't

- ✅ Keep the gate offline and stdlib-only Go.
- ✅ Write tests before behavior changes and confirm RED.
- ✅ Reuse helpers, constants and existing package boundaries.
- ✅ Keep error semantics, path handling and output deterministic.
- ✅ Add negative and hostile-input tests for security controls.
- ✅ Run the required gates and report skipped checks honestly.
- ❌ Do not add external Go modules to the gate or network access to offline
  verification.
- ❌ Do not use a shell for component, corpus or release subprocesses.
- ❌ Do not weaken rules, tests or old-release compatibility to make a check
  pass.
- ❌ Do not commit secrets, generated release artifacts or machine paths.
- ❌ Do not skip gates or bypass hooks.
- ❌ Do not push, merge, tag or publish without explicit owner approval.

## Related

- [Go TDD workflow](../go-tdd-workflow/SKILL.md)
- [Next steps](../next-steps/SKILL.md)
- [Review code](../review-code/SKILL.md)
- [Audit security](../audit-security/SKILL.md)
- [Documentation](../doc/SKILL.md)
- [Commit](../commit/SKILL.md)
- [Phase pipeline](../phase-pipeline/SKILL.md)
- [Provright agent skills](../../README.md)
