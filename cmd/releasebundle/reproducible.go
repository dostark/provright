package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

const (
	reproducibleReportSchemaVersion = 1
	reproducibleTempPrefix          = "provright-reproducible-"
	pinnedGoVersion                 = "go1.27.5"
	pinnedDotnetSDKVersion          = "8.0.415"
	pinnedDotnetRuntimeVersion      = "8.0.21"
)

type assemblyDigest struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
}

var pinnedDafnyAssemblies = []assemblyDigest{
	{Name: "Boogie.BaseTypes.dll", SHA256: "e70be3b6097d638f00b5a5c7d54e0bc385c06eb53bdc43af16d9016bf6d836c7"},
	{Name: "Boogie.Core.dll", SHA256: "51b260f8f0b8983d258dbb339eadc367b81014b764f4b52e8c910caecec9239b"},
	{Name: "DafnyCore.dll", SHA256: "6911a615966a3cfbcf81a43c3b8e9706cc1509fe64880dd5ba24307492d5c2ea"},
}

type pluginBuildInputs struct {
	DotnetSDKVersion     string           `json:"dotnet_sdk_version"`
	DotnetRuntimeVersion string           `json:"dotnet_runtime_version"`
	DafnyVersion         string           `json:"dafny_version"`
	DafnyAssemblies      []assemblyDigest `json:"dafny_assemblies"`
}

type pluginBuildResult struct {
	DLLPath   string
	DLLSHA256 string
	Inputs    pluginBuildInputs
}

type pluginBuilder func(workRoot, pluginSource, dafnyHome string) (pluginBuildResult, error)

type reproducibleConfig struct {
	Version         string
	Tag             string
	OutDir          string
	SourceDateEpoch int64
	CorpusDir       string
	ModuleRoot      string
	PluginSource    string
	DafnyHome       string
	ReportPath      string
	SourceRevision  string
	fixtureMode     bool
}

type artifactDigest struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
}

type binaryDigest struct {
	Host   string `json:"host"`
	Binary string `json:"binary"`
	SHA256 string `json:"sha256"`
}

type pluginDigest struct {
	DLL    string `json:"dll"`
	SHA256 string `json:"sha256"`
}

type buildInputs struct {
	Version              string           `json:"version"`
	Tag                  string           `json:"tag"`
	SourceRevision       string           `json:"source_revision"`
	SourceDateEpoch      int64            `json:"source_date_epoch"`
	GoVersion            string           `json:"go_version"`
	GoBuildFlags         []string         `json:"go_build_flags"`
	TargetHosts          []string         `json:"target_hosts"`
	DotnetSDKVersion     string           `json:"dotnet_sdk_version"`
	DotnetRuntimeVersion string           `json:"dotnet_runtime_version"`
	DafnyVersion         string           `json:"dafny_version"`
	DafnyAssemblies      []assemblyDigest `json:"dafny_assemblies"`
}

type reproducibilityReport struct {
	SchemaVersion int              `json:"schema_version"`
	Reproducible  bool             `json:"reproducible"`
	Inputs        buildInputs      `json:"inputs"`
	Plugin        pluginDigest     `json:"plugin"`
	Artifacts     []artifactDigest `json:"artifacts"`
	Binaries      []binaryDigest   `json:"binaries"`
}

type reproduciblePass struct {
	Inputs          buildInputs
	PluginDLLSHA256 string
	Artifacts       []artifactDigest
	Binaries        []binaryDigest
	outputDir       string
	outputNames     []string
}

