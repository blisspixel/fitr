package advise

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/blisspixel/fitr/internal/boundedio"
	"github.com/blisspixel/fitr/internal/render"
)

const (
	RuntimeBuffersSchema = "fitr.runtime-buffers.v1"
	LlamaLoadLogParser   = "llama.cpp-load-log/v1"
	maxLlamaLoadLogBytes = 4 << 20
	maxLlamaLoadLogLines = 65536
	mibBytesFloat        = 1024.0 * 1024.0
	gibBytesFloat        = 1024.0 * 1024.0 * 1024.0
)

type RuntimeBufferEntry struct {
	Kind   string `json:"kind"` // "model" | "kv" | "indexer_kv" | "compute" | "host" | "output" | "rs"
	Device string `json:"device"`
	Bytes  uint64 `json:"bytes"`
	KType  string `json:"k_type,omitempty"`
	VType  string `json:"v_type,omitempty"`
}

type RuntimeFailedAllocation struct {
	Device    string `json:"device"`
	Bytes     uint64 `json:"bytes"`
	Kind      string `json:"kind"`
	LeverHint string `json:"lever_hint"`
}

type RuntimeBuffersReceipt struct {
	Schema           string                   `json:"schema"`
	RuntimeBuild     string                   `json:"runtime_build,omitempty"`
	Parser           string                   `json:"parser"`
	Context          int                      `json:"context,omitempty"`
	Buffers          []RuntimeBufferEntry     `json:"buffers,omitempty"`
	FailedAllocation *RuntimeFailedAllocation `json:"failed_allocation,omitempty"`
	UnparsedLines    int                      `json:"unparsed_lines"`
}

var (
	// See testdata/runtime-buffers for the three recorded build revisions.
	reLlamaBuild      = regexp.MustCompile(`(?i)(?:common_params_print_info:\s*build\s+|\b(?:build|version)\s*:\s*b?)(\d+(?:\s*\([0-9a-f]{5,40}\))?)(?:\s|$)`)
	reLlamaContext    = regexp.MustCompile(`(?i)(?:^|\bllama_context:\s*)n_ctx\s*[:=]\s*(\S+)`)
	reKVSummary       = regexp.MustCompile(`(?i)llama_kv_cache:\s+size\s*=.*,\s*K \(([a-z0-9_]+)\):.*,\s*V \(([a-z0-9_]+)\):`)
	reLlamaKVTypes    = regexp.MustCompile(`(?i)\btype_k\s*=\s*([a-z0-9_]+).*\btype_v\s*=\s*([a-z0-9_]+)`)
	reLlamaBufferLine = regexp.MustCompile(`(?i)(?:^|:\s+)([A-Za-z0-9_]{1,48}|Meta\(\))\s+(model|indexer\s+kv|kv|compute|host|output|RS)\s+buffer\s+size\s*=\s*([0-9]+(?:\.[0-9]+)?)\s*(MiB|GiB|KiB|B)\s*$`)
	reLlamaFailAlloc  = regexp.MustCompile(`(?i)([A-Za-z0-9_]+)\s*:\s*failed to allocate\s+([0-9]+(?:\.[0-9]+)?)\s*(MiB|GiB|KiB|B)\s*(model|indexer\s+kv|kv|compute|host)?\s*buffer`)
	reLlamaFailBytes  = regexp.MustCompile(`(?i)failed to allocate(?: ([A-Za-z0-9_]+))? buffer of size (\d+)`)
)

// ReadLlamaLoadLogFile reads a bounded regular llama.cpp load log file and
// parses it into a RuntimeBuffersReceipt. Non-regular files are refused.
func ReadLlamaLoadLogFile(path string) (RuntimeBuffersReceipt, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return RuntimeBuffersReceipt{}, err
	}
	if !info.Mode().IsRegular() {
		return RuntimeBuffersReceipt{}, errors.New("server log path must be a regular file")
	}
	data, err := boundedio.ReadFile(path, maxLlamaLoadLogBytes)
	if err != nil {
		return RuntimeBuffersReceipt{}, err
	}
	return ParseLlamaLoadLog(data), nil
}

