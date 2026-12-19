package releaseprototype

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

// KeylessIdentity is one accepted keyless signer in the hybrid trust root.
type KeylessIdentity struct {
	ID        string            `json:"id"`
	Issuer    string            `json:"issuer"`
	PublicKey ed25519.PublicKey `json:"public_key"`
}

// OrganizationKey is one accepted organization signing key.
type OrganizationKey struct {
	ID        string            `json:"id"`
	PublicKey ed25519.PublicKey `json:"public_key"`
}

// TrustRoot is the explicit hybrid trust-root policy.
type TrustRoot struct {
	SchemaVersion               int               `json:"schema_version"`
	MinimumReleaseSchemaVersion int               `json:"minimum_release_schema_version"`
	Keyless                     []KeylessIdentity `json:"keyless"`
	OrganizationKeys            []OrganizationKey `json:"organization_keys"`
	RequiredAttestations        []string          `json:"required_attestations"`
	RevokedKeys                 []string          `json:"revoked_keys"`
}

// SignatureBundle is a detached signature over a canonical release manifest.
type SignatureBundle struct {
	SchemaVersion  int        `json:"schema_version"`
	ManifestDigest string     `json:"manifest_digest"`
	Algorithm      string     `json:"algorithm"`
	SignerKind     SignerKind `json:"signer_kind"`
	SignerID       string     `json:"signer_id"`
	Issuer         string     `json:"issuer,omitempty"`
	Signature      []byte     `json:"signature"`
}

// SignManifest creates a detached signature bundle for the canonical manifest.
func SignManifest(manifest ReleaseManifest, privateKey ed25519.PrivateKey) (SignatureBundle, error) {
	if len(privateKey) != ed25519.PrivateKeySize {
		return SignatureBundle{}, errors.New("invalid ed25519 private key")
	}
	canonical, err := CanonicalManifest(manifest)
	if err != nil {
		return SignatureBundle{}, err
	}
	sum := sha256Hex(canonical)
	return SignatureBundle{
		SchemaVersion:  SignatureBundleSchemaVersion,
		ManifestDigest: sum,
		Algorithm:      SignatureAlgorithmEd25519,
		SignerKind:     manifest.Signer.Kind,
		SignerID:       manifest.Signer.ID,
		Issuer:         manifest.Signer.Issuer,
		Signature:      ed25519.Sign(privateKey, canonical),
	}, nil
}

func jsonMarshal(v any) ([]byte, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("marshal prototype value: %w", err)
	}
	return data, nil
}

// PublicKeyFingerprint returns the lowercase SHA-256 hex fingerprint of an
// Ed25519 public key. Trust roots may revoke either a signer ID or a key
// fingerprint.
func PublicKeyFingerprint(publicKey ed25519.PublicKey) string {
	sum := sha256.Sum256(publicKey)
	return hex.EncodeToString(sum[:])
}

func revoked(root *TrustRoot, signerID string, publicKey ed25519.PublicKey) bool {
	if slices.Contains(root.RevokedKeys, signerID) {
		return true
	}
	if len(publicKey) == ed25519.PublicKeySize {
		return slices.Contains(root.RevokedKeys, PublicKeyFingerprint(publicKey))
	}
	return false
}
