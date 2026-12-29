package ollama

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	maxChatStreamToolCalls     = 64
	maxChatStreamToolNameBytes = 256
	maxChatStreamToolIDBytes   = 256
	maxChatStreamToolArgBytes  = 1 << 20
)

type streamChatFrame struct {
	Message               streamChatMessage `json:"message"`
	RemoteModel           remoteMarker      `json:"remote_model,omitempty"`
	RemoteHost            remoteMarker      `json:"remote_host,omitempty"`
	Done                  bool              `json:"done"`
	DoneReason            string            `json:"done_reason"`
	EvalCount             *int              `json:"eval_count"`
	EvalDuration          int64             `json:"eval_duration"`
	PromptEvalCount       *int              `json:"prompt_eval_count"`
	PromptEvalCachedCount json.RawMessage   `json:"prompt_eval_cached_count"`
	PromptEvalDuration    int64             `json:"prompt_eval_duration"`
}

type streamChatMessage struct {
	Role      string               `json:"role"`
	Content   string               `json:"content"`
	Thinking  string               `json:"thinking,omitempty"`
	ToolCalls []streamChatToolCall `json:"tool_calls,omitempty"`
}

type streamChatToolCall struct {
	ID       string `json:"id,omitempty"`
	Index    *int   `json:"index,omitempty"`
	Function struct {
		Index     *int            `json:"index,omitempty"`
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	} `json:"function"`
}

type assembledNativeToolCall struct {
	seen      bool
	id        string
	name      strings.Builder
	rawArgs   json.RawMessage
	strArgs   strings.Builder
	hasStrArg bool
}

type chatStreamState struct {
	role             string
	content          strings.Builder
	thinking         strings.Builder
	indexedTools     map[int]*assembledNativeToolCall
	maxToolIndex     int
	unindexedTools   []*assembledNativeToolCall
	totalToolArgSize int
	ttft             float64
	final            streamChatFrame
	totalBytes       int
	frames           int
	terminal         bool
}

// ChatStream sends one turn to Ollama's native /api/chat with "stream": true
// and strictly reassembles NDJSON content, thinking, and tool_calls frames
// without repairing malformed JSON arguments. Ordinary non-streamed runs
// continue to use Chat unchanged.
func (c *Client) ChatStream(ctx context.Context, model string, msgs []Message, tools []Tool, s Sampling) (Message, Metrics, error) {
	if err := c.ContextPolicy.validate(s); err != nil {
		return Message{}, Metrics{}, err
	}
	ctx, cancel, err := c.admitInference(ctx, InferenceRequest{Kind: InferenceChat, Model: model, MaxOutputTokens: s.NumPredict})
	if err != nil {
		return Message{}, Metrics{}, err
	}
	defer cancel()
	started := time.Now()
	msg, metrics, err := c.chatStreamAdmitted(ctx, model, msgs, tools, s)
	observed, observationErr := c.finishInference(ctx, InferenceAttempt{
		Kind: InferenceChat, Model: model, NumCtx: s.NumCtx, MaxOutputTokens: s.NumPredict,
	}, started, metrics)
	if observationErr != nil {
		return Message{}, Metrics{}, observationErr
	}
	if err != nil {
		return msg, metrics, err
	}
	return msg, observed, nil
}