// ParseLlamaLoadLog parses recorded llama.cpp load log lines into a
// RuntimeBuffersReceipt. Epoch boundaries (such as a dry-run 0.00 MiB probe
// followed by an actual load) reset prior provisional buffer entries. Unknown
// buffer lines increment UnparsedLines rather than fabricating zero sizes.
func ParseLlamaLoadLog(data []byte) RuntimeBuffersReceipt {
	var epoch loadEpoch
	epoch.reset("")
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, 64*1024), 256*1024)
	for lines := 0; scanner.Scan(); lines++ {
		if lines >= maxLlamaLoadLogLines {
			epoch.UnparsedLines++
			break
		}
		epoch.parse(strings.TrimSpace(scanner.Text()))
	}
	if scanner.Err() != nil {
		epoch.UnparsedLines++
	}
	return epoch.RuntimeBuffersReceipt
}

type loadEpoch struct {
	RuntimeBuffersReceipt
	k, v                            string
	pending                         int
	modelSeen, realModel, pastModel bool
}

func (e *loadEpoch) reset(build string) {
	*e = loadEpoch{RuntimeBuffersReceipt: RuntimeBuffersReceipt{Schema: RuntimeBuffersSchema, Parser: LlamaLoadLogParser, RuntimeBuild: build}}
}

func (e *loadEpoch) parse(line string) {
	if m := reLlamaBuild.FindStringSubmatch(line); m != nil {
		e.reset("b" + m[1])
		return
	}
	if m := reLlamaContext.FindStringSubmatch(line); m != nil {
		ctx, err := strconv.Atoi(m[1])
		if err != nil || ctx <= 0 {
			e.Context = 0
			e.UnparsedLines++
			return
		}
		if e.Context != 0 && e.Context != ctx {
			e.reset(e.RuntimeBuild)
		}
		e.Context = ctx
		return
	}
	if m := reLlamaKVTypes.FindStringSubmatch(line); m != nil {
		e.k, e.v = strings.ToLower(m[1]), strings.ToLower(m[2])
		return
	}
	if m := reKVSummary.FindStringSubmatch(line); m != nil {
		// llama.cpp reports K and V after the per-device allocation rows.
		// Only annotate the current group. The summary is not an allocation.
		for i := e.pending; i < len(e.Buffers); i++ {
			b := &e.Buffers[i]
			if b.Kind == "kv" {
				b.KType, b.VType = strings.ToLower(m[1]), strings.ToLower(m[2])
			}
		}
		e.pending = len(e.Buffers)
		return
	}
	if parseLlamaFailureLine(line, &e.RuntimeBuffersReceipt) {
		return
	}
	if m := reLlamaBufferLine.FindStringSubmatch(line); m != nil {
		n, ok := parseSizedBytes(m[3], m[4])
		if !ok {
			e.UnparsedLines++
			return
		}
		e.add(RuntimeBufferEntry{Kind: normalizeBufferKind(m[2]), Device: m[1], Bytes: n})
	} else if strings.Contains(strings.ToLower(line), "buffer size") {
		e.UnparsedLines++
	}
}

func (e *loadEpoch) add(b RuntimeBufferEntry) {
	if b.Kind == "model" {
		dry := e.modelSeen && !e.realModel && b.Bytes > 0
		if dry || e.FailedAllocation != nil || e.pastModel {
			ctx := e.Context
			e.reset(e.RuntimeBuild)
			if dry {
				e.Context = ctx
			}
		}
		e.modelSeen = true
		e.realModel = e.realModel || b.Bytes > 0
	} else {
		e.pastModel = true
	}
	if b.Kind == "kv" || b.Kind == "indexer_kv" {
		b.KType, b.VType = e.k, e.v
	}
	e.Buffers = append(e.Buffers, b)
}

func parseLlamaFailureLine(line string, receipt *RuntimeBuffersReceipt) bool {
	if m := reLlamaFailAlloc.FindStringSubmatch(line); m != nil {
		bytesVal, ok := parseSizedBytes(m[2], m[3])
		if !ok {
			receipt.UnparsedLines++
			return true
		}
		kind := normalizeBufferKind(m[4])
		if kind == "" {
			kind = "unknown"
		}
		receipt.FailedAllocation = &RuntimeFailedAllocation{
			Device:    m[1],
			Bytes:     bytesVal,
			Kind:      kind,
			LeverHint: failedAllocationLeverHint(kind),
		}
		return true
	}
	if m := reLlamaFailBytes.FindStringSubmatch(line); m != nil {
		bytesVal, err := strconv.ParseUint(m[2], 10, 64)
		if err != nil {
			receipt.UnparsedLines++
			return true
		}
		dev := m[1]
		if dev == "" {
			dev = "unknown"
		}
		receipt.FailedAllocation = &RuntimeFailedAllocation{
			Device:    dev,
			Bytes:     bytesVal,
			Kind:      "unknown",
			LeverHint: failedAllocationLeverHint("unknown"),
		}
		return true
	}
	return false
}

