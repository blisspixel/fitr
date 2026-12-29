package stats

import (
	"errors"
	"fmt"
	"math/big"
	"strings"
)

const (
	// SequentialScheduleSchema identifies a sealed sequential betting schedule.
	SequentialScheduleSchema = "fitr.stats.sequential.schedule.v1"

	// SequentialCompletionSchema identifies an anytime-valid sequential completion record.
	SequentialCompletionSchema = "fitr.stats.sequential.completion.v1"

	// MaxSequentialRounds bounds pre-committed schedule depth to keep sealing
	// and exact-rational replay bounded.
	MaxSequentialRounds = 10000

	maxRationalInputLen = 4096
)

// SequentialDecision records the anytime-valid stopping state of one need.
type SequentialDecision string

const (
	DecisionContinue         SequentialDecision = "CONTINUE"
	DecisionAboveGate        SequentialDecision = "ABOVE_GATE"
	DecisionBelowGate        SequentialDecision = "BELOW_GATE"
	DecisionInconclusive     SequentialDecision = "INCONCLUSIVE"
	DecisionUnscorable       SequentialDecision = "UNSCORABLE"
	DecisionProtocolConflict SequentialDecision = "PROTOCOL_CONFLICT"
)

// SequentialScope distinguishes multi-family estimates from single-family bounds.
type SequentialScope string

const (
	ScopeCrossFamily  SequentialScope = "cross_family"
	ScopeWithinFamily SequentialScope = "within_family"
)

// TrialOutcome classifies one observed check outcome within a sequential round.
type TrialOutcome string

const (
	OutcomePass         TrialOutcome = "PASS"
	OutcomeFail         TrialOutcome = "FAIL"
	OutcomeSkip         TrialOutcome = "SKIP"
	OutcomeError        TrialOutcome = "ERROR"
	OutcomeInconclusive TrialOutcome = "INCONCLUSIVE"
)

// SeedSource identifies how a schedule's selector seed was obtained.
type SeedSource string

const (
	SeedSourceCSPRNG SeedSource = "csprng"
	SeedSourceUser   SeedSource = "user"
)

// FamilyDesign declares one check family and its member task identifiers.
type FamilyDesign struct {
	Family  string   `json:"family"`
	TaskIDs []string `json:"task_ids"`
}

// NeedDesign declares the target gate and family partition for one need.
// For multi-family needs, FamilyGuardFloor optionally declares a lower exact
// rational floor in (0, Gate]; when omitted, the per-family guard uses Gate.
type NeedDesign struct {
	Need             string         `json:"need"`
	Gate             string         `json:"gate"`
	FamilyGuardFloor string         `json:"family_guard_floor,omitempty"`
	Families         []FamilyDesign `json:"families"`
}

// OutcomeCounts preserves explicit per-outcome counts without silent imputation.
type OutcomeCounts struct {
	Pass         int `json:"pass"`
	Fail         int `json:"fail"`
	Skip         int `json:"skip"`
	Error        int `json:"error"`
	Inconclusive int `json:"inconclusive"`
}

// EProcessSnapshot captures the exact rational state after a round or termination.
type EProcessSnapshot struct {
	Round           int                 `json:"round"`
	Score           string              `json:"score"`
	EPlus           string              `json:"e_plus"`
	EMinus          string              `json:"e_minus"`
	Decision        SequentialDecision  `json:"decision"`
	StopReason      string              `json:"stop_reason"`
	FirstCrossing   int                 `json:"first_crossing"`
	FlaggedFamilies []string            `json:"flagged_families,omitempty"`
	FamilyGuards    []FamilyGuardResult `json:"family_guards,omitempty"`
}

// BetGrid returns fresh exact copies of the frozen Section 6 bet fractions
// C = {1/16, 1/8, 1/4, 1/2, 3/4}.
func BetGrid() []*big.Rat {
	return []*big.Rat{
		big.NewRat(1, 16),
		big.NewRat(1, 8),
		big.NewRat(1, 4),
		big.NewRat(1, 2),
		big.NewRat(3, 4),
	}
}

