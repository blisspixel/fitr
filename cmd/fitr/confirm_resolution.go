package main

import (
	"errors"
	"fmt"
	"math"
	"strconv"

	"github.com/blisspixel/fitr/internal/decision"
	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/experiment"
	"github.com/blisspixel/fitr/internal/record"
	"github.com/blisspixel/fitr/internal/stats"
)

func objectiveMetric(spec decision.DecisionSpec) string {
	if spec.Objective == nil {
		return ""
	}
	return spec.Objective.Metric
}

// loadConfirmationNoise checks a timed confirmation before any runtime
// connection. A missing declared gap or an unclaimable noise file is
// unresolved. Flags on an exact byte or behavior objective are a usage error.
func loadConfirmationNoise(spec decision.DecisionSpec, command confirmationCommand) (float64, *record.Record, *record.Record, int, bool) {
	metric := objectiveMetric(spec)
	if !experiment.TimedObjective(metric) {
		if command.minGap != "" || command.noiseFrom != "" || command.noiseFromB != "" {
			errPrint("min-gap and noise-from apply only to a timed confirmation objective", metric,
				"remove them, or set the objective to decode, prefill, or TTFT")
			return 0, nil, nil, exitUsage, false
		}
		return 0, nil, nil, exitOK, true
	}
	if command.minGap == "" || command.noiseFrom == "" {
		errPrint("this confirmation budget is unresolved",
			"a timed objective needs the relative gap to resolve and a sealed noise observation from this device and context",
			"pass --min-gap 0.08 --noise-from result.json")
		return 0, nil, nil, exitUnresolved, false
	}
	gap, err := parseRelativeGap(command.minGap)
	if err != nil {
		errPrint("invalid relative gap", err.Error(), "use 0.08 for an eight percent gap")
		return 0, nil, nil, exitUsage, false
	}
	noiseA, code, ok := readNoiseRecord(command.noiseFrom, metric, command.ctx)
	if !ok {
		return 0, nil, nil, code, false
	}
	var noiseB *record.Record
	if command.noiseFromB != "" {
		noiseB, code, ok = readNoiseRecord(command.noiseFromB, metric, command.ctx)
		if !ok {
			return 0, nil, nil, code, false
		}
	}
	return gap, noiseA, noiseB, exitOK, true
}

func readNoiseRecord(path, metric string, requestedCtx int) (*record.Record, int, bool) {
	noise, err := record.NewStore(resultsDir()).Read(path)
	if err != nil {
		errPrint("could not read noise observation: "+err.Error(), path,
			"pass a sealed fitr result from this device and context")
		return nil, exitError, false
	}
	if _, err = experiment.ClaimableVariationSummary(noise, metric); err != nil {
		errPrint("noise observation cannot set the confirmation budget", err.Error(),
			"pass a claimable result for this metric from this device and context")
		return nil, exitUnresolved, false
	}
	if err = experiment.NoiseContext(noise, requestedCtx); err != nil {
		errPrint("noise observation is not this confirmation context", err.Error(),
			"measure the variation at the context this confirmation will request")
		return nil, exitUnresolved, false
	}
	return noise, exitOK, true
}

func applyConfirmationBudget(metric string, gap float64, noise *record.Record, live device.Fingerprint, repeats int) (int, bool) {
	_, code, ok := evaluateConfirmationBudget(metric, gap, noise, nil, live, repeats)
	return code, ok
}

