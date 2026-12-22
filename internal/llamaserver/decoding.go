package llamaserver

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/blisspixel/fitr/internal/ollama"
	"github.com/blisspixel/fitr/internal/strictjson"
)

// ErrGrammarUnsupported reports that a llama-server endpoint refused or lacks
// native json_schema grammar-constrained decoding.
var ErrGrammarUnsupported = errors.New("server does not support native json_schema grammar-constrained decoding")

func isGrammarUnsupportedStatus(status int) bool {
	switch status {
	case http.StatusBadRequest, http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusNotImplemented:
		return true
	default:
		return false
	}
}

// ProbeGrammarSupport checks with one bounded generation whether /completion
// accepts a minimal JSON-schema constraint without failing closed.
func (c *Client) ProbeGrammarSupport(ctx context.Context, s ollama.Sampling) (bool, error) {
	payload := map[string]any{
		"prompt":       "{",
		"stream":       false,
		"cache_prompt": false,
		"n_predict":    1,
		"temperature":  0,
		"seed":         s.Seed,
		"json_schema":  map[string]any{"type": "object"},
	}
	cctx, cancel := context.WithTimeout(ctx, controlPlaneTimeout)
	defer cancel()
	resp, err := c.post(cctx, "/completion", payload)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if isGrammarUnsupportedStatus(resp.StatusCode) {
		return false, nil
	}
	if resp.StatusCode != http.StatusOK {
		return false, errors.New("grammar probe refused with HTTP " + strconv.Itoa(resp.StatusCode))
	}
	body, err := readBounded(resp.Body, maxNativeBody)
	if err != nil {
		return false, err
	}
	var frame rawTokenCompletion
	if err := strictjson.Unmarshal(body, &frame); err != nil {
		return false, errors.New("invalid grammar probe completion response")
	}
	if frame.Content == nil || frame.Stop == nil || !*frame.Stop {
		return false, errors.New("incomplete grammar probe completion response")
	}
	return true, nil
}

// CompleteTokenIDsWithSchema runs non-streaming native /completion with exact
// token IDs, cache_prompt disabled, and an optional json_schema grammar
// constraint checked against the upstream llama.cpp server contract.
func (c *Client) CompleteTokenIDsWithSchema(ctx context.Context, ids []int, jsonSchema map[string]any, s ollama.Sampling) (TokenCompletion, error) {
	if len(ids) == 0 {
		return TokenCompletion{}, errors.New("empty token sequence")
	}
	payload := map[string]any{
		"prompt": ids, "stream": false, "cache_prompt": false,
		"n_predict": s.NumPredict, "temperature": s.Temperature,
		"top_k": s.TopK, "seed": s.Seed, "repeat_penalty": s.RepeatPenalty,
	}
	if s.IgnoreEOS {
		payload["ignore_eos"] = true
	}
	if len(jsonSchema) > 0 {
		payload["json_schema"] = jsonSchema
	}
	resp, err := c.post(ctx, "/completion", payload)
	if err != nil {
		return TokenCompletion{}, errors.New("completion unavailable")
	}
	defer resp.Body.Close()
	if len(jsonSchema) > 0 && isGrammarUnsupportedStatus(resp.StatusCode) {
		return TokenCompletion{}, ErrGrammarUnsupported
	}
	if resp.StatusCode != http.StatusOK {
		return TokenCompletion{}, errors.New("completion refused with HTTP " + strconv.Itoa(resp.StatusCode))
	}
	body, err := readBounded(resp.Body, maxNativeBody)
	if err != nil {
		return TokenCompletion{}, err
	}
	return parseTokenCompletionResponse(body, len(ids))
}
