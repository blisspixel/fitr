package experiment

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"

	"github.com/blisspixel/fitr/internal/stats"
	"github.com/blisspixel/fitr/internal/strictjson"
)

const (
	DecodingPlanSchema              = "fitr.experiment.decoding.plan.v1"
	DecodingReportSchema            = "fitr.experiment.decoding.report.v1"
	DecodingConditionUnconstrained  = "unconstrained"
	DecodingConditionConstrained    = "constrained"
	DecodingOrderUnconstrainedFirst = "unconstrained_first"
	DecodingOrderConstrainedFirst   = "constrained_first"
	GrammarSupportSupported         = "supported"
	GrammarSupportUnsupported       = "unsupported"
	DecodingStatusCompleted         = "completed"
	DecodingStatusUnsupported       = "capability_unsupported"
	maxDecodingTasks                = 64
	maxDecodingReportBytes          = 1 << 20
)

type DecodingTaskPlan struct {
	TaskID       string `json:"task_id"`
	PromptSHA256 string `json:"prompt_sha256"`
	SchemaSHA256 string `json:"schema_sha256"`
	Order        string `json:"order"`
}

type DecodingPlan struct {
	Schema            string               `json:"schema"`
	PlanSHA256        string               `json:"plan_sha256"`
	ExploratoryOnly   bool                 `json:"exploratory_only"`
	ServerBuildSHA256 string               `json:"server_build_sha256"`
	ArtifactDigest    string               `json:"artifact_digest"`
	Context           int                  `json:"context"`
	GrammarSupport    string               `json:"grammar_support"`
	Sampling          PromptRenderSampling `json:"sampling"`
	VerifierDigest    string               `json:"verifier_digest"`
	Seed              uint64               `json:"seed"`
	Tasks             []DecodingTaskPlan   `json:"tasks"`
}

type DecodingObservation struct {
	TaskID               string  `json:"task_id"`
	Condition            string  `json:"condition"`
	OrderIndex           int     `json:"order_index"`
	SyntaxValid          bool    `json:"syntax_valid"`
	SemanticPass         bool    `json:"semantic_pass"`
	DecodeTPS            float64 `json:"decode_tps"`
	Truncated            bool    `json:"truncated"`
	Outcome              string  `json:"outcome"`
	ReasoningDisposition string  `json:"reasoning_disposition,omitempty"`
	VerifierDigest       string  `json:"verifier_digest"`
	Reason               string  `json:"reason,omitempty"`
}

type DecodingConditionSummary struct {
	Condition                       string `json:"condition"`
	Total                           int    `json:"total"`
	SyntaxValid                     int    `json:"syntax_valid"`
	SemanticPass                    int    `json:"semantic_pass"`
	SyntaxValidButSemanticallyWrong int    `json:"syntax_valid_but_semantically_wrong"`
	Truncated                       int    `json:"truncated"`
	Errors                          int    `json:"errors"`
	Unavailable                     int    `json:"unavailable"`
	Inconclusive                    int    `json:"inconclusive"`
}

type DecodingPairedSummary struct {
	PairedTasks                        int                    `json:"paired_tasks"`
	BothSyntaxValid                    int                    `json:"both_syntax_valid"`
	BothSyntaxInvalid                  int                    `json:"both_syntax_invalid"`
	UnconstrainedOnlySyntaxValid       int                    `json:"unconstrained_only_syntax_valid"`
	ConstrainedOnlySyntaxValid         int                    `json:"constrained_only_syntax_valid"`
	SyntaxMcNemarPExact                float64                `json:"syntax_mcnemar_p_exact"`
	SyntaxMcNemarPMid                  float64                `json:"syntax_mcnemar_p_mid"`
	SyntaxMcNemarSeparable             bool                   `json:"syntax_mcnemar_separable"`
	BothSemanticPass                   int                    `json:"both_semantic_pass"`
	BothSemanticFail                   int                    `json:"both_semantic_fail"`
	UnconstrainedOnlySemanticPass      int                    `json:"unconstrained_only_semantic_pass"`
	ConstrainedOnlySemanticPass        int                    `json:"constrained_only_semantic_pass"`
	SemanticMcNemarPExact              float64                `json:"semantic_mcnemar_p_exact"`
	SemanticMcNemarPMid                float64                `json:"semantic_mcnemar_p_mid"`
	SemanticMcNemarSeparable           bool                   `json:"semantic_mcnemar_separable"`
	SyntaxRepairedButSemanticallyWrong int                    `json:"syntax_repaired_but_semantically_wrong"`
	DecodeCrossover                    *stats.CrossoverResult `json:"decode_crossover,omitempty"`
	DecodePermutationP                 *float64               `json:"decode_permutation_p,omitempty"`
	DecodePermutationSeparable         bool                   `json:"decode_permutation_separable,omitempty"`
	DecodeHodgesLehmann                *float64               `json:"decode_hodges_lehmann,omitempty"`
}

