//go:build releasebundle

package main

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	releaseprototype "github.com/dostark/provright/internal/releaseprototype"
)

func rewriteFile(t *testing.T, path string, rewrite func([]byte) []byte) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	updated := rewrite(data)
	if bytes.Equal(updated, data) {
		t.Fatalf("fixture rewrite did not change %s", path)
	}
	if err := os.WriteFile(path, updated, archiveMode); err != nil {
		t.Fatal(err)
	}
}

func duplicateJSONField(t *testing.T, data []byte, field string) []byte {
	t.Helper()
	needle := []byte(`"` + field + `"`)
	index := bytes.Index(data, needle)
	if index < 0 {
		t.Fatalf("JSON fixture lacks field %q: %s", field, data)
	}
	// Find the end of the first field value by locating the next comma or closing brace
	// after the colon, accounting for strings and simple scalar values.
	colon := bytes.IndexByte(data[index:], ':')
	if colon < 0 {
		t.Fatalf("JSON fixture field %q lacks colon", field)
	}
	valueStart := index + colon + 1
	for valueStart < len(data) && (data[valueStart] == ' ' || data[valueStart] == '\t' || data[valueStart] == '\n' || data[valueStart] == '\r') {
		valueStart++
	}
	if valueStart >= len(data) {
		t.Fatalf("JSON fixture field %q has no value", field)
	}
	valueEnd := valueStart
	if data[valueStart] == '"' {
		valueEnd++
		for valueEnd < len(data) {
			if data[valueEnd] == '\\' {
				valueEnd += 2
				continue
			}
			if data[valueEnd] == '"' {
				valueEnd++
				break
			}
			valueEnd++
		}
	} else {
		for valueEnd < len(data) && data[valueEnd] != ',' && data[valueEnd] != '}' && data[valueEnd] != ']' && data[valueEnd] != '\n' {
			valueEnd++
		}
		valueEnd = len(bytes.TrimRight(data[valueStart:valueEnd], " \t\r"))
		valueEnd += valueStart
	}
	duplicate := append([]byte{}, data[index:valueEnd]...)
	insert := make([]byte, 0, len(data)+len(duplicate)+2)
	insert = append(insert, data[:valueEnd]...)
	insert = append(insert, ',', ' ')
	insert = append(insert, duplicate...)
	insert = append(insert, data[valueEnd:]...)
	return insert
}

