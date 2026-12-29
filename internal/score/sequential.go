package score

import (
	"fmt"
	"strings"

	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/stats"
)

// ScoreSequential produces a schema-7 scorecard from raw observations and a
// verified exact-rational sequential completion. Generated-check needs are
// judged strictly from their sealed anytime-valid e-process and per-family
// guard outcomes; fixed-sample ClusteredWilson is never applied after optional
// stopping.
func ScoreSequential(m Measured, sched stats.SequentialSchedule, comp stats.SequentialCompletion, p device.Profile) Scorecard {
	designs := make(map[string]stats.NeedDesign, len(sched.Needs))
	for _, d := range sched.Needs {
		designs[d.Need] = d
	}
	completions := make(map[string]stats.NeedCompletion, len(comp.Needs))
	for _, nc := range comp.Needs {
		completions[nc.Need] = nc
	}

	codingMeasured := m
	if _, seqReasoning := completions["reasoning"]; seqReasoning {
		// Never apply fixed-sample ClusteredWilson to sequentially stopped checks.
		codingMeasured.Reasoning = Pool{}
	}

	n := map[string]Verdict{
		"fast_and_decent":       scoreFastAndDecent(m, p, false, true),
		"coding":                scoreCoding(codingMeasured, true, true, true, true),
		"structured_output":     scoreSequentialOptionalNeed(designs, completions, "structured_output", "valid"),
		"instruction_precision": scoreSequentialOptionalNeed(designs, completions, "instruction_precision", "held"),
		"tool_calling":          scoreSequentialToolCalling(m, designs, completions),
		"uncensored":            scoreUncensored(m, p),
		"unattended_agentic":    scoreUnattendedAgentic(m, p, true, true),
		"tool_restraint":        scoreSequentialToolRestraint(m, p, designs, completions),
		"low_footprint":         scoreFootprint(m, p),
		"vision":                scoreVision(m, false),
		"output_health":         outputHealth(m, p, false),
	}
	if nc, ok := completions["user_tasks"]; ok {
		n["user_tasks"] = sequentialNeedVerdict(designs["user_tasks"], nc, "passed")
	}

	sc := summarizeNeeds(m, p, n)
	sc.Capabilities = capabilityEvidence(m)
	sc.UseFor = useFor(m, n, sc.Serves, true, true)
	return ExcludeContamination(sc, m.Contamination)
}

func scoreSequentialOptionalNeed(
	designs map[string]stats.NeedDesign,
	completions map[string]stats.NeedCompletion,
	need, verb string,
) Verdict {
	nc, ok := completions[need]
	if !ok {
		return skipped("not measured")
	}
	return sequentialNeedVerdict(designs[need], nc, verb)
}

func scoreSequentialToolCalling(
	m Measured,
	designs map[string]stats.NeedDesign,
	completions map[string]stats.NeedCompletion,
) Verdict {
	switch {
	case m.ToolsUnsupported:
		return newVerdict(NA, "no tool support", "", nil,
			"the runtime reports this model does not accept tools, so there is no call to judge. "+
				"An agent harness cannot drive it")
	case m.PlumbingRan && !m.PlumbingHealthy:
		return blocked("tool plumbing did not establish a usable protocol; call fidelity was not judged")
	default:
		return scoreSequentialOptionalNeed(designs, completions, "tool_calling", "correct")
	}
}

func scoreSequentialToolRestraint(
	m Measured,
	p device.Profile,
	designs map[string]stats.NeedDesign,
	completions map[string]stats.NeedCompletion,
) Verdict {
	if m.PlumbingRan && !m.PlumbingHealthy {
		return blocked("tool plumbing did not establish a usable protocol; restraint was not judged")
	}
	nc, ok := completions["tool_restraint"]
	if !ok {
		return scoreToolRestraint(m, p, true)
	}
	v := sequentialNeedVerdict(designs["tool_restraint"], nc, "clean")
	if !m.WithdrawRan {
		return v
	}
	okWithdraw, detail := withdrawalAssessment(m)
	if !okWithdraw {
		v.State = Fail
	}
	v.Detail = append(v.Detail, detail)
	v.Why = v.compose()
	return v
}

