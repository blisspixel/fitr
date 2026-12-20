package experiment

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/blisspixel/fitr/internal/decision"
	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/record"
)

const (
	DepthPlanSchema    = "fitr.experiment.depth.plan.v1"
	DepthReportSchema  = "fitr.experiment.depth.report.v1"
	maxDepthTargets    = 16
	maxDepthContentLen = 32 << 20
	maxDepthDirFiles   = 1024
)

// SealedContentDescriptor commits to operator-supplied content via SHA-256 and
// byte length without ever storing or exporting raw text (#147, #150).
type SealedContentDescriptor struct {
	Kind       string `json:"kind"` // "real" | "synthetic"
	SHA256     string `json:"sha256,omitempty"`
	ByteLength int64  `json:"byte_length,omitempty"`
}

// SealPrivateContent hashes a regular file or sorted regular files inside a
// directory up to maxDepthContentLen bytes. Never retains or returns raw text
// in the descriptor. Symlinks and non-regular files are refused.
func SealPrivateContent(path string) (SealedContentDescriptor, error) {
	if strings.TrimSpace(path) == "" {
		return SealedContentDescriptor{Kind: "synthetic"}, nil
	}
	return readDepthContent(path, io.Discard)
}

// ReadDepthContent hashes and retains exactly the same bounded byte stream
// for tokenization. Only the descriptor belongs in a plan.
func ReadDepthContent(path string) (SealedContentDescriptor, []byte, error) {
	var buf bytes.Buffer
	desc, err := readDepthContent(path, &buf)
	if err != nil {
		return SealedContentDescriptor{}, nil, err
	}
	return desc, buf.Bytes(), nil
}

func readDepthContent(path string, dst io.Writer) (SealedContentDescriptor, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return SealedContentDescriptor{}, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return SealedContentDescriptor{}, errors.New("content path must not be a symlink")
	}
	hash := sha256.New()
	h := io.MultiWriter(dst, hash)
	var total int64
	if info.Mode().IsRegular() {
		n, err := hashBoundedRegularFile(path, h, maxDepthContentLen)
		if err != nil {
			return SealedContentDescriptor{}, err
		}
		total = n
	} else if info.IsDir() {
		n, err := hashBoundedDir(path, h, maxDepthContentLen)
		if err != nil {
			return SealedContentDescriptor{}, err
		}
		total = n
	} else {
		return SealedContentDescriptor{}, errors.New("content path must be a regular file or directory")
	}
	if total == 0 {
		return SealedContentDescriptor{}, errors.New("content is empty")
	}
	return SealedContentDescriptor{
		Kind:       "real",
		SHA256:     "sha256:" + hex.EncodeToString(hash.Sum(nil)),
		ByteLength: total,
	}, nil
}

func hashBoundedDir(dir string, h io.Writer, budget int64) (int64, error) {
	f, err := os.Open(dir)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	names, err := f.Readdirnames(maxDepthDirFiles + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return 0, err
	}
	if len(names) > maxDepthDirFiles {
		return 0, fmt.Errorf("content directory exceeds %d files", maxDepthDirFiles)
	}
	slices.Sort(names)
	var total int64
	for _, name := range names {
		p := filepath.Join(dir, name)
		n, err := hashBoundedRegularFile(p, h, budget-total)
		if err != nil {
			return 0, err
		}
		total += n
	}
	return total, nil
}

func hashBoundedRegularFile(path string, dst io.Writer, remaining int64) (int64, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() {
		return 0, errors.New("content directory must contain only regular files")
	}
	if info.Size() > remaining {
		return 0, fmt.Errorf("content exceeds %d byte limit", maxDepthContentLen)
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return 0, errors.New("content changed before hashing")
	}
	n, err := io.Copy(dst, io.LimitReader(f, remaining+1))
	if err != nil {
		return 0, err
	}
	if n > remaining {
		return 0, fmt.Errorf("content exceeds %d byte limit", maxDepthContentLen)
	}
	if n != info.Size() {
		return 0, errors.New("content size changed during hashing")
	}
	return n, nil
}

type DepthPlan struct {
	Live                 *TimingCondition        `json:"live,omitempty"`
	Schema               string                  `json:"schema"`
	PlanSHA256           string                  `json:"plan_sha256"`
	Model                record.ModelIdentity    `json:"model"`
	DeviceKey            string                  `json:"device_key"`
	Targets              []int                   `json:"targets"`
	Content              SealedContentDescriptor `json:"content"`
	StepTimeLimitSeconds int64                   `json:"step_time_limit_seconds,omitempty"`
}

