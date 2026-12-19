package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"

	releaseprototype "github.com/dostark/provright/internal/releaseprototype"
)

const (
	spdxVersion                 = "SPDX-2.3"
	spdxDataLicense             = "CC0-1.0"
	spdxDocumentID              = "SPDXRef-DOCUMENT"
	releaseWorkflowIdentity     = "https://github.com/dostark/provright/.github/workflows/release.yml"
	releaseSigningJobIdentity   = "https://github.com/dostark/provright/.github/workflows/release.yml#job:sign"
	releaseBuildType            = "https://github.com/dostark/provright/release-bundle@v1"
	inTotoStatementType         = "https://in-toto.io/Statement/v1"
	slsaProvenancePredicateType = "https://slsa.dev/provenance/v1"
	releaseBundleSchemaVersion  = 1

	spdxSourceID        = "SPDXRef-Package-source"
	spdxGoID            = "SPDXRef-Package-go"
	spdxDotnetSDKID     = "SPDXRef-Package-dotnet-sdk"
	spdxDotnetRuntimeID = "SPDXRef-Package-dotnet-runtime"
	spdxDafnyID         = "SPDXRef-Package-dafny"
	spdxPluginArchiveID = "SPDXRef-Package-plugin-archive"
	spdxPluginDLLID     = "SPDXRef-Package-plugin-dll"
	spdxCorpusArchiveID = "SPDXRef-Package-corpus-archive"
)

type releaseMetadata struct {
	SourceRevision string
	GoVersion      string
	BuilderID      string
	Reproducible   bool
	Plugin         pluginBuildInputs
}

func cloneReleaseMetadata(metadata releaseMetadata) releaseMetadata {
	metadata.Plugin.DafnyAssemblies = slices.Clone(metadata.Plugin.DafnyAssemblies)
	return metadata
}

func validateReleaseMetadata(metadata releaseMetadata) error {
	if !isGitRevision(metadata.SourceRevision) {
		return fmt.Errorf("release metadata source_revision %q is invalid", metadata.SourceRevision)
	}
	if metadata.GoVersion != pinnedGoVersion {
		return fmt.Errorf("release metadata go_version %q does not match pinned %s", metadata.GoVersion, pinnedGoVersion)
	}
	if metadata.BuilderID != releaseWorkflowIdentity {
		return fmt.Errorf("unsupported release workflow identity %q", metadata.BuilderID)
	}
	plugin := metadata.Plugin
	if plugin.DotnetSDKVersion == "" || plugin.DotnetRuntimeVersion == "" ||
		plugin.DafnyVersion == "" || len(plugin.DafnyAssemblies) == 0 {
		return errors.New("release metadata requires complete plugin build inputs")
	}
	seen := map[string]bool{}
	for _, assembly := range plugin.DafnyAssemblies {
		if assembly.Name == "" || !isHexDigest(assembly.SHA256) || seen[assembly.Name] {
			return fmt.Errorf("release metadata has an invalid Dafny assembly input %+v", assembly)
		}
		seen[assembly.Name] = true
	}
	return nil
}

func resolveReleaseMetadata(cfg releaseConfig, moduleRoot string) (releaseMetadata, error) {
	if cfg.BuildMetadata != nil {
		metadata := cloneReleaseMetadata(*cfg.BuildMetadata)
		if err := validateReleaseMetadata(metadata); err != nil {
			return releaseMetadata{}, err
		}
		return metadata, nil
	}
	if cfg.SourceRevision != "" {
		return releaseMetadata{}, errors.New("source revision override is not supported for release builds")
	}
	sourceRevision, err := resolveTaggedSourceRevision(moduleRoot, cfg.Tag)
	if err != nil {
		return releaseMetadata{}, err
	}
	goVersion, err := resolveGoVersion(moduleRoot)
	if err != nil {
		return releaseMetadata{}, err
	}
	dafnyHome, err := resolveDafnyHome(cfg.DafnyHome)
	if err != nil {
		return releaseMetadata{}, err
	}
	plugin, _, err := resolvePluginToolchain(dafnyHome)
	if err != nil {
		return releaseMetadata{}, err
	}
	metadata := releaseMetadata{
		SourceRevision: sourceRevision,
		GoVersion:      goVersion,
		BuilderID:      releaseWorkflowIdentity,
		Plugin:         plugin,
	}
	if err := validateReleaseMetadata(metadata); err != nil {
		return releaseMetadata{}, err
	}
	return metadata, nil
}

func sbomFileName(version string) string {
	return fmt.Sprintf("provright-%s.spdx.json", version)
}

func provenanceFileName(version string) string {
	return fmt.Sprintf("provright-%s-provenance.json", version)
}

type sbomDocument struct {
	SPDXVersion       string             `json:"spdxVersion"`
	DataLicense       string             `json:"dataLicense"`
	SPDXID            string             `json:"SPDXID"`
	Name              string             `json:"name"`
	DocumentNamespace string             `json:"documentNamespace"`
	CreationInfo      sbomCreationInfo   `json:"creationInfo"`
	Comment           string             `json:"comment,omitempty"`
	Packages          []sbomPackage      `json:"packages"`
	Relationships     []sbomRelationship `json:"relationships,omitempty"`
}