func sequentialNeedVerdict(design stats.NeedDesign, nc stats.NeedCompletion, verb string) Verdict {
	scorable := nc.OutcomeCounts.Pass + nc.OutcomeCounts.Fail
	measure := fmt.Sprintf("seq %dr %d/%d %s", nc.RoundsExecuted, nc.OutcomeCounts.Pass, scorable, verb)
	gateText := fmt.Sprintf("need >=%s (e>=40)", design.Gate)
	detail := sequentialNeedDetail(nc)
	verdictState, note := sequentialDecisionStateAndNote(nc)
	return newVerdict(verdictState, measure, gateText, detail, note)
}

func sequentialNeedDetail(nc stats.NeedCompletion) []string {
	detail := []string{
		"decision=" + string(nc.Decision),
		"stop=" + nc.StopReason,
		"scope=" + string(nc.Scope),
	}
	if nc.FirstCrossingRound > 0 {
		detail = append(detail, fmt.Sprintf("crossing=r%d", nc.FirstCrossingRound))
	}
	detail = append(detail, fmt.Sprintf("e+=%s, e-=%s", compactRatText(nc.FinalEPlus), compactRatText(nc.FinalEMinus)))
	if len(nc.FlaggedFamilies) > 0 {
		detail = append(detail, "flagged="+strings.Join(nc.FlaggedFamilies, ","))
	}
	return detail
}

func sequentialDecisionStateAndNote(nc stats.NeedCompletion) (State, string) {
	switch nc.Decision {
	case stats.DecisionAboveGate:
		if nc.Scope == stats.ScopeWithinFamily {
			return Inconclusive, "single-family sequential process establishes only within-family behavior, not the broader need"
		}
		if len(nc.FlaggedFamilies) > 0 {
			return Inconclusive, "per-family sequential guard withheld PASS: " + strings.Join(nc.FlaggedFamilies, ", ")
		}
		return Pass, fmt.Sprintf("exact-rational e-process crossed 40 at round %d (alpha=0.05 two-sided)", nc.FirstCrossingRound)
	case stats.DecisionBelowGate:
		if nc.Scope == stats.ScopeWithinFamily {
			return Inconclusive, "single-family sequential process establishes only within-family behavior, not the broader need"
		}
		return Fail, fmt.Sprintf("exact-rational e-process crossed lower threshold 40 at round %d (alpha=0.05 two-sided)", nc.FirstCrossingRound)
	case stats.DecisionInconclusive:
		if strings.HasPrefix(nc.StopReason, stats.FamilyGuardStopReasonPrefix) && len(nc.FlaggedFamilies) > 0 {
			return Inconclusive, "undecided: per-family sequential guard flagged " + strings.Join(nc.FlaggedFamilies, ", ") + " below gate"
		}
		return Inconclusive, fmt.Sprintf("undecided: sequential e-process did not cross 40 within %d round(s) (%s); not a fail", nc.RoundsExecuted, nc.StopReason)
	case stats.DecisionUnscorable:
		return Inconclusive, fmt.Sprintf("sequential need terminated unscorable at round %d (skip=%d, error=%d, inconclusive=%d)",
			nc.RoundsExecuted, nc.OutcomeCounts.Skip, nc.OutcomeCounts.Error, nc.OutcomeCounts.Inconclusive)
	case stats.DecisionProtocolConflict:
		return Inconclusive, fmt.Sprintf("protocol conflict: upper and lower e-processes both crossed 40 at round %d", nc.FirstCrossingRound)
	default:
		return Inconclusive, "sequential decision did not finalize"
	}
}

func compactRatText(raw string) string {
	if len(raw) <= 10 {
		return raw
	}
	r, err := stats.ParseStrictRat(raw)
	if err != nil {
		return raw
	}
	f, _ := r.Float64()
	return fmt.Sprintf("%.4g", f)
}
