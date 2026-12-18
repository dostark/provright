package profiles

import "testing"

func TestCheckIDProfileMapping(t *testing.T) {
	t.Parallel()
	rows := []struct {
		id      CheckID
		profile Profile
	}{
		{CheckStructure, ProfileCoreSoundness},
		{CheckWitness, ProfileCoreSoundness},
		{CheckVerify, ProfileCoreSoundness},
		{CheckWitnessProof, ProfileCoreSoundness},
		{CheckAudit, ProfileCoreSoundness},
		{CheckApproval, ProfileCoreSoundness},
		{CheckVersion, ProfileCoreSoundness},
		{CheckLock, ProfileLockCanonicalization},
		{CheckAllow, ProfileSubsetPure},
		{CheckFolder, ProfileSubsetPure},
		{CheckInclude, ProfileSubsetPure},
		{CheckImport, ProfileSubsetPure},
		{CheckToken, ProfileSubsetPure},
		{CheckAbstractBody, ProfileSubsetPure},
		{CheckGenerated, ProfileCodegenGo},
	}
	seen := map[CheckID]bool{}
	profileCounts := map[Profile]int{}
	for _, row := range rows {
		t.Run(string(row.id), func(t *testing.T) {
			if seen[row.id] {
				t.Fatalf("duplicate check id %q in table", row.id)
			}
			seen[row.id] = true
			profileCounts[row.profile]++
			if !IsValidCheckID(row.id) {
				t.Fatalf("IsValidCheckID(%q) = false", row.id)
			}
			if !IsValidProfile(row.profile) {
				t.Fatalf("IsValidProfile(%q) = false", row.profile)
			}
			got, ok := ProfileForCheck(row.id)
			if !ok || got != row.profile {
				t.Fatalf("ProfileForCheck(%q) = %q, %t; want %q, true", row.id, got, ok, row.profile)
			}
		})
	}
	if len(rows) != 15 || len(seen) != 15 {
		t.Fatalf("mapped %d unique checks from %d rows, want 15", len(seen), len(rows))
	}
	for _, id := range CheckIDs() {
		if !seen[id] {
			t.Errorf("CheckIDs includes unknown id %q", id)
		}
		delete(seen, id)
	}
	if len(seen) != 0 {
		t.Fatalf("CheckIDs omitted %d mapped checks", len(seen))
	}
	for _, p := range []Profile{ProfileCoreSoundness, ProfileLockCanonicalization, ProfileSubsetPure, ProfileCodegenGo} {
		if profileCounts[p] == 0 {
			t.Errorf("profile %q has no CheckID rows", p)
		}
	}
	if _, ok := ProfileForCheck(CheckID("unknown")); ok {
		t.Fatal("ProfileForCheck accepted an unknown check id")
	}
	if IsValidCheckID(CheckID("unknown")) || IsValidProfile(Profile("unknown")) {
		t.Fatal("validity helpers accepted an unknown value")
	}
}
