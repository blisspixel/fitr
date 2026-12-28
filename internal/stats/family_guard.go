package stats

import (
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"
)

// FamilyGuardStopReasonPrefix marks a sequential stop where one or more task
// families crossed their lower-side guard threshold.
const FamilyGuardStopReasonPrefix = "family_below_gate:"

// FamilyGuardSpec seals the per-family lower-side guard parameters for one
// multi-family need inside a SequentialSchedule.
type FamilyGuardSpec struct {
	Need      string `json:"need"`
	Floor     string `json:"floor"`
	Threshold string `json:"threshold"`
	Families  int    `json:"families"`
}

// FamilyGuardResult records the exact-rational lower-side guard state for one
// task family within a multi-family need.
type FamilyGuardResult struct {
	Family             string `json:"family"`
	Floor              string `json:"floor"`
	Threshold          string `json:"threshold"`
	FinalEMinus        string `json:"final_e_minus"`
	Flagged            bool   `json:"flagged"`
	FirstCrossingRound int    `json:"first_crossing_round"`
}

// FormatFamilyGuardStopReason builds the canonical stop reason for one or more
// flagged families in declaration order.
func FormatFamilyGuardStopReason(flagged []string) string {
	return FamilyGuardStopReasonPrefix + strings.Join(flagged, ",")
}

// EffectiveFamilyGuardFloor returns the exact rational per-family guard floor
// for a multi-family need. When FamilyGuardFloor is omitted, it defaults to
// the need's gate.
func (d NeedDesign) EffectiveFamilyGuardFloor() (*big.Rat, error) {
	if err := d.Validate(); err != nil {
		return nil, err
	}
	if len(d.Families) < 2 {
		return nil, fmt.Errorf("need %q has %d family; per-family guard applies only to multi-family needs", d.Need, len(d.Families))
	}
	if d.FamilyGuardFloor != "" {
		return ParseGateRat(d.FamilyGuardFloor)
	}
	return ParseGateRat(d.Gate)
}

// FamilyGuardThreshold returns the Bonferroni-split exact rational guard
// threshold 40 * families for a multi-family need.
func FamilyGuardThreshold(families int) (*big.Rat, error) {
	if families < 2 {
		return nil, fmt.Errorf("per-family guard requires at least 2 families, got %d", families)
	}
	return new(big.Rat).Mul(DefaultCrossingThreshold(), big.NewRat(int64(families), 1)), nil
}

// BuildFamilyGuardSpecs computes the canonical sealed guard specifications for
// every multi-family need in needs. Single-family needs do not use a separate
// guard because the pooled lower process is already that single family.
func BuildFamilyGuardSpecs(needs []NeedDesign) ([]FamilyGuardSpec, error) {
	var specs []FamilyGuardSpec
	for _, need := range needs {
		if len(need.Families) < 2 {
			continue
		}
		floor, err := need.EffectiveFamilyGuardFloor()
		if err != nil {
			return nil, err
		}
		threshold, err := FamilyGuardThreshold(len(need.Families))
		if err != nil {
			return nil, err
		}
		specs = append(specs, FamilyGuardSpec{
			Need:      need.Need,
			Floor:     FormatRat(floor),
			Threshold: FormatRat(threshold),
			Families:  len(need.Families),
		})
	}
	return specs, nil
}

func verifyFamilyGuardSpecs(needs []NeedDesign, stored []FamilyGuardSpec) error {
	expected, err := BuildFamilyGuardSpecs(needs)
	if err != nil {
		return err
	}
	if !slices.Equal(stored, expected) {
		return fmt.Errorf("schedule family_guards mismatch: got %+v, want %+v", stored, expected)
	}
	return nil
}

type familyLowerGuard struct {
	family             string
	minus              []*big.Rat
	flagged            bool
	firstCrossingRound int
}

// FamilyGuardSet tracks exact-rational lower-side betting processes for each
// family in a multi-family need against one sealed floor and threshold 40*K.
type FamilyGuardSet struct {
	need        string
	floor       *big.Rat
	threshold   *big.Rat
	minusSlopes []*big.Rat
	guards      []familyLowerGuard
	index       map[string]int
}

// NewFamilyGuardSet initializes the per-family lower-side guards for a valid
// multi-family need design.
func NewFamilyGuardSet(design NeedDesign) (*FamilyGuardSet, error) {
	floor, err := design.EffectiveFamilyGuardFloor()
	if err != nil {
		return nil, err
	}
	threshold, err := FamilyGuardThreshold(len(design.Families))
	if err != nil {
		return nil, err
	}
	oneMinusFloor := new(big.Rat).Sub(big.NewRat(1, 1), floor)
	grid := BetGrid()
	slopes := make([]*big.Rat, len(grid))
	for i, c := range grid {
		slopes[i] = new(big.Rat).Quo(c, oneMinusFloor)
	}
	guards := make([]familyLowerGuard, len(design.Families))
	index := make(map[string]int, len(design.Families))
	for i, fam := range design.Families {
		wealths := make([]*big.Rat, len(grid))
		for j := range wealths {
			wealths[j] = big.NewRat(1, 1)
		}
		guards[i] = familyLowerGuard{
			family: fam.Family,
			minus:  wealths,
		}
		index[fam.Family] = i
	}
	return &FamilyGuardSet{
		need:        design.Need,
		floor:       floor,
		threshold:   threshold,
		minusSlopes: slopes,
		guards:      guards,
		index:       index,
	}, nil
}

