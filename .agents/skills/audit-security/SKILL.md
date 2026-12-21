---
name: audit-security
agent: general
tools:
  - read_file
  - search_files
  - run_command
scope: dev
title: "Audit Provright Security (#audit-security)"
description: "Audit Provright gate, corpus, plugin, release tooling and workflows for path traversal, parsing, subprocess, archive, secrets and supply-chain risks."
short_summary: "Provright security audit for hostile component, corpus, archive, JSON and release inputs."
version: "0.1.0"
topics: ["provright", "security", "owasp", "paths", "archives", "subprocess", "release"]
qwen_skill: audit-security
---

# Audit Provright Security (#audit-security)

Use this skill whenever a Provright change touches external input, a file path, an
archive, JSON or TAR parsing, a subprocess, network or download behavior, secrets,
signing, trust roots, SBOM or provenance, reproducibility or release workflows.
Use it as a focused security review, not as a general code review or style check.

## Key points

- Audit the boundary that validates the input before the open, create, remove,
  execute, parse or network operation. Read the actual source and callers; do not
  trust a plan's description of a control.
- The threat model is hostile or malformed input to Provright: component folders,
  `.dfy` files, profile, lock, approval and facts JSON, corpus manifests and
  archives, plugin output, release archives, trust roots, signatures, SBOM and
  provenance files, workflow events, and local tool paths.
- A check is real only when a hostile case fails through the real entry point
  with the documented validation or rejection behavior, not with a panic, a
  missing-file accident or an unrelated runtime crash.
- The gate binary `cmd/provright` and `internal/gate` remain offline,
  deterministic and stdlib-only Go. The plugin is decision-free and cannot invent
  an allow/reject verdict. Offline release verification uses no network.
- In the phase pipeline, a step security reviewer is read-only: it must not edit
  source, tests or plan files. Report findings and required tests to the
  orchestrator. Apply fixes through [fix-bug](../fix-bug/SKILL.md) or
  [remediate-code-gaps](../remediate-code-gaps/SKILL.md).

## Provright attack surface map

| Surface | Entry point and boundary | Canonical control | Typical rejection test |
| --- | --- | --- | --- |
| Component and `.dfy` paths | `cmd/provright`, `internal/gate/rules.go:loadComponentWithDir`, `linkProblems` | Plain component and `dafny` folders; regular `.dfy` files; reject symlinked folders, traversal, absolute external paths and unexpected entries | Symlinked or escaped component folder fails before Dafny runs |
| Profile, lock and approval input | `internal/gate/main.go:dispatch`, `readInputs`, `internal/gate/profile.go:DecodeGateProfile` | Strict JSON, exact fields, unknown/duplicate/trailing data rejection, bounded reads, closed enums and limits | Duplicate key, unknown field or bad suffix exits with configuration error |
| Fact JSON and plugin boundary | `plugin/Facts.cs`, `internal/gate/facts.go:parseFacts`, `decodeFacts`, `internal/gate/dafny.go:readFacts` | Validate facts before rules; reject malformed tokens, paths outside component, duplicate nodes, missing output and unsupported Dafny version; plugin emits no verdict | Malformed or escaped fact input fails closed before rule evaluation |
| Dafny subprocesses | `internal/gate/dafny.go:run`, `verifyArgs`, `resolveArgs`, `auditArgs`, `translateArgs` | Explicit argument vectors, no shell interpolation, bounded output/scratch handling, pinned toolchain check | Hostile path or argument stays one argv item and is rejected before execution |
| Corpus manifest and materialization | `internal/corpus/manifest.go`, `validate.go`, `materialize.go`, `cmd/provright-corpus/main.go` | Strict schemas, closed enum and profile/check consistency, safe relative paths, safe optional symlink fixture, temporary isolation | Tampered corpus manifest or path escape fails validation before a gate runs |
| Corpus and release archive loading | `internal/corpus`, `cmd/releasebundle/offline.go`, `main.go` | Reject absolute paths, `..`, backslashes, symlinks, hard links, devices, FIFOs, duplicate entries, oversized entries/totals and non-regular entries | Hostile tar or archive entry fails with a validation reason and leaves no temp residue |
| Release JSON and metadata | `cmd/releasebundle/main.go`, `safety.go`, `attestations.go`, `signing.go`, `legacy.go` | Strict duplicate-key/unknown-field/trailing-data rejection, bounded reads, exact expected file set, safe basenames and version/tag validation | Duplicate key, case alias, traversal name or extra file fails closed |
| Signature and trust root | `cmd/releasebundle/signing.go`, `offline.go` | Explicit hybrid trust root, unique IDs, revocations by ID or key fingerprint, organization-key only accepted stack, no static-key keyless claim | Revoked, duplicate, malformed or wrong-identity trust root fails verification |
| SBOM, provenance and reproducibility | `cmd/releasebundle/attestations.go`, `reproducible.go` | Bind source revision, pinned Go/.NET/Dafny inputs, subject and archive digests, signing job/stack and reproducibility claim; isolate clean builds and sanitize inherited Go variables | Mismatched toolchain, SBOM/provenance digest or `reproducible_environment` claim fails verification |
| Release workflow and secrets | `.github/workflows/ci.yml`, `release.yml`, `cmd/releasebundle` | Pinned full-SHA actions and fixed runners, read-only default permissions, protected signing/publishing environments, tag-only signing/publishing, `persist-credentials: false`, temporary key cleanup, no secrets in PR jobs or artifacts | Workflow contract tests reject mutable actions, secret exposure or missing environment isolation |