type sbomCreationInfo struct {
	Created  string   `json:"created"`
	Creators []string `json:"creators"`
}

type sbomPackage struct {
	SPDXID           string         `json:"SPDXID"`
	Name             string         `json:"name"`
	VersionInfo      string         `json:"versionInfo,omitempty"`
	DownloadLocation string         `json:"downloadLocation"`
	FilesAnalyzed    bool           `json:"filesAnalyzed"`
	LicenseConcluded string         `json:"licenseConcluded"`
	LicenseDeclared  string         `json:"licenseDeclared"`
	CopyrightText    string         `json:"copyrightText"`
	Checksums        []sbomChecksum `json:"checksums,omitempty"`
	SourceInfo       string         `json:"sourceInfo,omitempty"`
	Comment          string         `json:"comment,omitempty"`
}

type sbomChecksum struct {
	Algorithm     string `json:"algorithm"`
	ChecksumValue string `json:"checksumValue"`
}

type sbomRelationship struct {
	SPDXElementID      string `json:"spdxElementId"`
	RelationshipType   string `json:"relationshipType"`
	RelatedSPDXElement string `json:"relatedSpdxElement"`
}

type provenanceStatement struct {
	Type          string              `json:"_type"`
	Subject       []provenanceSubject `json:"subject"`
	PredicateType string              `json:"predicateType"`
	Predicate     provenancePredicate `json:"predicate"`
}

type provenanceSubject struct {
	Name   string            `json:"name"`
	Digest map[string]string `json:"digest"`
}

type provenancePredicate struct {
	BuildDefinition provenanceBuildDefinition `json:"buildDefinition"`
	RunDetails      provenanceRunDetails      `json:"runDetails"`
}

type provenanceBuildDefinition struct {
	BuildType            string                       `json:"buildType"`
	ExternalParameters   provenanceExternalParameters `json:"externalParameters"`
	InternalParameters   provenanceInternalParameters `json:"internalParameters"`
	ResolvedDependencies []provenanceResource         `json:"resolvedDependencies"`
}

type provenanceExternalParameters struct {
	Version              string           `json:"version"`
	Tag                  string           `json:"tag"`
	SourceRevision       string           `json:"source_revision"`
	SourceDateEpoch      int64            `json:"source_date_epoch"`
	DafnyVersion         string           `json:"dafny_version"`
	TargetHosts          []string         `json:"target_hosts"`
	GoVersion            string           `json:"go_version"`
	GoBuildFlags         []string         `json:"go_build_flags"`
	DotnetSDKVersion     string           `json:"dotnet_sdk_version"`
	DotnetRuntimeVersion string           `json:"dotnet_runtime_version"`
	DafnyAssemblies      []assemblyDigest `json:"dafny_assemblies"`
}

type provenanceInternalParameters struct {
	ReleaseBundleSchemaVersion int                `json:"release_bundle_schema_version"`
	ReproducibleEnvironment    *bool              `json:"reproducible_environment"`
	Signing                    *provenanceSigning `json:"signing,omitempty"`
}

type provenanceSigning struct {
	JobIdentity  string `json:"job_identity"`
	Stack        string `json:"stack"`
	SignerKind   string `json:"signer_kind"`
	SignerID     string `json:"signer_id"`
	SignerIssuer string `json:"signer_issuer,omitempty"`
}

type provenanceResource struct {
	URI    string            `json:"uri"`
	Digest map[string]string `json:"digest,omitempty"`
	Name   string            `json:"name,omitempty"`
}

type provenanceRunDetails struct {
	Builder  provenanceBuilder  `json:"builder"`
	Metadata provenanceMetadata `json:"metadata"`
}

type provenanceBuilder struct {
	ID string `json:"id"`
}

type provenanceMetadata struct {
	InvocationID string `json:"invocationId"`
}

