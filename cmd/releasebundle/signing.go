package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	releaseprototype "github.com/dostark/provright/internal/releaseprototype"
)

const (
	releaseReceiptSchemaVersion = 1
	signerKindKeyless           = "keyless"
	signerKindOrganization      = "organization"
	signingStackOrganizationKey = "organization-key"
)

type releaseReceiptSigner struct {
	Kind   releaseprototype.SignerKind `json:"kind"`
	ID     string                      `json:"id"`
	Issuer string                      `json:"issuer,omitempty"`
}

type releaseReceipt struct {
	SchemaVersion   int                  `json:"schema_version"`
	Verified        bool                 `json:"verified"`
	Version         string               `json:"version"`
	Tag             string               `json:"tag"`
	TagCommit       string               `json:"tag_commit"`
	DafnyVersion    string               `json:"dafny_version"`
	SourceDateEpoch int64                `json:"source_date_epoch"`
	SourceRevision  string               `json:"source_revision"`
	ReleaseURL      string               `json:"release_url"`
	ChecksumsAsset  string               `json:"checksums_asset"`
	ChecksumsSHA256 string               `json:"checksums_sha256"`
	SHA256SUMSAsset string               `json:"sha256sums_asset"`
	SHA256SUMSHA256 string               `json:"sha256sums_sha256"`
	SBOM            fileInfo             `json:"sbom"`
	Provenance      fileInfo             `json:"provenance"`
	Manifest        fileInfo             `json:"manifest"`
	Signature       fileInfo             `json:"signature"`
	Signer          releaseReceiptSigner `json:"signer"`
	TrustRootSHA256 string               `json:"trust_root_sha256"`
	Artifacts       []artifactDigest     `json:"artifacts"`
}

func manifestFileName(version string) string {
	return fmt.Sprintf("provright-%s-release-manifest.json", version)
}

func signatureFileName(version string) string {
	return fmt.Sprintf("provright-%s-signature.json", version)
}

func validReleaseSignerKind(kind string) bool {
	return kind == signerKindKeyless || kind == signerKindOrganization
}

func signingStackForKind(kind string) (string, error) {
	switch releaseprototype.SignerKind(kind) {
	case releaseprototype.SignerKindOrganization:
		return signingStackOrganizationKey, nil
	case releaseprototype.SignerKindKeyless:
		return "", errors.New("keyless OIDC/Sigstore signing is not implemented; use organization key signing")
	default:
		return "", fmt.Errorf("unsupported release signer kind %q", kind)
	}
}

func signReleaseFromConfig(cfg releaseConfig) error {
	if _, err := signingStackForKind(cfg.SignerKind); err != nil {
		return err
	}
	dirAbs, err := filepath.Abs(filepath.Clean(cfg.SignDir))
	if err != nil {
		return fmt.Errorf("resolve release directory: %w", err)
	}
	keyAbs, err := filepath.Abs(filepath.Clean(cfg.SigningKeyFile))
	if err != nil {
		return fmt.Errorf("resolve signing key path: %w", err)
	}
	if rel, err := filepath.Rel(dirAbs, keyAbs); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return errors.New("signing key file must not be inside the release directory")
	}
	privateKey, err := loadSigningKeyFile(cfg.SigningKeyFile)
	if err != nil {
		return err
	}
	signer := releaseprototype.Signer{
		Kind:   releaseprototype.SignerKind(cfg.SignerKind),
		ID:     cfg.SignerID,
		Issuer: cfg.SignerIssuer,
	}
	return signReleaseDir(cfg.SignDir, signer, privateKey)
}