// Both allocation patterns restrict the kind to a fixed vocabulary.
func normalizeBufferKind(raw string) string {
	return strings.ToLower(strings.Join(strings.Fields(raw), "_"))
}

func failedAllocationLeverHint(kind string) string {
	switch kind {
	case "compute":
		return "compute buffer failed to allocate. Review context (-c) or ubatch size (-ub)"
	case "kv", "indexer_kv":
		return "KV cache failed to allocate. Review context (-c), slot count (-np) or KV types (-ctk/-ctv)"
	case "model":
		return "model weights failed to allocate. Review quantization or layer offload (-ngl)"
	default:
		return "allocation failed. Check the failing buffer before changing settings"
	}
}

func parseSizedBytes(numText, unit string) (uint64, bool) {
	if strings.EqualFold(unit, "B") {
		n, err := strconv.ParseUint(numText, 10, 63)
		return n, err == nil
	}
	v, err := strconv.ParseFloat(numText, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0, false
	}
	var scale float64
	switch strings.ToLower(unit) {
	case "kib":
		scale = 1024
	case "mib":
		scale = mibBytesFloat
	case "gib":
		scale = gibBytesFloat
	default:
		return 0, false
	}
	out := math.Round(v * scale)
	if out >= float64(math.MaxInt64) {
		return 0, false
	}
	return uint64(out), true
}

// BufferComponentReconciliation compares one projected component against the
// runtime's reported buffer sum for that component.
type BufferComponentReconciliation struct {
	Kind           string `json:"kind"`
	ProjectedBytes *int64 `json:"projected_bytes,omitempty"`
	RuntimeBytes   *int64 `json:"runtime_bytes,omitempty"`
	DeltaBytes     *int64 `json:"delta_bytes,omitempty"`
	Superseded     bool   `json:"superseded"`
}

// BufferReconciliation reconciles projected memory components beside runtime
// buffer observations without erasing projection or hiding missing coverage.
type BufferReconciliation struct {
	Coverage   string                          `json:"coverage"` // "complete" | "incomplete"
	Components []BufferComponentReconciliation `json:"components"`
	Notes      []string                        `json:"notes,omitempty"`
}

// ReconcileRuntimeBuffers compares components within a caller-bound configuration.
// Standalone user logs are unbound and must use reconcileReportBuffers.
func ReconcileRuntimeBuffers(projected map[string]int64, projectedContext int, projectedKType, projectedVType string, receipt RuntimeBuffersReceipt) BufferReconciliation {
	runtimeSums, kvMatchesConfig := sumRuntimeBuffers(projectedContext, projectedKType, projectedVType, receipt)
	rec := BufferReconciliation{Coverage: "incomplete"}
	if runtimeSums["model"] > 0 && runtimeSums["kv"] > 0 {
		rec.Coverage = "complete"
	} else {
		rec.Notes = append(rec.Notes, "runtime buffer receipt is incomplete (missing or invalid model or KV total); allocation coverage is partial")
	}
	if receipt.FailedAllocation != nil || receipt.UnparsedLines != 0 || rec.Coverage != "complete" {
		kvMatchesConfig = false
		rec.Notes = append(rec.Notes, "Partial log or failed allocation. Buffer totals do not establish a successful load.")
	}
	for _, kind := range []string{"model", "kv", "indexer_kv", "compute", "host", "output", "rs"} {
		if comp, ok := reconcileComponent(kind, projected, runtimeSums, kvMatchesConfig); ok {
			rec.Components = append(rec.Components, comp)
		}
	}
	return rec
}

func sumRuntimeBuffers(projectedContext int, projectedKType, projectedVType string, receipt RuntimeBuffersReceipt) (sums map[string]int64, kvMatches bool) {
	sums = map[string]int64{}
	kvMatches = projectedContext > 0 && receipt.Context == projectedContext && projectedKType != "" && projectedVType != ""
	invalid := map[string]bool{}
	for _, b := range receipt.Buffers {
		if invalid[b.Kind] {
			continue
		}
		if b.Bytes > uint64(math.MaxInt64-sums[b.Kind]) {
			delete(sums, b.Kind)
			invalid[b.Kind] = true
			kvMatches = false
			continue
		}
		sums[b.Kind] += int64(b.Bytes)
		if (b.Kind == "kv" || b.Kind == "indexer_kv") && (!strings.EqualFold(b.KType, projectedKType) || !strings.EqualFold(b.VType, projectedVType)) {
			kvMatches = false
		}
	}
	return sums, kvMatches
}

