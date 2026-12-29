package openaicompat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/blisspixel/fitr/internal/oai"
	"github.com/blisspixel/fitr/internal/ollama"
)

// ChatWithRoute sends one /v1/chat/completions turn using explicit route
// options (streamed SSE or non-streamed JSON, optional tool_choice,
// parallel_tool_calls, and reasoning_effort). Ordinary non-streamed battery
// runs continue to use Chat unchanged.
func (c *Client) ChatWithRoute(
	ctx context.Context, model string, msgs []ollama.Message, tools []ollama.Tool, s ollama.Sampling, opts oai.ChatRouteOptions,
) (ollama.Message, ollama.Metrics, error) {
	if opts.Stream {
		return c.ChatStream(ctx, model, msgs, tools, s, opts)
	}
	start := time.Now()
	payload := oai.StreamedChatPayload(model, msgs, tools, s, opts)
	resp, err := c.post(ctx, "/v1/chat/completions", payload)
	if err != nil {
		return ollama.Message{}, ollama.Metrics{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ollama.Message{}, ollama.Metrics{}, c.responseError(resp)
	}
	return c.decodeChatJSON(resp, start)
}

// ChatStream streams /v1/chat/completions SSE chunks and strictly reassembles
// text, reasoning, and delta.tool_calls by index without repairing malformed
// JSON tool arguments.
func (c *Client) ChatStream(
	ctx context.Context, model string, msgs []ollama.Message, tools []ollama.Tool, s ollama.Sampling, opts oai.ChatRouteOptions,
) (ollama.Message, ollama.Metrics, error) {
	opts.Stream = true
	start := time.Now()
	payload := oai.StreamedChatPayload(model, msgs, tools, s, opts)
	resp, err := c.post(ctx, "/v1/chat/completions", payload)
	if err != nil {
		return ollama.Message{}, ollama.Metrics{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ollama.Message{}, ollama.Metrics{}, c.responseError(resp)
	}
	return c.parseChatSSE(resp.Body, resp.Header, start, opts.IncludeUsage)
}

// ParseChatStreamSSE parses a raw OpenAI-compatible /v1/chat/completions SSE
// body using the same strict, bounded decoder as ChatStream.
func ParseChatStreamSSE(body io.Reader, requireUsage bool) (ollama.Message, ollama.Metrics, error) {
	c := &Client{}
	return c.parseChatSSE(body, make(http.Header), time.Now(), requireUsage)
}

func (c *Client) parseChatSSE(
	body io.Reader, header http.Header, start time.Time, requireUsage bool,
) (ollama.Message, ollama.Metrics, error) {
	return oai.ParseChatSSEStream(body, oai.StreamParseOptions{
		Start:        start,
		RequireUsage: requireUsage,
		PayloadError: func(data []byte) error {
			if apiErr := c.payloadError(data, header); apiErr != nil {
				return apiErr
			}
			return nil
		},
	})
}

func (c *Client) decodeChatJSON(resp *http.Response, start time.Time) (ollama.Message, ollama.Metrics, error) {
	var r struct {
		Error   json.RawMessage `json:"error"`
		Choices []struct {
			Message      oai.Message `json:"message"`
			FinishReason string      `json:"finish_reason"`
		} `json:"choices"`
		Usage oai.Usage `json:"usage"`
	}
	if err := decodeOneJSON(resp.Body, &r); err != nil {
		return ollama.Message{}, ollama.Metrics{}, err
	}
	if len(r.Error) > 0 && string(r.Error) != "null" {
		body := append([]byte(`{"error":`), r.Error...)
		body = append(body, '}')
		return ollama.Message{}, ollama.Metrics{}, c.apiError(http.StatusOK, resp.Header, body, false)
	}
	if len(r.Choices) != 1 {
		return ollama.Message{}, ollama.Metrics{}, fmt.Errorf(
			"openai-compat: response contains %d choices, want exactly one", len(r.Choices))
	}
	if r.Choices[0].Message.Role != "assistant" {
		return ollama.Message{}, ollama.Metrics{}, fmt.Errorf(
			"openai-compat: first choice has role %q, want assistant", r.Choices[0].Message.Role)
	}
	if r.Usage.PromptTokens < 0 || r.Usage.CompletionTokens < 0 {
		return ollama.Message{}, ollama.Metrics{}, errors.New("openai-compat: response contains negative token usage")
	}
	reasoningTokens, err := oai.ParseReasoningTokens(r.Usage.CompletionTokensDetails)
	if err != nil {
		return ollama.Message{}, ollama.Metrics{}, fmt.Errorf("openai-compat: %w", err)
	}
	msg := oai.ToMessage(r.Choices[0].Message)
	m := ollama.Metrics{
		WallSeconds:     round(time.Since(start).Seconds(), 2),
		EvalCount:       r.Usage.CompletionTokens,
		PromptTokens:    r.Usage.PromptTokens,
		DoneReason:      r.Choices[0].FinishReason,
		ExplicitRefusal: r.Choices[0].Message.Refusal != "",
		Truncated:       r.Choices[0].FinishReason == "length",
		ReasoningTokens: reasoningTokens,
		ThinkingText:    msg.Thinking,
		ClientDerived:   true,
	}
	if msg.Thinking != "" {
		m.ThinkingChars = len(msg.Thinking)
	}
	return msg, m, nil
}
