package experiment

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"reflect"
	"sort"
	"strings"

	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/openaicompat"
	"github.com/blisspixel/fitr/internal/stats"
	"github.com/blisspixel/fitr/internal/strictjson"
)

// ClassifyToolRouteError maps a live route invocation error into a privacy-safe
// observation outcome and fault class. Route faults and missing routes stay
// strictly separate from model quality failures.
func ClassifyToolRouteError(err error) (outcome, faultClass string) {
	if err == nil {
		return "", ""
	}
	if eval.DeclinesTools(err) {
		return ToolRouteOutcomeUnsupported, ""
	}
	var apiErr *openaicompat.APIError
	if errors.As(err, &apiErr) {
		if apiErr.StatusCode == http.StatusNotFound ||
			apiErr.StatusCode == http.StatusMethodNotAllowed ||
			apiErr.StatusCode == http.StatusNotImplemented {
			return ToolRouteOutcomeUnsupported, ""
		}
		return ToolRouteOutcomeRouteFault, ToolRouteFaultHTTP
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return ToolRouteOutcomeRouteFault, ToolRouteFaultTimeout
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return ToolRouteOutcomeRouteFault, ToolRouteFaultTimeout
	}
	lower := strings.ToLower(err.Error())
	if looksLikeMissingRouteHTTP(lower) {
		return ToolRouteOutcomeUnsupported, ""
	}
	return ToolRouteOutcomeRouteFault, classifyToolRouteFaultText(lower)
}

func looksLikeMissingRouteHTTP(lower string) bool {
	return strings.Contains(lower, " 404:") ||
		strings.Contains(lower, " 405:") ||
		strings.Contains(lower, " 501:") ||
		strings.Contains(lower, "http 404") ||
		strings.Contains(lower, "http 405") ||
		strings.Contains(lower, "http 501")
}

func classifyToolRouteFaultText(lower string) string {
	switch {
	case strings.Contains(lower, "timeout") || strings.Contains(lower, "deadline exceeded"):
		return ToolRouteFaultTimeout
	case strings.Contains(lower, "before [done]") ||
		strings.Contains(lower, "before a terminal frame") ||
		strings.Contains(lower, "dropped stream frame") ||
		strings.Contains(lower, "unexpected eof"):
		return ToolRouteFaultStreamTruncated
	case strings.Contains(lower, "sse") || strings.Contains(lower, "chat stream"):
		if strings.Contains(lower, "after [done]") ||
			strings.Contains(lower, "after the terminal frame") ||
			strings.Contains(lower, "protocol limits") ||
			strings.Contains(lower, "conflicting") ||
			strings.Contains(lower, "without requested usage") ||
			strings.Contains(lower, "without a finish reason") {
			return ToolRouteFaultStreamProtocol
		}
		return ToolRouteFaultStreamMalformed
	case strings.Contains(lower, "ollama 5") || strings.Contains(lower, "ollama 4") ||
		strings.Contains(lower, "llama-server 5") || strings.Contains(lower, "llama-server 4") ||
		strings.Contains(lower, "http 5") || strings.Contains(lower, "http 4"):
		return ToolRouteFaultHTTP
	default:
		return ToolRouteFaultTransport
	}
}