// Spec returns the sealed guard parameters for this need.
func (g *FamilyGuardSet) Spec() FamilyGuardSpec {
	return FamilyGuardSpec{
		Need:      g.need,
		Floor:     FormatRat(g.floor),
		Threshold: FormatRat(g.threshold),
		Families:  len(g.guards),
	}
}

// Step advances every family's lower-side wealth for one complete scorable
// round and returns the canonical list of flagged families after the round.
func (g *FamilyGuardSet) Step(round int, outcomes map[string]TrialOutcome) ([]string, error) {
	if round < 1 {
		return nil, fmt.Errorf("guard round %d must be positive", round)
	}
	if len(outcomes) != len(g.guards) {
		return nil, fmt.Errorf("need %q guard got %d outcomes, want %d", g.need, len(outcomes), len(g.guards))
	}
	one := big.NewRat(1, 1)
	passDiff := new(big.Rat).Sub(one, g.floor)
	failDiff := new(big.Rat).Neg(g.floor)
	for i := range g.guards {
		guard := &g.guards[i]
		outcome, ok := outcomes[guard.family]
		if !ok {
			return nil, fmt.Errorf("need %q guard missing outcome for family %q", g.need, guard.family)
		}
		diff, err := familyBinaryDiff(outcome, passDiff, failDiff)
		if err != nil {
			return nil, fmt.Errorf("need %q family %q: %w", g.need, guard.family, err)
		}
		for j := range guard.minus {
			factor := new(big.Rat).Mul(g.minusSlopes[j], diff)
			factor.Sub(one, factor)
			guard.minus[j].Mul(guard.minus[j], factor)
		}
		if !guard.flagged && meanRat(guard.minus).Cmp(g.threshold) >= 0 {
			guard.flagged = true
			guard.firstCrossingRound = round
		}
	}
	return g.FlaggedFamilies(), nil
}

func familyBinaryDiff(outcome TrialOutcome, passDiff, failDiff *big.Rat) (*big.Rat, error) {
	switch outcome {
	case OutcomePass:
		return passDiff, nil
	case OutcomeFail:
		return failDiff, nil
	default:
		return nil, fmt.Errorf("non-binary outcome %q cannot step family guard", outcome)
	}
}

// FlaggedFamilies returns the families that have crossed their lower-side guard
// threshold in canonical declaration order.
func (g *FamilyGuardSet) FlaggedFamilies() []string {
	var flagged []string
	for _, guard := range g.guards {
		if guard.flagged {
			flagged = append(flagged, guard.family)
		}
	}
	return flagged
}

// Results returns exact-rational snapshots for every family guard in
// declaration order.
func (g *FamilyGuardSet) Results() []FamilyGuardResult {
	floorStr := FormatRat(g.floor)
	thresholdStr := FormatRat(g.threshold)
	out := make([]FamilyGuardResult, len(g.guards))
	for i, guard := range g.guards {
		out[i] = FamilyGuardResult{
			Family:             guard.family,
			Floor:              floorStr,
			Threshold:          thresholdStr,
			FinalEMinus:        FormatRat(meanRat(guard.minus)),
			Flagged:            guard.flagged,
			FirstCrossingRound: guard.firstCrossingRound,
		}
	}
	return out
}

func meanRat(terms []*big.Rat) *big.Rat {
	sum := new(big.Rat)
	for _, term := range terms {
		sum.Add(sum, term)
	}
	return sum.Quo(sum, big.NewRat(int64(len(terms)), 1))
}

// SequentialNeedProcess couples the pooled two-sided betting process with the
// per-family lower-side guard so online execution and offline replay enforce
// identical stopping and precedence rules.
type SequentialNeedProcess struct {
	design        NeedDesign
	pooled        *BettingProcess
	guards        *FamilyGuardSet
	round         int
	decision      SequentialDecision
	stopReason    string
	firstCrossing int
	stopped       bool
}

