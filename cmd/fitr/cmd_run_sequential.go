package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/record"
	"github.com/blisspixel/fitr/internal/render"
	"github.com/blisspixel/fitr/internal/stats"
	"github.com/blisspixel/fitr/internal/strictjson"
)

const (
	defaultSequentialMaxRounds = 48
	maxCLISequentialRounds     = 1000
	SequentialBundleSchema     = "fitr.experiment.sequential.bundle.v1"
)

// SequentialBundle packages a sealed Section 6 sequential schedule alongside
// its completion record for standalone offline exact-rational verification via
// `fitr experiment replay`.
type SequentialBundle struct {
	Schema     string                     `json:"schema"`
	Schedule   stats.SequentialSchedule   `json:"schedule"`
	Completion stats.SequentialCompletion `json:"completion"`
}

type sequentialReplaySummary struct {
	Schema                   string                     `json:"schema"`
	Source                   string                     `json:"source"`
	Verified                 bool                       `json:"verified"`
	ScheduleCommitmentSHA256 string                     `json:"schedule_commitment_sha256"`
	MaxRounds                int                        `json:"max_rounds"`
	ObservationsExecuted     int                        `json:"observations_executed"`
	Needs                    []stats.NeedCompletion     `json:"needs"`
	Model                    string                     `json:"model,omitempty"`
	Profile                  string                     `json:"profile,omitempty"`
	SchemaVersion            int                        `json:"schema_version,omitempty"`
	EvidenceSHA256           string                     `json:"evidence_sha256,omitempty"`
	Schedule                 *stats.SequentialSchedule  `json:"-"`
	Completion               stats.SequentialCompletion `json:"-"`
}

func validateSequentialRunFlags(flags *runFlags, reportError func(string, string, string)) (int, bool) {
	if !*flags.sequential && *flags.maxRounds != 0 {
		reportError("--max-rounds requires --sequential", "", "add --sequential or remove --max-rounds")
		return exitUsage, false
	}
	if !*flags.sequential {
		return exitOK, true
	}
	if *flags.seedSet != "" {
		reportError("--sequential cannot be combined with --seedset",
			"user-picked deterministic seed schedules are ineligible for anytime-valid claims",
			"remove --seedset so fitr seals a fresh CSPRNG selector seed")
		return exitUsage, false
	}
	if *flags.checksOnly {
		reportError("--sequential cannot be combined with --checks-only",
			"paired calibration remains fixed-plan only",
			"remove --sequential for paired calibration, or remove --checks-only")
		return exitUsage, false
	}
	if *flags.quick || *flags.contextTiers != "" {
		reportError("--sequential requires a run level with generated checks",
			"--quick and --context-tiers do not run the generated check battery",
			"run fitr run <model> --sequential [--max-rounds N]")
		return exitUsage, false
	}
	if *flags.maxRounds < 0 || *flags.maxRounds > maxCLISequentialRounds {
		reportError("invalid --max-rounds",
			fmt.Sprintf("--max-rounds must be between 1 and %d", maxCLISequentialRounds),
			fmt.Sprintf("omit --max-rounds for the default (%d)", defaultSequentialMaxRounds))
		return exitUsage, false
	}
	return exitOK, true
}

func runScoringContract(sequential bool, defaultSchema int) (record.ScoringPolicy, int) {
	if sequential {
		return record.SequentialScoringPolicy(), record.SequentialEvidenceSchemaVersion
	}
	return record.CurrentScoringPolicy(), defaultSchema
}

func resolvedSequentialMaxRounds(requested int) int {
	if requested > 0 {
		return requested
	}
	return defaultSequentialMaxRounds
}

func sealSequentialCheckPlan(run *runExecution) error {
	designs, err := record.BuildSequentialNeedDesigns(run.spec.Checks, run.profile)
	if err != nil {
		return fmt.Errorf("build sequential check design: %w", err)
	}
	sched, err := stats.SealSequentialSchedule(stats.SequentialScheduleInput{
		MaxRounds:     resolvedSequentialMaxRounds(run.opts.sequentialMaxRounds),
		ProfileDigest: run.provenance.ProfileSHA256,
		PolicyDigest:  run.provenance.ScoringPolicySHA256,
		Needs:         designs,
		SeedSource:    stats.SeedSourceCSPRNG,
	})
	if err != nil {
		return fmt.Errorf("seal sequential schedule: %w", err)
	}
	if err := run.result.PlanSequential(sched); err != nil {
		return fmt.Errorf("bind sequential schedule: %w", err)
	}
	ctrl, err := stats.NewFiltrationController(sched)
	if err != nil {
		return fmt.Errorf("initialize sequential controller: %w", err)
	}
	run.sequentialSchedule = &sched
	run.sequentialCtrl = ctrl
	return nil
}

