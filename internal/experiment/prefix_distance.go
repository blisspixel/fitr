package experiment

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
)

const (
	// PrefixDistancePlanSchema versions the sealed paired-block sequence plan.
	PrefixDistancePlanSchema = "fitr.experiment.prefix-distance.plan.v1"
	// PrefixDistanceBundleSchema versions the offline observation bundle.
	PrefixDistanceBundleSchema = "fitr.experiment.prefix-distance.bundle.v1"
	// PrefixDistanceReportSchema versions the derived crossover diagnostic report.
	PrefixDistanceReportSchema = "fitr.experiment.prefix-distance.report.v1"

	// PrefixDistanceCounterUnknown labels any missing runtime counter or pressure field.
	PrefixDistanceCounterUnknown = "unknown"

	prefixDistanceTieTol    = 0.02
	prefixDistanceWarmupMin = 0.05
	prefixDistanceMaxBlocks = 64
	prefixDistanceMaxDists  = 64
)

// DefaultPrefixDistances returns the four-distance screen from Issue #264.
func DefaultPrefixDistances() []int {
	return []int{0, 1, 4, 16}
}

// PrefixDistanceConfig describes one already-qualified candidate configuration
// on the same host. Cached observations never replace raw uncached evidence.
type PrefixDistanceConfig struct {
	ConfigID                  string  `json:"config_id"`
	Qualified                 bool    `json:"qualified"`
	Runtime                   string  `json:"runtime,omitempty"`
	ModelDigest               string  `json:"model_digest,omitempty"`
	UncachedTTFTMS            float64 `json:"uncached_ttft_ms,omitempty"`
	UncachedEvidencePreserved bool    `json:"uncached_evidence_preserved"`
}

// PrefixDistancePlanSpec defines the inputs for a paired-block reuse-distance plan.
type PrefixDistancePlanSpec struct {
	HostID             string                 `json:"host_id"`
	OptInSyntheticText bool                   `json:"opt_in_synthetic_text"`
	PrefixTokens       int                    `json:"prefix_tokens"`
	InputBudgetTokens  int                    `json:"input_budget_tokens"`
	OutputBudgetTokens int                    `json:"output_budget_tokens"`
	Distances          []int                  `json:"distances"`
	PairedBlocks       int                    `json:"paired_blocks"`
	Seed               uint64                 `json:"seed"`
	Configs            []PrefixDistanceConfig `json:"configs"`
}

// PrefixDistanceSequence is one planned prompt sequence inside a paired block.
type PrefixDistanceSequence struct {
	SequenceID         string `json:"sequence_id"`
	Split              string `json:"split"`
	Block              int    `json:"block"`
	OrderInBlock       int    `json:"order_in_block"`
	ConfigID           string `json:"config_id"`
	Distance           int    `json:"distance"`
	IsControl          bool   `json:"is_control"`
	InterveningTokens  int    `json:"intervening_tokens"`
	InputBudgetTokens  int    `json:"input_budget_tokens"`
	OutputBudgetTokens int    `json:"output_budget_tokens"`
}

// PrefixDistancePlan is a deterministic paired-block schedule over primary and held-out splits.
type PrefixDistancePlan struct {
	Schema                string                   `json:"schema"`
	HostID                string                   `json:"host_id"`
	OptInSyntheticText    bool                     `json:"opt_in_synthetic_text"`
	PrefixTokens          int                      `json:"prefix_tokens"`
	InputBudgetTokens     int                      `json:"input_budget_tokens"`
	OutputBudgetTokens    int                      `json:"output_budget_tokens"`
	Distances             []int                    `json:"distances"`
	PairedBlocks          int                      `json:"paired_blocks"`
	Seed                  uint64                   `json:"seed"`
	Configs               []PrefixDistanceConfig   `json:"configs"`
	NoAutoConfigChanges   bool                     `json:"no_auto_config_changes"`
	UncachedRulePreserved bool                     `json:"uncached_rule_preserved"`
	Sequences             []PrefixDistanceSequence `json:"sequences"`
	PlanSHA256            string                   `json:"plan_sha256"`
}

