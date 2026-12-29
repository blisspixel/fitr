package experiment

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/blisspixel/fitr/internal/record"
	"github.com/blisspixel/fitr/internal/strictjson"
)

const (
	ToolStabilityBundleSchema = "fitr.experiment.tool-stability.v1"
	ToolStabilityReportSchema = "fitr.experiment.tool-stability-report.v1"

	StabilityOutcomePass         = "pass"
	StabilityOutcomeFail         = "fail"
	StabilityOutcomeMissing      = "missing"
	StabilityOutcomeCancelled    = "cancelled"
	StabilityOutcomeRefused      = "refused"
	StabilityOutcomeError        = "error"
	StabilityOutcomeContaminated = "contaminated"
	StabilityOutcomeSkipped      = "skipped"

	StabilityAlwaysPassed = "always_passed"
	StabilityAlwaysFailed = "always_failed"
	StabilityMixed        = "mixed"
	StabilityUnresolved   = "unresolved"
)

var stabilityDigestRE = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// ToolStabilityProvenance binds every condition that must stay identical across
// repeated runs before item-level stability can be joined.
type ToolStabilityProvenance struct {
	ArtifactDigest       string `json:"artifact_digest"`
	MachineKey           string `json:"machine_key"`
	RuntimeProfile       string `json:"runtime_profile"`
	PromptTemplateSHA256 string `json:"prompt_template_sha256"`
	SamplingDigest       string `json:"sampling_digest"`
	SeedSet              string `json:"seedset"`
	TaskSetSHA256        string `json:"task_set_sha256"`
	SpecSHA256           string `json:"spec_sha256"`
	ScorerSHA256         string `json:"scorer_sha256"`
}

// ToolStabilityInstance declares one predeclared synthetic check instance.
// RequestSHA256 binds the effective rendered prompt, tool definitions, and
// sampling settings so passing and failing attempts share exact input identity.
type ToolStabilityInstance struct {
	InstanceID    string `json:"instance_id"`
	TaskID        string `json:"task"`
	Family        string `json:"family"`
	Need          string `json:"need"`
	Seed          uint64 `json:"seed"`
	RequestSHA256 string `json:"request_sha256"`
}

// ToolStabilityPlan seals the shared conditions and instance roster before runs
// are compared.
type ToolStabilityPlan struct {
	Provenance   ToolStabilityProvenance `json:"provenance"`
	ExpectedRuns int                     `json:"expected_runs"`
	Instances    []ToolStabilityInstance `json:"instances"`
}

// ToolStabilityAttempt records one observed attempt for a predeclared instance.
type ToolStabilityAttempt struct {
	InstanceID    string `json:"instance_id"`
	TaskID        string `json:"task"`
	Family        string `json:"family"`
	Need          string `json:"need"`
	Seed          uint64 `json:"seed"`
	RequestSHA256 string `json:"request_sha256,omitempty"`
	Outcome       string `json:"outcome"`
	Detail        string `json:"detail,omitempty"`
}

// ToolStabilityRun captures one validated run's execution identity and outcomes.
type ToolStabilityRun struct {
	RunID          string                  `json:"run_id"`
	ExecutionNonce string                  `json:"execution_nonce"`
	ReceiptSHA256  string                  `json:"receipt_sha256"`
	Provenance     ToolStabilityProvenance `json:"provenance"`
	Contamination  []string                `json:"contamination,omitempty"`
	Outcomes       []ToolStabilityAttempt  `json:"outcomes"`
}

// ToolStabilityBundle is the offline input document for multi-run tool check
// stability inspection (#266).
type ToolStabilityBundle struct {
	Schema string             `json:"schema"`
	Plan   ToolStabilityPlan  `json:"plan"`
	Runs   []ToolStabilityRun `json:"runs"`
}

// ToolStabilityRunSummary reports observed pass, fail, and unresolved counts
// for one run without altering decisions or rankings.
type ToolStabilityRunSummary struct {
	RunID        string `json:"run_id"`
	Passed       int    `json:"passed"`
	Failed       int    `json:"failed"`
	Unresolved   int    `json:"unresolved"`
	Total        int    `json:"total"`
	Contaminated bool   `json:"contaminated,omitempty"`
}

