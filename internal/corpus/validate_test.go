package corpus

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dostark/provright/internal/profiles"
)

const corpusRoot = "../../corpus"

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

func TestValidateMigratedCorpus(t *testing.T) {
	t.Parallel()
	root := corpusRoot
	if err := ValidateCorpus(root); err != nil {
		t.Fatalf("ValidateCorpus() = %v", err)
	}
	rows, err := parseMigrationTable(root)
	if err != nil {
		t.Fatalf("parseMigrationTable() = %v", err)
	}
	if len(rows) != len(migratedCaseIDs) {
		t.Fatalf("migration rows = %d, want %d", len(rows), len(migratedCaseIDs))
	}
	oldIDs := make([]string, 0, len(rows))
	newIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.OldID != row.NewID {
			t.Errorf("row changes ID %q to %q", row.OldID, row.NewID)
		}
		oldIDs = append(oldIDs, row.OldID)
		newIDs = append(newIDs, row.NewID)
	}
	slices.Sort(oldIDs)
	slices.Sort(newIDs)
	wantIDs := slices.Clone(migratedCaseIDs)
	slices.Sort(wantIDs)
	if !slices.Equal(oldIDs, wantIDs) || !slices.Equal(newIDs, wantIDs) {
		t.Fatalf("migration IDs do not match the 118 existing cases")
	}

	seenProfiles := map[Profile]bool{}
	entries, err := os.ReadDir(filepath.Join(root, "cases"))
	if err != nil {
		t.Fatal(err)
	}
	dirs := map[string]bool{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dirs[entry.Name()] = true
		data, err := os.ReadFile(filepath.Join(root, "cases", entry.Name(), "case.json"))
		if err != nil {
			t.Fatal(err)
		}
		manifest, err := DecodeCaseManifest(data)
		if err != nil {
			t.Fatalf("%s: %v", entry.Name(), err)
		}
		for _, p := range manifest.Profiles {
			seenProfiles[p] = true
		}
	}
	for _, id := range migratedCaseIDs {
		if !dirs[id] {
			t.Fatalf("missing migrated case directory %q", id)
		}
	}
	if len(dirs) < len(migratedCaseIDs) {
		t.Fatalf("case directories = %d, want at least %d", len(dirs), len(migratedCaseIDs))
	}
	for _, p := range []Profile{ProfileCoreSoundness, ProfileLockCanonicalization, ProfileSubsetPure, ProfileCodegenGo} {
		if !seenProfiles[p] {
			t.Errorf("no corpus case selects profile %q", p)
		}
	}

	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		switch entry.Name() {
		case "facts.json", "verify.csv", "audit.txt":
			rel, _ := filepath.Rel(root, path)
			t.Errorf("stray recording under corpus: %s", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMigratedCorpusMappingTable(t *testing.T) {
	t.Parallel()
	root := corpusRoot
	rows, err := parseMigrationTable(root)
	if err != nil {
		t.Fatalf("parseMigrationTable() = %v", err)
	}
	if len(rows) != len(migratedCaseIDs) {
		t.Fatalf("migration rows = %d, want %d", len(rows), len(migratedCaseIDs))
	}
	for _, row := range rows {
		data, err := os.ReadFile(filepath.Join(root, "cases", row.NewID, "case.json"))
		if err != nil {
			t.Fatalf("%s: %v", row.NewID, err)
		}
		manifest, err := DecodeCaseManifest(data)
		if err != nil {
			t.Fatalf("%s: %v", row.NewID, err)
		}
		if manifest.Expected != row.Expected ||
			!slices.Equal(manifest.ExpectedChecks, row.ExpectedChecks) ||
			!slices.Equal(manifest.Profiles, row.Profiles) ||
			manifest.AttackClass != row.AttackClass {
			t.Errorf("%s manifest does not match MIGRATION.md row", row.NewID)
		}
		if row.LockSource != "base" && row.LockSource != "case" {
			t.Errorf("%s lock source = %q", row.NewID, row.LockSource)
		}
		for _, id := range manifest.ExpectedChecks {
			mapped, ok := profilesForCheck(id)
			if !ok {
				t.Errorf("%s expected check %q has no profile", row.NewID, id)
				continue
			}
			if !slices.Contains(manifest.Profiles, mapped) {
				t.Errorf("%s expected check %q maps to %q, absent from profiles %v", row.NewID, id, mapped, manifest.Profiles)
			}
		}
	}
}

func TestValidateCorpusRejectsStrayRecording(t *testing.T) {
	t.Parallel()
	root := copyCorpus(t)
	if err := os.WriteFile(filepath.Join(root, "cases", "clean", "facts.json"), []byte("{}"), filePermForTest); err != nil {
		t.Fatal(err)
	}
	if err := ValidateCorpus(root); err == nil {
		t.Fatal("ValidateCorpus accepts a stray facts.json")
	}
}

func TestValidateCorpusRejectsFolderIDMismatch(t *testing.T) {
	t.Parallel()
	root := copyCorpus(t)
	path := filepath.Join(root, "cases", "clean", "case.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	raw["id"] = "clean_mismatch"
	data, err = json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, filePermForTest); err != nil {
		t.Fatal(err)
	}
	if err := ValidateCorpus(root); err == nil {
		t.Fatal("ValidateCorpus accepts a folder and manifest ID mismatch")
	}
}

func TestValidateCorpusRejectsExpectedCheckProfileMismatch(t *testing.T) {
	t.Parallel()
	root := copyCorpus(t)
	path := filepath.Join(root, "cases", "partial_function", "case.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	raw["profiles"] = []string{"subset-pure"}
	data, err = json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, filePermForTest); err != nil {
		t.Fatal(err)
	}
	err = ValidateCorpus(root)
	if err == nil || !strings.Contains(err.Error(), "mapped profile") {
		t.Fatalf("ValidateCorpus() = %v, want a mapped-profile error", err)
	}
}

func TestValidateCorpusRejectsMalformedMigrationRow(t *testing.T) {
	t.Parallel()
	t.Run("traversal_old_id", func(t *testing.T) {
		t.Parallel()
		root := copyCorpus(t)
		rewriteMigrationCells(t, root, "clean", func(cells []string) {
			cells[0] = "../clean"
		})
		err := ValidateCorpus(root)
		if err == nil || !strings.Contains(err.Error(), "invalid old id") {
			t.Fatalf("ValidateCorpus() = %v, want invalid old id error", err)
		}
	})
	t.Run("traversal_new_id", func(t *testing.T) {
		t.Parallel()
		root := copyCorpus(t)
		rewriteMigrationCells(t, root, "clean", func(cells []string) {
			cells[1] = "../../clean"
		})
		err := ValidateCorpus(root)
		if err == nil || !strings.Contains(err.Error(), "invalid new id") {
			t.Fatalf("ValidateCorpus() = %v, want invalid new id error", err)
		}
	})
	t.Run("manifest_id_mismatch", func(t *testing.T) {
		t.Parallel()
		root := copyCorpus(t)
		path := filepath.Join(root, "cases", "clean", "case.json")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var raw map[string]any
		if err := json.Unmarshal(data, &raw); err != nil {
			t.Fatal(err)
		}
		raw["id"] = "clean_mismatch"
		data, err = json.Marshal(raw)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, filePermForTest); err != nil {
			t.Fatal(err)
		}
		_, err = parseMigrationTable(root)
		if err == nil || !strings.Contains(err.Error(), "manifest id") {
			t.Fatalf("parseMigrationTable() = %v, want manifest id error", err)
		}
	})
	t.Run("invalid_original_want", func(t *testing.T) {
		t.Parallel()
		root := copyCorpus(t)
		rewriteMigrationCells(t, root, "clean", func(cells []string) {
			cells[2] = "`[\"unknown\"]`"
		})
		err := ValidateCorpus(root)
		if err == nil || !strings.Contains(err.Error(), "original want") {
			t.Fatalf("ValidateCorpus() = %v, want invalid original want error", err)
		}
	})
	t.Run("extra_column", func(t *testing.T) {
		t.Parallel()
		root := copyCorpus(t)
		rewriteMigrationLine(t, root, "clean", func(line string) string {
			return strings.TrimSuffix(line, "|") + "| extra |"
		})
		err := ValidateCorpus(root)
		if err == nil || !strings.Contains(err.Error(), "columns") {
			t.Fatalf("ValidateCorpus() = %v, want column count error", err)
		}
	})
	t.Run("double_trailing_pipe", func(t *testing.T) {
		t.Parallel()
		root := copyCorpus(t)
		rewriteMigrationLine(t, root, "clean", func(line string) string {
			return line + "|"
		})
		err := ValidateCorpus(root)
		if err == nil || !strings.Contains(err.Error(), "columns") {
			t.Fatalf("ValidateCorpus() = %v, want column count error", err)
		}
	})
	t.Run("missing_column", func(t *testing.T) {
		t.Parallel()
		root := copyCorpus(t)
		rewriteMigrationLine(t, root, "clean", func(line string) string {
			trimmed := strings.TrimSpace(line)
			parts := strings.Split(trimmed[1:len(trimmed)-1], "|")
			parts = parts[:len(parts)-1]
			return "| " + strings.Join(parts, "|") + " |"
		})
		err := ValidateCorpus(root)
		if err == nil || !strings.Contains(err.Error(), "columns") {
			t.Fatalf("ValidateCorpus() = %v, want column count error", err)
		}
	})
	t.Run("missing_trailing_border", func(t *testing.T) {
		t.Parallel()
		root := copyCorpus(t)
		rewriteMigrationLine(t, root, "clean", func(line string) string {
			return strings.TrimSuffix(strings.TrimSpace(line), "|")
		})
		err := ValidateCorpus(root)
		if err == nil || !strings.Contains(err.Error(), "border") {
			t.Fatalf("ValidateCorpus() = %v, want border error", err)
		}
	})
	t.Run("missing_leading_border", func(t *testing.T) {
		t.Parallel()
		root := copyCorpus(t)
		rewriteMigrationLine(t, root, "clean", func(line string) string {
			return strings.TrimPrefix(strings.TrimSpace(line), "|")
		})
		err := ValidateCorpus(root)
		if err == nil || !strings.Contains(err.Error(), "border") {
			t.Fatalf("ValidateCorpus() = %v, want border error", err)
		}
	})
}

func migrationRowLine(t *testing.T, root, rowID string) (string, func(string)) {
	t.Helper()
	path := filepath.Join(root, corpusMigrationDoc)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(data), "\n")
	prefix := "| " + rowID + " | " + rowID + " |"
	index := -1
	for i, line := range lines {
		if strings.HasPrefix(line, prefix) {
			index = i
			break
		}
	}
	if index < 0 {
		t.Fatalf("%s row %q not found", corpusMigrationDoc, rowID)
	}
	write := func(updated string) {
		lines[index] = updated
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), filePermForTest); err != nil {
			t.Fatal(err)
		}
	}
	return lines[index], write
}

