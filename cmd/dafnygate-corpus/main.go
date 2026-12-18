// Command dafnygate-corpus runs the black-box conformance corpus against an
// external gate command.
//
// Boundary: tool. It reads a validated corpus, materializes each selected case
// into an isolated temporary directory, executes the gate with an explicit argv
// and no shell, prints mismatch or JSON summary output, and removes all
// temporary case directories before returning.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/dostark/dafnygate/internal/corpus"
	"github.com/dostark/dafnygate/internal/profiles"
)

const (
	defaultParallel      = 1
	commandName          = "dafnygate-corpus"
	placeholderDafnyDir  = "{dafny_dir}"
	placeholderLock      = "{lock}"
	placeholderApproved  = "{approved}"
	placeholderComponent = "{component}"
	allProfilesCSV       = "core-soundness,lock-canonicalization,subset-pure,codegen-go"
)

var placeholderPattern = regexp.MustCompile(`\{[0-9A-Za-z_]+\}`)

type config struct {
	corpusPath string
	profiles   map[profiles.Profile]bool
	gateCmd    string
	gateArgs   []string
	parallel   int
	jsonOutput bool
	skipLive   bool
}

type repeatedStrings []string

func (r *repeatedStrings) String() string { return strings.Join(*r, " ") }

func (r *repeatedStrings) Set(value string) error {
	*r = append(*r, value)
	return nil
}

type selectedCase struct {
	id       string
	manifest corpus.CaseManifest
}

// Result is one conformance case result in the JSON summary schema.
type Result struct {
	ID           string   `json:"id"`
	Profiles     []string `json:"profiles"`
	AttackClass  string   `json:"attack_class"`
	Expected     string   `json:"expected"`
	ObservedExit int      `json:"observed_exit"`
	Passed       bool     `json:"passed"`
	Error        *string  `json:"error"`
}

// Summary is the JSON summary schema printed by --json.
type Summary struct {
	Total   int      `json:"total"`
	Passed  int      `json:"passed"`
	Failed  int      `json:"failed"`
	Results []Result `json:"results"`
}

func main() {
	os.Exit(Run(os.Args[1:], os.Stdout, os.Stderr))
}

// Run runs the conformance runner command line and returns the process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	cfg, err := parseArgs(args)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, commandName+":", err)
		return 2
	}
	return runCorpus(context.Background(), cfg, stdout, stderr)
}

func parseArgs(args []string) (config, error) {
	flags := flag.NewFlagSet(commandName, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var (
		corpusPath  string
		profilesCSV string
		gateCmd     string
		gateArgs    repeatedStrings
		parallel    int
		jsonOutput  bool
		skipLive    bool
	)
	flags.StringVar(&corpusPath, "corpus", "", "validated corpus directory or .tar.gz")
	flags.StringVar(&profilesCSV, "profiles", allProfilesCSV, "comma-separated profile subset")
	flags.StringVar(&gateCmd, "gate-cmd", "", "external gate command path")
	flags.Var(&gateArgs, "gate-arg", "one gate argv template; repeatable")
	flags.IntVar(&parallel, "parallel", defaultParallel, "maximum concurrent cases")
	flags.BoolVar(&jsonOutput, "json", false, "print the JSON summary schema")
	flags.BoolVar(&skipLive, "skip-live", false, "skip cases with requires_live true")
	if err := flags.Parse(args); err != nil {
		return config{}, err
	}
	if flags.NArg() != 0 {
		return config{}, fmt.Errorf("unexpected positional arguments: %v", flags.Args())
	}
	if corpusPath == "" {
		return config{}, errors.New("--corpus is required")
	}
	if gateCmd == "" {
		return config{}, errors.New("--gate-cmd is required")
	}
	if parallel <= 0 {
		return config{}, fmt.Errorf("--parallel must be positive, got %d", parallel)
	}
	selectedProfiles, err := parseProfiles(profilesCSV)
	if err != nil {
		return config{}, err
	}
	for _, arg := range gateArgs {
		for _, match := range placeholderPattern.FindAllString(arg, -1) {
			if !slices.Contains([]string{placeholderDafnyDir, placeholderLock, placeholderApproved, placeholderComponent}, match) {
				return config{}, fmt.Errorf("unknown placeholder %q in --gate-arg", match)
			}
		}
	}
	if strings.ContainsRune(gateCmd, os.PathSeparator) && !filepath.IsAbs(gateCmd) {
		resolved, err := filepath.Abs(gateCmd)
		if err != nil {
			return config{}, fmt.Errorf("resolve --gate-cmd: %w", err)
		}
		gateCmd = resolved
	}
	return config{
		corpusPath: corpusPath,
		profiles:   selectedProfiles,
		gateCmd:    gateCmd,
		gateArgs:   append([]string(nil), gateArgs...),
		parallel:   parallel,
		jsonOutput: jsonOutput,
		skipLive:   skipLive,
	}, nil
}

func parseProfiles(raw string) (map[profiles.Profile]bool, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, errors.New("--profiles must be non-empty")
	}
	selected := map[profiles.Profile]bool{}
	for _, part := range strings.Split(raw, ",") {
		name := profiles.Profile(strings.TrimSpace(part))
		if name == "" {
			return nil, errors.New("--profiles contains an empty profile")
		}
		if !profiles.IsValidProfile(name) {
			return nil, fmt.Errorf("--profiles contains unknown profile %q", name)
		}
		if selected[name] {
			return nil, fmt.Errorf("--profiles contains duplicate profile %q", name)
		}
		selected[name] = true
	}
	return selected, nil
}

