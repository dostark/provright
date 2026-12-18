package corpus

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const materializeTempPrefix = "dafnygate-corpus-"

// MaterializedCase holds the paths of one isolated case component.
type MaterializedCase struct {
	Root      string
	Component string
	DafnyDir  string
	Lock      string
	Approved  string
}

// MaterializeCase lays out one corpus case in a fresh temporary directory:
// base model and contracts, case overlay, optional tree, lock and approval
// files beside the component, and the optional manifest symlink inside dafny/.
// The returned cleanup removes the whole temporary directory and is safe to call
// on both success and failure paths.
func MaterializeCase(corpusRoot, caseID string) (MaterializedCase, func(), error) {
	cleanup := func() {}
	if !caseIDPattern.MatchString(caseID) {
		return MaterializedCase{}, cleanup, fmt.Errorf("case id %q is not safe", caseID)
	}
	rootInfo, err := os.Lstat(corpusRoot)
	if err != nil {
		return MaterializedCase{}, cleanup, fmt.Errorf("stat corpus root: %w", err)
	}
	if !rootInfo.IsDir() || rootInfo.Mode()&os.ModeSymlink != 0 {
		return MaterializedCase{}, cleanup, errors.New("corpus root must be a plain directory")
	}
	corpusRootAbs, err := filepath.Abs(corpusRoot)
	if err != nil {
		return MaterializedCase{}, cleanup, fmt.Errorf("resolve corpus root: %w", err)
	}
	srcRoot, err := os.OpenRoot(corpusRootAbs)
	if err != nil {
		return MaterializedCase{}, cleanup, fmt.Errorf("open corpus root: %w", err)
	}
	defer func() { _ = srcRoot.Close() }()

	caseRel := path.Join(corpusCasesDir, caseID)
	manifestData, err := readRegularFromRoot(srcRoot, path.Join(caseRel, caseFileName))
	if err != nil {
		return MaterializedCase{}, cleanup, fmt.Errorf("read case manifest: %w", err)
	}
	manifest, err := DecodeCaseManifest(manifestData)
	if err != nil {
		return MaterializedCase{}, cleanup, err
	}
	if manifest.ID != caseID {
		return MaterializedCase{}, cleanup, fmt.Errorf("manifest id %q differs from case %q", manifest.ID, caseID)
	}
	if !safeBaseName(manifest.Base) {
		return MaterializedCase{}, cleanup, fmt.Errorf("manifest base %q is not a safe directory name", manifest.Base)
	}
	caseDirRel := caseRel
	baseDafnyRel := path.Join(corpusBaseDir, manifest.Base, dafnyDirName)
	if err := requireTreeKind(srcRoot, baseDafnyRel, true); err != nil {
		return MaterializedCase{}, cleanup, fmt.Errorf("base dafny folder: %w", err)
	}
	lockData, err := readRegularFromRoot(srcRoot, path.Join(caseDirRel, lockFileName))
	if err != nil {
		return MaterializedCase{}, cleanup, fmt.Errorf("read case lock: %w", err)
	}
	approvedData := []byte("[]\n")
	approvedRel := path.Join(caseDirRel, approvedFileName)
	if info, err := srcRoot.Lstat(approvedRel); err == nil {
		if !info.Mode().IsRegular() {
			return MaterializedCase{}, cleanup, errors.New("case approved.json is not a regular file")
		}
		approvedData, err = srcRoot.ReadFile(approvedRel)
		if err != nil {
			return MaterializedCase{}, cleanup, fmt.Errorf("read case approvals: %w", err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return MaterializedCase{}, cleanup, fmt.Errorf("stat case approvals: %w", err)
	}

	overlayRel := path.Join(caseDirRel, dafnyDirName)
	hasOverlay := false
	if info, err := srcRoot.Lstat(overlayRel); err == nil {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return MaterializedCase{}, cleanup, errors.New("case dafny overlay is not a plain directory")
		}
		hasOverlay = true
	} else if !errors.Is(err, fs.ErrNotExist) {
		return MaterializedCase{}, cleanup, fmt.Errorf("stat case overlay: %w", err)
	}
	treeRel := path.Join(caseDirRel, treeDirName)
	hasTree := false
	if info, err := srcRoot.Lstat(treeRel); err == nil {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return MaterializedCase{}, cleanup, errors.New("case tree fixture is not a plain directory")
		}
		hasTree = true
	} else if !errors.Is(err, fs.ErrNotExist) {
		return MaterializedCase{}, cleanup, fmt.Errorf("stat case tree: %w", err)
	}

	tempRoot, err := os.MkdirTemp("", materializeTempPrefix)
	if err != nil {
		return MaterializedCase{}, cleanup, fmt.Errorf("create materialization directory: %w", err)
	}
	cleanup = newCleanup(tempRoot)
	absoluteRoot, err := filepath.Abs(tempRoot)
	if err != nil {
		cleanup()
		return MaterializedCase{}, cleanup, fmt.Errorf("resolve materialization directory: %w", err)
	}
	tempRoot = absoluteRoot
	destRoot, err := os.OpenRoot(tempRoot)
	if err != nil {
		cleanup()
		return MaterializedCase{}, cleanup, fmt.Errorf("open materialization root: %w", err)
	}
	defer func() { _ = destRoot.Close() }()

	componentName := manifest.Base
	componentRel := componentName
	dafnyRel := path.Join(componentRel, dafnyDirName)
	if err := destRoot.MkdirAll(dafnyRel, 0o755); err != nil {
		cleanup()
		return MaterializedCase{}, cleanup, fmt.Errorf("create component dafny folder: %w", err)
	}
	if err := destRoot.Chmod(componentRel, 0o755); err != nil {
		cleanup()
		return MaterializedCase{}, cleanup, fmt.Errorf("set component folder mode: %w", err)
	}
	if err := destRoot.Chmod(dafnyRel, 0o755); err != nil {
		cleanup()
		return MaterializedCase{}, cleanup, fmt.Errorf("set dafny folder mode: %w", err)
	}
	if err := copyRootTree(srcRoot, baseDafnyRel, destRoot, dafnyRel, true, nil); err != nil {
		cleanup()
		return MaterializedCase{}, cleanup, fmt.Errorf("copy base dafny folder: %w", err)
	}
	if hasOverlay {
		if err := copyRootTree(srcRoot, overlayRel, destRoot, dafnyRel, true, nil); err != nil {
			cleanup()
			return MaterializedCase{}, cleanup, fmt.Errorf("copy case overlay: %w", err)
		}
	}
	if hasTree {
		rejectTree := func(rel string) error {
			if rel == dafnyDirName || strings.HasPrefix(rel, dafnyDirName+"/") {
				return fmt.Errorf("tree fixture attempts to write inside dafny folder: %s", rel)
			}
			return nil
		}
		if err := copyRootTree(srcRoot, treeRel, destRoot, componentRel, true, rejectTree); err != nil {
			cleanup()
			return MaterializedCase{}, cleanup, fmt.Errorf("copy case tree: %w", err)
		}
	}
	lockRel := componentRel + ".lock.json"
	approvedOutRel := componentRel + ".approved.json"
	if err := destRoot.WriteFile(lockRel, lockData, 0o644); err != nil {
		cleanup()
		return MaterializedCase{}, cleanup, fmt.Errorf("write materialized lock: %w", err)
	}
	if err := destRoot.Chmod(lockRel, 0o644); err != nil {
		cleanup()
		return MaterializedCase{}, cleanup, fmt.Errorf("set materialized lock mode: %w", err)
	}
	if err := destRoot.WriteFile(approvedOutRel, approvedData, 0o644); err != nil {
		cleanup()
		return MaterializedCase{}, cleanup, fmt.Errorf("write materialized approvals: %w", err)
	}
	if err := destRoot.Chmod(approvedOutRel, 0o644); err != nil {
		cleanup()
		return MaterializedCase{}, cleanup, fmt.Errorf("set materialized approvals mode: %w", err)
	}
	if manifest.Symlink != nil {
		linkRel := path.Join(dafnyRel, manifest.Symlink.Name)
		linkPath := filepath.Join(tempRoot, filepath.FromSlash(linkRel))
		if err := ensureSymlinkContained(tempRoot, linkPath, manifest.Symlink.Target); err != nil {
			cleanup()
			return MaterializedCase{}, cleanup, err
		}
		if _, err := destRoot.Lstat(linkRel); err == nil {
			cleanup()
			return MaterializedCase{}, cleanup, fmt.Errorf("symlink fixture %s already exists", manifest.Symlink.Name)
		} else if !errors.Is(err, fs.ErrNotExist) {
			cleanup()
			return MaterializedCase{}, cleanup, fmt.Errorf("stat symlink fixture: %w", err)
		}
		if err := os.Symlink(manifest.Symlink.Target, linkPath); err != nil {
			cleanup()
			return MaterializedCase{}, cleanup, fmt.Errorf("create symlink fixture: %w", err)
		}
	}
	return MaterializedCase{
		Root:      tempRoot,
		Component: filepath.Join(tempRoot, componentRel),
		DafnyDir:  filepath.Join(tempRoot, filepath.FromSlash(dafnyRel)),
		Lock:      filepath.Join(tempRoot, filepath.FromSlash(lockRel)),
		Approved:  filepath.Join(tempRoot, filepath.FromSlash(approvedOutRel)),
	}, cleanup, nil
}

