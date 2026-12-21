package gate

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/dostark/provright/internal/profiles"
)

type diagnosticsCheckRow struct {
	check   string
	profile string
	meaning string
	hint    string
}

var diagnosticsCheckRowRE = regexp.MustCompile("^\\| `([^`]+)` \\| `([^`]+)` \\| (.+) \\| `([^`]+)` \\|$")

func diagnosticsDocText(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "docs", "diagnostics.md"))
	if err != nil {
		t.Fatalf("read docs/diagnostics.md: %v", err)
	}
	return string(data)
}

func diagnosticsMarkdownSection(t *testing.T, doc, heading string) string {
	t.Helper()
	marker := "## " + heading + "\n"
	start := strings.Index(doc, marker)
	if start < 0 {
		t.Fatalf("docs/diagnostics.md has no %q section", marker)
	}
	section := doc[start+len(marker):]
	if end := strings.Index(section, "\n## "); end >= 0 {
		section = section[:end]
	}
	return section
}

func diagnosticsHintRows(t *testing.T) []diagnosticsCheckRow {
	t.Helper()
	section := diagnosticsMarkdownSection(t, diagnosticsDocText(t), "Check hints")
	headerSeen := false
	separatorSeen := false
	var rows []diagnosticsCheckRow
	for _, raw := range strings.Split(section, "\n") {
		line := strings.TrimSpace(raw)
		switch line {
		case "":
			continue
		case "| Check | Profile | Meaning | Hint |":
			headerSeen = true
			continue
		case "| --- | --- | --- | --- |":
			separatorSeen = true
			continue
		}
		if !strings.HasPrefix(line, "|") {
			continue
		}
		match := diagnosticsCheckRowRE.FindStringSubmatch(line)
		if match == nil {
			t.Errorf("docs/diagnostics.md Check hints row %q does not match the documented row shape", line)
			continue
		}
		rows = append(rows, diagnosticsCheckRow{
			check:   match[1],
			profile: match[2],
			meaning: match[3],
			hint:    match[4],
		})
	}
	if !headerSeen {
		t.Error("docs/diagnostics.md Check hints section has no table header")
	}
	if !separatorSeen {
		t.Error("docs/diagnostics.md Check hints section has no table separator")
	}
	return rows
}

func TestDiagnosticsDocCoversAllCheckIDs(t *testing.T) {
	t.Parallel()
	rows := diagnosticsHintRows(t)
	profileIDs := profiles.CheckIDs()
	if len(profileIDs) != 15 {
		t.Fatalf("profiles.CheckIDs() has %d IDs, want 15", len(profileIDs))
	}
	if len(rows) != len(profileIDs) {
		t.Errorf("docs/diagnostics.md Check hints has %d rows, want %d", len(rows), len(profileIDs))
	}
	seen := map[string]bool{}
	for _, row := range rows {
		if seen[row.check] {
			t.Errorf("docs/diagnostics.md Check hints repeats check %q", row.check)
		}
		seen[row.check] = true
		check := profiles.CheckID(row.check)
		if !profiles.IsValidCheckID(check) {
			t.Errorf("docs/diagnostics.md Check hints has unknown check %q", row.check)
			continue
		}
		wantProfile, ok := profiles.ProfileForCheck(check)
		if !ok {
			t.Errorf("profiles.ProfileForCheck(%q) returned no profile", row.check)
			continue
		}
		if row.profile != string(wantProfile) {
			t.Errorf("docs/diagnostics.md check %q profile = %q, want %q", row.check, row.profile, wantProfile)
		}
		if strings.TrimSpace(row.meaning) == "" {
			t.Errorf("docs/diagnostics.md check %q has an empty meaning", row.check)
		}
	}
	for _, id := range profileIDs {
		if !seen[string(id)] {
			t.Errorf("docs/diagnostics.md Check hints is missing check %q", id)
		}
	}
}

func TestDiagnosticsDocMatchesHintTable(t *testing.T) {
	t.Parallel()
	doc := diagnosticsDocText(t)
	rows := diagnosticsHintRows(t)
	if len(rows) != len(hints) {
		t.Errorf("docs/diagnostics.md Check hints has %d rows, Go hints has %d entries", len(rows), len(hints))
	}
	seen := map[string]bool{}
	for _, row := range rows {
		seen[row.check] = true
		check := checkID(row.check)
		want, ok := hints[check]
		if !ok {
			t.Errorf("docs/diagnostics.md Check hints has check %q with no Go hint", row.check)
			continue
		}
		if row.hint != want {
			t.Errorf("docs/diagnostics.md hint for %q = %q, want %q", row.check, row.hint, want)
		}
	}
	for check := range hints {
		if !seen[string(check)] {
			t.Errorf("docs/diagnostics.md Check hints is missing Go hint for %q", check)
		}
	}
	profileSection := diagnosticsMarkdownSection(t, doc, "Profile and configuration errors")
	if !strings.Contains(profileSection, "`"+hintProfileRead+"`") {
		t.Errorf("docs/diagnostics.md Profile and configuration errors lacks backticked read hint %q", hintProfileRead)
	}
	if !strings.Contains(profileSection, "`"+hintProfileDecode+"`") {
		t.Errorf("docs/diagnostics.md Profile and configuration errors lacks backticked decode hint %q", hintProfileDecode)
	}
}
