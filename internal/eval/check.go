// Check tasks: generated, harness-graded, no interpreter needed.
//
// A check is the scalable half of the battery. The classic tasks (code_write,
// tools, agentic...) each have bespoke runners; a check is one shape - generate
// an instance from a seed, prompt the model once, grade the reply in pure Go -
// so adding a task is adding a JSON file, and user tasks ride the same loader.
package eval

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/blisspixel/fitr/internal/boundedio"
	"github.com/blisspixel/fitr/internal/llm"
	"github.com/blisspixel/fitr/internal/ollama"
	"github.com/blisspixel/fitr/internal/score"
	"github.com/blisspixel/fitr/internal/strictjson"
)

const maxUserCheckBytes = 1 << 20
const maxUserChecks = 1024

// Needs a check may feed. A user task defaults to the user_tasks pool but may
// opt into a built-in pool - the built-ins are defaults, the user's work is
// the point.
var checkNeeds = map[string]bool{
	"structured_output": true, "instruction_precision": true,
	"reasoning": true, "user_tasks": true,
	// tool_calling and tool_restraint are pooled generated families that run
	// through the real tool channel. They are separate needs because they fail
	// separately: a model can emit flawless JSON on demand and never once put a
	// call in the tool channel, and it can call correctly when asked and also
	// call on questions no tool can answer.
	"tool_calling": true, "tool_restraint": true,
}

var executableUserTaskKinds = map[string]bool{
	"execute":   true,
	"exec":      true,
	"shell":     true,
	"tool":      true,
	"tools":     true,
	"tool_loop": true,
	"agentic":   true,
}

// These are top-level fields from executable task specifications. Params are
// deliberately not scanned recursively: generated check families own that
// data, and a check may legitimately grade JSON containing names such as
// "command" or "files". No params value is ever interpreted as an executor.
var executableUserTaskFields = []string{
	"runner",
	"command",
	"shell",
	"entry",
	"files",
	"editable_files",
	"extract",
	"pass_if_stdout_contains",
	"tools",
	"verify",
}

type CheckSpec struct {
	ID         string         `json:"id"`
	Kind       string         `json:"kind"` // "check"
	Why        string         `json:"why"`
	Need       string         `json:"need"`
	Family     string         `json:"family"`
	Params     map[string]any `json:"params,omitempty"`
	NumPredict int            `json:"num_predict"`
	// Accept and Reject are optional self-test examples on user tasks. They are
	// graded at load time and stripped afterward so user examples never enter
	// receipts, exports, or runtime prompts.
	Accept []string `json:"accept,omitempty"`
	Reject []string `json:"reject,omitempty"`

	// Origin is "builtin" or "user"; set by the loader, never by the file.
	Origin string `json:"-"`
}

// ValidateCheck rejects a malformed check before anything runs. Same principle
// as LoadSpec: silently running a partial battery would produce a scorecard
// that looks complete and is not.
func ValidateCheck(cs CheckSpec) error {
	switch {
	case cs.ID == "":
		return errors.New("check has no id")
	case cs.Kind != "check":
		return fmt.Errorf("check %s: kind must be \"check\", got %q", cs.ID, cs.Kind)
	case !FamilyKnown(cs.Family):
		return fmt.Errorf("check %s: unknown family %q", cs.ID, cs.Family)
	case !checkNeeds[cs.Need]:
		return fmt.Errorf("check %s: need must be one of structured_output, "+
			"instruction_precision, reasoning, tool_calling, tool_restraint, "+
			"user_tasks; got %q", cs.ID, cs.Need)
	case cs.NumPredict <= 0:
		return fmt.Errorf("check %s: num_predict must be positive", cs.ID)
	}
	// Count knobs are drawn from fixed pools, so a task asking for more rows
	// than exist is not satisfiable. Say so at load: silently clamping would
	// run a task the file did not describe.
	if limit, ok := familyDrawLimit(cs.Family); ok {
		if rows, present := cs.Params["rows"]; present {
			n := pInt(cs.Params, "rows", 0)
			if n < 1 || n > limit {
				return fmt.Errorf("check %s: params.rows must be between 1 and %d, got %v",
					cs.ID, limit, rows)
			}
		}
	}
	if cs.Family == "static" {
		if pString(cs.Params, "prompt", "") == "" {
			return fmt.Errorf("check %s: static family needs params.prompt", cs.ID)
		}
		g, _ := cs.Params["grader"].(map[string]any)
		switch pString(g, "type", "") {
		case "exact", "contains", "regex", "json_object", "number":
		default:
			return fmt.Errorf("check %s: grader.type must be one of exact, contains, "+
				"regex, json_object, number", cs.ID)
		}
	}
	return nil
}

