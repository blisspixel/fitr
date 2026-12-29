package experiment

import (
	"encoding/json"
	"strings"
	"testing"
)

func intPtr(v int) *int { return &v }

func makeQualifiedConfigs() []PrefixDistanceConfig {
	return []PrefixDistanceConfig{
		{
			ConfigID:                  "cfg_a",
			Qualified:                 true,
			Runtime:                   "llama-server",
			ModelDigest:               "sha256:aaaa",
			UncachedTTFTMS:            420,
			UncachedEvidencePreserved: true,
		},
		{
			ConfigID:                  "cfg_b",
			Qualified:                 true,
			Runtime:                   "ollama",
			ModelDigest:               "sha256:bbbb",
			UncachedTTFTMS:            360,
			UncachedEvidencePreserved: true,
		},
	}
}

func makeCrossoverSamples(split string, prefixTok int, flipHeldOut bool) []PrefixDistanceSample {
	type row struct {
		dist    int
		ctrl    bool
		aTTFT   float64
		bTTFT   float64
		aReused *int
		bReused *int
		aPress  string
		bPress  string
	}
	rows := []row{
		{dist: 0, aTTFT: 90, bTTFT: 220, aReused: intPtr(prefixTok), bReused: intPtr(prefixTok / 2), aPress: "low", bPress: "low"},
		{dist: 1, aTTFT: 140, bTTFT: 230, aReused: intPtr(prefixTok), bReused: intPtr(0), aPress: "low", bPress: "moderate"},
		{dist: 4, aTTFT: 410, bTTFT: 350, aReused: intPtr(0), bReused: intPtr(0), aPress: "moderate", bPress: "moderate"},
		{dist: 16, aTTFT: 430, bTTFT: 355, aReused: nil, bReused: nil, aPress: "", bPress: "high"},
		{dist: -1, ctrl: true, aTTFT: 420, bTTFT: 360, aReused: intPtr(0), bReused: intPtr(0), aPress: "low", bPress: "low"},
	}
	out := make([]PrefixDistanceSample, 0, len(rows)*2)
	for i, r := range rows {
		aT, bT := r.aTTFT, r.bTTFT
		if flipHeldOut && r.dist == 4 {
			aT, bT = 200, 410
		}
		inter := r.dist * prefixTok
		if r.ctrl {
			inter = prefixTok
		}
		out = append(out,
			PrefixDistanceSample{
				SampleID: split + "-a-" + string(rune('a'+i)), Split: split, Block: 0, ConfigID: "cfg_a",
				Distance: r.dist, IsControl: r.ctrl, InputBudgetTokens: 4096, OutputBudgetTokens: 256,
				InterveningTokens: inter, ReportedReusedTokens: r.aReused, TTFTMS: aT, ProbeDurationMS: 500,
				TaskValid: true, CompletedValidWork: 1, MemoryPressure: r.aPress,
			},
			PrefixDistanceSample{
				SampleID: split + "-b-" + string(rune('a'+i)), Split: split, Block: 0, ConfigID: "cfg_b",
				Distance: r.dist, IsControl: r.ctrl, InputBudgetTokens: 4096, OutputBudgetTokens: 256,
				InterveningTokens: inter, ReportedReusedTokens: r.bReused, TTFTMS: bT, ProbeDurationMS: 500,
				TaskValid: true, CompletedValidWork: 1, MemoryPressure: r.bPress,
			},
		)
	}
	return out
}

func makeValidCrossoverBundle(flipHeldOut bool) PrefixDistanceBundle {
	samples := append(makeCrossoverSamples("primary", 2048, false),
		makeCrossoverSamples("held_out", 2048, flipHeldOut)...)
	return PrefixDistanceBundle{
		Schema:                       PrefixDistanceBundleSchema,
		HostID:                       "desktop-gpu-1",
		OptInSyntheticText:           true,
		PrefixTokens:                 2048,
		InputBudgetTokens:            4096,
		OutputBudgetTokens:           256,
		NoAutoConfigChanges:          true,
		UncachedEvidenceDisqualified: true,
		Configs:                      makeQualifiedConfigs(),
		Samples:                      samples,
	}
}

func TestPlanPrefixDistanceDeterministicAndValidated(t *testing.T) {
	spec := PrefixDistancePlanSpec{
		HostID:             "workstation-a",
		OptInSyntheticText: true,
		PrefixTokens:       2048,
		InputBudgetTokens:  4096,
		OutputBudgetTokens: 256,
		PairedBlocks:       2,
		Seed:               42,
		Configs:            makeQualifiedConfigs(),
	}
	p1, err := PlanPrefixDistance(spec)
	if err != nil {
		t.Fatalf("PlanPrefixDistance failed: %v", err)
	}
	p2, err := PlanPrefixDistance(spec)
	if err != nil {
		t.Fatalf("second PlanPrefixDistance failed: %v", err)
	}
	if p1.PlanSHA256 != p2.PlanSHA256 || len(p1.PlanSHA256) != 64 {
		t.Fatalf("expected deterministic 64-hex PlanSHA256, got %q vs %q", p1.PlanSHA256, p2.PlanSHA256)
	}
	// 2 splits * 2 blocks * (4 distances + 1 control) * 2 configs = 40 sequences.
	if len(p1.Sequences) != 40 {
		t.Fatalf("expected 40 paired sequences, got %d", len(p1.Sequences))
	}
	if !p1.NoAutoConfigChanges || !p1.UncachedRulePreserved {
		t.Fatal("expected immutable config and uncached-rule flags")
	}
}