func buildSBOM(checksums Checksums, metadata releaseMetadata) ([]byte, error) {
	if err := validateReleaseMetadata(metadata); err != nil {
		return nil, err
	}
	created := time.Unix(checksums.SourceDateEpoch, 0).UTC().Format(time.RFC3339)
	doc := sbomDocument{
		SPDXVersion:       spdxVersion,
		DataLicense:       spdxDataLicense,
		SPDXID:            spdxDocumentID,
		Name:              fmt.Sprintf("provright %s SBOM", checksums.Version),
		DocumentNamespace: "https://github.com/dostark/provright/releases/tag/" + url.PathEscape(checksums.Tag) + "/sbom",
		CreationInfo: sbomCreationInfo{
			Created:  created,
			Creators: []string{"Tool: provright-releasebundle-" + checksums.Version},
		},
		Comment: sbomBuildComment(checksums, metadata),
	}
	addPackage := func(pkg sbomPackage) {
		doc.Packages = append(doc.Packages, pkg)
		doc.Relationships = append(doc.Relationships, sbomRelationship{
			SPDXElementID:      spdxDocumentID,
			RelationshipType:   "DESCRIBES",
			RelatedSPDXElement: pkg.SPDXID,
		})
	}
	addRelationship := func(from, relationType, to string) {
		doc.Relationships = append(doc.Relationships, sbomRelationship{
			SPDXElementID:      from,
			RelationshipType:   relationType,
			RelatedSPDXElement: to,
		})
	}

	addPackage(sbomPackage{
		SPDXID:           spdxSourceID,
		Name:             "provright-source",
		VersionInfo:      checksums.Tag,
		DownloadLocation: "NOASSERTION",
		FilesAnalyzed:    false,
		LicenseConcluded: "NOASSERTION",
		LicenseDeclared:  "NOASSERTION",
		CopyrightText:    "NOASSERTION",
		SourceInfo:       "git revision " + checksums.SourceRevision,
	})
	addPackage(sbomToolchainPackage(spdxGoID, "go", metadata.GoVersion, "Go toolchain used to build release binaries."))
	addPackage(sbomToolchainPackage(spdxDotnetSDKID, ".NET SDK", metadata.Plugin.DotnetSDKVersion, "Pinned .NET SDK used to build the plugin."))
	addPackage(sbomToolchainPackage(spdxDotnetRuntimeID, ".NET Runtime", metadata.Plugin.DotnetRuntimeVersion, "Pinned .NET runtime for plugin execution."))
	addPackage(sbomToolchainPackage(spdxDafnyID, "Dafny", metadata.Plugin.DafnyVersion, "Pinned Dafny release used to build and run the plugin."))
	for _, assembly := range metadata.Plugin.DafnyAssemblies {
		addPackage(sbomChecksumPackage(
			spdxAssemblyID(assembly.Name), assembly.Name, metadata.Plugin.DafnyVersion, assembly.SHA256,
			"Pinned Dafny build assembly used by "+pluginDLLName+".",
		))
	}

	for _, host := range sortedTargetHosts() {
		asset := checksums.Assets[host]
		archiveID := spdxArchiveID(host)
		addPackage(sbomChecksumPackage(
			archiveID, asset.Archive, checksums.Version, asset.SHA256,
			"Release archive for "+host+".",
		))
		gateID := spdxBinaryID("provright", host)
		addPackage(sbomChecksumPackage(
			gateID, "provright", checksums.Version, asset.Binaries["provright"],
			"Extracted from "+asset.Archive+" for "+host+".",
		))
		runnerID := spdxBinaryID("provright-corpus", host)
		addPackage(sbomChecksumPackage(
			runnerID, "provright-corpus", checksums.Version, asset.Binaries["provright-corpus"],
			"Extracted from "+asset.Archive+" for "+host+".",
		))
		addRelationship(archiveID, "CONTAINS", gateID)
		addRelationship(archiveID, "CONTAINS", runnerID)
	}

	addPackage(sbomChecksumPackage(
		spdxPluginArchiveID, checksums.Plugin.Archive, checksums.Version, checksums.Plugin.SHA256,
		"Release archive for the Dafny fact extractor plugin.",
	))
	addPackage(sbomChecksumPackage(
		spdxPluginDLLID, checksums.Plugin.DLL, checksums.Version, checksums.Plugin.DLLSHA256,
		"Fact extractor plugin built against Dafny "+metadata.Plugin.DafnyVersion+".",
	))
	addPackage(sbomChecksumPackage(
		spdxCorpusArchiveID, checksums.Corpus.Archive, checksums.Version, checksums.Corpus.SHA256,
		"Release archive for the portable conformance corpus.",
	))
	addRelationship(spdxPluginArchiveID, "CONTAINS", spdxPluginDLLID)
	addRelationship(spdxPluginDLLID, "DEPENDS_ON", spdxDotnetRuntimeID)
	for _, assembly := range metadata.Plugin.DafnyAssemblies {
		addRelationship(spdxPluginDLLID, "DEPENDS_ON", spdxAssemblyID(assembly.Name))
	}

	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode SBOM: %w", err)
	}
	data = append(data, '\n')
	if _, err := parseSBOM(data); err != nil {
		return nil, fmt.Errorf("validate generated SBOM: %w", err)
	}
	return data, nil
}

func sbomBuildComment(checksums Checksums, metadata releaseMetadata) string {
	return fmt.Sprintf(
		"source_revision=%s; source_date_epoch=%d; go_version=%s; go_build_flags=%s; dotnet_sdk_version=%s; dotnet_runtime_version=%s; dafny_version=%s; reproducible_environment=%t",
		checksums.SourceRevision,
		checksums.SourceDateEpoch,
		metadata.GoVersion,
		strings.Join(releaseBuildFlags(checksums.Version), " "),
		metadata.Plugin.DotnetSDKVersion,
		metadata.Plugin.DotnetRuntimeVersion,
		metadata.Plugin.DafnyVersion,
		metadata.Reproducible,
	)
}

func sbomToolchainPackage(spdxID, name, version, comment string) sbomPackage {
	return sbomPackage{
		SPDXID:           spdxID,
		Name:             name,
		VersionInfo:      version,
		DownloadLocation: "NOASSERTION",
		FilesAnalyzed:    false,
		LicenseConcluded: "NOASSERTION",
		LicenseDeclared:  "NOASSERTION",
		CopyrightText:    "NOASSERTION",
		Comment:          comment,
	}
}

