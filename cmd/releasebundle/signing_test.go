//go:build releasebundle

package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	releaseprototype "github.com/dostark/provright/internal/releaseprototype"
)

const (
	testReleaseSignerID     = "workflow:release:repo:dostark/provright"
	testReleaseSignerIssuer = "https://token.actions.githubusercontent.com"
	testReleaseOrgSignerID  = "organization:kms:release-key"
	checksumsFile           = "checksums.json"
)

func testReleaseKey(seed byte) ed25519.PrivateKey {
	return ed25519.NewKeyFromSeed(bytes.Repeat([]byte{seed}, ed25519.SeedSize))
}

func testReleasePublicKey(privateKey ed25519.PrivateKey) ed25519.PublicKey {
	return privateKey.Public().(ed25519.PublicKey)
}

func testReleaseSigner(kind releaseprototype.SignerKind) releaseprototype.Signer {
	if kind == releaseprototype.SignerKindKeyless {
		return releaseprototype.Signer{
			Kind:   kind,
			ID:     testReleaseSignerID,
			Issuer: testReleaseSignerIssuer,
		}
	}
	return releaseprototype.Signer{
		Kind: kind,
		ID:   testReleaseOrgSignerID,
	}
}

func testHybridTrustRoot(publicKey ed25519.PublicKey) releaseprototype.TrustRoot {
	return releaseprototype.TrustRoot{
		SchemaVersion:               releaseprototype.TrustRootSchemaVersion,
		MinimumReleaseSchemaVersion: releaseprototype.ManifestSchemaVersion,
		Keyless: []releaseprototype.KeylessIdentity{
			{
				ID:        testReleaseSignerID,
				Issuer:    testReleaseSignerIssuer,
				PublicKey: slices.Clone(publicKey),
			},
		},
		OrganizationKeys: []releaseprototype.OrganizationKey{
			{
				ID:        testReleaseOrgSignerID,
				PublicKey: slices.Clone(publicKey),
			},
		},
		RequiredAttestations: []string{"sbom", "provenance"},
		RevokedKeys:          []string{},
	}
}

func writeSigningKeyFixture(t *testing.T, privateKey ed25519.PrivateKey) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "signing-key")
	data := base64.StdEncoding.EncodeToString(privateKey.Seed()) + "\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeTrustRootFixture(t *testing.T, root releaseprototype.TrustRoot) string {
	t.Helper()
	data, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')
	path := filepath.Join(t.TempDir(), "trust-root.json")
	if err := os.WriteFile(path, data, archiveMode); err != nil {
		t.Fatal(err)
	}
	return path
}

func signedReleaseFixture(t *testing.T, kind releaseprototype.SignerKind) (string, ed25519.PrivateKey, releaseprototype.Signer, string) {
	t.Helper()
	outDir, _ := buildAttestedRelease(t)
	privateKey := testReleaseKey(0x42)
	signer := testReleaseSigner(kind)
	if err := signReleaseDir(outDir, signer, privateKey); err != nil {
		t.Fatalf("signReleaseDir() error = %v", err)
	}
	rootPath := writeTrustRootFixture(t, testHybridTrustRoot(testReleasePublicKey(privateKey)))
	return outDir, privateKey, signer, rootPath
}

