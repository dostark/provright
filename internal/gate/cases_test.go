package gate

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dostark/dafnygate/internal/corpus"
)

// Fixture names.
const (
	componentName = "runlifecycle"
	caseFile      = "case.json"
	approvedFile  = "approved.json"
	auditFile     = "audit.txt"
	verifyFile    = "verify.csv"
	factsFile     = "facts.json"
	treeDir       = "tree"
	lockFile      = "lock.json"
	noFacts       = "null"
	fixtureModule = "example.com/formal/internal/verified/runlifecycle"
	csvHeader     = "TestResult.DisplayName,TestResult.Outcome"
	envDafny      = "DAFNYGATE_DAFNY"
	envPlugin     = "DAFNYGATE_PLUGIN"
	envUpdate     = "DAFNYGATE_UPDATE"
	corpusDirName = "corpus"
	recordingDir  = "recordings/dafny-4.11.0"
)

// Fixture limits.
const liveSlots = 4

var migratedCaseIDs = []string{
	"abstract_impl",
	"allow_at_attribute",
	"allow_body_forms",
	"allow_lambda_reads",
	"allowed_forms",
	"approval_unused",
	"array_bv_identifiers",
	"assume_in_witness",
	"attributed_class_audit",
	"attributed_class_module_witness",
	"attributed_class_witness",
	"attributes_valid",
	"audit_duplicate",
	"audit_leading_special_name",
	"audit_nonascii_boundary",
	"axiom_in_helper_approved",
	"axiom_in_helper_unapproved",
	"bare_assume",
	"by_method",
	"char_quote",
	"class_audit_in_module",
	"class_bodyless_lemma",
	"class_method_with_witness",
	"clean",
	"clean_refining",
	"comment_layout_change",
	"complex_type_arg_body_brace",
	"const_no_value",
	"contract_refines_helper",
	"contracts_import",
	"contracts_include_helper",
	"contracts_mode_stray_go",
	"datatype_const_bodyless",
	"datatype_const_value",
	"datatype_member_bodyless",
	"default_attributed_class",
	"default_import",
	"default_module_classes",
	"expect_in_comment_string",
	"expect_stmt",
	"export_sets",
	"extern_spaced",
	"extra_const",
	"extra_file",
	"extra_method",
	"extra_top_level_go",
	"files_renamed_modules",
	"files_same_file",
	"files_wrong_model_file",
	"generated_stale",
	"generic_constraint_mismatch",
	"generic_equality_valid",
	"generic_shadow",
	"generic_type_body_brace",
	"impl_bodyless_ghost_function",
	"include_outside",
	"include_unicode_escape",
	"iterator_abstract_bodyless",
	"keywords_as_names",
	"leading_question_identifier",
	"leading_quote_identifier",
	"main_attr",
	"main_method",
	"match_brace_clause",
	"match_clause_body_escape",
	"model_bodyless_ghost_function",
	"model_import",
	"model_include",
	"modifiers_valid",
	"module_attribute",
	"multiset_update",
	"nested_class_witness",
	"nested_contract_method",
	"nested_module_bodyless_lemma",
	"newtype_witness",
	"nonmember_braces",
	"number_merge_hidden_by",
	"number_merge_hidden_import",
	"number_merge_hidden_lemma",
	"number_merge_hidden_main",
	"number_merge_import_plain",
	"opaque_type",
	"parenthesized_pre",
	"partial_function",
	"pre_bodyless",
	"pre_false",
	"pre_function",
	"pre_param_subset_type",
	"precondition_true",
	"print_attr",
	"print_stmt",
	"qualified_type_pre",
	"requires_added_in_impl",
	"requires_not_pre",
	"rv_decreases_star_caught",
	"rv_generic_pre_valid",
	"rv_labeled_requires_valid",
	"rv_pre_uninhabited_param_escape",
	"rv_pre_wrong_arg_escape",
	"rv_unrefined_impl_committed_go",
	"string_literal_change",
	"structure_model_name",
	"subset_witness_display",
	"symlink",
	"trait_default_class_extends",
	"trait_method_without_witness",
	"type_member_block",
	"type_member_bodyless",
	"valid_ghost_function",
	"valid_include_comment",
	"verbatim_include",
	"verify_false_attr",
	"weaker_ensures",
	"while_loop_valid",
	"witness_bodyless",
	"witness_ensures_true",
	"witness_missing",
	"witness_with_param",
}