func signReleaseDir(dir string, signer releaseprototype.Signer, privateKey ed25519.PrivateKey) error {
	stack, err := signingStackForKind(string(signer.Kind))
	if err != nil {
		return err
	}
	cleaned := filepath.Clean(dir)
	checksums, _, _, err := verifyCurrentRelease(cleaned, []releaseShape{releaseShapeCurrentUnsigned})
	if err != nil {
		return fmt.Errorf("verify release before signing: %w", err)
	}
	provenanceData, err := readReleaseFile(cleaned, checksums.Provenance.File)
	if err != nil {
		return err
	}
	statement, err := parseProvenance(provenanceData)
	if err != nil {
		return err
	}
	if err := requireReproducibleProvenance(statement); err != nil {
		return fmt.Errorf("sign release: %w", err)
	}
	statement.Predicate.BuildDefinition.InternalParameters.Signing = &provenanceSigning{
		JobIdentity:  releaseSigningJobIdentity,
		Stack:        stack,
		SignerKind:   string(signer.Kind),
		SignerID:     signer.ID,
		SignerIssuer: signer.Issuer,
	}
	if err := validateProvenanceSigning(statement, signer, true); err != nil {
		return err
	}
	updatedProvenance, err := json.MarshalIndent(statement, "", "  ")
	if err != nil {
		return fmt.Errorf("encode provenance attestation: %w", err)
	}
	updatedProvenance = append(updatedProvenance, '\n')
	if _, err := parseProvenance(updatedProvenance); err != nil {
		return fmt.Errorf("validate updated provenance attestation: %w", err)
	}
	if err := writeReleaseFile(cleaned, checksums.Provenance.File, updatedProvenance); err != nil {
		return err
	}
	checksums.Provenance.SHA256 = hashBytes(updatedProvenance)
	updatedChecksums, err := json.MarshalIndent(checksums, "", "  ")
	if err != nil {
		return fmt.Errorf("encode checksums.json: %w", err)
	}
	updatedChecksums = append(updatedChecksums, '\n')
	if err := writeReleaseFile(cleaned, "checksums.json", updatedChecksums); err != nil {
		return err
	}
	sumsData, err := readReleaseFile(cleaned, "SHA256SUMS")
	if err != nil {
		return err
	}
	manifest := releaseprototype.ReleaseManifest{
		SchemaVersion:   releaseprototype.ManifestSchemaVersion,
		Version:         checksums.Version,
		Tag:             checksums.Tag,
		TagCommit:       checksums.SourceRevision,
		DafnyVersion:    checksums.DafnyVersion,
		SourceDateEpoch: checksums.SourceDateEpoch,
		ChecksumsSHA256: hashBytes(updatedChecksums),
		SHA256SUMSHA256: hashBytes(sumsData),
		Attestations:    []string{"provenance", "sbom"},
		Artifacts:       releaseManifestArtifacts(checksums),
		Signer:          signer,
	}
	canonical, err := releaseprototype.CanonicalManifest(manifest)
	if err != nil {
		return fmt.Errorf("canonicalize release manifest: %w", err)
	}
	bundle, err := releaseprototype.SignManifest(manifest, privateKey)
	if err != nil {
		return fmt.Errorf("sign release manifest: %w", err)
	}
	bundleData, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		return fmt.Errorf("encode release signature bundle: %w", err)
	}
	bundleData = append(bundleData, '\n')
	if err := writeReleaseOutputFile(cleaned, manifestFileName(checksums.Version), canonical); err != nil {
		return err
	}
	return writeReleaseOutputFile(cleaned, signatureFileName(checksums.Version), bundleData)
}

func releaseManifestArtifacts(checksums Checksums) []releaseprototype.Artifact {
	artifacts := make([]releaseprototype.Artifact, 0, len(supportedHosts)+4)
	for _, host := range sortedTargetHosts() {
		asset := checksums.Assets[host]
		artifacts = append(artifacts, releaseprototype.Artifact{Name: asset.Archive, SHA256: asset.SHA256})
	}
	artifacts = append(artifacts,
		releaseprototype.Artifact{Name: checksums.Plugin.Archive, SHA256: checksums.Plugin.SHA256},
		releaseprototype.Artifact{Name: checksums.Corpus.Archive, SHA256: checksums.Corpus.SHA256},
		releaseprototype.Artifact{Name: checksums.SBOM.File, SHA256: checksums.SBOM.SHA256},
		releaseprototype.Artifact{Name: checksums.Provenance.File, SHA256: checksums.Provenance.SHA256},
	)
	slices.SortFunc(artifacts, func(a, b releaseprototype.Artifact) int {
		return strings.Compare(a.Name, b.Name)
	})
	return artifacts
}

func writeReleaseOutputFile(dir, name string, data []byte) error {
	if err := writeReleaseFile(dir, name, data); err != nil {
		return err
	}
	return nil
}

