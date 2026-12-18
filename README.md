# dafnygate

`dafnygate` is a standalone, reusable Dafny verification gate and escape corpus.
It is licensed under the Apache License 2.0 (`LICENSE`) and uses the Go module path
`github.com/dostark/dafnygate` with Go 1.27.5 and no external Go module dependencies.

The repository is checked out at `~/git/dafnygate` and the phase branch is `feat/phase-280`.

## Layout

- `cmd/dafnygate/` — reference gate command line entry point.
- `cmd/dafnygate-corpus/` — black-box conformance runner entry point.
- `cmd/releasebundle/` — deterministic release bundler entry point.
- `internal/profiles/` — closed profile and check identifier contracts.
- `internal/corpus/` — portable corpus manifest schema and decoders.
- `internal/facts/` — fact schema package skeleton.
- `internal/gate/` — extracted gate rule engine and Dafny runner baseline.
- `plugin/` — .NET 8 `FormalGateFacts` fact extractor plugin source.

## Build and test

```bash
go mod tidy -diff
go test ./...
```

Build the fact extractor plugin against the pinned Dafny 4.11.0 installation:

```bash
dotnet build plugin/FormalGateFacts.csproj -c Release \
  -p:DafnyHome="$HOME/.local/dafny/current" -o .build/formalgate-plugin
```

## Reference gate and contradictory assumptions

The reference gate passes `--warn-contradictory-assumptions` to `dafny verify` only when its
warning mode is enabled, and never passes `--allow-warnings`. When enabled, warnings make
verification fail, so the 119th corpus case `model_contradictory_lemma` rejects with the
`verify` check while the 118 migrated cases retain their exact expected checks. Three migrated
cases (`assume_in_witness`, `extra_method`, and `rv_pre_wrong_arg_escape`) gain `verify` from
the warning mode, as recorded in `MIGRATION.md`.

The corpus recordings are regenerated against pinned Dafny 4.11.0. Live tests read
`DAFNYGATE_DAFNY` for the Dafny binary, `DAFNYGATE_PLUGIN` for the built
`FormalGateFacts.dll`, and `DAFNYGATE_UPDATE=1` to rewrite recordings and tree fixtures.

## Black-box conformance runner

`dafnygate-corpus` validates an external gate command against the portable corpus without a
shell interpreter:

```bash
go run ./cmd/dafnygate-corpus \
  --corpus corpus \
  --profiles core-soundness,lock-canonicalization,subset-pure,codegen-go \
  --gate-cmd ./gate \
  --gate-arg check \
  --gate-arg -lock --gate-arg '{lock}' \
  --gate-arg -approved --gate-arg '{approved}' \
  --gate-arg '{dafny_dir}'
```

Flags are `--corpus <dir-or-.tar.gz>` (required), `--profiles <csv>` (default all four, must be
a non-empty duplicate-free profile subset), `--gate-cmd <path>` (required), repeatable
`--gate-arg <template>`, `--parallel <n>` (default 1, must be positive), `--json`, and
`--skip-live`. A case is selected when every profile in its manifest is selected; `--skip-live`
additionally skips cases with `requires_live: true`.

Only exact placeholders `{dafny_dir}`, `{lock}`, `{approved}`, and `{component}` are replaced,
inside each `--gate-arg` element; any other `{\w+}` placeholder is a usage error. Each argument
stays one argv element even when it contains spaces, and arguments are never evaluated by a
shell. Placeholder paths are absolute and the working directory is the materialized component
root; `{component}` is the base component name.

Each selected case is materialized in its own temporary directory, executed, and removed on
success or failure. Exit status `0` matches `expected: allow`; non-zero matches
`expected: reject`. A start error or signal records `observed_exit: -1` with an error. Exit codes
are `0` when all selected cases pass, `1` on any mismatch or run error, and `2` on
usage/config/load errors. Human output prints mismatch lines only. `--json` prints:

```json
{"total":1,"passed":1,"failed":0,"results":[{"id":"clean","profiles":["core-soundness"],"attack_class":"valid_baseline_control","expected":"allow","observed_exit":0,"passed":true,"error":null}]}
```

Results are sorted by case ID and `error` is `null` or a string.

## Corpus

The portable corpus lives under `corpus/` and contains no version-specific recordings:

```text
corpus/
├── MIGRATION.md
├── base/runlifecycle/
│   ├── dafny/runlifecycle.dfy
│   ├── dafny/runlifecycle_contracts.dfy
│   └── lock.json
└── cases/<case-id>/
    ├── case.json
    ├── lock.json
    ├── approved.json          # optional; materialization defaults to []
    ├── dafny/                 # optional regular overlay files
    └── tree/                  # optional generated Go tree fixture
```

The source checkout includes `corpus/go.mod` as a Go module boundary so fixture `.go` trees are
not scanned by the repository's `go test ./...`; release corpus archives contain only `base/`,
`cases/`, and `MIGRATION.md`. Dafny-version-specific snapshots (`facts.json`, `verify.csv`,
`audit.txt`) live under `recordings/dafny-4.11.0/<case-id>/` and never inside `corpus/`.

`case.json` uses the strict `CaseManifest` schema: `schema_version: 1`, an ID matching the
case folder, a non-blank description/attack class, a base fixture, a non-empty unique profile
set, a closed `allow`/`reject` verdict, sorted unique `expected_checks` (empty iff allow), and
derived `requires_live` (`expected_checks` intersects `version`, `verify`, `generated`). An
optional `symlink` declares a safe single `.dfy` name and clean relative target created only
during materialization.

Every case carries `lock.json`; `approved.json` is optional. `MIGRATION.md` records the 1:1
mapping of all 118 original cases with original `want`, verdict, exact expected checks,
profiles, attack class, lock source, and notes. Base-model overlays were rebased onto the
hardened base (`Init`, `Next`, and `CancelledNeverDone` are ghost; `CancelledNeverDone` proves
absorbing cancellation). `lock_source: base` applies to `weaker_ensures`,
`string_literal_change`, and `comment_layout_change`, whose materialized lock is the base
fixture. Every other case uses `lock_source: case` and removes `lock` after matching the
materialized model/contracts canonical token digests.

| CheckID | Profile |
| --- | --- |
| `structure`, `witness`, `verify`, `witness-proof`, `audit`, `approval`, `version` | `core-soundness` |
| `lock` | `lock-canonicalization` |
| `allow`, `folder`, `include`, `import`, `token`, `abstract-body` | `subset-pure` |
| `generated` | `codegen-go` |

`ValidateCorpus` enforces the exact layout, strict decoders, closed enums, profile/check
consistency, safe lock/approval shapes, MIGRATION table agreement, and absence of stray
recordings or non-regular entries.

`LoadCorpus` accepts a plain directory or a `.tar.gz` archive whose root contains `base/`,
`cases/`, and `MIGRATION.md`. Archives are read through gzip/tar without shells, reject
absolute/empty/`..`/duplicate entries, symlinks, hard links, devices, FIFOs, and other
non-regular entries, enforce limits of 4096 files, 64 MiB per entry, and 256 MiB total, and
extract through `os.OpenRoot` into a fresh temporary directory removed by its cleanup function.
Directory inputs are validated in place with a no-op cleanup.

`MaterializeCase` creates `<temp>/<base>/dafny` from the base plus optional case overlay, copies
optional `tree/` beside `dafny/`, writes `<temp>/<base>.lock.json` and
`<temp>/<base>.approved.json` (default `[]`), and creates a declared `symlink` only inside the
materialized `dafny/` folder after validating its name and clean relative target. Non-regular
entries are rejected, files use `0644` and directories `0755`, and cleanup removes the temporary
root on success or failure. `requires_live` is corpus metadata, not a filesystem marker; runners
use it to skip version-dependent cases when live execution is disabled. Run the corpus tests
with:

```bash
go test ./internal/corpus ./internal/gate
```