func TestTrustRootRejectsDuplicateRevokedKeys(t *testing.T) {
	outDir, _, signer, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	rootData, err := os.ReadFile(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	needle := []byte(`"revoked_keys": []`)
	if !bytes.Contains(rootData, needle) {
		t.Fatalf("trust root fixture lacks empty revoked_keys: %s", rootData)
	}
	replacement := []byte(`"revoked_keys": ["` + signer.ID + `"],
  "revoked_keys": []`)
	duplicated := bytes.Replace(rootData, needle, replacement, 1)
	rawRoot := filepath.Join(t.TempDir(), "duplicate-trust-root.json")
	if err := os.WriteFile(rawRoot, duplicated, archiveMode); err != nil {
		t.Fatal(err)
	}
	if _, err := verifySignedRelease(outDir, rawRoot); err == nil || !strings.Contains(strings.ToLower(err.Error()), "duplicate") {
		t.Fatalf("verifySignedRelease(duplicate revoked_keys) error = %v, want duplicate-key rejection", err)
	}
	report := verifyOfflineRelease(outDir, rawRoot)
	reasons := strings.ToLower(offlineReasons(report))
	if report.Status != offlineStatusInvalid || !strings.Contains(reasons, "duplicate") {
		t.Fatalf("offline report with duplicate revoked_keys = %+v", report)
	}
	code, stdout, _, cliReport := runOfflineVerifyCLI(t, outDir, rawRoot)
	if code != 1 || cliReport.Status != offlineStatusInvalid || !strings.Contains(strings.ToLower(string(stdout)), "duplicate") {
		t.Fatalf("offline CLI with duplicate revoked_keys = code %d stdout=%q report=%+v", code, stdout, cliReport)
	}
}

func TestReleaseJSONDecodersRejectDuplicateKeys(t *testing.T) {
	outDir, _, _, _ := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	checksumsData, err := os.ReadFile(filepath.Join(outDir, "checksums.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeChecksums(duplicateJSONField(t, checksumsData, "tag")); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "duplicate") {
		t.Fatalf("decodeChecksums(duplicate tag) error = %v, want duplicate-key rejection", err)
	}

	manifestData, err := os.ReadFile(filepath.Join(outDir, manifestFileName("0.1.0")))
	if err != nil {
		t.Fatal(err)
	}
	var manifest releaseprototype.ReleaseManifest
	if err := decodeStrictJSON(duplicateJSONField(t, manifestData, "schema_version"), &manifest, "release manifest"); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "duplicate") {
		t.Fatalf("decode manifest duplicate error = %v, want duplicate-key rejection", err)
	}

	signatureData, err := os.ReadFile(filepath.Join(outDir, signatureFileName("0.1.0")))
	if err != nil {
		t.Fatal(err)
	}
	var bundle releaseprototype.SignatureBundle
	if err := decodeStrictJSON(duplicateJSONField(t, signatureData, "schema_version"), &bundle, "signature bundle"); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "duplicate") {
		t.Fatalf("decode signature duplicate error = %v, want duplicate-key rejection", err)
	}

	sbomData, err := os.ReadFile(filepath.Join(outDir, sbomFileName("0.1.0")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseSBOM(duplicateJSONField(t, sbomData, "spdxVersion")); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "duplicate") {
		t.Fatalf("parseSBOM duplicate error = %v, want duplicate-key rejection", err)
	}

	provenanceData, err := os.ReadFile(filepath.Join(outDir, provenanceFileName("0.1.0")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseProvenance(duplicateJSONField(t, provenanceData, "_type")); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "duplicate") {
		t.Fatalf("parseProvenance duplicate error = %v, want duplicate-key rejection", err)
	}
}

func TestOfflineVerifierRejectsSymlinkedParentAndTrailingSlash(t *testing.T) {
	outDir, _, _, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	base := t.TempDir()
	realParent := filepath.Join(base, "real", "nested")
	if err := os.MkdirAll(realParent, dirMode); err != nil {
		t.Fatal(err)
	}
	parentCopy := filepath.Join(realParent, "release")
	copyReleaseDir(t, outDir, parentCopy)
	parentLink := filepath.Join(base, "parent-link")
	if err := os.Symlink(filepath.Join(base, "real"), parentLink); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	report := verifyOfflineRelease(filepath.Join(parentLink, "nested", "release"), rootPath)
	if report.Status != offlineStatusInvalid || !strings.Contains(strings.ToLower(offlineReasons(report)), "symlink") {
		t.Fatalf("symlinked parent report = %+v", report)
	}

	releaseLink := filepath.Join(base, "release-link")
	if err := os.Symlink(outDir, releaseLink); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{releaseLink + "/", releaseLink + "///", releaseLink + "/."} {
		report := verifyOfflineRelease(dir, rootPath)
		if report.Status != offlineStatusInvalid || !strings.Contains(strings.ToLower(offlineReasons(report)), "symlink") {
			t.Fatalf("trailing-slash symlink report for %q = %+v", dir, report)
		}
		code, _, _, cliReport := runOfflineVerifyCLI(t, dir, rootPath)
		if code != 1 || cliReport.Status != offlineStatusInvalid || !strings.Contains(strings.ToLower(offlineReasons(cliReport)), "symlink") {
			t.Fatalf("trailing-slash symlink CLI for %q = code %d report=%+v", dir, code, cliReport)
		}
	}

	rootBase := t.TempDir()
	rootReal := filepath.Join(rootBase, "real-root")
	if err := os.MkdirAll(rootReal, dirMode); err != nil {
		t.Fatal(err)
	}
	rootData, err := os.ReadFile(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootReal, "trust-root.json"), rootData, archiveMode); err != nil {
		t.Fatal(err)
	}
	rootLink := filepath.Join(rootBase, "root-link")
	if err := os.Symlink(rootReal, rootLink); err != nil {
		t.Fatal(err)
	}
	report = verifyOfflineRelease(outDir, filepath.Join(rootLink, "trust-root.json"))
	if report.Status != offlineStatusInvalid || !strings.Contains(strings.ToLower(offlineReasons(report)), "symlink") {
		t.Fatalf("symlinked trust-root parent report = %+v", report)
	}
	report = verifyOfflineRelease(outDir, rootLink+"/")
	if report.Status != offlineStatusInvalid || !strings.Contains(strings.ToLower(offlineReasons(report)), "symlink") {
		t.Fatalf("symlinked trust-root directory trailing slash report = %+v", report)
	}
}

func TestSignAndReceiptRejectSymlinkedAncestors(t *testing.T) {
	outDir, _ := buildAttestedRelease(t)
	keyPath := writeSigningKeyFixture(t, testReleaseKey(0x61))
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	if err := os.MkdirAll(realDir, dirMode); err != nil {
		t.Fatal(err)
	}
	keyData, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realDir, "signing-key"), keyData, 0o600); err != nil {
		t.Fatal(err)
	}
	linkDir := filepath.Join(base, "link")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	releaseCopy := filepath.Join(t.TempDir(), "release")
	copyReleaseDir(t, outDir, releaseCopy)
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"-sign", releaseCopy,
		"-signing-key-file", filepath.Join(linkDir, "signing-key"),
		"-signer-kind", "organization",
		"-signer-id", testReleaseOrgSignerID,
	}, &stdout, &stderr)
	if code != 1 || !strings.Contains(strings.ToLower(stderr.String()), "symlink") {
		t.Fatalf("sign with symlinked key ancestor = exit %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}

	signedDir, _, _, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	receiptLinkDir := filepath.Join(base, "receipt-link")
	if err := os.Symlink(realDir, receiptLinkDir); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"-verify", signedDir,
		"-trust-root", rootPath,
		"-receipt", filepath.Join(receiptLinkDir, "receipt.json"),
	}, &stdout, &stderr)
	if code != 1 || !strings.Contains(strings.ToLower(stderr.String()), "symlink") {
		t.Fatalf("verify with symlinked receipt ancestor = exit %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if _, err := os.Lstat(filepath.Join(realDir, "receipt.json")); !os.IsNotExist(err) {
		t.Fatalf("verify wrote receipt through symlinked ancestor: %v", err)
	}
}