func sbomChecksumPackage(spdxID, name, version, sha256, comment string) sbomPackage {
	pkg := sbomToolchainPackage(spdxID, name, version, comment)
	pkg.Checksums = []sbomChecksum{{Algorithm: "SHA256", ChecksumValue: sha256}}
	return pkg
}

func spdxArchiveID(host string) string {
	return "SPDXRef-Package-archive-provright-" + strings.ReplaceAll(host, "/", "-")
}

func spdxBinaryID(binary, host string) string {
	return "SPDXRef-Package-binary-" + binary + "-" + strings.ReplaceAll(host, "/", "-")
}

func spdxAssemblyID(name string) string {
	base := strings.TrimSuffix(name, ".dll")
	base = strings.ReplaceAll(base, ".", "-")
	return "SPDXRef-Package-assembly-" + base
}

func parseSBOM(data []byte) (sbomDocument, error) {
	var doc sbomDocument
	if err := decodeStrictJSON(data, &doc, "SBOM"); err != nil {
		return sbomDocument{}, err
	}
	if err := validateSBOM(doc); err != nil {
		return sbomDocument{}, err
	}
	return doc, nil
}

func validateSBOM(doc sbomDocument) error {
	if doc.SPDXVersion != spdxVersion {
		return fmt.Errorf("unsupported SPDX schema version %q, want %s", doc.SPDXVersion, spdxVersion)
	}
	if doc.DataLicense != spdxDataLicense {
		return fmt.Errorf("unsupported SPDX data license %q, want %s", doc.DataLicense, spdxDataLicense)
	}
	if doc.SPDXID != spdxDocumentID {
		return fmt.Errorf("invalid SPDX document ID %q", doc.SPDXID)
	}
	if doc.Name == "" || doc.DocumentNamespace == "" {
		return errors.New("SBOM document requires a name and document namespace")
	}
	if _, err := time.Parse(time.RFC3339, doc.CreationInfo.Created); err != nil {
		return fmt.Errorf("SBOM creationInfo.created is invalid: %w", err)
	}
	if len(doc.CreationInfo.Creators) == 0 {
		return errors.New("SBOM creationInfo.creators must not be empty")
	}
	if len(doc.Packages) == 0 {
		return errors.New("SBOM must list at least one package")
	}
	packageIDs := map[string]bool{doc.SPDXID: true}
	for _, pkg := range doc.Packages {
		if pkg.SPDXID == "" || pkg.Name == "" || pkg.DownloadLocation == "" ||
			pkg.LicenseConcluded == "" || pkg.LicenseDeclared == "" || pkg.CopyrightText == "" {
			return fmt.Errorf("SBOM package %q is missing a required field", pkg.SPDXID)
		}
		if packageIDs[pkg.SPDXID] {
			return fmt.Errorf("SBOM has duplicate SPDX ID %q", pkg.SPDXID)
		}
		packageIDs[pkg.SPDXID] = true
		for _, checksum := range pkg.Checksums {
			if checksum.Algorithm != "SHA256" || !isHexDigest(checksum.ChecksumValue) {
				return fmt.Errorf("SBOM package %q has an invalid checksum", pkg.SPDXID)
			}
		}
	}
	for _, relationship := range doc.Relationships {
		if relationship.SPDXElementID == "" || relationship.RelationshipType == "" ||
			relationship.RelatedSPDXElement == "" {
			return errors.New("SBOM relationship is missing a required field")
		}
		if !packageIDs[relationship.SPDXElementID] || !packageIDs[relationship.RelatedSPDXElement] {
			return fmt.Errorf("SBOM relationship references unknown element %q -> %q",
				relationship.SPDXElementID, relationship.RelatedSPDXElement)
		}
	}
	return nil
}