// DefaultCrossingThreshold returns a fresh exact rational threshold of 40/1
// (two-sided alpha 0.05 split evenly as 0.025 per side).
func DefaultCrossingThreshold() *big.Rat {
	return big.NewRat(40, 1)
}

// ParseStrictRat parses an untrusted rational string (reduced fraction or exact
// decimal) and rejects empty, padded, underscore-containing, or malformed inputs.
func ParseStrictRat(s string) (*big.Rat, error) {
	if s == "" || len(s) > maxRationalInputLen {
		return nil, errors.New("rational string is empty or too long")
	}
	if strings.ContainsAny(s, " \t\r\n\v\f_+") {
		return nil, fmt.Errorf("non-canonical rational string %q", s)
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return nil, fmt.Errorf("invalid rational string %q", s)
	}
	return r, nil
}

// ParseGateRat parses a strict rational gate g satisfying 0 < g < 1.
func ParseGateRat(s string) (*big.Rat, error) {
	g, err := ParseStrictRat(s)
	if err != nil {
		return nil, err
	}
	if g.Sign() <= 0 || g.Cmp(big.NewRat(1, 1)) >= 0 {
		return nil, fmt.Errorf("gate %s must lie strictly in (0, 1)", s)
	}
	return g, nil
}

// FormatRat formats an exact rational as canonical irreducible fraction text.
func FormatRat(r *big.Rat) string {
	if r == nil {
		return ""
	}
	return r.RatString()
}

// Validate checks that every need, gate, family, and task ID is non-empty and unique.
func (d NeedDesign) Validate() error {
	if !isCanonicalToken(d.Need) {
		return fmt.Errorf("invalid need name %q", d.Need)
	}
	gate, err := ParseGateRat(d.Gate)
	if err != nil {
		return fmt.Errorf("need %q: %w", d.Need, err)
	}
	if len(d.Families) == 0 {
		return fmt.Errorf("need %q has no families", d.Need)
	}
	if d.FamilyGuardFloor != "" {
		if len(d.Families) < 2 {
			return fmt.Errorf("single-family need %q cannot declare family_guard_floor", d.Need)
		}
		floor, err := ParseGateRat(d.FamilyGuardFloor)
		if err != nil {
			return fmt.Errorf("need %q family_guard_floor: %w", d.Need, err)
		}
		if floor.Cmp(gate) > 0 {
			return fmt.Errorf("need %q family_guard_floor %s exceeds gate %s", d.Need, d.FamilyGuardFloor, d.Gate)
		}
	}
	seenFamilies := make(map[string]struct{}, len(d.Families))
	seenTasks := make(map[string]struct{})
	for _, fam := range d.Families {
		if err := validateFamilyDesign(d.Need, fam, seenFamilies, seenTasks); err != nil {
			return err
		}
	}
	return nil
}

func validateFamilyDesign(need string, fam FamilyDesign, seenFamilies, seenTasks map[string]struct{}) error {
	if !isCanonicalToken(fam.Family) {
		return fmt.Errorf("need %q has invalid family name %q", need, fam.Family)
	}
	if _, dup := seenFamilies[fam.Family]; dup {
		return fmt.Errorf("need %q repeats family %q", need, fam.Family)
	}
	seenFamilies[fam.Family] = struct{}{}
	if len(fam.TaskIDs) == 0 {
		return fmt.Errorf("need %q family %q has no task IDs", need, fam.Family)
	}
	for _, id := range fam.TaskIDs {
		if !isCanonicalToken(id) {
			return fmt.Errorf("need %q family %q has invalid task ID %q", need, fam.Family, id)
		}
		if _, dup := seenTasks[id]; dup {
			return fmt.Errorf("need %q repeats task ID %q", need, id)
		}
		seenTasks[id] = struct{}{}
	}
	return nil
}

// TotalSpecs returns M_n = sum_f m_nf for the declared need.
func (d NeedDesign) TotalSpecs() int {
	total := 0
	for _, fam := range d.Families {
		total += len(fam.TaskIDs)
	}
	return total
}