// ToolInstanceStability classifies one predeclared instance across all runs.
type ToolInstanceStability struct {
	InstanceID        string            `json:"instance_id"`
	TaskID            string            `json:"task"`
	Family            string            `json:"family"`
	Need              string            `json:"need"`
	Seed              uint64            `json:"seed"`
	Group             string            `json:"group"`
	PassedRunIDs      []string          `json:"passed_run_ids,omitempty"`
	FailedRunIDs      []string          `json:"failed_run_ids,omitempty"`
	ChangedRunIDs     []string          `json:"changed_run_ids,omitempty"`
	UnresolvedReasons map[string]string `json:"unresolved_reasons,omitempty"`
}

// ToolFamilyStability preserves per-family stability and non-scorable counts.
type ToolFamilyStability struct {
	Family       string `json:"family"`
	Need         string `json:"need"`
	Total        int    `json:"total"`
	AlwaysPassed int    `json:"always_passed"`
	AlwaysFailed int    `json:"always_failed"`
	Mixed        int    `json:"mixed"`
	Unresolved   int    `json:"unresolved"`
	Missing      int    `json:"missing,omitempty"`
	Cancelled    int    `json:"cancelled,omitempty"`
	Refused      int    `json:"refused,omitempty"`
	Error        int    `json:"error,omitempty"`
	Contaminated int    `json:"contaminated,omitempty"`
	Skipped      int    `json:"skipped,omitempty"`
}

// ToolStabilityReport summarizes observed item-level stability across repeated
// runs. It is strictly descriptive: no inference about future reliability and
// zero changes to fitr decisions or rankings.
type ToolStabilityReport struct {
	Schema                        string                    `json:"schema"`
	Status                        string                    `json:"status"`
	RunCount                      int                       `json:"run_count"`
	InstanceCount                 int                       `json:"instance_count"`
	AllRunPassCount               int                       `json:"all_run_pass_count"`
	AlwaysPassed                  int                       `json:"always_passed"`
	AlwaysFailed                  int                       `json:"always_failed"`
	Mixed                         int                       `json:"mixed"`
	Unresolved                    int                       `json:"unresolved"`
	ObservedOnly                  bool                      `json:"observed_only"`
	FutureReliabilityClaimed      bool                      `json:"future_reliability_claimed"`
	DecisionsAndRankingsUntouched bool                      `json:"decisions_and_rankings_untouched"`
	UnresolvedReasons             []string                  `json:"unresolved_reasons,omitempty"`
	Runs                          []ToolStabilityRunSummary `json:"runs,omitempty"`
	Families                      []ToolFamilyStability     `json:"families,omitempty"`
	Instances                     []ToolInstanceStability   `json:"instances,omitempty"`
	MixedInstanceIDs              []string                  `json:"mixed_instance_ids,omitempty"`
}

// LoadToolStabilityBundle decodes a strict offline tool-stability bundle JSON.
func LoadToolStabilityBundle(raw []byte) (ToolStabilityBundle, error) {
	var bundle ToolStabilityBundle
	if err := strictjson.UnmarshalExact(raw, &bundle); err != nil {
		return ToolStabilityBundle{}, fmt.Errorf("decode tool stability bundle: %w", err)
	}
	if bundle.Schema != ToolStabilityBundleSchema {
		return ToolStabilityBundle{}, fmt.Errorf("unsupported tool stability schema %q", bundle.Schema)
	}
	return bundle, nil
}

// EvaluateToolStability validates a predeclared multi-run tool-check stability
// bundle and classifies each instance as always_passed, always_failed, mixed,
// or unresolved without modifying rankings or inferring future reliability.
func EvaluateToolStability(bundle ToolStabilityBundle) (ToolStabilityReport, error) {
	if bundle.Schema != ToolStabilityBundleSchema {
		return ToolStabilityReport{}, fmt.Errorf("unsupported tool stability schema %q", bundle.Schema)
	}
	planIndex, err := validateToolStabilityPlan(bundle.Plan)
	if err != nil {
		return ToolStabilityReport{}, err
	}
	runs, err := validateAndSortStabilityRuns(bundle.Plan, bundle.Runs, planIndex)
	if err != nil {
		return ToolStabilityReport{}, err
	}
	return buildStabilityReport(bundle.Plan.Instances, runs), nil
}