func safeBaseName(name string) bool {
	if name == "" || name == "." || name == ".." || strings.HasPrefix(name, ".") {
		return false
	}
	if path.Base(name) != name || strings.ContainsAny(name, `/\`) {
		return false
	}
	return true
}

func ensureSymlinkContained(root, linkPath, target string) error {
	if target == "" || filepath.IsAbs(target) || path.IsAbs(target) || strings.HasPrefix(target, "/") || strings.HasPrefix(target, `\`) {
		return fmt.Errorf("symlink target %q must be relative", target)
	}
	clean := path.Clean(strings.ReplaceAll(target, `\`, "/"))
	if clean != strings.ReplaceAll(target, `\`, "/") || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return fmt.Errorf("symlink target %q is not clean or escapes", target)
	}
	resolved := filepath.Clean(filepath.Join(filepath.Dir(linkPath), filepath.FromSlash(clean)))
	rel, err := filepath.Rel(root, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("symlink target %q escapes materialized root", target)
	}
	return nil
}

func copyRootTree(srcRoot *os.Root, srcRel string, destRoot *os.Root, destPrefix string, overwrite bool, reject func(string) error) error {
	if err := destRoot.MkdirAll(destPrefix, 0o755); err != nil {
		return err
	}
	if err := destRoot.Chmod(destPrefix, 0o755); err != nil {
		return err
	}
	subRoot, err := srcRoot.OpenRoot(srcRel)
	if err != nil {
		return err
	}
	defer func() { _ = subRoot.Close() }()
	return fs.WalkDir(subRoot.FS(), ".", func(rel string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if !treeEntryMode(entry) {
			return fmt.Errorf("source tree contains non-regular entry %s", rel)
		}
		rel = filepath.ToSlash(rel)
		if reject != nil {
			if err := reject(rel); err != nil {
				return err
			}
		}
		target := path.Join(destPrefix, rel)
		if entry.IsDir() {
			if err := destRoot.MkdirAll(target, 0o755); err != nil {
				return err
			}
			return destRoot.Chmod(target, 0o755)
		}
		data, err := subRoot.ReadFile(rel)
		if err != nil {
			return err
		}
		flags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
		if !overwrite {
			flags |= os.O_EXCL
		}
		if dir := path.Dir(target); dir != "." {
			if err := destRoot.MkdirAll(dir, 0o755); err != nil {
				return err
			}
			if err := destRoot.Chmod(dir, 0o755); err != nil {
				return err
			}
		}
		file, err := destRoot.OpenFile(target, flags, 0o644)
		if err != nil {
			return err
		}
		_, writeErr := file.Write(data)
		closeErr := file.Close()
		if writeErr != nil {
			return writeErr
		}
		if closeErr != nil {
			return closeErr
		}
		return destRoot.Chmod(target, 0o644)
	})
}
