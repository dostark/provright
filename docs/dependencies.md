# Dependencies

`provright` keeps the gate runtime, release tooling, and offline verification
dependency-light and reproducible.

## Gate and release build inputs

| Input | Pin | Used by |
| --- | --- | --- |
| Go toolchain | `1.27.5` (`go.mod`) | Gate, conformance runner, release bundler |
| Go module dependencies | None; `go.mod` lists only the module and Go version | Gate, conformance runner, release bundler |
| .NET SDK | `8.0.415` | `FormalGateFacts.dll` plugin build |
| .NET runtime | `8.0.21` (`Microsoft.NETCore.App`) | Plugin build and execution |
| Dafny | `4.11.0`, verified archive SHA-256 `a46a9ff7cdd720f7955854c78e95df13f4cfe6b80691b05f8654fe19e8267179` | Plugin build and live conformance |
| `DafnyCore.dll` | SHA-256 `6911a615966a3cfbcf81a43c3b8e9706cc1509fe64880dd5ba24307492d5c2ea` | Plugin build |
| `Boogie.Core.dll` | SHA-256 `51b260f8f0b8983d258dbb339eadc367b81014b764f4b52e8c910caecec9239b` | Plugin build |
| `Boogie.BaseTypes.dll` | SHA-256 `e70be3b6097d638f00b5a5c7d54e0bc385c06eb53bdc43af16d9016bf6d836c7` | Plugin build |
| `goimports` | `v0.53.0` | CI formatting checks |
| `govulncheck` | `v1.10.0` | CI vulnerability scan |

The release bundler verifies the .NET SDK, .NET runtime, and Dafny assembly
pins before generating release metadata. The checked-in plugin project enables
deterministic compilation, path normalization, no debug symbols, and no git
revision in assembly informational version so clean builds match.

## Release tooling

- `cmd/releasebundle` and offline release verification use only Go standard
  library packages, including `crypto/ed25519` for manifest signatures.
- SBOM output is SPDX 2.3 JSON generated from the actual release build inputs.
- Provenance output is an in-toto Statement v1 with a SLSA v1 provenance
  predicate generated from the same build inputs and artifact digests.
- Release verification uses an explicit local hybrid trust-root JSON file and
  requires no network access. Transparency-log checks are optional and separate.

## Rejected alternatives

- Mutable toolchain versions such as `.NET 8.0.x` or unpinned container image
  tags without a digest.
- External SBOM, provenance, or signing generators as mandatory release or
  verification dependencies.
- Online transparency-log checks as a prerequisite for offline release
  verification.
- Long-lived signing keys stored in the repository or passed to pull-request
  jobs.
