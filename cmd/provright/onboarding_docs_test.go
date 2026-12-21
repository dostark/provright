package main

import (
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode"
)

const (
	diagnosticsDocPath    = "docs/diagnostics.md"
	gettingStartedDocPath = "docs/getting-started.md"
	readmeDocPath         = "README.md"
)

var onboardingPublicDocs = []string{readmeDocPath, gettingStartedDocPath, diagnosticsDocPath, onboardingReadmePath}

const (
	onboardingSourceCheckCommand = `go run ./cmd/provright check \
  -profile examples/onboarding/profile.json \
  -lock examples/onboarding/lock.json \
  -plugin "$PWD/.build/provright-plugin/FormalGateFacts.dll" \
  -dafny "$HOME/.local/dafny/current/dafny" \
  examples/onboarding/counter/dafny`

	onboardingDigestCommand = `go run ./cmd/provright digest \
  -profile examples/onboarding/profile.json \
  -plugin "$PWD/.build/provright-plugin/FormalGateFacts.dll" \
  -dafny "$HOME/.local/dafny/current/dafny" \
  examples/onboarding/counter/dafny > examples/onboarding/lock.json`

	onboardingReleaseCheckCommand = `./provright check \
  -plugin "/path/to/FormalGateFacts.dll" \
  -dafny "$HOME/.local/dafny/current/dafny" \
  -lock /path/to/runlifecycle.lock.json \
  /path/to/runlifecycle/dafny`

	onboardingTranslateCommand = `work="$(mktemp -d)"
(cd examples/onboarding/counter/dafny && \
  "$HOME/.local/dafny/current/dafny" translate go \
    counter.dfy counter_contracts.dfy counter_impl.dfy \
    --go-module-name example.com/provright/examples/counter \
    --include-runtime=false --resource-limit 2000000 \
    --output "$work/counter")
mkdir -p examples/onboarding/counter/CounterModel \
  examples/onboarding/counter/CounterImpl
cp "$work/counter-go/CounterModel/CounterModel.go" \
  examples/onboarding/counter/CounterModel/CounterModel.go
cp "$work/counter-go/CounterImpl/CounterImpl.go" \
  examples/onboarding/counter/CounterImpl/CounterImpl.go
cp "$work/counter-go/counter-go.dtr" \
  examples/onboarding/counter/counter-go.dtr
rm -rf "$work"`
)

type onboardingDocCommand struct {
	doc        string
	prefix     string
	subcommand string
	flags      map[string]string
	rawFlags   map[string]string
	normalized string
}

func onboardingDocText(t *testing.T, rel string) string {
	t.Helper()
	return readOnboardingFile(t, rel)
}

var markdownFenceRE = regexp.MustCompile("(?s)```[^\n]*\n(.*?)```")

func normalizeMarkdownCodeSnippet(snippet string) string {
	joined := strings.NewReplacer("\\\r\n", " ", "\\\n", " ").Replace(snippet)
	return strings.Join(strings.Fields(joined), " ")
}

func markdownNormalizedBlocks(markdown string) []string {
	matches := markdownFenceRE.FindAllStringSubmatch(markdown, -1)
	blocks := make([]string, 0, len(matches))
	for _, match := range matches {
		blocks = append(blocks, normalizeMarkdownCodeSnippet(match[1]))
	}
	return blocks
}

func hasMarkdownBlock(markdown, snippet string) bool {
	want := normalizeMarkdownCodeSnippet(snippet)
	for _, block := range markdownNormalizedBlocks(markdown) {
		if block == want {
			return true
		}
	}
	return false
}

func markdownShellCommands(markdown string) []string {
	matches := markdownFenceRE.FindAllStringSubmatch(markdown, -1)
	var commands []string
	for _, match := range matches {
		var current string
		for _, raw := range strings.Split(match[1], "\n") {
			line := strings.TrimSpace(raw)
			if current == "" && (line == "" || strings.HasPrefix(line, "#")) {
				continue
			}
			if strings.HasSuffix(line, "\\") {
				line = strings.TrimSpace(strings.TrimSuffix(line, "\\"))
				if current == "" {
					current = line
				} else {
					current += " " + line
				}
				continue
			}
			if current != "" {
				line = current + " " + line
				current = ""
			}
			if line = strings.Join(strings.Fields(line), " "); line != "" {
				commands = append(commands, line)
			}
		}
		if current != "" {
			commands = append(commands, strings.Join(strings.Fields(current), " "))
		}
	}
	return commands
}

