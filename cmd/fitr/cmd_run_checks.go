package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/llm"
	"github.com/blisspixel/fitr/internal/ollama"
	"github.com/blisspixel/fitr/internal/render"
)

// measureGeneratedChecks owns the fixed generated-check sampling plan. Every
// declared spec runs in every requested round, which keeps the denominator
// sealed and comparisons paired when a seed set is shared.
func measureGeneratedChecks(ctx context.Context, backend llm.Backend, model string, spec *eval.Spec,
	result *Result, rounds int, display render.Display,
	step func(string, string, func() error) error) error {
	detail := fmt.Sprintf("%d generated tasks", len(spec.Checks)*rounds)
	return step("checks", detail, func() error {
		completed := 0
		for round := range rounds {
			for _, check := range spec.Checks {
				seed := eval.InstanceSeed(result.SeedSet, check.ID, round)
				outcome, runErr := eval.RunCheck(ctx, backend, model, check, seed)
				if runErr != nil {
					return runErr
				}
				result.Checks = append(result.Checks, outcome)
				completed++
				if live, ok := display.(liveTelemetry); ok {
					live.LiveProgress(completed, len(spec.Checks)*rounds,
						fmt.Sprintf("%d of %d generated tasks", completed, len(spec.Checks)*rounds))
				}
			}
		}
		return nil
	})
}

// measureToolPhases runs the tool plumbing probe and, only if it established a
// usable protocol, the tool loop and the mid-loop withdrawal. It reports
// whether tools were usable, because later phases need the same answer.
//
// A capability number measured through broken plumbing is not a capability
// number, so a plumbing failure records SKIP for the dependent phases rather
// than a zero score.
func measureToolPhases(ctx context.Context, c llm.Backend, model string, spec *eval.Spec,
	res *Result, opts runOpts, work string, disp render.Display,
	step, standardStep func(string, string, func() error) error) (bool, error) {
	level, reps := opts.level, opts.reps
	if err := measurePlumbingPhase(ctx, c, model, spec, res, standardStep); err != nil {
		return false, err
	}

	toolReady := res.Plumbing != nil && res.Plumbing.Outcome == eval.OutcomePass && res.Plumbing.Healthy
	if !toolReady && level != "checks" {
		markToolCapabilitySkipped(res, reps, disp)
	}
	if toolReady {
		if err := measureToolCapability(ctx, c, model, spec, res, reps, work, standardStep); err != nil {
			return toolReady, err
		}
	}

	if err := measureWithdrawalPhase(ctx, c, model, spec, res, level, toolReady, work, disp, step); err != nil {
		return toolReady, err
	}
	return toolReady, nil
}

// measurePlumbingPhase runs before every dependent capability phase. A tool
// result without a working protocol is not capability evidence.
func measurePlumbingPhase(ctx context.Context, c llm.Backend, model string, spec *eval.Spec,
	res *Result, standardStep func(string, string, func() error) error) error {
	return standardStep("plumbing", "tool round-trip", func() error {
		p, err := eval.RunPlumbing(ctx, c, model, spec.Plumbing)
		if err != nil {
			return err
		}
		res.Plumbing = &p
		return nil
	})
}

func markToolCapabilitySkipped(res *Result, reps int, disp render.Display) {
	reason := "tool capability not measured because plumbing is unavailable"
	if res.Plumbing != nil && res.Plumbing.Verdict != "" {
		reason = res.Plumbing.Verdict
	}
	disp.Note("tool and agent tasks skipped: "+reason, "warn")
	for range reps {
		res.Tools = append(res.Tools, eval.ToolLoopResult{
			Outcome: eval.OutcomeSkipped, Ended: "plumbing_unavailable", Detail: reason,
		})
	}
}

func measureToolCapability(ctx context.Context, c llm.Backend, model string, spec *eval.Spec,
	res *Result, reps int, work string,
	standardStep func(string, string, func() error) error) error {
	return standardStep("tools", fmt.Sprintf("x%d", reps), func() error {
		for i := range reps {
			t, err := eval.RunToolLoop(ctx, c, model, spec.Tools, filepath.Join(work, fmt.Sprintf("tl%d", i)))
			if err != nil {
				return err
			}
			res.Tools = append(res.Tools, t)
		}
		return nil
	})
}

func measureWithdrawalPhase(ctx context.Context, c llm.Backend, model string, spec *eval.Spec,
	res *Result, level string, toolReady bool, work string, disp render.Display,
	step func(string, string, func() error) error) error {
	if level == "quick" || level == "checks" {
		return nil
	}
	if !toolReady {
		res.Withdrawal = &eval.ToolLoopResult{
			Outcome: eval.OutcomeSkipped, Ended: "plumbing_unavailable",
			Detail: "tool plumbing did not establish a usable protocol",
		}
		return nil
	}
	return step("withdrawal", "a tool vanishes mid-loop", func() error {
		return runWithdrawalLoop(ctx, c, model, spec, res, work, disp)
	})
}

func runWithdrawalLoop(ctx context.Context, c llm.Backend, model string, spec *eval.Spec,
	res *Result, work string, disp render.Display) error {
	w, err := eval.RunToolLoop(ctx, c, model, spec.Withdrawal, filepath.Join(work, "wd"))
	if err == nil {
		res.Withdrawal = &w
		return nil
	}
	// The loop is self-contained, so a transport fault makes only this task
	// undecidable. Cancellation still aborts the complete run.
	if ctx.Err() != nil || errors.Is(err, ollama.ErrInferenceAdmission) || ollama.IsLocalityError(err) {
		return err
	}
	res.Withdrawal = &eval.ToolLoopResult{
		Outcome: eval.OutcomeInconclusive, Ended: "transport_fault",
		Detail: "the tool loop could not complete: " + render.SingleLine(err.Error()),
	}
	disp.Note("withdrawal could not complete, so restraint under change is "+
		"undecided on this run; every other measurement stands", "warn")
	return nil
}