// PrefixDistanceSample records one observed prompt evaluation at a given reuse distance.
type PrefixDistanceSample struct {
	SampleID             string  `json:"sample_id"`
	Split                string  `json:"split"`
	Block                int     `json:"block"`
	ConfigID             string  `json:"config_id"`
	Distance             int     `json:"distance"`
	IsControl            bool    `json:"is_control"`
	InputBudgetTokens    int     `json:"input_budget_tokens"`
	OutputBudgetTokens   int     `json:"output_budget_tokens"`
	InterveningTokens    int     `json:"intervening_tokens"`
	ReportedReusedTokens *int    `json:"reported_reused_tokens,omitempty"`
	TTFTMS               float64 `json:"ttft_ms"`
	ProbeDurationMS      float64 `json:"probe_duration_ms"`
	TaskValid            bool    `json:"task_valid"`
	CompletedValidWork   int     `json:"completed_valid_work"`
	MemoryPressure       string  `json:"memory_pressure,omitempty"`
	CacheState           string  `json:"cache_state,omitempty"`
}

// DenseSweepReference holds a denser probe sweep on identical hardware for comparing
// the four-distance screen's probe time, wrong confident choices, and abstentions.
type DenseSweepReference struct {
	HostID           string                 `json:"host_id"`
	Distances        []int                  `json:"distances"`
	Samples          []PrefixDistanceSample `json:"samples"`
	TotalProbeTimeMS float64                `json:"total_probe_time_ms,omitempty"`
}

// PrefixDistanceBundle is an offline observation bundle evaluated without network calls.
type PrefixDistanceBundle struct {
	Schema                       string                 `json:"schema"`
	HostID                       string                 `json:"host_id"`
	OptInSyntheticText           bool                   `json:"opt_in_synthetic_text"`
	PrefixTokens                 int                    `json:"prefix_tokens"`
	InputBudgetTokens            int                    `json:"input_budget_tokens"`
	OutputBudgetTokens           int                    `json:"output_budget_tokens"`
	NoAutoConfigChanges          bool                   `json:"no_auto_config_changes"`
	UncachedEvidenceDisqualified bool                   `json:"uncached_evidence_disqualified"`
	Configs                      []PrefixDistanceConfig `json:"configs"`
	Samples                      []PrefixDistanceSample `json:"samples"`
	DenseSweep                   *DenseSweepReference   `json:"dense_sweep,omitempty"`
}

// ConfigDistanceMetrics summarizes one candidate config at a single reuse distance.
type ConfigDistanceMetrics struct {
	ConfigID              string   `json:"config_id"`
	SampleCount           int      `json:"sample_count"`
	ValidCount            int      `json:"valid_count"`
	ValidRate             float64  `json:"valid_rate"`
	CompletedValidWork    int      `json:"completed_valid_work"`
	MedianTTFTMS          float64  `json:"median_ttft_ms"`
	InterveningTokens     int      `json:"intervening_tokens"`
	ReusedTokensState     string   `json:"reused_tokens_state"`
	MeanReusedTokens      *float64 `json:"mean_reused_tokens,omitempty"`
	MemoryPressureSummary string   `json:"memory_pressure_summary"`
}

// DistanceSliceReport compares both qualified configs at one reuse distance.
type DistanceSliceReport struct {
	Distance          int                     `json:"distance"`
	InterveningTokens int                     `json:"intervening_tokens"`
	Winner            string                  `json:"winner"`
	Reason            string                  `json:"reason"`
	Configs           []ConfigDistanceMetrics `json:"configs"`
}

// SplitDistanceSummary summarizes primary or held-out rankings and crossover reversal.
type SplitDistanceSummary struct {
	Split               string                `json:"split"`
	SampleCount         int                   `json:"sample_count"`
	ControlSampleCount  int                   `json:"control_sample_count"`
	AdjacentWinner      string                `json:"adjacent_winner"`
	LargeDistanceWinner string                `json:"large_distance_winner"`
	ReversalDetected    bool                  `json:"reversal_detected"`
	CrossoverDistance   *int                  `json:"crossover_distance,omitempty"`
	Distances           []DistanceSliceReport `json:"distances"`
}

// ScreenVsDenseComparison compares the four-distance screen against a dense reference sweep
// on identical hardware, counting wrong confident choices separately from abstentions.
type ScreenVsDenseComparison struct {
	ScreenDistances              []int   `json:"screen_distances"`
	DenseDistances               []int   `json:"dense_distances"`
	ScreenProbeTimeMS            float64 `json:"screen_probe_time_ms"`
	DenseProbeTimeMS             float64 `json:"dense_probe_time_ms"`
	ProbeTimeRatio               float64 `json:"probe_time_ratio"`
	MeetsOneTenthProbeTimeTarget bool    `json:"meets_one_tenth_probe_time_target"`
	MatchedConfident             int     `json:"matched_confident"`
	WrongConfidentChoices        int     `json:"wrong_confident_choices"`
	Abstentions                  int     `json:"abstentions"`
	DenseAbstentions             int     `json:"dense_abstentions"`
	ScreenOverallWinner          string  `json:"screen_overall_winner"`
	DenseOverallWinner           string  `json:"dense_overall_winner"`
}