func measureSequentialChecks(run *runExecution) error {
	if run.sequentialSchedule == nil || run.sequentialCtrl == nil {
		return errors.New("sequential schedule was not sealed before inference")
	}
	specByID := make(map[string]eval.CheckSpec, len(run.spec.Checks))
	for _, cs := range run.spec.Checks {
		specByID[cs.ID] = cs
	}
	maxTotal := run.result.TaskPlan.CheckTrialsLimit
	detail := fmt.Sprintf("sequential up to %d rounds (%d needs)",
		run.sequentialSchedule.MaxRounds, len(run.sequentialSchedule.Needs))
	return run.step("checks", detail, func() error {
		completed := 0
		for _, design := range run.sequentialSchedule.Needs {
			if err := runSequentialNeed(run, design.Need, specByID, maxTotal, &completed); err != nil {
				return err
			}
		}
		comp, err := run.sequentialCtrl.Complete()
		if err != nil {
			return err
		}
		return run.result.AttachSequential(*run.sequentialSchedule, comp)
	})
}

func runSequentialNeed(
	run *runExecution, need string, specByID map[string]eval.CheckSpec, maxTotal int, completed *int,
) error {
	for {
		entries, round, ok, err := run.sequentialCtrl.NextRound(need)
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		roundObs := make([]stats.SequentialObservation, 0, len(entries))
		for _, entry := range entries {
			obs, err := executeSequentialEntry(run, entry, specByID)
			if err != nil {
				return err
			}
			roundObs = append(roundObs, obs)
			*completed++
			if live, ok := run.display.(liveTelemetry); ok {
				live.LiveProgress(*completed, maxTotal,
					fmt.Sprintf("%s round %d (%d/%d max)", need, round, *completed, maxTotal))
			}
		}
		snap, err := run.sequentialCtrl.RecordRound(need, round, roundObs)
		if err != nil {
			return err
		}
		if snap.Decision != stats.DecisionContinue {
			return nil
		}
	}
}

func executeSequentialEntry(
	run *runExecution, entry stats.ScheduledEntry, specByID map[string]eval.CheckSpec,
) (stats.SequentialObservation, error) {
	cs, ok := specByID[entry.TaskID]
	if !ok {
		return stats.SequentialObservation{}, fmt.Errorf("scheduled task %q is missing from check spec", entry.TaskID)
	}
	seed, err := record.SequentialInstanceSeedUint64(entry.InstanceSeed)
	if err != nil {
		return stats.SequentialObservation{}, err
	}
	outcome, err := eval.RunCheck(run.ctx, run.backend, run.model, cs, seed)
	if err != nil {
		return stats.SequentialObservation{}, err
	}
	trialOutcome, err := record.EvalOutcomeToTrialOutcome(outcome.Outcome)
	if err != nil {
		return stats.SequentialObservation{}, err
	}
	run.result.Checks = append(run.result.Checks, outcome)
	return stats.SequentialObservation{
		ScheduleIndex: entry.ScheduleIndex,
		Round:         entry.Round,
		Need:          entry.Need,
		Family:        entry.Family,
		TaskID:        entry.TaskID,
		InstanceSeed:  entry.InstanceSeed,
		Outcome:       trialOutcome,
	}, nil
}

func replaySequentialByHeader(mode string, schema string, schemaVersion int, raw []byte) (int, bool) {
	if schema == SequentialBundleSchema {
		summary, ok := replaySequentialBundle(raw)
		if !ok {
			return 0, false
		}
		return displaySequentialReplay(mode, summary), true
	}
	if schemaVersion == record.SequentialEvidenceSchemaVersion {
		summary, ok := replaySequentialRecord(raw)
		if !ok {
			return 0, false
		}
		return displaySequentialReplay(mode, summary), true
	}
	return 0, false
}