func loadSigningKeyFile(path string) (ed25519.PrivateKey, error) {
	data, err := readBoundedRegularFile(path, "signing key file", maxSigningKeyBytes)
	if err != nil {
		return nil, err
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(data)))
	if err != nil {
		return nil, fmt.Errorf("decode signing key file: %w", err)
	}
	if len(decoded) != ed25519.SeedSize {
		return nil, fmt.Errorf("signing key seed must be %d bytes, got %d", ed25519.SeedSize, len(decoded))
	}
	return ed25519.NewKeyFromSeed(decoded), nil
}

func loadTrustRoot(path string) (releaseprototype.TrustRoot, []byte, error) {
	if err := rejectSymlinkComponents(path, "trust root"); err != nil {
		if errors.Is(err, errSymlinkComponent) {
			return releaseprototype.TrustRoot{}, nil, errors.New("trust root must not be a symlink")
		}
		return releaseprototype.TrustRoot{}, nil, err
	}
	cleaned := filepath.Clean(path)
	info, err := os.Lstat(cleaned)
	if err != nil {
		return releaseprototype.TrustRoot{}, nil, fmt.Errorf("stat trust root: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return releaseprototype.TrustRoot{}, nil, errors.New("trust root must not be a symlink")
	}
	if info.IsDir() {
		return loadTrustRootDirectory(cleaned)
	}
	if !info.Mode().IsRegular() {
		return releaseprototype.TrustRoot{}, nil, errors.New("trust root must be a regular file or directory")
	}
	data, err := readBoundedRegularFile(cleaned, "trust root", maxTrustRootBytes)
	if err != nil {
		return releaseprototype.TrustRoot{}, nil, err
	}
	root, err := decodeTrustRoot(data)
	if err != nil {
		return releaseprototype.TrustRoot{}, nil, err
	}
	return root, data, nil
}

func decodeTrustRoot(data []byte) (releaseprototype.TrustRoot, error) {
	var root releaseprototype.TrustRoot
	if err := decodeStrictJSON(data, &root, "trust root"); err != nil {
		return releaseprototype.TrustRoot{}, err
	}
	if err := validateTrustRoot(root); err != nil {
		return releaseprototype.TrustRoot{}, fmt.Errorf("invalid trust root: %w", err)
	}
	return root, nil
}

func loadTrustRootDirectory(dir string) (releaseprototype.TrustRoot, []byte, error) {
	if err := rejectSymlinkComponents(dir, "trust root directory"); err != nil {
		return releaseprototype.TrustRoot{}, nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return releaseprototype.TrustRoot{}, nil, fmt.Errorf("read trust root directory: %w", err)
	}
	if len(entries) == 0 {
		return releaseprototype.TrustRoot{}, nil, errors.New("trust root directory is empty")
	}
	roots := make([]releaseprototype.TrustRoot, 0, len(entries))
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			return releaseprototype.TrustRoot{}, nil, fmt.Errorf("trust root directory entry %s is not a JSON file", entry.Name())
		}
		entryPath := filepath.Join(dir, entry.Name())
		entryInfo, err := os.Lstat(entryPath)
		if err != nil {
			return releaseprototype.TrustRoot{}, nil, fmt.Errorf("stat trust root %s: %w", entry.Name(), err)
		}
		if !entryInfo.Mode().IsRegular() || entryInfo.Mode()&os.ModeSymlink != 0 {
			return releaseprototype.TrustRoot{}, nil, fmt.Errorf("trust root directory entry %s must be a regular non-symlink file", entry.Name())
		}
		data, err := readBoundedRegularFile(entryPath, "trust root "+entry.Name(), maxTrustRootBytes)
		if err != nil {
			return releaseprototype.TrustRoot{}, nil, err
		}
		root, err := decodeTrustRoot(data)
		if err != nil {
			return releaseprototype.TrustRoot{}, nil, fmt.Errorf("trust root %s: %w", entry.Name(), err)
		}
		roots = append(roots, root)
	}
	merged, err := mergeTrustRoots(roots)
	if err != nil {
		return releaseprototype.TrustRoot{}, nil, err
	}
	data, err := json.Marshal(merged)
	if err != nil {
		return releaseprototype.TrustRoot{}, nil, fmt.Errorf("encode merged trust root: %w", err)
	}
	return merged, data, nil
}

