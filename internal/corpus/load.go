package corpus

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
)

// Archive safety limits for portable corpus tar.gz inputs.
const (
	maxCorpusFiles             = 4096
	maxCorpusEntryBytes  int64 = 64 << 20
	maxCorpusTotalBytes  int64 = 256 << 20
	corpusTarSuffix            = ".tar.gz"
	corpusLoadTempPrefix       = "dafnygate-corpus-load-"
)

// LoadCorpus loads and validates a plain corpus directory or a safe .tar.gz archive.
// Directory inputs are validated in place with a no-op cleanup. Archive inputs are
// extracted under a fresh temporary directory and the returned cleanup removes it.
func LoadCorpus(source string) (string, func(), error) {
	if source == "" {
		return "", func() {}, errors.New("corpus path is empty")
	}
	info, err := os.Lstat(source)
	if err != nil {
		return "", func() {}, fmt.Errorf("stat corpus %s: %w", source, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return "", func() {}, fmt.Errorf("corpus path %s is a symbolic link", source)
	}
	if info.IsDir() {
		root, err := filepath.Abs(source)
		if err != nil {
			return "", func() {}, fmt.Errorf("resolve corpus directory: %w", err)
		}
		if err := ValidateCorpus(root); err != nil {
			return "", func() {}, err
		}
		return root, func() {}, nil
	}
	if !info.Mode().IsRegular() || !strings.HasSuffix(filepath.Base(source), corpusTarSuffix) {
		return "", func() {}, fmt.Errorf("corpus %s must be a plain directory or .tar.gz archive", source)
	}
	return extractCorpusTar(source)
}

func extractCorpusTar(archivePath string) (string, func(), error) {
	file, err := os.Open(archivePath)
	if err != nil {
		return "", func() {}, fmt.Errorf("open corpus archive: %w", err)
	}
	defer func() { _ = file.Close() }()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return "", func() {}, fmt.Errorf("open corpus gzip stream: %w", err)
	}
	defer func() { _ = gz.Close() }()

	tempDir, err := os.MkdirTemp("", corpusLoadTempPrefix)
	if err != nil {
		return "", func() {}, fmt.Errorf("create corpus extraction directory: %w", err)
	}
	cleanup := newCleanup(tempDir)
	root, err := os.OpenRoot(tempDir)
	if err != nil {
		cleanup()
		return "", cleanup, fmt.Errorf("open corpus extraction root: %w", err)
	}
	defer func() { _ = root.Close() }()

	tr := tar.NewReader(gz)
	seen := map[string]byte{}
	fileCount := 0
	var totalBytes int64
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			cleanup()
			return "", cleanup, fmt.Errorf("read corpus archive: %w", err)
		}
		name, isDir, err := secureTarEntryName(header)
		if err != nil {
			cleanup()
			return "", cleanup, err
		}
		if kind, ok := seen[name]; ok {
			cleanup()
			return "", cleanup, fmt.Errorf("duplicate corpus archive entry %q (previous type %d)", name, kind)
		}
		if isDir {
			seen[name] = header.Typeflag
			if err := root.MkdirAll(name, 0o755); err != nil {
				cleanup()
				return "", cleanup, fmt.Errorf("create archive directory %s: %w", name, err)
			}
			if err := root.Chmod(name, 0o755); err != nil {
				cleanup()
				return "", cleanup, fmt.Errorf("set archive directory mode %s: %w", name, err)
			}
			continue
		}
		if header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeRegA {
			cleanup()
			return "", cleanup, fmt.Errorf("corpus archive entry %q is not a regular file or directory", name)
		}
		seen[name] = header.Typeflag
		fileCount++
		if fileCount > maxCorpusFiles {
			cleanup()
			return "", cleanup, fmt.Errorf("corpus archive exceeds %d files", maxCorpusFiles)
		}
		if header.Size < 0 || header.Size > maxCorpusEntryBytes {
			cleanup()
			return "", cleanup, fmt.Errorf("corpus archive entry %q size %d exceeds limit", name, header.Size)
		}
		totalBytes += header.Size
		if totalBytes > maxCorpusTotalBytes {
			cleanup()
			return "", cleanup, fmt.Errorf("corpus archive total size exceeds limit")
		}
		if dir := path.Dir(name); dir != "." {
			if err := root.MkdirAll(dir, 0o755); err != nil {
				cleanup()
				return "", cleanup, fmt.Errorf("create archive parent %s: %w", dir, err)
			}
			if err := root.Chmod(dir, 0o755); err != nil {
				cleanup()
				return "", cleanup, fmt.Errorf("set archive parent mode %s: %w", dir, err)
			}
		}
		file, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			cleanup()
			return "", cleanup, fmt.Errorf("create archive file %s: %w", name, err)
		}
		written, copyErr := io.Copy(file, tr)
		closeErr := file.Close()
		if copyErr != nil || written != header.Size || closeErr != nil {
			cleanup()
			if copyErr != nil {
				return "", cleanup, fmt.Errorf("extract archive file %s: %w", name, copyErr)
			}
			if written != header.Size {
				return "", cleanup, fmt.Errorf("extract archive file %s: wrote %d bytes, want %d", name, written, header.Size)
			}
			return "", cleanup, fmt.Errorf("close archive file %s: %w", name, closeErr)
		}
		if err := root.Chmod(name, 0o644); err != nil {
			cleanup()
			return "", cleanup, fmt.Errorf("set archive file mode %s: %w", name, err)
		}
	}
	if err := root.Close(); err != nil {
		cleanup()
		return "", cleanup, fmt.Errorf("close corpus extraction root: %w", err)
	}
	if err := ValidateCorpus(tempDir); err != nil {
		cleanup()
		return "", cleanup, fmt.Errorf("validate extracted corpus: %w", err)
	}
	return tempDir, cleanup, nil
}