func TestReleaseVerifyRejectsSymlinksExtrasAndNonRegularEntries(t *testing.T) {
	baseOut, _ := buildAttestedRelease(t)
	archiveName := "provright-0.1.0-linux-amd64.tar.gz"
	symlinkOutside := filepath.Join(t.TempDir(), archiveName)
	if err := os.WriteFile(symlinkOutside, []byte("outside"), archiveMode); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		mutate func(t *testing.T, dir string)
		want   string
	}{
		{
			name: "symlinked_archive",
			mutate: func(t *testing.T, dir string) {
				path := filepath.Join(dir, archiveName)
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(symlinkOutside, path); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
			},
			want: "symlink",
		},
		{
			name: "symlinked_checksums",
			mutate: func(t *testing.T, dir string) {
				path := filepath.Join(dir, "checksums.json")
				target := filepath.Join(t.TempDir(), "checksums.json")
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(target, data, archiveMode); err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, path); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
			},
			want: "symlink",
		},
		{
			name: "extra_file",
			mutate: func(t *testing.T, dir string) {
				if err := os.WriteFile(filepath.Join(dir, "signing-key"), []byte("secret"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
			want: "extra asset",
		},
		{
			name: "extra_directory",
			mutate: func(t *testing.T, dir string) {
				if err := os.Mkdir(filepath.Join(dir, "nested"), dirMode); err != nil {
					t.Fatal(err)
				}
			},
			want: "not a regular file",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			copyReleaseDir(t, baseOut, dir)
			tc.mutate(t, dir)
			err := verifyRelease(dir)
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), tc.want) {
				t.Fatalf("verifyRelease() error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestSignRejectsUnsafeReleaseDirectories(t *testing.T) {
	keyPath := writeSigningKeyFixture(t, testReleaseKey(0x62))
	baseOut, _ := buildAttestedRelease(t)
	cases := []struct {
		name   string
		mutate func(t *testing.T, dir string)
		want   string
	}{
		{
			name: "extra_file",
			mutate: func(t *testing.T, dir string) {
				if err := os.WriteFile(filepath.Join(dir, "extra.txt"), []byte("extra\n"), archiveMode); err != nil {
					t.Fatal(err)
				}
			},
			want: "extra asset",
		},
		{
			name: "subdirectory",
			mutate: func(t *testing.T, dir string) {
				if err := os.Mkdir(filepath.Join(dir, "nested"), dirMode); err != nil {
					t.Fatal(err)
				}
			},
			want: "not a regular file",
		},
		{
			name: "signing_key_inside_release",
			mutate: func(t *testing.T, dir string) {
				data, err := os.ReadFile(keyPath)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "signing-key"), data, 0o600); err != nil {
					t.Fatal(err)
				}
			},
			want: "extra asset",
		},
		{
			name: "symlinked_archive",
			mutate: func(t *testing.T, dir string) {
				archive := "provright-0.1.0-linux-amd64.tar.gz"
				path := filepath.Join(dir, archive)
				target := filepath.Join(t.TempDir(), archive)
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(target, data, archiveMode); err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, path); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
			},
			want: "symlink",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			copyReleaseDir(t, baseOut, dir)
			tc.mutate(t, dir)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"-sign", dir,
				"-signing-key-file", keyPath,
				"-signer-kind", "organization",
				"-signer-id", testReleaseOrgSignerID,
			}, &stdout, &stderr)
			if code != 1 || !strings.Contains(strings.ToLower(stderr.String()), tc.want) {
				t.Fatalf("sign unsafe dir = exit %d stdout=%q stderr=%q, want %q", code, stdout.String(), stderr.String(), tc.want)
			}
		})
	}
}