func mergeTrustRoots(roots []releaseprototype.TrustRoot) (releaseprototype.TrustRoot, error) {
	merged := releaseprototype.TrustRoot{
		SchemaVersion:        releaseprototype.TrustRootSchemaVersion,
		Keyless:              []releaseprototype.KeylessIdentity{},
		OrganizationKeys:     []releaseprototype.OrganizationKey{},
		RequiredAttestations: []string{},
		RevokedKeys:          []string{},
	}
	for _, root := range roots {
		if root.SchemaVersion != merged.SchemaVersion {
			return releaseprototype.TrustRoot{}, fmt.Errorf("trust root schema version %d does not match %d", root.SchemaVersion, merged.SchemaVersion)
		}
		if root.MinimumReleaseSchemaVersion > merged.MinimumReleaseSchemaVersion {
			merged.MinimumReleaseSchemaVersion = root.MinimumReleaseSchemaVersion
		}
		merged.Keyless = append(merged.Keyless, root.Keyless...)
		merged.OrganizationKeys = append(merged.OrganizationKeys, root.OrganizationKeys...)
		merged.RequiredAttestations = append(merged.RequiredAttestations, root.RequiredAttestations...)
		merged.RevokedKeys = append(merged.RevokedKeys, root.RevokedKeys...)
	}
	slices.SortFunc(merged.Keyless, func(a, b releaseprototype.KeylessIdentity) int {
		if cmp := strings.Compare(a.ID, b.ID); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.Issuer, b.Issuer)
	})
	slices.SortFunc(merged.OrganizationKeys, func(a, b releaseprototype.OrganizationKey) int {
		return strings.Compare(a.ID, b.ID)
	})
	slices.Sort(merged.RequiredAttestations)
	merged.RequiredAttestations = slices.Compact(merged.RequiredAttestations)
	slices.Sort(merged.RevokedKeys)
	merged.RevokedKeys = slices.Compact(merged.RevokedKeys)
	if err := validateTrustRoot(merged); err != nil {
		return releaseprototype.TrustRoot{}, fmt.Errorf("invalid merged trust root: %w", err)
	}
	return merged, nil
}

func validateTrustRoot(root releaseprototype.TrustRoot) error {
	if root.SchemaVersion != releaseprototype.TrustRootSchemaVersion {
		return fmt.Errorf("unsupported trust root schema version %d", root.SchemaVersion)
	}
	if root.MinimumReleaseSchemaVersion < releaseprototype.ManifestSchemaVersion {
		return fmt.Errorf("trust root minimum_release_schema_version %d is below manifest schema %d",
			root.MinimumReleaseSchemaVersion, releaseprototype.ManifestSchemaVersion)
	}
	if root.Keyless == nil || root.OrganizationKeys == nil || root.RevokedKeys == nil {
		return errors.New("trust root must explicitly list keyless, organization_keys, and revoked_keys arrays")
	}
	if len(root.RequiredAttestations) == 0 {
		return errors.New("trust root must require at least one attestation")
	}
	for _, required := range root.RequiredAttestations {
		if required != "sbom" && required != "provenance" {
			return fmt.Errorf("trust root requires unsupported attestation %q", required)
		}
	}
	if len(root.Keyless) == 0 && len(root.OrganizationKeys) == 0 {
		return errors.New("trust root must name at least one keyless identity or organization key")
	}
	seenIDs := map[string]string{}
	seenKeyless := map[string]bool{}
	for _, identity := range root.Keyless {
		if identity.ID == "" || identity.Issuer == "" || len(identity.PublicKey) != ed25519.PublicKeySize {
			return fmt.Errorf("trust root has invalid keyless identity %q", identity.ID)
		}
		pair := identity.ID + "\x00" + identity.Issuer
		if seenKeyless[pair] || seenIDs[identity.ID] != "" {
			return fmt.Errorf("trust root has duplicate keyless identity id %q", identity.ID)
		}
		seenKeyless[pair] = true
		seenIDs[identity.ID] = "keyless"
	}
	for _, key := range root.OrganizationKeys {
		if key.ID == "" || len(key.PublicKey) != ed25519.PublicKeySize {
			return fmt.Errorf("trust root has invalid organization key %q", key.ID)
		}
		if seenIDs[key.ID] != "" {
			return fmt.Errorf("trust root has duplicate organization key id %q", key.ID)
		}
		seenIDs[key.ID] = "organization"
	}
	for _, revoked := range root.RevokedKeys {
		if strings.TrimSpace(revoked) == "" {
			return errors.New("trust root has an empty revoked key id")
		}
	}
	return nil
}

