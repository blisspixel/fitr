package calibration

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func flipBase64Byte(t *testing.T, encoded string) string {
	t.Helper()
	raw, err := base64.RawStdEncoding.DecodeString(encoded)
	if err != nil || len(raw) == 0 {
		t.Fatalf("decode base64 for mutation: %v", err)
	}
	raw[len(raw)/2] ^= 0x01
	return base64.RawStdEncoding.EncodeToString(raw)
}

func makePolicyV2(t *testing.T, minProfile string, issuers []string, keys []TrustIssuerKey, legacy []ed25519.PublicKey, now time.Time) TrustPolicy {
	t.Helper()
	p := TrustPolicy{
		Schema:         TrustPolicySchemaV2,
		Version:        1,
		Purpose:        TrustRootPurpose,
		MinProfile:     minProfile,
		AllowedIssuers: issuers,
		Keys:           keys,
		Now:            now,
	}
	for _, k := range legacy {
		p.PublicKeys = append(p.PublicKeys, base64.RawStdEncoding.EncodeToString(k))
	}
	return p
}

func mustHybridFixture(t *testing.T, deviceID, seed, family, issuer string, signedAt, nb, na time.Time) (PairReport, TrustSignerV2, TrustIssuerKey) {
	t.Helper()
	signer, err := NewTrustSignerHybridV2(issuer)
	if err != nil {
		t.Fatal(err)
	}
	slot, err := signer.PublicKeySlot(TrustKeyStatusActive, nb, na)
	if err != nil {
		t.Fatal(err)
	}
	r := withLineage(t, decisionPair(deviceID, seed, family))
	if err := SignPairV2(&r, signer, signedAt); err != nil {
		t.Fatal(err)
	}
	return r, signer, slot
}

func TestTrustV2HybridRoundTripAndDecisionGrade(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	tSign := t0.Add(24 * time.Hour)
	tEnd := t0.Add(365 * 24 * time.Hour)

	r, _, slot := mustHybridFixture(t, "1111111111111111", "s1", "fam-a", "fitr-lab-alpha", tSign, t0, tEnd)
	path := filepath.Join(t.TempDir(), "pair-v2.json")
	if err := WriteJSON(path, r); err != nil {
		t.Fatal(err)
	}
	reloaded, err := ReadPair(path)
	if err != nil {
		t.Fatalf("ReadPair(v2): %v", err)
	}
	if err := VerifyPairTrust(reloaded); err == nil {
		t.Fatal("v2 receipt verified without external trust policy")
	}
	if AssessPair(reloaded).DecisionGrade {
		t.Fatal("v2 report became decision-grade without external trust policy")
	}

	policy := makePolicyV2(t, TrustMinProfileHybridPQ, []string{"fitr-lab-alpha"}, []TrustIssuerKey{slot}, nil, tSign)
	rawPolicy, err := json.Marshal(policy)
	if err != nil {
		t.Fatal(err)
	}
	decodedPolicy, err := DecodeTrustPolicy(rawPolicy)
	if err != nil {
		t.Fatalf("DecodeTrustPolicy: %v", err)
	}
	decodedPolicy.Now = tSign

	ver, err := VerifyPairTrustWithPolicy(reloaded, decodedPolicy, tSign)
	if err != nil {
		t.Fatalf("VerifyPairTrustWithPolicy: %v", err)
	}
	if !ver.Verified || ver.Profile != TrustProfileHybridPQ || !ver.PostQuantum || ver.Legacy ||
		ver.Issuer != "fitr-lab-alpha" || ver.KeyStatus != TrustKeyStatusActive {
		t.Fatalf("unexpected verification result: %+v", ver)
	}
	assessment := AssessPairWithTrust(reloaded, decodedPolicy)
	if !assessment.DecisionGrade || !assessment.TrustedEvidence ||
		assessment.TrustProfile != TrustProfileHybridPQ || !assessment.TrustPostQuantum || assessment.TrustLegacy {
		t.Fatalf("unexpected v2 hybrid assessment: %+v", assessment)
	}
}

