package gate

import (
	"bytes"
	"errors"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/dostark/provright/internal/profiles"
)

func TestEveryCheckHasStableHint(t *testing.T) {
	t.Parallel()
	want := map[checkID]string{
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
	profileIDs := profiles.CheckIDs()
	if len(profileIDs) != len(want) {
		t.Errorf("profiles.CheckIDs() has %d IDs, golden hint table has %d entries", len(profileIDs), len(want))
	}
	for _, id := range profileIDs {
		check := checkID(id)
		wantHint, ok := want[check]
		if !ok {
			t.Errorf("profiles.CheckIDs() includes %q with no golden hint", id)
			continue
		}
		hint, ok := hints[check]
		if !ok {
			t.Errorf("hints has no entry for check %q", id)
			continue
		}
		if hint == "" {
			t.Errorf("hint for check %q is empty", id)
		}
		if hint != wantHint {
			t.Errorf("hint for check %q = %q, want %q", id, hint, wantHint)
		}
		for range 3 {
			if got := hintForCheck(check); got != wantHint {
				t.Errorf("hintForCheck(%q) = %q, want %q", id, got, wantHint)
			}
		}
	}
	if len(hints) != len(want) {
		t.Errorf("hints has %d entries, want %d", len(hints), len(want))
	}
	for check := range hints {
		if _, ok := want[check]; !ok {
			t.Errorf("hints has unexpected entry for check %q", check)
		}
	}
	if !maps.Equal(hints, want) {
		t.Errorf("hints = %v, want %v", hints, want)
	}
}

func TestProblemStringPreservesLocatedFileOnlyAndNoLocationShapes(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		p    problem
		want string
	}{
		{
			name: "located",
			p:    problem{checkVersion, "counter.dfy", 4, "Dafny 4.11.0, want 4.10.0"},
			want: "version: counter.dfy:4: Dafny 4.11.0, want 4.10.0; hint: pass the pinned Dafny binary with -dafny or install the expected version",
		},
		{
			name: "file-only",
			p:    problem{checkGenerated, "CounterModel/CounterModel.go", 0, "the committed file differs from a fresh translation"},
			want: "generated: CounterModel/CounterModel.go: the committed file differs from a fresh translation; hint: regenerate the committed Go tree with the pinned Dafny translation and remove stray or non-regular files",
		},
		{
			name: "no-location",
			p:    problem{checkStructure, "", 0, "the Dafny files are missing"},
			want: "structure: the Dafny files are missing; hint: follow the component convention: a dafny folder with one model module, one abstract contracts module, and at most one refining module that refines the contract, each named after the component and alone in its file; keep compiled methods in the contract and its refinement and compiled functions total",
		},
		{
			name: "unknown-check",
			p:    problem{checkID("unknown-check"), "counter.dfy", 9, "an unknown check message"},
			want: "unknown-check: counter.dfy:9: an unknown check message",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := tc.p.String(); got != tc.want {
				t.Errorf("problem.String() = %q, want %q", got, tc.want)
			}
			if strings.Contains(tc.want, "\n") {
				t.Errorf("expected problem string %q contains a newline", tc.want)
			}
		})
	}
}

func TestProblemStringAppendsHintWithoutChangingLocation(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		p       problem
		preHint string
		hint    string
	}{
		{
			name:    "located",
			p:       problem{checkVersion, "counter.dfy", 3, "Dafny 4.10.0, want 4.11.0"},
			preHint: "version: counter.dfy:3: Dafny 4.10.0, want 4.11.0",
			hint:    "pass the pinned Dafny binary with -dafny or install the expected version",
		},
		{
			name:    "file-only",
			p:       problem{checkGenerated, "CounterModel/CounterModel.go", 0, "the committed file differs from a fresh translation"},
			preHint: "generated: CounterModel/CounterModel.go: the committed file differs from a fresh translation",
			hint:    "regenerate the committed Go tree with the pinned Dafny translation and remove stray or non-regular files",
		},
		{
			name:    "no-location",
			p:       problem{checkStructure, "", 0, "the Dafny files are missing"},
			preHint: "structure: the Dafny files are missing",
			hint:    "follow the component convention: a dafny folder with one model module, one abstract contracts module, and at most one refining module that refines the contract, each named after the component and alone in its file; keep compiled methods in the contract and its refinement and compiled functions total",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := tc.p.String()
			if count := strings.Count(got, hintSeparator); count != 1 {
				t.Fatalf("problem.String() = %q has %d %q suffixes, want 1", got, count, hintSeparator)
			}
			base, suffix, ok := strings.Cut(got, hintSeparator)
			if !ok {
				t.Fatalf("problem.String() = %q has no %q suffix", got, hintSeparator)
			}
			if base != tc.preHint {
				t.Errorf("problem.String() without hint = %q, want %q", base, tc.preHint)
			}
			if suffix != tc.hint {
				t.Errorf("problem.String() hint = %q, want %q", suffix, tc.hint)
			}
			if got != tc.preHint+"; hint: "+tc.hint {
				t.Errorf("problem.String() = %q, want %q", got, tc.preHint+"; hint: "+tc.hint)
			}
		})
	}
}

