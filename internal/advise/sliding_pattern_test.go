package advise

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"testing"
)

// publishedSlidingPrefix is the first 2048 bytes of a published GGUF.
//
//	repo:   ggml-org/gemma-4-E4B-it-GGUF
//	commit: 8903cb408c7df39cde2ed15fac397e6d7be92951
//	file:   gemma-4-E4B-it-Q4_0.gguf
//	range:  bytes 0-2047 of 4590807392
//	lfs:    sha256:a555b900214b477d8880e7832e0b8925e139b0159640036b09fe472b6f2097f2
func publishedSlidingArch(t *testing.T) Arch {
	t.Helper()
	b, err := os.ReadFile("testdata/gemma4-e4b-sliding-2k.bin")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	if got := hex.EncodeToString(sum[:]); got != "c89ae0e93d662f91a4b5a5968a671e6800c9431896d612b5441ec2609eada8f3" {
		t.Fatalf("fixture digest = %s", got)
	}
	kvs, err := ReadMetadataPrefix(bytes.NewReader(b))
	if err != nil && !errors.Is(err, ErrMetadataTruncated) {
		t.Fatal(err)
	}
	return ArchFromKVs(kvs)
}

func TestPublishedSlidingPatternIsNotMalformed(t *testing.T) {
	arch := publishedSlidingArch(t)
	if arch.InvalidMetadata {
		note, _ := arch.UnsizableReason()
		t.Fatalf("a boolean entry per block was read as invalid: %s", note)
	}
}

// The full-context half must match the native Ollama 0.35.0 load log for
// gemma4:e4b: 65536 cells over 4 layers is 1024 MiB. The bounded half was
// logged as 2560 cells over 20 layers, 100 MiB, at n_ubatch 2048.
func TestPublishedSlidingPatternMatchesNativeCacheLog(t *testing.T) {
	arch := publishedSlidingArch(t)
	const mib = int64(1 << 20)
	if got, ok := ProjectKVBytes(arch, 65536, 2); !ok || got != 1124*mib {
		t.Fatalf("65536 projection = %d (%v), want %d", got, ok, 1124*mib)
	}
	// At 8192 the runtime chose n_ubatch 1024 and logged 128 + 60 MiB. The
	// declared 2048 assumption must stay an upper estimate, never below it.
	if got, ok := ProjectKVBytes(arch, 8192, 2); !ok || got != 228*mib {
		t.Fatalf("8192 projection = %d (%v), want the upper estimate %d", got, ok, 228*mib)
	}
	r := Evaluate(Input{Model: "gemma", WeightsB: 4 * GiB, HaveGB: 24, HaveSrc: "nvidia-smi", Ctx: 65536, Arch: arch})
	if r.Tier != Compatible || !strings.Contains(strings.Join(r.Gaps, " "), "2048-token physical batch") {
		t.Fatalf("projection did not name its start-time inputs: %+v", r)
	}
}

func TestSlidingPatternStaysUnprojectedWithoutCompleteEvidence(t *testing.T) {
	base := func() Arch { return publishedSlidingArch(t) }
	for name, mutate := range map[string]func(*Arch){
		"another architecture":  func(a *Arch) { a.Name = "other" },
		"no window":             func(a *Arch) { a.SlidingWindow = 0 },
		"no sliding key length": func(a *Arch) { a.KeyLengthSWA = 0 },
		"too few owning layers": func(a *Arch) { a.SharedKVLayers = a.Blocks - 1 },
		"no KV heads":           func(a *Arch) { a.KVHeads, a.KVHeadsPerLayer = 0, nil },
		"length disagrees":      func(a *Arch) { a.SlidingLayers = a.SlidingLayers[:10] },
	} {
		t.Run(name, func(t *testing.T) {
			arch := base()
			mutate(&arch)
			if _, ok := ProjectKVBytes(arch, 8192, 2); ok {
				t.Fatal("incomplete per-layer evidence was projected")
			}
			if note, _ := arch.UnsizableReason(); strings.Contains(note, "malformed") {
				t.Fatalf("reason = %q", note)
			}
		})
	}
	bad := ArchFromKVs(map[string]any{
		"general.architecture": "gemma4", "gemma4.block_count": uint64(3),
		"gemma4.attention.sliding_window_pattern": []any{true, uint64(1), false},
	})
	if !bad.InvalidMetadata {
		t.Fatal("a non-boolean layer entry must stay malformed")
	}
}
