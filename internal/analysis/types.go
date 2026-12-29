// Package analysis derives renderer-neutral facts from a sealed fitr result.
//
// Reports are presentation projections. They are rebuilt from the persisted
// record and must never be written back into that record as evidence.
package analysis

import (
	"fmt"
	"strconv"

	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/stats"
)

const (
	ReportSchema = "fitr.analysis.run.v1"
	PolicySchema = "fitr.analysis.policy.direct-evidence.v1"
)

type SourceKind string

const SourceSealedResult SourceKind = "sealed_result"

// Source identifies the evidence contract from which a report was derived.
// A Report exists only after the source record passed its own validation.
type Source struct {
	Kind             SourceKind `json:"kind"`
	RecordSchema     int        `json:"record_schema"`
	ManifestSchema   string     `json:"manifest_schema"`
	CompletionSchema string     `json:"completion_schema"`
	EvidenceSHA256   string     `json:"evidence_sha256"`
	Validated        bool       `json:"validated"`
}

type Unit string

const (
	UnitTokensPerSecond Unit = "tokens_per_second"
	UnitSeconds         Unit = "seconds"
	UnitBytes           Unit = "bytes"
	UnitTokens          Unit = "tokens"
	UnitFraction        Unit = "fraction"
)

type Acquisition string

const (
	AcquisitionUnavailable       Acquisition = "unavailable"
	AcquisitionRuntimeReported   Acquisition = "runtime_reported"
	AcquisitionClientDerived     Acquisition = "client_derived"
	AcquisitionMixed             Acquisition = "mixed"
	AcquisitionClientWallClock   Acquisition = "client_wall_clock"
	AcquisitionRuntimeAllocation Acquisition = "runtime_allocation"
	AcquisitionProcessFootprint  Acquisition = "process_footprint"
)

type ObservationStatus string

const (
	StatusAvailable       ObservationStatus = "available"
	StatusDescriptiveOnly ObservationStatus = "descriptive_only"
	StatusUnavailable     ObservationStatus = "unavailable"
)

type SupportClaim string

const (
	ClaimObservedDecode               SupportClaim = "observed_decode_throughput"
	ClaimObservedPrefill              SupportClaim = "observed_prefill_throughput"
	ClaimUncachedPrefill              SupportClaim = "uncached_prefill_throughput"
	ClaimObservedRequestTTFT          SupportClaim = "observed_request_ttft"
	ClaimObservedLoadedTTFT           SupportClaim = "observed_loaded_ttft"
	ClaimLoadedUncachedTTFT           SupportClaim = "loaded_uncached_ttft"
	ClaimObservedRuntimeUnloadedTTFT  SupportClaim = "observed_runtime_unloaded_ttft"
	ClaimObservedRuntimeLoadTime      SupportClaim = "observed_runtime_load_time"
	ClaimObservedLoadedCacheHitTTFT   SupportClaim = "observed_loaded_cache_hit_ttft"
	ClaimExactContextResidentBytes    SupportClaim = "exact_context_resident_bytes"
	ClaimExactContextAcceleratorBytes SupportClaim = "exact_context_accelerator_bytes"
	ClaimExactContextPlacement        SupportClaim = "exact_context_allocation_placement"
	ClaimStablePerformance            SupportClaim = "stable_performance"
	// ClaimSeparableBehavior is the claim that a behavioral rate is narrow
	// enough to compare. A need measured once has a rate consistent with
	// almost any true rate, which is a different thing from a need that was
	// measured repeatedly and held.
	ClaimSeparableBehavior           SupportClaim = "separable_behavior_rate"
	ClaimSealedCapacityPolicy        SupportClaim = "sealed_capacity_policy"
	ClaimProjectedCapacityComponents SupportClaim = "projected_capacity_components"
	ClaimSafeBudgetFit               SupportClaim = "safe_budget_fit"
	ClaimSafeBudgetExceeded          SupportClaim = "safe_budget_exceeded"
	ClaimCapacityHeadroom            SupportClaim = "capacity_headroom"
	ClaimFit                         SupportClaim = "fit"
)