// DeriveToolRouteReport validates every observation against the sealed plan,
// recomputes per-arm and per-family 2x2 summaries, exact McNemar statistics,
// A/A control noise checks, route-fault status, pilot decision, and digest.
func DeriveToolRouteReport(plan ToolRoutePlan, observations []ToolRouteObservation) (ToolRouteReport, error) {
	if err := plan.Validate(); err != nil {
		return ToolRouteReport{}, fmt.Errorf("invalid tool-route plan: %w", err)
	}
	if len(observations) == 0 {
		return buildPlannedToolRouteReport(plan)
	}
	if len(observations) != 2*len(plan.Pairs) {
		return ToolRouteReport{}, fmt.Errorf("tool-route observations len %d does not match planned slots %d",
			len(observations), 2*len(plan.Pairs))
	}
	cleanObs, faultNotice, err := validateToolRouteObservations(plan, observations)
	if err != nil {
		return ToolRouteReport{}, err
	}
	armA, armB := summarizeToolRouteArms(plan, cleanObs)
	families, paired, aaControl := summarizeToolRoutePairs(plan, cleanObs)
	status, decision, summary := decideToolRouteOutcome(plan, armA, armB, paired, aaControl, faultNotice)

	report := ToolRouteReport{
		Schema:               ToolRouteReportSchema,
		Status:               status,
		PilotDecision:        decision,
		Plan:                 plan,
		GraderSelfTestPassed: true,
		ArmA:                 armA,
		ArmB:                 armB,
		Families:             families,
		Paired:               paired,
		AAControl:            aaControl,
		RouteFault:           faultNotice,
		Observations:         cleanObs,
		Summary:              summary,
		ScopeLimit:           toolRouteScopeLimit,
	}
	digest, err := hashToolRouteReport(report)
	if err != nil {
		return ToolRouteReport{}, err
	}
	report.ReportSHA256 = digest
	return report, nil
}

// ReplayToolRouteReport strictly decodes a saved JSON report, re-verifies its
// sealed plan and every observation, recomputes every summary and digest, and
// rejects any tampering or drift.
func ReplayToolRouteReport(raw []byte) (ToolRouteReport, error) {
	if len(raw) > maxToolRouteReportBytes {
		return ToolRouteReport{}, fmt.Errorf("tool-route report exceeds %d bytes", maxToolRouteReportBytes)
	}
	var saved ToolRouteReport
	if err := strictjson.UnmarshalExact(raw, &saved); err != nil {
		return ToolRouteReport{}, fmt.Errorf("strict decode tool-route report: %w", err)
	}
	if saved.Schema != ToolRouteReportSchema {
		return ToolRouteReport{}, fmt.Errorf("unexpected tool-route report schema %q", saved.Schema)
	}
	if !saved.GraderSelfTestPassed {
		return ToolRouteReport{}, errors.New("tool-route report lacks passing grader self-test")
	}
	recomputed, err := DeriveToolRouteReport(saved.Plan, saved.Observations)
	if err != nil {
		return ToolRouteReport{}, err
	}
	if !reflect.DeepEqual(recomputed, saved) {
		return ToolRouteReport{}, errors.New("derived tool-route report differs from saved payload")
	}
	return recomputed, nil
}

func buildPlannedToolRouteReport(plan ToolRoutePlan) (ToolRouteReport, error) {
	armA := ToolRouteArmSummary{Arm: ToolRouteArmA, Route: plan.ArmA, Planned: countPlannedArmSlots(plan, ToolRouteArmA)}
	armB := ToolRouteArmSummary{Arm: ToolRouteArmB, Route: plan.ArmB, Planned: countPlannedArmSlots(plan, ToolRouteArmB)}
	families := initFamilySummaries(plan)
	paired := ToolRoutePairedSummary{
		PlannedPairs:  len(plan.Families) * plan.InstancesPerFamily,
		McNemarPExact: 1,
		McNemarPMid:   1,
	}
	var aa *ToolRouteAAControlSummary
	if plan.AAControlPairs > 0 {
		aa = &ToolRouteAAControlSummary{PlannedPairs: plan.AAControlPairs}
	}
	report := ToolRouteReport{
		Schema:               ToolRouteReportSchema,
		Status:               ToolRouteStatusPlanned,
		PilotDecision:        ToolRouteDecisionPlanned,
		Plan:                 plan,
		GraderSelfTestPassed: true,
		ArmA:                 armA,
		ArmB:                 armB,
		Families:             families,
		Paired:               paired,
		AAControl:            aa,
		Summary: fmt.Sprintf("plan sealed for %d paired checks (%d families x %d) and %d A/A control pair(s): %s (%s stream=%t) vs %s (%s stream=%t)",
			paired.PlannedPairs, len(plan.Families), plan.InstancesPerFamily, plan.AAControlPairs,
			plan.ArmA.Name, plan.ArmA.Path, plan.ArmA.Stream,
			plan.ArmB.Name, plan.ArmB.Path, plan.ArmB.Stream),
		ScopeLimit: toolRouteScopeLimit,
	}
	digest, err := hashToolRouteReport(report)
	if err != nil {
		return ToolRouteReport{}, err
	}
	report.ReportSHA256 = digest
	return report, nil
}

