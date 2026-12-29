package decision

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"sort"
	"strconv"
	"strings"

	"github.com/blisspixel/fitr/internal/analysis"
	"github.com/blisspixel/fitr/internal/record"
	"github.com/blisspixel/fitr/internal/score"
	"github.com/blisspixel/fitr/internal/stats"
)

const currentModelPlaceholder = "<current-model>"

// Evaluate applies a user-declared decision specification to one sealed
// result. The returned evaluation is derived analysis. It never replaces the
// result's original profile-bound scorecard or becomes evidence for that run.
func Evaluate(result *record.Record, spec DecisionSpec) (Evaluation, error) {
	return EvaluateWithColdPrefill(result, spec, nil)
}

// EvaluateConfirmed recognizes fresh evidence only when the sealed run itself
// is bound to a predeclared confirmation plan. Experiment analysis still owns
// candidate-set and fresh-task validation; an ordinary run cannot opt itself
// into this path through a decision-spec flag.
func EvaluateConfirmed(result *record.Record, spec DecisionSpec) (Evaluation, error) {
	evaluation, err := Evaluate(result, spec)
	if err != nil {
		return Evaluation{}, err
	}
	if spec.Evidence != EvidenceConfirm {
		return Evaluation{}, errors.New("evaluate confirmed decision: evidence_level must be confirm")
	}
	if result.Experiment == nil || result.Experiment.Kind != "configuration" ||
		result.Experiment.Stage != "confirm" || result.Experiment.PointCount < 2 ||
		result.Experiment.PlanSHA256 == "" || strings.TrimSpace(result.SeedSet) == "" {
		return Evaluation{}, errors.New("evaluate confirmed decision: sealed confirmation binding is missing")
	}
	// Evaluate appends its lineage check after the declared requirements.
	// Its position, not a user-controlled ID, identifies the internal check.
	lineageIndex := len(spec.Requirements)
	lineage := evaluation.Requirements[lineageIndex]
	evaluation.Requirements[lineageIndex] = RequirementResult{
		ID: lineage.ID, State: RequirementEstablished,
		Reason:       "the run is bound to a predeclared confirmation plan and fresh task seed set",
		EvidenceRefs: []string{"experiment.plan_sha256", "run.seedset"},
	}
	evaluation.Gaps = removeConfirmationGaps(evaluation.Gaps, lineage)
	evaluation.State = aggregateState(evaluation.Requirements)
	if evaluation.Objective != nil && evaluation.State == DecisionEligible {
		evaluation.State = DecisionUnresolved
	}
	evaluation.NextAction = nil
	if evaluation.State == DecisionUnresolved {
		evaluation.NextAction = selectNextAction(evaluation.Requirements)
	}
	return evaluation, nil
}

func removeConfirmationGaps(gaps []string, lineage RequirementResult) []string {
	filtered := make([]string, 0, len(gaps))
	for _, gap := range gaps {
		if gap == lineage.Reason || gap == lineage.ID+": "+lineage.Reason {
			continue
		}
		filtered = append(filtered, gap)
	}
	return filtered
}

func confirmationLineageID(requirements []Requirement) string {
	used := make(map[string]bool, len(requirements))
	for _, requirement := range requirements {
		used[requirement.ID] = true
	}
	id := "confirmation_lineage"
	for suffix := 2; used[id]; suffix++ {
		id = "confirmation_lineage_" + strconv.Itoa(suffix)
	}
	return id
}

// ConfigurationFromRecord derives the typed configuration identity from one
// validated sealed result. Experiment packages use this instead of growing a
// second interpretation of model, runtime, context, and placement identity.
func ConfigurationFromRecord(result *record.Record) (ConfigurationUnderTest, error) {
	report, err := analysis.FromRecord(result)
	if err != nil {
		return ConfigurationUnderTest{}, err
	}
	return configurationFrom(result, report)
}

