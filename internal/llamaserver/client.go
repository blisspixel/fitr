// Package llamaserver adapts llama.cpp's llama-server to the llm.Backend
// interface.
//
// Why this backend is worth having at all: llama-server exposes measurement
// surfaces Ollama structurally does not - per-request timings with cached
// token counts (the only honest cold/warm prefill split), template capability
// reporting via /props, and the full OpenAI tool-calling surface. It also
// covers everyone running llama.cpp directly instead of through a wrapper.
//
// Native endpoints are used where they carry more measurement truth
// (/completion for generation timings, /props for capabilities); the OpenAI
// surface (/v1/chat/completions) is used for tool calling, because that is
// the code path every real agent framework exercises against this server.
package llamaserver

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/blisspixel/fitr/internal/httpclient"
	"github.com/blisspixel/fitr/internal/llm"
	"github.com/blisspixel/fitr/internal/oai"
	"github.com/blisspixel/fitr/internal/ollama"
	"github.com/blisspixel/fitr/internal/strictjson"
)

const DefaultURL = "http://127.0.0.1:8080"

const (
	maxNativeBody       = 16 << 20
	maxNativeError      = 64 << 10
	maxNativeLine       = 1 << 20
	maxNativeStream     = 64 << 20
	maxNativeFrames     = 1_000_000
	maxGeneratedOutput  = 8 << 20
	controlPlaneTimeout = 15 * time.Second
)

type Client struct {
	BaseURL string
	HTTP    *http.Client
}

var _ llm.Backend = (*Client)(nil)
var _ llm.EffectiveContextObserver = (*Client)(nil)
var _ llm.SlotObserver = (*Client)(nil)

