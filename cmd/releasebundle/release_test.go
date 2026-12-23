//go:build releasebundle

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dostark/provright/internal/corpus"
	releaseprototype "github.com/dostark/provright/internal/releaseprototype"
)

func buildSignedV030Release(t *testing.T) (string, string) {
	t.Helper()
	corpusDir := writeReleaseCorpusFixture(t)
	pluginPath := stubPluginDLL(t)
	outDir := t.TempDir()
	cfg := newReleaseConfig(t, outDir, corpusDir, pluginPath)
	cfg.Version = "0.3.0"
	cfg.Tag = "v0.3.0"
	cfg.BuildMetadata.Reproducible = true
	if err := buildRelease(cfg); err != nil {
		t.Fatalf("buildRelease(0.3.0) error = %v", err)
	}
	privateKey := testReleaseKey(0x63)
	signer := testReleaseSigner(releaseprototype.SignerKindOrganization)
	if err := signReleaseDir(outDir, signer, privateKey); err != nil {
		t.Fatalf("signReleaseDir(0.3.0) error = %v", err)
	}
	rootPath := writeTrustRootFixture(t, testHybridTrustRoot(testReleasePublicKey(privateKey)))
	return outDir, rootPath
}

func TestReleaseWorkflowPermissionsAndEnvironment(t *testing.T) {
	root := releaseRepoRoot(t)
	data, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	workflow := string(data)
	if !strings.Contains(workflow, "permissions:\n  contents: read\n") {
		t.Error("release workflow lacks top-level read-only permissions")
	}
	if strings.Contains(workflow, "write-all") {
		t.Error("release workflow uses write-all permissions")
	}
	if strings.Contains(workflow, "pull_request") || strings.Contains(workflow, "pull_request_target") {
		t.Error("release workflow is triggered by pull requests")
	}
	if !strings.Contains(workflow, "tags:") || !strings.Contains(workflow, `- "v*"`) {
		t.Error("release workflow is not restricted to version tag pushes")
	}
	jobs := []string{"test", "reproducibility", "build", "sign", "publish"}
	blocks := map[string]string{}
	for _, job := range jobs {
		blocks[job] = workflowJobBlock(t, workflow, job)
		if strings.Contains(blocks[job], "write-all") {
			t.Errorf("%s job uses write-all permissions", job)
		}
	}
	if !strings.Contains(blocks["reproducibility"], "needs: test") ||
		!strings.Contains(blocks["build"], "needs: reproducibility") ||
		!strings.Contains(blocks["sign"], "needs: build") ||
		!strings.Contains(blocks["publish"], "needs: sign") {
		t.Error("release workflow jobs do not form test -> reproducibility -> build -> sign -> publish chain")
	}
	for _, job := range jobs {
		block := blocks[job]
		if !strings.Contains(block, "    permissions:\n      contents: read") &&
			!strings.Contains(block, "    permissions:\n      contents: write") {
			t.Errorf("%s job lacks explicit permissions", job)
		}
	}
	if !strings.Contains(blocks["test"], "    permissions:\n      contents: read\n") ||
		!strings.Contains(blocks["reproducibility"], "    permissions:\n      contents: read\n") ||
		!strings.Contains(blocks["build"], "    permissions:\n      contents: read\n") {
		t.Error("test, reproducibility, or build job does not have read-only contents permission")
	}
	if !strings.Contains(blocks["sign"], "    permissions:\n      contents: read\n") {
		t.Error("sign job does not have minimal contents read permissions")
	}
	if strings.Contains(blocks["sign"], "id-token: write") {
		t.Error("sign job requests OIDC id-token for organization key signing")
	}
	if strings.Contains(blocks["sign"], "contents: write") {
		t.Error("sign job has contents write permission")
	}
	if !strings.Contains(blocks["publish"], "    permissions:\n      contents: write\n") ||
		strings.Contains(blocks["publish"], "id-token: write") {
		t.Error("publish job does not have minimal contents write permission")
	}
	if !strings.Contains(blocks["sign"], "environment: release-signing") {
		t.Error("sign job does not use protected release-signing environment")
	}
	if !strings.Contains(blocks["publish"], "environment: release-publish") {
		t.Error("publish job does not use protected release-publish environment")
	}
	if !strings.Contains(blocks["sign"], "github.ref_type == 'tag'") ||
		!strings.Contains(blocks["publish"], "github.ref_type == 'tag'") {
		t.Error("sign or publish job is not restricted to tag refs")
	}
	if strings.Contains(blocks["test"], "secrets.") || strings.Contains(blocks["reproducibility"], "secrets.") ||
		strings.Contains(blocks["build"], "secrets.") || strings.Contains(blocks["publish"], "secrets.") {
		t.Error("secrets are referenced outside the sign job")
	}
	if !strings.Contains(blocks["sign"], "secrets.PROVRIGHT_RELEASE_SIGNING_KEY") {
		t.Error("sign job lacks signing secret reference")
	}
	if !strings.Contains(blocks["publish"], "vars.PROVRIGHT_TRUST_ROOT") {
		t.Error("publish job does not use the configured public trust root")
	}
	if !strings.Contains(blocks["sign"], "-sign dist") ||
		!strings.Contains(blocks["sign"], "-signing-key-file") ||
		!strings.Contains(blocks["sign"], "rm -f") {
		t.Error("sign job does not sign with a protected temporary key and clean it up")
	}
	if !strings.Contains(blocks["sign"], "-signer-kind organization") &&
		!strings.Contains(blocks["sign"], "PROVRIGHT_SIGNER_KIND: organization") {
		t.Error("sign job does not use organization key semantics")
	}
	if strings.Contains(blocks["publish"], "-sign ") || strings.Contains(blocks["publish"], "signing-key-file") {
		t.Error("publish job has signing capability")
	}
	verifyIndex := strings.Index(blocks["publish"], "go run ./cmd/releasebundle -verify dist -trust-root")
	publishIndex := strings.Index(blocks["publish"], "gh release create")
	if verifyIndex < 0 || publishIndex < 0 || verifyIndex > publishIndex {
		t.Error("publish job does not verify the signed release offline before gh release create")
	}
	if !strings.Contains(blocks["publish"], "-receipt") || !strings.Contains(blocks["publish"], "--verify-tag") {
		t.Error("publish job does not generate a local receipt or verify the tag")
	}
	if strings.Count(workflow, "actions/checkout@") != strings.Count(workflow, "persist-credentials: false") {
		t.Error("release workflow checkout step keeps persisted credentials")
	}
	if !strings.Contains(blocks["reproducibility"], "GITHUB_REF_NAME#v") {
		t.Error("reproducibility job does not derive the release version from the tag")
	}
	for _, hardcoded := range []string{"0.1.0", "0.3.0"} {
		if strings.Contains(workflow, hardcoded) {
			t.Errorf("release workflow hardcodes version %s", hardcoded)
		}
	}
}

