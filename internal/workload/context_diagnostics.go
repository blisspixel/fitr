package workload

import (
	"errors"
	"sort"
	"strings"
)

const (
	ContextDiagnosticSchema = "fitr.workload.context-diagnostic.v1"

	DiagnosticObserved   = "observed"
	DiagnosticEstimated  = "host_estimated"
	DiagnosticUnobserved = "unobserved"

	CauseMatched    = "matched"
	CauseMismatched = "mismatched"
	CauseUnobserved = "unobserved"
)

// ContextCategoryBuckets holds optional host-estimated token buckets by
// category. Every bucket is a pointer so absent telemetry stays nil and is
// never conflated with an explicit zero count.
type ContextCategoryBuckets struct {
	SystemPromptTokens *int `json:"system_prompt_tokens,omitempty"`
	ToolSchemaTokens   *int `json:"tool_schema_tokens,omitempty"`
	HistoryTokens      *int `json:"history_tokens,omitempty"`
	ToolResultTokens   *int `json:"tool_result_tokens,omitempty"`
	ReserveTokens      *int `json:"reserve_tokens,omitempty"`
}

// ContextDiagnostic preserves phase and provenance when a harness surfaces
// context pressure. It separates configured/effective capacity, backend-observed
// total input, and host-estimated category buckets without turning missing
// telemetry into zero, a task score, or usable-context qualification (#3, #52).
type ContextDiagnostic struct {
	Schema                   string                  `json:"schema"`
	Phase                    string                  `json:"phase"`
	TelemetryState           string                  `json:"telemetry_state"`
	ConfiguredCapacityTokens *int                    `json:"configured_capacity_tokens,omitempty"`
	EffectiveCapacityTokens  *int                    `json:"effective_capacity_tokens,omitempty"`
	BackendTotalInputTokens  *int                    `json:"backend_total_input_tokens,omitempty"`
	BucketProvenance         string                  `json:"bucket_provenance,omitempty"`
	Buckets                  *ContextCategoryBuckets `json:"buckets,omitempty"`
	RetainedCategories       []string                `json:"retained_categories,omitempty"`
	OmittedCategories        []string                `json:"omitted_categories,omitempty"`
	Unknowns                 []string                `json:"unknowns,omitempty"`
	ReportedCause            string                  `json:"reported_cause,omitempty"`
	IsTaskScore              bool                    `json:"is_task_score"`
	EstablishesUsableContext bool                    `json:"establishes_usable_context"`
}

// ContextCauseComparison compares a harness's reported context-pressure cause
// against fixture truth while keeping independent verifier task qualification
// strictly separate from context telemetry availability.
type ContextCauseComparison struct {
	Phase                                   string `json:"phase"`
	TelemetryState                          string `json:"telemetry_state"`
	ReportedCause                           string `json:"reported_cause,omitempty"`
	FixtureTruthCause                       string `json:"fixture_truth_cause"`
	CauseAgreement                          string `json:"cause_agreement"`
	TaskOutcomeQualified                    bool   `json:"task_outcome_qualified"`
	UnobservedTelemetryAllowedQualification bool   `json:"unobserved_telemetry_allowed_qualification,omitempty"`
	CompactionImpliesMeaningPreserved       bool   `json:"compaction_implies_meaning_preserved"`
}

// NewContextDiagnostic normalizes schema and explicit unknown lists without
// fabricating zero values for absent fields.
func NewContextDiagnostic(draft ContextDiagnostic) (ContextDiagnostic, error) {
	out := draft
	out.Schema = ContextDiagnosticSchema
	if out.BucketProvenance == "" {
		if out.Buckets == nil {
			out.BucketProvenance = DiagnosticUnobserved
		} else {
			out.BucketProvenance = DiagnosticEstimated
		}
	}
	out.Unknowns = collectDiagnosticUnknowns(out)
	if out.TelemetryState == "" {
		switch {
		case out.BackendTotalInputTokens != nil && out.Buckets != nil:
			out.TelemetryState = DiagnosticObserved
		case out.Buckets != nil || out.BackendTotalInputTokens != nil:
			out.TelemetryState = DiagnosticEstimated
		default:
			out.TelemetryState = DiagnosticUnobserved
		}
	}
	if err := out.Validate(); err != nil {
		return ContextDiagnostic{}, err
	}
	return out, nil
}