// PerformanceObservation is a point estimate and its observed sample shape.
// Estimate is a pointer so an absent observation differs from an observed
// zero. SD is absent for a single observation; it is never presented as zero
// precision merely because only one sample exists.
type PerformanceObservation struct {
	Estimate       *float64           `json:"estimate"`
	Unit           Unit               `json:"unit"`
	Status         ObservationStatus  `json:"status"`
	Acquisition    Acquisition        `json:"acquisition"`
	SampleCount    int                `json:"sample_count"`
	SD             *float64           `json:"sd,omitempty"`
	Min            *float64           `json:"min,omitempty"`
	Max            *float64           `json:"max,omitempty"`
	Samples        []float64          `json:"samples,omitempty"`
	Supports       []SupportClaim     `json:"supports,omitempty"`
	FirstRunSlow   bool               `json:"first_run_slow,omitempty"`
	FirstRunRatio  float64            `json:"first_run_ratio,omitempty"`
	MonotonicTrend *stats.TrendResult `json:"monotonic_trend,omitempty"`
}

type Performance struct {
	Speculation                string                 `json:"speculation,omitempty"`
	DecodeTPS                  PerformanceObservation `json:"decode_tps"`
	PrefillTPS                 PerformanceObservation `json:"prefill_tps"`
	TTFTSeconds                PerformanceObservation `json:"ttft_seconds"`
	RuntimeUnloadedTTFTSeconds PerformanceObservation `json:"runtime_unloaded_ttft_seconds"`
	RuntimeLoadSeconds         PerformanceObservation `json:"runtime_load_seconds"`
	LoadedCacheHitTTFTSeconds  PerformanceObservation `json:"loaded_cache_hit_ttft_seconds"`
}

type Context struct {
	Requested       int    `json:"requested"`
	Effective       *int   `json:"effective,omitempty"`
	State           string `json:"state"`
	EffectiveSource string `json:"effective_source,omitempty"`
}

// ResidentObservation exists only for an observed allocation whose effective
// context exactly equals the requested memory-probe context. Estimate is exact
// bytes from the receipt, not a rounded GiB value or a capacity projection.
type ResidentObservation struct {
	Estimate         *int64            `json:"estimate"`
	Unit             Unit              `json:"unit"`
	Status           ObservationStatus `json:"status"`
	Acquisition      Acquisition       `json:"acquisition"`
	RequestedContext int               `json:"requested_context"`
	EffectiveContext *int              `json:"effective_context"`
	Supports         []SupportClaim    `json:"supports"`
}

type PlacementKind string

const (
	PlacementAcceleratorSharePartial PlacementKind = "accelerator_share_partial"
	PlacementAcceleratorShareFull    PlacementKind = "accelerator_share_full"
)

const AllocationAttributionBoundary = "Runtime allocation attribution only; not proof of exclusive physical pools, layer placement, or host traffic."

// PlacementObservation describes one exact-context runtime allocation point.
// AcceleratorBytes is runtime classified. NonAcceleratorBytes is only the
// arithmetic remainder of resident minus accelerator bytes. On unified-memory
// systems neither value identifies an exclusive physical memory pool, layer
// placement, or host traffic.
type PlacementObservation struct {
	AcceleratorBytes     int64             `json:"accelerator_bytes"`
	NonAcceleratorBytes  int64             `json:"non_accelerator_bytes"`
	AcceleratorPercent   float64           `json:"accelerator_percent"`
	Kind                 PlacementKind     `json:"kind"`
	Status               ObservationStatus `json:"status"`
	Acquisition          Acquisition       `json:"acquisition"`
	RemainderAcquisition Acquisition       `json:"remainder_acquisition"`
	RequestedContext     int               `json:"requested_context"`
	EffectiveContext     *int              `json:"effective_context"`
	Supports             []SupportClaim    `json:"supports,omitempty"`
	Boundary             string            `json:"boundary"`
}

type Capacity struct {
	Paging          []device.PhasePagingObservation `json:"paging,omitempty"`
	PressureFailure bool                            `json:"pressure_failure,omitempty"`
	Resident        *ResidentObservation            `json:"resident,omitempty"`
	Placement       *PlacementObservation           `json:"placement,omitempty"`
	Policy          *CapacityPolicyObservation      `json:"policy,omitempty"`
	Prediction      *CapacityPredictionObservation  `json:"prediction,omitempty"`
	Budget          *CapacityBudgetObservation      `json:"budget,omitempty"`
	Paged           bool                            `json:"paged,omitempty"`
	PagingReason    string                          `json:"paging_reason,omitempty"`
}