func countPlannedArmSlots(plan ToolRoutePlan, arm string) int {
	total := 0
	for _, p := range plan.Pairs {
		if p.Kind == ToolRouteKindPaired {
			total++
		} else if arm == ToolRouteArmA {
			total += 2
		}
	}
	return total
}

func expectedToolRouteArm(order string, slot int) string {
	switch order {
	case ToolRouteOrderAB:
		if slot == 1 {
			return ToolRouteArmA
		}
		return ToolRouteArmB
	case ToolRouteOrderBA:
		if slot == 1 {
			return ToolRouteArmB
		}
		return ToolRouteArmA
	default:
		if slot == 1 {
			return ToolRouteArmA
		}
		return ToolRouteArmARepeat
	}
}

func validateToolRouteObservations(
	plan ToolRoutePlan, observations []ToolRouteObservation,
) ([]ToolRouteObservation, *ToolRouteFaultNotice, error) {
	clean := make([]ToolRouteObservation, len(observations))
	var fault *ToolRouteFaultNotice
	seenStopEvent := false
	for i, obs := range observations {
		pair := plan.Pairs[i/2]
		slot := (i % 2) + 1
		wantArm := expectedToolRouteArm(pair.Order, slot)
		if err := validateOneToolRouteObs(plan, pair, obs, slot, i+1, wantArm, seenStopEvent); err != nil {
			return nil, nil, fmt.Errorf("observation[%d]: %w", i, err)
		}
		clean[i] = obs
		switch obs.Outcome {
		case ToolRouteOutcomeRouteFault:
			if fault == nil {
				fault = &ToolRouteFaultNotice{
					FirstFaultPairID:     obs.PairID,
					FirstFaultArm:        obs.Arm,
					FirstFaultClass:      obs.FaultClass,
					FirstFaultOrderIndex: obs.OrderIndex,
					RestartAdvisory:      toolRouteRestartAdvisory,
				}
			}
			if obs.Arm == ToolRouteArmB {
				fault.ArmBFaults++
			} else {
				fault.ArmAFaults++
			}
			seenStopEvent = true
		case ToolRouteOutcomeUnsupported:
			seenStopEvent = true
		case ToolRouteOutcomeSkippedFault:
			if fault != nil {
				fault.StoppedEarly = true
				fault.SkippedCells++
			}
		}
	}
	return clean, fault, nil
}

func validateOneToolRouteObs(
	plan ToolRoutePlan, pair ToolRoutePairPlan, obs ToolRouteObservation,
	slot, orderIdx int, wantArm string, afterStop bool,
) error {
	if obs.PairID != pair.PairID || obs.Kind != pair.Kind || obs.Family != pair.Family ||
		obs.Arm != wantArm || obs.Slot != slot || obs.OrderIndex != orderIdx {
		return errors.New("observation violates sealed pair, arm, or counterbalanced order")
	}
	if obs.VerifierDigest != plan.VerifierDigest {
		return errors.New("observation verifier_digest differs from sealed plan")
	}
	if afterStop && obs.Outcome != ToolRouteOutcomeSkippedFault {
		return errors.New("observations after first route fault or unsupported route must be skipped_after_fault")
	}
	if !afterStop && obs.Outcome == ToolRouteOutcomeSkippedFault {
		return errors.New("skipped_after_fault cannot appear before a route fault or unsupported route")
	}
	return validateToolRouteObsFields(obs)
}

