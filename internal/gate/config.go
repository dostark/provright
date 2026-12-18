package gate

import "github.com/dostark/dafnygate/internal/profiles"

// gateConfig is the resolved profile configuration shared by rules and the Dafny runner.
type gateConfig struct {
	dafnyVersion           string
	enabledProfiles        map[Profile]bool
	targetBackend          Backend
	modelSuffix            string
	contractsSuffix        string
	implSuffix             string
	requireContractedImpl  bool
	requireFunctionWitness bool
}

func allProfilesSet() map[Profile]bool {
	return map[Profile]bool{
		profiles.ProfileCoreSoundness:        true,
		profiles.ProfileLockCanonicalization: true,
		profiles.ProfileSubsetPure:           true,
		profiles.ProfileCodegenGo:            true,
	}
}

func profileSet(list []Profile) map[Profile]bool {
	out := map[Profile]bool{}
	for _, profile := range list {
		out[profile] = true
	}
	return out
}

func defaultGateConfig() gateConfig {
	return gateConfig{
		dafnyVersion:           pinnedVersion,
		enabledProfiles:        allProfilesSet(),
		targetBackend:          BackendGo,
		modelSuffix:            modelSuffix,
		contractsSuffix:        contractsSuffix,
		implSuffix:             implSuffix,
		requireContractedImpl:  true,
		requireFunctionWitness: true,
	}
}

func (c gateConfig) checkEnabled(id checkID) bool {
	mapped, ok := profiles.ProfileForCheck(profiles.CheckID(id))
	if !ok {
		return false
	}
	return c.enabledProfiles[mapped]
}

func (c gateConfig) generatedEnabled() bool {
	return c.checkEnabled(checkGenerated) && c.targetBackend == BackendGo
}
