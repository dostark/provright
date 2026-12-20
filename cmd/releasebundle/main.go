// Command releasebundle builds deterministic release archives for provright
// and verifies a release directory against its SHA256SUMS and checksums.json.
//
// Boundary: tool. It builds host binaries into a staging directory, writes
// deterministic tar.gz archives with a fixed epoch, and only moves completed
// outputs into the requested directory.
package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dostark/provright/internal/corpus"
)

const (
	releaseDafnyVersion         = "4.11.0"
	pluginDLLName               = "FormalGateFacts.dll"
	archiveMode                 = 0o644
	binaryMode                  = 0o755
	dirMode                     = 0o755
	stagingPrefix               = ".provright-release-"
	verifyTempPrefix            = "provright-release-verify-"
	commandName                 = "releasebundle"
	supportsCopyBuffer          = 32 * 1024
	maxReleaseArchiveEntries    = 4096
	maxReleaseArchiveEntryBytes = int64(64 << 20)
	maxReleaseArchiveTotalBytes = int64(256 << 20)
)

var supportedHosts = []string{"linux/amd64", "linux/arm64", "darwin/amd64", "darwin/arm64"}

type releaseConfig struct {
	Version         string
	Tag             string
	OutDir          string
	PluginDLL       string
	SourceDateEpoch int64
	CorpusDir       string
	ModuleRoot      string
	VerifyDir       string
	Structural      bool
	Reproducible    bool
	IsolatedGoCache bool
	PluginSource    string
	DafnyHome       string
	ReportPath      string
	SourceRevision  string
	BuildMetadata   *releaseMetadata
	SignDir         string
	SigningKeyFile  string
	SignerKind      string
	SignerID        string
	SignerIssuer    string
	TrustRootPath   string
	ReceiptPath     string
}

func (cfg releaseConfig) reproducibleConfig() reproducibleConfig {
	return reproducibleConfig{
		Version:         cfg.Version,
		Tag:             cfg.Tag,
		OutDir:          cfg.OutDir,
		SourceDateEpoch: cfg.SourceDateEpoch,
		CorpusDir:       cfg.CorpusDir,
		ModuleRoot:      cfg.ModuleRoot,
		PluginSource:    cfg.PluginSource,
		DafnyHome:       cfg.DafnyHome,
		ReportPath:      cfg.ReportPath,
		SourceRevision:  cfg.SourceRevision,
	}
}

type assetInfo struct {
	Archive  string            `json:"archive"`
	SHA256   string            `json:"sha256"`
	Binaries map[string]string `json:"binaries"`
}

type pluginInfo struct {
	Archive   string `json:"archive"`
	SHA256    string `json:"sha256"`
	DLL       string `json:"dll"`
	DLLSHA256 string `json:"dll_sha256"`
}

type corpusInfo struct {
	Archive string `json:"archive"`
	SHA256  string `json:"sha256"`
}

type fileInfo struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
}

// Checksums is the deterministic release lock-input manifest.
type Checksums struct {
	Version         string               `json:"version"`
	Tag             string               `json:"tag"`
	DafnyVersion    string               `json:"dafny_version"`
	SourceDateEpoch int64                `json:"source_date_epoch"`
	SourceRevision  string               `json:"source_revision"`
	Assets          map[string]assetInfo `json:"assets"`
	Plugin          pluginInfo           `json:"plugin"`
	Corpus          corpusInfo           `json:"corpus"`
	SBOM            fileInfo             `json:"sbom"`
	Provenance      fileInfo             `json:"provenance"`
}

func main() {
	os.Exit(Run(os.Args[1:], os.Stdout, os.Stderr))
}

// Run runs the release bundler or verifier and returns the process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	cfg, err := parseArgs(args)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, commandName+":", err)
		return 2
	}
	if cfg.VerifyDir != "" {
		if cfg.Structural {
			if err := verifyStructuralRelease(cfg.VerifyDir); err != nil {
				_, _ = fmt.Fprintln(stderr, commandName+":", err)
				return 1
			}
			_, _ = fmt.Fprintf(stdout, "release verification ok: %s\n", cfg.VerifyDir)
			return 0
		}
		report := verifyOfflineRelease(cfg.VerifyDir, cfg.TrustRootPath)
		if report.Status == offlineStatusValid && cfg.ReceiptPath != "" {
			receipt, err := verifySignedRelease(cfg.VerifyDir, cfg.TrustRootPath)
			if err != nil {
				_, _ = fmt.Fprintln(stderr, commandName+":", err)
				return 1
			}
			if err := writeReceiptFile(cfg.ReceiptPath, receipt); err != nil {
				_, _ = fmt.Fprintln(stderr, commandName+":", err)
				return 1
			}
		}
		data, err := renderOfflineVerificationReport(report)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, commandName+":", err)
			return 1
		}
		if _, err := stdout.Write(data); err != nil {
			_, _ = fmt.Fprintln(stderr, commandName+":", err)
			return 1
		}
		if report.Status != offlineStatusValid {
			return 1
		}
		return 0
	}
	if cfg.SignDir != "" {
		if err := signReleaseFromConfig(cfg); err != nil {
			_, _ = fmt.Fprintln(stderr, commandName+":", err)
			return 1
		}
		_, _ = fmt.Fprintf(stdout, "release signed: %s\n", cfg.SignDir)
		return 0
	}
	if cfg.Reproducible {
		if err := runReproducibleBuild(cfg.reproducibleConfig(), stdout, buildCleanPlugin); err != nil {
			_, _ = fmt.Fprintln(stderr, commandName+":", err)
			return 1
		}
		return 0
	}
	if err := buildRelease(cfg); err != nil {
		_, _ = fmt.Fprintln(stderr, commandName+":", err)
		return 1
	}
	return 0
}