func evaluateValidatedWithDepth(result *record.Record, report analysis.Report, subject ConfigurationUnderTest,
	spec DecisionSpec, depth *ColdPrefillEvidence) Evaluation {
	evaluation := Evaluation{
		Schema: EvaluationSchema, Source: report.Source, Subject: subject,
		SpecName: spec.Name, Evidence: spec.Evidence,
		State: DecisionEligible, Requirements: make([]RequirementResult, 0, len(spec.Requirements)),
	}
	integrityIssue := result.EvidenceIntegrityIssue()
	if integrityIssue == "" {
		evaluation.PagingReason = report.Capacity.PagingReason
	}
	for _, requirement := range spec.Requirements {
		var outcome RequirementResult
		if integrityIssue != "" {
			outcome = blockedRequirement(requirement.ID, integrityIssue, "sealed_result.integrity")
		} else {
			outcome = evaluateRequirementWithDepth(result, report, requirement, depth)
		}
		evaluation.Requirements = append(evaluation.Requirements, outcome)
	}
	if requirement, account, ok := reasoningRequirement(spec); ok {
		evaluation.Requirements = append(evaluation.Requirements, requirement)
		evaluation.Reasoning = &account
	}
	evaluation.Eligibility = aggregateState(evaluation.Requirements)

	if spec.Evidence == EvidenceConfirm || spec.Confirmation.FreshEvidence || spec.Confirmation.FreshTasks {
		const gap = "fresh confirmation lineage is not present in an ordinary run receipt"
		evaluation.Gaps = append(evaluation.Gaps, gap)
		evaluation.Requirements = append(evaluation.Requirements, RequirementResult{
			ID: confirmationLineageID(spec.Requirements), State: RequirementUnresolved, Reason: gap,
			Missing: []string{"predeclared candidate", "fresh sealed observations"},
			NextAction: &Action{Code: "confirm_candidate", Experiment: "confirmation",
				Reason: "collect fresh evidence after sealing the selected candidate"},
		})
	}

	evaluation.State = aggregateState(evaluation.Requirements)
	if spec.Objective != nil {
		evaluation.Objective = &ObjectiveResult{
			Metric: spec.Objective.Metric, Direction: spec.Objective.Direction,
			State:   RequirementUnresolved,
			Reason:  "one eligible configuration cannot establish a comparative objective winner",
			Missing: []string{"a comparable eligible candidate set", "a declared comparison policy"},
		}
		if evaluation.State == DecisionEligible {
			evaluation.State = DecisionUnresolved
		}
		evaluation.Gaps = append(evaluation.Gaps, "objective: "+evaluation.Objective.Reason)
	}
	for _, result := range evaluation.Requirements {
		if result.State == RequirementUnresolved || result.State == RequirementBlocked {
			evaluation.Gaps = append(evaluation.Gaps, result.ID+": "+result.Reason)
		}
	}
	evaluation.Gaps = uniqueStrings(evaluation.Gaps)
	if evaluation.State == DecisionUnresolved {
		evaluation.NextAction = selectNextAction(evaluation.Requirements)
	}
	return evaluation
}

func evaluateRequirementWithDepth(result *record.Record, report analysis.Report, requirement Requirement, depth *ColdPrefillEvidence) RequirementResult {
	switch {
	case requirement.Behavior != nil:
		return evaluateBehavior(result, requirement.ID, *requirement.Behavior)
	case requirement.Capability != nil:
		return evaluateCapability(result, requirement.ID, *requirement.Capability)
	case requirement.Context != nil:
		return evaluateContext(report, requirement.ID, *requirement.Context)
	case requirement.Performance != nil:
		return evaluatePerformance(report, requirement.ID, *requirement.Performance)
	case requirement.Capacity != nil:
		return evaluateCapacity(report, requirement.ID, *requirement.Capacity)
	case requirement.ColdPrefillSecondsAt != nil:
		return EvaluateColdPrefillRequirement(requirement.ID, *requirement.ColdPrefillSecondsAt, depth)
	default:
		return blockedRequirement(requirement.ID, "typed requirement is unavailable", "decision_spec.requirements")
	}
}

func evaluateBehavior(result *record.Record, id string, requirement BehaviorRequirement) RequirementResult {
	verdict, found := result.Scorecard.Needs[requirement.Need]
	if requirement.MinimumRate == nil {
		return evaluateBehaviorState(id, requirement.Need, verdict, found)
	}
	return evaluateBehaviorRate(result, id, requirement, verdict, found)
}

func evaluateBehaviorState(id, need string, verdict score.Verdict, found bool) RequirementResult {
	if !found {
		return unresolvedRequirement(id, "the sealed scorecard has no verdict for this need",
			[]string{"behavior verdict"}, behaviorAction(need))
	}
	switch verdict.State {
	case score.Pass:
		return RequirementResult{ID: id, State: RequirementEstablished,
			Reason: "the sealed behavioral verdict is PASS", EvidenceRefs: []string{"scorecard.needs." + need}}
	case score.Fail:
		return RequirementResult{ID: id, State: RequirementDisproven,
			Reason: "the sealed behavioral verdict is FAIL", EvidenceRefs: []string{"scorecard.needs." + need}}
	case score.Blocked:
		return blockedRequirement(id, verdict.Why, "scorecard.needs."+need)
	default:
		return unresolvedRequirement(id, "the sealed behavioral verdict is "+string(verdict.State),
			[]string{"decision-bearing behavioral evidence"}, behaviorAction(need))
	}
}

