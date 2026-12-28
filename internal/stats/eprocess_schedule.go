package stats

import (
	cryptorand "crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	mathrand "math/rand/v2"
	"slices"

	"github.com/blisspixel/fitr/internal/strictjson"
)

const (
	instanceSeedDomain        = "fitr.sequential.instance.v1\x00"
	maxTotalScheduleEntries   = 50000
	expectedSelectorSeedBytes = 32
)

// SequentialScheduleInput specifies a pre-committed sequential schedule.
type SequentialScheduleInput struct {
	MaxRounds     int
	ProfileDigest string
	PolicyDigest  string
	Needs         []NeedDesign
	SeedSource    SeedSource
	SelectorSeed  [32]byte
}

// ScheduledEntry seals one within-family uniform task draw and instance seed.
type ScheduledEntry struct {
	ScheduleIndex int    `json:"schedule_index"`
	Round         int    `json:"round"`
	Need          string `json:"need"`
	Family        string `json:"family"`
	TaskID        string `json:"task_id"`
	InstanceSeed  string `json:"instance_seed"`
	SpecWeight    int    `json:"spec_weight"`
	TotalSpecs    int    `json:"total_specs"`
	SelectionProb string `json:"selection_prob"`
}

// ScheduledRound groups one complete round across all declared need/family slots.
type ScheduledRound struct {
	Round   int              `json:"round"`
	Entries []ScheduledEntry `json:"entries"`
}

// SequentialSchedule is the pre-inference commitment for bounded sequential runs.
type SequentialSchedule struct {
	Schema           string            `json:"schema"`
	MaxRounds        int               `json:"max_rounds"`
	ProfileDigest    string            `json:"profile_digest"`
	PolicyDigest     string            `json:"policy_digest"`
	SeedSource       SeedSource        `json:"seed_source"`
	SelectorSeedHex  string            `json:"selector_seed_hex"`
	Needs            []NeedDesign      `json:"needs"`
	FamilyGuards     []FamilyGuardSpec `json:"family_guards,omitempty"`
	Rounds           []ScheduledRound  `json:"rounds"`
	CommitmentSHA256 string            `json:"commitment_sha256"`
}

// SequentialObservation records the observed outcome of one scheduled slot.
type SequentialObservation struct {
	ScheduleIndex int          `json:"schedule_index"`
	Round         int          `json:"round"`
	Need          string       `json:"need"`
	Family        string       `json:"family"`
	TaskID        string       `json:"task_id"`
	InstanceSeed  string       `json:"instance_seed"`
	Outcome       TrialOutcome `json:"outcome"`
}

// NeedCompletion summarizes sequential outcomes and stopping state for one need.
type NeedCompletion struct {
	Need               string              `json:"need"`
	Scope              SequentialScope     `json:"scope"`
	Decision           SequentialDecision  `json:"decision"`
	StopReason         string              `json:"stop_reason"`
	FirstCrossingRound int                 `json:"first_crossing_round"`
	RoundsExecuted     int                 `json:"rounds_executed"`
	OutcomeCounts      OutcomeCounts       `json:"outcome_counts"`
	FinalEPlus         string              `json:"final_e_plus"`
	FinalEMinus        string              `json:"final_e_minus"`
	FlaggedFamilies    []string            `json:"flagged_families,omitempty"`
	FamilyGuards       []FamilyGuardResult `json:"family_guards,omitempty"`
}

// SequentialCompletion preserves raw observations and recomputable need summaries.
type SequentialCompletion struct {
	Schema                   string                  `json:"schema"`
	ScheduleCommitmentSHA256 string                  `json:"schedule_commitment_sha256"`
	Needs                    []NeedCompletion        `json:"needs"`
	Observations             []SequentialObservation `json:"observations"`
}

