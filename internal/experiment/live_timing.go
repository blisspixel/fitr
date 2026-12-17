package experiment

import (
	"errors"
	"slices"

	"github.com/blisspixel/fitr/internal/device"
)

// TimingCondition seals the plain token prefix and sampling policy. Token
// IDs are reversible and must never become part of the saved plan.
type TimingCondition struct {
	Policy       string                  `json:"policy"`
	Content      SealedContentDescriptor `json:"content"`
	TokenSHA256  string                  `json:"token_sha256"`
	Context      int                     `json:"context"`
	Decode       int                     `json:"decode"`
	LimitSeconds int64                   `json:"limit_seconds"`
	Sources      []TimingSource          `json:"sources"`
}

const MaxTimingDraftBytes = 64 << 30

type TimingSource struct {
	ListenerPolicy string `json:"listener_policy,omitempty"`
	DraftBytes     int64  `json:"observed_draft_bytes,omitempty"`
	PairSHA256     string `json:"observed_pair_sha256,omitempty"`
	Speculation    string `json:"speculation"`
	DraftSHA256    string `json:"observed_draft_sha256,omitempty"`
	IdentitySHA256 string `json:"identity_sha256"`
	BuildSHA256    string `json:"build_sha256"`
	LaunchSource   string `json:"launch_source"`
	Expectation    string `json:"build_expectation,omitempty"`
}

const ColdTimingPolicy = "llama-server.plain-tokens.cold.greedy.seed42.v1"

func (s TimingSource) validPair(target string) bool {
	if s.DraftSHA256 == "" {
		return s.DraftBytes == 0 && s.PairSHA256 == ""
	}
	return s.LaunchSource == device.ConfigSourceLlamaStartup && s.Speculation != "unobserved" &&
		sha256DigestPattern.MatchString(s.DraftSHA256) && s.DraftSHA256 != target && s.DraftBytes > 0 && s.DraftBytes <= MaxTimingDraftBytes &&
		s.PairSHA256 == device.SpeculativePairDigest(s.Speculation, target, s.DraftSHA256, s.DraftBytes)
}

func (c TimingCondition) valid(targets []int, arms int, target string) bool {
	if c.Policy != ColdTimingPolicy || c.Decode != 16 || c.LimitSeconds < 1 || len(c.Sources) != arms || !sha256DigestPattern.MatchString(c.TokenSHA256) ||
		c.Content.Kind != "real" || !sha256DigestPattern.MatchString(c.Content.SHA256) || c.Content.ByteLength <= 0 || c.Content.ByteLength > maxDepthContentLen {
		return false
	}
	for _, s := range c.Sources {
		if s.ListenerPolicy != "" && (arms != 1 || s.ListenerPolicy != device.ListenerPolicyV1) {
			return false
		}
		if !sha256DigestPattern.MatchString(s.IdentitySHA256) || !sha256DigestPattern.MatchString(s.BuildSHA256) || s.LaunchSource == "" || s.Speculation == "" || !s.validPair(target) {
			return false
		}
	}
	prev := 0
	for _, n := range targets {
		if n <= prev || n > maximumContextTokens || n+c.Decode > c.Context {
			return false
		}
		prev = n
	}
	return len(targets) > 0
}

func (plan DepthPlan) WithTiming(c TimingCondition) (DepthPlan, error) {
	if !c.valid(plan.Targets, 1, plan.Model.Value) || c.Content != plan.Content || c.LimitSeconds != plan.StepTimeLimitSeconds || plan.Model.Validate() != nil {
		return DepthPlan{}, errors.New("invalid live depth condition")
	}
	c.Sources = slices.Clone(c.Sources)
	plan.Live = &c
	plan.PlanSHA256 = ""
	digest, err := factorDigest("depth_plan", plan)
	plan.PlanSHA256 = digest
	return plan, err
}

func (plan ABPlan) WithTiming(c TimingCondition) (ABPlan, error) {
	if !c.valid(plan.Depths, 2, plan.EndpointA.ArtifactDigest) || c.Sources[0].IdentitySHA256 == c.Sources[1].IdentitySHA256 || !sha256DigestPattern.MatchString(plan.EndpointA.ArtifactDigest) ||
		c.Sources[0].IdentitySHA256 != plan.EndpointA.ConfigDigest || c.Sources[1].IdentitySHA256 != plan.EndpointB.ConfigDigest {
		return ABPlan{}, errors.New("invalid live comparison condition")
	}
	c.Sources = slices.Clone(c.Sources)
	plan.Live = &c
	plan.PlanSHA256 = ""
	digest, err := factorDigest("ab_plan", plan)
	plan.PlanSHA256 = digest
	return plan, err
}