func runReproducibleBuild(cfg reproducibleConfig, stdout io.Writer, buildPlugin pluginBuilder) error {
	if cfg.Version == "" || cfg.Tag == "" || cfg.OutDir == "" {
		return errors.New("invalid reproducible build configuration: missing version, tag or output directory")
	}
	if err := validateReleaseVersion(cfg.Version); err != nil {
		return err
	}
	if err := validateReleaseTag(cfg.Tag, cfg.Version); err != nil {
		return err
	}
	if cfg.SourceDateEpoch < 0 {
		return errors.New("invalid reproducible build configuration: negative source date epoch")
	}
	if err := rejectSymlinkComponents(cfg.OutDir, "release output directory"); err != nil {
		return err
	}
	if cfg.ReportPath != "" {
		if err := rejectSymlinkComponents(cfg.ReportPath, "reproducibility report path"); err != nil {
			return err
		}
	}
	moduleRoot := cfg.ModuleRoot
	if moduleRoot == "" {
		var err error
		moduleRoot, err = findModuleRoot()
		if err != nil {
			return err
		}
	}
	cfg.ModuleRoot = moduleRoot
	if cfg.CorpusDir == "" {
		cfg.CorpusDir = filepath.Join(moduleRoot, "corpus")
	}
	if cfg.PluginSource == "" {
		cfg.PluginSource = filepath.Join(moduleRoot, "plugin")
	}
	if buildPlugin == nil {
		buildPlugin = buildCleanPlugin
	}
	var sourceRevision string
	var err error
	if cfg.fixtureMode {
		if !isGitRevision(strings.TrimSpace(cfg.SourceRevision)) {
			return fmt.Errorf("source revision %q is not a 40- or 64-character lowercase hex commit", cfg.SourceRevision)
		}
		sourceRevision = strings.TrimSpace(cfg.SourceRevision)
	} else {
		if strings.TrimSpace(cfg.SourceRevision) != "" {
			return errors.New("source revision override is not supported for release builds")
		}
		sourceRevision, err = resolveTaggedSourceRevision(moduleRoot, cfg.Tag)
		if err != nil {
			return err
		}
	}
	goVersion, err := resolveGoVersion(moduleRoot)
	if err != nil {
		return err
	}
	workRoot, err := os.MkdirTemp("", reproducibleTempPrefix)
	if err != nil {
		return fmt.Errorf("create reproducibility work directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(workRoot) }()
	if err := rejectSymlinkComponents(workRoot, "reproducibility work directory"); err != nil {
		return err
	}

	first, err := executeReproduciblePass(cfg, filepath.Join(workRoot, "first"), sourceRevision, goVersion, buildPlugin)
	if err != nil {
		return fmt.Errorf("first clean build: %w", err)
	}
	second, err := executeReproduciblePass(cfg, filepath.Join(workRoot, "second"), sourceRevision, goVersion, buildPlugin)
	if err != nil {
		return fmt.Errorf("second clean build: %w", err)
	}
	if err := compareReproduciblePasses(first, second); err != nil {
		return fmt.Errorf("reproducibility check failed: %w", err)
	}
	report := reproducibilityReport{
		SchemaVersion: reproducibleReportSchemaVersion,
		Reproducible:  true,
		Inputs:        cloneBuildInputs(first.Inputs),
		Plugin:        pluginDigest{DLL: pluginDLLName, SHA256: first.PluginDLLSHA256},
		Artifacts:     slices.Clone(first.Artifacts),
		Binaries:      slices.Clone(first.Binaries),
	}
	reportData, err := renderReproducibilityReport(report)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cfg.OutDir, dirMode); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	if err := moveOutputs(first.outputDir, cfg.OutDir, first.outputNames); err != nil {
		return err
	}
	if cfg.ReportPath != "" {
		if err := rejectSymlinkComponents(cfg.ReportPath, "reproducibility report path"); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(cfg.ReportPath), dirMode); err != nil {
			return fmt.Errorf("create report directory: %w", err)
		}
		if err := rejectSymlinkComponents(cfg.ReportPath, "reproducibility report path"); err != nil {
			return err
		}
		if err := os.WriteFile(cfg.ReportPath, reportData, archiveMode); err != nil {
			return fmt.Errorf("write reproducibility report: %w", err)
		}
	}
	if _, err := stdout.Write(reportData); err != nil {
		return fmt.Errorf("write reproducibility report: %w", err)
	}
	return nil
}

