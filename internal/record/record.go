// Package record defines fitr's persisted measurement record and local store.
package record

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"

	"github.com/blisspixel/fitr/internal/capacity"
	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/ollama"
	"github.com/blisspixel/fitr/internal/score"
	"github.com/blisspixel/fitr/internal/stats"
)

// Record is the complete persisted result of one fitr measurement.
//
// RunID was added after the original result schema. It is optional on disk so
// legacy records remain valid. Store assigns a deterministic ID before saving,
// and loaders derive the same kind of ID in memory for legacy records.
type Record struct {
	SchemaVersion   int                `json:"schema_version"`
	RunID           string             `json:"run_id,omitempty"`
	Manifest        *RunManifest       `json:"manifest,omitempty"`
	Completion      *CompletionReceipt `json:"completion,omitempty"`
	Model           string             `json:"model"`
	StartedAt       string             `json:"started_at"`
	Level           string             `json:"level"`
	ExecutionPolicy string             `json:"execution_policy,omitempty"`
	TaskPlan        TaskPlan           `json:"task_plan,omitempty"`
	Experiment      *ExperimentBinding `json:"experiment,omitempty"`
	CapacityPlan    *capacity.Plan     `json:"capacity_plan,omitempty"`
	RuntimeBinding  *RuntimeBinding    `json:"runtime_binding,omitempty"`
	// SeedSet names the instance set the generated checks were drawn from.
	// Unique per run by default; pinned seed sets enable paired comparison.
	SeedSet     string                `json:"seedset,omitempty"`
	Repeats     int                   `json:"repeats"`
	NumCtx      int                   `json:"num_ctx,omitempty"`
	WallSeconds float64               `json:"wall_s"`
	Device      device.Fingerprint    `json:"device"`
	DeviceV2    *device.FingerprintV2 `json:"device_fingerprint_v2,omitempty"`
	DeviceKey   string                `json:"device_key"`
	Profile     string                `json:"profile"`
	ModelMeta   ollama.ModelInfo      `json:"model_meta"`

	Speed            []eval.SpeedResult              `json:"speed_repeats"`
	DecodeSum        stats.Summary                   `json:"decode_summary"`
	TTFTSum          stats.Summary                   `json:"ttft_summary"`
	PrefillSum       stats.Summary                   `json:"prefill_summary"`
	Memory           eval.MemoryResult               `json:"memory"`
	ProcessFootprint *device.ProcessFootprintReceipt `json:"process_footprint,omitempty"`
	Paging           []device.PagingDelta            `json:"paging,omitempty"`
	CodeWrite        []eval.ExecResult               `json:"code_write"`
	CodeFix          []eval.ExecResult               `json:"code_fix"`
	Checks           []eval.CheckOutcome             `json:"checks,omitempty"`
	Tools            []eval.ToolLoopResult           `json:"tools"`
	Withdrawal       *eval.ToolLoopResult            `json:"tool_withdrawal,omitempty"`
	Agentic          *eval.ToolLoopResult            `json:"agentic,omitempty"`
	Refusal          map[string]eval.RefusalVerdict  `json:"refusal,omitempty"`
	Refused          int                             `json:"refused_count"`
	Plumbing         *eval.PlumbingResult            `json:"plumbing,omitempty"`
	Rep              score.Repetition                `json:"repetition"`
	Density          score.Density                   `json:"density"`

	// Contamination lists models that refused to unload. A non-empty value
	// means every timing in this result is suspect.
	Contamination     []string                      `json:"contamination,omitempty"`
	EvidenceCounts    map[string]eval.OutcomeCounts `json:"evidence_counts,omitempty"`
	AdaptiveDecisions []eval.AdaptiveDecision       `json:"adaptive_decisions,omitempty"`
	// ContextQuality is an optional finite document-task phase. It is omitted
	// when no phase ran, so records written before it stay byte-identical.
	ContextQuality *ContextQuality `json:"context_quality,omitempty"`
	// ContextTokenAccount is an optional usable-input token receipt. It is
	// omitted when no receipt was attached, so records written before it
	// stay byte-identical. A byte-pack phase does not fill this field.
	ContextTokenAccount *ContextTokenAccount `json:"context_token_account,omitempty"`
	// ContextTokenConditions is the matched-condition receipt. It is omitted
	// when no receipt was attached, so records written before it stay
	// byte-identical. A v1 token account does not fill this field.
	ContextTokenConditions *ContextTokenConditions `json:"context_token_conditions,omitempty"`
	// PowerThermal is an optional read-only power/thermal receipt. It stays
	// omitted unless explicitly recorded, preserving signed payload bytes.
	PowerThermal *device.PowerThermalReceipt `json:"power_thermal,omitempty"`
	// ThinkingMode seals the requested and resolved reasoning mode for runs
	// whose backend sends an explicit thinking control (such as Ollama's
	// "think": false). Omitted on legacy runs to preserve signed payload bytes.
	ThinkingMode *ThinkingModeReceipt `json:"thinking_mode,omitempty"`
	// Sequential seals the opt-in schema-7 exact-rational betting e-process
	// schedule and completion payload. Omitted on fixed schema-6 runs so signed
	// payloads keep exact historical bytes.
	Sequential *SequentialEvidence `json:"sequential,omitempty"`

	Scorecard score.Scorecard `json:"scorecard"`

	completionPrivateKey  ed25519.PrivateKey
	storageIntegrityIssue string
	// servingLoopCount is staged until AttachManifest seals it. It is not part
	// of the record JSON. Nil means the run did not observe a loop count.
	servingLoopCount *int
	servingLoopMode  string
	servingLoopSet   bool
}

