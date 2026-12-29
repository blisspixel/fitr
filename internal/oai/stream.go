package oai

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"time"

	"github.com/blisspixel/fitr/internal/ollama"
	"github.com/blisspixel/fitr/internal/strictjson"
)

// Protocol limits for bounded OpenAI-compatible SSE chat streams.
const (
	MaxStreamSSELine       = 1 << 20
	MaxStreamSSEEvent      = 2 << 20
	MaxStreamSSEEvents     = 1_000_000
	MaxStreamSSETotal      = 64 << 20
	MaxStreamOutputBytes   = 8 << 20
	MaxStreamToolCalls     = 64
	MaxStreamToolNameBytes = 256
	MaxStreamToolIDBytes   = 256
	MaxStreamToolArgBytes  = 1 << 20
)

// StreamParseOptions configures strict OpenAI SSE chat-completion parsing.
type StreamParseOptions struct {
	Start        time.Time
	RequireUsage bool
	PayloadError func(data []byte) error
}

type chatStreamChunk struct {
	Choices []chatStreamChoice `json:"choices"`
	Usage   *Usage             `json:"usage"`
}

type chatStreamChoice struct {
	FinishReason string          `json:"finish_reason"`
	Delta        chatStreamDelta `json:"delta"`
}

type chatStreamDelta struct {
	Role             string                `json:"role"`
	Content          string                `json:"content"`
	Refusal          string                `json:"refusal"`
	ReasoningContent string                `json:"reasoning_content"`
	ToolCalls        []chatStreamToolDelta `json:"tool_calls"`
}

type chatStreamToolDelta struct {
	Index    *int                     `json:"index"`
	ID       string                   `json:"id"`
	Type     string                   `json:"type"`
	Function *chatStreamToolFuncDelta `json:"function"`
}

type chatStreamToolFuncDelta struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type assembledToolCall struct {
	seen bool
	id   string
	typ  string
	name strings.Builder
	args strings.Builder
}

type chatSSEAccumulator struct {
	opts             StreamParseOptions
	role             string
	content          strings.Builder
	refusal          strings.Builder
	reasoning        strings.Builder
	tools            map[int]*assembledToolCall
	maxToolIndex     int
	totalToolArgSize int
	ttft             float64
	lastTok          time.Time
	usagePrompt      int
	usageCompletion  int
	reasoningTokens  *int
	finish           string
	seenUsage        bool
	seenDone         bool
	eventData        []string
	eventBytes       int
	eventCount       int
	totalBytes       int
}

// ParseChatSSEStream strictly decodes a bounded OpenAI-compatible
// /v1/chat/completions SSE response, reassembling delta.tool_calls by index
// without repairing malformed or truncated tool arguments.
func ParseChatSSEStream(r io.Reader, opts StreamParseOptions) (ollama.Message, ollama.Metrics, error) {
	if opts.Start.IsZero() {
		opts.Start = time.Now()
	}
	acc := chatSSEAccumulator{
		opts:         opts,
		maxToolIndex: -1,
	}
	if err := acc.read(r); err != nil {
		return ollama.Message{}, ollama.Metrics{}, err
	}
	return acc.finalize()
}

func (a *chatSSEAccumulator) read(r io.Reader) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), MaxStreamSSELine)
	for scanner.Scan() {
		if err := a.consumeLine(strings.TrimSuffix(scanner.Text(), "\r")); err != nil {
			return err
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read chat SSE stream: %w", err)
	}
	return a.dispatch()
}

func (a *chatSSEAccumulator) consumeLine(line string) error {
	a.totalBytes += len(line) + 1
	if a.totalBytes > MaxStreamSSETotal {
		return fmt.Errorf("chat SSE stream exceeds %d bytes", MaxStreamSSETotal)
	}
	if line == "" {
		return a.dispatch()
	}
	if strings.HasPrefix(line, ":") {
		return nil
	}
	field, value, ok := strings.Cut(line, ":")
	if !ok || field != "data" {
		return nil
	}
	value = strings.TrimPrefix(value, " ")
	nextBytes := a.eventBytes + len(value)
	if len(a.eventData) > 0 {
		nextBytes++
	}
	if nextBytes > MaxStreamSSEEvent {
		return fmt.Errorf("chat SSE event exceeds %d bytes", MaxStreamSSEEvent)
	}
	a.eventData = append(a.eventData, value)
	a.eventBytes = nextBytes
	return nil
}