func parseArgs(args []string) (releaseConfig, error) {
	flags := flag.NewFlagSet(commandName, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var cfg releaseConfig
	flags.StringVar(&cfg.Version, "version", "", "release version, for example 0.1.0")
	flags.StringVar(&cfg.Tag, "tag", "", "release tag, for example v0.1.0")
	flags.StringVar(&cfg.OutDir, "out", "", "output directory for release assets")
	flags.StringVar(&cfg.PluginDLL, "plugin-dll", "", "prebuilt FormalGateFacts.dll")
	defaultEpoch, err := epochFromEnv()
	if err != nil {
		return releaseConfig{}, err
	}
	flags.Int64Var(&cfg.SourceDateEpoch, "source-date-epoch", defaultEpoch, "deterministic timestamp for archive entries")
	flags.StringVar(&cfg.VerifyDir, "verify", "", "verify a release output directory")
	flags.BoolVar(&cfg.Structural, "structural", false, "verify an unsigned build-stage or legacy release structure without signatures")
	flags.BoolVar(&cfg.Reproducible, "reproducible", false, "clean rebuild twice from source and require identical outputs")
	flags.StringVar(&cfg.PluginSource, "plugin-source", "", "plugin source directory for reproducible builds")
	flags.StringVar(&cfg.DafnyHome, "dafny-home", "", "Dafny 4.11.0 home used to build the plugin in reproducible mode")
	flags.StringVar(&cfg.ReportPath, "report", "", "path for the deterministic reproducibility report")
	flags.StringVar(&cfg.SignDir, "sign", "", "sign a release directory with a manifest and signature bundle")
	flags.StringVar(&cfg.SigningKeyFile, "signing-key-file", "", "base64 Ed25519 seed file used to sign a release")
	flags.StringVar(&cfg.SignerKind, "signer-kind", "", "release signer kind (organization)")
	flags.StringVar(&cfg.SignerID, "signer-id", "", "release signer identity")
	flags.StringVar(&cfg.SignerIssuer, "signer-issuer", "", "release signer issuer (reserved for keyless support)")
	flags.StringVar(&cfg.TrustRootPath, "trust-root", "", "explicit hybrid trust-root JSON file for signed release verification")
	flags.StringVar(&cfg.ReceiptPath, "receipt", "", "write a deterministic release verification receipt JSON file")
	if err := flags.Parse(args); err != nil {
		return releaseConfig{}, err
	}
	if flags.NArg() != 0 {
		return releaseConfig{}, fmt.Errorf("unexpected positional arguments: %v", flags.Args())
	}
	if cfg.VerifyDir != "" {
		if cfg.SignDir != "" {
			return releaseConfig{}, errors.New("-verify and -sign cannot be combined")
		}
		if cfg.Structural && (cfg.TrustRootPath != "" || cfg.ReceiptPath != "") {
			return releaseConfig{}, errors.New("-structural cannot be combined with -trust-root or -receipt")
		}
		if cfg.ReceiptPath != "" && cfg.TrustRootPath == "" {
			return releaseConfig{}, errors.New("-receipt requires -trust-root with -verify")
		}
		return cfg, nil
	}
	if cfg.Structural {
		return releaseConfig{}, errors.New("-structural requires -verify")
	}
	if cfg.SignDir != "" {
		if cfg.TrustRootPath != "" || cfg.ReceiptPath != "" {
			return releaseConfig{}, errors.New("-trust-root and -receipt are only valid with -verify")
		}
		if cfg.SigningKeyFile == "" || cfg.SignerKind == "" || cfg.SignerID == "" {
			return releaseConfig{}, errors.New("-sign requires -signing-key-file, -signer-kind, and -signer-id")
		}
		if cfg.SignerKind != signerKindOrganization {
			return releaseConfig{}, errors.New("-signer-kind organization is required; keyless OIDC/Sigstore signing is not implemented")
		}
		if cfg.SignerIssuer != "" {
			return releaseConfig{}, errors.New("-signer-issuer is not used with organization key signing")
		}
		return cfg, nil
	}
	if cfg.TrustRootPath != "" || cfg.ReceiptPath != "" {
		return releaseConfig{}, errors.New("-trust-root and -receipt require -verify")
	}
	if cfg.Reproducible {
		if cfg.Version == "" || cfg.Tag == "" || cfg.OutDir == "" {
			return releaseConfig{}, errors.New("-version, -tag, and -out are required with -reproducible")
		}
		if cfg.SourceDateEpoch < 0 {
			return releaseConfig{}, errors.New("-source-date-epoch must not be negative")
		}
		if cfg.PluginDLL != "" {
			return releaseConfig{}, errors.New("-plugin-dll cannot be combined with -reproducible")
		}
		return cfg, nil
	}
	if cfg.Version == "" || cfg.Tag == "" || cfg.OutDir == "" || cfg.PluginDLL == "" {
		return releaseConfig{}, errors.New("-version, -tag, -out, and -plugin-dll are required")
	}
	if cfg.SourceDateEpoch < 0 {
		return releaseConfig{}, errors.New("-source-date-epoch must not be negative")
	}
	return cfg, nil
}

func epochFromEnv() (int64, error) {
	raw := os.Getenv("SOURCE_DATE_EPOCH")
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse SOURCE_DATE_EPOCH: %w", err)
	}
	return value, nil
}