type CapacityPolicyObservation struct {
	ResourceDomain         string            `json:"resource_domain"`
	AddressableBytes       *int64            `json:"addressable_bytes,omitempty"`
	AddressableSource      string            `json:"addressable_source,omitempty"`
	CurrentAvailableBytes  *int64            `json:"current_available_bytes,omitempty"`
	CurrentAvailableSource string            `json:"current_available_source,omitempty"`
	CurrentAvailableAt     string            `json:"current_available_at,omitempty"`
	ContainerHeadroomBytes *int64            `json:"container_headroom_bytes,omitempty"`
	ContainerSource        string            `json:"container_source,omitempty"`
	OperatorReserveBytes   *int64            `json:"operator_reserve_bytes,omitempty"`
	UsableBudgetBytes      *int64            `json:"usable_budget_bytes,omitempty"`
	Formula                string            `json:"formula,omitempty"`
	SwapPolicy             string            `json:"swap_policy"`
	Status                 ObservationStatus `json:"status"`
	Supports               []SupportClaim    `json:"supports,omitempty"`
}

type CapacityPredictionObservation struct {
	CreatedAt           string            `json:"created_at"`
	RequestedContext    int               `json:"requested_context"`
	Architecture        string            `json:"architecture,omitempty"`
	KVDataType          string            `json:"kv_data_type,omitempty"`
	ArtifactBytes       *int64            `json:"artifact_bytes,omitempty"`
	KVBytes             *int64            `json:"kv_bytes,omitempty"`
	KnownComponentBytes *int64            `json:"known_component_bytes,omitempty"`
	PlacementAssumption string            `json:"placement_assumption"`
	Missing             []string          `json:"missing,omitempty"`
	Excluded            []string          `json:"excluded"`
	Status              ObservationStatus `json:"status"`
	Supports            []SupportClaim    `json:"supports,omitempty"`
}

type CapacityBudgetState string

const (
	CapacityBudgetFit        CapacityBudgetState = "observed_fit"
	CapacityBudgetExceeded   CapacityBudgetState = "observed_exceeded"
	CapacityBudgetUnresolved CapacityBudgetState = "unresolved"
)

type CapacityBudgetObservation struct {
	State         CapacityBudgetState `json:"state"`
	BudgetBytes   int64               `json:"budget_bytes"`
	ObservedBytes *int64              `json:"observed_bytes,omitempty"`
	HeadroomBytes *int64              `json:"headroom_bytes,omitempty"`
	Status        ObservationStatus   `json:"status"`
	Acquisition   Acquisition         `json:"acquisition"`
	Supports      []SupportClaim      `json:"supports,omitempty"`
}

type GapCode string

const (
	GapDecodeUnavailable              GapCode = "performance.decode_unavailable"
	GapPrefillUnavailable             GapCode = "performance.prefill_unavailable"
	GapTTFTUnavailable                GapCode = "performance.ttft_unavailable"
	GapPrefillCacheUnknown            GapCode = "performance.prefill_cache_unknown"
	GapPrefillCacheHit                GapCode = "performance.prefill_cache_hit"
	GapTTFTCacheUnknown               GapCode = "performance.ttft_cache_unknown"
	GapTTFTCacheHit                   GapCode = "performance.ttft_cache_hit"
	GapTTFTResidencyUnknown           GapCode = "performance.ttft_residency_unknown"
	GapTTFTNotResident                GapCode = "performance.ttft_not_resident"
	GapRuntimeUnloadedTTFTUnavailable GapCode = "performance.runtime_unloaded_ttft_unavailable"
	GapRuntimeLoadUnavailable         GapCode = "performance.runtime_load_unavailable"
	GapLoadedCacheHitTTFTUnavailable  GapCode = "performance.loaded_cache_hit_ttft_unavailable"
	GapPerformanceSampleCountLow      GapCode = "performance.sample_count_low"
	GapCheckRepeatsLow                GapCode = "behavior.check_repeats_low"
	GapResidentNotPlanned             GapCode = "capacity.resident_not_planned"
	GapResidentUnavailable            GapCode = "capacity.resident_unavailable"
	GapResidentContextUnverified      GapCode = "capacity.resident_context_unverified"
	GapResidentContextAdjusted        GapCode = "capacity.resident_context_adjusted"
	GapPlacementUnavailable           GapCode = "capacity.placement_unavailable"
	GapCapacityPolicyUnsealed         GapCode = "capacity.policy_unsealed"
	GapCapacityBudgetUnavailable      GapCode = "capacity.safe_budget_unavailable"
	GapModelIdentityUnbound           GapCode = "artifact.identity_unbound"
	GapStorageUnreconciled            GapCode = "artifact.storage_unreconciled"
)

