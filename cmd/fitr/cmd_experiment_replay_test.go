package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func replayTiming(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	return captureCommandOutput(t, func() int {
		return cmdExperiment(t.Context(), append([]string{"replay"}, args...))
	})
}

func TestReplayTimingOffline(t *testing.T) {
	for _, tc := range []struct {
		name, mode, want string
		ab               bool
		code             int
	}{
		{"paired", "", "B minus A", true, exitOK},
		{"depth", "", "decode", false, exitOK},
		{"projected", "slow", "skipped_projected_over_limit", false, exitUnresolved},
		{"cached", "cached", "cache_invalid", false, exitUnresolved},
		{"missing count", "unknown", "cache_invalid", false, exitUnresolved},
		{"unavailable", "fault", "unavailable", false, exitUnresolved},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newTimingFixture(t)
			f.mode = tc.mode
			path := filepath.Join(t.TempDir(), "report.json")
			body, code := f.run(t, tc.ab, "--out", path)
			if code != tc.code {
				t.Fatal(code)
			}
			for _, p := range []string{f.artifact, f.content, f.plan} {
				if err := os.Remove(p); err != nil {
					t.Fatal(err)
				}
			}
			before, tokenized := len(f.order), f.tokenizeCalls.Load()
			out, stderr, code := replayTiming(t, path, "--display", "json")
			if code != tc.code || out != body {
				t.Fatalf("JSON replay exit %d: %.200s", code, stderr)
			}
			out, stderr, code = replayTiming(t, "--display=plain", path)
			if code != tc.code || !strings.Contains(out, tc.want) || !strings.Contains(out, timingScope) {
				t.Fatalf("plain replay exit %d: %.200s %.200s", code, out, stderr)
			}
			out, _, code = replayTiming(t, path, "--display", "none")
			if code != tc.code || out != "" || len(f.order) != before || f.tokenizeCalls.Load() != tokenized {
				t.Fatalf("silent replay exit %d, calls %v", code, f.order)
			}
		})
	}
}

func TestDecideDepthRejectsAmbiguousAndInconsistentReports(t *testing.T) {
	f := newTimingFixture(t)
	dir := t.TempDir()
	path, spec := filepath.Join(dir, "timing.json"), filepath.Join(dir, "spec.json")
	body, code := f.run(t, false)
	if code != exitOK {
		t.Fatal(code)
	}
	writeTimingFixture(t, spec, `{"schema":"fitr.decision.spec.v1","name":"cold","evidence_level":"decide","requirements":[{"id":"cold","cold_prefill_seconds_at":{"target_tokens":2,"max_seconds":1,"content":"real"}}]}`)
	check := func() int {
		_, _, got := captureCommandOutput(t, func() int {
			return cmdDecide(t.Context(), []string{"--depth-report", path, "--spec", spec, "--display", "none"})
		})
		return got
	}
	writeTimingFixture(t, path, body)
	if got := check(); got != exitOK {
		t.Fatal(got)
	}
	for _, replacement := range []string{`"PROMPT_TOKENS":2`, `"prompt_tokens":2,"paged":null`, `"prompt_tokens":2,"paged":false`, `"prompt_tokens":2,"prompt_tokens":2`} {
		changed := strings.Replace(body, `"prompt_tokens":2`, replacement, 1)
		if changed == body {
			t.Fatal("missing fixture field")
		}
		writeTimingFixture(t, path, changed)
		if got := check(); got != exitError {
			t.Errorf("accepted %s, exit %d", replacement, got)
		}
	}
	for name, change := range map[string]func(*depthResult){
		"summary":               func(r *depthResult) { r.Summary = "measured=200" },
		"maximum":               func(r *depthResult) { r.MaxWithinLimit = 200 },
		"scope":                 func(r *depthResult) { r.Scope = "" },
		"reason on measurement": func(r *depthResult) { r.Steps[0].Reason = "unavailable" },
		"values on stop": func(r *depthResult) {
			r.Steps[1].Outcome = "unavailable"
			r.Steps[1].Reason = "missing complete native timings"
			r.Summary = "content=real measured=1 skipped_over_limit=0 invalid_or_unavailable=1"
			r.MaxWithinLimit = 2
		},
	} {
		var r depthResult
		if err := json.Unmarshal([]byte(body), &r); err != nil {
			t.Fatal(err)
		}
		change(&r)
		r.Completion = ""
		r.Completion = timingDigest(t, r)
		writeTimingFixture(t, path, r)
		if got := check(); got != exitError {
			t.Errorf("accepted %s, exit %d", name, got)
		}
	}
}