type archiveEntry struct {
	name string
	mode int64
	data []byte
	dir  bool
}

type buildTarget struct {
	goos   string
	goarch string
}

func buildRelease(cfg releaseConfig) error {
	if cfg.Version == "" || cfg.Tag == "" || cfg.OutDir == "" || cfg.PluginDLL == "" {
		return errors.New("invalid release configuration: missing required field")
	}
	if err := validateReleaseVersion(cfg.Version); err != nil {
		return err
	}
	if err := validateReleaseTag(cfg.Tag, cfg.Version); err != nil {
		return err
	}
	if cfg.SourceDateEpoch < 0 {
		return errors.New("invalid release configuration: negative source date epoch")
	}
	if err := rejectSymlinkComponents(cfg.OutDir, "release output directory"); err != nil {
		return err
	}
	moduleRoot := cfg.ModuleRoot
	if moduleRoot == "" {
		var err error
		moduleRoot, err = findModuleRoot()
		if err != nil {
			return err
		}
	}
	corpusDir := cfg.CorpusDir
	if corpusDir == "" {
		corpusDir = filepath.Join(moduleRoot, "corpus")
	}
	if _, err := os.Lstat(corpusDir); err != nil {
		return fmt.Errorf("stat corpus directory: %w", err)
	}
	if err := corpus.ValidateCorpus(corpusDir); err != nil {
		return fmt.Errorf("validate corpus: %w", err)
	}
	metadata, err := resolveReleaseMetadata(cfg, moduleRoot)
	if err != nil {
		return err
	}
	pluginInfoStat, err := os.Lstat(cfg.PluginDLL)
	if err != nil {
		return fmt.Errorf("stat plugin DLL: %w", err)
	}
	if !pluginInfoStat.Mode().IsRegular() || pluginInfoStat.Size() == 0 {
		return fmt.Errorf("plugin DLL %s must be a non-empty regular file", cfg.PluginDLL)
	}
	pluginBytes, err := os.ReadFile(cfg.PluginDLL)
	if err != nil {
		return fmt.Errorf("read plugin DLL: %w", err)
	}
	corpusEntries, err := collectCorpusEntries(corpusDir)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(cfg.OutDir, dirMode); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	parent := filepath.Dir(filepath.Clean(cfg.OutDir))
	staging, err := os.MkdirTemp(parent, stagingPrefix)
	if err != nil {
		return fmt.Errorf("create staging directory: %w", err)
	}
	if err := rejectSymlinkComponents(staging, "release staging directory"); err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(staging) }()
	goCacheRoot := ""
	if cfg.IsolatedGoCache {
		goCacheRoot = filepath.Join(staging, "go-env")
		if err := os.MkdirAll(goCacheRoot, dirMode); err != nil {
			return fmt.Errorf("create build cache directory: %w", err)
		}
	}

	checksums := Checksums{
		Version:         cfg.Version,
		Tag:             cfg.Tag,
		DafnyVersion:    releaseDafnyVersion,
		SourceDateEpoch: cfg.SourceDateEpoch,
		SourceRevision:  metadata.SourceRevision,
		Assets:          map[string]assetInfo{},
	}
	outputs := []string{}
	for _, host := range supportedHosts {
		goos, goarch, _ := strings.Cut(host, "/")
		target := buildTarget{goos: goos, goarch: goarch}
		binDir := filepath.Join(staging, "build", goos+"-"+goarch)
		if err := os.MkdirAll(binDir, dirMode); err != nil {
			return err
		}
		binaries := map[string][]byte{}
		for _, command := range []string{"provright", "provright-corpus"} {
			outPath := filepath.Join(binDir, command)
			if err := buildBinary(moduleRoot, target, command, outPath, cfg.Version, goCacheRoot); err != nil {
				return err
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				return err
			}
			binaries[command] = data
		}
		archiveName := fmt.Sprintf("provright-%s-%s-%s.tar.gz", cfg.Version, goos, goarch)
		entries := []archiveEntry{
			{name: "provright", mode: binaryMode, data: binaries["provright"]},
			{name: "provright-corpus", mode: binaryMode, data: binaries["provright-corpus"]},
		}
		archivePath := filepath.Join(staging, archiveName)
		if err := writeTarball(archivePath, entries, cfg.SourceDateEpoch); err != nil {
			return fmt.Errorf("write %s: %w", archiveName, err)
		}
		archiveHash, err := hashFile(archivePath)
		if err != nil {
			return err
		}
		binHashes := map[string]string{}
		for name, data := range binaries {
			binHashes[name] = hashBytes(data)
		}
		checksums.Assets[host] = assetInfo{
			Archive: archiveName, SHA256: archiveHash, Binaries: binHashes,
		}
		outputs = append(outputs, archiveName)
	}

	pluginArchiveName := fmt.Sprintf("provright-plugin-%s-dafny%s.tar.gz", cfg.Version, releaseDafnyVersion)
	pluginArchivePath := filepath.Join(staging, pluginArchiveName)
	pluginEntries := []archiveEntry{{name: pluginDLLName, mode: archiveMode, data: pluginBytes}}
	if err := writeTarball(pluginArchivePath, pluginEntries, cfg.SourceDateEpoch); err != nil {
		return fmt.Errorf("write %s: %w", pluginArchiveName, err)
	}
	pluginArchiveHash, err := hashFile(pluginArchivePath)
	if err != nil {
		return err
	}
	checksums.Plugin = pluginInfo{
		Archive: pluginArchiveName, SHA256: pluginArchiveHash,
		DLL: pluginDLLName, DLLSHA256: hashBytes(pluginBytes),
	}
	outputs = append(outputs, pluginArchiveName)

	corpusArchiveName := fmt.Sprintf("provright-corpus-%s.tar.gz", cfg.Version)
	corpusArchivePath := filepath.Join(staging, corpusArchiveName)
	if err := writeTarball(corpusArchivePath, corpusEntries, cfg.SourceDateEpoch); err != nil {
		return fmt.Errorf("write %s: %w", corpusArchiveName, err)
	}
	corpusArchiveHash, err := hashFile(corpusArchivePath)
	if err != nil {
		return err
	}
	checksums.Corpus = corpusInfo{Archive: corpusArchiveName, SHA256: corpusArchiveHash}
	outputs = append(outputs, corpusArchiveName)

	sbomName := sbomFileName(cfg.Version)
	sbomData, err := buildSBOM(checksums, metadata)
	if err != nil {
		return err
	}
	sbomPath := filepath.Join(staging, sbomName)
	if err := os.WriteFile(sbomPath, sbomData, archiveMode); err != nil {
		return fmt.Errorf("write %s: %w", sbomName, err)
	}
	sbomDigest, err := hashFile(sbomPath)
	if err != nil {
		return err
	}
	checksums.SBOM = fileInfo{File: sbomName, SHA256: sbomDigest}

	provenanceName := provenanceFileName(cfg.Version)
	provenanceData, err := buildProvenance(checksums, metadata, sbomName, sbomDigest)
	if err != nil {
		return err
	}
	provenancePath := filepath.Join(staging, provenanceName)
	if err := os.WriteFile(provenancePath, provenanceData, archiveMode); err != nil {
		return fmt.Errorf("write %s: %w", provenanceName, err)
	}
	provenanceDigest, err := hashFile(provenancePath)
	if err != nil {
		return err
	}
	checksums.Provenance = fileInfo{File: provenanceName, SHA256: provenanceDigest}

	sort.Strings(outputs)
	var sums bytes.Buffer
	for _, name := range outputs {
		digest, err := hashFile(filepath.Join(staging, name))
		if err != nil {
			return err
		}
		fmt.Fprintf(&sums, "%s  %s\n", digest, name)
	}
	if err := os.WriteFile(filepath.Join(staging, "SHA256SUMS"), sums.Bytes(), archiveMode); err != nil {
		return fmt.Errorf("write SHA256SUMS: %w", err)
	}
	checksumsData, err := json.MarshalIndent(checksums, "", "  ")
	if err != nil {
		return fmt.Errorf("encode checksums.json: %w", err)
	}
	checksumsData = append(checksumsData, '\n')
	if err := os.WriteFile(filepath.Join(staging, "checksums.json"), checksumsData, archiveMode); err != nil {
		return fmt.Errorf("write checksums.json: %w", err)
	}
	outputs = append(outputs, sbomName, provenanceName, "SHA256SUMS", "checksums.json")
	return moveOutputs(staging, cfg.OutDir, outputs)
}