type DecodingReport struct {
	Schema        string                   `json:"schema"`
	Plan          DecodingPlan             `json:"plan"`
	Observations  []DecodingObservation    `json:"observations"`
	Unconstrained DecodingConditionSummary `json:"unconstrained"`
	Constrained   DecodingConditionSummary `json:"constrained"`
	Paired        *DecodingPairedSummary   `json:"paired,omitempty"`
	Status        string                   `json:"status"`
	Summary       string                   `json:"summary"`
}

// NewDecodingPlan seals a counterbalanced paired grammar-constrained versus
// unconstrained decoding plan (#231) without storing raw prompts or outputs.
func NewDecodingPlan(input DecodingPlan) (DecodingPlan, error) {
	if err := validateDecodingHeader(&input); err != nil {
		return DecodingPlan{}, err
	}
	if len(input.Tasks) == 0 || len(input.Tasks) > maxDecodingTasks {
		return DecodingPlan{}, fmt.Errorf("decoding plan requires 1 to %d tasks", maxDecodingTasks)
	}
	orders := counterbalanceOrders(len(input.Tasks), input.Seed, DecodingOrderUnconstrainedFirst, DecodingOrderConstrainedFirst)
	tasks := make([]DecodingTaskPlan, len(input.Tasks))
	seen := make(map[string]bool, len(input.Tasks))
	for i, task := range input.Tasks {
		if err := validateDecodingTask(&task, seen); err != nil {
			return DecodingPlan{}, err
		}
		if task.Order == "" {
			task.Order = orders[i]
		} else if task.Order != orders[i] {
			return DecodingPlan{}, errors.New("decoding task order disagrees with sealed seed")
		}
		tasks[i] = task
	}
	plan := input
	plan.Schema = DecodingPlanSchema
	plan.PlanSHA256 = ""
	plan.Tasks = tasks
	digest, err := factorDigest("decoding_plan", plan)
	if err != nil {
		return DecodingPlan{}, err
	}
	plan.PlanSHA256 = digest
	return plan, nil
}

func validateDecodingHeader(p *DecodingPlan) error {
	if !p.ExploratoryOnly {
		return errors.New("decoding v1 plans must stay exploratory_only=true")
	}
	for _, pair := range []struct{ name, val string }{
		{"server_build_sha256", p.ServerBuildSHA256},
		{"artifact_digest", p.ArtifactDigest},
		{"verifier_digest", p.VerifierDigest},
	} {
		if !sha256DigestPattern.MatchString(pair.val) {
			return fmt.Errorf("invalid %s", pair.name)
		}
	}
	if p.Context <= 0 || p.Context > maximumContextTokens {
		return errors.New("context must be between 1 and maximum context tokens")
	}
	switch p.GrammarSupport {
	case GrammarSupportSupported, GrammarSupportUnsupported:
	default:
		return errors.New("grammar_support must be supported or unsupported")
	}
	return validatePromptRenderSampling(p.Sampling, p.Context)
}

