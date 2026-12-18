package corpus

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMaterializeEveryMigratedCase(t *testing.T) {
	entries, err := os.ReadDir(filepath.Join(corpusRoot, "cases"))
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		count++
		t.Run(name, func(t *testing.T) {
			caseDir := filepath.Join(corpusRoot, "cases", name)
			manifestData, err := os.ReadFile(filepath.Join(caseDir, "case.json"))
			if err != nil {
				t.Fatal(err)
			}
			manifest, err := DecodeCaseManifest(manifestData)
			if err != nil {
				t.Fatal(err)
			}
			materialized, cleanup, err := MaterializeCase(corpusRoot, name)
			if err != nil {
				t.Fatalf("MaterializeCase = %v", err)
			}
			defer cleanup()
			if materialized.Root == "" || !filepath.IsAbs(materialized.Root) ||
				materialized.Component != filepath.Join(materialized.Root, manifest.Base) ||
				materialized.DafnyDir != filepath.Join(materialized.Component, "dafny") ||
				!filepath.IsAbs(materialized.DafnyDir) || !filepath.IsAbs(materialized.Lock) || !filepath.IsAbs(materialized.Approved) ||
				materialized.Lock != filepath.Join(materialized.Root, manifest.Base+".lock.json") ||
				materialized.Approved != filepath.Join(materialized.Root, manifest.Base+".approved.json") {
				t.Fatalf("unexpected materialized paths: %+v", materialized)
			}
			sourceLock, err := os.ReadFile(filepath.Join(caseDir, "lock.json"))
			if err != nil {
				t.Fatal(err)
			}
			gotLock, err := os.ReadFile(materialized.Lock)
			if err != nil {
				t.Fatal(err)
			}
			if string(gotLock) != string(sourceLock) {
				t.Fatalf("materialized lock differs")
			}
			gotApproved, err := os.ReadFile(materialized.Approved)
			if err != nil {
				t.Fatal(err)
			}
			sourceApproved, err := os.ReadFile(filepath.Join(caseDir, "approved.json"))
			if err == nil {
				if string(gotApproved) != string(sourceApproved) {
					t.Fatalf("materialized approved differs")
				}
			} else if strings.TrimSpace(string(gotApproved)) != "[]" {
				t.Fatalf("default approved = %q, want []", gotApproved)
			}
			// Base and overlay files exist.
			baseEntries, err := os.ReadDir(filepath.Join(corpusRoot, "base", manifest.Base, "dafny"))
			if err != nil {
				t.Fatal(err)
			}
			for _, baseEntry := range baseEntries {
				if _, err := os.Stat(filepath.Join(materialized.DafnyDir, baseEntry.Name())); err != nil {
					t.Fatalf("missing base file %s: %v", baseEntry.Name(), err)
				}
			}
			overlayEntries, err := os.ReadDir(filepath.Join(caseDir, "dafny"))
			if err == nil {
				for _, overlayEntry := range overlayEntries {
					got, err := os.ReadFile(filepath.Join(materialized.DafnyDir, overlayEntry.Name()))
					if err != nil {
						t.Fatalf("missing overlay file %s: %v", overlayEntry.Name(), err)
					}
					want, err := os.ReadFile(filepath.Join(caseDir, "dafny", overlayEntry.Name()))
					if err != nil {
						t.Fatal(err)
					}
					if string(got) != string(want) {
						t.Fatalf("overlay file %s differs", overlayEntry.Name())
					}
				}
			}
			// Optional tree files are copied beside dafny/.
			treeEntries, err := os.ReadDir(filepath.Join(caseDir, "tree"))
			if err == nil {
				for _, treeEntry := range treeEntries {
					if _, err := os.Stat(filepath.Join(materialized.Component, treeEntry.Name())); err != nil {
						t.Fatalf("missing tree entry %s: %v", treeEntry.Name(), err)
					}
				}
			}
			if manifest.Symlink != nil {
				linkPath := filepath.Join(materialized.DafnyDir, manifest.Symlink.Name)
				info, err := os.Lstat(linkPath)
				if err != nil {
					t.Fatalf("missing symlink: %v", err)
				}
				if info.Mode()&os.ModeSymlink == 0 {
					t.Fatalf("%s is not a symlink", linkPath)
				}
				target, err := os.Readlink(linkPath)
				if err != nil || target != manifest.Symlink.Target {
					t.Fatalf("symlink target = %q, %v; want %q", target, err, manifest.Symlink.Target)
				}
			}
			// Modes are normalized safely.
			err = filepath.WalkDir(materialized.Root, func(path string, entry fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if path == materialized.Root || entry.Type()&os.ModeSymlink != 0 {
					return nil
				}
				info, err := entry.Info()
				if err != nil {
					return err
				}
				if entry.IsDir() {
					if info.Mode().Perm() != 0o755 {
						t.Errorf("dir %s mode = %o, want 755", path, info.Mode().Perm())
					}
					return nil
				}
				if !info.Mode().IsRegular() {
					return os.ErrInvalid
				}
				if info.Mode().Perm() != 0o644 {
					t.Errorf("file %s mode = %o, want 644", path, info.Mode().Perm())
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			root := materialized.Root
			cleanup()
			if _, err := os.Stat(root); !os.IsNotExist(err) {
				t.Fatalf("cleanup left %s: %v", root, err)
			}
		})
	}
	if count != 119 {
		t.Fatalf("materialized %d cases, want 119", count)
	}
}

func TestMaterializeCaseRejectsTraversalAndSymlinks(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "outside.dfy")
	if err := os.WriteFile(outside, []byte("outside"), 0o644); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		setup  func(t *testing.T, corpusRootCopy string)
		caseID string
	}{
		{
			name:   "overlay_symlink",
			caseID: "allow_at_attribute",
			setup: func(t *testing.T, root string) {
				if err := os.Symlink(outside, filepath.Join(root, "cases", "allow_at_attribute", "dafny", "evil.dfy")); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
			},
		},
		{
			name:   "tree_symlink",
			caseID: "clean_refining",
			setup: func(t *testing.T, root string) {
				if err := os.Symlink(outside, filepath.Join(root, "cases", "clean_refining", "tree", "evil.go")); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
			},
		},
		{
			name:   "manifest_name_traversal",
			caseID: "symlink",
			setup: func(t *testing.T, root string) {
				rewriteSymlinkSpec(t, root, "symlink", map[string]string{"name": "../escape.dfy", "target": "runlifecycle.dfy"})
			},
		},
		{
			name:   "manifest_target_traversal",
			caseID: "symlink",
			setup: func(t *testing.T, root string) {
				rewriteSymlinkSpec(t, root, "symlink", map[string]string{"name": "alias.dfy", "target": "../../outside.dfy"})
			},
		},
		{
			name:   "manifest_target_absolute",
			caseID: "symlink",
			setup: func(t *testing.T, root string) {
				rewriteSymlinkSpec(t, root, "symlink", map[string]string{"name": "alias.dfy", "target": "/etc/passwd"})
			},
		},
		{
			name:   "manifest_name_separator",
			caseID: "symlink",
			setup: func(t *testing.T, root string) {
				rewriteSymlinkSpec(t, root, "symlink", map[string]string{"name": "dir/alias.dfy", "target": "runlifecycle.dfy"})
			},
		},
		{
			name:   "lock_symlink",
			caseID: "clean",
			setup: func(t *testing.T, root string) {
				lockPath := filepath.Join(root, "cases", "clean", "lock.json")
				if err := os.Remove(lockPath); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, lockPath); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := copyCorpus(t)
			tc.setup(t, root)
			scratch := t.TempDir()
			t.Setenv("TMPDIR", scratch)
			_, cleanup, err := MaterializeCase(root, tc.caseID)
			if err == nil {
				if cleanup != nil {
					cleanup()
				}
				t.Fatal("MaterializeCase accepts hostile input")
			}
			if cleanup != nil {
				cleanup()
			}
			leftovers, readErr := os.ReadDir(scratch)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if len(leftovers) != 0 {
				t.Fatalf("failed materialization left temp entries: %v", leftovers)
			}
		})
	}
}