func buildBinary(moduleRoot string, target buildTarget, command, outPath, version, cacheRoot string) error {
	ldflags := releaseLdflags(version)
	args := []string{"build", "-trimpath", "-buildvcs=false", "-ldflags", ldflags, "-o", outPath, "./cmd/" + command}
	cmd := exec.Command("go", args...)
	cmd.Dir = moduleRoot
	cmd.Env = buildEnv(target.goos, target.goarch, cacheRoot)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("build %s for %s/%s: %w: %s", command, target.goos, target.goarch, err, tail(out.String()))
	}
	return nil
}

func buildEnv(goos, goarch, cacheRoot string) []string {
	return cleanGoEnvironment(goos, goarch, cacheRoot)
}

func cleanGoEnvironment(goos, goarch, cacheRoot string) []string {
	env := make([]string, 0, len(os.Environ())+12)
	for _, item := range os.Environ() {
		key, _, _ := strings.Cut(item, "=")
		switch key {
		case "CGO_ENABLED", "GOOS", "GOARCH", "GOFLAGS", "GOEXPERIMENT", "GOWORK",
			"GOTOOLCHAIN", "GOCACHE", "GOPATH", "GOMODCACHE", "GOENV",
			"GO386", "GOAMD64", "GOARM", "GOARM64", "GOMIPS", "GOMIPS64",
			"GOPPC64", "GORISCV64", "GOWASM", "GOFIPS140", "GODEBUG":
			continue
		}
		env = append(env, item)
	}
	env = append(env,
		"CGO_ENABLED=0",
		"GOFLAGS=",
		"GOEXPERIMENT=",
		"GOWORK=off",
		"GOTOOLCHAIN=local",
		"GOENV=off",
	)
	if goos != "" {
		env = append(env, "GOOS="+goos)
	}
	if goarch != "" {
		env = append(env, "GOARCH="+goarch)
	}
	if cacheRoot != "" {
		env = append(env,
			"GOCACHE="+filepath.Join(cacheRoot, "gocache"),
			"GOPATH="+filepath.Join(cacheRoot, "gopath"),
			"GOMODCACHE="+filepath.Join(cacheRoot, "gomodcache"),
		)
	}
	return env
}