type EvidenceGap struct {
	Code              GapCode        `json:"code"`
	Section           string         `json:"section"`
	Message           string         `json:"message"`
	UnsupportedClaims []SupportClaim `json:"unsupported_claims,omitempty"`
}

// GapLabel provides one renderer-neutral human label while Code remains the
// stable machine-readable identifier.
func GapLabel(code GapCode) string {
	switch code {
	case GapDecodeUnavailable:
		return "decode throughput"
	case GapPrefillUnavailable:
		return "prefill throughput"
	case GapTTFTUnavailable:
		return "loaded TTFT"
	case GapPrefillCacheUnknown, GapPrefillCacheHit:
		return "prefill cache state"
	case GapTTFTCacheUnknown, GapTTFTCacheHit:
		return "gated TTFT cache state"
	case GapTTFTResidencyUnknown, GapTTFTNotResident:
		return "TTFT residency state"
	case GapRuntimeUnloadedTTFTUnavailable:
		return "runtime-unloaded TTFT"
	case GapRuntimeLoadUnavailable:
		return "runtime load"
	case GapLoadedCacheHitTTFTUnavailable:
		return "loaded cache-hit TTFT"
	case GapPerformanceSampleCountLow:
		return "repeat strength"
	case GapCheckRepeatsLow:
		return "behavior repeat strength"
	case GapResidentNotPlanned, GapResidentUnavailable, GapResidentContextUnverified, GapResidentContextAdjusted:
		return "resident allocation"
	case GapPlacementUnavailable:
		return "allocation attribution"
	case GapCapacityPolicyUnsealed:
		return "usable capacity"
	case GapCapacityBudgetUnavailable:
		return "safe capacity budget"
	case GapModelIdentityUnbound:
		return "artifact identity"
	case GapStorageUnreconciled:
		return "evidence storage"
	default:
		return string(code)
	}
}

// Supports reports whether an observation can establish a claim.
func Supports(observation PerformanceObservation, claim SupportClaim) bool {
	for _, supported := range observation.Supports {
		if supported == claim {
			return true
		}
	}
	return false
}

// TTFTLabel names the request state actually established by evidence.
func TTFTLabel(observation PerformanceObservation) string {
	if Supports(observation, ClaimObservedLoadedTTFT) {
		return "loaded TTFT"
	}
	return "request TTFT"
}

// AcquisitionLabel is stable human wording for an observation source.
// PayloadBytesLabel keeps a declared tier size exact. Payload tiers are
// declared in bytes and sealed in bytes, so rounding one to KiB would print a
// size the policy does not carry.
func PayloadBytesLabel(size int) string { return strconv.Itoa(size) + "B" }

// ContextTierDetail is one tier's cell counts. Counts stay counts: the phase
// is a finite task set at one operating window, so a percentage would suggest
// a rate the evidence does not carry.
func ContextTierDetail(tier ContextTaskTier) string {
	detail := fmt.Sprintf("%d/%d cells", tier.Pass, tier.Planned)
	if tier.Unavailable > 0 {
		detail += fmt.Sprintf(", %d unavailable", tier.Unavailable)
	}
	return detail
}

// ContextTaskPrefixNote is the sentence the observations support about the
// verified prefix, and whether that sentence explains an absence rather than
// reporting a result. Every surface takes the wording from here so the
// terminal, the export and the monitor cannot describe one phase differently,
// and so none of them derives the claim itself.
func ContextTaskPrefixNote(tasks *ContextTasks) (note string, suppressed bool) {
	if tasks == nil {
		return "", false
	}
	if tasks.VerifiedPrefixBytes != nil {
		note = "verified prefix " + PayloadBytesLabel(*tasks.VerifiedPrefixBytes)
		if tasks.AtLeastLargestTested {
			note += "; the largest declared tier passed, so larger payloads are untested"
		}
		return note, false
	}
	if tasks.Unavailable > 0 {
		return "no verified prefix: a cell was unavailable, so the prefix is suppressed for the whole phase", true
	}
	return "no verified prefix: the smallest declared tier did not pass", true
}