func onboardingProvrightCommands(t *testing.T, rel string) []onboardingDocCommand {
	t.Helper()
	var commands []onboardingDocCommand
	for _, line := range markdownShellCommands(onboardingDocText(t, rel)) {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		cmd := onboardingDocCommand{
			doc:        rel,
			flags:      map[string]string{},
			rawFlags:   map[string]string{},
			normalized: line,
		}
		var rest []string
		switch {
		case len(fields) >= 3 && fields[0] == "go" && fields[1] == "run" && fields[2] == "./cmd/provright":
			cmd.prefix = "go run ./cmd/provright"
			rest = fields[3:]
		case fields[0] == "./provright":
			cmd.prefix = "./provright"
			rest = fields[1:]
		case fields[0] == "provright":
			if len(fields) > 1 && fields[1] == "ok:" {
				continue
			}
			cmd.prefix = "provright"
			rest = fields[1:]
		default:
			continue
		}
		if len(rest) == 0 {
			commands = append(commands, cmd)
			continue
		}
		cmd.subcommand = rest[0]
		rest = rest[1:]
		for i := 0; i < len(rest); i++ {
			token := rest[i]
			if token == ">" || token == ">>" {
				break
			}
			if !strings.HasPrefix(token, "-") {
				continue
			}
			name := strings.TrimPrefix(token, "-")
			raw := ""
			if i+1 < len(rest) {
				raw = rest[i+1]
				i++
			}
			cmd.rawFlags[name] = raw
			cmd.flags[name] = strings.Trim(raw, "\"'")
		}
		commands = append(commands, cmd)
	}
	return commands
}

func TestGettingStartedDocReferencesExamplePaths(t *testing.T) {
	readme := onboardingDocText(t, readmeDocPath)
	guide := onboardingDocText(t, gettingStartedDocPath)
	sample := onboardingDocText(t, onboardingReadmePath)
	required := []string{
		"examples/onboarding/profile.json",
		"examples/onboarding/lock.json",
		"examples/onboarding/counter/dafny/counter.dfy",
		"examples/onboarding/counter/dafny/counter_contracts.dfy",
		"examples/onboarding/counter/dafny/counter_impl.dfy",
		"examples/onboarding/counter/CounterModel/CounterModel.go",
		"examples/onboarding/counter/CounterImpl/CounterImpl.go",
		"examples/onboarding/counter/counter-go.dtr",
		"examples/onboarding/README.md",
		"docs/getting-started.md",
		"README.md",
	}
	docs := []struct {
		name string
		text string
	}{
		{name: gettingStartedDocPath, text: guide},
		{name: onboardingReadmePath, text: sample},
	}
	for _, doc := range docs {
		for _, rel := range required {
			if !strings.Contains(doc.text, rel) {
				t.Errorf("%s does not reference %s", doc.name, rel)
			}
		}
	}
	if !strings.Contains(readme, gettingStartedDocPath) {
		t.Errorf("%s does not reference %s", readmeDocPath, gettingStartedDocPath)
	}
	root := repoRootForGate(t)
	for _, rel := range required {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Errorf("referenced path %s does not exist: %v", rel, err)
		}
	}
}

