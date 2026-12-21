package llamaserver

import (
	"context"
	"errors"
	"net/http"
)

// PrefixTokenCount checks plain content with the serving tokenizer. It does
// not count the surrounding chat template or assert prompt retention.
// Wire names checked against ggml-org/llama.cpp tools/server/README.md at
// 171527522610996f5f0acf12334e185156ca8f44.
func (c *Client) PrefixTokenCount(ctx context.Context, content string) (int, error) {
	ids, err := c.TokenIDs(ctx, content)
	return len(ids), err
}

// TokenIDs returns plain input IDs for cold, exact-length /completion probes.
// The caller must not persist these reversible IDs.
func (c *Client) TokenIDs(ctx context.Context, content string) ([]int, error) {
	return c.tokenizeContent(ctx, content, false)
}

// TokenIDsRendered encodes an already formatted prompt (such as the output of
// /apply-template) with parse_special=true so template control tokens become
// model token IDs instead of literal plain text.
func (c *Client) TokenIDsRendered(ctx context.Context, rendered string) ([]int, error) {
	return c.tokenizeContent(ctx, rendered, true)
}

func (c *Client) tokenizeContent(ctx context.Context, content string, parseSpecial bool) ([]int, error) {
	ctx, cancel := context.WithTimeout(ctx, controlPlaneTimeout)
	defer cancel()
	resp, err := c.post(ctx, "/tokenize", map[string]any{
		"content": content, "add_special": false, "parse_special": parseSpecial,
	})
	if err != nil {
		return nil, errors.New("tokenizer unavailable")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("tokenizer refused input")
	}
	return tokenIDs(resp)
}

func tokenIDs(resp *http.Response) ([]int, error) {
	var body struct {
		Tokens []*int `json:"tokens"`
	}
	if err := decodeBoundedJSON(resp.Body, &body); err != nil || len(body.Tokens) == 0 {
		return nil, errors.New("invalid prefix tokenization response")
	}
	ids := make([]int, len(body.Tokens))
	for i, id := range body.Tokens {
		if id == nil || *id < 0 || *id > 2147483647 {
			return nil, errors.New("invalid prefix token ID")
		}
		ids[i] = *id
	}
	return ids, nil
}