func evaluateBehaviorRate(result *record.Record, id string, requirement BehaviorRequirement,
	verdict score.Verdict, found bool) RequirementResult {
	if found && verdict.State == score.Blocked {
		return blockedRequirement(id, verdict.Why, "scorecard.needs."+requirement.Need)
	}
	if requirement.Need == "tool_restraint" && found && verdict.State == score.Fail {
		return RequirementResult{ID: id, State: RequirementDisproven,
			Reason:       "the sealed tool-restraint verdict failed a required protocol condition",
			EvidenceRefs: []string{"scorecard.needs.tool_restraint"}}
	}
	if result.IsSequentialEvidence() {
		return evaluateSequentialBehaviorRate(result, id, requirement)
	}

	pool, ok := behaviorPool(result.Measured(), requirement.Need)
	if !ok {
		return unresolvedRequirement(id, "this need has no rate estimand in the current evidence contract",
			[]string{"typed rate observations"}, behaviorAction(requirement.Need))
	}
	observed, measured := pool.Rate()
	if !measured {
		return unresolvedRequirement(id, "no scorable observation entered the rate denominator",
			[]string{"scorable observations"}, behaviorAction(requirement.Need))
	}
	interval := pool.Interval()
	if result.Manifest != nil && result.Manifest.Provenance != nil &&
		record.IsLegacyANOVAScoringPolicy(result.Manifest.Provenance.ScoringPolicySHA256) {
		interval = pool.IntervalLegacyANOVA()
	}
	independent := pool.IndependentFamilies()
	outcome := RequirementResult{
		ID: id, Observed: float64Pointer(observed), Unit: analysis.UnitFraction,
		IntervalLow: float64Pointer(interval.Lo), IntervalHigh: float64Pointer(interval.Hi),
		IndependentUnits: independent,
		EvidenceRefs:     []string{"sealed_measurements." + requirement.Need, "scoring_policy.rate_interval"},
	}
	planned := pool.Planned
	if planned == 0 {
		planned = pool.N
	}
	return evaluateRateOutcome(outcome, pool, planned, independent, *requirement.MinimumRate, requirement.Need)
}

func evaluateRateOutcome(outcome RequirementResult, pool score.Pool, planned, independent int,
	minimum float64, need string) RequirementResult {
	intervalLow, intervalHigh := *outcome.IntervalLow, *outcome.IntervalHigh
	switch {
	case pool.N < planned:
		outcome.State = RequirementUnresolved
		outcome.Reason = fmt.Sprintf("%d of %d planned observations were scorable", pool.N, planned)
		outcome.Missing = []string{"all planned terminal observations"}
		outcome.NextAction = behaviorAction(need)
	case independent < 2 && planned > 1:
		outcome.State = RequirementUnresolved
		outcome.Reason = "one scenario family establishes only within-family behavior"
		outcome.Missing = []string{"independent scenario families"}
		outcome.NextAction = behaviorAction(need)
	case intervalLow >= minimum:
		outcome.State = RequirementEstablished
		outcome.Reason = fmt.Sprintf("clustered 95%% lower bound %.2f clears %.2f", intervalLow, minimum)
	case intervalHigh < minimum:
		outcome.State = RequirementDisproven
		outcome.Reason = fmt.Sprintf("clustered 95%% upper bound %.2f is below %.2f", intervalHigh, minimum)
	default:
		outcome.State = RequirementUnresolved
		outcome.Reason = fmt.Sprintf("clustered 95%% interval [%.2f, %.2f] crosses %.2f", intervalLow, intervalHigh, minimum)
		outcome.Missing = []string{"enough independent evidence to resolve the declared rate"}
		outcome.NextAction = behaviorAction(need)
	}
	return outcome
}

func evaluateSequentialBehaviorRate(result *record.Record, id string, requirement BehaviorRequirement) RequirementResult {
	if result.Sequential == nil {
		return unresolvedRequirement(id, "sequential stopping evidence is unavailable",
			[]string{"sequential completion"}, behaviorAction(requirement.Need))
	}
	design, nc, ok := findSequentialNeed(result.Sequential, requirement.Need)
	if !ok {
		return unresolvedRequirement(id, "this need was not scheduled in the sequential stopping plan",
			[]string{"sequential observations"}, behaviorAction(requirement.Need))
	}
	sealedGate, gateErr := stats.ParseGateRat(design.Gate)
	reqRate, reqErr := stats.ParseStrictRat(strconv.FormatFloat(*requirement.MinimumRate, 'f', -1, 64))
	if gateErr != nil || reqErr != nil {
		return unresolvedRequirement(id, "sequential gate could not be compared exactly",
			[]string{"exact rational gate"}, behaviorAction(requirement.Need))
	}
	outcome := RequirementResult{
		ID:               id,
		Unit:             analysis.UnitFraction,
		IndependentUnits: len(design.Families),
		EvidenceRefs:     []string{"sequential.completion." + requirement.Need, "scoring_policy.rate_interval"},
	}
	if scorable := nc.OutcomeCounts.Pass + nc.OutcomeCounts.Fail; scorable > 0 {
		outcome.Observed = float64Pointer(float64(nc.OutcomeCounts.Pass) / float64(scorable))
	}
	return resolveSequentialRateOutcome(outcome, nc, design.Gate, sealedGate, reqRate, requirement.Need)
}

func findSequentialNeed(ev *record.SequentialEvidence, need string) (stats.NeedDesign, stats.NeedCompletion, bool) {
	var design stats.NeedDesign
	foundDesign := false
	for _, d := range ev.Schedule.Needs {
		if d.Need == need {
			design, foundDesign = d, true
			break
		}
	}
	if !foundDesign {
		return stats.NeedDesign{}, stats.NeedCompletion{}, false
	}
	for _, nc := range ev.Completion.Needs {
		if nc.Need == need {
			return design, nc, true
		}
	}
	return stats.NeedDesign{}, stats.NeedCompletion{}, false
}

