package main

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/dostark/provright/internal/gate"
	"github.com/dostark/provright/internal/strictjson"
)

const (
	onboardingExamplesDir      = "examples"
	onboardingGoModPath        = "examples/go.mod"
	onboardingOnboardingDir    = "examples/onboarding"
	onboardingProfilePath      = "examples/onboarding/profile.json"
	onboardingLockPath         = "examples/onboarding/lock.json"
	onboardingReadmePath       = "examples/onboarding/README.md"
	onboardingCounterDir       = "examples/onboarding/counter"
	onboardingDafnyDir         = "examples/onboarding/counter/dafny"
	onboardingCounterModelDir  = "examples/onboarding/counter/CounterModel"
	onboardingCounterImplDir   = "examples/onboarding/counter/CounterImpl"
	onboardingCounterModelGo   = "examples/onboarding/counter/CounterModel/CounterModel.go"
	onboardingCounterImplGo    = "examples/onboarding/counter/CounterImpl/CounterImpl.go"
	onboardingTranslationDTR   = "examples/onboarding/counter/counter-go.dtr"
	onboardingExampleModule    = "example.com/provright/examples/counter"
	onboardingExampleGoModBody = "module github.com/dostark/provright/examplesfixture\n\ngo 1.27.5\n"
)

func onboardingPath(t *testing.T, rel string) string {
	t.Helper()
	return filepath.Join(repoRootForGate(t), filepath.FromSlash(rel))
}

func readOnboardingFile(t *testing.T, rel string) string {
	t.Helper()
	data, err := os.ReadFile(onboardingPath(t, rel))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(data)
}

func assertOnboardingMissing(t *testing.T, rel string) {
	t.Helper()
	_, err := os.Lstat(onboardingPath(t, rel))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%s exists or cannot be checked: %v", rel, err)
	}
}