func corpusRootDir(t *testing.T) string {
	t.Helper()
	return filepath.Join(repoRoot(t), corpusDirName)
}

func recordingsDir(t *testing.T) string {
	t.Helper()
	return filepath.Join(repoRoot(t), "recordings", "dafny-4.11.0")
}

func baseDir(t *testing.T) string {
	t.Helper()
	return filepath.Join(corpusRootDir(t), "base", "runlifecycle", "dafny")
}

func baseComponentDir(t *testing.T) string {
	t.Helper()
	componentRoot := filepath.Join(t.TempDir(), componentName)
	dafnyDir := filepath.Join(componentRoot, dafnyFolder)
	copyTree(t, baseDir(t), dafnyDir)
	return dafnyDir
}

// liveOnly are the rules that need the Dafny binary and have no recording.
func liveOnly() []checkID {
	return []checkID{checkVersion, checkVerify, checkGenerated}
}

// liveTools returns the Dafny binary and the fact extractor plugin, or skips the test.
func liveTools(t *testing.T) (dafny, plugin string) {
	t.Helper()
	dafny, plugin = os.Getenv(envDafny), os.Getenv(envPlugin)
	if dafny == "" || plugin == "" {
		t.Skipf("set %s to the pinned Dafny binary and %s to the built plugin to run this test", envDafny, envPlugin)
	}
	return dafny, plugin
}

// liveOptions are the options of a live check of one folder.
func liveOptions(t *testing.T, dir string) options {
	t.Helper()
	dafny, plugin := liveTools(t)
	return options{
		dir: dir, dafny: dafny, plugin: plugin, goModuleName: fixtureModule, resourceLimit: defaultResourceLimit,
	}
}

// recordedFacts reads a facts recording. A recording of null means that Dafny stopped before the
// extractor ran.
func recordedFacts(t *testing.T, path string) *facts {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("no recording %s; run the live test with %s=1: %v", path, envUpdate, err)
	}
	if strings.TrimSpace(string(data)) == noFacts {
		return nil
	}
	f, err := parseFacts(data)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// factsRecording is the recorded form of facts: null when there are none.
func factsRecording(t *testing.T, f *facts) string {
	t.Helper()
	if f == nil {
		return noFacts + "\n"
	}
	data, err := encodeFacts(f)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func caseNames(t *testing.T, root string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, "cases"))
	if err != nil {
		t.Fatalf("read the cases: %v", err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names
}

// buildCase lays out one case as a component folder: the base dafny folder, the case's dafny
// files over it, its tree beside the dafny folder, and its symlink.
func buildCase(t *testing.T, root, name string) (string, corpus.CaseManifest, string) {
	t.Helper()
	caseDir := filepath.Join(root, "cases", name)
	data, err := os.ReadFile(filepath.Join(caseDir, caseFile))
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := corpus.DecodeCaseManifest(data)
	if err != nil {
		t.Fatal(err)
	}
	componentRoot := filepath.Join(t.TempDir(), componentName)
	dafnyDir := filepath.Join(componentRoot, dafnyFolder)
	copyTree(t, filepath.Join(root, "base", "runlifecycle", dafnyFolder), dafnyDir)
	copyTree(t, filepath.Join(caseDir, dafnyFolder), dafnyDir)
	copyTree(t, filepath.Join(caseDir, treeDir), componentRoot)
	if manifest.Symlink != nil {
		if err := os.Symlink(manifest.Symlink.Target, filepath.Join(dafnyDir, manifest.Symlink.Name)); err != nil {
			t.Skipf("this host cannot make a symlink: %v", err)
		}
	}
	approvedPath := filepath.Join(caseDir, approvedFile)
	if _, err := os.Stat(approvedPath); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
		approvedPath = ""
	}
	return dafnyDir, manifest, approvedPath
}

