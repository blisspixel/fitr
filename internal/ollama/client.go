// Package ollama is a minimal client for the Ollama HTTP API.
//
// Deliberately not the official SDK: we need precise control over sampling
// parameters, streaming timing (time-to-first-token must be wall-clock from
// request start), and the raw done_reason -- and we want zero dependencies.
package ollama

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
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/blisspixel/fitr/internal/diskspace"
	"github.com/blisspixel/fitr/internal/httpclient"
	"github.com/blisspixel/fitr/internal/strictjson"
)

const DefaultURL = "http://127.0.0.1:11434"

const (
	maxNativeBody       = 16 << 20
	maxNativeError      = 64 << 10
	maxNativeLine       = 1 << 20
	maxNativeStream     = 64 << 20
	maxNativeFrames     = 1_000_000
	maxGeneratedOutput  = 8 << 20
	maxServerLogTail    = 1 << 20
	controlPlaneTimeout = 15 * time.Second
	// contextOverflowErrorType is llama.cpp's own name for a prompt larger
	// than the resolved per-slot context, asserted by its server test
	// test_context_size_exceeded and checked against master on 2026-09-11.
	contextOverflowErrorType = "exceed_context_size_error"
)

var serverLibraryPattern = regexp.MustCompile(`library=([A-Za-z0-9_]+)`)

type Client struct {
	BaseURL string
	HTTP    *http.Client
	// Admission is configured before use. It runs for every actual inference
	// attempt, including Chat's bounded retry, before measurement starts.
	Admission InferenceAdmission
	// ObserveInference checks every admitted attempt before exposing its output
	// or permitting Chat's empty-response retry. Control-plane calls bypass it.
	ObserveInference InferenceObservation
	// ContextPolicy is fixed before use and applies to every inference attempt,
	// including load probes and Chat retries. Empty preserves legacy requests.
	ContextPolicy ContextRequestPolicy
	pullBudget    func(string) diskspace.Budget
}

