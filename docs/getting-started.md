# Getting started

This guide (`docs/getting-started.md`) takes you from a fresh machine to one
successful `provright check` without reading source code. It covers both
first-run routes: using the published release archives and checking the
source-checkout sample. It complements the [README.md](../README.md) and the
[examples/onboarding/README.md](../examples/onboarding/README.md) sample.

## Contents

- [Prerequisites](#prerequisites)
- [Route 1: release download](#route-1-release-download)
- [Route 2: source-checkout sample](#route-2-source-checkout-sample)
- [Sample layout and rules](#sample-layout-and-rules)
- [Regenerate the lock](#regenerate-the-lock)
- [Regenerate the Go tree](#regenerate-the-go-tree)
- [Common fixes](#common-fixes)
- [Exit codes and output](#exit-codes-and-output)

## Prerequisites

Both routes use the pinned Dafny `4.11.0` binary and .NET runtime `8.0.21`
for the fact extractor plugin. The source-checkout route also uses Go
`1.27.5`, .NET SDK `8.0.415` to build the plugin, and `goimports@v0.53.0` for
Dafny's Go translation during `codegen-go` checks. The versions are pinned in
[README.md](../README.md#build-and-test) and
[docs/dependencies.md](dependencies.md).

Install `goimports@v0.53.0` with Go, add `"$(go env GOPATH)/bin"` to `PATH`,
and verify it resolves:

```bash
go install golang.org/x/tools/cmd/goimports@v0.53.0
export PATH="$(go env GOPATH)/bin:$PATH"
command -v goimports
```

The commands in this guide expect the pinned Dafny binary at
`$HOME/.local/dafny/current/dafny`. For the source-checkout route, build the
plugin against the pinned Dafny installation from the repository root:

```bash
dotnet build plugin/FormalGateFacts.csproj -c Release \
  -p:DafnyHome="$HOME/.local/dafny/current" -o .build/provright-plugin
```

The output is `.build/provright-plugin/FormalGateFacts.dll`. The published
release hosts are `linux/amd64`, `linux/arm64`, `darwin/amd64`, and
`darwin/arm64`; Windows is not a published release host (see
[README.md](../README.md#release-bundles)).

The gate runs Dafny with its working directory set to the component's `dafny`
folder. Because of that, every `-plugin` and `-dafny` path in these commands
must be absolute (or use `$PWD` or `$HOME` to resolve to an absolute path); a
repository-relative `-plugin` value would resolve under the component's `dafny`
folder instead of the repository root.

## Route 1: release download

Download these published assets from
<https://github.com/dostark/provright/releases>:

- `provright-<version>-<os>-<arch>.tar.gz` — extracts `provright` and
  `provright-corpus`.
- `provright-plugin-<version>-dafny4.11.0.tar.gz` — extracts
  `FormalGateFacts.dll`.
- `provright-corpus-<version>.tar.gz` — contains `base/runlifecycle/dafny` and
  `base/runlifecycle/lock.json`.

Extract all three archives into one new directory, then copy the archived base
model into a plain component folder `runlifecycle/dafny` and keep its lock
outside the component as `runlifecycle.lock.json`:

```bash
mkdir provright-download && cd provright-download
tar -xzf /path/to/provright-release.tar.gz
tar -xzf /path/to/plugin-release.tar.gz
tar -xzf /path/to/corpus-release.tar.gz
mkdir -p runlifecycle
cp -R base/runlifecycle/dafny runlifecycle/dafny
cp base/runlifecycle/lock.json runlifecycle.lock.json
```

Replace each `/path/to/...` placeholder below with the absolute path of the
extracted file or folder (for example `$PWD/FormalGateFacts.dll`,
`$PWD/runlifecycle.lock.json`, and `$PWD/runlifecycle/dafny`). Run the check
from the extracted release directory:

```bash
./provright check \
  -plugin "/path/to/FormalGateFacts.dll" \
  -dafny "$HOME/.local/dafny/current/dafny" \
  -lock /path/to/runlifecycle.lock.json \
  /path/to/runlifecycle/dafny
```

Omit `-profile`: the default selects all four profiles, and the base fixture
has no refining module, so this first check needs no Go translation,
`goimports`, or `-approved` file. The expected result is exit `0`, empty
standard error, and exactly:

```text
provright ok: /path/to/runlifecycle/dafny
```

This route uses the published release archives as shipped; it does not modify
them.

## Route 2: source-checkout sample

From the repository root, after installing the prerequisites and building the
plugin, run the checked-in onboarding sample:

```bash
go run ./cmd/provright check \
  -profile examples/onboarding/profile.json \
  -lock examples/onboarding/lock.json \
  -plugin "$PWD/.build/provright-plugin/FormalGateFacts.dll" \
  -dafny "$HOME/.local/dafny/current/dafny" \
  examples/onboarding/counter/dafny
```

The sample uses all four profiles, is audit-clean with zero findings, and has
no `approved.json`; run without `-approved`. The expected result is exit `0`,
empty standard error, and exactly:

```text
provright ok: examples/onboarding/counter/dafny
```

## Sample layout and rules

The checked-in sample lives under `examples/onboarding/`:

```text
examples/go.mod                         # nested module boundary only
examples/onboarding/README.md
examples/onboarding/profile.json
examples/onboarding/lock.json
examples/onboarding/counter/
  dafny/counter.dfy                     # module CounterModel
  dafny/counter_contracts.dfy           # abstract module CounterContracts
  dafny/counter_impl.dfy                # module CounterImpl refines CounterContracts
  CounterModel/CounterModel.go
  CounterImpl/CounterImpl.go
  counter-go.dtr
```

- [`examples/onboarding/profile.json`](../examples/onboarding/profile.json) —
  strict gate profile with `go_module_name`
  `example.com/provright/examples/counter` and all four profiles.
- [`examples/onboarding/lock.json`](../examples/onboarding/lock.json) —
  canonical digests for `counter.dfy` and `counter_contracts.dfy` only.
- [`examples/onboarding/counter/dafny/counter.dfy`](../examples/onboarding/counter/dafny/counter.dfy) —
  `CounterModel` declares `datatype State = Idle | Counting`.
- [`examples/onboarding/counter/dafny/counter_contracts.dfy`](../examples/onboarding/counter/dafny/counter_contracts.dfy) —
  abstract `CounterContracts` declares `AdvancePre(s)`, method `Advance(s)`
  with `requires AdvancePre(s)` and `ensures t.Counting?`, and body-bearing
  witness lemma `AdvanceWitness()` with `ensures AdvancePre(Idle)`.
- [`examples/onboarding/counter/dafny/counter_impl.dfy`](../examples/onboarding/counter/dafny/counter_impl.dfy) —
  `CounterImpl refines CounterContracts` implements `Advance` with
  `t := Counting;`.
- [`examples/onboarding/counter/CounterModel/CounterModel.go`](../examples/onboarding/counter/CounterModel/CounterModel.go),
  [`examples/onboarding/counter/CounterImpl/CounterImpl.go`](../examples/onboarding/counter/CounterImpl/CounterImpl.go),
  and
  [`examples/onboarding/counter/counter-go.dtr`](../examples/onboarding/counter/counter-go.dtr) —
  committed pinned Dafny Go translation.

Folder and module rules: the component folder name is the prefix (`counter`);
`dafny/` must be a plain folder holding only regular `.dfy` files; the profile
suffixes select one model module (`CounterModel` in `counter.dfy`), one
abstract contracts module (`CounterContracts` in `counter_contracts.dfy`),
and an optional refining module (`CounterImpl` in `counter_impl.dfy`). Every
contracted method needs its `AdvancePre` predicate and body-bearing
`AdvanceWitness` lemma proving the precondition.

Keep `profile.json`, `lock.json`, the sample README, and `examples/go.mod`
outside `counter/`. The gate reads every non-`dafny` file beside the component
as part of the committed generated tree, so configuration placed inside
`counter/` appears as stray generated files. `examples/go.mod` is a nested
module boundary only: it keeps the generated sample Go files out of the root
`go test ./...` scan. The generated tree imports the external Dafny Go runtime
and is not a buildable repository module. The profile `go_module_name`,
`counter-go.dtr`, and generated `CounterImpl/CounterImpl.go` import all use
`example.com/provright/examples/counter`.

## Regenerate the lock

Run from the repository root with the pinned plugin and Dafny binary. The lock
covers only the model and contracts files:

```bash
go run ./cmd/provright digest \
  -profile examples/onboarding/profile.json \
  -plugin "$PWD/.build/provright-plugin/FormalGateFacts.dll" \
  -dafny "$HOME/.local/dafny/current/dafny" \
  examples/onboarding/counter/dafny > examples/onboarding/lock.json
```

Do not hand-edit `lock.json`; regenerate it after an intentional contract
change and review the digest difference.

## Regenerate the Go tree

Run from the repository root with the pinned Dafny toolchain:

```bash
work="$(mktemp -d)"
(cd examples/onboarding/counter/dafny && \
  "$HOME/.local/dafny/current/dafny" translate go \
    counter.dfy counter_contracts.dfy counter_impl.dfy \
    --go-module-name example.com/provright/examples/counter \
    --include-runtime=false --resource-limit 2000000 \
    --output "$work/counter")
mkdir -p examples/onboarding/counter/CounterModel \
  examples/onboarding/counter/CounterImpl
cp "$work/counter-go/CounterModel/CounterModel.go" \
  examples/onboarding/counter/CounterModel/CounterModel.go
cp "$work/counter-go/CounterImpl/CounterImpl.go" \
  examples/onboarding/counter/CounterImpl/CounterImpl.go
cp "$work/counter-go/counter-go.dtr" \
  examples/onboarding/counter/counter-go.dtr
rm -rf "$work"
```

Commit only `CounterModel/CounterModel.go`, `CounterImpl/CounterImpl.go`, and
`counter-go.dtr`. Exclude the generated top-level `counter.go` file and never
hand-edit generated files to satisfy a check.

## Common fixes

For the authoritative per-check hint text and next actions, see
[docs/diagnostics.md](diagnostics.md); the table below covers common
onboarding failures:

| Symptom | Fix |
| --- | --- |
| `version:` problem | Use the pinned Dafny `4.11.0` binary and pass its absolute path with `-dafny`. |
| Missing, unloaded, or misresolved plugin (`structure:` or Dafny/plugin load error) | Build or extract `FormalGateFacts.dll` and pass an absolute `-plugin` path; the gate runs Dafny in the component's `dafny` folder, so a repository-relative plugin path resolves in the wrong directory. |
| `codegen-go` failure because `goimports` is missing | Install `goimports@v0.53.0`, add `"$(go env GOPATH)/bin"` to `PATH`, and verify with `command -v goimports`. |
| `lock:` digest differs from the lock | The model or contracts changed, or the lock is stale: regenerate the lock with the `provright digest` command above. |
| `pass -go-module-name` when checking a refining module | The profile `go_module_name` supplies the module name; pass `-go-module-name` only to override it, and keep `--go-module-name` in the translation command matching. |
| `generated:` or `folder:` after adding configuration to the component | Keep `profile.json`, `lock.json`, README files, and `go.mod` outside `counter/` as shown in the layout. |
| `folder:` for symlinked or non-regular entries | Component and `dafny` folders must be plain folders containing regular files only; replace symlinks and other non-regular entries. |
| `generated:` for a stale, missing, or extra Go tree file | Regenerate the tree with the translate command above and commit only the package folders plus `counter-go.dtr`. |

## Exit codes and output

| Exit code | Meaning |
| --- | --- |
| `0` | every selected check passed; success prints `provright ok: <dafny-folder>` |
| `1` | a check failed, or a runtime error occurred; failed checks print one line per problem in the located `<check>: <file>:<line>: <message>`, file-only `<check>: <file>: <message>`, or no-location `<check>: <message>` shape, with the additive `; hint: <text>` suffix when the check has a hint, and the summary `provright: the formal component breaks the rules above` on standard error |
| `2` | usage or configuration error; standard error prints `provright: ...` |
