package experiment

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	defaultEndpointScheduleToleranceMS = int64(250)
	maxEndpointWallBudgetMS            = int64(120_000)
)

// EndpointScheduleOptions configures optional bounded arrival scheduling,
// synthetic size classes, and client latency targets on EndpointPlan.
// Zero values preserve the legacy sequential plan digest byte-for-byte.
type EndpointScheduleOptions struct {
	SizeClass           string
	ArrivalIntervalMS   int64
	ScheduleSeed        int64
	ScheduleToleranceMS int64
	TargetTTFTMS        int64
	TargetLatencyMS     int64
}

func NewScheduledEndpointPlan(endpoint, model string, requests, timeoutSeconds int, opts EndpointScheduleOptions) (EndpointPlan, error) {
	if requests < 1 || requests > 20 || timeoutSeconds < 1 || timeoutSeconds > 30 || requests*timeoutSeconds > 120 {
		return EndpointPlan{}, errors.New("use 1 to 20 requests, a 1 to 30 second deadline, and at most 120 seconds in total")
	}
	sizeClass := strings.ToLower(strings.TrimSpace(opts.SizeClass))
	switch sizeClass {
	case "", "small", "medium", "large", "mixed":
	default:
		return EndpointPlan{}, fmt.Errorf("unsupported size class %q (use small, medium, large, or mixed)", opts.SizeClass)
	}
	if opts.ArrivalIntervalMS < 0 || opts.ScheduleToleranceMS < 0 || opts.TargetTTFTMS < 0 || opts.TargetLatencyMS < 0 {
		return EndpointPlan{}, errors.New("schedule intervals, tolerances, and latency targets must be non-negative")
	}
	if opts.ArrivalIntervalMS > maxEndpointWallBudgetMS {
		return EndpointPlan{}, errors.New("arrival interval exceeds 120 seconds total budget")
	}
	if opts.ArrivalIntervalMS == 0 && opts.ScheduleToleranceMS > 0 {
		return EndpointPlan{}, errors.New("schedule tolerance requires a positive arrival interval")
	}
	plan := EndpointPlan{
		Schema:          "fitr.experiment.endpoint.plan.v1",
		Protocol:        endpointProtocol,
		Requests:        requests,
		TimeoutSeconds:  timeoutSeconds,
		OutputCap:       endpointOutputCap,
		SizeClass:       sizeClass,
		TargetTTFTMS:    opts.TargetTTFTMS,
		TargetLatencyMS: opts.TargetLatencyMS,
	}
	if opts.ArrivalIntervalMS > 0 {
		tol := opts.ScheduleToleranceMS
		if tol == 0 {
			tol = defaultEndpointScheduleToleranceMS
		}
		offsets := buildEndpointArrivalOffsets(requests, opts.ArrivalIntervalMS, opts.ScheduleSeed)
		lastOffset := offsets[len(offsets)-1]
		if lastOffset+int64(timeoutSeconds)*1000 > maxEndpointWallBudgetMS {
			return EndpointPlan{}, errors.New("arrival schedule plus request deadline exceeds 120 seconds total")
		}
		plan.ArrivalIntervalMS = opts.ArrivalIntervalMS
		plan.ScheduleSeed = opts.ScheduleSeed
		plan.ScheduleToleranceMS = tol
		plan.ArrivalOffsetsMS = offsets
	}
	digest, err := endpointPlanDigest(endpoint, model, plan)
	plan.Digest = digest
	return plan, err
}

func endpointPlanDigest(endpoint, model string, plan EndpointPlan) (string, error) {
	cp := plan
	cp.Digest = ""
	return factorDigest("endpoint", struct {
		Endpoint string
		Model    string
		Plan     EndpointPlan
	}{endpoint, model, cp})
}

func validateEndpointPlanForRoute(endpoint, model string, plan EndpointPlan) error {
	expected, err := NewScheduledEndpointPlan(endpoint, model, plan.Requests, plan.TimeoutSeconds, EndpointScheduleOptions{
		SizeClass:           plan.SizeClass,
		ArrivalIntervalMS:   plan.ArrivalIntervalMS,
		ScheduleSeed:        plan.ScheduleSeed,
		ScheduleToleranceMS: plan.ScheduleToleranceMS,
		TargetTTFTMS:        plan.TargetTTFTMS,
		TargetLatencyMS:     plan.TargetLatencyMS,
	})
	if err != nil || expected.Digest != plan.Digest || len(expected.ArrivalOffsetsMS) != len(plan.ArrivalOffsetsMS) {
		return errors.New("endpoint probe plan does not match this route")
	}
	for i := range expected.ArrivalOffsetsMS {
		if expected.ArrivalOffsetsMS[i] != plan.ArrivalOffsetsMS[i] {
			return errors.New("endpoint probe plan does not match this route")
		}
	}
	return nil
}