func verifySignedRelease(dir, trustRootPath string) (releaseReceipt, error) {
	if err := verifyRelease(dir); err != nil {
		return releaseReceipt{}, fmt.Errorf("verify release: %w", err)
	}
	checksumsData, err := readReleaseFile(dir, "checksums.json")
	if err != nil {
		return releaseReceipt{}, err
	}
	checksums, err := decodeChecksums(checksumsData)
	if err != nil {
		return releaseReceipt{}, err
	}
	sumsData, err := readReleaseFile(dir, "SHA256SUMS")
	if err != nil {
		return releaseReceipt{}, err
	}
	manifestName := manifestFileName(checksums.Version)
	manifestData, err := readReleaseFile(dir, manifestName)
	if err != nil {
		return releaseReceipt{}, err
	}
	var manifest releaseprototype.ReleaseManifest
	if err := decodeStrictJSON(manifestData, &manifest, "release manifest"); err != nil {
		return releaseReceipt{}, err
	}
	signatureName := signatureFileName(checksums.Version)
	signatureData, err := readReleaseFile(dir, signatureName)
	if err != nil {
		return releaseReceipt{}, err
	}
	var bundle releaseprototype.SignatureBundle
	if err := decodeStrictJSON(signatureData, &bundle, "release signature bundle"); err != nil {
		return releaseReceipt{}, err
	}
	root, rootData, err := loadTrustRoot(trustRootPath)
	if err != nil {
		return releaseReceipt{}, err
	}
	if err := verifyManifestBinding(manifest, checksums, checksumsData, sumsData); err != nil {
		return releaseReceipt{}, err
	}
	if err := releaseprototype.Verify(manifest, &root, bundle); err != nil {
		return releaseReceipt{}, err
	}
	provenanceData, err := readReleaseFile(dir, checksums.Provenance.File)
	if err != nil {
		return releaseReceipt{}, err
	}
	statement, err := parseProvenance(provenanceData)
	if err != nil {
		return releaseReceipt{}, err
	}
	if err := validateProvenanceSigning(statement, manifest.Signer, true); err != nil {
		return releaseReceipt{}, err
	}
	if err := requireReproducibleProvenance(statement); err != nil {
		return releaseReceipt{}, err
	}
	sortedArtifacts := slices.Clone(manifest.Artifacts)
	slices.SortFunc(sortedArtifacts, func(a, b releaseprototype.Artifact) int {
		if cmp := strings.Compare(a.Name, b.Name); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.SHA256, b.SHA256)
	})
	artifacts := make([]artifactDigest, 0, len(sortedArtifacts))
	for _, artifact := range sortedArtifacts {
		artifacts = append(artifacts, artifactDigest{Name: artifact.Name, SHA256: artifact.SHA256})
	}
	receipt := releaseReceipt{
		SchemaVersion:   releaseReceiptSchemaVersion,
		Verified:        true,
		Version:         checksums.Version,
		Tag:             checksums.Tag,
		TagCommit:       manifest.TagCommit,
		DafnyVersion:    checksums.DafnyVersion,
		SourceDateEpoch: checksums.SourceDateEpoch,
		SourceRevision:  checksums.SourceRevision,
		ReleaseURL:      "https://github.com/dostark/provright/releases/tag/" + url.PathEscape(checksums.Tag),
		ChecksumsAsset:  "checksums.json",
		ChecksumsSHA256: hashBytes(checksumsData),
		SHA256SUMSAsset: "SHA256SUMS",
		SHA256SUMSHA256: hashBytes(sumsData),
		SBOM:            checksums.SBOM,
		Provenance:      checksums.Provenance,
		Manifest:        fileInfo{File: manifestName, SHA256: hashBytes(manifestData)},
		Signature:       fileInfo{File: signatureName, SHA256: hashBytes(signatureData)},
		Signer: releaseReceiptSigner{
			Kind:   manifest.Signer.Kind,
			ID:     manifest.Signer.ID,
			Issuer: manifest.Signer.Issuer,
		},
		TrustRootSHA256: hashBytes(rootData),
		Artifacts:       artifacts,
	}
	return receipt, nil
}

