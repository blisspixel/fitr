package eval

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/isolate"
)

func TestIsolatedRunnerUsesTheProbeInterpreterNotPATH(t *testing.T) {
	t.Setenv("FITR_EXECUTOR_HELPER", "1")
	helper := installHelperPython(t, t.TempDir())
	t.Setenv("PATH", t.TempDir())
	previous := isolationStatus
	isolationStatus = func() isolate.Status {
		return isolate.Status{Available: true, Reason: "ready", Interpreter: helper}
	}
	t.Cleanup(func() { isolationStatus = previous })

	runner, err := resolveTaskRunner(WithIsolatedExecution(context.Background()),
		[]string{"python", "test.py"}, map[string]string{"test.py": ""})
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(helper)
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(want) {
		want, err = filepath.Abs(want)
		if err != nil {
			t.Fatal(err)
		}
	}
	if runner.path != filepath.Clean(want) {
		t.Fatalf("resolved %s, want probe interpreter %s", runner.path, filepath.Clean(want))
	}
}

func TestIsolatedRunnerRefusesAnEmptyProbeInterpreter(t *testing.T) {
	previous := isolationStatus
	isolationStatus = func() isolate.Status {
		return isolate.Status{Available: true, Reason: "ready"}
	}
	t.Cleanup(func() { isolationStatus = previous })
	_, err := resolveTaskRunner(WithIsolatedExecution(context.Background()),
		[]string{"python", "test.py"}, map[string]string{"test.py": ""})
	if err == nil || !strings.Contains(err.Error(), "no absolute interpreter") {
		t.Fatalf("empty probe interpreter = %v", err)
	}
}

func TestIsolatedPreflightFailsClosedBeforeSpeedAndKeepsAnUnavailableProbe(t *testing.T) {
	spec, err := LoadSpec()
	if err != nil {
		t.Fatal(err)
	}
	previous := isolationStatus
	t.Cleanup(func() { isolationStatus = previous })
	isolationStatus = func() isolate.Status {
		return isolate.Status{Available: true, Reason: "ready"}
	}
	err = PreflightIsolatedRunners(WithIsolatedExecution(context.Background()), spec)
	if err == nil || !strings.Contains(err.Error(), "no absolute interpreter") {
		t.Fatalf("preflight = %v", err)
	}
	isolationStatus = func() isolate.Status {
		return isolate.Status{Reason: "isolated execution is unavailable: bubblewrap (bwrap) is not installed"}
	}
	if err := PreflightIsolatedRunners(WithIsolatedExecution(context.Background()), spec); err != nil {
		t.Fatalf("unavailable probe aborted the battery: %v", err)
	}
}

func TestIsolationStaysUnavailableWithoutTheRunOptIn(t *testing.T) {
	previous := isolationStatus
	isolationStatus = func() isolate.Status { return isolate.Status{Available: true, Reason: "ready"} }
	t.Cleanup(func() { isolationStatus = previous })
	if executionKind(context.Background()) != "unavailable" {
		t.Fatal("bubblewrap must stay unused unless the run opts in")
	}
	if executionKind(WithIsolatedExecution(context.Background())) != "isolated" {
		t.Fatal("an opted-in run should use the sandbox")
	}
	if executionKind(WithUnsafeExecution(context.Background())) != "unsafe" {
		t.Fatal("the unisolated flag still wins over the sandbox")
	}
}