func executeReproduciblePass(cfg reproducibleConfig, workRoot, sourceRevision, goVersion string, buildPlugin pluginBuilder) (reproduciblePass, error) {
	if buildPlugin == nil {
		return reproduciblePass{}, errors.New("missing plugin builder")
	}
	if err := rejectSymlinkComponents(workRoot, "reproducibility build directory"); err != nil {
		return reproduciblePass{}, err
	}
	if err := os.MkdirAll(workRoot, dirMode); err != nil {
		return reproduciblePass{}, fmt.Errorf("create build directory: %w", err)
	}
	sourceDir := filepath.Join(workRoot, "source")
	if err := copyGoModuleSource(cfg.ModuleRoot, sourceDir); err != nil {
		return reproduciblePass{}, fmt.Errorf("copy release source: %w", err)
	}
	pluginSource := cfg.PluginSource
	if rel, err := filepath.Rel(cfg.ModuleRoot, cfg.PluginSource); err == nil && rel != "." &&
		!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != ".." {
		pluginSource = filepath.Join(sourceDir, rel)
	} else {
		passPluginSource := filepath.Join(workRoot, "plugin-source")
		if err := copyRegularTree(cfg.PluginSource, passPluginSource, true); err != nil {
			return reproduciblePass{}, fmt.Errorf("copy plugin source: %w", err)
		}
		pluginSource = passPluginSource
	}
	plugin, err := buildPlugin(workRoot, pluginSource, cfg.DafnyHome)
	if err != nil {
		return reproduciblePass{}, fmt.Errorf("build plugin: %w", err)
	}
	passCorpusDir := filepath.Join(workRoot, "corpus")
	if err := copyRegularTree(cfg.CorpusDir, passCorpusDir, false); err != nil {
		return reproduciblePass{}, fmt.Errorf("copy release corpus: %w", err)
	}
	if plugin.DLLPath == "" || plugin.DLLSHA256 == "" {
		return reproduciblePass{}, errors.New("plugin builder returned an incomplete plugin result")
	}
	if plugin.Inputs.DotnetSDKVersion == "" || plugin.Inputs.DotnetRuntimeVersion == "" ||
		plugin.Inputs.DafnyVersion == "" || len(plugin.Inputs.DafnyAssemblies) == 0 {
		return reproduciblePass{}, errors.New("plugin builder returned incomplete build inputs")
	}
	actualDLLDigest, err := hashFile(plugin.DLLPath)
	if err != nil {
		return reproduciblePass{}, fmt.Errorf("hash plugin DLL: %w", err)
	}
	if actualDLLDigest != plugin.DLLSHA256 {
		return reproduciblePass{}, fmt.Errorf("plugin builder digest %s does not match DLL digest %s", plugin.DLLSHA256, actualDLLDigest)
	}
	releaseDir := filepath.Join(workRoot, "release")
	pluginInputs := plugin.Inputs
	pluginInputs.DafnyAssemblies = slices.Clone(plugin.Inputs.DafnyAssemblies)
	metadata := releaseMetadata{
		SourceRevision: sourceRevision,
		GoVersion:      goVersion,
		BuilderID:      releaseWorkflowIdentity,
		Reproducible:   true,
		Plugin:         pluginInputs,
	}
	releaseCfg := releaseConfig{
		Version:         cfg.Version,
		Tag:             cfg.Tag,
		OutDir:          releaseDir,
		PluginDLL:       plugin.DLLPath,
		SourceDateEpoch: cfg.SourceDateEpoch,
		CorpusDir:       passCorpusDir,
		ModuleRoot:      sourceDir,
		BuildMetadata:   &metadata,
		IsolatedGoCache: true,
	}
	if err := buildRelease(releaseCfg); err != nil {
		return reproduciblePass{}, fmt.Errorf("clean release build: %w", err)
	}
	artifacts, outputNames, err := collectReleaseArtifacts(releaseDir)
	if err != nil {
		return reproduciblePass{}, err
	}
	checksums, err := readReleaseChecksums(releaseDir)
	if err != nil {
		return reproduciblePass{}, err
	}
	if checksums.Version != cfg.Version || checksums.Tag != cfg.Tag ||
		checksums.SourceDateEpoch != cfg.SourceDateEpoch {
		return reproduciblePass{}, errors.New("clean release metadata differs from requested inputs")
	}
	if checksums.Plugin.DLLSHA256 != plugin.DLLSHA256 {
		return reproduciblePass{}, errors.New("clean release plugin DLL digest differs from built plugin")
	}
	return reproduciblePass{
		Inputs: buildInputs{
			Version:              cfg.Version,
			Tag:                  cfg.Tag,
			SourceRevision:       sourceRevision,
			SourceDateEpoch:      cfg.SourceDateEpoch,
			GoVersion:            goVersion,
			GoBuildFlags:         releaseBuildFlags(cfg.Version),
			TargetHosts:          sortedTargetHosts(),
			DotnetSDKVersion:     plugin.Inputs.DotnetSDKVersion,
			DotnetRuntimeVersion: plugin.Inputs.DotnetRuntimeVersion,
			DafnyVersion:         plugin.Inputs.DafnyVersion,
			DafnyAssemblies:      slices.Clone(plugin.Inputs.DafnyAssemblies),
		},
		PluginDLLSHA256: checksums.Plugin.DLLSHA256,
		Artifacts:       artifacts,
		Binaries:        collectBinaryDigests(checksums),
		outputDir:       releaseDir,
		outputNames:     outputNames,
	}, nil
}

