package manifestsig

import (
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/blisspixel/fitr/internal/strictjson"
)

const (
	TrustBundleSchema   = "fitr.release.trust-bundle.v1"
	KeyStatusActive     = "active"
	KeyStatusNext       = "next"
	KeyStatusDeprecated = "deprecated"
	KeyStatusRevoked    = "revoked"
	maxTrustBundleBytes = 256 << 10
	maxTrustBundleKeys  = 16
	keyIDDomain         = "fitr.manifestsig.key-id.v1\x00"
)

// TrustKeySlot represents one hybrid release-signing key pair in a versioned
// trust bundle, binding a canonical KeyID to Ed25519 + ML-DSA-65 PKIX keys,
// validity bounds, and explicit lifecycle status (#155).
type TrustKeySlot struct {
	KeyID      string `json:"key_id"`
	Status     string `json:"status"` // "active" | "next" | "deprecated" | "revoked"
	NotBefore  string `json:"not_before"`
	NotAfter   string `json:"not_after"`
	Ed25519PEM string `json:"ed25519_pub_pem"`
	MLDSA65PEM string `json:"mldsa65_pub_pem"`
}

// TrustBundle holds an independent set of classical + post-quantum release-
// signing keys supporting overlap rotation and immediate revocation (#155).
type TrustBundle struct {
	Schema  string         `json:"schema"`
	Version int            `json:"version"`
	Keys    []TrustKeySlot `json:"keys"`
}

// VerifiedSigner reports the matched key slot after hybrid verification passes.
type VerifiedSigner struct {
	KeyID     string
	Status    string
	NotBefore time.Time
	NotAfter  time.Time
}

// KeyID computes the canonical content-addressed identifier binding an Ed25519
// and ML-DSA-65 public key pair into one hybrid signer identity.
func KeyID(edPub ed25519.PublicKey, pqPub *mldsa.PublicKey) (string, error) {
	if len(edPub) != ed25519.PublicKeySize {
		return "", errors.New("invalid Ed25519 public key length")
	}
	if pqPub == nil || pqPub.Parameters() != mldsa.MLDSA65() {
		return "", errors.New("ML-DSA-65 public key is required")
	}
	edDER, err := x509.MarshalPKIXPublicKey(edPub)
	if err != nil {
		return "", fmt.Errorf("marshal Ed25519 PKIX: %w", err)
	}
	pqDER, err := x509.MarshalPKIXPublicKey(pqPub)
	if err != nil {
		return "", fmt.Errorf("marshal ML-DSA-65 PKIX: %w", err)
	}
	h := sha256.New()
	h.Write([]byte(keyIDDomain))
	h.Write(edDER)
	h.Write([]byte{0})
	h.Write(pqDER)
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

// DecodeTrustBundle strictly parses and validates a versioned hybrid trust
// bundle, rejecting malformed JSON, forged key IDs, or invalid PEMs.
func DecodeTrustBundle(raw []byte) (TrustBundle, error) {
	if len(raw) == 0 || len(raw) > maxTrustBundleBytes {
		return TrustBundle{}, errors.New("trust bundle size is out of bounds")
	}
	var bundle TrustBundle
	if err := strictjson.UnmarshalExact(raw, &bundle); err != nil {
		return TrustBundle{}, fmt.Errorf("decode trust bundle: %w", err)
	}
	if err := bundle.Validate(); err != nil {
		return TrustBundle{}, err
	}
	return bundle, nil
}

// Validate checks schema, bounds, unique canonical key IDs, validity windows,
// and PEM keys across every slot in the trust bundle.
func (b TrustBundle) Validate() error {
	if b.Schema != TrustBundleSchema || b.Version < 1 {
		return errors.New("unsupported trust bundle schema or version")
	}
	if len(b.Keys) == 0 || len(b.Keys) > maxTrustBundleKeys {
		return errors.New("trust bundle key count is out of bounds")
	}
	seen := make(map[string]bool, len(b.Keys))
	for i, slot := range b.Keys {
		if _, _, _, err := parseTrustSlot(slot); err != nil {
			return fmt.Errorf("trust bundle slot %d: %w", i+1, err)
		}
		if seen[slot.KeyID] {
			return fmt.Errorf("duplicate key_id %q in trust bundle", slot.KeyID)
		}
		seen[slot.KeyID] = true
	}
	return nil
}

// VerifyWithTrustBundle checks manifest against the named key_id inside bundle
// at time at, enforcing non-revoked status, validity window, and dual hybrid
// signatures (Ed25519 + ML-DSA-65).
func VerifyWithTrustBundle(
	manifest []byte, keyID string, sigs HybridSignatures, bundle TrustBundle, at time.Time,
) (VerifiedSigner, error) {
	if err := bundle.Validate(); err != nil {
		return VerifiedSigner{}, err
	}
	if at.IsZero() {
		return VerifiedSigner{}, errors.New("verification timestamp is required")
	}
	for _, slot := range bundle.Keys {
		if slot.KeyID != keyID {
			continue
		}
		keys, nb, na, err := parseTrustSlot(slot)
		if err != nil {
			return VerifiedSigner{}, err
		}
		if slot.Status == KeyStatusRevoked {
			return VerifiedSigner{}, fmt.Errorf("signer %s is revoked", keyID)
		}
		if at.Before(nb) || at.After(na) {
			return VerifiedSigner{}, fmt.Errorf("signer %s is outside its validity window", keyID)
		}
		if err := VerifyHybrid(manifest, keys, sigs); err != nil {
			return VerifiedSigner{}, err
		}
		return VerifiedSigner{KeyID: slot.KeyID, Status: slot.Status, NotBefore: nb, NotAfter: na}, nil
	}
	return VerifiedSigner{}, fmt.Errorf("signer %s not present in trust bundle", keyID)
}

func parseTrustSlot(slot TrustKeySlot) (HybridPublicKeys, time.Time, time.Time, error) {
	switch slot.Status {
	case KeyStatusActive, KeyStatusNext, KeyStatusDeprecated, KeyStatusRevoked:
	default:
		return HybridPublicKeys{}, time.Time{}, time.Time{}, fmt.Errorf("unsupported key status %q", slot.Status)
	}
	nb, err := time.Parse(time.RFC3339, slot.NotBefore)
	if err != nil {
		return HybridPublicKeys{}, time.Time{}, time.Time{}, fmt.Errorf("invalid not_before: %w", err)
	}
	na, err := time.Parse(time.RFC3339, slot.NotAfter)
	if err != nil || !na.After(nb) {
		return HybridPublicKeys{}, time.Time{}, time.Time{}, errors.New("invalid or reversed key validity window")
	}
	edPub, err := ParseEd25519PublicKeyPEM([]byte(slot.Ed25519PEM))
	if err != nil {
		return HybridPublicKeys{}, time.Time{}, time.Time{}, err
	}
	pqPub, err := ParseMLDSA65PublicKeyPEM([]byte(slot.MLDSA65PEM))
	if err != nil {
		return HybridPublicKeys{}, time.Time{}, time.Time{}, err
	}
	wantID, err := KeyID(edPub, pqPub)
	if err != nil || slot.KeyID != wantID {
		return HybridPublicKeys{}, time.Time{}, time.Time{}, errors.New("slot key_id does not match canonical PKIX key digest")
	}
	return HybridPublicKeys{Ed25519: edPub, MLDSA65: pqPub}, nb, na, nil
}