func TestReleaseManifestSignatureVerifies(t *testing.T) {
	for _, kind := range []releaseprototype.SignerKind{
		releaseprototype.SignerKindOrganization,
	} {
		t.Run(string(kind), func(t *testing.T) {
			outDir, _ := buildAttestedRelease(t)
			privateKey := testReleaseKey(0x31)
			signer := testReleaseSigner(kind)
			keyPath := writeSigningKeyFixture(t, privateKey)
			args := []string{
				"-sign", outDir,
				"-signing-key-file", keyPath,
				"-signer-kind", string(signer.Kind),
				"-signer-id", signer.ID,
			}
			if signer.Issuer != "" {
				args = append(args, "-signer-issuer", signer.Issuer)
			}
			var stdout, stderr bytes.Buffer
			if code := Run(args, &stdout, &stderr); code != 0 {
				t.Fatalf("sign = exit %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
			if !strings.Contains(stdout.String(), "release signed") {
				t.Errorf("sign stdout = %q", stdout.String())
			}
			for _, name := range []string{manifestFileName("0.1.0"), signatureFileName("0.1.0")} {
				info, err := os.Lstat(filepath.Join(outDir, name))
				if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
					t.Fatalf("signed release file %s: info=%v err=%v", name, info, err)
				}
			}
			rootPath := writeTrustRootFixture(t, testHybridTrustRoot(testReleasePublicKey(privateKey)))
			if err := verifyRelease(outDir); err != nil {
				t.Fatalf("verifyRelease() after signing error = %v", err)
			}
			receipt, err := verifySignedRelease(outDir, rootPath)
			if err != nil {
				t.Fatalf("verifySignedRelease() error = %v", err)
			}
			if !receipt.Verified || receipt.Signer.Kind != signer.Kind ||
				receipt.Signer.ID != signer.ID || receipt.Signer.Issuer != signer.Issuer {
				t.Fatalf("receipt = %+v", receipt)
			}
			stdout.Reset()
			stderr.Reset()
			if code := Run([]string{"-verify", outDir, "-trust-root", rootPath}, &stdout, &stderr); code != 0 {
				t.Fatalf("verify signed = exit %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
			var verifyReport offlineVerificationReport
			if err := decodeStrictJSON(stdout.Bytes(), &verifyReport, "offline verification report"); err != nil {
				t.Fatalf("decode offline verification report from stdout=%q: %v", stdout.String(), err)
			}
			if verifyReport.Status != offlineStatusValid || len(verifyReport.Reasons) != 0 {
				t.Fatalf("offline verification report = %+v", verifyReport)
			}

			manifestData, err := os.ReadFile(filepath.Join(outDir, manifestFileName("0.1.0")))
			if err != nil {
				t.Fatal(err)
			}
			var manifest releaseprototype.ReleaseManifest
			if err := decodeStrictJSON(manifestData, &manifest, "release manifest"); err != nil {
				t.Fatal(err)
			}
			if manifest.SchemaVersion != releaseprototype.ManifestSchemaVersion ||
				manifest.Version != "0.1.0" || manifest.Tag != "v0.1.0" ||
				manifest.TagCommit != testReproducibleRevision ||
				manifest.DafnyVersion != releaseDafnyVersion ||
				manifest.SourceDateEpoch != testReleaseEpoch ||
				manifest.Signer != signer ||
				!slices.Equal(manifest.Attestations, []string{"provenance", "sbom"}) ||
				len(manifest.Artifacts) != 8 {
				t.Fatalf("manifest = %+v", manifest)
			}
			checksumsData, err := os.ReadFile(filepath.Join(outDir, "checksums.json"))
			if err != nil {
				t.Fatal(err)
			}
			sumsData, err := os.ReadFile(filepath.Join(outDir, "SHA256SUMS"))
			if err != nil {
				t.Fatal(err)
			}
			if manifest.ChecksumsSHA256 != hashBytes(checksumsData) ||
				manifest.SHA256SUMSHA256 != hashBytes(sumsData) {
				t.Errorf("manifest checksums bindings = %s / %s", manifest.ChecksumsSHA256, manifest.SHA256SUMSHA256)
			}
		})
	}
}

func TestReleaseManifestSignatureRejectsTamperedArtifact(t *testing.T) {
	outDir, _, _, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	archivePath := filepath.Join(outDir, "provright-0.1.0-linux-amd64.tar.gz")
	data, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)-1] ^= 0xff
	if err := os.WriteFile(archivePath, data, archiveMode); err != nil {
		t.Fatal(err)
	}
	_, err = verifySignedRelease(outDir, rootPath)
	if err == nil || !strings.Contains(err.Error(), "digest") {
		t.Fatalf("verifySignedRelease() error = %v, want tampered artifact rejection", err)
	}
}

func TestReleaseManifestSignatureRejectsWrongIdentity(t *testing.T) {
	outDir, privateKey, _, _ := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	root := testHybridTrustRoot(testReleasePublicKey(privateKey))
	root.OrganizationKeys[0].ID = "organization:kms:unknown"
	wrongIDPath := writeTrustRootFixture(t, root)
	if _, err := verifySignedRelease(outDir, wrongIDPath); err == nil || !strings.Contains(err.Error(), "not trusted") {
		t.Fatalf("verifySignedRelease(wrong ID) error = %v, want untrusted identity", err)
	}
}

func TestReleaseManifestSignatureRejectsWrongTrustRoot(t *testing.T) {
	outDir, privateKey, _, _ := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	wrongKeyRoot := testHybridTrustRoot(testReleasePublicKey(testReleaseKey(0x99)))
	wrongRootPath := writeTrustRootFixture(t, wrongKeyRoot)
	if _, err := verifySignedRelease(outDir, wrongRootPath); err == nil || !strings.Contains(err.Error(), "signature") {
		t.Fatalf("verifySignedRelease(wrong trust root) error = %v, want signature rejection", err)
	}
	incompleteRoot := testHybridTrustRoot(testReleasePublicKey(privateKey))
	incompleteRoot.RevokedKeys = nil
	incompleteRootPath := writeTrustRootFixture(t, incompleteRoot)
	if _, err := verifySignedRelease(outDir, incompleteRootPath); err == nil || !strings.Contains(err.Error(), "trust root") {
		t.Fatalf("verifySignedRelease(incomplete trust root) error = %v, want trust root rejection", err)
	}
}

func TestReleaseManifestSignatureRejectsRevokedKey(t *testing.T) {
	outDir, privateKey, _, _ := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	root := testHybridTrustRoot(testReleasePublicKey(privateKey))
	root.RevokedKeys = []string{testReleaseOrgSignerID}
	rootPath := writeTrustRootFixture(t, root)
	if _, err := verifySignedRelease(outDir, rootPath); err == nil || !strings.Contains(err.Error(), "revoked") {
		t.Fatalf("verifySignedRelease(revoked key) error = %v, want revoked rejection", err)
	}
}

func workflowJobBlock(t *testing.T, workflow, job string) string {
	t.Helper()
	lines := strings.Split(workflow, "\n")
	inJobs := false
	start := -1
	for i, line := range lines {
		if line == "jobs:" {
			inJobs = true
			continue
		}
		if !inJobs {
			continue
		}
		if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "    ") && strings.HasSuffix(line, ":") {
			name := strings.TrimSuffix(strings.TrimSpace(line), ":")
			if start >= 0 {
				return strings.Join(lines[start:i], "\n")
			}
			if name == job {
				start = i
			}
		}
	}
	if start >= 0 {
		return strings.Join(lines[start:], "\n")
	}
	t.Fatalf("workflow job %q not found", job)
	return ""
}

