package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/ollama"
	"github.com/blisspixel/fitr/internal/record"
	"github.com/blisspixel/fitr/internal/render"
	"github.com/blisspixel/fitr/internal/score"
	"github.com/blisspixel/fitr/internal/stats"
)

func TestSequentialRunFlagValidation(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"max-rounds without sequential", []string{"model-a", "--max-rounds", "12"}, "--max-rounds requires --sequential"},
		{"sequential with seedset", []string{"model-a", "--sequential", "--seedset", "pinned"}, "cannot be combined with --seedset"},
		{"sequential with checks-only", []string{"model-a", "--sequential", "--checks-only"}, "cannot be combined with --checks-only"},
		{"sequential with quick", []string{"model-a", "--sequential", "--quick"}, "requires a run level with generated checks"},
		{"sequential with context-tiers", []string{"model-a", "--sequential", "--context-tiers", "2048,8192"}, "requires a run level with generated checks"},
		{"negative max-rounds", []string{"model-a", "--sequential", "--max-rounds", "-1"}, "invalid --max-rounds"},
		{"excessive max-rounds", []string{"model-a", "--sequential", "--max-rounds", "5000"}, "invalid --max-rounds"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stdout, stderr, code := captureCommandOutput(t, func() int {
				return cmdRun(context.Background(), tc.args)
			})
			if code != exitUsage || stdout != "" || !strings.Contains(stderr, tc.want) {
				t.Fatalf("args=%v got code=%d stdout=%q stderr=%q, want %q", tc.args, code, stdout, stderr, tc.want)
			}
		})
	}
	cmd, code, ok := parseRunCommand([]string{"model-a", "--sequential", "--max-rounds", "12"}, nil)
	if !ok || code != exitOK || !cmd.sequential || cmd.sequentialMaxRounds != 12 {
		t.Fatalf("parseRunCommand valid sequential = (%+v, code=%d, ok=%v)", cmd, code, ok)
	}
}

type sequentialFakeBackend struct {
	*runIntegrationBackend
	answers map[string]string
}

func (b *sequentialFakeBackend) Generate(_ context.Context, _ string, prompt string, _ ollama.Sampling) (string, ollama.Metrics, error) {
	if ans, ok := b.answers[prompt]; ok {
		return ans, ollama.Metrics{}, nil
	}
	return "WRONG", ollama.Metrics{}, nil
}

func realTwoFamilyStructuredSpec(t *testing.T) *eval.Spec {
	t.Helper()
	full, err := eval.LoadSpec()
	if err != nil {
		t.Fatal(err)
	}
	seenFam := map[string]bool{}
	var picked []eval.CheckSpec
	for _, cs := range full.Checks {
		if cs.Need != "structured_output" || seenFam[cs.Family] {
			continue
		}
		seenFam[cs.Family] = true
		picked = append(picked, cs)
		if len(picked) == 2 {
			break
		}
	}
	if len(picked) != 2 {
		t.Fatalf("expected at least 2 structured_output families, got %d", len(picked))
	}
	return &eval.Spec{Checks: picked}
}

func populateSequentialOracle(t *testing.T, sched stats.SequentialSchedule, spec *eval.Spec, failFamily string, allFail bool) map[string]string {
	t.Helper()
	byID := make(map[string]eval.CheckSpec, len(spec.Checks))
	for _, cs := range spec.Checks {
		byID[cs.ID] = cs
	}
	answers := make(map[string]string)
	for _, r := range sched.Rounds {
		for _, e := range r.Entries {
			seed, err := record.SequentialInstanceSeedUint64(e.InstanceSeed)
			if err != nil {
				t.Fatal(err)
			}
			inst := eval.Generate(byID[e.TaskID], seed)
			if allFail || (failFamily != "" && e.Family == failFamily) {
				answers[inst.Prompt] = "WRONG"
			} else {
				answers[inst.Prompt] = inst.Canon
			}
		}
	}
	return answers
}

