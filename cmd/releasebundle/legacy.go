package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dostark/provright/internal/corpus"
)

type legacyChecksums struct {
	Version         string               `json:"version"`
	Tag             string               `json:"tag"`
	DafnyVersion    string               `json:"dafny_version"`
	SourceDateEpoch int64                `json:"source_date_epoch"`
	Assets          map[string]assetInfo `json:"assets"`
	Plugin          pluginInfo           `json:"plugin"`
	Corpus          corpusInfo           `json:"corpus"`
}

type legacyRelease struct {
	Version         string
	Tag             string
	DafnyVersion    string
	SourceDateEpoch int64
	Assets          map[string]assetInfo
	Plugin          pluginInfo
	Corpus          corpusInfo
	Prefix          string
	BinaryNames     [2]string
}

func decodeLegacyChecksums(data []byte) (legacyRelease, error) {
	var raw legacyChecksums
	if err := decodeStrictJSON(data, &raw, "legacy checksums.json"); err != nil {
		return legacyRelease{}, err
	}
	if err := validateReleaseVersion(raw.Version); err != nil {
		return legacyRelease{}, fmt.Errorf("legacy checksums.json has invalid release metadata: %w", err)
	}
	if err := validateReleaseTag(raw.Tag, raw.Version); err != nil {
		return legacyRelease{}, fmt.Errorf("legacy checksums.json has invalid release metadata: %w", err)
	}
	if raw.DafnyVersion != releaseDafnyVersion || raw.SourceDateEpoch < 0 {
		return legacyRelease{}, errors.New("legacy checksums.json has invalid release metadata")
	}
	if len(raw.Assets) != len(supportedHosts) {
		return legacyRelease{}, errors.New("legacy checksums.json has an unexpected host asset set")
	}
	prefix := ""
	prefixes := []struct {
		name     string
		binaries [2]string
	}{
		{name: "provright", binaries: [2]string{"provright", "provright-corpus"}},
		{name: "dafnygate", binaries: [2]string{"dafnygate", "dafnygate-corpus"}},
	}
	seenArchives := map[string]bool{}
	for _, host := range supportedHosts {
		goos, goarch, _ := strings.Cut(host, "/")
		asset, ok := raw.Assets[host]
		if !ok || len(asset.Binaries) != 2 {
			return legacyRelease{}, fmt.Errorf("legacy checksums.json has an invalid asset for %s", host)
		}
		hostPrefix := ""
		for _, candidate := range prefixes {
			b := asset.Binaries
			if b[candidate.binaries[0]] != "" && b[candidate.binaries[1]] != "" {
				hostPrefix = candidate.name
				break
			}
		}
		if hostPrefix == "" || (prefix != "" && prefix != hostPrefix) {
			return legacyRelease{}, fmt.Errorf("legacy checksums.json has invalid binary names for %s", host)
		}
		prefix = hostPrefix
		wantArchive := fmt.Sprintf("%s-%s-%s-%s.tar.gz", prefix, raw.Version, goos, goarch)
		binaryNames := [2]string{prefix, prefix + "-corpus"}
		if asset.Archive != wantArchive || !isHexDigest(asset.SHA256) ||
			!isHexDigest(asset.Binaries[binaryNames[0]]) ||
			!isHexDigest(asset.Binaries[binaryNames[1]]) {
			return legacyRelease{}, fmt.Errorf("legacy checksums.json has an invalid asset for %s", host)
		}
		if seenArchives[asset.Archive] {
			return legacyRelease{}, fmt.Errorf("legacy checksums.json has duplicate archive %q", asset.Archive)
		}
		seenArchives[asset.Archive] = true
	}
	wantPlugin := fmt.Sprintf("%s-plugin-%s-dafny%s.tar.gz", prefix, raw.Version, releaseDafnyVersion)
	if raw.Plugin.Archive != wantPlugin || !isHexDigest(raw.Plugin.SHA256) ||
		raw.Plugin.DLL != pluginDLLName || !isHexDigest(raw.Plugin.DLLSHA256) {
		return legacyRelease{}, errors.New("legacy checksums.json has invalid plugin metadata")
	}
	if seenArchives[raw.Plugin.Archive] {
		return legacyRelease{}, fmt.Errorf("legacy checksums.json has duplicate archive %q", raw.Plugin.Archive)
	}
	seenArchives[raw.Plugin.Archive] = true
	wantCorpus := fmt.Sprintf("%s-corpus-%s.tar.gz", prefix, raw.Version)
	if raw.Corpus.Archive != wantCorpus || !isHexDigest(raw.Corpus.SHA256) {
		return legacyRelease{}, errors.New("legacy checksums.json has invalid corpus metadata")
	}
	if seenArchives[raw.Corpus.Archive] {
		return legacyRelease{}, fmt.Errorf("legacy checksums.json has duplicate archive %q", raw.Corpus.Archive)
	}
	return legacyRelease{
		Version:         raw.Version,
		Tag:             raw.Tag,
		DafnyVersion:    raw.DafnyVersion,
		SourceDateEpoch: raw.SourceDateEpoch,
		Assets:          raw.Assets,
		Plugin:          raw.Plugin,
		Corpus:          raw.Corpus,
		Prefix:          prefix,
		BinaryNames:     [2]string{prefix, prefix + "-corpus"},
	}, nil
}

