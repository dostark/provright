package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/dostark/provright/internal/corpus"
	releaseprototype "github.com/dostark/provright/internal/releaseprototype"
)

func rewriteProvenanceMap(t *testing.T, dir string, mutate func(map[string]any)) {
	t.Helper()
	checksums := loadReleaseChecksums(t, dir)
	path := filepath.Join(dir, checksums.Provenance.File)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	predicate := root["predicate"].(map[string]any)
	build := predicate["buildDefinition"].(map[string]any)
	internal := build["internalParameters"].(map[string]any)
	mutate(internal)
	updated, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(updated, '\n'), archiveMode); err != nil {
		t.Fatal(err)
	}
}

func rewriteReleaseProvenanceStruct(t *testing.T, dir string, mutate func(*provenanceStatement)) {
	t.Helper()
	checksums := loadReleaseChecksums(t, dir)
	path := filepath.Join(dir, checksums.Provenance.File)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	statement, err := parseProvenance(data)
	if err != nil {
		t.Fatal(err)
	}
	mutate(&statement)
	updated, err := json.MarshalIndent(statement, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(updated, '\n'), archiveMode); err != nil {
		t.Fatal(err)
	}
}

func rebindSignedRelease(t *testing.T, dir string, privateKey ed25519.PrivateKey, signer releaseprototype.Signer) {
	t.Helper()
	checksums := loadReleaseChecksums(t, dir)
	for _, host := range supportedHosts {
		asset := checksums.Assets[host]
		digest, err := hashFile(filepath.Join(dir, asset.Archive))
		if err != nil {
			t.Fatal(err)
		}
		asset.SHA256 = digest
		checksums.Assets[host] = asset
	}
	pluginDigest, err := hashFile(filepath.Join(dir, checksums.Plugin.Archive))
	if err != nil {
		t.Fatal(err)
	}
	checksums.Plugin.SHA256 = pluginDigest
	corpusDigest, err := hashFile(filepath.Join(dir, checksums.Corpus.Archive))
	if err != nil {
		t.Fatal(err)
	}
	checksums.Corpus.SHA256 = corpusDigest
	sbomData, err := os.ReadFile(filepath.Join(dir, checksums.SBOM.File))
	if err != nil {
		t.Fatal(err)
	}
	checksums.SBOM.SHA256 = hashBytes(sbomData)
	provenancePath := filepath.Join(dir, checksums.Provenance.File)
	provenanceData, err := os.ReadFile(provenancePath)
	if err != nil {
		t.Fatal(err)
	}
	if statement, err := parseProvenance(provenanceData); err == nil {
		subjectDigests := map[string]string{checksums.SBOM.File: checksums.SBOM.SHA256}
		for _, host := range supportedHosts {
			asset := checksums.Assets[host]
			subjectDigests[asset.Archive] = asset.SHA256
		}
		subjectDigests[checksums.Plugin.Archive] = checksums.Plugin.SHA256
		subjectDigests[checksums.Corpus.Archive] = checksums.Corpus.SHA256
		names := make([]string, 0, len(subjectDigests))
		for name := range subjectDigests {
			names = append(names, name)
		}
		sort.Strings(names)
		subjects := make([]provenanceSubject, 0, len(names))
		for _, name := range names {
			subjects = append(subjects, provenanceSubject{
				Name:   name,
				Digest: map[string]string{"sha256": subjectDigests[name]},
			})
		}
		statement.Subject = subjects
		updated, err := json.MarshalIndent(statement, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		provenanceData = append(updated, '\n')
		if err := os.WriteFile(provenancePath, provenanceData, archiveMode); err != nil {
			t.Fatal(err)
		}
	}
	checksums.Provenance.SHA256 = hashBytes(provenanceData)
	checksumsData, err := json.MarshalIndent(checksums, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	checksumsData = append(checksumsData, '\n')
	if err := os.WriteFile(filepath.Join(dir, "checksums.json"), checksumsData, archiveMode); err != nil {
		t.Fatal(err)
	}
	var sumLines []string
	for _, host := range supportedHosts {
		asset := checksums.Assets[host]
		sumLines = append(sumLines, asset.SHA256+"  "+asset.Archive)
	}
	sumLines = append(sumLines,
		checksums.Plugin.SHA256+"  "+checksums.Plugin.Archive,
		checksums.Corpus.SHA256+"  "+checksums.Corpus.Archive,
	)
	sort.Strings(sumLines)
	sumsData := []byte(strings.Join(sumLines, "\n") + "\n")
	if err := os.WriteFile(filepath.Join(dir, "SHA256SUMS"), sumsData, archiveMode); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(dir, manifestFileName(checksums.Version))
	manifestData, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest releaseprototype.ReleaseManifest
	if err := decodeStrictJSON(manifestData, &manifest, "release manifest"); err != nil {
		t.Fatal(err)
	}
	manifest.ChecksumsSHA256 = hashBytes(checksumsData)
	manifest.SHA256SUMSHA256 = hashBytes(sumsData)
	manifest.Artifacts = releaseManifestArtifacts(checksums)
	manifest.Signer = signer
	canonical, err := releaseprototype.CanonicalManifest(manifest)
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := releaseprototype.SignManifest(manifest, privateKey)
	if err != nil {
		t.Fatal(err)
	}
	bundleData, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	bundleData = append(bundleData, '\n')
	if err := os.WriteFile(manifestPath, canonical, archiveMode); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, signatureFileName(checksums.Version)), bundleData, archiveMode); err != nil {
		t.Fatal(err)
	}
}