func NewDepthPlan(model record.ModelIdentity, deviceKey string, targets []int, content SealedContentDescriptor, stepTimeLimitSec int64) (DepthPlan, error) {
	if strings.TrimSpace(model.Resolved) == "" || strings.TrimSpace(deviceKey) == "" {
		return DepthPlan{}, errors.New("depth plan requires model and device key")
	}
	if len(targets) == 0 || len(targets) > maxDepthTargets {
		return DepthPlan{}, fmt.Errorf("depth plan requires 1 to %d ascending token targets", maxDepthTargets)
	}
	prev := 0
	for _, t := range targets {
		if t <= prev || t > maximumContextTokens {
			return DepthPlan{}, errors.New("depth targets must be strictly ascending positive token counts")
		}
		prev = t
	}
	if content.Kind == "" {
		content.Kind = "synthetic"
	}
	switch content.Kind {
	case "real":
		if !sha256DigestPattern.MatchString(content.SHA256) || content.ByteLength <= 0 || content.ByteLength > maxDepthContentLen {
			return DepthPlan{}, errors.New("real content needs a SHA-256 digest and a bounded positive byte count")
		}
	case "synthetic":
		if content.SHA256 != "" || content.ByteLength != 0 {
			return DepthPlan{}, errors.New("synthetic content cannot claim a private file")
		}
	default:
		return DepthPlan{}, fmt.Errorf("unsupported content kind %q", content.Kind)
	}
	if stepTimeLimitSec < 0 {
		return DepthPlan{}, errors.New("step time limit must be non-negative")
	}
	plan := DepthPlan{
		Schema:               DepthPlanSchema,
		Model:                model,
		DeviceKey:            strings.TrimSpace(deviceKey),
		Targets:              append([]int(nil), targets...),
		Content:              content,
		StepTimeLimitSeconds: stepTimeLimitSec,
	}
	digest, err := factorDigest("depth_plan", plan)
	if err != nil {
		return DepthPlan{}, err
	}
	plan.PlanSHA256 = digest
	return plan, nil
}

func (plan DepthPlan) validSeal() bool {
	if plan.Schema != DepthPlanSchema || plan.Content.Kind == "" || plan.DeviceKey != strings.TrimSpace(plan.DeviceKey) {
		return false
	}
	expected, err := NewDepthPlan(plan.Model, plan.DeviceKey, plan.Targets, plan.Content, plan.StepTimeLimitSeconds)
	if err != nil {
		return false
	}
	if plan.Live != nil {
		expected, err = expected.WithTiming(*plan.Live)
	}
	return err == nil && expected.PlanSHA256 == plan.PlanSHA256
}

type DepthStepObservation struct {
	Paging                  *device.PagingDelta             `json:"paging,omitempty"`
	ProcessFootprint        *device.ProcessFootprintReceipt `json:"process_footprint,omitempty"`
	DraftN                  *int                            `json:"draft_n,omitempty"`
	DraftAccepted           *int                            `json:"draft_n_accepted,omitempty"`
	DecodeTokens            int                             `json:"decode_tokens,omitempty"`
	DecodeSeconds           float64                         `json:"decode_seconds,omitempty"`
	TargetTokens            int                             `json:"target_tokens"`
	Outcome                 string                          `json:"outcome"` // "measured" | "skipped_projected_over_limit" | "cache_invalid" | "unavailable"
	PromptTokens            int                             `json:"prompt_tokens,omitempty"`
	PrefillSeconds          float64                         `json:"prefill_seconds,omitempty"`
	PrefillTPS              float64                         `json:"prefill_tps,omitempty"`
	DecodeTPS               float64                         `json:"decode_tps,omitempty"`
	CachedTokens            *int                            `json:"cached_tokens,omitempty"`
	CacheKnown              bool                            `json:"cache_known,omitempty"`
	ProjectedPrefillSeconds *float64                        `json:"projected_prefill_seconds,omitempty"`
	Paged                   bool                            `json:"paged,omitempty"`
	Reason                  string                          `json:"reason,omitempty"`
}

// ProjectColdPrefillSeconds estimates cold prefill duration at targetTokens
// from prior measured cold steps. Uses the worst-case (highest sec/token) slope
// between the last two measured depths (or single-point linear scaling if only
// one point exists) so slowdown at longer depths is not understated.
func ProjectColdPrefillSeconds(measured []DepthStepObservation, targetTokens int) (float64, bool) {
	var valid []DepthStepObservation
	for _, s := range measured {
		if s.Outcome == "measured" && s.PromptTokens > 0 && validSeconds(s.PrefillSeconds) && isColdCacheValid(s) {
			valid = append(valid, s)
		}
	}
	if len(valid) == 0 || targetTokens <= 0 {
		return 0, false
	}
	last := valid[len(valid)-1]
	linear := last.PrefillSeconds * (float64(targetTokens) / float64(last.PromptTokens))
	if len(valid) == 1 || targetTokens <= last.PromptTokens {
		return boundedProjection(linear)
	}
	prev := valid[len(valid)-2]
	if last.PromptTokens > prev.PromptTokens && last.PrefillSeconds > prev.PrefillSeconds {
		marginalSlope := (last.PrefillSeconds - prev.PrefillSeconds) / float64(last.PromptTokens-prev.PromptTokens)
		extrap := last.PrefillSeconds + marginalSlope*float64(targetTokens-last.PromptTokens)
		return boundedProjection(math.Max(linear, extrap))
	}
	return boundedProjection(linear)
}