func resolveSequentialRateOutcome(
	outcome RequirementResult, nc stats.NeedCompletion, gateText string,
	sealedGate, reqRate *big.Rat, need string,
) RequirementResult {
	switch nc.Decision {
	case stats.DecisionAboveGate:
		if nc.Scope != stats.ScopeCrossFamily {
			outcome.State = RequirementUnresolved
			outcome.Reason = "single-family sequential stopping establishes only within-family behavior"
			outcome.Missing = []string{"independent scenario families"}
			outcome.NextAction = behaviorAction(need)
			return outcome
		}
		if len(nc.FlaggedFamilies) > 0 {
			outcome.State = RequirementUnresolved
			outcome.Reason = "per-family sequential guard flagged " + strings.Join(nc.FlaggedFamilies, ", ")
			outcome.Missing = []string{"passing observations across all families"}
			outcome.NextAction = behaviorAction(need)
			return outcome
		}
		if sealedGate.Cmp(reqRate) >= 0 {
			outcome.State = RequirementEstablished
			outcome.Reason = fmt.Sprintf("exact-rational e-process crossed above sealed gate %s at round %d", gateText, nc.FirstCrossingRound)
			return outcome
		}
		outcome.State = RequirementUnresolved
		outcome.Reason = fmt.Sprintf("sequential stopping was sealed against gate %s, below required %s; fixed ClusteredWilson cannot be applied after optional stopping",
			gateText, stats.FormatRat(reqRate))
		outcome.Missing = []string{"fresh run sealed against the required gate"}
		outcome.NextAction = behaviorAction(need)
		return outcome
	case stats.DecisionBelowGate:
		if nc.Scope == stats.ScopeCrossFamily && sealedGate.Cmp(reqRate) <= 0 {
			outcome.State = RequirementDisproven
			outcome.Reason = fmt.Sprintf("exact-rational e-process crossed below sealed gate %s at round %d", gateText, nc.FirstCrossingRound)
			return outcome
		}
		outcome.State = RequirementUnresolved
		outcome.Reason = fmt.Sprintf("sequential below-gate stop at %s (%s) does not resolve required %s without fixed-plan sampling",
			gateText, nc.Scope, stats.FormatRat(reqRate))
		outcome.Missing = []string{"fresh evidence sealed against the required gate"}
		outcome.NextAction = behaviorAction(need)
		return outcome
	default:
		outcome.State = RequirementUnresolved
		outcome.Reason = fmt.Sprintf("sequential e-process ended %s (%s) after %d round(s); fixed ClusteredWilson cannot be applied after optional stopping",
			nc.Decision, nc.StopReason, nc.RoundsExecuted)
		outcome.Missing = []string{"sequential crossing or fresh fixed-horizon run"}
		outcome.NextAction = behaviorAction(need)
		return outcome
	}
}

// SupportsBehaviorRate reports whether current evidence has a numeric rate
// estimand for a need. Other needs can still have categorical verdicts.
func SupportsBehaviorRate(need string) bool {
	_, ok := behaviorPool(score.Measured{}, need)
	return ok
}

func behaviorPool(measured score.Measured, need string) (score.Pool, bool) {
	switch need {
	case "structured_output":
		return measured.Structured, true
	case "instruction_precision":
		return measured.Precision, true
	case "reasoning":
		return measured.Reasoning, true
	case "tool_calling":
		return measured.ToolCalling, true
	case "tool_restraint":
		return measured.ToolRestraintPool, true
	case "user_tasks":
		return measured.User, true
	default:
		return score.Pool{}, false
	}
}

func evaluateCapability(result *record.Record, id string, requirement CapabilityRequirement) RequirementResult {
	evidence, found := result.Scorecard.Capabilities[requirement.Name]
	evidenceRef := "scorecard.capabilities." + requirement.Name
	if !found && stringInSlice(result.ModelMeta.Capabilities, requirement.Name) {
		evidence = score.CapabilityEvidence{Support: score.CapabilityDeclared, Source: "runtime model metadata"}
		found = true
		evidenceRef = "model_meta.capabilities"
	}
	if !found {
		return unresolvedRequirement(id, "the capability was not declared or verified",
			[]string{"capability evidence"}, &Action{Code: "probe_capability", Experiment: "capability",
				Reason: "run a protocol-specific capability probe"})
	}
	if capabilityRank(evidence.Support) >= capabilityRank(requirement.MinimumSupport) {
		return RequirementResult{ID: id, State: RequirementEstablished,
			Reason:       fmt.Sprintf("%s support clears required %s support", evidence.Support, requirement.MinimumSupport),
			EvidenceRefs: []string{evidenceRef}}
	}
	return unresolvedRequirement(id,
		fmt.Sprintf("%s support does not establish required %s support", evidence.Support, requirement.MinimumSupport),
		[]string{string(requirement.MinimumSupport) + " capability evidence"},
		&Action{Code: "verify_capability_protocol", Experiment: "capability",
			Reason: "run a protocol-specific capability verification"})
}

