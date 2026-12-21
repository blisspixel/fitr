package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/experiment"
	"github.com/blisspixel/fitr/internal/listen"
	"github.com/blisspixel/fitr/internal/llamaserver"
)

type depthResult struct {
	Completion string `json:"completion_sha256,omitempty"`
	experiment.DepthReport
	Scope          string `json:"scope"`
	MaxWithinLimit int    `json:"max_target_within_limit,omitempty"`
}

type abResult struct {
	Completion string `json:"completion_sha256,omitempty"`
	experiment.ABReport
	Scope   string                            `json:"scope"`
	Metric  string                            `json:"metric"`
	Blocked string                            `json:"blocked,omitempty"`
	Samples []experiment.DepthStepObservation `json:"samples_in_plan_order,omitempty"`
}

const abTimingMetric = "cold_prefill_tokens_per_second"

func (r *timingRun) sample(ctx context.Context, index, depth int) experiment.DepthStepObservation {
	step := experiment.DepthStepObservation{TargetTokens: depth, Outcome: "unavailable"}
	if !r.stable(ctx) {
		step.Outcome = "contaminated"
		step.Reason = "slot or identity observation failed"
		return step
	}
	timed, cancel := context.WithTimeout(ctx, r.limit)
	defer cancel()
	var done chan bool
	if len(r.clients) == 2 {
		done = make(chan bool, 1)
		go func() { done <- r.watchIdle(timed, 1-index) }()
	}
	listener := r.depthListener(timed, index)
	var timing llamaserver.ColdTiming
	err := listener.measure("cold_prompt", func() error {
		var err error
		timing, err = r.clients[index].ColdTiming(timed, r.tokens[:depth], r.condition.Decode)
		return err
	})
	var observed Result
	listener.finish(&observed)
	if listener != nil && listener.invalid {
		step.Outcome, step.Reason = "contaminated", "listener ownership changed during completion"
		return step
	}
	expired := timed.Err() != nil
	cancel()
	if done != nil && !<-done {
		step.Outcome = "contaminated"
		step.Reason = "peer activity or unreadable slot state during request"
		return step
	}
	if !r.stable(ctx) {
		step.Outcome = "contaminated"
		step.Reason = "slot or identity observation failed"
		return step
	}
	if err != nil || expired {
		step.Reason = experiment.MissingTimings
		if expired {
			step.Reason = experiment.TimingInterrupted
		}
		return step
	}
	step = measuredStep(step, timing)
	attachDepthReadings(&step, &observed, r.identity.SizeBytes)
	return step
}

func (r *timingRun) depthListener(ctx context.Context, index int) *listenerObservation {
	if len(r.clients) != 1 || r.condition.Sources[index].ListenerPolicy != device.ListenerPolicyV1 {
		return nil
	}
	ep, err := listen.ParseEndpoint(r.clients[index].URL())
	if err != nil {
		return nil
	}
	return startListenerObservation(ctx, ep)
}

func attachDepthReadings(step *experiment.DepthStepObservation, observed *Result, size int64) {
	if step.Outcome != "measured" {
		return
	}
	step.ProcessFootprint = observed.ProcessFootprint
	if len(observed.Paging) == 1 {
		step.Paging = &observed.Paging[0]
		step.Paged = step.Paging.Observation(size).State == "paged"
	}
}

func measuredStep(step experiment.DepthStepObservation, timing llamaserver.ColdTiming) experiment.DepthStepObservation {
	step.CachedTokens = timing.CacheN
	step.CacheKnown = timing.CacheN != nil
	if timing.CacheN == nil || *timing.CacheN != 0 {
		step.Outcome = "cache_invalid"
		step.Reason = experiment.InvalidColdCache
		return step
	}
	step.Outcome = "measured"
	step.PromptTokens = timing.PromptN
	step.PrefillSeconds = timing.PromptMS / 1000
	step.PrefillTPS = float64(timing.PromptN) / step.PrefillSeconds
	step.DecodeTokens = timing.PredictedN
	step.DecodeSeconds = timing.PredictedMS / 1000
	step.DecodeTPS = float64(timing.PredictedN) / step.DecodeSeconds
	step.DraftN, step.DraftAccepted = timing.DraftN, timing.DraftAccepted
	return step
}