func compareReproduciblePasses(first, second reproduciblePass) error {
	if err := compareBuildInputs(first.Inputs, second.Inputs); err != nil {
		return err
	}
	if first.PluginDLLSHA256 != second.PluginDLLSHA256 {
		return fmt.Errorf("plugin DLL digest differs between clean builds: %s != %s",
			first.PluginDLLSHA256, second.PluginDLLSHA256)
	}
	if len(first.Binaries) != len(second.Binaries) {
		return fmt.Errorf("binary digest count differs between clean builds: %d != %d",
			len(first.Binaries), len(second.Binaries))
	}
	for i := range first.Binaries {
		if first.Binaries[i] != second.Binaries[i] {
			return fmt.Errorf("binary digest differs for %s %s: %s != %s",
				first.Binaries[i].Host, first.Binaries[i].Binary,
				first.Binaries[i].SHA256, second.Binaries[i].SHA256)
		}
	}
	if len(first.Artifacts) != len(second.Artifacts) {
		return fmt.Errorf("release artifact count differs between clean builds: %d != %d",
			len(first.Artifacts), len(second.Artifacts))
	}
	var mismatches []string
	for i := range first.Artifacts {
		a, b := first.Artifacts[i], second.Artifacts[i]
		if a.Name != b.Name {
			return fmt.Errorf("release artifact names differ between clean builds: %q != %q", a.Name, b.Name)
		}
		if a.SHA256 != b.SHA256 {
			mismatches = append(mismatches, a.Name)
		}
	}
	if len(mismatches) > 0 {
		return fmt.Errorf("release artifact digests differ between clean builds: %s",
			strings.Join(mismatches, ", "))
	}
	return nil
}

func compareBuildInputs(first, second buildInputs) error {
	if first.Version != second.Version {
		return fmt.Errorf("build input version differs: %q != %q", first.Version, second.Version)
	}
	if first.Tag != second.Tag {
		return fmt.Errorf("build input tag differs: %q != %q", first.Tag, second.Tag)
	}
	if first.SourceRevision != second.SourceRevision {
		return fmt.Errorf("build input source_revision differs: %q != %q", first.SourceRevision, second.SourceRevision)
	}
	if first.SourceDateEpoch != second.SourceDateEpoch {
		return fmt.Errorf("build input source_date_epoch differs: %d != %d",
			first.SourceDateEpoch, second.SourceDateEpoch)
	}
	if first.GoVersion != second.GoVersion {
		return fmt.Errorf("build input go_version differs: %q != %q", first.GoVersion, second.GoVersion)
	}
	if !slices.Equal(first.GoBuildFlags, second.GoBuildFlags) {
		return fmt.Errorf("build input go_build_flags differ: %v != %v", first.GoBuildFlags, second.GoBuildFlags)
	}
	if !slices.Equal(first.TargetHosts, second.TargetHosts) {
		return fmt.Errorf("build input target_hosts differ: %v != %v", first.TargetHosts, second.TargetHosts)
	}
	if first.DotnetSDKVersion != second.DotnetSDKVersion {
		return fmt.Errorf("build input dotnet_sdk_version differs: %q != %q",
			first.DotnetSDKVersion, second.DotnetSDKVersion)
	}
	if first.DotnetRuntimeVersion != second.DotnetRuntimeVersion {
		return fmt.Errorf("build input dotnet_runtime_version differs: %q != %q",
			first.DotnetRuntimeVersion, second.DotnetRuntimeVersion)
	}
	if first.DafnyVersion != second.DafnyVersion {
		return fmt.Errorf("build input dafny_version differs: %q != %q", first.DafnyVersion, second.DafnyVersion)
	}
	if !slices.Equal(first.DafnyAssemblies, second.DafnyAssemblies) {
		return fmt.Errorf("build input dafny_assemblies differ: %+v != %+v",
			first.DafnyAssemblies, second.DafnyAssemblies)
	}
	return nil
}