func collectCorpusEntries(corpusDir string) ([]archiveEntry, error) {
	rootEntries, err := os.ReadDir(corpusDir)
	if err != nil {
		return nil, fmt.Errorf("read corpus directory: %w", err)
	}
	allowedTop := map[string]bool{"base": true, "cases": true, "MIGRATION.md": true}
	present := map[string]bool{}
	for _, entry := range rootEntries {
		if entry.Name() == "go.mod" {
			continue
		}
		if !allowedTop[entry.Name()] {
			return nil, fmt.Errorf("unexpected corpus top-level entry %q", entry.Name())
		}
		present[entry.Name()] = true
	}
	for name := range allowedTop {
		if !present[name] {
			return nil, fmt.Errorf("corpus is missing %q", name)
		}
	}
	var entries []archiveEntry
	err = filepath.WalkDir(corpusDir, func(current string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(corpusDir, current)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		name := filepath.ToSlash(rel)
		if name == "go.mod" {
			return nil
		}
		if strings.HasPrefix(name, "recordings/") || name == "recordings" {
			return filepath.SkipDir
		}
		if entry.IsDir() {
			entries = append(entries, archiveEntry{name: name + "/", mode: dirMode, dir: true})
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("corpus entry %s is not a regular file or directory", name)
		}
		data, err := os.ReadFile(current)
		if err != nil {
			return err
		}
		entries = append(entries, archiveEntry{name: name, mode: archiveMode, data: data})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk corpus: %w", err)
	}
	return entries, nil
}

func writeTarball(outPath string, entries []archiveEntry, epoch int64) error {
	sorted := append([]archiveEntry(nil), entries...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].name < sorted[j].name })
	file, err := os.OpenFile(outPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, archiveMode)
	if err != nil {
		return err
	}
	gzw := gzip.NewWriter(file)
	gzw.Header = gzip.Header{OS: 255}
	tw := tar.NewWriter(gzw)
	mtime := time.Unix(epoch, 0).UTC()
	for _, entry := range sorted {
		typeflag := byte(tar.TypeReg)
		size := int64(len(entry.data))
		name := entry.name
		if entry.dir {
			typeflag = tar.TypeDir
			size = 0
			if !strings.HasSuffix(name, "/") {
				name += "/"
			}
		}
		header := &tar.Header{
			Name: name, Mode: entry.mode, Size: size, Typeflag: typeflag,
			ModTime: mtime, Uid: 0, Gid: 0, Uname: "", Gname: "",
			Format: tar.FormatUSTAR,
		}
		if err := tw.WriteHeader(header); err != nil {
			_ = file.Close()
			return err
		}
		if !entry.dir {
			if _, err := tw.Write(entry.data); err != nil {
				_ = file.Close()
				return err
			}
		}
	}
	if err := tw.Close(); err != nil {
		_ = file.Close()
		return err
	}
	if err := gzw.Close(); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

func moveOutputs(staging, outDir string, names []string) error {
	var moved []string
	rollback := func() {
		for _, name := range moved {
			_ = os.Remove(filepath.Join(outDir, name))
		}
	}
	for _, name := range names {
		src := filepath.Join(staging, name)
		dst := filepath.Join(outDir, name)
		if err := os.Rename(src, dst); err != nil {
			rollback()
			return fmt.Errorf("move %s into output directory: %w", name, err)
		}
		moved = append(moved, name)
	}
	return nil
}

func hashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hashFile(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", fmt.Errorf("open %s: %w", filePath, err)
	}
	defer func() { _ = file.Close() }()
	h := sha256.New()
	if _, err := io.CopyBuffer(h, file, make([]byte, supportsCopyBuffer)); err != nil {
		return "", fmt.Errorf("hash %s: %w", filePath, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func tail(output string) string {
	trimmed := strings.TrimSpace(output)
	lines := strings.Split(trimmed, "\n")
	if len(lines) > 5 {
		lines = lines[len(lines)-5:]
	}
	return strings.Join(lines, " | ")
}

func findModuleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err == nil && strings.Contains(string(data), "module github.com/dostark/provright") {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("provright go.mod not found")
		}
		dir = parent
	}
}

