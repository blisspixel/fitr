package record

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"

	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/stats"
	"github.com/blisspixel/fitr/internal/strictjson"
)

const (
	// SequentialEvidenceSchemaVersion identifies an opt-in result record produced
	// with the Section 6 exact-rational anytime-valid sequential betting engine.
	// Fixed-horizon schema 6 remains the default evidence path.
	SequentialEvidenceSchemaVersion = 7

	// SequentialRunManifestSchema seals a schema-7 sequential run manifest.
	SequentialRunManifestSchema = "fitr.run.manifest.v3"

	// SequentialCompletionReceiptSchema seals a schema-7 sequential completion.
	SequentialCompletionReceiptSchema = "fitr.evidence.completion.v3"
)

// SequentialEvidence binds the pre-inference sealed sequential schedule to its
// replay-verified completion payload inside a schema-7 Record.
type SequentialEvidence struct {
	Schedule   stats.SequentialSchedule   `json:"schedule"`
	Completion stats.SequentialCompletion `json:"completion"`
}

// SequentialScoringPolicy returns the scoring policy descriptor for opt-in
// schema-7 exact-rational sequential betting runs.
func SequentialScoringPolicy() ScoringPolicy {
	return ScoringPolicy{
		Schema:              "fitr.scoring.policy.sequential.v1",
		RateInterval:        "exact_rational_betting_eprocess_v1",
		BoundaryVerdict:     "inconclusive",
		ScorableOutcomes:    "pass_fail_only",
		UnisolatedExecution: "excluded",
		Contamination:       "exclude_measured_claims",
		MissingGate:         "skip",
	}
}

// IsSequentialEvidence reports whether the record uses the opt-in schema-7
// sequential stopping contract rather than fixed-horizon schema 6.
func (r *Record) IsSequentialEvidence() bool {
	return r != nil && r.SchemaVersion == SequentialEvidenceSchemaVersion
}

var sequentialNeedOrder = []string{
	"structured_output",
	"instruction_precision",
	"tool_calling",
	"tool_restraint",
	"user_tasks",
}

// BuildSequentialNeedDesigns constructs canonical exact-rational NeedDesigns
// from the effective check specs and selected profile gates. Needs without a
// declared pass_rate_min gate strictly in (0, 1) are omitted from the betting
// schedule.
func BuildSequentialNeedDesigns(checks []eval.CheckSpec, profile device.Profile) ([]stats.NeedDesign, error) {
	byNeed := make(map[string]map[string][]string)
	for _, cs := range checks {
		if byNeed[cs.Need] == nil {
			byNeed[cs.Need] = make(map[string][]string)
		}
		byNeed[cs.Need][cs.Family] = append(byNeed[cs.Need][cs.Family], cs.ID)
	}
	orderedNeeds := orderedSequentialNeedNames(byNeed)
	designs := make([]stats.NeedDesign, 0, len(orderedNeeds))
	for _, need := range orderedNeeds {
		minRate, ok := profile.Float(need, "pass_rate_min")
		if !ok {
			continue
		}
		gateRat, err := stats.ParseGateRat(strconv.FormatFloat(minRate, 'f', -1, 64))
		if err != nil {
			return nil, fmt.Errorf("profile gate for need %q: %w", need, err)
		}
		design := stats.NeedDesign{
			Need:     need,
			Gate:     stats.FormatRat(gateRat),
			Families: sortedFamilyDesigns(byNeed[need]),
		}
		if err := design.Validate(); err != nil {
			return nil, err
		}
		designs = append(designs, design)
	}
	if len(designs) == 0 {
		return nil, errors.New("selected profile defines no gated check needs in (0, 1) for sequential stopping")
	}
	return designs, nil
}

func orderedSequentialNeedNames(byNeed map[string]map[string][]string) []string {
	seen := make(map[string]bool, len(byNeed))
	ordered := make([]string, 0, len(byNeed))
	for _, need := range sequentialNeedOrder {
		if _, ok := byNeed[need]; ok {
			ordered = append(ordered, need)
			seen[need] = true
		}
	}
	var extra []string
	for need := range byNeed {
		if !seen[need] {
			extra = append(extra, need)
		}
	}
	sort.Strings(extra)
	return append(ordered, extra...)
}

func sortedFamilyDesigns(byFamily map[string][]string) []stats.FamilyDesign {
	names := make([]string, 0, len(byFamily))
	for fam := range byFamily {
		names = append(names, fam)
	}
	sort.Strings(names)
	out := make([]stats.FamilyDesign, 0, len(names))
	for _, fam := range names {
		ids := slices.Clone(byFamily[fam])
		sort.Strings(ids)
		out = append(out, stats.FamilyDesign{Family: fam, TaskIDs: ids})
	}
	return out
}

