# Onboarding sample component

This folder (`examples/onboarding/README.md`) holds a small, complete `counter`
formal component for first-run checks: one model module, one abstract contracts
module, one refining module, a strict profile, a committed lock, and the pinned
Dafny Go translation. See the [docs/getting-started.md](../../docs/getting-started.md)
guide for both first-run routes and the [README.md](../../README.md) for the
repository overview.

The sample passes the existing gate with all four profiles, is audit-clean with
zero findings, and has no `approved.json` approval file. Run `provright check`
without `-approved`. The expected success line is
`provright ok: examples/onboarding/counter/dafny`.

## Layout

Repository paths as seen from the repository root:

- [`examples/onboarding/profile.json`](profile.json) — strict gate profile with
  `go_module_name` `example.com/provright/examples/counter` and profiles
  `core-soundness`, `lock-canonicalization`, `subset-pure`, and `codegen-go`.
- [`examples/onboarding/lock.json`](lock.json) — canonical digests for
  `counter.dfy` and `counter_contracts.dfy`.
- [`examples/onboarding/counter/dafny/counter.dfy`](counter/dafny/counter.dfy) —
  `CounterModel`.
- [`examples/onboarding/counter/dafny/counter_contracts.dfy`](counter/dafny/counter_contracts.dfy) —
  abstract `CounterContracts`.
- [`examples/onboarding/counter/dafny/counter_impl.dfy`](counter/dafny/counter_impl.dfy) —
  refining `CounterImpl`.
- [`examples/onboarding/counter/CounterModel/CounterModel.go`](counter/CounterModel/CounterModel.go),
  [`examples/onboarding/counter/CounterImpl/CounterImpl.go`](counter/CounterImpl/CounterImpl.go),
  and [`examples/onboarding/counter/counter-go.dtr`](counter/counter-go.dtr) —
  committed pinned Dafny Go translation.

`profile.json`, `lock.json`, this README, and [`../go.mod`](../go.mod) stay
outside `counter/`: the gate reads every non-`dafny` file beside the component
as part of the committed generated tree. `../go.mod` is a nested module
boundary only and keeps the generated Go tree out of the root `go test ./...`
scan; it is not a buildable module for the generated code.

## First check

Run from the repository root after building the plugin with the pinned Dafny
installation. The `-plugin` and `-dafny` paths must be absolute because the
gate runs Dafny in the component's `dafny` folder:

```bash
go run ./cmd/provright check \
  -profile examples/onboarding/profile.json \
  -lock examples/onboarding/lock.json \
  -plugin "$PWD/.build/provright-plugin/FormalGateFacts.dll" \
  -dafny "$HOME/.local/dafny/current/dafny" \
  examples/onboarding/counter/dafny
```

## Regenerate the lock

Run from the repository root with the pinned plugin and Dafny binary:

```bash
go run ./cmd/provright digest \
  -profile examples/onboarding/profile.json \
  -plugin "$PWD/.build/provright-plugin/FormalGateFacts.dll" \
  -dafny "$HOME/.local/dafny/current/dafny" \
  examples/onboarding/counter/dafny > examples/onboarding/lock.json
```

## Regenerate the Go tree

Run with the pinned Dafny binary from the repository root:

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

Commit only the package folders (`CounterModel/CounterModel.go`,
`CounterImpl/CounterImpl.go`) and `counter-go.dtr`; omit the generated top-level
`counter.go` file.