func TestReleaseWorkflowRefusesSigningOnUntrustedPRJob(t *testing.T) {
	root := releaseRepoRoot(t)
	ciData, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	releaseData, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	ciWorkflow := string(ciData)
	for _, forbidden := range []string{"secrets.", "signing-key-file", "signer-kind", "PROVRIGHT_RELEASE_SIGNING_KEY"} {
		if strings.Contains(ciWorkflow, forbidden) {
			t.Errorf("ci.yml contains signing material %q", forbidden)
		}
	}
	releaseWorkflow := string(releaseData)
	if strings.Contains(releaseWorkflow, "pull_request") {
		t.Error("release workflow triggers on pull_request")
	}
	testJob := workflowJobBlock(t, releaseWorkflow, "test")
	reproJob := workflowJobBlock(t, releaseWorkflow, "reproducibility")
	buildJob := workflowJobBlock(t, releaseWorkflow, "build")
	signJob := workflowJobBlock(t, releaseWorkflow, "sign")
	if strings.Contains(testJob, "secrets.") || strings.Contains(reproJob, "secrets.") || strings.Contains(buildJob, "secrets.") {
		t.Error("test, reproducibility, or build job references signing secrets")
	}
	if !strings.Contains(reproJob, "needs: test") {
		t.Error("reproducibility job does not depend on test job")
	}
	if !strings.Contains(buildJob, "needs: reproducibility") {
		t.Error("build job does not depend on reproducibility job")
	}
	if !strings.Contains(signJob, "needs: build") {
		t.Error("sign job does not depend on build job")
	}
	if !strings.Contains(signJob, "github.ref_type == 'tag'") ||
		!strings.Contains(signJob, "startsWith(github.ref, 'refs/tags/v')") {
		t.Error("sign job does not require a version tag ref")
	}
	if !strings.Contains(signJob, "secrets.") {
		t.Error("sign job lacks the signing secret reference")
	}
	if strings.Count(releaseWorkflow, "secrets.") != strings.Count(signJob, "secrets.") {
		t.Error("signing secrets are referenced outside the sign job")
	}
	if !strings.Contains(signJob, "environment: release-signing") {
		t.Error("sign job does not use the protected release-signing environment")
	}
}