func TestTrustV2MLDSA87OnlyAndSHA384Digest(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	tSign := t0.Add(2 * time.Hour)
	tEnd := t0.Add(90 * 24 * time.Hour)

	signer, err := NewTrustSignerMLDSA87V2("fitr-lab-pq")
	if err != nil {
		t.Fatal(err)
	}
	signer.DigestAlg = TrustDigestSHA384
	slot, err := signer.PublicKeySlot(TrustKeyStatusActive, t0, tEnd)
	if err != nil {
		t.Fatal(err)
	}

	r := withLineage(t, decisionPair("1111111111111111", "s1", "fam-a"))
	if err := SignPairV2(&r, signer, tSign); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(r.Trust.PayloadDigest, "sha384:") {
		t.Fatalf("payload digest = %q, want sha384 prefix", r.Trust.PayloadDigest)
	}

	pqPolicy := makePolicyV2(t, TrustMinProfilePQ, nil, []TrustIssuerKey{slot}, nil, tSign)
	ver, err := VerifyPairTrustWithPolicy(r, pqPolicy, tSign)
	if err != nil || !ver.Verified || ver.Profile != TrustProfileMLDSA87 || !ver.PostQuantum || ver.Legacy {
		t.Fatalf("pq policy verification = %+v, err=%v", ver, err)
	}

	purePolicy := makePolicyV2(t, TrustMinProfileMLDSA87, nil, []TrustIssuerKey{slot}, nil, tSign)
	if _, err := VerifyPairTrustWithPolicy(r, purePolicy, tSign); err != nil {
		t.Fatalf("mldsa-87 policy rejected valid mldsa-87 receipt: %v", err)
	}

	strictHybrid := makePolicyV2(t, TrustMinProfileHybridPQ, nil, []TrustIssuerKey{slot}, nil, tSign)
	if _, err := VerifyPairTrustWithPolicy(r, strictHybrid, tSign); err == nil {
		t.Fatal("strict ed25519+mldsa-87 policy accepted mldsa-87-only receipt")
	}
}

func TestTrustLegacyV1RemainsReadableWithExplicitLegacyLabel(t *testing.T) {
	tNow := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i + 1)
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)

	r := withLineage(t, decisionPair("1111111111111111", "frozen-legacy", "fam-a"))
	r.CreatedAt = "2026-06-01T00:00:00Z"
	if err := SignPair(&r, priv); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "legacy-v1.json")
	if err := WriteJSON(path, r); err != nil {
		t.Fatal(err)
	}
	reloaded, err := ReadPair(path)
	if err != nil {
		t.Fatalf("ReadPair(legacy v1): %v", err)
	}
	if err := VerifyPairTrust(reloaded); err != nil {
		t.Fatalf("VerifyPairTrust(legacy v1): %v", err)
	}

	legacyPolicy := NewTrustPolicy(pub)
	ver, err := VerifyPairTrustWithPolicy(reloaded, legacyPolicy, tNow)
	if err != nil {
		t.Fatalf("VerifyPairTrustWithPolicy(legacy): %v", err)
	}
	if !ver.Verified || ver.Profile != TrustProfileLegacyEd25519 || !ver.Legacy || ver.PostQuantum {
		t.Fatalf("legacy v1 missing explicit legacy label: %+v", ver)
	}
	assessment := AssessPairWithTrust(reloaded, legacyPolicy)
	if !assessment.DecisionGrade || !assessment.TrustLegacy || assessment.TrustPostQuantum ||
		assessment.TrustProfile != TrustProfileLegacyEd25519 {
		t.Fatalf("legacy assessment = %+v", assessment)
	}

	for _, minProf := range []string{TrustMinProfilePQ, TrustMinProfileHybridPQ, TrustMinProfileMLDSA87} {
		strict := makePolicyV2(t, minProf, nil, nil, []ed25519.PublicKey{pub}, tNow)
		got, err := VerifyPairTrustWithPolicy(reloaded, strict, tNow)
		if err == nil || got.Verified || !got.Legacy || got.Profile != TrustProfileLegacyEd25519 {
			t.Fatalf("strict profile %q accepted legacy v1 or lost legacy label: ver=%+v err=%v", minProf, got, err)
		}
		if AssessPairWithTrust(reloaded, strict).TrustedEvidence {
			t.Fatalf("strict profile %q marked legacy v1 as TrustedEvidence", minProf)
		}
	}
}

