package decision

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/blisspixel/fitr/internal/record"
	"github.com/blisspixel/fitr/internal/strictjson"
)

// RequalificationClaimsSchema is the operator claims document accepted when
// comparing two sealed run records directly via fitr discover requalify.
const RequalificationClaimsSchema = "fitr.requalification-claims.v1"

const maxRequalificationClaimsBytes = 256 << 10

type requalificationClaimsDocument struct {
	Schema string                 `json:"schema"`
	Claims []requalificationClaim `json:"claims"`
}

// LoadRequalificationClaims parses a strict operator claims list for
// sealed-record-pair requalification. Unknown fields, duplicate keys, empty
// claim lists, repeated claim ids, and unknown dependency names are refused.
func LoadRequalificationClaims(data []byte) ([]RequalificationClaimInput, error) {
	if len(data) == 0 || len(data) > maxRequalificationClaimsBytes {
		return nil, errors.New("requalification claims input is empty or exceeds size bound")
	}
	if err := strictjson.Validate(data); err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var doc requalificationClaimsDocument
	if err := decoder.Decode(&doc); err != nil {
		return nil, err
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, errors.New("requalification claims input has trailing JSON")
		}
		return nil, err
	}
	if doc.Schema != RequalificationClaimsSchema {
		return nil, errors.New("requalification claims schema is not " + RequalificationClaimsSchema)
	}
	if len(doc.Claims) == 0 {
		return nil, errors.New("requalification claims input names no claims")
	}
	return requalificationClaims(doc.Claims)
}

// ParseRequalificationClaimFlag parses one CLI claim flag in the form
// "id:field1,field2" (or "id:" for explicitly unknown dependency coverage).
func ParseRequalificationClaimFlag(raw string) (RequalificationClaimInput, error) {
	id, depList, ok := strings.Cut(raw, ":")
	if !ok {
		return RequalificationClaimInput{}, fmt.Errorf("invalid --claim %q: use id:field1,field2", raw)
	}
	if !plainRequalifyID(id) {
		return RequalificationClaimInput{}, errors.New("a requalification claim id is empty or not plain text")
	}
	var deps []string
	if depList != "" {
		parts := strings.Split(depList, ",")
		for _, part := range parts {
			if part == "" {
				return RequalificationClaimInput{}, fmt.Errorf("requalification claim %s has an empty dependency", id)
			}
			deps = append(deps, part)
		}
	}
	validated, err := requalificationDependencies(deps)
	if err != nil {
		return RequalificationClaimInput{}, err
	}
	return RequalificationClaimInput{ID: id, DependsOn: validated}, nil
}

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
