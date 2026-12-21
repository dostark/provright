package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/dostark/provright/internal/corpus"
)

const (
	liveFixtureModule = "example.com/formal/internal/verified/runlifecycle"

	profileReadHint   = "pass a readable strict GateProfile JSON file with -profile, or omit -profile to use the built-in defaults"
	profileDecodeHint = "fix the strict GateProfile JSON; the schema_version 1 fields are documented in README.md"

	gateUsageStderr = "provright: usage: provright check [-profile file] -plugin dll [-dafny path] [-lock file] [-approved file] [-go-module-name name] [-resource-limit n] <dafny-folder> | provright digest [-profile file] -plugin dll [-dafny path] <dafny-folder> | provright version\n"
)

func repoRootForGate(t *testing.T) string {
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

func corpusDirForGate(t *testing.T) string {
	t.Helper()
	return filepath.Join(repoRootForGate(t), "corpus")
}

func liveGateTools(t *testing.T) (dafny, plugin string) {
	t.Helper()
	dafny, plugin = os.Getenv("PROVRIGHT_DAFNY"), os.Getenv("PROVRIGHT_PLUGIN")
	if dafny == "" || plugin == "" {
		t.Skip("set PROVRIGHT_DAFNY and PROVRIGHT_PLUGIN to run live reference gate tests")
	}
	return dafny, plugin
}

func runGate(args []string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func materializeCaseForGate(t *testing.T, id string) corpus.MaterializedCase {
	t.Helper()
	materialized, cleanup, err := corpus.MaterializeCase(corpusDirForGate(t), id)
	if err != nil {
		t.Fatalf("MaterializeCase(%s) = %v", id, err)
	}
	t.Cleanup(cleanup)
	return materialized
}

func defaultProfileMap() map[string]any {
	return map[string]any{
		"schema_version":           1,
		"dafny_version":            "4.11.0",
		"profiles":                 []string{"core-soundness", "lock-canonicalization", "subset-pure", "codegen-go"},
		"warn_contradictory":       false,
		"resource_limit":           2000000,
		"target_backend":           "go",
		"model_suffix":             "Model",
		"contracts_suffix":         "Contracts",
		"impl_suffix":              "Impl",
		"require_contracted_impl":  true,
		"require_function_witness": true,
	}
}

func writeProfileFile(t *testing.T, updates map[string]any) string {
	t.Helper()
	profile := defaultProfileMap()
	for key, value := range updates {
		profile[key] = value
	}
	data, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "profile.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func checkArgs(profile, dafny, plugin, dafnyDir string, extra ...string) []string {
	args := []string{"check", "-profile", profile, "-plugin", plugin, "-dafny", dafny}
	args = append(args, extra...)
	return append(args, dafnyDir)
}

func writeCustomSuffixComponent(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	component := filepath.Join(root, "runlifecycle")
	dafnyDir := filepath.Join(component, "dafny")
	if err := os.MkdirAll(dafnyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	baseDir := filepath.Join(corpusDirForGate(t), "base", "runlifecycle", "dafny")
	model, err := os.ReadFile(filepath.Join(baseDir, "runlifecycle.dfy"))
	if err != nil {
		t.Fatal(err)
	}
	modelText := strings.Replace(string(model), "module RunLifecycleModel", "module RunLifecycleSpec", 1)
	if modelText == string(model) {
		t.Fatal("base model module name not found")
	}
	if err := os.WriteFile(filepath.Join(dafnyDir, "runlifecycle.dfy"), []byte(modelText), 0o644); err != nil {
		t.Fatal(err)
	}
	contracts, err := os.ReadFile(filepath.Join(baseDir, "runlifecycle_contracts.dfy"))
	if err != nil {
		t.Fatal(err)
	}
	contractsText := strings.Replace(string(contracts), "abstract module RunLifecycleContracts", "abstract module RunLifecycleProtocol", 1)
	contractsText = strings.Replace(contractsText, "import opened RunLifecycleModel", "import opened RunLifecycleSpec", 1)
	if !strings.Contains(contractsText, "RunLifecycleProtocol") || !strings.Contains(contractsText, "RunLifecycleSpec") {
		t.Fatal("base contracts module names not rewritten")
	}
	if err := os.WriteFile(filepath.Join(dafnyDir, "runlifecycle_contracts.dfy"), []byte(contractsText), 0o644); err != nil {
		t.Fatal(err)
	}
	return dafnyDir
}

func customSuffixProfile(t *testing.T) string {
	t.Helper()
	return writeProfileFile(t, map[string]any{
		"model_suffix":     "Spec",
		"contracts_suffix": "Protocol",
		"impl_suffix":      "Refinement",
	})
}

func TestProfileSelectsBackendAndRules(t *testing.T) {
	dafny, plugin := liveGateTools(t)
	materialized := materializeCaseForGate(t, "clean_refining")
	stray := filepath.Join(filepath.Dir(materialized.DafnyDir), "extra.go")
	if err := os.WriteFile(stray, []byte("package extra\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	noneProfile := writeProfileFile(t, map[string]any{
		"profiles": []string{"core-soundness"}, "target_backend": "none",
	})
	code, stdout, stderr := runGate(checkArgs(noneProfile, dafny, plugin, materialized.DafnyDir,
		"-lock", materialized.Lock, "-approved", materialized.Approved))
	if code != 0 {
		t.Fatalf("target_backend none exit = %d, stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "provright ok") {
		t.Fatalf("target_backend none output = %q", stdout)
	}
	goProfile := writeProfileFile(t, map[string]any{"profiles": []string{"core-soundness", "codegen-go"}})
	code, stdout, stderr = runGate(checkArgs(goProfile, dafny, plugin, materialized.DafnyDir,
		"-lock", materialized.Lock, "-approved", materialized.Approved, "-go-module-name", liveFixtureModule))
	if code != 1 || !strings.Contains(stdout, "generated:") {
		t.Fatalf("target_backend go stray tree = exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}

	extraMethod := materializeCaseForGate(t, "extra_method")
	ce2Profile := writeProfileFile(t, map[string]any{"require_contracted_impl": true})
	code, stdout, stderr = runGate(checkArgs(ce2Profile, dafny, plugin, extraMethod.DafnyDir,
		"-lock", extraMethod.Lock, "-approved", extraMethod.Approved, "-go-module-name", liveFixtureModule))
	if code != 1 || !strings.Contains(stdout, "structure:") {
		t.Fatalf("CE-2 require_contracted_impl exit = %d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestProfileModeMatrix(t *testing.T) {
	dafny, plugin := liveGateTools(t)
	contradictory := materializeCaseForGate(t, "model_contradictory_lemma")
	warnProfile := writeProfileFile(t, map[string]any{"warn_contradictory": true})
	code, stdout, stderr := runGate(checkArgs(warnProfile, dafny, plugin, contradictory.DafnyDir,
		"-lock", contradictory.Lock, "-approved", contradictory.Approved))
	if code != 1 || !strings.Contains(stdout, "verify:") {
		t.Fatalf("warn true contradiction = exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	noWarnProfile := writeProfileFile(t, map[string]any{"warn_contradictory": false})
	code, stdout, stderr = runGate(checkArgs(noWarnProfile, dafny, plugin, contradictory.DafnyDir,
		"-lock", contradictory.Lock, "-approved", contradictory.Approved))
	if code != 0 {
		t.Fatalf("warn false contradiction = exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}

	extraMethod := materializeCaseForGate(t, "extra_method")
	allowImplProfile := writeProfileFile(t, map[string]any{"require_contracted_impl": false})
	code, stdout, stderr = runGate(checkArgs(allowImplProfile, dafny, plugin, extraMethod.DafnyDir,
		"-lock", extraMethod.Lock, "-approved", extraMethod.Approved, "-go-module-name", liveFixtureModule))
	if code != 0 {
		t.Fatalf("require_contracted_impl false = exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}

	partial := materializeCaseForGate(t, "partial_function")
	rejectFunctionProfile := writeProfileFile(t, map[string]any{"require_function_witness": true})
	code, stdout, stderr = runGate(checkArgs(rejectFunctionProfile, dafny, plugin, partial.DafnyDir,
		"-lock", partial.Lock, "-approved", partial.Approved))
	if code != 1 || !strings.Contains(stdout, "structure:") {
		t.Fatalf("require_function_witness true = exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	allowFunctionProfile := writeProfileFile(t, map[string]any{"require_function_witness": false})
	code, stdout, stderr = runGate(checkArgs(allowFunctionProfile, dafny, plugin, partial.DafnyDir,
		"-lock", partial.Lock, "-approved", partial.Approved))
	if code != 0 {
		t.Fatalf("require_function_witness false = exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}

	subsetProfile := writeProfileFile(t, map[string]any{"profiles": []string{"lock-canonicalization"}})
	code, stdout, stderr = runGate(checkArgs(subsetProfile, dafny, plugin, partial.DafnyDir,
		"-lock", partial.Lock, "-approved", partial.Approved))
	if code != 0 {
		t.Fatalf("lock-only profile subset = exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}

	invalidProfile := writeProfileFile(t, map[string]any{
		"profiles": []string{"codegen-go"}, "target_backend": "none",
	})
	code, stdout, stderr = runGate(checkArgs(invalidProfile, dafny, plugin, partial.DafnyDir))
	if code != 2 || stdout != "" || stderr == "" {
		t.Fatalf("codegen-go with target_backend none = exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestProfileDafnyVersionAndSuffixes(t *testing.T) {
	dafny, plugin := liveGateTools(t)
	clean := materializeCaseForGate(t, "clean")
	mismatch := writeProfileFile(t, map[string]any{"dafny_version": "4.10.0"})
	code, stdout, stderr := runGate(checkArgs(mismatch, dafny, plugin, clean.DafnyDir,
		"-lock", clean.Lock, "-approved", clean.Approved))
	if code != 1 || !strings.Contains(stdout, "version:") {
		t.Fatalf("dafny version mismatch = exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}

	customDir := writeCustomSuffixComponent(t)
	customProfile := customSuffixProfile(t)
	code, stdout, stderr = runGate(checkArgs(customProfile, dafny, plugin, customDir))
	if code != 0 {
		t.Fatalf("custom suffix profile = exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "provright ok") {
		t.Fatalf("custom suffix output = %q", stdout)
	}
	defaultProfile := writeProfileFile(t, map[string]any{})
	code, stdout, stderr = runGate(checkArgs(defaultProfile, dafny, plugin, customDir))
	if code != 1 || !strings.Contains(stdout, "structure:") {
		t.Fatalf("default suffix on custom component = exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestDigestProfileSupport(t *testing.T) {
	dafny, plugin := liveGateTools(t)
	customDir := writeCustomSuffixComponent(t)
	customProfile := customSuffixProfile(t)
	code, stdout, stderr := runGate([]string{"digest", "-profile", customProfile, "-plugin", plugin, "-dafny", dafny, customDir})
	if code != 0 {
		t.Fatalf("digest custom profile = exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	var lock map[string]string
	if err := json.Unmarshal([]byte(stdout), &lock); err != nil {
		t.Fatalf("digest output %q: %v", stdout, err)
	}
	if len(lock) != 2 || lock["runlifecycle.dfy"] == "" || lock["runlifecycle_contracts.dfy"] == "" {
		t.Fatalf("custom digest lock = %v", lock)
	}
	lockPath := filepath.Join(t.TempDir(), "lock.json")
	lockData, err := json.Marshal(lock)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lockPath, lockData, 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr = runGate(checkArgs(customProfile, dafny, plugin, customDir, "-lock", lockPath))
	if code != 0 {
		t.Fatalf("check with digest lock = exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	defaultProfile := writeProfileFile(t, map[string]any{})
	code, stdout, stderr = runGate([]string{"digest", "-profile", defaultProfile, "-plugin", plugin, "-dafny", dafny, customDir})
	if code != 1 || !strings.Contains(stdout, "structure:") {
		t.Fatalf("mismatch digest profile = exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestProfileGoModuleNameDefaultAndOverride(t *testing.T) {
	dafny, plugin := liveGateTools(t)
	materialized := materializeCaseForGate(t, "clean_refining")
	goodProfile := writeProfileFile(t, map[string]any{"go_module_name": liveFixtureModule})
	code, stdout, stderr := runGate(checkArgs(goodProfile, dafny, plugin, materialized.DafnyDir,
		"-lock", materialized.Lock, "-approved", materialized.Approved))
	if code != 0 {
		t.Fatalf("profile go_module_name default = exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	wrongProfile := writeProfileFile(t, map[string]any{"go_module_name": "example.com/other/project"})
	code, stdout, stderr = runGate(checkArgs(wrongProfile, dafny, plugin, materialized.DafnyDir,
		"-lock", materialized.Lock, "-approved", materialized.Approved,
		"-go-module-name", liveFixtureModule))
	if code != 0 {
		t.Fatalf("CLI go-module-name override = exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	code, stdout, stderr = runGate(checkArgs(goodProfile, dafny, plugin, materialized.DafnyDir,
		"-lock", materialized.Lock, "-approved", materialized.Approved,
		"-go-module-name", "example.com/other/project"))
	if code != 1 || !strings.Contains(stdout, "generated:") {
		t.Fatalf("CLI wrong override = exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestVersionCommandReportsPinnedVersions(t *testing.T) {
	code, stdout, stderr := runGate([]string{"version"})
	if code != 0 || stderr != "" || stdout != "provright 0.1.0\ndafny 4.11.0\n" {
		t.Fatalf("version = exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	code, stdout, stderr = runGate([]string{"version", "extra"})
	if code != 2 || stdout != "" || stderr == "" {
		t.Fatalf("version extra args = exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestCheckAndDigestFlagsPreserveExistingBehavior(t *testing.T) {
	dafny, plugin := liveGateTools(t)
	for _, args := range [][]string{
		nil,
		{"check", "-plugin", "p.dll"},
		{"check", "-plugin", "p.dll", "-resource-limit", "0", "."},
		{"digest", "."},
	} {
		code, _, _ := runGate(args)
		if code != 2 {
			t.Errorf("bad usage %v exit = %d, want 2", args, code)
		}
	}
	clean := materializeCaseForGate(t, "clean")
	code, stdout, stderr := runGate([]string{"digest", "-plugin", plugin, "-dafny", dafny, clean.DafnyDir})
	if code != 0 {
		t.Fatalf("digest default = exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	var lock map[string]string
	if err := json.Unmarshal([]byte(stdout), &lock); err != nil {
		t.Fatalf("digest JSON %q: %v", stdout, err)
	}
	baseLockData, err := os.ReadFile(filepath.Join(corpusDirForGate(t), "base", "runlifecycle", "lock.json"))
	if err != nil {
		t.Fatal(err)
	}
	var baseLock map[string]string
	if err := json.Unmarshal(baseLockData, &baseLock); err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(lock, baseLock) {
		t.Fatalf("digest default = %v, want base lock %v", lock, baseLock)
	}
	baseLockPath := filepath.Join(corpusDirForGate(t), "base", "runlifecycle", "lock.json")
	code, stdout, stderr = runGate([]string{"check", "-plugin", plugin, "-dafny", dafny,
		"-lock", baseLockPath, clean.DafnyDir})
	if code != 0 || !strings.Contains(stdout, "provright ok") {
		t.Fatalf("base check = exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	weaker := materializeCaseForGate(t, "weaker_ensures")
	code, stdout, stderr = runGate([]string{"check", "-plugin", plugin, "-dafny", dafny,
		"-lock", baseLockPath, weaker.DafnyDir})
	if code != 1 || !strings.HasPrefix(stdout, "lock:") {
		t.Fatalf("weaker_ensures check = exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	refining := materializeCaseForGate(t, "clean_refining")
	code, _, stderr = runGate([]string{"check", "-plugin", plugin, "-dafny", dafny, refining.DafnyDir})
	if code != 1 || !strings.Contains(stderr, "pass -go-module-name") {
		t.Fatalf("go module refusal = exit %d stderr=%q", code, stderr)
	}
}

func TestProfileReadErrorIncludesHintAndKeepsExit2(t *testing.T) {
	t.Parallel()
	temp := t.TempDir()
	missing := filepath.Join(temp, "missing-profile.json")
	code, stdout, stderr := runGate([]string{
		"check", "-profile", missing, "-plugin", "p.dll", "-dafny", "dafny", temp,
	})
	if code != 2 {
		t.Fatalf("missing profile exit = %d, want 2; stdout=%q stderr=%q", code, stdout, stderr)
	}
	if stdout != "" {
		t.Errorf("missing profile stdout = %q, want empty", stdout)
	}
	if !strings.HasPrefix(stderr, "provright: usage: ") {
		t.Errorf("missing profile stderr = %q, want provright: usage: prefix", stderr)
	}
	if !strings.Contains(stderr, "read gate profile:") {
		t.Errorf("missing profile stderr = %q, want read gate profile context", stderr)
	}
	if !strings.HasSuffix(stderr, "; hint: "+profileReadHint+"\n") {
		t.Errorf("missing profile stderr = %q, want suffix %q", stderr, "; hint: "+profileReadHint+"\n")
	}
	if strings.Contains(stderr, profileDecodeHint) {
		t.Errorf("missing profile stderr = %q contains decode hint", stderr)
	}
}

func TestProfileDecodeErrorsIncludeHintAndKeepExit2(t *testing.T) {
	t.Parallel()
	writeRaw := func(t *testing.T, data []byte) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "profile.json")
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	cases := []struct {
		name        string
		profile     func(t *testing.T) string
		wantContext string
	}{
		{
			name:        "malformed_json",
			profile:     func(t *testing.T) string { return writeRaw(t, []byte("{")) },
			wantContext: "decode gate profile:",
		},
		{
			name: "duplicate_key_profiles",
			profile: func(t *testing.T) string {
				data, err := json.Marshal(defaultProfileMap())
				if err != nil {
					t.Fatal(err)
				}
				return writeRaw(t, append([]byte(`{"profiles":["core-soundness"],`), data[1:]...))
			},
			wantContext: `duplicate key "profiles"`,
		},
		{
			name: "unknown_field",
			profile: func(t *testing.T) string {
				return writeProfileFile(t, map[string]any{"unknown_field": true})
			},
			wantContext: `unknown field "unknown_field"`,
		},
		{
			name: "missing_required_field",
			profile: func(t *testing.T) string {
				profile := defaultProfileMap()
				delete(profile, "dafny_version")
				data, err := json.Marshal(profile)
				if err != nil {
					t.Fatal(err)
				}
				return writeRaw(t, data)
			},
			wantContext: `missing required field "dafny_version"`,
		},
		{
			name: "null_required_field",
			profile: func(t *testing.T) string {
				return writeProfileFile(t, map[string]any{"dafny_version": nil})
			},
			wantContext: `required field "dafny_version" is null`,
		},
		{
			name: "unknown_profile",
			profile: func(t *testing.T) string {
				return writeProfileFile(t, map[string]any{"profiles": []string{"unknown-profile"}})
			},
			wantContext: `unknown profile "unknown-profile"`,
		},
		{
			name: "contradictory_backend",
			profile: func(t *testing.T) string {
				return writeProfileFile(t, map[string]any{
					"profiles":       []string{"codegen-go"},
					"target_backend": "none",
				})
			},
			wantContext: "codegen-go requires target_backend go",
		},
	}
	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			profile := tc.profile(t)
			code, stdout, stderr := runGate([]string{
				"check", "-profile", profile, "-plugin", "p.dll", "-dafny", "dafny", dir,
			})
			if code != 2 {
				t.Fatalf("%s exit = %d, want 2; stdout=%q stderr=%q", tc.name, code, stdout, stderr)
			}
			if stdout != "" {
				t.Errorf("%s stdout = %q, want empty", tc.name, stdout)
			}
			if !strings.HasPrefix(stderr, "provright: usage: ") {
				t.Errorf("%s stderr = %q, want provright: usage: prefix", tc.name, stderr)
			}
			if !strings.Contains(stderr, tc.wantContext) {
				t.Errorf("%s stderr = %q, want context %q", tc.name, stderr, tc.wantContext)
			}
			if !strings.Contains(stderr, "decode gate profile:") && !strings.Contains(stderr, "gate profile") {
				t.Errorf("%s stderr = %q, want decode gate profile context", tc.name, stderr)
			}
			if !strings.HasSuffix(stderr, "; hint: "+profileDecodeHint+"\n") {
				t.Errorf("%s stderr = %q, want suffix %q", tc.name, stderr, "; hint: "+profileDecodeHint+"\n")
			}
			if strings.Contains(stderr, profileReadHint) {
				t.Errorf("%s stderr = %q contains read hint", tc.name, stderr)
			}
		})
	}
}

func TestUsageErrorsKeepExit2WithoutHint(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{name: "no_args", args: nil},
		{name: "missing_plugin", args: []string{"check", "-dafny", "dafny", dir}},
		{name: "unknown_flag", args: []string{"check", "-plugin", "p.dll", "-dafny", "dafny", "-unknown", dir}},
		{name: "wrong_subcommand", args: []string{"verify", "-plugin", "p.dll", "-dafny", "dafny", dir}},
		{name: "non_positive_resource_limit", args: []string{"check", "-plugin", "p.dll", "-dafny", "dafny", "-resource-limit", "0", dir}},
		{name: "version_extra_args", args: []string{"version", "extra"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runGate(tc.args)
			if code != 2 {
				t.Fatalf("%s exit = %d, want 2; stdout=%q stderr=%q", tc.name, code, stdout, stderr)
			}
			if stdout != "" {
				t.Errorf("%s stdout = %q, want empty", tc.name, stdout)
			}
			if stderr != gateUsageStderr {
				t.Errorf("%s stderr = %q, want byte-identical %q", tc.name, stderr, gateUsageStderr)
			}
			if strings.Contains(stderr, "; hint: ") {
				t.Errorf("%s stderr = %q contains a hint suffix", tc.name, stderr)
			}
		})
	}
}

func TestWrongDafnyVersionReportsVersionProblemWithHint(t *testing.T) {
	dafny, plugin := liveGateTools(t)
	clean := materializeCaseForGate(t, "clean")
	profile := writeProfileFile(t, map[string]any{"dafny_version": "4.10.0"})
	code, stdout, stderr := runGate(checkArgs(profile, dafny, plugin, clean.DafnyDir,
		"-lock", clean.Lock, "-approved", clean.Approved))
	if code != 1 {
		t.Fatalf("wrong Dafny version exit = %d, want 1; stdout=%q stderr=%q", code, stdout, stderr)
	}
	wantOut := regexp.MustCompile(`^version: Dafny .+, want 4\.10\.0; hint: pass the pinned Dafny binary with -dafny or install the expected version\n$`)
	if !wantOut.MatchString(stdout) {
		t.Errorf("wrong Dafny version stdout = %q, want match %s", stdout, wantOut)
	}
	if stderr != onboardingRuleSummary {
		t.Errorf("wrong Dafny version stderr = %q, want %q", stderr, onboardingRuleSummary)
	}
}

func TestMissingGoModuleNameKeepsExit1AndMessage(t *testing.T) {
	dafny, plugin := liveGateTools(t)
	refining := materializeCaseForGate(t, "clean_refining")
	profile := writeProfileFile(t, map[string]any{})
	code, stdout, stderr := runGate(checkArgs(profile, dafny, plugin, refining.DafnyDir))
	const wantStderr = "provright: RunLifecycleImpl refines RunLifecycleContracts: pass -go-module-name\n"
	if code != 1 {
		t.Fatalf("missing go-module-name exit = %d, want 1; stdout=%q stderr=%q", code, stdout, stderr)
	}
	if stdout != "" {
		t.Errorf("missing go-module-name stdout = %q, want empty", stdout)
	}
	if stderr != wantStderr {
		t.Errorf("missing go-module-name stderr = %q, want %q", stderr, wantStderr)
	}
}

func TestLiveRepresentativeFailuresIncludeHints(t *testing.T) {
	dafny, plugin := liveTranslationGateTools(t)
	cases := []struct {
		name           string
		fixture        string
		profileUpdates map[string]any
		extraArgs      func(corpus.MaterializedCase) []string
		wantOut        string
	}{
		{
			name:           "weaker_ensures",
			fixture:        "weaker_ensures",
			profileUpdates: map[string]any{"profiles": []string{"lock-canonicalization"}},
			extraArgs: func(m corpus.MaterializedCase) []string {
				return []string{"-lock", m.Lock}
			},
			wantOut: "lock: runlifecycle_contracts.dfy: the canonical digest differs from the lock: a contract change needs a contract amendment; hint: run provright digest with the pinned -plugin and -dafny, review the contract change, and update the lock file\n",
		},
		{
			name:           "witness_missing",
			fixture:        "witness_missing",
			profileUpdates: map[string]any{"profiles": []string{"core-soundness"}},
			extraArgs: func(m corpus.MaterializedCase) []string {
				return []string{"-approved", m.Approved}
			},
			wantOut: "witness: runlifecycle_contracts.dfy:10: the abstract module declares no lemma StepWitness; hint: declare <Method>Pre and <Method>Witness in the abstract module and call <Method>Pre with all method inputs in order in the requires clause\n" +
				"witness-proof: runlifecycle_contracts.dfy: RunLifecycleContracts.StepWitness: no row, want Passed; hint: give the witness lemma a proved body so its verification row is Passed\n",
		},
		{
			name:    "generated_stale",
			fixture: "generated_stale",
			profileUpdates: map[string]any{
				"profiles":       []string{"codegen-go"},
				"go_module_name": liveFixtureModule,
			},
			extraArgs: func(corpus.MaterializedCase) []string {
				return []string{"-go-module-name", liveFixtureModule}
			},
			wantOut: "generated: RunLifecycleImpl/RunLifecycleImpl.go: the committed file differs from a fresh translation; hint: regenerate the committed Go tree with the pinned Dafny translation and remove stray or non-regular files\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			materialized := materializeCaseForGate(t, tc.fixture)
			profile := writeProfileFile(t, tc.profileUpdates)
			code, stdout, stderr := runGate(checkArgs(profile, dafny, plugin,
				materialized.DafnyDir, tc.extraArgs(materialized)...))
			if code != 1 {
				t.Fatalf("%s exit = %d, want 1; stdout=%q stderr=%q", tc.name, code, stdout, stderr)
			}
			if stdout != tc.wantOut {
				t.Errorf("%s stdout = %q, want %q", tc.name, stdout, tc.wantOut)
			}
			if stderr != onboardingRuleSummary {
				t.Errorf("%s stderr = %q, want %q", tc.name, stderr, onboardingRuleSummary)
			}
		})
	}
}

func TestProfileHintSuffixHasNoMachinePaths(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		profile  string
		wantHint string
	}{
		{
			name:     "missing_profile",
			profile:  filepath.Join(t.TempDir(), "missing-profile.json"),
			wantHint: profileReadHint,
		},
		{
			name:     "unknown_field",
			profile:  writeProfileFile(t, map[string]any{"unknown_field": true}),
			wantHint: profileDecodeHint,
		},
	}
	forbiddenLiterals := []string{
		"\n", "\r", "\t",
		"/home/", "/Users/", `C:\`, "/tmp/", "file://", "BEGIN PRIVATE KEY",
	}
	forbiddenFolded := []string{"password", "secret", "token="}
	internalIdentifiers := []*regexp.Regexp{
		regexp.MustCompile(`(?i)phase\s*-?\s*\d{3}`),
		regexp.MustCompile(`(?i)GAP-\d{3}`),
		regexp.MustCompile(`(?i)AC-\d{3}`),
		regexp.MustCompile(`(?i)DG-OD-\d+`),
	}
	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runGate([]string{
				"check", "-profile", tc.profile, "-plugin", "p.dll", "-dafny", "dafny", dir,
			})
			if code != 2 || stdout != "" {
				t.Fatalf("%s = exit %d stdout=%q stderr=%q, want exit 2 and empty stdout",
					tc.name, code, stdout, stderr)
			}
			idx := strings.LastIndex(stderr, "; hint: ")
			if idx < 0 {
				t.Fatalf("%s stderr = %q has no %q suffix", tc.name, stderr, "; hint: ")
			}
			suffix := stderr[idx+len("; hint: "):]
			if !strings.HasSuffix(suffix, "\n") {
				t.Fatalf("%s hint suffix = %q does not end in a newline", tc.name, suffix)
			}
			suffix = strings.TrimSuffix(suffix, "\n")
			if suffix != tc.wantHint {
				t.Errorf("%s hint suffix = %q, want %q", tc.name, suffix, tc.wantHint)
			}
			for _, marker := range forbiddenLiterals {
				if strings.Contains(suffix, marker) {
					t.Errorf("%s hint suffix %q contains forbidden marker %q", tc.name, suffix, marker)
				}
			}
			lower := strings.ToLower(suffix)
			for _, marker := range forbiddenFolded {
				if strings.Contains(lower, marker) {
					t.Errorf("%s hint suffix %q contains forbidden marker %q", tc.name, suffix, marker)
				}
			}
			for _, pattern := range internalIdentifiers {
				if match := pattern.FindString(suffix); match != "" {
					t.Errorf("%s hint suffix %q contains internal identifier %q", tc.name, suffix, match)
				}
			}
			for i := 0; i < len(suffix); i++ {
				if b := suffix[i]; b < 0x20 || b > 0x7e {
					t.Errorf("%s hint suffix %q has non-printable-ASCII byte 0x%02x at offset %d",
						tc.name, suffix, b, i)
				}
			}
		})
	}
}