func validateToolRouteObsFields(obs ToolRouteObservation) error {
	switch obs.Outcome {
	case ToolRouteOutcomePass:
		if obs.FailureMode != "" || obs.FaultClass != "" {
			return errors.New("pass observation must not carry failure_mode or fault_class")
		}
	case ToolRouteOutcomeFail:
		if !validToolCatalogFailureMode(obs.FailureMode) {
			return fmt.Errorf("invalid failure_mode %q", obs.FailureMode)
		}
		if obs.FaultClass != "" {
			return errors.New("fail observation must not carry fault_class")
		}
	case ToolRouteOutcomeRouteFault:
		if !validToolRouteFaultClass(obs.FaultClass) {
			return fmt.Errorf("invalid fault_class %q", obs.FaultClass)
		}
		if obs.FailureMode != "" || obs.PromptTokens != nil || obs.OutputTokens != nil || obs.Truncated {
			return errors.New("route_fault observation must not carry quality failure_mode or token counts")
		}
	case ToolRouteOutcomeSkippedFault, ToolRouteOutcomeUnsupported:
		if obs.FailureMode != "" || obs.FaultClass != "" || obs.DoneReason != "" ||
			obs.PromptTokens != nil || obs.OutputTokens != nil || obs.Truncated {
			return fmt.Errorf("%s observation must not carry grading or token fields", obs.Outcome)
		}
	default:
		return fmt.Errorf("unknown outcome %q", obs.Outcome)
	}
	if obs.PromptTokens != nil && *obs.PromptTokens < 0 {
		return errors.New("prompt_tokens must be non-negative")
	}
	if obs.OutputTokens != nil && *obs.OutputTokens < 0 {
		return errors.New("output_tokens must be non-negative")
	}
	if len(obs.DoneReason) > 64 || strings.ContainsAny(obs.DoneReason, "\r\n\x00") {
		return errors.New("done_reason exceeds bounds or contains control characters")
	}
	return nil
}

func validToolRouteFaultClass(class string) bool {
	switch class {
	case ToolRouteFaultHTTP, ToolRouteFaultTimeout, ToolRouteFaultStreamMalformed,
		ToolRouteFaultStreamTruncated, ToolRouteFaultStreamProtocol, ToolRouteFaultTransport:
		return true
	default:
		return false
	}
}

func summarizeToolRouteArms(plan ToolRoutePlan, obs []ToolRouteObservation) (ToolRouteArmSummary, ToolRouteArmSummary) {
	armA := ToolRouteArmSummary{Arm: ToolRouteArmA, Route: plan.ArmA}
	armB := ToolRouteArmSummary{Arm: ToolRouteArmB, Route: plan.ArmB}
	modesA, faultsA := make(map[string]int), make(map[string]int)
	modesB, faultsB := make(map[string]int), make(map[string]int)
	for _, o := range obs {
		if o.Kind != ToolRouteKindPaired {
			continue
		}
		target, modes, faults := &armA, modesA, faultsA
		if o.Arm == ToolRouteArmB {
			target, modes, faults = &armB, modesB, faultsB
		}
		accumulateToolRouteArm(target, modes, faults, o)
	}
	finalizeToolRouteArm(&armA, modesA, faultsA)
	finalizeToolRouteArm(&armB, modesB, faultsB)
	return armA, armB
}

func accumulateToolRouteArm(sum *ToolRouteArmSummary, modes, faults map[string]int, o ToolRouteObservation) {
	sum.Planned++
	if o.Truncated {
		sum.Truncated++
	}
	switch o.Outcome {
	case ToolRouteOutcomePass:
		sum.Graded++
		sum.Passed++
	case ToolRouteOutcomeFail:
		sum.Graded++
		sum.Failed++
		modes[o.FailureMode]++
	case ToolRouteOutcomeRouteFault:
		sum.RouteFaults++
		faults[o.FaultClass]++
	case ToolRouteOutcomeSkippedFault:
		sum.SkippedAfterFault++
	case ToolRouteOutcomeUnsupported:
		sum.Unsupported++
	}
}