func New() *Client {
	base := os.Getenv("OLLAMA_BASE_URL")
	if base == "" {
		base = DefaultURL
	}
	return &Client{
		BaseURL: strings.TrimRight(base, "/"),
		// Long timeout: a 40-turn agentic run on a slow local model is legitimately
		// slow. Cancellation is the caller's job, via context.
		HTTP: &http.Client{
			Timeout:       60 * time.Minute,
			Transport:     httpclient.NewTLS13Transport(),
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// Sampling holds the knobs that decide reproducibility.
//
// Temperature 0 alone is NOT enough (float non-associativity, batch-variant
// kernels, prompt-cache reuse), but temp 0 + top_k 1 + a fixed seed removes
// every source we control. Repeats handle the rest.
//
// RepeatPenalty is pinned deliberately, and pinned to 1.0 (off). Ollama
// changed its own default from 1.1 to 1.0 in v0.32.10, so leaving it unset
// makes degeneracy results depend on the server version. Worse, a repetition
// penalty is precisely the mechanism that *hides* looping -- llama.cpp ships
// DRY, XTC and repeat-penalty samplers that suppress loops but never report
// them. fitr measures whether this model, at this quant, on this hardware
// degenerates; masking that with a sampler would measure the sampler.
type Sampling struct {
	Temperature   float64 `json:"temperature"`
	TopK          int     `json:"top_k"`
	Seed          int     `json:"seed"`
	NumCtx        int     `json:"num_ctx"`
	NumPredict    int     `json:"num_predict"`
	RepeatPenalty float64 `json:"repeat_penalty"`
	// IgnoreEOS is reserved for fixed-length throughput probes. Backends that
	// expose this control may use it to prevent an immediate EOS from turning a
	// decode benchmark into a zero-output timing receipt. Behavioral tasks must
	// leave it false.
	IgnoreEOS bool `json:"-"`

	// Format, when "json", asks the server for grammar-constrained output.
	// Kept OFF for every measurement task: the constrained path has its own
	// failure modes (it breaks seed reproducibility on some stacks), which is
	// exactly why `doctor` probes it separately.
	Format string `json:"-"`
}

func Deterministic(numPredict, numCtx int) Sampling {
	return Sampling{
		Temperature: 0, TopK: 1, Seed: 42,
		NumCtx: numCtx, NumPredict: numPredict,
		RepeatPenalty: 1.0,
	}
}

// Metrics are the timing facts for one generation.
type Metrics struct {
	// ExplicitRefusal preserves the compatible chat protocol's refusal field
	// independently of its legacy text projection.
	ExplicitRefusal bool `json:"-"`
	// InferenceElapsed is transient client timing for hook-enabled attempts:
	// after admission through HTTP, parsing and body close, before observation.
	// It excludes both hooks but remains inside the caller's wall/deadline.
	// Ordinary clients leave it unknown so existing consumers keep their timing.
	InferenceElapsed      time.Duration `json:"-"`
	InferenceElapsedKnown bool          `json:"-"`
	TTFTSeconds           float64       `json:"ttft_s"`
	WallSeconds           float64       `json:"wall_s"`
	EvalCount             int           `json:"eval_count"`
	DecodeTPS             float64       `json:"decode_tps"`
	PromptTokens          int           `json:"prompt_eval_count"`
	PrefillTPS            float64       `json:"prefill_tps"`
	LoadSeconds           float64       `json:"load_s"`
	DoneReason            string        `json:"done_reason"`
	// CachedTokens is how much of the prompt was served from the prefix cache
	// rather than evaluated - the receipt that separates a warm TTFT from a
	// cold one, which differ by 70-200x. Legacy Ollama measurements leave
	// this unknown; opt-in context accounting is kept separately. CacheKnown
	// says whether the field is a real receipt:
	// a zero with CacheKnown=false is "not measured", not "cache miss".
	CachedTokens int  `json:"cached_tokens,omitempty"`
	CacheKnown   bool `json:"cache_known,omitempty"`
	// Truncated means the model hit the token cap. It is separate from the
	// repetition metrics because it prevents completion and can accompany a
	// loop without proving that repetition caused the cap.
	Truncated bool `json:"truncated"`
	// ReasoningTokens and ThinkingChars preserve observed reasoning-channel
	// usage when reported by the serving runtime. Absent reasoning tokens stay
	// nil (unmeasured); ThinkingText stays transient and is never persisted.
	ReasoningTokens *int   `json:"reasoning_tokens,omitempty"`
	ThinkingChars   int    `json:"thinking_chars,omitempty"`
	ThinkingText    string `json:"-"`
	// ClientDerived is true when tok/s and TTFT were computed from wall-clock
	// on this side of the socket. The OpenAI-compatible surface has no server
	// timings; Ollama and llama-server leave this false.
	ClientDerived bool `json:"client_derived,omitempty"`
	// ContextAccounting is opt-in and transient. Existing persisted metrics and
	// benchmark replay must not infer a cache measurement from this field.
	ContextAccounting *ContextTokenAccounting `json:"-"`
}

type genResp struct {
	Response              string          `json:"response"`
	Thinking              string          `json:"thinking,omitempty"`
	RemoteModel           remoteMarker    `json:"remote_model,omitempty"`
	RemoteHost            remoteMarker    `json:"remote_host,omitempty"`
	Done                  bool            `json:"done"`
	DoneReason            string          `json:"done_reason"`
	EvalCount             *int            `json:"eval_count"`
	EvalDuration          int64           `json:"eval_duration"`
	PromptEvalCount       *int            `json:"prompt_eval_count"`
	PromptEvalCachedCount json.RawMessage `json:"prompt_eval_cached_count"`
	PromptEvalDuration    int64           `json:"prompt_eval_duration"`
	LoadDuration          int64           `json:"load_duration"`
}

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
	if (c.Admission != nil || c.ObserveInference != nil || c.ContextPolicy != "") && (path == "/api/generate" || path == "/api/chat") {
		// A replayable body lets net/http retry a failed reused connection
		// beneath inference hooks. Each new attempt must pass the configured hooks.
		req.GetBody = nil
	}
	return c.HTTP.Do(req)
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

func nativeHTTPError(resp *http.Response) error {
	b, err := readBounded(resp.Body, maxNativeError)
	if err != nil {
		return fmt.Errorf("ollama %d: %w", resp.StatusCode, err)
	}
	text := strings.TrimSpace(string(b))
	if overflow, ok := parseContextOverflow(resp.StatusCode, text); ok {
		return fmt.Errorf("ollama %d: %s: %w", resp.StatusCode, text, overflow)
	}
	return fmt.Errorf("ollama %d: %s", resp.StatusCode, text)
}

// decodesStrictly reports whether data is exactly the given shape. A failure
// here is a classification answer rather than an error to propagate: the body
// is simply not the document being looked for.
func decodesStrictly(data []byte, into any) bool {
	return strictjson.Unmarshal(data, into) == nil
}

// ContextOverflow is the serving runtime's own refusal of a prompt larger than
// the window it resolved. It is a measured capacity outcome rather than a
// transport fault: the request reached the runtime, and the runtime enforced a
// limit it also reported.
//
// NCtx is llama.cpp's per-slot context, which is the server's total divided by
// its slot count, so it is the window one request may use rather than the
// figure the server was started with. Its upstream contract is asserted by
// llama.cpp's own server test for exceed_context_size_error, checked against
// master on 2026-09-11.
type ContextOverflow struct {
	NCtx         int
	PromptTokens int
	FromRuntime  string
}

func (c *ContextOverflow) Error() string {
	return fmt.Sprintf("%s refused a %d-token prompt against a %d-token per-slot context",
		c.FromRuntime, c.PromptTokens, c.NCtx)
}

func (c *ContextOverflow) Is(target error) bool { return target == ErrContextOverflow }

// AsContextOverflow reports the runtime's refusal and its reported window when
// the error carries one.
func AsContextOverflow(err error) (*ContextOverflow, bool) {
	var overflow *ContextOverflow
	if errors.As(err, &overflow) {
		return overflow, true
	}
	return nil, false
}

// parseContextOverflow reads one of llama.cpp's two exact overflow receipts.
//
// The typed receipt is exceed_context_size_error with n_prompt_tokens and a
// per-slot n_ctx. Ollama nests that JSON inside its error string and may
// append a runner status line. Both layers are decoded strictly.
//
// When that document does not decode, the line may instead be the runner's
// message sentence. That sentence is accepted only by
// parseContextOverflowSentence. A decoded JSON document is never scanned for
// it: a different error type stays a transport error even if its message
// text contains the same words. Anything else stays a transport error, so a
// changed upstream shape degrades to today's behavior instead of inventing a
// window.
func parseContextOverflow(status int, body string) (*ContextOverflow, bool) {
	if status != http.StatusBadRequest {
		return nil, false
	}
	var envelope struct {
		Error string `json:"error"`
	}
	nested := body
	if decodesStrictly([]byte(body), &envelope) && envelope.Error != "" {
		nested = strings.TrimSpace(envelope.Error)
	}
	// statusErrorMessage may append a runner status line after the receipt.
	if cut := strings.IndexByte(nested, '\n'); cut >= 0 {
		nested = strings.TrimSpace(nested[:cut])
	}
	var runner struct {
		Error struct {
			Type         string `json:"type"`
			NCtx         *int   `json:"n_ctx"`
			PromptTokens *int   `json:"n_prompt_tokens"`
		} `json:"error"`
	}
	if !decodesStrictly([]byte(nested), &runner) {
		return parseContextOverflowSentence(nested)
	}
	if runner.Error.Type != contextOverflowErrorType {
		return nil, false
	}
	// The window and the prompt size are the whole value of this receipt. A
	// refusal that does not carry believable ones is not turned into a number.
	if runner.Error.NCtx == nil || runner.Error.PromptTokens == nil ||
		*runner.Error.NCtx < 1 || *runner.Error.PromptTokens < 1 {
		return nil, false
	}
	return &ContextOverflow{
		NCtx: *runner.Error.NCtx, PromptTokens: *runner.Error.PromptTokens,
		FromRuntime: "the serving runtime",
	}, true
}

func validateGenFrame(g genResp) error {
	if remoteExecution(string(g.RemoteModel), string(g.RemoteHost)) {
		return ErrRemoteExecution
	}
	if nativeCount(g.EvalCount) < 0 || g.EvalDuration < 0 || nativeCount(g.PromptEvalCount) < 0 ||
		g.PromptEvalDuration < 0 || g.LoadDuration < 0 {
		return errors.New("ollama generate frame contains a negative metric")
	}
	return nil
}

// Generate streams /api/generate and returns the text plus timing.
//
// TTFT is measured as wall-clock from request start to the first non-empty
// chunk -- not derived from the server's own counters, because what the user
// experiences is the wall clock.
func (c *Client) Generate(ctx context.Context, model, prompt string, s Sampling) (string, Metrics, error) {
	if err := c.ContextPolicy.validate(s); err != nil {
		return "", Metrics{}, err
	}
	ctx, cancel, err := c.admitInference(ctx, InferenceRequest{Kind: InferenceGenerate, Model: model, MaxOutputTokens: s.NumPredict})
	if err != nil {
		return "", Metrics{}, err
	}
	defer cancel()
	started := time.Now()
	output, metrics, err := c.generateAdmitted(ctx, model, prompt, s)
	observed, observationErr := c.finishInference(ctx, InferenceAttempt{
		Kind: InferenceGenerate, Model: model, NumCtx: s.NumCtx, MaxOutputTokens: s.NumPredict,
	}, started, metrics)
	if observationErr != nil {
		return "", Metrics{}, observationErr
	}
	if err != nil {
		return output, metrics, err
	}
	return output, observed, nil
}

func (c *Client) generateAdmitted(ctx context.Context, model, prompt string, s Sampling) (string, Metrics, error) {
	payload := map[string]any{
		"model": model, "prompt": prompt, "stream": true,
		"options": map[string]any{
			"temperature": s.Temperature, "top_k": s.TopK, "seed": s.Seed,
			"num_ctx": s.NumCtx, "num_predict": s.NumPredict,
			"repeat_penalty": s.RepeatPenalty,
		},
		"keep_alive": "10m",
		"think":      false,
	}
	if s.Format != "" {
		payload["format"] = s.Format
	}
	c.ContextPolicy.apply(payload)
	start := time.Now()
	resp, err := c.post(ctx, "/api/generate", payload)
	if err != nil {
		return "", Metrics{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", Metrics{}, nativeHTTPError(resp)
	}
	state, err := readGenerateStream(resp.Body, start, c.ContextPolicy, s.NumPredict)
	if err != nil {
		if IsLocalityError(err) || c.ContextPolicy != "" {
			return "", Metrics{}, err
		}
		return state.output.String(), Metrics{}, err
	}
	metrics := generateMetrics(state.final, state.ttft, time.Since(start))
	if state.thinking.Len() > 0 {
		metrics.ThinkingText = state.thinking.String()
		metrics.ThinkingChars = state.thinking.Len()
	}
	metrics.ContextAccounting, err = c.ContextPolicy.accounting(state.final.PromptEvalCount, state.final.EvalCount, state.final.PromptEvalCachedCount, s.NumPredict)
	if err != nil {
		return "", Metrics{}, err
	}
	return state.output.String(), metrics, nil
}

type generateStreamState struct {
	output             strings.Builder
	thinking           strings.Builder
	ttft               float64
	final              genResp
	totalBytes, frames int
	terminal           bool
}

func readGenerateStream(r io.Reader, start time.Time, policy ContextRequestPolicy, outputCap int) (generateStreamState, error) {
	var state generateStreamState
	limited := io.LimitReader(r, maxNativeStream+1)
	sc := bufio.NewScanner(limited)
	sc.Buffer(make([]byte, 0, 64*1024), maxNativeLine)
	for sc.Scan() {
		raw := sc.Bytes()
		state.totalBytes += len(raw) + 1
		if state.totalBytes > maxNativeStream {
			return state, errors.New("ollama generate stream exceeds protocol limits")
		}
		line := bytes.TrimSpace(raw)
		if len(line) == 0 {
			continue
		}
		if err := state.accept(line, start, policy, outputCap); err != nil {
			return state, err
		}
	}
	if err := sc.Err(); err != nil {
		return state, fmt.Errorf("ollama generate stream: %w", err)
	}
	if !state.terminal {
		return state, errors.New("ollama generate stream ended before a terminal frame")
	}
	return state, nil
}

func (s *generateStreamState) accept(line []byte, start time.Time, policy ContextRequestPolicy, outputCap int) error {
	s.frames++
	if s.frames > maxNativeFrames {
		return errors.New("ollama generate stream exceeds protocol limits")
	}
	var frame genResp
	err := decodeJSONFrame(line, &frame)
	if remoteExecution(string(frame.RemoteModel), string(frame.RemoteHost)) {
		return ErrRemoteExecution
	}
	if err != nil {
		return fmt.Errorf("ollama generate frame: %w", err)
	}
	if err := policy.validateFrameKeys(line); err != nil {
		return err
	}
	if _, err := policy.accounting(frame.PromptEvalCount, frame.EvalCount, frame.PromptEvalCachedCount, outputCap); err != nil {
		return err
	}
	if err := validateGenFrame(frame); err != nil {
		return err
	}
	if s.terminal {
		return errors.New("ollama generate stream contains data after the terminal frame")
	}
	if frame.Response != "" && s.ttft == 0 {
		s.ttft = time.Since(start).Seconds()
	}
	if len(frame.Response)+len(frame.Thinking) > maxGeneratedOutput-s.output.Len()-s.thinking.Len() {
		return fmt.Errorf("ollama generated output exceeds %d bytes", maxGeneratedOutput)
	}
	s.output.WriteString(frame.Response)
	s.thinking.WriteString(frame.Thinking)
	if frame.Done {
		s.final = frame
		s.terminal = true
	}
	return nil
}

func generateMetrics(final genResp, ttft float64, wall time.Duration) Metrics {
	m := Metrics{
		TTFTSeconds:  round(ttft, 3),
		WallSeconds:  round(wall.Seconds(), 2),
		EvalCount:    nativeCount(final.EvalCount),
		PromptTokens: nativeCount(final.PromptEvalCount),
		LoadSeconds:  round(float64(final.LoadDuration)/1e9, 2),
		DoneReason:   final.DoneReason,
		Truncated:    final.DoneReason == "length",
	}
	if final.EvalDuration > 0 {
		m.DecodeTPS = round(float64(nativeCount(final.EvalCount))/(float64(final.EvalDuration)/1e9), 2)
	}
	if final.PromptEvalDuration > 0 {
		m.PrefillTPS = round(float64(nativeCount(final.PromptEvalCount))/(float64(final.PromptEvalDuration)/1e9), 2)
	}
	return m
}

// ---------------------------------------------------------------- chat/tools
type Tool struct {
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

type ToolFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type ToolCall struct {
	// ID is empty on Ollama, which has no call ids; OpenAI-shaped backends
	// set it and require it echoed back on the tool-result message.
	ID       string `json:"id,omitempty"`
	Function struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	} `json:"function"`
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	// Thinking carries reasoning_content. It MUST round-trip across agentic
	// turns: models trained to see their prior reasoning degrade measurably
	// when the harness silently drops it, and that loss would be recorded as
	// the model's failure. Appending the assistant message unmodified
	// preserves it; this field exists so serialization does too.
	Thinking   string     `json:"thinking,omitempty"`
	ToolName   string     `json:"tool_name,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
}

type chatResp struct {
	Message               Message         `json:"message"`
	RemoteModel           remoteMarker    `json:"remote_model,omitempty"`
	RemoteHost            remoteMarker    `json:"remote_host,omitempty"`
	Done                  bool            `json:"done"`
	DoneReason            string          `json:"done_reason"`
	EvalCount             *int            `json:"eval_count"`
	EvalDuration          int64           `json:"eval_duration"`
	PromptEvalCount       *int            `json:"prompt_eval_count"`
	PromptEvalCachedCount json.RawMessage `json:"prompt_eval_cached_count"`
	PromptEvalDuration    int64           `json:"prompt_eval_duration"`
}

// Chat returns the message plus per-turn metrics. The prompt token count is
// what makes an agentic loop measurable: it is the size of the transcript the
// model just re-processed, which is both the prefill bill and the input to
// the compaction watchdog.
// Chat sends one turn. A non-terminal reply that evaluated no tokens is
// retried once: see chatOnce for why that specific case, and only that case.
func (c *Client) Chat(ctx context.Context, model string, msgs []Message, tools []Tool, s Sampling) (Message, Metrics, error) {
	if err := c.ContextPolicy.validate(s); err != nil {
		return Message{}, Metrics{}, err
	}
	var msg Message
	var metrics Metrics
	var err error
	for range ChatMaxAttempts {
		msg, metrics, err = c.chatOnce(ctx, model, msgs, tools, s)
		if err == nil || IsLocalityError(err) || !errors.Is(err, errEmptyNonTerminal) {
			return msg, metrics, err
		}
	}
	// The server produced no generation at all, so there is nothing measured
	// to protect and nothing to contaminate. Ask again rather than throw away
	// a battery that has already run for minutes.
	return msg, metrics, err
}

// errEmptyNonTerminal marks a reply that is neither finished nor a generation:
// no terminal receipt, and zero tokens evaluated on either side.
//
// This is worth singling out because fail-closed is otherwise right. A run
// that stops is better than a run that quietly retries around a real fault,
// and a partial generation must never be reused. But a reply that evaluated
// ZERO tokens measured nothing: it cannot be a truncated answer, a refusal, or
// a slow model, because none of those are free. It has been observed carrying
// tool calls with no content and no timings, which is a shape the model cannot
// produce. Retrying it risks nothing and has already cost three completed
// batteries today, each several minutes in.
//
// A real fault still stops the run: anything with eval_count above zero, any
// HTTP error, and a second failure here all return unretried.
var errEmptyNonTerminal = errors.New("ollama chat returned no generation and no terminal receipt")

func decodeChatResponse(body io.Reader, policy ContextRequestPolicy) (chatResp, error) {
	var r chatResp
	b, err := readBounded(body, maxNativeBody)
	if err != nil {
		return r, err
	}
	err = decodeJSONFrame(b, &r)
	if remoteExecution(string(r.RemoteModel), string(r.RemoteHost)) {
		return chatResp{}, ErrRemoteExecution
	}
	if err == nil {
		err = policy.validateFrameKeys(b)
	}
	return r, err
}

func (c *Client) chatOnce(ctx context.Context, model string, msgs []Message, tools []Tool, s Sampling) (Message, Metrics, error) {
	ctx, cancel, err := c.admitInference(ctx, InferenceRequest{Kind: InferenceChat, Model: model, MaxOutputTokens: s.NumPredict})
	if err != nil {
		return Message{}, Metrics{}, err
	}
	defer cancel()
	started := time.Now()
	message, metrics, err := c.chatAdmitted(ctx, model, msgs, tools, s)
	observed, observationErr := c.finishInference(ctx, InferenceAttempt{
		Kind: InferenceChat, Model: model, NumCtx: s.NumCtx, MaxOutputTokens: s.NumPredict,
	}, started, metrics)
	if observationErr != nil {
		return Message{}, Metrics{}, observationErr
	}
	if err != nil {
		return message, metrics, err
	}
	return message, observed, nil
}

func (c *Client) chatAdmitted(ctx context.Context, model string, msgs []Message, tools []Tool, s Sampling) (Message, Metrics, error) {
	payload := map[string]any{
		"model": model, "messages": msgs, "stream": false,
		"options": map[string]any{
			"temperature": s.Temperature, "top_k": s.TopK, "seed": s.Seed,
			"num_ctx": s.NumCtx, "num_predict": s.NumPredict,
			"repeat_penalty": s.RepeatPenalty,
		},
		"keep_alive": "10m",
		"think":      false,
	}
	if len(tools) > 0 {
		payload["tools"] = tools
	}
	c.ContextPolicy.apply(payload)
	start := time.Now()
	resp, err := c.post(ctx, "/api/chat", payload)
	if err != nil {
		return Message{}, Metrics{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Message{}, Metrics{}, nativeHTTPError(resp)
	}
	r, err := decodeChatResponse(resp.Body, c.ContextPolicy)
	if err != nil {
		return Message{}, Metrics{}, err
	}
	accounting, err := c.ContextPolicy.accounting(r.PromptEvalCount, r.EvalCount, r.PromptEvalCachedCount, s.NumPredict)
	if err != nil {
		return Message{}, Metrics{}, err
	}
	if err := validateChatReceipt(r, c.ContextPolicy, accounting); err != nil {
		return Message{}, Metrics{}, err
	}
	m := Metrics{
		WallSeconds:  round(time.Since(start).Seconds(), 2),
		EvalCount:    nativeCount(r.EvalCount),
		PromptTokens: nativeCount(r.PromptEvalCount),
		DoneReason:   r.DoneReason,
		Truncated:    r.DoneReason == "length",
	}
	if r.Message.Thinking != "" {
		m.ThinkingText = r.Message.Thinking
		m.ThinkingChars = len(r.Message.Thinking)
	}
	if r.EvalDuration > 0 {
		m.DecodeTPS = round(float64(nativeCount(r.EvalCount))/(float64(r.EvalDuration)/1e9), 2)
	}
	if r.PromptEvalDuration > 0 {
		m.PrefillTPS = round(float64(nativeCount(r.PromptEvalCount))/(float64(r.PromptEvalDuration)/1e9), 2)
	}
	m.ContextAccounting = accounting
	return r.Message, m, nil
}

func validateChatReceipt(r chatResp, policy ContextRequestPolicy, accounting *ContextTokenAccounting) error {
	if !r.Done {
		if policy != "" && (r.PromptEvalCount == nil || r.EvalCount == nil || accounting.CachedPromptTokens == nil) {
			return ErrContextAccounting
		}
		// The diagnostic carries the fields that identify the cause rather
		// than just naming the symptom: done_reason separates a load reply
		// from a truncated generation, and the token counts separate "the
		// model produced something incomplete" from "the model never ran".
		detail := fmt.Sprintf(
			"(done_reason=%q role=%q content=%d bytes tool_calls=%d eval=%d prompt_eval=%d)",
			r.DoneReason, r.Message.Role, len(r.Message.Content),
			len(r.Message.ToolCalls), nativeCount(r.EvalCount), nativeCount(r.PromptEvalCount))
		if nativeCount(r.EvalCount) == 0 && nativeCount(r.PromptEvalCount) == 0 {
			return fmt.Errorf("%w %s", errEmptyNonTerminal, detail)
		}
		return fmt.Errorf(
			"ollama chat response is missing the terminal receipt %s", detail)
	}
	if r.Message.Role != "assistant" {
		return fmt.Errorf(
			"ollama chat response has role %q, want assistant", r.Message.Role)
	}
	if nativeCount(r.EvalCount) < 0 || r.EvalDuration < 0 || nativeCount(r.PromptEvalCount) < 0 || r.PromptEvalDuration < 0 {
		return errors.New("ollama chat response contains a negative metric")
	}
	return nil
}

// ---------------------------------------------------------------- inspection

// ErrRemoteExecution rejects explicit Ollama remote execution metadata. An
// endpoint on localhost can still delegate inference to a remote service.
// Missing markers are not independent proof that execution stayed local.
var ErrRemoteExecution = errors.New("ollama reports remote execution; local measurement requires a locally served model")

// ErrInvalidRemoteMetadata prevents malformed provenance from being treated
// as an ordinary unavailable-metadata fallback before local measurement.
var ErrInvalidRemoteMetadata = errors.New("ollama remote execution metadata is malformed")

// ErrUnverifiedLocalExecution marks an owned execution whose process, listener
// or placement cannot be verified. It does not assert execution was remote.
var ErrUnverifiedLocalExecution = errors.New("local execution ownership is no longer verified")

// IsLocalityError identifies failures that disqualify local measurement.
// Malformed metadata is uncertainty, not proof of remote execution.
func IsLocalityError(err error) bool {
	return errors.Is(err, ErrRemoteExecution) || errors.Is(err, ErrInvalidRemoteMetadata) || errors.Is(err, ErrUnverifiedLocalExecution)
}

func remoteExecution(model, host string) bool { return model != "" || host != "" }

// The JSON decoder accepts case aliases for struct keys. Retain a positive
// marker if another spelling appears later with an empty value. This parser
// runs only for present marker fields, not for ordinary local token chunks.
type remoteMarker string

func (m *remoteMarker) UnmarshalJSON(data []byte) error {
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidRemoteMetadata, err)
	}
	if *m == "" {
		*m = remoteMarker(value)
	}
	return nil
}

type ModelInfo struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Digest string `json:"digest,omitempty"`
	// RemoteModel and RemoteHost preserve runtime assertions even in a mixed
	// inventory. Either marker disqualifies local measurement of that entry.
	RemoteModel string `json:"remote_model,omitempty"`
	RemoteHost  string `json:"remote_host,omitempty"`
	// ReportedDigest is an untrusted server assertion that requires an
	// independent backend-specific verifier before it can become Digest.
	ReportedDigest string   `json:"reported_digest,omitempty"`
	Capabilities   []string `json:"capabilities"`
	// Path is a local GGUF path when the runtime exposes one (llama-server
	// /props model_path). Ollama has no such field, so Show recovers it from
	// the generated modelfile's FROM line.
	Path string `json:"path,omitempty"`
	// Modelfile is Ollama's generated recipe for the tag. It is runtime-supplied
	// text and is read only to recover the artifact path.
	Modelfile string `json:"modelfile,omitempty"`
	// Info is GGUF metadata from Ollama /api/show (architecture, expert
	// counts, context length). Absent fields stay missing; callers must not
	// invent them.
	Info map[string]any `json:"model_info,omitempty"`
	// Thinking holds the reasoning controls advertised by Ollama /api/show
	// (added in Ollama v0.34.3). Nil means the field was omitted; callers
	// must not treat absence as "off".
	Thinking *ThinkingControls `json:"thinking,omitempty"`
	Details  struct {
		ParameterSize     string `json:"parameter_size"`
		QuantizationLevel string `json:"quantization_level"`
		Family            string `json:"family"`
		// Format is the runtime's own artifact format, which selects the runner
		// that will serve the model. See ServedByMLX.
		Format string `json:"format,omitempty"`
	} `json:"details"`
}

// safetensorsModelFormat is the artifact format Ollama routes to its MLX
// runner instead of llama-server. Ollama's own test is a single equality
// against this literal, and it treats an absent format as GGUF, so absence
// must not be read as MLX.
const safetensorsModelFormat = "safetensors"

// ServedByMLX reports that this entry will be served by the MLX runner.
//
// The distinction matters wherever a request option must be honored rather
// than merely sent. The MLX runner clamps a requested output reserve to
// whatever remains beside the accepted prompt and reports no field saying it
// did, so a caller that needs a declared reserve to have been respected cannot
// establish it there. It is a different runner, not a worse model.
func (m ModelInfo) ServedByMLX() bool { return m.Details.Format == safetensorsModelFormat }

// IsRemote reports an explicit remote marker, not inferred locality from a
// name, endpoint, file size, or the absence of a marker.
func (m ModelInfo) IsRemote() bool { return remoteExecution(m.RemoteModel, m.RemoteHost) }

func (m *ModelInfo) UnmarshalJSON(data []byte) error {
	// An alias preserves all ordinary metadata and its existing JSON shape.
	// The explicit fields override only the two remote provenance markers.
	type plain ModelInfo
	var info plain
	wire := struct {
		*plain
		RemoteModel remoteMarker `json:"remote_model"`
		RemoteHost  remoteMarker `json:"remote_host"`
	}{plain: &info}
	err := json.Unmarshal(data, &wire)
	info.RemoteModel, info.RemoteHost = string(wire.RemoteModel), string(wire.RemoteHost)
	*m = ModelInfo(info)
	return err
}

func (c *Client) Tags(ctx context.Context) ([]ModelInfo, error) {
	cctx, cancel := context.WithTimeout(ctx, controlPlaneTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, c.BaseURL+"/api/tags", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nativeHTTPError(resp)
	}
	var r struct {
		Models []ModelInfo `json:"models"`
	}
	if err := decodeBoundedJSON(resp.Body, &r); err != nil {
		return nil, err
	}
	if r.Models == nil {
		return nil, errors.New("ollama tags response is missing the models array")
	}
	seen := make(map[string]bool, len(r.Models))
	for _, model := range r.Models {
		if model.Name == "" || strings.TrimSpace(model.Name) != model.Name {
			return nil, fmt.Errorf("ollama tags response contains an invalid model name %q", model.Name)
		}
		if seen[model.Name] {
			return nil, fmt.Errorf("ollama tags response contains duplicate model name %q", model.Name)
		}
		seen[model.Name] = true
		if model.Size < 0 {
			return nil, fmt.Errorf("ollama model %q has a negative size", model.Name)
		}
		if model.Digest != strings.TrimSpace(model.Digest) {
			return nil, fmt.Errorf("ollama model %q has an invalid digest", model.Name)
		}
	}
	return r.Models, nil
}

// Show returns capabilities for one model. `capabilities` is authoritative for
// whether a model supports thinking/tools/vision -- far better than matching on
// name prefixes, which mistakes qwen3-coder (instruct) for a thinking model.
func (c *Client) Show(ctx context.Context, model string) (ModelInfo, error) {
	cctx, cancel := context.WithTimeout(ctx, controlPlaneTimeout)
	defer cancel()
	resp, err := c.post(cctx, "/api/show", map[string]string{"model": model})
	if err != nil {
		return ModelInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ModelInfo{}, nativeHTTPError(resp)
	}
	var mi ModelInfo
	err = decodeBoundedJSON(resp.Body, &mi)
	if err == nil && mi.Size < 0 {
		err = fmt.Errorf("ollama model %q has a negative size", model)
	}
	mi.Name = model
	if err == nil && mi.Path == "" {
		mi.Path = blobPathFromModelfile(mi.Modelfile)
	}
	return mi, err
}

// blobPathFromModelfile recovers the artifact backing an Ollama tag.
//
// /api/show has no path field, but model_info is a projection of the GGUF and
// omits keys the file carries: current hybrid artifacts come back with a null
// head_count_kv, which is the difference between sizing a cache and refusing
// to. The generated modelfile names the blob in its FROM line, and reading the
// file directly is strictly better evidence than a projection of it.
//
// The modelfile is runtime-supplied text, so only an existing regular file is
// returned, and the caller that opens it decides whether it is really a GGUF.
func blobPathFromModelfile(modelfile string) string {
	for line := range strings.SplitSeq(modelfile, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			continue
		}
		rest, ok := strings.CutPrefix(line, "FROM ")
		if !ok {
			continue
		}
		candidate := strings.Trim(strings.TrimSpace(rest), `"`)
		if candidate == "" {
			continue
		}
		// Only an existing regular file is offered. Whether it really is a
		// GGUF is settled by the caller that opens it, which keeps this
		// adapter free of the fit layer.
		if st, err := os.Stat(candidate); err != nil || st.IsDir() || !st.Mode().IsRegular() {
			continue
		}
		return candidate
	}
	return ""
}

type RunningModel struct {
	Name          string `json:"name"`
	Digest        string `json:"digest,omitempty"`
	Size          int64  `json:"size"`
	SizeVRAM      int64  `json:"size_vram"`
	ContextLength int    `json:"context_length,omitempty"`
	ExpiresAt     string `json:"expires_at"`
}

// ContradictsArtifact reports a CPU-only allocation smaller than the artifact
// it is said to hold. Ollama 0.35.0 returned such sizes for a model whose
// serving process held more than its artifact. Unknown sizes and any offload
// stay outside this check, because host mapping can lower those totals.
func (m RunningModel) ContradictsArtifact(artifactBytes int64) bool {
	return artifactBytes > 0 && m.Size > 0 && m.SizeVRAM == 0 && m.Size < artifactBytes
}

func (c *Client) PS(ctx context.Context) ([]RunningModel, error) {
	cctx, cancel := context.WithTimeout(ctx, controlPlaneTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, c.BaseURL+"/api/ps", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nativeHTTPError(resp)
	}
	var r struct {
		Models []RunningModel `json:"models"`
	}
	if err := decodeBoundedJSON(resp.Body, &r); err != nil {
		return nil, err
	}
	if r.Models == nil {
		return nil, errors.New("ollama ps response is missing the models array")
	}
	seen := make(map[string]bool, len(r.Models))
	for _, model := range r.Models {
		if model.Name == "" || strings.TrimSpace(model.Name) != model.Name {
			return nil, fmt.Errorf("ollama ps response contains an invalid model name %q", model.Name)
		}
		if seen[model.Name] {
			return nil, fmt.Errorf("ollama ps response contains duplicate, ambiguous model name %q", model.Name)
		}
		seen[model.Name] = true
		if model.Size < 0 || model.SizeVRAM < 0 || model.ContextLength < 0 {
			return nil, fmt.Errorf("ollama resident model %q contains a negative size or context", model.Name)
		}
		if model.SizeVRAM > model.Size {
			return nil, fmt.Errorf("ollama resident model %q reports GPU bytes larger than total bytes", model.Name)
		}
	}
	return r.Models, nil
}

// EffectiveContext reads the context allocation reported for the exact model
// currently loaded by Ollama. Older servers omit context_length; that is an
// unavailable observation, not zero context and not the requested value.
func (c *Client) EffectiveContext(ctx context.Context, model string) (int, bool, error) {
	model = strings.TrimSpace(model)
	if model == "" {
		return 0, false, errors.New("effective context requires a resolved model name")
	}
	running, err := c.Resident(ctx)
	if err != nil {
		return 0, false, err
	}
	var match *RunningModel
	for i := range running {
		if running[i].Name != model {
			continue
		}
		if match != nil {
			return 0, false, fmt.Errorf("effective context is ambiguous for model %q", model)
		}
		match = &running[i]
	}
	if match == nil || match.ContextLength == 0 {
		return 0, false, nil
	}
	if match.ContextLength < 0 {
		return 0, false, fmt.Errorf("ollama reported a negative context length for model %q", model)
	}
	return match.ContextLength, true, nil
}

// Resident reports models that are actually still loaded.
//
// A model whose expires_at is in the past has been unloaded but may still
// appear in /api/ps for a moment. Treating that as "still resident" makes
// StopAll spin until it times out on a model that is already gone.
func (c *Client) Resident(ctx context.Context) ([]RunningModel, error) {
	all, err := c.PS(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	var live []RunningModel
	for _, m := range all {
		if m.ExpiresAt != "" {
			if t, err := time.Parse(time.RFC3339, m.ExpiresAt); err == nil && t.Before(now) {
				continue // expired, just not yet reaped from the listing
			}
		}
		live = append(live, m)
	}
	return live, nil
}

// StopAll unloads every resident model and returns any that would not go.
//
// One model resident at a time is non-negotiable between phases: concurrent
// models contaminated timings badly enough to invalidate an entire eval run.
// Callers should WARN and record leftovers rather than abort -- data marked as
// possibly contaminated beats data silently trusted, and beats no data at all.
func (c *Client) StopAll(ctx context.Context) ([]string, error) {
	cctx, cancel := context.WithTimeout(ctx, controlPlaneTimeout)
	defer cancel()
	for range 8 {
		live, err := c.Resident(cctx)
		if err != nil {
			return nil, err
		}
		if len(live) == 0 {
			return nil, nil
		}
		for _, m := range live {
			resp, err := c.post(cctx, "/api/generate", map[string]any{
				"model": m.Name, "prompt": "", "keep_alive": 0,
			})
			if err == nil {
				resp.Body.Close()
			}
		}
		select {
		case <-cctx.Done():
			return nil, cctx.Err()
		case <-time.After(1500 * time.Millisecond):
		}
	}
	live, err := c.Resident(cctx)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, m := range live {
		names = append(names, m.Name)
	}
	return names, nil
}

func (c *Client) Name() string { return "ollama" }
func (c *Client) URL() string  { return c.BaseURL }

// Accel reads the last library= from a log file the listening process still
// has open. There is no HTTP field for the compute backend. The default
// server log is not that file: it rotates, and a sample of it can name a
// backend the process answering this client is not using.
func (c *Client) Accel(ctx context.Context) string {
	if err := ctx.Err(); err != nil {
		return ""
	}
	paths, err := openLogsForAccel(c.BaseURL)
	if err != nil {
		return serviceLibrary(c.BaseURL)
	}
	if len(paths) == 0 {
		return ""
	}
	return libraryFromOpenLogs(paths)
}

// Pull downloads a model, streaming progress lines. Ollama pulls GGUFs
// straight from Hugging Face when the name is hf.co/{user}/{repo}[:quant],
// so "point fitr at an HF link" is this plus name normalization.
func (c *Client) Pull(ctx context.Context, model string, progress func(status string, pct int)) error {
	resp, err := c.post(ctx, "/api/pull", map[string]any{"model": model, "stream": true})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nativeHTTPError(resp)
	}
	return c.readPullStream(resp.Body, progress)
}

type pullFrame struct {
	Status    string `json:"status"`
	Error     string `json:"error"`
	Total     int64  `json:"total"`
	Completed int64  `json:"completed"`
}

type pullStreamState struct {
	totalBytes, frames int
	terminal           bool
	sizeChecked        bool
}

func (c *Client) readPullStream(r io.Reader, progress func(status string, pct int)) error {
	var state pullStreamState
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), maxNativeLine)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		if err := state.accept(c, line, progress); err != nil {
			return err
		}
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("ollama pull stream: %w", err)
	}
	if !state.terminal {
		return errors.New("ollama pull stream ended before a success receipt")
	}
	return nil
}