## Ten-item checklist

1. Validate every input before use. Reject empty, malformed, oversized, null,
   duplicate, case-aliased, unknown and unexpected values.
2. Contain every path. Reject absolute paths, `..`, backslash escapes, symlink
   components and non-regular entries. Clean before and after containment checks.
3. Reject unsafe archive layouts. Refuse traversal, duplicate names, hard links,
   symlinks, devices, FIFOs, oversized entries and unbounded totals. Use safe
   temporary directories and cleanup.
4. Avoid injection. Pass explicit argument vectors to Dafny and tools; never use
   a shell string. Keep corpus placeholders exact and one argv element each.
5. Pin and bound external behavior. Verify pinned toolchains and release
   digests; set timeouts and maximum response or archive sizes; keep offline
   verification network-free.
6. Parse strictly. Reject unknown fields, duplicate JSON keys, trailing data,
   wrong schema versions and inconsistent shapes; bound metadata reads.
7. Fail closed on errors. Do not swallow errors on security paths. Report
   explicit deterministic reasons and redact host paths where the contract
   requires it.
8. Protect secrets. Keep keys and credentials out of source, logs, errors,
   receipts, artifacts and untrusted jobs. Only the protected signing job gets
   signing material; clean up temporary key files.
9. Verify release trust end to end. Check artifact digests, extracted binary,
   plugin and corpus digests, manifest binding, SBOM/provenance subjects, signer
   identity, revocation/rotation, reproducibility claims and old-release
   compatibility.
10. Add a rejection-by-validation test for every new control. Exercise the real
    entry point and assert no partial output, escape, secret leak or false valid
    report remains.

## Workflow

1. Read the phase plan or change request, the diff, callers and existing tests.
2. List the trust boundaries and surfaces from the table above that the change
   adds or modifies.
3. Trace hostile inputs through validation, open/create/execute/parse/network
   calls. Confirm where validation happens and what happens on failure.
4. Run focused hostile or tamper tests where practical and record the exact
   command and observed result. Do not call a control proven by code inspection
   alone when a runnable rejection test is practical.
5. Classify findings as 🔴 Critical, 🟡 Major or 🔵 Minor. A fail-open integrity,
   path escape, secret exposure or false-valid release behavior is Critical.
6. Report each finding with surface, control, evidence, required rejection test
   and bounded remediation. Do not edit source in a read-only pipeline stage.

## Report shape

```markdown
## Findings

| ID | Severity | Surface | Finding and evidence | Required remediation or test |
| --- | --- | --- | --- | --- |
| SEC-001 | 🔴 Critical | <surface> | <file:symbol, failure mode, reproduction> | <bounded fix and negative test> |

Use `No findings.` only when every changed trust boundary has a validated
control and relevant test evidence.

## Trust boundaries audited

- <surface and file/symbol>

## Rejection tests required or run

- <test name and command> — <observed result>

## Residual risk and owner-gated action

- <residual risk or "None.">

## Validation run

- `<command>` — <observed result>
```

## Do / Don't

- ✅ Read the source and callers; never trust a plan or status claim.
- ✅ Check every path, JSON payload, archive, subprocess argument and release
  trust field.
- ✅ Require a hostile-case test for every changed control.
- ✅ Keep findings concrete with file, symbol or line and evidence.
- ✅ Keep fixes minimal and reuse existing containment, strict JSON, archive and
  release helpers.
- ✅ Keep the gate stdlib-only and offline; keep release verification offline.
- ❌ Do not report generic style preferences or speculative refactors as
  security findings.
- ❌ Do not accept "will fix later" for a blocking security finding.
- ❌ Do not treat a missing file, panic or runtime crash as proof that a control
  fired.
- ❌ Do not edit source or plan files from a read-only step security review.
- ❌ Do not expose secrets, host paths or private data in findings or output.
- ❌ Do not add external Go modules to the gate or network access to offline
  verification.

## Related

- [Review code](../review-code/SKILL.md)
- [Review implementation against a plan](../review-plan-code/SKILL.md)
- [Fix a bug](../fix-bug/SKILL.md)
- [Remediate code gaps](../remediate-code-gaps/SKILL.md)
- [Phase pipeline](../phase-pipeline/SKILL.md)
- [Commit](../commit/SKILL.md)
- [Provright agent skills](../../README.md)