func TestProvenanceBuilderIdentityMatchesReleaseWorkflowAndNotes(t *testing.T) {
	outDir, _ := buildAttestedRelease(t)
	checksums := loadReleaseChecksums(t, outDir)
	statement, err := parseProvenance(readReleaseAttestation(t, outDir, checksums.Provenance.File))
	if err != nil {
		t.Fatal(err)
	}
	builderID := statement.Predicate.RunDetails.Builder.ID
	if builderID != releaseWorkflowIdentity ||
		releaseWorkflowIdentity != "https://github.com/dostark/provright/.github/workflows/release.yml" {
		t.Fatalf("provenance builder identity = %q (constant %q)", builderID, releaseWorkflowIdentity)
	}
	workflowPath := filepath.Join(releaseRepoRoot(t), ".github", "workflows", "release.yml")
	if _, err := os.Stat(workflowPath); err != nil {
		t.Fatalf("release workflow path: %v", err)
	}
	notesData, err := os.ReadFile(filepath.Join(releaseRepoRoot(t), "docs", "releases", "v0.3.0.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(notesData), builderID) {
		t.Fatalf("release notes do not name builder identity %s", builderID)
	}
	copyDir := t.TempDir()
	copyReleaseDir(t, outDir, copyDir)
	mutateProvenance(t, copyDir, func(statement *provenanceStatement) {
		statement.Predicate.RunDetails.Builder.ID = "https://github.com/dostark/provright/.github/workflows/ci.yml"
	})
	err = verifyRelease(copyDir)
	if err == nil || !strings.Contains(err.Error(), "workflow identity") {
		t.Fatalf("verifyRelease(ci.yml builder) error = %v, want workflow identity rejection", err)
	}
}

func TestReproducibilityStatusRecordedHonestly(t *testing.T) {
	corpusDir := writeReleaseCorpusFixture(t)
	pluginPath := stubPluginDLL(t)
	normalDir := t.TempDir()
	if err := buildRelease(newReleaseConfig(t, normalDir, corpusDir, pluginPath)); err != nil {
		t.Fatalf("normal buildRelease() error = %v", err)
	}
	normalChecksums := loadReleaseChecksums(t, normalDir)
	sbomData, err := os.ReadFile(filepath.Join(normalDir, normalChecksums.SBOM.File))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(sbomData), "reproducible_environment=false") {
		t.Fatalf("normal build SBOM lacks honest false reproducibility claim")
	}
	statement, err := parseProvenance(readReleaseAttestation(t, normalDir, normalChecksums.Provenance.File))
	if err != nil {
		t.Fatal(err)
	}
	if reproducible, err := provenanceReproducibleEnvironment(statement); err != nil || reproducible {
		t.Fatalf("normal build provenance reproducible = %v, %v; want false", reproducible, err)
	}
	if err := verifyRelease(normalDir); err != nil {
		t.Fatalf("normal structural verifyRelease() error = %v", err)
	}
	keyPath := writeSigningKeyFixture(t, testReleaseKey(0x73))
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"-sign", normalDir,
		"-signing-key-file", keyPath,
		"-signer-kind", "organization",
		"-signer-id", testReleaseOrgSignerID,
	}, &stdout, &stderr)
	if code != 1 || !strings.Contains(strings.ToLower(stderr.String()), "reproducible") {
		t.Fatalf("sign non-reproducible release = exit %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}

	reproDir, privateKey, signer, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	reproChecksums := loadReleaseChecksums(t, reproDir)
	reproSBOM, err := os.ReadFile(filepath.Join(reproDir, reproChecksums.SBOM.File))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(reproSBOM), "reproducible_environment=true") {
		t.Fatal("reproducible signed fixture SBOM lacks true reproducibility claim")
	}
	report := verifyOfflineRelease(reproDir, rootPath)
	if report.Status != offlineStatusValid {
		t.Fatalf("signed reproducible fixture offline report = %+v", report)
	}

	t.Run("false_claim", func(t *testing.T) {
		dir := t.TempDir()
		copyReleaseDir(t, reproDir, dir)
		rewriteProvenanceMap(t, dir, func(internal map[string]any) {
			internal["reproducible_environment"] = false
		})
		checksums := loadReleaseChecksums(t, dir)
		rewriteFile(t, filepath.Join(dir, checksums.SBOM.File), func(data []byte) []byte {
			return bytes.Replace(data, []byte("reproducible_environment=true"), []byte("reproducible_environment=false"), 1)
		})
		rebindSignedRelease(t, dir, privateKey, signer)
		report := verifyOfflineRelease(dir, rootPath)
		if report.Status != offlineStatusInvalid || !strings.Contains(strings.ToLower(offlineReasons(report)), "reproducible") {
			t.Fatalf("offline report for false reproducibility = %+v", report)
		}
	})
	t.Run("missing_claim", func(t *testing.T) {
		dir := t.TempDir()
		copyReleaseDir(t, reproDir, dir)
		rewriteProvenanceMap(t, dir, func(internal map[string]any) {
			delete(internal, "reproducible_environment")
		})
		rebindSignedRelease(t, dir, privateKey, signer)
		report := verifyOfflineRelease(dir, rootPath)
		if report.Status != offlineStatusInvalid || !strings.Contains(strings.ToLower(offlineReasons(report)), "reproducible") {
			t.Fatalf("offline report for missing reproducibility = %+v", report)
		}
	})
	t.Run("mismatched_claim", func(t *testing.T) {
		dir := t.TempDir()
		copyReleaseDir(t, reproDir, dir)
		rewriteProvenanceMap(t, dir, func(internal map[string]any) {
			internal["reproducible_environment"] = false
		})
		rebindSignedRelease(t, dir, privateKey, signer)
		report := verifyOfflineRelease(dir, rootPath)
		if report.Status != offlineStatusInvalid || !strings.Contains(strings.ToLower(offlineReasons(report)), "reproducible") {
			t.Fatalf("offline report for mismatched reproducibility = %+v", report)
		}
	})
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestReproducibilityGateSourceAndEnvironmentChecks(t *testing.T) {
	t.Run("clean_worktree_and_tag", func(t *testing.T) {
		repo := t.TempDir()
		runGit(t, repo, "init", "-q")
		runGit(t, repo, "config", "user.email", "test@example.com")
		runGit(t, repo, "config", "user.name", "Test")
		if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("fixture\n"), archiveMode); err != nil {
			t.Fatal(err)
		}
		runGit(t, repo, "add", "README.md")
		runGit(t, repo, "commit", "-q", "-m", "initial")
		runGit(t, repo, "tag", "v0.1.0")
		head := runGit(t, repo, "rev-parse", "HEAD")
		got, err := resolveTaggedSourceRevision(repo, "v0.1.0")
		if err != nil || got != head {
			t.Fatalf("resolveTaggedSourceRevision(clean tag) = %q, %v; want %q", got, err, head)
		}
		if err := os.WriteFile(filepath.Join(repo, "dirty.txt"), []byte("dirty\n"), archiveMode); err != nil {
			t.Fatal(err)
		}
		if _, err := resolveTaggedSourceRevision(repo, "v0.1.0"); err == nil || !strings.Contains(strings.ToLower(err.Error()), "not clean") {
			t.Fatalf("resolveTaggedSourceRevision(dirty) error = %v, want clean-tree rejection", err)
		}
		runGit(t, repo, "add", "dirty.txt")
		runGit(t, repo, "commit", "-q", "-m", "second")
		if _, err := resolveTaggedSourceRevision(repo, "v0.1.0"); err == nil ||
			(!strings.Contains(err.Error(), "points to") && !strings.Contains(err.Error(), "HEAD")) {
			t.Fatalf("resolveTaggedSourceRevision(tag mismatch) error = %v, want tag/HEAD rejection", err)
		}
		runGit(t, repo, "tag", "v0.2.0")
		if _, err := resolveTaggedSourceRevision(repo, "v0.2.0"); err != nil {
			t.Fatalf("resolveTaggedSourceRevision(new tag) error = %v", err)
		}
		if _, err := resolveTaggedSourceRevision(repo, "v9.9.9"); err == nil {
			t.Fatal("resolveTaggedSourceRevision accepted a missing tag")
		}
		if _, err := resolveSourceRevision(repo, testReproducibleRevision); err == nil ||
			!strings.Contains(strings.ToLower(err.Error()), "override") {
			t.Fatalf("resolveSourceRevision(override) error = %v, want override rejection", err)
		}
		if _, err := resolveSourceRevision(repo, ""); err != nil {
			t.Fatalf("resolveSourceRevision(clean HEAD) error = %v", err)
		}
	})

	t.Run("go_version_pin", func(t *testing.T) {
		if _, err := resolveGoVersion(releaseRepoRoot(t)); err != nil {
			t.Fatalf("resolveGoVersion(local pinned Go) error = %v", err)
		}
		fakeDir := t.TempDir()
		fakeGo := filepath.Join(fakeDir, "go")
		script := "#!/bin/sh\nif [ \"$1\" = env ] && [ \"$2\" = GOVERSION ]; then echo go1.99.0; exit 0; fi\nexit 1\n"
		if err := os.WriteFile(fakeGo, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", fakeDir+string(os.PathListSeparator)+os.Getenv("PATH"))
		if _, err := resolveGoVersion(releaseRepoRoot(t)); err == nil || !strings.Contains(err.Error(), pinnedGoVersion) {
			t.Fatalf("resolveGoVersion(wrong Go) error = %v, want pinned version rejection", err)
		}
		metadata := testReleaseMetadata()
		metadata.GoVersion = "go1.99.0"
		if err := validateReleaseMetadata(*metadata); err == nil || !strings.Contains(err.Error(), pinnedGoVersion) {
			t.Fatalf("validateReleaseMetadata(wrong Go) error = %v", err)
		}
	})

	t.Run("environment_sanitized", func(t *testing.T) {
		hostileArchFeatureEnv := map[string]string{
			"GO386":     "softfloat",
			"GOAMD64":   "v3",
			"GOARM":     "5",
			"GOARM64":   "v9.0",
			"GOMIPS":    "softfloat",
			"GOMIPS64":  "softfloat",
			"GOPPC64":   "power10",
			"GORISCV64": "rva22u64",
			"GOWASM":    "satconv,signext",
			"GOFIPS140": "latest",
			"GODEBUG":   "asyncpreemptoff=1",
		}
		for key, value := range hostileArchFeatureEnv {
			t.Setenv(key, value)
		}
		for key, value := range map[string]string{
			"GOFLAGS":      "-fakeflag",
			"GOEXPERIMENT": "fakeexperiment",
			"GOWORK":       "/tmp/bad-work",
			"GOTOOLCHAIN":  "auto",
			"GOCACHE":      "/tmp/bad-cache",
			"GOPATH":       "/tmp/bad-path",
			"GOMODCACHE":   "/tmp/bad-modcache",
			"GOENV":        "/tmp/bad-env",
			"CGO_ENABLED":  "1",
			"GOOS":         "windows",
		} {
			t.Setenv(key, value)
		}
		env := buildEnv("linux", "amd64", "/tmp/cache-root")
		values := map[string]string{}
		for _, item := range env {
			key, value, ok := strings.Cut(item, "=")
			if !ok {
				t.Fatalf("malformed env item %q", item)
			}
			if _, exists := values[key]; exists {
				t.Fatalf("duplicate env key %q", key)
			}
			values[key] = value
		}
		for key := range hostileArchFeatureEnv {
			if value, exists := values[key]; exists {
				t.Errorf("env %s = %q was preserved from inherited environment, want removed", key, value)
			}
		}
		want := map[string]string{
			"CGO_ENABLED":  "0",
			"GOOS":         "linux",
			"GOARCH":       "amd64",
			"GOFLAGS":      "",
			"GOEXPERIMENT": "",
			"GOWORK":       "off",
			"GOTOOLCHAIN":  "local",
			"GOENV":        "off",
			"GOCACHE":      "/tmp/cache-root/gocache",
			"GOPATH":       "/tmp/cache-root/gopath",
			"GOMODCACHE":   "/tmp/cache-root/gomodcache",
		}
		for key, wantValue := range want {
			if values[key] != wantValue {
				t.Errorf("env %s = %q, want %q", key, values[key], wantValue)
			}
		}
	})

	t.Run("pass_copies_source_and_corpus", func(t *testing.T) {
		corpusDir := writeReleaseCorpusFixture(t)
		cfg := testReproducibleConfig(t, t.TempDir(), corpusDir)
		helperPath := filepath.Join(corpusDir, "cases", "clean", "dafny", "helper.dfy")
		original, err := os.ReadFile(helperPath)
		if err != nil {
			t.Fatal(err)
		}
		passRoot := t.TempDir()
		sentinel := errors.New("stop after isolation check")
		builder := func(workRoot, pluginSource, _ string) (pluginBuildResult, error) {
			if _, err := os.Stat(filepath.Join(workRoot, "source", "go.mod")); err != nil {
				return pluginBuildResult{}, err
			}
			if _, err := os.Stat(filepath.Join(pluginSource, "FormalGateFacts.csproj")); err != nil {
				return pluginBuildResult{}, err
			}
			return pluginBuildResult{}, sentinel
		}
		_, err = executeReproduciblePass(cfg, passRoot, testReproducibleRevision, pinnedGoVersion, builder)
		if !errors.Is(err, sentinel) {
			t.Fatalf("executeReproduciblePass() error = %v, want sentinel after isolation check", err)
		}
		copiedCorpus := filepath.Join(t.TempDir(), "corpus")
		if err := copyRegularTree(corpusDir, copiedCorpus, false); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(helperPath, append(original, []byte("// mutated original\n")...), archiveMode); err != nil {
			t.Fatal(err)
		}
		copied, err := os.ReadFile(filepath.Join(copiedCorpus, "cases", "clean", "dafny", "helper.dfy"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(copied, original) {
			t.Fatal("isolated corpus copy observed a mutation to the source tree")
		}
	})
}

func TestProvenanceRejectsMismatchedToolchainAndFlags(t *testing.T) {
	baseOut, _ := buildAttestedRelease(t)
	cases := []struct {
		name   string
		mutate func(*provenanceStatement)
		want   string
	}{
		{
			name: "go_version",
			mutate: func(statement *provenanceStatement) {
				statement.Predicate.BuildDefinition.ExternalParameters.GoVersion = "go1.99.0"
			},
			want: "go_version",
		},
		{
			name: "go_build_flags",
			mutate: func(statement *provenanceStatement) {
				statement.Predicate.BuildDefinition.ExternalParameters.GoBuildFlags = []string{"-fakeflag"}
			},
			want: "go_build_flags",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			outDir := t.TempDir()
			copyReleaseDir(t, baseOut, outDir)
			mutateProvenance(t, outDir, tc.mutate)
			err := verifyRelease(outDir)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("verifyRelease() error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestTrustRootIdentitySemanticsAndRotation(t *testing.T) {
	baseDir, privateKey, _, _ := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	t.Run("duplicate_keyless_id", func(t *testing.T) {
		root := testHybridTrustRoot(testReleasePublicKey(privateKey))
		root.Keyless = append(root.Keyless, releaseprototype.KeylessIdentity{
			ID:        testReleaseSignerID,
			Issuer:    "https://another-issuer.invalid",
			PublicKey: slices.Clone(root.Keyless[0].PublicKey),
		})
		rootPath := writeTrustRootFixture(t, root)
		if _, err := verifySignedRelease(baseDir, rootPath); err == nil ||
			!strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			t.Fatalf("verifySignedRelease(duplicate keyless ID) error = %v, want duplicate rejection", err)
		}
	})
	t.Run("duplicate_org_key_id", func(t *testing.T) {
		root := testHybridTrustRoot(testReleasePublicKey(privateKey))
		root.OrganizationKeys = append(root.OrganizationKeys, root.OrganizationKeys[0])
		rootPath := writeTrustRootFixture(t, root)
		if _, err := verifySignedRelease(baseDir, rootPath); err == nil ||
			!strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			t.Fatalf("verifySignedRelease(duplicate org key ID) error = %v, want duplicate rejection", err)
		}
	})
	t.Run("duplicate_directory_merge", func(t *testing.T) {
		root := testHybridTrustRoot(testReleasePublicKey(privateKey))
		rootPath := writeTrustRootFixture(t, root)
		rootData, err := os.ReadFile(rootPath)
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		for _, name := range []string{"a.json", "b.json"} {
			if err := os.WriteFile(filepath.Join(dir, name), rootData, archiveMode); err != nil {
				t.Fatal(err)
			}
		}
		if _, _, err := loadTrustRoot(dir); err == nil || !strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			t.Fatalf("loadTrustRoot(duplicate directory) error = %v, want duplicate rejection", err)
		}
		report := verifyOfflineRelease(baseDir, dir)
		if report.Status != offlineStatusInvalid || !strings.Contains(strings.ToLower(offlineReasons(report)), "duplicate") {
			t.Fatalf("offline report with duplicate directory trust root = %+v", report)
		}
	})
	t.Run("rotation_and_fingerprint_revocation", func(t *testing.T) {
		oldKey := testReleaseKey(0x81)
		newKey := testReleaseKey(0x82)
		oldSigner := releaseprototype.Signer{Kind: releaseprototype.SignerKindOrganization, ID: "organization:kms:release-key-v1"}
		newSigner := releaseprototype.Signer{Kind: releaseprototype.SignerKindOrganization, ID: "organization:kms:release-key-v2"}
		unsigned, _ := buildAttestedRelease(t)
		oldDir := t.TempDir()
		newDir := t.TempDir()
		copyReleaseDir(t, unsigned, oldDir)
		copyReleaseDir(t, unsigned, newDir)
		if err := signReleaseDir(oldDir, oldSigner, oldKey); err != nil {
			t.Fatal(err)
		}
		if err := signReleaseDir(newDir, newSigner, newKey); err != nil {
			t.Fatal(err)
		}
		oldPub := testReleasePublicKey(oldKey)
		newPub := testReleasePublicKey(newKey)
		root := releaseprototype.TrustRoot{
			SchemaVersion:               releaseprototype.TrustRootSchemaVersion,
			MinimumReleaseSchemaVersion: releaseprototype.ManifestSchemaVersion,
			Keyless:                     []releaseprototype.KeylessIdentity{},
			OrganizationKeys: []releaseprototype.OrganizationKey{
				{ID: oldSigner.ID, PublicKey: slices.Clone(oldPub)},
				{ID: newSigner.ID, PublicKey: slices.Clone(newPub)},
			},
			RequiredAttestations: []string{"sbom", "provenance"},
			RevokedKeys:          []string{oldSigner.ID},
		}
		rootPath := writeTrustRootFixture(t, root)
		if _, err := verifySignedRelease(oldDir, rootPath); err == nil || !strings.Contains(err.Error(), "revoked") {
			t.Fatalf("verifySignedRelease(old revoked ID) error = %v, want revoked rejection", err)
		}
		if _, err := verifySignedRelease(newDir, rootPath); err != nil {
			t.Fatalf("verifySignedRelease(new rotated key) error = %v", err)
		}

		rootByFingerprint := root
		rootByFingerprint.RevokedKeys = []string{releaseprototype.PublicKeyFingerprint(oldPub)}
		fingerprintPath := writeTrustRootFixture(t, rootByFingerprint)
		if _, err := verifySignedRelease(oldDir, fingerprintPath); err == nil || !strings.Contains(err.Error(), "revoked") {
			t.Fatalf("verifySignedRelease(old fingerprint revoked) error = %v, want revoked rejection", err)
		}
		if _, err := verifySignedRelease(newDir, fingerprintPath); err != nil {
			t.Fatalf("verifySignedRelease(new key with old fingerprint revoked) error = %v", err)
		}
		rootByFingerprint.RevokedKeys = []string{releaseprototype.PublicKeyFingerprint(newPub)}
		newFingerprintPath := writeTrustRootFixture(t, rootByFingerprint)
		if _, err := verifySignedRelease(newDir, newFingerprintPath); err == nil || !strings.Contains(err.Error(), "revoked") {
			t.Fatalf("verifySignedRelease(new fingerprint revoked) error = %v, want revoked rejection", err)
		}

		rootMismatch := root
		rootMismatch.OrganizationKeys = []releaseprototype.OrganizationKey{
			{ID: oldSigner.ID, PublicKey: slices.Clone(newPub)},
		}
		rootMismatch.RevokedKeys = []string{}
		mismatchPath := writeTrustRootFixture(t, rootMismatch)
		if _, err := verifySignedRelease(oldDir, mismatchPath); err == nil || !strings.Contains(err.Error(), "signature") {
			t.Fatalf("verifySignedRelease(mismatched key for ID) error = %v, want signature rejection", err)
		}
	})
}

func TestProvenanceRecordsSigningJobAndStack(t *testing.T) {
	outDir, privateKey, signer, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	checksums := loadReleaseChecksums(t, outDir)
	statement, err := parseProvenance(readReleaseAttestation(t, outDir, checksums.Provenance.File))
	if err != nil {
		t.Fatal(err)
	}
	signing := statement.Predicate.BuildDefinition.InternalParameters.Signing
	if signing == nil {
		t.Fatal("signed release provenance lacks signing job identity and stack")
	}
	if signing.JobIdentity != releaseSigningJobIdentity ||
		signing.Stack != signingStackOrganizationKey ||
		signing.SignerKind != string(signer.Kind) ||
		signing.SignerID != signer.ID ||
		signing.SignerIssuer != signer.Issuer {
		t.Fatalf("provenance signing = %+v", signing)
	}
	if report := verifyOfflineRelease(outDir, rootPath); report.Status != offlineStatusValid {
		t.Fatalf("offline report = %+v", report)
	}

	mutateCases := []struct {
		name   string
		mutate func(map[string]any)
		want   string
	}{
		{
			name: "signing_job_mismatch",
			mutate: func(internal map[string]any) {
				internal["signing"].(map[string]any)["job_identity"] = "https://example.invalid/job"
			},
			want: "signing job identity",
		},
		{
			name: "unknown_stack",
			mutate: func(internal map[string]any) {
				internal["signing"].(map[string]any)["stack"] = "sigstore-magic"
			},
			want: "signing stack",
		},
		{
			name: "signer_mismatch",
			mutate: func(internal map[string]any) {
				internal["signing"].(map[string]any)["signer_id"] = "organization:kms:other"
			},
			want: "signer",
		},
		{
			name: "missing_signing",
			mutate: func(internal map[string]any) {
				delete(internal, "signing")
			},
			want: "signing",
		},
	}
	for _, tc := range mutateCases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			copyReleaseDir(t, outDir, dir)
			rewriteProvenanceMap(t, dir, tc.mutate)
			rebindSignedRelease(t, dir, privateKey, signer)
			report := verifyOfflineRelease(dir, rootPath)
			reasons := strings.ToLower(offlineReasons(report))
			if report.Status != offlineStatusInvalid || !strings.Contains(reasons, strings.ToLower(tc.want)) {
				t.Fatalf("offline report for %s = %+v, want reason containing %q", tc.name, report, tc.want)
			}
		})
	}
}

