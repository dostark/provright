package releaseprototype

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
)

const (
	// ManifestSchemaVersion is the canonical release-manifest schema version.
	ManifestSchemaVersion = 1

	// TrustRootSchemaVersion is the hybrid trust-root schema version.
	TrustRootSchemaVersion = 1

	// SignatureBundleSchemaVersion is the detached signature-bundle schema version.
	SignatureBundleSchemaVersion = 1

	// SignatureAlgorithmEd25519 names the prototype signature algorithm.
	SignatureAlgorithmEd25519 = "ed25519"
)

// SignerKind identifies the trust model that authenticates a release signer.
type SignerKind string

// Supported signer kinds.
const (
	SignerKindKeyless      SignerKind = "keyless"
	SignerKindOrganization SignerKind = "organization"
)

// Artifact is one release artifact bound by the manifest.
type Artifact struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
}

// Signer describes the identity that signed a release manifest.
type Signer struct {
	Kind   SignerKind `json:"kind"`
	ID     string     `json:"id"`
	Issuer string     `json:"issuer,omitempty"`
}

// ReleaseManifest is the canonical content object for a release.
type ReleaseManifest struct {
	SchemaVersion   int        `json:"schema_version"`
	Version         string     `json:"version"`
	Tag             string     `json:"tag"`
	TagCommit       string     `json:"tag_commit"`
	DafnyVersion    string     `json:"dafny_version"`
	SourceDateEpoch int64      `json:"source_date_epoch"`
	ChecksumsSHA256 string     `json:"checksums_sha256"`
	SHA256SUMSHA256 string     `json:"sha256sums_sha256"`
	Attestations    []string   `json:"attestations"`
	Artifacts       []Artifact `json:"artifacts"`
	Signer          Signer     `json:"signer"`
}

// CanonicalManifest returns the deterministic JSON bytes for a manifest.
func CanonicalManifest(manifest ReleaseManifest) ([]byte, error) {
	if manifest.SchemaVersion != ManifestSchemaVersion {
		return nil, fmt.Errorf("unsupported release manifest schema version %d", manifest.SchemaVersion)
	}
	if manifest.Version == "" || manifest.Tag == "" || manifest.TagCommit == "" ||
		manifest.DafnyVersion == "" || manifest.ChecksumsSHA256 == "" || manifest.SHA256SUMSHA256 == "" {
		return nil, errors.New("release manifest is missing a required field")
	}
	if !validManifestName(manifest.Version) || !validManifestName(manifest.Tag) {
		return nil, fmt.Errorf("release manifest has an invalid version or tag")
	}
	if manifest.SourceDateEpoch < 0 {
		return nil, errors.New("release manifest source_date_epoch must be non-negative")
	}
	if !validSignerKind(manifest.Signer.Kind) {
		return nil, fmt.Errorf("release manifest signer kind %q is not supported", manifest.Signer.Kind)
	}
	if manifest.Signer.ID == "" {
		return nil, errors.New("release manifest signer id must be non-empty")
	}
	if manifest.Signer.Kind == SignerKindKeyless && manifest.Signer.Issuer == "" {
		return nil, errors.New("keyless release signer must name an issuer")
	}
	for _, attestation := range manifest.Attestations {
		if attestation == "" {
			return nil, errors.New("release manifest attestation must be non-empty")
		}
	}
	seenArtifacts := map[string]bool{}
	for _, artifact := range manifest.Artifacts {
		if artifact.Name == "" || artifact.SHA256 == "" {
			return nil, errors.New("release manifest artifact must have a name and digest")
		}
		if !validManifestName(artifact.Name) {
			return nil, fmt.Errorf("release manifest artifact has an invalid name %q", artifact.Name)
		}
		if seenArtifacts[artifact.Name] {
			return nil, fmt.Errorf("release manifest has duplicate artifact name %q", artifact.Name)
		}
		seenArtifacts[artifact.Name] = true
	}
	canonical := manifest
	canonical.Attestations = slices.Clone(manifest.Attestations)
	slices.Sort(canonical.Attestations)
	canonical.Artifacts = slices.Clone(manifest.Artifacts)
	slices.SortFunc(canonical.Artifacts, func(a, b Artifact) int {
		if a.Name < b.Name {
			return -1
		}
		if a.Name > b.Name {
			return 1
		}
		if a.SHA256 < b.SHA256 {
			return -1
		}
		if a.SHA256 > b.SHA256 {
			return 1
		}
		return 0
	})
	return jsonMarshal(canonical)
}

// ManifestDigest returns the SHA-256 digest of the canonical manifest bytes.
func ManifestDigest(manifest ReleaseManifest) (string, error) {
	canonical, err := CanonicalManifest(manifest)
	if err != nil {
		return "", err
	}
	return sha256Hex(canonical), nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func validSignerKind(kind SignerKind) bool {
	return kind == SignerKindKeyless || kind == SignerKindOrganization
}

func validManifestName(name string) bool {
	if name == "" || name == "." || name == ".." || strings.HasPrefix(name, ".") {
		return false
	}
	for _, r := range name {
		if r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' ||
			r == '.' || r == '_' || r == '-' || r == '+' {
			continue
		}
		return false
	}
	return true
}