// EvaluateRecordStability enforces the documented #266/#267 evidence gate on
// current saved fitr records: rejects invalid, duplicate, or incompatible runs,
// preserves contamination explicitly, and stops unresolved with the exact
// missing per-attempt fields instead of fabricating instance identity.
func EvaluateRecordStability(records []*record.Record) (ToolStabilityReport, error) {
	if len(records) < 2 {
		return ToolStabilityReport{}, errors.New("tool stability requires at least 2 saved runs")
	}
	sorted, err := validateSavedStabilityRecords(records)
	if err != nil {
		return ToolStabilityReport{}, err
	}
	reasons := make([]string, 0, 5)
	runSummaries := make([]ToolStabilityRunSummary, 0, len(sorted))
	for _, r := range sorted {
		contaminated := len(r.Contamination) > 0
		if contaminated {
			reasons = append(reasons, fmt.Sprintf("run %s is contaminated (%s)", r.RunID, strings.Join(r.Contamination, ", ")))
		}
		runSummaries = append(runSummaries, ToolStabilityRunSummary{
			RunID:        r.RunID,
			Unresolved:   len(r.Checks),
			Total:        len(r.Checks),
			Contaminated: contaminated,
		})
	}
	reasons = append(reasons,
		"passing checks in current saved records omit an input/request digest",
		"graded failure input_sha256 hashes only prompt text without tool definitions",
		"effective rendered request and sampling settings per attempt are not recorded",
		"distinct run_id values alone cannot attest independent fresh execution",
	)
	return ToolStabilityReport{
		Schema:                        ToolStabilityReportSchema,
		Status:                        StabilityUnresolved,
		RunCount:                      len(sorted),
		ObservedOnly:                  true,
		FutureReliabilityClaimed:      false,
		DecisionsAndRankingsUntouched: true,
		UnresolvedReasons:             reasons,
		Runs:                          runSummaries,
	}, nil
}

func validateSavedStabilityRecords(records []*record.Record) ([]*record.Record, error) {
	sorted := append([]*record.Record(nil), records...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i] == nil || sorted[j] == nil {
			return sorted[i] == nil && sorted[j] != nil
		}
		return sorted[i].RunID < sorted[j].RunID
	})
	seenRunIDs := make(map[string]bool, len(sorted))
	seenEvidence := make(map[string]string, len(sorted))
	var baseline *record.Record
	var baseKey string
	for i, r := range sorted {
		if r == nil {
			return nil, fmt.Errorf("saved run %d is nil", i)
		}
		if issue := r.EvidenceIntegrityIssue(); issue != "" {
			return nil, fmt.Errorf("run %s failed evidence integrity: %s", r.RunID, issue)
		}
		if seenRunIDs[r.RunID] {
			return nil, fmt.Errorf("duplicate receipt: repeated run_id %q", r.RunID)
		}
		seenRunIDs[r.RunID] = true
		if r.Completion != nil && r.Completion.EvidenceSHA256 != "" {
			if prev, dup := seenEvidence[r.Completion.EvidenceSHA256]; dup {
				return nil, fmt.Errorf("duplicate receipt: runs %q and %q share identical evidence digest", prev, r.RunID)
			}
			seenEvidence[r.Completion.EvidenceSHA256] = r.RunID
		}
		key, err := r.ComparableDeviceKey()
		if err != nil {
			return nil, fmt.Errorf("run %s lacks comparable machine/runtime key: %w", r.RunID, err)
		}
		if baseline == nil {
			baseline, baseKey = r, key
			continue
		}
		if err := checkSavedRecordCompatibility(baseline, baseKey, r, key); err != nil {
			return nil, err
		}
	}
	return sorted, nil
}

