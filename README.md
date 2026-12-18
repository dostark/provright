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
