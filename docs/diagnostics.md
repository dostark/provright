# Diagnostics and remediation hints

This page is the authoritative reference for the stable remediation hints that
`provright` appends to failed checks and invalid profiles. It complements the
[README.md](../README.md) command and contract reference and the
[getting started guide](getting-started.md).

## Output contract

`provright` prints one problem line per problem on stdout. The problem-line
report is shared by failed `check` and `digest` runs. Existing check prefixes
and location fields are preserved, and each supported check appends a static
remediation hint to the message portion on the same line:

- located: `<check>: <file>:<line>: <message>; hint: <text>`
- file-only: `<check>: <file>: <message>; hint: <text>`
- no-location: `<check>: <message>; hint: <text>`

The `; hint: <text>` suffix is additive: the message before the suffix is
unchanged, the suffix stays on the same line, and it appears once per problem.
Missing file or line values never add empty separators or placeholders. A
check ID outside the closed hint table keeps its existing line and gains no
suffix.

Exit codes and output routing are unchanged:

- Exit `0`: every selected check passed. `provright check` prints
  `provright ok: <dafny-folder>` on stdout and nothing on stderr; a successful
  `digest` prints its JSON lock object on stdout.
- Exit `1`: a check failed or a runtime error occurred. Failed checks print
  one problem line per problem on stdout and the summary
  `provright: the formal component breaks the rules above` on stderr. Runtime
  errors print `provright: <message>` on stderr with no hint suffix; the
  missing `-go-module-name` error for a refining module keeps its exact
  message and exit `1`.
- Exit `2`: a usage or configuration error occurred. Errors print a
  `provright: usage: ...` message on stderr, write nothing to stdout, and exit
  `2`. Profile read and strict profile decode errors append the hints in
  [Profile and configuration errors](#profile-and-configuration-errors).
  Generic usage errors (no command, missing `-plugin`, unknown flag, wrong
  subcommand, non-positive `-resource-limit`, or extra `version` arguments)
  keep their existing message without a hint.

A wrong expected Dafny version is reported by the `version` check on stdout
with exit `1` and the `version` hint; it is not a profile or usage error.

## Check hints

Each check belongs to the profile shown and appends the listed hint text to
its problem line:

| Check | Profile | Meaning | Hint |
| --- | --- | --- | --- |
| `structure` | `core-soundness` | Modules or compiled operations do not match the component convention. | `follow the component convention: a dafny folder with one model module, one abstract contracts module, and at most one refining module that refines the contract, each named after the component and alone in its file; keep compiled methods in the contract and its refinement and compiled functions total` |
| `witness` | `core-soundness` | A method `requires` clause does not match its `<Method>Pre` predicate call, or the `<Method>Witness` lemma is missing or malformed. | `declare <Method>Pre and <Method>Witness in the abstract module and call <Method>Pre with all method inputs in order in the requires clause` |
| `verify` | `core-soundness` | `dafny verify` exits non-zero, including on warnings when `warn_contradictory` is enabled. | `fix the reported Dafny verification errors or remove the contradictory assumption` |
| `witness-proof` | `core-soundness` | A witness lemma has no `Passed` row in the verification report. | `give the witness lemma a proved body so its verification row is Passed` |
| `audit` | `core-soundness` | `dafny audit` exits non-zero or reports a finding with no matching approval, including every error-severity finding. | `fix or remove the finding; only a non-error finding with a declaration can be approved, with a reasoned approval entry` |
| `approval` | `core-soundness` | An approval entry has no reason, names a model or abstract declaration, or matches no finding. | `remove the unmatched approval or fix its file, declaration, kind, or reason; model and abstract declarations take no approval` |
| `version` | `core-soundness` | The selected `dafny` binary reports a version other than the expected version. | `pass the pinned Dafny binary with -dafny or install the expected version` |
| `lock` | `lock-canonicalization` | The canonical token digest of a locked model or contracts file differs from the lock file. | `run provright digest with the pinned -plugin and -dafny, review the contract change, and update the lock file` |
| `allow` | `subset-pure` | A declaration uses a construct outside the allowed Dafny subset. | `rewrite the declaration with only the allowed Dafny subset keywords, types, attributes, and forms` |
| `folder` | `subset-pure` | A component or `dafny` folder is not plain, or `dafny` holds an entry that is not a regular `.dfy` file. | `keep the component and dafny folders plain and place only regular .dfy files in dafny` |
| `include` | `subset-pure` | An include leaves the `dafny` folder, the model copy includes a file, or the abstract module includes something other than the model copy. | `keep includes inside the dafny folder; the model copy includes nothing and the abstract module includes only the model copy` |
| `import` | `subset-pure` | The model module imports something, or the abstract module imports a module other than the model. | `remove the import; the abstract module may import only the model` |
| `token` | `subset-pure` | The component uses `expect` or `print`, or declares a method named `Main`. | `remove expect, print, or a method named Main from the component` |
| `abstract-body` | `subset-pure` | A non-method declaration in the abstract module has no body or value. | `give non-method declarations in the abstract module a body or value` |
| `generated` | `codegen-go` | The committed Go tree differs from a fresh translation, or contains stray or non-regular files. | `regenerate the committed Go tree with the pinned Dafny translation and remove stray or non-regular files` |

`<Method>` is literal documentation notation; the hint text is static and is
not substituted at runtime.

## Profile and configuration errors

`-profile` loads a strict `GateProfile` JSON file. Profile errors keep the
`provright: usage: ...` stderr prefix, empty stdout, and exit `2`, and append
the matching hint to the existing diagnostic as `; hint: <text>`:

- If the `-profile` file cannot be read (for example, it is missing or
  unreadable), the error uses the read hint
  `pass a readable strict GateProfile JSON file with -profile, or omit -profile to use the built-in defaults`.
- If strict `GateProfile` decoding or validation fails (malformed JSON,
  duplicate keys, trailing data, missing or null required fields, unknown
  fields, invalid values, unknown profiles, or contradictory combinations such
  as `codegen-go` with `target_backend: none`), the error uses the decode hint
  `fix the strict GateProfile JSON; the schema_version 1 fields are documented in README.md`.

A wrong expected Dafny version and a missing `-go-module-name` are runtime
check outcomes described under [Output contract](#output-contract), not
profile errors.

## Related documentation

- [README.md](../README.md) — commands, flags, exit codes, and the checks and
  profiles reference.
- [Checks and profiles](../README.md#checks-and-profiles) — check meanings and
  profile membership.
- [Getting started](getting-started.md) — pinned prerequisites and first-run
  routes.
- [Common fixes](getting-started.md#common-fixes) — task-oriented fixes for
  common onboarding failures.