func validateLiveRounds(p ABPlan, obs []ABRoundObservation) error {
	base, err := NewABPlanWithExpectedBuild(p.EndpointA, p.EndpointB, p.Depths, p.Rounds, p.Seed, p.ExpectedBuild)
	if err != nil {
		return err
	}
	expected, err := base.WithTiming(*p.Live)
	if err != nil || expected.PlanSHA256 != p.PlanSHA256 || p.Schema != expected.Schema || !slices.Equal(expected.RoundOrder, p.RoundOrder) || len(obs) != p.Rounds*len(p.Depths) {
		return errors.New("live comparison does not match the complete sealed schedule")
	}
	for i, row := range obs {
		if row.Round != 1+i%p.Rounds || row.Depth != p.Depths[i/p.Rounds] || row.Order != p.RoundOrder[i%p.Rounds] || !row.OtherEndpointIdle || row.AValue <= 0 || row.BValue <= 0 {
			return errors.New("invalid, incomplete or contaminated live round")
		}
	}
	return nil
}

// ValidLiveMeasurements checks the entire sealed schedule, not just the
// target selected by a later decision. Never promote a step after a stop.
func (r DepthReport) ValidLiveMeasurements() bool {
	p := r.Plan
	if r.Schema != DepthReportSchema || p.Live == nil || !p.validSeal() || len(p.Targets) != len(r.Steps) || p.DeviceKey != p.Live.Sources[0].IdentitySHA256 {
		return false
	}
	stopped := false
	for i, s := range r.Steps {
		if s.TargetTokens != p.Targets[i] || !s.validListenerReadings(p.Live.Sources[0].ListenerPolicy, p.Model.SizeBytes) {
			return false
		}
		if stopped {
			if s.Outcome != "unavailable" {
				return false
			}
			continue
		}
		projection, known := ProjectColdPrefillSeconds(r.Steps[:i], s.TargetTokens)
		if known != (s.ProjectedPrefillSeconds != nil) || (known && projection != *s.ProjectedPrefillSeconds) {
			return false
		}
		over := known && projection > float64(p.StepTimeLimitSeconds)
		if over != (s.Outcome == "skipped_projected_over_limit") {
			return false
		}
		switch s.Outcome {
		case "measured":
			if !validLiveStep(s, p.Live.Decode) {
				return false
			}
		case "skipped_projected_over_limit", "unavailable", "cache_invalid":
			stopped = true
		default:
			return false
		}
	}
	return true
}

// These counters describe an already running listener. They cannot
// establish pre-load residency, even if the system swap counters are flat.
func (s DepthStepObservation) validListenerReadings(policy string, size int64) bool {
	if s.Paging == nil && s.ProcessFootprint == nil {
		return !s.Paged
	}
	if policy != device.ListenerPolicyV1 || s.Outcome != "measured" {
		return false
	}
	if fp := s.ProcessFootprint; fp != nil {
		if fp.Schema != device.ProcessFootprintSchema || fp.PIDBinding != "listener" || fp.Formula != device.ProcessFootprintFormula ||
			fp.Samples <= 0 || fp.ProcessIdentityChanged || !fp.ValidClientGTT() || fp.AcceleratorPool.BaselinePhase != "in_run" || fp.FitCleanly {
			return false
		}
	}
	if s.Paging == nil {
		return !s.Paged
	}
	return s.Paging.Phase == "cold_prompt" && s.Paging.Complete() && s.Paged == (s.Paging.Observation(size).State == "paged")
}

func validLiveStep(s DepthStepObservation, decode int) bool {
	if !isColdCacheValid(s) || s.PromptTokens != s.TargetTokens || !validSeconds(s.PrefillSeconds) || s.DecodeTokens != decode || !validSeconds(s.DecodeSeconds) {
		return false
	}
	if s.PrefillTPS != float64(s.TargetTokens)/s.PrefillSeconds || s.DecodeTPS != float64(decode)/s.DecodeSeconds {
		return false
	}
	if s.DraftN == nil {
		return s.DraftAccepted == nil
	}
	return s.DraftAccepted != nil && *s.DraftN > 0 && *s.DraftAccepted >= 0 && *s.DraftAccepted <= *s.DraftN && *s.DraftAccepted <= decode
}
