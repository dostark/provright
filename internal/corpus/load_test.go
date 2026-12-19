package corpus

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type tarEntry struct {
	name     string
	typeflag byte
	body     string
	linkname string
	size     int64
}

func writeTarGz(t *testing.T, entries []tarEntry) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "corpus.tar.gz")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gzw := gzip.NewWriter(file)
	tw := tar.NewWriter(gzw)
	for _, entry := range entries {
		mode := int64(0o644)
		typeflag := entry.typeflag
		if typeflag == 0 {
			typeflag = tar.TypeReg
		}
		size := entry.size
		if size == 0 && typeflag == tar.TypeReg {
			size = int64(len(entry.body))
		}
		if typeflag == tar.TypeDir {
			mode = 0o755
		}
		header := &tar.Header{
			Name: entry.name, Mode: mode, Size: size, Typeflag: typeflag, Linkname: entry.linkname,
		}
		if err := tw.WriteHeader(header); err != nil {
			// Headers for oversized or truncated hostile archives may intentionally fail.
			if entry.size == 0 {
				t.Fatalf("write header %q: %v", entry.name, err)
			}
		}
		if entry.body != "" {
			if _, err := tw.Write([]byte(entry.body)); err != nil && entry.size == 0 {
				t.Fatalf("write body %q: %v", entry.name, err)
			}
		}
	}
	_ = tw.Close()
	_ = gzw.Close()
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func sourceCorpusTarEntries(t *testing.T) []tarEntry {
	t.Helper()
	var entries []tarEntry
	err := filepath.WalkDir(corpusRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(corpusRoot, path)
		if err != nil {
			return err
		}
		if rel == "." || rel == "go.mod" {
			return nil
		}
		name := filepath.ToSlash(rel)
		if entry.IsDir() {
			entries = append(entries, tarEntry{name: name + "/", typeflag: tar.TypeDir})
			return nil
		}
		if !entry.Type().IsRegular() {
			return os.ErrInvalid
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		entries = append(entries, tarEntry{name: name, body: string(data)})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func TestLoadCorpusDirectoryAndTar(t *testing.T) {
	t.Parallel()
	dirRoot, cleanupDir, err := LoadCorpus(corpusRoot)
	if err != nil {
		t.Fatalf("LoadCorpus(directory) = %v", err)
	}
	defer cleanupDir()
	if err := ValidateCorpus(dirRoot); err != nil {
		t.Fatalf("loaded directory corpus invalid: %v", err)
	}

	tarPath := writeTarGz(t, sourceCorpusTarEntries(t))
	tarRoot, cleanupTar, err := LoadCorpus(tarPath)
	if err != nil {
		t.Fatalf("LoadCorpus(tar) = %v", err)
	}
	if err := ValidateCorpus(tarRoot); err != nil {
		cleanupTar()
		t.Fatalf("loaded tar corpus invalid: %v", err)
	}
	dirCases, err := os.ReadDir(filepath.Join(dirRoot, "cases"))
	if err != nil {
		cleanupTar()
		t.Fatal(err)
	}
	tarCases, err := os.ReadDir(filepath.Join(tarRoot, "cases"))
	if err != nil {
		cleanupTar()
		t.Fatal(err)
	}
	if len(dirCases) != len(tarCases) || len(tarCases) < 119 {
		cleanupTar()
		t.Fatalf("case counts differ: dir=%d tar=%d", len(dirCases), len(tarCases))
	}
	for i := range dirCases {
		if dirCases[i].Name() != tarCases[i].Name() {
			cleanupTar()
			t.Fatalf("case name mismatch at %d: dir=%q tar=%q", i, dirCases[i].Name(), tarCases[i].Name())
		}
		dirManifest, err := os.ReadFile(filepath.Join(dirRoot, "cases", dirCases[i].Name(), "case.json"))
		if err != nil {
			cleanupTar()
			t.Fatal(err)
		}
		tarManifest, err := os.ReadFile(filepath.Join(tarRoot, "cases", tarCases[i].Name(), "case.json"))
		if err != nil {
			cleanupTar()
			t.Fatal(err)
		}
		if string(dirManifest) != string(tarManifest) {
			cleanupTar()
			t.Fatalf("manifest mismatch for %s", dirCases[i].Name())
		}
	}
	original := tarRoot
	cleanupTar()
	if _, err := os.Stat(original); !os.IsNotExist(err) {
		t.Fatalf("tar cleanup left %s: %v", original, err)
	}
}

func TestLoadCorpusRejectsHostileTar(t *testing.T) {
	cases := map[string][]tarEntry{
		"traversal":      {{name: "../evil.txt", body: "x"}},
		"absolute":       {{name: "/etc/passwd", body: "x"}},
		"symlink":        {{name: "base/link", typeflag: tar.TypeSymlink, linkname: "/etc/passwd"}},
		"hardlink":       {{name: "base/link", typeflag: tar.TypeLink, linkname: "base/file.dfy"}},
		"fifo":           {{name: "base/fifo", typeflag: tar.TypeFifo}},
		"duplicate":      {{name: "base/dup.dfy", body: "a"}, {name: "base/dup.dfy", body: "b"}},
		"oversized_file": {{name: "base/big.dfy", size: maxCorpusEntryBytes + 1}},
	}
	countEntries := make([]tarEntry, 0, maxCorpusFiles+1)
	for i := 0; i <= maxCorpusFiles; i++ {
		countEntries = append(countEntries, tarEntry{name: "base/f" + strings.Repeat("0", 0) + itoa(i) + ".dfy", body: "x"})
	}
	cases["too_many_files"] = countEntries
	for name, entries := range cases {
		t.Run(name, func(t *testing.T) {
			tarPath := writeTarGz(t, entries)
			scratch := t.TempDir()
			t.Setenv("TMPDIR", scratch)
			_, cleanup, err := LoadCorpus(tarPath)
			if cleanup != nil {
				cleanup()
			}
			if err == nil {
				t.Fatal("LoadCorpus accepts a hostile tar archive")
			}
			leftovers, readErr := os.ReadDir(scratch)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if len(leftovers) != 0 {
				t.Fatalf("failed load left temp entries: %v", leftovers)
			}
		})
	}
	t.Run("directory_only_count", func(t *testing.T) {
		dirEntries := make([]tarEntry, 0, maxCorpusFiles+1)
		for i := 0; i <= maxCorpusFiles; i++ {
			dirEntries = append(dirEntries, tarEntry{name: "base/d" + itoa(i) + "/", typeflag: tar.TypeDir})
		}
		tarPath := writeTarGz(t, dirEntries)
		scratch := t.TempDir()
		t.Setenv("TMPDIR", scratch)
		_, cleanup, err := LoadCorpus(tarPath)
		if cleanup != nil {
			cleanup()
		}
		if err == nil || !strings.Contains(err.Error(), "exceeds 4096 entries") {
			t.Fatalf("LoadCorpus directory-only archive error = %v, want entry limit", err)
		}
		leftovers, readErr := os.ReadDir(scratch)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if len(leftovers) != 0 {
			t.Fatalf("failed load left temp entries: %v", leftovers)
		}
	})
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func TestMigrateScriptRequiresCheckoutMarker(t *testing.T) {
	t.Parallel()
	scriptPath := filepath.Join("..", "..", "scripts", "migrate_corpus.py")
	runScript := func(t *testing.T, args ...string) (string, error) {
		t.Helper()
		command := exec.Command("python3", append([]string{scriptPath}, args...)...)
		output, err := command.CombinedOutput()
		return string(output), err
	}
	writeSentinels := func(t *testing.T, dest string) (string, string) {
		t.Helper()
		corpusSentinel := filepath.Join(dest, "corpus", "keep.txt")
		recordingsSentinel := filepath.Join(dest, "recordings", "dafny-4.11.0", "keep.txt")
		for _, path := range []string{corpusSentinel, recordingsSentinel} {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("keep\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return corpusSentinel, recordingsSentinel
	}
	assertSentinels := func(t *testing.T, paths ...string) {
		t.Helper()
		for _, path := range paths {
			if data, err := os.ReadFile(path); err != nil || string(data) != "keep\n" {
				t.Fatalf("sentinel %s changed or removed: data=%q err=%v", path, data, err)
			}
		}
	}
	t.Run("missing_marker", func(t *testing.T) {
		t.Parallel()
		dest := t.TempDir()
		corpusSentinel, recordingsSentinel := writeSentinels(t, dest)
		output, err := runScript(t, "--source", t.TempDir(), "--dest", dest, "--reset")
		if err == nil || !strings.Contains(output, "go.mod") {
			t.Fatalf("missing marker result = err %v output %q, want go.mod refusal", err, output)
		}
		assertSentinels(t, corpusSentinel, recordingsSentinel)
	})
	t.Run("wrong_module", func(t *testing.T) {
		t.Parallel()
		dest := t.TempDir()
		corpusSentinel, recordingsSentinel := writeSentinels(t, dest)
		if err := os.WriteFile(filepath.Join(dest, "go.mod"), []byte("module example.com/other\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		output, err := runScript(t, "--source", t.TempDir(), "--dest", dest, "--reset")
		if err == nil || !strings.Contains(output, "module github.com/dostark/dafnygate") {
			t.Fatalf("wrong module result = err %v output %q, want module refusal", err, output)
		}
		assertSentinels(t, corpusSentinel, recordingsSentinel)
	})
	t.Run("existing_without_reset", func(t *testing.T) {
		t.Parallel()
		dest := t.TempDir()
		if err := os.WriteFile(filepath.Join(dest, "go.mod"), []byte("module github.com/dostark/dafnygate\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		corpusSentinel, recordingsSentinel := writeSentinels(t, dest)
		output, err := runScript(t, "--source", t.TempDir(), "--dest", dest)
		if err == nil || !strings.Contains(output, "--reset") {
			t.Fatalf("existing corpus result = err %v output %q, want --reset refusal", err, output)
		}
		assertSentinels(t, corpusSentinel, recordingsSentinel)
	})
}

func TestLoadCorpusRejectsUnsafeSymlinkSpec(t *testing.T) {
	root := copyCorpus(t)
	manifestPath := filepath.Join(root, "cases", "symlink", "case.json")
	original, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var base map[string]any
	if err := json.Unmarshal(original, &base); err != nil {
		t.Fatal(err)
	}
	specs := []map[string]string{
		{"name": "../alias.dfy", "target": "runlifecycle.dfy"},
		{"name": "/abs/alias.dfy", "target": "runlifecycle.dfy"},
		{"name": "dir/alias.dfy", "target": "runlifecycle.dfy"},
		{"name": "alias.txt", "target": "runlifecycle.dfy"},
		{"name": "", "target": "runlifecycle.dfy"},
		{"name": "alias.dfy", "target": "../runlifecycle.dfy"},
		{"name": "alias.dfy", "target": "/etc/passwd"},
		{"name": "alias.dfy", "target": "sub/../runlifecycle.dfy"},
		{"name": "alias.dfy", "target": ""},
	}
	for i, spec := range specs {
		raw := map[string]any{}
		for k, v := range base {
			raw[k] = v
		}
		raw["symlink"] = spec
		data, err := json.Marshal(raw)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(manifestPath, data, 0o644); err != nil {
			t.Fatal(err)
		}
		_, cleanup, err := LoadCorpus(root)
		if cleanup != nil {
			cleanup()
		}
		if err == nil {
			t.Fatalf("spec %d %v: LoadCorpus accepts unsafe symlink", i, spec)
		}
	}
	// A symlink in the corpus tree itself must also be rejected.
	linkPath := filepath.Join(root, "cases", "clean", "unexpected-link")
	if err := os.Symlink("/etc/passwd", linkPath); err != nil {
		t.Skipf("this host cannot make a symlink: %v", err)
	}
	_, cleanup, err := LoadCorpus(root)
	if cleanup != nil {
		cleanup()
	}
	if err == nil {
		t.Fatal("LoadCorpus accepts a symlink in the corpus tree")
	}
}

func TestLoadCorpusTarOrderIsDeterministic(t *testing.T) {
	t.Parallel()
	entries := sourceCorpusTarEntries(t)
	slices.SortFunc(entries, func(a, b tarEntry) int { return strings.Compare(a.name, b.name) })
	read := func() map[string]string {
		tarPath := writeTarGz(t, entries)
		root, cleanup, err := LoadCorpus(tarPath)
		if err != nil {
			t.Fatalf("LoadCorpus = %v", err)
		}
		defer cleanup()
		out := map[string]string{}
		if err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			out[filepath.ToSlash(rel)] = string(data)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return out
	}
	first, second := read(), read()
	if len(first) != len(second) {
		t.Fatalf("loaded file counts differ: %d vs %d", len(first), len(second))
	}
	for name, data := range first {
		if second[name] != data {
			t.Fatalf("file %s differs between loads", name)
		}
	}
}
