package gate

// hintSeparator separates a problem message from its stable remediation hint.
const hintSeparator = "; hint: "

// hintProfileRead is the stable hint for an unreadable or missing -profile file.
const hintProfileRead = "pass a readable strict GateProfile JSON file with -profile, or omit -profile to use the built-in defaults"

// hintProfileDecode is the stable hint for a GateProfile document that fails strict decoding or validation.
const hintProfileDecode = "fix the strict GateProfile JSON; the schema_version 1 fields are documented in README.md"

// hints is the closed remediation-hint table for the 15 check IDs. Each hint is static printable
// ASCII text with no machine paths or runtime interpolation; <Method> is literal notation.
var hints = map[checkID]string{
	checkStructure:    "follow the component convention: a dafny folder with one model module, one abstract contracts module, and at most one refining module that refines the contract, each named after the component and alone in its file; keep compiled methods in the contract and its refinement and compiled functions total",
	checkWitness:      "declare <Method>Pre and <Method>Witness in the abstract module and call <Method>Pre with all method inputs in order in the requires clause",
	checkVerify:       "fix the reported Dafny verification errors or remove the contradictory assumption",
	checkWitnessProof: "give the witness lemma a proved body so its verification row is Passed",
	checkAudit:        "fix or remove the finding; only a non-error finding with a declaration can be approved, with a reasoned approval entry",
	checkApproval:     "remove the unmatched approval or fix its file, declaration, kind, or reason; model and abstract declarations take no approval",
	checkVersion:      "pass the pinned Dafny binary with -dafny or install the expected version",
	checkLock:         "run provright digest with the pinned -plugin and -dafny, review the contract change, and update the lock file",
	checkAllow:        "rewrite the declaration with only the allowed Dafny subset keywords, types, attributes, and forms",
	checkFolder:       "keep the component and dafny folders plain and place only regular .dfy files in dafny",
	checkInclude:      "keep includes inside the dafny folder; the model copy includes nothing and the abstract module includes only the model copy",
	checkImport:       "remove the import; the abstract module may import only the model",
	checkToken:        "remove expect, print, or a method named Main from the component",
	checkAbstractBody: "give non-method declarations in the abstract module a body or value",
	checkGenerated:    "regenerate the committed Go tree with the pinned Dafny translation and remove stray or non-regular files",
}

// hintForCheck returns the stable remediation hint for check, or "" when check has no hint.
func hintForCheck(check checkID) string {
	return hints[check]
}