// SealSequentialSchedule generates and cryptographically commits the maximum
// sequential schedule before any inference occurs.
func SealSequentialSchedule(in SequentialScheduleInput) (SequentialSchedule, error) {
	seedSource, seed, err := normalizeSeedInput(in.SeedSource, in.SelectorSeed)
	if err != nil {
		return SequentialSchedule{}, err
	}
	if err := validateScheduleMetadata(in.MaxRounds, in.ProfileDigest, in.PolicyDigest, in.Needs); err != nil {
		return SequentialSchedule{}, err
	}
	needs := cloneNeedDesigns(in.Needs)
	familyGuards, err := BuildFamilyGuardSpecs(needs)
	if err != nil {
		return SequentialSchedule{}, err
	}
	rounds, err := buildScheduledRounds(in.MaxRounds, needs, seed)
	if err != nil {
		return SequentialSchedule{}, err
	}
	sched := SequentialSchedule{
		Schema:          SequentialScheduleSchema,
		MaxRounds:       in.MaxRounds,
		ProfileDigest:   in.ProfileDigest,
		PolicyDigest:    in.PolicyDigest,
		SeedSource:      seedSource,
		SelectorSeedHex: hex.EncodeToString(seed[:]),
		Needs:           needs,
		FamilyGuards:    familyGuards,
		Rounds:          rounds,
	}
	commitment, err := computeScheduleCommitment(sched)
	if err != nil {
		return SequentialSchedule{}, err
	}
	sched.CommitmentSHA256 = commitment
	return sched, nil
}

// Validate verifies the commitment digest, PRNG schedule reconstruction, weights,
// probabilities, and metadata of an untrusted SequentialSchedule.
func (s SequentialSchedule) Validate() error {
	if s.Schema != SequentialScheduleSchema {
		return fmt.Errorf("unexpected schedule schema %q", s.Schema)
	}
	if s.SeedSource != SeedSourceCSPRNG {
		return fmt.Errorf("selector seed source %q is ineligible for sequential claims", s.SeedSource)
	}
	seed, err := decodeSelectorSeed(s.SelectorSeedHex)
	if err != nil {
		return err
	}
	if err := validateScheduleMetadata(s.MaxRounds, s.ProfileDigest, s.PolicyDigest, s.Needs); err != nil {
		return err
	}
	if err := verifyFamilyGuardSpecs(s.Needs, s.FamilyGuards); err != nil {
		return err
	}
	if err := verifyScheduledRounds(s.MaxRounds, s.Needs, s.Rounds, seed); err != nil {
		return err
	}
	commitment, err := computeScheduleCommitment(s)
	if err != nil {
		return err
	}
	if s.CommitmentSHA256 != commitment {
		return errors.New("schedule commitment SHA-256 mismatch")
	}
	return nil
}

func normalizeSeedInput(src SeedSource, seed [32]byte) (SeedSource, [32]byte, error) {
	if src == SeedSourceUser {
		return "", [32]byte{}, errors.New("user-picked deterministic seed schedule is ineligible for anytime-valid claims")
	}
	if src == "" {
		if seed != ([32]byte{}) {
			return "", [32]byte{}, errors.New("explicit selector_seed requires seed_source csprng")
		}
		src = SeedSourceCSPRNG
	}
	if src != SeedSourceCSPRNG {
		return "", [32]byte{}, fmt.Errorf("unsupported selector seed source %q", src)
	}
	if seed == ([32]byte{}) {
		if _, err := cryptorand.Read(seed[:]); err != nil {
			return "", [32]byte{}, fmt.Errorf("read CSPRNG selector seed: %w", err)
		}
	}
	return src, seed, nil
}

func validateScheduleMetadata(maxRounds int, profileDigest, policyDigest string, needs []NeedDesign) error {
	if maxRounds < 1 || maxRounds > MaxSequentialRounds {
		return fmt.Errorf("max_rounds %d out of range [1, %d]", maxRounds, MaxSequentialRounds)
	}
	if !isCanonicalToken(profileDigest) || !isCanonicalToken(policyDigest) {
		return errors.New("schedule requires non-empty canonical profile and policy digests")
	}
	if len(needs) == 0 {
		return errors.New("schedule requires at least one need")
	}
	seenNeeds := make(map[string]struct{}, len(needs))
	totalSlots := 0
	for _, need := range needs {
		if err := need.Validate(); err != nil {
			return err
		}
		if _, dup := seenNeeds[need.Need]; dup {
			return fmt.Errorf("duplicate need %q in schedule", need.Need)
		}
		seenNeeds[need.Need] = struct{}{}
		totalSlots += len(need.Families)
	}
	if maxRounds > maxTotalScheduleEntries/totalSlots {
		return fmt.Errorf("schedule entry count %d exceeds limit %d", maxRounds*totalSlots, maxTotalScheduleEntries)
	}
	return nil
}

