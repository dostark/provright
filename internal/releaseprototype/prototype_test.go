package releaseprototype

import (
	"bytes"
	"crypto/ed25519"
	"strings"
	"testing"
)

const (
	testVersion      = "0.3.0"
	testTag          = "v0.3.0"
	testTagCommit    = "0123456789abcdef0123456789abcdef01234567"
	testDafnyVersion = "4.11.0"
	testEpoch        = int64(1704067200)
	testChecksums    = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	testSHA256SUMS   = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	testArtifactHash = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	testSignerID     = "workflow:release:repo:dostark/provright"
	testSignerIssuer = "https://token.actions.githubusercontent.com"
	testOrganization = "organization:kms:release-key"
)

func testPrivateKey() ed25519.PrivateKey {
	return ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x42}, ed25519.SeedSize))
}

func testKeylessSigner() Signer {
	return Signer{
		Kind:   SignerKindKeyless,
		ID:     testSignerID,
		Issuer: testSignerIssuer,
	}
}

func testOrganizationSigner() Signer {
	return Signer{
		Kind: SignerKindOrganization,
		ID:   testOrganization,
	}
}

func testManifest(signer Signer) ReleaseManifest {
	return ReleaseManifest{
		SchemaVersion:   ManifestSchemaVersion,
		Version:         testVersion,
		Tag:             testTag,
		TagCommit:       testTagCommit,
		DafnyVersion:    testDafnyVersion,
		SourceDateEpoch: testEpoch,
		ChecksumsSHA256: testChecksums,
		SHA256SUMSHA256: testSHA256SUMS,
		Attestations:    []string{"provenance", "sbom"},
		Artifacts: []Artifact{
			{Name: "provright-0.3.0-linux-amd64.tar.gz", SHA256: testArtifactHash},
			{Name: "provright-0.3.0-darwin-amd64.tar.gz", SHA256: testArtifactHash},
		},
		Signer: signer,
	}
}

func testTrustRoot(publicKey ed25519.PublicKey) *TrustRoot {
	return &TrustRoot{
		SchemaVersion:               TrustRootSchemaVersion,
		MinimumReleaseSchemaVersion: ManifestSchemaVersion,
		Keyless: []KeylessIdentity{
			{
				ID:        testSignerID,
				Issuer:    testSignerIssuer,
				PublicKey: append(ed25519.PublicKey(nil), publicKey...),
			},
		},
		OrganizationKeys: []OrganizationKey{
			{
				ID:        testOrganization,
				PublicKey: append(ed25519.PublicKey(nil), publicKey...),
			},
		},
		RequiredAttestations: []string{"sbom", "provenance"},
		RevokedKeys:          []string{},
	}
}

func signedBundle(t *testing.T, manifest ReleaseManifest, privateKey ed25519.PrivateKey) SignatureBundle {
	t.Helper()
	bundle, err := SignManifest(manifest, privateKey)
	if err != nil {
		t.Fatalf("SignManifest() error = %v", err)
	}
	return bundle
}

func TestSigningPrototypeValidSignature(t *testing.T) {
	privateKey := testPrivateKey()
	manifest := testManifest(testKeylessSigner())
	root := testTrustRoot(privateKey.Public().(ed25519.PublicKey))
	bundle := signedBundle(t, manifest, privateKey)

	if err := Verify(manifest, root, bundle); err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
}

func TestSigningPrototypeTamperedManifest(t *testing.T) {
	privateKey := testPrivateKey()
	manifest := testManifest(testKeylessSigner())
	root := testTrustRoot(privateKey.Public().(ed25519.PublicKey))
	bundle := signedBundle(t, manifest, privateKey)

	manifest.Version = "9.9.9"
	if err := Verify(manifest, root, bundle); err == nil {
		t.Fatal("Verify() accepted a tampered manifest")
	}
}

func TestSigningPrototypeUnknownIdentity(t *testing.T) {
	privateKey := testPrivateKey()
	manifest := testManifest(testKeylessSigner())
	manifest.Signer.ID = "workflow:release:unknown"
	root := testTrustRoot(privateKey.Public().(ed25519.PublicKey))
	bundle := signedBundle(t, manifest, privateKey)

	err := Verify(manifest, root, bundle)
	if err == nil || !strings.Contains(err.Error(), "identity") {
		t.Fatalf("Verify() error = %v, want identity rejection", err)
	}
}

func TestSigningPrototypeMissingTrustRoot(t *testing.T) {
	privateKey := testPrivateKey()
	manifest := testManifest(testKeylessSigner())
	bundle := signedBundle(t, manifest, privateKey)

	if err := Verify(manifest, nil, bundle); err == nil {
		t.Fatal("Verify() accepted a missing trust root")
	}
}

func TestSigningPrototypeRevokedKey(t *testing.T) {
	privateKey := testPrivateKey()
	manifest := testManifest(testKeylessSigner())
	root := testTrustRoot(privateKey.Public().(ed25519.PublicKey))
	root.RevokedKeys = []string{testSignerID}
	bundle := signedBundle(t, manifest, privateKey)

	err := Verify(manifest, root, bundle)
	if err == nil || !strings.Contains(err.Error(), "revoked") {
		t.Fatalf("Verify() error = %v, want revoked-key rejection", err)
	}
}

func TestSigningPrototypeOfflineVerification(t *testing.T) {
	privateKey := testPrivateKey()
	manifest := testManifest(testOrganizationSigner())
	root := testTrustRoot(privateKey.Public().(ed25519.PublicKey))
	bundle := signedBundle(t, manifest, privateKey)

	if err := Verify(manifest, root, bundle); err != nil {
		t.Fatalf("offline Verify() error = %v", err)
	}
}

func TestSigningPrototypeHybridTrustRoot(t *testing.T) {
	privateKey := testPrivateKey()
	root := testTrustRoot(privateKey.Public().(ed25519.PublicKey))

	for _, signer := range []Signer{testKeylessSigner(), testOrganizationSigner()} {
		manifest := testManifest(signer)
		bundle := signedBundle(t, manifest, privateKey)
		if err := Verify(manifest, root, bundle); err != nil {
			t.Fatalf("Verify(%s) error = %v", signer.Kind, err)
		}
	}
}

func TestSigningPrototypeMissingRequiredAttestation(t *testing.T) {
	privateKey := testPrivateKey()
	manifest := testManifest(testKeylessSigner())
	manifest.Attestations = []string{"sbom"}
	root := testTrustRoot(privateKey.Public().(ed25519.PublicKey))
	bundle := signedBundle(t, manifest, privateKey)

	err := Verify(manifest, root, bundle)
	if err == nil || !strings.Contains(err.Error(), "attestation") {
		t.Fatalf("Verify() error = %v, want required-attestation rejection", err)
	}
}