func TestTrustV2RejectsTamperingStrippingDowngradeAndBadMetadata(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	tSign := t0.Add(24 * time.Hour)
	tEnd := t0.Add(180 * 24 * time.Hour)

	base, _, slot := mustHybridFixture(t, "1111111111111111", "s1", "fam-a", "fitr-lab-alpha", tSign, t0, tEnd)
	policy := makePolicyV2(t, TrustMinProfilePQ, []string{"fitr-lab-alpha"}, []TrustIssuerKey{slot}, nil, tSign)

	cases := []struct {
		name   string
		mutate func(*PairReport)
		want   string
	}{
		{"tampered report payload", func(r *PairReport) { r.FitrVersion = "forged" }, "digest does not match"},
		{"stripped ed25519 signature", func(r *PairReport) { r.Trust.Signatures.Ed25519 = "" }, "missing or malformed Ed25519"},
		{"stripped mldsa87 signature", func(r *PairReport) { r.Trust.Signatures.MLDSA87 = "" }, "missing or malformed ML-DSA-87"},
		{"corrupted ed25519 signature", func(r *PairReport) { r.Trust.Signatures.Ed25519 = flipBase64Byte(t, r.Trust.Signatures.Ed25519) }, "Ed25519 signature verification failed"},
		{"corrupted mldsa87 signature", func(r *PairReport) { r.Trust.Signatures.MLDSA87 = flipBase64Byte(t, r.Trust.Signatures.MLDSA87) }, "ML-DSA-87 signature verification failed"},
		{"downgraded algorithm label", func(r *PairReport) { r.Trust.Algorithm = TrustProfileMLDSA87; r.Trust.Signatures.Ed25519 = "" }, "algorithm does not match pinned key"},
		{"wrong issuer", func(r *PairReport) { r.Trust.Issuer = "untrusted-lab" }, "issuer"},
		{"wrong purpose", func(r *PairReport) { r.Trust.Purpose = "fitr.release.trust-bundle.v1" }, "purpose"},
		{"unknown algorithm", func(r *PairReport) { r.Trust.Algorithm = "mldsa-65" }, "unsupported calibration trust algorithm"},
		{"unknown schema", func(r *PairReport) { r.Trust.Schema = "fitr.calibration.trust.v99" }, "unsupported calibration trust schema"},
		{"weak sha256 payload digest", func(r *PairReport) { r.Trust.PayloadDigest = "sha256:" + strings.Repeat("a", 64) }, "unsupported calibration v2 payload digest"},
		{"mixed legacy v1 field on v2", func(r *PairReport) { r.Trust.PublicKey = "AAAA" }, "must not carry legacy v1 fields"},
		{"missing signatures block", func(r *PairReport) { r.Trust.Signatures = nil }, "missing signatures"},
		{"signed_at outside key window", func(r *PairReport) { r.Trust.SignedAt = t0.Add(-time.Hour).Format(time.RFC3339) }, "outside key"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := clonePairForTrustTest(base)
			tc.mutate(&r)
			ver, err := VerifyPairTrustWithPolicy(r, policy, tSign)
			if err == nil || ver.Verified || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got ver=%+v err=%v, want error containing %q", ver, err, tc.want)
			}
		})
	}
	if _, err := VerifyPairTrustWithPolicy(base, policy, time.Time{}); err == nil {
		t.Fatal("zero verification timestamp accepted")
	}
}

func TestTrustV2RejectsExtraSignatureAndLegacyV1MixedFields(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	tSign := t0.Add(time.Hour)
	tEnd := t0.Add(30 * 24 * time.Hour)

	pqSigner, err := NewTrustSignerMLDSA87V2("fitr-lab-pq")
	if err != nil {
		t.Fatal(err)
	}
	slot, err := pqSigner.PublicKeySlot(TrustKeyStatusActive, t0, tEnd)
	if err != nil {
		t.Fatal(err)
	}
	r := withLineage(t, decisionPair("1111111111111111", "s1", "fam-a"))
	if err := SignPairV2(&r, pqSigner, tSign); err != nil {
		t.Fatal(err)
	}
	r.Trust.Signatures.Ed25519 = base64.RawStdEncoding.EncodeToString(make([]byte, ed25519.SignatureSize))
	pol := makePolicyV2(t, TrustMinProfilePQ, nil, []TrustIssuerKey{slot}, nil, tSign)
	if _, err := VerifyPairTrustWithPolicy(r, pol, tSign); err == nil {
		t.Fatal("mldsa-87 receipt with unexpected Ed25519 signature was accepted")
	}

	legacy := withLineage(t, decisionPair("2222222222222222", "s2", "fam-b"))
	signTestPair(t, &legacy)
	legacy.Trust.Purpose = TrustRootPurpose
	if err := VerifyPairTrust(legacy); err == nil || !strings.Contains(err.Error(), "v2 fields") {
		t.Fatalf("legacy v1 with mixed v2 field: err=%v", err)
	}
}