func TestReplayRejectsChangedPair(t *testing.T) {
	f := newTimingFixture(t)
	path := filepath.Join(t.TempDir(), "private-file.json")
	body, code := f.run(t, true)
	if code != exitOK {
		t.Fatal(code)
	}
	for name, change := range map[string]func(*abResult){
		"swapped arms":      func(r *abResult) { r.Samples[0], r.Samples[1] = r.Samples[1], r.Samples[0] },
		"missing sample":    func(r *abResult) { r.Samples = r.Samples[1:] },
		"cache":             func(r *abResult) { r.Samples[0].CacheKnown = false },
		"timing":            func(r *abResult) { r.Samples[0].DecodeTPS++ },
		"round":             func(r *abResult) { r.Observations[1] = r.Observations[0] },
		"busy":              func(r *abResult) { r.Observations[1].OtherEndpointIdle = false },
		"verdict":           func(r *abResult) { r.Comparisons[0].Verdict = "b_higher" },
		"interval":          func(r *abResult) { r.Comparisons[1].CILow++ },
		"scope":             func(r *abResult) { r.Scope = "PRIVATE-FORGERY" },
		"metric":            func(r *abResult) { r.Metric = "decode" },
		"blocked":           func(r *abResult) { r.Blocked = "unavailable" },
		"missing condition": func(r *abResult) { r.Plan.Live = nil },
		"missing sources":   func(r *abResult) { r.Plan.Live.Sources = nil },
		"plan digest":       func(r *abResult) { r.Plan.Seed++ },
	} {
		var r abResult
		if err := json.Unmarshal([]byte(body), &r); err != nil {
			t.Fatal(err)
		}
		change(&r)
		r.Completion = ""
		r.Completion = timingDigest(t, r)
		writeTimingFixture(t, path, r)
		out, stderr, got := replayTiming(t, path)
		if got != exitError || out != "" || strings.Contains(stderr, "PRIVATE-FORGERY") || strings.Contains(stderr, path) {
			t.Errorf("%s exit %d: %.140s %.140s", name, got, out, stderr)
		}
	}
	for _, bad := range []string{
		strings.Replace(body, `"completion_sha256":"`, `"completion_sha256":"bad`, 1),
		strings.Replace(body, `"round":1`, `"ROUND":1`, 1),
		"{}", body + "{}", strings.Repeat(" ", 1<<20) + body,
	} {
		writeTimingFixture(t, path, bad)
		if _, _, got := replayTiming(t, path); got != exitError {
			t.Errorf("malformed pair exit %d", got)
		}
	}
	for _, args := range [][]string{nil, {path, path}, {path, "--display", "unknown"}, {path, "--live"}, {path, "--out", path}} {
		if _, _, got := replayTiming(t, args...); got != exitUsage {
			t.Errorf("%v exit %d", args, got)
		}
	}
}

func TestTimingBuildEvidence(t *testing.T) {
	f := newTimingFixture(t)
	dir := t.TempDir()
	spec, report := filepath.Join(dir, "build.json"), filepath.Join(dir, "pair.json")
	for _, raw := range []string{
		`{"system_info_contains":["  "]}`,
		`{"system_info_absent":[null]}`,
		`{"commit":"missing","COMMIT":"171527522"}`,
		`{"commit":"171527522","system_info_absent":null}`,
	} {
		writeTimingFixture(t, spec, raw)
		_, _, code := captureCommandOutput(t, func() int {
			_, code, _ := loadOptionalExpectedBuild(spec)
			return code
		})
		if code != exitUsage {
			t.Errorf("accepted %s, exit %d", raw, code)
		}
	}
	writeTimingFixture(t, spec, `{"commit":"171527522","system_info_contains":["Vulkan"]}`)
	body, code := f.run(t, true, "--expected-build", spec, "--out", report)
	var r abResult
	if code != exitOK || json.Unmarshal([]byte(body), &r) != nil {
		t.Fatalf("pair exit %d", code)
	}
	for _, field := range []string{"expectation", "build"} {
		c := *r.Plan.Live
		saved := c.Sources[0]
		if field == "expectation" {
			c.Sources[0].Expectation = ""
		} else {
			c.Sources[0].BuildSHA256 = c.Sources[0].IdentitySHA256
		}
		if _, err := r.Plan.WithTiming(c); err == nil {
			t.Errorf("sealed contradictory %s", field)
		}
		c.Sources[0] = saved
	}
	if out, _, code := replayTiming(t, report, "--display", "json"); code != exitOK || out != body {
		t.Fatalf("pair with expectation replay exit %d", code)
	}
}

func TestReplayDepthStop(t *testing.T) {
	f := newTimingFixture(t)
	f.mode = "cached"
	path := filepath.Join(t.TempDir(), "partial.json")
	body, code := f.run(t, false)
	if code != exitUnresolved {
		t.Fatal(code)
	}
	for name, change := range map[string]func(*depthResult){
		"zero cache":            func(r *depthResult) { *r.Steps[0].CachedTokens = 0 },
		"missing cache count":   func(r *depthResult) { r.Steps[0].CachedTokens = nil },
		"false reason":          func(r *depthResult) { r.Steps[0].Reason = "measured" },
		"resume after stop":     func(r *depthResult) { r.Steps[1].Reason = "missing complete native timings" },
		"timing after stop":     func(r *depthResult) { r.Steps[1].PrefillSeconds = 0.1 },
		"projection after stop": func(r *depthResult) { r.Steps[1].ProjectedPrefillSeconds = new(float64) },
	} {
		var r depthResult
		if err := json.Unmarshal([]byte(body), &r); err != nil {
			t.Fatal(err)
		}
		change(&r)
		r.Completion = ""
		r.Completion = timingDigest(t, r)
		writeTimingFixture(t, path, r)
		if out, _, got := replayTiming(t, path); got != exitError || out != "" {
			t.Errorf("accepted %s, exit %d", name, got)
		}
	}
}

func writeTimingFixture(t *testing.T, path string, v any) {
	t.Helper()
	raw, ok := v.(string)
	if !ok {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		raw = string(b)
	}
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
}

func timingDigest(t *testing.T, v any) string {
	t.Helper()
	digest, err := autoDigest(v)
	if err != nil {
		t.Fatal(err)
	}
	return digest
}
