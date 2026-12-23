//go:build releasebundle

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func testPluginInputs() pluginBuildInputs {
	return pluginBuildInputs{
		DotnetSDKVersion:     pinnedDotnetSDKVersion,
		DotnetRuntimeVersion: pinnedDotnetRuntimeVersion,
		DafnyVersion:         releaseDafnyVersion,
		DafnyAssemblies:      slices.Clone(pinnedDafnyAssemblies),
	}
}

func writeStubPluginResult(workRoot string, dll []byte) (pluginBuildResult, error) {
	if err := os.MkdirAll(workRoot, dirMode); err != nil {
		return pluginBuildResult{}, err
	}
	path := filepath.Join(workRoot, pluginDLLName)
	if err := os.WriteFile(path, dll, archiveMode); err != nil {
		return pluginBuildResult{}, err
	}
	return pluginBuildResult{
		DLLPath:   path,
		DLLSHA256: hashBytes(dll),
		Inputs:    testPluginInputs(),
	}, nil
}

func testPluginBuilder(t *testing.T, dll []byte) pluginBuilder {
	t.Helper()
	return func(workRoot, _, _ string) (pluginBuildResult, error) {
		return writeStubPluginResult(workRoot, dll)
	}
}

func testReproducibleConfig(t *testing.T, outDir, corpusDir string) reproducibleConfig {
	t.Helper()
	cfg := newReleaseConfig(t, outDir, corpusDir, "")
	return reproducibleConfig{
		Version:         cfg.Version,
		Tag:             cfg.Tag,
		OutDir:          cfg.OutDir,
		SourceDateEpoch: cfg.SourceDateEpoch,
		CorpusDir:       cfg.CorpusDir,
		ModuleRoot:      cfg.ModuleRoot,
		PluginSource:    filepath.Join(cfg.ModuleRoot, "plugin"),
		SourceRevision:  testReproducibleRevision,
		fixtureMode:     true,
	}
}

func testDafnyHome(t *testing.T) string {
	t.Helper()
	if home := os.Getenv("PROVRIGHT_DAFNY_HOME"); home != "" {
		return home
	}
	binaryPath := os.Getenv("PROVRIGHT_DAFNY")
	if binaryPath == "" {
		var err error
		binaryPath, err = exec.LookPath("dafny")
		if err != nil {
			return ""
		}
	}
	resolved, err := filepath.EvalSymlinks(binaryPath)
	if err != nil {
		resolved = binaryPath
	}
	return filepath.Dir(resolved)
}

func testDotnetAvailable() bool {
	if os.Getenv("PROVRIGHT_DOTNET") != "" {
		return true
	}
	_, err := exec.LookPath("dotnet")
	return err == nil
}