// PrefixDistanceReport is the derived offline diagnostic report for Issue #264.
type PrefixDistanceReport struct {
	Schema                       string                   `json:"schema"`
	Status                       string                   `json:"status"`
	StopReason                   string                   `json:"stop_reason,omitempty"`
	HostID                       string                   `json:"host_id"`
	NoAutoConfigChanges          bool                     `json:"no_auto_config_changes"`
	RawUncachedEvidencePreserved bool                     `json:"raw_uncached_evidence_preserved"`
	WarmupDistinguishable        bool                     `json:"warmup_distinguishable"`
	HeldOutConsistent            bool                     `json:"held_out_consistent"`
	UnknownReusedCounterCount    int                      `json:"unknown_reused_counter_count"`
	UnknownMemoryPressureCount   int                      `json:"unknown_memory_pressure_count"`
	Primary                      SplitDistanceSummary     `json:"primary"`
	HeldOut                      *SplitDistanceSummary    `json:"held_out,omitempty"`
	ScreenVsDense                *ScreenVsDenseComparison `json:"screen_vs_dense,omitempty"`
	Note                         string                   `json:"note"`
}

// PlanPrefixDistance builds a deterministic paired-block schedule over primary and held-out splits.
func PlanPrefixDistance(spec PrefixDistancePlanSpec) (PrefixDistancePlan, error) {
	dists, err := validatePlanSpec(spec)
	if err != nil {
		return PrefixDistancePlan{}, err
	}
	configs := append([]PrefixDistanceConfig(nil), spec.Configs...)
	seqs := buildSplitSequences("primary", spec, dists, spec.Seed)
	held := buildSplitSequences("held_out", spec, dists, spec.Seed^0x9e3779b97f4a7c15)
	seqs = append(seqs, held...)

	plan := PrefixDistancePlan{
		Schema:                PrefixDistancePlanSchema,
		HostID:                strings.TrimSpace(spec.HostID),
		OptInSyntheticText:    true,
		PrefixTokens:          spec.PrefixTokens,
		InputBudgetTokens:     spec.InputBudgetTokens,
		OutputBudgetTokens:    spec.OutputBudgetTokens,
		Distances:             dists,
		PairedBlocks:          spec.PairedBlocks,
		Seed:                  spec.Seed,
		Configs:               configs,
		NoAutoConfigChanges:   true,
		UncachedRulePreserved: true,
		Sequences:             seqs,
	}
	raw, err := json.Marshal(plan)
	if err != nil {
		return PrefixDistancePlan{}, err
	}
	sum := sha256.Sum256(raw)
	plan.PlanSHA256 = hex.EncodeToString(sum[:])
	return plan, nil
}

func validatePlanSpec(spec PrefixDistancePlanSpec) ([]int, error) {
	if strings.TrimSpace(spec.HostID) == "" {
		return nil, errors.New("host_id is required to keep comparisons on the same host")
	}
	if !spec.OptInSyntheticText {
		return nil, errors.New("opt_in_synthetic_text must be true")
	}
	if spec.PrefixTokens <= 0 || spec.InputBudgetTokens <= 0 || spec.OutputBudgetTokens <= 0 {
		return nil, errors.New("prefix_tokens, input_budget_tokens, and output_budget_tokens must be positive")
	}
	if spec.PairedBlocks < 1 || spec.PairedBlocks > prefixDistanceMaxBlocks {
		return nil, fmt.Errorf("paired_blocks must be between 1 and %d", prefixDistanceMaxBlocks)
	}
	if err := validateQualifiedConfigPair(spec.Configs); err != nil {
		return nil, err
	}
	dists := spec.Distances
	if len(dists) == 0 {
		dists = DefaultPrefixDistances()
	}
	return validateDistances(dists)
}

func validateQualifiedConfigPair(configs []PrefixDistanceConfig) error {
	if len(configs) != 2 {
		return errors.New("exactly two already-qualified configurations are required")
	}
	seen := make(map[string]struct{}, 2)
	for _, cfg := range configs {
		id := strings.TrimSpace(cfg.ConfigID)
		if id == "" {
			return errors.New("config_id must be non-empty")
		}
		if _, dup := seen[id]; dup {
			return fmt.Errorf("duplicate config_id %q", id)
		}
		seen[id] = struct{}{}
		if !cfg.Qualified {
			return fmt.Errorf("config %q is not already qualified", id)
		}
		if !cfg.UncachedEvidencePreserved {
			return fmt.Errorf("config %q must preserve raw uncached prefill evidence", id)
		}
	}
	return nil
}

