package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/blisspixel/fitr/internal/atomicfile"
	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/experiment"
	"github.com/blisspixel/fitr/internal/llamaserver"
	"github.com/blisspixel/fitr/internal/record"
	"github.com/blisspixel/fitr/internal/render"
)

type expectationBlocked string

func (e expectationBlocked) Error() string { return string(e) }

type timingOptions struct {
	draft                                     string
	endpoints, digests                        []string
	targets                                   []int
	artifact, content, model, plan, out, mode string
	limit                                     time.Duration
	rounds                                    int
	seed                                      uint64
	expected                                  *device.ExpectedBuild
}

type timingRun struct {
	draftSHA string
	timingOptions
	clients   []*llamaserver.Client
	infos     []llamaserver.ProbeInfo
	identity  record.ModelIdentity
	condition experiment.TimingCondition
	tokens    []int
}

const timingScope = "Local file observed only. Slot checks are snapshots. Timing alone cannot qualify a model or select a route."

func runLiveTiming(ctx context.Context, o timingOptions) int {
	r := &timingRun{timingOptions: o}
	if err := r.validate(); err != nil {
		errPrint("invalid live experiment", err.Error(), "use --artifact FILE --content FILE and explicit ascending positive token counts")
		return exitUsage
	}
	defer func() {
		for _, c := range r.clients {
			c.HTTP.CloseIdleConnections()
		}
	}()
	if err := r.prepare(ctx); err != nil {
		var blocked expectationBlocked
		if errors.As(err, &blocked) {
			return r.output(struct {
				Blocked string                    `json:"blocked"`
				Sources []experiment.TimingSource `json:"sources"`
			}{string(blocked), r.condition.Sources}, "Build expectation: "+string(blocked), false)
		}
		if ctx.Err() != nil {
			return exitInterrupt
		}
		errPrint("live experiment blocked", err.Error(), "check local model, tokenizer, context, idle slots and build evidence")
		return exitUnresolved
	}
	if len(r.clients) == 1 {
		return r.depth(ctx)
	}
	return r.ab(ctx)
}

func (r *timingRun) validate() error {
	if r.limit < time.Second || r.limit%time.Second != 0 || r.artifact == "" || r.content == "" || len(r.targets) < 1 || len(r.targets) > 16 {
		return errors.New("missing inputs or invalid whole-second limit")
	}
	if len(r.endpoints) == 2 {
		if r.rounds < 4 || r.rounds > 20 || r.rounds%2 != 0 {
			return errors.New("use 4 to 20 even rounds for live comparisons")
		}
		if r.digests[0] != r.digests[1] {
			return errors.New("artifact digests differ")
		}
	}
	var prev int
	for _, n := range r.targets {
		if n <= prev || n > 16<<20 {
			return errors.New("targets must be positive, increasing and in range")
		}
		prev = n
	}
	path, err := filepath.Abs(r.artifact)
	if err != nil {
		return errors.New("unusable artifact path")
	}
	r.artifact = path
	if len(r.endpoints) == 1 && r.model != filepath.Base(path) {
		return errors.New("name the exact model file by basename")
	}
	// Do not overwrite an input or another measurement when saving receipts.
	if err := r.checkDestinations(); err != nil {
		return err
	}
	for _, raw := range r.endpoints {
		c, err := llamaserver.NewLocalProbe(raw)
		if err != nil {
			return err
		}
		if len(r.clients) > 0 && c.URL() == r.clients[0].URL() {
			return errors.New("use two distinct endpoints")
		}
		r.clients = append(r.clients, c)
	}
	return nil
}

func (r *timingRun) checkDestinations() error {
	var last string
	for _, dst := range []string{r.plan, r.out} {
		if dst == "" {
			continue
		}
		path, err := filepath.Abs(dst)
		if err != nil || strings.EqualFold(path, last) {
			return errors.New("use separate plan and report paths")
		}
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			return errors.New("choose a new plan or report file")
		}
		last = path
	}
	return nil
}

func (r *timingRun) fileIdentity() (record.ModelIdentity, error) {
	name := filepath.Base(r.artifact)
	return record.NewModelIdentity(name, name, "llama-server", "llama-server", "", r.artifact, 0)
}

func (r *timingRun) prepare(ctx context.Context) error {
	id, err := r.fileIdentity()
	if err != nil {
		return errors.New("could not verify local artifact bytes")
	}
	if len(r.digests) > 0 && r.digests[0] != "" && id.Value != r.digests[0] {
		return errors.New("local artifact does not match declared digest")
	}
	r.identity = id
	if r.draft != "" {
		path, err := filepath.Abs(r.draft)
		if err != nil {
			return errors.New("invalid draft path")
		}
		r.draft = path
	}
	desc, content, err := experiment.ReadDepthContent(r.content)
	if err != nil || !utf8.Valid(content) {
		return errors.New("expected bounded regular UTF-8 input")
	}
	r.condition = experiment.TimingCondition{Policy: experiment.ColdTimingPolicy, Content: desc, Decode: 16, LimitSeconds: int64(r.limit / time.Second)}
	for _, c := range r.clients {
		if err := r.observeSource(ctx, c); err != nil {
			return err
		}
	}
	for _, s := range r.condition.Sources {
		if s.Expectation != "" && s.Expectation != "met" {
			return expectationBlocked(s.Expectation)
		}
	}
	// Do not send private content until both local sources pass preflight.
	maxDepth := r.targets[len(r.targets)-1]
	for _, c := range r.clients {
		ids, err := c.TokenIDs(ctx, string(content))
		if err != nil || len(ids) < maxDepth {
			return errors.New("tokenizer could not cover the largest requested depth")
		}
		if r.tokens != nil && !slices.Equal(ids[:maxDepth], r.tokens) {
			return errors.New("tokenizer disagreement on the requested input")
		}
		r.tokens = ids[:maxDepth]
	}
	r.condition.TokenSHA256, err = autoDigest(r.tokens)
	return err
}

