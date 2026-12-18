package gate

import (
	"reflect"
	"slices"
	"testing"
)

// Audit fixture texts.
const (
	axiomKind  = "Declaration has explicit `{:axiom}` attribute."
	helperFile = "helper.dfy"
)

func TestParseAuditReadsPositionsNamesAndKinds(t *testing.T) {
	t.Parallel()
	report := "helper.dfy(2,17): Warning: Fact: Declaration has explicit `{:axiom}` attribute. " +
		"Possible mitigation: Provide a proof or test.\r\n" +
		"helper.dfy(4,3): Warning: This ensures clause is part of a bodyless method.\n" +
		"helper.dfy(9,1): Related location\n" +
		"impl.dfy(5,15): Error: a refining method is not allowed to add preconditions\n" +
		"Dafny auditor completed with 2 findings\n"
	want := []finding{
		{file: helperFile, line: 2, col: 17, severity: "Warning", name: "Fact", kind: axiomKind},
		{
			file: helperFile, line: 4, col: 3, severity: "Warning",
			kind: "This ensures clause is part of a bodyless method.",
		},
		{
			file: "impl.dfy", line: 5, col: 15, severity: severityError, name: "",
			kind: "a refining method is not allowed to add preconditions",
		},
	}
	if got := parseAudit(report); !reflect.DeepEqual(got, want) {
		t.Fatalf("parseAudit = %+v, want %+v", got, want)
	}
}

// movedLine is a line inside the helper module, far below the finding it repeats.
const movedLine = 50

// auditComponent is a component whose helper file holds two modules with a lemma Fact each.
func auditComponent() *component {
	f := &facts{Modules: []factModule{
		{Name: "RunLifecycleModel", File: "runlifecycle.dfy", Line: 1, Col: 1, EndLine: 30, EndCol: 1},
		{Name: "RunLifecycleContracts", File: "runlifecycle_contracts.dfy", Line: 2, Col: 1, EndLine: 20, EndCol: 1},
		{Name: "Other", File: helperFile, Line: 1, Col: 1, EndLine: 3, EndCol: 1},
		{Name: "Helper", File: helperFile, Line: 4, Col: 1, EndLine: movedLine + 1, EndCol: 1},
	}}
	return &component{facts: f, model: &f.Modules[0], contracts: &f.Modules[1]}
}

func TestQualifyUsesTheModuleOfThePosition(t *testing.T) {
	t.Parallel()
	c := auditComponent()
	findings := []finding{
		{file: helperFile, line: 2, col: 17, name: "Fact"},
		{file: helperFile, line: 5, col: 17, name: "Fact"},
		{file: helperFile, line: movedLine, col: 3, name: "Fact"},
	}
	c.qualify(findings)
	got := []string{findings[0].declaration, findings[1].declaration, findings[2].declaration}
	if want := []string{"Other.Fact", "Helper.Fact", "Helper.Fact"}; !slices.Equal(got, want) {
		t.Fatalf("qualify = %q, want %q", got, want)
	}
}

func TestAuditProblems(t *testing.T) {
	t.Parallel()
	fact := finding{file: helperFile, line: 5, col: 18, severity: "Warning", name: "Fact", kind: axiomKind}
	moved := fact
	moved.line = movedLine
	approve := approval{File: helperFile, Declaration: "Helper.Fact", Kind: axiomKind, Reason: "an external fact"}
	cases := []struct {
		name      string
		findings  []finding
		approvals []approval
		want      []checkID
	}{
		{"approved", []finding{fact}, []approval{approve}, nil},
		{"moved_line_keeps_its_approval", []finding{moved}, []approval{approve}, nil},
		{"unapproved", []finding{fact}, nil, []checkID{checkAudit}},
		{"duplicate_needs_two_approvals", []finding{fact, moved}, []approval{approve}, []checkID{checkAudit}},
		{"two_approvals_cover_a_duplicate", []finding{fact, moved}, []approval{approve, approve}, nil},
		{"unused_approval", nil, []approval{approve}, []checkID{checkApproval}},
		{
			"no_reason",
			[]finding{fact},
			[]approval{{File: helperFile, Declaration: "Helper.Fact", Kind: axiomKind}},
			[]checkID{checkApproval, checkAudit},
		},
		{"approval_of_the_model", nil, []approval{{
			File: "runlifecycle.dfy", Declaration: "RunLifecycleModel.Lemma",
			Kind: axiomKind, Reason: "no",
		}}, []checkID{checkApproval}},
		{
			"nameless_finding",
			[]finding{{file: helperFile, line: 1, severity: "Warning", kind: "bodyless"}},
			nil,
			[]checkID{checkAudit},
		},
		{
			"error_finding",
			[]finding{{file: helperFile, line: 1, severity: severityError, name: "Fact", kind: "bad"}},
			[]approval{approve},
			[]checkID{checkApproval, checkAudit},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := auditComponent()
			findings := slices.Clone(tc.findings)
			c.qualify(findings)
			if got := checkIDs(c.auditProblems(findings, tc.approvals)); !slices.Equal(got, tc.want) {
				t.Fatalf("rules %v, want %v", got, tc.want)
			}
		})
	}
}