func validateDistances(dists []int) ([]int, error) {
	if len(dists) == 0 || len(dists) > prefixDistanceMaxDists {
		return nil, fmt.Errorf("distances must contain 1..%d entries", prefixDistanceMaxDists)
	}
	out := make([]int, len(dists))
	copy(out, dists)
	for i, d := range out {
		if d < 0 {
			return nil, fmt.Errorf("negative reuse distance %d is not allowed", d)
		}
		if i > 0 && d <= out[i-1] {
			return nil, errors.New("distances must be strictly ascending without duplicates")
		}
	}
	return out, nil
}

func buildSplitSequences(
	split string, spec PrefixDistancePlanSpec, dists []int, seed uint64,
) []PrefixDistanceSequence {
	type condition struct {
		distance  int
		isControl bool
	}
	conds := make([]condition, 0, len(dists)+1)
	for _, d := range dists {
		conds = append(conds, condition{distance: d})
	}
	conds = append(conds, condition{distance: -1, isControl: true})

	state := seed
	if state == 0 {
		state = 0x517cc1b727220a95
	}
	seqs := make([]PrefixDistanceSequence, 0, spec.PairedBlocks*len(conds)*2)
	for b := range spec.PairedBlocks {
		perm := append([]condition(nil), conds...)
		for i := len(perm) - 1; i > 0; i-- {
			state = splitMix64(state)
			j := int(state % uint64(i+1))
			perm[i], perm[j] = perm[j], perm[i]
		}
		order := 0
		for _, c := range perm {
			state = splitMix64(state)
			pair := []string{spec.Configs[0].ConfigID, spec.Configs[1].ConfigID}
			if state&1 == 1 {
				pair[0], pair[1] = pair[1], pair[0]
			}
			for _, cid := range pair {
				intervening := c.distance * spec.PrefixTokens
				label := fmt.Sprintf("d%d", c.distance)
				if c.isControl {
					intervening = spec.PrefixTokens
					label = "ctrl"
				}
				seqs = append(seqs, PrefixDistanceSequence{
					SequenceID:         fmt.Sprintf("%s-b%d-%02d-%s-%s", split, b, order, label, cid),
					Split:              split,
					Block:              b,
					OrderInBlock:       order,
					ConfigID:           cid,
					Distance:           c.distance,
					IsControl:          c.isControl,
					InterveningTokens:  intervening,
					InputBudgetTokens:  spec.InputBudgetTokens,
					OutputBudgetTokens: spec.OutputBudgetTokens,
				})
				order++
			}
		}
	}
	return seqs
}

func splitMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

// LoadPrefixDistanceBundle parses and validates the top-level JSON schema of an offline bundle.
func LoadPrefixDistanceBundle(raw []byte) (PrefixDistanceBundle, error) {
	var bundle PrefixDistanceBundle
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&bundle); err != nil {
		return PrefixDistanceBundle{}, fmt.Errorf("decode prefix distance bundle: %w", err)
	}
	if bundle.Schema != PrefixDistanceBundleSchema {
		return PrefixDistanceBundle{}, fmt.Errorf("unsupported schema %q (want %q)", bundle.Schema, PrefixDistanceBundleSchema)
	}
	return bundle, nil
}