func buildHostileTarCase(write func(*tar.Writer)) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	write(tw)
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

func TestSemanticTamperFixturesReachSchemaValidation(t *testing.T) {
	baseOut, privateKey, signer, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	fresh := func(t *testing.T) string {
		t.Helper()
		dir := t.TempDir()
		copyReleaseDir(t, baseOut, dir)
		return dir
	}
	t.Run("sbom_schema", func(t *testing.T) {
		outDir := fresh(t)
		checksums := loadReleaseChecksums(t, outDir)
		rewriteFile(t, filepath.Join(outDir, checksums.SBOM.File), func(data []byte) []byte {
			return bytes.Replace(data, []byte(`"spdxVersion": "SPDX-2.3"`), []byte(`"spdxVersion": "SPDX-2.2"`), 1)
		})
		rebindSignedRelease(t, outDir, privateKey, signer)
		report := verifyOfflineRelease(outDir, rootPath)
		reasons := offlineReasons(report)
		if report.Status != offlineStatusInvalid || !strings.Contains(reasons, "SBOM: unsupported SPDX") {
			t.Fatalf("offline report = %+v", report)
		}
		if strings.Contains(reasons, "SBOM digest mismatch") {
			t.Fatalf("semantic tamper stopped at digest check: %+v", report)
		}
	})
	t.Run("sbom_package", func(t *testing.T) {
		outDir := fresh(t)
		checksums := loadReleaseChecksums(t, outDir)
		sbomPath := filepath.Join(outDir, checksums.SBOM.File)
		data, err := os.ReadFile(sbomPath)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := parseSBOM(data)
		if err != nil {
			t.Fatal(err)
		}
		mutated := false
		for i := range doc.Packages {
			if doc.Packages[i].Name == "provright" {
				doc.Packages[i].Name = "provright-tampered"
				mutated = true
				break
			}
		}
		if !mutated {
			t.Fatal("SBOM fixture lacks provright package")
		}
		updated, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(sbomPath, append(updated, '\n'), archiveMode); err != nil {
			t.Fatal(err)
		}
		rebindSignedRelease(t, outDir, privateKey, signer)
		report := verifyOfflineRelease(outDir, rootPath)
		if report.Status != offlineStatusInvalid || !strings.Contains(offlineReasons(report), "SBOM: SBOM package") {
			t.Fatalf("offline report = %+v", report)
		}
	})
	t.Run("provenance_builder", func(t *testing.T) {
		outDir := fresh(t)
		rewriteReleaseProvenanceStruct(t, outDir, func(statement *provenanceStatement) {
			statement.Predicate.RunDetails.Builder.ID = "https://github.com/dostark/provright/.github/workflows/ci.yml"
		})
		rebindSignedRelease(t, outDir, privateKey, signer)
		report := verifyOfflineRelease(outDir, rootPath)
		if report.Status != offlineStatusInvalid || !strings.Contains(offlineReasons(report), "provenance: provenance workflow identity") {
			t.Fatalf("offline report = %+v", report)
		}
	})
	t.Run("provenance_toolchain", func(t *testing.T) {
		outDir := fresh(t)
		rewriteReleaseProvenanceStruct(t, outDir, func(statement *provenanceStatement) {
			statement.Predicate.BuildDefinition.ExternalParameters.GoVersion = "go1.99.0"
		})
		rebindSignedRelease(t, outDir, privateKey, signer)
		report := verifyOfflineRelease(outDir, rootPath)
		if report.Status != offlineStatusInvalid || !strings.Contains(offlineReasons(report), "provenance: provenance go_version") {
			t.Fatalf("offline report = %+v", report)
		}
	})
	t.Run("provenance_build_flags", func(t *testing.T) {
		outDir := fresh(t)
		rewriteReleaseProvenanceStruct(t, outDir, func(statement *provenanceStatement) {
			statement.Predicate.BuildDefinition.ExternalParameters.GoBuildFlags = []string{"-fakeflag"}
		})
		rebindSignedRelease(t, outDir, privateKey, signer)
		report := verifyOfflineRelease(outDir, rootPath)
		if report.Status != offlineStatusInvalid || !strings.Contains(offlineReasons(report), "provenance: provenance go_build_flags") {
			t.Fatalf("offline report = %+v", report)
		}
	})
	t.Run("corpus_semantic", func(t *testing.T) {
		outDir := fresh(t)
		checksums := loadReleaseChecksums(t, outDir)
		invalidCorpus := writeReleaseCorpusFixture(t)
		if err := os.WriteFile(filepath.Join(invalidCorpus, "MIGRATION.md"), []byte("broken migration\n"), archiveMode); err != nil {
			t.Fatal(err)
		}
		entries, err := collectCorpusEntries(invalidCorpus)
		if err != nil {
			t.Fatal(err)
		}
		corpusArchive := filepath.Join(outDir, checksums.Corpus.Archive)
		if err := os.Remove(corpusArchive); err != nil {
			t.Fatal(err)
		}
		if err := writeTarball(corpusArchive, entries, checksums.SourceDateEpoch); err != nil {
			t.Fatal(err)
		}
		if err := corpus.ValidateCorpus(invalidCorpus); err == nil {
			t.Fatal("invalid corpus fixture unexpectedly validates")
		}
		rebindSignedRelease(t, outDir, privateKey, signer)
		report := verifyOfflineRelease(outDir, rootPath)
		if report.Status != offlineStatusInvalid || !strings.Contains(offlineReasons(report), "corpus:") {
			t.Fatalf("offline report = %+v", report)
		}
	})
}

