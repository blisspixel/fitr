package eval

import (
	"context"

	"github.com/blisspixel/fitr/internal/isolate"
)

// isolationStatus is the sandbox probe. Tests replace it so a machine with
// bubblewrap does not change cases that are about the unisolated flag.
var isolationStatus = isolate.Probe

type isolatedExecutionKey struct{}

// WithIsolatedExecution opts one run into the bubblewrap worker. Other
// protocols, including auto, tailor, and role confirmation, leave the value
// unset and keep generated code disabled.
func WithIsolatedExecution(ctx context.Context) context.Context {
	return context.WithValue(ctx, isolatedExecutionKey{}, true)
}

// IsolatedExecutionEnabled reports whether this context opted into the worker.
func IsolatedExecutionEnabled(ctx context.Context) bool {
	enabled, _ := ctx.Value(isolatedExecutionKey{}).(bool)
	return enabled
}

func executionKind(ctx context.Context) string {
	if unsafeExecutionEnabled(ctx) {
		return "unsafe"
	}
	if IsolatedExecutionEnabled(ctx) && isolationStatus().Available {
		return "isolated"
	}
	return "unavailable"
}

// isolatedOutcome scores a verifier that ran in the sandbox. A process that
// never started, or a limit that stopped the probe, is an error. It is not
// evidence about the model.
func isolatedOutcome(pass bool, receipt VerificationReceipt) Outcome {
	if receipt.Failure != nil {
		switch receipt.Failure.Kind {
		case FailureExecutorPreflight, FailureExecutorLaunch, FailureExecutorTimeout, FailureExecutorOutputLimit, FailureCancelled:
			return OutcomeError
		}
	}
	if !receipt.ProcessStarted {
		return OutcomeError
	}
	return outcomeFor(pass)
}

func isolationSkipDetail() string {
	reason := isolationStatus().Reason
	if reason == "" {
		return "isolated execution is unavailable"
	}
	return reason
}