// EvaluatePrefixDistance evaluates an offline prefix-reuse distance observation bundle,
// checking warmup separability, crossover reversals, held-out consistency, and optional
// four-distance screen vs dense-sweep efficiency.
func EvaluatePrefixDistance(bundle PrefixDistanceBundle) (PrefixDistanceReport, error) {
	if err := validatePrefixDistanceBundle(bundle); err != nil {
		return PrefixDistanceReport{}, err
	}
	primarySamples, heldOutSamples, unknownReused, unknownPressure, err := partitionSamples(bundle)
	if err != nil {
		return PrefixDistanceReport{}, err
	}
	cfgIDs := []string{bundle.Configs[0].ConfigID, bundle.Configs[1].ConfigID}
	primarySummary := summarizeSplit("primary", cfgIDs, primarySamples)

	var heldOutSummary *SplitDistanceSummary
	if len(heldOutSamples) > 0 {
		h := summarizeSplit("held_out", cfgIDs, heldOutSamples)
		heldOutSummary = &h
	}
	warmupOK := warmupDistinguishable(primarySamples)
	heldConsistent := heldOutSummary != nil && splitsConsistent(primarySummary, *heldOutSummary)

	status, stopReason := classifyPrefixDistanceStatus(warmupOK, heldOutSummary, heldConsistent)
	report := PrefixDistanceReport{
		Schema:                       PrefixDistanceReportSchema,
		Status:                       status,
		StopReason:                   stopReason,
		HostID:                       strings.TrimSpace(bundle.HostID),
		NoAutoConfigChanges:          true,
		RawUncachedEvidencePreserved: true,
		WarmupDistinguishable:        warmupOK,
		HeldOutConsistent:            heldConsistent,
		UnknownReusedCounterCount:    unknownReused,
		UnknownMemoryPressureCount:   unknownPressure,
		Primary:                      primarySummary,
		HeldOut:                      heldOutSummary,
		Note:                         "Separate workload observation only; cached samples remain disqualified from raw uncached prefill evidence and no configuration is mutated.",
	}
	if bundle.DenseSweep != nil {
		cmp, err := compareScreenVsDense(bundle, cfgIDs, primarySamples, status, primarySummary)
		if err != nil {
			return PrefixDistanceReport{}, err
		}
		report.ScreenVsDense = &cmp
	}
	return report, nil
}

func validatePrefixDistanceBundle(bundle PrefixDistanceBundle) error {
	if bundle.Schema != PrefixDistanceBundleSchema {
		return fmt.Errorf("unsupported schema %q", bundle.Schema)
	}
	if strings.TrimSpace(bundle.HostID) == "" {
		return errors.New("host_id is required")
	}
	if !bundle.OptInSyntheticText {
		return errors.New("opt_in_synthetic_text must be true")
	}
	if !bundle.NoAutoConfigChanges {
		return errors.New("no_auto_config_changes must be true")
	}
	if !bundle.UncachedEvidenceDisqualified {
		return errors.New("uncached_evidence_disqualified must be true to preserve roadmap uncached prefill rule")
	}
	if bundle.PrefixTokens <= 0 || bundle.InputBudgetTokens <= 0 || bundle.OutputBudgetTokens <= 0 {
		return errors.New("fixed prefix, input, and output budgets must be positive")
	}
	if err := validateQualifiedConfigPair(bundle.Configs); err != nil {
		return err
	}
	if len(bundle.Samples) == 0 {
		return errors.New("at least one sample is required")
	}
	return nil
}

func partitionSamples(
	bundle PrefixDistanceBundle,
) ([]PrefixDistanceSample, []PrefixDistanceSample, int, int, error) {
	cfgSet := map[string]struct{}{
		bundle.Configs[0].ConfigID: {},
		bundle.Configs[1].ConfigID: {},
	}
	seenIDs := make(map[string]struct{}, len(bundle.Samples))
	var primary, held []PrefixDistanceSample
	unknownReused := 0
	unknownPressure := 0

	for _, s := range bundle.Samples {
		if err := validateOneSample(s, bundle, cfgSet, seenIDs); err != nil {
			return nil, nil, 0, 0, err
		}
		if s.ReportedReusedTokens == nil {
			unknownReused++
		}
		if strings.TrimSpace(s.MemoryPressure) == "" {
			unknownPressure++
		}
		if s.Split == "held_out" {
			held = append(held, s)
		} else {
			primary = append(primary, s)
		}
	}
	if len(primary) == 0 {
		return nil, nil, 0, 0, errors.New("primary split must contain at least one sample")
	}
	return primary, held, unknownReused, unknownPressure, nil
}

