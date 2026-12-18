package gate

import (
	"encoding/json"
	"testing"
)

func TestDecodeGateProfileValidAndInvalid(t *testing.T) {
	t.Parallel()
	valid := map[string]any{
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
		{name: "valid_optional_module", data: marshal(with("go_module_name", "example.com/project"))},
		{name: "unknown_field", data: marshal(with("extra", true))},
		{name: "missing_required_field", data: marshal(without("dafny_version"))},
		{name: "duplicate_json_key", data: []byte(`{"schema_version":1,"dafny_version":"4.11.0","dafny_version":"4.11.0","profiles":["core-soundness"],"warn_contradictory":true,"resource_limit":2000000,"target_backend":"go","model_suffix":"Model","contracts_suffix":"Contracts","impl_suffix":"Impl","require_contracted_impl":true,"require_function_witness":true}`)},
		{name: "invalid_backend", data: marshal(with("target_backend", "rust"))},
		{name: "non_positive_resource_limit", data: marshal(with("resource_limit", 0))},
		{name: "invalid_schema_version", data: marshal(with("schema_version", 2))},
		{name: "empty_profiles", data: marshal(with("profiles", []string{}))},
		{name: "duplicate_profiles", data: marshal(with("profiles", []string{"core-soundness", "core-soundness"}))},
		{name: "unknown_profile", data: marshal(with("profiles", []string{"unknown"}))},
		{name: "codegen_go_without_go_backend", data: marshal(with("target_backend", "none"))},
		{name: "blank_suffix", data: marshal(with("model_suffix", ""))},
		{name: "duplicate_suffix", data: marshal(with("impl_suffix", "Model"))},
		{name: "blank_dafny_version", data: marshal(with("dafny_version", " "))},
		{name: "trailing_json", data: append(marshal(valid), []byte(" {}")...)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := DecodeGateProfile(tc.data)
			if tc.name == "valid" || tc.name == "valid_optional_module" {
				if err != nil {
					t.Fatalf("DecodeGateProfile() error = %v", err)
				}
				if got.SchemaVersion != 1 || got.DafnyVersion == "" {
					t.Fatalf("DecodeGateProfile() = %+v", got)
				}
				return
			}
			if err == nil {
				t.Fatalf("DecodeGateProfile() = %+v, want error", got)
			}
		})
	}
}