func (a *chatSSEAccumulator) dispatch() error {
	if len(a.eventData) == 0 {
		return nil
	}
	a.eventCount++
	if a.eventCount > MaxStreamSSEEvents {
		return fmt.Errorf("chat SSE event count exceeds %d", MaxStreamSSEEvents)
	}
	data := []byte(strings.Join(a.eventData, "\n"))
	a.eventData = a.eventData[:0]
	a.eventBytes = 0
	if a.seenDone {
		return errors.New("chat SSE stream contains data after [DONE]")
	}
	if bytes.Equal(bytes.TrimSpace(data), []byte("[DONE]")) {
		a.seenDone = true
		return nil
	}
	if a.opts.PayloadError != nil {
		if apiErr := a.opts.PayloadError(data); apiErr != nil {
			return apiErr
		}
	}
	var chunk chatStreamChunk
	if err := strictjson.Unmarshal(data, &chunk); err != nil {
		return fmt.Errorf("decode chat SSE chunk: %w", err)
	}
	if len(chunk.Choices) > 1 {
		return fmt.Errorf("chat SSE chunk contains %d choices, want at most one", len(chunk.Choices))
	}
	if len(chunk.Choices) == 1 {
		if err := a.applyChoice(chunk.Choices[0]); err != nil {
			return err
		}
	}
	return a.addUsage(chunk.Usage)
}

func (a *chatSSEAccumulator) applyChoice(ch chatStreamChoice) error {
	if err := a.addRole(ch.Delta.Role); err != nil {
		return err
	}
	if err := a.addOutput(&a.content, ch.Delta.Content); err != nil {
		return err
	}
	if err := a.addOutput(&a.refusal, ch.Delta.Refusal); err != nil {
		return err
	}
	if err := a.addOutput(&a.reasoning, ch.Delta.ReasoningContent); err != nil {
		return err
	}
	for _, tc := range ch.Delta.ToolCalls {
		if err := a.addToolDelta(tc); err != nil {
			return err
		}
	}
	return a.addFinishReason(ch.FinishReason)
}

func (a *chatSSEAccumulator) addRole(role string) error {
	if role == "" {
		return nil
	}
	if role != "assistant" {
		return fmt.Errorf("chat SSE delta has role %q, want assistant", role)
	}
	a.role = role
	return nil
}

func (a *chatSSEAccumulator) addOutput(dst *strings.Builder, chunk string) error {
	if chunk == "" {
		return nil
	}
	used := a.content.Len() + a.refusal.Len() + a.reasoning.Len()
	if len(chunk) > MaxStreamOutputBytes-used {
		return fmt.Errorf("chat SSE generated output exceeds %d bytes", MaxStreamOutputBytes)
	}
	a.markToken()
	dst.WriteString(chunk)
	return nil
}

func (a *chatSSEAccumulator) markToken() {
	now := time.Now()
	if a.ttft == 0 {
		a.ttft = now.Sub(a.opts.Start).Seconds()
	}
	a.lastTok = now
}

func (a *chatSSEAccumulator) addToolDelta(delta chatStreamToolDelta) error {
	if delta.Index == nil {
		return errors.New("chat SSE tool_call delta is missing required index")
	}
	idx := *delta.Index
	if idx < 0 || idx >= MaxStreamToolCalls {
		return fmt.Errorf("chat SSE tool_call index %d out of bounds [0, %d)", idx, MaxStreamToolCalls)
	}
	if a.tools == nil {
		a.tools = make(map[int]*assembledToolCall)
	}
	slot, ok := a.tools[idx]
	if !ok {
		slot = &assembledToolCall{seen: true}
		a.tools[idx] = slot
		if idx > a.maxToolIndex {
			a.maxToolIndex = idx
		}
	}
	if err := a.applyToolMeta(slot, idx, delta.ID, delta.Type); err != nil {
		return err
	}
	if delta.Function != nil {
		if err := a.applyToolFunction(slot, idx, delta.Function); err != nil {
			return err
		}
	}
	return nil
}

func (a *chatSSEAccumulator) applyToolMeta(slot *assembledToolCall, idx int, id, typ string) error {
	if typ != "" {
		if typ != "function" {
			return fmt.Errorf("chat SSE tool_call[%d] has unsupported type %q", idx, typ)
		}
		slot.typ = typ
	}
	if id != "" {
		if len(id) > MaxStreamToolIDBytes {
			return fmt.Errorf("chat SSE tool_call[%d] id exceeds %d bytes", idx, MaxStreamToolIDBytes)
		}
		if slot.id != "" && slot.id != id {
			return fmt.Errorf("chat SSE tool_call[%d] has conflicting id", idx)
		}
		slot.id = id
	}
	return nil
}