func rewriteMigrationLine(t *testing.T, root, rowID string, edit func(string) string) {
	t.Helper()
	line, write := migrationRowLine(t, root, rowID)
	write(edit(line))
}

func rewriteMigrationCells(t *testing.T, root, rowID string, edit func([]string)) {
	t.Helper()
	rewriteMigrationLine(t, root, rowID, func(line string) string {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "|") || !strings.HasSuffix(trimmed, "|") {
			t.Fatalf("%s row %q is not bordered", corpusMigrationDoc, rowID)
		}
		parts := strings.Split(trimmed[1:len(trimmed)-1], "|")
		if len(parts) != 9 {
			t.Fatalf("%s row %q has %d columns, want 9", corpusMigrationDoc, rowID, len(parts))
		}
		cells := make([]string, len(parts))
		for i, part := range parts {
			cells[i] = strings.TrimSpace(part)
		}
		edit(cells)
		return "| " + strings.Join(cells, " | ") + " |"
	})
}

func TestPerCaseLockFixtures(t *testing.T) {
	t.Parallel()
	root := corpusRoot
	rows, err := parseMigrationTable(root)
	if err != nil {
		t.Fatal(err)
	}
	lockSource := map[string]string{}
	for _, row := range rows {
		lockSource[row.NewID] = row.LockSource
	}
	baseLock := readLockFile(t, filepath.Join(root, "base", "runlifecycle", "lock.json"))
	baseModel, err := os.ReadFile(filepath.Join(root, "base", "runlifecycle", "dafny", "runlifecycle.dfy"))
	if err != nil {
		t.Fatal(err)
	}
	baseFactsLock := lockFromRecording(t, filepath.Join(root, "..", "recordings", "dafny-4.11.0", "base", "facts.json"))
	if !maps.Equal(baseFactsLock, baseLock) {
		t.Fatalf("base lock does not match base recording: lock=%v facts=%v", baseLock, baseFactsLock)
	}
	exactCopy := []string{"by_method", "newtype_witness", "type_member_bodyless", "valid_include_comment"}
	for _, row := range rows {
		caseLock := readLockFile(t, filepath.Join(root, "cases", row.NewID, "lock.json"))
		recording := filepath.Join(root, "..", "recordings", "dafny-4.11.0", row.NewID, "facts.json")
		caseTokens := lockFromRecording(t, recording)
		switch lockSource[row.NewID] {
		case "base":
			if !maps.Equal(caseLock, baseLock) {
				t.Errorf("%s base lock differs from base fixture", row.NewID)
			}
		case "case":
			if !maps.Equal(caseLock, caseTokens) {
				t.Errorf("%s lock differs from recorded canonical tokens: lock=%v tokens=%v", row.NewID, caseLock, caseTokens)
			}
		default:
			t.Errorf("%s unknown lock source %q", row.NewID, lockSource[row.NewID])
		}
	}
	weaker := lockFromRecording(t, filepath.Join(root, "..", "recordings", "dafny-4.11.0", "weaker_ensures", "facts.json"))
	if maps.Equal(weaker, baseLock) {
		t.Error("weaker_ensures canonical tokens unexpectedly match the base lock")
	}
	literal := lockFromRecording(t, filepath.Join(root, "..", "recordings", "dafny-4.11.0", "string_literal_change", "facts.json"))
	if maps.Equal(literal, baseLock) {
		t.Error("string_literal_change canonical tokens unexpectedly match the base lock")
	}
	layout := lockFromRecording(t, filepath.Join(root, "..", "recordings", "dafny-4.11.0", "comment_layout_change", "facts.json"))
	if !maps.Equal(layout, baseLock) {
		t.Error("comment_layout_change canonical tokens differ from the hardened base lock")
	}
	layoutSource, err := os.ReadFile(filepath.Join(root, "cases", "comment_layout_change", "dafny", "runlifecycle.dfy"))
	if err != nil {
		t.Fatal(err)
	}
	if string(layoutSource) == string(baseModel) {
		t.Error("comment_layout_change must differ in comments or layout text")
	}
	for _, id := range exactCopy {
		overlay, err := os.ReadFile(filepath.Join(root, "cases", id, "dafny", "runlifecycle.dfy"))
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if string(overlay) != string(baseModel) {
			t.Errorf("%s model overlay is not an exact copy of the hardened base", id)
		}
		tokens := lockFromRecording(t, filepath.Join(root, "..", "recordings", "dafny-4.11.0", id, "facts.json"))
		if tokens["runlifecycle.dfy"] != baseLock["runlifecycle.dfy"] {
			t.Errorf("%s model tokens differ from the hardened base", id)
		}
	}
}