func decodeChecksums(data []byte) (Checksums, error) {
	var checksums Checksums
	if err := decodeStrictJSON(data, &checksums, "checksums.json"); err != nil {
		return checksums, err
	}
	if err := validateReleaseVersion(checksums.Version); err != nil {
		return checksums, fmt.Errorf("checksums.json has invalid release metadata: %w", err)
	}
	if err := validateReleaseTag(checksums.Tag, checksums.Version); err != nil {
		return checksums, fmt.Errorf("checksums.json has invalid release metadata: %w", err)
	}
	if checksums.DafnyVersion != releaseDafnyVersion || checksums.SourceDateEpoch < 0 {
		return checksums, errors.New("checksums.json has invalid release metadata")
	}
	if !isGitRevision(checksums.SourceRevision) {
		return checksums, errors.New("checksums.json has invalid source_revision")
	}
	if len(checksums.Assets) != len(supportedHosts) {
		return checksums, errors.New("checksums.json has an unexpected host asset set")
	}
	seenArchives := map[string]bool{}
	for _, host := range supportedHosts {
		goos, goarch, _ := strings.Cut(host, "/")
		asset, ok := checksums.Assets[host]
		wantArchive := fmt.Sprintf("provright-%s-%s-%s.tar.gz", checksums.Version, goos, goarch)
		if !ok || asset.Archive != wantArchive || !isHexDigest(asset.SHA256) || len(asset.Binaries) != 2 ||
			!isHexDigest(asset.Binaries["provright"]) || !isHexDigest(asset.Binaries["provright-corpus"]) {
			return checksums, fmt.Errorf("checksums.json has an invalid asset for %s", host)
		}
		if seenArchives[asset.Archive] {
			return checksums, fmt.Errorf("checksums.json has duplicate archive %q", asset.Archive)
		}
		seenArchives[asset.Archive] = true
	}
	wantPluginArchive := fmt.Sprintf("provright-plugin-%s-dafny%s.tar.gz", checksums.Version, releaseDafnyVersion)
	if checksums.Plugin.Archive != wantPluginArchive || !isHexDigest(checksums.Plugin.SHA256) ||
		checksums.Plugin.DLL != pluginDLLName || !isHexDigest(checksums.Plugin.DLLSHA256) {
		return checksums, errors.New("checksums.json has invalid plugin metadata")
	}
	if seenArchives[checksums.Plugin.Archive] {
		return checksums, fmt.Errorf("checksums.json has duplicate archive %q", checksums.Plugin.Archive)
	}
	seenArchives[checksums.Plugin.Archive] = true
	wantCorpusArchive := fmt.Sprintf("provright-corpus-%s.tar.gz", checksums.Version)
	if checksums.Corpus.Archive != wantCorpusArchive || !isHexDigest(checksums.Corpus.SHA256) {
		return checksums, errors.New("checksums.json has invalid corpus metadata")
	}
	if seenArchives[checksums.Corpus.Archive] {
		return checksums, fmt.Errorf("checksums.json has duplicate archive %q", checksums.Corpus.Archive)
	}
	if checksums.SBOM.File != sbomFileName(checksums.Version) || !isHexDigest(checksums.SBOM.SHA256) {
		return checksums, errors.New("checksums.json has invalid SBOM metadata")
	}
	if checksums.Provenance.File != provenanceFileName(checksums.Version) || !isHexDigest(checksums.Provenance.SHA256) {
		return checksums, errors.New("checksums.json has invalid provenance metadata")
	}
	return checksums, nil
}

func isHexDigest(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, r := range value {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

func parseSHA256SUMS(data []byte) (map[string]string, error) {
	lines := map[string]string{}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "  ", 2)
		if len(parts) != 2 || !isHexDigest(parts[0]) || validateReleaseFileName(parts[1]) != nil {
			return nil, fmt.Errorf("invalid SHA256SUMS line %q", line)
		}
		if _, exists := lines[parts[1]]; exists {
			return nil, fmt.Errorf("duplicate SHA256SUMS entry %q", parts[1])
		}
		lines[parts[1]] = parts[0]
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		return nil, errors.New("SHA256SUMS is empty")
	}
	return lines, nil
}

type releaseShape int

const (
	releaseShapeCurrentUnsigned releaseShape = iota
	releaseShapeCurrentSigned
	releaseShapeLegacy
)

func currentReleaseExpectedNames(checksums Checksums, signed bool) []string {
	names := []string{
		"checksums.json",
		"SHA256SUMS",
		checksums.Plugin.Archive,
		checksums.Corpus.Archive,
		checksums.SBOM.File,
		checksums.Provenance.File,
	}
	for _, host := range sortedTargetHosts() {
		names = append(names, checksums.Assets[host].Archive)
	}
	if signed {
		names = append(names,
			manifestFileName(checksums.Version),
			signatureFileName(checksums.Version),
		)
	}
	sort.Strings(names)
	return names
}