func checkSavedRecordCompatibility(base *record.Record, baseKey string, cur *record.Record, curKey string) error {
	if base.Manifest != nil && cur.Manifest != nil && base.Manifest.Model.Value != cur.Manifest.Model.Value {
		return fmt.Errorf("incompatible join: artifact digest mismatch between %s and %s", base.RunID, cur.RunID)
	}
	if baseKey != curKey {
		return fmt.Errorf("incompatible join: machine or runtime key mismatch between %s and %s", base.RunID, cur.RunID)
	}
	if err := record.ProvenanceCompatibilityError(base, cur); err != nil {
		return fmt.Errorf("incompatible join between %s and %s: %w", base.RunID, cur.RunID, err)
	}
	if base.SeedSet == "" || cur.SeedSet == "" || base.SeedSet != cur.SeedSet {
		return fmt.Errorf("incompatible join: seedset mismatch (%q vs %q)", base.SeedSet, cur.SeedSet)
	}
	if base.TaskPlan.CheckPlanSHA256 != cur.TaskPlan.CheckPlanSHA256 {
		return fmt.Errorf("incompatible join: check plan digest mismatch between %s and %s", base.RunID, cur.RunID)
	}
	return nil
}

func validateToolStabilityPlan(plan ToolStabilityPlan) (map[string]ToolStabilityInstance, error) {
	if err := validateStabilityProvenance("plan", plan.Provenance); err != nil {
		return nil, err
	}
	if plan.ExpectedRuns < 2 {
		return nil, fmt.Errorf("plan expected_runs must be >= 2, got %d", plan.ExpectedRuns)
	}
	if len(plan.Instances) == 0 {
		return nil, errors.New("plan must predeclare at least one check instance")
	}
	index := make(map[string]ToolStabilityInstance, len(plan.Instances))
	for _, inst := range plan.Instances {
		if err := validatePlannedInstance(inst); err != nil {
			return nil, err
		}
		if _, dup := index[inst.InstanceID]; dup {
			return nil, fmt.Errorf("duplicate predeclared instance_id %q", inst.InstanceID)
		}
		index[inst.InstanceID] = inst
	}
	return index, nil
}

func validatePlannedInstance(inst ToolStabilityInstance) error {
	switch {
	case strings.TrimSpace(inst.InstanceID) == "":
		return errors.New("predeclared instance is missing instance_id")
	case strings.TrimSpace(inst.TaskID) == "":
		return fmt.Errorf("instance %q is missing task", inst.InstanceID)
	case strings.TrimSpace(inst.Family) == "":
		return fmt.Errorf("instance %q is missing family", inst.InstanceID)
	case strings.TrimSpace(inst.Need) == "":
		return fmt.Errorf("instance %q is missing need", inst.InstanceID)
	case !stabilityDigestRE.MatchString(inst.RequestSHA256):
		return fmt.Errorf("instance %q has invalid request_sha256", inst.InstanceID)
	default:
		return nil
	}
}

func validateStabilityProvenance(scope string, p ToolStabilityProvenance) error {
	digests := []struct{ name, value string }{
		{"artifact_digest", p.ArtifactDigest},
		{"prompt_template_sha256", p.PromptTemplateSHA256},
		{"sampling_digest", p.SamplingDigest},
		{"task_set_sha256", p.TaskSetSHA256},
		{"spec_sha256", p.SpecSHA256},
		{"scorer_sha256", p.ScorerSHA256},
	}
	for _, field := range digests {
		if !stabilityDigestRE.MatchString(field.value) {
			return fmt.Errorf("%s provenance %s must be lowercase sha256:<64 hex>", scope, field.name)
		}
	}
	texts := []struct{ name, value string }{
		{"machine_key", p.MachineKey},
		{"runtime_profile", p.RuntimeProfile},
		{"seedset", p.SeedSet},
	}
	for _, field := range texts {
		if strings.TrimSpace(field.value) == "" {
			return fmt.Errorf("%s provenance %s is required", scope, field.name)
		}
	}
	return nil
}

func provenanceMismatchField(want, got ToolStabilityProvenance) string {
	checks := []struct {
		name      string
		want, got string
	}{
		{"artifact_digest", want.ArtifactDigest, got.ArtifactDigest},
		{"machine_key", want.MachineKey, got.MachineKey},
		{"runtime_profile", want.RuntimeProfile, got.RuntimeProfile},
		{"prompt_template_sha256", want.PromptTemplateSHA256, got.PromptTemplateSHA256},
		{"sampling_digest", want.SamplingDigest, got.SamplingDigest},
		{"seedset", want.SeedSet, got.SeedSet},
		{"task_set_sha256", want.TaskSetSHA256, got.TaskSetSHA256},
		{"spec_sha256", want.SpecSHA256, got.SpecSHA256},
		{"scorer_sha256", want.ScorerSHA256, got.ScorerSHA256},
	}
	for _, c := range checks {
		if c.want != c.got {
			return c.name
		}
	}
	return ""
}