func renderReproducibilityReport(report reproducibilityReport) ([]byte, error) {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode reproducibility report: %w", err)
	}
	return append(data, '\n'), nil
}

func cloneBuildInputs(inputs buildInputs) buildInputs {
	cloned := inputs
	cloned.GoBuildFlags = slices.Clone(inputs.GoBuildFlags)
	cloned.TargetHosts = slices.Clone(inputs.TargetHosts)
	cloned.DafnyAssemblies = slices.Clone(inputs.DafnyAssemblies)
	return cloned
}

func collectReleaseArtifacts(dir string) ([]artifactDigest, []string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, fmt.Errorf("read clean release outputs: %w", err)
	}
	artifacts := make([]artifactDigest, 0, len(entries))
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			return nil, nil, fmt.Errorf("clean release output %q is not a regular file", entry.Name())
		}
		digest, err := hashFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, nil, err
		}
		artifacts = append(artifacts, artifactDigest{Name: entry.Name(), SHA256: digest})
	}
	if len(artifacts) == 0 {
		return nil, nil, errors.New("clean release build produced no outputs")
	}
	slices.SortFunc(artifacts, func(a, b artifactDigest) int {
		return strings.Compare(a.Name, b.Name)
	})
	names := make([]string, len(artifacts))
	for i, artifact := range artifacts {
		names[i] = artifact.Name
	}
	return artifacts, names, nil
}

func readReleaseChecksums(dir string) (Checksums, error) {
	data, err := readReleaseFile(dir, "checksums.json")
	if err != nil {
		return Checksums{}, fmt.Errorf("read clean release checksums.json: %w", err)
	}
	checksums, err := decodeChecksums(data)
	if err != nil {
		return Checksums{}, err
	}
	return checksums, nil
}

func collectBinaryDigests(checksums Checksums) []binaryDigest {
	binaryNames := []string{"provright", "provright-corpus"}
	slices.Sort(binaryNames)
	hosts := sortedTargetHosts()
	binaries := make([]binaryDigest, 0, len(hosts)*len(binaryNames))
	for _, host := range hosts {
		asset := checksums.Assets[host]
		for _, name := range binaryNames {
			binaries = append(binaries, binaryDigest{
				Host:   host,
				Binary: name,
				SHA256: asset.Binaries[name],
			})
		}
	}
	return binaries
}

func sortedTargetHosts() []string {
	hosts := slices.Clone(supportedHosts)
	slices.Sort(hosts)
	return hosts
}

func releaseBuildFlags(version string) []string {
	return []string{
		"CGO_ENABLED=0",
		"-trimpath",
		"-buildvcs=false",
		"-ldflags=" + releaseLdflags(version),
	}
}

func releaseLdflags(version string) string {
	return "-X github.com/dostark/provright/internal/gate.toolVersion=" + version
}

func resolveGoVersion(moduleRoot string) (string, error) {
	cmd := exec.Command("go", "env", "GOVERSION")
	cmd.Dir = moduleRoot
	cmd.Env = cleanGoEnvironment("", "", "")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("read Go version: %w: %s", err, tail(out.String()))
	}
	version := strings.TrimSpace(out.String())
	if version == "" {
		return "", errors.New("read Go version: empty GOVERSION")
	}
	if version != pinnedGoVersion {
		return "", fmt.Errorf("Go version %q does not match pinned %s", version, pinnedGoVersion)
	}
	return version, nil
}