func newSyntheticSequentialExec(t *testing.T, model string, maxRounds int) (*runExecution, *sequentialFakeBackend, device.Profile, record.RunProvenance) {
	t.Helper()
	profile := device.Profile{Name: "default", Gates: map[string]device.Gate{"structured_output": {"pass_rate_min": 0.75}}}
	spec := realTwoFamilyStructuredSpec(t)
	prov, err := record.NewRunProvenance(
		"sha256:"+strings.Repeat("1", 64), "sha256:"+strings.Repeat("2", 64),
		profile, record.SequentialScoringPolicy(),
		record.SoftwareReceipt{FitrVersion: version, SoftwareBuildSHA256: "sha256:" + strings.Repeat("3", 64), BackendProtocol: record.BackendProtocolOllama},
	)
	if err != nil {
		t.Fatal(err)
	}
	fp := device.Fingerprint{
		Host: "test-host", OS: "linux", CPU: "test-cpu", RAMGb: 64, GPU: "test-gpu", GPUBackend: "vulkan",
		Runtime: "ollama 0.40", InferenceDevice: "GPU 100%",
		Config: map[string]string{"OLLAMA_FLASH_ATTENTION": "1"}, ConfigSource: device.ConfigSourceServerLog,
	}
	eff := 8192
	fpV2, err := device.NewFingerprintV2(fp, device.ContextVerification{RequestedTokens: 8192, EffectiveTokens: &eff, EffectiveSource: device.ContextSourceRuntimeReport})
	if err != nil {
		t.Fatal(err)
	}
	key, err := fpV2.ComparabilityKey()
	if err != nil {
		t.Fatal(err)
	}
	res := &Result{
		SchemaVersion: record.SequentialEvidenceSchemaVersion, Model: model,
		StartedAt: time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC).Format(time.RFC3339),
		Level:     "default", ExecutionPolicy: record.ExecutionDisabled, SeedSet: "2026-12-29T10:00:00Z",
		Repeats: 3, NumCtx: 8192, Device: fp, DeviceV2: &fpV2, DeviceKey: key, Profile: profile.Name,
		Rep: score.RepetitionMetrics(""),
	}
	disp := render.New("none")
	t.Cleanup(disp.Close)
	fake := &sequentialFakeBackend{runIntegrationBackend: &runIntegrationBackend{}}
	return &runExecution{
		ctx: context.Background(), backend: fake,
		model: model, opts: runOpts{level: "default", sequential: true, sequentialMaxRounds: maxRounds},
		display: disp, spec: spec, profile: profile, provenance: prov, result: res,
	}, fake, profile, prov
}

func runSyntheticSequentialRecord(t *testing.T, model string, maxRounds int, failFamily string, allFail bool) *record.Record {
	t.Helper()
	runExec, fake, profile, prov := newSyntheticSequentialExec(t, model, maxRounds)
	if err := sealSequentialCheckPlan(runExec); err != nil {
		t.Fatalf("sealSequentialCheckPlan: %v", err)
	}
	fake.answers = populateSequentialOracle(t, *runExec.sequentialSchedule, runExec.spec, failFamily, allFail)
	id, err := record.NewModelIdentity(model, model, "ollama", "ollama 0.40", "sha256:"+strings.Repeat("9", 64), "", 1024)
	if err != nil {
		t.Fatal(err)
	}
	res := runExec.result
	if err := res.AttachManifest(id, prov); err != nil {
		t.Fatalf("AttachManifest: %v", err)
	}
	if err := measureSequentialChecks(runExec); err != nil {
		t.Fatalf("measureSequentialChecks: %v", err)
	}
	counts, err := res.DeriveEvidenceCounts()
	if err != nil {
		t.Fatalf("DeriveEvidenceCounts: %v", err)
	}
	res.EvidenceCounts = counts
	res.Scorecard = score.ScoreSequential(measure(res), res.Sequential.Schedule, res.Sequential.Completion, profile)
	if err := res.CompleteEvidence(profile); err != nil {
		t.Fatalf("CompleteEvidence: %v", err)
	}
	return res
}