// SequentialInstanceSeedUint64 maps a 32-byte hex instance seed sealed in
// SequentialSchedule onto the deterministic uint64 check generator seed.
func SequentialInstanceSeedUint64(instanceSeedHex string) (uint64, error) {
	raw, err := hex.DecodeString(instanceSeedHex)
	if err != nil || len(raw) != 32 {
		return 0, fmt.Errorf("invalid sequential instance seed %q", instanceSeedHex)
	}
	return binary.BigEndian.Uint64(raw[:8]), nil
}

// EvalOutcomeToTrialOutcome maps an eval check outcome onto the Section 6
// sequential trial outcome vocabulary.
func EvalOutcomeToTrialOutcome(o eval.Outcome) (stats.TrialOutcome, error) {
	switch o {
	case eval.OutcomePass:
		return stats.OutcomePass, nil
	case eval.OutcomeFail:
		return stats.OutcomeFail, nil
	case eval.OutcomeSkipped:
		return stats.OutcomeSkip, nil
	case eval.OutcomeError:
		return stats.OutcomeError, nil
	case eval.OutcomeInconclusive:
		return stats.OutcomeInconclusive, nil
	default:
		return "", fmt.Errorf("unsupported eval outcome %q for sequential trial", o)
	}
}

// PlanSequential seals a pre-inference sequential schedule commitment into the
// record's schema-7 task plan before AttachManifest is called.
func (r *Record) PlanSequential(sched stats.SequentialSchedule) error {
	if r == nil {
		return errors.New("cannot plan sequential schedule on a nil record")
	}
	if r.Manifest != nil {
		return errors.New("sequential schedule must be sealed before the run manifest")
	}
	if err := sched.Validate(); err != nil {
		return fmt.Errorf("validate sequential schedule: %w", err)
	}
	if r.TaskPlan.CheckPlanSHA256 != "" || r.TaskPlan.AdaptiveChecks {
		return errors.New("sequential schedule cannot be combined with fixed check plan or legacy adaptive checks")
	}
	if r.TaskPlan.SequentialScheduleSHA256 != "" || r.TaskPlan.SequentialMaxRounds != 0 {
		return errors.New("sequential schedule is already sealed in task plan")
	}
	r.SchemaVersion = SequentialEvidenceSchemaVersion
	r.TaskPlan.SequentialMaxRounds = sched.MaxRounds
	r.TaskPlan.SequentialScheduleSHA256 = "sha256:" + sched.CommitmentSHA256
	r.TaskPlan.CheckTrialsLimit = totalSequentialScheduleEntries(sched)
	return nil
}

// AttachSequential binds the verified sequential schedule and completion record
// to a schema-7 Record after measurement finishes.
func (r *Record) AttachSequential(sched stats.SequentialSchedule, comp stats.SequentialCompletion) error {
	if r == nil {
		return errors.New("cannot attach sequential evidence to a nil record")
	}
	if !r.IsSequentialEvidence() {
		return fmt.Errorf("sequential evidence requires schema %d", SequentialEvidenceSchemaVersion)
	}
	if r.Sequential != nil {
		return errors.New("sequential evidence is already attached")
	}
	if err := stats.VerifySequentialReplay(sched, comp); err != nil {
		return fmt.Errorf("verify sequential replay: %w", err)
	}
	r.Sequential = cloneSequentialEvidence(&SequentialEvidence{
		Schedule:   sched,
		Completion: comp,
	})
	if err := r.validateSequentialEvidence(); err != nil {
		r.Sequential = nil
		return err
	}
	return nil
}

func (r *Record) validateSequentialEvidence() error {
	if !r.IsSequentialEvidence() {
		if r.Sequential != nil || r.TaskPlan.SequentialMaxRounds != 0 || r.TaskPlan.SequentialScheduleSHA256 != "" {
			return errors.New("fixed-schema result cannot carry sequential stopping evidence")
		}
		return nil
	}
	if r.Sequential == nil {
		return errors.New("schema 7 sequential result is missing sequential schedule and completion")
	}
	ev := r.Sequential
	if err := stats.VerifySequentialReplay(ev.Schedule, ev.Completion); err != nil {
		return fmt.Errorf("sequential replay verification failed: %w", err)
	}
	if err := r.validateSequentialPlanBindings(ev.Schedule); err != nil {
		return err
	}
	return r.validateSequentialChecksMatch(ev.Completion.Observations)
}

func (r *Record) validateSequentialPlanBindings(sched stats.SequentialSchedule) error {
	wantCommitment := "sha256:" + sched.CommitmentSHA256
	if r.TaskPlan.SequentialScheduleSHA256 != wantCommitment {
		return errors.New("sequential schedule commitment differs from sealed task plan")
	}
	if r.TaskPlan.SequentialMaxRounds != sched.MaxRounds {
		return fmt.Errorf("sequential max_rounds %d differs from sealed plan %d",
			sched.MaxRounds, r.TaskPlan.SequentialMaxRounds)
	}
	if total := totalSequentialScheduleEntries(sched); r.TaskPlan.CheckTrialsLimit != total {
		return fmt.Errorf("sequential schedule entry capacity %d differs from sealed plan %d",
			total, r.TaskPlan.CheckTrialsLimit)
	}
	if r.Manifest == nil || r.Manifest.Provenance == nil {
		return errors.New("sequential evidence requires sealed run provenance")
	}
	if sched.ProfileDigest != r.Manifest.Provenance.ProfileSHA256 {
		return errors.New("sequential schedule profile digest differs from run provenance")
	}
	if sched.PolicyDigest != r.Manifest.Provenance.ScoringPolicySHA256 {
		return errors.New("sequential schedule policy digest differs from run provenance")
	}
	return nil
}