func TestGettingStartedDocUsesExistingFlags(t *testing.T) {
	allowedSubcommands := map[string]bool{"check": true, "digest": true, "version": true}
	allowedFlags := map[string]bool{
		"profile":        true,
		"plugin":         true,
		"dafny":          true,
		"lock":           true,
		"approved":       true,
		"go-module-name": true,
		"resource-limit": true,
	}
	for _, rel := range []string{gettingStartedDocPath, onboardingReadmePath} {
		commands := onboardingProvrightCommands(t, rel)
		if len(commands) == 0 {
			t.Errorf("%s documents no provright commands", rel)
		}
		for _, cmd := range commands {
			if !allowedSubcommands[cmd.subcommand] {
				t.Errorf("%s documents unsupported subcommand %q in %q", rel, cmd.subcommand, cmd.normalized)
			}
			for flag := range cmd.flags {
				if !allowedFlags[flag] {
					t.Errorf("%s documents unsupported flag -%s in %q", rel, flag, cmd.normalized)
				}
			}
		}
	}

	guide := onboardingDocText(t, gettingStartedDocPath)
	sample := onboardingDocText(t, onboardingReadmePath)
	for _, tc := range []struct {
		name    string
		command string
	}{
		{name: "source check", command: onboardingSourceCheckCommand},
		{name: "digest", command: onboardingDigestCommand},
		{name: "translate go", command: onboardingTranslateCommand},
	} {
		if !hasMarkdownBlock(guide, tc.command) {
			t.Errorf("%s does not contain the exact %s command block", gettingStartedDocPath, tc.name)
		}
		if !hasMarkdownBlock(sample, tc.command) {
			t.Errorf("%s does not contain the exact %s command block", onboardingReadmePath, tc.name)
		}
	}
	if !hasMarkdownBlock(guide, onboardingReleaseCheckCommand) {
		t.Errorf("%s does not contain the exact release-download check command block", gettingStartedDocPath)
	}
	for _, want := range []string{
		"provright ok: examples/onboarding/counter/dafny",
		"provright ok: /path/to/runlifecycle/dafny",
	} {
		if !strings.Contains(guide, want) {
			t.Errorf("%s does not state expected success line %q", gettingStartedDocPath, want)
		}
	}
	if !strings.Contains(sample, "provright ok: examples/onboarding/counter/dafny") {
		t.Errorf("%s does not state expected success line %q", onboardingReadmePath, "provright ok: examples/onboarding/counter/dafny")
	}
}

func TestGettingStartedDocPinnedPrerequisites(t *testing.T) {
	guide := onboardingDocText(t, gettingStartedDocPath)
	for _, want := range []string{
		"goimports@v0.53.0",
		"go install golang.org/x/tools/cmd/goimports@v0.53.0",
		`"$(go env GOPATH)/bin"`,
		"command -v goimports",
		"1.27.5",
		"8.0.415",
		"8.0.21",
		"4.11.0",
		".build/provright-plugin",
	} {
		if !strings.Contains(guide, want) {
			t.Errorf("%s lacks pinned prerequisite %q", gettingStartedDocPath, want)
		}
	}
}

func TestGettingStartedDocPluginPathIsAbsolute(t *testing.T) {
	for _, rel := range []string{gettingStartedDocPath, onboardingReadmePath} {
		text := onboardingDocText(t, rel)
		for _, forbidden := range []string{"-plugin .build/", "-plugin ../"} {
			if strings.Contains(text, forbidden) {
				t.Errorf("%s contains repository-relative plugin path %q", rel, forbidden)
			}
		}
		commands := onboardingProvrightCommands(t, rel)
		if len(commands) == 0 {
			t.Errorf("%s documents no provright commands", rel)
		}
		for _, cmd := range commands {
			if cmd.subcommand == "version" {
				continue
			}
			plugin, ok := cmd.flags["plugin"]
			if !ok {
				t.Errorf("%s command %q lacks -plugin", rel, cmd.normalized)
				continue
			}
			switch cmd.prefix {
			case "go run ./cmd/provright":
				if cmd.rawFlags["plugin"] != `"$PWD/.build/provright-plugin/FormalGateFacts.dll"` || plugin != "$PWD/.build/provright-plugin/FormalGateFacts.dll" {
					t.Errorf("%s source-checkout command uses -plugin %s, want -plugin %q", rel, cmd.rawFlags["plugin"], `"$PWD/.build/provright-plugin/FormalGateFacts.dll"`)
				}
			case "./provright":
				if cmd.rawFlags["plugin"] != `"/path/to/FormalGateFacts.dll"` || plugin != "/path/to/FormalGateFacts.dll" {
					t.Errorf("%s download command uses -plugin %s, want absolute placeholder %q", rel, cmd.rawFlags["plugin"], `"/path/to/FormalGateFacts.dll"`)
				}
			default:
				if !strings.HasPrefix(plugin, "/") {
					t.Errorf("%s command uses non-absolute -plugin %q", rel, plugin)
				}
			}
			dafny, ok := cmd.flags["dafny"]
			if !ok {
				t.Errorf("%s command %q lacks -dafny", rel, cmd.normalized)
				continue
			}
			if !strings.HasPrefix(dafny, "$HOME/") && !strings.HasPrefix(dafny, "/") {
				t.Errorf("%s command uses non-absolute -dafny %q", rel, dafny)
			}
		}
	}
	guide := strings.ToLower(onboardingDocText(t, gettingStartedDocPath))
	for _, want := range []string{"working directory", "component's `dafny` folder", "absolute"} {
		if !strings.Contains(guide, want) {
			t.Errorf("%s does not explain the Dafny working-directory reason for absolute paths (%q missing)", gettingStartedDocPath, want)
		}
	}
}

