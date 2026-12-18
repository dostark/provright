package gate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDispatchRejectsBadUsage(t *testing.T) {
	t.Parallel()
	base := baseDir(t)
	cases := [][]string{
		nil,
		{"verify", "-plugin", "p.dll", base},
		{commandCheck, "-plugin", "p.dll"},
		{commandCheck, "-plugin", "p.dll", base, base},
		{commandCheck, "-plugin", "p.dll", "-resource-limit", "0", base},
		{commandCheck, "-plugin", "p.dll", "-unknown", base},
		{commandCheck, base},
		{commandDigest, base},
	}
	for _, args := range cases {
		if err := dispatch(context.Background(), args, &bytes.Buffer{}); !errors.Is(err, errUsage) {
			t.Errorf("dispatch(%q) = %v, want the usage error", args, err)
		}
	}
}

func TestDispatchDigestPrintsTheLock(t *testing.T) {
	t.Parallel()
	dafny, plugin := liveTools(t)
	base := baseDir(t)
	var out bytes.Buffer
	err := dispatch(context.Background(), []string{commandDigest, "-dafny", dafny, "-plugin", plugin, base}, &out)
	if err != nil {
		t.Fatal(err)
	}
	var lock map[string]string
	if err := json.Unmarshal(out.Bytes(), &lock); err != nil {
		t.Fatalf("digest output %q is not a JSON object: %v", out.String(), err)
	}
	want := readCaseLock(t, filepath.Join(corpusRootDir(t), "base", "runlifecycle", lockFile))
	if !maps.Equal(lock, want) {
		t.Fatalf("digest = %v, want %v", lock, want)
	}
}

func TestDispatchCheckReportsTheLock(t *testing.T) {
	t.Parallel()
	dafny, plugin := liveTools(t)
	root := corpusRootDir(t)
	base := baseComponentDir(t)
	lockPath := filepath.Join(root, "base", "runlifecycle", lockFile)
	args := []string{commandCheck, "-dafny", dafny, "-plugin", plugin, "-lock", lockPath}
	var out bytes.Buffer
	if err := dispatch(context.Background(), append(args, base), &out); err != nil {
		t.Fatalf("the base component fails: %v\n%s", err, out.String())
	}
	dir, _, _ := buildCase(t, root, "weaker_ensures")
	out.Reset()
	err := dispatch(context.Background(), append(args, dir), &out)
	if !errors.Is(err, errProblems) || !strings.HasPrefix(out.String(), string(checkLock)+":") {
		t.Fatalf("weaker_ensures: %v\n%s", err, out.String())
	}
}

func TestCheckNeedsTheGoModuleNameForARefiningModule(t *testing.T) {
	t.Parallel()
	dir, _, _ := buildCase(t, corpusRootDir(t), "clean_refining")
	opts := liveOptions(t, dir)
	opts.goModuleName = ""
	if _, err := check(context.Background(), opts); err == nil {
		t.Fatal("check runs a refining module without -go-module-name")
	}
}

func TestReadJSONRejectsUnknownFieldsAndTrailingData(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{
		"unknown_field": `[{"file": "a.dfy", "declaration": "M.L", "kind": "k", "reason": "r", "line": 3}]`,
		"trailing_data": `[] []`,
	} {
		path := filepath.Join(t.TempDir(), name+".json")
		if err := os.WriteFile(path, []byte(text), filePerm); err != nil {
			t.Fatal(err)
		}
		if _, err := readApprovals(path); err == nil {
			t.Errorf("%s: readApprovals accepts %s", name, text)
		}
	}
}

// TestLoadComponentRejectsALinkedFolder pins that the gate does not follow a dafny folder or a
// component folder that is a symbolic link out of the component.
func TestLoadComponentRejectsALinkedFolder(t *testing.T) {
	t.Parallel()
	outside := filepath.Join(t.TempDir(), dafnyFolder)
	copyTree(t, baseDir(t), outside)
	for _, link := range []string{dafnyFolder, ""} {
		root := filepath.Join(t.TempDir(), componentName)
		target, at := outside, filepath.Join(root, dafnyFolder)
		if link == "" {
			target, at = filepath.Dir(outside), root
		}
		if err := os.MkdirAll(filepath.Dir(at), dirPerm); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, at); err != nil {
			t.Skipf("this host cannot make a symlink: %v", err)
		}
		c, problems, err := loadComponent(filepath.Join(root, dafnyFolder))
		if err != nil || c.model != nil || len(problems) != 1 || problems[0].check != checkFolder {
			t.Errorf("link at %s: problems = %v, err = %v, want one folder problem", at, problems, err)
		}
	}
}