func TestValidateCorpusRejectsStrictJSONCaseAliasesInCorpusFiles(t *testing.T) {
	t.Parallel()
	replaceOnce := func(t *testing.T, data []byte, old, replacement string) []byte {
		t.Helper()
		if !bytes.Contains(data, []byte(old)) {
			t.Fatalf("fixture lacks %q: %s", old, data)
		}
		return bytes.Replace(data, []byte(old), []byte(replacement), 1)
	}
	writeCaseFile := func(t *testing.T, root, rel, content string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.WriteFile(path, []byte(content), filePermForTest); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("valid_fixture_with_canonical_lock_map", func(t *testing.T) {
		t.Parallel()
		root := copyCorpus(t)
		writeCaseFile(t, root, "cases/clean/approved.json", `[{"file":"helper.dfy","declaration":"M.L","kind":"kind","reason":"reason"}]`)
		if err := ValidateCorpus(root); err != nil {
			t.Fatalf("ValidateCorpus(valid fixture) = %v", err)
		}
	})
	t.Run("case_duplicate_case_alias", func(t *testing.T) {
		t.Parallel()
		root := copyCorpus(t)
		path := filepath.Join(root, "cases", "clean", "case.json")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		data = replaceOnce(t, data, `"schema_version": 1`, `"schema_version": 1, "Schema_Version": 1`)
		if err := os.WriteFile(path, data, filePermForTest); err != nil {
			t.Fatal(err)
		}
		if err := ValidateCorpus(root); err == nil || !strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			t.Fatalf("ValidateCorpus(case alias duplicate) = %v, want duplicate rejection", err)
		}
	})
	t.Run("case_single_alias", func(t *testing.T) {
		t.Parallel()
		root := copyCorpus(t)
		path := filepath.Join(root, "cases", "clean", "case.json")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		data = replaceOnce(t, data, `"schema_version"`, `"Schema_Version"`)
		if err := os.WriteFile(path, data, filePermForTest); err != nil {
			t.Fatal(err)
		}
		if err := ValidateCorpus(root); err == nil || !strings.Contains(strings.ToLower(err.Error()), "unknown") {
			t.Fatalf("ValidateCorpus(single case alias) = %v, want unknown-field rejection", err)
		}
	})
	t.Run("case_unknown_field", func(t *testing.T) {
		t.Parallel()
		root := copyCorpus(t)
		path := filepath.Join(root, "cases", "clean", "case.json")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		data = replaceOnce(t, data, `"schema_version": 1`, `"unexpected_field": true, "schema_version": 1`)
		if err := os.WriteFile(path, data, filePermForTest); err != nil {
			t.Fatal(err)
		}
		if err := ValidateCorpus(root); err == nil || !strings.Contains(strings.ToLower(err.Error()), "unknown") {
			t.Fatalf("ValidateCorpus(unknown case field) = %v, want unknown-field rejection", err)
		}
	})
	t.Run("case_trailing_data", func(t *testing.T) {
		t.Parallel()
		root := copyCorpus(t)
		path := filepath.Join(root, "cases", "clean", "case.json")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(data, []byte("\n{}")...), filePermForTest); err != nil {
			t.Fatal(err)
		}
		if err := ValidateCorpus(root); err == nil || !strings.Contains(strings.ToLower(err.Error()), "trailing") {
			t.Fatalf("ValidateCorpus(trailing case data) = %v, want trailing-data rejection", err)
		}
	})
	t.Run("lock_duplicate_case_alias", func(t *testing.T) {
		t.Parallel()
		root := copyCorpus(t)
		digest := strings.Repeat("a", hexDigestLen)
		writeCaseFile(t, root, "cases/clean/lock.json", `{"runlifecycle.dfy":"`+digest+`","RunLifecycle.dfy":"`+digest+`"}`)
		if err := ValidateCorpus(root); err == nil || !strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			t.Fatalf("ValidateCorpus(case alias duplicate lock) = %v, want duplicate rejection", err)
		}
	})
	t.Run("lock_trailing_data", func(t *testing.T) {
		t.Parallel()
		root := copyCorpus(t)
		digest := strings.Repeat("a", hexDigestLen)
		writeCaseFile(t, root, "cases/clean/lock.json", `{"runlifecycle.dfy":"`+digest+`"} {}`)
		if err := ValidateCorpus(root); err == nil || !strings.Contains(strings.ToLower(err.Error()), "trailing") {
			t.Fatalf("ValidateCorpus(trailing lock data) = %v, want trailing-data rejection", err)
		}
	})
	t.Run("approved_duplicate_case_alias", func(t *testing.T) {
		t.Parallel()
		root := copyCorpus(t)
		writeCaseFile(t, root, "cases/clean/approved.json", `[{"file":"helper.dfy","File":"helper.dfy","declaration":"M.L","kind":"kind","reason":"reason"}]`)
		if err := ValidateCorpus(root); err == nil || !strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			t.Fatalf("ValidateCorpus(case alias duplicate approval) = %v, want duplicate rejection", err)
		}
	})
	t.Run("approved_single_alias", func(t *testing.T) {
		t.Parallel()
		root := copyCorpus(t)
		writeCaseFile(t, root, "cases/clean/approved.json", `[{"File":"helper.dfy","declaration":"M.L","kind":"kind","reason":"reason"}]`)
		if err := ValidateCorpus(root); err == nil || !strings.Contains(strings.ToLower(err.Error()), "unknown") {
			t.Fatalf("ValidateCorpus(single approval alias) = %v, want unknown-field rejection", err)
		}
	})
	t.Run("approved_unknown_field", func(t *testing.T) {
		t.Parallel()
		root := copyCorpus(t)
		writeCaseFile(t, root, "cases/clean/approved.json", `[{"file":"helper.dfy","declaration":"M.L","kind":"kind","reason":"reason","extra":true}]`)
		if err := ValidateCorpus(root); err == nil || !strings.Contains(strings.ToLower(err.Error()), "unknown") {
			t.Fatalf("ValidateCorpus(unknown approval field) = %v, want unknown-field rejection", err)
		}
	})
	t.Run("approved_trailing_data", func(t *testing.T) {
		t.Parallel()
		root := copyCorpus(t)
		writeCaseFile(t, root, "cases/clean/approved.json", `[] {}`)
		if err := ValidateCorpus(root); err == nil || !strings.Contains(strings.ToLower(err.Error()), "trailing") {
			t.Fatalf("ValidateCorpus(trailing approval data) = %v, want trailing-data rejection", err)
		}
	})
}