func reconcileComponent(kind string, projected, runtimeSums map[string]int64, superseded bool) (BufferComponentReconciliation, bool) {
	pVal, hasP := projected[kind]
	rVal, hasR := runtimeSums[kind]
	if !hasP && !hasR {
		return BufferComponentReconciliation{}, false
	}
	comp := BufferComponentReconciliation{Kind: kind}
	if hasP && pVal >= 0 {
		comp.ProjectedBytes = &pVal
	}
	if hasR {
		comp.RuntimeBytes = &rVal
	}
	if hasP && pVal >= 0 && hasR {
		d := rVal - pVal
		comp.DeltaBytes = &d
		comp.Superseded = superseded
	}
	return comp, true
}

// LoopedAttentionDescriptor models looped architectures where physical weight
// storage, logical execution visits, and cache-owning visits are distinct
// (#145 SenseNova-like regression contract).
type LoopedAttentionDescriptor struct {
	PhysicalLayers            int
	LogicalVisits             int
	StoredFullAttentionLayers int
	FullAttentionCacheVisits  int
	CacheOwnership            string // "independent_per_visit" | "shared_per_stored_layer" | "unknown"
	KVHeads                   int
	HeadDim                   int
	KType                     string
	VType                     string
	ContextPositions          int64
}

type LoopedKVProjection struct {
	Resolved      bool
	BytesPerToken int64
	TotalBytes    int64
	Reason        string
}

// ProjectLoopedAttentionKV sizes full-attention trunk KV payload for a looped
// descriptor using exact ggml block row sizing (#190). Unknown cache ownership
// stays unresolved rather than guessing stored vs multiplied layers.
func ProjectLoopedAttentionKV(desc LoopedAttentionDescriptor) LoopedKVProjection {
	var cacheLayers int
	switch desc.CacheOwnership {
	case "independent_per_visit":
		cacheLayers = desc.FullAttentionCacheVisits
	case "shared_per_stored_layer":
		cacheLayers = desc.StoredFullAttentionLayers
	default:
		return LoopedKVProjection{
			Resolved: false,
			Reason:   "cache ownership across looped visits is unknown; cannot assume stored layers or loop multiple",
		}
	}
	if cacheLayers <= 0 || desc.KVHeads <= 0 || desc.HeadDim <= 0 || desc.ContextPositions <= 0 {
		return LoopedKVProjection{Resolved: false, Reason: "missing positive looped KV dimensions"}
	}
	if desc.KVHeads > math.MaxInt/desc.HeadDim {
		return LoopedKVProjection{Reason: "KV dimensions overflow"}
	}
	rowElems := desc.KVHeads * desc.HeadDim
	kRow, okK := KVRowBytes(desc.KType, rowElems)
	vRow, okV := KVRowBytes(desc.VType, rowElems)
	if !okK || !okV {
		return LoopedKVProjection{Resolved: false, Reason: fmt.Sprintf("unsupported KV row layout for %s/%s (%d elements)", desc.KType, desc.VType, rowElems)}
	}
	if kRow > math.MaxInt64-vRow || int64(cacheLayers) > math.MaxInt64/(kRow+vRow) {
		return LoopedKVProjection{Reason: "KV bytes per token overflow"}
	}
	perToken := int64(cacheLayers) * (kRow + vRow)
	if desc.ContextPositions > math.MaxInt64/perToken {
		return LoopedKVProjection{Resolved: false, Reason: "KV total bytes overflow"}
	}
	return LoopedKVProjection{
		Resolved:      true,
		BytesPerToken: perToken,
		TotalBytes:    perToken * desc.ContextPositions,
	}
}