func TestOfflineVerifierRejectsHostileTarArchives(t *testing.T) {
	cases := []struct {
		name  string
		write func(*tar.Writer)
		want  string
	}{
		{
			name: "traversal",
			write: func(tw *tar.Writer) {
				writeTarEntry(t, tw, &tar.Header{Name: "../escape", Mode: 0o644, Size: 1, Typeflag: tar.TypeReg}, []byte("x"))
			},
			want: "unsafe archive entry",
		},
		{
			name: "absolute",
			write: func(tw *tar.Writer) {
				writeTarEntry(t, tw, &tar.Header{Name: "/abs", Mode: 0o644, Size: 1, Typeflag: tar.TypeReg}, []byte("x"))
			},
			want: "unsafe archive entry",
		},
		{
			name: "symlink",
			write: func(tw *tar.Writer) {
				if err := tw.WriteHeader(&tar.Header{Name: "link", Mode: 0o777, Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"}); err != nil {
					t.Fatal(err)
				}
			},
			want: "not a regular file or directory",
		},
		{
			name: "hardlink",
			write: func(tw *tar.Writer) {
				if err := tw.WriteHeader(&tar.Header{Name: "hard", Mode: 0o644, Typeflag: tar.TypeLink, Linkname: "provright"}); err != nil {
					t.Fatal(err)
				}
			},
			want: "not a regular file or directory",
		},
		{
			name: "fifo",
			write: func(tw *tar.Writer) {
				if err := tw.WriteHeader(&tar.Header{Name: "fifo", Mode: 0o644, Typeflag: tar.TypeFifo}); err != nil {
					t.Fatal(err)
				}
			},
			want: "not a regular file or directory",
		},
		{
			name: "dotdot_segment",
			write: func(tw *tar.Writer) {
				writeTarEntry(t, tw, &tar.Header{Name: "a/../b", Mode: 0o644, Size: 1, Typeflag: tar.TypeReg}, []byte("x"))
			},
			want: "unsafe archive entry",
		},
		{
			name: "device",
			write: func(tw *tar.Writer) {
				if err := tw.WriteHeader(&tar.Header{Name: "dev", Mode: 0o644, Typeflag: tar.TypeChar, Devmajor: 1, Devminor: 3}); err != nil {
					t.Fatal(err)
				}
			},
			want: "not a regular file or directory",
		},
		{
			name: "duplicate",
			write: func(tw *tar.Writer) {
				writeTarEntry(t, tw, &tar.Header{Name: "provright", Mode: 0o755, Size: 1, Typeflag: tar.TypeReg}, []byte("a"))
				writeTarEntry(t, tw, &tar.Header{Name: "provright", Mode: 0o755, Size: 1, Typeflag: tar.TypeReg}, []byte("b"))
			},
			want: "duplicate archive entry",
		},
		{
			name: "over_entry_count",
			write: func(tw *tar.Writer) {
				for i := 0; i <= maxReleaseArchiveEntries; i++ {
					if err := tw.WriteHeader(&tar.Header{
						Name: "dir" + strconv.Itoa(i) + "/", Mode: 0o755, Typeflag: tar.TypeDir,
					}); err != nil {
						t.Fatal(err)
					}
				}
			},
			want: "exceeds 4096 entries",
		},
		{
			name: "oversized_entry",
			write: func(tw *tar.Writer) {
				if err := tw.WriteHeader(&tar.Header{
					Name: "big.bin", Mode: 0o644, Size: maxReleaseArchiveEntryBytes + 1, Typeflag: tar.TypeReg,
				}); err != nil {
					t.Fatal(err)
				}
			},
			want: "size",
		},
		{
			name: "oversized_total",
			write: func(tw *tar.Writer) {
				sizes := []int64{
					maxReleaseArchiveEntryBytes, maxReleaseArchiveEntryBytes, maxReleaseArchiveEntryBytes,
					1, maxReleaseArchiveEntryBytes,
				}
				for i, size := range sizes {
					if err := tw.WriteHeader(&tar.Header{
						Name: "part-" + strconv.Itoa(i) + ".bin", Mode: 0o644, Size: size, Typeflag: tar.TypeReg,
					}); err != nil {
						t.Fatal(err)
					}
					if i == len(sizes)-1 {
						break
					}
					if _, err := io.CopyN(tw, zeroReader{}, size); err != nil {
						t.Fatal(err)
					}
				}
			},
			want: "total size",
		},
	}
	baseOut, privateKey, signer, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			outDir := t.TempDir()
			copyReleaseDir(t, baseOut, outDir)
			checksums := loadReleaseChecksums(t, outDir)
			archiveName := checksums.Assets["linux/amd64"].Archive
			archivePath := filepath.Join(outDir, archiveName)
			if err := os.WriteFile(archivePath, buildHostileTarCase(tc.write), archiveMode); err != nil {
				t.Fatal(err)
			}
			rebindSignedRelease(t, outDir, privateKey, signer)
			report := verifyOfflineRelease(outDir, rootPath)
			reasons := strings.ToLower(offlineReasons(report))
			if report.Status != offlineStatusInvalid || !strings.Contains(reasons, tc.want) {
				t.Fatalf("offline hostile tar report for %s = %+v, want %q", tc.name, report, tc.want)
			}
		})
	}
}