func validateDecodingTask(task *DecodingTaskPlan, seen map[string]bool) error {
	task.TaskID = strings.TrimSpace(task.TaskID)
	if task.TaskID == "" || seen[task.TaskID] {
		return errors.New("task_id must be non-empty and unique")
	}
	seen[task.TaskID] = true
	if !sha256DigestPattern.MatchString(task.PromptSHA256) || !sha256DigestPattern.MatchString(task.SchemaSHA256) {
		return errors.New("decoding task requires prompt_sha256 and schema_sha256")
	}
	return nil
}

func (p DecodingPlan) validSeal() bool {
	if p.Schema != DecodingPlanSchema {
		return false
	}
	rebuilt, err := NewDecodingPlan(p)
	return err == nil && rebuilt.PlanSHA256 == p.PlanSHA256
}

// NewDecodingReport validates a sealed plan and its counterbalanced decoding
// observations, separating syntax compliance from semantic accuracy.
func NewDecodingReport(plan DecodingPlan, observations []DecodingObservation) (DecodingReport, error) {
	if !plan.validSeal() {
		return DecodingReport{}, errors.New("decoding plan seal is invalid")
	}
	uncSum := DecodingConditionSummary{Condition: DecodingConditionUnconstrained}
	conSum := DecodingConditionSummary{Condition: DecodingConditionConstrained}
	if plan.GrammarSupport == GrammarSupportUnsupported {
		return unsupportedDecodingReport(plan, observations, uncSum, conSum)
	}
	if len(observations) != 2*len(plan.Tasks) {
		return DecodingReport{}, errors.New("decoding observations do not match planned cell count")
	}
	cleanObs := make([]DecodingObservation, len(observations))
	for i, obs := range observations {
		task := plan.Tasks[i/2]
		wantCond := expectedDecodingCondition(task.Order, i%2)
		if err := validateDecodingObservation(obs, task, plan, i+1, wantCond); err != nil {
			return DecodingReport{}, err
		}
		cleanObs[i] = obs
		accumulateDecodingCell(decodingTargetSummary(wantCond, &uncSum, &conSum), obs)
	}
	paired := summarizePairedDecoding(plan.Tasks, cleanObs)
	return DecodingReport{
		Schema:        DecodingReportSchema,
		Plan:          plan,
		Observations:  cleanObs,
		Unconstrained: uncSum,
		Constrained:   conSum,
		Paired:        paired,
		Status:        DecodingStatusCompleted,
		Summary:       formatDecodingSummary(uncSum, conSum, paired),
	}, nil
}

func unsupportedDecodingReport(plan DecodingPlan, observations []DecodingObservation, uncSum, conSum DecodingConditionSummary) (DecodingReport, error) {
	for _, obs := range observations {
		if obs.Condition == DecodingConditionConstrained {
			return DecodingReport{}, errors.New("endpoint does not support native grammar-constrained decoding")
		}
	}
	if len(observations) > 0 {
		return DecodingReport{}, errors.New("unsupported decoding plan must record no constrained or partial cell sequence")
	}
	return DecodingReport{
		Schema:        DecodingReportSchema,
		Plan:          plan,
		Observations:  []DecodingObservation{},
		Unconstrained: uncSum,
		Constrained:   conSum,
		Status:        DecodingStatusUnsupported,
		Summary:       "grammar-constrained decoding is unsupported and unmeasured on this endpoint",
	}, nil
}

func expectedDecodingCondition(order string, slot int) string {
	if (order == DecodingOrderUnconstrainedFirst && slot == 0) || (order == DecodingOrderConstrainedFirst && slot == 1) {
		return DecodingConditionUnconstrained
	}
	return DecodingConditionConstrained
}