func verifySBOMRelease(doc sbomDocument, checksums Checksums, statement provenanceStatement) error {
	packages := map[string]sbomPackage{}
	for _, pkg := range doc.Packages {
		packages[pkg.SPDXID] = pkg
	}
	ext := statement.Predicate.BuildDefinition.ExternalParameters
	verifyPackage := func(spdxID, wantName, wantVersion, wantDigest string) error {
		pkg, ok := packages[spdxID]
		if !ok {
			return fmt.Errorf("SBOM is missing package %s", spdxID)
		}
		if pkg.Name != wantName {
			return fmt.Errorf("SBOM package %s name = %q, want %q", spdxID, pkg.Name, wantName)
		}
		if wantVersion != "" && pkg.VersionInfo != wantVersion {
			return fmt.Errorf("SBOM package %s version = %q, want %q", spdxID, pkg.VersionInfo, wantVersion)
		}
		if wantDigest != "" {
			found := false
			for _, checksum := range pkg.Checksums {
				if checksum.Algorithm == "SHA256" && checksum.ChecksumValue == wantDigest {
					found = true
				}
			}
			if !found {
				return fmt.Errorf("SBOM package %s digest does not match %s", spdxID, wantDigest)
			}
		}
		return nil
	}

	if err := verifyPackage(spdxSourceID, "provright-source", checksums.Tag, ""); err != nil {
		return err
	}
	if !strings.Contains(packages[spdxSourceID].SourceInfo, checksums.SourceRevision) {
		return fmt.Errorf("SBOM source package does not bind source_revision %s", checksums.SourceRevision)
	}
	if !strings.Contains(doc.Comment, "source_revision="+checksums.SourceRevision) ||
		!strings.Contains(doc.Comment, fmt.Sprintf("source_date_epoch=%d", checksums.SourceDateEpoch)) {
		return errors.New("SBOM comment does not bind source_revision and source_date_epoch")
	}
	if goVersion, ok := sbomCommentValue(doc.Comment, "go_version"); !ok || goVersion != ext.GoVersion {
		return fmt.Errorf("SBOM comment go_version %q does not match provenance %q", goVersion, ext.GoVersion)
	}
	if buildFlags, ok := sbomCommentValue(doc.Comment, "go_build_flags"); !ok ||
		buildFlags != strings.Join(ext.GoBuildFlags, " ") {
		return fmt.Errorf("SBOM comment go_build_flags %q does not match provenance %q",
			buildFlags, strings.Join(ext.GoBuildFlags, " "))
	}
	provenanceReproducible, err := provenanceReproducibleEnvironment(statement)
	if err != nil {
		return err
	}
	sbomReproducible, ok := sbomCommentValue(doc.Comment, "reproducible_environment")
	if !ok {
		return errors.New("SBOM comment does not record reproducible_environment")
	}
	if want := fmt.Sprintf("%t", provenanceReproducible); sbomReproducible != want {
		return fmt.Errorf("SBOM comment reproducible_environment=%s does not match provenance %s", sbomReproducible, want)
	}

	for _, host := range sortedTargetHosts() {
		asset := checksums.Assets[host]
		if err := verifyPackage(spdxArchiveID(host), asset.Archive, checksums.Version, asset.SHA256); err != nil {
			return err
		}
		if err := verifyPackage(spdxBinaryID("provright", host), "provright", checksums.Version, asset.Binaries["provright"]); err != nil {
			return err
		}
		if err := verifyPackage(spdxBinaryID("provright-corpus", host), "provright-corpus", checksums.Version, asset.Binaries["provright-corpus"]); err != nil {
			return err
		}
	}
	if err := verifyPackage(spdxPluginArchiveID, checksums.Plugin.Archive, checksums.Version, checksums.Plugin.SHA256); err != nil {
		return err
	}
	if err := verifyPackage(spdxPluginDLLID, checksums.Plugin.DLL, checksums.Version, checksums.Plugin.DLLSHA256); err != nil {
		return err
	}
	if err := verifyPackage(spdxCorpusArchiveID, checksums.Corpus.Archive, checksums.Version, checksums.Corpus.SHA256); err != nil {
		return err
	}
	if err := verifyPackage(spdxGoID, "go", ext.GoVersion, ""); err != nil {
		return err
	}
	if err := verifyPackage(spdxDotnetSDKID, ".NET SDK", ext.DotnetSDKVersion, ""); err != nil {
		return err
	}
	if err := verifyPackage(spdxDotnetRuntimeID, ".NET Runtime", ext.DotnetRuntimeVersion, ""); err != nil {
		return err
	}
	if err := verifyPackage(spdxDafnyID, "Dafny", ext.DafnyVersion, ""); err != nil {
		return err
	}
	for _, assembly := range ext.DafnyAssemblies {
		if err := verifyPackage(spdxAssemblyID(assembly.Name), assembly.Name, ext.DafnyVersion, assembly.SHA256); err != nil {
			return err
		}
		if !hasSBOMRelationship(doc.Relationships, spdxPluginDLLID, "DEPENDS_ON", spdxAssemblyID(assembly.Name)) {
			return fmt.Errorf("SBOM plugin package does not depend on %s", assembly.Name)
		}
	}
	if !hasSBOMRelationship(doc.Relationships, spdxPluginDLLID, "DEPENDS_ON", spdxDotnetRuntimeID) {
		return errors.New("SBOM plugin package does not depend on .NET Runtime")
	}
	return nil
}

func sbomCommentValue(comment, key string) (string, bool) {
	prefix := key + "="
	for _, segment := range strings.Split(comment, ";") {
		segment = strings.TrimSpace(segment)
		if strings.HasPrefix(segment, prefix) {
			return strings.TrimPrefix(segment, prefix), true
		}
	}
	return "", false
}

func hasSBOMRelationship(relationships []sbomRelationship, from, relationType, to string) bool {
	for _, relationship := range relationships {
		if relationship.SPDXElementID == from &&
			relationship.RelationshipType == relationType &&
			relationship.RelatedSPDXElement == to {
			return true
		}
	}
	return false
}