func (r *timingRun) depth(ctx context.Context) int {
	plan, err := experiment.NewDepthPlan(r.identity, r.condition.Sources[0].IdentitySHA256, r.targets, r.condition.Content, r.condition.LimitSeconds)
	if err == nil {
		plan, err = plan.WithTiming(r.condition)
	}
	if err != nil || !saveTimingJSON(r.plan, plan) {
		return exitError
	}
	var steps []experiment.DepthStepObservation
	good := true
	for _, depth := range plan.Targets {
		if ctx.Err() != nil {
			return discardedTiming(ctx)
		}
		if !good {
			steps = append(steps, experiment.DepthStepObservation{TargetTokens: depth, Outcome: "unavailable", Reason: experiment.StoppedEarlier})
			continue
		}
		projection, known := experiment.ProjectColdPrefillSeconds(steps, depth)
		var step experiment.DepthStepObservation
		if known && projection > r.limit.Seconds() {
			step = experiment.DepthStepObservation{TargetTokens: depth, Outcome: "skipped_projected_over_limit", Reason: experiment.ProjectedOverLimit}
		} else {
			step = r.sample(ctx, 0, depth)
			if step.Outcome == "contaminated" {
				return discardedTiming(ctx)
			}
		}
		if known {
			step.ProjectedPrefillSeconds = &projection
		}
		good = step.Outcome == "measured"
		steps = append(steps, step)
	}
	if !r.finish(ctx) {
		return discardedTiming(ctx)
	}
	report, err := newDepthResult(plan, steps)
	if err != nil {
		return exitError
	}
	return r.output(report, renderDepthTiming(report), good)
}

func newDepthResult(plan experiment.DepthPlan, steps []experiment.DepthStepObservation) (depthResult, error) {
	report := depthResult{DepthReport: experiment.AnalyzeDepth(plan, steps), Scope: timingScope}
	for _, s := range report.Steps {
		if s.Outcome == "measured" && s.PrefillSeconds <= float64(plan.StepTimeLimitSeconds) {
			report.MaxWithinLimit = s.TargetTokens
		}
	}
	digest, err := autoDigest(report)
	report.Completion = digest
	return report, err
}

func (r *timingRun) ab(ctx context.Context) int {
	arm := func(i int, label string) experiment.ABEndpointIdentity {
		s := r.condition.Sources[i]
		return experiment.ABEndpointIdentity{Label: label, RuntimeBuild: s.BuildSHA256, ConfigDigest: s.IdentitySHA256, ArtifactDigest: r.identity.Value}
	}
	plan, err := experiment.NewABPlanWithExpectedBuild(arm(0, "A"), arm(1, "B"), r.targets, r.rounds, r.seed, r.expected)
	if err == nil {
		plan, err = plan.WithTiming(r.condition)
	}
	if err != nil || !saveTimingJSON(r.plan, plan) {
		return exitError
	}
	report := abResult{ABReport: experiment.ABReport{Plan: plan, Schema: experiment.ABReportSchema}, Metric: abTimingMetric, Scope: timingScope}
	var rows []experiment.ABRoundObservation
	for _, d := range plan.Depths {
		for round, order := range plan.RoundOrder {
			var rates [2]float64
			for _, label := range order {
				idx := int(label - 'A')
				step := r.sample(ctx, idx, d)
				if ctx.Err() != nil {
					return discardedTiming(ctx)
				}
				if step.Outcome != "measured" {
					report.Samples = nil
					report.Blocked = step.Outcome
					return r.output(report, "Discarded all A/B rounds: "+step.Outcome+" ("+step.Reason+")", false)
				}
				rates[idx] = step.PrefillTPS
				report.Samples = append(report.Samples, step)
			}
			rows = append(rows, experiment.ABRoundObservation{Depth: d, Round: round + 1, Order: order, OtherEndpointIdle: true, AValue: rates[0], BValue: rates[1]})
		}
	}
	if !r.finish(ctx) {
		return discardedTiming(ctx)
	}
	report, err = newABResult(plan, rows, report.Samples)
	if err != nil {
		return discardedTiming(ctx)
	}
	return r.output(report, renderABTiming(report), true)
}