func TestTrustV2RotationStaleRevokedAndAggregation(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	t1 := t0.Add(30 * 24 * time.Hour)
	t2 := t0.Add(60 * 24 * time.Hour)
	t3 := t0.Add(90 * 24 * time.Hour)
	t4 := t0.Add(180 * 24 * time.Hour)
	t5 := t0.Add(240 * 24 * time.Hour)

	rOld, _, oldSlot := mustHybridFixture(t, "1111111111111111", "s1", "fam-a", "fitr-lab-a", t1.Add(time.Hour), t0, t2)
	oldSlot.Status = TrustKeyStatusDeprecated
	rNew, _, newSlot := mustHybridFixture(t, "2222222222222222", "s2", "fam-b", "fitr-lab-b", t1.Add(2*time.Hour), t1, t4)
	rNext, _, nextSlot := mustHybridFixture(t, "3333333333333333", "s3", "fam-c", "fitr-lab-b", t3.Add(time.Hour), t3, t5)
	nextSlot.Status = TrustKeyStatusNext

	overlapAt := t1.Add(5 * 24 * time.Hour)
	pol := makePolicyV2(t, TrustMinProfileHybridPQ, []string{"fitr-lab-a", "fitr-lab-b"}, []TrustIssuerKey{oldSlot, newSlot, nextSlot}, nil, overlapAt)

	// Overlap window accepts both deprecated key 1 and active key 2, enabling readiness.
	summary, err := AggregateWithTrust([]PairReport{rOld, rNew}, pol)
	if err != nil {
		t.Fatalf("AggregateWithTrust overlap: %v", err)
	}
	if !summary.Readiness.ReadyForReview || summary.Readiness.DecisionGradeReports != 2 {
		t.Fatalf("overlap readiness = %+v", summary.Readiness)
	}
	// Upcoming key 3 is rejected before its NotBefore window.
	if _, err := VerifyPairTrustWithPolicy(rNext, pol, overlapAt); err == nil {
		t.Fatal("next key accepted before validity window")
	}
	// Stale/expired key 1 is rejected after t2, while key 2 stays valid.
	afterOld := t2.Add(time.Hour)
	if _, err := VerifyPairTrustWithPolicy(rOld, pol, afterOld); err == nil {
		t.Fatal("expired key 1 was accepted")
	}
	if _, err := VerifyPairTrustWithPolicy(rNew, pol, afterOld); err != nil {
		t.Fatalf("active key 2 rejected after key 1 expiry: %v", err)
	}
	// Key 3 activates once inside [t3, t5].
	if _, err := VerifyPairTrustWithPolicy(rNext, pol, t3.Add(2*time.Hour)); err != nil {
		t.Fatalf("next key 3 rejected inside validity window: %v", err)
	}
	// Immediate revocation rejects key 2 even inside its validity window.
	revokedSlot := newSlot
	revokedSlot.Status = TrustKeyStatusRevoked
	revokedPol := makePolicyV2(t, TrustMinProfileHybridPQ, nil, []TrustIssuerKey{oldSlot, revokedSlot}, nil, overlapAt)
	if _, err := VerifyPairTrustWithPolicy(rNew, revokedPol, overlapAt); err == nil || !strings.Contains(err.Error(), "revoked") {
		t.Fatalf("revoked key 2 = %v, want revoked error", err)
	}
}

func TestTrustV2RefusesAutomaticResigning(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	tSign := t0.Add(time.Hour)

	legacy := withLineage(t, decisionPair("1111111111111111", "s1", "fam-a"))
	signTestPair(t, &legacy)

	signer, err := NewTrustSignerHybridV2("fitr-lab-alpha")
	if err != nil {
		t.Fatal(err)
	}
	if err := SignPairV2(&legacy, signer, tSign); err == nil || !strings.Contains(err.Error(), "automatic re-signing is refused") {
		t.Fatalf("SignPairV2 on legacy report = %v, want re-signing refusal", err)
	}

	fresh := withLineage(t, decisionPair("2222222222222222", "s2", "fam-b"))
	if err := SignPairV2(&fresh, signer, tSign); err != nil {
		t.Fatal(err)
	}
	if err := SignPairV2(&fresh, signer, tSign.Add(time.Hour)); err == nil || !strings.Contains(err.Error(), "automatic re-signing is refused") {
		t.Fatalf("SignPairV2 on v2 report = %v, want re-signing refusal", err)
	}
	edKey, err := NewTrustKey()
	if err != nil {
		t.Fatal(err)
	}
	if err := SignPair(&fresh, edKey); err == nil {
		t.Fatal("legacy SignPair overwrote an existing v2 receipt")
	}
}

