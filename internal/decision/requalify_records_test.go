package decision

import (
	"testing"

	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/record"
)

func TestRequalifyRecordsMapsObservedFieldsAndFlagsRuntimeOrContextChanges(t *testing.T) {
	makeRec := func(digest, runtimeVer string, effCtx int, observedCtx bool) *record.Record {
		rec := &record.Record{
			Model:  "qwen3:8b",
			NumCtx: effCtx,
			Device: device.Fingerprint{
				OS:        "linux/amd64",
				GPU:       "RTX 4090",
				GPUDriver: "570.124",
				Config:    map[string]string{"OLLAMA_NUM_PARALLEL": "1"},
			},
			Memory: eval.MemoryResult{
				RequestedCtx:  effCtx,
				ResidentBytes: 6 << 30,
			},
			Manifest: &record.RunManifest{
				Provenance: &record.RunProvenance{FitrVersion: "0.11.26"},
				Model: record.ModelIdentity{
					Backend:          "ollama",
					Runtime:          runtimeVer,
					ContentAddressed: true,
					Value:            digest,
				},
			},
		}
		if observedCtx {
			c := effCtx
			rec.Memory.EffectiveCtx = &c
		}
		rec.ModelMeta.Details.QuantizationLevel = "Q4_K_M"
		return rec
	}

	claims := []RequalificationClaimInput{
		{ID: "quality", DependsOn: []string{"artifact_digest", "quant", "runtime", "effective_context"}},
		{ID: "residency", DependsOn: []string{"artifact_digest", "residency", "hardware"}},
	}

	a := makeRec("sha256:111", "ollama 0.14.0", 32768, true)
	b := makeRec("sha256:111", "ollama 0.14.0", 32768, true)
	same := RequalifyRecords(a, b, claims)
	for _, c := range same.Claims {
		if c.State != RequalifyValid {
			t.Fatalf("identical records should stay valid: %+v", c)
		}
	}

	upgraded := makeRec("sha256:111", "ollama 0.15.0", 32768, true)
	diff := RequalifyRecords(a, upgraded, claims)
	if diff.Claims[0].State != RequalifyStale || diff.Claims[1].State != RequalifyValid {
		t.Fatalf("expected quality stale and residency valid, got %+v", diff.Claims)
	}

	unverified := makeRec("sha256:111", "ollama 0.14.0", 32768, false)
	unres := RequalifyRecords(a, unverified, claims)
	if unres.Claims[0].State != RequalifyUnresolved {
		t.Fatalf("requested-only context must be unresolved: %+v", unres.Claims[0])
	}
}
