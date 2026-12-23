//go:build releasebundle

package main

import (
	"bytes"
	"encoding/json"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	releaseprototype "github.com/dostark/provright/internal/releaseprototype"
)

func runOfflineVerifyCLI(t *testing.T, dir, rootPath string) (int, []byte, string, offlineVerificationReport) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run([]string{"-verify", dir, "-trust-root", rootPath}, &stdout, &stderr)
	var report offlineVerificationReport
	if stdout.Len() > 0 {
		if err := decodeStrictJSON(stdout.Bytes(), &report, "offline verification report"); err != nil {
			t.Fatalf("decode offline report from stdout=%q: %v", stdout.String(), err)
		}
	}
	return code, stdout.Bytes(), stderr.String(), report
}

func offlineReasons(report offlineVerificationReport) string {
	return strings.Join(report.Reasons, "\n")
}

func TestOfflineVerifierAcceptsValidRelease(t *testing.T) {
	outDir, _, _, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	report := verifyOfflineRelease(outDir, rootPath)
	if report.SchemaVersion != offlineReportSchemaVersion || report.Status != offlineStatusValid || len(report.Reasons) != 0 {
		t.Fatalf("offline report = %+v", report)
	}
	if report.Version != "0.1.0" || report.Tag != "v0.1.0" ||
		report.TagCommit != testReproducibleRevision ||
		report.DafnyVersion != releaseDafnyVersion ||
		report.SourceDateEpoch != testReleaseEpoch ||
		report.SourceRevision != testReproducibleRevision {
		t.Fatalf("offline report metadata = %+v", report)
	}
	if report.Signer == nil || report.Signer.Kind != releaseprototype.SignerKindOrganization ||
		report.Signer.ID != testReleaseOrgSignerID || report.Signer.Issuer != "" {
		t.Fatalf("offline report signer = %+v", report.Signer)
	}
	code, stdout, stderr, cliReport := runOfflineVerifyCLI(t, outDir, rootPath)
	if code != 0 || stderr != "" || cliReport.Status != offlineStatusValid || len(cliReport.Reasons) != 0 {
		t.Fatalf("offline CLI = code %d stdout=%q stderr=%q report=%+v", code, stdout, stderr, cliReport)
	}

	rootData, err := os.ReadFile(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	rootDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(rootDir, "trust-root.json"), rootData, archiveMode); err != nil {
		t.Fatal(err)
	}
	dirReport := verifyOfflineRelease(outDir, rootDir)
	if dirReport.Status != offlineStatusValid {
		t.Fatalf("offline report with trust-root directory = %+v", dirReport)
	}

	var missingRootStdout, missingRootStderr bytes.Buffer
	missingCode := Run([]string{"-verify", outDir}, &missingRootStdout, &missingRootStderr)
	var missingRootReport offlineVerificationReport
	if err := decodeStrictJSON(missingRootStdout.Bytes(), &missingRootReport, "offline verification report"); err != nil {
		t.Fatalf("decode signed verify without trust root: %v (stdout=%q stderr=%q)", err, missingRootStdout.String(), missingRootStderr.String())
	}
	if missingCode != 1 || missingRootReport.Status != offlineStatusUnverifiable ||
		!strings.Contains(offlineReasons(missingRootReport), "trust root") {
		t.Fatalf("signed verify without trust root = code %d report=%+v", missingCode, missingRootReport)
	}
}

func TestOfflineVerifierRejectsMissingAsset(t *testing.T) {
	outDir, _, _, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	missing := "provright-0.1.0-linux-amd64.tar.gz"
	if err := os.Remove(filepath.Join(outDir, missing)); err != nil {
		t.Fatal(err)
	}
	report := verifyOfflineRelease(outDir, rootPath)
	if report.Status != offlineStatusInvalid ||
		!strings.Contains(offlineReasons(report), "missing asset") ||
		!strings.Contains(offlineReasons(report), missing) {
		t.Fatalf("offline report = %+v", report)
	}
	code, stdout, _, cliReport := runOfflineVerifyCLI(t, outDir, rootPath)
	if code != 1 || cliReport.Status != offlineStatusInvalid || !strings.Contains(string(stdout), "missing asset") || len(cliReport.Reasons) == 0 {
		t.Fatalf("offline CLI = code %d stdout=%q report=%+v", code, stdout, cliReport)
	}
}

