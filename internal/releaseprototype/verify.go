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

func trustedPublicKey(root *TrustRoot, signer Signer) (ed25519.PublicKey, error) {
	if revoked(root, signer.ID) {
		return nil, fmt.Errorf("signer identity %q is revoked", signer.ID)
	}
	switch signer.Kind {
	case SignerKindKeyless:
		for _, identity := range root.Keyless {
			if identity.ID == signer.ID && identity.Issuer == signer.Issuer {
				if len(identity.PublicKey) != ed25519.PublicKeySize {
					return nil, fmt.Errorf("keyless identity %q has an invalid public key", identity.ID)
				}
				return identity.PublicKey, nil
			}
		}
	case SignerKindOrganization:
		for _, key := range root.OrganizationKeys {
			if key.ID == signer.ID {
				if len(key.PublicKey) != ed25519.PublicKeySize {
					return nil, fmt.Errorf("organization key %q has an invalid public key", key.ID)
				}
				return key.PublicKey, nil
			}
		}
	}
	return nil, fmt.Errorf("signer identity %q is not trusted", signer.ID)
}