func buildProvenance(checksums Checksums, metadata releaseMetadata, sbomName, sbomDigest string) ([]byte, error) {
	if err := validateReleaseMetadata(metadata); err != nil {
		return nil, err
	}
	subjectDigests := map[string]string{
		sbomName: sbomDigest,
	}
	for _, host := range sortedTargetHosts() {
		asset := checksums.Assets[host]
		subjectDigests[asset.Archive] = asset.SHA256
	}
	subjectDigests[checksums.Plugin.Archive] = checksums.Plugin.SHA256
	subjectDigests[checksums.Corpus.Archive] = checksums.Corpus.SHA256
	subjectNames := make([]string, 0, len(subjectDigests))
	for name := range subjectDigests {
		subjectNames = append(subjectNames, name)
	}
	slices.Sort(subjectNames)
	subjects := make([]provenanceSubject, 0, len(subjectNames))
	for _, name := range subjectNames {
		subjects = append(subjects, provenanceSubject{
			Name:   name,
			Digest: map[string]string{"sha256": subjectDigests[name]},
		})
	}
	revisionAlgorithm := "sha1"
	if len(checksums.SourceRevision) == 64 {
		revisionAlgorithm = "sha256"
	}
	statement := provenanceStatement{
		Type:          inTotoStatementType,
		Subject:       subjects,
		PredicateType: slsaProvenancePredicateType,
		Predicate: provenancePredicate{
			BuildDefinition: provenanceBuildDefinition{
				BuildType: releaseBuildType,
				ExternalParameters: provenanceExternalParameters{
					Version:              checksums.Version,
					Tag:                  checksums.Tag,
					SourceRevision:       checksums.SourceRevision,
					SourceDateEpoch:      checksums.SourceDateEpoch,
					DafnyVersion:         checksums.DafnyVersion,
					TargetHosts:          sortedTargetHosts(),
					GoVersion:            metadata.GoVersion,
					GoBuildFlags:         releaseBuildFlags(checksums.Version),
					DotnetSDKVersion:     metadata.Plugin.DotnetSDKVersion,
					DotnetRuntimeVersion: metadata.Plugin.DotnetRuntimeVersion,
					DafnyAssemblies:      slices.Clone(metadata.Plugin.DafnyAssemblies),
				},
				InternalParameters: provenanceInternalParameters{
					ReleaseBundleSchemaVersion: releaseBundleSchemaVersion,
					ReproducibleEnvironment:    boolPtr(metadata.Reproducible),
				},
				ResolvedDependencies: []provenanceResource{
					{
						URI:    "https://github.com/dostark/provright/commit/" + checksums.SourceRevision,
						Digest: map[string]string{revisionAlgorithm: checksums.SourceRevision},
						Name:   "provright-source",
					},
				},
			},
			RunDetails: provenanceRunDetails{
				Builder: provenanceBuilder{ID: metadata.BuilderID},
				Metadata: provenanceMetadata{
					InvocationID: "provright-release-" + checksums.Tag,
				},
			},
		},
	}
	data, err := json.MarshalIndent(statement, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode provenance attestation: %w", err)
	}
	data = append(data, '\n')
	if _, err := parseProvenance(data); err != nil {
		return nil, fmt.Errorf("validate generated provenance attestation: %w", err)
	}
	return data, nil
}

func parseProvenance(data []byte) (provenanceStatement, error) {
	var statement provenanceStatement
	if err := decodeStrictJSON(data, &statement, "provenance attestation"); err != nil {
		return provenanceStatement{}, err
	}
	if err := validateProvenanceDocument(statement); err != nil {
		return provenanceStatement{}, err
	}
	return statement, nil
}