func verifyCurrentRelease(dir string, allowed []releaseShape) (Checksums, []byte, releaseShape, error) {
	cleaned, err := cleanReleaseDirectoryPath(dir, "release path")
	if err != nil {
		return Checksums{}, nil, releaseShapeCurrentUnsigned, err
	}
	names, err := listSafeReleaseEntries(cleaned)
	if err != nil {
		return Checksums{}, nil, releaseShapeCurrentUnsigned, err
	}
	checksumsData, err := readReleaseFile(cleaned, "checksums.json")
	if err != nil {
		return Checksums{}, nil, releaseShapeCurrentUnsigned, err
	}
	checksums, err := decodeChecksums(checksumsData)
	if err != nil {
		return Checksums{}, nil, releaseShapeCurrentUnsigned, err
	}
	manifestName := manifestFileName(checksums.Version)
	signatureName := signatureFileName(checksums.Version)
	shape := releaseShapeCurrentUnsigned
	if slices.Contains(names, manifestName) || slices.Contains(names, signatureName) {
		shape = releaseShapeCurrentSigned
	}
	allowedShape := false
	for _, candidate := range allowed {
		if candidate == shape {
			allowedShape = true
			break
		}
	}
	if !allowedShape {
		if shape == releaseShapeCurrentSigned {
			return Checksums{}, nil, shape, errors.New("signed release files require offline verification with a trust root")
		}
		return Checksums{}, nil, shape, errors.New("release shape is not allowed for this operation")
	}
	if err := auditReleaseFileSet(names, currentReleaseExpectedNames(checksums, shape == releaseShapeCurrentSigned)); err != nil {
		return Checksums{}, nil, shape, err
	}
	sumsData, err := readBoundedRegularFile(filepath.Join(cleaned, "SHA256SUMS"), "SHA256SUMS", maxSHA256SUMSBytes)
	if err != nil {
		return Checksums{}, nil, shape, err
	}
	sums, err := parseSHA256SUMS(sumsData)
	if err != nil {
		return Checksums{}, nil, shape, err
	}
	expectedArchives := map[string]string{}
	for _, host := range supportedHosts {
		asset := checksums.Assets[host]
		expectedArchives[asset.Archive] = asset.SHA256
	}
	expectedArchives[checksums.Plugin.Archive] = checksums.Plugin.SHA256
	expectedArchives[checksums.Corpus.Archive] = checksums.Corpus.SHA256
	if len(sums) != len(expectedArchives) {
		return Checksums{}, nil, shape, fmt.Errorf("SHA256SUMS has %d archives, want %d", len(sums), len(expectedArchives))
	}
	archiveNames := make([]string, 0, len(expectedArchives))
	for name := range expectedArchives {
		archiveNames = append(archiveNames, name)
	}
	sort.Strings(archiveNames)
	for _, name := range archiveNames {
		want := expectedArchives[name]
		got, ok := sums[name]
		if !ok || got != want {
			return Checksums{}, nil, shape, fmt.Errorf("SHA256SUMS mismatch for %s", name)
		}
		actual, err := hashReleaseFile(cleaned, name)
		if err != nil {
			return Checksums{}, nil, shape, err
		}
		if actual != want {
			return Checksums{}, nil, shape, fmt.Errorf("archive digest mismatch for %s", name)
		}
	}

	tempRoot, err := os.MkdirTemp("", verifyTempPrefix)
	if err != nil {
		return Checksums{}, nil, shape, fmt.Errorf("create verification temp directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(tempRoot) }()
	if err := rejectSymlinkComponents(tempRoot, "verification temp directory"); err != nil {
		return Checksums{}, nil, shape, fmt.Errorf("verification temp directory: %w", err)
	}

	for _, host := range supportedHosts {
		asset := checksums.Assets[host]
		extractDir := filepath.Join(tempRoot, strings.ReplaceAll(host, "/", "-"))
		if err := extractArchiveTo(filepath.Join(cleaned, asset.Archive), extractDir); err != nil {
			return Checksums{}, nil, shape, fmt.Errorf("extract %s: %w", asset.Archive, err)
		}
		if err := checkExtractedLayout(extractDir, []string{"provright", "provright-corpus"}, false); err != nil {
			return Checksums{}, nil, shape, fmt.Errorf("%s layout: %w", asset.Archive, err)
		}
		for _, binary := range []string{"provright", "provright-corpus"} {
			actual, err := hashFile(filepath.Join(extractDir, binary))
			if err != nil {
				return Checksums{}, nil, shape, err
			}
			if actual != asset.Binaries[binary] {
				return Checksums{}, nil, shape, fmt.Errorf("extracted %s digest mismatch for %s", binary, host)
			}
		}
	}
	pluginExtract := filepath.Join(tempRoot, "plugin")
	if err := extractArchiveTo(filepath.Join(cleaned, checksums.Plugin.Archive), pluginExtract); err != nil {
		return Checksums{}, nil, shape, fmt.Errorf("extract %s: %w", checksums.Plugin.Archive, err)
	}
	if err := checkExtractedLayout(pluginExtract, []string{pluginDLLName}, false); err != nil {
		return Checksums{}, nil, shape, fmt.Errorf("plugin layout: %w", err)
	}
	pluginHash, err := hashFile(filepath.Join(pluginExtract, pluginDLLName))
	if err != nil {
		return Checksums{}, nil, shape, err
	}
	if pluginHash != checksums.Plugin.DLLSHA256 {
		return Checksums{}, nil, shape, errors.New("extracted plugin DLL digest mismatch")
	}
	corpusExtract := filepath.Join(tempRoot, "corpus")
	if err := extractArchiveTo(filepath.Join(cleaned, checksums.Corpus.Archive), corpusExtract); err != nil {
		return Checksums{}, nil, shape, fmt.Errorf("extract %s: %w", checksums.Corpus.Archive, err)
	}
	if err := checkExtractedLayout(corpusExtract, []string{"base", "cases", "MIGRATION.md"}, true); err != nil {
		return Checksums{}, nil, shape, fmt.Errorf("corpus layout: %w", err)
	}
	if err := corpus.ValidateCorpus(corpusExtract); err != nil {
		return Checksums{}, nil, shape, fmt.Errorf("validate extracted corpus: %w", err)
	}
	if err := verifyReleaseAttestations(cleaned, checksums); err != nil {
		return Checksums{}, nil, shape, err
	}
	return checksums, checksumsData, shape, nil
}

func verifyRelease(dir string) error {
	cleaned, err := cleanReleaseDirectoryPath(dir, "release path")
	if err != nil {
		return err
	}
	checksumsData, err := readReleaseFile(cleaned, "checksums.json")
	if err != nil {
		return err
	}
	if _, err := decodeChecksums(checksumsData); err == nil {
		_, _, _, err := verifyCurrentRelease(cleaned, []releaseShape{releaseShapeCurrentUnsigned, releaseShapeCurrentSigned})
		return err
	}
	if legacy, legacyErr := decodeLegacyChecksums(checksumsData); legacyErr == nil {
		return verifyLegacyRelease(cleaned, legacy)
	}
	_, currentErr := decodeChecksums(checksumsData)
	return currentErr
}

func verifyStructuralRelease(dir string) error {
	cleaned, err := cleanReleaseDirectoryPath(dir, "release path")
	if err != nil {
		return err
	}
	checksumsData, err := readReleaseFile(cleaned, "checksums.json")
	if err != nil {
		return err
	}
	if _, err := decodeChecksums(checksumsData); err == nil {
		_, _, _, err := verifyCurrentRelease(cleaned, []releaseShape{releaseShapeCurrentUnsigned})
		return err
	} else if legacy, legacyErr := decodeLegacyChecksums(checksumsData); legacyErr == nil {
		return verifyLegacyRelease(cleaned, legacy)
	} else {
		return err
	}
}

func extractArchiveTo(archivePath, destDir string) error {
	if err := rejectSymlinkComponents(destDir, "extraction directory"); err != nil {
		return err
	}
	if err := os.MkdirAll(destDir, dirMode); err != nil {
		return err
	}
	file, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer func() { _ = gz.Close() }()
	root, err := os.OpenRoot(destDir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	tr := tar.NewReader(gz)
	seen := map[string]bool{}
	entryCount := 0
	var totalBytes int64
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		entryCount++
		if entryCount > maxReleaseArchiveEntries {
			return fmt.Errorf("archive exceeds %d entries", maxReleaseArchiveEntries)
		}
		name := symbolsFreePath(header.Name, header.Typeflag == tar.TypeDir)
		if name == "" {
			return fmt.Errorf("unsafe archive entry %q", header.Name)
		}
		if seen[name] {
			return fmt.Errorf("duplicate archive entry %q", name)
		}
		seen[name] = true
		if header.Size < 0 || header.Size > maxReleaseArchiveEntryBytes {
			return fmt.Errorf("archive entry %q size %d exceeds limit %d", name, header.Size, maxReleaseArchiveEntryBytes)
		}
		totalBytes += header.Size
		if totalBytes > maxReleaseArchiveTotalBytes {
			return fmt.Errorf("archive total size %d exceeds limit %d", totalBytes, maxReleaseArchiveTotalBytes)
		}
		switch header.Typeflag {
		case tar.TypeDir:
			if err := root.MkdirAll(name, dirMode); err != nil {
				return err
			}
			if err := root.Chmod(name, dirMode); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if dir := path.Dir(name); dir != "." {
				if err := root.MkdirAll(dir, dirMode); err != nil {
					return err
				}
			}
			out, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, archiveMode)
			if err != nil {
				return err
			}
			written, copyErr := io.Copy(out, tr)
			closeErr := out.Close()
			if copyErr != nil || written != header.Size || closeErr != nil {
				if copyErr != nil {
					return copyErr
				}
				if written != header.Size {
					return fmt.Errorf("short archive entry %q", name)
				}
				return closeErr
			}
			if err := root.Chmod(name, archiveMode); err != nil {
				return err
			}
		default:
			return fmt.Errorf("archive entry %q is not a regular file or directory", name)
		}
	}
	return nil
}

func symbolsFreePath(name string, isDir bool) string {
	if name == "" || strings.HasPrefix(name, "/") || strings.ContainsAny(name, "\\\x00") || path.IsAbs(name) {
		return ""
	}
	if isDir {
		name = strings.TrimSuffix(name, "/")
	} else if strings.HasSuffix(name, "/") {
		return ""
	}
	if name == "" || name == "." {
		return ""
	}
	for _, segment := range strings.Split(name, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return ""
		}
	}
	return name
}

func checkExtractedLayout(dir string, allowedRoot []string, allowDirs bool) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	allowed := map[string]bool{}
	for _, name := range allowedRoot {
		allowed[name] = true
	}
	for _, entry := range entries {
		if !allowed[entry.Name()] {
			return fmt.Errorf("unexpected root entry %q", entry.Name())
		}
		if entry.IsDir() {
			if !allowDirs {
				return fmt.Errorf("unexpected directory %q", entry.Name())
			}
			continue
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("root entry %q is not regular", entry.Name())
		}
	}
	for _, name := range allowedRoot {
		info, err := os.Lstat(filepath.Join(dir, name))
		if err != nil {
			return fmt.Errorf("missing %q: %w", name, err)
		}
		if info.IsDir() && !allowDirs {
			return fmt.Errorf("%q is a directory", name)
		}
	}
	return nil
}