func buildEndpointArrivalOffsets(requests int, intervalMS, seed int64) []int64 {
	offsets := make([]int64, requests)
	for i := 1; i < requests; i++ {
		base := int64(i) * intervalMS
		if seed != 0 && intervalMS >= 4 {
			// Deterministic bounded +/- 10% jitter seeded by plan.ScheduleSeed.
			span := intervalMS / 10
			if span > 0 {
				mix := uint64(seed)*0x9E3779B97F4A7C15 ^ uint64(i)*0xBF58476D1CE4E5B9
				jitter := int64(mix%uint64(2*span+1)) - span
				base += jitter
				if base < offsets[i-1] {
					base = offsets[i-1]
				}
			}
		}
		offsets[i] = base
	}
	return offsets
}

func resolveEndpointRequestSizeClass(planClass string, seed int64, number int) string {
	switch planClass {
	case "", "small", "medium", "large":
		return planClass
	case "mixed":
		classes := []string{"small", "medium", "large"}
		idx := int((uint64(number-1) + uint64(seed)) % uint64(len(classes)))
		return classes[idx]
	default:
		return ""
	}
}

func endpointMarkerPrompt(marker, sizeClass string) string {
	base := "Reply with exactly " + marker + ". Do not include any other text."
	var padLines int
	switch sizeClass {
	case "medium":
		padLines = 12
	case "large":
		padLines = 48
	default:
		return base
	}
	var b strings.Builder
	b.WriteString("Synthetic context filler (ignore for the reply):\n")
	for i := 1; i <= padLines; i++ {
		fmt.Fprintf(&b, "line %02d: alpha beta gamma delta epsilon zeta eta theta iota kappa\n", i)
	}
	b.WriteString(base)
	return b.String()
}

func applyEndpointTargets(obs *EndpointObservation, plan EndpointPlan) {
	if plan.TargetLatencyMS <= 0 && plan.TargetTTFTMS <= 0 {
		return
	}
	if obs.Outcome != "matched" && obs.Outcome != "mismatched" {
		met := false
		obs.LatencyTargetMet = &met
		return
	}
	met := plan.TargetLatencyMS <= 0 || obs.DurationMS <= plan.TargetLatencyMS
	if plan.TargetTTFTMS > 0 && (obs.TTFTMS == nil || *obs.TTFTMS > plan.TargetTTFTMS) {
		met = false
	}
	obs.LatencyTargetMet = &met
}

func finalizeEndpointReport(report *EndpointReport) {
	counts := &EndpointOutcomeCounts{Evaluated: len(report.Observations)}
	hasTargets := report.Plan.TargetLatencyMS > 0 || report.Plan.TargetTTFTMS > 0
	var targetsMet int
	hasSchedule := len(report.Plan.ArrivalOffsetsMS) > 0
	for _, obs := range report.Observations {
		if obs.MissedSchedule {
			counts.MissedSchedule++
		}
		if hasTargets && obs.LatencyTargetMet != nil && *obs.LatencyTargetMet {
			targetsMet++
		}
		switch obs.Outcome {
		case "matched":
			counts.Completions++
			counts.VerifiedMatches++
		case "mismatched":
			counts.Completions++
			counts.Mismatches++
			if report.Disposition == "passed" {
				report.Disposition = "failed"
			}
		case "timeout":
			counts.Timeouts++
			report.Disposition = "unresolved"
		case "refused":
			counts.Refusals++
			report.Disposition = "unresolved"
		default:
			counts.Errors++
			report.Disposition = "unresolved"
		}
	}
	if hasTargets {
		counts.LatencyTargetsMet = &targetsMet
	}
	if hasSchedule {
		if counts.MissedSchedule > 0 {
			report.ScheduleDisposition = "missed_schedule"
			// A schedule the client cannot sustain gets its own disposition and
			// no capacity claim follows.
			report.Disposition = "missed_schedule"
		} else {
			report.ScheduleDisposition = "held"
		}
	}
	report.Counts = counts
}

type endpointClock interface {
	Now() time.Time
	SleepUntil(ctx context.Context, target time.Time) error
}

type realEndpointClock struct{}

func (realEndpointClock) Now() time.Time { return time.Now() }

func (realEndpointClock) SleepUntil(ctx context.Context, target time.Time) error {
	wait := time.Until(target)
	if wait <= 0 {
		return nil
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
