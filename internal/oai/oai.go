// Package oai holds the OpenAI chat-completions wire mapping shared by every
// OpenAI-shaped backend (llama-server, LM Studio, vLLM, SGLang...).
//
// Two rules govern the mapping:
//
//  1. reasoning_content and tool_call_id ROUND-TRIP. Dropping either across
//     turns degrades the model and records the loss as the model's failure.
//  2. Malformed tool arguments stay malformed. OpenAI encodes arguments as a
//     string of JSON; a valid one is normalized to the object bytes the
//     harness parses, an invalid one survives as a string so the tool loop
//     COUNTS it instead of laundering it into an empty object.
package oai

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/blisspixel/fitr/internal/ollama"
)

// CompletionTokensDetails carries optional OpenAI-compatible usage breakdowns.
type CompletionTokensDetails struct {
	ReasoningTokens json.RawMessage `json:"reasoning_tokens,omitempty"`
}

// ParseReasoningTokens extracts an explicit non-negative reasoning-token
// count from usage.completion_tokens_details. Absent, null, or wrong-shape JSON
// values remain unmeasured (nil, nil), declared 0 stays non-nil (&0, nil), and
// negative integers return an error.
func ParseReasoningTokens(details *CompletionTokensDetails) (*int, error) {
	if details == nil {
		return nil, nil
	}
	raw := bytes.TrimSpace(details.ReasoningTokens)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return nil, nil
	}
	s, ok := canonicalReasoningIntString(raw)
	if !ok {
		return nil, nil
	}
	return parseNonNegativeReasoningInt(s)
}

func canonicalReasoningIntString(raw []byte) (string, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return "", false
	}
	num, ok := tok.(json.Number)
	if !ok {
		return "", false
	}
	s := num.String()
	if !isCanonicalIntegerToken(s) || s == "-0" {
		return "", false
	}
	return s, true
}

func parseNonNegativeReasoningInt(s string) (*int, error) {
	v, err := strconv.Atoi(s)
	if err == nil {
		if v < 0 {
			return nil, errors.New("negative reasoning_tokens count")
		}
		return &v, nil
	}
	if strings.HasPrefix(s, "-") {
		return nil, errors.New("negative reasoning_tokens count")
	}
	return nil, nil
}

func isCanonicalIntegerToken(s string) bool {
	if s == "" {
		return false
	}
	digits := strings.TrimPrefix(s, "-")
	if digits == "" || strings.ContainsAny(s, ".eE+") {
		return false
	}
	for i := range len(digits) {
		if digits[i] < '0' || digits[i] > '9' {
			return false
		}
	}
	return true
}

// Usage captures OpenAI-compatible token counts with optional reasoning detail.
type Usage struct {
	PromptTokens            int                      `json:"prompt_tokens"`
	CompletionTokens        int                      `json:"completion_tokens"`
	CompletionTokensDetails *CompletionTokensDetails `json:"completion_tokens_details"`
}

type Message struct {
	Role             string     `json:"role"`
	Content          string     `json:"content"`
	Refusal          string     `json:"refusal,omitempty"`
	ReasoningContent string     `json:"reasoning_content,omitempty"`
	Name             string     `json:"name,omitempty"`
	ToolCallID       string     `json:"tool_call_id,omitempty"`
	ToolCalls        []ToolCall `json:"tool_calls,omitempty"`
}