func requireCleanWorktree(moduleRoot string) error {
	cmd := exec.Command("git", "status", "--porcelain", "--untracked-files=all")
	cmd.Dir = moduleRoot
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("read git worktree status: %w: %s", err, tail(string(out)))
	}
	if strings.TrimSpace(string(out)) != "" {
		return errors.New("git worktree is not clean; commit or remove changes before a release build")
	}
	return nil
}

func gitCommitRevision(moduleRoot, ref string) (string, error) {
	cmd := exec.Command("git", "rev-parse", "--verify", ref)
	cmd.Dir = moduleRoot
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w: %s", ref, err, tail(string(out)))
	}
	revision := strings.TrimSpace(string(out))
	if !isGitRevision(revision) {
		return "", fmt.Errorf("revision %q for %s is not a commit", revision, ref)
	}
	return revision, nil
}

func resolveSourceRevision(moduleRoot, override string) (string, error) {
	if strings.TrimSpace(override) != "" {
		return "", errors.New("source revision override is not supported for release builds")
	}
	if err := requireCleanWorktree(moduleRoot); err != nil {
		return "", err
	}
	return gitCommitRevision(moduleRoot, "HEAD")
}

func resolveTaggedSourceRevision(moduleRoot, tag string) (string, error) {
	if err := requireCleanWorktree(moduleRoot); err != nil {
		return "", err
	}
	head, err := gitCommitRevision(moduleRoot, "HEAD")
	if err != nil {
		return "", err
	}
	tagCommit, err := gitCommitRevision(moduleRoot, "refs/tags/"+tag+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("resolve release tag %q: %w", tag, err)
	}
	if tagCommit != head {
		return "", fmt.Errorf("release tag %q points to %s, but checked-out HEAD is %s", tag, tagCommit, head)
	}
	return head, nil
}