func TestReadStrictLockPreservesCanonicalMapKeys(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), lockFileName)
	digestA := strings.Repeat("a", hexDigestLen)
	digestB := strings.Repeat("b", hexDigestLen)
	data := []byte(`{"RunLifecycleModel.dfy":"` + digestA + `","custom.contracts.dfy":"` + digestB + `"}`)
	if err := os.WriteFile(path, data, filePermForTest); err != nil {
		t.Fatal(err)
	}
	lock, err := readStrictLock(path)
	if err != nil {
		t.Fatalf("readStrictLock(valid canonical map keys) = %v", err)
	}
	if len(lock) != 2 || lock["RunLifecycleModel.dfy"] != digestA || lock["custom.contracts.dfy"] != digestB {
		t.Fatalf("readStrictLock(valid canonical map keys) = %v", lock)
	}
	if err := os.WriteFile(path, []byte(`{"runlifecycle.dfy":"`+digestA+`","RunLifecycle.dfy":"`+digestA+`"}`), filePermForTest); err != nil {
		t.Fatal(err)
	}
	if _, err := readStrictLock(path); err == nil || !strings.Contains(strings.ToLower(err.Error()), "duplicate") {
		t.Fatalf("readStrictLock(case alias duplicate) = %v, want duplicate rejection", err)
	}
}