func TestWorkflowPinsPermissionsAndRoles(t *testing.T) {
	root := releaseRepoRoot(t)
	ciData, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	releaseData, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	ci := string(ciData)
	release := string(releaseData)
	for _, workflow := range []struct {
		name string
		text string
	}{{"ci.yml", ci}, {"release.yml", release}} {
		for _, line := range strings.Split(workflow.text, "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "- uses:") || strings.HasPrefix(trimmed, "uses:") {
				ref := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(trimmed, "- "), "uses:"))
				if idx := strings.Index(ref, " #"); idx >= 0 {
					ref = ref[:idx]
				}
				ref = strings.TrimSpace(ref)
				if strings.Contains(ref, "@") {
					at := strings.LastIndex(ref, "@")
					version := ref[at+1:]
					if len(version) != 40 {
						t.Errorf("%s action %q is not pinned to a 40-character commit SHA", workflow.name, ref)
					} else {
						for _, r := range version {
							if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
								t.Errorf("%s action %q uses non-hex commit pin", workflow.name, ref)
								break
							}
						}
					}
				}
			}
		}
		if strings.Contains(workflow.text, "ubuntu-latest") {
			t.Errorf("%s uses mutable ubuntu-latest runner", workflow.name)
		}
		if !strings.Contains(workflow.text, "runs-on: ubuntu-24.04") {
			t.Errorf("%s does not use fixed runner label ubuntu-24.04", workflow.name)
		}
		if strings.Count(workflow.text, "actions/checkout@") != strings.Count(workflow.text, "persist-credentials: false") {
			t.Errorf("%s checkout step keeps persisted credentials", workflow.name)
		}
	}
	if !strings.Contains(ci, "run: go test ./... -count=1") || !strings.Contains(ci, "run: go test -race ./... -count=1") {
		t.Error("ci.yml lacks -count=1 and race unit test gates")
	}
	if !strings.Contains(ci, "GOMAXPROCS: \"4\"") || !strings.Contains(ci, "go test -race ./... -count=1 -parallel 4") {
		t.Error("ci.yml race gate does not force parallel scheduling for single-core runners")
	}
	buildStart := strings.Index(ci, "- name: Build release bundle")
	verifyStart := strings.Index(ci, "- name: Verify reproducible release build")
	checksumsStart := strings.Index(ci, "- name: Verify release checksums and archives")
	if buildStart < 0 || verifyStart <= buildStart || checksumsStart <= verifyStart {
		t.Fatal("ci.yml does not contain the build release bundle, reproducibility verification, and checksum steps")
	}
	buildStep := ci[buildStart:verifyStart]
	if !strings.Contains(buildStep, `-dafny-home "$RUNNER_TEMP/dafny"`) {
		t.Error("ci.yml build release bundle step does not provide the pinned Dafny home for release metadata")
	}
	verifyStep := ci[verifyStart:checksumsStart]
	if strings.Count(verifyStep, `-dafny-home "$RUNNER_TEMP/dafny"`) != 2 {
		t.Error("ci.yml reproducible release builds do not both provide the pinned Dafny home")
	}
	for name, text := range map[string]string{"ci.yml": ci, "release.yml": release} {
		if !strings.Contains(text, "go install golang.org/x/tools/cmd/goimports@v0.53.0") {
			t.Errorf("%s does not install pinned goimports required by Dafny Go translation", name)
		}
	}
	for _, job := range []string{"test", "reproducibility", "build", "sign", "publish"} {
		_ = workflowJobBlock(t, release, job)
	}
	testJob := workflowJobBlock(t, release, "test")
	reproJob := workflowJobBlock(t, release, "reproducibility")
	buildJob := workflowJobBlock(t, release, "build")
	signJob := workflowJobBlock(t, release, "sign")
	publishJob := workflowJobBlock(t, release, "publish")
	if !strings.Contains(reproJob, "needs: test") ||
		!strings.Contains(buildJob, "needs: reproducibility") ||
		!strings.Contains(signJob, "needs: build") ||
		!strings.Contains(publishJob, "needs: sign") {
		t.Error("release workflow lacks test -> reproducibility -> build -> sign -> publish chain")
	}
	if !strings.Contains(testJob, "run: go test ./... -count=1") ||
		!strings.Contains(testJob, "run: go test -race ./... -count=1") {
		t.Error("release test job lacks -count=1 and race gates")
	}
	if !strings.Contains(testJob, "GOMAXPROCS: \"4\"") || !strings.Contains(testJob, "go test -race ./... -count=1 -parallel 4") {
		t.Error("release test job race gate does not force parallel scheduling for single-core runners")
	}
	if !strings.Contains(buildJob, "-verify dist -structural") ||
		!strings.Contains(signJob, "-verify dist -structural") ||
		!strings.Contains(reproJob, "-verify \"$RUNNER_TEMP/dist\" -structural") {
		t.Error("unsigned build-stage jobs do not use explicit structural verification")
	}
	if strings.Contains(signJob, "keyless") || strings.Contains(release, "workflow:release:repo") ||
		strings.Contains(release, "PROVRIGHT_SIGNER_ISSUER") {
		t.Error("release workflow still labels static-key signing as keyless")
	}
	if !strings.Contains(signJob, "PROVRIGHT_SIGNER_KIND: organization") ||
		!strings.Contains(signJob, "-signer-kind \"$PROVRIGHT_SIGNER_KIND\"") ||
		!strings.Contains(signJob, "organization:kms:release-key") {
		t.Error("sign job does not use organization key semantics")
	}
	if strings.Contains(signJob, "id-token: write") {
		t.Error("sign job requests OIDC id-token for organization-key signing")
	}
	publishIndex := strings.Index(publishJob, "gh release create")
	if publishIndex < 0 {
		t.Fatal("publish job lacks gh release create")
	}
	createBlock := publishJob[publishIndex:]
	if strings.Contains(createBlock, "release-receipt") {
		t.Error("publish job attaches release-receipt.json as a release asset")
	}
	if strings.Contains(signJob, "release-receipt") {
		t.Error("sign job references release-receipt")
	}
	for _, job := range []string{testJob, reproJob, buildJob, publishJob} {
		if strings.Contains(job, "secrets.") {
			t.Error("secrets are referenced outside the sign job")
		}
	}
	if !strings.Contains(signJob, "secrets.PROVRIGHT_RELEASE_SIGNING_KEY") {
		t.Error("sign job lacks signing secret reference")
	}
}

