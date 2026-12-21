package llamaserver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/blisspixel/fitr/internal/ollama"
	"github.com/blisspixel/fitr/internal/strictjson"
)

// Upstream wire contract checked against ggml-org/llama.cpp
// 171527522610996f5f0acf12334e185156ca8f44 in
// tools/server/README.md, tools/server/server-context.cpp, and
// tools/server/server-common.cpp.

// ErrTemplateUnsupported marks a server that lacks a chat template or
// refuses /apply-template for the requested thinking configuration.
var ErrTemplateUnsupported = errors.New("server chat template unavailable or unsupported")

// TemplateDigest returns the SHA-256 digest of the chat template advertised by
// /props without persisting raw template text.
func (c *Client) TemplateDigest(ctx context.Context) (digest string, supported bool, err error) {
	cctx, cancel := context.WithTimeout(ctx, controlPlaneTimeout)
	defer cancel()
	p, err := c.props(cctx)
	if err != nil {
		return "", false, err
	}
	if strings.TrimSpace(p.ChatTemplate) == "" {
		return "", false, nil
	}
	sum := sha256.Sum256([]byte(p.ChatTemplate))
	return "sha256:" + hex.EncodeToString(sum[:]), true, nil
}

// ApplyTemplate converts one user message via POST /apply-template without
// running inference. thinking must be "disabled", "enabled", or "default".
func (c *Client) ApplyTemplate(ctx context.Context, prompt, thinking string) (string, error) {
	payload := map[string]any{
		"messages": []map[string]string{{"role": "user", "content": prompt}},
	}
	switch thinking {
	case "default":
	case "disabled":
		payload["chat_template_kwargs"] = map[string]any{"enable_thinking": false}
	case "enabled":
		payload["chat_template_kwargs"] = map[string]any{"enable_thinking": true}
	default:
		return "", errors.New("thinking mode must be disabled, enabled, or default")
	}
	cctx, cancel := context.WithTimeout(ctx, controlPlaneTimeout)
	defer cancel()
	resp, err := c.post(cctx, "/apply-template", payload)
	if err != nil {
		return "", errors.New("apply-template endpoint unavailable")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusBadRequest ||
		resp.StatusCode == http.StatusNotImplemented {
		return "", ErrTemplateUnsupported
	}
	if resp.StatusCode != http.StatusOK {
		return "", errors.New("apply-template refused with HTTP " + strconv.Itoa(resp.StatusCode))
	}
	body, err := readBounded(resp.Body, maxNativeBody)
	if err != nil {
		return "", err
	}
	return decodeApplyTemplateResponse(body)
}

func decodeApplyTemplateResponse(body []byte) (string, error) {
	var parsed struct {
		Prompt *string `json:"prompt"`
	}
	if err := strictjson.Unmarshal(body, &parsed); err != nil {
		return "", errors.New("invalid apply-template JSON response")
	}
	if parsed.Prompt == nil || strings.TrimSpace(*parsed.Prompt) == "" {
		return "", ErrTemplateUnsupported
	}
	return *parsed.Prompt, nil
}

// TokenCompletion holds validated non-streaming completion results and server
// accounting for an exact input token sequence.
type TokenCompletion struct {
	Content        string
	StopType       string
	Truncated      bool
	PromptTokens   int
	PredictedCount int
	CacheKnown     bool
	CachedTokens   int
	PromptMS       float64
	PredictedMS    float64
}

// CompleteTokenIDs runs non-streaming native /completion with exact token IDs
// and cache_prompt disabled so plain and templated prompt comparisons share
// identical server sampling and accounting paths.
func (c *Client) CompleteTokenIDs(ctx context.Context, ids []int, s ollama.Sampling) (TokenCompletion, error) {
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
	resp, err := c.post(ctx, "/completion", payload)
	if err != nil {
		return TokenCompletion{}, errors.New("completion unavailable")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return TokenCompletion{}, errors.New("completion refused with HTTP " + strconv.Itoa(resp.StatusCode))
	}
	body, err := readBounded(resp.Body, maxNativeBody)
	if err != nil {
		return TokenCompletion{}, err
	}
	return parseTokenCompletionResponse(body, len(ids))
}

type rawTokenCompletion struct {
	Content   *string                    `json:"content"`
	Stop      *bool                      `json:"stop"`
	StopType  string                     `json:"stop_type"`
	Truncated *bool                      `json:"truncated"`
	Evaluated *int                       `json:"tokens_evaluated"`
	Predicted *int                       `json:"tokens_predicted"`
	Timings   map[string]json.RawMessage `json:"timings"`
}

func parseTokenCompletionResponse(body []byte, targetTokens int) (TokenCompletion, error) {
	var frame rawTokenCompletion
	if err := strictjson.Unmarshal(body, &frame); err != nil {
		return TokenCompletion{}, errors.New("invalid native completion response")
	}
	if err := validateTokenCompletionFrame(frame, targetTokens); err != nil {
		return TokenCompletion{}, err
	}
	out := TokenCompletion{
		Content:        *frame.Content,
		StopType:       normalizeStopType(frame.StopType),
		Truncated:      *frame.Truncated,
		PromptTokens:   *frame.Evaluated,
		PredictedCount: *frame.Predicted,
	}
	if err := populateTokenTimings(frame.Timings, targetTokens, &out); err != nil {
		return TokenCompletion{}, err
	}
	return out, nil
}

func validateTokenCompletionFrame(frame rawTokenCompletion, targetTokens int) error {
	if frame.Content == nil || frame.Stop == nil || !*frame.Stop || frame.Truncated == nil ||
		frame.Evaluated == nil || frame.Predicted == nil {
		return errors.New("incomplete native completion response")
	}
	if *frame.Evaluated < 0 || *frame.Predicted < 0 {
		return errors.New("native completion response reported negative token count")
	}
	if !*frame.Truncated && *frame.Evaluated != targetTokens {
		return errors.New("native completion prompt token count differs from submitted tokens")
	}
	return nil
}

func populateTokenTimings(m map[string]json.RawMessage, targetTokens int, out *TokenCompletion) error {
	if len(m) == 0 {
		return errors.New("native completion response missing timings")
	}
	var promptN, predictedN int
	var promptMS, predictedMS float64
	var cacheN *int
	for key, dst := range map[string]any{
		"prompt_n": &promptN, "prompt_ms": &promptMS,
		"predicted_n": &predictedN, "predicted_ms": &predictedMS,
		"cache_n": &cacheN,
	} {
		if raw, ok := m[key]; ok {
			if err := json.Unmarshal(raw, dst); err != nil {
				return errors.New("invalid native completion timing field")
			}
		}
	}
	if promptN < 0 || predictedN < 0 || promptMS < 0 || predictedMS < 0 ||
		math.IsNaN(promptMS) || math.IsInf(promptMS, 0) ||
		math.IsNaN(predictedMS) || math.IsInf(predictedMS, 0) {
		return errors.New("invalid native completion timing values")
	}
	if cacheN != nil {
		if *cacheN < 0 || *cacheN > targetTokens {
			return errors.New("invalid native completion cache count")
		}
		out.CacheKnown = true
		out.CachedTokens = *cacheN
	}
	if promptN > 0 {
		out.PromptTokens = promptN
	}
	if predictedN > 0 {
		out.PredictedCount = predictedN
	}
	out.PromptMS, out.PredictedMS = promptMS, predictedMS
	return nil
}

func normalizeStopType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "eos", "stop", "limit", "word":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return "unknown"
	}
}