func New() *Client {
	base := os.Getenv("LLAMA_SERVER_URL")
	if base == "" {
		base = DefaultURL
	}
	return &Client{
		BaseURL: strings.TrimRight(base, "/"),
		// Same reasoning as the Ollama client: a 40-turn agentic run on a slow
		// local model is legitimately slow; cancellation is the caller's job.
		HTTP: &http.Client{
			Timeout:       60 * time.Minute,
			Transport:     httpclient.NewTLS13Transport(),
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (c *Client) Name() string { return "llama-server" }
func (c *Client) URL() string  { return c.BaseURL }

// Accel returns the raw build/system/device string the server exposes.
// device.Detect maps it onto cuda|metal|vulkan|rocm|...; we do not guess
// from the model's name.
func (c *Client) Accel(ctx context.Context) string {
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	p, err := c.props(cctx)
	if err != nil {
		return ""
	}
	var bits []string
	if p.BuildInfo != "" {
		bits = append(bits, p.BuildInfo)
	}
	if p.SystemInfo != "" {
		bits = append(bits, p.SystemInfo)
	}
	for _, d := range p.Devices {
		bits = append(bits, d.Backend, d.Device, d.Name, d.Type)
	}
	return strings.TrimSpace(strings.Join(bits, " "))
}

func (c *Client) Reachable(ctx context.Context) bool {
	cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, c.BaseURL+"/health", nil)
	if err != nil {
		return false
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// props is the subset of /props the harness reads. Fields are optional across
// llama.cpp builds; absent ones simply stay zero-valued.
type props struct {
	BuildInfo    string `json:"build_info"`
	ModelPath    string `json:"model_path"`
	ChatTemplate string `json:"chat_template"`
	Modalities   struct {
		Vision bool `json:"vision"`
		Audio  bool `json:"audio"`
	} `json:"modalities"`
	// chat_template_caps is an object of boolean flags plus, since llama.cpp
	// b12359, reasoning_effort_levels as a string array. A map of bool would
	// reject the whole /props body.
	ChatTemplateCaps chatTemplateCaps `json:"chat_template_caps"`
	SystemInfo       string           `json:"system_info"`
	DefaultSettings  struct {
		NCtx int `json:"n_ctx"`
	} `json:"default_generation_settings"`
	Devices []struct {
		Name    string `json:"name"`
		Type    string `json:"type"`
		Backend string `json:"backend"`
		Device  string `json:"device"`
	} `json:"devices"`
}

func (c *Client) props(ctx context.Context) (props, error) {
	var p props
	err := c.getNativeJSON(ctx, "/props", c.HTTP, &p)
	return p, err
}

func (c *Client) getNativeJSON(ctx context.Context, path string, client *http.Client, into any) error {
	cctx, cancel := context.WithTimeout(ctx, controlPlaneTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, c.BaseURL+path, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return httpError("llama-server", resp)
	}
	return decodeBoundedJSON(resp.Body, into)
}

// Version reports the llama.cpp build, prefixed with the runtime name so a
// fingerprint reads unambiguously next to Ollama ones.
func (c *Client) Version(ctx context.Context) string {
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	p, err := c.props(cctx)
	if err != nil || p.BuildInfo == "" {
		return "llama-server"
	}
	return "llama-server " + p.BuildInfo
}

// chatTemplateCaps keeps the boolean flags from /props chat_template_caps.
// llama.cpp b12359 (v1.0.0, commit b1b770d) builds that object in
// common_chat_templates_get_caps: to_map() supplies the bools, then
// reasoning_effort_levels, a vector of strings, is added beside them
// (common/jinja/caps.h, common/chat.cpp). A non-boolean value is not a
// flag. It stays out of the map and does not fail the props decode.
type chatTemplateCaps struct {
	flags   map[string]bool
	nonBool map[string]struct{}
}

func (c *chatTemplateCaps) UnmarshalJSON(data []byte) error {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		*c = chatTemplateCaps{}
		return nil
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	flags := make(map[string]bool, len(raw))
	var nonBool map[string]struct{}
	for key, value := range raw {
		var flag bool
		if err := json.Unmarshal(value, &flag); err != nil {
			if nonBool == nil {
				nonBool = map[string]struct{}{}
			}
			nonBool[key] = struct{}{}
			continue
		}
		flags[key] = flag
	}
	c.flags = flags
	c.nonBool = nonBool
	return nil
}

// boolFlag reports a boolean capability. A key that is present but not a
// boolean is answered as false, so the caller does not scan the template
// in its place. An absent key is not answered.
func (c chatTemplateCaps) boolFlag(name string) (bool, bool) {
	if _, bad := c.nonBool[name]; bad {
		return false, true
	}
	value, ok := c.flags[name]
	return value, ok
}

func modelName(p props) string {
	path := strings.ReplaceAll(p.ModelPath, "\\", "/")
	if i := strings.LastIndex(path, "/"); i >= 0 {
		path = path[i+1:]
	}
	return path
}

// Tags lists the served model. llama-server serves exactly one.
func (c *Client) Tags(ctx context.Context) ([]ollama.ModelInfo, error) {
	p, err := c.props(ctx)
	if err != nil {
		return nil, err
	}
	mi := c.infoFromProps(p)
	if strings.TrimSpace(mi.Name) == "" {
		return nil, errors.New("llama-server props response is missing model_path")
	}
	return []ollama.ModelInfo{mi}, nil
}

// Show reports capabilities read from the endpoint, never guessed from the
// model's name - the capability probe is the whole point. When the build
// exposes chat_template_caps that answer is authoritative; otherwise the
// template is scanned for tool markers, which is a heuristic and labeled so
// by its position here.
func (c *Client) Show(ctx context.Context, model string) (ollama.ModelInfo, error) {
	p, err := c.props(ctx)
	if err != nil {
		return ollama.ModelInfo{Name: model}, err
	}
	// The launch-time model is authoritative even for a user-supplied alias.
	return c.infoFromProps(p), nil
}

func (c *Client) infoFromProps(p props) ollama.ModelInfo {
	caps := []string{"completion"}
	if v, ok := p.ChatTemplateCaps.boolFlag("supports_tools"); ok {
		if v {
			caps = append(caps, "tools")
		}
	} else if strings.Contains(p.ChatTemplate, "tool") {
		caps = append(caps, "tools")
	}
	if p.Modalities.Vision {
		caps = append(caps, "vision")
	}
	return ollama.ModelInfo{Name: modelName(p), Path: p.ModelPath, Capabilities: caps}
}

// PS reports the single resident model. Sizes are zero: llama-server does not
// report resident bytes over HTTP, and a made-up number would be worse than a
// gap - memory-based needs correctly SKIP on this backend.
func (c *Client) PS(ctx context.Context) ([]ollama.RunningModel, error) {
	p, err := c.props(ctx)
	if err != nil {
		return nil, err
	}
	name := modelName(p)
	if strings.TrimSpace(name) == "" {
		return nil, errors.New("llama-server props response is missing model_path")
	}
	if p.DefaultSettings.NCtx < 0 {
		return nil, errors.New("llama-server reported a negative effective context")
	}
	return []ollama.RunningModel{{Name: name, ContextLength: p.DefaultSettings.NCtx}}, nil
}

// EffectiveContext reads the per-slot n_ctx resolved by llama-server. Builds
// that omit the field leave it unavailable. The server is single-model, so
// the value applies to the one model loaded at process start.
func (c *Client) EffectiveContext(ctx context.Context, _ string) (int, bool, error) {
	p, err := c.props(ctx)
	if err != nil {
		return 0, false, err
	}
	if p.DefaultSettings.NCtx == 0 {
		return 0, false, nil
	}
	if p.DefaultSettings.NCtx < 0 {
		return 0, false, errors.New("llama-server reported a negative effective context")
	}
	return p.DefaultSettings.NCtx, true, nil
}

// StopAll is a no-op: a llama-server process serves one model for its whole
// lifetime, so the one-model-resident invariant holds by construction.
func (c *Client) StopAll(ctx context.Context) ([]string, error) { return nil, nil }

type slotEntry struct {
	ID int `json:"id"`
}

// ObserveSlots counts the configured slots reported by llama-server's /slots endpoint.
func (c *Client) ObserveSlots(ctx context.Context) (int, bool, error) {
	cctx, cancel := context.WithTimeout(ctx, controlPlaneTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, c.BaseURL+"/slots", nil)
	if err != nil {
		return 0, false, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return 0, false, nil
	}
	if resp.StatusCode != http.StatusOK {
		return 0, false, fmt.Errorf("llama-server /slots returned HTTP %d", resp.StatusCode)
	}
	body, err := readBounded(resp.Body, maxNativeBody)
	if err != nil {
		return 0, false, err
	}
	var slots []slotEntry
	if err := strictjson.Unmarshal(body, &slots); err != nil {
		return 0, false, fmt.Errorf("decode llama-server slots: %w", err)
	}
	return len(slots), true, nil
}

// ---------------------------------------------------------------- generate
type completionResp struct {
	Content      string `json:"content"`
	Stop         bool   `json:"stop"`
	StopType     string `json:"stop_type"`
	Truncated    bool   `json:"truncated"`
	TokensCached int    `json:"tokens_cached"`
	Timings      struct {
		CacheN      *int    `json:"cache_n"`
		PromptN     int     `json:"prompt_n"`
		PromptMS    float64 `json:"prompt_ms"`
		PredictedN  int     `json:"predicted_n"`
		PredictedMS float64 `json:"predicted_ms"`
	} `json:"timings"`
}

// Generate streams the native /completion endpoint. Native rather than /v1
// because the final chunk carries server-side timings including the cached
// prompt token count - the measurement surface this backend exists for.
func (c *Client) Generate(ctx context.Context, model, prompt string, s ollama.Sampling) (string, ollama.Metrics, error) {
	payload := map[string]any{
		"prompt": prompt, "stream": true,
		"n_predict": s.NumPredict, "temperature": s.Temperature,
		"top_k": s.TopK, "seed": s.Seed, "repeat_penalty": s.RepeatPenalty,
	}
	if s.IgnoreEOS {
		payload["ignore_eos"] = true
	}
	if s.NumCtx > 0 {
		// Sent so a --ctx run is not a silent no-op. llama-server allocates
		// KV at launch; n_ctx cannot grow past --ctx-size. Extra fields are
		// ignored on builds that do not honor it.
		payload["n_ctx"] = s.NumCtx
	}
	if s.Format == "json" {
		payload["json_schema"] = map[string]any{"type": "object"}
	}
	start := time.Now()
	resp, err := c.post(ctx, "/completion", payload)
	if err != nil {
		return "", ollama.Metrics{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", ollama.Metrics{}, httpError("llama-server", resp)
	}
	state, err := readCompletionStream(resp.Body, start)
	if err != nil {
		return state.output.String(), ollama.Metrics{}, err
	}
	return state.output.String(), completionMetrics(state.final, state.ttft, time.Since(start)), nil
}

type completionStreamState struct {
	output             strings.Builder
	ttft               float64
	final              completionResp
	totalBytes, frames int
	terminal           bool
}

func readCompletionStream(r io.Reader, start time.Time) (completionStreamState, error) {
	var state completionStreamState
	limited := io.LimitReader(r, maxNativeStream+1)
	sc := bufio.NewScanner(limited)
	sc.Buffer(make([]byte, 0, 64*1024), maxNativeLine)
	for sc.Scan() {
		raw := sc.Bytes()
		state.totalBytes += len(raw) + 1
		if state.totalBytes > maxNativeStream {
			return state, errors.New("llama-server completion stream exceeds protocol limits")
		}
		line := bytes.TrimSpace(raw)
		if len(line) == 0 || bytes.HasPrefix(line, []byte(":")) {
			continue
		}
		if err := state.accept(line, start); err != nil {
			return state, err
		}
	}
	if err := sc.Err(); err != nil {
		return state, fmt.Errorf("llama-server completion stream: %w", err)
	}
	if !state.terminal {
		return state, errors.New("llama-server completion stream ended before a terminal receipt")
	}
	return state, nil
}

func (s *completionStreamState) accept(line []byte, start time.Time) error {
	s.frames++
	if s.frames > maxNativeFrames {
		return errors.New("llama-server completion stream exceeds protocol limits")
	}
	frame, doneMarker, err := completionFramePayload(line)
	if err != nil {
		return err
	}
	if s.terminal {
		if doneMarker {
			return nil
		}
		return errors.New("llama-server completion stream contains data after the terminal frame")
	}
	if doneMarker {
		return errors.New("llama-server completion stream ended before a terminal receipt")
	}
	return s.acceptCompletionFrame(frame, start)
}

func completionFramePayload(line []byte) ([]byte, bool, error) {
	switch {
	case bytes.HasPrefix(line, []byte("data:")):
		line = bytes.TrimSpace(bytes.TrimPrefix(line, []byte("data:")))
	case !bytes.HasPrefix(line, []byte("{")):
		return nil, false, errors.New("llama-server completion stream contains an invalid frame prefix")
	}
	return line, bytes.Equal(line, []byte("[DONE]")), nil
}

func (s *completionStreamState) acceptCompletionFrame(data []byte, start time.Time) error {
	var frame completionResp
	if err := decodeJSONFrame(data, &frame); err != nil {
		return fmt.Errorf("llama-server completion frame: %w", err)
	}
	if err := validateCompletionFrame(frame); err != nil {
		return err
	}
	if frame.Content != "" && s.ttft == 0 {
		s.ttft = time.Since(start).Seconds()
	}
	if len(frame.Content) > maxGeneratedOutput-s.output.Len() {
		return fmt.Errorf("llama-server generated output exceeds %d bytes", maxGeneratedOutput)
	}
	s.output.WriteString(frame.Content)
	if frame.Stop {
		s.final = frame
		s.terminal = true
	}
	return nil
}

func validateCompletionFrame(frame completionResp) error {
	if frame.TokensCached < 0 || frame.Timings.PromptN < 0 || frame.Timings.PromptMS < 0 ||
		frame.Timings.PredictedN < 0 || frame.Timings.PredictedMS < 0 {
		return errors.New("llama-server completion frame contains a negative metric")
	}
	if math.IsNaN(frame.Timings.PromptMS) || math.IsInf(frame.Timings.PromptMS, 0) ||
		math.IsNaN(frame.Timings.PredictedMS) || math.IsInf(frame.Timings.PredictedMS, 0) {
		return errors.New("llama-server completion frame contains a non-finite metric")
	}
	if frame.Timings.CacheN != nil && *frame.Timings.CacheN < 0 {
		return errors.New("llama-server completion frame contains a negative metric")
	}
	return nil
}

func completionMetrics(final completionResp, ttft float64, wall time.Duration) ollama.Metrics {
	m := ollama.Metrics{
		TTFTSeconds:  round(ttft, 3),
		WallSeconds:  round(wall.Seconds(), 2),
		EvalCount:    final.Timings.PredictedN,
		PromptTokens: final.Timings.PromptN,
		DoneReason:   final.StopType,
		Truncated:    final.Truncated || final.StopType == "limit",
	}
	// Current llama-server builds define timings.cache_n as the number of
	// prompt tokens actually reused. The older top-level tokens_cached field is
	// slot state and can equal the whole processed prompt even on a cache miss,
	// so it is never promoted into a cache receipt.
	if final.Timings.CacheN != nil {
		m.CachedTokens = *final.Timings.CacheN
		m.CacheKnown = true
	}
	if final.Timings.PredictedMS > 0 {
		if rate := float64(final.Timings.PredictedN) / (final.Timings.PredictedMS / 1000); !math.IsNaN(rate) && !math.IsInf(rate, 0) {
			m.DecodeTPS = round(rate, 2)
		}
	}
	if final.Timings.PromptMS > 0 {
		if rate := float64(final.Timings.PromptN) / (final.Timings.PromptMS / 1000); !math.IsNaN(rate) && !math.IsInf(rate, 0) {
			m.PrefillTPS = round(rate, 2)
		}
	}
	return m
}

// ---------------------------------------------------------------- chat
// Chat uses /v1/chat/completions - the code path every real agent framework
// exercises against this server, which makes it the honest one to measure.
// The wire mapping is shared with every OpenAI-shaped backend (internal/oai).
func (c *Client) Chat(ctx context.Context, model string, msgs []ollama.Message, tools []ollama.Tool, s ollama.Sampling) (ollama.Message, ollama.Metrics, error) {
	start := time.Now()
	resp, err := c.post(ctx, "/v1/chat/completions", oai.ChatPayload(model, msgs, tools, s))
	if err != nil {
		return ollama.Message{}, ollama.Metrics{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ollama.Message{}, ollama.Metrics{}, httpError("llama-server", resp)
	}
	var r struct {
		Choices []struct {
			Message      oai.Message `json:"message"`
			FinishReason string      `json:"finish_reason"`
		} `json:"choices"`
		Usage oai.Usage `json:"usage"`
	}
	if err := decodeBoundedJSON(resp.Body, &r); err != nil {
		return ollama.Message{}, ollama.Metrics{}, err
	}
	if len(r.Choices) != 1 {
		return ollama.Message{}, ollama.Metrics{}, fmt.Errorf(
			"llama-server: response contains %d choices, want exactly one", len(r.Choices))
	}
	if r.Choices[0].Message.Role != "assistant" {
		return ollama.Message{}, ollama.Metrics{}, fmt.Errorf(
			"llama-server: first choice has role %q, want assistant", r.Choices[0].Message.Role)
	}
	if r.Usage.PromptTokens < 0 || r.Usage.CompletionTokens < 0 {
		return ollama.Message{}, ollama.Metrics{}, errors.New("llama-server: response contains negative token usage")
	}
	reasoningTokens, err := oai.ParseReasoningTokens(r.Usage.CompletionTokensDetails)
	if err != nil {
		return ollama.Message{}, ollama.Metrics{}, fmt.Errorf("llama-server: %w", err)
	}
	msg := oai.ToMessage(r.Choices[0].Message)
	m := ollama.Metrics{
		WallSeconds:     round(time.Since(start).Seconds(), 2),
		EvalCount:       r.Usage.CompletionTokens,
		PromptTokens:    r.Usage.PromptTokens,
		DoneReason:      r.Choices[0].FinishReason,
		Truncated:       r.Choices[0].FinishReason == "length",
		ReasoningTokens: reasoningTokens,
		ThinkingText:    msg.Thinking,
	}
	if msg.Thinking != "" {
		m.ThinkingChars = len(msg.Thinking)
	}
	return msg, m, nil
}

// ---------------------------------------------------------------- plumbing
func (c *Client) post(ctx context.Context, path string, body any) (*http.Response, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+path, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	return c.HTTP.Do(req)
}

func httpError(who string, resp *http.Response) error {
	b, err := readBounded(resp.Body, maxNativeError)
	if err != nil {
		return fmt.Errorf("%s %d: %w", who, resp.StatusCode, err)
	}
	return fmt.Errorf("%s %d: %s", who, resp.StatusCode, strings.TrimSpace(string(b)))
}

func readBounded(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("response exceeds %d bytes", limit)
	}
	return b, nil
}

func decodeBoundedJSON(r io.Reader, into any) error {
	b, err := readBounded(r, maxNativeBody)
	if err != nil {
		return err
	}
	return decodeJSONFrame(b, into)
}

func decodeJSONFrame(frame []byte, into any) error {
	dec := json.NewDecoder(bytes.NewReader(frame))
	if err := dec.Decode(into); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return errors.New("content after JSON frame")
		}
		return err
	}
	return strictjson.Validate(frame)
}

func round(v float64, places int) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	p := math.Pow(10, float64(places))
	r := math.Round(v*p) / p
	if math.IsNaN(r) || math.IsInf(r, 0) {
		return v
	}
	return r
}
