package decision

import (
	"strconv"
	"strings"

	"github.com/blisspixel/fitr/internal/record"
)

// InstallationIdentityFromRecord maps the 12 observed identity fields of a
// sealed fitr record into InstallationIdentity for requalification (#2).
// Absent or unverified fields stay FactUnknown (never fabricated or guessed).
func InstallationIdentityFromRecord(rec *record.Record) InstallationIdentity {
	if rec == nil {
		return InstallationIdentity{}
	}
	id := InstallationIdentity{ModelName: rec.Model}
	fillManifestIdentity(&id, rec.Manifest)
	if q := strings.TrimSpace(rec.ModelMeta.Details.QuantizationLevel); q != "" {
		id.Quant = observedFact(q)
	}
	if strings.TrimSpace(rec.Device.OS) != "" {
		id.OS = observedFact(rec.Device.OS)
	}
	if strings.TrimSpace(rec.Device.GPUDriver) != "" {
		id.Driver = observedFact(rec.Device.GPUDriver)
	}
	if hw := strings.TrimSpace(rec.Device.GPU); hw != "" {
		id.Hardware = observedFact(hw)
	} else if cpu := strings.TrimSpace(rec.Device.CPU); cpu != "" {
		id.Hardware = observedFact(cpu)
	}
	if rec.Memory.EffectiveCtx != nil && *rec.Memory.EffectiveCtx > 0 {
		id.EffectiveContext = observedFact(strconv.Itoa(*rec.Memory.EffectiveCtx))
	} else if rec.NumCtx > 0 {
		id.EffectiveContext = IdentityFact{State: FactRequested, Value: strconv.Itoa(rec.NumCtx)}
	}
	if rec.Device.Config != nil {
		if np := strings.TrimSpace(rec.Device.Config["OLLAMA_NUM_PARALLEL"]); np != "" {
			id.Concurrency = observedFact(np)
		} else if np := strings.TrimSpace(rec.Device.Config["LLAMA_ARG_N_PARALLEL"]); np != "" {
			id.Concurrency = observedFact(np)
		}
	}
	if rec.Memory.UnavailableReason == "" && rec.Memory.ResidentBytes > 0 {
		id.Residency = observedFact(strconv.FormatInt(rec.Memory.ResidentBytes, 10))
	}
	return id
}

func fillManifestIdentity(id *InstallationIdentity, manifest *record.RunManifest) {
	if manifest == nil {
		return
	}
	m := manifest.Model
	if m.ContentAddressed && strings.TrimSpace(m.Value) != "" {
		id.ArtifactDigest = observedFact(m.Value)
	}
	if strings.TrimSpace(m.Runtime) != "" {
		id.Runtime = observedFact(m.Runtime)
	}
	if strings.TrimSpace(m.Backend) != "" {
		id.ComputeBackend = observedFact(m.Backend)
	}
	if manifest.Provenance != nil && strings.TrimSpace(manifest.Provenance.FitrVersion) != "" {
		id.Harness = observedFact("fitr " + strings.TrimSpace(manifest.Provenance.FitrVersion))
	} else if ep := strings.TrimSpace(manifest.ExecutionPolicy); ep != "" {
		id.Harness = observedFact(ep)
	}
}

func observedFact(v string) IdentityFact {
	return IdentityFact{State: FactObserved, Value: v}
}

// RequalifyRecords derives a requalification report directly from a prior and
// current sealed record pair without touching the host or mutating either file.
func RequalifyRecords(prior, current *record.Record, claims []RequalificationClaimInput) RequalificationReport {
	return Requalify(InstallationIdentityFromRecord(prior), InstallationIdentityFromRecord(current), claims)
}