// copyTree copies the regular files under from into to. A missing from copies nothing.
func copyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), dirPerm)
		}
		if !entry.Type().IsRegular() {
			return errors.New("fixture tree contains a non-regular entry")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(to, rel)), dirPerm); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, rel), data, filePerm)
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("copy %s: %v", from, err)
	}
}

func caseApprovals(t *testing.T, approvedPath string) (string, []approval) {
	t.Helper()
	if approvedPath == "" {
		return "", nil
	}
	approvals, err := readApprovals(approvedPath)
	if err != nil {
		t.Fatal(err)
	}
	return approvedPath, approvals
}

func readCaseLock(t *testing.T, path string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var lock map[string]string
	if err := json.Unmarshal(data, &lock); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return lock
}

// checkIDs returns the sorted set of rules that the problems break.
// (declared in test_helpers_test.go)

func wantIDs(want, drop []checkID) []checkID {
	var ids []checkID
	for _, id := range want {
		if !slices.Contains(drop, id) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

func manifestChecks(ids []corpus.CheckID) []checkID {
	out := make([]checkID, len(ids))
	for i, id := range ids {
		out[i] = checkID(id)
	}
	return out
}

func readRecording(t *testing.T, recordings, name, file string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(recordings, name, file))
	if err != nil {
		t.Fatalf("no recording %s; run the live test with %s=1: %v", file, envUpdate, err)
	}
	return string(data)
}

// TestCorpusOfflineRecordings runs every rule except the live ones on each corpus case, from the
// recorded facts, and checks the recorded Dafny reports with the approved list.
func TestCorpusOfflineRecordings(t *testing.T) {
	t.Parallel()
	root, recordings := corpusRootDir(t), recordingsDir(t)
	for _, name := range caseNames(t, root) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, manifest, approvedPath := buildCase(t, root, name)
			c, problems, err := loadComponent(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(problems) == 0 {
				problems = caseFacts(t, c, name, recordings)
			}
			if c.model != nil {
				_, approvals := caseApprovals(t, approvedPath)
				lock := readCaseLock(t, filepath.Join(root, "cases", name, lockFile))
				problems = append(problems, c.staticProblems(lock)...)
				csvReport, auditReport := readRecording(t, recordings, name, verifyFile), readRecording(t, recordings, name, auditFile)
				problems = append(problems, c.reportProblems(csvReport, auditReport, approvals)...)
			}
			got, want := checkIDs(problems), wantIDs(manifestChecks(manifest.ExpectedChecks), liveOnly())
			if !slices.Equal(got, want) {
				t.Fatalf("%s: rules %v, want %v; problems:\n%v", manifest.Description, got, want, problems)
			}
		})
	}
}

// caseFacts gives the component the recorded facts of a case and returns the problems that stop
// the check there.
func caseFacts(t *testing.T, c *component, name, recordings string) []problem {
	t.Helper()
	f := recordedFacts(t, filepath.Join(recordings, name, factsFile))
	if f == nil {
		return []problem{{checkStructure, "", 0, "dafny resolve stopped before the facts"}}
	}
	return c.useFacts(f)
}

// TestCorpusLiveDafny runs the pinned Dafny binary on each corpus case with contradictory-assumption
// warnings enabled. It checks every rule and that the recorded reports match the live ones; with
// DAFNYGATE_UPDATE=1 it rewrites the recordings instead.
func TestCorpusLiveDafny(t *testing.T) {
	t.Parallel()
	liveTools(t)
	update := os.Getenv(envUpdate) == "1"
	root, recordings := corpusRootDir(t), recordingsDir(t)
	base := baseComponentDir(t)
	baseOpts := liveOptions(t, base)
	baseOpts.warnContradictory = true
	baseOpts.lockPath = filepath.Join(root, "base", "runlifecycle", lockFile)
	baseResult, err := check(context.Background(), baseOpts)
	if err != nil || len(baseResult.problems) > 0 {
		t.Fatalf("the base component fails: %v %v", baseResult.problems, err)
	}
	compareFile(t, filepath.Join(recordings, "base", factsFile), factsRecording(t, baseResult.facts), update)
	slots := make(chan struct{}, liveSlots)
	for _, name := range caseNames(t, root) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			slots <- struct{}{}
			defer func() { <-slots }()
			runLiveCase(t, root, recordings, name, update)
		})
	}
}