func TestFormattingDependencyAndDocsAlignment(t *testing.T) {
	root := releaseRepoRoot(t)
	depsData, err := os.ReadFile(filepath.Join(root, "docs", "dependencies.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(depsData), "`goimports`") ||
		!strings.Contains(string(depsData), "`v0.53.0`") ||
		!strings.Contains(string(depsData), "Dafny Go translation") {
		t.Error("docs/dependencies.md lacks pinned goimports translation dependency")
	}
	readmeForDeps, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(readmeForDeps), "goimports@v0.53.0") {
		t.Error("README lacks pinned goimports translation dependency")
	}
	notesData, err := os.ReadFile(filepath.Join(root, "docs", "releases", "v0.3.0.md"))
	if err != nil {
		t.Fatal(err)
	}
	readmeData, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	notes := string(notesData)
	readme := string(readmeData)
	if !strings.Contains(notes, releaseSigningJobIdentity) {
		t.Errorf("release notes lack signing job identity %s", releaseSigningJobIdentity)
	}
	if !strings.Contains(notes, "organization:kms:release-key") || !strings.Contains(notes, signingStackOrganizationKey) {
		t.Error("release notes lack organization signer identity or signing stack")
	}
	for _, forbidden := range []string{"The published release also attaches", "Default signer identity: `workflow:release:repo", "-signer-kind keyless"} {
		if strings.Contains(notes, forbidden) {
			t.Errorf("release notes still claim old signing/receipt contract %q", forbidden)
		}
	}
	if strings.Contains(readme, "-signer-kind keyless") {
		t.Error("README still documents static-key signing as keyless")
	}
	if !strings.Contains(readme, "-structural") || !strings.Contains(readme, "organization:kms:release-key") {
		t.Error("README lacks structural verification or organization signing contract")
	}
	if !strings.Contains(readme, "revoked_keys") || !strings.Contains(readme, "fingerprint") {
		t.Error("README lacks trust-root revocation/rotation documentation")
	}
	for _, doc := range []string{notes, readme} {
		lower := strings.ToLower(doc)
		if strings.Contains(lower, "reproducible_environment=true") && strings.Contains(lower, "normal build") {
			// Documentation may describe normal builds only if it states false.
			if !strings.Contains(lower, "reproducible_environment=false") {
				t.Error("docs claim reproducible_environment=true for normal builds")
			}
		}
	}
}

func TestRepoReleaseLogsKeepSecretsAndArtifactsOut(t *testing.T) {
	// Ensure tests never depend on machine-specific fixture keys in the repo.
	for _, rel := range []string{"docs/dependencies.md", "docs/releases/v0.3.0.md", "README.md"} {
		data, err := os.ReadFile(filepath.Join(releaseRepoRoot(t), rel))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "/home/") || strings.Contains(string(data), "BEGIN PRIVATE KEY") {
			t.Errorf("%s contains a host path or secret material", rel)
		}
	}
}