func (c *Client) chatStreamAdmitted(ctx context.Context, model string, msgs []Message, tools []Tool, s Sampling) (Message, Metrics, error) {
	payload := map[string]any{
		"model": model, "messages": msgs, "stream": true,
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
	return ParseChatNDJSONStream(resp.Body, start, c.ContextPolicy, s.NumPredict)
}

// ParseChatNDJSONStream strictly decodes an Ollama /api/chat "stream": true
// NDJSON response with bounded line, frame, output, and tool-call limits.
func ParseChatNDJSONStream(r io.Reader, start time.Time, policy ContextRequestPolicy, outputCap int) (Message, Metrics, error) {
	if start.IsZero() {
		start = time.Now()
	}
	state := chatStreamState{maxToolIndex: -1}
	limited := io.LimitReader(r, maxNativeStream+1)
	sc := bufio.NewScanner(limited)
	sc.Buffer(make([]byte, 0, 64*1024), maxNativeLine)
	for sc.Scan() {
		raw := sc.Bytes()
		state.totalBytes += len(raw) + 1
		if state.totalBytes > maxNativeStream {
			return Message{}, Metrics{}, errors.New("ollama chat stream exceeds protocol limits")
		}
		line := bytes.TrimSpace(raw)
		if len(line) == 0 {
			continue
		}
		if err := state.accept(line, start, policy, outputCap); err != nil {
			return Message{}, Metrics{}, err
		}
	}
	if err := sc.Err(); err != nil {
		return Message{}, Metrics{}, fmt.Errorf("ollama chat stream: %w", err)
	}
	if !state.terminal {
		return Message{}, Metrics{}, errors.New("ollama chat stream ended before a terminal frame")
	}
	return state.finalize(start, policy, outputCap)
}

func (s *chatStreamState) accept(line []byte, start time.Time, policy ContextRequestPolicy, outputCap int) error {
	s.frames++
	if s.frames > maxNativeFrames {
		return errors.New("ollama chat stream exceeds protocol limits")
	}
	var frame streamChatFrame
	err := decodeJSONFrame(line, &frame)
	if remoteExecution(string(frame.RemoteModel), string(frame.RemoteHost)) {
		return ErrRemoteExecution
	}
	if err != nil {
		return fmt.Errorf("ollama chat stream frame: %w", err)
	}
	if err := policy.validateFrameKeys(line); err != nil {
		return err
	}
	if _, err := policy.accounting(frame.PromptEvalCount, frame.EvalCount, frame.PromptEvalCachedCount, outputCap); err != nil {
		return err
	}
	if err := validateStreamChatMetrics(frame); err != nil {
		return err
	}
	if s.terminal {
		return errors.New("ollama chat stream contains data after the terminal frame")
	}
	if err := s.applyMessage(frame.Message, start); err != nil {
		return err
	}
	if frame.Done {
		s.final = frame
		s.terminal = true
	}
	return nil
}

func validateStreamChatMetrics(f streamChatFrame) error {
	if nativeCount(f.EvalCount) < 0 || f.EvalDuration < 0 || nativeCount(f.PromptEvalCount) < 0 || f.PromptEvalDuration < 0 {
		return errors.New("ollama chat stream frame contains a negative metric")
	}
	return nil
}

func (s *chatStreamState) applyMessage(msg streamChatMessage, start time.Time) error {
	if msg.Role != "" {
		if msg.Role != "assistant" {
			return fmt.Errorf("ollama chat stream frame has role %q, want assistant", msg.Role)
		}
		s.role = msg.Role
	}
	if len(msg.Content)+len(msg.Thinking) > maxGeneratedOutput-s.content.Len()-s.thinking.Len() {
		return fmt.Errorf("ollama chat stream generated output exceeds %d bytes", maxGeneratedOutput)
	}
	if (msg.Content != "" || msg.Thinking != "" || len(msg.ToolCalls) > 0) && s.ttft == 0 {
		s.ttft = time.Since(start).Seconds()
	}
	s.content.WriteString(msg.Content)
	s.thinking.WriteString(msg.Thinking)
	for _, tc := range msg.ToolCalls {
		if err := s.addToolCall(tc); err != nil {
			return err
		}
	}
	return nil
}

func (s *chatStreamState) addToolCall(tc streamChatToolCall) error {
	idxPtr, err := resolveNativeToolIndex(tc)
	if err != nil {
		return err
	}
	slot, err := s.selectToolSlot(idxPtr)
	if err != nil {
		return err
	}
	return s.mergeToolCall(slot, tc)
}

func (s *chatStreamState) selectToolSlot(idxPtr *int) (*assembledNativeToolCall, error) {
	if idxPtr == nil {
		if len(s.indexedTools) > 0 {
			return nil, errors.New("ollama chat stream mixes indexed and unindexed tool_calls")
		}
		if len(s.unindexedTools) >= maxChatStreamToolCalls {
			return nil, fmt.Errorf("ollama chat stream tool_calls exceed %d", maxChatStreamToolCalls)
		}
		slot := &assembledNativeToolCall{seen: true}
		s.unindexedTools = append(s.unindexedTools, slot)
		return slot, nil
	}
	if len(s.unindexedTools) > 0 {
		return nil, errors.New("ollama chat stream mixes indexed and unindexed tool_calls")
	}
	idx := *idxPtr
	if idx < 0 || idx >= maxChatStreamToolCalls {
		return nil, fmt.Errorf("ollama chat stream tool_call index %d out of bounds [0, %d)", idx, maxChatStreamToolCalls)
	}
	if s.indexedTools == nil {
		s.indexedTools = make(map[int]*assembledNativeToolCall)
	}
	slot, exists := s.indexedTools[idx]
	if !exists {
		slot = &assembledNativeToolCall{seen: true}
		s.indexedTools[idx] = slot
		if idx > s.maxToolIndex {
			s.maxToolIndex = idx
		}
	}
	return slot, nil
}

func resolveNativeToolIndex(tc streamChatToolCall) (*int, error) {
	if tc.Index != nil && tc.Function.Index != nil && *tc.Index != *tc.Function.Index {
		return nil, errors.New("ollama chat stream tool_call has conflicting index fields")
	}
	if tc.Index != nil {
		return tc.Index, nil
	}
	return tc.Function.Index, nil
}

func (s *chatStreamState) mergeToolCall(slot *assembledNativeToolCall, tc streamChatToolCall) error {
	if tc.ID != "" {
		if len(tc.ID) > maxChatStreamToolIDBytes {
			return fmt.Errorf("ollama chat stream tool_call id exceeds %d bytes", maxChatStreamToolIDBytes)
		}
		if slot.id != "" && slot.id != tc.ID {
			return errors.New("ollama chat stream tool_call has conflicting id")
		}
		slot.id = tc.ID
	}
	if tc.Function.Name != "" {
		if len(tc.Function.Name) > maxChatStreamToolNameBytes-slot.name.Len() {
			return fmt.Errorf("ollama chat stream tool_call name exceeds %d bytes", maxChatStreamToolNameBytes)
		}
		slot.name.WriteString(tc.Function.Name)
	}
	return s.mergeToolArgs(slot, tc.Function.Arguments)
}

func (s *chatStreamState) mergeToolArgs(slot *assembledNativeToolCall, raw json.RawMessage) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	var frag string
	if trimmed[0] == '"' && json.Unmarshal(trimmed, &frag) == nil {
		if len(slot.rawArgs) > 0 {
			return errors.New("ollama chat stream tool_call mixes object and string argument deltas")
		}
		if len(frag) > maxChatStreamToolArgBytes-s.totalToolArgSize {
			return fmt.Errorf("ollama chat stream tool_call arguments exceed %d bytes", maxChatStreamToolArgBytes)
		}
		slot.hasStrArg = true
		slot.strArgs.WriteString(frag)
		s.totalToolArgSize += len(frag)
		return nil
	}
	if slot.hasStrArg || len(slot.rawArgs) > 0 {
		return errors.New("ollama chat stream tool_call has conflicting non-delta arguments")
	}
	if len(trimmed) > maxChatStreamToolArgBytes-s.totalToolArgSize {
		return fmt.Errorf("ollama chat stream tool_call arguments exceed %d bytes", maxChatStreamToolArgBytes)
	}
	slot.rawArgs = append(json.RawMessage(nil), trimmed...)
	s.totalToolArgSize += len(trimmed)
	return nil
}