func TestGettingStartedDocReleaseDownloadPath(t *testing.T) {
	guide := onboardingDocText(t, gettingStartedDocPath)
	for _, want := range []string{
		"provright-<version>-<os>-<arch>.tar.gz",
		"provright-plugin-<version>-dafny4.11.0.tar.gz",
		"provright-corpus-<version>.tar.gz",
		"base/runlifecycle/dafny",
		"base/runlifecycle/lock.json",
		"cp -R base/runlifecycle/dafny runlifecycle/dafny",
		"runlifecycle.lock.json",
		"Windows is not a published release host",
	} {
		if !strings.Contains(guide, want) {
			t.Errorf("%s lacks release-download contract %q", gettingStartedDocPath, want)
		}
	}
	lower := strings.ToLower(guide)
	for _, want := range []string{"plain", "outside the component"} {
		if !strings.Contains(lower, want) {
			t.Errorf("%s does not explain release-download layout requirement %q", gettingStartedDocPath, want)
		}
	}
	found := false
	for _, cmd := range onboardingProvrightCommands(t, gettingStartedDocPath) {
		if cmd.prefix != "./provright" || cmd.subcommand != "check" {
			continue
		}
		found = true
		if _, ok := cmd.flags["profile"]; ok {
			t.Errorf("release-download check command must omit -profile: %q", cmd.normalized)
		}
		if cmd.flags["plugin"] != "/path/to/FormalGateFacts.dll" {
			t.Errorf("release-download check command uses -plugin %q, want absolute placeholder", cmd.flags["plugin"])
		}
	}
	if !found {
		t.Errorf("%s does not document a ./provright check release-download command", gettingStartedDocPath)
	}
}

func TestREADMEQuickStartLinksGettingStarted(t *testing.T) {
	readme := onboardingDocText(t, readmeDocPath)
	const quickStart = "## Quick start\n"
	start := strings.Index(readme, quickStart)
	if start < 0 {
		t.Fatalf("%s has no Quick start section", readmeDocPath)
	}
	section := readme[start+len(quickStart):]
	if end := strings.Index(section, "\n## "); end >= 0 {
		section = section[:end]
	}
	linkRE := regexp.MustCompile(`\[[^\]]*\]\(([^)\s]+)`)
	found := false
	for _, match := range linkRE.FindAllStringSubmatch(section, -1) {
		target := match[1]
		if file, _, ok := strings.Cut(target, "#"); ok {
			target = file
		}
		if target == gettingStartedDocPath {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("%s Quick start section does not link %s", readmeDocPath, gettingStartedDocPath)
	}
	if _, err := os.Stat(filepath.Join(repoRootForGate(t), filepath.FromSlash(gettingStartedDocPath))); err != nil {
		t.Errorf("README Quick start link target %s does not exist: %v", gettingStartedDocPath, err)
	}
}

func TestOnboardingDocsNoInternalIdentifiers(t *testing.T) {
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`(?i)phase\s*-?\s*\d{3}`),
		regexp.MustCompile(`(?i)GAP-\d{3}`),
		regexp.MustCompile(`(?i)AC-006`),
		regexp.MustCompile(`(?i)DG-OD-\d+`),
	}
	for _, rel := range onboardingPublicDocs {
		text := onboardingDocText(t, rel)
		for _, pattern := range patterns {
			if matches := pattern.FindAllString(text, -1); len(matches) > 0 {
				t.Errorf("%s contains internal identifier(s) %v matching %s", rel, matches, pattern)
			}
		}
	}
}