// NewSequentialNeedProcess initializes a guarded sequential process for one
// declared need. Multi-family needs always enable per-family lower-side guards.
func NewSequentialNeedProcess(design NeedDesign) (*SequentialNeedProcess, error) {
	if err := design.Validate(); err != nil {
		return nil, err
	}
	gate, err := ParseGateRat(design.Gate)
	if err != nil {
		return nil, err
	}
	pooled, err := NewBettingProcess(gate)
	if err != nil {
		return nil, err
	}
	var guards *FamilyGuardSet
	if len(design.Families) >= 2 {
		guards, err = NewFamilyGuardSet(design)
		if err != nil {
			return nil, err
		}
	}
	return &SequentialNeedProcess{
		design:   design,
		pooled:   pooled,
		guards:   guards,
		decision: DecisionContinue,
	}, nil
}

// Stopped reports whether the need has reached a terminal sequential state.
func (p *SequentialNeedProcess) Stopped() bool {
	return p.stopped
}

// Step advances the pooled process and per-family guards by one complete round
// of family outcomes. Unscorable rounds stop immediately without mutating
// prior wealths.
func (p *SequentialNeedProcess) Step(outcomes map[string]TrialOutcome) (EProcessSnapshot, error) {
	if p.stopped {
		return EProcessSnapshot{}, errors.New("cannot step sequential need process after stopping")
	}
	score, unscorable, err := RoundScore(p.design, outcomes)
	if err != nil {
		return EProcessSnapshot{}, err
	}
	if unscorable {
		snap, err := p.pooled.MarkUnscorable()
		if err != nil {
			return EProcessSnapshot{}, err
		}
		p.round = snap.Round
		p.stopped = true
		p.decision = snap.Decision
		p.stopReason = snap.StopReason
		p.firstCrossing = snap.FirstCrossing
		return p.snapshotWith(snap), nil
	}
	snap, err := p.pooled.Step(score)
	if err != nil {
		return EProcessSnapshot{}, err
	}
	p.round = snap.Round
	var flagged []string
	if p.guards != nil {
		flagged, err = p.guards.Step(snap.Round, outcomes)
		if err != nil {
			return EProcessSnapshot{}, err
		}
	}
	p.applyRoundDecision(snap, flagged)
	return p.snapshotWith(snap), nil
}

// applyRoundDecision resolves simultaneous pooled and guard crossings with
// deterministic precedence: PROTOCOL_CONFLICT > BELOW_GATE > family guard
// INCONCLUSIVE > ABOVE_GATE > CONTINUE. A family guard veto always blocks
// ABOVE_GATE even on a same-round crossing.
func (p *SequentialNeedProcess) applyRoundDecision(pooledSnap EProcessSnapshot, flagged []string) {
	switch {
	case pooledSnap.Decision == DecisionProtocolConflict:
		p.stopped = true
		p.decision = DecisionProtocolConflict
		p.stopReason = pooledSnap.StopReason
		p.firstCrossing = pooledSnap.FirstCrossing
	case pooledSnap.Decision == DecisionBelowGate:
		p.stopped = true
		p.decision = DecisionBelowGate
		p.stopReason = pooledSnap.StopReason
		p.firstCrossing = pooledSnap.FirstCrossing
	case len(flagged) > 0:
		p.stopped = true
		p.decision = DecisionInconclusive
		p.stopReason = FormatFamilyGuardStopReason(flagged)
		p.firstCrossing = pooledSnap.Round
	case pooledSnap.Decision == DecisionAboveGate:
		p.stopped = true
		p.decision = DecisionAboveGate
		p.stopReason = pooledSnap.StopReason
		p.firstCrossing = pooledSnap.FirstCrossing
	default:
		p.decision = DecisionContinue
	}
}

// FinalizeAtCap concludes an active need process without crossing.
func (p *SequentialNeedProcess) FinalizeAtCap(reason string) (EProcessSnapshot, error) {
	if p.stopped {
		return EProcessSnapshot{}, errors.New("sequential need process is already stopped")
	}
	snap, err := p.pooled.FinalizeAtCap(reason)
	if err != nil {
		return EProcessSnapshot{}, err
	}
	p.stopped = true
	p.decision = snap.Decision
	p.stopReason = snap.StopReason
	p.firstCrossing = snap.FirstCrossing
	return p.snapshotWith(snap), nil
}

// Snapshot returns the current exact-rational pooled and guard state without
// mutating wealths.
func (p *SequentialNeedProcess) Snapshot() EProcessSnapshot {
	return p.snapshotWith(p.pooled.Snapshot())
}

func (p *SequentialNeedProcess) snapshotWith(pooledSnap EProcessSnapshot) EProcessSnapshot {
	snap := EProcessSnapshot{
		Round:         p.round,
		Score:         pooledSnap.Score,
		EPlus:         pooledSnap.EPlus,
		EMinus:        pooledSnap.EMinus,
		Decision:      p.decision,
		StopReason:    p.stopReason,
		FirstCrossing: p.firstCrossing,
	}
	if p.guards != nil {
		snap.FlaggedFamilies = p.guards.FlaggedFamilies()
		snap.FamilyGuards = p.guards.Results()
	}
	return snap
}
