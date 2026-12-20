package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	releaseprototype "github.com/dostark/provright/internal/releaseprototype"
)

func quotedFields(line string) []string {
	var fields []string
	for i := 0; i < len(line); i++ {
		if line[i] != '"' {
			continue
		}
		end := strings.IndexByte(line[i+1:], '"')
		if end < 0 {
			break
		}
		fields = append(fields, line[i+1:i+1+end])
		i += end + 1
	}
	return fields
}

func workflowReleaseModes(t *testing.T, workflow string) map[string]bool {
	t.Helper()
	normalized := strings.ReplaceAll(workflow, "\\\n", " ")
	modes := map[string]bool{}
	for _, line := range strings.Split(normalized, "\n") {
		if !strings.Contains(line, "go run ./cmd/releasebundle") || !strings.Contains(line, "-out ") {
			continue
		}
		reproducible := strings.Contains(line, "-reproducible")
		outIndex := strings.Index(line, "-out ")
		rest := line[outIndex+len("-out "):]
		if !strings.HasPrefix(rest, `"`) {
			t.Fatalf("workflow -out argument is not quoted: %q", strings.TrimSpace(line))
		}
		end := strings.IndexByte(rest[1:], '"')
		if end < 0 {
			t.Fatalf("workflow -out argument is unterminated: %q", strings.TrimSpace(line))
		}
		outDir := rest[1 : 1+end]
		modes[outDir] = reproducible
	}
	return modes
}

func duplicateJSONFieldVariant(t *testing.T, data []byte, field, variant string) []byte {
	t.Helper()
	needle := []byte(`"` + field + `"`)
	index := bytes.Index(data, needle)
	if index < 0 {
		t.Fatalf("JSON fixture lacks field %q: %s", field, data)
	}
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
	duplicate = bytes.Replace(duplicate, needle, []byte(`"`+variant+`"`), 1)
	insert := make([]byte, 0, len(data)+len(duplicate)+2)
	insert = append(insert, data[:valueEnd]...)
	insert = append(insert, ',', ' ')
	insert = append(insert, duplicate...)
	insert = append(insert, data[valueEnd:]...)
	return insert
}

func replaceFirstJSONFieldName(t *testing.T, data []byte, field, variant string) []byte {
	t.Helper()
	needle := []byte(`"` + field + `"`)
	replacement := []byte(`"` + variant + `"`)
	updated := bytes.Replace(data, needle, replacement, 1)
	if bytes.Equal(updated, data) {
		t.Fatalf("JSON fixture lacks field %q: %s", field, data)
	}
	return updated
}

