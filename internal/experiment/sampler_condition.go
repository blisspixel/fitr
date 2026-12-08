package experiment

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/blisspixel/fitr/internal/record"
)

const (
	SamplerConditionPlanSchema   = "fitr.experiment.sampler-condition.plan.v1"
	SamplerConditionReportSchema = "fitr.experiment.sampler-condition.report.v1"
)

// SamplerFieldStatus records whether a declared sampler parameter was actually
// sent on the measured backend route, omitted because it was absent, or
// unsupported by the route (#188).
type SamplerFieldStatus struct {
	Name   string `json:"name"`
	Value  string `json:"value,omitempty"`
	Source string `json:"source"` // "artifact_declared" | "operator" | "absent"
	Sent   string `json:"sent"`   // "sent" | "not_sent"
	Reason string `json:"reason,omitempty"`
}

// SamplerConditionSpec declares one opt-in deployment-sampler condition tested
// alongside (never pooled with) the greedy battery. RepeatPenalty is never
// silently enabled.
type SamplerConditionSpec struct {
	Origin        string   `json:"origin"` // "artifact-declared" | "operator"
	Temperature   *float64 `json:"temperature,omitempty"`
	TopP          *float64 `json:"top_p,omitempty"`
	TopK          *int     `json:"top_k,omitempty"`
	MinP          *float64 `json:"min_p,omitempty"`
	RepeatPenalty *float64 `json:"repeat_penalty,omitempty"`
	Seed          *int     `json:"seed,omitempty"`
}

type SamplerConditionPlan struct {
	Schema       string               `json:"schema"`
	PlanSHA256   string               `json:"plan_sha256"`
	Model        record.ModelIdentity `json:"model"`
	Route        string               `json:"route"` // "ollama" | "llama-server" | "openai-compatible"
	Condition    SamplerConditionSpec `json:"condition"`
	FieldStatus  []SamplerFieldStatus `json:"field_status"`
	BoardAllowed bool                 `json:"board_allowed"` // always false
}

// NewSamplerConditionPlan seals one labeled deployment-sampler condition plan
// beside the greedy battery. Absent fields stay absent (never defaulted),
// repeat_penalty is never silently turned on, and fields the named route cannot
// send (such as top_k, min_p, repeat_penalty on generic openai-compatible) are
// explicitly marked "not_sent".
func NewSamplerConditionPlan(model record.ModelIdentity, route string, spec SamplerConditionSpec) (SamplerConditionPlan, error) {
	if strings.TrimSpace(model.Resolved) == "" {
		return SamplerConditionPlan{}, errors.New("sampler condition plan requires resolved model")
	}
	if spec.Origin != "artifact-declared" && spec.Origin != "operator" {
		return SamplerConditionPlan{}, fmt.Errorf("unsupported sampler condition origin %q", spec.Origin)
	}
	normRoute := strings.ToLower(strings.TrimSpace(route))
	switch normRoute {
	case "ollama", "llama-server", "openai-compatible":
	default:
		return SamplerConditionPlan{}, fmt.Errorf("unsupported route %q", route)
	}
	if spec.Temperature != nil && (*spec.Temperature < 0 || *spec.Temperature > 2) {
		return SamplerConditionPlan{}, errors.New("temperature must be between 0 and 2")
	}
	if spec.TopP != nil && (*spec.TopP <= 0 || *spec.TopP > 1) {
		return SamplerConditionPlan{}, errors.New("top_p must be in (0, 1]")
	}
	if spec.TopK != nil && *spec.TopK < 0 {
		return SamplerConditionPlan{}, errors.New("top_k must be non-negative")
	}
	if spec.MinP != nil && (*spec.MinP < 0 || *spec.MinP > 1) {
		return SamplerConditionPlan{}, errors.New("min_p must be in [0, 1]")
	}
	fields := classifySamplerRouteFields(normRoute, spec)
	plan := SamplerConditionPlan{
		Schema:       SamplerConditionPlanSchema,
		Model:        model,
		Route:        normRoute,
		Condition:    spec,
		FieldStatus:  fields,
		BoardAllowed: false,
	}
	digest, err := factorDigest("sampler_condition_plan", plan)
	if err != nil {
		return SamplerConditionPlan{}, err
	}
	plan.PlanSHA256 = digest
	return plan, nil
}