func validSeconds(seconds float64) bool {
	return seconds > 0 && seconds <= math.MaxFloat64
}

func boundedProjection(seconds float64) (float64, bool) {
	if !validSeconds(seconds) {
		return 0, false
	}
	return seconds, true
}

func isColdCacheValid(s DepthStepObservation) bool {
	return s.CacheKnown && s.CachedTokens != nil && *s.CachedTokens == 0
}

type DepthReport struct {
	Schema  string                 `json:"schema"`
	Plan    DepthPlan              `json:"plan"`
	Steps   []DepthStepObservation `json:"steps"`
	Summary string                 `json:"summary"`
}

// AnalyzeDepth enforces cold-prefill cache validity and separates skipped-over-
// limit steps from failures or zeros.
func AnalyzeDepth(plan DepthPlan, steps []DepthStepObservation) DepthReport {
	out := make([]DepthStepObservation, 0, len(steps))
	measuredCount, skippedCount, invalidCount := 0, 0, 0
	valid := plan.validSeal()
	counts := make(map[int]int)
	for _, s := range steps {
		counts[s.TargetTokens]++
	}
	for _, s := range steps {
		cp := s
		switch {
		case !valid || !slices.Contains(plan.Targets, cp.TargetTokens) || counts[cp.TargetTokens] != 1:
			cp.Outcome = "unavailable"
			cp.Reason = "depth observation requires a unique target in a valid sealed plan"
		case cp.Outcome == "measured" && !isColdCacheValid(cp):
			cp.Outcome = "cache_invalid"
			cp.Reason = "cold prefill requires cache_known=true and cached_tokens=0"
		case cp.Outcome == "measured" && (cp.PromptTokens <= 0 || !validSeconds(cp.PrefillSeconds)):
			cp.Outcome = "unavailable"
			cp.Reason = "missing or invalid prompt count or prefill duration"
		}
		switch cp.Outcome {
		case "measured":
			measuredCount++
		case "skipped_projected_over_limit":
			skippedCount++
		default:
			invalidCount++
		}
		out = append(out, cp)
	}
	return DepthReport{
		Schema: DepthReportSchema,
		Plan:   plan,
		Steps:  out,
		Summary: fmt.Sprintf("content=%s measured=%d skipped_over_limit=%d invalid_or_unavailable=%d",
			plan.Content.Kind, measuredCount, skippedCount, invalidCount),
	}
}

// SatisfiesColdPrefillRequirement evaluates whether a depth report satisfies
// a cold_prefill_seconds_at threshold, enforcing real-content gating, prompt
// token coverage, and leaving skipped-on-projection steps unresolved with their
// projected estimate and reason (never disproven).
func (r DepthReport) SatisfiesColdPrefillRequirement(targetTokens int, maxSeconds float64, requireRealContent bool) (state, reason string) {
	req := decision.ColdPrefillAtRequirement{TargetTokens: targetTokens, MaxSeconds: maxSeconds}
	if requireRealContent {
		req.Content = "real"
	}
	evidence := r.DecisionEvidence()
	result := decision.EvaluateColdPrefillRequirement("depth", req, &evidence)
	return string(result.State), result.Reason
}

// DecisionEvidence converts a DepthReport into decision.ColdPrefillEvidence
// for use with decision.EvaluateWithColdPrefill (#147).
func (r DepthReport) DecisionEvidence() decision.ColdPrefillEvidence {
	if r.Schema != DepthReportSchema || !r.Plan.validSeal() {
		return decision.ColdPrefillEvidence{}
	}
	steps := make([]decision.ColdPrefillStep, 0, len(r.Steps))
	for _, s := range r.Steps {
		if !slices.Contains(r.Plan.Targets, s.TargetTokens) {
			continue
		}
		step := decision.ColdPrefillStep{
			Paged:          s.Paged,
			TargetTokens:   s.TargetTokens,
			Outcome:        s.Outcome,
			PromptTokens:   s.PromptTokens,
			PrefillSeconds: s.PrefillSeconds,
			CacheKnown:     s.CacheKnown,
			Reason:         s.Reason,
		}
		if s.CachedTokens != nil {
			v := *s.CachedTokens
			step.CachedTokens = &v
		}
		if s.ProjectedPrefillSeconds != nil {
			v := *s.ProjectedPrefillSeconds
			step.ProjectedPrefillSeconds = &v
		}
		steps = append(steps, step)
	}
	return decision.ColdPrefillEvidence{
		ContentKind: r.Plan.Content.Kind,
		Steps:       steps,
	}
}
