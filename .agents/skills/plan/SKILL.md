---
name: plan
agent: general
tools:
  - read_file
  - write_file
  - patch_file
  - run_command
scope: dev
title: "Plan a Provright Phase"
description: "Create a phase plan from the Provright concept set and planning guideline."
short_summary: "Create a phase plan from the Provright concept set and planning guideline."
version: "0.1.0"
topics: ["provright", "planning", "workflow"]
qwen_skill: plan
---

```text
Key points

- Entry point for every new Provright phase or feature.

- The phase plan lives in the sibling development corpus:
  `provright-dev-docs/planning/phase-NNN-<slug>.md`.

- The product repository holds code, gates and fixtures. Do not draft a plan
  inside `provright`.

- Read `provright-dev-docs/planning/README.md` and
  `provright-dev-docs/planning/PHASE_REGISTRY.md` before drafting.

- Use TDD-first planning: name planned tests before implementation.

- Keep steps independently verifiable. Split a step if it needs more than one
  acceptance check.

- Ground each step in the current repository state and owning concept
  document.

- Name the exact profile, check, schema, CLI command or path that the step
  changes.

- Include security-relevant cases when the step touches paths, archives,
  subprocesses, parsing, trust decisions or release integrity.

- Do not put phase numbers or decision IDs into product documentation.

Phase plan structure
────────────────────

Use the section order from `provright-dev-docs/planning/README.md`:

1. Goal and scope
2. Authority
3. Current state
4. Design and decisions
5. Work breakdown and step plan
6. Tests and evidence
7. Risks and mitigations
8. Documentation and release impact
9. Open questions and decision gates
10. Completion checklist

Each step must state:

- files and symbols to change,
- planned tests before behavior changes,
- implementation notes,
- success criteria,
- evidence command,
- docs or release impact when relevant.

Workflow
────────

1. Allocate the next unused three-digit phase number in the registry.
2. Read the relevant concept documents and decision-register entries.
3. Inspect the current `provright` repository state for the affected symbols.
4. Draft the plan in `provright-dev-docs/planning/phase-NNN-<slug>.md`.
5. Add one row to the open-phase registry with honest status and dependencies.
6. Check every relative Markdown link in the new plan.
7. Do not mark the plan ready until review passes.

Do / Don't
──────────

- ✅ Make the scope explicit and bounded.
- ✅ State out-of-scope work and deferral boundaries.
- ✅ Separate proposed decisions from accepted ones.
- ✅ Name the concept documents and decision-register entries.
- ✅ Keep planned tests testable at the system level, not only inside one
  function.
- ❌ Invent a feature not grounded in the concept set.
- ❌ Draft the plan inside the product repository.
- ❌ Create an unnumbered or ambiguous phase document.
- ❌ Leave a step without evidence.
- ❌ Hide an unresolved decision inside implementation notes.
```

## See also

- `next-steps` skill for step-by-step execution
- `commit` skill for commit discipline
- `doc` skill for reader-facing changes
