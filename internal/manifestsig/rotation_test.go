package manifestsig

import (
	"crypto/ed25519"
	"crypto/mldsa"
	"encoding/json"
	"testing"
	"time"
)

func buildTestSlot(
	t *testing.T, status string, nb, na time.Time,
	edPub ed25519.PublicKey, pqPub *mldsa.PublicKey,
) TrustKeySlot {
	t.Helper()
	edPEM, err := MarshalPKIXPublicKeyPEM(edPub)
	if err != nil {
		t.Fatal(err)
	}
	pqPEM, err := MarshalPKIXPublicKeyPEM(pqPub)
	if err != nil {
		t.Fatal(err)
	}
	id, err := KeyID(edPub, pqPub)
	if err != nil {
		t.Fatal(err)
	}
	return TrustKeySlot{
		KeyID:      id,
		Status:     status,
		NotBefore:  nb.UTC().Format(time.RFC3339),
		NotAfter:   na.UTC().Format(time.RFC3339),
		Ed25519PEM: string(edPEM),
		MLDSA65PEM: string(pqPEM),
	}
}

func TestTrustBundleRotationOverlapAndRevocation(t *testing.T) {
	edPubA, edPrivA, pqPubA, pqPrivA := generateTestHybridKeys(t)
	edPubB, edPrivB, pqPubB, pqPrivB := generateTestHybridKeys(t)
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	slotA := buildTestSlot(t, KeyStatusActive, t0, t0.Add(90*24*time.Hour), edPubA, pqPubA)
	slotB := buildTestSlot(t, KeyStatusNext, t0.Add(30*24*time.Hour), t0.Add(180*24*time.Hour), edPubB, pqPubB)

	rawBundle, err := json.Marshal(TrustBundle{
		Schema:  TrustBundleSchema,
		Version: 1,
		Keys:    []TrustKeySlot{slotA, slotB},
	})
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := DecodeTrustBundle(rawBundle)
	if err != nil {
		t.Fatalf("DecodeTrustBundle: %v", err)
	}
	manifest := []byte("abc123  fitr-linux-amd64\n")
	sigA, err := SignHybrid(manifest, edPrivA, pqPrivA)
	if err != nil {
		t.Fatal(err)
	}
	sigB, err := SignHybrid(manifest, edPrivB, pqPrivB)
	if err != nil {
		t.Fatal(err)
	}

	// Active A passes inside window; pre-staged B fails before NotBefore.
	if _, err := VerifyWithTrustBundle(manifest, slotA.KeyID, sigA, bundle, t0.Add(10*24*time.Hour)); err != nil {
		t.Fatalf("active slotA failed: %v", err)
	}
	if _, err := VerifyWithTrustBundle(manifest, slotB.KeyID, sigB, bundle, t0.Add(10*24*time.Hour)); err == nil {
		t.Fatal("slotB verified before its not_before timestamp")
	}

	// During overlap (day 45): A deprecated, B active -> both verify.
	bundle.Version = 2
	bundle.Keys[0].Status = KeyStatusDeprecated
	bundle.Keys[1].Status = KeyStatusActive
	atOverlap := t0.Add(45 * 24 * time.Hour)
	if _, err := VerifyWithTrustBundle(manifest, slotA.KeyID, sigA, bundle, atOverlap); err != nil {
		t.Fatalf("deprecated slotA failed during overlap: %v", err)
	}
	if _, err := VerifyWithTrustBundle(manifest, slotB.KeyID, sigB, bundle, atOverlap); err != nil {
		t.Fatalf("rotated active slotB failed: %v", err)
	}

	// Revocation of A rejects even cryptographically valid sigA immediately.
	bundle.Version = 3
	bundle.Keys[0].Status = KeyStatusRevoked
	if _, err := VerifyWithTrustBundle(manifest, slotA.KeyID, sigA, bundle, atOverlap); err == nil {
		t.Fatal("revoked slotA verified")
	}
	// Expired slotB fails after NotAfter.
	if _, err := VerifyWithTrustBundle(manifest, slotB.KeyID, sigB, bundle, t0.Add(200*24*time.Hour)); err == nil {
		t.Fatal("expired slotB verified")
	}
}

func TestTrustBundleRejectsSpoofedKeyIDDuplicatesAndTamper(t *testing.T) {
	edPub, edPriv, pqPub, pqPriv := generateTestHybridKeys(t)
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	slot := buildTestSlot(t, KeyStatusActive, t0, t0.Add(24*time.Hour), edPub, pqPub)

	// Spoofed KeyID fails Validate.
	spoofed := TrustBundle{Schema: TrustBundleSchema, Version: 1, Keys: []TrustKeySlot{slot}}
	spoofed.Keys[0].KeyID = "sha256:0000000000000000000000000000000000000000000000000000000000000000"
	if raw, _ := json.Marshal(spoofed); func() error { _, e := DecodeTrustBundle(raw); return e }() == nil {
		t.Fatal("spoofed key_id accepted")
	}

	// Duplicate KeyID fails Validate.
	dup := TrustBundle{Schema: TrustBundleSchema, Version: 1, Keys: []TrustKeySlot{slot, slot}}
	if err := dup.Validate(); err == nil {
		t.Fatal("duplicate key_id accepted")
	}

	// Missing half-signature, extra algorithm, unknown key_id, or zero time fail.
	validBundle := TrustBundle{Schema: TrustBundleSchema, Version: 1, Keys: []TrustKeySlot{slot}}
	manifest := []byte("manifest\n")
	sigs, err := SignHybrid(manifest, edPriv, pqPriv)
	if err != nil {
		t.Fatal(err)
	}
	at := t0.Add(time.Hour)
	for _, tc := range []HybridSignatures{
		{MLDSA65: sigs.MLDSA65},
		{Ed25519: sigs.Ed25519},
		{Ed25519: sigs.Ed25519, MLDSA65: sigs.MLDSA65, ExtraAlgorithms: []string{"rsa"}},
	} {
		if _, err := VerifyWithTrustBundle(manifest, slot.KeyID, tc, validBundle, at); err == nil {
			t.Fatalf("weakened signature accepted: %+v", tc)
		}
	}
	if _, err := VerifyWithTrustBundle(manifest, "sha256:missing", sigs, validBundle, at); err == nil {
		t.Fatal("unknown key_id accepted")
	}
	if _, err := VerifyWithTrustBundle(manifest, slot.KeyID, sigs, validBundle, time.Time{}); err == nil {
		t.Fatal("zero verification time accepted")
	}
}