func (r *timingRun) observeSource(ctx context.Context, c *llamaserver.Client) error {
	info, err := c.ProbeInfo(ctx)
	if err != nil {
		return err
	}
	if !filepath.IsAbs(info.ModelPath) || filepath.Clean(info.ModelPath) != r.artifact {
		return errors.New("reported absolute model path differs from the requested artifact")
	}
	if info.Context < r.targets[len(r.targets)-1]+r.condition.Decode || (r.condition.Context != 0 && r.condition.Context != info.Context) {
		return errors.New("effective contexts differ or cannot hold the prompt plus output")
	}
	if !c.AllIdle(ctx) {
		return errors.New("busy or unobserved server slots")
	}
	r.condition.Context = info.Context
	fp := device.Detect(ctx, c)
	source := experiment.TimingSource{LaunchSource: fp.ConfigSource, Speculation: fp.SpeculationMode()}
	if r.draft != "" {
		if source.Speculation == "unobserved" || !fp.MatchesDraftPaths(r.artifact, r.draft) {
			return errors.New("draft and target paths require matching, unambiguous Linux listener evidence")
		}
		pair, err := device.BindSpeculativePair(r.identity.Value, r.draft, source.Speculation, experiment.MaxTimingDraftBytes)
		if err != nil || pair.Draft.SHA256 == r.identity.Value || (r.draftSHA != "" && r.draftSHA != pair.Draft.SHA256) {
			return errors.New("invalid, changed or identical draft artifact")
		}
		r.draftSHA = pair.Draft.SHA256
		source.DraftSHA256, source.DraftBytes, source.PairSHA256 = r.draftSHA, pair.Draft.ByteLength, pair.PairDigest
	}
	if len(r.clients) == 1 {
		source.ListenerPolicy = listenerPlan(c, runtime.GOOS)
	}
	if source.LaunchSource == "" {
		source.LaunchSource = device.ConfigSourceUnobserved
	}
	if r.expected != nil {
		source.Expectation = device.CheckBuildExpectation(*r.expected, info.Build, info.System).State
	}
	source.BuildSHA256, err = autoDigest(info.Build)
	if err != nil {
		return err
	}
	source.IdentitySHA256, err = autoDigest([]any{c.URL(), fp, info})
	if err != nil {
		return err
	}
	r.infos = append(r.infos, info)
	r.condition.Sources = append(r.condition.Sources, source)
	return nil
}

func (r *timingRun) stable(ctx context.Context) bool {
	for i, c := range r.clients {
		info, err := c.ProbeInfo(ctx)
		if err != nil || info != r.infos[i] || !c.AllIdle(ctx) {
			return false
		}
	}
	return true
}

func (r *timingRun) finish(ctx context.Context) bool {
	if ctx.Err() != nil {
		return false
	}
	id, err := r.fileIdentity()
	if err != nil || id != r.identity || (r.draft != "" && r.draftSHA != r.draftDigest()) || !r.stable(ctx) {
		return false
	}
	for i, c := range r.clients {
		hash, err := autoDigest([]any{c.URL(), device.Detect(ctx, c), r.infos[i]})
		if err != nil || hash != r.condition.Sources[i].IdentitySHA256 {
			return false
		}
	}
	return true
}

func saveTimingJSON(path string, value any) bool {
	if path == "" {
		return true
	}
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil || atomicfile.Write(path, append(raw, '\n'), 0600) != nil {
		errPrint("could not save private experiment file", "", "use a writable path")
		return false
	}
	return true
}

func (r *timingRun) output(report any, plain string, ok bool) int {
	if !saveTimingJSON(r.out, report) {
		return exitError
	}
	return displayTiming(r.mode, report, plain, ok)
}

func displayTiming(mode string, report any, plain string, ok bool) int {
	switch render.Resolve(mode) {
	case "json":
		if writeExperimentJSON(report) != 0 {
			return exitError
		}
	case "none":
	default:
		fmt.Fprintln(os.Stdout, plain+"\n"+timingScope)
	}
	if !ok {
		return exitUnresolved
	}
	return exitOK
}

func discardedTiming(ctx context.Context) int {
	errPrint("discarded all timing samples", "interrupted, busy slots or changed endpoint or artifact evidence", "start a fresh experiment on idle local endpoints")
	if ctx.Err() != nil {
		return exitInterrupt
	}
	return exitUnresolved
}

func (r *timingRun) draftDigest() string {
	digest, err := device.BindDraftFileDigest(r.draft, experiment.MaxTimingDraftBytes)
	if err != nil {
		return ""
	}
	return digest.SHA256
}