func validateProvenanceDocument(statement provenanceStatement) error {
	if statement.Type != inTotoStatementType {
		return fmt.Errorf("unsupported provenance statement type %q", statement.Type)
	}
	if statement.PredicateType != slsaProvenancePredicateType {
		return fmt.Errorf("unsupported provenance predicate type %q", statement.PredicateType)
	}
	if len(statement.Subject) == 0 {
		return errors.New("provenance attestation must list at least one subject")
	}
	subjectNames := map[string]bool{}
	for _, subject := range statement.Subject {
		if subject.Name == "" || filepath.Base(subject.Name) != subject.Name ||
			strings.ContainsAny(subject.Name, `/\`) {
			return fmt.Errorf("provenance has an invalid subject name %q", subject.Name)
		}
		if subjectNames[subject.Name] {
			return fmt.Errorf("provenance has duplicate subject %q", subject.Name)
		}
		subjectNames[subject.Name] = true
		if len(subject.Digest) != 1 || !isHexDigest(subject.Digest["sha256"]) {
			return fmt.Errorf("provenance subject %q has an invalid digest set", subject.Name)
		}
	}
	build := statement.Predicate.BuildDefinition
	if build.BuildType != releaseBuildType {
		return fmt.Errorf("unsupported provenance build type %q", build.BuildType)
	}
	ext := build.ExternalParameters
	if ext.Version == "" || ext.Tag == "" || !isGitRevision(ext.SourceRevision) ||
		ext.SourceDateEpoch < 0 || ext.DafnyVersion == "" || len(ext.TargetHosts) == 0 ||
		ext.GoVersion == "" || len(ext.GoBuildFlags) == 0 ||
		ext.DotnetSDKVersion == "" || ext.DotnetRuntimeVersion == "" || len(ext.DafnyAssemblies) == 0 {
		return errors.New("provenance external parameters are missing a required field")
	}
	seenHosts := map[string]bool{}
	for _, host := range ext.TargetHosts {
		if host == "" || seenHosts[host] {
			return fmt.Errorf("provenance has an invalid target host %q", host)
		}
		seenHosts[host] = true
	}
	seenAssemblies := map[string]bool{}
	for _, assembly := range ext.DafnyAssemblies {
		if assembly.Name == "" || !isHexDigest(assembly.SHA256) || seenAssemblies[assembly.Name] {
			return fmt.Errorf("provenance has an invalid Dafny assembly input %+v", assembly)
		}
		seenAssemblies[assembly.Name] = true
	}
	internal := build.InternalParameters
	if internal.ReleaseBundleSchemaVersion != releaseBundleSchemaVersion {
		return fmt.Errorf("unsupported provenance release bundle schema version %d", internal.ReleaseBundleSchemaVersion)
	}
	if internal.ReproducibleEnvironment == nil {
		return errors.New("provenance does not record reproducible_environment")
	}
	if internal.Signing != nil {
		if err := validateProvenanceSigningShape(*internal.Signing); err != nil {
			return err
		}
	}
	if statement.Predicate.RunDetails.Builder.ID == "" ||
		statement.Predicate.RunDetails.Metadata.InvocationID == "" {
		return errors.New("provenance run details are missing builder identity or invocation ID")
	}
	if len(build.ResolvedDependencies) == 0 {
		return errors.New("provenance must list resolved dependencies")
	}
	for _, dependency := range build.ResolvedDependencies {
		if dependency.URI == "" {
			return errors.New("provenance resolved dependency is missing a URI")
		}
		for algorithm, value := range dependency.Digest {
			if algorithm == "" || value == "" {
				return errors.New("provenance resolved dependency has an invalid digest")
			}
		}
	}
	return nil
}

func verifyProvenance(statement provenanceStatement, checksums Checksums) error {
	build := statement.Predicate.BuildDefinition
	if builderID := statement.Predicate.RunDetails.Builder.ID; builderID != releaseWorkflowIdentity {
		return fmt.Errorf("provenance workflow identity %q is not trusted, want %q", builderID, releaseWorkflowIdentity)
	}
	ext := build.ExternalParameters
	if ext.GoVersion != pinnedGoVersion {
		return fmt.Errorf("provenance go_version %q does not match pinned %s", ext.GoVersion, pinnedGoVersion)
	}
	if want := releaseBuildFlags(checksums.Version); !slices.Equal(ext.GoBuildFlags, want) {
		return fmt.Errorf("provenance go_build_flags %v do not match expected %v", ext.GoBuildFlags, want)
	}
	if ext.Version != checksums.Version {
		return fmt.Errorf("provenance version %q does not match manifest version %q", ext.Version, checksums.Version)
	}
	if ext.Tag != checksums.Tag {
		return fmt.Errorf("provenance tag %q does not match manifest tag %q", ext.Tag, checksums.Tag)
	}
	if ext.SourceRevision != checksums.SourceRevision {
		return fmt.Errorf("provenance source_revision %q does not match manifest source_revision %q",
			ext.SourceRevision, checksums.SourceRevision)
	}
	if ext.SourceDateEpoch != checksums.SourceDateEpoch {
		return fmt.Errorf("provenance source_date_epoch %d does not match manifest source_date_epoch %d",
			ext.SourceDateEpoch, checksums.SourceDateEpoch)
	}
	if ext.DafnyVersion != checksums.DafnyVersion {
		return fmt.Errorf("provenance dafny_version %q does not match manifest dafny_version %q",
			ext.DafnyVersion, checksums.DafnyVersion)
	}
	if !slices.Equal(ext.TargetHosts, sortedTargetHosts()) {
		return fmt.Errorf("provenance target_hosts %v do not match supported hosts %v", ext.TargetHosts, sortedTargetHosts())
	}
	if ext.DotnetSDKVersion != pinnedDotnetSDKVersion ||
		ext.DotnetRuntimeVersion != pinnedDotnetRuntimeVersion ||
		ext.DafnyVersion != releaseDafnyVersion ||
		!slices.Equal(ext.DafnyAssemblies, pinnedDafnyAssemblies) {
		return errors.New("provenance build toolchain does not match pinned build inputs")
	}

	expectedSubjects := map[string]string{
		checksums.SBOM.File: checksums.SBOM.SHA256,
	}
	for _, host := range sortedTargetHosts() {
		asset := checksums.Assets[host]
		expectedSubjects[asset.Archive] = asset.SHA256
	}
	expectedSubjects[checksums.Plugin.Archive] = checksums.Plugin.SHA256
	expectedSubjects[checksums.Corpus.Archive] = checksums.Corpus.SHA256
	actualSubjects := map[string]string{}
	for _, subject := range statement.Subject {
		actualSubjects[subject.Name] = subject.Digest["sha256"]
	}
	expectedNames := make([]string, 0, len(expectedSubjects))
	for name := range expectedSubjects {
		expectedNames = append(expectedNames, name)
	}
	slices.Sort(expectedNames)
	for _, name := range expectedNames {
		got, ok := actualSubjects[name]
		if !ok {
			return fmt.Errorf("provenance is missing subject %s", name)
		}
		want := expectedSubjects[name]
		if got != want {
			return fmt.Errorf("provenance subject digest mismatch for %s: %s != %s", name, got, want)
		}
	}
	extraNames := make([]string, 0)
	for name := range actualSubjects {
		if _, ok := expectedSubjects[name]; !ok {
			extraNames = append(extraNames, name)
		}
	}
	if len(extraNames) > 0 {
		slices.Sort(extraNames)
		return fmt.Errorf("provenance has unexpected subject %s", extraNames[0])
	}

	foundSource := false
	for _, dependency := range build.ResolvedDependencies {
		for _, digest := range dependency.Digest {
			if digest == checksums.SourceRevision {
				foundSource = true
			}
		}
	}
	if !foundSource {
		return fmt.Errorf("provenance resolved dependencies do not bind source_revision %s", checksums.SourceRevision)
	}
	return nil
}

func boolPtr(value bool) *bool {
	return &value
}

func provenanceReproducibleEnvironment(statement provenanceStatement) (bool, error) {
	internal := statement.Predicate.BuildDefinition.InternalParameters
	if internal.ReproducibleEnvironment == nil {
		return false, errors.New("provenance does not record reproducible_environment")
	}
	return *internal.ReproducibleEnvironment, nil
}

func validateProvenanceSigningShape(signing provenanceSigning) error {
	if signing.JobIdentity == "" || signing.Stack == "" || signing.SignerKind == "" || signing.SignerID == "" {
		return errors.New("provenance signing metadata is incomplete")
	}
	if signing.Stack != signingStackOrganizationKey {
		return fmt.Errorf("provenance signing stack %q is not supported", signing.Stack)
	}
	expectedStack, err := signingStackForKind(signing.SignerKind)
	if err != nil {
		return err
	}
	if signing.Stack != expectedStack {
		return fmt.Errorf("provenance signing stack %q is not supported for signer kind %q (want %q)",
			signing.Stack, signing.SignerKind, expectedStack)
	}
	if signing.SignerKind == string(releaseprototype.SignerKindOrganization) && signing.SignerIssuer != "" {
		return errors.New("provenance organization signer must not name an issuer")
	}
	return nil
}

func validateProvenanceSigning(statement provenanceStatement, signer releaseprototype.Signer, required bool) error {
	signing := statement.Predicate.BuildDefinition.InternalParameters.Signing
	if signing == nil {
		if required {
			return errors.New("signed release provenance is missing signing job identity and signing stack")
		}
		return nil
	}
	if err := validateProvenanceSigningShape(*signing); err != nil {
		return err
	}
	if signing.JobIdentity != releaseSigningJobIdentity {
		return fmt.Errorf("provenance signing job identity %q is not trusted, want %q", signing.JobIdentity, releaseSigningJobIdentity)
	}
	expectedStack, err := signingStackForKind(string(signer.Kind))
	if err != nil {
		return err
	}
	if signing.Stack != expectedStack {
		return fmt.Errorf("provenance signing stack %q does not match release signer kind %q (want %q)",
			signing.Stack, signer.Kind, expectedStack)
	}
	if signing.SignerKind != string(signer.Kind) || signing.SignerID != signer.ID ||
		signing.SignerIssuer != signer.Issuer {
		return fmt.Errorf("provenance signing signer %s/%s does not match release manifest signer %s/%s",
			signing.SignerKind, signing.SignerID, signer.Kind, signer.ID)
	}
	return nil
}

func requireReproducibleProvenance(statement provenanceStatement) error {
	reproducible, err := provenanceReproducibleEnvironment(statement)
	if err != nil {
		return err
	}
	if !reproducible {
		return errors.New("signed release provenance requires reproducible_environment=true")
	}
	return nil
}

func verifyReleaseAttestations(dir string, checksums Checksums) error {
	sbomData, err := readReleaseFile(dir, checksums.SBOM.File)
	if err != nil {
		return err
	}
	if hashBytes(sbomData) != checksums.SBOM.SHA256 {
		return fmt.Errorf("SBOM digest mismatch for %s", checksums.SBOM.File)
	}
	sbomDoc, err := parseSBOM(sbomData)
	if err != nil {
		return err
	}
	provenanceData, err := readReleaseFile(dir, checksums.Provenance.File)
	if err != nil {
		return err
	}
	if hashBytes(provenanceData) != checksums.Provenance.SHA256 {
		return fmt.Errorf("provenance digest mismatch for %s", checksums.Provenance.File)
	}
	statement, err := parseProvenance(provenanceData)
	if err != nil {
		return err
	}
	if err := verifyProvenance(statement, checksums); err != nil {
		return err
	}
	if err := verifySBOMRelease(sbomDoc, checksums, statement); err != nil {
		return err
	}
	return nil
}