func cloneNeedDesigns(needs []NeedDesign) []NeedDesign {
	out := make([]NeedDesign, len(needs))
	for i, n := range needs {
		families := make([]FamilyDesign, len(n.Families))
		for j, f := range n.Families {
			families[j] = FamilyDesign{Family: f.Family, TaskIDs: slices.Clone(f.TaskIDs)}
		}
		out[i] = NeedDesign{
			Need:             n.Need,
			Gate:             n.Gate,
			FamilyGuardFloor: n.FamilyGuardFloor,
			Families:         families,
		}
	}
	return out
}

func buildScheduledRounds(maxRounds int, needs []NeedDesign, seed [32]byte) ([]ScheduledRound, error) {
	rng := mathrand.New(mathrand.NewChaCha8(seed))
	rounds := make([]ScheduledRound, maxRounds)
	nextIndex := 0
	for round := 1; round <= maxRounds; round++ {
		entries := make([]ScheduledEntry, 0)
		for _, need := range needs {
			totalSpecs := need.TotalSpecs()
			for _, fam := range need.Families {
				choice := fam.TaskIDs[rng.IntN(len(fam.TaskIDs))]
				entries = append(entries, ScheduledEntry{
					ScheduleIndex: nextIndex,
					Round:         round,
					Need:          need.Need,
					Family:        fam.Family,
					TaskID:        choice,
					InstanceSeed:  deriveInstanceSeed(seed, need.Need, fam.Family, round, choice),
					SpecWeight:    len(fam.TaskIDs),
					TotalSpecs:    totalSpecs,
					SelectionProb: big.NewRat(1, int64(len(fam.TaskIDs))).RatString(),
				})
				nextIndex++
			}
		}
		rounds[round-1] = ScheduledRound{Round: round, Entries: entries}
	}
	return rounds, nil
}

func verifyScheduledRounds(maxRounds int, needs []NeedDesign, rounds []ScheduledRound, seed [32]byte) error {
	expected, err := buildScheduledRounds(maxRounds, needs, seed)
	if err != nil {
		return err
	}
	if len(rounds) != len(expected) {
		return fmt.Errorf("schedule has %d rounds, want %d", len(rounds), len(expected))
	}
	for i := range expected {
		if rounds[i].Round != expected[i].Round {
			return fmt.Errorf("round slot %d has round %d, want %d", i, rounds[i].Round, expected[i].Round)
		}
		if !slices.Equal(rounds[i].Entries, expected[i].Entries) {
			return fmt.Errorf("round %d entries do not match sealed schedule design", expected[i].Round)
		}
	}
	return nil
}

func deriveInstanceSeed(seed [32]byte, need, family string, round int, taskID string) string {
	h := sha256.New()
	h.Write([]byte(instanceSeedDomain))
	h.Write(seed[:])
	writeLengthPrefixedString(h, need)
	writeLengthPrefixedString(h, family)
	var roundBuf [8]byte
	binary.BigEndian.PutUint64(roundBuf[:], uint64(round))
	h.Write(roundBuf[:])
	writeLengthPrefixedString(h, taskID)
	return hex.EncodeToString(h.Sum(nil))
}

func writeLengthPrefixedString(h interface{ Write([]byte) (int, error) }, s string) {
	var lenBuf [8]byte
	binary.BigEndian.PutUint64(lenBuf[:], uint64(len(s)))
	_, _ = h.Write(lenBuf[:])
	_, _ = h.Write([]byte(s))
}

func decodeSelectorSeed(hexSeed string) ([32]byte, error) {
	var seed [32]byte
	raw, err := hex.DecodeString(hexSeed)
	if err != nil || len(raw) != expectedSelectorSeedBytes || !isCanonicalToken(hexSeed) {
		return seed, errors.New("invalid selector_seed_hex")
	}
	copy(seed[:], raw)
	return seed, nil
}