const filePermForTest = 0o644

func profilesForCheck(id CheckID) (Profile, bool) {
	return profiles.ProfileForCheck(id)
}

func copyCorpus(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	err := filepath.WalkDir(corpusRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(corpusRoot, path)
		if err != nil {
			return err
		}
		target := filepath.Join(root, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("corpus contains non-regular file %s", path)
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
	return root
}

func readLockFile(t *testing.T, path string) map[string]string {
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

type recordedToken [4]any

type recordedFactsFile struct {
	Files map[string]struct {
		Tokens []recordedToken `json:"tokens"`
	} `json:"files"`
	Modules []struct {
		Name     string `json:"name"`
		File     string `json:"file"`
		Abstract bool   `json:"abstract"`
		Parent   string `json:"parent"`
	} `json:"modules"`
}

func lockFromRecording(t *testing.T, path string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}
	}
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	if strings.TrimSpace(string(data)) == "null" {
		return map[string]string{}
	}
	var recorded recordedFactsFile
	if err := json.Unmarshal(data, &recorded); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	var modelFile, contractsFile string
	for _, module := range recorded.Modules {
		if module.Parent != "" || strings.Contains(module.File, "/") {
			continue
		}
		switch {
		case !module.Abstract && strings.HasSuffix(module.Name, "Model"):
			if modelFile != "" && modelFile != module.File {
				modelFile = "!"
			} else {
				modelFile = module.File
			}
		case module.Abstract && strings.HasSuffix(module.Name, "Contracts"):
			if contractsFile != "" && contractsFile != module.File {
				contractsFile = "!"
			} else {
				contractsFile = module.File
			}
		}
	}
	if modelFile == "" || modelFile == "!" {
		return map[string]string{}
	}
	files := []string{modelFile}
	if contractsFile != "" && contractsFile != "!" && contractsFile != modelFile {
		files = append(files, contractsFile)
	}
	lock := map[string]string{}
	for _, name := range files {
		file, ok := recorded.Files[name]
		if !ok {
			return map[string]string{}
		}
		var b strings.Builder
		for _, token := range file.Tokens {
			text, ok := token[3].(string)
			if !ok {
				t.Fatalf("%s token text is %T", path, token[3])
			}
			fmt.Fprintf(&b, "%d:%s\n", len(text), text)
		}
		sum := sha256.Sum256([]byte(b.String()))
		lock[name] = hex.EncodeToString(sum[:])
	}
	return lock
}