func TestReproducibleBuildsAllHosts(t *testing.T) {
	corpusDir := writeReleaseCorpusFixture(t)
	outDir := t.TempDir()
	cfg := testReproducibleConfig(t, outDir, corpusDir)
	var stdout bytes.Buffer
	dll := []byte("stub FormalGateFacts.dll bytes\n")
	if err := runReproducibleBuild(cfg, &stdout, testPluginBuilder(t, dll)); err != nil {
		t.Fatalf("runReproducibleBuild() error = %v", err)
	}

	var report reproducibilityReport
	decoder := json.NewDecoder(bytes.NewReader(stdout.Bytes()))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&report); err != nil {
		t.Fatalf("decode reproducibility report: %v", err)
	}
	if report.SchemaVersion != reproducibleReportSchemaVersion || !report.Reproducible {
		t.Fatalf("report header = %+v", report)
	}
	if len(report.Artifacts) != 10 {
		t.Fatalf("report artifacts = %d, want 10", len(report.Artifacts))
	}
	artifacts := map[string]string{}
	for _, artifact := range report.Artifacts {
		if !isHexDigest(artifact.SHA256) {
			t.Errorf("artifact %s digest = %q", artifact.Name, artifact.SHA256)
		}
		artifacts[artifact.Name] = artifact.SHA256
	}
	for _, host := range supportedHosts {
		goos, goarch, _ := strings.Cut(host, "/")
		name := fmt.Sprintf("provright-%s-%s-%s.tar.gz", cfg.Version, goos, goarch)
		want, ok := artifacts[name]
		if !ok {
			t.Errorf("report lacks %s", name)
			continue
		}
		actual, err := hashFile(filepath.Join(outDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if actual != want {
			t.Errorf("%s report digest = %s, file digest = %s", name, want, actual)
		}
	}
	entries, err := os.ReadDir(outDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 10 {
		t.Fatalf("release output count = %d, want 10: %v", len(entries), entries)
	}
	seenBinaries := map[string]bool{}
	for _, binary := range report.Binaries {
		if !isHexDigest(binary.SHA256) {
			t.Errorf("binary %s/%s digest = %q", binary.Host, binary.Binary, binary.SHA256)
		}
		seenBinaries[binary.Host+"/"+binary.Binary] = true
	}
	if len(seenBinaries) != len(supportedHosts)*2 {
		t.Fatalf("report binaries = %v, want %d entries", seenBinaries, len(supportedHosts)*2)
	}
	for _, host := range supportedHosts {
		for _, binary := range []string{"provright", "provright-corpus"} {
			if !seenBinaries[host+"/"+binary] {
				t.Errorf("report lacks binary digest for %s/%s", host, binary)
			}
		}
	}
	if err := verifyRelease(outDir); err != nil {
		t.Fatalf("verifyRelease() error = %v", err)
	}
}

func TestReproducibleBuildsPluginArchive(t *testing.T) {
	if !testDotnetAvailable() {
		t.Skip("dotnet is not available")
	}
	dafnyHome := testDafnyHome(t)
	if dafnyHome == "" {
		t.Skip("Dafny is not available; set PROVRIGHT_DAFNY_HOME or put dafny on PATH")
	}
	pluginSource := filepath.Join(releaseRepoRoot(t), "plugin")
	firstRoot := t.TempDir()
	secondRoot := t.TempDir()
	first, err := buildCleanPlugin(firstRoot, pluginSource, dafnyHome)
	if err != nil {
		t.Fatalf("first clean plugin build: %v", err)
	}
	second, err := buildCleanPlugin(secondRoot, pluginSource, dafnyHome)
	if err != nil {
		t.Fatalf("second clean plugin build: %v", err)
	}
	for _, root := range []string{firstRoot, secondRoot} {
		if _, err := os.Stat(filepath.Join(root, "plugin-src", "global.json")); err != nil {
			t.Errorf("clean plugin source lacks pinned global.json: %v", err)
		}
	}
	if !isHexDigest(first.DLLSHA256) || first.DLLSHA256 != second.DLLSHA256 {
		t.Fatalf("plugin DLL digests differ: %s vs %s", first.DLLSHA256, second.DLLSHA256)
	}
	if first.Inputs.DotnetSDKVersion != pinnedDotnetSDKVersion ||
		first.Inputs.DotnetRuntimeVersion != pinnedDotnetRuntimeVersion ||
		first.Inputs.DafnyVersion != releaseDafnyVersion ||
		!slices.Equal(first.Inputs.DafnyAssemblies, pinnedDafnyAssemblies) {
		t.Fatalf("plugin inputs = %+v, want pinned toolchain", first.Inputs)
	}
	if !slices.Equal(first.Inputs.DafnyAssemblies, second.Inputs.DafnyAssemblies) {
		t.Fatalf("plugin Dafny assembly inputs differ: %+v vs %+v", first.Inputs.DafnyAssemblies, second.Inputs.DafnyAssemblies)
	}

	var archiveHashes []string
	for i, result := range []pluginBuildResult{first, second} {
		dllBytes, err := os.ReadFile(result.DLLPath)
		if err != nil {
			t.Fatal(err)
		}
		if hashBytes(dllBytes) != result.DLLSHA256 {
			t.Fatalf("plugin %d DLL digest does not match recorded digest", i)
		}
		archivePath := filepath.Join(t.TempDir(), fmt.Sprintf("plugin-%d.tar.gz", i))
		entries := []archiveEntry{{name: pluginDLLName, mode: archiveMode, data: dllBytes}}
		if err := writeTarball(archivePath, entries, testReleaseEpoch); err != nil {
			t.Fatal(err)
		}
		digest, err := hashFile(archivePath)
		if err != nil {
			t.Fatal(err)
		}
		archiveHashes = append(archiveHashes, digest)
	}
	if archiveHashes[0] != archiveHashes[1] {
		t.Fatalf("plugin archive digests differ: %s vs %s", archiveHashes[0], archiveHashes[1])
	}
}

func TestReproducibleBuildsCorpusArchive(t *testing.T) {
	corpusDir := writeReleaseCorpusFixture(t)
	firstEntries, err := collectCorpusEntries(corpusDir)
	if err != nil {
		t.Fatal(err)
	}
	firstPath := filepath.Join(t.TempDir(), "corpus-first.tar.gz")
	if err := writeTarball(firstPath, firstEntries, testReleaseEpoch); err != nil {
		t.Fatal(err)
	}
	firstDigest, err := hashFile(firstPath)
	if err != nil {
		t.Fatal(err)
	}

	changedTime := time.Unix(testReleaseEpoch+12345, 0).UTC()
	if err := os.Chtimes(filepath.Join(corpusDir, "cases", "clean", "dafny", "helper.dfy"), changedTime, changedTime); err != nil {
		t.Fatal(err)
	}
	secondEntries, err := collectCorpusEntries(corpusDir)
	if err != nil {
		t.Fatal(err)
	}
	secondPath := filepath.Join(t.TempDir(), "corpus-second.tar.gz")
	if err := writeTarball(secondPath, secondEntries, testReleaseEpoch); err != nil {
		t.Fatal(err)
	}
	secondDigest, err := hashFile(secondPath)
	if err != nil {
		t.Fatal(err)
	}
	if firstDigest != secondDigest {
		t.Fatalf("corpus archive digest changed with source metadata: %s vs %s", firstDigest, secondDigest)
	}
}

func TestReproducibleBuildsFailsOnChangedInput(t *testing.T) {
	corpusDir := writeReleaseCorpusFixture(t)
	outDir := t.TempDir()
	cfg := testReproducibleConfig(t, outDir, corpusDir)
	dll := []byte("stub FormalGateFacts.dll bytes\n")
	calls := 0
	builder := func(workRoot, _, _ string) (pluginBuildResult, error) {
		calls++
		if calls == 2 {
			changedPath := filepath.Join(corpusDir, "cases", "clean", "dafny", "helper.dfy")
			file, err := os.OpenFile(changedPath, os.O_APPEND|os.O_WRONLY, 0o644)
			if err != nil {
				return pluginBuildResult{}, err
			}
			if _, err := file.WriteString("// changed build input\n"); err != nil {
				_ = file.Close()
				return pluginBuildResult{}, err
			}
			if err := file.Close(); err != nil {
				return pluginBuildResult{}, err
			}
		}
		return writeStubPluginResult(workRoot, dll)
	}

	var stdout bytes.Buffer
	err := runReproducibleBuild(cfg, &stdout, builder)
	if err == nil {
		t.Fatal("runReproducibleBuild() accepted a changed build input")
	}
	if !strings.Contains(err.Error(), "provright-corpus-0.1.0.tar.gz") || !strings.Contains(err.Error(), "digest") {
		t.Fatalf("error = %v, want corpus archive digest mismatch", err)
	}
	if calls != 2 {
		t.Fatalf("plugin builder calls = %d, want 2", calls)
	}
	if stdout.Len() != 0 {
		t.Fatalf("failed reproducibility gate wrote report: %q", stdout.String())
	}
	entries, err := os.ReadDir(outDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("failed reproducibility gate left outputs: %v", entries)
	}
}

func TestReproducibleBuildsFailsOnChangedEpoch(t *testing.T) {
	corpusDir := writeReleaseCorpusFixture(t)
	dll := []byte("stub FormalGateFacts.dll bytes\n")
	firstCfg := testReproducibleConfig(t, t.TempDir(), corpusDir)
	secondCfg := firstCfg
	secondCfg.OutDir = t.TempDir()
	secondCfg.SourceDateEpoch = testReleaseEpoch + 1
	builder := testPluginBuilder(t, dll)
	first, err := executeReproduciblePass(firstCfg, t.TempDir(), testReproducibleRevision, "go1.27.5", builder)
	if err != nil {
		t.Fatal(err)
	}
	second, err := executeReproduciblePass(secondCfg, t.TempDir(), testReproducibleRevision, "go1.27.5", builder)
	if err != nil {
		t.Fatal(err)
	}
	err = compareReproduciblePasses(first, second)
	if err == nil || !strings.Contains(err.Error(), "source_date_epoch") {
		t.Fatalf("compareReproduciblePasses() error = %v, want changed epoch rejection", err)
	}
}

func TestReproducibleBuildsRecordsBuildInputs(t *testing.T) {
	corpusDir := writeReleaseCorpusFixture(t)
	outDir := t.TempDir()
	reportPath := filepath.Join(t.TempDir(), "reports", "reproducibility.json")
	cfg := testReproducibleConfig(t, outDir, corpusDir)
	cfg.ReportPath = reportPath
	cfg.SourceRevision = testReproducibleRevision
	dll := []byte("stub FormalGateFacts.dll bytes\n")
	var stdout bytes.Buffer
	if err := runReproducibleBuild(cfg, &stdout, testPluginBuilder(t, dll)); err != nil {
		t.Fatalf("runReproducibleBuild() error = %v", err)
	}
	reportData, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(reportData, stdout.Bytes()) {
		t.Fatal("report file and stdout differ")
	}
	var report reproducibilityReport
	decoder := json.NewDecoder(bytes.NewReader(reportData))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&report); err != nil {
		t.Fatal(err)
	}
	if report.SchemaVersion != reproducibleReportSchemaVersion || !report.Reproducible {
		t.Fatalf("report header = %+v", report)
	}
	inputs := report.Inputs
	if inputs.Version != cfg.Version || inputs.Tag != cfg.Tag ||
		inputs.SourceRevision != cfg.SourceRevision || inputs.SourceDateEpoch != cfg.SourceDateEpoch {
		t.Fatalf("report inputs = %+v", inputs)
	}
	if !strings.HasPrefix(inputs.GoVersion, "go") || !isHexDigest(report.Plugin.SHA256) {
		t.Fatalf("report Go/plugin identity = %q / %q", inputs.GoVersion, report.Plugin.SHA256)
	}
	if report.Plugin.DLL != pluginDLLName || report.Plugin.SHA256 != hashBytes(dll) {
		t.Fatalf("report plugin = %+v, want %s digest of stub DLL", report.Plugin, pluginDLLName)
	}
	if !slices.Equal(inputs.GoBuildFlags, releaseBuildFlags(cfg.Version)) {
		t.Fatalf("report Go build flags = %v", inputs.GoBuildFlags)
	}
	sortedHosts := slices.Clone(supportedHosts)
	slices.Sort(sortedHosts)
	if !slices.Equal(inputs.TargetHosts, sortedHosts) {
		t.Fatalf("report target hosts = %v, want %v", inputs.TargetHosts, sortedHosts)
	}
	if inputs.DotnetSDKVersion != pinnedDotnetSDKVersion ||
		inputs.DotnetRuntimeVersion != pinnedDotnetRuntimeVersion ||
		inputs.DafnyVersion != releaseDafnyVersion ||
		!slices.Equal(inputs.DafnyAssemblies, pinnedDafnyAssemblies) {
		t.Fatalf("report plugin inputs = %+v", inputs)
	}
	if len(report.Artifacts) != 10 || len(report.Binaries) != 8 {
		t.Fatalf("report artifacts/binaries = %d/%d, want 10/8", len(report.Artifacts), len(report.Binaries))
	}
	if !slices.IsSortedFunc(report.Artifacts, func(a, b artifactDigest) int {
		return strings.Compare(a.Name, b.Name)
	}) {
		t.Fatalf("report artifacts are not sorted: %+v", report.Artifacts)
	}
	for _, artifact := range report.Artifacts {
		digest, err := hashFile(filepath.Join(outDir, artifact.Name))
		if err != nil {
			t.Fatal(err)
		}
		if digest != artifact.SHA256 {
			t.Errorf("artifact %s digest = %s, report = %s", artifact.Name, digest, artifact.SHA256)
		}
	}
	for _, hostPath := range []string{cfg.ModuleRoot, corpusDir, outDir} {
		if strings.Contains(string(reportData), hostPath) {
			t.Errorf("report contains host-specific path %q", hostPath)
		}
	}
	rendered, err := renderReproducibilityReport(report)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(rendered, reportData) {
		t.Fatal("report rendering is not deterministic")
	}
}