func TestSequentialRunReplayCompareAndCalibrateIsolation(t *testing.T) {
	resultsDir := t.TempDir()
	t.Setenv("FITR_RESULTS", resultsDir)
	twoFam := realTwoFamilyStructuredSpec(t)
	secondFam := twoFam.Checks[1].Family
	passRec := runSyntheticSequentialRecord(t, "seq-pass:8b", 40, "", false)
	failRec := runSyntheticSequentialRecord(t, "seq-fail:8b", 20, "", true)
	guardRec := runSyntheticSequentialRecord(t, "seq-guard:8b", 40, secondFam, false)
	store := record.NewStore(resultsDir)
	passPaths, err := store.Save(passRec)
	if err != nil {
		t.Fatal(err)
	}
	failPaths, err := store.Save(failRec)
	if err != nil {
		t.Fatal(err)
	}
	guardPaths, err := store.Save(guardRec)
	if err != nil {
		t.Fatal(err)
	}
	assertSequentialReplay(t, passPaths.CanonicalPath, exitOK, "ABOVE_GATE")
	assertSequentialReplay(t, failPaths.CanonicalPath, exitGates, "BELOW_GATE")
	assertSequentialReplay(t, guardPaths.CanonicalPath, exitUnresolved, "family_below_gate:"+secondFam)
	assertSequentialBundleReplayAndTamper(t, passRec)
	assertSequentialCompareAndCalibrateRefused(t)
}

func assertSequentialBundleReplayAndTamper(t *testing.T, rec *record.Record) {
	t.Helper()
	dir := t.TempDir()
	bundlePath := filepath.Join(dir, "seq-bundle.json")
	bundleBytes, err := json.Marshal(SequentialBundle{
		Schema: SequentialBundleSchema, Schedule: rec.Sequential.Schedule, Completion: rec.Sequential.Completion,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bundlePath, bundleBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	assertSequentialReplay(t, bundlePath, exitOK, "ABOVE_GATE")
	tamperedPath := filepath.Join(dir, "tampered.json")
	tampered := strings.Replace(string(bundleBytes), `"ABOVE_GATE"`, `"BELOW_GATE"`, 1)
	if err := os.WriteFile(tamperedPath, []byte(tampered), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, code := captureCommandOutput(t, func() int { return cmdExperimentReplay([]string{tamperedPath}) })
	if code != exitError {
		t.Fatalf("tampered sequential bundle exit = %d, want %d", code, exitError)
	}
}

func assertSequentialCompareAndCalibrateRefused(t *testing.T) {
	t.Helper()
	cmpOut, _, cmpCode := captureCommandOutput(t, func() int {
		return cmdCompare(context.Background(), []string{"seq-pass:8b", "seq-fail:8b"})
	})
	if cmpCode != exitError || !strings.Contains(cmpOut, "sequential stopping is ineligible") {
		t.Fatalf("compare accepted sequential runs: code=%d out=%q", cmpCode, cmpOut)
	}
	_, calErr, calCode := captureCommandOutput(t, func() int {
		return cmdCalibrate(context.Background(), []string{"seq-pass:8b", "seq-fail:8b"})
	})
	if calCode != exitUsage || !strings.Contains(calErr, "sequential stopping") {
		t.Fatalf("calibrate accepted sequential runs: code=%d err=%q", calCode, calErr)
	}
}

func assertSequentialReplay(t *testing.T, path string, wantCode int, wantSubstr string) {
	t.Helper()
	stdout, stderr, code := captureCommandOutput(t, func() int {
		return cmdExperimentReplay([]string{path, "--display", "plain"})
	})
	if code != wantCode || stderr != "" || !strings.Contains(stdout, wantSubstr) {
		t.Fatalf("replay plain %s: code=%d want=%d stderr=%q stdout=%q", path, code, wantCode, stderr, stdout)
	}
	jsonOut, stderr, code := captureCommandOutput(t, func() int {
		return cmdExperimentReplay([]string{path, "--display", "json"})
	})
	if code != wantCode || stderr != "" || !strings.Contains(jsonOut, `"verified":true`) {
		t.Fatalf("replay json %s: code=%d want=%d stderr=%q stdout=%q", path, code, wantCode, stderr, jsonOut)
	}
}