func evaluateContext(report analysis.Report, id string, requirement ContextRequirement) RequirementResult {
	if requirement.MinimumEffectiveTokens > 0 {
		if report.Context.Effective == nil {
			return unresolvedRequirement(id, "effective context was not runtime verified",
				[]string{"runtime-verified effective context"}, &Action{Code: "verify_effective_context", Experiment: "context",
					Reason: "run a context probe that returns a positive effective-context receipt"})
		}
		if *report.Context.Effective < requirement.MinimumEffectiveTokens {
			observed := float64(*report.Context.Effective)
			return RequirementResult{ID: id, State: RequirementDisproven, Observed: &observed,
				Unit: analysis.UnitTokens, Reason: "verified effective context is below the declared minimum",
				EvidenceRefs: []string{"device_fingerprint_v2.context"}}
		}
	}
	if requirement.MinimumUsableContextBytes != nil {
		return evaluateUsableContextBytes(report, id, requirement)
	}
	observed := float64(*report.Context.Effective)
	return RequirementResult{ID: id, State: RequirementEstablished, Observed: &observed,
		Unit: analysis.UnitTokens, Reason: "verified effective context clears the declared minimum",
		EvidenceRefs: []string{"device_fingerprint_v2.context"}}
}

func evaluateUsableContextBytes(report analysis.Report, id string, requirement ContextRequirement) RequirementResult {
	if report.ContextTasks == nil {
		return unresolvedRequirement(id, "usable context quality was not measured",
			[]string{"usable context quality scorecard"}, contextTiersAction())
	}
	if report.ContextTasks.Status == analysis.StatusDescriptiveOnly {
		return blockedRequirement(id, "usable context quality observation is descriptive only", "analysis.context_tasks")
	}
	if report.ContextTasks.VerifiedPrefixBytes == nil {
		if report.ContextTasks.Unavailable > 0 {
			return unresolvedRequirement(id, "usable context prefix is suppressed due to unavailable cell",
				[]string{"verified usable context prefix"}, contextTiersAction())
		}
		observed := 0.0
		return RequirementResult{ID: id, State: RequirementDisproven, Observed: &observed,
			Unit: analysis.UnitBytes, Reason: "verified usable context is below the declared minimum",
			EvidenceRefs: []string{"context_quality.report.verified_prefix_utf8_bytes"}}
	}
	observed := float64(*report.ContextTasks.VerifiedPrefixBytes)
	refs := []string{"context_quality.report.verified_prefix_utf8_bytes"}
	if requirement.MinimumEffectiveTokens > 0 {
		refs = append(refs, "device_fingerprint_v2.context")
	}
	if *report.ContextTasks.VerifiedPrefixBytes >= *requirement.MinimumUsableContextBytes {
		return RequirementResult{ID: id, State: RequirementEstablished, Observed: &observed,
			Unit: analysis.UnitBytes, Reason: "verified usable context clears the declared minimum",
			EvidenceRefs: refs}
	}
	return RequirementResult{ID: id, State: RequirementDisproven, Observed: &observed,
		Unit: analysis.UnitBytes, Reason: "verified usable context is below the declared minimum",
		EvidenceRefs: refs}
}

func evaluatePerformance(report analysis.Report, id string, requirement PerformanceRequirement) RequirementResult {
	observation, claim := performanceObservation(report.Performance, requirement.Metric)
	if observation.Estimate == nil {
		return unresolvedRequirement(id, "the performance observation is unavailable",
			[]string{string(requirement.Metric)}, performanceAction(requirement.Metric))
	}
	if observation.Status == analysis.StatusDescriptiveOnly {
		return blockedRequirement(id, "the performance observation is descriptive only", "analysis.performance."+string(requirement.Metric))
	}
	if !analysis.Supports(observation, claim) {
		// A positive cached-token count is contamination of a timing that
		// claimed to be uncached. Unknown cache is a different gap: the
		// receipt is missing, so the requirement stays unresolved.
		if failedUncachedSeal(report, requirement.Metric) {
			return failedSealRequirement(id, requirement.Metric)
		}
		return unresolvedRequirement(id, "the observation does not support the requested latency or throughput state",
			[]string{string(claim)}, performanceAction(requirement.Metric))
	}
	estimand := requirement.resolvedEstimand()
	if low, high, ok := performanceIntervalForEstimand(observation, estimand); ok {
		state, reason := compareInterval(requirement.Metric, estimand, low, high, requirement.AtLeast, requirement.AtMost)
		outcome := RequirementResult{ID: id, State: state, Estimand: estimand,
			Observed: cloneFloat64(observation.Estimate),
			Unit:     observation.Unit, IntervalLow: &low, IntervalHigh: &high, Reason: reason,
			EvidenceRefs: []string{"analysis.performance." + string(requirement.Metric)}}
		if state == RequirementUnresolved {
			outcome.Missing = []string{"enough performance evidence to resolve the declared bound"}
			outcome.NextAction = performanceAction(requirement.Metric)
		}
		return outcome
	}
	if estimand == EstimandNextRequest {
		return RequirementResult{
			ID: id, State: RequirementUnresolved, Estimand: estimand,
			Observed: cloneFloat64(observation.Estimate), Unit: observation.Unit,
			Reason:       fmt.Sprintf("next-request %s prediction interval requires at least 2 repeated observations with finite spread", requirement.Metric),
			EvidenceRefs: []string{"analysis.performance." + string(requirement.Metric)},
			Missing:      []string{"at least 2 repeated performance observations"},
			NextAction:   performanceAction(requirement.Metric),
		}
	}
	state, reason := compareMeanPointBound(requirement.Metric, *observation.Estimate, requirement.AtLeast, requirement.AtMost)
	return RequirementResult{ID: id, State: state, Estimand: estimand, Observed: cloneFloat64(observation.Estimate),
		Unit: observation.Unit, Reason: reason,
		EvidenceRefs: []string{"analysis.performance." + string(requirement.Metric)}}
}