func isGitRevision(value string) bool {
	if len(value) != 40 && len(value) != 64 {
		return false
	}
	for _, r := range value {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

func buildCleanPlugin(workRoot, pluginSource, dafnyHome string) (pluginBuildResult, error) {
	resolvedDafnyHome, err := resolveDafnyHome(dafnyHome)
	if err != nil {
		return pluginBuildResult{}, err
	}
	inputs, dotnetBin, err := resolvePluginToolchain(resolvedDafnyHome)
	if err != nil {
		return pluginBuildResult{}, err
	}
	if workRoot == "" {
		return pluginBuildResult{}, errors.New("plugin build work root must not be empty")
	}
	if err := os.MkdirAll(workRoot, dirMode); err != nil {
		return pluginBuildResult{}, fmt.Errorf("create plugin work directory: %w", err)
	}
	absoluteDafnyHome, err := filepath.Abs(resolvedDafnyHome)
	if err != nil {
		return pluginBuildResult{}, fmt.Errorf("resolve Dafny home: %w", err)
	}
	sourceDir := filepath.Join(workRoot, "plugin-src")
	outputDir := filepath.Join(workRoot, "plugin-out")
	if err := copyPluginSources(pluginSource, sourceDir); err != nil {
		return pluginBuildResult{}, err
	}
	if err := copyPluginSdkPolicy(pluginSource, sourceDir); err != nil {
		return pluginBuildResult{}, err
	}
	if err := os.MkdirAll(outputDir, dirMode); err != nil {
		return pluginBuildResult{}, fmt.Errorf("create plugin output directory: %w", err)
	}
	args := []string{
		"build", "FormalGateFacts.csproj", "-c", "Release", "--nologo", "-v", "quiet",
		"-p:DafnyHome=" + absoluteDafnyHome, "-o", outputDir,
	}
	cmd := exec.Command(dotnetBin, args...)
	cmd.Dir = sourceDir
	cmd.Env = pluginBuildEnv()
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return pluginBuildResult{}, fmt.Errorf("build plugin: %w: %s", err, tail(out.String()))
	}
	dllPath := filepath.Join(outputDir, pluginDLLName)
	info, err := os.Lstat(dllPath)
	if err != nil {
		return pluginBuildResult{}, fmt.Errorf("stat built plugin DLL: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return pluginBuildResult{}, fmt.Errorf("built plugin DLL %s must be a non-empty regular file", pluginDLLName)
	}
	digest, err := hashFile(dllPath)
	if err != nil {
		return pluginBuildResult{}, err
	}
	return pluginBuildResult{
		DLLPath:   dllPath,
		DLLSHA256: digest,
		Inputs:    inputs,
	}, nil
}

func resolveDafnyHome(explicit string) (string, error) {
	if explicit != "" {
		return filepath.Clean(explicit), nil
	}
	if home := os.Getenv("PROVRIGHT_DAFNY_HOME"); home != "" {
		return filepath.Clean(home), nil
	}
	binaryPath := os.Getenv("PROVRIGHT_DAFNY")
	if binaryPath == "" {
		found, err := exec.LookPath("dafny")
		if err != nil {
			return "", errors.New("plugin build requires -dafny-home, PROVRIGHT_DAFNY_HOME, PROVRIGHT_DAFNY, or dafny on PATH")
		}
		binaryPath = found
	}
	resolved, err := filepath.EvalSymlinks(binaryPath)
	if err != nil {
		return "", fmt.Errorf("resolve Dafny binary: %w", err)
	}
	return filepath.Dir(resolved), nil
}

func dotnetCommand() (string, error) {
	if binaryPath := os.Getenv("PROVRIGHT_DOTNET"); binaryPath != "" {
		return binaryPath, nil
	}
	found, err := exec.LookPath("dotnet")
	if err != nil {
		return "", fmt.Errorf("dotnet not found; install pinned .NET SDK %s and runtime %s", pinnedDotnetSDKVersion, pinnedDotnetRuntimeVersion)
	}
	return found, nil
}

func resolvePluginToolchain(dafnyHome string) (pluginBuildInputs, string, error) {
	dotnetBin, err := dotnetCommand()
	if err != nil {
		return pluginBuildInputs{}, "", err
	}
	sdkOutput, err := runTool(dotnetBin, "--version")
	if err != nil {
		return pluginBuildInputs{}, "", err
	}
	sdkVersion := strings.TrimSpace(string(sdkOutput))
	if sdkVersion != pinnedDotnetSDKVersion {
		return pluginBuildInputs{}, "", fmt.Errorf(".NET SDK version %q does not match pinned %s", sdkVersion, pinnedDotnetSDKVersion)
	}
	runtimeOutput, err := runTool(dotnetBin, "--list-runtimes")
	if err != nil {
		return pluginBuildInputs{}, "", err
	}
	runtimeVersion, err := pinnedRuntimeVersion(string(runtimeOutput))
	if err != nil {
		return pluginBuildInputs{}, "", err
	}
	assemblies, err := verifyPinnedDafnyAssemblies(dafnyHome)
	if err != nil {
		return pluginBuildInputs{}, "", err
	}
	return pluginBuildInputs{
		DotnetSDKVersion:     sdkVersion,
		DotnetRuntimeVersion: runtimeVersion,
		DafnyVersion:         releaseDafnyVersion,
		DafnyAssemblies:      assemblies,
	}, dotnetBin, nil
}

func runTool(name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%s %s: %w: %s", filepath.Base(name), strings.Join(args, " "), err, tail(out.String()))
	}
	return out.Bytes(), nil
}

func pinnedRuntimeVersion(output string) (string, error) {
	var found []string
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "Microsoft.NETCore.App" {
			found = append(found, fields[1])
		}
	}
	if slices.Contains(found, pinnedDotnetRuntimeVersion) {
		return pinnedDotnetRuntimeVersion, nil
	}
	return "", fmt.Errorf(".NET runtime Microsoft.NETCore.App %s is required (found %v)", pinnedDotnetRuntimeVersion, found)
}

func verifyPinnedDafnyAssemblies(dafnyHome string) ([]assemblyDigest, error) {
	assemblies := make([]assemblyDigest, 0, len(pinnedDafnyAssemblies))
	for _, want := range pinnedDafnyAssemblies {
		filePath := filepath.Join(dafnyHome, want.Name)
		info, err := os.Stat(filePath)
		if err != nil {
			return nil, fmt.Errorf("stat pinned Dafny assembly %s: %w", want.Name, err)
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			return nil, fmt.Errorf("pinned Dafny assembly %s must be a non-empty regular file", want.Name)
		}
		digest, err := hashFile(filePath)
		if err != nil {
			return nil, err
		}
		if digest != want.SHA256 {
			return nil, fmt.Errorf("Dafny assembly %s digest %s does not match pinned %s", want.Name, digest, want.SHA256)
		}
		assemblies = append(assemblies, assemblyDigest{Name: want.Name, SHA256: digest})
	}
	return assemblies, nil
}