func computeScheduleCommitment(sched SequentialSchedule) (string, error) {
	sched.CommitmentSHA256 = ""
	raw, err := json.Marshal(sched)
	if err != nil {
		return "", fmt.Errorf("marshal schedule commitment: %w", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

type filtrationNeedState struct {
	design         NeedDesign
	process        *SequentialNeedProcess
	counts         OutcomeCounts
	completedRound int
	pendingRound   int
	roundEntries   [][]ScheduledEntry
}

// FiltrationController enforces Section 6 filtration hygiene so future round
// assignments stay hidden until the prior round's decision completes.
type FiltrationController struct {
	schedule     SequentialSchedule
	needOrder    []string
	needs        map[string]*filtrationNeedState
	observations []SequentialObservation
	completed    bool
}

// NewFiltrationController constructs an online stopping controller from a valid
// sealed schedule.
func NewFiltrationController(schedule SequentialSchedule) (*FiltrationController, error) {
	if err := schedule.Validate(); err != nil {
		return nil, err
	}
	ctrl := &FiltrationController{
		schedule:     schedule,
		needOrder:    make([]string, 0, len(schedule.Needs)),
		needs:        make(map[string]*filtrationNeedState, len(schedule.Needs)),
		observations: make([]SequentialObservation, 0),
	}
	for _, need := range schedule.Needs {
		state, err := newFiltrationNeedState(need, schedule.MaxRounds)
		if err != nil {
			return nil, err
		}
		ctrl.needOrder = append(ctrl.needOrder, need.Need)
		ctrl.needs[need.Need] = state
	}
	for rIdx, round := range schedule.Rounds {
		for _, entry := range round.Entries {
			state := ctrl.needs[entry.Need]
			state.roundEntries[rIdx] = append(state.roundEntries[rIdx], entry)
		}
	}
	return ctrl, nil
}

func newFiltrationNeedState(need NeedDesign, maxRounds int) (*filtrationNeedState, error) {
	proc, err := NewSequentialNeedProcess(need)
	if err != nil {
		return nil, err
	}
	return &filtrationNeedState{
		design:       need,
		process:      proc,
		roundEntries: make([][]ScheduledEntry, maxRounds),
	}, nil
}

// NextRound reveals only the next unexecuted round for need. It returns an error
// if a previously revealed round has not been recorded yet, enforcing filtration
// separation against look-ahead bias.
func (c *FiltrationController) NextRound(need string) ([]ScheduledEntry, int, bool, error) {
	if c.completed {
		return nil, 0, false, errors.New("sequential controller already completed")
	}
	state, ok := c.needs[need]
	if !ok {
		return nil, 0, false, fmt.Errorf("unknown sequential need %q", need)
	}
	if state.process.Stopped() || state.completedRound >= c.schedule.MaxRounds {
		return nil, 0, false, nil
	}
	if state.pendingRound != 0 {
		return nil, 0, false, fmt.Errorf("need %q round %d was revealed but not yet recorded", need, state.pendingRound)
	}
	next := state.completedRound + 1
	state.pendingRound = next
	return slices.Clone(state.roundEntries[next-1]), next, true, nil
}

// RecordRound verifies and consumes one complete family round for need, updating
// the exact-rational betting process and returning its post-round snapshot.
func (c *FiltrationController) RecordRound(need string, round int, observations []SequentialObservation) (EProcessSnapshot, error) {
	if c.completed {
		return EProcessSnapshot{}, errors.New("sequential controller already completed")
	}
	state, ok := c.needs[need]
	if !ok {
		return EProcessSnapshot{}, fmt.Errorf("unknown sequential need %q", need)
	}
	if state.process.Stopped() || state.pendingRound == 0 || round != state.pendingRound {
		return EProcessSnapshot{}, fmt.Errorf("need %q cannot record round %d while pending round is %d", need, round, state.pendingRound)
	}
	expected := state.roundEntries[round-1]
	outcomes, err := matchRoundObservations(expected, observations)
	if err != nil {
		return EProcessSnapshot{}, err
	}
	snap, err := applyNeedRound(state, outcomes)
	if err != nil {
		return EProcessSnapshot{}, err
	}
	state.pendingRound = 0
	state.completedRound = round
	addOutcomeCounts(&state.counts, outcomes)
	c.observations = append(c.observations, observations...)
	return snap, nil
}

// Complete finalizes any unstopped active needs and emits an authoritative
// SequentialCompletion ready for signing and offline replay.
func (c *FiltrationController) Complete() (SequentialCompletion, error) {
	if c.completed {
		return SequentialCompletion{}, errors.New("sequential controller already completed")
	}
	summaries := make([]NeedCompletion, 0, len(c.needOrder))
	for _, name := range c.needOrder {
		state := c.needs[name]
		if state.pendingRound != 0 {
			return SequentialCompletion{}, fmt.Errorf("need %q has unrecorded pending round %d", name, state.pendingRound)
		}
		if !state.process.Stopped() {
			reason := "max_rounds_reached"
			if state.completedRound < c.schedule.MaxRounds {
				reason = "terminated_before_cap"
			}
			if _, err := state.process.FinalizeAtCap(reason); err != nil {
				return SequentialCompletion{}, err
			}
		}
		summaries = append(summaries, buildNeedCompletion(state))
	}
	c.completed = true
	return SequentialCompletion{
		Schema:                   SequentialCompletionSchema,
		ScheduleCommitmentSHA256: c.schedule.CommitmentSHA256,
		Needs:                    summaries,
		Observations:             slices.Clone(c.observations),
	}, nil
}

func matchRoundObservations(expected []ScheduledEntry, observations []SequentialObservation) (map[string]TrialOutcome, error) {
	if len(observations) != len(expected) {
		return nil, fmt.Errorf("got %d round observations, want %d", len(observations), len(expected))
	}
	outcomes := make(map[string]TrialOutcome, len(expected))
	for i, exp := range expected {
		obs := observations[i]
		if !observationMatchesEntry(obs, exp) {
			return nil, fmt.Errorf("observation %d does not match scheduled entry %d", i, exp.ScheduleIndex)
		}
		if err := validateTrialOutcome(obs.Outcome); err != nil {
			return nil, err
		}
		outcomes[obs.Family] = obs.Outcome
	}
	return outcomes, nil
}

func observationMatchesEntry(obs SequentialObservation, exp ScheduledEntry) bool {
	return obs.ScheduleIndex == exp.ScheduleIndex &&
		obs.Round == exp.Round &&
		obs.Need == exp.Need &&
		obs.Family == exp.Family &&
		obs.TaskID == exp.TaskID &&
		obs.InstanceSeed == exp.InstanceSeed
}

func applyNeedRound(state *filtrationNeedState, outcomes map[string]TrialOutcome) (EProcessSnapshot, error) {
	return state.process.Step(outcomes)
}

func addOutcomeCounts(counts *OutcomeCounts, outcomes map[string]TrialOutcome) {
	for _, outcome := range outcomes {
		switch outcome {
		case OutcomePass:
			counts.Pass++
		case OutcomeFail:
			counts.Fail++
		case OutcomeSkip:
			counts.Skip++
		case OutcomeError:
			counts.Error++
		case OutcomeInconclusive:
			counts.Inconclusive++
		}
	}
}

func buildNeedCompletion(state *filtrationNeedState) NeedCompletion {
	snap := state.process.Snapshot()
	return NeedCompletion{
		Need:               state.design.Need,
		Scope:              state.design.Scope(),
		Decision:           snap.Decision,
		StopReason:         snap.StopReason,
		FirstCrossingRound: snap.FirstCrossing,
		RoundsExecuted:     state.completedRound,
		OutcomeCounts:      state.counts,
		FinalEPlus:         snap.EPlus,
		FinalEMinus:        snap.EMinus,
		FlaggedFamilies:    snap.FlaggedFamilies,
		FamilyGuards:       snap.FamilyGuards,
	}
}

// VerifySequentialReplay independently verifies a sealed schedule and completion
// record in exact rational arithmetic, rejecting gaps, duplicates, reorders,
// substitutions, post-stop observations, or non-first-crossing decisions.
func VerifySequentialReplay(schedule SequentialSchedule, completion SequentialCompletion) error {
	if err := schedule.Validate(); err != nil {
		return fmt.Errorf("invalid schedule: %w", err)
	}
	if err := validateCompletionHeader(schedule, completion); err != nil {
		return err
	}
	perNeedRounds, err := indexCompletionObservations(schedule, completion.Observations)
	if err != nil {
		return err
	}
	for i, design := range schedule.Needs {
		if err := verifyNeedReplay(design, schedule.MaxRounds, perNeedRounds[design.Need], completion.Needs[i]); err != nil {
			return err
		}
	}
	return nil
}

func validateCompletionHeader(schedule SequentialSchedule, completion SequentialCompletion) error {
	if completion.Schema != SequentialCompletionSchema {
		return fmt.Errorf("unexpected completion schema %q", completion.Schema)
	}
	if completion.ScheduleCommitmentSHA256 != schedule.CommitmentSHA256 {
		return errors.New("completion commitment SHA-256 does not match schedule")
	}
	if len(completion.Needs) != len(schedule.Needs) {
		return fmt.Errorf("completion has %d needs, want %d", len(completion.Needs), len(schedule.Needs))
	}
	for i, design := range schedule.Needs {
		if completion.Needs[i].Need != design.Need {
			return fmt.Errorf("completion need slot %d is %q, want %q", i, completion.Needs[i].Need, design.Need)
		}
	}
	return nil
}

func indexCompletionObservations(schedule SequentialSchedule, observations []SequentialObservation) (map[string]map[int][]SequentialObservation, error) {
	expected := flattenScheduleEntries(schedule)
	seen := make([]bool, len(expected))
	lastRoundByNeed := make(map[string]int, len(schedule.Needs))
	byNeed := make(map[string]map[int][]SequentialObservation, len(schedule.Needs))
	for _, obs := range observations {
		if err := recordReplayObservation(obs, expected, seen, lastRoundByNeed, byNeed); err != nil {
			return nil, err
		}
	}
	return byNeed, nil
}

func flattenScheduleEntries(schedule SequentialSchedule) []ScheduledEntry {
	var expected []ScheduledEntry
	for _, round := range schedule.Rounds {
		expected = append(expected, round.Entries...)
	}
	return expected
}

func recordReplayObservation(
	obs SequentialObservation,
	expected []ScheduledEntry,
	seen []bool,
	lastRoundByNeed map[string]int,
	byNeed map[string]map[int][]SequentialObservation,
) error {
	if obs.ScheduleIndex < 0 || obs.ScheduleIndex >= len(expected) {
		return fmt.Errorf("observation schedule_index %d out of range", obs.ScheduleIndex)
	}
	if seen[obs.ScheduleIndex] {
		return fmt.Errorf("duplicate observation schedule_index %d", obs.ScheduleIndex)
	}
	if !observationMatchesEntry(obs, expected[obs.ScheduleIndex]) {
		return fmt.Errorf("observation at schedule_index %d differs from sealed schedule", obs.ScheduleIndex)
	}
	if err := validateTrialOutcome(obs.Outcome); err != nil {
		return err
	}
	if obs.Round < lastRoundByNeed[obs.Need] {
		return fmt.Errorf("need %q observations reordered (round %d after %d)", obs.Need, obs.Round, lastRoundByNeed[obs.Need])
	}
	lastRoundByNeed[obs.Need] = obs.Round
	seen[obs.ScheduleIndex] = true
	if byNeed[obs.Need] == nil {
		byNeed[obs.Need] = make(map[int][]SequentialObservation)
	}
	byNeed[obs.Need][obs.Round] = append(byNeed[obs.Need][obs.Round], obs)
	return nil
}

func verifyNeedReplay(design NeedDesign, maxRounds int, byRound map[int][]SequentialObservation, stored NeedCompletion) error {
	proc, err := NewSequentialNeedProcess(design)
	if err != nil {
		return err
	}
	maxRound, err := validateContiguousRounds(design.Need, byRound)
	if err != nil {
		return err
	}
	var counts OutcomeCounts
	for r := 1; r <= maxRound; r++ {
		if proc.Stopped() {
			return fmt.Errorf("need %q contains observation in round %d after stopping", design.Need, r)
		}
		if err := replayOneNeedRound(design, proc, &counts, byRound[r]); err != nil {
			return err
		}
	}
	expected := finalizeReplayedNeed(design, proc, counts, maxRound, maxRounds)
	if err := expectedFinalizeCheck(proc); err != nil {
		return err
	}
	return compareNeedCompletion(expected, stored)
}

func expectedFinalizeCheck(proc *SequentialNeedProcess) error {
	if !proc.Stopped() {
		return errors.New("replayed process did not finalize")
	}
	return nil
}

func validateContiguousRounds(need string, byRound map[int][]SequentialObservation) (int, error) {
	maxRound := 0
	for r := range byRound {
		if r > maxRound {
			maxRound = r
		}
	}
	if len(byRound) != maxRound {
		return 0, fmt.Errorf("need %q has round gap (%d rounds present up to round %d)", need, len(byRound), maxRound)
	}
	return maxRound, nil
}

func replayOneNeedRound(design NeedDesign, proc *SequentialNeedProcess, counts *OutcomeCounts, obsList []SequentialObservation) error {
	if len(obsList) != len(design.Families) {
		return fmt.Errorf("need %q incomplete round: got %d entries, want %d", design.Need, len(obsList), len(design.Families))
	}
	outcomes := make(map[string]TrialOutcome, len(design.Families))
	for i, fam := range design.Families {
		obs := obsList[i]
		if obs.Family != fam.Family {
			return fmt.Errorf("need %q round %d family order mismatch: got %q, want %q", design.Need, obs.Round, obs.Family, fam.Family)
		}
		outcomes[obs.Family] = obs.Outcome
	}
	addOutcomeCounts(counts, outcomes)
	_, err := proc.Step(outcomes)
	return err
}

func finalizeReplayedNeed(design NeedDesign, proc *SequentialNeedProcess, counts OutcomeCounts, executedRounds, maxRounds int) NeedCompletion {
	if !proc.Stopped() {
		reason := "max_rounds_reached"
		if executedRounds < maxRounds {
			reason = "terminated_before_cap"
		}
		_, _ = proc.FinalizeAtCap(reason)
	}
	snap := proc.Snapshot()
	return NeedCompletion{
		Need:               design.Need,
		Scope:              design.Scope(),
		Decision:           snap.Decision,
		StopReason:         snap.StopReason,
		FirstCrossingRound: snap.FirstCrossing,
		RoundsExecuted:     executedRounds,
		OutcomeCounts:      counts,
		FinalEPlus:         snap.EPlus,
		FinalEMinus:        snap.EMinus,
		FlaggedFamilies:    snap.FlaggedFamilies,
		FamilyGuards:       snap.FamilyGuards,
	}
}

func compareNeedCompletion(expected, stored NeedCompletion) error {
	if expected.Need != stored.Need ||
		expected.Scope != stored.Scope ||
		expected.Decision != stored.Decision ||
		expected.StopReason != stored.StopReason ||
		expected.FirstCrossingRound != stored.FirstCrossingRound ||
		expected.RoundsExecuted != stored.RoundsExecuted ||
		expected.OutcomeCounts != stored.OutcomeCounts ||
		expected.FinalEPlus != stored.FinalEPlus ||
		expected.FinalEMinus != stored.FinalEMinus ||
		!slices.Equal(expected.FlaggedFamilies, stored.FlaggedFamilies) ||
		!slices.Equal(expected.FamilyGuards, stored.FamilyGuards) {
		return fmt.Errorf("need %q completion mismatch: stored %+v, replayed %+v", expected.Need, stored, expected)
	}
	return nil
}

// DecodeSequentialScheduleJSON decodes an untrusted schedule with strict JSON
// duplicate-key, unknown-field, and canonical round-trip validation.
func DecodeSequentialScheduleJSON(data []byte) (SequentialSchedule, error) {
	var sched SequentialSchedule
	if err := strictjson.UnmarshalExact(data, &sched); err != nil {
		return SequentialSchedule{}, fmt.Errorf("decode sequential schedule: %w", err)
	}
	if err := sched.Validate(); err != nil {
		return SequentialSchedule{}, err
	}
	return sched, nil
}

// DecodeSequentialCompletionJSON decodes an untrusted completion payload with
// strict JSON duplicate-key, unknown-field, and canonical round-trip validation.
func DecodeSequentialCompletionJSON(data []byte) (SequentialCompletion, error) {
	var completion SequentialCompletion
	if err := strictjson.UnmarshalExact(data, &completion); err != nil {
		return SequentialCompletion{}, fmt.Errorf("decode sequential completion: %w", err)
	}
	return completion, nil
}
