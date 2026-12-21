// Package gate checks the dafny folder of one formal component as a reference gate. It runs
// dafny resolve with the fact extractor plugin, which writes the tokens and the parse tree that
// Dafny itself read. On those facts it checks the allowed subset, the folder, include, import,
// token, body and witness rules and the canonical lock. Then it runs dafny verify and dafny audit
// with the approved list, and for a refining module a fresh translation that must match the
// committed Go tree. It is a prototype of the formal-layer gate.
//
// Boundary: tool. It reads the dafny folder, the lock and the approved list, runs the pinned
// Dafny binary with the plugin in that folder, writes only to a temporary folder and to standard
// output and standard error.
package gate

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Exit codes.
const (
	exitFailure = 1
	exitUsage   = 2
)

// Names.
const (
	commandCheck   = "check"
	commandDigest  = "digest"
	commandVersion = "version"
	defaultDafny   = "dafny"
	scratchPrefix  = "provright-"
	jsonIndent     = "  "
)

// toolVersion is overridden at release build time with -ldflags -X.
var toolVersion = "0.1.0"

var (
	errUsage = errors.New("usage: provright check [-profile file] -plugin dll [-dafny path] [-lock file] [-approved file] " +
		"[-go-module-name name] [-resource-limit n] <dafny-folder> | provright digest [-profile file] -plugin dll " +
		"[-dafny path] <dafny-folder> | provright version")
	errProblems = errors.New("the formal component breaks the rules above")
)

// options are the inputs of one check.
type options struct {
	dir                    string
	dafny                  string
	plugin                 string
	lockPath               string
	approvedPath           string
	goModuleName           string
	resourceLimit          int
	warnContradictory      bool
	settingsSet            bool
	dafnyVersion           string
	enabledProfiles        map[Profile]bool
	targetBackend          Backend
	modelSuffix            string
	contractsSuffix        string
	implSuffix             string
	requireContractedImpl  bool
	requireFunctionWitness bool
}

func (opts options) config() gateConfig {
	if !opts.settingsSet {
		return defaultGateConfig()
	}
	return gateConfig{
		dafnyVersion:           opts.dafnyVersion,
		enabledProfiles:        opts.enabledProfiles,
		targetBackend:          opts.targetBackend,
		modelSuffix:            opts.modelSuffix,
		contractsSuffix:        opts.contractsSuffix,
		implSuffix:             opts.implSuffix,
		requireContractedImpl:  opts.requireContractedImpl,
		requireFunctionWitness: opts.requireFunctionWitness,
	}
}

func normalizeOptions(opts options) options {
	if opts.settingsSet {
		return opts
	}
	cfg := defaultGateConfig()
	opts.dafnyVersion = cfg.dafnyVersion
	opts.enabledProfiles = cfg.enabledProfiles
	opts.targetBackend = cfg.targetBackend
	opts.modelSuffix = cfg.modelSuffix
	opts.contractsSuffix = cfg.contractsSuffix
	opts.implSuffix = cfg.implSuffix
	opts.requireContractedImpl = cfg.requireContractedImpl
	opts.requireFunctionWitness = cfg.requireFunctionWitness
	return opts
}

// Run runs the formal gate command line and returns the process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if err := dispatch(context.Background(), args, stdout); err != nil {
		_, _ = fmt.Fprintln(stderr, "provright:", err)
		if errors.Is(err, errUsage) {
			return exitUsage
		}
		return exitFailure
	}
	return 0
}