func validateAndSortStabilityRuns(
	plan ToolStabilityPlan,
	rawRuns []ToolStabilityRun,
	planIndex map[string]ToolStabilityInstance,
) ([]ToolStabilityRun, error) {
	if len(rawRuns) != plan.ExpectedRuns {
		return nil, fmt.Errorf("expected %d runs per plan, got %d", plan.ExpectedRuns, len(rawRuns))
	}
	runs := append([]ToolStabilityRun(nil), rawRuns...)
	sort.Slice(runs, func(i, j int) bool { return runs[i].RunID < runs[j].RunID })

	seenIDs := make(map[string]bool, len(runs))
	seenNonces := make(map[string]string, len(runs))
	seenReceipts := make(map[string]string, len(runs))
	for _, run := range runs {
		if err := validateSingleStabilityRun(plan.Provenance, run, planIndex, seenIDs, seenNonces, seenReceipts); err != nil {
			return nil, err
		}
	}
	return runs, nil
}

func validateSingleStabilityRun(
	wantProv ToolStabilityProvenance,
	run ToolStabilityRun,
	planIndex map[string]ToolStabilityInstance,
	seenIDs map[string]bool,
	seenNonces map[string]string,
	seenReceipts map[string]string,
) error {
	if strings.TrimSpace(run.RunID) == "" {
		return errors.New("run is missing run_id")
	}
	if seenIDs[run.RunID] {
		return fmt.Errorf("duplicate receipt: repeated run_id %q", run.RunID)
	}
	seenIDs[run.RunID] = true
	if strings.TrimSpace(run.ExecutionNonce) == "" {
		return fmt.Errorf("run %q is missing execution_nonce", run.RunID)
	}
	if prev, dup := seenNonces[run.ExecutionNonce]; dup {
		return fmt.Errorf("duplicate receipt: runs %q and %q share execution_nonce", prev, run.RunID)
	}
	seenNonces[run.ExecutionNonce] = run.RunID
	if !stabilityDigestRE.MatchString(run.ReceiptSHA256) {
		return fmt.Errorf("run %q has invalid receipt_sha256", run.RunID)
	}
	if prev, dup := seenReceipts[run.ReceiptSHA256]; dup {
		return fmt.Errorf("duplicate receipt: runs %q and %q share receipt_sha256", prev, run.RunID)
	}
	seenReceipts[run.ReceiptSHA256] = run.RunID
	if err := validateStabilityProvenance("run "+run.RunID, run.Provenance); err != nil {
		return err
	}
	if field := provenanceMismatchField(wantProv, run.Provenance); field != "" {
		return fmt.Errorf("incompatible join: run %q differs on %s", run.RunID, field)
	}
	return validateRunAttempts(run, planIndex)
}

func validateRunAttempts(run ToolStabilityRun, planIndex map[string]ToolStabilityInstance) error {
	seenInst := make(map[string]bool, len(run.Outcomes))
	for _, attempt := range run.Outcomes {
		planned, ok := planIndex[attempt.InstanceID]
		if !ok {
			return fmt.Errorf("incompatible join: run %q reported undeclared instance %q", run.RunID, attempt.InstanceID)
		}
		if seenInst[attempt.InstanceID] {
			return fmt.Errorf("run %q contains duplicate outcome for instance %q", run.RunID, attempt.InstanceID)
		}
		seenInst[attempt.InstanceID] = true
		if attempt.TaskID != planned.TaskID || attempt.Family != planned.Family ||
			attempt.Need != planned.Need || attempt.Seed != planned.Seed {
			return fmt.Errorf("incompatible join: run %q instance %q metadata differs from plan", run.RunID, attempt.InstanceID)
		}
		if !validStabilityOutcome(attempt.Outcome) {
			return fmt.Errorf("run %q instance %q has unsupported outcome %q", run.RunID, attempt.InstanceID, attempt.Outcome)
		}
		if attempt.RequestSHA256 != "" && attempt.RequestSHA256 != planned.RequestSHA256 {
			return fmt.Errorf("incompatible join: run %q instance %q request_sha256 differs from plan", run.RunID, attempt.InstanceID)
		}
	}
	return nil
}