func TestReleaseReceiptRecordsVerification(t *testing.T) {
	outDir, _, signer, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	receipt, err := verifySignedRelease(outDir, rootPath)
	if err != nil {
		t.Fatalf("verifySignedRelease() error = %v", err)
	}
	checksums := loadReleaseChecksums(t, outDir)
	checksumsData, err := os.ReadFile(filepath.Join(outDir, "checksums.json"))
	if err != nil {
		t.Fatal(err)
	}
	sumsData, err := os.ReadFile(filepath.Join(outDir, "SHA256SUMS"))
	if err != nil {
		t.Fatal(err)
	}
	manifestData, err := os.ReadFile(filepath.Join(outDir, manifestFileName("0.1.0")))
	if err != nil {
		t.Fatal(err)
	}
	signatureData, err := os.ReadFile(filepath.Join(outDir, signatureFileName("0.1.0")))
	if err != nil {
		t.Fatal(err)
	}
	rootData, err := os.ReadFile(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.SchemaVersion != releaseReceiptSchemaVersion || !receipt.Verified ||
		receipt.Version != "0.1.0" || receipt.Tag != "v0.1.0" ||
		receipt.TagCommit != testReproducibleRevision ||
		receipt.DafnyVersion != releaseDafnyVersion ||
		receipt.SourceDateEpoch != testReleaseEpoch ||
		receipt.SourceRevision != testReproducibleRevision ||
		receipt.ReleaseURL != "https://github.com/dostark/provright/releases/tag/v0.1.0" {
		t.Fatalf("receipt metadata = %+v", receipt)
	}
	if receipt.ChecksumsAsset != "checksums.json" || receipt.ChecksumsSHA256 != hashBytes(checksumsData) ||
		receipt.SHA256SUMSAsset != "SHA256SUMS" || receipt.SHA256SUMSHA256 != hashBytes(sumsData) {
		t.Fatalf("receipt checksums = %+v", receipt)
	}
	if receipt.Manifest != (fileInfo{File: manifestFileName("0.1.0"), SHA256: hashBytes(manifestData)}) ||
		receipt.Signature != (fileInfo{File: signatureFileName("0.1.0"), SHA256: hashBytes(signatureData)}) {
		t.Fatalf("receipt manifest/signature = %+v / %+v", receipt.Manifest, receipt.Signature)
	}
	if receipt.SBOM != checksums.SBOM || receipt.Provenance != checksums.Provenance {
		t.Fatalf("receipt attestations = %+v / %+v", receipt.SBOM, receipt.Provenance)
	}
	if receipt.Signer.Kind != signer.Kind || receipt.Signer.ID != signer.ID || receipt.Signer.Issuer != signer.Issuer {
		t.Fatalf("receipt signer = %+v", receipt.Signer)
	}
	if receipt.TrustRootSHA256 != hashBytes(rootData) {
		t.Fatalf("receipt trust root digest = %q", receipt.TrustRootSHA256)
	}
	if len(receipt.Artifacts) != 8 {
		t.Fatalf("receipt artifacts = %d, want 8", len(receipt.Artifacts))
	}
	receiptData, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	receiptData = append(receiptData, '\n')
	for _, hostPath := range []string{outDir, rootPath} {
		if strings.Contains(string(receiptData), hostPath) {
			t.Errorf("receipt contains host-specific path %q", hostPath)
		}
	}
	second, err := verifySignedRelease(outDir, rootPath)
	if err != nil {
		t.Fatal(err)
	}
	secondData, err := json.MarshalIndent(second, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	secondData = append(secondData, '\n')
	if !bytes.Equal(receiptData, secondData) {
		t.Fatal("verification receipt is not deterministic")
	}

	receiptPath := filepath.Join(t.TempDir(), "release-receipt.json")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"-verify", outDir, "-trust-root", rootPath, "-receipt", receiptPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("verify with receipt = exit %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	fileData, err := os.ReadFile(receiptPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(fileData, receiptData) {
		t.Fatal("receipt file differs from deterministic receipt bytes")
	}
	var parsed releaseReceipt
	if err := decodeStrictJSON(fileData, &parsed, "release receipt"); err != nil {
		t.Fatal(err)
	}
	if parsed.Version != receipt.Version || !parsed.Verified {
		t.Fatalf("parsed receipt = %+v", parsed)
	}
}

func TestReleaseSignatureDoesNotChangeArtifactDigest(t *testing.T) {
	outDir, _ := buildAttestedRelease(t)
	before := map[string]string{}
	entries, err := os.ReadDir(outDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		digest, err := hashFile(filepath.Join(outDir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		before[entry.Name()] = digest
	}
	if len(before) != 10 {
		t.Fatalf("unsigned release files = %d, want 10", len(before))
	}
	privateKey := testReleaseKey(0x55)
	signer := testReleaseSigner(releaseprototype.SignerKindOrganization)
	if err := signReleaseDir(outDir, signer, privateKey); err != nil {
		t.Fatalf("signReleaseDir() error = %v", err)
	}
	entries, err = os.ReadDir(outDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 12 {
		t.Fatalf("signed release files = %d, want 12", len(entries))
	}
	for name, want := range before {
		// Signing records the signing job identity, signing stack and signer in
		// provenance, so provenance and checksums are rebound; archives, SBOM and
		// SHA256SUMS must keep their digests.
		if name == checksumsFile || name == provenanceFileName("0.1.0") {
			continue
		}
		got, err := hashFile(filepath.Join(outDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("signing changed %s digest: %s != %s", name, got, want)
		}
	}
	for _, name := range []string{manifestFileName("0.1.0"), signatureFileName("0.1.0")} {
		digest, err := hashFile(filepath.Join(outDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if digest == "" {
			t.Errorf("signed release file %s has no digest", name)
		}
	}
	manifestData, err := os.ReadFile(filepath.Join(outDir, manifestFileName("0.1.0")))
	if err != nil {
		t.Fatal(err)
	}
	var manifest releaseprototype.ReleaseManifest
	if err := decodeStrictJSON(manifestData, &manifest, "release manifest"); err != nil {
		t.Fatal(err)
	}
	for _, artifact := range manifest.Artifacts {
		actual, err := hashFile(filepath.Join(outDir, artifact.Name))
		if err != nil {
			t.Fatal(err)
		}
		if actual != artifact.SHA256 {
			t.Errorf("manifest artifact %s digest = %s, actual = %s", artifact.Name, artifact.SHA256, actual)
		}
		if artifact.Name == provenanceFileName("0.1.0") {
			continue
		}
		if before[artifact.Name] != artifact.SHA256 {
			t.Errorf("manifest artifact %s digest = %s, pre-sign digest = %s", artifact.Name, artifact.SHA256, before[artifact.Name])
		}
	}
	rootPath := writeTrustRootFixture(t, testHybridTrustRoot(testReleasePublicKey(privateKey)))
	if _, err := verifySignedRelease(outDir, rootPath); err != nil {
		t.Fatalf("verifySignedRelease() error = %v", err)
	}
}