// InstanceSeed derives the per-instance RNG seed. It folds in the run ID and
// the repeat index so every repeat is a fresh instantiation (an independent
// trial, not a re-measurement of one memorable string), while staying
// recordable: the seed is saved with the outcome, so any instance can be
// regenerated exactly.
func InstanceSeed(runID, taskID string, rep int) uint64 {
	h := fnv.New64a()
	fmt.Fprintf(h, "%s|%s|%d", runID, taskID, rep)
	return h.Sum64()
}

// Generate materializes the instance a seed names.
func Generate(cs CheckSpec, seed uint64) Instance {
	rng := rand.New(rand.NewPCG(seed, 0x9E3779B97F4A7C15))
	return families[cs.Family](cs.Params, rng)
}

type CheckOutcome struct {
	TaskID    string  `json:"task"`
	Family    string  `json:"family"`
	Need      string  `json:"need"`
	Origin    string  `json:"origin"`
	Seed      uint64  `json:"seed"`
	Pass      bool    `json:"pass"`
	Outcome   Outcome `json:"outcome,omitempty"`
	Detail    string  `json:"detail"`
	Truncated bool    `json:"truncated,omitempty"`
	// Diagnosis is recorded only for a graded fail. The prompt and the reply
	// stay out of the record. Empty fields stay omitted so older signed
	// payloads keep their bytes.
	InputSHA256     string `json:"input_sha256,omitempty"`
	CanonicalSHA256 string `json:"canonical_sha256,omitempty"`
	ParserOutcome   string `json:"parser_outcome,omitempty"`
	FailingField    string `json:"failing_field,omitempty"`
	Verifier        string `json:"verifier,omitempty"`
	RawRetained     bool   `json:"raw_retained,omitempty"`
	// Reasoning fields preserve observed reasoning-channel accounting and
	// budget/loop failure dispositions without keeping raw model text. Empty or
	// nil fields stay omitted so signed historical payloads keep exact bytes.
	ReasoningDisposition string            `json:"reasoning_disposition,omitempty"`
	ReasoningTokens      *int              `json:"reasoning_tokens,omitempty"`
	ThinkingChars        int               `json:"thinking_chars,omitempty"`
	ThinkingRepetition   *score.Repetition `json:"thinking_repetition,omitempty"`
}

// RunCheck generates the instance, prompts the model once, and grades the
// reply in pure Go. Pass/fail is programmatic, never a model's opinion.
func RunCheck(ctx context.Context, c llm.Backend, model string, cs CheckSpec, seed uint64) (CheckOutcome, error) {
	out := CheckOutcome{TaskID: cs.ID, Family: cs.Family, Need: cs.Need, Origin: cs.Origin, Seed: seed}
	inst := Generate(cs, seed)
	samp := ollama.Deterministic(cs.NumPredict, numCtx(ctx))
	if inst.UsesToolChannel() {
		return runToolChannelCheck(ctx, c, model, cs, out, inst, samp)
	}
	text, m, err := c.Generate(ctx, model, inst.Prompt, samp)
	if err != nil {
		out.Outcome = OutcomeError
		return out, failure(FailureTransport, cs.ID+".generate", err)
	}
	out.Pass, out.Detail = inst.Grade(text)
	finalizeCheckOutcome(&out, text, inst.Prompt, inst.Canon, m, false)
	return out, nil
}