func TestOfflineVerifierRejectsExtraAsset(t *testing.T) {
	outDir, _, _, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	extra := "provright-0.1.0-extra.tar.gz"
	if err := os.WriteFile(filepath.Join(outDir, extra), []byte("extra\n"), archiveMode); err != nil {
		t.Fatal(err)
	}
	report := verifyOfflineRelease(outDir, rootPath)
	if report.Status != offlineStatusInvalid ||
		!strings.Contains(offlineReasons(report), "extra asset") ||
		!strings.Contains(offlineReasons(report), extra) {
		t.Fatalf("offline report = %+v", report)
	}
	code, _, _, cliReport := runOfflineVerifyCLI(t, outDir, rootPath)
	if code != 1 || cliReport.Status != offlineStatusInvalid {
		t.Fatalf("offline CLI = code %d report=%+v", code, cliReport)
	}
}

func TestOfflineVerifierRejectsDigestMismatch(t *testing.T) {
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
	report := verifyOfflineRelease(outDir, rootPath)
	if report.Status != offlineStatusInvalid || !strings.Contains(offlineReasons(report), "digest mismatch") {
		t.Fatalf("offline report = %+v", report)
	}
	code, _, _, cliReport := runOfflineVerifyCLI(t, outDir, rootPath)
	if code != 1 || cliReport.Status != offlineStatusInvalid {
		t.Fatalf("offline CLI = code %d report=%+v", code, cliReport)
	}
}

func TestOfflineVerifierRejectsSignatureMismatch(t *testing.T) {
	outDir, _, _, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	signaturePath := filepath.Join(outDir, signatureFileName("0.1.0"))
	data, err := os.ReadFile(signaturePath)
	if err != nil {
		t.Fatal(err)
	}
	var bundle releaseprototype.SignatureBundle
	if err := decodeStrictJSON(data, &bundle, "signature bundle"); err != nil {
		t.Fatal(err)
	}
	bundle.Signature[0] ^= 0xff
	data, err = json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(signaturePath, data, archiveMode); err != nil {
		t.Fatal(err)
	}
	report := verifyOfflineRelease(outDir, rootPath)
	if report.Status != offlineStatusInvalid || !strings.Contains(offlineReasons(report), "signature") {
		t.Fatalf("offline report = %+v", report)
	}
	code, _, _, cliReport := runOfflineVerifyCLI(t, outDir, rootPath)
	if code != 1 || cliReport.Status != offlineStatusInvalid {
		t.Fatalf("offline CLI = code %d report=%+v", code, cliReport)
	}
}

func TestOfflineVerifierRejectsSBOMMismatch(t *testing.T) {
	outDir, _, _, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	checksums := loadReleaseChecksums(t, outDir)
	sbomPath := filepath.Join(outDir, checksums.SBOM.File)
	data, err := os.ReadFile(sbomPath)
	if err != nil {
		t.Fatal(err)
	}
	mutated := bytes.Replace(data, []byte(`"spdxVersion": "SPDX-2.3"`), []byte(`"spdxVersion": "SPDX-2.2"`), 1)
	if bytes.Equal(mutated, data) {
		t.Fatal("SBOM fixture did not contain expected SPDX version")
	}
	if err := os.WriteFile(sbomPath, mutated, archiveMode); err != nil {
		t.Fatal(err)
	}
	report := verifyOfflineRelease(outDir, rootPath)
	if report.Status != offlineStatusInvalid || !strings.Contains(offlineReasons(report), "SBOM") {
		t.Fatalf("offline report = %+v", report)
	}
	code, _, _, cliReport := runOfflineVerifyCLI(t, outDir, rootPath)
	if code != 1 || cliReport.Status != offlineStatusInvalid {
		t.Fatalf("offline CLI = code %d report=%+v", code, cliReport)
	}
}

