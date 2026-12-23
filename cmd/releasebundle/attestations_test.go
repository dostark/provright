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
)

func buildAttestedRelease(t *testing.T) (string, releaseConfig) {
	t.Helper()
	corpusDir := writeReleaseCorpusFixture(t)
	pluginPath := stubPluginDLL(t)
	outDir := t.TempDir()
	cfg := newReleaseConfig(t, outDir, corpusDir, pluginPath)
	cfg.BuildMetadata.Reproducible = true
	if err := buildRelease(cfg); err != nil {
		t.Fatalf("buildRelease() error = %v", err)
	}
	return outDir, cfg
}

func loadReleaseChecksums(t *testing.T, dir string) Checksums {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "checksums.json"))
	if err != nil {
		t.Fatal(err)
	}
	checksums, err := decodeChecksums(data)
	if err != nil {
		t.Fatal(err)
	}
	return checksums
}

func writeReleaseChecksums(t *testing.T, dir string, checksums Checksums) {
	t.Helper()
	data, err := json.MarshalIndent(checksums, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(filepath.Join(dir, "checksums.json"), data, archiveMode); err != nil {
		t.Fatal(err)
	}
}

func readReleaseAttestation(t *testing.T, dir, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func mutateProvenance(t *testing.T, dir string, mutate func(*provenanceStatement)) {
	t.Helper()
	checksums := loadReleaseChecksums(t, dir)
	data := readReleaseAttestation(t, dir, checksums.Provenance.File)
	statement, err := parseProvenance(data)
	if err != nil {
		t.Fatal(err)
	}
	mutate(&statement)
	updated, err := json.MarshalIndent(statement, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	updated = append(updated, '\n')
	if err := os.WriteFile(filepath.Join(dir, checksums.Provenance.File), updated, archiveMode); err != nil {
		t.Fatal(err)
	}
	checksums.Provenance.SHA256 = hashBytes(updated)
	writeReleaseChecksums(t, dir, checksums)
}

func packagesNamed(doc sbomDocument, name string) []sbomPackage {
	var packages []sbomPackage
	for _, pkg := range doc.Packages {
		if pkg.Name == name {
			packages = append(packages, pkg)
		}
	}
	return packages
}

func packageChecksum(pkg sbomPackage) string {
	for _, checksum := range pkg.Checksums {
		if checksum.Algorithm == "SHA256" {
			return checksum.ChecksumValue
		}
	}
	return ""
}

func TestSBOMListsGateAndRunner(t *testing.T) {
	outDir, _ := buildAttestedRelease(t)
	checksums := loadReleaseChecksums(t, outDir)
	sbomData := readReleaseAttestation(t, outDir, checksums.SBOM.File)
	doc, err := parseSBOM(sbomData)
	if err != nil {
		t.Fatalf("parseSBOM() error = %v", err)
	}
	wantGate := map[string]bool{}
	wantRunner := map[string]bool{}
	for _, host := range supportedHosts {
		asset := checksums.Assets[host]
		wantGate[asset.Binaries["provright"]] = true
		wantRunner[asset.Binaries["provright-corpus"]] = true
	}
	for name, want := range map[string]map[string]bool{
		"provright":        wantGate,
		"provright-corpus": wantRunner,
	} {
		packages := packagesNamed(doc, name)
		if len(packages) != len(want) {
			t.Fatalf("SBOM packages named %q = %d, want %d", name, len(packages), len(want))
		}
		got := map[string]bool{}
		for _, pkg := range packages {
			if pkg.VersionInfo != checksums.Version {
				t.Errorf("SBOM package %s version = %q, want %q", name, pkg.VersionInfo, checksums.Version)
			}
			digest := packageChecksum(pkg)
			if !isHexDigest(digest) {
				t.Errorf("SBOM package %s digest = %q", name, digest)
			}
			got[digest] = true
		}
		for digest := range want {
			if !got[digest] {
				t.Errorf("SBOM packages named %q lack digest %s", name, digest)
			}
		}
	}
	if strings.Contains(string(sbomData), releaseRepoRoot(t)) {
		t.Error("SBOM contains a repository host path")
	}
}

func TestSBOMListsPluginAndToolchain(t *testing.T) {
	outDir, _ := buildAttestedRelease(t)
	checksums := loadReleaseChecksums(t, outDir)
	sbomData := readReleaseAttestation(t, outDir, checksums.SBOM.File)
	doc, err := parseSBOM(sbomData)
	if err != nil {
		t.Fatalf("parseSBOM() error = %v", err)
	}
	pluginPackages := packagesNamed(doc, pluginDLLName)
	if len(pluginPackages) != 1 {
		t.Fatalf("SBOM plugin packages = %d, want 1", len(pluginPackages))
	}
	if pluginPackages[0].VersionInfo != checksums.Version ||
		packageChecksum(pluginPackages[0]) != checksums.Plugin.DLLSHA256 {
		t.Errorf("SBOM plugin package = %+v, want version %s checksum %s",
			pluginPackages[0], checksums.Version, checksums.Plugin.DLLSHA256)
	}
	requiredVersions := map[string]string{
		"go":           testReleaseMetadata().GoVersion,
		".NET SDK":     pinnedDotnetSDKVersion,
		".NET Runtime": pinnedDotnetRuntimeVersion,
		"Dafny":        releaseDafnyVersion,
	}
	for name, wantVersion := range requiredVersions {
		packages := packagesNamed(doc, name)
		if len(packages) != 1 || packages[0].VersionInfo != wantVersion {
			t.Errorf("SBOM packages named %q = %+v, want one with version %q", name, packages, wantVersion)
		}
	}
	for _, assembly := range pinnedDafnyAssemblies {
		packages := packagesNamed(doc, assembly.Name)
		if len(packages) != 1 {
			t.Errorf("SBOM assembly packages named %q = %d, want 1", assembly.Name, len(packages))
			continue
		}
		if packages[0].VersionInfo != releaseDafnyVersion ||
			packageChecksum(packages[0]) != assembly.SHA256 {
			t.Errorf("SBOM assembly package %s = %+v, want version %s checksum %s",
				assembly.Name, packages[0], releaseDafnyVersion, assembly.SHA256)
		}
	}
	comment := doc.Comment
	if !strings.Contains(comment, checksums.SourceRevision) {
		t.Errorf("SBOM comment lacks source revision %s: %q", checksums.SourceRevision, comment)
	}
	for _, flag := range releaseBuildFlags(checksums.Version) {
		if !strings.Contains(comment, flag) {
			t.Errorf("SBOM comment lacks build flag %q: %q", flag, comment)
		}
	}
	packageIDs := map[string]string{}
	for _, pkg := range doc.Packages {
		packageIDs[pkg.Name] = pkg.SPDXID
	}
	pluginID := packageIDs[pluginDLLName]
	dependencies := map[string]bool{}
	for _, relationship := range doc.Relationships {
		if relationship.SPDXElementID == pluginID && relationship.RelationshipType == "DEPENDS_ON" {
			dependencies[relationship.RelatedSPDXElement] = true
		}
	}
	if !dependencies[packageIDs[".NET Runtime"]] {
		t.Error("SBOM plugin package does not depend on the .NET runtime package")
	}
	for _, assembly := range pinnedDafnyAssemblies {
		if !dependencies[packageIDs[assembly.Name]] {
			t.Errorf("SBOM plugin package does not depend on %s", assembly.Name)
		}
	}
	if strings.Contains(string(sbomData), releaseRepoRoot(t)) {
		t.Error("SBOM contains a repository host path")
	}
}

func TestSBOMParsesAndRejectsUnknownSchema(t *testing.T) {
	outDir, _ := buildAttestedRelease(t)
	checksums := loadReleaseChecksums(t, outDir)
	sbomData := readReleaseAttestation(t, outDir, checksums.SBOM.File)
	doc, err := parseSBOM(sbomData)
	if err != nil {
		t.Fatalf("parseSBOM(valid) error = %v", err)
	}
	doc.SPDXVersion = "SPDX-2.2"
	mutated, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	mutated = append(mutated, '\n')
	if _, err := parseSBOM(mutated); err == nil {
		t.Fatal("parseSBOM() accepted an unknown SPDX schema version")
	}
	if err := os.WriteFile(filepath.Join(outDir, checksums.SBOM.File), mutated, archiveMode); err != nil {
		t.Fatal(err)
	}
	checksums.SBOM.SHA256 = hashBytes(mutated)
	writeReleaseChecksums(t, outDir, checksums)
	err = verifyRelease(outDir)
	if err == nil || !strings.Contains(err.Error(), "SPDX") {
		t.Fatalf("verifyRelease() error = %v, want SPDX schema rejection", err)
	}
}

func TestProvenanceBindsSourceRevision(t *testing.T) {
	outDir, _ := buildAttestedRelease(t)
	checksums := loadReleaseChecksums(t, outDir)
	provenanceData := readReleaseAttestation(t, outDir, checksums.Provenance.File)
	statement, err := parseProvenance(provenanceData)
	if err != nil {
		t.Fatalf("parseProvenance() error = %v", err)
	}
	gotRevision := statement.Predicate.BuildDefinition.ExternalParameters.SourceRevision
	if gotRevision != checksums.SourceRevision {
		t.Fatalf("provenance source_revision = %q, want %q", gotRevision, checksums.SourceRevision)
	}
	found := false
	for _, dependency := range statement.Predicate.BuildDefinition.ResolvedDependencies {
		if strings.Contains(dependency.URI, checksums.SourceRevision) {
			found = true
		}
	}
	if !found {
		t.Errorf("provenance resolved dependencies do not reference source revision %s", checksums.SourceRevision)
	}
	if err := verifyRelease(outDir); err != nil {
		t.Fatalf("verifyRelease() error = %v", err)
	}
	mutateProvenance(t, outDir, func(statement *provenanceStatement) {
		statement.Predicate.BuildDefinition.ExternalParameters.SourceRevision = strings.Repeat("a", 40)
	})
	err = verifyRelease(outDir)
	if err == nil || !strings.Contains(err.Error(), "source_revision") {
		t.Fatalf("verifyRelease() error = %v, want source_revision rejection", err)
	}
}

func TestProvenanceBindsOutputDigests(t *testing.T) {
	outDir, _ := buildAttestedRelease(t)
	checksums := loadReleaseChecksums(t, outDir)
	provenanceData := readReleaseAttestation(t, outDir, checksums.Provenance.File)
	statement, err := parseProvenance(provenanceData)
	if err != nil {
		t.Fatalf("parseProvenance() error = %v", err)
	}
	expected := map[string]string{}
	for _, host := range supportedHosts {
		asset := checksums.Assets[host]
		expected[asset.Archive] = asset.SHA256
	}
	expected[checksums.Plugin.Archive] = checksums.Plugin.SHA256
	expected[checksums.Corpus.Archive] = checksums.Corpus.SHA256
	expected[checksums.SBOM.File] = checksums.SBOM.SHA256
	if len(statement.Subject) != len(expected) {
		t.Fatalf("provenance subjects = %d, want %d", len(statement.Subject), len(expected))
	}
	for _, subject := range statement.Subject {
		want, ok := expected[subject.Name]
		if !ok {
			t.Errorf("provenance has unexpected subject %q", subject.Name)
			continue
		}
		if got := subject.Digest["sha256"]; got != want {
			t.Errorf("provenance subject %s digest = %q, want %q", subject.Name, got, want)
		}
		actual, err := hashFile(filepath.Join(outDir, subject.Name))
		if err != nil {
			t.Fatal(err)
		}
		if actual != want {
			t.Errorf("artifact %s digest = %s, provenance subject = %s", subject.Name, actual, want)
		}
	}
	if !slices.IsSortedFunc(statement.Subject, func(a, b provenanceSubject) int {
		return strings.Compare(a.Name, b.Name)
	}) {
		t.Errorf("provenance subjects are not sorted: %+v", statement.Subject)
	}
	if err := verifyRelease(outDir); err != nil {
		t.Fatalf("verifyRelease() error = %v", err)
	}
}

func TestProvenanceRejectsWorkflowIdentityMismatch(t *testing.T) {
	outDir, _ := buildAttestedRelease(t)
	mutateProvenance(t, outDir, func(statement *provenanceStatement) {
		statement.Predicate.RunDetails.Builder.ID = "https://example.invalid/workflow.yml"
	})
	err := verifyRelease(outDir)
	if err == nil || !strings.Contains(err.Error(), "workflow identity") {
		t.Fatalf("verifyRelease() error = %v, want workflow identity rejection", err)
	}
}

func TestProvenanceRejectsSubjectDigestMismatch(t *testing.T) {
	outDir, _ := buildAttestedRelease(t)
	mutateProvenance(t, outDir, func(statement *provenanceStatement) {
		statement.Subject[0].Digest["sha256"] = strings.Repeat("0", 64)
	})
	err := verifyRelease(outDir)
	if err == nil || !strings.Contains(err.Error(), "subject digest mismatch") {
		t.Fatalf("verifyRelease() error = %v, want subject digest rejection", err)
	}
}

func TestSBOMAndProvenanceNotIncludedInArtifactArchive(t *testing.T) {
	outDir, _ := buildAttestedRelease(t)
	checksums := loadReleaseChecksums(t, outDir)
	attestations := []string{checksums.SBOM.File, checksums.Provenance.File}
	for _, name := range attestations {
		info, err := os.Lstat(filepath.Join(outDir, name))
		if err != nil {
			t.Fatalf("stat attestation %s: %v", name, err)
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			t.Fatalf("attestation %s is not a non-empty regular file", name)
		}
	}
	var archives []string
	for _, host := range supportedHosts {
		archives = append(archives, checksums.Assets[host].Archive)
	}
	archives = append(archives, checksums.Plugin.Archive, checksums.Corpus.Archive)
	for _, archive := range archives {
		for _, entry := range readTarEntries(t, filepath.Join(outDir, archive)) {
			for _, attestation := range attestations {
				if entry.name == attestation || strings.HasSuffix(entry.name, ".spdx.json") ||
					strings.Contains(entry.name, "provenance") {
					t.Errorf("archive %s contains attestation entry %q", archive, entry.name)
				}
			}
		}
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"-verify", outDir, "-structural"}, &stdout, &stderr); code != 0 {
		t.Fatalf("structural verify = exit %d stderr=%q", code, stderr.String())
	}
}