func validStabilityOutcome(outcome string) bool {
	switch outcome {
	case StabilityOutcomePass, StabilityOutcomeFail, StabilityOutcomeMissing,
		StabilityOutcomeCancelled, StabilityOutcomeRefused, StabilityOutcomeError,
		StabilityOutcomeContaminated, StabilityOutcomeSkipped:
		return true
	default:
		return false
	}
}

type familyKey struct{ need, family string }

func buildStabilityReport(planned []ToolStabilityInstance, runs []ToolStabilityRun) ToolStabilityReport {
	runOutcomes := indexRunOutcomes(runs)
	runSummaries := make([]ToolStabilityRunSummary, len(runs))
	for i, r := range runs {
		runSummaries[i] = ToolStabilityRunSummary{
			RunID:        r.RunID,
			Total:        len(planned),
			Contaminated: len(r.Contamination) > 0,
		}
	}

	families := map[familyKey]*ToolFamilyStability{}
	orderedInstances := append([]ToolStabilityInstance(nil), planned...)
	sort.Slice(orderedInstances, func(i, j int) bool { return orderedInstances[i].InstanceID < orderedInstances[j].InstanceID })

	report := ToolStabilityReport{
		Schema:                        ToolStabilityReportSchema,
		Status:                        "observed",
		RunCount:                      len(runs),
		InstanceCount:                 len(orderedInstances),
		ObservedOnly:                  true,
		FutureReliabilityClaimed:      false,
		DecisionsAndRankingsUntouched: true,
		Instances:                     make([]ToolInstanceStability, 0, len(orderedInstances)),
	}

	for _, inst := range orderedInstances {
		fam := ensureFamilyStats(families, inst.Need, inst.Family)
		row := classifyInstanceAcrossRuns(inst, runs, runOutcomes, runSummaries, fam)
		report.Instances = append(report.Instances, row)
		recordInstanceGroup(&report, fam, row)
	}

	report.AllRunPassCount = report.AlwaysPassed
	report.Runs = runSummaries
	report.Families = sortedFamilyStats(families)
	if report.Unresolved > 0 {
		report.Status = StabilityUnresolved
		report.UnresolvedReasons = summarizeUnresolvedReasons(report.Instances)
	}
	return report
}

func indexRunOutcomes(runs []ToolStabilityRun) []map[string]ToolStabilityAttempt {
	indexed := make([]map[string]ToolStabilityAttempt, len(runs))
	for i, run := range runs {
		m := make(map[string]ToolStabilityAttempt, len(run.Outcomes))
		for _, a := range run.Outcomes {
			m[a.InstanceID] = a
		}
		indexed[i] = m
	}
	return indexed
}

func ensureFamilyStats(families map[familyKey]*ToolFamilyStability, need, family string) *ToolFamilyStability {
	k := familyKey{need: need, family: family}
	if existing, ok := families[k]; ok {
		return existing
	}
	created := &ToolFamilyStability{Family: family, Need: need}
	families[k] = created
	return created
}

