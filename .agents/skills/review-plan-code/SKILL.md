---
name: review-plan-code
agent: general
tools:
  - read_file
  - search_files
  - run_command
  - patch_file
scope: dev
title: "Review Provright Implementation Against a Plan"
description: "Post-implementation review of a Provright phase plan against the actual code, tests, workflows and documentation."
short_summary: "Compare implemented Provright code and evidence against the phase plan, find gaps, and record numbered remediation steps in the plan."
version: "0.1.0"
topics: ["provright", "planning", "review", "gap-analysis", "security", "workflow"]
qwen_skill: review-plan-code
---

```text
Key points

- POST-implementation review: verify what was built against what the phase plan
  promised and against the required product outcomes.

- Read the plan in `provright-dev-docs/planning/phase-NNN-<slug>.md` and every
  source file, test, workflow and documentation file it references.

- Read the actual product repository state on the implementation branch. Do
  not trust completed check marks, planned test names or evidence lines as
  proof that behavior exists or passes.

- Derive the required outcomes independently from the phase problem statement,
  acceptance criteria, concept documents and decision register. Verify each
  outcome with production code and an adversarial or negative case.

- Run planned tests and repository gates. Record exact commands and observed
  results, including failures, skips and cases you could not run.

- Delegate generic code-quality, style and test-weakness analysis to the
  `review-code` skill; do not duplicate its checklist.

- Write findings INTO the plan as a `## Post-Implementation Review Findings`
  section and append numbered remediation steps. Do not edit product source.

- Classify findings: 🔴 Critical, 🟡 Major, 🔵 Minor. Fail-open security,
  integrity or trust-boundary behavior is 🔴 Critical.

- Do not publish, tag, merge, push or update consumer locks. Publication is
  separately approved; remediation happens locally first.

Review workflow
───────────────

1. Ingest
   - Read the plan frontmatter, status, steps, completion checklist, acceptance
     criteria, tests/evidence and docs/release impact.
   - Read relevant concept docs and decision-register entries.
   - Read the implementation diff and every referenced source/test/workflow/doc
     file in full context, not only the diff.

2. Outcome verification
   - Check every completed step and criterion against real code and tests.
   - Re-run planned evidence commands when practical; verify a claimed test
     file exists and asserts the stated behavior.
   - Independently derive key outcomes from the problem statement and add rows
     to a falsification table where the plan missed an adversarial case.
   - Reject a documented limitation, deferral or future step that leaves a
     required outcome unmet.
   - Check old release compatibility, deterministic output, error paths,
     cancellation/cleanup and fresh-environment behavior where relevant.

3. Contracts, reachability and semantics
   - Trace each new flag, field, file name, digest, report status, signature,
     trust-root rule, SBOM/provenance field and docs claim from producer to
     consumer.
   - Verify values and failure behavior, not merely field presence: digests
     match actual artifacts, trust roots fail closed, manifest binds all
     required artifacts, provenance builder/source/output values are accurate,
     reproducibility claims reflect actual verification and old assets remain
     readable.
   - Check workflow producer/consumer wiring: job permissions, needs chains,
     protected environments, tag-only sign/publish, no secrets in untrusted
     jobs, no mutable unpinned dependencies.

4. Security and trust-boundary review
   - Invoke the `review-code` security checks for paths, symlinks, archive
     extraction, strict JSON/TAR parsing, size bounds, subprocesses, secrets,
     trust roots, signatures, provenance, SBOM and release workflows.
   - Confirm hostile-input tests cover the security controls that changed.
   - Check release tooling remains local-only and offline verification never
     requires network access; gate binary remains stdlib-only Go.

5. Tests, docs and release evidence
   - Verify each planned test exists, runs with `-count=1`, and exercises the
     intended path and negative cases.
   - Check tests did not weaken assertions, duplicate old-plan statuses or pin
     stale fixture paths.
   - Verify `README.md`, `docs/dependencies.md`, release notes and concept or
     decision records match shipped contracts; check local Markdown links.
   - Check reproducibility, release asset verification, release notes,
     workflow isolation and consumer compatibility claims.
   - Run relevant gates where practical: focused tests, `gofmt -l .`,
     `go vet ./...`, `go build ./...`, `go test ./... -count=1`, release
     `go run ./cmd/releasebundle -verify <release-dir>` and link checks.

6. Record findings and remediation steps
   - Append to the phase plan:

```markdown
## Post-Implementation Review Findings (YYYY-MM-DD)

### Summary

| ID | Severity | Location | Finding | Status |
| --- | --- | --- | --- | --- |
| `REV-001` | 🔴 Critical | ... | ... | Open |

### REV-001 — <title> (<severity>)

- **Location:** exact path and symbol.
- **Finding and evidence:** concrete failure mode or reproduction.
- **Impact:** violated criterion or security/integrity consequence.
- **Remediation step:** step number or planned step reference.

### Remediation steps

#### Step N — <goal>

- **Files and symbols:** ...
- **Planned tests:** ...
- **Implementation notes:** ...
- **Success criteria:** ...
- **Evidence command:** ...
```

   - Number new remediation steps after the last existing step; do not renumber
     existing steps. Give each step the full Provright step contract and link
     it to the gap IDs it closes.
   - Keep remediation scope bounded to closing findings; do not add unrelated
     features, decisions or polish.
   - Update the top Status line, completion checklist (uncheck affected items),
     and `PHASE_REGISTRY.md` next action.
   - If any Critical/Major finding or required criterion is open, keep status
     `in_progress` (or `blocked` for a named decision/dependency) and say
     remediation is required. Set `completed` and remove the registry row only
     when every step, test, gate and required doc is verified with no open
     finding.
   - Bump the plan `version` field for the review edit.
   - Commit only the planning repository change separately from product code;
     do not push, merge or publish.
```

Do / Don't
──────────

- ✅ Read source and run tests; verify every done claim.
- ✅ Derive outcomes independently and use adversarial cases.
- ✅ Trace flags, fields, schemas and reports to real consumers.
- ✅ Delegate generic code quality review to `review-code`.
- ✅ Record all findings and bounded remediation steps in the plan.
- ✅ Keep old artifacts, compatibility and publication gates honest.
- ❌ Edit source code or tests while reviewing the plan against code.
- ❌ Accept a passing name, status check or markdown claim as evidence.
- ❌ Report findings only in chat or leave remediation steps underspecified.
- ❌ Mark a phase complete with open Critical/Major findings or skipped gates.
- ❌ Hide scope growth, decisions or test weakening in remediation steps.
```

## See also

- `review-code` skill for generic code-quality and security review
- `review-phase-plan` skill for pre-implementation plan review
- `remediate-plan-gaps` skill for closing plan gaps
- `remediate-code-gaps` skill for implementing remediation steps
- `next-steps` skill for step execution
- `commit` skill for commit discipline
- `doc` skill for documentation changes