func dispatch(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 0 {
		return errUsage
	}
	if args[0] == commandVersion {
		if len(args) != 1 {
			return errUsage
		}
		_, err := fmt.Fprintf(out, "provright %s\ndafny %s\n", toolVersion, pinnedVersion)
		return err
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	opts := options{}
	flags.StringVar(&opts.dafny, "dafny", defaultDafny, "the pinned Dafny binary")
	flags.StringVar(&opts.plugin, "plugin", "", "the fact extractor plugin, built from the plugin folder")
	flags.StringVar(&opts.lockPath, "lock", "", "a JSON object that maps each locked file to its canonical digest")
	flags.StringVar(&opts.approvedPath, "approved", "", "a JSON list of approved audit findings")
	flags.StringVar(&opts.goModuleName, "go-module-name", "", "the Go package path of the generated tree")
	flags.IntVar(&opts.resourceLimit, "resource-limit", defaultResourceLimit, "the Dafny resource limit per proof")
	var profilePath string
	flags.StringVar(&profilePath, "profile", "", "a strict GateProfile JSON file")
	err := flags.Parse(args[1:])
	if err != nil || flags.NArg() != 1 || opts.plugin == "" {
		return errUsage
	}
	visited := map[string]bool{}
	flags.Visit(func(f *flag.Flag) { visited[f.Name] = true })
	opts.dir = flags.Arg(0)
	opts.settingsSet = true
	if profilePath == "" {
		cfg := defaultGateConfig()
		opts.dafnyVersion = cfg.dafnyVersion
		opts.enabledProfiles = cfg.enabledProfiles
		opts.targetBackend = cfg.targetBackend
		opts.modelSuffix = cfg.modelSuffix
		opts.contractsSuffix = cfg.contractsSuffix
		opts.implSuffix = cfg.implSuffix
		opts.requireContractedImpl = cfg.requireContractedImpl
		opts.requireFunctionWitness = cfg.requireFunctionWitness
	} else {
		data, readErr := os.ReadFile(filepath.Clean(profilePath))
		if readErr != nil {
			return fmt.Errorf("%w: read gate profile: %v; hint: %s", errUsage, readErr, hintProfileRead)
		}
		profile, decodeErr := DecodeGateProfile(data)
		if decodeErr != nil {
			return fmt.Errorf("%w: %v; hint: %s", errUsage, decodeErr, hintProfileDecode)
		}
		opts.dafnyVersion = profile.DafnyVersion
		opts.enabledProfiles = profileSet(profile.Profiles)
		opts.targetBackend = profile.TargetBackend
		opts.modelSuffix = profile.ModelSuffix
		opts.contractsSuffix = profile.ContractsSuffix
		opts.implSuffix = profile.ImplSuffix
		opts.requireContractedImpl = profile.RequireContractedImpl
		opts.requireFunctionWitness = profile.RequireFunctionWitness
		opts.warnContradictory = profile.WarnContradictory
		if !visited["resource-limit"] {
			opts.resourceLimit = profile.ResourceLimit
		}
		if !visited["go-module-name"] {
			opts.goModuleName = profile.GoModuleName
		}
	}
	if opts.resourceLimit <= 0 {
		return errUsage
	}
	switch args[0] {
	case commandCheck:
		result, err := check(ctx, opts)
		if err != nil {
			return err
		}
		return report(out, opts.dir, result.problems)
	case commandDigest:
		return printDigests(ctx, out, opts)
	default:
		return errUsage
	}
}

// check runs every rule on one dafny folder. A folder, version or structure problem stops the
// check: the other rules need the facts and the roles of the modules.
func check(ctx context.Context, opts options) (checkResult, error) {
	opts = normalizeOptions(opts)
	lock, approvals, err := readInputs(opts)
	if err != nil {
		return checkResult{}, err
	}
	return withScratch(opts, func(r *runner) (checkResult, error) {
		c, run, err := prepare(ctx, r, opts.dir)
		if err != nil || c == nil {
			return run, err
		}
		run.problems = append(run.problems, c.staticProblems(lock)...)
		if c.config.generatedEnabled() {
			stray, err := c.treeProblems()
			if err != nil {
				return run, err
			}
			run.problems = append(run.problems, stray...)
			if c.impl != nil && opts.goModuleName == "" {
				return run, fmt.Errorf("%s refines %s: pass -go-module-name", c.impl.Name, c.contracts.Name)
			}
		}
		proved, err := r.prove(ctx, c, approvals)
		proved.problems = append(run.problems, proved.problems...)
		proved.facts = run.facts
		return proved, err
	})
}

// withScratch runs fn with a runner whose scratch folder it removes afterwards.
func withScratch(opts options, fn func(r *runner) (checkResult, error)) (checkResult, error) {
	scratch, err := os.MkdirTemp("", scratchPrefix)
	if err != nil {
		return checkResult{}, fmt.Errorf("make the scratch folder: %w", err)
	}
	defer func() { _ = os.RemoveAll(scratch) }()
	return fn(&runner{
		dafny: opts.dafny, plugin: opts.plugin, resourceLimit: opts.resourceLimit,
		goModuleName: opts.goModuleName, scratch: scratch, warnContradictory: opts.warnContradictory,
		config: opts.config(),
	})
}

// prepare loads the folder, checks the Dafny version, reads the facts and assigns the roles. It
// returns no component when a problem stops the check.
func prepare(ctx context.Context, r *runner, dir string) (*component, checkResult, error) {
	var run checkResult
	c, problems, err := loadComponentWithConfig(dir, r.config)
	if err != nil || len(problems) > 0 {
		run.problems = problems
		return nil, run, err
	}
	if run.problems, err = r.versionProblems(ctx, dir); err != nil || len(run.problems) > 0 {
		return nil, run, err
	}
	f, problems, err := r.readFacts(ctx, c)
	if err != nil || len(problems) > 0 {
		run.problems = problems
		return nil, run, err
	}
	run.facts = f
	if run.problems = c.useFacts(f); len(run.problems) > 0 {
		return nil, run, nil
	}
	return c, run, nil
}

func report(out io.Writer, dir string, problems []problem) error {
	for _, p := range problems {
		if _, err := fmt.Fprintln(out, p); err != nil {
			return fmt.Errorf("write the report: %w", err)
		}
	}
	if len(problems) > 0 {
		return errProblems
	}
	if _, err := fmt.Fprintf(out, "provright ok: %s\n", dir); err != nil {
		return fmt.Errorf("write the report: %w", err)
	}
	return nil
}

// printDigests prints the lock of a dafny folder: the canonical digest of each locked file.
func printDigests(ctx context.Context, out io.Writer, opts options) error {
	opts = normalizeOptions(opts)
	var digests map[string]string
	run, err := withScratch(opts, func(r *runner) (checkResult, error) {
		c, run, err := prepare(ctx, r, opts.dir)
		if c != nil {
			digests = c.digests()
		}
		return run, err
	})
	if err != nil {
		return err
	}
	if digests == nil {
		return report(out, opts.dir, run.problems)
	}
	data, err := json.MarshalIndent(digests, "", jsonIndent)
	if err != nil {
		return fmt.Errorf("encode the lock: %w", err)
	}
	_, err = fmt.Fprintln(out, string(data))
	return err
}

// readInputs reads the lock and the approved list. An empty path reads nothing, and without a lock
// the lock rule checks nothing. A lock of null holds no digest, so every locked file fails.
func readInputs(opts options) (lock map[string]string, approvals []approval, err error) {
	if opts.lockPath != "" {
		if readErr := readJSON(opts.lockPath, &lock); readErr != nil {
			return nil, nil, readErr
		}
		if lock == nil {
			lock = map[string]string{}
		}
	}
	if opts.approvedPath != "" {
		if approvals, err = readApprovals(opts.approvedPath); err != nil {
			return nil, nil, err
		}
	}
	return lock, approvals, nil
}

func readApprovals(path string) ([]approval, error) {
	var approvals []approval
	if err := readJSON(path, &approvals); err != nil {
		return nil, err
	}
	return approvals, nil
}

// readJSON decodes one JSON document and rejects unknown fields and trailing data.
func readJSON(path string, into any) error {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	if dec.More() {
		return fmt.Errorf("decode %s: trailing data", path)
	}
	return nil
}