func TestOfflineVerifierRejectsManifestTraversalWithoutDigestLeak(t *testing.T) {
	outDir, _, _, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	parent := t.TempDir()
	releaseDir := filepath.Join(parent, "release")
	copyReleaseDir(t, outDir, releaseDir)
	sentinel := filepath.Join(parent, "outside-secret.txt")
	sentinelData := []byte("synthetic outside sentinel bytes\n")
	if err := os.WriteFile(sentinel, sentinelData, archiveMode); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(releaseDir, manifestFileName("0.1.0"))
	manifestData, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest releaseprototype.ReleaseManifest
	if err := decodeStrictJSON(manifestData, &manifest, "release manifest"); err != nil {
		t.Fatal(err)
	}
	manifest.Artifacts[0].Name = "../outside-secret.txt"
	updated, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath, append(updated, '\n'), archiveMode); err != nil {
		t.Fatal(err)
	}
	report := verifyOfflineRelease(releaseDir, rootPath)
	reasons := offlineReasons(report)
	if report.Status != offlineStatusInvalid || !strings.Contains(reasons, "release manifest") {
		t.Fatalf("offline report = %+v", report)
	}
	sentinelDigest := hashBytes(sentinelData)
	if strings.Contains(reasons, sentinelDigest) {
		t.Fatalf("offline report leaked outside-file digest %s:\n%s", sentinelDigest, reasons)
	}
	if strings.Contains(reasons, "digest mismatch for ../outside-secret.txt") {
		t.Fatalf("offline verifier hashed outside file:\n%s", reasons)
	}
	code, stdout, _, _ := runOfflineVerifyCLI(t, releaseDir, rootPath)
	if code != 1 || strings.Contains(string(stdout), sentinelDigest) {
		t.Fatalf("offline CLI with traversal manifest = exit %d stdout=%q", code, stdout)
	}
}

