---
name: review-phase-plan
agent: general
tools:
  - read_file
  - search_files
  - run_command
  - patch_file
scope: dev
title: "Review a Provright Phase Plan"
description: "Pre-implementation gap analysis of a phase plan against the Provright source, tests, contracts and decisions."
short_summary: "Review a Provright phase plan before implementation for ambiguities, missing contracts, security risks, test gaps and overloaded steps."
version: "0.1.0"
topics: ["provright", "planning", "review", "gap-analysis", "security", "workflow"]
qwen_skill: review-phase-plan
---

```text
Key points

- PRE-implementation review. No code exists for this phase yet; make the plan
  safe and bounded to implement.

- Read the phase plan in `provright-dev-docs/planning/phase-NNN-<slug>.md`,
  its concept owners, decision-register entries, and every product file,
  symbol, test, command or path it references.

- Review the plan against the actual `provright` repository state. Never trust
  the plan's description of a source file without reading the file.

- Verify required outcomes and write every gap INTO the plan as an appended
  `## Pre-Implementation Gap Analysis` section. Do not edit product source.

- Check necessity first: confirm the plan fills a real gap instead of
  duplicating existing release, verifier, parser, workflow or test helpers.

- Security review is mandatory for steps touching paths, archives, parsing,
  subprocesses, secrets, trust roots, signatures, release reproducibility,
  SBOM/provenance, workflows or external input.

- Check reachability and consumers: every new flag, field, file, output or
  test must have a real producer, consumer and integration test in a named
  step. Reject deferral chains with no concrete wiring step.

- Balance step workload. Split an overloaded step into smaller independently
  verifiable steps with their own planned tests, success criteria and evidence.

- Keep the gate binary stdlib-only Go and keep release work local unless
  publication is separately approved. Never require secrets in PR jobs or
  update consumer lock files before publication and offline verification.

- Do not invent scope. Collect every question needing an owner choice in one
  `### Owner Decisions` list before changing the plan.

- Classify gaps: 🔴 Critical, 🟡 Major, 🔵 Minor. Security or fail-open defects
  are 🔴 Critical.

Review passes
─────────────

1. Ingest and source verification
   - Read the frontmatter, status, required plan sections, all steps, tests,
     evidence commands, risks, docs impact and completion checklist.
   - Read every referenced file and symbol in `provright` and the planning
     corpus; check exact paths, signatures, flags, schemas and values.
   - Verify planned commands exist or are explicitly created by a step.

2. Necessity and architecture
   - Does the plan duplicate an existing capability or helper? Survey the
     subsystem independently before accepting its problem statement.
   - Does it respect package boundaries: `cmd/provright`, `cmd/releasebundle`,
     `internal/`, `plugin/`, `corpus/` and `docs/`?
   - Does it preserve old release artifacts, receipts and consumer locks unless
     a separate approved migration changes them?

3. Contracts, data flow and reachability
   - Trace each new flag, field, schema value, file name, report status,
     digest, signature or provenance field from producer to consumer.
   - Check deterministic ordering, fail-closed validation, strict JSON/TAR
     rules, size bounds and no map-iteration dependence.
   - Verify every runtime behavior has a production call site and a planned
     integration or fixture test, not only a unit helper.

4. Security and trust boundaries
   - Check path traversal and symlink handling, safe archive extraction,
     duplicate JSON keys, unknown fields, trailing data, bounds and resource
     cleanup.
   - Check digests, manifest/SBOM/provenance bindings, trust-root validation,
     identity/issuer matching, revocation, key rotation, secret handling and
     offline/no-network verification.
   - Check release workflow permissions, protected environments, tag-only
     signing/publishing, checkout credential handling and toolchain pinning.
   - Require hostile-input tests for every security-relevant step.

5. Tests, evidence and compatibility
   - Planned tests must come before implementation and fail for the intended
     reason when behavior is absent.
   - Include positive, negative, tamper, edge and fresh-environment cases where
     relevant; reject test names without a concrete assertion.
   - Confirm evidence commands and expected results are runnable in the
     repository, and map each acceptance criterion to evidence.
   - Verify old-format and legacy-release behavior is explicit when schemas or
     verifiers change.

6. Workload and step quality
   - Each step has files/symbols, planned tests, implementation notes, success
     criteria and an evidence command.
   - Split overloaded steps; keep the first end-to-end production path small.
   - Flag steps that hide multiple independent outcomes in one criterion or
     depend on unspecified decisions later.

7. Consistency and decision gates
   - Check terminology, schema versions, filenames and pins against owning
     concepts and the decision register.
   - Put every unresolved owner choice in one `### Owner Decisions` list with
     options and impact.
   - Check documentation/product-doc constraints: no phase numbers or decision
     IDs in product docs, and links must resolve.

Writing results
───────────────

Append to the plan:

```markdown
## Pre-Implementation Gap Analysis (YYYY-MM-DD)

### Summary

| ID | Severity | Location | Gap | Status |
| --- | --- | --- | --- | --- |
| `GAP-001` | 🔴 Critical | ... | ... | Open |

### GAP-001 — <title> (<severity>)

- **Location:** exact file, step or symbol.
- **Finding:** concrete gap and evidence.
- **Impact:** what can fail or become ambiguous if implemented as written.
- **Remediation:** agreed or required plan edit, test and evidence.
- **Status:** Open / Resolved.

### Owner Decisions

- <question, options and impact>

### In-Place Fixes

- <trivial typo/path/clarifying fixes made directly, if any>
```

Bump the plan's `version` field. If any 🔴/🟡 gap or owner decision remains,
keep `status: draft` or `blocked` with a clear Status line. Only set
`status: ready` when the review completes with no open blocking gap. Update
`PHASE_REGISTRY.md` in the same change.

Do / Don't
──────────

- ✅ Read the plan and every referenced source file.
- ✅ Verify necessity independently before reviewing details.
- ✅ Trace every new behavior to a real producer, consumer and test.
- ✅ Apply the security checklist to paths, archives, parsing and trust/release
  decisions.
- ✅ Write all gaps and owner decisions into the plan.
- ✅ Split overloaded steps and check planned test quality.
- ✅ Re-run any cited existing tests or commands when practical and record
  observed results.
- ❌ Edit product source or tests while reviewing a plan.
- ❌ Accept a claim about unread source or a future step as verified.
- ❌ Invent features, scope or decisions not grounded in the request/concepts.
- ❌ Report gaps only in chat.
- ❌ Mark a plan ready with an open Critical/Major gap or owner decision.
```

## See also

- `plan` skill for creating phase plans
- `remediate-plan-gaps` skill for closing plan gaps
- `next-steps` skill for implementation
- `review-code` skill for code-quality review
- `review-plan-code` skill for post-implementation review
- `commit` skill for commit discipline