func runCorpus(ctx context.Context, cfg config, stdout, stderr io.Writer) int {
	root, cleanup, err := corpus.LoadCorpus(cfg.corpusPath)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, commandName+":", err)
		return 2
	}
	defer cleanup()
	selected, err := selectCases(root, cfg)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, commandName+":", err)
		return 2
	}
	results := make([]Result, len(selected))
	sem := make(chan struct{}, cfg.parallel)
	var wg sync.WaitGroup
	for i, item := range selected {
		wg.Add(1)
		sem <- struct{}{}
		go func(index int, item selectedCase) {
			defer wg.Done()
			defer func() { <-sem }()
			results[index] = executeCase(ctx, root, cfg, item)
		}(i, item)
	}
	wg.Wait()
	summary := Summary{Total: len(results), Results: results}
	if summary.Results == nil {
		summary.Results = []Result{}
	}
	for _, result := range results {
		if result.Passed {
			summary.Passed++
		} else {
			summary.Failed++
		}
	}
	if cfg.jsonOutput {
		data, err := json.Marshal(summary)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, commandName+":", err)
			return 1
		}
		if _, err := fmt.Fprintln(stdout, string(data)); err != nil {
			_, _ = fmt.Fprintln(stderr, commandName+":", err)
			return 1
		}
	} else {
		for _, result := range results {
			if result.Passed {
				continue
			}
			line := fmt.Sprintf("FAIL %s: profiles=%s attack_class=%s expected=%s observed_exit=%d",
				result.ID, strings.Join(result.Profiles, ","), result.AttackClass, result.Expected, result.ObservedExit)
			if result.Error != nil {
				line += " error=" + *result.Error
			}
			if _, err := fmt.Fprintln(stdout, line); err != nil {
				_, _ = fmt.Fprintln(stderr, commandName+":", err)
				return 1
			}
		}
	}
	if summary.Failed > 0 {
		return 1
	}
	return 0
}

func selectCases(root string, cfg config) ([]selectedCase, error) {
	entries, err := os.ReadDir(filepath.Join(root, "cases"))
	if err != nil {
		return nil, fmt.Errorf("read corpus cases: %w", err)
	}
	var selected []selectedCase
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, "cases", entry.Name(), "case.json"))
		if err != nil {
			return nil, fmt.Errorf("read case %s manifest: %w", entry.Name(), err)
		}
		manifest, err := corpus.DecodeCaseManifest(data)
		if err != nil {
			return nil, fmt.Errorf("decode case %s manifest: %w", entry.Name(), err)
		}
		if !allProfilesSelected(manifest.Profiles, cfg.profiles) {
			continue
		}
		if cfg.skipLive && manifest.RequiresLive {
			continue
		}
		selected = append(selected, selectedCase{id: entry.Name(), manifest: manifest})
	}
	sort.Slice(selected, func(i, j int) bool { return selected[i].id < selected[j].id })
	return selected, nil
}

func allProfilesSelected(caseProfiles []corpus.Profile, selected map[profiles.Profile]bool) bool {
	for _, profile := range caseProfiles {
		if !selected[profile] {
			return false
		}
	}
	return true
}

func executeCase(ctx context.Context, root string, cfg config, item selectedCase) Result {
	result := Result{
		ID:          item.id,
		Profiles:    manifestProfiles(item.manifest),
		AttackClass: item.manifest.AttackClass,
		Expected:    string(item.manifest.Expected),
	}
	materialized, cleanup, err := corpus.MaterializeCase(root, item.id)
	if err != nil {
		message := err.Error()
		result.ObservedExit = -1
		result.Error = &message
		return result
	}
	defer cleanup()
	args := substituteArgs(cfg.gateArgs, materialized, item.manifest.Base)
	cmd := exec.CommandContext(ctx, cfg.gateCmd, args...)
	cmd.Dir = materialized.Component
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	err = cmd.Run()
	observed := 0
	var runError *string
	if err != nil {
		var exitErr *exec.ExitError
		switch {
		case errors.As(err, &exitErr) && exitErr.ExitCode() >= 0:
			observed = exitErr.ExitCode()
		case errors.As(err, &exitErr):
			observed = -1
			message := "terminated by signal: " + err.Error()
			runError = &message
		default:
			observed = -1
			message := "command start failed: " + err.Error()
			runError = &message
		}
	}
	result.ObservedExit = observed
	result.Error = runError
	result.Passed = runError == nil &&
		((item.manifest.Expected == corpus.VerdictAllow && observed == 0) ||
			(item.manifest.Expected == corpus.VerdictReject && observed != 0))
	return result
}

func manifestProfiles(manifest corpus.CaseManifest) []string {
	out := make([]string, len(manifest.Profiles))
	for i, profile := range manifest.Profiles {
		out[i] = string(profile)
	}
	return out
}

func substituteArgs(templates []string, materialized corpus.MaterializedCase, component string) []string {
	replacer := strings.NewReplacer(
		placeholderDafnyDir, materialized.DafnyDir,
		placeholderLock, materialized.Lock,
		placeholderApproved, materialized.Approved,
		placeholderComponent, component,
	)
	out := make([]string, len(templates))
	for i, template := range templates {
		out[i] = replacer.Replace(template)
	}
	return out
}
