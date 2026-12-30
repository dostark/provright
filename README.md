# provright

[![CI](https://github.com/dostark/provright/actions/workflows/ci.yml/badge.svg)](https://github.com/dostark/provright/actions/workflows/ci.yml)

> **Status: Parked (Maintenance Mode, 2026-12-30).** `provright` is kept public as a complete
> standalone reference gate (`v0.3.0`, targeting Dafny 4.11.0) and portable escape corpus, with no
> active roadmap unless external demand or a concrete formal-verification target arises.

`provright` is a standalone, reusable Dafny verification gate and escape corpus. The gate checks
the `dafny` folder of one formal component against a fixed rule set: module structure, the allowed
Dafny subset, imports, method witnesses, canonical file locks, `dafny verify`, `dafny audit`
approvals, and the committed Go translation. The corpus holds known-good and known-bad cases so
that another gate implementation can be tested for conformance against it.

The project uses the Go module path `github.com/dostark/provright`, Go 1.27.5, and no external Go
module dependencies.

## Contents

- [Quick start](#quick-start)
- [Checks and profiles](#checks-and-profiles)
- [Diagnostics and remediation hints](docs/diagnostics.md)
- [Layout](#layout)
- [Build and test](#build-and-test)
- [Reference gate](#reference-gate)
- [Black-box conformance runner](#black-box-conformance-runner)
- [Release bundles](#release-bundles)
- [Corpus](#corpus)
- [License](#license)

## Quick start

New to `provright`? Follow the [getting started guide](docs/getting-started.md) for
pinned prerequisites, the release-download and source-checkout first checks, the
checked-in [onboarding sample](examples/onboarding/README.md), lock and Go-tree
regeneration, and common fixes.

### Install

Release assets are published at <https://github.com/dostark/provright/releases>:

| Asset | Contents |
| --- | --- |
| `provright-<version>-<os>-<arch>.tar.gz` | the `provright` gate and the `provright-corpus` runner |
| `provright-plugin-<version>-dafny4.11.0.tar.gz` | the `FormalGateFacts.dll` fact extractor plugin |
| `provright-corpus-<version>.tar.gz` | the portable corpus |
| `provright-<version>.spdx.json` | SPDX 2.3 SBOM |
| `provright-<version>-provenance.json` | SLSA v1 provenance attestation |
| `provright-<version>-release-manifest.json` | canonical signed release manifest |
| `provright-<version>-signature.json` | detached Ed25519 manifest signature bundle |
| `SHA256SUMS` | SHA-256 digest list for archives |
| `checksums.json` | release lock-input manifest and attestation digests |

The plugin is built against Dafny 4.11.0, and the gate expects that Dafny version. Verify a
signed download offline against an explicit trust root as described in
[Release bundles](#release-bundles). See the [v0.3.0 release notes](docs/releases/v0.3.0.md) for
the build and verification identity of the current signed release.

### Run the gate

Pass the `dafny` folder of one component: the folder that holds its `.dfy` files. The component
name is the name of the parent folder.

```bash
provright check -plugin /path/to/FormalGateFacts.dll path/to/component/dafny
```

`provright` runs `dafny` from `PATH` by default. Pass `-dafny /path/to/dafny` to select the pinned
binary. `-lock` and `-approved` are optional: without `-lock` the lock check does nothing, and
without `-approved` no audit finding is approved. The remaining flags are listed under
[Reference gate](#reference-gate).

### Exit codes and output

| Exit code | Meaning |
| --- | --- |
| `0` | every selected check passed |
| `1` | a check failed, or a runtime error occurred |
| `2` | usage or configuration error |

On success the gate prints `provright ok: <dafny-folder>`. On failure it prints one line per
problem and exits `1`:

```text
lock: RunLifecycleModel.dfy: the canonical digest differs from the lock: a contract change needs a contract amendment; hint: run provright digest with the pinned -plugin and -dafny, review the contract change, and update the lock file
```

Each problem line keeps one of three shapes: located `<check>: <file>:<line>: <message>`,
file-only `<check>: <file>: <message>`, or no-location `<check>: <message>`. When the check has a
stable hint, the message portion ends with the additive `; hint: <text>` suffix on the same line;
see [Diagnostics and remediation hints](docs/diagnostics.md) for the per-check hints and profile
error hints. A usage or configuration error prints a `provright: ...` message on stderr and exits
`2`.

## Checks and profiles

A profile selects a group of checks. Each check belongs to exactly one profile. See
[Diagnostics and remediation hints](docs/diagnostics.md) for each check's stable hint text and
next action:

| Check | Profile | Reported when |
| --- | --- | --- |
| `structure` | `core-soundness` | The modules do not match the component convention: one model module, one abstract contracts module, and an optional refining implementation module with the configured suffixes; or a compiled operation is not allowed in its module. |
| `witness` | `core-soundness` | A method's `requires` clause is not one call of its `<Method>Pre` predicate, or the `<Method>Witness` lemma is missing or malformed. |
| `verify` | `core-soundness` | `dafny verify` exits non-zero. With `warn_contradictory: true`, warnings also fail verification. |
| `witness-proof` | `core-soundness` | A witness lemma has no `Passed` row in the verification report. |
| `audit` | `core-soundness` | `dafny audit` exits non-zero, or reports a finding that has no matching approval, including every error-severity finding. |
| `approval` | `core-soundness` | An approval entry has no reason, names a model or abstract declaration, or matches no finding. |
| `version` | `core-soundness` | The `dafny` binary reports a version other than the expected one. |
| `lock` | `lock-canonicalization` | The canonical token digest of a locked model or contracts file differs from `lock.json`. |
| `allow` | `subset-pure` | The source uses a construct or form outside the allowed Dafny subset. |
| `folder` | `subset-pure` | The `dafny` folder holds an entry that is not a regular `.dfy` file, or the component folders are not plain folders. |
| `include` | `subset-pure` | An `include` leaves the `dafny` folder, the model copy includes a file, or the abstract module includes something other than the model copy. |
| `import` | `subset-pure` | The model module imports something, or the abstract module imports a module other than the model. |
| `token` | `subset-pure` | The component uses `expect` or `print`, or declares a method named `Main`. |
| `abstract-body` | `subset-pure` | A non-method declaration of the abstract module has no body or value, such as a bodyless function or an opaque type. |
| `generated` | `codegen-go` | The fresh Go translation differs from the committed `tree/` fixture, or the tree holds stray or non-regular files. |

Without `-profile`, all four profiles are selected. A check runs only when its profile is
selected, while folder, resolution, version, and module-role prerequisites still fail closed.

## Layout

- `cmd/provright/` — reference gate command line entry point.
- `cmd/provright-corpus/` — black-box conformance runner entry point.
- `cmd/releasebundle/` — deterministic release bundler entry point.
- `internal/profiles/` — closed profile and check identifier contracts.
- `internal/corpus/` — portable corpus manifest schema and decoders.
- `internal/facts/` — fact schema package skeleton.
- `internal/gate/` — extracted gate rule engine and Dafny runner baseline.
- `plugin/` — .NET 8 `FormalGateFacts` fact extractor plugin source.
- `docs/` — dependency and release tooling notes.

## Build and test

```bash
go mod tidy -diff
go test ./... -count=1
```

Build the fact extractor plugin against the pinned .NET SDK `8.0.415` (.NET runtime `8.0.21`)
and Dafny `4.11.0` installation. Root `global.json` pins SDK `8.0.415` with `rollForward`
disabled:

```bash
dotnet build plugin/FormalGateFacts.csproj -c Release \
  -p:DafnyHome="$HOME/.local/dafny/current" -o .build/provright-plugin
```

The plugin project uses deterministic compilation, path normalization, and no debug symbols so
the same source and pinned toolchain produce the same DLL digest.

## Reference gate

The reference gate has three commands:

```bash
provright check [-profile file] -plugin dll [-dafny path] [-lock file] [-approved file] \
  [-go-module-name name] [-resource-limit n] <dafny-folder>
provright digest [-profile file] -plugin dll [-dafny path] <dafny-folder>
provright version
```

`version` prints exactly `provright 0.1.0` and `dafny 4.11.0`. Exit codes are `0` success, `1`
problems/mismatch/runtime error, and `2` usage or configuration error. `digest` prints a JSON
object mapping each locked model/contracts file to its canonical token digest; with `-profile`
it applies the profile's suffixes and expected Dafny version so custom-suffix consumers can
produce matching locks.

### Defaults and the gate profile

Without `-profile`, existing defaults are preserved: expected Dafny `4.11.0`, suffixes
`Model`/`Contracts`/`Impl`, resource limit `2000000`, no contradictory-assumption warning flag,
both require flags true, all four profiles enabled, and `target_backend: go`. With `-profile`,
the file must satisfy the strict `GateProfile` schema: `schema_version: 1`, non-blank
`dafny_version`, non-empty unique closed `profiles`, positive `resource_limit`, closed
`target_backend` (`go` or `none`), optional `go_module_name`, distinct non-blank
`model_suffix`/`contracts_suffix`/`impl_suffix`, and both require booleans. Duplicate JSON keys,
unknown fields, trailing tokens, missing required fields, and `codegen-go` with
`target_backend: none` are rejected. Explicit CLI flags `-resource-limit` and
`-go-module-name` override profile defaults; `-dafny`, `-lock`, and `-approved` continue to
select paths directly.

An example profile, with every required field:

```json
{
  "schema_version": 1,
  "dafny_version": "4.11.0",
  "profiles": ["core-soundness", "lock-canonicalization", "subset-pure", "codegen-go"],
  "warn_contradictory": false,
  "resource_limit": 2000000,
  "target_backend": "go",
  "go_module_name": "example.com/service/generated",
  "model_suffix": "Model",
  "contracts_suffix": "Contracts",
  "impl_suffix": "Impl",
  "require_contracted_impl": true,
  "require_function_witness": true
}
```

### Profile modes

Profile modes are exact. `warn_contradictory: true` appends
`--warn-contradictory-assumptions` to `dafny verify` and never passes `--allow-warnings`;
`false` omits the flag. `require_function_witness: true` rejects compiled `function`/`predicate`
declarations with `requires` in the contracts module; `false` skips that branch.
`require_contracted_impl: true` rejects compiled declarations in the refining module without a
matching compiled kind/name in the contracts module; `false` skips that matching check.
`target_backend: go` runs Go translation and the `generated` comparison; `none` skips
translation and `generated`. A check runs only when its profile is selected, while folder,
resolution, version, and module-role prerequisites still fail closed. `go_module_name` supplies
the default translation module path and CLI `-go-module-name` overrides it. When enabled,
warnings make verification fail, so `model_contradictory_lemma` rejects with the `verify` check
and the 118 migrated cases retain their exact expected checks. Three migrated cases
(`assume_in_witness`, `extra_method`, and `rv_pre_wrong_arg_escape`) gain `verify` from the
warning mode, as recorded in `MIGRATION.md`.

### Recordings and live tests

The corpus recordings are regenerated against pinned Dafny 4.11.0. Live tests read
`PROVRIGHT_DAFNY` for the Dafny binary, `PROVRIGHT_PLUGIN` for the built
`FormalGateFacts.dll`, and `PROVRIGHT_UPDATE=1` to rewrite the `facts.json`, `verify.csv`,
and `audit.txt` recordings under `recordings/dafny-4.11.0/`. `PROVRIGHT_UPDATE=1` does not
update committed `tree/` fixtures; regenerate those separately from a fresh Dafny Go
translation when the expected generated tree intentionally changes.

## Black-box conformance runner

`provright-corpus` validates an external gate command against the portable corpus without a
shell interpreter:

```bash
go run ./cmd/provright-corpus \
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

## Release bundles

`releasebundle` builds deterministic release assets for the four supported hosts
`linux/amd64`, `linux/arm64`, `darwin/amd64`, and `darwin/arm64` (Windows is not a supported
host and fails closed in consumers). The plugin archive requires a prebuilt
`FormalGateFacts.dll` built against the pinned Dafny installation:

```bash
dotnet build plugin/FormalGateFacts.csproj -c Release --nologo -v quiet \
  -p:DafnyHome="$HOME/.local/dafny/current" -o .build/provright-plugin
go run ./cmd/releasebundle \
  -version 0.1.0 -tag v0.1.0 -out dist \
  -plugin-dll "$PWD/.build/provright-plugin/FormalGateFacts.dll" \
  -dafny-home "$HOME/.local/dafny/current" \
  -source-date-epoch 1704067200
```

The release builder records the exact Go version, git source revision, `.NET` SDK/runtime
versions, and pinned Dafny assembly digests. `-dafny-home` defaults to `PROVRIGHT_DAFNY_HOME`,
the parent of `PROVRIGHT_DAFNY`, or a `dafny` binary on `PATH`. Release builds require a clean
git worktree and a `-tag` that resolves to the checked-out `HEAD` commit (create a local test tag
at `HEAD` when exercising a build outside a tagged release checkout); the builder rejects a
source revision override. A normal build records `reproducible_environment=false` in the SBOM and
provenance because it does not compare two clean rebuilds.

`-source-date-epoch` defaults to `SOURCE_DATE_EPOCH` when set or `0` otherwise; CI and release
manifests pass the fixed epoch `1704067200`. Binaries are built with `CGO_ENABLED=0`,
`-trimpath`, `-buildvcs=false`, and `-ldflags -X github.com/dostark/provright/internal/gate.toolVersion=<version>`.
Tarballs use sorted entries, zero uid/gid, mtime `<source-date-epoch>`, fixed modes, and a fixed
gzip header. Outputs are staged and only moved into `-out` after all artifacts, attestations and
checksums are complete; failures leave the output directory without partial archives,
attestations or `checksums.json`.

Prove reproducibility from source with `-reproducible`. The command rebuilds the plugin and
release bundle twice in clean temporary directories, requires identical archive and binary
digests, writes the release outputs to `-out`, and emits a deterministic JSON report to stdout
and optionally to `-report`:

```bash
go run ./cmd/releasebundle \
  -reproducible -version 0.1.0 -tag v0.1.0 -out dist \
  -plugin-source plugin \
  -dafny-home "$HOME/.local/dafny/current" \
  -source-date-epoch 1704067200 \
  -report .build/reproducibility-report.json
```

`-reproducible` requires the pinned Go `1.27.5` toolchain, `.NET` SDK `8.0.415`, `.NET` runtime
`8.0.21`, and the pinned Dafny `4.11.0` assemblies `DafnyCore.dll`, `Boogie.Core.dll`, and
`Boogie.BaseTypes.dll` by SHA-256. It requires a clean git worktree whose checked-out `HEAD`
matches the commit of `-tag`. Each clean pass copies the Go source, corpus, and plugin source into
its own temporary tree and uses isolated `GOCACHE`, `GOPATH`, and `GOMODCACHE` directories with
`GOFLAGS`, `GOEXPERIMENT`, `GOWORK`, `GOTOOLCHAIN`, and `GOENV` sanitized, and inherited
`GO386`, `GOAMD64`, `GOARM`, `GOARM64`, `GOMIPS`, `GOMIPS64`, `GOPPC64`, `GORISCV64`, `GOWASM`,
`GOFIPS140`, and `GODEBUG` removed so target-feature defaults come from the pinned Go
toolchain. It cannot be combined with `-plugin-dll`. Outputs produced by the verified
two-clean-build gate record
`reproducible_environment=true` in the SBOM and provenance. The report records `version`, `tag`,
`source_revision`, `source_date_epoch`, `go_version`, `go_build_flags`, `target_hosts`, `.NET`
SDK/runtime versions, Dafny assembly digests, the plugin DLL digest, every release output digest,
and every extracted binary digest. A changed build input or differing digest fails with exit code
`1` and leaves `-out` without partial outputs.

Release assets and root layouts:

- `provright-<version>-<os>-<arch>.tar.gz`: regular files `provright` and `provright-corpus`
  (mode `0755`) at the archive root.
- `provright-plugin-<version>-dafny4.11.0.tar.gz`: regular file `FormalGateFacts.dll`
  (mode `0644`) at the root.
- `provright-corpus-<version>.tar.gz`: `base/`, `cases/`, and `MIGRATION.md` at the root, with
  no `recordings/` and no source-only `go.mod`.
- `SHA256SUMS`: sorted `<64-hex>  <filename>` lines for every archive.
- `provright-<version>.spdx.json`: SPDX 2.3 JSON SBOM listing every release archive, extracted
  host binary, the plugin DLL, Go and .NET toolchains, Dafny version, and pinned Dafny assembly
  digests.
- `provright-<version>-provenance.json`: in-toto Statement v1 with a SLSA v1 provenance predicate
  binding the source revision, pinned builder identity
  `https://github.com/dostark/provright/.github/workflows/release.yml`, build parameters and
  toolchains, `reproducible_environment`, signing job identity
  `https://github.com/dostark/provright/.github/workflows/release.yml#job:sign`, signing stack,
  signer, and subject digests for every archive and the SBOM. SBOM and provenance stay outside
  component archives.
- `provright-<version>-release-manifest.json`: canonical manifest written by `-sign`; binds
  `version`, `tag`, `tag_commit`, `dafny_version`, `source_date_epoch`, `checksums_sha256`,
  `sha256sums_sha256`, sorted artifact digests for every archive, SBOM, and provenance, required
  attestations, and the signer identity.
- `provright-<version>-signature.json`: detached Ed25519 signature bundle over the canonical
  manifest. Signing adds only manifest and signature files and does not change base archive,
  SBOM, provenance, or checksum digests.
- `checksums.json`: the deterministic lock-input manifest with fields `version`, `tag`,
  `dafny_version`, `source_date_epoch`, `source_revision`, host `assets` (`archive`, `sha256`,
  `binaries`), `plugin` (`archive`, `sha256`, `dll`, `dll_sha256`), `corpus` (`archive`,
  `sha256`), `sbom` (`file`, `sha256`), and `provenance` (`file`, `sha256`). Archive hashes cover
  final tarball bytes; binary, DLL, SBOM, and provenance hashes cover file bytes.

Verify a release directory by checking `SHA256SUMS`, validating SBOM and SLSA v1 provenance
digests, schema, builder identity, pinned build inputs, reproducibility claims, and subject
digests against `checksums.json`, extracting every archive into a fresh temporary directory,
recomparing archive and extracted binary/DLL hashes, validating the extracted corpus, and
removing the temporary directory. Plain `-verify` requires the current signed release schema and
fails closed with `invalid` or `unverifiable` when the manifest, signature, or trust root is
missing. Use `-verify <dir> -trust-root <file>` for signed offline verification.

Sign a verified reproducible release directory after attestation checks pass. The signing key
file contains a base64-encoded 32-byte Ed25519 seed, must be a regular non-symlink file outside
the release directory, and must never be committed or copied into a release directory. The
accepted release signing default is the protected organization key/KMS-compatible
`organization-key` stack; keyless OIDC/Sigstore signing is deferred future work and is not
implemented by this offline tool. A static seed file is never labeled keyless:

```bash
go run ./cmd/releasebundle -sign dist \
  -signing-key-file /path/to/signing-key \
  -signer-kind organization \
  -signer-id "organization:kms:release-key"
```

`-sign` verifies the unsigned current release file set and requires
`reproducible_environment=true` before writing the manifest and signature. It records the signing
job identity, signing stack `organization-key`, and signer in provenance, updates provenance and
`checksums.json` digests, and adds the manifest and signature without changing archive or SBOM
digests.

Verify a signed release offline with an explicit hybrid trust-root file or directory:

```bash
go run ./cmd/releasebundle -verify dist \
  -trust-root trust-root.json \
  -receipt release-receipt.json
```

The trust-root file is versioned JSON with explicit arrays for accepted `keyless` identities
(`id`, `issuer`, base64 `public_key`), accepted `organization_keys` (`id`, base64 `public_key`),
`required_attestations`, and `revoked_keys`. It also carries `schema_version`,
`minimum_release_schema_version`, and may contain both keyless identities and organization keys.
The `keyless` array remains part of the hybrid trust-root schema for deferred keyless support; the
accepted release default and only implemented signing stack is `organization-key`. The verifier
rejects keyless signing stacks until real OIDC/Sigstore verification is separately approved and
implemented; it does not validate OIDC tokens, Fulcio certificates, or Sigstore bundles. Identity
IDs must be unique across keyless identities and organization keys; duplicate IDs and duplicate
keyless `(id, issuer)` entries fail closed in a single file and after directory merge.

`revoked_keys` entries may be signer IDs or lowercase SHA-256 public-key fingerprints. Revocation
matches the signer ID or the matched key fingerprint for either signer kind and fails closed. To
rotate a key, add a new identity or organization key with a new ID, revoke the old ID or old key
fingerprint, and keep the old revocation entry while verifying new releases. A trust-root directory
contains one or more regular `.json` trust-root files whose accepted keys, required attestations,
and revocations are merged while duplicate identity IDs remain rejected. Missing, empty, malformed,
case-alias, duplicate-key, or unrecognized trust-root fields fail closed, as do an untrusted
identity or issuer, a revoked key, a tampered artifact, or a manifest/signature mismatch. Offline
verification does not use the network.

The offline verifier checks the release directory path for symlinked components and entries,
strict JSON parsing with case-insensitive duplicate-key rejection, exact field names (case aliases
and unknown fields rejected), and bounded metadata reads, complete artifact coverage with no
missing or extra assets, archive and extracted binary/plugin/corpus digests, signature identity
and revocation, SBOM and provenance schema, subject and signing-job/stack binding,
`reproducible_environment=true` for signed releases, and corpus validation. It prints a
deterministic JSON report with `schema_version`, `status` (`valid`, `invalid`, or `unverifiable`),
release metadata, signer identity when valid, and `reasons`. Exit code `0` means `valid`; `1`
means `invalid` or `unverifiable`; `2` means usage error. Verification does not require the
original build environment.

Plain `-verify` never falls back to an unsigned structural check for current releases. To verify
an unsigned build-stage bundle or an old release with the 7-field v0.1.0/v0.2.0 `checksums.json`
schema, request the explicit structural compatibility mode:

```bash
go run ./cmd/releasebundle -verify dist -structural
```

`-structural` accepts only the unsigned current build-stage file set or the legacy 7-field release
layout, rejects extra, symlinked, or non-regular entries, and does not authenticate the release
with a signature, trust root, SBOM, or provenance. Legacy releases remain readable through this
path; plain `-verify` and signed offline verification fail closed on them.

Path handling is fail-closed for release, trust-root, signing-key, receipt, output, extraction,
and reproducibility paths. Relative paths resolve against the current working directory,
absolute paths resolve from the filesystem root, and every path component is checked for symlinks
after cleaning trailing slashes, so `link/` cannot bypass the check. Temporary extraction and
reproducibility directories must also resolve without symlinked ancestors.

`-receipt <path>` writes a deterministic local JSON verification receipt on a valid run with
`schema_version`, `verified`, `version`, `tag`, `tag_commit`, `dafny_version`,
`source_date_epoch`, `source_revision`, `release_url`, `checksums_asset`, `checksums_sha256`,
`sha256sums_asset`, `sha256sums_sha256`, `sbom`, `provenance`, `manifest`, `signature`, `signer`,
`trust_root_sha256`, and `artifacts`. The receipt is a verification output, not a published
release asset; an unrelated extra `release-receipt.json` inside the release directory fails as
`extra asset`.

CI runs on every push and pull request on fixed `ubuntu-24.04` runners with actions pinned to
full commit SHAs, pinned Go `1.27.5`, .NET `8.0.415` (runtime `8.0.21`), Dafny `4.11.0`
(verified archive SHA-256 `a46a9ff7cdd720f7955854c78e95df13f4cfe6b80691b05f8654fe19e8267179`),
`goimports@v0.53.0`, and `govulncheck@v1.10.0`. It runs offline unit tests with `-count=1`, race tests with
`-count=1`, `GOMAXPROCS=4`, and `-parallel=4` so concurrency is exercised even on a single-core
runner, vulnerability scanning, live 119-case conformance, and live reference-gate CLI and
black-box runner tests with `PROVRIGHT_DAFNY`, `PROVRIGHT_PLUGIN`, and `PROVRIGHT_UPDATE=0`, then
builds the release bundle with epoch `1704067200` and builds two independent reproducible release
bundles from source with the reproducibility gate. CI diffs the two reproducible outputs (both
record `reproducible_environment=true`), then verifies the normal output and both reproducible
outputs with `releasebundle -verify <dir> -structural` and `sha256sum -c SHA256SUMS`. The normal
build records `reproducible_environment=false`, so it is not diffed against reproducible outputs;
fixture tests assert normal and reproducible builds differ only in `checksums.json`, SBOM, and
provenance reproducibility metadata. The separate release workflow keeps test, reproducibility,
release artifact build, signing, and publishing jobs
distinct: signing runs only on version tags in the protected `release-signing` environment with
the organization signing secret; publishing needs the signed artifact, runs offline verification
with the configured public trust root in the protected `release-publish` environment, and only
then creates the GitHub release from `dist/*`. Pull-request jobs never receive signing
credentials. Fixed runner labels still use GitHub-hosted images that GitHub updates within the
label; commit-pinned actions and pinned toolchains constrain the workflow inputs, while the
runner image remains a hosted-runner residual risk. Pinned dependencies and rejected tooling
alternatives are listed in [Dependencies](docs/dependencies.md).

Publication uses a CI-green release commit tagged for a new version. Upload the CLI archives,
plugin archive, corpus archive, SBOM, provenance, `provright-<version>-release-manifest.json`,
`provright-<version>-signature.json`, `SHA256SUMS`, and `checksums.json`, then re-download the
published assets and rerun signed offline verification and `sha256sum -c SHA256SUMS`. Do not
attach the local verification receipt to the release asset directory. Keep old release assets
and receipts unchanged and readable.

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
during materialization. Each check belongs to the profile listed in
[Checks and profiles](#checks-and-profiles).

Every case carries `lock.json`; `approved.json` is optional. `MIGRATION.md` records the 1:1
mapping of all 118 original cases with original `want`, verdict, exact expected checks,
profiles, attack class, lock source, and notes. Base-model overlays were rebased onto the
hardened base (`Init`, `Next`, and `CancelledNeverDone` are ghost; `CancelledNeverDone` proves
absorbing cancellation). `lock_source: base` applies to `weaker_ensures`,
`string_literal_change`, and `comment_layout_change`, whose materialized lock is the base
fixture. Every other case uses `lock_source: case` and removes `lock` after matching the
materialized model/contracts canonical token digests.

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

## License

Apache License 2.0. See [LICENSE](LICENSE).
