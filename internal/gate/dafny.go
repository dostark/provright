package gate

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// dafnyWord is a command or an option of the Dafny tool. The argument vectors are fixed: they
// name only these words, the numbers and paths they take, and the regular .dfy files.
type dafnyWord string

// The Dafny commands and options that the gate passes.
const (
	verbResolve                     dafnyWord = "resolve"
	verbVerify                      dafnyWord = "verify"
	verbAudit                       dafnyWord = "audit"
	verbTranslate                   dafnyWord = "translate"
	targetGo                        dafnyWord = "go"
	optResourceLimit                dafnyWord = "--resource-limit"
	optLogFormat                    dafnyWord = "--log-format"
	optGoModuleName                 dafnyWord = "--go-module-name"
	optNoRuntime                    dafnyWord = "--include-runtime=false"
	optOutput                       dafnyWord = "--output"
	optVersion                      dafnyWord = "--version"
	optPlugin                       dafnyWord = "--plugin"
	optWarnContradictoryAssumptions dafnyWord = "--warn-contradictory-assumptions"
)

// Names.
const (
	pinnedVersion     = "4.11.0"
	versionSeparator  = "+"
	csvLogPrefix      = "csv;LogFileName="
	csvName           = "verify.csv"
	correctnessSuffix = " (correctness)"
	outcomePassed     = "Passed"
	translationSuffix = "-go"
	translationRecord = ".dtr"
	dafnyFolder       = "dafny"
	factsName         = "facts.json"
	pluginSeparator   = ","
)

// Limits.
const (
	defaultResourceLimit = 2_000_000
	reportTailLines      = 5
)

// runner runs the pinned Dafny tool in a component's dafny folder.
type runner struct {
	dafny             string
	plugin            string
	resourceLimit     int
	goModuleName      string
	scratch           string
	warnContradictory bool
	config            gateConfig
}

// result is the output of one Dafny command.
type result struct {
	output string
	code   int
}

func (r *runner) run(ctx context.Context, dir string, args []string) (result, error) {
	// #nosec G204 -- r.dafny is the binary the operator names, and args is a fixed argument vector.
	cmd := exec.CommandContext(ctx, r.dafny, args...)
	cmd.Dir = dir
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return result{output: out.String()}, nil
	case errors.As(err, &exitErr):
		return result{output: out.String(), code: exitErr.ExitCode()}, nil
	default:
		return result{}, fmt.Errorf("run %s: %w", r.dafny, err)
	}
}

// verifyArgs is the argument vector of dafny verify. The csv report names each declaration
// with its outcome.
func (r *runner) verifyArgs(files []string, csvPath string) []string {
	args := append([]string{string(verbVerify)}, files...)
	if r.warnContradictory {
		args = append(args, string(optWarnContradictoryAssumptions))
	}
	return append(args, string(optResourceLimit), strconv.Itoa(r.resourceLimit),
		string(optLogFormat), csvLogPrefix+csvPath)
}

// resolveArgs is the argument vector of dafny resolve with the fact extractor, which writes the
// facts to output. Dafny splits the plugin argument at its first comma.
func (r *runner) resolveArgs(files []string, output string) []string {
	args := append([]string{string(verbResolve)}, files...)
	return append(args, string(optPlugin), r.plugin+pluginSeparator+output)
}

func auditArgs(files []string) []string {
	return append([]string{string(verbAudit)}, files...)
}

// translateArgs is the argument vector of dafny translate go. The runtime is not copied: the
// committed tree imports the pinned runtime module.
func (r *runner) translateArgs(files []string, output string) []string {
	args := append([]string{string(verbTranslate), string(targetGo)}, files...)
	return append(args, string(optGoModuleName), r.goModuleName, string(optNoRuntime),
		string(optResourceLimit), strconv.Itoa(r.resourceLimit), string(optOutput), output)
}

// checkResult holds the problems of one check, the facts and the reports of the Dafny tools.
type checkResult struct {
	problems []problem
	facts    *facts
	audit    string
	csv      string
}