func AcquisitionLabel(acquisition Acquisition) string {
	switch acquisition {
	case AcquisitionRuntimeReported:
		return "runtime reported"
	case AcquisitionClientDerived:
		return "client derived"
	case AcquisitionMixed:
		return "mixed runtime and client"
	case AcquisitionClientWallClock:
		return "client wall clock"
	case AcquisitionRuntimeAllocation:
		return "runtime allocation"
	default:
		return "unavailable"
	}
}

// ObservationQualifier keeps evidence status and acquisition visible in all
// renderers instead of allowing descriptive-only values to resemble claims.
func ObservationQualifier(status ObservationStatus, acquisition Acquisition) string {
	source := AcquisitionLabel(acquisition)
	if status == StatusDescriptiveOnly {
		return "descriptive only; " + source
	}
	return source
}

type DiagnosisCode string

const (
	DiagnosisContextAdjusted      DiagnosisCode = "context.adjusted"
	DiagnosisContaminated         DiagnosisCode = "run.resident_contamination"
	DiagnosisPartialPlacement     DiagnosisCode = "placement.partial_accelerator_allocation"
	DiagnosisTTFTNotResident      DiagnosisCode = "performance.ttft_not_resident"
	DiagnosisPrefillCacheHit      DiagnosisCode = "performance.prefill_cache_hit"
	DiagnosisTTFTCacheHit         DiagnosisCode = "performance.ttft_cache_hit"
	DiagnosisFirstDecodeSlow      DiagnosisCode = "performance.first_decode_sample_slow"
	DiagnosisDecodeMonotonicDecay DiagnosisCode = "performance.decode_monotonic_decay"
	DiagnosisPrefillSlowerPhase   DiagnosisCode = "performance.prefill_slower_than_decode"
	DiagnosisToolCallInContent    DiagnosisCode = "behavior.tool_call_in_content"
)

type DiagnosisSupport string

const (
	DiagnosisDirect                DiagnosisSupport = "direct"
	DiagnosisInterventionSupported DiagnosisSupport = "intervention_supported"
	DiagnosisSuggestive            DiagnosisSupport = "suggestive"
	DiagnosisContradicted          DiagnosisSupport = "contradicted"
	DiagnosisBlocked               DiagnosisSupport = "blocked"
)

// Diagnosis currently contains only direct receipt-backed patterns. The
// support vocabulary is explicit now so later hypotheses cannot masquerade as
// direct facts or acquire an arbitrary numeric confidence score.
type Diagnosis struct {
	Code           DiagnosisCode    `json:"code"`
	Support        DiagnosisSupport `json:"support"`
	Statement      string           `json:"statement"`
	Evidence       []string         `json:"evidence"`
	Contradictions []string         `json:"contradictions,omitempty"`
	Missing        []string         `json:"missing,omitempty"`
	NextExperiment *Action          `json:"next_experiment,omitempty"`
}

func DiagnosisLabel(code DiagnosisCode) string {
	switch code {
	case DiagnosisContextAdjusted:
		return "effective context"
	case DiagnosisContaminated:
		return "run contamination"
	case DiagnosisPartialPlacement:
		return "allocation attribution"
	case DiagnosisTTFTNotResident:
		return "TTFT residency"
	case DiagnosisPrefillCacheHit:
		return "prefill cache state"
	case DiagnosisTTFTCacheHit:
		return "TTFT cache state"
	case DiagnosisFirstDecodeSlow:
		return "decode stability"
	case DiagnosisDecodeMonotonicDecay:
		return "decode thermal drift"
	case DiagnosisPrefillSlowerPhase:
		return "phase order"
	case DiagnosisToolCallInContent:
		return "tool channel"
	default:
		return string(code)
	}
}

type ActionCode string

