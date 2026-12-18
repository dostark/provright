// Package profiles defines the closed profile and check identifier contracts shared by the
// corpus and the reference gate.
package profiles

import (
	"slices"
)

// Profile names one composable rule group.
type Profile string

// Supported profiles.
const (
	ProfileCoreSoundness        Profile = "core-soundness"
	ProfileLockCanonicalization Profile = "lock-canonicalization"
	ProfileSubsetPure           Profile = "subset-pure"
	ProfileCodegenGo            Profile = "codegen-go"
)

// CheckID names one check produced by the reference gate.
type CheckID string

// Supported check identifiers.
const (
	CheckStructure    CheckID = "structure"
	CheckWitness      CheckID = "witness"
	CheckVerify       CheckID = "verify"
	CheckWitnessProof CheckID = "witness-proof"
	CheckAudit        CheckID = "audit"
	CheckApproval     CheckID = "approval"
	CheckVersion      CheckID = "version"
	CheckLock         CheckID = "lock"
	CheckAllow        CheckID = "allow"
	CheckFolder       CheckID = "folder"
	CheckInclude      CheckID = "include"
	CheckImport       CheckID = "import"
	CheckToken        CheckID = "token"
	CheckAbstractBody CheckID = "abstract-body"
	CheckGenerated    CheckID = "generated"
)

var checkProfiles = map[CheckID]Profile{
	CheckStructure:    ProfileCoreSoundness,
	CheckWitness:      ProfileCoreSoundness,
	CheckVerify:       ProfileCoreSoundness,
	CheckWitnessProof: ProfileCoreSoundness,
	CheckAudit:        ProfileCoreSoundness,
	CheckApproval:     ProfileCoreSoundness,
	CheckVersion:      ProfileCoreSoundness,
	CheckLock:         ProfileLockCanonicalization,
	CheckAllow:        ProfileSubsetPure,
	CheckFolder:       ProfileSubsetPure,
	CheckInclude:      ProfileSubsetPure,
	CheckImport:       ProfileSubsetPure,
	CheckToken:        ProfileSubsetPure,
	CheckAbstractBody: ProfileSubsetPure,
	CheckGenerated:    ProfileCodegenGo,
}

// IsValidProfile reports whether p is a supported profile name.
func IsValidProfile(p Profile) bool {
	switch p {
	case ProfileCoreSoundness, ProfileLockCanonicalization, ProfileSubsetPure, ProfileCodegenGo:
		return true
	default:
		return false
	}
}

// IsValidCheckID reports whether id is a supported check identifier.
func IsValidCheckID(id CheckID) bool {
	_, ok := checkProfiles[id]
	return ok
}

// ProfileForCheck returns the profile that owns id.
func ProfileForCheck(id CheckID) (Profile, bool) {
	p, ok := checkProfiles[id]
	return p, ok
}

// CheckIDs returns the supported check identifiers in sorted order.
func CheckIDs() []CheckID {
	ids := make([]CheckID, 0, len(checkProfiles))
	for id := range checkProfiles {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}