type ToolCall struct {
	ID       string `json:"id,omitempty"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// FromMessages converts harness messages to the OpenAI wire shape.
func FromMessages(msgs []ollama.Message) []Message {
	out := make([]Message, 0, len(msgs))
	for _, m := range msgs {
		om := Message{
			Role: m.Role, Content: m.Content,
			ReasoningContent: m.Thinking,
			ToolCallID:       m.ToolCallID,
		}
		for _, tc := range m.ToolCalls {
			otc := ToolCall{ID: tc.ID, Type: "function"}
			otc.Function.Name = tc.Function.Name
			// OpenAI arguments are a STRING containing JSON; ours may be the
			// object itself.
			var asStr string
			if json.Unmarshal(tc.Function.Arguments, &asStr) == nil {
				otc.Function.Arguments = asStr
			} else {
				otc.Function.Arguments = string(tc.Function.Arguments)
			}
			om.ToolCalls = append(om.ToolCalls, otc)
		}
		out = append(out, om)
	}
	return out
}

// ToMessage converts an OpenAI response message back to the harness shape.
func ToMessage(got Message) ollama.Message {
	content := got.Content
	if got.Refusal != "" {
		content += got.Refusal
	}
	out := ollama.Message{Role: got.Role, Content: content, Thinking: got.ReasoningContent}
	for _, otc := range got.ToolCalls {
		var tc ollama.ToolCall
		tc.ID = otc.ID
		tc.Function.Name = otc.Function.Name
		raw := strings.TrimSpace(otc.Function.Arguments)
		if json.Valid([]byte(raw)) {
			tc.Function.Arguments = json.RawMessage(raw)
		} else {
			quoted, _ := json.Marshal(otc.Function.Arguments)
			tc.Function.Arguments = quoted
		}
		out.ToolCalls = append(out.ToolCalls, tc)
	}
	return out
}

// ChatPayload builds the /v1/chat/completions request body. top_k and
// repeat_penalty are not in the OpenAI spec but are accepted across the local
// ecosystem (llama-server, vLLM, LM Studio, SGLang) - and they are the knobs
// that pin reproducibility, so they are sent.
func ChatPayload(model string, msgs []ollama.Message, tools []ollama.Tool, s ollama.Sampling) map[string]any {
	payload := StrictChatPayload(model, msgs, tools, s)
	payload["top_k"] = s.TopK
	payload["repeat_penalty"] = s.RepeatPenalty
	return payload
}

// StrictChatPayload contains only fields defined by the OpenAI chat
// completions protocol. The generic compatible backend uses this shape so a
// conforming server does not have to tolerate llama.cpp sampler extensions.
func StrictChatPayload(model string, msgs []ollama.Message, tools []ollama.Tool, s ollama.Sampling) map[string]any {
	payload := map[string]any{
		"model": model, "messages": FromMessages(msgs), "stream": false,
		"temperature": s.Temperature, "seed": s.Seed, "max_tokens": s.NumPredict,
	}
	if len(tools) > 0 {
		payload["tools"] = tools
	}
	if s.Format == "json" {
		payload["response_format"] = map[string]string{"type": "json_object"}
	}
	return payload
}

// ChatRouteOptions selects explicit wire fields for an opt-in /v1/chat/completions
// route comparison. Optional controls such as tool_choice, parallel_tool_calls,
// and reasoning_effort are emitted only when explicitly declared.
type ChatRouteOptions struct {
	Stream            bool
	IncludeUsage      bool
	IncludeExtensions bool
	ToolChoice        string
	ParallelToolCalls *bool
	ReasoningEffort   string
}

// StreamedChatPayload builds a /v1/chat/completions request body for a sealed
// route identity. It preserves StrictChatPayload and ChatPayload untouched for
// ordinary non-streamed runs and adds optional route fields only when declared.
func StreamedChatPayload(
	model string, msgs []ollama.Message, tools []ollama.Tool, s ollama.Sampling, opts ChatRouteOptions,
) map[string]any {
	var payload map[string]any
	if opts.IncludeExtensions {
		payload = ChatPayload(model, msgs, tools, s)
	} else {
		payload = StrictChatPayload(model, msgs, tools, s)
	}
	payload["stream"] = opts.Stream
	if opts.Stream && opts.IncludeUsage {
		payload["stream_options"] = map[string]bool{"include_usage": true}
	}
	if opts.ToolChoice != "" {
		payload["tool_choice"] = opts.ToolChoice
	}
	if opts.ParallelToolCalls != nil {
		payload["parallel_tool_calls"] = *opts.ParallelToolCalls
	}
	if opts.ReasoningEffort != "" {
		payload["reasoning_effort"] = opts.ReasoningEffort
	}
	return payload
}