func TestTrustRootRejectsCaseAliasDuplicateRevokedKeys(t *testing.T) {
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
  "Revoked_Keys": []`)
	duplicated := bytes.Replace(rootData, needle, replacement, 1)
	rawRoot := filepath.Join(t.TempDir(), "case-alias-trust-root.json")
	if err := os.WriteFile(rawRoot, duplicated, archiveMode); err != nil {
		t.Fatal(err)
	}
	if _, err := verifySignedRelease(outDir, rawRoot); err == nil || !strings.Contains(strings.ToLower(err.Error()), "duplicate") {
		t.Fatalf("verifySignedRelease(case-alias duplicate revoked_keys) error = %v, want duplicate-key rejection", err)
	}
	report := verifyOfflineRelease(outDir, rawRoot)
	reasons := strings.ToLower(offlineReasons(report))
	if report.Status != offlineStatusInvalid || !strings.Contains(reasons, "duplicate") {
		t.Fatalf("offline report with case-alias duplicate revoked_keys = %+v", report)
	}
	code, stdout, _, cliReport := runOfflineVerifyCLI(t, outDir, rawRoot)
	if code != 1 || cliReport.Status != offlineStatusInvalid || !strings.Contains(strings.ToLower(string(stdout)), "duplicate") {
		t.Fatalf("offline CLI with case-alias duplicate revoked_keys = code %d stdout=%q report=%+v", code, stdout, cliReport)
	}
}

func TestReleaseJSONDecodersRejectCaseAliasDuplicateKeys(t *testing.T) {
	outDir, _, _, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	read := func(name string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(outDir, name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	checksumsData := read("checksums.json")
	if _, err := decodeChecksums(duplicateJSONFieldVariant(t, checksumsData, "version", "Version")); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "duplicate") {
		t.Fatalf("decodeChecksums(case-alias duplicate version) error = %v, want duplicate-key rejection", err)
	}

	manifestData := read(manifestFileName("0.1.0"))
	var manifest releaseprototype.ReleaseManifest
	if err := decodeStrictJSON(duplicateJSONFieldVariant(t, manifestData, "schema_version", "Schema_Version"), &manifest, "release manifest"); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "duplicate") {
		t.Fatalf("decode manifest case-alias duplicate error = %v, want duplicate-key rejection", err)
	}

	signatureData := read(signatureFileName("0.1.0"))
	var bundle releaseprototype.SignatureBundle
	if err := decodeStrictJSON(duplicateJSONFieldVariant(t, signatureData, "schema_version", "Schema_Version"), &bundle, "signature bundle"); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "duplicate") {
		t.Fatalf("decode signature case-alias duplicate error = %v, want duplicate-key rejection", err)
	}

	sbomData := read(sbomFileName("0.1.0"))
	if _, err := parseSBOM(duplicateJSONFieldVariant(t, sbomData, "spdxVersion", "SPDXVersion")); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "duplicate") {
		t.Fatalf("parseSBOM case-alias duplicate error = %v, want duplicate-key rejection", err)
	}

	provenanceData := read(provenanceFileName("0.1.0"))
	if _, err := parseProvenance(duplicateJSONFieldVariant(t, provenanceData, "_type", "_Type")); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "duplicate") {
		t.Fatalf("parseProvenance case-alias duplicate error = %v, want duplicate-key rejection", err)
	}

	receipt, err := verifySignedRelease(outDir, rootPath)
	if err != nil {
		t.Fatal(err)
	}
	receiptData, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	var parsedReceipt releaseReceipt
	if err := decodeStrictJSON(duplicateJSONFieldVariant(t, append(receiptData, '\n'), "schema_version", "Schema_Version"), &parsedReceipt, "release receipt"); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "duplicate") {
		t.Fatalf("decode receipt case-alias duplicate error = %v, want duplicate-key rejection", err)
	}
}

func TestStrictJSONRejectsSingleCaseAliases(t *testing.T) {
	outDir, _, _, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	read := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	rootData := read(rootPath)
	if _, err := decodeTrustRoot(replaceFirstJSONFieldName(t, rootData, "schema_version", "Schema_Version")); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "unknown") {
		t.Fatalf("decodeTrustRoot(Schema_Version alias) error = %v, want exact-field rejection", err)
	}
	if _, err := decodeTrustRoot(replaceFirstJSONFieldName(t, rootData, "revoked_keys", "Revoked_Keys")); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "unknown") {
		t.Fatalf("decodeTrustRoot(Revoked_Keys alias) error = %v, want exact-field rejection", err)
	}
	aliasRoot := filepath.Join(t.TempDir(), "alias-trust-root.json")
	if err := os.WriteFile(aliasRoot, replaceFirstJSONFieldName(t, rootData, "schema_version", "Schema_Version"), archiveMode); err != nil {
		t.Fatal(err)
	}
	report := verifyOfflineRelease(outDir, aliasRoot)
	if report.Status != offlineStatusInvalid || !strings.Contains(strings.ToLower(offlineReasons(report)), "unknown") {
		t.Fatalf("offline report with Schema_Version trust-root alias = %+v", report)
	}

	checksumsData := read(filepath.Join(outDir, "checksums.json"))
	if _, err := decodeChecksums(replaceFirstJSONFieldName(t, checksumsData, "version", "Version")); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "unknown") {
		t.Fatalf("decodeChecksums(Version alias) error = %v, want exact-field rejection", err)
	}

	manifestData := read(filepath.Join(outDir, manifestFileName("0.1.0")))
	var manifest releaseprototype.ReleaseManifest
	if err := decodeStrictJSON(replaceFirstJSONFieldName(t, manifestData, "schema_version", "Schema_Version"), &manifest, "release manifest"); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "unknown") {
		t.Fatalf("decode manifest single case alias error = %v, want exact-field rejection", err)
	}

	signatureData := read(filepath.Join(outDir, signatureFileName("0.1.0")))
	var bundle releaseprototype.SignatureBundle
	if err := decodeStrictJSON(replaceFirstJSONFieldName(t, signatureData, "signer_id", "Signer_ID"), &bundle, "signature bundle"); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "unknown") {
		t.Fatalf("decode signature single case alias error = %v, want exact-field rejection", err)
	}

	sbomData := read(filepath.Join(outDir, sbomFileName("0.1.0")))
	if _, err := parseSBOM(replaceFirstJSONFieldName(t, sbomData, "spdxVersion", "SPDXVersion")); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "unknown") {
		t.Fatalf("parseSBOM single case alias error = %v, want exact-field rejection", err)
	}

	provenanceData := read(filepath.Join(outDir, provenanceFileName("0.1.0")))
	if _, err := parseProvenance(replaceFirstJSONFieldName(t, provenanceData, "predicateType", "PredicateType")); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "unknown") {
		t.Fatalf("parseProvenance single case alias error = %v, want exact-field rejection", err)
	}

	receipt, err := verifySignedRelease(outDir, rootPath)
	if err != nil {
		t.Fatal(err)
	}
	receiptData, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	var parsedReceipt releaseReceipt
	if err := decodeStrictJSON(replaceFirstJSONFieldName(t, append(receiptData, '\n'), "schema_version", "Schema_Version"), &parsedReceipt, "release receipt"); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "unknown") {
		t.Fatalf("decode receipt single case alias error = %v, want exact-field rejection", err)
	}
}

func TestStrictJSONPreservesUnknownTrailingAndCanonicalMapKeys(t *testing.T) {
	outDir, _, _, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	manifestPath := filepath.Join(outDir, manifestFileName("0.1.0"))
	manifestData, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest releaseprototype.ReleaseManifest
	withUnknown := bytes.Replace(manifestData, []byte("{"), []byte(`{"unexpected_field": true,`), 1)
	if err := decodeStrictJSON(withUnknown, &manifest, "release manifest"); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "unknown") {
		t.Fatalf("decode manifest unknown field error = %v, want unknown-field rejection", err)
	}
	if err := decodeStrictJSON(append(append([]byte{}, manifestData...), []byte(`{"extra":true}`)...), &manifest, "release manifest"); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "trailing") {
		t.Fatalf("decode manifest trailing data error = %v, want trailing-data rejection", err)
	}
	checksumsData, err := os.ReadFile(filepath.Join(outDir, "checksums.json"))
	if err != nil {
		t.Fatal(err)
	}
	checksums, err := decodeChecksums(checksumsData)
	if err != nil {
		t.Fatalf("decodeChecksums(valid canonical map keys) error = %v", err)
	}
	for _, host := range supportedHosts {
		asset, ok := checksums.Assets[host]
		if !ok || asset.Binaries["provright"] == "" || asset.Binaries["provright-corpus"] == "" {
			t.Fatalf("decodeChecksums lost canonical map entry for %s: %+v", host, checksums.Assets)
		}
	}
	report := verifyOfflineRelease(outDir, rootPath)
	if report.Status != offlineStatusValid || len(report.Reasons) != 0 {
		t.Fatalf("offline report with valid canonical map keys = %+v", report)
	}
}

func TestReleaseVerificationRejectsCorpusStrictJSONAliases(t *testing.T) {
	outDir, privateKey, signer, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	cases := []struct {
		name   string
		mutate func(t *testing.T, corpusDir string)
		want   string
	}{
		{
			name: "case_duplicate_case_alias",
			mutate: func(t *testing.T, corpusDir string) {
				t.Helper()
				path := filepath.Join(corpusDir, "cases", "clean", "case.json")
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				needle := []byte(`"schema_version": 1`)
				if !bytes.Contains(data, needle) {
					t.Fatalf("corpus manifest lacks schema_version: %s", data)
				}
				data = bytes.Replace(data, needle, []byte(`"schema_version": 1, "Schema_Version": 1`), 1)
				if err := os.WriteFile(path, data, archiveMode); err != nil {
					t.Fatal(err)
				}
			},
			want: "duplicate",
		},
		{
			name: "case_single_alias",
			mutate: func(t *testing.T, corpusDir string) {
				t.Helper()
				path := filepath.Join(corpusDir, "cases", "clean", "case.json")
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				needle := []byte(`"schema_version"`)
				if !bytes.Contains(data, needle) {
					t.Fatalf("corpus manifest lacks schema_version: %s", data)
				}
				data = bytes.Replace(data, needle, []byte(`"Schema_Version"`), 1)
				if err := os.WriteFile(path, data, archiveMode); err != nil {
					t.Fatal(err)
				}
			},
			want: "unknown",
		},
		{
			name: "lock_duplicate_case_alias",
			mutate: func(t *testing.T, corpusDir string) {
				t.Helper()
				digest := strings.Repeat("a", 64)
				data := []byte(`{"runlifecycle.dfy":"` + digest + `","RunLifecycle.dfy":"` + digest + `"}`)
				if err := os.WriteFile(filepath.Join(corpusDir, "cases", "clean", "lock.json"), data, archiveMode); err != nil {
					t.Fatal(err)
				}
			},
			want: "duplicate",
		},
		{
			name: "approved_single_alias",
			mutate: func(t *testing.T, corpusDir string) {
				t.Helper()
				data := []byte(`[{"File":"helper.dfy","declaration":"M.L","kind":"kind","reason":"reason"}]`)
				if err := os.WriteFile(filepath.Join(corpusDir, "cases", "clean", "approved.json"), data, archiveMode); err != nil {
					t.Fatal(err)
				}
			},
			want: "unknown",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			copyReleaseDir(t, outDir, dir)
			checksums := loadReleaseChecksums(t, dir)
			corpusDir := writeReleaseCorpusFixture(t)
			tc.mutate(t, corpusDir)
			entries, err := collectCorpusEntries(corpusDir)
			if err != nil {
				t.Fatal(err)
			}
			corpusArchive := filepath.Join(dir, checksums.Corpus.Archive)
			if err := os.Remove(corpusArchive); err != nil {
				t.Fatal(err)
			}
			if err := writeTarball(corpusArchive, entries, checksums.SourceDateEpoch); err != nil {
				t.Fatal(err)
			}
			rebindSignedRelease(t, dir, privateKey, signer)
			report := verifyOfflineRelease(dir, rootPath)
			reasons := strings.ToLower(offlineReasons(report))
			if report.Status != offlineStatusInvalid || !strings.Contains(reasons, "corpus:") || !strings.Contains(reasons, tc.want) {
				t.Fatalf("offline report for %s = %+v, want invalid corpus %q reason", tc.name, report, tc.want)
			}
			if err := verifyRelease(dir); err == nil || !strings.Contains(strings.ToLower(err.Error()), tc.want) {
				t.Fatalf("verifyRelease(%s) = %v, want %q rejection", tc.name, err, tc.want)
			}
		})
	}
}

func TestWorkflowReproducibilityComparisonUsesCompatibleModes(t *testing.T) {
	root := releaseRepoRoot(t)
	ciData, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	ci := string(ciData)
	modes := workflowReleaseModes(t, ci)
	normalDir := "$RUNNER_TEMP/dist"
	if mode, ok := modes[normalDir]; !ok || mode {
		t.Fatalf("CI normal release output %s mode = %v (present=%v), want present normal build", normalDir, mode, ok)
	}
	reproducibleDirs := map[string]bool{}
	for dir, reproducible := range modes {
		if reproducible {
			reproducibleDirs[dir] = true
		}
	}
	if len(reproducibleDirs) < 2 {
		t.Fatalf("CI reproducible release outputs = %v, want at least two independent outputs to diff", reproducibleDirs)
	}
	normalized := strings.ReplaceAll(ci, "\\\n", " ")
	diffCount := 0
	for _, line := range strings.Split(normalized, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "diff ") {
			continue
		}
		operands := quotedFields(trimmed)
		if len(operands) != 2 {
			t.Fatalf("CI diff line %q has %d quoted operands, want 2", trimmed, len(operands))
		}
		firstMode, firstKnown := modes[operands[0]]
		secondMode, secondKnown := modes[operands[1]]
		if firstKnown && secondKnown {
			if firstMode != secondMode {
				t.Fatalf("CI diff compares incompatible build modes: %q reproducible=%v vs %q reproducible=%v", operands[0], firstMode, operands[1], secondMode)
			}
			if firstMode && operands[0] == operands[1] {
				t.Fatalf("CI diff compares the same reproducible output %q", operands[0])
			}
			if firstMode {
				diffCount++
			}
		} else if strings.Contains(trimmed, normalDir) {
			t.Fatalf("CI diff compares normal release output %q with an unknown operand: %q", normalDir, trimmed)
		}
	}
	if diffCount == 0 {
		t.Error("CI does not diff two outputs both produced by the reproducible gate")
	}
	for _, want := range []string{
		"sha256sum -c SHA256SUMS",
		`-verify "$RUNNER_TEMP/dist" -structural`,
	} {
		if !strings.Contains(ci, want) {
			t.Errorf("ci.yml lacks %q", want)
		}
	}
	for dir := range reproducibleDirs {
		dirName := strings.TrimPrefix(dir, "$RUNNER_TEMP/")
		if !strings.Contains(ci, `-verify "$RUNNER_TEMP/`+dirName+`" -structural`) {
			t.Errorf("ci.yml does not structurally verify reproducible output %s", dir)
		}
	}
}

func TestNormalAndReproducibleOutputsDifferOnlyInAttestations(t *testing.T) {
	corpusDir := writeReleaseCorpusFixture(t)
	normalDir := t.TempDir()
	normalCfg := newReleaseConfig(t, normalDir, corpusDir, stubPluginDLL(t))
	normalCfg.BuildMetadata = testReleaseMetadata()
	normalCfg.BuildMetadata.Reproducible = false
	if err := buildRelease(normalCfg); err != nil {
		t.Fatalf("normal buildRelease() error = %v", err)
	}
	reproDir := t.TempDir()
	reproCfg := testReproducibleConfig(t, reproDir, corpusDir)
	dll := []byte("stub FormalGateFacts.dll bytes\n")
	var stdout bytes.Buffer
	if err := runReproducibleBuild(reproCfg, &stdout, testPluginBuilder(t, dll)); err != nil {
		t.Fatalf("runReproducibleBuild() error = %v", err)
	}
	normalEntries, err := os.ReadDir(normalDir)
	if err != nil {
		t.Fatal(err)
	}
	reproEntries, err := os.ReadDir(reproDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(normalEntries) != 10 || len(reproEntries) != 10 {
		t.Fatalf("normal/reproducible output counts = %d/%d, want 10/10", len(normalEntries), len(reproEntries))
	}
	normalNames := make([]string, len(normalEntries))
	reproNames := make([]string, len(reproEntries))
	for i := range normalEntries {
		normalNames[i] = normalEntries[i].Name()
		reproNames[i] = reproEntries[i].Name()
	}
	if strings.Join(normalNames, "\n") != strings.Join(reproNames, "\n") {
		t.Fatalf("normal/reproducible file sets differ:\n%v\n%v", normalNames, reproNames)
	}
	assertReproducibilityDifference := func(name, wantNormal, wantRepro string) {
		t.Helper()
		normalData, err := os.ReadFile(filepath.Join(normalDir, name))
		if err != nil {
			t.Fatal(err)
		}
		reproData, err := os.ReadFile(filepath.Join(reproDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Equal(normalData, reproData) {
			t.Fatalf("%s is identical between normal and reproducible builds", name)
		}
		if !strings.Contains(string(normalData), wantNormal) || !strings.Contains(string(reproData), wantRepro) {
			t.Fatalf("%s does not record expected reproducibility claims %q/%q", name, wantNormal, wantRepro)
		}
	}
	sbomName := sbomFileName("0.1.0")
	provenanceName := provenanceFileName("0.1.0")
	checksumsName := "checksums.json"
	assertReproducibilityDifference(sbomName, "reproducible_environment=false", "reproducible_environment=true")
	assertReproducibilityDifference(provenanceName, `"reproducible_environment": false`, `"reproducible_environment": true`)
	normalChecksums, err := os.ReadFile(filepath.Join(normalDir, checksumsName))
	if err != nil {
		t.Fatal(err)
	}
	reproChecksums, err := os.ReadFile(filepath.Join(reproDir, checksumsName))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(normalChecksums, reproChecksums) {
		t.Fatal("checksums.json is identical between normal and reproducible builds")
	}
	differing := map[string]bool{sbomName: true, provenanceName: true, checksumsName: true}
	for _, entry := range normalEntries {
		name := entry.Name()
		normalData, err := os.ReadFile(filepath.Join(normalDir, name))
		if err != nil {
			t.Fatal(err)
		}
		reproData, err := os.ReadFile(filepath.Join(reproDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if differing[name] {
			if bytes.Equal(normalData, reproData) {
				t.Errorf("%s should differ only by its honesty metadata but is identical", name)
			}
			continue
		}
		if !bytes.Equal(normalData, reproData) {
			t.Errorf("%s differs between normal and reproducible builds outside attestations", name)
		}
	}
	if err := verifyRelease(normalDir); err != nil {
		t.Fatalf("verifyRelease(normal) error = %v", err)
	}
	if err := verifyRelease(reproDir); err != nil {
		t.Fatalf("verifyRelease(reproducible) error = %v", err)
	}
}

func TestHostileGoFeatureEnvironmentCannotAlterBinaryDigests(t *testing.T) {
	cases := []struct {
		name   string
		target buildTarget
		first  map[string]string
		last   map[string]string
	}{
		{
			name:   "linux_386_go386",
			target: buildTarget{goos: "linux", goarch: "386"},
			first: map[string]string{
				"GO386": "softfloat",
			},
			last: map[string]string{
				"GO386": "sse2",
			},
		},
		{
			name:   "linux_amd64_goamd64",
			target: buildTarget{goos: "linux", goarch: "amd64"},
			first: map[string]string{
				"GOAMD64":   "v1",
				"GODEBUG":   "asyncpreemptoff=1",
				"GOFIPS140": "off",
			},
			last: map[string]string{
				"GOAMD64":   "v3",
				"GODEBUG":   "x=1",
				"GOFIPS140": "latest",
			},
		},
		{
			name:   "linux_arm64_goarm64",
			target: buildTarget{goos: "linux", goarch: "arm64"},
			first: map[string]string{
				"GOARM64": "v8.0",
				"GODEBUG": "asyncpreemptoff=1",
			},
			last: map[string]string{
				"GOARM64": "v9.0",
				"GODEBUG": "x=1",
			},
		},
	}
	moduleRoot := releaseRepoRoot(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			build := func(env map[string]string) string {
				t.Helper()
				for key, value := range env {
					t.Setenv(key, value)
				}
				outDir := t.TempDir()
				outPath := filepath.Join(outDir, "provright")
				if err := buildBinary(moduleRoot, tc.target, "provright", outPath, "0.1.0", ""); err != nil {
					t.Fatalf("buildBinary(%s/%s) error = %v", tc.target.goos, tc.target.goarch, err)
				}
				digest, err := hashFile(outPath)
				if err != nil {
					t.Fatal(err)
				}
				return digest
			}
			first := build(tc.first)
			second := build(tc.last)
			if first != second {
				t.Fatalf("hostile architecture-feature environment changed binary digest: %s != %s", first, second)
			}
		})
	}
}

func TestProvenanceAndReportAgreeAfterHostileEnvironment(t *testing.T) {
	for key, value := range map[string]string{
		"GO386":     "softfloat",
		"GOAMD64":   "v3",
		"GOARM":     "7",
		"GOARM64":   "v9.0",
		"GOMIPS":    "softfloat",
		"GOMIPS64":  "softfloat",
		"GOPPC64":   "power10",
		"GORISCV64": "rva22u64",
		"GOWASM":    "satconv,signext",
		"GOFIPS140": "latest",
		"GODEBUG":   "x=1",
	} {
		t.Setenv(key, value)
	}
	corpusDir := writeReleaseCorpusFixture(t)
	outDir := t.TempDir()
	cfg := testReproducibleConfig(t, outDir, corpusDir)
	dll := []byte("stub FormalGateFacts.dll bytes\n")
	var stdout bytes.Buffer
	if err := runReproducibleBuild(cfg, &stdout, testPluginBuilder(t, dll)); err != nil {
		t.Fatalf("runReproducibleBuild() error = %v", err)
	}
	var report reproducibilityReport
	if err := decodeStrictJSON(stdout.Bytes(), &report, "reproducibility report"); err != nil {
		t.Fatalf("decode reproducibility report: %v", err)
	}
	checksums := loadReleaseChecksums(t, outDir)
	statement, err := parseProvenance(readReleaseAttestation(t, outDir, checksums.Provenance.File))
	if err != nil {
		t.Fatal(err)
	}
	ext := statement.Predicate.BuildDefinition.ExternalParameters
	if !slices.Equal(report.Inputs.GoBuildFlags, releaseBuildFlags("0.1.0")) {
		t.Fatalf("report go_build_flags = %v, want %v", report.Inputs.GoBuildFlags, releaseBuildFlags("0.1.0"))
	}
	if !slices.Equal(ext.GoBuildFlags, report.Inputs.GoBuildFlags) {
		t.Fatalf("provenance go_build_flags = %v, report = %v", ext.GoBuildFlags, report.Inputs.GoBuildFlags)
	}
	if ext.GoVersion != report.Inputs.GoVersion || ext.GoVersion != pinnedGoVersion {
		t.Fatalf("provenance go_version = %q, report = %q, pinned = %q", ext.GoVersion, report.Inputs.GoVersion, pinnedGoVersion)
	}
	if !slices.Equal(ext.TargetHosts, report.Inputs.TargetHosts) || !slices.Equal(ext.TargetHosts, sortedTargetHosts()) {
		t.Fatalf("provenance target_hosts = %v, report = %v, supported = %v", ext.TargetHosts, report.Inputs.TargetHosts, sortedTargetHosts())
	}
	if ext.DotnetSDKVersion != report.Inputs.DotnetSDKVersion ||
		ext.DotnetRuntimeVersion != report.Inputs.DotnetRuntimeVersion ||
		ext.DafnyVersion != report.Inputs.DafnyVersion ||
		!slices.Equal(ext.DafnyAssemblies, report.Inputs.DafnyAssemblies) {
		t.Fatalf("provenance and report plugin inputs disagree: %+v vs %+v", ext, report.Inputs)
	}
	if report.SchemaVersion != reproducibleReportSchemaVersion || !report.Reproducible {
		t.Fatalf("report header = %+v", report)
	}
	if err := verifyRelease(outDir); err != nil {
		t.Fatalf("verifyRelease(reproducible with hostile env) error = %v", err)
	}
}

func TestOfflineReportReasonRedactionPreservesRelativePathText(t *testing.T) {
	outDir, _, _, rootPath := signedReleaseFixture(t, releaseprototype.SignerKindOrganization)
	work := t.TempDir()
	cases := []string{"release", "a", "manifest", "bundle"}
	for _, relDir := range cases {
		t.Run("relative_"+relDir, func(t *testing.T) {
			t.Chdir(work)
			releaseDir := filepath.Join(work, relDir)
			copyReleaseDir(t, outDir, releaseDir)
			if err := os.WriteFile(filepath.Join(releaseDir, manifestFileName("0.1.0")), []byte(`{"schema_version": 1`), archiveMode); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(releaseDir, signatureFileName("0.1.0")), []byte(`{"schema_version": 1`), archiveMode); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(releaseDir, "extra.txt"), []byte("extra\n"), archiveMode); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(filepath.Join(releaseDir, "provright-0.1.0-linux-amd64.tar.gz")); err != nil {
				t.Fatal(err)
			}
			report := verifyOfflineRelease(relDir, rootPath)
			reasons := offlineReasons(report)
			if report.Status != offlineStatusInvalid {
				t.Fatalf("offline report status = %q, want invalid: %+v", report.Status, report)
			}
			for _, want := range []string{
				"release manifest:",
				"signature bundle:",
				"extra asset: extra.txt",
				"missing asset: provright-0.1.0-linux-amd64.tar.gz",
			} {
				if !strings.Contains(reasons, want) {
					t.Errorf("reasons lack stable text %q:\n%s", want, reasons)
				}
			}
			for _, corrupted := range []string{"rele<release>se", "m<release>nifest", "sign<release>ture"} {
				if strings.Contains(reasons, corrupted) {
					t.Errorf("reason redaction corrupted reason text with %q:\n%s", corrupted, reasons)
				}
			}
			if strings.Contains(reasons, "<release> manifest") || strings.Contains(reasons, "<release> bundle") {
				t.Errorf("reason prefixes were redacted:\n%s", reasons)
			}
			rendered, err := renderOfflineVerificationReport(report)
			if err != nil {
				t.Fatal(err)
			}
			for _, hostPath := range []string{work, outDir, rootPath} {
				if hostPath != "" && strings.Contains(string(rendered), hostPath) {
					t.Errorf("offline report leaked host path %q:\n%s", hostPath, rendered)
				}
			}
			var stdout, stderr bytes.Buffer
			code := Run([]string{"-verify", relDir, "-trust-root", rootPath}, &stdout, &stderr)
			if code != 1 || stderr.Len() != 0 {
				t.Fatalf("offline CLI exit = %d stderr = %q", code, stderr.String())
			}
			var cliReport offlineVerificationReport
			if err := decodeStrictJSON(stdout.Bytes(), &cliReport, "offline verification report"); err != nil {
				t.Fatalf("decode offline CLI report: %v (stdout=%q)", err, stdout.String())
			}
			if cliReport.Status != offlineStatusInvalid || !strings.Contains(offlineReasons(cliReport), "release manifest:") {
				t.Fatalf("offline CLI report = %+v", cliReport)
			}
			for _, hostPath := range []string{work, outDir, rootPath} {
				if hostPath != "" && strings.Contains(stdout.String(), hostPath) {
					t.Errorf("offline CLI report leaked host path %q:\n%s", hostPath, stdout.String())
				}
			}
			renderedAgain, err := renderOfflineVerificationReport(verifyOfflineRelease(relDir, rootPath))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(rendered, renderedAgain) {
				t.Fatalf("offline report is not deterministic:\n%s\n%s", rendered, renderedAgain)
			}
		})
	}

	t.Run("absolute_release_path_redacted", func(t *testing.T) {
		releaseDir := filepath.Join(t.TempDir(), "release")
		copyReleaseDir(t, outDir, releaseDir)
		if err := os.Remove(filepath.Join(releaseDir, "provright-0.1.0-linux-amd64.tar.gz")); err != nil {
			t.Fatal(err)
		}
		report := verifyOfflineRelease(releaseDir, rootPath)
		reasons := offlineReasons(report)
		if report.Status != offlineStatusInvalid || !strings.Contains(reasons, "<release>/") {
			t.Fatalf("absolute release reasons not redacted with <release> label: %+v", report)
		}
		rendered, err := renderOfflineVerificationReport(report)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(rendered), releaseDir) || strings.Contains(string(rendered), work) {
			t.Fatalf("absolute offline report leaked host path:\n%s", rendered)
		}
	})

	t.Run("finalize_redacts_absolute_and_temp_paths_without_word_corruption", func(t *testing.T) {
		verifier := &offlineVerifier{
			dir:           "a",
			trustRootPath: "/host/trust/trust-root.json",
			tempRoot:      "/tmp/provright-offline-verify-123",
			seenReasons:   map[string]bool{},
			report: offlineVerificationReport{
				Reasons: []string{
					"release manifest: decode release manifest: unexpected EOF",
					"open a/archive.tar.gz: no such file or directory",
					"open /tmp/provright-offline-verify-123/corpus: no such file or directory",
					"open /host/trust/trust-root.json: no such file or directory",
					"extra asset: release-receipt.json",
					"a valid reason remains readable",
				},
			},
		}
		verifier.finalize()
		want := []string{
			"release manifest: decode release manifest: unexpected EOF",
			"open <release>/archive.tar.gz: no such file or directory",
			"open <extraction>/corpus: no such file or directory",
			"open <trust-root>: no such file or directory",
			"extra asset: release-receipt.json",
			"a valid reason remains readable",
		}
		if strings.Join(verifier.report.Reasons, "\n") != strings.Join(want, "\n") {
			t.Fatalf("finalize reasons =\n%s\nwant:\n%s", strings.Join(verifier.report.Reasons, "\n"), strings.Join(want, "\n"))
		}
		if verifier.report.Status != offlineStatusValid {
			t.Fatalf("finalize status with no failure = %q", verifier.report.Status)
		}
	})
}

func TestDotnetSDKGlobalJSONPinsExactVersion(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(releaseRepoRoot(t), "global.json"))
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		SDK struct {
			Version     string `json:"version"`
			RollForward string `json:"rollForward"`
		} `json:"sdk"`
	}
	if err := decodeStrictJSON(data, &config, "global.json"); err != nil {
		t.Fatal(err)
	}
	if config.SDK.Version != pinnedDotnetSDKVersion || config.SDK.RollForward != "disable" {
		t.Fatalf("global.json SDK pin = %+v, want version %s rollForward disable", config.SDK, pinnedDotnetSDKVersion)
	}
}