func classifyInstanceAcrossRuns(
	inst ToolStabilityInstance,
	runs []ToolStabilityRun,
	runOutcomes []map[string]ToolStabilityAttempt,
	runSummaries []ToolStabilityRunSummary,
	fam *ToolFamilyStability,
) ToolInstanceStability {
	row := ToolInstanceStability{
		InstanceID: inst.InstanceID,
		TaskID:     inst.TaskID,
		Family:     inst.Family,
		Need:       inst.Need,
		Seed:       inst.Seed,
	}
	var baselineOutcome string
	var unresolved map[string]string
	for i, run := range runs {
		outcome, reason := effectiveAttemptOutcome(run, runOutcomes[i], inst.InstanceID)
		switch outcome {
		case StabilityOutcomePass:
			runSummaries[i].Passed++
			row.PassedRunIDs = append(row.PassedRunIDs, run.RunID)
		case StabilityOutcomeFail:
			runSummaries[i].Failed++
			row.FailedRunIDs = append(row.FailedRunIDs, run.RunID)
		default:
			runSummaries[i].Unresolved++
			if unresolved == nil {
				unresolved = map[string]string{}
			}
			unresolved[run.RunID] = reason
			bumpFamilyNonScorable(fam, outcome)
		}
		if i == 0 {
			baselineOutcome = outcome
		} else if (outcome == StabilityOutcomePass || outcome == StabilityOutcomeFail) &&
			(baselineOutcome == StabilityOutcomePass || baselineOutcome == StabilityOutcomeFail) &&
			outcome != baselineOutcome {
			row.ChangedRunIDs = append(row.ChangedRunIDs, run.RunID)
		}
	}
	row.UnresolvedReasons = unresolved
	switch {
	case len(unresolved) > 0:
		row.Group = StabilityUnresolved
		row.ChangedRunIDs = nil
	case len(row.FailedRunIDs) == 0:
		row.Group = StabilityAlwaysPassed
		row.ChangedRunIDs = nil
	case len(row.PassedRunIDs) == 0:
		row.Group = StabilityAlwaysFailed
		row.ChangedRunIDs = nil
	default:
		row.Group = StabilityMixed
	}
	return row
}

func effectiveAttemptOutcome(run ToolStabilityRun, outcomes map[string]ToolStabilityAttempt, instanceID string) (string, string) {
	if len(run.Contamination) > 0 {
		return StabilityOutcomeContaminated, "contaminated: " + strings.Join(run.Contamination, ", ")
	}
	attempt, ok := outcomes[instanceID]
	if !ok {
		return StabilityOutcomeMissing, "missing outcome in run"
	}
	if attempt.Outcome == StabilityOutcomePass || attempt.Outcome == StabilityOutcomeFail {
		if attempt.RequestSHA256 == "" {
			return StabilityOutcomeMissing, "missing request_sha256 for attempt"
		}
		return attempt.Outcome, ""
	}
	if strings.TrimSpace(attempt.Detail) != "" {
		return attempt.Outcome, attempt.Outcome + ": " + strings.TrimSpace(attempt.Detail)
	}
	return attempt.Outcome, attempt.Outcome
}

func bumpFamilyNonScorable(fam *ToolFamilyStability, outcome string) {
	switch outcome {
	case StabilityOutcomeMissing:
		fam.Missing++
	case StabilityOutcomeCancelled:
		fam.Cancelled++
	case StabilityOutcomeRefused:
		fam.Refused++
	case StabilityOutcomeError:
		fam.Error++
	case StabilityOutcomeContaminated:
		fam.Contaminated++
	case StabilityOutcomeSkipped:
		fam.Skipped++
	}
}

func recordInstanceGroup(report *ToolStabilityReport, fam *ToolFamilyStability, row ToolInstanceStability) {
	fam.Total++
	switch row.Group {
	case StabilityAlwaysPassed:
		report.AlwaysPassed++
		fam.AlwaysPassed++
	case StabilityAlwaysFailed:
		report.AlwaysFailed++
		fam.AlwaysFailed++
	case StabilityMixed:
		report.Mixed++
		fam.Mixed++
		report.MixedInstanceIDs = append(report.MixedInstanceIDs, row.InstanceID)
	default:
		report.Unresolved++
		fam.Unresolved++
	}
}

func sortedFamilyStats(families map[familyKey]*ToolFamilyStability) []ToolFamilyStability {
	out := make([]ToolFamilyStability, 0, len(families))
	for _, fam := range families {
		out = append(out, *fam)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Need != out[j].Need {
			return out[i].Need < out[j].Need
		}
		return out[i].Family < out[j].Family
	})
	return out
}

func summarizeUnresolvedReasons(instances []ToolInstanceStability) []string {
	seen := map[string]bool{}
	var reasons []string
	for _, inst := range instances {
		for runID, reason := range inst.UnresolvedReasons {
			entry := fmt.Sprintf("%s (%s): %s", inst.InstanceID, runID, reason)
			if !seen[entry] {
				seen[entry] = true
				reasons = append(reasons, entry)
			}
		}
	}
	slices.Sort(reasons)
	return reasons
}