func TestReleaseNotesDocumentsOfflineVerification(t *testing.T) {
	root := releaseRepoRoot(t)
	notesData, err := os.ReadFile(filepath.Join(root, "docs", "releases", "v0.3.0.md"))
	if err != nil {
		t.Fatal(err)
	}
	notes := string(notesData)
	for _, want := range []string{
		"v0.3.0",
		"go run ./cmd/releasebundle -verify",
		"-trust-root trust-root.json",
		"-receipt release-receipt.json",
		"Go 1.27.5",
		".NET SDK 8.0.415",
		".NET runtime 8.0.21",
		"Dafny 4.11.0",
		"https://github.com/dostark/provright/.github/workflows/release.yml",
		"https://github.com/dostark/provright/.github/workflows/release.yml#job:sign",
		"organization:kms:release-key",
		"organization-key",
		"SPDX 2.3",
		"SLSA v1",
		"valid",
		"invalid",
		"unverifiable",
		"release-receipt.json",
		"-structural",
	} {
		if !strings.Contains(notes, want) {
			t.Errorf("v0.3.0 release notes lack %q", want)
		}
	}
	readmeData, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(readmeData), "docs/releases/v0.3.0.md") {
		t.Error("README does not link the v0.3.0 release notes")
	}
}

type consumerLockAsset struct {
	Archive  string            `json:"archive"`
	SHA256   string            `json:"sha256"`
	Binaries map[string]string `json:"binaries"`
}