// Scope reports cross_family for multi-family needs and within_family for
// single-family needs per Section 6 policy.
func (d NeedDesign) Scope() SequentialScope {
	if len(d.Families) == 1 {
		return ScopeWithinFamily
	}
	return ScopeCrossFamily
}

// RoundScore computes exact Z_nt = (1/M_n) * sum_f m_nf * X_nft from one
// complete family round. Any SKIP, ERROR, or INCONCLUSIVE marks the round
// unscorable without imputation.
func RoundScore(design NeedDesign, outcomes map[string]TrialOutcome) (score *big.Rat, unscorable bool, err error) {
	if err := design.Validate(); err != nil {
		return nil, false, err
	}
	if len(outcomes) != len(design.Families) {
		return nil, false, fmt.Errorf("need %q: got %d family outcomes, want %d", design.Need, len(outcomes), len(design.Families))
	}
	var weightedPass int64
	hasUnscorable := false
	for _, fam := range design.Families {
		outcome, ok := outcomes[fam.Family]
		if !ok {
			return nil, false, fmt.Errorf("need %q missing outcome for family %q", design.Need, fam.Family)
		}
		if err := validateTrialOutcome(outcome); err != nil {
			return nil, false, fmt.Errorf("need %q family %q: %w", design.Need, fam.Family, err)
		}
		switch outcome {
		case OutcomePass:
			weightedPass += int64(len(fam.TaskIDs))
		case OutcomeFail:
		case OutcomeSkip, OutcomeError, OutcomeInconclusive:
			hasUnscorable = true
		}
	}
	if hasUnscorable {
		return nil, true, nil
	}
	return big.NewRat(weightedPass, int64(design.TotalSpecs())), false, nil
}

// BettingProcess tracks exact-rational upper and lower mixture wealth processes
// against one fixed gate under the frozen Section 6 bet grid.
type BettingProcess struct {
	gate          *big.Rat
	threshold     *big.Rat
	plus          []*big.Rat
	minus         []*big.Rat
	plusSlopes    []*big.Rat
	minusSlopes   []*big.Rat
	round         int
	decision      SequentialDecision
	stopReason    string
	firstCrossing int
	stopped       bool
}

// NewBettingProcess initializes an anytime-valid exact-rational betting process
// for gate g in (0, 1).
func NewBettingProcess(gate *big.Rat) (*BettingProcess, error) {
	if gate == nil || gate.Sign() <= 0 || gate.Cmp(big.NewRat(1, 1)) >= 0 {
		return nil, errors.New("betting process gate must lie strictly in (0, 1)")
	}
	g := new(big.Rat).Set(gate)
	oneMinusG := new(big.Rat).Sub(big.NewRat(1, 1), g)
	grid := BetGrid()
	n := len(grid)
	bp := &BettingProcess{
		gate:        g,
		threshold:   DefaultCrossingThreshold(),
		plus:        make([]*big.Rat, n),
		minus:       make([]*big.Rat, n),
		plusSlopes:  make([]*big.Rat, n),
		minusSlopes: make([]*big.Rat, n),
		decision:    DecisionContinue,
	}
	for i, c := range grid {
		bp.plus[i] = big.NewRat(1, 1)
		bp.minus[i] = big.NewRat(1, 1)
		bp.plusSlopes[i] = new(big.Rat).Quo(c, g)
		bp.minusSlopes[i] = new(big.Rat).Quo(c, oneMinusG)
	}
	return bp, nil
}