func TestPlanPrefixDistanceRejectsInvalidSpec(t *testing.T) {
	base := PrefixDistancePlanSpec{
		HostID: "h1", OptInSyntheticText: true, PrefixTokens: 1024,
		InputBudgetTokens: 2048, OutputBudgetTokens: 128, PairedBlocks: 1,
		Configs: makeQualifiedConfigs(),
	}
	badCases := []struct {
		name string
		edit func(*PrefixDistancePlanSpec)
	}{
		{"missing_host", func(s *PrefixDistancePlanSpec) { s.HostID = "" }},
		{"no_opt_in", func(s *PrefixDistancePlanSpec) { s.OptInSyntheticText = false }},
		{"unqualified", func(s *PrefixDistancePlanSpec) { s.Configs[0].Qualified = false }},
		{"uncached_lost", func(s *PrefixDistancePlanSpec) { s.Configs[1].UncachedEvidencePreserved = false }},
		{"duplicate_cfg", func(s *PrefixDistancePlanSpec) { s.Configs[1].ConfigID = s.Configs[0].ConfigID }},
		{"unsorted_dist", func(s *PrefixDistancePlanSpec) { s.Distances = []int{0, 4, 1} }},
		{"negative_dist", func(s *PrefixDistancePlanSpec) { s.Distances = []int{-1, 0} }},
	}
	for _, tc := range badCases {
		cp := base
		cp.Configs = append([]PrefixDistanceConfig(nil), base.Configs...)
		tc.edit(&cp)
		if _, err := PlanPrefixDistance(cp); err == nil {
			t.Fatalf("expected error for %s", tc.name)
		}
	}
}

func TestEvaluatePrefixDistanceDetectsCrossoverAndUnknownCounters(t *testing.T) {
	bundle := makeValidCrossoverBundle(false)
	report, err := EvaluatePrefixDistance(bundle)
	if err != nil {
		t.Fatalf("EvaluatePrefixDistance failed: %v", err)
	}
	if report.Status != "observed" || !report.WarmupDistinguishable || !report.HeldOutConsistent {
		t.Fatalf("unexpected report status: %+v", report)
	}
	if !report.Primary.ReversalDetected || report.Primary.AdjacentWinner != "cfg_a" || report.Primary.LargeDistanceWinner != "cfg_b" {
		t.Fatalf("expected adjacent cfg_a -> large cfg_b reversal, got %+v", report.Primary)
	}
	if report.Primary.CrossoverDistance == nil || *report.Primary.CrossoverDistance != 4 {
		t.Fatalf("expected crossover distance 4, got %v", report.Primary.CrossoverDistance)
	}
	if report.UnknownReusedCounterCount != 4 || report.UnknownMemoryPressureCount != 2 {
		t.Fatalf("expected unknown counts (4, 2), got (%d, %d)", report.UnknownReusedCounterCount, report.UnknownMemoryPressureCount)
	}
	d16 := report.Primary.Distances[3]
	if d16.Configs[0].ReusedTokensState != PrefixDistanceCounterUnknown ||
		d16.Configs[0].MemoryPressureSummary != PrefixDistanceCounterUnknown {
		t.Fatalf("expected unknown counter labels at d=16, got %+v", d16.Configs[0])
	}
}

func TestEvaluatePrefixDistanceStopRules(t *testing.T) {
	// 1. Unstable ranking across primary vs held-out.
	unstable, err := EvaluatePrefixDistance(makeValidCrossoverBundle(true))
	if err != nil {
		t.Fatalf("unstable evaluate error: %v", err)
	}
	if unstable.Status != "stopped_unstable_ranking" || unstable.HeldOutConsistent {
		t.Fatalf("expected stopped_unstable_ranking, got %s", unstable.Status)
	}

	// 2. Warmup indistinguishable (no reused counter separation and same TTFT as control).
	noWarmup := makeValidCrossoverBundle(false)
	for i := range noWarmup.Samples {
		noWarmup.Samples[i].ReportedReusedTokens = nil
		if noWarmup.Samples[i].Distance == 0 {
			noWarmup.Samples[i].TTFTMS = 415
		}
		if noWarmup.Samples[i].IsControl {
			noWarmup.Samples[i].TTFTMS = 420
		}
	}
	stopped, err := EvaluatePrefixDistance(noWarmup)
	if err != nil {
		t.Fatalf("warmup evaluate error: %v", err)
	}
	if stopped.Status != "stopped_warmup_indistinguishable" || stopped.WarmupDistinguishable {
		t.Fatalf("expected stopped_warmup_indistinguishable, got %s", stopped.Status)
	}

	// 3. Missing held-out split.
	noHeld := makeValidCrossoverBundle(false)
	noHeld.Samples = makeCrossoverSamples("primary", 2048, false)
	missing, err := EvaluatePrefixDistance(noHeld)
	if err != nil {
		t.Fatalf("missing heldout error: %v", err)
	}
	if missing.Status != "unresolved_missing_heldout" {
		t.Fatalf("expected unresolved_missing_heldout, got %s", missing.Status)
	}
}