func legacyExpectedNames(legacy legacyRelease) []string {
	names := []string{
		"checksums.json",
		"SHA256SUMS",
		legacy.Plugin.Archive,
		legacy.Corpus.Archive,
	}
	for _, host := range sortedTargetHosts() {
		names = append(names, legacy.Assets[host].Archive)
	}
	sort.Strings(names)
	return names
}

func verifyLegacyRelease(dir string, legacy legacyRelease) error {
	cleaned, err := cleanReleaseDirectoryPath(dir, "release path")
	if err != nil {
		return err
	}
	names, err := listSafeReleaseEntries(cleaned)
	if err != nil {
		return err
	}
	if err := auditReleaseFileSet(names, legacyExpectedNames(legacy)); err != nil {
		return err
	}
	sumsData, err := readBoundedRegularFile(filepath.Join(cleaned, "SHA256SUMS"), "SHA256SUMS", maxSHA256SUMSBytes)
	if err != nil {
		return err
	}
	sums, err := parseSHA256SUMS(sumsData)
	if err != nil {
		return err
	}
	expectedArchives := map[string]string{}
	for _, host := range supportedHosts {
		asset := legacy.Assets[host]
		expectedArchives[asset.Archive] = asset.SHA256
	}
	expectedArchives[legacy.Plugin.Archive] = legacy.Plugin.SHA256
	expectedArchives[legacy.Corpus.Archive] = legacy.Corpus.SHA256
	if len(sums) != len(expectedArchives) {
		return fmt.Errorf("SHA256SUMS has %d archives, want %d", len(sums), len(expectedArchives))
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
			return fmt.Errorf("SHA256SUMS mismatch for %s", name)
		}
		actual, err := hashReleaseFile(cleaned, name)
		if err != nil {
			return err
		}
		if actual != want {
			return fmt.Errorf("archive digest mismatch for %s", name)
		}
	}
	tempRoot, err := os.MkdirTemp("", verifyTempPrefix)
	if err != nil {
		return fmt.Errorf("create verification temp directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(tempRoot) }()
	if err := rejectSymlinkComponents(tempRoot, "verification temp directory"); err != nil {
		return fmt.Errorf("verification temp directory: %w", err)
	}
	for _, host := range supportedHosts {
		asset := legacy.Assets[host]
		extractDir := filepath.Join(tempRoot, strings.ReplaceAll(host, "/", "-"))
		if err := extractArchiveTo(filepath.Join(cleaned, asset.Archive), extractDir); err != nil {
			return fmt.Errorf("extract %s: %w", asset.Archive, err)
		}
		if err := checkExtractedLayout(extractDir, []string{legacy.BinaryNames[0], legacy.BinaryNames[1]}, false); err != nil {
			return fmt.Errorf("%s layout: %w", asset.Archive, err)
		}
		for _, binary := range legacy.BinaryNames {
			actual, err := hashFile(filepath.Join(extractDir, binary))
			if err != nil {
				return err
			}
			if actual != asset.Binaries[binary] {
				return fmt.Errorf("extracted %s digest mismatch for %s", binary, host)
			}
		}
	}
	pluginExtract := filepath.Join(tempRoot, "plugin")
	if err := extractArchiveTo(filepath.Join(cleaned, legacy.Plugin.Archive), pluginExtract); err != nil {
		return fmt.Errorf("extract %s: %w", legacy.Plugin.Archive, err)
	}
	if err := checkExtractedLayout(pluginExtract, []string{pluginDLLName}, false); err != nil {
		return fmt.Errorf("plugin layout: %w", err)
	}
	pluginHash, err := hashFile(filepath.Join(pluginExtract, pluginDLLName))
	if err != nil {
		return err
	}
	if pluginHash != legacy.Plugin.DLLSHA256 {
		return errors.New("extracted plugin DLL digest mismatch")
	}
	corpusExtract := filepath.Join(tempRoot, "corpus")
	if err := extractArchiveTo(filepath.Join(cleaned, legacy.Corpus.Archive), corpusExtract); err != nil {
		return fmt.Errorf("extract %s: %w", legacy.Corpus.Archive, err)
	}
	if err := checkExtractedLayout(corpusExtract, []string{"base", "cases", "MIGRATION.md"}, true); err != nil {
		return fmt.Errorf("corpus layout: %w", err)
	}
	if err := corpus.ValidateCorpus(corpusExtract); err != nil {
		return fmt.Errorf("validate extracted corpus: %w", err)
	}
	return nil
}