func performanceIntervalForEstimand(observation analysis.PerformanceObservation, estimand PerformanceEstimand) (float64, float64, bool) {
	if observation.Estimate == nil || observation.SD == nil || observation.SampleCount < 2 {
		return 0, 0, false
	}
	n := float64(observation.SampleCount)
	tCrit := stats.TCrit975(n - 1)
	var scale float64
	if estimand == EstimandNextRequest {
		scale = math.Sqrt(1 + 1/n)
	} else {
		scale = 1 / math.Sqrt(n)
	}
	margin := tCrit * *observation.SD * scale
	return math.Max(0, *observation.Estimate-margin), *observation.Estimate + margin, true
}

func estimandLabel(metric PerformanceMetric, estimand PerformanceEstimand) string {
	if estimand == EstimandNextRequest {
		return fmt.Sprintf("next-request %s prediction", metric)
	}
	return fmt.Sprintf("mean %s", metric)
}

func compareMeanPointBound(metric PerformanceMetric, observed float64, atLeast, atMost *float64) (RequirementState, string) {
	state, base := compareBound(observed, atLeast, atMost)
	return state, fmt.Sprintf("mean %s, %s", metric, base)
}

func compareInterval(metric PerformanceMetric, estimand PerformanceEstimand, low, high float64, atLeast, atMost *float64) (RequirementState, string) {
	prefix := estimandLabel(metric, estimand)
	if atLeast != nil {
		switch {
		case low >= *atLeast:
			return RequirementEstablished,
				fmt.Sprintf("%s, 95%% lower bound %.4g clears minimum %.4g", prefix, low, *atLeast)
		case high < *atLeast:
			return RequirementDisproven,
				fmt.Sprintf("%s, 95%% upper bound %.4g is below minimum %.4g", prefix, high, *atLeast)
		default:
			return RequirementUnresolved,
				fmt.Sprintf("%s, 95%% interval [%.4g, %.4g] crosses minimum %.4g", prefix, low, high, *atLeast)
		}
	}
	switch {
	case high <= *atMost:
		return RequirementEstablished,
			fmt.Sprintf("%s, 95%% upper bound %.4g is within maximum %.4g", prefix, high, *atMost)
	case low > *atMost:
		return RequirementDisproven,
			fmt.Sprintf("%s, 95%% lower bound %.4g exceeds maximum %.4g", prefix, low, *atMost)
	default:
		return RequirementUnresolved,
			fmt.Sprintf("%s, 95%% interval [%.4g, %.4g] crosses maximum %.4g", prefix, low, high, *atMost)
	}
}

func performanceObservation(performance analysis.Performance, metric PerformanceMetric) (analysis.PerformanceObservation, analysis.SupportClaim) {
	switch metric {
	case MetricDecodeTPS:
		return performance.DecodeTPS, analysis.ClaimObservedDecode
	case MetricPrefillTPS:
		return performance.PrefillTPS, analysis.ClaimUncachedPrefill
	case MetricLoadedTTFT:
		return performance.TTFTSeconds, analysis.ClaimLoadedUncachedTTFT
	default:
		return performance.TTFTSeconds, analysis.ClaimObservedRequestTTFT
	}
}

func evaluateCapacity(report analysis.Report, id string, requirement CapacityRequirement) RequirementResult {
	// The memory probe can run at a different window from the battery.
	// Do not transfer its capacity verdict to another requested allocation.
	resident := report.Capacity.Resident
	if resident != nil && requirement.RequestedContext > 0 && resident.RequestedContext != requirement.RequestedContext {
		return unresolvedRequirement(id,
			fmt.Sprintf("resident allocation was measured at %d tokens, not required %d", resident.RequestedContext, requirement.RequestedContext),
			[]string{"exact-context allocation at the required context"}, capacityAction(requirement.RequestedContext))
	}
	if report.Capacity.PressureFailure {
		return RequirementResult{ID: id, State: RequirementDisproven, Reason: report.Capacity.PagingReason, EvidenceRefs: []string{"analysis.capacity.pressure_failure"}}
	}
	if report.Capacity.Paged && !requirement.AllowPaged {
		detail := "paging observed. Set allow_paged to permit paged execution"
		if report.Capacity.PagingReason != "" {
			detail = "paging observed. " + report.Capacity.PagingReason + ". Set allow_paged to permit paged execution"
		}
		return RequirementResult{
			ID:           id,
			State:        RequirementDisproven,
			Reason:       detail,
			EvidenceRefs: []string{"analysis.capacity.paged"},
		}
	}
	if resident == nil || resident.Estimate == nil {
		return unresolvedRequirement(id, "exact-context resident allocation is unavailable",
			[]string{"runtime allocation receipt"}, capacityAction(requirement.RequestedContext))
	}
	if resident.Status == analysis.StatusDescriptiveOnly {
		return blockedRequirement(id, "resident allocation is descriptive only", "analysis.capacity.resident")
	}
	if !residentSupports(resident, analysis.ClaimExactContextResidentBytes) {
		return unresolvedRequirement(id, "resident allocation does not support an exact-context claim",
			[]string{string(analysis.ClaimExactContextResidentBytes)}, capacityAction(requirement.RequestedContext))
	}
	observed := float64(*resident.Estimate)
	maximum := maximumResidentBytes(requirement)
	if *resident.Estimate <= maximum {
		return RequirementResult{ID: id, State: RequirementEstablished, Observed: &observed,
			Unit: analysis.UnitBytes, Reason: "exact-context resident allocation is within the declared maximum",
			EvidenceRefs: []string{"analysis.capacity.resident"}}
	}
	return RequirementResult{ID: id, State: RequirementDisproven, Observed: &observed,
		Unit: analysis.UnitBytes, Reason: "exact-context resident allocation exceeds the declared maximum",
		EvidenceRefs: []string{"analysis.capacity.resident"}}
}