func replaySequentialBundle(raw []byte) (sequentialReplaySummary, bool) {
	var bundle SequentialBundle
	if strictjson.UnmarshalExact(raw, &bundle) != nil || bundle.Schema != SequentialBundleSchema {
		return sequentialReplaySummary{}, false
	}
	if stats.VerifySequentialReplay(bundle.Schedule, bundle.Completion) != nil {
		return sequentialReplaySummary{}, false
	}
	return sequentialReplaySummary{
		Schema:                   SequentialBundleSchema,
		Source:                   "sequential_bundle",
		Verified:                 true,
		ScheduleCommitmentSHA256: bundle.Schedule.CommitmentSHA256,
		MaxRounds:                bundle.Schedule.MaxRounds,
		ObservationsExecuted:     len(bundle.Completion.Observations),
		Needs:                    bundle.Completion.Needs,
		Schedule:                 &bundle.Schedule,
		Completion:               bundle.Completion,
	}, true
}

func replaySequentialRecord(raw []byte) (sequentialReplaySummary, bool) {
	rec, err := record.DecodeSequentialRecordJSON(raw)
	if err != nil || rec.Sequential == nil {
		return sequentialReplaySummary{}, false
	}
	evidenceSHA := ""
	if rec.Completion != nil {
		evidenceSHA = rec.Completion.EvidenceSHA256
	}
	return sequentialReplaySummary{
		Schema:                   record.SequentialCompletionReceiptSchema,
		Source:                   "schema_7_record",
		Verified:                 true,
		ScheduleCommitmentSHA256: rec.Sequential.Schedule.CommitmentSHA256,
		MaxRounds:                rec.Sequential.Schedule.MaxRounds,
		ObservationsExecuted:     len(rec.Sequential.Completion.Observations),
		Needs:                    rec.Sequential.Completion.Needs,
		Model:                    rec.Model,
		Profile:                  rec.Profile,
		SchemaVersion:            rec.SchemaVersion,
		EvidenceSHA256:           evidenceSHA,
		Schedule:                 &rec.Sequential.Schedule,
		Completion:               rec.Sequential.Completion,
	}, true
}

func displaySequentialReplay(mode string, summary sequentialReplaySummary) int {
	code := sequentialReplayExitCode(summary.Needs)
	switch render.Resolve(mode) {
	case "none":
		return code
	case "json":
		if writeExperimentJSON(summary) != exitOK {
			return exitError
		}
		return code
	default:
		fmt.Fprintln(os.Stdout, renderSequentialReplay(summary))
		return code
	}
}

func sequentialReplayExitCode(needs []stats.NeedCompletion) int {
	unresolved := false
	for _, nc := range needs {
		switch nc.Decision {
		case stats.DecisionBelowGate:
			if nc.Scope == stats.ScopeCrossFamily {
				return exitGates
			}
			unresolved = true
		case stats.DecisionAboveGate:
			if nc.Scope != stats.ScopeCrossFamily || len(nc.FlaggedFamilies) > 0 {
				unresolved = true
			}
		default:
			unresolved = true
		}
	}
	if unresolved {
		return exitUnresolved
	}
	return exitOK
}

func renderSequentialReplay(summary sequentialReplaySummary) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Sequential e-process replay (verified)   %s\n", terminalText(summary.ScheduleCommitmentSHA256))
	if summary.Model != "" {
		fmt.Fprintf(&b, "  model       %s   profile   %s   schema   %d\n",
			terminalText(summary.Model), terminalText(summary.Profile), summary.SchemaVersion)
	}
	fmt.Fprintf(&b, "  max_rounds  %d   observations   %d\n", summary.MaxRounds, summary.ObservationsExecuted)
	for _, nc := range summary.Needs {
		line := fmt.Sprintf("  %-22s  %-17s  rounds=%d  pass=%d fail=%d  scope=%s  stop=%s  e+=%s  e-=%s",
			terminalText(nc.Need), nc.Decision, nc.RoundsExecuted,
			nc.OutcomeCounts.Pass, nc.OutcomeCounts.Fail, nc.Scope,
			terminalText(nc.StopReason), nc.FinalEPlus, nc.FinalEMinus)
		if len(nc.FlaggedFamilies) > 0 {
			line += "  flagged=" + terminalText(strings.Join(nc.FlaggedFamilies, ","))
		}
		b.WriteString(line + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}