// runToolChannelCheck runs one trial as a tool-enabled chat turn.
//
// A transport error here is a transport error, exactly as in the text path: it
// returns FailureTransport so the caller can abandon rather than record a
// failure the model did not commit. What this must NOT do is treat "the
// runtime returned no tool calls" as an error -- that is the single most
// informative outcome this family produces, and the grader classifies it.
func runToolChannelCheck(ctx context.Context, c llm.Backend, model string, cs CheckSpec,
	out CheckOutcome, inst Instance, samp ollama.Sampling,
) (CheckOutcome, error) {
	msgs := []ollama.Message{{Role: "user", Content: inst.Prompt}}
	msg, m, err := c.Chat(ctx, model, msgs, inst.Tools, samp)
	if err != nil {
		// A runtime refusing the request because this model has no tool support
		// is a capability fact, not a fault. Returning a transport failure here
		// would abandon the whole run -- discarding every completed measurement
		// -- for a model that is simply text-only, which is the same shape as
		// the transport bug that once cost three batteries.
		if declinesTools(err) {
			out.Outcome = OutcomeSkipped
			out.Detail = "runtime reports this model does not support tools"
			return out, nil
		}
		out.Outcome = OutcomeError
		return out, failure(FailureTransport, cs.ID+".chat", err)
	}
	out.Pass, out.Detail = inst.GradeCall(msg)
	finalizeCheckOutcome(&out, msg.Content, inst.Prompt, inst.Canon, m, true)
	return out, nil
}

func finalizeCheckOutcome(out *CheckOutcome, visible, prompt, canon string, m ollama.Metrics, toolChannel bool) {
	out.Outcome = outcomeFor(out.Pass)
	out.Truncated = m.Truncated
	if m.ReasoningTokens != nil {
		v := *m.ReasoningTokens
		out.ReasoningTokens = &v
	}
	if m.ThinkingChars > 0 {
		out.ThinkingChars = m.ThinkingChars
	}
	if out.Pass {
		return
	}
	if m.Truncated {
		out.Detail += " (output hit the token cap)"
	}
	diag := ClassifyReasoningFailure(visible, m.ThinkingText, m.Truncated)
	if diag.Disposition != "" {
		out.ReasoningDisposition = diag.Disposition
		if diag.ThinkingChars > out.ThinkingChars {
			out.ThinkingChars = diag.ThinkingChars
		}
		out.ThinkingRepetition = diag.ThinkingRepetition
		if out.Detail == "" {
			out.Detail = diag.Disposition
		} else {
			out.Detail += "; " + diag.Disposition
		}
	}
	noteCheckFailure(out, prompt, canon, toolChannel)
}

// noteCheckFailure records identity for one graded miss. A skip, a transport
// error, and a pass carry no diagnosis. The reply is not stored.
func noteCheckFailure(out *CheckOutcome, prompt, canon string, toolChannel bool) {
	if out == nil || out.Outcome != OutcomeFail {
		return
	}
	sum := sha256.Sum256([]byte(prompt))
	out.InputSHA256 = "sha256:" + hex.EncodeToString(sum[:])
	if canon != "" {
		csum := sha256.Sum256([]byte(canon))
		out.CanonicalSHA256 = "sha256:" + hex.EncodeToString(csum[:])
	}
	out.ParserOutcome, out.FailingField = classifyFailureDetail(out.Detail, toolChannel)
	if out.ReasoningDisposition != "" {
		out.ParserOutcome = out.ReasoningDisposition
		out.FailingField = ""
	}
	out.Verifier = "fitr.eval.grade/v1"
	// Even a known mode can quote a returned value, tool name, unexpected
	// field, or parser error. Retain only the mode and harness-owned field.
	out.Detail = redactedFailureDetail(out.ParserOutcome, out.FailingField)
}

func redactedFailureDetail(parser, field string) string {
	if parser == "" {
		return "failed"
	}
	if field == "" {
		return parser
	}
	return parser + ": " + strconv.Quote(field)
}