// versionProblems checks that the Dafny binary is the pinned version: the facts and the reports
// of another version can differ.
func (r *runner) versionProblems(ctx context.Context, dir string) ([]problem, error) {
	version, err := r.run(ctx, dir, []string{string(optVersion)})
	if err != nil {
		return nil, err
	}
	firstLine, _, _ := strings.Cut(version.output, "\n")
	got := strings.TrimSpace(firstLine)
	want := r.config.dafnyVersion
	if want == "" {
		want = pinnedVersion
	}
	if got != want && !strings.HasPrefix(got, want+versionSeparator) {
		return []problem{{checkVersion, "", 0, fmt.Sprintf("Dafny %s, want %s", got, want)}}, nil
	}
	return nil, nil
}

// readFacts runs dafny resolve with the fact extractor and reads the facts. Dafny parses every
// file of the folder and every file they include before the extractor runs. When it stops
// earlier, for example at a syntax error or a missing include, there are no facts and its
// report is a structure problem.
func (r *runner) readFacts(ctx context.Context, c *component) (*facts, []problem, error) {
	if strings.ContainsAny(r.scratch, pluginSeparator+" ") {
		return nil, nil, fmt.Errorf("the scratch folder %q holds a comma or a space", r.scratch)
	}
	output := filepath.Join(r.scratch, factsName)
	resolved, err := r.run(ctx, c.dir, r.resolveArgs(c.files, output))
	if err != nil {
		return nil, nil, err
	}
	data, err := os.ReadFile(output) // #nosec G304 -- the facts are in the gate's own scratch folder.
	if errors.Is(err, fs.ErrNotExist) {
		return nil, []problem{{
			checkStructure, "", 0, "dafny resolve stopped before the facts: " + tail(resolved.output),
		}}, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("read the facts: %w", err)
	}
	f, err := decodeFacts(data, c.dir)
	return f, nil, err
}

// prove runs the verifier, the auditor and, for a refining module, the translation and the
// comparison with the committed tree.
func (r *runner) prove(ctx context.Context, c *component, approvals []approval) (checkResult, error) {
	var run checkResult
	coreEnabled := c.config.checkEnabled(checkVerify)
	verifiedCode := 0
	if coreEnabled {
		csvPath := filepath.Join(r.scratch, csvName)
		verified, err := r.run(ctx, c.dir, r.verifyArgs(c.files, csvPath))
		if err != nil {
			return run, err
		}
		verifiedCode = verified.code
		if verified.code != 0 {
			run.problems = append(run.problems, problem{
				checkVerify, "", 0,
				"dafny verify failed: " + tail(verified.output),
			})
		}
		csvData, err := os.ReadFile(csvPath) // #nosec G304 -- the report is in the gate's own scratch folder.
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return run, fmt.Errorf("read the verification report: %w", err)
		}
		run.csv = string(csvData)
		audited, err := r.run(ctx, c.dir, auditArgs(c.files))
		if err != nil {
			return run, err
		}
		run.audit = audited.output
		if audited.code != 0 {
			run.problems = append(run.problems, problem{
				checkAudit, "", 0, fmt.Sprintf("dafny audit exited with %d: %s", audited.code, tail(audited.output)),
			})
		}
		run.problems = append(run.problems, c.reportProblems(run.csv, run.audit, approvals)...)
	}
	if !c.config.generatedEnabled() || c.impl == nil {
		return run, nil
	}
	if coreEnabled && verifiedCode != 0 {
		return run, nil
	}
	generated, err := r.translate(ctx, c)
	run.problems = append(run.problems, generated...)
	return run, err
}

// translate generates the Go of the component in the scratch folder and compares the module
// packages and the translation record with the committed tree next to the dafny folder.
func (r *runner) translate(ctx context.Context, c *component) ([]problem, error) {
	dir, err := filepath.Abs(c.dir)
	if err != nil {
		return nil, fmt.Errorf("resolve the dafny folder: %w", err)
	}
	componentDir := filepath.Dir(dir)
	name := filepath.Base(componentDir)
	out := filepath.Join(r.scratch, name)
	translated, err := r.run(ctx, c.dir, r.translateArgs(c.files, out))
	if err != nil {
		return nil, err
	}
	if translated.code != 0 {
		return []problem{{checkGenerated, "", 0, "dafny translate failed: " + tail(translated.output)}}, nil
	}
	want, _, err := readTree(out+translationSuffix, "", isTranslated)
	if err != nil {
		return nil, err
	}
	have, irregular, err := readTree(componentDir, dafnyFolder, keepAll)
	if err != nil {
		return nil, err
	}
	return append(irregular, compareTrees(want, have)...), nil
}