const (
	ActionRerunUncontaminated  ActionCode = "rerun_without_contamination"
	ActionDiagnoseTools        ActionCode = "diagnose_tool_plumbing"
	ActionIncreaseRepeats      ActionCode = "increase_repeats"
	ActionRepeatMeasurement    ActionCode = "repeat_measurement"
	ActionRunContextExperiment ActionCode = "run_context_experiment"
	ActionCompleteBattery      ActionCode = "complete_standard_battery"
	ActionOpenBoard            ActionCode = "open_comparison_board"
)

const CurrentModelPlaceholder = "<current-model>"

// Action is an argv template, not a shell command. It never carries the model
// name, a local path, a hostname, or an endpoint from the source record.
type Action struct {
	Code   ActionCode `json:"code"`
	Argv   []string   `json:"argv"`
	Reason string     `json:"reason"`
}

// ArtifactIdentity is the sealed file the analysis is about. Quant is a recipe
// label, not identity; Digest is the runtime-bound content address when one
// exists. Callers must not join two artifacts on the quant string.
type ArtifactIdentity struct {
	Digest        string `json:"digest,omitempty"`
	Quant         string `json:"quant,omitempty"`
	Family        string `json:"family,omitempty"`
	ParameterSize string `json:"parameter_size,omitempty"`
	SizeBytes     int64  `json:"size_bytes,omitempty"`
}

// ContextTaskTier is one declared payload size and how its cells resolved.
// Counts are cell counts within this tier, never a rate or an interval.
type ContextTaskTier struct {
	PayloadUTF8Bytes int    `json:"payload_utf8_bytes"`
	Outcome          string `json:"outcome"`
	Planned          int    `json:"planned"`
	Pass             int    `json:"pass"`
	Fail             int    `json:"fail"`
	Unavailable      int    `json:"unavailable"`
}

// ContextTasks projects one finite document-task phase.
//
// Every field is copied from the report the record re-derived from its own
// observations; nothing here is recomputed, and a renderer must not turn these
// counts into a rate. VerifiedPrefixBytes is the largest declared tier
// whose required cells and every lower tier passed, and it is absent whenever
// any cell was unavailable. The phase is a finite task-set result at one
// operating window, not a context capacity or a statistical interval.
type ContextTasks struct {
	Status               ObservationStatus `json:"status"`
	OperatingWindow      int               `json:"operating_window_tokens"`
	OutputReserve        int               `json:"output_reserve_tokens"`
	PlanSHA256           string            `json:"plan_sha256"`
	Outcome              string            `json:"outcome"`
	Complete             bool              `json:"complete"`
	Tiers                []ContextTaskTier `json:"tiers"`
	Planned              int               `json:"planned"`
	Pass                 int               `json:"pass"`
	Fail                 int               `json:"fail"`
	Unavailable          int               `json:"unavailable"`
	VerifiedPrefixBytes  *int              `json:"verified_prefix_utf8_bytes,omitempty"`
	AtLeastLargestTested bool              `json:"at_least_largest_tested"`
}

type ReasoningSummary struct {
	RequestedMode             string   `json:"requested_mode,omitempty"`
	ModeStatus                string   `json:"mode_status,omitempty"`
	ResolvedMode              string   `json:"resolved_mode,omitempty"`
	CannotDisable             bool     `json:"cannot_disable,omitempty"`
	AdvertisedValues          []string `json:"advertised_values,omitempty"`
	AdvertisedDefault         string   `json:"advertised_default,omitempty"`
	ChecksWithReasoningTokens int      `json:"checks_with_reasoning_tokens"`
	ChecksWithThinkingChars   int      `json:"checks_with_thinking_chars"`
	BudgetStarvationCount     int      `json:"budget_starvation_count"`
	UnclosedTraceCount        int      `json:"unclosed_trace_count"`
	ThinkingLoopCount         int      `json:"thinking_loop_count"`
}