// Step advances both mixture wealth processes by one complete scorable round
// score z in [0, 1] and checks boundary crossing at wealth 40.
func (p *BettingProcess) Step(z *big.Rat) (EProcessSnapshot, error) {
	if p.stopped {
		return EProcessSnapshot{}, errors.New("cannot step betting process after stopping")
	}
	if z == nil || z.Sign() < 0 || z.Cmp(big.NewRat(1, 1)) > 0 {
		return EProcessSnapshot{}, errors.New("round score must lie in [0, 1]")
	}
	one := big.NewRat(1, 1)
	diff := new(big.Rat).Sub(z, p.gate)
	for i := range p.plus {
		plusFactor := new(big.Rat).Mul(p.plusSlopes[i], diff)
		plusFactor.Add(one, plusFactor)
		p.plus[i].Mul(p.plus[i], plusFactor)

		minusFactor := new(big.Rat).Mul(p.minusSlopes[i], diff)
		minusFactor.Sub(one, minusFactor)
		p.minus[i].Mul(p.minus[i], minusFactor)
	}
	p.round++
	ePlus, eMinus := p.meanWealth(p.plus), p.meanWealth(p.minus)
	p.applyCrossing(ePlus, eMinus)
	return p.snapshotWith(FormatRat(z), ePlus, eMinus), nil
}

// MarkUnscorable terminates the betting process on an unscorable round while
// preserving wealths from prior complete scorable rounds.
func (p *BettingProcess) MarkUnscorable() (EProcessSnapshot, error) {
	if p.stopped {
		return EProcessSnapshot{}, errors.New("cannot mark betting process unscorable after stopping")
	}
	p.round++
	p.stopped = true
	p.decision = DecisionUnscorable
	p.stopReason = "unscorable_outcome"
	return p.Snapshot(), nil
}

// FinalizeAtCap concludes an active process without crossing.
func (p *BettingProcess) FinalizeAtCap(reason string) (EProcessSnapshot, error) {
	if p.stopped {
		return EProcessSnapshot{}, errors.New("betting process is already stopped")
	}
	if reason == "" {
		reason = "max_rounds_reached"
	}
	p.stopped = true
	p.decision = DecisionInconclusive
	p.stopReason = reason
	return p.Snapshot(), nil
}

// Snapshot returns the current exact-rational state without mutating wealths.
func (p *BettingProcess) Snapshot() EProcessSnapshot {
	return p.snapshotWith("", p.meanWealth(p.plus), p.meanWealth(p.minus))
}

func (p *BettingProcess) applyCrossing(ePlus, eMinus *big.Rat) {
	hitPlus := ePlus.Cmp(p.threshold) >= 0
	hitMinus := eMinus.Cmp(p.threshold) >= 0
	switch {
	case hitPlus && hitMinus:
		p.stopped = true
		p.decision = DecisionProtocolConflict
		p.stopReason = "double_crossing"
		p.firstCrossing = p.round
	case hitPlus:
		p.stopped = true
		p.decision = DecisionAboveGate
		p.stopReason = "upper_crossing"
		p.firstCrossing = p.round
	case hitMinus:
		p.stopped = true
		p.decision = DecisionBelowGate
		p.stopReason = "lower_crossing"
		p.firstCrossing = p.round
	}
}

func (p *BettingProcess) meanWealth(terms []*big.Rat) *big.Rat {
	sum := new(big.Rat)
	for _, term := range terms {
		sum.Add(sum, term)
	}
	return sum.Quo(sum, big.NewRat(int64(len(terms)), 1))
}

func (p *BettingProcess) snapshotWith(score string, ePlus, eMinus *big.Rat) EProcessSnapshot {
	return EProcessSnapshot{
		Round:         p.round,
		Score:         score,
		EPlus:         FormatRat(ePlus),
		EMinus:        FormatRat(eMinus),
		Decision:      p.decision,
		StopReason:    p.stopReason,
		FirstCrossing: p.firstCrossing,
	}
}

func validateTrialOutcome(outcome TrialOutcome) error {
	switch outcome {
	case OutcomePass, OutcomeFail, OutcomeSkip, OutcomeError, OutcomeInconclusive:
		return nil
	default:
		return fmt.Errorf("invalid outcome %q", outcome)
	}
}

func isCanonicalToken(s string) bool {
	return s != "" && strings.TrimSpace(s) == s && !strings.ContainsAny(s, "\r\n\t\x00")
}