func validateOneSample(
	s PrefixDistanceSample, bundle PrefixDistanceBundle,
	cfgSet, seenIDs map[string]struct{},
) error {
	id := strings.TrimSpace(s.SampleID)
	if id == "" {
		return errors.New("sample_id must be non-empty")
	}
	if _, dup := seenIDs[id]; dup {
		return fmt.Errorf("duplicate sample_id %q", id)
	}
	seenIDs[id] = struct{}{}
	if s.Split != "primary" && s.Split != "held_out" {
		return fmt.Errorf("sample %q has unsupported split %q", id, s.Split)
	}
	if _, ok := cfgSet[s.ConfigID]; !ok {
		return fmt.Errorf("sample %q references unknown config_id %q", id, s.ConfigID)
	}
	if s.InputBudgetTokens != bundle.InputBudgetTokens || s.OutputBudgetTokens != bundle.OutputBudgetTokens {
		return fmt.Errorf("sample %q violates fixed input/output token budget", id)
	}
	if !s.IsControl && s.Distance < 0 {
		return fmt.Errorf("sample %q has negative non-control distance %d", id, s.Distance)
	}
	if s.TTFTMS <= 0 || math.IsNaN(s.TTFTMS) || math.IsInf(s.TTFTMS, 0) {
		return fmt.Errorf("sample %q has invalid ttft_ms", id)
	}
	if s.ProbeDurationMS < 0 || math.IsNaN(s.ProbeDurationMS) || math.IsInf(s.ProbeDurationMS, 0) {
		return fmt.Errorf("sample %q has invalid probe_duration_ms", id)
	}
	if s.CompletedValidWork < 0 {
		return fmt.Errorf("sample %q has negative completed_valid_work", id)
	}
	if s.ReportedReusedTokens != nil && *s.ReportedReusedTokens < 0 {
		return fmt.Errorf("sample %q has negative reported_reused_tokens", id)
	}
	return nil
}

func summarizeSplit(split string, cfgIDs []string, samples []PrefixDistanceSample) SplitDistanceSummary {
	distSet := make(map[int]struct{})
	controlCount := 0
	for _, s := range samples {
		if s.IsControl {
			controlCount++
			continue
		}
		distSet[s.Distance] = struct{}{}
	}
	dists := make([]int, 0, len(distSet))
	for d := range distSet {
		dists = append(dists, d)
	}
	sort.Ints(dists)

	slicesOut := make([]DistanceSliceReport, 0, len(dists))
	for _, d := range dists {
		slicesOut = append(slicesOut, summarizeDistance(d, cfgIDs, samples))
	}
	adjWinner, largeWinner, reversed, cross := detectCrossover(slicesOut)
	return SplitDistanceSummary{
		Split:               split,
		SampleCount:         len(samples),
		ControlSampleCount:  controlCount,
		AdjacentWinner:      adjWinner,
		LargeDistanceWinner: largeWinner,
		ReversalDetected:    reversed,
		CrossoverDistance:   cross,
		Distances:           slicesOut,
	}
}

func summarizeDistance(dist int, cfgIDs []string, samples []PrefixDistanceSample) DistanceSliceReport {
	metrics := make([]ConfigDistanceMetrics, 0, len(cfgIDs))
	intervening := 0
	for _, cid := range cfgIDs {
		var group []PrefixDistanceSample
		for _, s := range samples {
			if !s.IsControl && s.Distance == dist && s.ConfigID == cid {
				group = append(group, s)
			}
		}
		m := computeConfigMetrics(cid, group)
		if m.InterveningTokens > intervening {
			intervening = m.InterveningTokens
		}
		metrics = append(metrics, m)
	}
	winner, reason := pickDistanceWinner(metrics)
	return DistanceSliceReport{
		Distance:          dist,
		InterveningTokens: intervening,
		Winner:            winner,
		Reason:            reason,
		Configs:           metrics,
	}
}

func computeConfigMetrics(cfgID string, samples []PrefixDistanceSample) ConfigDistanceMetrics {
	m := ConfigDistanceMetrics{
		ConfigID:              cfgID,
		SampleCount:           len(samples),
		ReusedTokensState:     PrefixDistanceCounterUnknown,
		MemoryPressureSummary: PrefixDistanceCounterUnknown,
	}
	if len(samples) == 0 {
		return m
	}
	ttfts := make([]float64, 0, len(samples))
	reusedKnown := 0
	reusedSum := 0.0
	pressures := make([]string, 0, len(samples))
	for _, s := range samples {
		ttfts = append(ttfts, s.TTFTMS)
		if s.InterveningTokens > m.InterveningTokens {
			m.InterveningTokens = s.InterveningTokens
		}
		if s.TaskValid {
			m.ValidCount++
			m.CompletedValidWork += s.CompletedValidWork
		}
		if s.ReportedReusedTokens != nil {
			reusedKnown++
			reusedSum += float64(*s.ReportedReusedTokens)
		}
		p := strings.TrimSpace(s.MemoryPressure)
		if p != "" {
			pressures = append(pressures, p)
		}
	}
	m.ValidRate = float64(m.ValidCount) / float64(m.SampleCount)
	m.MedianTTFTMS = medianFloat64(ttfts)
	if reusedKnown == len(samples) {
		mean := reusedSum / float64(reusedKnown)
		m.MeanReusedTokens = &mean
		m.ReusedTokensState = "observed"
	} else if reusedKnown > 0 {
		mean := reusedSum / float64(reusedKnown)
		m.MeanReusedTokens = &mean
		m.ReusedTokensState = "partial_unknown"
	}
	m.MemoryPressureSummary = summarizePressure(pressures, len(samples))
	return m
}