func reconcileReportBuffers(in Input, r Report) *BufferReconciliation {
	if in.RuntimeBuffers == nil {
		return nil
	}
	projected := map[string]int64{}
	if in.WeightsB > 0 {
		projected["model"] = in.WeightsB
	}
	ctx := r.Ctx
	if ctx <= 0 {
		ctx = in.Ctx
	}
	if ctx <= 0 {
		ctx = in.Arch.MaxCtx
	}
	elem, _, _ := kvElemBytes(in)
	if ctx > 0 && in.Arch.KVReady() {
		if perTok := in.Arch.kvBytesPerToken(elem); perTok > 0 {
			kvB := perTok*float64(ctx) + in.Arch.cacheFixedBytes(elem)
			if kvB > 0 && kvB < float64(math.MaxInt64) {
				projected["kv"] = int64(math.Round(kvB))
			}
		}
	}
	kvType := projectedKVTypeName(in)
	rec := ReconcileRuntimeBuffers(projected, ctx, kvType, kvType, *in.RuntimeBuffers)
	// Matching a window and dtype alone cannot bind a pasted log to a GGUF.
	for i := range rec.Components {
		rec.Components[i].Superseded = false
	}
	rec.Notes = append(rec.Notes, "Operator log is unbound. Differences are descriptive only. Allocation does not establish residency or fit.")
	return &rec
}

func projectedKVTypeName(in Input) string {
	if _, val, ok := strings.Cut(in.KVSrc, "="); ok && strings.TrimSpace(val) != "" {
		return strings.ToLower(strings.TrimSpace(val))
	}
	if in.KVBytes <= 0 {
		return "f16"
	}
	switch {
	case math.Abs(in.KVBytes-kvQ8_0ElemBytes) < 1e-6:
		return "q8_0"
	case math.Abs(in.KVBytes-kvQ4_0ElemBytes) < 1e-6:
		return "q4_0"
	case math.Abs(in.KVBytes-kvQ4_1ElemBytes) < 1e-6:
		return "q4_1"
	case math.Abs(in.KVBytes-4) < 1e-6:
		return "f32"
	default:
		return "f16"
	}
}

// WriteRuntimeBuffers shows the same allocation rows with or without a GGUF.
func WriteRuntimeBuffers(w io.Writer, rb *RuntimeBuffersReceipt, rec *BufferReconciliation, width int) {
	if rb == nil {
		return
	}
	summary := rb.Parser
	if rb.RuntimeBuild != "" {
		summary = rb.RuntimeBuild + " (" + rb.Parser + ")"
	}
	if rb.Context > 0 {
		summary += fmt.Sprintf("  n_ctx=%d", rb.Context)
	}
	render.Field(w, "  runtime log", adviseLabelWidth, summary, width)
	for _, b := range rb.Buffers {
		line := fmt.Sprintf("%s %s %.2f MiB (%d bytes)", b.Kind, b.Device, float64(b.Bytes)/mibBytesFloat, b.Bytes)
		if b.KType != "" || b.VType != "" {
			line += fmt.Sprintf("  k=%s v=%s", b.KType, b.VType)
		}
		render.Field(w, "  buffer", adviseLabelWidth, line, width)
	}
	if rb.FailedAllocation != nil {
		fa := rb.FailedAllocation
		render.Field(w, "  failed alloc", adviseLabelWidth,
			fmt.Sprintf("%s %s (%d bytes)", fa.Device, fa.Kind, fa.Bytes), width)
		render.Field(w, "  lever_hint", adviseLabelWidth, fa.LeverHint, width)
	}
	if rb.UnparsedLines > 0 {
		render.Field(w, "  unparsed", adviseLabelWidth, fmt.Sprintf("%d unrecognized buffer line(s)", rb.UnparsedLines), width)
	}
	if rec != nil {
		render.Field(w, "  reconcile", adviseLabelWidth, "coverage="+rec.Coverage, width)
		for _, c := range rec.Components {
			render.Field(w, "  component", adviseLabelWidth, formatReconciledComponent(c), width)
		}
		for _, note := range rec.Notes {
			render.Field(w, "  note", adviseLabelWidth, note, width)
		}
	}
}

func formatReconciledComponent(c BufferComponentReconciliation) string {
	parts := []string{c.Kind}
	if c.ProjectedBytes != nil {
		parts = append(parts, fmt.Sprintf("projected=%d", *c.ProjectedBytes))
	}
	if c.RuntimeBytes != nil {
		parts = append(parts, fmt.Sprintf("runtime=%d", *c.RuntimeBytes))
	}
	if c.DeltaBytes != nil {
		parts = append(parts, fmt.Sprintf("delta=%+d", *c.DeltaBytes))
	}
	if c.Superseded {
		parts = append(parts, "superseded=true")
	}
	return strings.Join(parts, "  ")
}
