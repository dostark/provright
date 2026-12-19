---
name: commit
agent: general
tools:
  - read_file
  - run_command
  - git_status
  - git_commit
scope: dev
title: "Provright Commit"
description: "Create disciplined commits for Provright with validation and message hygiene."
short_summary: "Create disciplined commits for Provright with validation and message hygiene."
version: "0.1.0"
topics: ["provright", "commit", "workflow"]
qwen_skill: commit
---

```text
Key points

- Review `git status`, `git diff --cached` and `git diff` before committing.

- Split unrelated changes into separate logical commits.

- Stage a batch completely before validation.

- Run the relevant Go gates before proposing the command.

- Do not push, merge, open a pull request or change branch protection.

- Work on a feature branch cut from `main`.

- Keep generated artifacts, release archives and local build output out of the
  repository.

Message shape
─────────────

```text
<type>(<scope>): <summary>

what:
- <what this commit is about>
- <more detail when useful>
rationale: <why>
tests: <commands and results>
who: <real agent and model identity>
impact: <component>: <detail>
```

Rules

- Use one of the conventional types: `feat`, `fix`, `chore`, `docs`, `test`,
  `refactor`, `perf`, `build` or `ci`.
- Keep the subject short and imperative.
- Include `what`, `rationale`, `tests`, `who` and `impact`.
- Split distinct concerns into separate commits.
- Name a real component in `impact`: a package, `cmd/provright`,
  `cmd/provright-corpus`, `cmd/releasebundle`, `plugin/`, `corpus/`, `README.md`
  or `.agents/`.
- Do not include secrets, machine-specific paths or unreviewed customer data.
- A commit over three files needs at least two `- ` bullets in `what:`.

Validation before commit
────────────────────────

- Focused test for the touched package: `go test ./path/to/package -count=1`.
- Repository-wide test: `go test ./... -count=1`.
- Vet: `go vet ./...`.
- Build: `go build ./...`.
- Release verification when release assets changed:
  `go run ./cmd/releasebundle -verify <release-dir>`.
- Documentation link check when documentation changed.

Workflow
────────

1. `git status --short --branch`
2. `git diff`
3. Stage one logical batch.
4. Run the focused test and the repository gate.
5. Review the staged diff.
6. Commit with the message shape above.
7. Review the resulting commit.

Do / Don't
──────────

- ✅ Keep one concern per commit.
- ✅ Validate before the commit, not after.
- ✅ Ground `impact:` in a real component named by `what:`.
- ✅ Cite the exact commands and observed results.
- ❌ Bundle unrelated work.
- ❌ Push, merge or open a pull request.
- ❌ Commit release archives or generated output.
- ❌ Invent a model or agent identity.
- ❌ Claim a test passed without running it.
```

## See also

- `next-steps` skill for step execution
- `doc` skill for documentation changes
