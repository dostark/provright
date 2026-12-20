package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dostark/provright/internal/corpus"
	releaseprototype "github.com/dostark/provright/internal/releaseprototype"
)

const (
	offlineReportSchemaVersion = 1
	offlineStatusValid         = "valid"
	offlineStatusInvalid       = "invalid"
	offlineStatusUnverifiable  = "unverifiable"
	offlineTempPrefix          = "provright-offline-verify-"
)

type offlineVerificationReport struct {
	SchemaVersion   int                   `json:"schema_version"`
	Status          string                `json:"status"`
	Version         string                `json:"version,omitempty"`
	Tag             string                `json:"tag,omitempty"`
	TagCommit       string                `json:"tag_commit,omitempty"`
	DafnyVersion    string                `json:"dafny_version,omitempty"`
	SourceDateEpoch int64                 `json:"source_date_epoch,omitempty"`
	SourceRevision  string                `json:"source_revision,omitempty"`
	ChecksumsSHA256 string                `json:"checksums_sha256,omitempty"`
	SHA256SUMSHA256 string                `json:"sha256sums_sha256,omitempty"`
	Signer          *releaseReceiptSigner `json:"signer,omitempty"`
	Reasons         []string              `json:"reasons"`
}

type offlineVerifier struct {
	dir             string
	trustRootPath   string
	tempRoot        string
	report          offlineVerificationReport
	seenReasons     map[string]bool
	hasInvalid      bool
	hasUnverifiable bool
}

func verifyOfflineRelease(dir, trustRootPath string) offlineVerificationReport {
	verifier := &offlineVerifier{
		dir:           dir,
		trustRootPath: trustRootPath,
		report: offlineVerificationReport{
			SchemaVersion: offlineReportSchemaVersion,
			Reasons:       []string{},
		},
		seenReasons: map[string]bool{},
	}
	verifier.run()
	verifier.finalize()
	if verifier.tempRoot != "" {
		_ = os.RemoveAll(verifier.tempRoot)
	}
	return verifier.report
}

func (v *offlineVerifier) addReason(reason string) {
	if !v.seenReasons[reason] {
		v.seenReasons[reason] = true
		v.report.Reasons = append(v.report.Reasons, reason)
	}
}

func (v *offlineVerifier) addInvalid(format string, args ...any) {
	v.hasInvalid = true
	v.addReason(fmt.Sprintf(format, args...))
}

func (v *offlineVerifier) addUnverifiable(format string, args ...any) {
	v.hasUnverifiable = true
	v.addReason(fmt.Sprintf(format, args...))
}

func (v *offlineVerifier) finalize() {
	type replacement struct {
		path     string
		label    string
		absolute bool
	}
	replacements := make([]replacement, 0, 12)
	addReplacement := func(path, label string) {
		if path == "" || path == "." {
			return
		}
		addPath := func(candidate string) {
			if candidate == "" || candidate == "." {
				return
			}
			for _, existing := range replacements {
				if existing.path == candidate && existing.label == label {
					return
				}
			}
			replacements = append(replacements, replacement{
				path:     candidate,
				label:    label,
				absolute: filepath.IsAbs(candidate),
			})
		}
		cleaned := filepath.Clean(path)
		addPath(cleaned)
		if cleaned != path && cleaned != "." {
			addPath(path)
		}
		if absolute, err := filepath.Abs(path); err == nil && absolute != cleaned && absolute != path {
			addPath(absolute)
		}
	}
	addReplacement(v.dir, "<release>")
	addReplacement(v.trustRootPath, "<trust-root>")
	addReplacement(v.tempRoot, "<extraction>")
	for i, reason := range v.report.Reasons {
		for _, replacement := range replacements {
			if replacement.absolute {
				reason = strings.ReplaceAll(reason, replacement.path, replacement.label)
			} else {
				reason = redactRelativePath(reason, replacement.path, replacement.label)
			}
		}
		v.report.Reasons[i] = reason
	}
	switch {
	case v.hasInvalid:
		v.report.Status = offlineStatusInvalid
	case v.hasUnverifiable:
		v.report.Status = offlineStatusUnverifiable
	default:
		v.report.Status = offlineStatusValid
	}
	if v.report.Reasons == nil {
		v.report.Reasons = []string{}
	}
}