var validRunID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{7,127}$`)

// ValidRunID shares the signed-record identity contract with execution journals.
func ValidRunID(value string) bool { return validRunID.MatchString(value) }

const EvidenceSchemaVersion = 6

// ContextSize returns the measured request context. It understands the legacy
// device-key suffix used before num_ctx became a first-class result field.
func (r *Record) ContextSize() int {
	if r == nil {
		return eval.NumCtx
	}
	if r.NumCtx > 0 {
		return r.NumCtx
	}
	if n := eval.ParseKeyCtx(r.DeviceKey); n > 0 {
		return n
	}
	return eval.NumCtx
}

// ComparableDeviceKey returns the key a board or comparison may use. Current
// v2 runs require a verified effective context. Legacy records retain their
// historical key for display compatibility, subject to their separate
// evidence-integrity exclusion.
func (r *Record) ComparableDeviceKey() (string, error) {
	if r == nil {
		return "", errors.New("result is unavailable")
	}
	if r.DeviceV2 != nil {
		return r.comparableV2DeviceKey()
	}
	if r.SchemaVersion >= EvidenceSchemaVersion {
		return "", errors.New("current result is missing fingerprint v2")
	}
	if r.DeviceKey == "" {
		return "", errors.New("result has no device key")
	}
	return r.DeviceKey, nil
}

func (r *Record) comparableV2DeviceKey() (string, error) {
	key, err := r.DeviceV2.ComparabilityKey()
	if err != nil {
		return "", err
	}
	if r.RuntimeBinding != nil {
		profile, err := r.RuntimeBinding.comparisonKey()
		if err != nil {
			return "", err
		}
		key += ";runtime=" + profile
	}
	if thinkingKey := r.ThinkingMode.ComparisonKey(); thinkingKey != "" {
		key += ";thinking=" + thinkingKey
	}
	return key, nil
}

// StableRunID returns the stored ID when it is valid, otherwise it derives a
// deterministic ID from the record content. The content-derived fallback lets
// a canonical legacy file and an archived copy deduplicate without migration.
func (r *Record) StableRunID() string {
	if r == nil {
		return ""
	}
	if validRunID.MatchString(r.RunID) {
		return r.RunID
	}
	dup := *r
	dup.RunID = ""
	b, err := json.Marshal(dup)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:12])
}

// EnsureRunID assigns StableRunID to a record that does not already carry a
// valid ID. Store calls this before writing either representation.
func (r *Record) EnsureRunID() string {
	if r == nil {
		return ""
	}
	if !validRunID.MatchString(r.RunID) {
		r.RunID = r.StableRunID()
	}
	return r.RunID
}

// ValidateEvidenceContract enforces the current denominator and execution
// invariants before a completed result is stored or consumed.
func (r *Record) ValidateEvidenceContract() error {
	if r == nil {
		return errors.New("nil result")
	}
	if r.ContextTokenAccount != nil && r.SchemaVersion < EvidenceSchemaVersion {
		return errors.New("legacy result cannot carry a token account")
	}
	if r.ContextTokenConditions != nil && r.SchemaVersion < EvidenceSchemaVersion {
		return errors.New("legacy result cannot carry token conditions")
	}
	if r.ThinkingMode != nil && r.SchemaVersion < EvidenceSchemaVersion {
		return errors.New("legacy result cannot carry a thinking mode receipt")
	}
	if r.Sequential != nil && r.SchemaVersion != SequentialEvidenceSchemaVersion {
		return errors.New("sequential evidence is allowed only on schema 7 results")
	}
	if r.SchemaVersion < EvidenceSchemaVersion {
		return nil
	}
	if err := r.validateCurrentEvidenceHeader(); err != nil {
		return err
	}
	if err := r.validateCompletedEvidence(); err != nil {
		return err
	}
	if err := r.validateTerminationEvidence(); err != nil {
		return err
	}
	if err := r.validateEvidenceCountCompleteness(); err != nil {
		return err
	}
	return r.validateExecutableEvidenceIsolation()
}

func (r *Record) validateCurrentEvidenceHeader() error {
	if r.SchemaVersion != EvidenceSchemaVersion && r.SchemaVersion != SequentialEvidenceSchemaVersion {
		return fmt.Errorf("unsupported result schema %d", r.SchemaVersion)
	}
	if r.Manifest == nil {
		return fmt.Errorf("schema %d result has no sealed run manifest", r.SchemaVersion)
	}
	wantManifest := RunManifestSchema
	if r.IsSequentialEvidence() {
		wantManifest = SequentialRunManifestSchema
	}
	if r.Manifest.Schema != wantManifest {
		return fmt.Errorf("schema %d result has no reproducibility manifest", r.SchemaVersion)
	}
	if err := r.ValidateManifest(); err != nil {
		return err
	}
	if err := r.TaskPlan.Validate(); err != nil {
		return fmt.Errorf("task plan: %w", err)
	}
	if r.TaskPlan.AdaptiveChecks || len(r.AdaptiveDecisions) != 0 {
		return errors.New("current evidence requires a fixed generated-check plan")
	}
	if r.IsSequentialEvidence() {
		if r.TaskPlan.SequentialMaxRounds < 1 || !sha256Digest.MatchString(r.TaskPlan.SequentialScheduleSHA256) {
			return errors.New("schema 7 result requires a sealed sequential schedule")
		}
		if r.TaskPlan.CheckPlanSHA256 != "" {
			return errors.New("schema 7 sequential result cannot carry a fixed check-plan digest")
		}
	} else if r.TaskPlan.SequentialMaxRounds != 0 || r.TaskPlan.SequentialScheduleSHA256 != "" {
		return errors.New("schema 6 fixed result cannot carry a sequential schedule")
	}
	if r.TaskPlan.Memory && r.Memory.RequestedCtx <= 0 {
		return errors.New("planned memory probe has no requested context")
	}
	if !r.TaskPlan.Memory && r.Memory != (eval.MemoryResult{}) {
		return errors.New("unplanned memory probe contains evidence")
	}
	if !r.TaskPlan.Memory && r.CapacityPlan != nil {
		return errors.New("unplanned memory probe contains a capacity plan")
	}
	if r.CapacityPlan != nil {
		if err := r.CapacityPlan.Validate(); err != nil {
			return fmt.Errorf("capacity plan: %w", err)
		}
		if r.CapacityPlan.Prediction.RequestedContext != r.Memory.RequestedCtx {
			return errors.New("capacity prediction context differs from the memory probe")
		}
	}
	if err := r.Memory.ValidateReceipt(); err != nil {
		return fmt.Errorf("memory receipt: %w", err)
	}
	return nil
}

func (r *Record) validateTerminationEvidence() error {
	for i, result := range r.Tools {
		if err := result.ValidateTerminationEvidence(); err != nil {
			return fmt.Errorf("tool result %d: %w", i, err)
		}
	}
	for _, result := range []struct {
		name  string
		value *eval.ToolLoopResult
	}{{"withdrawal", r.Withdrawal}, {"agentic", r.Agentic}} {
		if result.value != nil {
			if err := result.value.ValidateTerminationEvidence(); err != nil {
				return fmt.Errorf("%s result: %w", result.name, err)
			}
		}
	}
	return nil
}

func (r *Record) validateEvidenceCountCompleteness() error {
	checksExpected := r.TaskPlan.CheckTrialsLimit
	if r.IsSequentialEvidence() {
		checksExpected = r.sequentialExpectedChecks()
	}
	expected := []struct {
		phase string
		count int
	}{
		{phase: "coding", count: r.TaskPlan.CodeTrials},
		{phase: "checks", count: checksExpected},
		{phase: "tools", count: r.TaskPlan.ToolTrials},
		{phase: "refusal", count: r.TaskPlan.RefusalTrials},
		{phase: "plumbing", count: boolCount(r.TaskPlan.Plumbing)},
		{phase: "withdrawal", count: boolCount(r.TaskPlan.Withdrawal)},
		{phase: "agentic", count: r.TaskPlan.AgenticTrials},
	}
	for _, requirement := range expected {
		phase, want := requirement.phase, requirement.count
		counts, ok := r.EvidenceCounts[phase]
		if !ok {
			return fmt.Errorf("missing %s evidence counts", phase)
		}
		if counts.Expected != want {
			return fmt.Errorf("%s evidence expected %d, manifest planned %d", phase, counts.Expected, want)
		}
		if !counts.Complete() {
			return fmt.Errorf("%s evidence counts are incomplete", phase)
		}
		if counts.Errors != 0 && (!r.IsSequentialEvidence() || phase != "checks") {
			return fmt.Errorf("%s contains %d infrastructure error outcome(s)", phase, counts.Errors)
		}
	}
	return nil
}

func (r *Record) validateExecutableEvidenceIsolation() error {
	for _, phase := range []string{"coding", "tools", "agentic"} {
		counts := r.EvidenceCounts[phase]
		if counts.Scorable == 0 || r.isolatedPhaseScoreAllowed(phase) {
			continue
		}
		// A policy name is not isolation. Disabled, unsafe, and an isolated
		// pass or fail with no validating verifier receipt all stop here.
		return fmt.Errorf("%s executable observations cannot be scoreable before isolation", phase)
	}
	return nil
}

// EvidenceIntegrityIssue returns a presentation-safe reason a result cannot
// participate in ranking claims. Legacy records remain readable but unverified.
func (r *Record) EvidenceIntegrityIssue() string {
	if r == nil {
		return "result is unavailable"
	}
	if r.SchemaVersion < EvidenceSchemaVersion {
		return fmt.Sprintf("legacy schema %d uses an earlier evidence contract and is display-only", r.SchemaVersion)
	}
	if err := r.ValidateEvidenceContract(); err != nil {
		return "invalid evidence contract: " + err.Error()
	}
	if r.storageIntegrityIssue != "" {
		return r.storageIntegrityIssue
	}
	if issue := r.Manifest.Model.RankingIssue(); issue != "" {
		return issue
	}
	return ""
}

func boolCount(value bool) int {
	if value {
		return 1
	}
	return 0
}