func TestReleaseOutputAndTempPathsRejectSymlinks(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	if err := os.MkdirAll(realDir, dirMode); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(realDir, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	corpusDir := writeReleaseCorpusFixture(t)
	pluginPath := stubPluginDLL(t)
	cfg := newReleaseConfig(t, filepath.Join(link, "release"), corpusDir, pluginPath)
	if err := buildRelease(cfg); err == nil || !strings.Contains(strings.ToLower(err.Error()), "symlink") {
		t.Fatalf("buildRelease(symlinked output ancestor) error = %v, want symlink rejection", err)
	}
	reproCfg := testReproducibleConfig(t, filepath.Join(link, "release-repro"), corpusDir)
	dll := []byte("stub FormalGateFacts.dll bytes\n")
	var stdout bytes.Buffer
	if err := runReproducibleBuild(reproCfg, &stdout, testPluginBuilder(t, dll)); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "symlink") {
		t.Fatalf("runReproducibleBuild(symlinked output ancestor) error = %v, want symlink rejection", err)
	}
	reproCfg = testReproducibleConfig(t, t.TempDir(), corpusDir)
	reproCfg.ReportPath = filepath.Join(link, "report.json")
	if err := runReproducibleBuild(reproCfg, &stdout, testPluginBuilder(t, dll)); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "symlink") {
		t.Fatalf("runReproducibleBuild(symlinked report ancestor) error = %v, want symlink rejection", err)
	}

	outDir, _, _, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	realTemp := filepath.Join(base, "realtemp")
	if err := os.MkdirAll(realTemp, dirMode); err != nil {
		t.Fatal(err)
	}
	tempLink := filepath.Join(base, "templink")
	if err := os.Symlink(realTemp, tempLink); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", tempLink)
	report := verifyOfflineRelease(outDir, rootPath)
	if report.Status != offlineStatusInvalid || !strings.Contains(strings.ToLower(offlineReasons(report)), "symlink") {
		t.Fatalf("offline report with symlinked TMPDIR = %+v", report)
	}
}