// keepAll keeps every file of a tree.
func keepAll(string) bool { return true }

// treeProblems checks that a component with no refining module holds nothing beside its dafny
// folder: without a refining module there is no translation to compare a committed tree with.
func (c *component) treeProblems() ([]problem, error) {
	if c.impl != nil {
		return nil, nil
	}
	dir, err := filepath.Abs(c.dir)
	if err != nil {
		return nil, fmt.Errorf("resolve the dafny folder: %w", err)
	}
	have, problems, err := readTree(filepath.Dir(dir), dafnyFolder, keepAll)
	if err != nil {
		return nil, err
	}
	for name := range have {
		problems = append(problems, problem{
			checkGenerated, name, 0, "a component with no refining module holds only its dafny folder",
		})
	}
	return problems, nil
}

// isTranslated keeps the package folders and the translation record of a translation. The
// top-level Go file holds the entry point of a whole program, which the component does not ship.
func isTranslated(name string) bool {
	return strings.Contains(name, "/") || path.Ext(name) == translationRecord
}

// readTree reads the files under dir that keep accepts, through an os.Root, so no read leaves
// it. It skips the top-level folder skip. A file that is not regular is a problem, not a read.
func readTree(dir, skip string, keep func(name string) bool) (map[string]string, []problem, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, nil, fmt.Errorf("open the generated tree: %w", err)
	}
	defer func() { _ = root.Close() }()
	tree := map[string]string{}
	var problems []problem
	err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.IsDir() && name == skip:
			return fs.SkipDir
		case entry.IsDir() || !keep(name):
			return nil
		case !entry.Type().IsRegular():
			problems = append(problems, problem{
				checkGenerated, name, 0, "the committed tree holds a file that is not regular",
			})
			return nil
		}
		data, err := fs.ReadFile(root.FS(), name)
		if err != nil {
			return err
		}
		tree[name] = string(data)
		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("read the generated tree: %w", err)
	}
	return tree, problems, nil
}

func compareTrees(want, have map[string]string) []problem {
	var problems []problem
	for name, data := range want {
		got, ok := have[name]
		switch {
		case !ok:
			problems = append(problems, problem{
				checkGenerated, name, 0,
				"the committed tree lacks this generated file",
			})
		case got != data:
			problems = append(problems, problem{
				checkGenerated, name, 0,
				"the committed file differs from a fresh translation",
			})
		}
	}
	for name := range have {
		if _, ok := want[name]; !ok {
			problems = append(problems, problem{checkGenerated, name, 0, "the translation does not produce this file"})
		}
	}
	return problems
}

// reportProblems checks the reports of dafny verify and dafny audit: every witness is proved,
// and every audit finding has its own approval.
func (c *component) reportProblems(csvReport, auditReport string, approvals []approval) []problem {
	findings := parseAudit(auditReport)
	c.qualify(findings)
	return append(c.witnessProofProblems(csvReport), c.auditProblems(findings, approvals)...)
}

// witnessProofProblems requires a Passed row in the verification report for each witness.
// A bodyless witness has no row: Dafny takes it as an axiom.
func (c *component) witnessProofProblems(report string) []problem {
	outcomes := csvOutcomes(report)
	var problems []problem
	for _, name := range c.witnessNames() {
		if got := outcomes[name]; got != outcomePassed {
			if got == "" {
				got = "no row"
			}
			problems = append(problems, problem{
				checkWitnessProof, c.contracts.File, 0,
				fmt.Sprintf("%s: %s, want %s", name, got, outcomePassed),
			})
		}
	}
	return problems
}

// csvOutcomes maps each declaration of a dafny verify csv report to its outcome.
func csvOutcomes(report string) map[string]string {
	outcomes := map[string]string{}
	records, err := csv.NewReader(strings.NewReader(report)).ReadAll()
	if err != nil {
		return outcomes
	}
	for _, rec := range records {
		if len(rec) < 2 || !strings.HasSuffix(rec[0], correctnessSuffix) {
			continue
		}
		outcomes[strings.TrimSuffix(rec[0], correctnessSuffix)] = rec[1]
	}
	return outcomes
}

// tail returns the last lines of a tool's output.
func tail(output string) string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) > reportTailLines {
		lines = lines[len(lines)-reportTailLines:]
	}
	return strings.Join(lines, " | ")
}