func (s *pullStreamState) accept(c *Client, line []byte, progress func(status string, pct int)) error {
	s.totalBytes += len(line) + 1
	s.frames++
	if s.totalBytes > maxNativeStream || s.frames > maxNativeFrames {
		return errors.New("ollama pull stream exceeds protocol limits")
	}
	if s.terminal {
		return errors.New("ollama pull stream contains data after the terminal frame")
	}
	var frame pullFrame
	if err := decodeJSONFrame(line, &frame); err != nil {
		return fmt.Errorf("ollama pull frame: %w", err)
	}
	if err := validatePullFrame(frame); err != nil {
		return err
	}
	s.terminal = frame.Status == "success"
	if !s.sizeChecked && frame.Total > 0 {
		s.sizeChecked = true
		if err := c.checkPullRoom(frame.Total); err != nil {
			return err
		}
	}
	reportPullProgress(frame, progress)
	return nil
}

func validatePullFrame(frame pullFrame) error {
	if frame.Error != "" {
		return fmt.Errorf("pull: %s", frame.Error)
	}
	if frame.Total < 0 || frame.Completed < 0 || frame.Total > 0 && frame.Completed > frame.Total {
		return errors.New("ollama pull frame contains invalid progress")
	}
	return nil
}

func reportPullProgress(frame pullFrame, progress func(status string, pct int)) {
	if progress == nil || frame.Status == "" {
		return
	}
	pct := -1
	if frame.Total > 0 {
		pct = int(100 * (float64(frame.Completed) / float64(frame.Total)))
	}
	progress(frame.Status, pct)
}

