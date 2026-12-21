package manifestsig

import (
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"testing"
)

func FuzzParseHybridPublicKeyPEM(f *testing.F) {
	edPub, _, err := ed25519.GenerateKey(rand.Reader)
	if err == nil {
		if pemBytes, err := MarshalPKIXPublicKeyPEM(edPub); err == nil {
			f.Add(pemBytes)
		}
	}
	if pqPriv, err := mldsa.GenerateKey(mldsa.MLDSA65()); err == nil {
		if pemBytes, err := MarshalPKIXPublicKeyPEM(pqPriv.PublicKey()); err == nil {
			f.Add(pemBytes)
		}
	}
	f.Add([]byte("-----BEGIN PUBLIC KEY-----\nAAAA\n-----END PUBLIC KEY-----\n"))
	f.Add([]byte("-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n"))
	f.Add([]byte{})

	f.Fuzz(func(t *testing.T, data []byte) {
		ed, edErr := ParseEd25519PublicKeyPEM(data)
		pq, pqErr := ParseMLDSA65PublicKeyPEM(data)
		if edErr == nil && pqErr == nil {
			t.Fatal("same PEM parsed as both Ed25519 and ML-DSA-65")
		}
		if edErr == nil && len(ed) != ed25519.PublicKeySize {
			t.Fatalf("parsed Ed25519 key had invalid length %d", len(ed))
		}
		if pqErr == nil && (pq == nil || pq.Parameters() != mldsa.MLDSA65()) {
			t.Fatalf("parsed ML-DSA-65 key had unexpected params: %v", pq)
		}
	})
}

func FuzzVerifyManifestSignature(f *testing.F) {
	edPub, edPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		f.Fatal(err)
	}
	pqPriv, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		f.Fatal(err)
	}
	keys := HybridPublicKeys{Ed25519: edPub, MLDSA65: pqPriv.PublicKey()}
	manifest := []byte("abc123  fitr-linux-amd64\n")
	validSigs, err := SignHybrid(manifest, edPriv, pqPriv)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(manifest, validSigs.Ed25519, validSigs.MLDSA65)
	f.Add([]byte("tampered"), validSigs.Ed25519, validSigs.MLDSA65)
	f.Add([]byte{}, []byte{}, []byte{})

	f.Fuzz(func(_ *testing.T, body, edSig, pqSig []byte) {
		_ = VerifyHybrid(body, keys, HybridSignatures{
			Ed25519: edSig,
			MLDSA65: pqSig,
		})
	})
}

func FuzzDecodeTrustBundle(f *testing.F) {
	f.Add([]byte(`{"schema":"fitr.release.trust-bundle.v1","version":1,"keys":[]}`))
	f.Add([]byte(`{}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		bundle, err := DecodeTrustBundle(data)
		if err == nil && (bundle.Schema != TrustBundleSchema || len(bundle.Keys) == 0) {
			t.Fatalf("invalid decoded bundle: %+v", bundle)
		}
	})
}