func finalizeToolRouteArm(sum *ToolRouteArmSummary, modes, faults map[string]int) {
	if sum.Graded > 0 {
		rate := round4(float64(sum.Passed) / float64(sum.Graded))
		ci := stats.Wilson(sum.Passed, sum.Graded)
		sum.PassRate = new(rate)
		sum.WilsonLow = new(round4(ci.Lo))
		sum.WilsonHigh = new(round4(ci.Hi))
	}
	if len(modes) > 0 {
		sum.FailureModes = modes
	}
	if len(faults) > 0 {
		sum.FaultClasses = faults
	}
}

func initFamilySummaries(plan ToolRoutePlan) []ToolRouteFamilySummary {
	needByFam := make(map[string]string, len(plan.Families))
	for _, p := range plan.Pairs {
		if _, ok := needByFam[p.Family]; !ok {
			needByFam[p.Family] = p.Need
		}
	}
	out := make([]ToolRouteFamilySummary, len(plan.Families))
	for i, fam := range plan.Families {
		out[i] = ToolRouteFamilySummary{
			Family:       fam,
			Need:         needByFam[fam],
			PlannedPairs: plan.InstancesPerFamily,
		}
	}
	return out
}

func summarizeToolRoutePairs(
	plan ToolRoutePlan, obs []ToolRouteObservation,
) ([]ToolRouteFamilySummary, ToolRoutePairedSummary, *ToolRouteAAControlSummary) {
	families := initFamilySummaries(plan)
	famIdx := make(map[string]int, len(families))
	for i, f := range families {
		famIdx[f.Family] = i
	}
	famModesA := make([]map[string]int, len(families))
	famModesB := make([]map[string]int, len(families))
	armBOnlyModes := make(map[string]int)
	armAOnlyModes := make(map[string]int)

	paired := ToolRoutePairedSummary{
		PlannedPairs: len(plan.Families) * plan.InstancesPerFamily,
	}
	var aa *ToolRouteAAControlSummary
	if plan.AAControlPairs > 0 {
		aa = &ToolRouteAAControlSummary{PlannedPairs: plan.AAControlPairs}
	}
	var abAOnly, abBOnly, baAOnly, baBOnly int

	for i, pair := range plan.Pairs {
		first, second := obs[2*i], obs[2*i+1]
		if pair.Kind == ToolRouteKindAAControl {
			accumulateAAControlPair(aa, first, second)
			continue
		}
		aObs, bObs := splitPairedObs(first, second)
		fi := famIdx[pair.Family]
		if aObs.Outcome == ToolRouteOutcomeRouteFault {
			families[fi].ArmAFaults++
		}
		if bObs.Outcome == ToolRouteOutcomeRouteFault {
			families[fi].ArmBFaults++
		}
		if !isGradedToolRouteObs(aObs) || !isGradedToolRouteObs(bObs) {
			continue
		}
		paired.GradedPairs++
		families[fi].GradedPairs++
		aPass, bPass := aObs.Outcome == ToolRouteOutcomePass, bObs.Outcome == ToolRouteOutcomePass
		if !aPass {
			famModesA[fi] = incModeMap(famModesA[fi], aObs.FailureMode)
		}
		if !bPass {
			famModesB[fi] = incModeMap(famModesB[fi], bObs.FailureMode)
		}
		recordPairedVerdict(&paired, &families[fi], pair.Order, aObs, bObs, armBOnlyModes, armAOnlyModes,
			&abAOnly, &abBOnly, &baAOnly, &baBOnly)
	}

	finalizeFamilyAndPairedSummaries(plan, families, famModesA, famModesB, &paired, armBOnlyModes, armAOnlyModes,
		abAOnly, abBOnly, baAOnly, baBOnly)
	return families, paired, aa
}