func validateDecodingObservation(obs DecodingObservation, task DecodingTaskPlan, plan DecodingPlan, orderIdx int, wantCond string) error {
	if obs.TaskID != task.TaskID || obs.Condition != wantCond || obs.OrderIndex != orderIdx {
		return errors.New("decoding observation violates sealed task or counterbalanced order")
	}
	if obs.VerifierDigest != plan.VerifierDigest {
		return errors.New("decoding observation verifier digest differs from sealed plan")
	}
	if math.IsNaN(obs.DecodeTPS) || math.IsInf(obs.DecodeTPS, 0) || obs.DecodeTPS < 0 {
		return errors.New("invalid decoding decode_tps")
	}
	if !slices.Contains([]string{"pass", "fail", "inconclusive", "error", "skipped", "unavailable"}, obs.Outcome) {
		return errors.New("invalid decoding outcome")
	}
	if obs.SemanticPass && !obs.SyntaxValid {
		return errors.New("semantic pass requires syntax_valid=true")
	}
	if (obs.Outcome == "pass") != obs.SemanticPass {
		return errors.New("outcome disagrees with semantic_pass")
	}
	if (obs.Outcome == "error" || obs.Outcome == "skipped" || obs.Outcome == "unavailable") &&
		(obs.SyntaxValid || obs.SemanticPass || obs.DecodeTPS != 0) {
		return errors.New("non-completed outcome cannot report syntax, semantic, or speed metrics")
	}
	switch obs.ReasoningDisposition {
	case "", "thinking_budget_starvation", "unclosed_thinking_trace", "thinking_loop_degeneracy":
	default:
		return fmt.Errorf("unsupported decoding reasoning_disposition %q", obs.ReasoningDisposition)
	}
	if len(obs.Reason) > 256 || strings.ContainsAny(obs.Reason, "\r\n\x00") {
		return errors.New("decoding reason exceeds bounds or contains control characters")
	}
	return nil
}

func decodingTargetSummary(cond string, uncSum, conSum *DecodingConditionSummary) *DecodingConditionSummary {
	if cond == DecodingConditionConstrained {
		return conSum
	}
	return uncSum
}

func accumulateDecodingCell(sum *DecodingConditionSummary, obs DecodingObservation) {
	sum.Total++
	if obs.Truncated {
		sum.Truncated++
	}
	if obs.SyntaxValid {
		sum.SyntaxValid++
		if obs.Outcome == "fail" && !obs.SemanticPass {
			sum.SyntaxValidButSemanticallyWrong++
		}
	}
	switch obs.Outcome {
	case "pass":
		sum.SemanticPass++
	case "fail":
	case "error", "skipped":
		sum.Errors++
	case "unavailable":
		sum.Unavailable++
	case "inconclusive":
		sum.Inconclusive++
	}
}

func summarizePairedDecoding(tasks []DecodingTaskPlan, cleanObs []DecodingObservation) *DecodingPairedSummary {
	var paired DecodingPairedSummary
	var diffs, abDiffs, baDiffs []float64
	for i, task := range tasks {
		unc, con := pairedDecodingPair(cleanObs[2*i], cleanObs[2*i+1])
		if !decodingCleanCompleted(unc) || !decodingCleanCompleted(con) {
			continue
		}
		recordPairedDecodingCell(&paired, task.Order, unc, con, &diffs, &abDiffs, &baDiffs)
	}
	if paired.PairedTasks == 0 {
		return nil
	}
	paired.SyntaxMcNemarPExact, paired.SyntaxMcNemarPMid, paired.SyntaxMcNemarSeparable =
		stats.McNemarExact(paired.UnconstrainedOnlySyntaxValid, paired.ConstrainedOnlySyntaxValid)
	paired.SemanticMcNemarPExact, paired.SemanticMcNemarPMid, paired.SemanticMcNemarSeparable =
		stats.McNemarExact(paired.UnconstrainedOnlySemanticPass, paired.ConstrainedOnlySemanticPass)
	attachDecodingSpeedStats(&paired, diffs, abDiffs, baDiffs)
	return &paired
}

func recordPairedDecodingCell(paired *DecodingPairedSummary, order string, unc, con DecodingObservation, diffs, abDiffs, baDiffs *[]float64) {
	paired.PairedTasks++
	recordSyntaxConcordance(paired, unc.SyntaxValid, con.SyntaxValid)
	recordSemanticConcordance(paired, unc.SemanticPass, con.SemanticPass)
	if !unc.SyntaxValid && con.SyntaxValid && !con.SemanticPass {
		paired.SyntaxRepairedButSemanticallyWrong++
	}
	if unc.DecodeTPS > 0 && con.DecodeTPS > 0 {
		diff := con.DecodeTPS - unc.DecodeTPS
		*diffs = append(*diffs, diff)
		if order == DecodingOrderUnconstrainedFirst {
			*abDiffs = append(*abDiffs, diff)
		} else {
			*baDiffs = append(*baDiffs, diff)
		}
	}
}