func (s *chatStreamState) finalize(start time.Time, policy ContextRequestPolicy, outputCap int) (Message, Metrics, error) {
	if s.role != "assistant" {
		return Message{}, Metrics{}, fmt.Errorf("ollama chat stream has role %q, want assistant", s.role)
	}
	calls, err := s.finalizeToolCalls()
	if err != nil {
		return Message{}, Metrics{}, err
	}
	accounting, err := policy.accounting(s.final.PromptEvalCount, s.final.EvalCount, s.final.PromptEvalCachedCount, outputCap)
	if err != nil {
		return Message{}, Metrics{}, err
	}
	msg := Message{
		Role:      s.role,
		Content:   s.content.String(),
		Thinking:  s.thinking.String(),
		ToolCalls: calls,
	}
	m := Metrics{
		TTFTSeconds:       round(s.ttft, 3),
		WallSeconds:       round(time.Since(start).Seconds(), 2),
		EvalCount:         nativeCount(s.final.EvalCount),
		PromptTokens:      nativeCount(s.final.PromptEvalCount),
		DoneReason:        s.final.DoneReason,
		Truncated:         s.final.DoneReason == "length",
		ThinkingText:      msg.Thinking,
		ContextAccounting: accounting,
	}
	if msg.Thinking != "" {
		m.ThinkingChars = len(msg.Thinking)
	}
	if s.final.EvalDuration > 0 {
		m.DecodeTPS = round(float64(nativeCount(s.final.EvalCount))/(float64(s.final.EvalDuration)/1e9), 2)
	}
	if s.final.PromptEvalDuration > 0 {
		m.PrefillTPS = round(float64(nativeCount(s.final.PromptEvalCount))/(float64(s.final.PromptEvalDuration)/1e9), 2)
	}
	return msg, m, nil
}

func (s *chatStreamState) finalizeToolCalls() ([]ToolCall, error) {
	if len(s.unindexedTools) > 0 {
		out := make([]ToolCall, 0, len(s.unindexedTools))
		for _, slot := range s.unindexedTools {
			out = append(out, slot.toToolCall())
		}
		return out, nil
	}
	if s.maxToolIndex < 0 {
		return nil, nil
	}
	out := make([]ToolCall, 0, s.maxToolIndex+1)
	for idx := range s.maxToolIndex + 1 {
		slot, ok := s.indexedTools[idx]
		if !ok || !slot.seen {
			return nil, fmt.Errorf("ollama chat stream tool_call index %d missing (dropped stream frame)", idx)
		}
		out = append(out, slot.toToolCall())
	}
	return out, nil
}

func (slot *assembledNativeToolCall) toToolCall() ToolCall {
	var tc ToolCall
	tc.ID = slot.id
	tc.Function.Name = slot.name.String()
	if slot.hasStrArg {
		raw := strings.TrimSpace(slot.strArgs.String())
		if json.Valid([]byte(raw)) {
			tc.Function.Arguments = json.RawMessage(raw)
		} else {
			quoted, _ := json.Marshal(slot.strArgs.String())
			tc.Function.Arguments = quoted
		}
		return tc
	}
	tc.Function.Arguments = slot.rawArgs
	return tc
}