func accumulateAAControlPair(aa *ToolRouteAAControlSummary, first, second ToolRouteObservation) {
	if aa == nil {
		return
	}
	if first.Outcome == ToolRouteOutcomeRouteFault || second.Outcome == ToolRouteOutcomeRouteFault {
		aa.RouteFaults++
		return
	}
	if !isGradedToolRouteObs(first) || !isGradedToolRouteObs(second) {
		return
	}
	aa.GradedPairs++
	p1, p2 := first.Outcome == ToolRouteOutcomePass, second.Outcome == ToolRouteOutcomePass
	switch {
	case p1 && p2:
		aa.BothPass++
	case !p1 && !p2:
		aa.BothFail++
	default:
		aa.DiscordantPairs++
		aa.Noisy = true
	}
}

func splitPairedObs(first, second ToolRouteObservation) (armA, armB ToolRouteObservation) {
	if first.Arm == ToolRouteArmA {
		return first, second
	}
	return second, first
}

func isGradedToolRouteObs(o ToolRouteObservation) bool {
	return o.Outcome == ToolRouteOutcomePass || o.Outcome == ToolRouteOutcomeFail
}

func incModeMap(m map[string]int, key string) map[string]int {
	if m == nil {
		m = make(map[string]int)
	}
	m[key]++
	return m
}

func recordPairedVerdict(
	paired *ToolRoutePairedSummary, fam *ToolRouteFamilySummary, order string,
	aObs, bObs ToolRouteObservation, armBOnlyModes, armAOnlyModes map[string]int,
	abAOnly, abBOnly, baAOnly, baBOnly *int,
) {
	aPass, bPass := aObs.Outcome == ToolRouteOutcomePass, bObs.Outcome == ToolRouteOutcomePass
	switch {
	case aPass && bPass:
		paired.BothPass++
		fam.BothPass++
	case !aPass && !bPass:
		paired.BothFail++
		fam.BothFail++
	case aPass && !bPass:
		paired.ArmAOnlyPass++
		fam.ArmAOnlyPass++
		fam.Discordant = true
		armBOnlyModes[bObs.FailureMode]++
		if order == ToolRouteOrderAB {
			*abAOnly++
		} else {
			*baAOnly++
		}
	default:
		paired.ArmBOnlyPass++
		fam.ArmBOnlyPass++
		fam.Discordant = true
		armAOnlyModes[aObs.FailureMode]++
		if order == ToolRouteOrderAB {
			*abBOnly++
		} else {
			*baBOnly++
		}
	}
}

func finalizeFamilyAndPairedSummaries(
	plan ToolRoutePlan, families []ToolRouteFamilySummary, famModesA, famModesB []map[string]int,
	paired *ToolRoutePairedSummary, armBOnlyModes, armAOnlyModes map[string]int,
	abAOnly, abBOnly, baAOnly, baBOnly int,
) {
	var discFams []string
	for i := range families {
		if len(famModesA[i]) > 0 {
			families[i].ArmAFailureModes = famModesA[i]
		}
		if len(famModesB[i]) > 0 {
			families[i].ArmBFailureModes = famModesB[i]
		}
		if families[i].Discordant {
			discFams = append(discFams, families[i].Family)
		}
	}
	sort.Strings(discFams)
	paired.DiscordantPairs = paired.ArmAOnlyPass + paired.ArmBOnlyPass
	paired.DiscordantFamilies = len(discFams)
	paired.McNemarPExact, paired.McNemarPMid, paired.McNemarSeparable =
		stats.McNemarExact(paired.ArmAOnlyPass, paired.ArmBOnlyPass)
	paired.ClearsThreshold = paired.DiscordantPairs > 0 &&
		paired.McNemarPExact <= plan.McNemarAlpha &&
		paired.DiscordantFamilies >= plan.MinDiscordantFamilies
	if paired.DiscordantPairs > 0 && !paired.ClearsThreshold {
		paired.FamilyFindings = discFams
	}
	if len(armBOnlyModes) > 0 {
		paired.ArmBOnlyFailureModes = armBOnlyModes
	}
	if len(armAOnlyModes) > 0 {
		paired.ArmAOnlyFailureModes = armAOnlyModes
	}
	abNet := abBOnly - abAOnly
	baNet := baBOnly - baAOnly
	if (abNet > 0 && baNet < 0) || (abNet < 0 && baNet > 0) {
		paired.OrderAsymmetryNote = "discordant direction reversed between AB and BA counterbalanced orders"
	}
}