func TestChecksumsRejectUnsafeAndNonCanonicalNames(t *testing.T) {
	outDir, _ := buildAttestedRelease(t)
	checksums := loadReleaseChecksums(t, outDir)
	mutate := func(t *testing.T, change func(*Checksums)) []byte {
		t.Helper()
		clone := checksums
		clone.Assets = map[string]assetInfo{}
		for host, asset := range checksums.Assets {
			binaries := map[string]string{}
			for name, digest := range asset.Binaries {
				binaries[name] = digest
			}
			asset.Binaries = binaries
			clone.Assets[host] = asset
		}
		change(&clone)
		data, err := json.MarshalIndent(clone, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		return append(data, '\n')
	}
	cases := []struct {
		name   string
		change func(*Checksums)
	}{
		{
			name: "version_traversal",
			change: func(c *Checksums) {
				c.Version = "../evil"
				c.Tag = "v../evil"
				c.SBOM.File = "provright-../evil.spdx.json"
				c.Provenance.File = "provright-../evil-provenance.json"
			},
		},
		{
			name: "tag_mismatch",
			change: func(c *Checksums) {
				c.Tag = "v9.9.9"
			},
		},
		{
			name: "archive_traversal",
			change: func(c *Checksums) {
				asset := c.Assets["linux/amd64"]
				asset.Archive = "../outside-secret.txt"
				c.Assets["linux/amd64"] = asset
			},
		},
		{
			name: "archive_absolute",
			change: func(c *Checksums) {
				asset := c.Assets["linux/amd64"]
				asset.Archive = "/tmp/outside"
				c.Assets["linux/amd64"] = asset
			},
		},
		{
			name: "archive_mismatched_version",
			change: func(c *Checksums) {
				asset := c.Assets["linux/amd64"]
				asset.Archive = "provright-9.9.9-linux-amd64.tar.gz"
				c.Assets["linux/amd64"] = asset
			},
		},
		{
			name: "duplicate_archive_name",
			change: func(c *Checksums) {
				asset := c.Assets["linux/arm64"]
				asset.Archive = c.Assets["linux/amd64"].Archive
				c.Assets["linux/arm64"] = asset
			},
		},
		{
			name: "plugin_traversal",
			change: func(c *Checksums) {
				c.Plugin.Archive = "../plugin.tar.gz"
			},
		},
		{
			name: "corpus_mismatch",
			change: func(c *Checksums) {
				c.Corpus.Archive = "provright-corpus-9.9.9.tar.gz"
			},
		},
		{
			name: "sbom_traversal",
			change: func(c *Checksums) {
				c.SBOM.File = "../sbom.json"
			},
		},
		{
			name: "provenance_mismatch",
			change: func(c *Checksums) {
				c.Provenance.File = "other-provenance.json"
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := decodeChecksums(mutate(t, tc.change)); err == nil {
				t.Fatalf("decodeChecksums() accepted %s", tc.name)
			}
		})
	}

	privateKey := testReleaseKey(0x63)
	signer := testReleaseSigner(releaseprototype.SignerKindOrganization)
	manifest := releaseprototype.ReleaseManifest{
		SchemaVersion:   releaseprototype.ManifestSchemaVersion,
		Version:         "0.1.0",
		Tag:             "v0.1.0",
		TagCommit:       testReproducibleRevision,
		DafnyVersion:    releaseDafnyVersion,
		SourceDateEpoch: testReleaseEpoch,
		ChecksumsSHA256: strings.Repeat("a", 64),
		SHA256SUMSHA256: strings.Repeat("b", 64),
		Attestations:    []string{"provenance", "sbom"},
		Artifacts: []releaseprototype.Artifact{
			{Name: "../outside-secret.txt", SHA256: strings.Repeat("c", 64)},
		},
		Signer: signer,
	}
	if _, err := releaseprototype.CanonicalManifest(manifest); err == nil {
		t.Fatal("CanonicalManifest() accepted a traversal artifact name")
	}
	_ = privateKey
}

func TestMetadataReadsRejectOversizedFiles(t *testing.T) {
	outDir, _, _, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	oversized := int64(2 << 20)
	cases := []struct {
		name   string
		path   func(t *testing.T, dir string) string
		trust  bool
		reason string
	}{
		{"checksums", func(t *testing.T, dir string) string { return filepath.Join(dir, "checksums.json") }, false, "checksums"},
		{"sha256sums", func(t *testing.T, dir string) string { return filepath.Join(dir, "SHA256SUMS") }, false, "SHA256SUMS"},
		{"manifest", func(t *testing.T, dir string) string { return filepath.Join(dir, manifestFileName("0.1.0")) }, false, "manifest"},
		{"signature", func(t *testing.T, dir string) string { return filepath.Join(dir, signatureFileName("0.1.0")) }, false, "signature"},
		{"sbom", func(t *testing.T, dir string) string { return filepath.Join(dir, sbomFileName("0.1.0")) }, false, "SBOM"},
		{"provenance", func(t *testing.T, dir string) string { return filepath.Join(dir, provenanceFileName("0.1.0")) }, false, "provenance"},
		{"trust_root", func(t *testing.T, dir string) string { return rootPath }, true, "trust root"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			copyReleaseDir(t, outDir, dir)
			root := rootPath
			path := tc.path(t, dir)
			if tc.trust {
				rootData, err := os.ReadFile(rootPath)
				if err != nil {
					t.Fatal(err)
				}
				padded := append(append([]byte{}, rootData...), bytes.Repeat([]byte(" "), int(oversized))...)
				root = filepath.Join(t.TempDir(), "trust-root.json")
				if err := os.WriteFile(root, padded, archiveMode); err != nil {
					t.Fatal(err)
				}
			} else {
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				padded := append(append([]byte{}, data...), bytes.Repeat([]byte(" "), int(oversized))...)
				if err := os.WriteFile(path, padded, archiveMode); err != nil {
					t.Fatal(err)
				}
			}
			report := verifyOfflineRelease(dir, root)
			reasons := strings.ToLower(offlineReasons(report))
			if report.Status != offlineStatusInvalid ||
				(!strings.Contains(reasons, "size") && !strings.Contains(reasons, "limit") && !strings.Contains(reasons, "large")) {
				t.Fatalf("offline report for oversized %s = %+v", tc.name, report)
			}
		})
	}

	keyPath := writeSigningKeyFixture(t, testReleaseKey(0x64))
	keyData, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	paddedKey := append(append([]byte{}, keyData...), bytes.Repeat([]byte(" "), int(oversized))...)
	if err := os.WriteFile(keyPath, paddedKey, 0o600); err != nil {
		t.Fatal(err)
	}
	releaseDir := t.TempDir()
	copyReleaseDir(t, outDir, releaseDir)
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"-sign", releaseDir,
		"-signing-key-file", keyPath,
		"-signer-kind", "organization",
		"-signer-id", testReleaseOrgSignerID,
	}, &stdout, &stderr)
	lower := strings.ToLower(stderr.String())
	if code != 1 || (!strings.Contains(lower, "size") && !strings.Contains(lower, "limit") && !strings.Contains(lower, "large")) {
		t.Fatalf("sign with oversized key = exit %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestPlainVerifyFailsClosedWhenSignedFilesRemoved(t *testing.T) {
	outDir, _, _, _ := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	for _, removed := range [][]string{
		{manifestFileName("0.1.0"), signatureFileName("0.1.0")},
		{signatureFileName("0.1.0")},
		{manifestFileName("0.1.0")},
	} {
		t.Run(strings.Join(removed, "_"), func(t *testing.T) {
			dir := t.TempDir()
			copyReleaseDir(t, outDir, dir)
			for _, name := range removed {
				if err := os.Remove(filepath.Join(dir, name)); err != nil {
					t.Fatal(err)
				}
			}
			var stdout, stderr bytes.Buffer
			code := Run([]string{"-verify", dir}, &stdout, &stderr)
			if code != 1 {
				t.Fatalf("plain -verify with %v removed = exit %d stdout=%q stderr=%q", removed, code, stdout.String(), stderr.String())
			}
			var report offlineVerificationReport
			if err := decodeStrictJSON(stdout.Bytes(), &report, "offline verification report"); err != nil {
				t.Fatalf("decode report: %v (stdout=%q stderr=%q)", err, stdout.String(), stderr.String())
			}
			reasons := offlineReasons(report)
			if report.Status != offlineStatusInvalid && report.Status != offlineStatusUnverifiable {
				t.Fatalf("report status = %+v", report)
			}
			if !strings.Contains(reasons, "release manifest") && !strings.Contains(reasons, "signature") &&
				!strings.Contains(reasons, "missing asset") {
				t.Fatalf("report lacks signed-file failure reason: %+v", report)
			}
		})
	}
	t.Run("renamed_signed_files", func(t *testing.T) {
		dir := t.TempDir()
		copyReleaseDir(t, outDir, dir)
		if err := os.Rename(filepath.Join(dir, manifestFileName("0.1.0")), filepath.Join(dir, "renamed-manifest.json")); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(filepath.Join(dir, signatureFileName("0.1.0")), filepath.Join(dir, "renamed-signature.json")); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		code := Run([]string{"-verify", dir}, &stdout, &stderr)
		if code != 1 {
			t.Fatalf("plain -verify with renamed signed files = exit %d stdout=%q", code, stdout.String())
		}
	})
}

func TestStructuralVerifyModeForUnsignedRelease(t *testing.T) {
	outDir, _ := buildAttestedRelease(t)
	var stdout, stderr bytes.Buffer
	code := Run([]string{"-verify", outDir, "-structural"}, &stdout, &stderr)
	if code != 0 || !strings.Contains(stdout.String(), "verification ok") {
		t.Fatalf("structural verify unsigned release = exit %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"-verify", outDir}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("plain -verify unsigned current release = exit %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"-verify", outDir, "-structural", "-trust-root", filepath.Join(t.TempDir(), "root.json")}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("-structural with -trust-root = exit %d, want usage error 2", code)
	}
}

func writeLegacyChecksums(t *testing.T, dir string, version, tag, prefix string, binaryNames [2]string) {
	t.Helper()
	checksums := loadReleaseChecksums(t, dir)
	legacy := struct {
		Version         string               `json:"version"`
		Tag             string               `json:"tag"`
		DafnyVersion    string               `json:"dafny_version"`
		SourceDateEpoch int64                `json:"source_date_epoch"`
		Assets          map[string]assetInfo `json:"assets"`
		Plugin          pluginInfo           `json:"plugin"`
		Corpus          corpusInfo           `json:"corpus"`
	}{
		Version:         version,
		Tag:             tag,
		DafnyVersion:    checksums.DafnyVersion,
		SourceDateEpoch: checksums.SourceDateEpoch,
		Assets:          map[string]assetInfo{},
		Plugin:          checksums.Plugin,
		Corpus:          checksums.Corpus,
	}
	for _, host := range supportedHosts {
		goos, goarch, _ := strings.Cut(host, "/")
		srcAsset := checksums.Assets[host]
		asset := assetInfo{
			Archive: prefix + "-" + version + "-" + goos + "-" + goarch + ".tar.gz",
			Binaries: map[string]string{
				binaryNames[0]: srcAsset.Binaries["provright"],
				binaryNames[1]: srcAsset.Binaries["provright-corpus"],
			},
		}
		srcArchive := filepath.Join(dir, srcAsset.Archive)
		dstArchive := filepath.Join(dir, asset.Archive)
		if srcArchive != dstArchive {
			if prefix == "dafnygate" {
				entries := readTarEntries(t, srcArchive)
				dataByName := map[string][]byte{}
				for _, entry := range entries {
					dataByName[entry.name] = entry.data
				}
				if err := os.Remove(srcArchive); err != nil {
					t.Fatal(err)
				}
				newEntries := []archiveEntry{
					{name: binaryNames[0], mode: binaryMode, data: dataByName["provright"]},
					{name: binaryNames[1], mode: binaryMode, data: dataByName["provright-corpus"]},
				}
				if err := writeTarball(dstArchive, newEntries, checksums.SourceDateEpoch); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.Rename(srcArchive, dstArchive); err != nil {
					t.Fatal(err)
				}
			}
		}
		digest, err := hashFile(dstArchive)
		if err != nil {
			t.Fatal(err)
		}
		asset.SHA256 = digest
		legacy.Assets[host] = asset
	}
	pluginSrc := filepath.Join(dir, checksums.Plugin.Archive)
	pluginDst := filepath.Join(dir, prefix+"-plugin-"+version+"-dafny"+releaseDafnyVersion+".tar.gz")
	if pluginSrc != pluginDst {
		if err := os.Rename(pluginSrc, pluginDst); err != nil {
			t.Fatal(err)
		}
	}
	legacy.Plugin.Archive = filepath.Base(pluginDst)
	pluginDigest, err := hashFile(pluginDst)
	if err != nil {
		t.Fatal(err)
	}
	legacy.Plugin.SHA256 = pluginDigest
	corpusSrc := filepath.Join(dir, checksums.Corpus.Archive)
	corpusDst := filepath.Join(dir, prefix+"-corpus-"+version+".tar.gz")
	if corpusSrc != corpusDst {
		if err := os.Rename(corpusSrc, corpusDst); err != nil {
			t.Fatal(err)
		}
	}
	legacy.Corpus.Archive = filepath.Base(corpusDst)
	corpusDigest, err := hashFile(corpusDst)
	if err != nil {
		t.Fatal(err)
	}
	legacy.Corpus.SHA256 = corpusDigest
	for _, name := range []string{checksums.SBOM.File, checksums.Provenance.File} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	data, err := json.MarshalIndent(legacy, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "checksums.json"), append(data, '\n'), archiveMode); err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, host := range supportedHosts {
		asset := legacy.Assets[host]
		lines = append(lines, asset.SHA256+"  "+asset.Archive)
	}
	lines = append(lines,
		legacy.Plugin.SHA256+"  "+legacy.Plugin.Archive,
		legacy.Corpus.SHA256+"  "+legacy.Corpus.Archive,
	)
	sort.Strings(lines)
	if err := os.WriteFile(filepath.Join(dir, "SHA256SUMS"), []byte(strings.Join(lines, "\n")+"\n"), archiveMode); err != nil {
		t.Fatal(err)
	}
}