func TestOfflineVerifierRejectsProvenanceMismatch(t *testing.T) {
	outDir, _, _, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	checksums := loadReleaseChecksums(t, outDir)
	provenancePath := filepath.Join(outDir, checksums.Provenance.File)
	data, err := os.ReadFile(provenancePath)
	if err != nil {
		t.Fatal(err)
	}
	statement, err := parseProvenance(data)
	if err != nil {
		t.Fatal(err)
	}
	statement.Subject[0].Digest["sha256"] = strings.Repeat("0", 64)
	data, err = json.MarshalIndent(statement, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(provenancePath, data, archiveMode); err != nil {
		t.Fatal(err)
	}
	report := verifyOfflineRelease(outDir, rootPath)
	if report.Status != offlineStatusInvalid || !strings.Contains(offlineReasons(report), "provenance") {
		t.Fatalf("offline report = %+v", report)
	}
	code, _, _, cliReport := runOfflineVerifyCLI(t, outDir, rootPath)
	if code != 1 || cliReport.Status != offlineStatusInvalid {
		t.Fatalf("offline CLI = code %d report=%+v", code, cliReport)
	}
}

func TestOfflineVerifierRejectsCorpusMismatch(t *testing.T) {
	outDir, _, _, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	checksums := loadReleaseChecksums(t, outDir)
	corpusPath := filepath.Join(outDir, checksums.Corpus.Archive)
	data, err := os.ReadFile(corpusPath)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)-1] ^= 0xff
	if err := os.WriteFile(corpusPath, data, archiveMode); err != nil {
		t.Fatal(err)
	}
	report := verifyOfflineRelease(outDir, rootPath)
	if report.Status != offlineStatusInvalid ||
		!strings.Contains(strings.ToLower(offlineReasons(report)), "corpus") {
		t.Fatalf("offline report = %+v", report)
	}
	code, _, _, cliReport := runOfflineVerifyCLI(t, outDir, rootPath)
	if code != 1 || cliReport.Status != offlineStatusInvalid {
		t.Fatalf("offline CLI = code %d report=%+v", code, cliReport)
	}
}

func TestOfflineVerifierRejectsSymlinkedPath(t *testing.T) {
	outDir, _, _, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	t.Run("release_directory", func(t *testing.T) {
		link := filepath.Join(t.TempDir(), "release-link")
		if err := os.Symlink(outDir, link); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		report := verifyOfflineRelease(link, rootPath)
		if report.Status != offlineStatusInvalid || !strings.Contains(offlineReasons(report), "symlink") {
			t.Fatalf("offline report = %+v", report)
		}
		code, _, _, cliReport := runOfflineVerifyCLI(t, link, rootPath)
		if code != 1 || cliReport.Status != offlineStatusInvalid {
			t.Fatalf("offline CLI = code %d report=%+v", code, cliReport)
		}
	})
	t.Run("trust_root", func(t *testing.T) {
		link := filepath.Join(t.TempDir(), "trust-root-link.json")
		if err := os.Symlink(rootPath, link); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		report := verifyOfflineRelease(outDir, link)
		if report.Status != offlineStatusInvalid || !strings.Contains(offlineReasons(report), "symlink") {
			t.Fatalf("offline report = %+v", report)
		}
		code, _, _, cliReport := runOfflineVerifyCLI(t, outDir, link)
		if code != 1 || cliReport.Status != offlineStatusInvalid {
			t.Fatalf("offline CLI = code %d report=%+v", code, cliReport)
		}
	})
	t.Run("asset", func(t *testing.T) {
		archiveName := "provright-0.1.0-linux-amd64.tar.gz"
		archivePath := filepath.Join(outDir, archiveName)
		data, err := os.ReadFile(archivePath)
		if err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(t.TempDir(), archiveName)
		if err := os.WriteFile(target, data, archiveMode); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(archivePath); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, archivePath); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		report := verifyOfflineRelease(outDir, rootPath)
		if report.Status != offlineStatusInvalid || !strings.Contains(offlineReasons(report), "symlink") {
			t.Fatalf("offline report = %+v", report)
		}
		code, _, _, cliReport := runOfflineVerifyCLI(t, outDir, rootPath)
		if code != 1 || cliReport.Status != offlineStatusInvalid {
			t.Fatalf("offline CLI = code %d report=%+v", code, cliReport)
		}
	})
}