func TestSandboxLaunchFailureIsNotAModelScore(t *testing.T) {
	launch := VerificationReceipt{Failure: failure(FailureExecutorLaunch, "verify", errors.New("cannot start"))}
	if isolatedOutcome(false, launch) != OutcomeError {
		t.Fatalf("launch failure = %s", isolatedOutcome(false, launch))
	}
	cancelled := verifierReceiptFromProcess(nil, true, -1, errors.New("killed"), context.Canceled, "OK")
	if isolatedOutcome(false, cancelled) != OutcomeError || cancelled.Failure == nil || cancelled.Failure.Kind != FailureCancelled {
		t.Fatalf("cancelled verifier = %+v", cancelled)
	}
	ran := VerificationReceipt{
		ProcessStarted: true, ExitCode: 1,
		Failure: failure(FailureExecutorExit, "verify", errors.New("exit status 1")),
	}
	if isolatedOutcome(false, ran) != OutcomeFail {
		t.Fatalf("failed verifier = %s", isolatedOutcome(false, ran))
	}
}

func TestIsolatedVerifierPassIsAMeasuredOutcome(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("bubblewrap worker is Linux-only")
	}
	if !isolate.Probe().Available {
		t.Skip(isolate.Probe().Reason)
	}
	previous := isolationStatus
	isolationStatus = isolate.Probe
	t.Cleanup(func() { isolationStatus = previous })

	dir := t.TempDir()
	script := "print('PASS_TOKEN')\n"
	if err := os.WriteFile(filepath.Join(dir, "check.py"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	runner, err := resolveTaskRunner(context.Background(), []string{"python3", "check.py"}, map[string]string{"check.py": script})
	if err != nil {
		t.Fatal(err)
	}
	spec := ExecSpec{PassIfStdoutContains: "PASS_TOKEN"}
	result := ExecResult{}
	ctx := WithIsolatedExecution(context.Background())
	gradeExecResult(ctx, dir, runner, spec, &result)
	if result.Outcome != OutcomePass || !result.Pass {
		t.Fatalf("isolated pass = %+v", result)
	}
	if _, measured := MeasuredOutcome(result.Outcome, false); !measured {
		t.Fatal("an isolated pass was not a measured outcome")
	}

	if err := os.WriteFile(filepath.Join(dir, "check.py"), []byte("print('nope')\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	failed := ExecResult{}
	gradeExecResult(ctx, dir, runner, spec, &failed)
	if failed.Outcome != OutcomeFail || failed.Pass {
		t.Fatalf("isolated fail = %+v", failed)
	}
}

func TestIsolatedBuiltinImports(t *testing.T) {
	if !isolate.Probe().Available {
		t.Skip(isolate.Probe().Reason)
	}
	previous := isolationStatus
	isolationStatus = isolate.Probe
	t.Cleanup(func() { isolationStatus = previous })
	spec, err := LoadSpec()
	if err != nil {
		t.Fatal(err)
	}
	write := `import sys, re
assert sys.flags.isolated and '/work' in sys.path and '' not in sys.path
def parse_duration(s):
    if not re.fullmatch(r'(?:[0-9]+[dhms])+',s): raise ValueError
    return sum(int(n)*dict(d=86400,h=3600,m=60,s=1)[u] for n,u in re.findall(r'([0-9]+)([dhms])',s))`
	fix := strings.Replace(spec.CodeFix.Files["discounts.py"], "amount * pct", "amount * pct / 100", 1)
	for _, tc := range []struct {
		name        string
		task        ExecSpec
		fence, code string
		pass        bool
	}{
		{"write", spec.CodeWrite, "python", write, true},
		{"fix", spec.CodeFix, "python discounts.py", fix, true},
		{"incorrect", spec.CodeFix, "python discounts.py", spec.CodeFix.Files["discounts.py"], false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := &fakeBackend{genTexts: []string{"```" + tc.fence + "\n" + tc.code + "\n```"}}
			got, err := RunExec(WithIsolatedExecution(t.Context()), b, "fixture", tc.task, t.TempDir())
			if err != nil || got.Pass != tc.pass || got.Outcome != outcomeFor(tc.pass) || (!tc.pass && !strings.Contains(got.Detail, "AssertionError")) {
				t.Fatalf("pass=%t outcome=%s err=%v detail=%s", got.Pass, got.Outcome, err, got.Detail)
			}
		})
	}
}