func recordSyntaxConcordance(p *DecodingPairedSummary, uncValid, conValid bool) {
	switch {
	case uncValid && conValid:
		p.BothSyntaxValid++
	case !uncValid && !conValid:
		p.BothSyntaxInvalid++
	case uncValid && !conValid:
		p.UnconstrainedOnlySyntaxValid++
	default:
		p.ConstrainedOnlySyntaxValid++
	}
}

func recordSemanticConcordance(p *DecodingPairedSummary, uncPass, conPass bool) {
	switch {
	case uncPass && conPass:
		p.BothSemanticPass++
	case !uncPass && !conPass:
		p.BothSemanticFail++
	case uncPass && !conPass:
		p.UnconstrainedOnlySemanticPass++
	default:
		p.ConstrainedOnlySemanticPass++
	}
}

func attachDecodingSpeedStats(p *DecodingPairedSummary, diffs, abDiffs, baDiffs []float64) {
	if xo, ok := stats.CrossoverAnalysis(abDiffs, baDiffs); ok {
		p.DecodeCrossover = &xo
	}
	if hl, ok := stats.HodgesLehmann(diffs); ok {
		p.DecodeHodgesLehmann = &hl
	}
	if len(diffs) > 0 {
		permP, sep := stats.ExactPairedPermutation(diffs)
		p.DecodePermutationP = &permP
		p.DecodePermutationSeparable = sep
	}
}

func pairedDecodingPair(a, b DecodingObservation) (unc, con DecodingObservation) {
	if a.Condition == DecodingConditionUnconstrained {
		return a, b
	}
	return b, a
}

func decodingCleanCompleted(obs DecodingObservation) bool {
	return obs.Outcome == "pass" || obs.Outcome == "fail"
}

func formatDecodingSummary(uncSum, conSum DecodingConditionSummary, paired *DecodingPairedSummary) string {
	base := fmt.Sprintf("decoding unconstrained syntax=%d/%d semantic=%d/%d; constrained syntax=%d/%d semantic=%d/%d",
		uncSum.SyntaxValid, uncSum.Total, uncSum.SemanticPass, uncSum.Total,
		conSum.SyntaxValid, conSum.Total, conSum.SemanticPass, conSum.Total)
	if paired != nil && paired.SyntaxRepairedButSemanticallyWrong > 0 {
		return fmt.Sprintf("%s (%d task(s) achieved valid syntax under constraint while remaining semantically wrong; syntax compliance never proves semantic accuracy)",
			base, paired.SyntaxRepairedButSemanticallyWrong)
	}
	return base
}

// ReplayDecodingReport strictly decodes and rebuilds a saved decoding report,
// rejecting corrupted plans, duplicate JSON keys, or mismatched summaries.
func ReplayDecodingReport(raw []byte) (DecodingReport, error) {
	if len(raw) > maxDecodingReportBytes {
		return DecodingReport{}, fmt.Errorf("decoding report exceeds %d bytes", maxDecodingReportBytes)
	}
	var saved DecodingReport
	if err := strictjson.UnmarshalExact(raw, &saved); err != nil {
		return DecodingReport{}, err
	}
	if saved.Schema != DecodingReportSchema {
		return DecodingReport{}, errors.New("unsupported decoding report schema")
	}
	rebuilt, err := NewDecodingReport(saved.Plan, saved.Observations)
	if err != nil {
		return DecodingReport{}, err
	}
	if !reflect.DeepEqual(rebuilt, saved) {
		return DecodingReport{}, errors.New("stored decoding report disagrees with sealed observations")
	}
	return rebuilt, nil
}