func classifyFailureDetail(detail string, toolChannel bool) (string, string) {
	token, rest, ok := strings.Cut(detail, ":")
	token = strings.TrimSpace(token)
	if ok && knownFailureMode(token) {
		switch token {
		case "missing_param", "wrong_type", "wrong_value":
			return token, quotedFailureField(rest)
		default:
			return token, ""
		}
	}
	if knownFailureMode(strings.TrimSpace(detail)) {
		return strings.TrimSpace(detail), ""
	}
	if toolChannel {
		return "tool-channel", ""
	}
	return "text-grade", ""
}

func knownFailureMode(token string) bool {
	switch token {
	case "prose_channel", "no_call", "wrong_name", "extra_calls", "bad_json",
		"missing_param", "wrong_type", "extra_param", "wrong_value":
		return true
	default:
		return false
	}
}

func quotedFailureField(text string) string {
	start := strings.IndexByte(text, '"')
	if start < 0 {
		return ""
	}
	quoted, err := strconv.QuotedPrefix(text[start:])
	if err != nil {
		return ""
	}
	field, err := strconv.Unquote(quoted)
	if err != nil {
		return ""
	}
	return field
}

// declinesTools reports whether a chat error means "this model has no tool
// support" rather than "the call failed".
//
// It matches on message text, which is normally a thing this repo refuses to
// do -- error strings are not a stable contract. It is done here because the
// alternative is worse: the runtimes signal this with a generic HTTP 400, so
// there is no status code or typed error to key on, and mistaking it for a
// transport fault discards an entire completed run. The match is deliberately
// narrow, and a miss degrades to the existing behaviour rather than to a wrong
// answer.
func declinesTools(err error) bool {
	if err == nil || errors.Is(err, ollama.ErrInferenceAdmission) {
		return false
	}
	msg := strings.ToLower(err.Error())
	if !strings.Contains(msg, "tool") {
		return false
	}
	for _, phrase := range []string{
		"does not support tools",
		"does not support tool",
		"doesn't support tools",
		"tools are not supported",
		"tool use is not supported",
		"tool calling is not supported",
		"no tool support",
	} {
		if strings.Contains(msg, phrase) {
			return true
		}
	}
	return false
}

// loadChecks reads every embedded tasks/checks/*.json, validated and sorted by
// id for a stable phase order.
func loadChecks() ([]CheckSpec, error) {
	entries, err := tasksFS.ReadDir("tasks/checks")
	if err != nil {
		return nil, nil //nolint:nilerr // no checks shipped is an empty battery, not an error
	}
	var out []CheckSpec
	ids := map[string]bool{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := tasksFS.ReadFile("tasks/checks/" + e.Name())
		if err != nil {
			return nil, fmt.Errorf("check %s: %w", e.Name(), err)
		}
		var cs CheckSpec
		if err := decodeBuiltinJSON(b, &cs); err != nil {
			return nil, fmt.Errorf("check %s: %w", e.Name(), err)
		}
		cs.Origin = "builtin"
		if err := ValidateCheck(cs); err != nil {
			return nil, err
		}
		if ids[cs.ID] {
			return nil, fmt.Errorf("check id %q appears twice", cs.ID)
		}
		ids[cs.ID] = true
		out = append(out, cs)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// UserTasksDir is where user checks live: $FITR_TASKS, else ~/.fitr/tasks.
func UserTasksDir() string {
	if d := os.Getenv("FITR_TASKS"); d != "" {
		return d
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".fitr", "tasks")
}

func decodeUserCheck(b []byte, into *CheckSpec) error {
	var raw map[string]json.RawMessage
	if err := strictjson.Unmarshal(b, &raw); err != nil {
		return failure(FailureInvalidSpec, "load_user_task", err)
	}
	if raw == nil {
		return failure(FailureInvalidSpec, "load_user_task",
			errors.New("task must be a JSON object"))
	}

	if encodedKind, ok := raw["kind"]; ok {
		var kind string
		if err := json.Unmarshal(encodedKind, &kind); err != nil {
			return failure(FailureInvalidSpec, "load_user_task",
				fmt.Errorf("kind: %w", err))
		}
		if executableUserTaskKinds[strings.ToLower(strings.TrimSpace(kind))] {
			return failure(FailureUnsafeTask, "load_user_task",
				fmt.Errorf("executable task kind %q is disabled for user tasks", kind))
		}
	}
	for _, field := range executableUserTaskFields {
		if _, ok := raw[field]; ok {
			return failure(FailureUnsafeTask, "load_user_task",
				fmt.Errorf("executable field %q is disabled for user tasks", field))
		}
	}

	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return failure(FailureInvalidSpec, "load_user_task", err)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			err = errors.New("content after the JSON object")
		}
		return failure(FailureInvalidSpec, "load_user_task", err)
	}
	return nil
}

