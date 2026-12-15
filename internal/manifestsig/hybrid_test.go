package manifestsig

import (
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"testing"
)

func generateTestHybridKeys(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey, *mldsa.PublicKey, *mldsa.PrivateKey) {
	t.Helper()
	edPub, edPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("ed25519.GenerateKey: %v", err)
	}
	pqPriv, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatalf("mldsa.GenerateKey: %v", err)
	}
	return edPub, edPriv, pqPriv.PublicKey(), pqPriv
}

func TestHybridSignVerifyAndPKIXPEMRoundTrip(t *testing.T) {
	edPub, edPriv, pqPub, pqPriv := generateTestHybridKeys(t)
	if got := len(pqPub.Bytes()); got != MLDSA65PublicKeyBytes {
		t.Fatalf("ML-DSA-65 public key size = %d, want %d", got, MLDSA65PublicKeyBytes)
	}

	manifest := []byte("0123456789abcdef  fitr-linux-amd64\n")
	sigs, err := SignHybrid(manifest, edPriv, pqPriv)
	if err != nil {
		t.Fatalf("SignHybrid: %v", err)
	}
	if len(sigs.MLDSA65) != MLDSA65SignatureBytes {
		t.Fatalf("ML-DSA-65 signature size = %d, want %d", len(sigs.MLDSA65), MLDSA65SignatureBytes)
	}

	edPEM, err := MarshalPKIXPublicKeyPEM(edPub)
	if err != nil {
		t.Fatalf("MarshalPKIXPublicKeyPEM(ed25519): %v", err)
	}
	pqPEM, err := MarshalPKIXPublicKeyPEM(pqPub)
	if err != nil {
		t.Fatalf("MarshalPKIXPublicKeyPEM(mldsa65): %v", err)
	}
	parsedEd, err := ParseEd25519PublicKeyPEM(edPEM)
	if err != nil {
		t.Fatalf("ParseEd25519PublicKeyPEM: %v", err)
	}
	parsedPQ, err := ParseMLDSA65PublicKeyPEM(pqPEM)
	if err != nil {
		t.Fatalf("ParseMLDSA65PublicKeyPEM: %v", err)
	}

	keys := HybridPublicKeys{Ed25519: parsedEd, MLDSA65: parsedPQ}
	if err := VerifyHybrid(manifest, keys, sigs); err != nil {
		t.Fatalf("VerifyHybrid failed on valid hybrid signatures: %v", err)
	}
}

func TestHybridVerifyRejectsTamperMissingSwappedAndUnknown(t *testing.T) {
	edPub, edPriv, pqPub, pqPriv := generateTestHybridKeys(t)
	edPub2, _, pqPub2, _ := generateTestHybridKeys(t)
	manifest := []byte("deadbeef  fitr-windows-amd64.exe\n")
	sigs, err := SignHybrid(manifest, edPriv, pqPriv)
	if err != nil {
		t.Fatal(err)
	}
	keys := HybridPublicKeys{Ed25519: edPub, MLDSA65: pqPub}

	// Tampered manifest fails.
	tampered := append([]byte(nil), manifest...)
	tampered[0] ^= 0x01
	if err := VerifyHybrid(tampered, keys, sigs); err == nil {
		t.Fatal("expected tampered manifest to fail verification")
	}

	// Missing Ed25519 signature fails.
	if err := VerifyHybrid(manifest, keys, HybridSignatures{MLDSA65: sigs.MLDSA65}); err == nil {
		t.Fatal("expected missing Ed25519 signature to fail")
	}

	// Missing ML-DSA-65 signature fails.
	if err := VerifyHybrid(manifest, keys, HybridSignatures{Ed25519: sigs.Ed25519}); err == nil {
		t.Fatal("expected missing ML-DSA-65 signature to fail")
	}

	// Swapped Ed25519 key fails.
	if err := VerifyHybrid(manifest, HybridPublicKeys{Ed25519: edPub2, MLDSA65: pqPub}, sigs); err == nil {
		t.Fatal("expected swapped Ed25519 key to fail")
	}

	// Swapped ML-DSA-65 key fails.
	if err := VerifyHybrid(manifest, HybridPublicKeys{Ed25519: edPub, MLDSA65: pqPub2}, sigs); err == nil {
		t.Fatal("expected swapped ML-DSA-65 key to fail")
	}

	// Unknown extra algorithm fails closed.
	withUnknown := sigs
	withUnknown.ExtraAlgorithms = []string{"rsa-sha1"}
	if err := VerifyHybrid(manifest, keys, withUnknown); err == nil {
		t.Fatal("expected unknown signature algorithm to fail closed")
	}

	// PEM type confusion fails.
	edPEM, err := MarshalPKIXPublicKeyPEM(edPub)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseMLDSA65PublicKeyPEM(edPEM); err == nil {
		t.Fatal("expected Ed25519 PEM rejected by ML-DSA-65 parser")
	}
}
