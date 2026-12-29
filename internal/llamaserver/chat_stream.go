package llamaserver

import (
	"context"
	"net/http"
	"time"

	"github.com/blisspixel/fitr/internal/oai"
	"github.com/blisspixel/fitr/internal/ollama"
)

// ChatStream sends a streamed /v1/chat/completions request with llama-server
// deterministic sampler extensions and strictly reassembles SSE tool-call
// deltas without repairing malformed arguments.
func (c *Client) ChatStream(
	ctx context.Context, model string, msgs []ollama.Message, tools []ollama.Tool, s ollama.Sampling, opts oai.ChatRouteOptions,
) (ollama.Message, ollama.Metrics, error) {
	opts.Stream = true
	opts.IncludeExtensions = true
	start := time.Now()
	payload := oai.StreamedChatPayload(model, msgs, tools, s, opts)
	resp, err := c.post(ctx, "/v1/chat/completions", payload)
	if err != nil {
		return ollama.Message{}, ollama.Metrics{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ollama.Message{}, ollama.Metrics{}, httpError("llama-server", resp)
	}
	return oai.ParseChatSSEStream(resp.Body, oai.StreamParseOptions{
		Start:        start,
		RequireUsage: opts.IncludeUsage,
	})
}
