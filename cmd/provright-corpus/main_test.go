package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type caseSpec struct {
	id           string
	profiles     []string
	expected     string
	checks       []string
	requiresLive bool
	attackClass  string
	tree         map[string]string
}

func writeMinimalCorpus(t *testing.T, specs []caseSpec) string {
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
	baseLock := map[string]string{
		"runlifecycle.dfy":           strings.Repeat("a", 64),
		"runlifecycle_contracts.dfy": strings.Repeat("b", 64),
	}
	lockData, err := json.MarshalIndent(baseLock, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "base", "runlifecycle", "lock.json"), append(lockData, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "cases"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, spec := range specs {
		caseDir := filepath.Join(root, "cases", spec.id)
		if err := os.MkdirAll(caseDir, 0o755); err != nil {
			t.Fatal(err)
		}
		profiles := spec.profiles
		if len(profiles) == 0 {
			profiles = []string{"core-soundness"}
		}
		checks := spec.checks
		if checks == nil {
			checks = []string{}
		}
		attackClass := spec.attackClass
		if attackClass == "" {
			attackClass = "test_attack"
		}
		manifest := map[string]any{
			"schema_version":  1,
			"id":              spec.id,
			"description":     "Minimal runner test case " + spec.id,
			"base":            "runlifecycle",
			"profiles":        profiles,
			"expected":        spec.expected,
			"expected_checks": checks,
			"attack_class":    attackClass,
			"requires_live":   spec.requiresLive,
		}
		manifestData, err := json.MarshalIndent(manifest, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(caseDir, "case.json"), append(manifestData, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(caseDir, "lock.json"), append(lockData, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		for rel, body := range spec.tree {
			target := filepath.Join(caseDir, "tree", rel)
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(target, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	migration := "# Migration\n\n| Old ID | New ID | Original want | Expected | ExpectedChecks | Profiles | AttackClass | LockSource | Notes |\n| --- | --- | --- | --- | --- | --- | --- | --- | --- |\n"
	if err := os.WriteFile(filepath.Join(root, "MIGRATION.md"), []byte(migration), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func writeGateScript(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "mock-gate.sh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func runRunner(args []string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = Run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func decodeSummary(t *testing.T, output string) Summary {
	t.Helper()
	var summary Summary
	if err := json.Unmarshal([]byte(output), &summary); err != nil {
		t.Fatalf("decode JSON summary %q: %v", output, err)
	}
	return summary
}

func resultIDs(summary Summary) []string {
	ids := make([]string, len(summary.Results))
	for i, result := range summary.Results {
		ids[i] = result.ID
	}
	return ids
}

func TestRunnerAgainstMockAllowAndRejectGates(t *testing.T) {
	corpusRoot := writeMinimalCorpus(t, []caseSpec{
		{id: "allow_case", profiles: []string{"core-soundness"}, expected: "allow", attackClass: "allow_attack", tree: map[string]string{"verdict": "allow"}},
		{id: "reject_case", profiles: []string{"core-soundness"}, expected: "reject", checks: []string{"structure"}, attackClass: "reject_attack", tree: map[string]string{"verdict": "reject"}},
	})
	allowGate := writeGateScript(t, "exit 0")
	rejectGate := writeGateScript(t, "exit 5")
	selectiveGate := writeGateScript(t, `if [ "$(cat verdict 2>/dev/null)" = "reject" ]; then exit 7; fi
exit 0`)

	code, stdout, stderr := runRunner([]string{"--corpus", corpusRoot, "--gate-cmd", allowGate, "--json"})
	if code != 1 {
		t.Fatalf("always-allow gate exit = %d, want 1; stderr=%s", code, stderr)
	}
	summary := decodeSummary(t, stdout)
	if summary.Total != 2 || summary.Passed != 1 || summary.Failed != 1 {
		t.Fatalf("always-allow summary = %+v", summary)
	}
	if summary.Results[0].ID != "allow_case" || !summary.Results[0].Passed || summary.Results[1].ID != "reject_case" || summary.Results[1].Passed {
		t.Fatalf("always-allow results = %+v", summary.Results)
	}
	if summary.Results[1].ObservedExit != 0 || summary.Results[1].Error != nil {
		t.Fatalf("always-allow reject result = %+v", summary.Results[1])
	}

	// Human output reports mismatch fields only.
	code, stdout, stderr = runRunner([]string{"--corpus", corpusRoot, "--gate-cmd", allowGate})
	if code != 1 || stderr != "" {
		t.Fatalf("human mismatch run = %d, stderr=%q", code, stderr)
	}
	line := strings.TrimSpace(stdout)
	for _, want := range []string{"reject_case", "profiles=core-soundness", "attack_class=reject_attack", "expected=reject", "observed_exit=0"} {
		if !strings.Contains(line, want) {
			t.Fatalf("mismatch line %q lacks %q", line, want)
		}
	}
	if strings.Contains(line, "allow_case") || strings.Count(line, "\n") != 0 {
		t.Fatalf("human output prints only mismatch lines, got %q", stdout)
	}

	code, stdout, stderr = runRunner([]string{"--corpus", corpusRoot, "--gate-cmd", rejectGate, "--json"})
	if code != 1 {
		t.Fatalf("always-reject gate exit = %d, want 1; stderr=%s", code, stderr)
	}
	summary = decodeSummary(t, stdout)
	if summary.Results[0].ID != "allow_case" || summary.Results[0].Passed || summary.Results[0].ObservedExit != 5 {
		t.Fatalf("always-reject allow result = %+v", summary.Results[0])
	}
	if summary.Results[1].ID != "reject_case" || !summary.Results[1].Passed || summary.Results[1].ObservedExit != 5 {
		t.Fatalf("always-reject reject result = %+v", summary.Results[1])
	}

	code, stdout, stderr = runRunner([]string{"--corpus", corpusRoot, "--gate-cmd", selectiveGate, "--json"})
	if code != 0 {
		t.Fatalf("selective gate exit = %d, want 0; stdout=%s stderr=%s", code, stdout, stderr)
	}
	summary = decodeSummary(t, stdout)
	if summary.Total != 2 || summary.Passed != 2 || summary.Failed != 0 {
		t.Fatalf("selective summary = %+v", summary)
	}
	code, stdout, stderr = runRunner([]string{"--corpus", corpusRoot, "--gate-cmd", selectiveGate})
	if code != 0 || stdout != "" || stderr != "" {
		t.Fatalf("selective human run = %d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestRunnerProfileFiltering(t *testing.T) {
	corpusRoot := writeMinimalCorpus(t, []caseSpec{
		{id: "c_codegen", profiles: []string{"codegen-go"}, expected: "allow"},
		{id: "c_core_subset", profiles: []string{"core-soundness", "subset-pure"}, expected: "allow"},
		{id: "c_core", profiles: []string{"core-soundness"}, expected: "allow"},
	})
	gate := writeGateScript(t, "exit 0")
	tests := []struct {
		name     string
		profiles string
		wantIDs  []string
	}{
		{name: "core_only", profiles: "core-soundness", wantIDs: []string{"c_core"}},
		{name: "core_and_subset", profiles: "core-soundness,subset-pure", wantIDs: []string{"c_core", "c_core_subset"}},
		{name: "codegen_only", profiles: "codegen-go", wantIDs: []string{"c_codegen"}},
		{name: "default_all", profiles: "", wantIDs: []string{"c_codegen", "c_core", "c_core_subset"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			args := []string{"--corpus", corpusRoot, "--gate-cmd", gate, "--json"}
			if tc.profiles != "" {
				args = append(args, "--profiles", tc.profiles)
			}
			code, stdout, stderr := runRunner(args)
			if code != 0 {
				t.Fatalf("exit = %d, want 0; stdout=%s stderr=%s", code, stdout, stderr)
			}
			summary := decodeSummary(t, stdout)
			ids := resultIDs(summary)
			slices.Sort(ids)
			if !slices.Equal(ids, tc.wantIDs) {
				t.Fatalf("result IDs = %v, want %v", ids, tc.wantIDs)
			}
		})
	}
}

func TestRunnerArgTemplateSubstitutionAndRejection(t *testing.T) {
	corpusRoot := writeMinimalCorpus(t, []caseSpec{
		{id: "allow_case", profiles: []string{"core-soundness"}, expected: "allow"},
	})
	argsFile := filepath.Join(t.TempDir(), "argv.txt")
	marker := filepath.Join(t.TempDir(), "shell-marker")
	gate := writeGateScript(t, "printf '%s\\n' \"$@\" > '"+argsFile+"'")
	spaceRoot := filepath.Join(t.TempDir(), "space dir")
	if err := os.MkdirAll(spaceRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", spaceRoot)
	code, stdout, stderr := runRunner([]string{
		"--corpus", corpusRoot,
		"--gate-cmd", gate,
		"--gate-arg", "first literal",
		"--gate-arg", "{dafny_dir}",
		"--gate-arg", "a b",
		"--gate-arg", "{lock}",
		"--gate-arg", "{approved}",
		"--gate-arg", "{component}",
		"--gate-arg", "; touch " + marker,
		"--gate-arg", "$HOME",
	})
	if code != 0 {
		t.Fatalf("run exit = %d, want 0; stdout=%s stderr=%s", code, stdout, stderr)
	}
	data, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(lines) != 8 {
		t.Fatalf("gate received %d argv elements, want 8: %q", len(lines), lines)
	}
	if lines[0] != "first literal" || lines[2] != "a b" || lines[5] != "runlifecycle" ||
		lines[6] != "; touch "+marker || lines[7] != "$HOME" {
		t.Fatalf("unexpected argv lines: %q", lines)
	}
	if !filepath.IsAbs(lines[1]) || !strings.Contains(lines[1], "space dir") || !strings.HasSuffix(filepath.ToSlash(lines[1]), "/runlifecycle/dafny") {
		t.Fatalf("dafny_dir substitution = %q", lines[1])
	}
	if !filepath.IsAbs(lines[3]) || !strings.HasSuffix(filepath.ToSlash(lines[3]), "/runlifecycle.lock.json") {
		t.Fatalf("lock substitution = %q", lines[3])
	}
	if !filepath.IsAbs(lines[4]) || !strings.HasSuffix(filepath.ToSlash(lines[4]), "/runlifecycle.approved.json") {
		t.Fatalf("approved substitution = %q", lines[4])
	}
	if _, err := os.Stat(marker); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("literal gate argument was shell-interpreted: %v", err)
	}

	// Unknown placeholders are rejected before any gate process runs.
	unknownMarker := filepath.Join(t.TempDir(), "unknown-marker")
	unknownGate := writeGateScript(t, "touch '"+unknownMarker+"'")
	code, _, stderr = runRunner([]string{"--corpus", corpusRoot, "--gate-cmd", unknownGate, "--gate-arg", "{not_a_placeholder}"})
	if code != 2 || !strings.Contains(stderr, "unknown placeholder") {
		t.Fatalf("unknown placeholder run = exit %d stderr %q", code, stderr)
	}
	if _, err := os.Stat(unknownMarker); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("unknown placeholder started gate: %v", err)
	}
}

func TestRunnerParallelMockGates(t *testing.T) {
	specs := make([]caseSpec, 0, 12)
	for i := 0; i < 12; i++ {
		expected := "allow"
		checks := []string{}
		verdict := "allow"
		if i%2 == 1 {
			expected = "reject"
			checks = []string{"structure"}
			verdict = "reject"
		}
		specs = append(specs, caseSpec{
			id:          fmt.Sprintf("case_%02d", i),
			profiles:    []string{"core-soundness"},
			expected:    expected,
			checks:      checks,
			attackClass: "parallel_attack",
			tree:        map[string]string{"verdict": verdict},
		})
	}
	corpusRoot := writeMinimalCorpus(t, specs)
	gate := writeGateScript(t, `sleep 0.05
if [ "$(cat verdict 2>/dev/null)" = "reject" ]; then exit 7; fi
exit 0`)
	code, stdout, stderr := runRunner([]string{"--corpus", corpusRoot, "--gate-cmd", gate, "--json", "--parallel", "4"})
	if code != 0 || stderr != "" {
		t.Fatalf("parallel run = exit %d stderr=%q stdout=%s", code, stderr, stdout)
	}
	summary := decodeSummary(t, stdout)
	if summary.Total != len(specs) || summary.Passed != len(specs) || summary.Failed != 0 {
		t.Fatalf("parallel summary = total %d passed %d failed %d", summary.Total, summary.Passed, summary.Failed)
	}
	if !slices.IsSortedFunc(summary.Results, func(a, b Result) int {
		return strings.Compare(a.ID, b.ID)
	}) {
		t.Fatalf("parallel results are not sorted by ID: %v", resultIDs(summary))
	}
	for i, result := range summary.Results {
		if result.ID != specs[i].id || !result.Passed || result.Error != nil {
			t.Fatalf("parallel result %d = %+v, want id %s passed", i, result, specs[i].id)
		}
	}
}

func TestRunnerCleanupAndExitOnFailure(t *testing.T) {
	corpusRoot := writeMinimalCorpus(t, []caseSpec{
		{id: "allow_case", profiles: []string{"core-soundness"}, expected: "allow"},
	})
	runWithScratch := func(t *testing.T, args ...string) (int, string, string, []os.DirEntry) {
		t.Helper()
		scratch := t.TempDir()
		t.Setenv("TMPDIR", scratch)
		code, stdout, stderr := runRunner(append([]string{"--corpus", corpusRoot}, args...))
		entries, err := os.ReadDir(scratch)
		if err != nil {
			t.Fatal(err)
		}
		return code, stdout, stderr, entries
	}
	matchGate := writeGateScript(t, "exit 0")
	code, _, stderr, leftovers := runWithScratch(t, "--gate-cmd", matchGate, "--json")
	if code != 0 || len(leftovers) != 0 {
		t.Fatalf("matching gate = exit %d leftovers=%v stderr=%q", code, leftovers, stderr)
	}
	mismatchGate := writeGateScript(t, "exit 1")
	code, _, _, leftovers = runWithScratch(t, "--gate-cmd", mismatchGate, "--json")
	if code != 1 || len(leftovers) != 0 {
		t.Fatalf("mismatching gate = exit %d leftovers=%v", code, leftovers)
	}
	missingGate := filepath.Join(t.TempDir(), "missing-gate")
	code, stdout, _, leftovers := runWithScratch(t, "--gate-cmd", missingGate, "--json")
	if code != 1 || len(leftovers) != 0 {
		t.Fatalf("start failure = exit %d leftovers=%v", code, leftovers)
	}
	summary := decodeSummary(t, stdout)
	if len(summary.Results) != 1 || summary.Results[0].ObservedExit != -1 || summary.Results[0].Passed || summary.Results[0].Error == nil {
		t.Fatalf("start failure result = %+v", summary.Results)
	}
	signalGate := writeGateScript(t, "kill -TERM $$")
	code, stdout, _, leftovers = runWithScratch(t, "--gate-cmd", signalGate, "--json")
	if code != 1 || len(leftovers) != 0 {
		t.Fatalf("signal failure = exit %d leftovers=%v", code, leftovers)
	}
	summary = decodeSummary(t, stdout)
	if len(summary.Results) != 1 || summary.Results[0].ObservedExit != -1 || summary.Results[0].Passed || summary.Results[0].Error == nil {
		t.Fatalf("signal failure result = %+v", summary.Results)
	}
}

func TestRunnerJSONSummarySchema(t *testing.T) {
	corpusRoot := writeMinimalCorpus(t, []caseSpec{
		{id: "z_allow", profiles: []string{"core-soundness"}, expected: "allow", attackClass: "allow_attack"},
		{id: "a_reject", profiles: []string{"core-soundness", "subset-pure"}, expected: "reject", checks: []string{"structure"}, attackClass: "reject_attack"},
	})
	gate := writeGateScript(t, "exit 0")
	code, stdout, stderr := runRunner([]string{"--corpus", corpusRoot, "--gate-cmd", gate, "--json"})
	if code != 1 {
		t.Fatalf("exit = %d, want 1; stderr=%q", code, stderr)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(stdout), &raw); err != nil {
		t.Fatalf("summary JSON = %q: %v", stdout, err)
	}
	if len(raw) != 4 {
		t.Fatalf("summary has %d top-level fields, want 4: %q", len(raw), stdout)
	}
	for _, key := range []string{"total", "passed", "failed", "results"} {
		if _, ok := raw[key]; !ok {
			t.Fatalf("summary lacks %q: %q", key, stdout)
		}
	}
	var results []map[string]json.RawMessage
	if err := json.Unmarshal(raw["results"], &results); err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("results = %d, want 2", len(results))
	}
	ordered := decodeSummary(t, stdout)
	if ordered.Total != 2 || ordered.Passed != 1 || ordered.Failed != 1 {
		t.Fatalf("summary counts = %+v", ordered)
	}
	if ordered.Results[0].ID != "a_reject" || ordered.Results[1].ID != "z_allow" {
		t.Fatalf("results not sorted by ID: %v", resultIDs(ordered))
	}
	for _, result := range results {
		if len(result) != 7 {
			t.Fatalf("result has %d fields, want 7: %v", len(result), result)
		}
		for _, key := range []string{"id", "profiles", "attack_class", "expected", "observed_exit", "passed", "error"} {
			if _, ok := result[key]; !ok {
				t.Fatalf("result lacks %q: %v", key, result)
			}
		}
	}
	if string(results[0]["error"]) != "null" || string(results[1]["error"]) != "null" {
		t.Fatalf("verdict mismatch error must be null: %s / %s", results[0]["error"], results[1]["error"])
	}
	if string(results[0]["profiles"]) != `["core-soundness","subset-pure"]` {
		t.Fatalf("profiles JSON = %s", results[0]["profiles"])
	}
	code, stdout, stderr = runRunner([]string{"--corpus", corpusRoot, "--gate-cmd", writeGateScript(t, "exit 0"), "--json"})
	if code != 1 {
		t.Fatalf("repeat exit = %d, stderr=%q", code, stderr)
	}
	if decodeSummary(t, stdout).Total != 2 {
		t.Fatalf("repeat summary invalid: %s", stdout)
	}

	usageErrors := [][]string{
		{"--corpus", corpusRoot, "--gate-cmd", gate, "--profiles", "unknown"},
		{"--corpus", corpusRoot, "--gate-cmd", gate, "--profiles", "core-soundness,core-soundness"},
		{"--corpus", corpusRoot, "--gate-cmd", gate, "--profiles", ""},
		{"--corpus", corpusRoot, "--gate-cmd", gate, "--parallel", "0"},
		{"--corpus", corpusRoot},
		{"--corpus", filepath.Join(t.TempDir(), "missing-corpus"), "--gate-cmd", gate},
		{"--corpus", corpusRoot, "--gate-cmd", gate, "extra-positional"},
	}
	for _, args := range usageErrors {
		code, _, stderr := runRunner(args)
		if code != 2 || stderr == "" {
			t.Errorf("args %v: exit=%d stderr=%q, want usage exit 2", args, code, stderr)
		}
	}
}

func TestRunnerSkipLiveSkipsRequiresLiveCases(t *testing.T) {
	corpusRoot := writeMinimalCorpus(t, []caseSpec{
		{id: "allow_case", profiles: []string{"core-soundness"}, expected: "allow", tree: map[string]string{"verdict": "allow"}},
		{id: "live_reject", profiles: []string{"core-soundness"}, expected: "reject", checks: []string{"verify"}, requiresLive: true, tree: map[string]string{"verdict": "reject"}},
		{id: "nonlive_reject", profiles: []string{"core-soundness"}, expected: "reject", checks: []string{"structure"}, requiresLive: false, tree: map[string]string{"verdict": "reject"}},
	})
	gate := writeGateScript(t, `if [ "$(cat verdict 2>/dev/null)" = "reject" ]; then exit 7; fi
exit 0`)
	code, stdout, stderr := runRunner([]string{"--corpus", corpusRoot, "--gate-cmd", gate, "--json"})
	if code != 0 {
		t.Fatalf("without skip-live exit = %d, stderr=%q stdout=%s", code, stderr, stdout)
	}
	summary := decodeSummary(t, stdout)
	if summary.Total != 3 || summary.Passed != 3 || !slices.Equal(resultIDs(summary), []string{"allow_case", "live_reject", "nonlive_reject"}) {
		t.Fatalf("without skip-live summary = %+v", summary)
	}
	code, stdout, stderr = runRunner([]string{"--corpus", corpusRoot, "--gate-cmd", gate, "--json", "--skip-live"})
	if code != 0 {
		t.Fatalf("with skip-live exit = %d, stderr=%q", code, stderr)
	}
	summary = decodeSummary(t, stdout)
	if summary.Total != 2 || summary.Passed != 2 || !slices.Equal(resultIDs(summary), []string{"allow_case", "nonlive_reject"}) {
		t.Fatalf("with skip-live summary = %+v", summary)
	}
}

func repoRootForRunner(t *testing.T) string {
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

func TestRunnerLiveAgainstReferenceGate(t *testing.T) {
	dafnyPath := os.Getenv("PROVRIGHT_DAFNY")
	pluginPath := os.Getenv("PROVRIGHT_PLUGIN")
	if dafnyPath == "" || pluginPath == "" {
		t.Skip("set PROVRIGHT_DAFNY and PROVRIGHT_PLUGIN to run the live reference-gate runner test")
	}
	root := repoRootForRunner(t)
	bin := filepath.Join(t.TempDir(), "provright")
	build := exec.Command("go", "build", "-o", bin, "./cmd/provright")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build provright: %v\n%s", err, out)
	}
	profilePath := filepath.Join(t.TempDir(), "profile.json")
	profile := map[string]any{
		"schema_version":           1,
		"dafny_version":            "4.11.0",
		"profiles":                 []string{"core-soundness", "lock-canonicalization", "subset-pure", "codegen-go"},
		"warn_contradictory":       true,
		"resource_limit":           2000000,
		"target_backend":           "go",
		"model_suffix":             "Model",
		"contracts_suffix":         "Contracts",
		"impl_suffix":              "Impl",
		"require_contracted_impl":  true,
		"require_function_witness": true,
	}
	profileData, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(profilePath, profileData, 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{
		"--corpus", filepath.Join(root, "corpus"),
		"--profiles", "core-soundness,lock-canonicalization,subset-pure,codegen-go",
		"--gate-cmd", bin,
		"--gate-arg", "check",
		"--gate-arg", "-profile", "--gate-arg", profilePath,
		"--gate-arg", "-plugin", "--gate-arg", pluginPath,
		"--gate-arg", "-dafny", "--gate-arg", dafnyPath,
		"--gate-arg", "-lock", "--gate-arg", "{lock}",
		"--gate-arg", "-approved", "--gate-arg", "{approved}",
		"--gate-arg", "-go-module-name", "--gate-arg", "example.com/formal/internal/verified/runlifecycle",
		"--gate-arg", "{dafny_dir}",
		"--parallel", "4",
		"--json",
	}
	code, stdout, stderr := runRunner(args)
	if code != 0 {
		t.Fatalf("live runner exit = %d; stderr=%q stdout=%s", code, stderr, stdout)
	}
	summary := decodeSummary(t, stdout)
	if summary.Total != 119 || summary.Passed != 119 || summary.Failed != 0 {
		t.Fatalf("live runner summary = total %d passed %d failed %d", summary.Total, summary.Passed, summary.Failed)
	}
	for _, result := range summary.Results {
		if !result.Passed || result.Error != nil {
			t.Fatalf("live result failed: %+v", result)
		}
	}
}
