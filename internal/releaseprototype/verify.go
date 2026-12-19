package releaseprototype

import (
	"crypto/ed25519"
	"errors"
	"fmt"
	"slices"
)

// Verify checks a signed release manifest against a hybrid trust root.
func Verify(manifest ReleaseManifest, root *TrustRoot, bundle SignatureBundle) error {
	if root == nil {
		return errors.New("missing trust root")
	}
	if root.SchemaVersion != TrustRootSchemaVersion {
		return fmt.Errorf("unsupported trust root schema version %d", root.SchemaVersion)
	}
	if err := validateTrustRootIdentities(root); err != nil {
		return err
	}
	if manifest.SchemaVersion < root.MinimumReleaseSchemaVersion {
		return fmt.Errorf("release manifest schema version %d is below trust-root minimum %d",
			manifest.SchemaVersion, root.MinimumReleaseSchemaVersion)
	}
	for _, required := range root.RequiredAttestations {
		if !slices.Contains(manifest.Attestations, required) {
			return fmt.Errorf("release manifest is missing required attestation %q", required)
		}
	}
	canonical, err := CanonicalManifest(manifest)
	if err != nil {
		return err
	}
	if bundle.SchemaVersion != SignatureBundleSchemaVersion {
		return fmt.Errorf("unsupported signature bundle schema version %d", bundle.SchemaVersion)
	}
	if bundle.Algorithm != SignatureAlgorithmEd25519 {
		return fmt.Errorf("signature algorithm %q is not supported", bundle.Algorithm)
	}
	if bundle.ManifestDigest != sha256Hex(canonical) {
		return errors.New("release manifest digest mismatch")
	}
	if bundle.SignerKind != manifest.Signer.Kind || bundle.SignerID != manifest.Signer.ID ||
		bundle.Issuer != manifest.Signer.Issuer {
		return errors.New("signature bundle signer identity differs from manifest")
	}
	publicKey, err := trustedPublicKey(root, manifest.Signer)
	if err != nil {
		return err
	}
	if len(bundle.Signature) != ed25519.SignatureSize || !ed25519.Verify(publicKey, canonical, bundle.Signature) {
		return errors.New("signature verification failed")
	}
	return nil
}

func validateTrustRootIdentities(root *TrustRoot) error {
	seenIDs := map[string]string{}
	for _, identity := range root.Keyless {
		if identity.ID == "" || identity.Issuer == "" || len(identity.PublicKey) != ed25519.PublicKeySize {
			return fmt.Errorf("trust root has invalid keyless identity %q", identity.ID)
		}
		if previous, ok := seenIDs[identity.ID]; ok {
			return fmt.Errorf("trust root has duplicate identity id %q (%s and keyless)", identity.ID, previous)
		}
		seenIDs[identity.ID] = "keyless"
	}
	for _, key := range root.OrganizationKeys {
		if key.ID == "" || len(key.PublicKey) != ed25519.PublicKeySize {
			return fmt.Errorf("trust root has invalid organization key %q", key.ID)
		}
		if previous, ok := seenIDs[key.ID]; ok {
			return fmt.Errorf("trust root has duplicate identity id %q (%s and organization)", key.ID, previous)
		}
		seenIDs[key.ID] = "organization"
	}
	return nil
}

func trustedPublicKey(root *TrustRoot, signer Signer) (ed25519.PublicKey, error) {
	if slices.Contains(root.RevokedKeys, signer.ID) {
		return nil, fmt.Errorf("signer identity %q is revoked", signer.ID)
	}
	var publicKey ed25519.PublicKey
	switch signer.Kind {
	case SignerKindKeyless:
		matches := 0
		for _, identity := range root.Keyless {
			if identity.ID == signer.ID && identity.Issuer == signer.Issuer {
				matches++
				if len(identity.PublicKey) != ed25519.PublicKeySize {
					return nil, fmt.Errorf("keyless identity %q has an invalid public key", identity.ID)
				}
				publicKey = identity.PublicKey
			}
		}
		if matches > 1 {
			return nil, fmt.Errorf("signer identity %q is ambiguous in trust root", signer.ID)
		}
	case SignerKindOrganization:
		matches := 0
		for _, key := range root.OrganizationKeys {
			if key.ID == signer.ID {
				matches++
				if len(key.PublicKey) != ed25519.PublicKeySize {
					return nil, fmt.Errorf("organization key %q has an invalid public key", key.ID)
				}
				publicKey = key.PublicKey
			}
		}
		if matches > 1 {
			return nil, fmt.Errorf("signer identity %q is ambiguous in trust root", signer.ID)
		}
	}
	if len(publicKey) == 0 {
		return nil, fmt.Errorf("signer identity %q is not trusted", signer.ID)
	}
	if revoked(root, signer.ID, publicKey) {
		return nil, fmt.Errorf("signer identity %q or key fingerprint %s is revoked", signer.ID, PublicKeyFingerprint(publicKey))
	}
	return publicKey, nil
}