func rewriteSymlinkSpec(t *testing.T, root, caseID string, spec map[string]string) {
	t.Helper()
	path := filepath.Join(root, "cases", caseID, "case.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	raw["symlink"] = spec
	out, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMaterializeCaseCleanupOnFailure(t *testing.T) {
	t.Run("copy_failure", func(t *testing.T) {
		root := copyCorpus(t)
		outside := filepath.Join(t.TempDir(), "outside.go")
		if err := os.WriteFile(outside, []byte("package evil"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(root, "cases", "clean_refining", "tree", "evil.go")); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		scratch := t.TempDir()
		t.Setenv("TMPDIR", scratch)
		_, cleanup, err := MaterializeCase(root, "clean_refining")
		if cleanup == nil {
			t.Fatal("MaterializeCase returned nil cleanup on failure")
		}
		cleanup()
		if err == nil {
			t.Fatal("MaterializeCase accepts a symlink during copy")
		}
		leftovers, readErr := os.ReadDir(scratch)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if len(leftovers) != 0 {
			t.Fatalf("copy failure left temp entries: %v", leftovers)
		}
	})
	t.Run("symlink_failure", func(t *testing.T) {
		root := copyCorpus(t)
		// The symlink fixture asks for alias.dfy, so a regular overlay file with that
		// name makes symlink creation fail after the component files are copied.
		overlayDir := filepath.Join(root, "cases", "symlink", "dafny")
		if err := os.MkdirAll(overlayDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(overlayDir, "alias.dfy"), []byte("module Alias {}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		scratch := t.TempDir()
		t.Setenv("TMPDIR", scratch)
		_, cleanup, err := MaterializeCase(root, "symlink")
		if cleanup == nil {
			t.Fatal("MaterializeCase returned nil cleanup on failure")
		}
		cleanup()
		if err == nil {
			t.Fatal("MaterializeCase accepts a symlink name collision")
		}
		leftovers, readErr := os.ReadDir(scratch)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if len(leftovers) != 0 {
			t.Fatalf("symlink failure left temp entries: %v", leftovers)
		}
	})
}