// runLiveCase checks one fixture with the Dafny binary and compares or rewrites its recordings.
func runLiveCase(t *testing.T, root, recordings, name string, update bool) {
	t.Helper()
	dir, manifest, approvedPath := buildCase(t, root, name)
	opts := liveOptions(t, dir)
	opts.warnContradictory = true
	opts.approvedPath = approvedPath
	opts.lockPath = filepath.Join(root, "cases", name, lockFile)
	result, err := check(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	got, want := checkIDs(result.problems), wantIDs(manifestChecks(manifest.ExpectedChecks), nil)
	if !slices.Equal(got, want) {
		t.Fatalf("%s: rules %v, want %v; problems:\n%v", manifest.Description, got, want, result.problems)
	}
	if !folderStopped(result.problems) {
		compareFile(t, filepath.Join(recordings, name, factsFile), factsRecording(t, result.facts), update)
	}
	if result.audit == "" && result.csv == "" {
		return
	}
	compareFile(t, filepath.Join(recordings, name, verifyFile), reducedCSV(result.csv), update)
	compareFile(t, filepath.Join(recordings, name, auditFile), result.audit, update)
}

// folderStopped reports whether a folder problem stopped the check before Dafny ran.
func folderStopped(problems []problem) bool {
	for _, p := range problems {
		if p.check == checkFolder {
			return true
		}
	}
	return false
}

// compareFile compares a recording with its live form, or rewrites it when update is set.
func compareFile(t *testing.T, path, live string, update bool) {
	t.Helper()
	if update {
		if err := os.MkdirAll(filepath.Dir(path), dirPerm); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(live), filePerm); err != nil {
			t.Fatal(err)
		}
		return
	}
	recorded, err := os.ReadFile(path)
	if err != nil || string(recorded) != live {
		t.Fatalf("%s differs from the live output; rerun with %s=1: %v", path, envUpdate, err)
	}
}

// reducedCSV keeps the name and outcome columns of a verification report, sorted, so that a
// recording does not change with durations, resource counts or seeds.
func reducedCSV(report string) string {
	outcomes := csvOutcomes(report)
	rows := make([]string, 0, len(outcomes))
	for name, outcome := range outcomes {
		rows = append(rows, name+correctnessSuffix+","+outcome)
	}
	slices.Sort(rows)
	return strings.Join(append([]string{csvHeader}, rows...), "\n") + "\n"
}

// TestCorpusPreservesExistingRegressionFixtures asserts that all 118 original IDs, the key CE
// fixtures and negative controls, and the new 119th fixture remain present.
func TestCorpusPreservesExistingRegressionFixtures(t *testing.T) {
	t.Parallel()
	root := corpusRootDir(t)
	for _, id := range migratedCaseIDs {
		if info, err := os.Stat(filepath.Join(root, "cases", id)); err != nil || !info.IsDir() {
			t.Errorf("missing migrated fixture %q: %v", id, err)
		}
	}
	for _, id := range []string{
		"partial_function", "extra_method", "extra_const", "generic_equality_valid",
		"generic_constraint_mismatch", "qualified_type_pre", "generic_shadow",
		"pre_param_subset_type", "while_loop_valid", "model_contradictory_lemma",
	} {
		if info, err := os.Stat(filepath.Join(root, "cases", id)); err != nil || !info.IsDir() {
			t.Errorf("missing named regression fixture %q: %v", id, err)
		}
	}
}