func TestEvaluatePrefixDistanceScreenVsDense(t *testing.T) {
	bundle := makeValidCrossoverBundle(false)
	denseSamples := makeCrossoverSamples("primary", 2048, false)
	bundle.DenseSweep = &DenseSweepReference{
		HostID:           "desktop-gpu-1",
		Distances:        []int{0, 1, 2, 3, 4, 8, 12, 16},
		Samples:          denseSamples,
		TotalProbeTimeMS: 120000, // Screen is 10000ms -> 0.0833 <= 0.10 target.
	}
	report, err := EvaluatePrefixDistance(bundle)
	if err != nil {
		t.Fatalf("screen vs dense error: %v", err)
	}
	if report.ScreenVsDense == nil {
		t.Fatal("expected ScreenVsDense summary")
	}
	cmp := report.ScreenVsDense
	if !cmp.MeetsOneTenthProbeTimeTarget || cmp.MatchedConfident != 4 || cmp.WrongConfidentChoices != 0 || cmp.Abstentions != 0 {
		t.Fatalf("unexpected screen vs dense result: %+v", cmp)
	}

	// Flip dense sweep at distance 4 -> counts 1 wrong confident choice separately from abstentions.
	bundle.DenseSweep.Samples = makeCrossoverSamples("primary", 2048, true)
	wrongReport, err := EvaluatePrefixDistance(bundle)
	if err != nil {
		t.Fatalf("wrong confident error: %v", err)
	}
	if wrongReport.ScreenVsDense.WrongConfidentChoices != 1 || wrongReport.ScreenVsDense.Abstentions != 0 {
		t.Fatalf("expected 1 wrong confident and 0 abstentions, got %+v", wrongReport.ScreenVsDense)
	}

	// Unstable screen abstains on all 4 distances instead of making wrong confident choices.
	abstainBundle := makeValidCrossoverBundle(true)
	abstainBundle.DenseSweep = bundle.DenseSweep
	abstainReport, err := EvaluatePrefixDistance(abstainBundle)
	if err != nil {
		t.Fatalf("abstain report error: %v", err)
	}
	if abstainReport.ScreenVsDense.WrongConfidentChoices != 0 || abstainReport.ScreenVsDense.Abstentions != 4 {
		t.Fatalf("expected 0 wrong confident and 4 abstentions, got %+v", abstainReport.ScreenVsDense)
	}
}

func TestLoadAndValidateBundleNegativeControls(t *testing.T) {
	if _, err := LoadPrefixDistanceBundle([]byte(`{"schema":"fitr.experiment.prefix-distance.bundle.v1","unknown_field":1}`)); err == nil {
		t.Fatal("expected unknown field error")
	}
	bundle := makeValidCrossoverBundle(false)
	raw, err := json.Marshal(bundle)
	if err != nil {
		t.Fatalf("marshal bundle: %v", err)
	}
	loaded, err := LoadPrefixDistanceBundle(raw)
	if err != nil {
		t.Fatalf("LoadPrefixDistanceBundle failed: %v", err)
	}
	if loaded.HostID != bundle.HostID {
		t.Fatalf("unexpected host %q", loaded.HostID)
	}

	// Duplicate sample ID must fail closed.
	dup := makeValidCrossoverBundle(false)
	dup.Samples[1].SampleID = dup.Samples[0].SampleID
	if _, err := EvaluatePrefixDistance(dup); err == nil || !strings.Contains(err.Error(), "duplicate sample_id") {
		t.Fatalf("expected duplicate sample_id error, got %v", err)
	}

	// Fixed budget drift must fail closed.
	drift := makeValidCrossoverBundle(false)
	drift.Samples[0].OutputBudgetTokens = 512
	if _, err := EvaluatePrefixDistance(drift); err == nil || !strings.Contains(err.Error(), "fixed input/output token budget") {
		t.Fatalf("expected budget violation error, got %v", err)
	}

	// Disabling uncached disqualification must fail closed.
	noDisq := makeValidCrossoverBundle(false)
	noDisq.UncachedEvidenceDisqualified = false
	if _, err := EvaluatePrefixDistance(noDisq); err == nil {
		t.Fatal("expected error when uncached_evidence_disqualified is false")
	}
}