// LoadUserChecks reads *.json from dir. A missing directory means no user
// tasks; a malformed file is a hard error with the filename in it - a typo
// that silently dropped your own task would defeat the point of having one.
//
// Security stance: a user task is DECLARATIVE. It can prompt and grade; it
// cannot name an interpreter, write files, or execute anything. Exec-style
// user tasks stay out until they can be sandboxed honestly.
func LoadUserChecks(dir string) ([]CheckSpec, error) {
	if dir == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []CheckSpec
	for _, e := range entries {
		if e.IsDir() || e.Type()&os.ModeSymlink != 0 || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		if len(out) >= maxUserChecks {
			return nil, fmt.Errorf("user task directory exceeds %d JSON files", maxUserChecks)
		}
		p := filepath.Join(dir, e.Name())
		b, err := boundedio.ReadFile(p, maxUserCheckBytes)
		if err != nil {
			return nil, fmt.Errorf("user task %s: %w", p, err)
		}
		var cs CheckSpec
		if err := decodeUserCheck(b, &cs); err != nil {
			return nil, fmt.Errorf("user task %s: %w", p, err)
		}
		if cs.Need == "" {
			cs.Need = "user_tasks"
		}
		cs.Origin = "user"
		if err := ValidateCheck(cs); err != nil {
			return nil, fmt.Errorf("user task %s: %w", p,
				failure(FailureInvalidSpec, "load_user_task", err))
		}
		if err := validateUserCheckExamples(cs); err != nil {
			return nil, fmt.Errorf("user task %s: %w", p,
				failure(FailureInvalidSpec, "load_user_task", err))
		}
		cs.Accept = nil
		cs.Reject = nil
		out = append(out, cs)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

const maxUserCheckExamples = 64

func validateUserCheckExamples(cs CheckSpec) error {
	if len(cs.Accept) == 0 && len(cs.Reject) == 0 {
		return nil
	}
	if len(cs.Accept)+len(cs.Reject) > maxUserCheckExamples {
		return fmt.Errorf("accept+reject examples exceed %d", maxUserCheckExamples)
	}
	inst := Generate(cs, 0)
	for i, ex := range cs.Accept {
		if ok, why := inst.Grade(ex); !ok {
			return fmt.Errorf("accept example %d failed grader: %s", i+1, why)
		}
	}
	for i, ex := range cs.Reject {
		if ok, _ := inst.Grade(ex); ok {
			return fmt.Errorf("reject example %d unexpectedly passed grader", i+1)
		}
	}
	return nil
}

// MergeChecks appends user checks to the built-ins, rejecting id collisions -
// two results under one id would silently pool into the same Wilson interval.
func MergeChecks(builtin, user []CheckSpec) ([]CheckSpec, error) {
	seen := map[string]bool{}
	for _, cs := range builtin {
		seen[cs.ID] = true
	}
	out := append([]CheckSpec(nil), builtin...)
	for _, cs := range user {
		if seen[cs.ID] {
			return nil, fmt.Errorf("user task id %q collides with an existing task", cs.ID)
		}
		seen[cs.ID] = true
		out = append(out, cs)
	}
	return out, nil
}