// PowerThermalSummary projects read-only adapter or system power/thermal
// telemetry and Joules per verified task without ranking devices or SKUs.
type PowerThermalSummary struct {
	Schema                  string   `json:"schema"`
	Scope                   string   `json:"scope,omitempty"`
	Source                  string   `json:"source,omitempty"`
	Status                  string   `json:"status"`
	DurationSeconds         float64  `json:"duration_seconds"`
	SampleCount             int      `json:"sample_count"`
	MeanPowerWatts          *float64 `json:"mean_power_watts,omitempty"`
	PeakPowerWatts          *float64 `json:"peak_power_watts,omitempty"`
	PeakTempC               *float64 `json:"peak_temp_c,omitempty"`
	DeltaTempC              *float64 `json:"delta_temp_c,omitempty"`
	ThermalThrottleObserved bool     `json:"thermal_throttle_observed,omitempty"`
	PowerThrottleObserved   bool     `json:"power_throttle_observed,omitempty"`
	EnergyJoules            *float64 `json:"energy_joules,omitempty"`
	EnergyWh                *float64 `json:"energy_wh,omitempty"`
	VerifiedTasksCompleted  int      `json:"verified_tasks_completed,omitempty"`
	JoulesPerVerifiedTask   *float64 `json:"joules_per_verified_task,omitempty"`
	Reason                  string   `json:"reason,omitempty"`
}

// SequentialNeedSummary projects one sequentially stopped need's verified
// exact-rational e-process outcome from a schema-7 record.
type SequentialNeedSummary struct {
	Need               string                   `json:"need"`
	Gate               string                   `json:"gate"`
	Scope              stats.SequentialScope    `json:"scope"`
	Decision           stats.SequentialDecision `json:"decision"`
	StopReason         string                   `json:"stop_reason"`
	FirstCrossingRound int                      `json:"first_crossing_round"`
	RoundsExecuted     int                      `json:"rounds_executed"`
	Pass               int                      `json:"pass"`
	Fail               int                      `json:"fail"`
	Skip               int                      `json:"skip,omitempty"`
	Error              int                      `json:"error,omitempty"`
	Inconclusive       int                      `json:"inconclusive,omitempty"`
	FinalEPlus         string                   `json:"final_e_plus"`
	FinalEMinus        string                   `json:"final_e_minus"`
	FlaggedFamilies    []string                 `json:"flagged_families,omitempty"`
}

// SequentialSummary projects the verified schema-7 sequential stopping state.
// Omitted on fixed schema-6 runs so historical reports keep exact bytes.
type SequentialSummary struct {
	ScheduleCommitmentSHA256 string                  `json:"schedule_commitment_sha256"`
	MaxRounds                int                     `json:"max_rounds"`
	ObservationsExecuted     int                     `json:"observations_executed"`
	Needs                    []SequentialNeedSummary `json:"needs"`
}

// Report is a derived, non-persistent analysis of one validated schema-6 or
// schema-7 run. Capacity may carry a sealed-policy FIT/EXCEEDED observation.
// The report still has no limiter diagnosis, no global score, and no quality
// rank.
type Report struct {
	TaskObservations []TaskObservation    `json:"task_observations,omitempty"`
	PromptRendering  *PromptRendering     `json:"prompt_rendering,omitempty"`
	Reasoning        *ReasoningSummary    `json:"reasoning,omitempty"`
	PowerThermal     *PowerThermalSummary `json:"power_thermal,omitempty"`
	Sequential       *SequentialSummary   `json:"sequential,omitempty"`
	Schema           string               `json:"schema"`
	Policy           string               `json:"policy"`
	Source           Source               `json:"source"`
	Artifact         ArtifactIdentity     `json:"artifact"`
	Context          Context              `json:"context"`
	Performance      Performance          `json:"performance"`
	Capacity         Capacity             `json:"capacity"`
	// ContextTasks is absent for every run that planned no context phase, which
	// is every run written before the phase existed.
	ContextTasks *ContextTasks `json:"context_tasks,omitempty"`
	// TokenAccount is absent unless a usable-input token receipt was attached.
	// A document-pack phase does not fill it.
	TokenAccount *TokenAccount `json:"token_account,omitempty"`
	// TokenConditions is absent unless a matched-condition receipt was attached.
	// A v1 token account and a document pack do not fill it.
	TokenConditions *TokenConditions `json:"token_conditions,omitempty"`
	Gaps            []EvidenceGap    `json:"gaps,omitempty"`
	Diagnoses       []Diagnosis      `json:"diagnoses,omitempty"`
	NextActions     []Action         `json:"next_actions"`
	// ServingLoop is the sealed serving loop observation. Empty means the run
	// did not record one. The unobserved sentence is a text projection and is
	// not stored here, so a historical report keeps its bytes.
	ServingLoop string `json:"serving_loop,omitempty"`
}