func verifyManifestBinding(manifest releaseprototype.ReleaseManifest, checksums Checksums, checksumsData, sumsData []byte) error {
	if err := validateReleaseVersion(manifest.Version); err != nil {
		return err
	}
	if err := validateReleaseTag(manifest.Tag, manifest.Version); err != nil {
		return err
	}
	if !isGitRevision(manifest.TagCommit) {
		return fmt.Errorf("release manifest tag_commit %q is not a valid commit", manifest.TagCommit)
	}
	if _, err := releaseprototype.CanonicalManifest(manifest); err != nil {
		return err
	}
	for _, artifact := range manifest.Artifacts {
		if err := validateReleaseFileName(artifact.Name); err != nil {
			return fmt.Errorf("release manifest artifact: %w", err)
		}
	}
	if manifest.Version != checksums.Version {
		return fmt.Errorf("release manifest version %q does not match release version %q", manifest.Version, checksums.Version)
	}
	if manifest.Tag != checksums.Tag {
		return fmt.Errorf("release manifest tag %q does not match release tag %q", manifest.Tag, checksums.Tag)
	}
	if manifest.TagCommit != checksums.SourceRevision {
		return fmt.Errorf("release manifest tag_commit %q does not match release source_revision %q",
			manifest.TagCommit, checksums.SourceRevision)
	}
	if manifest.DafnyVersion != checksums.DafnyVersion {
		return fmt.Errorf("release manifest dafny_version %q does not match release dafny_version %q",
			manifest.DafnyVersion, checksums.DafnyVersion)
	}
	if manifest.SourceDateEpoch != checksums.SourceDateEpoch {
		return fmt.Errorf("release manifest source_date_epoch %d does not match release source_date_epoch %d",
			manifest.SourceDateEpoch, checksums.SourceDateEpoch)
	}
	if manifest.ChecksumsSHA256 != hashBytes(checksumsData) {
		return errors.New("release manifest checksums_sha256 does not match checksums.json")
	}
	if manifest.SHA256SUMSHA256 != hashBytes(sumsData) {
		return errors.New("release manifest sha256sums_sha256 does not match SHA256SUMS")
	}
	if !slices.Contains(manifest.Attestations, "sbom") || !slices.Contains(manifest.Attestations, "provenance") {
		return errors.New("release manifest is missing required SBOM or provenance attestation")
	}
	expected := releaseManifestArtifacts(checksums)
	actual := slices.Clone(manifest.Artifacts)
	slices.SortFunc(actual, func(a, b releaseprototype.Artifact) int {
		if cmp := strings.Compare(a.Name, b.Name); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.SHA256, b.SHA256)
	})
	if len(actual) != len(expected) {
		return fmt.Errorf("release manifest has %d artifacts, want %d", len(actual), len(expected))
	}
	for i := range expected {
		if actual[i].Name != expected[i].Name {
			return fmt.Errorf("release manifest artifact %d name = %q, want %q", i, actual[i].Name, expected[i].Name)
		}
		if actual[i].SHA256 != expected[i].SHA256 {
			return fmt.Errorf("release manifest artifact %s digest = %q, want %q",
				actual[i].Name, actual[i].SHA256, expected[i].SHA256)
		}
	}
	return nil
}

func writeReceiptFile(path string, receipt releaseReceipt) error {
	if err := rejectSymlinkComponents(path, "release receipt"); err != nil {
		if errors.Is(err, errSymlinkComponent) {
			return errors.New("release receipt path contains a symlink")
		}
		return err
	}
	data, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		return fmt.Errorf("encode release receipt: %w", err)
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return fmt.Errorf("create receipt directory: %w", err)
	}
	if err := rejectSymlinkComponents(path, "release receipt"); err != nil {
		if errors.Is(err, errSymlinkComponent) {
			return errors.New("release receipt path contains a symlink")
		}
		return err
	}
	info, err := os.Lstat(path)
	if err == nil {
		if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
			return errors.New("release receipt path must be a regular non-symlink file")
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stat release receipt: %w", err)
	}
	if err := os.WriteFile(path, data, archiveMode); err != nil {
		return fmt.Errorf("write release receipt: %w", err)
	}
	return nil
}