func summarizePressure(observed []string, total int) string {
	if len(observed) == 0 {
		return PrefixDistanceCounterUnknown
	}
	rank := map[string]int{"none": 1, "low": 2, "moderate": 3, "high": 4, "critical": 5}
	worst := observed[0]
	for _, p := range observed[1:] {
		if rank[p] > rank[worst] {
			worst = p
		}
	}
	if len(observed) < total {
		return worst + "+unknown"
	}
	return worst
}

func pickDistanceWinner(metrics []ConfigDistanceMetrics) (string, string) {
	if len(metrics) != 2 || metrics[0].SampleCount == 0 || metrics[1].SampleCount == 0 {
		return "abstain", "missing paired samples at this distance"
	}
	a, b := metrics[0], metrics[1]
	if a.ValidCount == 0 && b.ValidCount == 0 {
		return "abstain", "neither configuration produced task-valid answers"
	}
	if a.ValidRate > b.ValidRate {
		return a.ConfigID, "higher task validity"
	}
	if b.ValidRate > a.ValidRate {
		return b.ConfigID, "higher task validity"
	}
	maxTTFT := math.Max(a.MedianTTFTMS, b.MedianTTFTMS)
	if maxTTFT <= 0 || math.Abs(a.MedianTTFTMS-b.MedianTTFTMS)/maxTTFT <= prefixDistanceTieTol {
		return "abstain", "median TTFT within tie tolerance"
	}
	if a.MedianTTFTMS < b.MedianTTFTMS {
		return a.ConfigID, "lower median TTFT at matched task validity"
	}
	return b.ConfigID, "lower median TTFT at matched task validity"
}

func detectCrossover(slicesOut []DistanceSliceReport) (string, string, bool, *int) {
	if len(slicesOut) == 0 {
		return "abstain", "abstain", false, nil
	}
	adjWinner := "abstain"
	for _, s := range slicesOut {
		if s.Distance == 0 {
			adjWinner = s.Winner
			break
		}
	}
	largeWinner := slicesOut[len(slicesOut)-1].Winner
	if adjWinner == "abstain" {
		return adjWinner, largeWinner, false, nil
	}
	for _, s := range slicesOut {
		if s.Distance > 0 && s.Winner != "abstain" && s.Winner != adjWinner {
			d := s.Distance
			return adjWinner, largeWinner, true, &d
		}
	}
	return adjWinner, largeWinner, false, nil
}

func warmupDistinguishable(samples []PrefixDistanceSample) bool {
	var adjTTFT, ctrlTTFT []float64
	adjReusedPos := false
	ctrlReusedZero := false
	hasCtrl := false
	for _, s := range samples {
		if s.IsControl {
			hasCtrl = true
			ctrlTTFT = append(ctrlTTFT, s.TTFTMS)
			if s.ReportedReusedTokens != nil && *s.ReportedReusedTokens == 0 {
				ctrlReusedZero = true
			}
			continue
		}
		if s.Distance == 0 {
			adjTTFT = append(adjTTFT, s.TTFTMS)
			if s.ReportedReusedTokens != nil && *s.ReportedReusedTokens > 0 {
				adjReusedPos = true
			}
		}
	}
	if !hasCtrl || len(adjTTFT) == 0 {
		return false
	}
	if adjReusedPos && ctrlReusedZero {
		return true
	}
	medAdj := medianFloat64(adjTTFT)
	medCtrl := medianFloat64(ctrlTTFT)
	if medCtrl <= 0 {
		return false
	}
	return (medCtrl-medAdj)/medCtrl >= prefixDistanceWarmupMin
}

func splitsConsistent(primary, held SplitDistanceSummary) bool {
	byDist := make(map[int]string, len(held.Distances))
	for _, h := range held.Distances {
		byDist[h.Distance] = h.Winner
	}
	compared := 0
	for _, p := range primary.Distances {
		hw, ok := byDist[p.Distance]
		if !ok {
			continue
		}
		compared++
		if p.Winner != "abstain" && hw != "abstain" && p.Winner != hw {
			return false
		}
		if (p.Winner == "abstain") != (hw == "abstain") {
			return false
		}
	}
	return compared > 0
}