func redactRelativePath(text, path, label string) string {
	if text == "" || path == "" {
		return text
	}
	var builder strings.Builder
	start := 0
	for offset := 0; offset <= len(text)-len(path); {
		index := strings.Index(text[offset:], path)
		if index < 0 {
			break
		}
		index += offset
		end := index + len(path)
		if relativePathStartBoundary(text, index) && relativePathEndBoundary(text, end) {
			builder.WriteString(text[start:index])
			builder.WriteString(label)
			start = end
			offset = end
			continue
		}
		offset = index + 1
	}
	builder.WriteString(text[start:])
	return builder.String()
}

func relativePathStartBoundary(text string, index int) bool {
	if index == 0 {
		return true
	}
	switch text[index-1] {
	case ' ', '\t', '\n', '\r', '"', '\'', '`', '(', '[', '{', '<', ':', '=', ',', ';':
		return true
	}
	return false
}

func relativePathEndBoundary(text string, index int) bool {
	if index >= len(text) {
		return false
	}
	return text[index] == '/' || text[index] == '\\'
}

func (v *offlineVerifier) run() {
	if err := rejectSymlinkComponents(v.dir, "release path"); err != nil {
		if errors.Is(err, errSymlinkComponent) {
			v.addInvalid("release path contains a symlink")
		} else {
			v.addUnverifiable("release directory is unavailable")
		}
		return
	}
	v.dir = filepath.Clean(v.dir)
	info, err := os.Lstat(v.dir)
	if err != nil {
		v.addUnverifiable("release directory is unavailable")
		return
	}
	if info.Mode()&os.ModeSymlink != 0 {
		v.addInvalid("release path contains a symlink")
		return
	}
	if !info.IsDir() {
		v.addInvalid("release path is not a plain directory")
		return
	}
	entries, err := os.ReadDir(v.dir)
	if err != nil {
		v.addUnverifiable("release directory cannot be read")
		return
	}
	actualNames := make([]string, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		actualNames = append(actualNames, name)
		entryPath := filepath.Join(v.dir, name)
		entryInfo, err := os.Lstat(entryPath)
		if err != nil {
			v.addInvalid("release entry %s cannot be read", name)
			continue
		}
		if entryInfo.Mode()&os.ModeSymlink != 0 {
			v.addInvalid("release path contains a symlink entry %s", name)
			continue
		}
		if !entryInfo.Mode().IsRegular() {
			v.addInvalid("release entry %s is not a regular file", name)
		}
	}
	slices.Sort(actualNames)
	if v.hasInvalid {
		return
	}

	checksumsData, err := readReleaseFile(v.dir, "checksums.json")
	if err != nil {
		v.addInvalid("checksums.json: %v", err)
		return
	}
	checksums, err := decodeChecksums(checksumsData)
	if err != nil {
		if _, legacyErr := decodeLegacyChecksums(checksumsData); legacyErr == nil {
			v.addInvalid("checksums.json: legacy release schema requires -verify -structural")
		} else {
			v.addInvalid("checksums.json: %v", err)
		}
		return
	}
	v.report.Version = checksums.Version
	v.report.Tag = checksums.Tag
	v.report.DafnyVersion = checksums.DafnyVersion
	v.report.SourceDateEpoch = checksums.SourceDateEpoch
	v.report.SourceRevision = checksums.SourceRevision
	v.report.ChecksumsSHA256 = hashBytes(checksumsData)
	manifestName := manifestFileName(checksums.Version)
	signatureName := signatureFileName(checksums.Version)
	expectedNames := offlineExpectedFileNames(checksums, manifestName, signatureName)

	var sums map[string]string
	sumsOK := false
	sumsData, sumsErr := readReleaseFile(v.dir, "SHA256SUMS")
	if sumsErr != nil {
		v.addInvalid("SHA256SUMS: %v", sumsErr)
	} else {
		sums, err = parseSHA256SUMS(sumsData)
		if err != nil {
			v.addInvalid("SHA256SUMS: %v", err)
		} else {
			sumsOK = true
			v.report.SHA256SUMSHA256 = hashBytes(sumsData)
		}
	}

	var manifest releaseprototype.ReleaseManifest
	manifestOK := false
	manifestData, manifestErr := readReleaseFile(v.dir, manifestName)
	if manifestErr != nil {
		v.addInvalid("release manifest: %v", manifestErr)
	} else if err := decodeStrictJSON(manifestData, &manifest, "release manifest"); err != nil {
		v.addInvalid("release manifest: %v", err)
	} else {
		manifestOK = true
		v.report.TagCommit = manifest.TagCommit
	}

	var bundle releaseprototype.SignatureBundle
	signatureOK := false
	signatureData, signatureErr := readReleaseFile(v.dir, signatureName)
	if signatureErr != nil {
		v.addInvalid("signature bundle: %v", signatureErr)
	} else if err := decodeStrictJSON(signatureData, &bundle, "signature bundle"); err != nil {
		v.addInvalid("signature bundle: %v", err)
	} else {
		signatureOK = true
	}

	for _, name := range expectedNames {
		if !slices.Contains(actualNames, name) {
			v.addInvalid("missing asset: %s", name)
		}
	}
	for _, name := range actualNames {
		if !slices.Contains(expectedNames, name) {
			v.addInvalid("extra asset: %s", name)
		}
	}

	bindingOK := false
	if manifestOK && sumsData != nil {
		if err := verifyManifestBinding(manifest, checksums, checksumsData, sumsData); err != nil {
			v.addInvalid("release manifest: %v", err)
		} else {
			bindingOK = true
		}
	}
	if manifestOK && sumsOK && bindingOK {
		v.checkSHA256SUMSAgainstManifest(manifest, sums, checksums)
	}
	if manifestOK && bindingOK {
		artifacts := slices.Clone(manifest.Artifacts)
		slices.SortFunc(artifacts, func(a, b releaseprototype.Artifact) int {
			if cmp := strings.Compare(a.Name, b.Name); cmp != 0 {
				return cmp
			}
			return strings.Compare(a.SHA256, b.SHA256)
		})
		for _, artifact := range artifacts {
			if err := validateReleaseFileName(artifact.Name); err != nil {
				v.addInvalid("release manifest: %v", err)
				continue
			}
			digest, err := hashReleaseFile(v.dir, artifact.Name)
			if err != nil {
				v.addInvalid("digest mismatch for %s: %v", artifact.Name, err)
				continue
			}
			if digest != artifact.SHA256 {
				v.addInvalid("digest mismatch for %s: %s != %s", artifact.Name, digest, artifact.SHA256)
			}
		}
	}
	if manifestOK && signatureOK {
		v.verifySignature(manifest, bundle)
	}

	v.verifyAttestations(checksums, manifest, bindingOK)
	v.verifyExtraction(checksums)
}