func evaluateConfirmationBudget(metric string, gap float64, noiseA, noiseB *record.Record, live device.Fingerprint, repeats int) (*experiment.ConfirmationBudget, int, bool) {
	if noiseA == nil {
		return nil, exitOK, true
	}
	if err := experiment.NoiseDevice(live, noiseA); err != nil {
		errPrint("noise observation is not this confirmation device", err.Error(),
			"measure the variation on the device that will run the confirmation")
		return nil, exitUnresolved, false
	}
	primary, err := experiment.ClaimableVariationSummary(noiseA, metric)
	if err != nil {
		errPrint("noise observation cannot set the confirmation budget", err.Error(),
			"pass a claimable result for this metric from this device and context")
		return nil, exitUnresolved, false
	}
	var secondary *experiment.VariationEvidence
	if noiseB != nil {
		if err := experiment.NoiseDevice(live, noiseB); err != nil {
			errPrint("second noise observation is not this confirmation device", err.Error(),
				"measure the variation on the device that will run the confirmation")
			return nil, exitUnresolved, false
		}
		sec, secErr := experiment.ClaimableVariationSummary(noiseB, metric)
		if secErr != nil {
			errPrint("second noise observation cannot set the confirmation budget", secErr.Error(),
				"pass a claimable result for this metric from this device and context")
			return nil, exitUnresolved, false
		}
		secondary = &sec
	}
	sep, budget, err := experiment.EvaluateConfirmationBudget(metric, gap, repeats, primary, secondary)
	if err != nil {
		errPrint("confirmation budget is unresolved", err.Error(),
			"declare a finite gap above zero and a measured variation")
		return nil, exitUnresolved, false
	}
	if sep.Separable {
		return &budget, exitOK, true
	}
	note, hint := budgetRefusalWithSensitivity(sep, gap)
	errPrint("this repeat budget cannot separate the declared gap at the target power", note, hint)
	return nil, exitUnresolved, false
}

func refuseInseparableBudget(cv, gap float64, repeats int) (int, bool) {
	separation, err := stats.PredictMeanSeparation(cv, 1+gap, repeats)
	if err != nil {
		errPrint("confirmation budget is unresolved", err.Error(),
			"declare a finite gap above zero and a measured variation")
		return exitUnresolved, false
	}
	if separation.Separable {
		return exitOK, true
	}
	note, hint := budgetRefusalWithSensitivity(separation, gap)
	errPrint("this repeat budget cannot separate the declared gap at the target power", note, hint)
	return exitUnresolved, false
}

func budgetRefusalWithSensitivity(separation stats.MeanSeparation, gap float64) (string, string) {
	cvText := fmt.Sprintf("%.2f%% CV (equal noise assumed across routes)", separation.CV*100)
	if !separation.EqualCVAssumed && separation.OtherCV > 0 {
		cvText = fmt.Sprintf("%.2f%% / %.2f%% route CVs", separation.CV*100, separation.OtherCV*100)
	}
	sensitivity := ""
	if separation.UpperCV > 0 {
		sensitivity += fmt.Sprintf("; at 95%% upper SD bound %.2f%% (fixed mean), P=%.0f%%",
			separation.UpperCV*100, separation.UpperProbability*100)
	}
	if separation.EqualCVAssumed && separation.AdverseOtherCV > 0 {
		sensitivity += fmt.Sprintf("; adverse unequal %.2f%%/%.2f%% CV gives P=%.0f%%",
			separation.CV*100, separation.AdverseOtherCV*100, separation.AdverseProbability*100)
	}
	if separation.RequiredRepeats == 0 {
		return fmt.Sprintf("-k %d at %s has separation probability %.1f%% (target %.0f%%)%s; no repeat count from %d to %d reaches %.0f%% power for a %.2f%% gap",
				separation.Repeats, cvText, separation.Probability*100, separation.TargetPower*100, sensitivity,
				stats.MinimumComparisonRepeats, stats.MaximumComparisonRepeats, separation.TargetPower*100, gap*100),
			"declare a larger gap or leave the comparison unresolved"
	}
	return fmt.Sprintf("-k %d at %s has separation probability %.1f%% (target %.0f%%)%s; a %.2f%% gap needs -k %d",
			separation.Repeats, cvText, separation.Probability*100, separation.TargetPower*100, sensitivity,
			gap*100, separation.RequiredRepeats),
		fmt.Sprintf("rerun with -k %d, or declare a larger gap", separation.RequiredRepeats)
}

func parseRelativeGap(text string) (float64, error) {
	gap, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(gap) || math.IsInf(gap, 0) || gap <= 0 {
		return 0, errors.New("--min-gap must be a finite number greater than 0")
	}
	return gap, nil
}