func (a *chatSSEAccumulator) applyToolFunction(slot *assembledToolCall, idx int, fn *chatStreamToolFuncDelta) error {
	if fn.Name != "" {
		if len(fn.Name) > MaxStreamToolNameBytes-slot.name.Len() {
			return fmt.Errorf("chat SSE tool_call[%d] name exceeds %d bytes", idx, MaxStreamToolNameBytes)
		}
		a.markToken()
		slot.name.WriteString(fn.Name)
	}
	if fn.Arguments != "" {
		if len(fn.Arguments) > MaxStreamToolArgBytes-a.totalToolArgSize {
			return fmt.Errorf("chat SSE tool_call arguments exceed %d bytes", MaxStreamToolArgBytes)
		}
		a.markToken()
		slot.args.WriteString(fn.Arguments)
		a.totalToolArgSize += len(fn.Arguments)
	}
	return nil
}

func (a *chatSSEAccumulator) addFinishReason(finish string) error {
	if finish == "" {
		return nil
	}
	if a.finish != "" && a.finish != finish {
		return fmt.Errorf("chat SSE conflicting finish reasons %q and %q", a.finish, finish)
	}
	a.finish = finish
	return nil
}

func (a *chatSSEAccumulator) addUsage(usage *Usage) error {
	if usage == nil {
		return nil
	}
	if usage.PromptTokens < 0 || usage.CompletionTokens < 0 {
		return errors.New("chat SSE response contains negative token usage")
	}
	reasoningTokens, err := ParseReasoningTokens(usage.CompletionTokensDetails)
	if err != nil {
		return fmt.Errorf("chat SSE: %w", err)
	}
	if a.seenUsage && (a.usagePrompt != usage.PromptTokens ||
		a.usageCompletion != usage.CompletionTokens ||
		!equalIntPtr(a.reasoningTokens, reasoningTokens)) {
		return errors.New("chat SSE conflicting usage receipts")
	}
	a.seenUsage = true
	a.usagePrompt = usage.PromptTokens
	a.usageCompletion = usage.CompletionTokens
	a.reasoningTokens = reasoningTokens
	return nil
}

func equalIntPtr(a, b *int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func (a *chatSSEAccumulator) finalize() (ollama.Message, ollama.Metrics, error) {
	if !a.seenDone {
		return ollama.Message{}, ollama.Metrics{}, errors.New("chat SSE stream ended before [DONE]")
	}
	if a.finish == "" {
		return ollama.Message{}, ollama.Metrics{}, errors.New("chat SSE stream ended without a finish reason")
	}
	if a.opts.RequireUsage && !a.seenUsage {
		return ollama.Message{}, ollama.Metrics{}, errors.New("chat SSE stream ended without requested usage")
	}
	wireMsg, err := a.buildWireMessage()
	if err != nil {
		return ollama.Message{}, ollama.Metrics{}, err
	}
	msg := ToMessage(wireMsg)
	m := ollama.Metrics{
		TTFTSeconds:     roundMetric(a.ttft, 3),
		WallSeconds:     roundMetric(time.Since(a.opts.Start).Seconds(), 2),
		EvalCount:       a.usageCompletion,
		PromptTokens:    a.usagePrompt,
		DoneReason:      a.finish,
		ExplicitRefusal: a.refusal.Len() > 0,
		Truncated:       a.finish == "length",
		ReasoningTokens: a.reasoningTokens,
		ThinkingText:    msg.Thinking,
		ClientDerived:   true,
	}
	if msg.Thinking != "" {
		m.ThinkingChars = len(msg.Thinking)
	}
	if decode := a.lastTok.Sub(a.opts.Start).Seconds() - a.ttft; decode > 0 && a.usageCompletion > 1 {
		m.DecodeTPS = roundMetric(float64(a.usageCompletion-1)/decode, 2)
	}
	if a.ttft > 0 && a.usagePrompt > 0 {
		m.PrefillTPS = roundMetric(float64(a.usagePrompt)/a.ttft, 2)
	}
	return msg, m, nil
}

func (a *chatSSEAccumulator) buildWireMessage() (Message, error) {
	role := a.role
	if role == "" {
		role = "assistant"
	}
	wire := Message{
		Role:             role,
		Content:          a.content.String(),
		Refusal:          a.refusal.String(),
		ReasoningContent: a.reasoning.String(),
	}
	if a.maxToolIndex < 0 {
		return wire, nil
	}
	wire.ToolCalls = make([]ToolCall, 0, a.maxToolIndex+1)
	for idx := range a.maxToolIndex + 1 {
		slot, ok := a.tools[idx]
		if !ok || !slot.seen {
			return Message{}, fmt.Errorf("chat SSE tool_call index %d missing (dropped stream frame)", idx)
		}
		typ := slot.typ
		if typ == "" {
			typ = "function"
		}
		var tc ToolCall
		tc.ID = slot.id
		tc.Type = typ
		tc.Function.Name = slot.name.String()
		tc.Function.Arguments = slot.args.String()
		wire.ToolCalls = append(wire.ToolCalls, tc)
	}
	return wire, nil
}

func roundMetric(v float64, places int) float64 {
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