func offlineExpectedFileNames(checksums Checksums, manifestName, signatureName string) []string {
	names := []string{
		"checksums.json",
		"SHA256SUMS",
		manifestName,
		signatureName,
		checksums.Plugin.Archive,
		checksums.Corpus.Archive,
		checksums.SBOM.File,
		checksums.Provenance.File,
	}
	for _, host := range sortedTargetHosts() {
		names = append(names, checksums.Assets[host].Archive)
	}
	slices.Sort(names)
	return names
}

func (v *offlineVerifier) checkSHA256SUMSAgainstManifest(manifest releaseprototype.ReleaseManifest, sums map[string]string, checksums Checksums) {
	manifestDigests := map[string]string{}
	for _, artifact := range manifest.Artifacts {
		manifestDigests[artifact.Name] = artifact.SHA256
	}
	expectedArchives := map[string]bool{}
	for _, host := range sortedTargetHosts() {
		expectedArchives[checksums.Assets[host].Archive] = true
	}
	expectedArchives[checksums.Plugin.Archive] = true
	expectedArchives[checksums.Corpus.Archive] = true
	expectedNames := make([]string, 0, len(expectedArchives))
	for name := range expectedArchives {
		expectedNames = append(expectedNames, name)
	}
	slices.Sort(expectedNames)
	for _, name := range expectedNames {
		manifestDigest, inManifest := manifestDigests[name]
		got, inSums := sums[name]
		if !inManifest || !inSums || got != manifestDigest {
			v.addInvalid("SHA256SUMS mismatch for %s", name)
		}
	}
	sumNames := make([]string, 0, len(sums))
	for name := range sums {
		sumNames = append(sumNames, name)
	}
	slices.Sort(sumNames)
	for _, name := range sumNames {
		if !expectedArchives[name] {
			v.addInvalid("SHA256SUMS contains unexpected archive %s", name)
		}
	}
}