func newABResult(plan experiment.ABPlan, rows []experiment.ABRoundObservation, samples []experiment.DepthStepObservation) (abResult, error) {
	analysis, err := experiment.ReplayAB(plan, rows, samples)
	if err != nil {
		return abResult{}, err
	}
	report := abResult{ABReport: analysis, Samples: samples, Metric: abTimingMetric, Scope: timingScope}
	report.Completion, err = autoDigest(report)
	return report, err
}

func renderABTiming(report abResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Cold prefill (tokens/s)   %s\n", report.Plan.PlanSHA256)
	for _, row := range report.Observations {
		fmt.Fprintf(&b, "\n%8d   %2d   %s   A %.2f   B %.2f", row.Depth, row.Round, row.Order, row.AValue, row.BValue)
	}
	for _, comp := range report.Comparisons {
		fmt.Fprintf(&b, "\n%8d   %s   B minus A %.2f   95%% CI [%.2f, %.2f]   %s", comp.Depth, comp.Verdict, comp.MeanDiffBMinusA, comp.CILow, comp.CIHigh, comp.Reason)
		if comp.Crossover != nil {
			fmt.Fprintf(&b, "\n           crossover treat=%.2f period=%.2f", comp.Crossover.TreatmentEstimate, comp.Crossover.PeriodEffect)
			if comp.HodgesLehmannDiff != nil {
				fmt.Fprintf(&b, " hl=%.2f", *comp.HodgesLehmannDiff)
			}
			if comp.ExactPermP != nil {
				fmt.Fprintf(&b, " perm_p=%.4f", *comp.ExactPermP)
			}
			if comp.HolmAdjustedPermP != nil {
				fmt.Fprintf(&b, " holm_p=%.4f", *comp.HolmAdjustedPermP)
			}
		}
	}
	return b.String()
}

// Probe the idle peer while the other endpoint is generating. Check
// completion and cancellation before classifying an interrupted poll.
func (r *timingRun) watchIdle(ctx context.Context, index int) bool {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return true
		case <-ticker.C:
			if !r.clients[index].AllIdle(ctx) {
				return ctx.Err() != nil
			}
		}
	}
}

func renderDepthTiming(report depthResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Cold prefill and decode   %s\n", report.Plan.PlanSHA256)
	fmt.Fprintf(&b, "Speculation   %s", report.Plan.Live.Sources[0].Speculation)
	for _, s := range report.Steps {
		fmt.Fprintf(&b, "\n%8d tokens   %s", s.TargetTokens, s.Outcome)
		if s.ProjectedPrefillSeconds != nil {
			fmt.Fprintf(&b, "   projected %.4f s", *s.ProjectedPrefillSeconds)
		}
		if s.Outcome != "measured" {
			fmt.Fprintf(&b, "   %s", terminalText(s.Reason))
			continue
		}

		fmt.Fprintf(&b, "   prefill %.4f s (%.1f tok/s)   decode %.1f tok/s", s.PrefillSeconds, s.PrefillTPS, s.DecodeTPS)
		if s.Paging != nil && s.Paging.Complete() {
			fmt.Fprintf(&b, "   system swap in/out %d/%d pages", *s.Paging.PswpinDelta, *s.Paging.PswpoutDelta)
			if s.Paged {
				fmt.Fprint(&b, "   paging signal")
			}
		}
		if s.ProcessFootprint != nil {
			fmt.Fprint(&b, "   diagnostic in-run footprint")
			if c := s.ProcessFootprint.ClientGTT; c != nil && c.State == "observed" && s.ProcessFootprint.ValidClientGTT() {
				fmt.Fprintf(&b, "   client GTT peak %d bytes (adapter %d bytes at that sample)", *c.Peak.Resident, *c.Peak.AdapterUsed)
			}
		}
		if s.DraftN != nil {
			fmt.Fprintf(&b, "   draft accepted %d/%d", *s.DraftAccepted, *s.DraftN)
		} else if report.Plan.Live.Sources[0].Speculation != "unobserved" {
			fmt.Fprint(&b, "   draft acceptance unobserved")
		}
	}

	return b.String()
}