func copyGoModuleSource(srcRoot, destRoot string) error {
	if err := os.MkdirAll(destRoot, dirMode); err != nil {
		return err
	}
	for _, item := range []string{"go.mod", "cmd", "internal", "plugin"} {
		src := filepath.Join(srcRoot, item)
		info, err := os.Lstat(src)
		if err != nil {
			return fmt.Errorf("stat %s: %w", item, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("source entry %s is a symlink", item)
		}
		dest := filepath.Join(destRoot, item)
		if info.IsDir() {
			if err := copyRegularTree(src, dest, item == "plugin"); err != nil {
				return err
			}
			continue
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("source entry %s is not a regular file", item)
		}
		data, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		if err := os.WriteFile(dest, data, archiveMode); err != nil {
			return err
		}
	}
	return nil
}

func copyRegularTree(sourceDir, destDir string, skipObjBin bool) error {
	info, err := os.Lstat(sourceDir)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("source %s is a symlink", sourceDir)
	}
	if !info.IsDir() {
		return fmt.Errorf("source %s is not a directory", sourceDir)
	}
	if err := os.MkdirAll(destDir, dirMode); err != nil {
		return err
	}
	return filepath.WalkDir(sourceDir, func(current string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(sourceDir, current)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if skipObjBin && entry.IsDir() && (entry.Name() == "obj" || entry.Name() == "bin") {
			return filepath.SkipDir
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("source entry %s is a symlink", rel)
		}
		target := filepath.Join(destDir, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, dirMode)
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("source entry %s is not a regular file", rel)
		}
		data, err := os.ReadFile(current)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, archiveMode)
	})
}

func copyPluginSdkPolicy(pluginSource, sourceDir string) error {
	root := filepath.Dir(filepath.Clean(pluginSource))
	data, err := os.ReadFile(filepath.Join(root, "global.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read pinned .NET SDK global.json: %w", err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "global.json"), data, archiveMode); err != nil {
		return fmt.Errorf("copy pinned .NET SDK global.json: %w", err)
	}
	return nil
}

func copyPluginSources(sourceDir, destDir string) error {
	resolvedSource, err := filepath.EvalSymlinks(sourceDir)
	if err != nil {
		return fmt.Errorf("resolve plugin source: %w", err)
	}
	info, err := os.Stat(resolvedSource)
	if err != nil {
		return fmt.Errorf("stat plugin source: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("plugin source %s is not a directory", sourceDir)
	}
	if err := os.MkdirAll(destDir, dirMode); err != nil {
		return fmt.Errorf("create plugin source copy: %w", err)
	}
	return filepath.WalkDir(resolvedSource, func(current string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(resolvedSource, current)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if entry.IsDir() && (entry.Name() == "obj" || entry.Name() == "bin") {
			return filepath.SkipDir
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("plugin source entry %s is a symlink", rel)
		}
		target := filepath.Join(destDir, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, dirMode)
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("plugin source entry %s is not a regular file", rel)
		}
		data, err := os.ReadFile(current)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, archiveMode)
	})
}

func pluginBuildEnv() []string {
	env := make([]string, 0, len(os.Environ())+4)
	for _, item := range os.Environ() {
		key, _, _ := strings.Cut(item, "=")
		switch key {
		case "DOTNET_CLI_TELEMETRY_OPTOUT", "DOTNET_NOLOGO", "DOTNET_SKIP_FIRST_TIME_EXPERIENCE", "MSBUILDDISABLENODEREUSE":
			continue
		}
		env = append(env, item)
	}
	return append(env,
		"DOTNET_CLI_TELEMETRY_OPTOUT=1",
		"DOTNET_NOLOGO=1",
		"DOTNET_SKIP_FIRST_TIME_EXPERIENCE=1",
		"MSBUILDDISABLENODEREUSE=1",
	)
}
