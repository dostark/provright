package gate

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Patterns.
var (
	auditLinePattern = regexp.MustCompile(`^(.+?)\((\d+),(\d+)\): (Warning|Error): (.*)$`)
	auditNamePattern = regexp.MustCompile(`^([A-Za-z_?'][A-Za-z0-9_?']*): (.*)$`)
)

// Names.
const (
	mitigationMarker = " Possible mitigation:"
	severityError    = "Error"
)

// approval is one entry of a contract's audit_approved list. The key is the file, the
// module-qualified declaration and the kind; it has no line, so moved code keeps its approval.
type approval struct {
	File        string `json:"file"`
	Declaration string `json:"declaration"`
	Kind        string `json:"kind"`
	Reason      string `json:"reason"`
}

// finding is one line of a dafny audit report.
type finding struct {
	file        string
	line        int
	col         int
	severity    string
	name        string
	declaration string
	kind        string
}

// parseAudit reads the findings of a dafny audit report. Lines without a position, such as
// related locations and the summary, are not findings.
func parseAudit(report string) []finding {
	var findings []finding
	for line := range strings.SplitSeq(report, "\n") {
		match := auditLinePattern.FindStringSubmatch(strings.TrimRight(line, "\r"))
		if match == nil {
			continue
		}
		lineNo, errLine := strconv.Atoi(match[2])
		col, errCol := strconv.Atoi(match[3])
		if errLine != nil || errCol != nil {
			continue
		}
		f := finding{file: match[1], line: lineNo, col: col, severity: match[4], kind: match[5]}
		if named := auditNamePattern.FindStringSubmatch(match[5]); named != nil {
			f.name, f.kind = named[1], named[2]
		}
		if cut := strings.Index(f.kind, mitigationMarker); cut >= 0 {
			f.kind = f.kind[:cut]
		}
		f.kind = strings.TrimSpace(f.kind)
		findings = append(findings, f)
	}
	return findings
}

// qualify sets the module-qualified declaration of each named finding from the module that
// contains its position. In the allowed subset a module holds no module and no type, so the
// module and the bare name that Dafny reports name the declaration. The audit counts columns
// from 0 and the scanner from 1.
func (c *component) qualify(findings []finding) {
	for i := range findings {
		f := &findings[i]
		if f.name == "" {
			continue
		}
		if m := c.facts.moduleAt(f.file, f.line, f.col+1); m != nil {
			f.declaration = m.Name + separator + f.name
		}
	}
}

// auditProblems matches the findings against the approved list. Each entry approves one
// finding. An entry for the model or the abstract module is invalid, so their lemmas and
// witnesses are proved without an assumption.
func (c *component) auditProblems(findings []finding, approvals []approval) []problem {
	usable, problems := c.usableApprovals(approvals)
	for _, f := range findings {
		switch {
		case f.severity == severityError:
			problems = append(problems, problem{checkAudit, f.file, f.line, "dafny audit reports an error: " + f.kind})
		case f.declaration == "":
			problems = append(problems, problem{
				checkAudit, f.file, f.line,
				"the finding names no declaration, so no approval can match it: " + f.kind,
			})
		case !consume(f, approvals, usable):
			problems = append(problems, problem{
				checkAudit, f.file, f.line,
				fmt.Sprintf("%s: %s is not approved", f.declaration, f.kind),
			})
		}
	}
	for i, a := range approvals {
		if usable[i] {
			problems = append(problems, problem{
				checkApproval, a.File, 0,
				fmt.Sprintf("the approval of %s matches no finding", a.Declaration),
			})
		}
	}
	return problems
}

// usableApprovals marks the entries that can approve a finding and reports the others.
func (c *component) usableApprovals(approvals []approval) ([]bool, []problem) {
	var problems []problem
	usable := make([]bool, len(approvals))
	for i, a := range approvals {
		switch {
		case a.Reason == "":
			problems = append(problems, problem{
				checkApproval, a.File, 0,
				fmt.Sprintf("the approval of %s gives no reason", a.Declaration),
			})
		case c.namesContract(a.Declaration):
			problems = append(problems, problem{
				checkApproval, a.File, 0,
				a.Declaration + " is in the model or the abstract module, which take no approval",
			})
		default:
			usable[i] = true
		}
	}
	return usable, problems
}

// consume marks the first usable entry with the finding's key as used and reports whether
// there was one.
func consume(f finding, approvals []approval, usable []bool) bool {
	for i, a := range approvals {
		if usable[i] && a.File == f.file && a.Declaration == f.declaration && a.Kind == f.kind {
			usable[i] = false
			return true
		}
	}
	return false
}

// namesContract reports whether a qualified declaration is in the model or the abstract module.
func (c *component) namesContract(declaration string) bool {
	for _, m := range []*factModule{c.model, c.contracts} {
		if strings.HasPrefix(declaration, m.Name+separator) {
			return true
		}
	}
	return false
}
