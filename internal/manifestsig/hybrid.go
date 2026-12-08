// Package manifestsig implements stdlib-only hybrid release-manifest signing
// and verification using Ed25519 and FIPS 204 ML-DSA-65 (#155).
//
// Verification requires both signatures to pass and rejects missing, unknown,
// or downgraded algorithms. No third-party cryptographic dependency is used.
package manifestsig

import (
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
)

const (
	AlgEd25519 = "ed25519"
	AlgMLDSA65 = "mldsa65"

	Ed25519SigSuffix = ".ed25519.sig"
	MLDSA65SigSuffix = ".mldsa65.sig"

	// MLDSA65PublicKeyBytes and MLDSA65SignatureBytes are the FIPS 204 sizes.
	MLDSA65PublicKeyBytes = 1952
	MLDSA65SignatureBytes = 3309
)

// HybridPublicKeys holds the independent classical (Ed25519) and post-quantum
// (ML-DSA-65) public keys required to verify a signed release manifest.
type HybridPublicKeys struct {
	Ed25519 ed25519.PublicKey
	MLDSA65 *mldsa.PublicKey
}

// HybridSignatures holds the detached signatures accompanying one manifest.
type HybridSignatures struct {
	Ed25519 []byte
	MLDSA65 []byte
	// ExtraAlgorithms records any unrecognized signature algorithm labels so
	// VerifyHybrid fails closed on unknown or unexpected algorithms.
	ExtraAlgorithms []string
}

// SignHybrid signs manifest with both Ed25519 and deterministic pure-mode
// ML-DSA-65 (empty context, matching OpenSSL 3.5 pkeyutl -rawin).
func SignHybrid(manifest []byte, edKey ed25519.PrivateKey, pqKey *mldsa.PrivateKey) (HybridSignatures, error) {
	if len(manifest) == 0 {
		return HybridSignatures{}, errors.New("manifest is empty")
	}
	if len(edKey) != ed25519.PrivateKeySize {
		return HybridSignatures{}, errors.New("invalid Ed25519 private key length")
	}
	if pqKey == nil || pqKey.PublicKey().Parameters() != mldsa.MLDSA65() {
		return HybridSignatures{}, errors.New("ML-DSA-65 private key is required")
	}
	edSig := ed25519.Sign(edKey, manifest)
	pqSig, err := pqKey.SignDeterministic(manifest, &mldsa.Options{})
	if err != nil {
		return HybridSignatures{}, fmt.Errorf("sign ML-DSA-65: %w", err)
	}
	return HybridSignatures{Ed25519: edSig, MLDSA65: pqSig}, nil
}

// VerifyHybrid verifies that both Ed25519 and ML-DSA-65 detached signatures
// are present, valid for manifest, and accompanied by no unknown algorithms.
func VerifyHybrid(manifest []byte, keys HybridPublicKeys, sigs HybridSignatures) error {
	if len(manifest) == 0 {
		return errors.New("manifest is empty")
	}
	if len(sigs.ExtraAlgorithms) > 0 {
		return fmt.Errorf("unsupported signature algorithm(s): %v", sigs.ExtraAlgorithms)
	}
	if len(keys.Ed25519) != ed25519.PublicKeySize {
		return errors.New("missing or invalid Ed25519 public key")
	}
	if keys.MLDSA65 == nil || keys.MLDSA65.Parameters() != mldsa.MLDSA65() {
		return errors.New("missing or invalid ML-DSA-65 public key")
	}
	if len(sigs.Ed25519) != ed25519.SignatureSize {
		return errors.New("missing or malformed Ed25519 signature")
	}
	if len(sigs.MLDSA65) != MLDSA65SignatureBytes {
		return errors.New("missing or malformed ML-DSA-65 signature")
	}
	if !ed25519.Verify(keys.Ed25519, manifest, sigs.Ed25519) {
		return errors.New("Ed25519 signature verification failed")
	}
	if err := mldsa.Verify(keys.MLDSA65, manifest, sigs.MLDSA65, &mldsa.Options{}); err != nil {
		return fmt.Errorf("ML-DSA-65 signature verification failed: %w", err)
	}
	return nil
}

// MarshalPKIXPublicKeyPEM encodes an Ed25519 or ML-DSA-65 public key as PKIX
// PEM suitable for independent verification with OpenSSL 3.5+.
func MarshalPKIXPublicKeyPEM(pub any) ([]byte, error) {
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return nil, fmt.Errorf("marshal PKIX public key: %w", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), nil
}

// ParseEd25519PublicKeyPEM parses a PKIX PEM Ed25519 public key.
func ParseEd25519PublicKeyPEM(data []byte) (ed25519.PublicKey, error) {
	pub, err := parsePKIXPublicKeyPEM(data)
	if err != nil {
		return nil, err
	}
	edPub, ok := pub.(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("PEM key is not an Ed25519 public key")
	}
	return edPub, nil
}

// ParseMLDSA65PublicKeyPEM parses a PKIX PEM ML-DSA-65 public key.
func ParseMLDSA65PublicKeyPEM(data []byte) (*mldsa.PublicKey, error) {
	pub, err := parsePKIXPublicKeyPEM(data)
	if err != nil {
		return nil, err
	}
	pqPub, ok := pub.(*mldsa.PublicKey)
	if !ok || pqPub.Parameters() != mldsa.MLDSA65() {
		return nil, errors.New("PEM key is not an ML-DSA-65 public key")
	}
	return pqPub, nil
}

func parsePKIXPublicKeyPEM(data []byte) (any, error) {
	block, rest := pem.Decode(data)
	if block == nil {
		return nil, errors.New("invalid PEM block")
	}
	if block.Type != "PUBLIC KEY" {
		return nil, fmt.Errorf("unexpected PEM block type %q", block.Type)
	}
	if len(trimPEMSpace(rest)) > 0 {
		return nil, errors.New("trailing data after PEM block")
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse PKIX public key: %w", err)
	}
	return pub, nil
}

func trimPEMSpace(b []byte) []byte {
	start, end := 0, len(b)
	for start < end && (b[start] == ' ' || b[start] == '\t' || b[start] == '\r' || b[start] == '\n') {
		start++
	}
	for end > start && (b[end-1] == ' ' || b[end-1] == '\t' || b[end-1] == '\r' || b[end-1] == '\n') {
		end--
	}
	return b[start:end]
}
