package gate

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/dostark/provright/internal/profiles"
)

// Profile aliases the closed profile contract.
type Profile = profiles.Profile

// Backend names the target code generation backend.
type Backend string

// Supported backends.
const (
	BackendGo   Backend = "go"
	BackendNone Backend = "none"
)

// GateProfile is the consumer policy for the reference gate.
type GateProfile struct {
	SchemaVersion          int       `json:"schema_version"`
	DafnyVersion           string    `json:"dafny_version"`
	Profiles               []Profile `json:"profiles"`
	WarnContradictory      bool      `json:"warn_contradictory"`
	ResourceLimit          int       `json:"resource_limit"`
	TargetBackend          Backend   `json:"target_backend"`
	GoModuleName           string    `json:"go_module_name,omitempty"`
	ModelSuffix            string    `json:"model_suffix"`
	ContractsSuffix        string    `json:"contracts_suffix"`
	ImplSuffix             string    `json:"impl_suffix"`
	RequireContractedImpl  bool      `json:"require_contracted_impl"`
	RequireFunctionWitness bool      `json:"require_function_witness"`
}

// DecodeGateProfile decodes and validates one consumer policy profile document.
func DecodeGateProfile(data []byte) (GateProfile, error) {
	var profile GateProfile
	if err := checkProfileDuplicateJSONKeys(data); err != nil {
		return profile, fmt.Errorf("decode gate profile: %w", err)
	}
	required := []string{
		"schema_version", "dafny_version", "profiles", "warn_contradictory", "resource_limit",
		"target_backend", "model_suffix", "contracts_suffix", "impl_suffix",
		"require_contracted_impl", "require_function_witness",
	}
	if err := requireProfileFields(data, required); err != nil {
		return profile, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&profile); err != nil {
		return profile, fmt.Errorf("decode gate profile: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return profile, errors.New("decode gate profile: trailing data")
	}
	if profile.SchemaVersion != 1 {
		return profile, fmt.Errorf("gate profile schema_version = %d, want 1", profile.SchemaVersion)
	}
	if strings.TrimSpace(profile.DafnyVersion) == "" {
		return profile, errors.New("gate profile dafny_version must be non-blank")
	}
	if len(profile.Profiles) == 0 {
		return profile, errors.New("gate profile profiles must be non-empty")
	}
	seen := map[Profile]bool{}
	for _, p := range profile.Profiles {
		if !profiles.IsValidProfile(p) {
			return profile, fmt.Errorf("gate profile unknown profile %q", p)
		}
		if seen[p] {
			return profile, fmt.Errorf("gate profile duplicate profile %q", p)
		}
		seen[p] = true
	}
	if profile.ResourceLimit <= 0 {
		return profile, fmt.Errorf("gate profile resource_limit = %d, want positive", profile.ResourceLimit)
	}
	if profile.TargetBackend != BackendGo && profile.TargetBackend != BackendNone {
		return profile, fmt.Errorf("gate profile target_backend %q is not go or none", profile.TargetBackend)
	}
	if profile.TargetBackend == BackendNone && seen[profiles.ProfileCodegenGo] {
		return profile, errors.New("gate profile codegen-go requires target_backend go")
	}
	if strings.TrimSpace(profile.ModelSuffix) == "" || strings.TrimSpace(profile.ContractsSuffix) == "" || strings.TrimSpace(profile.ImplSuffix) == "" {
		return profile, errors.New("gate profile suffixes must be non-blank")
	}
	if profile.ModelSuffix == profile.ContractsSuffix || profile.ModelSuffix == profile.ImplSuffix || profile.ContractsSuffix == profile.ImplSuffix {
		return profile, errors.New("gate profile suffixes must be distinct")
	}
	return profile, nil
}

func requireProfileFields(data []byte, required []string) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("decode gate profile: %w", err)
	}
	for _, field := range required {
		value, ok := raw[field]
		if !ok {
			return fmt.Errorf("decode gate profile: missing required field %q", field)
		}
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("decode gate profile: required field %q is null", field)
		}
	}
	if value, ok := raw["go_module_name"]; ok && bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
		return errors.New("decode gate profile: go_module_name is null")
	}
	return nil
}

func checkProfileDuplicateJSONKeys(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	var walk func() error
	walk = func() error {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		delim, ok := token.(json.Delim)
		if !ok {
			return nil
		}
		switch delim {
		case '{':
			seen := map[string]bool{}
			for decoder.More() {
				keyToken, err := decoder.Token()
				if err != nil {
					return err
				}
				key, ok := keyToken.(string)
				if !ok {
					return errors.New("object key is not a string")
				}
				if seen[key] {
					return fmt.Errorf("duplicate key %q", key)
				}
				seen[key] = true
				if err := walk(); err != nil {
					return err
				}
			}
			_, err := decoder.Token()
			return err
		case '[':
			for decoder.More() {
				if err := walk(); err != nil {
					return err
				}
			}
			_, err := decoder.Token()
			return err
		}
		return nil
	}
	if err := walk(); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return err
	}
	return nil
}