func TestOfflineVerifierRejectsMalformedManifest(t *testing.T) {
	outDir, _, _, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	manifestPath := filepath.Join(outDir, manifestFileName("0.1.0"))
	if err := os.WriteFile(manifestPath, []byte(`{"schema_version": 1`), archiveMode); err != nil {
		t.Fatal(err)
	}
	report := verifyOfflineRelease(outDir, rootPath)
	if report.Status != offlineStatusInvalid || !strings.Contains(offlineReasons(report), "manifest") {
		t.Fatalf("offline report = %+v", report)
	}
	code, _, _, cliReport := runOfflineVerifyCLI(t, outDir, rootPath)
	if code != 1 || cliReport.Status != offlineStatusInvalid {
		t.Fatalf("offline CLI = code %d report=%+v", code, cliReport)
	}
}

func TestOfflineVerifierDeterministicReport(t *testing.T) {
	outDir, _, _, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	first := verifyOfflineRelease(outDir, rootPath)
	second := verifyOfflineRelease(outDir, rootPath)
	firstData, err := renderOfflineVerificationReport(first)
	if err != nil {
		t.Fatal(err)
	}
	secondData, err := renderOfflineVerificationReport(second)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(firstData, secondData) {
		t.Fatalf("offline report is not deterministic:\n%s\n%s", firstData, secondData)
	}
	copyDir := t.TempDir()
	copyReleaseDir(t, outDir, copyDir)
	copiedData, err := renderOfflineVerificationReport(verifyOfflineRelease(copyDir, rootPath))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(firstData, copiedData) {
		t.Fatalf("offline report depends on release path:\n%s\n%s", firstData, copiedData)
	}
	code, stdout1, stderr1, report1 := runOfflineVerifyCLI(t, outDir, rootPath)
	if code != 0 || stderr1 != "" || report1.Status != offlineStatusValid {
		t.Fatalf("offline CLI = code %d stdout=%q stderr=%q report=%+v", code, stdout1, stderr1, report1)
	}
	code, stdout2, stderr2, _ := runOfflineVerifyCLI(t, outDir, rootPath)
	if code != 0 || stderr2 != "" || !bytes.Equal(stdout1, stdout2) {
		t.Fatalf("offline CLI output not deterministic: code=%d stdout1=%q stdout2=%q stderr2=%q", code, stdout1, stdout2, stderr2)
	}
	for _, hostPath := range []string{outDir, rootPath} {
		if strings.Contains(string(stdout1), hostPath) {
			t.Errorf("offline report contains host path %q", hostPath)
		}
	}
}

func TestOfflineVerifierNoNetworkAccess(t *testing.T) {
	outDir, _, _, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	for _, key := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
		t.Setenv(key, "http://127.0.0.1:1")
	}
	t.Setenv("NO_PROXY", "")
	t.Setenv("no_proxy", "")
	report := verifyOfflineRelease(outDir, rootPath)
	if report.Status != offlineStatusValid {
		t.Fatalf("offline report with unreachable proxy = %+v", report)
	}
	code, stdout, stderr, cliReport := runOfflineVerifyCLI(t, outDir, rootPath)
	if code != 0 || stderr != "" || cliReport.Status != offlineStatusValid {
		t.Fatalf("offline CLI with unreachable proxy = code %d stdout=%q stderr=%q report=%+v", code, stdout, stderr, cliReport)
	}
	for _, name := range []string{"offline.go", "signing.go", "attestations.go"} {
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, importSpec := range file.Imports {
			path, err := strconv.Unquote(importSpec.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			if path == "net" || path == "net/http" || path == "os/exec" {
				t.Errorf("%s imports network or subprocess package %q in offline verification path", name, path)
			}
		}
	}
}
