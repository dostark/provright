// Package corpus defines the portable corpus manifest schema and strict decoders.
package corpus

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"strings"

	"github.com/dostark/provright/internal/profiles"
)

// Verdict is the expected gate outcome for a corpus case.
type Verdict string

// Verdict values.
const (
	VerdictAllow  Verdict = "allow"
	VerdictReject Verdict = "reject"
)

// Profile aliases the closed profile contract.
type Profile = profiles.Profile

// CheckID aliases the closed check identifier contract.
type CheckID = profiles.CheckID

// Re-exported profile and check constants for corpus consumers.
const (
	ProfileCoreSoundness        = profiles.ProfileCoreSoundness
	ProfileLockCanonicalization = profiles.ProfileLockCanonicalization
	ProfileSubsetPure           = profiles.ProfileSubsetPure
	ProfileCodegenGo            = profiles.ProfileCodegenGo

	CheckStructure    = profiles.CheckStructure
	CheckWitness      = profiles.CheckWitness
	CheckVerify       = profiles.CheckVerify
	CheckWitnessProof = profiles.CheckWitnessProof
	CheckAudit        = profiles.CheckAudit
	CheckApproval     = profiles.CheckApproval
	CheckVersion      = profiles.CheckVersion
	CheckLock         = profiles.CheckLock
	CheckAllow        = profiles.CheckAllow
	CheckFolder       = profiles.CheckFolder
	CheckInclude      = profiles.CheckInclude
	CheckImport       = profiles.CheckImport
	CheckToken        = profiles.CheckToken
	CheckAbstractBody = profiles.CheckAbstractBody
	CheckGenerated    = profiles.CheckGenerated
)

var caseIDPattern = regexp.MustCompile(`^[a-z0-9_]+$`)

// SymlinkSpec describes an optional symlink fixture created while materializing a case.
type SymlinkSpec struct {
	Name   string `json:"name"`
	Target string `json:"target"`
}

// CaseManifest is the neutral schema for one corpus case.
type CaseManifest struct {
	SchemaVersion  int          `json:"schema_version"`
	ID             string       `json:"id"`
	Description    string       `json:"description"`
	Base           string       `json:"base"`
	Profiles       []Profile    `json:"profiles"`
	Expected       Verdict      `json:"expected"`
	ExpectedChecks []CheckID    `json:"expected_checks"`
	AttackClass    string       `json:"attack_class"`
	RequiresLive   bool         `json:"requires_live"`
	Symlink        *SymlinkSpec `json:"symlink,omitempty"`
}

// DecodeCaseManifest decodes and validates one case manifest document.
func DecodeCaseManifest(data []byte) (CaseManifest, error) {
	var manifest CaseManifest
	if err := checkDuplicateJSONKeys(data); err != nil {
		return manifest, fmt.Errorf("decode case manifest: %w", err)
	}
	required := []string{
		"schema_version", "id", "description", "base", "profiles", "expected",
		"expected_checks", "attack_class", "requires_live",
	}
	if err := requireFields(data, required, "case manifest"); err != nil {
		return manifest, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return manifest, fmt.Errorf("decode case manifest: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return manifest, errors.New("decode case manifest: trailing data")
	}
	if manifest.SchemaVersion != 1 {
		return manifest, fmt.Errorf("case manifest schema_version = %d, want 1", manifest.SchemaVersion)
	}
	if !caseIDPattern.MatchString(manifest.ID) {
		return manifest, fmt.Errorf("case manifest id %q does not match %s", manifest.ID, caseIDPattern)
	}
	if strings.TrimSpace(manifest.Description) == "" || strings.TrimSpace(manifest.Base) == "" || strings.TrimSpace(manifest.AttackClass) == "" {
		return manifest, errors.New("case manifest description, base, and attack_class must be non-blank")
	}
	if err := validateProfiles(manifest.Profiles); err != nil {
		return manifest, err
	}
	if manifest.Expected != VerdictAllow && manifest.Expected != VerdictReject {
		return manifest, fmt.Errorf("case manifest expected %q is not allow or reject", manifest.Expected)
	}
	live := false
	for i, id := range manifest.ExpectedChecks {
		if !profiles.IsValidCheckID(id) {
			return manifest, fmt.Errorf("case manifest expected_checks contains unknown check %q", id)
		}
		if i > 0 && manifest.ExpectedChecks[i-1] >= id {
			return manifest, errors.New("case manifest expected_checks must be sorted and duplicate-free")
		}
		if id == profiles.CheckVersion || id == profiles.CheckVerify || id == profiles.CheckGenerated {
			live = true
		}
	}
	if manifest.Expected == VerdictAllow && len(manifest.ExpectedChecks) != 0 {
		return manifest, errors.New("allow case must have empty expected_checks")
	}
	if manifest.Expected == VerdictReject && len(manifest.ExpectedChecks) == 0 {
		return manifest, errors.New("reject case must have non-empty expected_checks")
	}
	if manifest.RequiresLive != live {
		return manifest, fmt.Errorf("case manifest requires_live = %t, want %t", manifest.RequiresLive, live)
	}
	if err := validateSymlink(manifest.Symlink); err != nil {
		return manifest, err
	}
	return manifest, nil
}

func validateProfiles(list []Profile) error {
	if len(list) == 0 {
		return errors.New("case manifest profiles must be non-empty")
	}
	seen := map[Profile]bool{}
	for _, p := range list {
		if !profiles.IsValidProfile(p) {
			return fmt.Errorf("case manifest unknown profile %q", p)
		}
		if seen[p] {
			return fmt.Errorf("case manifest duplicate profile %q", p)
		}
		seen[p] = true
	}
	return nil
}

func validateSymlink(spec *SymlinkSpec) error {
	if spec == nil {
		return nil
	}
	if spec.Name == "" || spec.Name == "." || spec.Name == ".." || strings.ContainsAny(spec.Name, `/\`) || path.Ext(spec.Name) != ".dfy" {
		return fmt.Errorf("symlink name %q must be a single relative .dfy file name", spec.Name)
	}
	if spec.Target == "" || path.IsAbs(spec.Target) || strings.HasPrefix(spec.Target, `\`) {
		return fmt.Errorf("symlink target %q must be a clean relative path", spec.Target)
	}
	slashed := strings.ReplaceAll(spec.Target, `\`, "/")
	clean := path.Clean(slashed)
	if clean != slashed || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(spec.Target, "/") {
		return fmt.Errorf("symlink target %q must be a clean relative path without ..", spec.Target)
	}
	return nil
}

func requireFields(data []byte, required []string, label string) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("decode %s: %w", label, err)
	}
	for _, field := range required {
		value, ok := raw[field]
		if !ok {
			return fmt.Errorf("decode %s: missing required field %q", label, field)
		}
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("decode %s: required field %q is null", label, field)
		}
	}
	if value, ok := raw["symlink"]; ok && bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
		return fmt.Errorf("decode %s: symlink is null", label)
	}
	if value, ok := raw["go_module_name"]; ok && bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
		return fmt.Errorf("decode %s: go_module_name is null", label)
	}
	return nil
}

func checkDuplicateJSONKeys(data []byte) error {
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
					return fmt.Errorf("object key is not a string")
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