func classifySamplerRouteFields(route string, spec SamplerConditionSpec) []SamplerFieldStatus {
	src := "operator"
	if spec.Origin == "artifact-declared" {
		src = "artifact_declared"
	}
	isGeneric := route == "openai-compatible"
	out := make([]SamplerFieldStatus, 0, 6)
	addFloat := func(name string, v *float64, genericOK bool) {
		if v == nil {
			out = append(out, SamplerFieldStatus{Name: name, Source: "absent", Sent: "not_sent", Reason: "not declared; fitr does not fill sampler defaults"})
			return
		}
		if isGeneric && !genericOK {
			out = append(out, SamplerFieldStatus{Name: name, Value: fmt.Sprintf("%.4g", *v), Source: src, Sent: "not_sent", Reason: "route " + route + " does not send " + name})
			return
		}
		out = append(out, SamplerFieldStatus{Name: name, Value: fmt.Sprintf("%.4g", *v), Source: src, Sent: "sent"})
	}
	addInt := func(name string, v *int, genericOK bool) {
		if v == nil {
			out = append(out, SamplerFieldStatus{Name: name, Source: "absent", Sent: "not_sent", Reason: "not declared; fitr does not fill sampler defaults"})
			return
		}
		if isGeneric && !genericOK {
			out = append(out, SamplerFieldStatus{Name: name, Value: strconv.Itoa(*v), Source: src, Sent: "not_sent", Reason: "route " + route + " does not send " + name})
			return
		}
		out = append(out, SamplerFieldStatus{Name: name, Value: strconv.Itoa(*v), Source: src, Sent: "sent"})
	}
	addFloat("temperature", spec.Temperature, true)
	addFloat("top_p", spec.TopP, false)
	addInt("top_k", spec.TopK, false)
	addFloat("min_p", spec.MinP, false)
	addFloat("repeat_penalty", spec.RepeatPenalty, false)
	addInt("seed", spec.Seed, true)
	return out
}

type SamplerNeedOutcome struct {
	Need           string `json:"need"`
	GreedyState    string `json:"greedy_state"`
	ConditionState string `json:"condition_state"`
	Diverged       bool   `json:"diverged"`
}

type SamplerConditionReport struct {
	Schema             string               `json:"schema"`
	Plan               SamplerConditionPlan `json:"plan"`
	SeedHonoured       *bool                `json:"seed_honoured,omitempty"`
	SeedNote           string               `json:"seed_note,omitempty"`
	Needs              []SamplerNeedOutcome `json:"needs"`
	PooledWithGreedy   bool                 `json:"pooled_with_greedy"` // always false
	EligibleForBoard   bool                 `json:"eligible_for_board"` // always false
	CrossConditionNote string               `json:"cross_condition_note"`
}

// CompareSamplerCondition reports greedy vs deployment-sampler need verdicts
// side by side without pooling, ranking, or entering the Board.
func CompareSamplerCondition(plan SamplerConditionPlan, greedyNeeds, conditionNeeds map[string]string, seedHonoured *bool) SamplerConditionReport {
	seen := map[string]bool{}
	var keys []string
	for k := range greedyNeeds {
		seen[k] = true
		keys = append(keys, k)
	}
	for k := range conditionNeeds {
		if !seen[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	needs := make([]SamplerNeedOutcome, 0, len(keys))
	for _, k := range keys {
		g, c := greedyNeeds[k], conditionNeeds[k]
		if g == "" {
			g = "unmeasured"
		}
		if c == "" {
			c = "unmeasured"
		}
		needs = append(needs, SamplerNeedOutcome{
			Need: k, GreedyState: g, ConditionState: c, Diverged: g != c,
		})
	}
	rep := SamplerConditionReport{
		Schema:             SamplerConditionReportSchema,
		Plan:               plan,
		SeedHonoured:       seedHonoured,
		Needs:              needs,
		PooledWithGreedy:   false,
		EligibleForBoard:   false,
		CrossConditionNote: "separate comparison domains: never pooled with greedy and excluded from Board",
	}
	if seedHonoured != nil && !*seedHonoured {
		rep.SeedNote = "runtime did not honour declared seed; repeat variance under this condition is unseeded"
	}
	return rep
}