func TestUnknownCheckHasNoHintSuffix(t *testing.T) {
	t.Parallel()
	unknown := checkID("unknown-check")
	if got := hintForCheck(unknown); got != "" {
		t.Errorf("hintForCheck(%q) = %q, want empty", unknown, got)
	}
	cases := []struct {
		name string
		p    problem
		want string
	}{
		{
			name: "located",
			p:    problem{unknown, "counter.dfy", 8, "a message"},
			want: "unknown-check: counter.dfy:8: a message",
		},
		{
			name: "file-only",
			p:    problem{unknown, "counter.dfy", 0, "a message"},
			want: "unknown-check: counter.dfy: a message",
		},
		{
			name: "no-location",
			p:    problem{unknown, "", 0, "a message"},
			want: "unknown-check: a message",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := tc.p.String()
			if got != tc.want {
				t.Errorf("problem.String() = %q, want %q", got, tc.want)
			}
			if strings.Contains(got, hintSeparator) {
				t.Errorf("problem.String() = %q contains %q", got, hintSeparator)
			}
			if strings.Contains(got, "; hint: ") {
				t.Errorf("problem.String() = %q contains a hint marker", got)
			}
		})
	}
}

func TestHintsHaveNoMachinePaths(t *testing.T) {
	t.Parallel()
	forbiddenLiterals := []string{
		"\n", "\r", "\t",
		"/home/", "/Users/", `C:\`, "/tmp/", "file://", "BEGIN PRIVATE KEY",
	}
	forbiddenFolded := []string{"password", "secret", "token="}
	internalIdentifiers := []*regexp.Regexp{
		regexp.MustCompile(`(?i)phase\s*-?\s*\d{3}`),
		regexp.MustCompile(`(?i)GAP-\d{3}`),
		regexp.MustCompile(`(?i)AC-\d{3}`),
		regexp.MustCompile(`(?i)DG-OD-\d+`),
	}
	checkHint := func(name, hint string) {
		if hint == "" {
			t.Errorf("hint for %q is empty", name)
		}
		for _, marker := range forbiddenLiterals {
			if strings.Contains(hint, marker) {
				t.Errorf("hint for %q contains forbidden marker %q: %q", name, marker, hint)
			}
		}
		lower := strings.ToLower(hint)
		for _, marker := range forbiddenFolded {
			if strings.Contains(lower, marker) {
				t.Errorf("hint for %q contains forbidden marker %q: %q", name, marker, hint)
			}
		}
		for _, pattern := range internalIdentifiers {
			if match := pattern.FindString(hint); match != "" {
				t.Errorf("hint for %q contains internal identifier %q: %q", name, match, hint)
			}
		}
		for i := 0; i < len(hint); i++ {
			if b := hint[i]; b < 0x20 || b > 0x7e {
				t.Errorf("hint for %q has non-printable-ASCII byte 0x%02x at offset %d: %q", name, b, i, hint)
			}
		}
	}
	ids := make([]checkID, 0, len(hints))
	for id := range hints {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	if len(ids) == 0 {
		t.Fatal("hints table is empty")
	}
	for _, id := range ids {
		checkHint(string(id), hints[id])
	}
	checkHint("hintProfileRead", hintProfileRead)
	checkHint("hintProfileDecode", hintProfileDecode)
}

func TestProfileHintSuffixesAreStable(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		got  string
		want string
	}{
		{
			name: "hintProfileRead",
			got:  hintProfileRead,
			want: "pass a readable strict GateProfile JSON file with -profile, or omit -profile to use the built-in defaults",
		},
		{
			name: "hintProfileDecode",
			got:  hintProfileDecode,
			want: "fix the strict GateProfile JSON; the schema_version 1 fields are documented in README.md",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if tc.got != tc.want {
				t.Errorf("%s = %q, want %q", tc.name, tc.got, tc.want)
			}
		})
	}
}

func TestReportKeepsOneLinePerProblem(t *testing.T) {
	t.Parallel()
	dir := "counter/dafny"
	problems := []problem{
		{checkLock, "counter.dfy", 0, "the canonical digest differs from the lock: a contract change needs a contract amendment"},
		{checkStructure, "counter_contracts.dfy", 14, "the model module of CounterContracts is named CounterModel"},
		{checkGenerated, "", 0, "a stray file exists"},
	}
	var out bytes.Buffer
	err := report(&out, dir, problems)
	if !errors.Is(err, errProblems) {
		t.Fatalf("report() error = %v, want errProblems", err)
	}
	got := out.String()
	if !strings.HasSuffix(got, "\n") {
		t.Fatalf("report() output %q does not end in a newline", got)
	}
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	if len(lines) != len(problems) {
		t.Fatalf("report() printed %d lines, want %d: %q", len(lines), len(problems), got)
	}
	for i, p := range problems {
		if lines[i] != p.String() {
			t.Errorf("report() line %d = %q, want %q", i, lines[i], p.String())
		}
		if count := strings.Count(lines[i], hintSeparator); count != 1 {
			t.Errorf("report() line %d = %q has %d %q suffixes, want 1", i, lines[i], count, hintSeparator)
		}
		if !strings.HasSuffix(lines[i], hintSeparator+hintForCheck(p.check)) {
			t.Errorf("report() line %d = %q does not end with hint for %q", i, lines[i], p.check)
		}
	}
	var repeat bytes.Buffer
	if err := report(&repeat, dir, problems); !errors.Is(err, errProblems) {
		t.Fatalf("repeat report() error = %v, want errProblems", err)
	}
	if repeat.String() != got {
		t.Errorf("repeat report() output = %q, want %q", repeat.String(), got)
	}
	var ok bytes.Buffer
	if err := report(&ok, dir, nil); err != nil {
		t.Fatalf("report() with no problems error = %v, want nil", err)
	}
	if want := "provright ok: " + dir + "\n"; ok.String() != want {
		t.Errorf("report() with no problems output = %q, want %q", ok.String(), want)
	}
}