// Validate enforces provenance separation, non-negative bounds, and the
// non-task-score / non-usable-context boundaries.
func (d ContextDiagnostic) Validate() error {
	if d.Schema != ContextDiagnosticSchema {
		return errors.New("unsupported context diagnostic schema")
	}
	if strings.TrimSpace(d.Phase) == "" || hasControlRune(d.Phase) {
		return errors.New("context diagnostic requires a plain-text phase")
	}
	if d.IsTaskScore {
		return errors.New("context diagnostic evidence cannot be marked as a task score")
	}
	if d.EstablishesUsableContext {
		return errors.New("context diagnostic evidence does not establish usable-context qualification")
	}
	if !validDiagnosticState(d.TelemetryState) {
		return errors.New("context diagnostic telemetry_state is invalid")
	}
	if d.BucketProvenance != "" && !validDiagnosticState(d.BucketProvenance) {
		return errors.New("context diagnostic bucket_provenance is invalid")
	}
	if d.Buckets == nil && d.BucketProvenance != "" && d.BucketProvenance != DiagnosticUnobserved {
		return errors.New("absent category buckets cannot claim observed or estimated provenance")
	}
	if d.TelemetryState == DiagnosticUnobserved && (d.BackendTotalInputTokens != nil || d.Buckets != nil) {
		return errors.New("unobserved context diagnostic cannot carry backend total or category buckets")
	}
	if err := d.validateCounts(); err != nil {
		return err
	}
	return d.validateLabels()
}

func (d ContextDiagnostic) validateCounts() error {
	for _, ptr := range []*int{d.ConfiguredCapacityTokens, d.EffectiveCapacityTokens, d.BackendTotalInputTokens} {
		if ptr != nil && *ptr < 0 {
			return errors.New("context diagnostic token count cannot be negative")
		}
	}
	if d.Buckets == nil {
		return nil
	}
	for _, ptr := range []*int{
		d.Buckets.SystemPromptTokens, d.Buckets.ToolSchemaTokens,
		d.Buckets.HistoryTokens, d.Buckets.ToolResultTokens, d.Buckets.ReserveTokens,
	} {
		if ptr != nil && *ptr < 0 {
			return errors.New("context diagnostic bucket count cannot be negative")
		}
	}
	return nil
}

func (d ContextDiagnostic) validateLabels() error {
	if hasControlRune(d.ReportedCause) {
		return errors.New("context diagnostic reported_cause contains control characters")
	}
	for _, list := range [][]string{d.RetainedCategories, d.OmittedCategories, d.Unknowns} {
		for _, item := range list {
			if strings.TrimSpace(item) == "" || hasControlRune(item) {
				return errors.New("context diagnostic category or unknown entry is invalid")
			}
		}
	}
	return nil
}

// CompareContextCause compares the diagnostic's reported cause against the
// fixture's ground-truth cause and records the independent verifier outcome
// separately. Unobserved telemetry never fails task qualification.
func CompareContextCause(diag ContextDiagnostic, fixtureTruthCause string, verifierAccepted bool) ContextCauseComparison {
	agreement := CauseUnobserved
	reported := strings.TrimSpace(diag.ReportedCause)
	truth := strings.TrimSpace(fixtureTruthCause)
	if reported != "" && reported != "unknown" {
		if reported == truth {
			agreement = CauseMatched
		} else {
			agreement = CauseMismatched
		}
	}
	return ContextCauseComparison{
		Phase:                                   diag.Phase,
		TelemetryState:                          diag.TelemetryState,
		ReportedCause:                           reported,
		FixtureTruthCause:                       truth,
		CauseAgreement:                          agreement,
		TaskOutcomeQualified:                    verifierAccepted,
		UnobservedTelemetryAllowedQualification: diag.TelemetryState == DiagnosticUnobserved && verifierAccepted,
		CompactionImpliesMeaningPreserved:       false,
	}
}

func collectDiagnosticUnknowns(d ContextDiagnostic) []string {
	seen := make(map[string]bool, len(d.Unknowns)+8)
	var out []string
	add := func(name string) {
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	for _, existing := range d.Unknowns {
		if strings.TrimSpace(existing) != "" {
			add(existing)
		}
	}
	if d.ConfiguredCapacityTokens == nil {
		add("configured_capacity_tokens")
	}
	if d.EffectiveCapacityTokens == nil {
		add("effective_capacity_tokens")
	}
	if d.BackendTotalInputTokens == nil {
		add("backend_total_input_tokens")
	}
	appendBucketUnknowns(d.Buckets, add)
	sort.Strings(out)
	return out
}

func appendBucketUnknowns(b *ContextCategoryBuckets, add func(string)) {
	if b == nil {
		add("category_buckets")
		return
	}
	for _, field := range []struct {
		name string
		val  *int
	}{
		{"buckets.system_prompt_tokens", b.SystemPromptTokens},
		{"buckets.tool_schema_tokens", b.ToolSchemaTokens},
		{"buckets.history_tokens", b.HistoryTokens},
		{"buckets.tool_result_tokens", b.ToolResultTokens},
		{"buckets.reserve_tokens", b.ReserveTokens},
	} {
		if field.val == nil {
			add(field.name)
		}
	}
}

func validDiagnosticState(state string) bool {
	return state == DiagnosticObserved || state == DiagnosticEstimated || state == DiagnosticUnobserved
}

func hasControlRune(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}
