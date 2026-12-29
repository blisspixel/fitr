package calibration

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/blisspixel/fitr/internal/eval"
)

func FuzzDecodeTrustPolicy(f *testing.F) {
	f.Add([]byte(`{}`))
	f.Add([]byte(`{"schema":"fitr.release.trust-bundle.v1","version":1,"keys":[]}`))
	f.Add([]byte(`{"schema":"fitr.calibration.trust-policy.v2","version":1,"purpose":"fitr.calibration.evidence.trust.v2","min_profile":"pq","keys":[]}`))

	f.Fuzz(func(t *testing.T, data []byte) {
		pol, err := DecodeTrustPolicy(data)
		if err != nil {
			return
		}
		if err := pol.Validate(); err != nil {
			t.Fatalf("decoded policy failed Validate: %v", err)
		}
		if pol.Schema != TrustPolicySchemaV2 || pol.Purpose != TrustRootPurpose {
			t.Fatalf("decoded policy violated schema/purpose invariant: %+v", pol)
		}
	})
}

func FuzzVerifyCalibrationTrustV2(f *testing.F) {
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	tEnd := t0.Add(30 * 24 * time.Hour)
	signer, err := NewTrustSignerHybridV2("fitr-fuzz")
	if err != nil {
		f.Fatal(err)
	}
	slot, err := signer.PublicKeySlot(TrustKeyStatusActive, t0, tEnd)
	if err != nil {
		f.Fatal(err)
	}
	pol := TrustPolicy{
		Schema:     TrustPolicySchemaV2,
		Version:    1,
		Purpose:    TrustRootPurpose,
		MinProfile: TrustMinProfileHybridPQ,
		Keys:       []TrustIssuerKey{slot},
		Now:        t0.Add(time.Hour),
	}
	base := NewPair("0.11.38", 2, "fuzz-seed", Device{ID: "1111111111111111", GPU: "test"},
		Run{Model: "m-q8", Quant: "Q8_0", Family: "fam", ParameterSize: "8B", ResultSchemaVersion: 4},
		Run{Model: "m-q4", Quant: "Q4_K_M", Family: "fam", ParameterSize: "8B", ResultSchemaVersion: 4},
		[]eval.ItemStat{{TaskID: "json", Family: "json", Need: "structured_output", Shared: 1, APass: 1, BPass: 1}})
	if err := SignPairV2(&base, signer, t0.Add(time.Hour)); err != nil {
		f.Fatal(err)
	}
	seedBytes, err := json.Marshal(base.Trust)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(seedBytes)
	f.Add([]byte(`{"schema":"fitr.calibration.trust.v2","algorithm":"unknown"}`))

	f.Fuzz(func(t *testing.T, trustJSON []byte) {
		var receipt TrustReceipt
		if err := json.Unmarshal(trustJSON, &receipt); err != nil {
			return
		}
		r := base
		r.Trust = &receipt
		ver, err := VerifyPairTrustWithPolicy(r, pol, t0.Add(time.Hour))
		if err == nil && !ver.Verified {
			t.Fatalf("nil error with unverified result: %+v", ver)
		}
		if err != nil && ver.Verified {
			t.Fatalf("non-nil error with verified result: %+v (%v)", ver, err)
		}
	})
}