func (r *Record) validateSequentialChecksMatch(obs []stats.SequentialObservation) error {
	if len(r.Checks) != len(obs) {
		return fmt.Errorf("sequential check count %d differs from completion observations %d",
			len(r.Checks), len(obs))
	}
	if len(obs) > r.TaskPlan.CheckTrialsLimit {
		return fmt.Errorf("sequential observations %d exceed schedule capacity %d",
			len(obs), r.TaskPlan.CheckTrialsLimit)
	}
	for i, o := range obs {
		c := r.Checks[i]
		seed, err := SequentialInstanceSeedUint64(o.InstanceSeed)
		if err != nil {
			return fmt.Errorf("sequential observation %d: %w", i, err)
		}
		trialOutcome, err := EvalOutcomeToTrialOutcome(c.Outcome)
		if err != nil {
			return fmt.Errorf("sequential check %d: %w", i, err)
		}
		if c.TaskID != o.TaskID || c.Family != o.Family || c.Need != o.Need ||
			c.Seed != seed || trialOutcome != o.Outcome {
			return fmt.Errorf("sequential check %d does not match completion observation %d", i, i)
		}
	}
	return nil
}

func (r *Record) sequentialExpectedChecks() int {
	if r != nil && r.Sequential != nil {
		return len(r.Sequential.Completion.Observations)
	}
	if r != nil {
		return r.TaskPlan.CheckTrialsLimit
	}
	return 0
}

func totalSequentialScheduleEntries(sched stats.SequentialSchedule) int {
	total := 0
	for _, round := range sched.Rounds {
		total += len(round.Entries)
	}
	return total
}

func cloneSequentialEvidence(ev *SequentialEvidence) *SequentialEvidence {
	if ev == nil {
		return nil
	}
	dup := SequentialEvidence{
		Schedule:   cloneSequentialSchedule(ev.Schedule),
		Completion: cloneSequentialCompletion(ev.Completion),
	}
	return &dup
}

func cloneSequentialSchedule(s stats.SequentialSchedule) stats.SequentialSchedule {
	out := s
	out.Needs = make([]stats.NeedDesign, len(s.Needs))
	for i, n := range s.Needs {
		fams := make([]stats.FamilyDesign, len(n.Families))
		for j, f := range n.Families {
			fams[j] = stats.FamilyDesign{Family: f.Family, TaskIDs: slices.Clone(f.TaskIDs)}
		}
		out.Needs[i] = stats.NeedDesign{
			Need:             n.Need,
			Gate:             n.Gate,
			FamilyGuardFloor: n.FamilyGuardFloor,
			Families:         fams,
		}
	}
	out.FamilyGuards = slices.Clone(s.FamilyGuards)
	out.Rounds = make([]stats.ScheduledRound, len(s.Rounds))
	for i, r := range s.Rounds {
		out.Rounds[i] = stats.ScheduledRound{Round: r.Round, Entries: slices.Clone(r.Entries)}
	}
	return out
}

func cloneSequentialCompletion(c stats.SequentialCompletion) stats.SequentialCompletion {
	out := c
	out.Needs = make([]stats.NeedCompletion, len(c.Needs))
	for i, n := range c.Needs {
		nCopy := n
		nCopy.FlaggedFamilies = slices.Clone(n.FlaggedFamilies)
		nCopy.FamilyGuards = slices.Clone(n.FamilyGuards)
		out.Needs[i] = nCopy
	}
	out.Observations = slices.Clone(c.Observations)
	return out
}

// DecodeSequentialRecordJSON decodes an untrusted schema-7 sequential Record
// using strict JSON validation and verifies its full evidence contract,
// Ed25519 completion signature, exact-rational e-process replay, and scorecard.
func DecodeSequentialRecordJSON(raw []byte) (*Record, error) {
	var rec Record
	if err := strictjson.UnmarshalExact(raw, &rec); err != nil {
		return nil, fmt.Errorf("decode sequential record: %w", err)
	}
	if !rec.IsSequentialEvidence() {
		return nil, fmt.Errorf("expected sequential schema %d, got %d",
			SequentialEvidenceSchemaVersion, rec.SchemaVersion)
	}
	if err := rec.ValidateEvidenceContract(); err != nil {
		return nil, err
	}
	return &rec, nil
}
