package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/dostark/provright/internal/corpus"
)

const testReleaseEpoch = int64(1704067200)

const testReproducibleRevision = "0123456789abcdef0123456789abcdef01234567"

func testReleaseMetadata() *releaseMetadata {
	return &releaseMetadata{
		SourceRevision: testReproducibleRevision,
		GoVersion:      "go1.27.5",
		BuilderID:      releaseWorkflowIdentity,
		Plugin:         testPluginInputs(),
	}
}

func releaseRepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}

func writeReleaseCorpusFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	baseDafny := filepath.Join(root, "base", "runlifecycle", "dafny")
	if err := os.MkdirAll(baseDafny, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(baseDafny, "runlifecycle.dfy"), []byte("module RunLifecycleModel {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(baseDafny, "runlifecycle_contracts.dfy"), []byte("abstract module RunLifecycleContracts {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	lock := map[string]string{
		"runlifecycle.dfy":           strings.Repeat("a", 64),
		"runlifecycle_contracts.dfy": strings.Repeat("b", 64),
	}
	lockData, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "base", "runlifecycle", "lock.json"), append(lockData, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	caseDir := filepath.Join(root, "cases", "clean")
	if err := os.MkdirAll(filepath.Join(caseDir, "dafny"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := map[string]any{
		"schema_version":  1,
		"id":              "clean",
		"description":     "Clean fixture for release tests.",
		"base":            "runlifecycle",
		"profiles":        []string{"core-soundness"},
		"expected":        "allow",
		"expected_checks": []string{},
		"attack_class":    "valid_baseline_control",
		"requires_live":   false,
	}
	manifestData, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(caseDir, "case.json"), append(manifestData, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(caseDir, "lock.json"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(caseDir, "dafny", "helper.dfy"), []byte("module Helper {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	migration := "# Migration\n\n| Old ID | New ID | Original want | Expected | ExpectedChecks | Profiles | AttackClass | LockSource | Notes |\n| --- | --- | --- | --- | --- | --- | --- | --- | --- |\n"
	if err := os.WriteFile(filepath.Join(root, "MIGRATION.md"), []byte(migration), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func stubPluginDLL(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), pluginDLLName)
	if err := os.WriteFile(path, []byte("stub FormalGateFacts.dll bytes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func newReleaseConfig(t *testing.T, outDir, corpusDir, pluginPath string) releaseConfig {
	t.Helper()
	return releaseConfig{
		Version:         "0.1.0",
		Tag:             "v0.1.0",
		OutDir:          outDir,
		PluginDLL:       pluginPath,
		SourceDateEpoch: testReleaseEpoch,
		CorpusDir:       corpusDir,
		ModuleRoot:      releaseRepoRoot(t),
		BuildMetadata:   testReleaseMetadata(),
	}
}

func TestDeterministicReleaseTarballs(t *testing.T) {
	corpusDir := writeReleaseCorpusFixture(t)
	pluginPath := stubPluginDLL(t)
	firstOut := t.TempDir()
	secondOut := t.TempDir()
	if err := buildRelease(newReleaseConfig(t, firstOut, corpusDir, pluginPath)); err != nil {
		t.Fatalf("first buildRelease = %v", err)
	}
	if err := buildRelease(newReleaseConfig(t, secondOut, corpusDir, pluginPath)); err != nil {
		t.Fatalf("second buildRelease = %v", err)
	}
	firstEntries, err := os.ReadDir(firstOut)
	if err != nil {
		t.Fatal(err)
	}
	secondEntries, err := os.ReadDir(secondOut)
	if err != nil {
		t.Fatal(err)
	}
	firstName := make([]string, len(firstEntries))
	secondName := make([]string, len(secondEntries))
	for i := range firstEntries {
		firstName[i] = firstEntries[i].Name()
		secondName[i] = secondEntries[i].Name()
	}
	if !slices.Equal(firstName, secondName) {
		t.Fatalf("output names differ: %v vs %v", firstName, secondName)
	}
	if len(firstName) != 10 {
		t.Fatalf("release output count = %d, want 10: %v", len(firstName), firstName)
	}
	for _, name := range firstName {
		firstData, err := os.ReadFile(filepath.Join(firstOut, name))
		if err != nil {
			t.Fatal(err)
		}
		secondData, err := os.ReadFile(filepath.Join(secondOut, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(firstData, secondData) {
			t.Errorf("%s differs between deterministic builds", name)
		}
	}
}

func TestReleaseBundlesAllSupportedHosts(t *testing.T) {
	corpusDir := writeReleaseCorpusFixture(t)
	pluginPath := stubPluginDLL(t)
	outDir := t.TempDir()
	if err := buildRelease(newReleaseConfig(t, outDir, corpusDir, pluginPath)); err != nil {
		t.Fatal(err)
	}
	pluginBytes, err := os.ReadFile(pluginPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range supportedHosts {
		goos, goarch, _ := strings.Cut(host, "/")
		archivePath := filepath.Join(outDir, "provright-0.1.0-"+goos+"-"+goarch+".tar.gz")
		entries := readTarEntries(t, archivePath)
		names := make([]string, len(entries))
		for i, entry := range entries {
			names[i] = entry.name
			if entry.typeflag != tar.TypeReg {
				t.Errorf("%s entry %s typeflag = %d, want regular", host, entry.name, entry.typeflag)
			}
			if entry.mode != binaryMode {
				t.Errorf("%s entry %s mode = %o, want %o", host, entry.name, entry.mode, binaryMode)
			}
			if entry.mtime != testReleaseEpoch || entry.uid != 0 || entry.gid != 0 {
				t.Errorf("%s entry %s header = mtime %d uid %d gid %d", host, entry.name, entry.mtime, entry.uid, entry.gid)
			}
			if len(entry.data) == 0 {
				t.Errorf("%s entry %s is empty", host, entry.name)
			}
		}
		if !slices.Equal(names, []string{"provright", "provright-corpus"}) {
			t.Errorf("%s archive entries = %v", host, names)
		}
	}
	pluginEntries := readTarEntries(t, filepath.Join(outDir, "provright-plugin-0.1.0-dafny4.11.0.tar.gz"))
	if len(pluginEntries) != 1 || pluginEntries[0].name != pluginDLLName ||
		!bytes.Equal(pluginEntries[0].data, pluginBytes) || pluginEntries[0].mode != archiveMode {
		t.Fatalf("plugin archive entries = %+v", pluginEntries)
	}
	corpusEntries := readTarEntries(t, filepath.Join(outDir, "provright-corpus-0.1.0.tar.gz"))
	entryMap := map[string]tarEntry{}
	for _, entry := range corpusEntries {
		entryMap[entry.name] = entry
		if strings.HasPrefix(entry.name, "recordings") {
			t.Errorf("corpus archive includes recordings entry %q", entry.name)
		}
	}
	for _, required := range []string{"base/", "cases/", "MIGRATION.md"} {
		if _, ok := entryMap[required]; !ok {
			t.Errorf("corpus archive lacks %q", required)
		}
	}
	if _, ok := entryMap["cases/clean/case.json"]; !ok {
		t.Error("corpus archive lacks fixture case")
	}
	if entryMap["base/"].typeflag != tar.TypeDir || entryMap["MIGRATION.md"].typeflag != tar.TypeReg {
		t.Errorf("corpus archive has wrong entry types: base=%+v migration=%+v", entryMap["base/"], entryMap["MIGRATION.md"])
	}
	if entryMap["base/"].mtime != testReleaseEpoch || entryMap["MIGRATION.md"].mtime != testReleaseEpoch {
		t.Error("corpus archive did not use fixed epoch")
	}
}

type tarEntry struct {
	name     string
	typeflag byte
	mode     int64
	mtime    int64
	uid      int
	gid      int
	data     []byte
}

func readTarEntries(t *testing.T, archivePath string) []tarEntry {
	t.Helper()
	file, err := os.Open(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	gz, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	var entries []tarEntry
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		entry := tarEntry{
			name: header.Name, typeflag: header.Typeflag, mode: header.Mode,
			mtime: header.ModTime.Unix(), uid: header.Uid, gid: header.Gid,
		}
		if header.Typeflag == tar.TypeReg {
			data, err := io.ReadAll(tr)
			if err != nil {
				t.Fatal(err)
			}
			entry.data = data
		}
		entries = append(entries, entry)
	}
	return entries
}

func copyReleaseDir(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		target := filepath.Join(to, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestReleaseChecksumVerification(t *testing.T) {
	corpusDir := writeReleaseCorpusFixture(t)
	pluginPath := stubPluginDLL(t)
	outDir := t.TempDir()
	if err := buildRelease(newReleaseConfig(t, outDir, corpusDir, pluginPath)); err != nil {
		t.Fatal(err)
	}
	sums, err := os.ReadFile(filepath.Join(outDir, "SHA256SUMS"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(sums)), "\n")
	if len(lines) != 6 {
		t.Fatalf("SHA256SUMS lines = %d, want 6: %s", len(lines), sums)
	}
	seen := map[string]bool{}
	for _, line := range lines {
		parts := strings.SplitN(line, "  ", 2)
		if len(parts) != 2 || !isHexDigest(parts[0]) || parts[1] == "" {
			t.Fatalf("bad SHA256SUMS line %q", line)
		}
		actual, err := hashFile(filepath.Join(outDir, parts[1]))
		if err != nil {
			t.Fatal(err)
		}
		if actual != parts[0] {
			t.Fatalf("SHA256SUMS digest mismatch for %s", parts[1])
		}
		seen[parts[1]] = true
	}
	checksumsData, err := os.ReadFile(filepath.Join(outDir, "checksums.json"))
	if err != nil {
		t.Fatal(err)
	}
	checksums, err := decodeChecksums(checksumsData)
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range supportedHosts {
		if !seen[checksums.Assets[host].Archive] {
			t.Errorf("SHA256SUMS lacks CLI archive for %s", host)
		}
	}
	if !seen[checksums.Plugin.Archive] || !seen[checksums.Corpus.Archive] {
		t.Error("SHA256SUMS lacks plugin or corpus archive")
	}

	tamperCases := []struct {
		name   string
		mutate func(t *testing.T, dir string)
	}{
		{
			name: "archive",
			mutate: func(t *testing.T, dir string) {
				path := filepath.Join(dir, "provright-0.1.0-linux-amd64.tar.gz")
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				data[len(data)-1] ^= 0xff
				if err := os.WriteFile(path, data, 0o644); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "checksums_binary",
			mutate: func(t *testing.T, dir string) {
				path := filepath.Join(dir, "checksums.json")
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				var raw map[string]any
				if err := json.Unmarshal(data, &raw); err != nil {
					t.Fatal(err)
				}
				assets := raw["assets"].(map[string]any)
				linux := assets["linux/amd64"].(map[string]any)
				binaries := linux["binaries"].(map[string]any)
				binaries["provright"] = strings.Repeat("0", 64)
				data, err = json.MarshalIndent(raw, "", "  ")
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "sha256sums",
			mutate: func(t *testing.T, dir string) {
				path := filepath.Join(dir, "SHA256SUMS")
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if len(data) == 0 {
					t.Fatal("empty SHA256SUMS")
				}
				if data[0] == '0' {
					data[0] = '1'
				} else {
					data[0] = '0'
				}
				if err := os.WriteFile(path, data, 0o644); err != nil {
					t.Fatal(err)
				}
			},
		},
	}
	tamperedDirs := make([]string, len(tamperCases))
	for i := range tamperCases {
		tamperedDirs[i] = t.TempDir()
		copyReleaseDir(t, outDir, tamperedDirs[i])
		tamperCases[i].mutate(t, tamperedDirs[i])
	}
	scratch := t.TempDir()
	t.Setenv("TMPDIR", scratch)
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"-verify", outDir, "-structural"}, &stdout, &stderr); code != 0 {
		t.Fatalf("verify = exit %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "verification ok") {
		t.Errorf("verify stdout = %q", stdout.String())
	}
	if entries, err := os.ReadDir(scratch); err != nil || len(entries) != 0 {
		t.Fatalf("verify left temp entries: %v %v", entries, err)
	}
	for i, tc := range tamperCases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := Run([]string{"-verify", tamperedDirs[i], "-structural"}, &out, &errOut)
			if code != 1 || errOut.Len() == 0 {
				t.Fatalf("tampered verify = exit %d stdout=%q stderr=%q", code, out.String(), errOut.String())
			}
			entries, err := os.ReadDir(scratch)
			if err != nil || len(entries) != 0 {
				t.Fatalf("failed verify left temp entries: %v %v", entries, err)
			}
		})
	}
}

func TestReleaseChecksumsJSONMatchesExtractedArtifacts(t *testing.T) {
	corpusDir := writeReleaseCorpusFixture(t)
	pluginPath := stubPluginDLL(t)
	outDir := t.TempDir()
	if err := buildRelease(newReleaseConfig(t, outDir, corpusDir, pluginPath)); err != nil {
		t.Fatal(err)
	}
	checksumsData, err := os.ReadFile(filepath.Join(outDir, "checksums.json"))
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(checksumsData, &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw) != 10 {
		t.Fatalf("checksums.json top-level fields = %d, want 10", len(raw))
	}
	checksums, err := decodeChecksums(checksumsData)
	if err != nil {
		t.Fatal(err)
	}
	if checksums.Version != "0.1.0" || checksums.Tag != "v0.1.0" || checksums.DafnyVersion != "4.11.0" ||
		checksums.SourceDateEpoch != testReleaseEpoch || checksums.SourceRevision != testReproducibleRevision {
		t.Fatalf("checksums metadata = %+v", checksums)
	}
	if checksums.SBOM.File != "provright-0.1.0.spdx.json" || !isHexDigest(checksums.SBOM.SHA256) ||
		checksums.Provenance.File != "provright-0.1.0-provenance.json" || !isHexDigest(checksums.Provenance.SHA256) {
		t.Fatalf("checksums attestations = sbom %+v provenance %+v", checksums.SBOM, checksums.Provenance)
	}
	if len(checksums.Assets) != 4 {
		t.Fatalf("checksums assets = %d, want 4", len(checksums.Assets))
	}
	tempRoot := t.TempDir()
	for _, host := range supportedHosts {
		asset := checksums.Assets[host]
		archiveHash, err := hashFile(filepath.Join(outDir, asset.Archive))
		if err != nil {
			t.Fatal(err)
		}
		if archiveHash != asset.SHA256 {
			t.Errorf("%s archive sha mismatch", host)
		}
		extractDir := filepath.Join(tempRoot, strings.ReplaceAll(host, "/", "-"))
		if err := extractArchiveTo(filepath.Join(outDir, asset.Archive), extractDir); err != nil {
			t.Fatal(err)
		}
		for _, binary := range []string{"provright", "provright-corpus"} {
			digest, err := hashFile(filepath.Join(extractDir, binary))
			if err != nil {
				t.Fatal(err)
			}
			if digest != asset.Binaries[binary] {
				t.Errorf("%s %s extracted digest mismatch", host, binary)
			}
		}
	}
	pluginArchiveHash, err := hashFile(filepath.Join(outDir, checksums.Plugin.Archive))
	if err != nil {
		t.Fatal(err)
	}
	if pluginArchiveHash != checksums.Plugin.SHA256 {
		t.Error("plugin archive sha mismatch")
	}
	pluginDir := filepath.Join(tempRoot, "plugin")
	if err := extractArchiveTo(filepath.Join(outDir, checksums.Plugin.Archive), pluginDir); err != nil {
		t.Fatal(err)
	}
	pluginDigest, err := hashFile(filepath.Join(pluginDir, checksums.Plugin.DLL))
	if err != nil {
		t.Fatal(err)
	}
	if pluginDigest != checksums.Plugin.DLLSHA256 {
		t.Error("extracted plugin DLL sha mismatch")
	}
	corpusArchiveHash, err := hashFile(filepath.Join(outDir, checksums.Corpus.Archive))
	if err != nil {
		t.Fatal(err)
	}
	if corpusArchiveHash != checksums.Corpus.SHA256 {
		t.Error("corpus archive sha mismatch")
	}
	corpusExtract := filepath.Join(tempRoot, "corpus")
	if err := extractArchiveTo(filepath.Join(outDir, checksums.Corpus.Archive), corpusExtract); err != nil {
		t.Fatal(err)
	}
	if err := corpus.ValidateCorpus(corpusExtract); err != nil {
		t.Fatalf("extracted corpus invalid: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(corpusExtract, "recordings")); !os.IsNotExist(err) {
		t.Fatalf("extracted corpus has recordings: %v", err)
	}
}

func TestReleaseBuilderLeavesNoPartialArchiveOnFailure(t *testing.T) {
	corpusDir := writeReleaseCorpusFixture(t)
	pluginPath := stubPluginDLL(t)
	t.Run("invalid_plugin", func(t *testing.T) {
		outDir := t.TempDir()
		err := buildRelease(newReleaseConfig(t, outDir, corpusDir, filepath.Join(t.TempDir(), "missing.dll")))
		if err == nil {
			t.Fatal("buildRelease accepts a missing plugin DLL")
		}
		entries, err := os.ReadDir(outDir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatalf("failed release left partial outputs: %v", entries)
		}
	})
	t.Run("invalid_corpus", func(t *testing.T) {
		outDir := t.TempDir()
		invalidCorpus := t.TempDir()
		if err := os.WriteFile(filepath.Join(invalidCorpus, "MIGRATION.md"), []byte("broken\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		err := buildRelease(newReleaseConfig(t, outDir, invalidCorpus, pluginPath))
		if err == nil {
			t.Fatal("buildRelease accepts an invalid corpus")
		}
		entries, err := os.ReadDir(outDir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatalf("failed release left partial outputs: %v", entries)
		}
	})
}

func TestReleaseVerifyRejectsOversizedArchive(t *testing.T) {
	corpusDir := writeReleaseCorpusFixture(t)
	pluginPath := stubPluginDLL(t)
	baseOut := t.TempDir()
	if err := buildRelease(newReleaseConfig(t, baseOut, corpusDir, pluginPath)); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name  string
		want  string
		write func(t *testing.T, path string)
	}{
		{
			name: "over_count",
			want: "exceeds 4096 entries",
			write: func(t *testing.T, path string) {
				entries := make([]archiveEntry, 0, maxReleaseArchiveEntries+1)
				for i := 0; i <= maxReleaseArchiveEntries; i++ {
					entries = append(entries, archiveEntry{name: "d" + strconv.Itoa(i), mode: dirMode, dir: true})
				}
				if err := writeTarball(path, entries, testReleaseEpoch); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "per_entry_oversized",
			want: "size",
			write: func(t *testing.T, path string) {
				writeHostileTarGz(t, path, func(tw *tar.Writer) {
					header := &tar.Header{
						Name: "big.bin", Mode: 0o644, Size: maxReleaseArchiveEntryBytes + 1, Typeflag: tar.TypeReg,
					}
					if err := tw.WriteHeader(header); err != nil {
						t.Fatal(err)
					}
				})
			},
		},
		{
			name: "total_oversized",
			want: "total size",
			write: func(t *testing.T, path string) {
				sizes := []int64{
					maxReleaseArchiveEntryBytes, maxReleaseArchiveEntryBytes, maxReleaseArchiveEntryBytes,
					1, maxReleaseArchiveEntryBytes,
				}
				writeHostileTarGz(t, path, func(tw *tar.Writer) {
					for i, size := range sizes {
						header := &tar.Header{
							Name: "part-" + strconv.Itoa(i) + ".bin", Mode: 0o644, Size: size, Typeflag: tar.TypeReg,
						}
						if err := tw.WriteHeader(header); err != nil {
							t.Fatal(err)
						}
						if i == len(sizes)-1 {
							break
						}
						if _, err := io.CopyN(tw, zeroReader{}, size); err != nil {
							t.Fatal(err)
						}
					}
				})
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			copyReleaseDir(t, baseOut, dir)
			replaceHostArchive(t, dir, "linux/amd64", func(path string) { tc.write(t, path) })
			scratch := t.TempDir()
			t.Setenv("TMPDIR", scratch)
			var stdout, stderr bytes.Buffer
			code := Run([]string{"-verify", dir, "-structural"}, &stdout, &stderr)
			if code != 1 || !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("verify = exit %d stdout=%q stderr=%q, want %q", code, stdout.String(), stderr.String(), tc.want)
			}
			leftovers, err := os.ReadDir(scratch)
			if err != nil {
				t.Fatal(err)
			}
			if len(leftovers) != 0 {
				t.Fatalf("failed verify left temp entries: %v", leftovers)
			}
		})
	}
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

func writeHostileTarGz(t *testing.T, path string, write func(*tar.Writer)) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(file)
	write(tar.NewWriter(gz))
	if err := gz.Close(); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func replaceHostArchive(t *testing.T, dir, host string, write func(path string)) {
	t.Helper()
	checksumsPath := filepath.Join(dir, "checksums.json")
	data, err := os.ReadFile(checksumsPath)
	if err != nil {
		t.Fatal(err)
	}
	checksums, err := decodeChecksums(data)
	if err != nil {
		t.Fatal(err)
	}
	asset := checksums.Assets[host]
	archivePath := filepath.Join(dir, asset.Archive)
	if err := os.Remove(archivePath); err != nil {
		t.Fatal(err)
	}
	write(archivePath)
	digest, err := hashFile(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	asset.SHA256 = digest
	checksums.Assets[host] = asset
	updated, err := json.MarshalIndent(checksums, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(checksumsPath, append(updated, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	sumsPath := filepath.Join(dir, "SHA256SUMS")
	sumsData, err := os.ReadFile(sumsPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(sumsData), "\n")
	suffix := "  " + asset.Archive
	replaced := false
	for i, line := range lines {
		if strings.HasSuffix(line, suffix) {
			lines[i] = digest + suffix
			replaced = true
		}
	}
	if !replaced {
		t.Fatalf("SHA256SUMS lacks %s", asset.Archive)
	}
	if err := os.WriteFile(sumsPath, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
}