func assertOnboardingDirEntries(t *testing.T, root *os.Root, dir string, want []string) {
	t.Helper()
	entries, err := fs.ReadDir(root.FS(), dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	got := make([]string, 0, len(entries))
	for _, entry := range entries {
		got = append(got, entry.Name())
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("%s entries = %v, want %v", dir, got, want)
	}
}

func TestOnboardingExampleProfileDecodes(t *testing.T) {
	data, err := os.ReadFile(onboardingPath(t, onboardingProfilePath))
	if err != nil {
		t.Fatalf("read %s: %v", onboardingProfilePath, err)
	}
	profile, err := gate.DecodeGateProfile(data)
	if err != nil {
		t.Fatalf("DecodeGateProfile(%s): %v", onboardingProfilePath, err)
	}
	if profile.SchemaVersion != 1 {
		t.Errorf("schema_version = %d, want 1", profile.SchemaVersion)
	}
	if profile.DafnyVersion != "4.11.0" {
		t.Errorf("dafny_version = %q, want %q", profile.DafnyVersion, "4.11.0")
	}
	wantProfiles := []gate.Profile{"core-soundness", "lock-canonicalization", "subset-pure", "codegen-go"}
	if !slices.Equal(profile.Profiles, wantProfiles) {
		t.Errorf("profiles = %v, want %v", profile.Profiles, wantProfiles)
	}
	if profile.WarnContradictory {
		t.Error("warn_contradictory = true, want false")
	}
	if profile.ResourceLimit != 2000000 {
		t.Errorf("resource_limit = %d, want 2000000", profile.ResourceLimit)
	}
	if profile.TargetBackend != gate.BackendGo {
		t.Errorf("target_backend = %q, want %q", profile.TargetBackend, gate.BackendGo)
	}
	if profile.GoModuleName != onboardingExampleModule {
		t.Errorf("go_module_name = %q, want %q", profile.GoModuleName, onboardingExampleModule)
	}
	if profile.ModelSuffix != "Model" {
		t.Errorf("model_suffix = %q, want %q", profile.ModelSuffix, "Model")
	}
	if profile.ContractsSuffix != "Contracts" {
		t.Errorf("contracts_suffix = %q, want %q", profile.ContractsSuffix, "Contracts")
	}
	if profile.ImplSuffix != "Impl" {
		t.Errorf("impl_suffix = %q, want %q", profile.ImplSuffix, "Impl")
	}
	if !profile.RequireContractedImpl {
		t.Error("require_contracted_impl = false, want true")
	}
	if !profile.RequireFunctionWitness {
		t.Error("require_function_witness = false, want true")
	}
}

func TestOnboardingExampleLayoutIsPlainAndComplete(t *testing.T) {
	root, err := os.OpenRoot(repoRootForGate(t))
	if err != nil {
		t.Fatalf("open repository root: %v", err)
	}
	defer func() { _ = root.Close() }()

	got := map[string]string{}
	var walk func(string)
	walk = func(rel string) {
		entries, err := fs.ReadDir(root.FS(), rel)
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		for _, entry := range entries {
			child := path.Join(rel, entry.Name())
			info, err := root.Lstat(child)
			if err != nil {
				t.Fatalf("lstat %s: %v", child, err)
			}
			switch {
			case info.Mode()&os.ModeSymlink != 0:
				t.Fatalf("%s is a symlink", child)
			case info.IsDir():
				got[child] = "dir"
				walk(child)
			case info.Mode().IsRegular():
				got[child] = "file"
			default:
				t.Fatalf("%s is not a regular file or plain folder: %v", child, info.Mode())
			}
		}
	}
	walk(onboardingExamplesDir)

	want := map[string]string{
		onboardingGoModPath:                           "file",
		onboardingOnboardingDir:                       "dir",
		onboardingReadmePath:                          "file",
		onboardingProfilePath:                         "file",
		onboardingLockPath:                            "file",
		onboardingCounterDir:                          "dir",
		onboardingDafnyDir:                            "dir",
		onboardingDafnyDir + "/counter.dfy":           "file",
		onboardingDafnyDir + "/counter_contracts.dfy": "file",
		onboardingDafnyDir + "/counter_impl.dfy":      "file",
		onboardingCounterModelDir:                     "dir",
		onboardingCounterModelGo:                      "file",
		onboardingCounterImplDir:                      "dir",
		onboardingCounterImplGo:                       "file",
		onboardingTranslationDTR:                      "file",
	}
	if !maps.Equal(got, want) {
		t.Fatalf("examples tree =\n%v\nwant\n%v", got, want)
	}

	assertOnboardingDirEntries(t, root, onboardingCounterDir, []string{
		"dafny", "CounterModel", "CounterImpl", "counter-go.dtr",
	})
	assertOnboardingDirEntries(t, root, onboardingDafnyDir, []string{
		"counter.dfy", "counter_contracts.dfy", "counter_impl.dfy",
	})
	assertOnboardingDirEntries(t, root, onboardingCounterModelDir, []string{"CounterModel.go"})
	assertOnboardingDirEntries(t, root, onboardingCounterImplDir, []string{"CounterImpl.go"})

	for _, rel := range []string{
		onboardingCounterDir + "/profile.json",
		onboardingCounterDir + "/lock.json",
		onboardingCounterDir + "/README.md",
		onboardingCounterDir + "/approved.json",
		onboardingCounterDir + "/counter.go",
		onboardingOnboardingDir + "/approved.json",
	} {
		assertOnboardingMissing(t, rel)
	}
}

func TestOnboardingExampleDafnyContractShape(t *testing.T) {
	squash := func(s string) string { return strings.Join(strings.Fields(s), " ") }

	model := squash(readOnboardingFile(t, onboardingDafnyDir+"/counter.dfy"))
	wantModel := "module CounterModel { datatype State = Idle | Counting }"
	if model != wantModel {
		t.Errorf("counter.dfy = %q, want %q", model, wantModel)
	}

	contracts := squash(readOnboardingFile(t, onboardingDafnyDir+"/counter_contracts.dfy"))
	wantContracts := `include "counter.dfy" abstract module CounterContracts { ` +
		`import opened CounterModel ` +
		`predicate AdvancePre(s: State) { s.Idle? } ` +
		`method Advance(s: State) returns (t: State) requires AdvancePre(s) ensures t.Counting? ` +
		`lemma AdvanceWitness() ensures AdvancePre(Idle) { } }`
	if contracts != wantContracts {
		t.Errorf("counter_contracts.dfy = %q, want %q", contracts, wantContracts)
	}

	impl := squash(readOnboardingFile(t, onboardingDafnyDir+"/counter_impl.dfy"))
	wantImpl := `include "counter_contracts.dfy" module CounterImpl refines CounterContracts { ` +
		`method Advance(s: State) returns (t: State) { t := Counting; } }`
	if impl != wantImpl {
		t.Errorf("counter_impl.dfy = %q, want %q", impl, wantImpl)
	}
}

func TestOnboardingExampleLockCoversModelAndContracts(t *testing.T) {
	var lock map[string]string
	if err := strictjson.Decode([]byte(readOnboardingFile(t, onboardingLockPath)), &lock, "onboarding example lock"); err != nil {
		t.Fatalf("strict decode %s: %v", onboardingLockPath, err)
	}
	want := map[string]string{
		"counter.dfy":           "0f4536f15d19a45f0b2ab79c2adfabc0bc8a1774e429c4734320b8957a21eb06",
		"counter_contracts.dfy": "054df5588d6152607b66aa384af98dd3a39bece5a393749151834d3761033006",
	}
	if !maps.Equal(lock, want) {
		t.Fatalf("lock = %v, want %v", lock, want)
	}
	digest := regexp.MustCompile(`^[0-9a-f]{64}$`)
	for name, value := range lock {
		if !digest.MatchString(value) {
			t.Errorf("lock digest for %s = %q, want lowercase 64-hex SHA-256", name, value)
		}
	}
	assertOnboardingMissing(t, onboardingOnboardingDir+"/approved.json")
	assertOnboardingMissing(t, onboardingCounterDir+"/approved.json")
}

func TestOnboardingExampleGoModuleBoundary(t *testing.T) {
	if got := readOnboardingFile(t, onboardingGoModPath); got != onboardingExampleGoModBody {
		t.Fatalf("%s = %q, want %q", onboardingGoModPath, got, onboardingExampleGoModBody)
	}
	var profile gate.GateProfile
	if err := strictjson.Decode([]byte(readOnboardingFile(t, onboardingProfilePath)), &profile, "onboarding example profile"); err != nil {
		t.Fatalf("strict decode %s: %v", onboardingProfilePath, err)
	}
	if profile.GoModuleName != onboardingExampleModule {
		t.Fatalf("profile go_module_name = %q, want %q", profile.GoModuleName, onboardingExampleModule)
	}

	dtr := readOnboardingFile(t, onboardingTranslationDTR)
	entry := regexp.MustCompile(`(?m)^go-module-name = "([^"]+)"$`)
	matches := entry.FindAllStringSubmatch(dtr, -1)
	if len(matches) == 0 {
		t.Fatalf("%s has no go-module-name entries", onboardingTranslationDTR)
	}
	for _, match := range matches {
		if match[1] != profile.GoModuleName {
			t.Errorf("%s go-module-name = %q, want %q", onboardingTranslationDTR, match[1], profile.GoModuleName)
		}
	}
	if len(matches) != 3 {
		t.Errorf("%s go-module-name entries = %d, want 3", onboardingTranslationDTR, len(matches))
	}

	wantImport := profile.GoModuleName + "/CounterModel"
	implGo := readOnboardingFile(t, onboardingCounterImplGo)
	if !strings.Contains(implGo, `"`+wantImport+`"`) {
		t.Errorf("%s does not import %q", onboardingCounterImplGo, wantImport)
	}
}

func copyOnboardingSampleCounter(t *testing.T, dst string) {
	t.Helper()
	src := onboardingPath(t, onboardingCounterDir)
	for _, rel := range []string{
		"dafny/counter.dfy",
		"dafny/counter_contracts.dfy",
		"dafny/counter_impl.dfy",
		"CounterModel/CounterModel.go",
		"CounterImpl/CounterImpl.go",
		"counter-go.dtr",
	} {
		data, err := os.ReadFile(filepath.Join(src, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read sample %s: %v", rel, err)
		}
		target := filepath.Join(dst, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatalf("create %s: %v", filepath.Dir(target), err)
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			t.Fatalf("write %s: %v", target, err)
		}
	}
}

func TestOnboardingExampleRejectsSymlinkedFolders(t *testing.T) {
	profile := onboardingPath(t, onboardingProfilePath)
	lock := onboardingPath(t, onboardingLockPath)
	const ruleSummary = "provright: the formal component breaks the rules above\n"

	cases := []struct {
		name        string
		arrange     func(t *testing.T, temp string) (componentPath string)
		wantProblem string
	}{
		{
			name: "dafny folder",
			arrange: func(t *testing.T, temp string) string {
				counter := filepath.Join(temp, "counter")
				copyOnboardingSampleCounter(t, counter)
				realDafny := filepath.Join(temp, "real-dafny")
				if err := os.Rename(filepath.Join(counter, "dafny"), realDafny); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(realDafny, filepath.Join(counter, "dafny")); err != nil {
					t.Fatal(err)
				}
				return filepath.Join(counter, "dafny")
			},
			wantProblem: "folder: dafny: the component folder and its dafny folder are plain folders\n",
		},
		{
			name: "component folder",
			arrange: func(t *testing.T, temp string) string {
				realCounter := filepath.Join(temp, "real-counter")
				copyOnboardingSampleCounter(t, realCounter)
				counter := filepath.Join(temp, "counter")
				if err := os.Symlink(realCounter, counter); err != nil {
					t.Fatal(err)
				}
				return filepath.Join(counter, "dafny")
			},
			wantProblem: "folder: counter: the component folder and its dafny folder are plain folders\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			temp := t.TempDir()
			componentPath := tc.arrange(t, temp)
			code, stdout, stderr := runGate([]string{
				"check",
				"-profile", profile,
				"-lock", lock,
				"-plugin", filepath.Join(temp, "missing-plugin.dll"),
				"-dafny", filepath.Join(temp, "missing-dafny"),
				componentPath,
			})
			if code != 1 {
				t.Fatalf("check exit = %d, want 1; stdout=%q stderr=%q", code, stdout, stderr)
			}
			if stdout != tc.wantProblem {
				t.Fatalf("stdout = %q, want %q", stdout, tc.wantProblem)
			}
			if stderr != ruleSummary {
				t.Fatalf("stderr = %q, want %q", stderr, ruleSummary)
			}
		})
	}
}