func TestOnboardingDocsNoMachineSpecificPaths(t *testing.T) {
	forbidden := []string{"/home/", "/Users/", `C:\`, "/tmp/opencode", "BEGIN PRIVATE KEY"}
	for _, rel := range onboardingPublicDocs {
		text := onboardingDocText(t, rel)
		for _, want := range forbidden {
			if strings.Contains(text, want) {
				t.Errorf("%s contains forbidden machine-specific path or secret marker %q", rel, want)
			}
		}
	}
}

var (
	markdownLinkRE    = regexp.MustCompile(`\[[^\]]*\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)
	markdownHeadingRE = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*#*\s*$`)
)

func slugifyMarkdownHeading(heading string) string {
	var b strings.Builder
	pendingSpace := false
	for _, r := range strings.ToLower(heading) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_':
			if pendingSpace && b.Len() > 0 {
				b.WriteByte('-')
			}
			pendingSpace = false
			b.WriteRune(r)
		case unicode.IsSpace(r):
			pendingSpace = true
		}
	}
	return b.String()
}

func markdownHeadingSlugs(markdown string) map[string]bool {
	slugs := map[string]bool{}
	counts := map[string]int{}
	inFence := false
	for _, raw := range strings.Split(markdown, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		match := markdownHeadingRE.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		base := slugifyMarkdownHeading(match[2])
		if base == "" {
			continue
		}
		slug := base
		if count := counts[base]; count > 0 {
			slug = fmt.Sprintf("%s-%d", base, count)
		}
		counts[base]++
		slugs[slug] = true
	}
	return slugs
}

func TestOnboardingDocsRelativeLinksResolve(t *testing.T) {
	root := repoRootForGate(t)
	for _, rel := range onboardingPublicDocs {
		text := onboardingDocText(t, rel)
		for _, match := range markdownLinkRE.FindAllStringSubmatch(text, -1) {
			raw := strings.TrimSpace(match[1])
			if strings.HasPrefix(raw, "<") && strings.HasSuffix(raw, ">") {
				raw = raw[1 : len(raw)-1]
			}
			if raw == "" ||
				strings.Contains(raw, "://") ||
				strings.HasPrefix(raw, "mailto:") ||
				strings.HasPrefix(raw, "tel:") ||
				strings.HasPrefix(raw, "//") ||
				strings.HasPrefix(raw, "/") {
				continue
			}
			filePart, anchorPart, hasAnchor := strings.Cut(raw, "#")
			targetRel := rel
			if filePart != "" {
				decoded, err := url.PathUnescape(filePart)
				if err != nil {
					t.Errorf("%s: link %q has invalid path escaping: %v", rel, raw, err)
					continue
				}
				targetRel = path.Clean(path.Join(path.Dir(rel), decoded))
			}
			if targetRel == ".." || strings.HasPrefix(targetRel, "../") {
				t.Errorf("%s: relative link %q escapes the repository", rel, raw)
				continue
			}
			targetPath := filepath.Join(root, filepath.FromSlash(targetRel))
			info, err := os.Stat(targetPath)
			if err != nil {
				t.Errorf("%s: relative link %q target %s does not exist: %v", rel, raw, targetRel, err)
				continue
			}
			if !hasAnchor || anchorPart == "" {
				continue
			}
			if info.IsDir() {
				t.Errorf("%s: link %q uses an anchor on directory %s", rel, raw, targetRel)
				continue
			}
			anchor, err := url.PathUnescape(anchorPart)
			if err != nil {
				t.Errorf("%s: link %q has invalid anchor escaping: %v", rel, raw, err)
				continue
			}
			data, err := os.ReadFile(targetPath)
			if err != nil {
				t.Errorf("%s: read anchor target %s: %v", rel, targetRel, err)
				continue
			}
			if !markdownHeadingSlugs(string(data))[anchor] {
				t.Errorf("%s: link %q anchor #%s does not match a heading slug in %s", rel, raw, anchor, targetRel)
			}
		}
	}
}
