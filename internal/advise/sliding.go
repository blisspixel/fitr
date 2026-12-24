package advise

import "strings"

// Explicit per-layer sliding-window patterns (#246).
//
// The integer form of attention.sliding_window_pattern leaves the choice of
// sliding layers to the runtime and stays unprojected. The array form names
// every layer, so it determines the cache once the start-time inputs are fixed.
//
// llama.cpp 3f463db4e79139350ce5ab235de63bcc4bb5efdd: src/models/gemma4.cpp
// requires the array, gives a cache only to the first block_count minus
// shared_kv_layers blocks, and asserts at least two of them.
// src/llama-kv-cache-iswa.cpp sizes the bounded cache as
// pad256(min(context, window * sequences + n_ubatch)).
const (
	slidingPhysicalBatch = 2048
	slidingCellPadding   = 256
	slidingAssumption    = "sliding-window layers are sized for one sequence at a 2048-token physical batch " +
		"without --swa-full; Ollama can choose a smaller batch, so this part is an upper estimate"
)

func (a *Arch) readSlidingPattern(kvs map[string]any, prefix string) {
	key := prefix + "attention.sliding_window_pattern"
	entries, isArray := kvs[key].([]any)
	if !isArray {
		a.SlidingWindowPattern = a.dimension(kvs, key)
		return
	}
	a.SharedKVLayers = a.dimension(kvs, prefix+"attention.shared_kv_layers")
	if len(entries) == 0 || len(entries) != a.Blocks {
		a.InvalidMetadata = true
		return
	}
	layers := make([]bool, len(entries))
	for i, entry := range entries {
		sliding, ok := entry.(bool)
		if !ok {
			a.InvalidMetadata = true
			return
		}
		layers[i] = sliding
	}
	a.SlidingLayers = layers
}

// slidingProjectable limits projection to the one architecture whose loader
// rules were read and whose native cache log matched. Other architectures can
// attach different meaning to the same array.
func (a Arch) slidingProjectable() bool {
	owning := a.Blocks - a.SharedKVLayers
	if !strings.EqualFold(a.Name, "gemma4") || a.Hybrid || a.NextNPredictLayers > 0 ||
		len(a.SlidingLayers) == 0 || len(a.SlidingLayers) != a.Blocks ||
		a.SharedKVLayers < 0 || owning < 2 ||
		a.SlidingWindow <= 0 || a.KeyLengthSWA <= 0 || a.ValLengthSWA <= 0 {
		return false
	}
	if len(a.KVHeadsPerLayer) > 0 && len(a.KVHeadsPerLayer) != a.Blocks {
		return false
	}
	full, _ := a.slidingKVHeads()
	return full > 0
}

// slidingKVHeads sums KV heads over the layers that own a cache, split into
// full-context and bounded layers. Shared layers allocate nothing.
func (a Arch) slidingKVHeads() (full, bounded int) {
	for i := range min(a.Blocks-a.SharedKVLayers, len(a.SlidingLayers)) {
		heads := a.KVHeads
		if i < len(a.KVHeadsPerLayer) {
			heads = a.KVHeadsPerLayer[i]
		}
		if a.SlidingLayers[i] {
			bounded += heads
		} else {
			full += heads
		}
	}
	return full, bounded
}

// slidingCacheBytes is the bounded cache. It does not follow the requested
// context above the window, so callers add it as a fixed term. Below that
// point the runtime allocates less, which keeps this an upper estimate.
func (a Arch) slidingCacheBytes(elem float64) float64 {
	if !a.slidingProjectable() || elem <= 0 {
		return 0
	}
	cells := a.SlidingWindow + slidingPhysicalBatch
	cells = (cells + slidingCellPadding - 1) / slidingCellPadding * slidingCellPadding
	_, bounded := a.slidingKVHeads()
	return float64(bounded) * float64(a.KeyLengthSWA+a.ValLengthSWA) * float64(cells) * elem
}

func countTrue(values []bool) int {
	n := 0
	for _, value := range values {
		if value {
			n++
		}
	}
	return n
}

// projectionScope names what a weights-plus-KV projection leaves out and any
// start-time input it had to assume.
func projectionScope(a Arch) []string {
	scope := []string{"weights + KV only; other runtime allocation not included"}
	if a.slidingProjectable() {
		scope = append(scope, slidingAssumption)
	}
	return scope
}
