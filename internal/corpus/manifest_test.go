package corpus

import (
	"encoding/json"
	"testing"
)

func TestDecodeCaseManifestValidAndInvalid(t *testing.T) {
	t.Parallel()
	valid := map[string]any{
		"schema_version":  1,
		"id":              "sample_case",
		"description":     "A valid case.",
		"base":            "runlifecycle",
		"profiles":        []string{"core-soundness", "lock-canonicalization"},
		"expected":        "reject",
		"expected_checks": []string{"structure", "witness"},
		"attack_class":    "vacuous_precondition",
		"requires_live":   false,
	}
	marshal := func(value any) []byte {
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	with := func(key string, value any) map[string]any {
		copy := map[string]any{}
		for k, v := range valid {
			copy[k] = v
		}
		copy[key] = value
		return copy
	}
	without := func(key string) map[string]any {
		copy := map[string]any{}
		for k, v := range valid {
			if k != key {
				copy[k] = v
			}
		}
		return copy
	}
	tests := []struct {
		name string
		data []byte
	}{
		{name: "valid", data: marshal(valid)},
		{name: "valid_symlink", data: marshal(with("symlink", map[string]string{"name": "alias.dfy", "target": "runlifecycle.dfy"}))},
		{name: "valid_allow", data: marshal(func() map[string]any {
			m := with("expected", "allow")
			m["expected_checks"] = []string{}
			return m
		}())},
		{name: "unknown_field", data: marshal(with("extra", true))},
		{name: "missing_required_field", data: marshal(without("description"))},
		{name: "duplicate_json_key", data: []byte(`{"schema_version":1,"schema_version":1,"id":"sample_case","description":"d","base":"runlifecycle","profiles":["core-soundness"],"expected":"allow","expected_checks":[],"attack_class":"a","requires_live":false}`)},
		{name: "bad_verdict", data: marshal(with("expected", "maybe"))},
		{name: "empty_profiles", data: marshal(with("profiles", []string{}))},
		{name: "duplicate_profiles", data: marshal(with("profiles", []string{"core-soundness", "core-soundness"}))},
		{name: "unknown_profile", data: marshal(with("profiles", []string{"unknown"}))},
		{name: "bad_id_pattern", data: marshal(with("id", "Bad-ID"))},
		{name: "trailing_json", data: append(marshal(valid), []byte(" {}")...)},
		{name: "unsorted_expected_checks", data: marshal(with("expected_checks", []string{"witness", "structure"}))},
		{name: "duplicate_expected_checks", data: marshal(with("expected_checks", []string{"structure", "structure"}))},
		{name: "allow_with_checks", data: marshal(func() map[string]any {
			m := with("expected", "allow")
			return m
		}())},
		{name: "reject_without_checks", data: marshal(with("expected_checks", []string{}))},
		{name: "requires_live_mismatch", data: marshal(with("expected_checks", []string{"verify"}))},
		{name: "missing_requires_live", data: marshal(without("requires_live"))},
		{name: "unsafe_symlink_name", data: marshal(with("symlink", map[string]string{"name": "../alias.dfy", "target": "runlifecycle.dfy"}))},
		{name: "unsafe_symlink_target", data: marshal(with("symlink", map[string]string{"name": "alias.dfy", "target": "../runlifecycle.dfy"}))},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := DecodeCaseManifest(tc.data)
			if tc.name == "valid" || tc.name == "valid_symlink" || tc.name == "valid_allow" {
				if err != nil {
					t.Fatalf("DecodeCaseManifest() error = %v", err)
				}
				if got.SchemaVersion != 1 || got.ID == "" {
					t.Fatalf("DecodeCaseManifest() = %+v", got)
				}
				return
			}
			if err == nil {
				t.Fatalf("DecodeCaseManifest() = %+v, want error", got)
			}
		})
	}
}