func TestTraversalNamesFailBeforeOutsideFileAccess(t *testing.T) {
	parent := t.TempDir()
	releaseDir := filepath.Join(parent, "release")
	unsigned, _ := buildAttestedRelease(t)
	copyReleaseDir(t, unsigned, releaseDir)
	sentinelData := []byte("synthetic outside sentinel bytes\n")
	if err := os.WriteFile(filepath.Join(parent, "outside-secret.txt"), sentinelData, archiveMode); err != nil {
		t.Fatal(err)
	}
	sentinelDigest := hashBytes(sentinelData)
	checksums := loadReleaseChecksums(t, releaseDir)
	asset := checksums.Assets["linux/amd64"]
	asset.Archive = "../outside-secret.txt"
	checksums.Assets["linux/amd64"] = asset
	data, err := json.MarshalIndent(checksums, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(releaseDir, "checksums.json"), append(data, '\n'), archiveMode); err != nil {
		t.Fatal(err)
	}
	if err := verifyRelease(releaseDir); err == nil || strings.Contains(err.Error(), sentinelDigest) {
		t.Fatalf("verifyRelease(traversal checksums) error = %v, leaked sentinel=%v", err, strings.Contains(err.Error(), sentinelDigest))
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"-verify", releaseDir, "-structural"}, &stdout, &stderr); code != 1 ||
		strings.Contains(stderr.String(), sentinelDigest) || strings.Contains(stdout.String(), sentinelDigest) {
		t.Fatalf("structural verify(traversal) = exit %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	keyPath := writeSigningKeyFixture(t, testReleaseKey(0x91))
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"-sign", releaseDir,
		"-signing-key-file", keyPath,
		"-signer-kind", "organization",
		"-signer-id", testReleaseOrgSignerID,
	}, &stdout, &stderr); code != 1 || strings.Contains(stderr.String(), sentinelDigest) {
		t.Fatalf("sign(traversal) = exit %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}

	legacyDir := buildLegacyFixture(t, "0.2.0", "v0.2.0", "provright", [2]string{"provright", "provright-corpus"})
	legacyParent := filepath.Dir(legacyDir)
	if err := os.WriteFile(filepath.Join(legacyParent, "outside-secret.txt"), sentinelData, archiveMode); err != nil {
		t.Fatal(err)
	}
	legacyChecksumsData, err := os.ReadFile(filepath.Join(legacyDir, "checksums.json"))
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(legacyChecksumsData, &raw); err != nil {
		t.Fatal(err)
	}
	assets := raw["assets"].(map[string]any)
	linux := assets["linux/amd64"].(map[string]any)
	linux["archive"] = "../outside-secret.txt"
	updated, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "checksums.json"), append(updated, '\n'), archiveMode); err != nil {
		t.Fatal(err)
	}
	if err := verifyRelease(legacyDir); err == nil || strings.Contains(err.Error(), sentinelDigest) {
		t.Fatalf("legacy verifyRelease(traversal) error = %v, leaked sentinel=%v", err, strings.Contains(err.Error(), sentinelDigest))
	}
}

func TestSigningRejectsKeylessStaticKey(t *testing.T) {
	outDir, _ := buildAttestedRelease(t)
	keyPath := writeSigningKeyFixture(t, testReleaseKey(0x92))
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"-sign", outDir,
		"-signing-key-file", keyPath,
		"-signer-kind", "keyless",
		"-signer-id", testReleaseSignerID,
		"-signer-issuer", testReleaseSignerIssuer,
	}, &stdout, &stderr)
	if code != 2 || !strings.Contains(strings.ToLower(stderr.String()), "keyless") {
		t.Fatalf("keyless static-key sign = exit %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	keyless := releaseprototype.Signer{
		Kind:   releaseprototype.SignerKindKeyless,
		ID:     testReleaseSignerID,
		Issuer: testReleaseSignerIssuer,
	}
	if err := signReleaseDir(outDir, keyless, testReleaseKey(0x92)); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "keyless") {
		t.Fatalf("signReleaseDir(keyless static key) error = %v, want keyless rejection", err)
	}
	if _, err := os.Stat(filepath.Join(outDir, manifestFileName("0.1.0"))); !os.IsNotExist(err) {
		t.Fatalf("rejected keyless signing wrote a manifest: %v", err)
	}
}

func TestStructuralVerifyRejectsSignedRelease(t *testing.T) {
	outDir, _, _, _ := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	var stdout, stderr bytes.Buffer
	code := Run([]string{"-verify", outDir, "-structural"}, &stdout, &stderr)
	if code != 1 || !strings.Contains(strings.ToLower(stderr.String()), "signed release") {
		t.Fatalf("structural verify signed release = exit %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestOversizedTrustRootDirectoryEntryRejected(t *testing.T) {
	outDir, _, _, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	rootData, err := os.ReadFile(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	oversized := append(append([]byte{}, rootData...), bytes.Repeat([]byte(" "), 2<<20)...)
	if err := os.WriteFile(filepath.Join(dir, "trust-root.json"), oversized, archiveMode); err != nil {
		t.Fatal(err)
	}
	report := verifyOfflineRelease(outDir, dir)
	reasons := strings.ToLower(offlineReasons(report))
	if report.Status != offlineStatusInvalid || !strings.Contains(reasons, "size") {
		t.Fatalf("offline report with oversized trust-root directory entry = %+v", report)
	}
}