func configurationFrom(result *record.Record, report analysis.Report) (ConfigurationUnderTest, error) {
	if result == nil || result.Manifest == nil {
		return ConfigurationUnderTest{}, errors.New("sealed manifest is unavailable")
	}
	identity := result.Manifest.Model
	configuration := ConfigurationUnderTest{
		Schema: ConfigurationSchema, RequestedModel: identity.Requested, ResolvedModel: identity.Resolved,
		ArtifactKind: identity.Kind, ArtifactBinding: identity.Binding,
		Backend: identity.Backend, Runtime: identity.Runtime,
		Quant: result.ModelMeta.Details.QuantizationLevel, Family: result.ModelMeta.Details.Family,
		ParameterSize:    result.ModelMeta.Details.ParameterSize,
		RequestedContext: report.Context.Requested, EffectiveContext: cloneInt(report.Context.Effective),
		ContextState: report.Context.State,
	}
	if identity.ContentAddressed {
		configuration.ArtifactDigest = identity.Value
	}
	if key, err := result.ComparableDeviceKey(); err == nil {
		configuration.ComparabilityKey = key
	}
	if report.Capacity.Placement != nil {
		placement := *report.Capacity.Placement
		placement.EffectiveContext = cloneInt(report.Capacity.Placement.EffectiveContext)
		placement.Supports = append([]analysis.SupportClaim(nil), report.Capacity.Placement.Supports...)
		configuration.Placement = &placement
	}
	configuration.ServingLoopCount = cloneInt(result.Manifest.ServingLoopCount)
	configuration.RecurrentKVCacheMode = result.Manifest.RecurrentKVCacheMode
	digest, err := digest("fitr.configuration.v1", configuration)
	if err != nil {
		return ConfigurationUnderTest{}, err
	}
	configuration.ID = digest
	return configuration, nil
}

// LoopObservation describes the serving loop identity. It is not part of the
// configuration digest. An absent observation stays unobserved and is not
// filled from a file default.
func (c ConfigurationUnderTest) LoopObservation() string {
	return record.ServingLoopText(c.ServingLoopCount, c.RecurrentKVCacheMode)
}

// OneConfiguration reports whether two derived identities are one
// configuration. Ranking uses this identity. Different serving loop counts
// or cache modes are not one configuration. Two results that both left the
// loop unobserved can still share an identity, and that identity does not
// claim a file-declared loop count.
func OneConfiguration(a, b ConfigurationUnderTest) bool {
	return a.ID != "" && a.ID == b.ID
}

func compareBound(observed float64, atLeast, atMost *float64) (RequirementState, string) {
	if atLeast != nil {
		if observed >= *atLeast {
			return RequirementEstablished, fmt.Sprintf("observed %.4g clears minimum %.4g", observed, *atLeast)
		}
		return RequirementDisproven, fmt.Sprintf("observed %.4g is below minimum %.4g", observed, *atLeast)
	}
	if observed <= *atMost {
		return RequirementEstablished, fmt.Sprintf("observed %.4g is within maximum %.4g", observed, *atMost)
	}
	return RequirementDisproven, fmt.Sprintf("observed %.4g exceeds maximum %.4g", observed, *atMost)
}

func aggregateState(results []RequirementResult) EvaluationState {
	state := DecisionEligible
	for _, result := range results {
		switch result.State {
		case RequirementDisproven:
			return DecisionIneligible
		case RequirementUnresolved, RequirementBlocked:
			state = DecisionUnresolved
		}
	}
	return state
}

func selectNextAction(results []RequirementResult) *Action {
	bestPriority := int(^uint(0) >> 1)
	var best *Action
	for _, result := range results {
		if (result.State != RequirementUnresolved && result.State != RequirementBlocked) || result.NextAction == nil {
			continue
		}
		priority := actionPriority(result.NextAction.Code)
		if priority < bestPriority {
			actionCopy := *result.NextAction
			actionCopy.Argv = append([]string(nil), result.NextAction.Argv...)
			best, bestPriority = &actionCopy, priority
		}
	}
	return best
}