func (v *offlineVerifier) verifySignature(manifest releaseprototype.ReleaseManifest, bundle releaseprototype.SignatureBundle) {
	if v.trustRootPath == "" {
		v.addUnverifiable("trust root is required for signed release verification")
		return
	}
	if err := rejectSymlinkComponents(v.trustRootPath, "trust root path"); err != nil {
		if errors.Is(err, errSymlinkComponent) {
			v.addInvalid("trust root path contains a symlink")
			return
		}
		v.addUnverifiable("trust root is unavailable")
		return
	}
	info, err := os.Lstat(v.trustRootPath)
	if err != nil {
		if os.IsNotExist(err) {
			v.addUnverifiable("trust root is unavailable")
		} else {
			v.addUnverifiable("trust root is unavailable: %v", err)
		}
		return
	}
	if info.Mode()&os.ModeSymlink != 0 {
		v.addInvalid("trust root path contains a symlink")
		return
	}
	if !info.Mode().IsRegular() && !info.IsDir() {
		v.addInvalid("trust root is not a regular file or directory")
		return
	}
	root, _, err := loadTrustRoot(v.trustRootPath)
	if err != nil {
		v.addInvalid("trust root: %v", err)
		return
	}
	if err := releaseprototype.Verify(manifest, &root, bundle); err != nil {
		v.addInvalid("signature: %v", err)
		return
	}
	v.report.Signer = &releaseReceiptSigner{
		Kind:   manifest.Signer.Kind,
		ID:     manifest.Signer.ID,
		Issuer: manifest.Signer.Issuer,
	}
}

func (v *offlineVerifier) verifyAttestations(checksums Checksums, manifest releaseprototype.ReleaseManifest, manifestOK bool) {
	var sbomDoc sbomDocument
	sbomOK := false
	sbomData, err := readReleaseFile(v.dir, checksums.SBOM.File)
	if err != nil {
		v.addInvalid("SBOM: %v", err)
	} else {
		if hashBytes(sbomData) != checksums.SBOM.SHA256 {
			v.addInvalid("SBOM digest mismatch for %s", checksums.SBOM.File)
		}
		doc, err := parseSBOM(sbomData)
		if err != nil {
			v.addInvalid("SBOM: %v", err)
		} else {
			sbomDoc = doc
			sbomOK = true
		}
	}

	var statement provenanceStatement
	provenanceOK := false
	provenanceData, err := readReleaseFile(v.dir, checksums.Provenance.File)
	if err != nil {
		v.addInvalid("provenance: %v", err)
	} else {
		if hashBytes(provenanceData) != checksums.Provenance.SHA256 {
			v.addInvalid("provenance digest mismatch for %s", checksums.Provenance.File)
		}
		parsed, err := parseProvenance(provenanceData)
		if err != nil {
			v.addInvalid("provenance: %v", err)
		} else {
			statement = parsed
			provenanceOK = true
			if err := verifyProvenance(statement, checksums); err != nil {
				v.addInvalid("provenance: %v", err)
			}
			if err := requireReproducibleProvenance(statement); err != nil {
				v.addInvalid("provenance: %v", err)
			}
			if manifestOK {
				if err := validateProvenanceSigning(statement, manifest.Signer, true); err != nil {
					v.addInvalid("provenance: %v", err)
				}
			}
		}
	}
	if sbomOK && provenanceOK {
		if err := verifySBOMRelease(sbomDoc, checksums, statement); err != nil {
			v.addInvalid("SBOM: %v", err)
		}
	}
}