func decideToolRouteOutcome(
	plan ToolRoutePlan, armA, armB ToolRouteArmSummary,
	paired ToolRoutePairedSummary, aa *ToolRouteAAControlSummary, fault *ToolRouteFaultNotice,
) (status, decision, summary string) {
	if armA.Unsupported > 0 || armB.Unsupported > 0 {
		return ToolRouteStatusRouteUnsupported, ToolRouteDecisionUnsupported,
			fmt.Sprintf("route or tool capability unsupported on %s (%s); remaining cells were not run", plan.RuntimeBuild, plan.ArmB.Path)
	}
	if fault != nil {
		if fault.ArmBFaults > 0 && fault.ArmAFaults == 0 {
			return ToolRouteStatusRouteFault, ToolRouteDecisionGo,
				fmt.Sprintf("arm_b (%s) hit route fault (%s) at %s while arm_a stayed clean; stopped early (%d cell(s) skipped)",
					plan.ArmB.Name, fault.FirstFaultClass, fault.FirstFaultPairID, fault.SkippedCells)
		}
		return ToolRouteStatusRouteFault, ToolRouteDecisionInconclusive,
			fmt.Sprintf("arm_a (%s) hit route fault (%s) at %s; stopped early (%d cell(s) skipped)",
				plan.ArmA.Name, fault.FirstFaultClass, fault.FirstFaultPairID, fault.SkippedCells)
	}
	if aa != nil && aa.Noisy {
		return ToolRouteStatusInconclusive, ToolRouteDecisionInconclusive,
			fmt.Sprintf("A/A control showed %d/%d discordant pair(s) on %s; route comparison is inconclusive",
				aa.DiscordantPairs, aa.GradedPairs, plan.ArmA.Name)
	}
	if paired.GradedPairs < paired.PlannedPairs || (aa != nil && aa.GradedPairs < aa.PlannedPairs) {
		return ToolRouteStatusInconclusive, ToolRouteDecisionInconclusive,
			fmt.Sprintf("incomplete paired evidence (%d/%d pairs graded); route parity remains inconclusive",
				paired.GradedPairs, paired.PlannedPairs)
	}
	if paired.ClearsThreshold {
		return ToolRouteStatusDiverged, ToolRouteDecisionGo,
			fmt.Sprintf("route verdicts diverged on %s: arm_a=%d/%d arm_b=%d/%d (discordant=%d across %d families, exact McNemar p=%.4f <= %.4f)",
				plan.RuntimeBuild, armA.Passed, armA.Graded, armB.Passed, armB.Graded,
				paired.DiscordantPairs, paired.DiscordantFamilies, paired.McNemarPExact, plan.McNemarAlpha)
	}
	if paired.DiscordantPairs > 0 {
		return ToolRouteStatusFamilyFinding, ToolRouteDecisionNoGo,
			fmt.Sprintf("no multi-family route divergence on %s (exact McNemar p=%.4f, %d discordant pair(s) in %d family/families: %s)",
				plan.RuntimeBuild, paired.McNemarPExact, paired.DiscordantPairs,
				paired.DiscordantFamilies, strings.Join(paired.FamilyFindings, ","))
	}
	return ToolRouteStatusAgreed, ToolRouteDecisionNoGo,
		fmt.Sprintf("routes agreed across all %d/%d pairs on %s (arm_a=%d/%d, arm_b=%d/%d, 0 route faults)",
			paired.GradedPairs, paired.PlannedPairs, plan.RuntimeBuild,
			armA.Passed, armA.Graded, armB.Passed, armB.Graded)
}

func hashToolRouteReport(report ToolRouteReport) (string, error) {
	copyRep := report
	copyRep.ReportSHA256 = ""
	raw, err := json.Marshal(copyRep)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("sha256:%x", sha256.Sum256(raw)), nil
}
