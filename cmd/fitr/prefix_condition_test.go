package main

import (
	"context"
	"errors"
	"testing"

	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/ollama"
)

func TestPrefixBlocksUnverifiedContextBeforeChat(t *testing.T) {
	raw := []byte("private")
	spec, err := eval.SealPrefixPair(raw, 20, 512, 512, 2048)
	if err != nil {
		t.Fatal(err)
	}
	opts := prefixExperimentOptions{model: "m", prefixTokens: 20, ctxTokens: 2048, repeats: 1, seed: 7}
	for _, b := range []*fakePrefixBackend{{effectiveObs: false}, {effectiveObs: true, effectiveCtx: 0}, {effectiveObs: true, effectiveCtx: 2048}} {
		data := raw
		if b.effectiveCtx == 2048 {
			data = []byte("changed")
		}
		if _, err := runPairedPrefixExperiment(t.Context(), b, opts, spec, data, []string{"tool_args_exact"}); err == nil || b.chatCalls != 0 {
			t.Errorf("unverified condition sent %d requests (%v)", b.chatCalls, err)
		}
	}
	if _, err := parsePrefixFamilies("tool_call,tool_call"); err == nil {
		t.Error("accepted duplicate family")
	}
}

type interruptedPrefixBackend struct {
	*fakePrefixBackend
	calls int
}

func (b *interruptedPrefixBackend) Chat(ctx context.Context, model string, msgs []ollama.Message, tools []ollama.Tool, s ollama.Sampling) (ollama.Message, ollama.Metrics, error) {
	b.calls++
	if b.calls == 3 {
		return ollama.Message{}, ollama.Metrics{}, errors.New("private response")
	}
	return b.fakePrefixBackend.Chat(ctx, model, msgs, tools, s)
}

func TestBrokenPairCannotEstablishRegression(t *testing.T) {
	b := &interruptedPrefixBackend{fakePrefixBackend: &fakePrefixBackend{effectiveCtx: 8192, effectiveObs: true, prefixMarker: "PRIVATE", failPrefixed: true}}
	opts := prefixExperimentOptions{model: "m", prefixTokens: 10, ctxTokens: 8192, repeats: 2, seed: 7}
	cell := runPairedPrefixFamily(t.Context(), b, opts, "tool_args_exact", "PRIVATE", 8192)
	if cell.PrefixedRegression || cell.ShortFaults != 1 || cell.PrefixedCachedToks != nil {
		t.Fatalf("misleading incomplete pair: %+v", cell)
	}
}

type countedPrefixBackend struct {
	*fakePrefixBackend
	tokens int
	result ollama.Metrics
}

func (b *countedPrefixBackend) PrefixTokenCount(context.Context, string) (int, error) {
	return b.tokens, nil
}

func (b *countedPrefixBackend) Chat(context.Context, string, []ollama.Message, []ollama.Tool, ollama.Sampling) (ollama.Message, ollama.Metrics, error) {
	b.chatCalls++
	return ollama.Message{}, b.result, nil
}

func TestPrefixUsesVerifiedCountAndPreservesDispositions(t *testing.T) {
	raw := []byte("private")
	spec, err := eval.SealPrefixPair(raw, 20, 512, 512, 2048)
	if err != nil {
		t.Fatal(err)
	}
	opts := prefixExperimentOptions{model: "m", prefixTokens: 20, ctxTokens: 2048, repeats: 1, seed: 7}
	b := &countedPrefixBackend{fakePrefixBackend: &fakePrefixBackend{effectiveCtx: 2048, effectiveObs: true}, tokens: 21}
	run := func() (prefixExperimentReport, error) {
		return runPairedPrefixExperiment(t.Context(), b, opts, spec, raw, []string{"tool_args_exact"})
	}
	if _, err := run(); err == nil || b.chatCalls != 0 {
		t.Fatal("sent a miscounted prefix")
	}
	b.tokens = 20
	b.result.ExplicitRefusal = true
	rep, err := run()
	if err != nil || !rep.ContextVerified || rep.TokenSource != "server_tokenizer" || rep.PlanSHA256 == "" || rep.Families[0].ShortRefusals != 1 || rep.Families[0].ShortTotal != 0 {
		t.Fatal(rep, err)
	}
	b.result = ollama.Metrics{Truncated: true}
	second, err := run()
	if err != nil || second.PlanSHA256 != rep.PlanSHA256 || second.Families[0].PrefixedFaults != 1 || second.Families[0].PrefixedTotal != 0 {
		t.Fatal(second, err)
	}
	opts.seed++
	b.result = ollama.Metrics{PromptTokens: 2048}
	third, err := run()
	if err != nil || third.PlanSHA256 == rep.PlanSHA256 || third.Families[0].ShortFaults != 1 {
		t.Fatal(third, err)
	}
}

type prefixSamplingRecorder struct {
	*fakePrefixBackend
	sampling []ollama.Sampling
}

func (b *prefixSamplingRecorder) Chat(_ context.Context, _ string, _ []ollama.Message, _ []ollama.Tool, s ollama.Sampling) (ollama.Message, ollama.Metrics, error) {
	b.sampling = append(b.sampling, s)
	return ollama.Message{}, ollama.Metrics{}, nil
}

func TestPrefixUsesDeterministicSamplingForBothCells(t *testing.T) {
	b := &prefixSamplingRecorder{fakePrefixBackend: &fakePrefixBackend{}}
	runPairedPrefixFamily(t.Context(), b, prefixExperimentOptions{model: "m", repeats: 1}, "tool_args_exact", "prefix", 8192)
	if len(b.sampling) != 2 {
		t.Fatal(len(b.sampling))
	}
	for _, s := range b.sampling {
		if s != ollama.Deterministic(defaultPrefixOutReserve, 8192) {
			t.Fatalf("invalid sampling: %+v", s)
		}
	}
}