// modelStoreDir is where the runtime writes weights, which is the volume that
// matters -- not fitr's own results directory, and not the working directory.
func modelStoreDir() string {
	if d := os.Getenv("OLLAMA_MODELS"); d != "" {
		return d
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".ollama", "models")
}

// checkPullRoom refuses a download that would not leave the volume its
// headroom.
//
// fitr had no disk awareness at all: `fitr run <model> --pull` streamed
// gigabytes with no idea how much room was left, and a pasted Hugging Face
// reference pulls without even asking for --pull. A measurement tool that
// bricks the machine it was measuring has not made an honest trade.
//
// An unreadable free-space figure does not block the pull. fitr does not
// invent numbers and must not act on one it failed to read.
func (c *Client) checkPullRoom(want int64) error {
	dir := modelStoreDir()
	if dir == "" || want <= 0 {
		return nil
	}
	// The leaf may not exist yet on a first pull; the volume still answers.
	probe := dir
	for range 4 {
		if _, err := os.Stat(probe); err == nil {
			break
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			return nil
		}
		probe = parent
	}
	readBudget := c.pullBudget
	if readBudget == nil {
		readBudget = diskspace.ReadBudget
	}
	budget := readBudget(probe)
	if budget.Fits(uint64(want)) {
		return nil
	}
	return fmt.Errorf(
		"pull reports %d bytes for this layer; %s has %d bytes free and must leave %d bytes in reserve; "+
			"free space or set OLLAMA_MODELS to a larger volume",
		want, probe, budget.Free, budget.Reserve)
}

// Version observes only the configured server. The CLI selects its own endpoint
// and can print an installed-client version even when no daemon is running;
// neither establishes the identity of the process that served these tokens.
func (c *Client) Version(ctx context.Context) string {
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, reqErr := http.NewRequestWithContext(cctx, http.MethodGet, c.BaseURL+"/api/version", nil)
	if reqErr == nil {
		if resp, err := c.HTTP.Do(req); err == nil {
			defer resp.Body.Close()
			var v struct {
				Version string `json:"version"`
			}
			if resp.StatusCode == http.StatusOK && decodeBoundedJSON(resp.Body, &v) == nil && v.Version != "" {
				return v.Version
			}
		}
	}
	return ""
}

func (c *Client) Reachable(ctx context.Context) bool {
	cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, c.BaseURL+"/api/tags", nil)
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