func secureTarEntryName(header *tar.Header) (string, bool, error) {
	raw := header.Name
	if raw == "" || strings.HasPrefix(raw, "/") || strings.ContainsAny(raw, "\\\x00") || path.IsAbs(raw) {
		return "", false, fmt.Errorf("unsafe corpus archive entry path %q", raw)
	}
	isDir := header.Typeflag == tar.TypeDir
	if isDir {
		raw = strings.TrimSuffix(raw, "/")
	} else if strings.HasSuffix(raw, "/") {
		return "", false, fmt.Errorf("unsafe corpus archive file path %q", header.Name)
	}
	if raw == "" || raw == "." {
		return "", false, fmt.Errorf("unsafe corpus archive entry path %q", header.Name)
	}
	for _, segment := range strings.Split(raw, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return "", false, fmt.Errorf("unsafe corpus archive entry path %q", header.Name)
		}
	}
	return raw, isDir, nil
}

func newCleanup(dir string) func() {
	var once sync.Once
	return func() {
		once.Do(func() { _ = os.RemoveAll(dir) })
	}
}

// rejectNonRegularPath verifies that a root-relative path, when present, is a
// plain directory or regular file as requested.
func requireTreeKind(root *os.Root, rel string, wantDir bool) error {
	info, err := root.Lstat(rel)
	if err != nil {
		return err
	}
	if wantDir {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s is not a plain directory", rel)
		}
		return nil
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", rel)
	}
	return nil
}

// readRegularFromRoot reads a regular file without accepting a symlinked path.
func readRegularFromRoot(root *os.Root, rel string) ([]byte, error) {
	if err := requireTreeKind(root, rel, false); err != nil {
		return nil, err
	}
	return root.ReadFile(rel)
}

// treeEntryMode rejects non-regular entries in a source tree.
func treeEntryMode(entry fs.DirEntry) bool {
	return entry.IsDir() || entry.Type().IsRegular()
}
