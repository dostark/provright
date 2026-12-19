---
name: doc
agent: general
tools:
  - read_file
  - write_file
  - patch_file
  - run_command
scope: dev
title: "Document Provright Work"
description: "Update Provright reader-facing documentation with evidence and link hygiene."
short_summary: "Update Provright reader-facing documentation with evidence and link hygiene."
version: "0.1.0"
topics: ["provright", "documentation", "workflow"]
qwen_skill: doc
---

```text
Key points

- Write for the reader: what the command does, what fails, what they should do
  next.

- The shipped facts live in `README.md`; add a focused `docs/` file only when
  one topic grows beyond the README.

- Package contracts live in Go doc comments.

- Planning decisions and phase history live in the sibling
  `provright-dev-docs` repository, not in product docs.

- Product docs must not name development phases, decision IDs or the parent
  planning tree.

- A reader-facing change to a command, flag, output format, asset name or
  security behavior updates its documentation in the same commit.

- Every documented command must be runnable. Do not name a flag, path or
  command that does not exist.

- Check every Markdown link. Broken links are a failure.

Doc targets
───────────

| Topic | Target |
| --- | --- |
| Quick start, install, exit codes, output | `README.md` |
| Release assets and verification | `README.md` |
| Profiles and checks | `README.md` |
| Corpus and conformance runner | `README.md` |
| Package API contract | Go doc comments |
| Detailed guide for one subsystem | a focused `docs/<topic>.md` |
| Development plan and concept history | sibling `provright-dev-docs` |

Workflow
────────

1. Identify the reader and the question they need answered.
2. Update the owning document, not every document.
3. Check the source before documenting a behavior.
4. Run the command or fixture that proves the promise.
5. Add or update the relevant test when behavior changed.
6. Check every relative link and fenced-code block.
7. Run `go test ./... -count=1` and `go vet ./...` before the commit.

Quality checklist
─────────────────

- [ ] Purpose stated in the first paragraph.
- [ ] Exact paths and commands.
- [ ] Observable promise backed by an executed command or test.
- [ ] Edge cases and failure behavior covered.
- [ ] No secrets or machine-specific paths.
- [ ] No phase numbers or decision IDs in product docs.
- [ ] No generated artifacts committed.
- [ ] Links and headings valid.
```

## See also

- `next-steps` skill for implementation loop
- `commit` skill for commit discipline