type consumerLockPlugin struct {
	Archive   string `json:"archive"`
	SHA256    string `json:"sha256"`
	DLL       string `json:"dll"`
	DLLSHA256 string `json:"dll_sha256"`
}

type consumerLockCorpus struct {
	Archive string `json:"archive"`
	SHA256  string `json:"sha256"`
}

type consumerLock struct {
	Version         string                       `json:"version"`
	Tag             string                       `json:"tag"`
	DafnyVersion    string                       `json:"dafny_version"`
	SourceDateEpoch int64                        `json:"source_date_epoch"`
	BaseURL         string                       `json:"base_url"`
	Assets          map[string]consumerLockAsset `json:"assets"`
	Plugin          consumerLockPlugin           `json:"plugin"`
	Corpus          consumerLockCorpus           `json:"corpus"`
}

func TestConsumerWrapperStillWorks(t *testing.T) {
	outDir := buildLegacyFixture(t, "0.1.0", "v0.1.0", "dafnygate", [2]string{"dafnygate", "dafnygate-corpus"})
	checksumsData, err := os.ReadFile(filepath.Join(outDir, "checksums.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeLegacyChecksums(checksumsData); err != nil {
		t.Fatalf("decodeLegacyChecksums(old v0.1.0) error = %v", err)
	}
	if _, err := decodeChecksums(checksumsData); err == nil {
		t.Fatal("strict current decodeChecksums accepted the old 7-field checksums.json")
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(checksumsData, &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw) != 7 {
		t.Fatalf("legacy checksums.json fields = %d, want 7", len(raw))
	}
	lockRaw := map[string]json.RawMessage{
		"version":           raw["version"],
		"tag":               raw["tag"],
		"dafny_version":     raw["dafny_version"],
		"source_date_epoch": raw["source_date_epoch"],
		"base_url":          json.RawMessage(`"https://github.com/dostark/provright/releases/download/v0.1.0"`),
		"assets":            raw["assets"],
		"plugin":            raw["plugin"],
		"corpus":            raw["corpus"],
	}
	lockData, err := json.MarshalIndent(lockRaw, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	var lock consumerLock
	if err := decodeStrictJSON(append(lockData, '\n'), &lock, "consumer lock"); err != nil {
		t.Fatalf("legacy consumer lock decode of release fields: %v", err)
	}
	if lock.Version != "0.1.0" || lock.Tag != "v0.1.0" || lock.DafnyVersion != releaseDafnyVersion ||
		lock.SourceDateEpoch != testReleaseEpoch || len(lock.Assets) != len(supportedHosts) {
		t.Fatalf("consumer lock = %+v", lock)
	}
	tempRoot := t.TempDir()
	for _, host := range supportedHosts {
		asset := lock.Assets[host]
		if asset.Archive == "" || asset.SHA256 == "" || len(asset.Binaries) != 2 {
			t.Fatalf("consumer lock asset for %s = %+v", host, asset)
		}
		archivePath := filepath.Join(outDir, asset.Archive)
		digest, err := hashFile(archivePath)
		if err != nil {
			t.Fatal(err)
		}
		if digest != asset.SHA256 {
			t.Errorf("consumer lock %s archive digest mismatch", host)
		}
		extractDir := filepath.Join(tempRoot, strings.ReplaceAll(host, "/", "-"))
		if err := extractArchiveTo(archivePath, extractDir); err != nil {
			t.Fatal(err)
		}
		if err := checkExtractedLayout(extractDir, []string{"dafnygate", "dafnygate-corpus"}, false); err != nil {
			t.Fatal(err)
		}
		for _, binary := range []string{"dafnygate", "dafnygate-corpus"} {
			digest, err := hashFile(filepath.Join(extractDir, binary))
			if err != nil {
				t.Fatal(err)
			}
			if digest != asset.Binaries[binary] {
				t.Errorf("consumer lock %s %s digest mismatch", host, binary)
			}
		}
	}
	if lock.Plugin.Archive == "" || lock.Plugin.SHA256 == "" ||
		lock.Plugin.DLL != pluginDLLName || lock.Plugin.DLLSHA256 == "" ||
		lock.Corpus.Archive == "" || lock.Corpus.SHA256 == "" {
		t.Fatalf("consumer lock plugin/corpus = %+v / %+v", lock.Plugin, lock.Corpus)
	}
	pluginArchive, err := hashFile(filepath.Join(outDir, lock.Plugin.Archive))
	if err != nil {
		t.Fatal(err)
	}
	if pluginArchive != lock.Plugin.SHA256 {
		t.Error("consumer lock plugin archive digest mismatch")
	}
	pluginDir := filepath.Join(tempRoot, "plugin")
	if err := extractArchiveTo(filepath.Join(outDir, lock.Plugin.Archive), pluginDir); err != nil {
		t.Fatal(err)
	}
	if err := checkExtractedLayout(pluginDir, []string{pluginDLLName}, false); err != nil {
		t.Fatal(err)
	}
	pluginDLL, err := hashFile(filepath.Join(pluginDir, pluginDLLName))
	if err != nil {
		t.Fatal(err)
	}
	if pluginDLL != lock.Plugin.DLLSHA256 {
		t.Error("consumer lock plugin DLL digest mismatch")
	}
	corpusArchive, err := hashFile(filepath.Join(outDir, lock.Corpus.Archive))
	if err != nil {
		t.Fatal(err)
	}
	if corpusArchive != lock.Corpus.SHA256 {
		t.Error("consumer lock corpus archive digest mismatch")
	}
	corpusDir := filepath.Join(tempRoot, "corpus")
	if err := extractArchiveTo(filepath.Join(outDir, lock.Corpus.Archive), corpusDir); err != nil {
		t.Fatal(err)
	}
	if err := checkExtractedLayout(corpusDir, []string{"base", "cases", "MIGRATION.md"}, true); err != nil {
		t.Fatal(err)
	}
	if err := corpus.ValidateCorpus(corpusDir); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"-verify", outDir, "-structural"}, &stdout, &stderr); code != 0 {
		t.Fatalf("legacy structural verify = exit %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "release verification ok") {
		t.Errorf("legacy structural verify stdout = %q", stdout.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"-verify", outDir}, &stdout, &stderr); code != 1 {
		t.Fatalf("plain -verify legacy release = exit %d stdout=%q stderr=%q, want fail-closed", code, stdout.String(), stderr.String())
	}
}

func TestReleaseAssetsMatchManifest(t *testing.T) {
	outDir, rootPath := buildSignedV030Release(t)
	expectedNames := []string{
		"provright-0.3.0-darwin-amd64.tar.gz",
		"provright-0.3.0-darwin-arm64.tar.gz",
		"provright-0.3.0-linux-amd64.tar.gz",
		"provright-0.3.0-linux-arm64.tar.gz",
		"provright-0.3.0-provenance.json",
		"provright-0.3.0-release-manifest.json",
		"provright-0.3.0-signature.json",
		"provright-0.3.0.spdx.json",
		"provright-corpus-0.3.0.tar.gz",
		"provright-plugin-0.3.0-dafny4.11.0.tar.gz",
		"checksums.json",
		"SHA256SUMS",
	}
	slices.Sort(expectedNames)
	entries, err := os.ReadDir(outDir)
	if err != nil {
		t.Fatal(err)
	}
	actualNames := make([]string, 0, len(entries))
	for _, entry := range entries {
		actualNames = append(actualNames, entry.Name())
	}
	if !slices.Equal(actualNames, expectedNames) {
		t.Fatalf("release assets = %v, want %v", actualNames, expectedNames)
	}
	checksumsData, err := os.ReadFile(filepath.Join(outDir, "checksums.json"))
	if err != nil {
		t.Fatal(err)
	}
	checksums, err := decodeChecksums(checksumsData)
	if err != nil {
		t.Fatal(err)
	}
	sumsData, err := os.ReadFile(filepath.Join(outDir, "SHA256SUMS"))
	if err != nil {
		t.Fatal(err)
	}
	manifestData, err := os.ReadFile(filepath.Join(outDir, manifestFileName("0.3.0")))
	if err != nil {
		t.Fatal(err)
	}
	var manifest releaseprototype.ReleaseManifest
	if err := decodeStrictJSON(manifestData, &manifest, "release manifest"); err != nil {
		t.Fatal(err)
	}
	if manifest.Version != "0.3.0" || manifest.Tag != "v0.3.0" ||
		manifest.TagCommit != testReproducibleRevision ||
		manifest.ChecksumsSHA256 != hashBytes(checksumsData) ||
		manifest.SHA256SUMSHA256 != hashBytes(sumsData) ||
		len(manifest.Artifacts) != 8 {
		t.Fatalf("manifest = %+v", manifest)
	}
	for _, artifact := range manifest.Artifacts {
		digest, err := hashFile(filepath.Join(outDir, artifact.Name))
		if err != nil {
			t.Fatal(err)
		}
		if digest != artifact.SHA256 {
			t.Errorf("manifest artifact %s digest = %s, actual = %s", artifact.Name, artifact.SHA256, digest)
		}
	}
	if checksums.Version != "0.3.0" || checksums.Tag != "v0.3.0" ||
		checksums.SBOM.File != "provright-0.3.0.spdx.json" ||
		checksums.Provenance.File != "provright-0.3.0-provenance.json" {
		t.Fatalf("checksums = %+v", checksums)
	}
	if report := verifyOfflineRelease(outDir, rootPath); report.Status != offlineStatusValid || len(report.Reasons) != 0 {
		t.Fatalf("offline report = %+v", report)
	}
}

func TestReleaseVerificationFreshMachine(t *testing.T) {
	outDir, rootPath := buildSignedV030Release(t)
	freshRoot := t.TempDir()
	downloaded := filepath.Join(freshRoot, "download")
	copyReleaseDir(t, outDir, downloaded)
	rootData, err := os.ReadFile(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	copiedRoot := filepath.Join(freshRoot, "trust-root.json")
	if err := os.WriteFile(copiedRoot, rootData, archiveMode); err != nil {
		t.Fatal(err)
	}
	receiptPath := filepath.Join(freshRoot, "release-receipt.json")
	t.Chdir(freshRoot)
	for _, key := range []string{
		"PROVRIGHT_DAFNY", "PROVRIGHT_DAFNY_HOME", "PROVRIGHT_DOTNET", "DOTNET_ROOT",
	} {
		t.Setenv(key, "")
	}
	t.Setenv("PATH", "")
	var stdout, stderr bytes.Buffer
	code := Run([]string{"-verify", downloaded, "-trust-root", copiedRoot, "-receipt", receiptPath}, &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("fresh machine verify = exit %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	var report offlineVerificationReport
	if err := decodeStrictJSON(stdout.Bytes(), &report, "offline verification report"); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	if report.Status != offlineStatusValid || report.Version != "0.3.0" || len(report.Reasons) != 0 {
		t.Fatalf("fresh machine report = %+v", report)
	}
	receiptData, err := os.ReadFile(receiptPath)
	if err != nil {
		t.Fatal(err)
	}
	var receipt releaseReceipt
	if err := decodeStrictJSON(receiptData, &receipt, "release receipt"); err != nil {
		t.Fatal(err)
	}
	if !receipt.Verified || receipt.Version != "0.3.0" || receipt.Tag != "v0.3.0" ||
		receipt.Manifest.File != manifestFileName("0.3.0") ||
		receipt.Signature.File != signatureFileName("0.3.0") {
		t.Fatalf("fresh machine receipt = %+v", receipt)
	}
	if second := verifyOfflineRelease(downloaded, copiedRoot); second.Status != offlineStatusValid {
		t.Fatalf("fresh machine second report = %+v", second)
	}
}