func actionPriority(code string) int {
	switch code {
	case "verify_effective_context", "measure_exact_context_capacity":
		return 10
	case "probe_capability", "verify_capability_protocol", "collect_behavior_evidence":
		return 20
	case "measure_performance_state":
		return 30
	case "confirm_candidate":
		return 40
	default:
		return 100
	}
}

// StrongerNextAction reports whether candidate is collected before current.
// The order is the one selectNextAction already uses inside one evaluation.
// An action without argv is not a copyable command. Equal rank keeps current
// so a tie stays with the earlier candidate. This does not decide eligibility.
func StrongerNextAction(current, candidate *Action) bool {
	if candidate == nil || len(candidate.Argv) == 0 {
		return false
	}
	if current == nil || len(current.Argv) == 0 {
		return true
	}
	return actionPriority(candidate.Code) < actionPriority(current.Code)
}

func blockedRequirement(id, reason, evidenceRef string) RequirementResult {
	return RequirementResult{ID: id, State: RequirementBlocked, Reason: reason,
		EvidenceRefs: []string{evidenceRef}, Missing: []string{"claimable evidence"}}
}

func unresolvedRequirement(id, reason string, missing []string, action *Action) RequirementResult {
	return RequirementResult{ID: id, State: RequirementUnresolved, Reason: reason,
		Missing: append([]string(nil), missing...), NextAction: action}
}

func behaviorAction(need string) *Action {
	return &Action{Code: "collect_behavior_evidence", Experiment: "behavior",
		Argv:   []string{"fitr", "run", currentModelPlaceholder},
		Reason: "collect planned observations for " + need + " under the same configuration"}
}

func failedUncachedSeal(report analysis.Report, metric PerformanceMetric) bool {
	var code analysis.GapCode
	switch metric {
	case MetricPrefillTPS:
		code = analysis.GapPrefillCacheHit
	case MetricLoadedTTFT:
		code = analysis.GapTTFTCacheHit
	default:
		return false
	}
	for _, gap := range report.Gaps {
		if gap.Code == code {
			return true
		}
	}
	return false
}

func failedSealRequirement(id string, metric PerformanceMetric) RequirementResult {
	result := blockedRequirement(id, "uncached timing seal failed: cached prompt tokens were observed",
		"analysis.performance."+string(metric))
	action := performanceAction(metric)
	action.Reason = "repeat the measurement; a nonzero cached-token count failed the uncached timing seal"
	result.NextAction = action
	return result
}

func performanceAction(metric PerformanceMetric) *Action {
	return &Action{Code: "measure_performance_state", Experiment: "performance",
		Argv:   []string{"fitr", "run", currentModelPlaceholder},
		Reason: "measure the exact performance state required by " + string(metric)}
}

func capacityAction(context int) *Action {
	action := &Action{Code: "measure_exact_context_capacity", Experiment: "context",
		Argv:   []string{"fitr", "run", currentModelPlaceholder},
		Reason: "measure runtime allocation at the required context"}
	// Ordinary run uses a separate 32K probe. A context experiment
	// requires a second point chosen by the operator.
	if context > 0 && context != 32768 {
		action.Argv = []string{"fitr", "experiment", "context", "--help"}
		action.Reason = fmt.Sprintf("include %d and another context on a runtime that reports allocation, such as Ollama", context)
	}
	return action
}

func contextTiersAction() *Action {
	return &Action{
		Code:       "measure_usable_context_quality",
		Experiment: "context_quality",
		Argv:       []string{"fitr", "run", currentModelPlaceholder, "--context-tiers", "2048,8192,32768"},
		Reason:     "measure usable context quality scorecard with declared tiers",
	}
}

func maximumResidentBytes(requirement CapacityRequirement) int64 {
	if requirement.MaximumResidentBytes > 0 {
		return requirement.MaximumResidentBytes
	}
	return int64(requirement.MaximumResidentGB * 1024 * 1024 * 1024)
}

func capabilityRank(support score.CapabilitySupport) int {
	switch support {
	case score.CapabilityProtocolVerified:
		return 2
	case score.CapabilityDeclared:
		return 1
	default:
		return 0
	}
}

func residentSupports(observation *analysis.ResidentObservation, claim analysis.SupportClaim) bool {
	if observation == nil {
		return false
	}
	for _, supported := range observation.Supports {
		if supported == claim {
			return true
		}
	}
	return false
}

func digest(domain string, value any) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	_, _ = hash.Write([]byte(domain))
	_, _ = hash.Write([]byte{0})
	_, _ = hash.Write(encoded)
	return "sha256:" + hex.EncodeToString(hash.Sum(nil)), nil
}

func stringInSlice(values []string, target string) bool {
	for _, value := range values {
		if strings.EqualFold(strings.TrimSpace(value), strings.TrimSpace(target)) {
			return true
		}
	}
	return false
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" && !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	sort.Strings(out)
	return out
}

func cloneInt(value *int) *int {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func cloneFloat64(value *float64) *float64 {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func float64Pointer(value float64) *float64 { return &value }