func (v *offlineVerifier) verifyExtraction(checksums Checksums) {
	tempRoot, err := os.MkdirTemp("", offlineTempPrefix)
	if err != nil {
		v.addUnverifiable("extraction: %v", err)
		return
	}
	if err := rejectSymlinkComponents(tempRoot, "extraction directory"); err != nil {
		if errors.Is(err, errSymlinkComponent) {
			v.addInvalid("extraction path contains a symlink")
		} else {
			v.addUnverifiable("extraction: %v", err)
		}
		_ = os.RemoveAll(tempRoot)
		return
	}
	v.tempRoot = tempRoot
	for _, host := range sortedTargetHosts() {
		asset := checksums.Assets[host]
		extractDir := filepath.Join(tempRoot, strings.ReplaceAll(host, "/", "-"))
		if err := extractArchiveTo(filepath.Join(v.dir, asset.Archive), extractDir); err != nil {
			v.addInvalid("archive %s: %v", asset.Archive, err)
			continue
		}
		if err := checkExtractedLayout(extractDir, []string{"provright", "provright-corpus"}, false); err != nil {
			v.addInvalid("archive %s layout: %v", asset.Archive, err)
			continue
		}
		for _, binary := range []string{"provright", "provright-corpus"} {
			digest, err := hashFile(filepath.Join(extractDir, binary))
			if err != nil {
				v.addInvalid("archive %s binary %s: %v", asset.Archive, binary, err)
				continue
			}
			if digest != asset.Binaries[binary] {
				v.addInvalid("digest mismatch for extracted %s %s", host, binary)
			}
		}
	}
	pluginDir := filepath.Join(tempRoot, "plugin")
	if err := extractArchiveTo(filepath.Join(v.dir, checksums.Plugin.Archive), pluginDir); err != nil {
		v.addInvalid("archive %s: %v", checksums.Plugin.Archive, err)
	} else if err := checkExtractedLayout(pluginDir, []string{pluginDLLName}, false); err != nil {
		v.addInvalid("archive %s layout: %v", checksums.Plugin.Archive, err)
	} else {
		digest, err := hashFile(filepath.Join(pluginDir, pluginDLLName))
		if err != nil {
			v.addInvalid("archive %s plugin DLL: %v", checksums.Plugin.Archive, err)
		} else if digest != checksums.Plugin.DLLSHA256 {
			v.addInvalid("digest mismatch for extracted plugin DLL")
		}
	}
	corpusDir := filepath.Join(tempRoot, "corpus")
	if err := extractArchiveTo(filepath.Join(v.dir, checksums.Corpus.Archive), corpusDir); err != nil {
		v.addInvalid("corpus archive %s: %v", checksums.Corpus.Archive, err)
		return
	}
	if err := checkExtractedLayout(corpusDir, []string{"base", "cases", "MIGRATION.md"}, true); err != nil {
		v.addInvalid("corpus layout: %v", err)
		return
	}
	if err := corpus.ValidateCorpus(corpusDir); err != nil {
		v.addInvalid("corpus: %v", err)
	}
}

func renderOfflineVerificationReport(report offlineVerificationReport) ([]byte, error) {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode offline verification report: %w", err)
	}
	return append(data, '\n'), nil
}