func classifyPrefixDistanceStatus(
	warmupOK bool, heldOut *SplitDistanceSummary, heldConsistent bool,
) (string, string) {
	if !warmupOK {
		return "stopped_warmup_indistinguishable",
			"cache state at distance 0 could not be distinguished from matched unique-prefix control / warmup"
	}
	if heldOut == nil {
		return "unresolved_missing_heldout",
			"held-out repeat sequence is required before trusting a reuse-distance ranking"
	}
	if !heldConsistent {
		return "stopped_unstable_ranking",
			"primary and held-out sequences disagreed on the configuration ranking"
	}
	return "observed", ""
}

func compareScreenVsDense(
	bundle PrefixDistanceBundle, cfgIDs []string, primarySamples []PrefixDistanceSample,
	screenStatus string, primarySummary SplitDistanceSummary,
) (ScreenVsDenseComparison, error) {
	dense := bundle.DenseSweep
	if strings.TrimSpace(dense.HostID) != strings.TrimSpace(bundle.HostID) {
		return ScreenVsDenseComparison{}, errors.New("dense_sweep host_id must match bundle host_id (identical hardware)")
	}
	if len(dense.Samples) == 0 {
		return ScreenVsDenseComparison{}, errors.New("dense_sweep requires at least one sample")
	}
	denseDists, err := validateDistances(dense.Distances)
	if err != nil {
		return ScreenVsDenseComparison{}, fmt.Errorf("dense_sweep distances: %w", err)
	}
	screenTime := totalProbeTimeMS(bundle.Samples)
	denseTime := dense.TotalProbeTimeMS
	if denseTime <= 0 {
		denseTime = totalProbeTimeMS(dense.Samples)
	}
	if denseTime <= 0 {
		return ScreenVsDenseComparison{}, errors.New("dense_sweep must report positive probe duration")
	}
	denseSummary := summarizeSplit("dense", cfgIDs, dense.Samples)
	screenDists := make([]int, 0, len(primarySummary.Distances))
	for _, d := range primarySummary.Distances {
		screenDists = append(screenDists, d.Distance)
	}
	cmp := ScreenVsDenseComparison{
		ScreenDistances:              screenDists,
		DenseDistances:               denseDists,
		ScreenProbeTimeMS:            screenTime,
		DenseProbeTimeMS:             denseTime,
		ProbeTimeRatio:               screenTime / denseTime,
		MeetsOneTenthProbeTimeTarget: screenTime/denseTime <= 0.10,
		ScreenOverallWinner:          primarySummary.LargeDistanceWinner,
		DenseOverallWinner:           denseSummary.LargeDistanceWinner,
	}
	if screenStatus != "observed" {
		cmp.ScreenOverallWinner = "abstain"
	}
	tallyScreenDecisions(&cmp, screenStatus, primarySummary, denseSummary)
	_ = primarySamples
	return cmp, nil
}

func tallyScreenDecisions(
	cmp *ScreenVsDenseComparison, screenStatus string,
	screenSummary, denseSummary SplitDistanceSummary,
) {
	denseByDist := make(map[int]string, len(denseSummary.Distances))
	for _, ds := range denseSummary.Distances {
		denseByDist[ds.Distance] = ds.Winner
	}
	for _, ss := range screenSummary.Distances {
		dw, ok := denseByDist[ss.Distance]
		if !ok {
			continue
		}
		sw := ss.Winner
		if screenStatus != "observed" {
			sw = "abstain"
		}
		switch {
		case dw == "abstain":
			cmp.DenseAbstentions++
			if sw == "abstain" {
				cmp.Abstentions++
			}
		case sw == "abstain":
			cmp.Abstentions++
		case sw == dw:
			cmp.MatchedConfident++
		default:
			cmp.WrongConfidentChoices++
		}
	}
}

func totalProbeTimeMS(samples []PrefixDistanceSample) float64 {
	total := 0.0
	for _, s := range samples {
		if s.ProbeDurationMS > 0 {
			total += s.ProbeDurationMS
		} else if s.TTFTMS > 0 {
			total += s.TTFTMS
		}
	}
	return total
}

func medianFloat64(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	cp := slices.Clone(vals)
	sort.Float64s(cp)
	mid := len(cp) / 2
	if len(cp)%2 == 1 {
		return cp[mid]
	}
	return (cp[mid-1] + cp[mid]) / 2.0
}