func TestDecodeTrustPolicyFailClosedAndPurposeSeparation(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	tEnd := t0.Add(30 * 24 * time.Hour)
	signer, err := NewTrustSignerHybridV2("fitr-lab-alpha")
	if err != nil {
		t.Fatal(err)
	}
	slot, err := signer.PublicKeySlot(TrustKeyStatusActive, t0, tEnd)
	if err != nil {
		t.Fatal(err)
	}

	releaseBundle := `{"schema":"fitr.release.trust-bundle.v1","version":1,"keys":[]}`
	if _, err := DecodeTrustPolicy([]byte(releaseBundle)); err == nil {
		t.Fatal("release trust bundle was accepted as a calibration trust policy")
	}

	badPolicies := []TrustPolicy{
		{Schema: TrustPolicySchemaV2, Version: 1, Purpose: "wrong-purpose", MinProfile: TrustMinProfileHybridPQ, Keys: []TrustIssuerKey{slot}},
		{Schema: TrustPolicySchemaV2, Version: 1, Purpose: TrustRootPurpose, MinProfile: "unknown-profile", Keys: []TrustIssuerKey{slot}},
		{Schema: TrustPolicySchemaV2, Version: 1, Purpose: TrustRootPurpose, MinProfile: TrustMinProfileHybridPQ, Keys: []TrustIssuerKey{slot, slot}},
		{Schema: TrustPolicySchemaV2, Version: 1, Purpose: TrustRootPurpose, MinProfile: TrustMinProfileHybridPQ, Keys: []TrustIssuerKey{{
			Issuer: slot.Issuer, KeyID: "sha512:" + strings.Repeat("0", 128), Purpose: TrustRootPurpose,
			Algorithm: slot.Algorithm, Status: TrustKeyStatusActive, NotBefore: slot.NotBefore, NotAfter: slot.NotAfter,
			Ed25519PubB64: slot.Ed25519PubB64, MLDSA87PubB64: slot.MLDSA87PubB64,
		}}},
		{Schema: TrustPolicySchemaV2, Version: 1, Purpose: TrustRootPurpose, MinProfile: TrustMinProfileHybridPQ, Keys: nil},
	}
	for i, bp := range badPolicies {
		raw, err := json.Marshal(bp)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := DecodeTrustPolicy(raw); err == nil {
			t.Fatalf("bad policy case %d unexpectedly succeeded", i)
		}
	}
}

func TestTrustV2SignerAndValidationErrors(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if _, err := NewTrustSignerHybridV2("   "); err == nil {
		t.Fatal("empty issuer accepted for hybrid signer")
	}
	if _, err := NewTrustSignerMLDSA87V2(""); err == nil {
		t.Fatal("empty issuer accepted for mldsa-87 signer")
	}
	signer, err := NewTrustSignerHybridV2("fitr-lab")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := signer.PublicKeySlot("unknown", t0, t0.Add(time.Hour)); err == nil {
		t.Fatal("unknown key status accepted")
	}
	if _, err := signer.PublicKeySlot(TrustKeyStatusActive, t0, t0); err == nil {
		t.Fatal("non-positive validity window accepted")
	}
	r := withLineage(t, decisionPair("1111111111111111", "s1", "fam-a"))
	if err := SignPairV2(nil, signer, t0); err == nil {
		t.Fatal("nil report signed")
	}
	if err := SignPairV2(&r, signer, time.Time{}); err == nil {
		t.Fatal("zero signing timestamp accepted")
	}
	badAlgSigner := signer
	badAlgSigner.Algorithm = "mldsa-44"
	if err := SignPairV2(&r, badAlgSigner, t0); err == nil {
		t.Fatal("unsupported algorithm accepted")
	}
	badDigestSigner := signer
	badDigestSigner.DigestAlg = "sha256"
	if err := SignPairV2(&r, badDigestSigner, t0); err == nil {
		t.Fatal("sha256 v2 digest accepted")
	}
	if _, err := ComputeTrustKeyIDV2("fitr-lab", TrustProfileHybridPQ, nil, signer.MLDSA87.PublicKey()); err == nil {
		t.Fatal("hybrid key ID without Ed25519 key accepted")
	}
	if _, err := ComputeTrustKeyIDV2("fitr-lab", TrustProfileMLDSA87, signer.Ed25519.Public().(ed25519.PublicKey), signer.MLDSA87.PublicKey()); err == nil {
		t.Fatal("mldsa-87 key ID with extra Ed25519 key accepted")
	}
}

func clonePairForTrustTest(r PairReport) PairReport {
	out := r
	out.Items = append([]Item(nil), r.Items...)
	if r.Trust != nil {
		tr := *r.Trust
		if r.Trust.Signatures != nil {
			sigs := *r.Trust.Signatures
			tr.Signatures = &sigs
		}
		out.Trust = &tr
	}
	return out
}
