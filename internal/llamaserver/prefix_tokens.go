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
	ctx, cancel := context.WithTimeout(ctx, controlPlaneTimeout)
	defer cancel()
	resp, err := c.post(ctx, "/tokenize", map[string]any{"content": content, "add_special": false, "parse_special": false})
	if err != nil {
		return 0, errors.New("llama-server prefix tokenizer unavailable")
	}
	defer resp.Body.Close()
	// Do not echo server errors. They can contain the private input.
	if resp.StatusCode != http.StatusOK {
		return 0, errors.New("llama-server refused prefix tokenization")
	}
	return prefixCount(resp)
}

func prefixCount(resp *http.Response) (int, error) {
	var body struct {
		Tokens []*int `json:"tokens"`
	}
	if err := decodeBoundedJSON(resp.Body, &body); err != nil || len(body.Tokens) == 0 {
		return 0, errors.New("invalid prefix tokenization response")
	}
	for _, id := range body.Tokens {
		if id == nil || *id < 0 {
			return 0, errors.New("invalid prefix token ID")
		}
	}
	return len(body.Tokens), nil
}