func buildLegacyFixture(t *testing.T, version, tag, prefix string, binaryNames [2]string) string {
	t.Helper()
	corpusDir := writeReleaseCorpusFixture(t)
	pluginPath := stubPluginDLL(t)
	outDir := t.TempDir()
	cfg := newReleaseConfig(t, outDir, corpusDir, pluginPath)
	cfg.Version = version
	cfg.Tag = tag
	cfg.BuildMetadata.Reproducible = true
	if err := buildRelease(cfg); err != nil {
		t.Fatalf("buildRelease(%s) error = %v", version, err)
	}
	writeLegacyChecksums(t, outDir, version, tag, prefix, binaryNames)
	return outDir
}

func TestLegacyReleasesStructuralCompatibility(t *testing.T) {
	cases := []struct {
		version  string
		tag      string
		prefix   string
		binaries [2]string
	}{
		{"0.1.0", "v0.1.0", "dafnygate", [2]string{"dafnygate", "dafnygate-corpus"}},
		{"0.2.0", "v0.2.0", "provright", [2]string{"provright", "provright-corpus"}},
	}
	for _, tc := range cases {
		t.Run(tc.version, func(t *testing.T) {
			dir := buildLegacyFixture(t, tc.version, tc.tag, tc.prefix, tc.binaries)
			var stdout, stderr bytes.Buffer
			code := Run([]string{"-verify", dir, "-structural"}, &stdout, &stderr)
			if code != 0 || !strings.Contains(stdout.String(), "verification ok") {
				t.Fatalf("legacy structural verify = exit %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
			stdout.Reset()
			stderr.Reset()
			code = Run([]string{"-verify", dir}, &stdout, &stderr)
			if code != 1 {
				t.Fatalf("plain -verify legacy %s = exit %d stdout=%q stderr=%q", tc.version, code, stdout.String(), stderr.String())
			}
			var report offlineVerificationReport
			if err := decodeStrictJSON(stdout.Bytes(), &report, "offline verification report"); err != nil {
				t.Fatalf("decode legacy plain report: %v (stdout=%q stderr=%q)", err, stdout.String(), stderr.String())
			}
			if report.Status != offlineStatusInvalid {
				t.Fatalf("legacy plain report = %+v", report)
			}
			report = verifyOfflineRelease(dir, "")
			if report.Status != offlineStatusInvalid {
				t.Fatalf("legacy offline report = %+v", report)
			}
			if !strings.Contains(offlineReasons(report), "legacy") && !strings.Contains(offlineReasons(report), "schema") {
				t.Fatalf("legacy offline report lacks schema reason: %+v", report)
			}
		})
	}
}

func TestOfflineVerifierRejectsReceiptInReleaseDir(t *testing.T) {
	outDir, _, _, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	receiptPath := filepath.Join(t.TempDir(), "release-receipt.json")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"-verify", outDir, "-trust-root", rootPath, "-receipt", receiptPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("verify valid release with receipt = exit %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	receiptData, err := os.ReadFile(receiptPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outDir, "release-receipt.json"), receiptData, archiveMode); err != nil {
		t.Fatal(err)
	}
	report := verifyOfflineRelease(outDir, rootPath)
	if report.Status != offlineStatusInvalid ||
		!strings.Contains(offlineReasons(report), "extra asset: release-receipt.json") {
		t.Fatalf("offline report with receipt in release dir = %+v", report)
	}
}

func TestHostileTarArchivesRejected(t *testing.T) {
	baseOut, _ := buildAttestedRelease(t)
	cases := []struct {
		name  string
		write func(t *testing.T, path string)
		want  string
	}{
		{
			name: "traversal",
			write: func(t *testing.T, path string) {
				writeHostileTarGz(t, path, func(tw *tar.Writer) {
					writeTarEntry(t, tw, &tar.Header{Name: "../escape", Mode: 0o644, Size: 1, Typeflag: tar.TypeReg}, []byte("x"))
				})
			},
			want: "unsafe archive entry",
		},
		{
			name: "absolute",
			write: func(t *testing.T, path string) {
				writeHostileTarGz(t, path, func(tw *tar.Writer) {
					writeTarEntry(t, tw, &tar.Header{Name: "/abs", Mode: 0o644, Size: 1, Typeflag: tar.TypeReg}, []byte("x"))
				})
			},
			want: "unsafe archive entry",
		},
		{
			name: "dotdot_segment",
			write: func(t *testing.T, path string) {
				writeHostileTarGz(t, path, func(tw *tar.Writer) {
					writeTarEntry(t, tw, &tar.Header{Name: "a/../b", Mode: 0o644, Size: 1, Typeflag: tar.TypeReg}, []byte("x"))
				})
			},
			want: "unsafe archive entry",
		},
		{
			name: "symlink_entry",
			write: func(t *testing.T, path string) {
				writeHostileTarGz(t, path, func(tw *tar.Writer) {
					header := &tar.Header{Name: "link", Mode: 0o777, Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"}
					if err := tw.WriteHeader(header); err != nil {
						t.Fatal(err)
					}
				})
			},
			want: "not a regular file or directory",
		},
		{
			name: "hardlink_entry",
			write: func(t *testing.T, path string) {
				writeHostileTarGz(t, path, func(tw *tar.Writer) {
					header := &tar.Header{Name: "hard", Mode: 0o644, Typeflag: tar.TypeLink, Linkname: "provright"}
					if err := tw.WriteHeader(header); err != nil {
						t.Fatal(err)
					}
				})
			},
			want: "not a regular file or directory",
		},
		{
			name: "fifo_entry",
			write: func(t *testing.T, path string) {
				writeHostileTarGz(t, path, func(tw *tar.Writer) {
					header := &tar.Header{Name: "fifo", Mode: 0o644, Typeflag: tar.TypeFifo}
					if err := tw.WriteHeader(header); err != nil {
						t.Fatal(err)
					}
				})
			},
			want: "not a regular file or directory",
		},
		{
			name: "device_entry",
			write: func(t *testing.T, path string) {
				writeHostileTarGz(t, path, func(tw *tar.Writer) {
					header := &tar.Header{Name: "dev", Mode: 0o644, Typeflag: tar.TypeChar, Devmajor: 1, Devminor: 3}
					if err := tw.WriteHeader(header); err != nil {
						t.Fatal(err)
					}
				})
			},
			want: "not a regular file or directory",
		},
		{
			name: "duplicate_entry",
			write: func(t *testing.T, path string) {
				writeHostileTarGz(t, path, func(tw *tar.Writer) {
					writeTarEntry(t, tw, &tar.Header{Name: "provright", Mode: 0o755, Size: 1, Typeflag: tar.TypeReg}, []byte("a"))
					writeTarEntry(t, tw, &tar.Header{Name: "provright", Mode: 0o755, Size: 1, Typeflag: tar.TypeReg}, []byte("b"))
				})
			},
			want: "duplicate archive entry",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			copyReleaseDir(t, baseOut, dir)
			replaceHostArchive(t, dir, "linux/amd64", func(path string) { tc.write(t, path) })
			// Structural verification reads only checksums/SHA256SUMS and extracts
			// archives; drop the attestations binding to reach archive handling.
			checksums := loadReleaseChecksums(t, dir)
			_ = checksums
			err := verifyRelease(dir)
			// verifyRelease also checks attestations after extraction, so the hostile
			// archive must fail during extraction with the expected reason.
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("verifyRelease() error = %v, want %q", err, tc.want)
			}
		})
	}
}

func writeTarEntry(t *testing.T, tw *tar.Writer, header *tar.Header, data []byte) {
	t.Helper()
	if err := tw.WriteHeader(header); err != nil {
		t.Fatal(err)
	}
	if len(data) > 0 {
		if _, err := tw.Write(data); err != nil {
			t.Fatal(err)
		}
	}
}
