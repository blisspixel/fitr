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
	Kind   string `json:"kind"` // "model" | "kv" | "indexer_kv" | "compute" | "host"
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
	reLlamaBuild      = regexp.MustCompile(`(?i)(?:build|version)\s*:\s*(b?\d+(?:\s*\([0-9a-f]+\))?)`)
	reLlamaContext    = regexp.MustCompile(`(?i)\bn_ctx(?:\s*=\s*|\s*:\s*)(\d+)`)
	reLlamaKVTypes    = regexp.MustCompile(`(?i)\btype_k\s*=\s*([a-z0-9_]+).*\btype_v\s*=\s*([a-z0-9_]+)`)
	reLlamaBufferLine = regexp.MustCompile(`(?i)(?:^|:\s+)([A-Za-z0-9_]+)\s+(model|indexer\s+kv|kv|compute|host)\s+buffer\s+size\s*=\s*([0-9]+(?:\.[0-9]+)?)\s*(MiB|GiB|KiB|B)\b`)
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
	receipt := RuntimeBuffersReceipt{
		Schema: RuntimeBuffersSchema,
		Parser: LlamaLoadLogParser,
	}
	var curKType, curVType string
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, 64*1024), 256*1024)
	lines := 0
	for scanner.Scan() {
		lines++
		if lines > maxLlamaLoadLogLines {
			receipt.UnparsedLines++
			break
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		parseLlamaLoadLine(line, &receipt, &curKType, &curVType)
	}
	return receipt
}

func parseLlamaLoadLine(line string, receipt *RuntimeBuffersReceipt, curKType, curVType *string) {
	if m := reLlamaBuild.FindStringSubmatch(line); m != nil && receipt.RuntimeBuild == "" {
		receipt.RuntimeBuild = strings.TrimSpace(m[1])
	}
	if m := reLlamaContext.FindStringSubmatch(line); m != nil {
		if ctx, err := strconv.Atoi(m[1]); err == nil && ctx > 0 {
			// A new context line after a dry-run probe epoch begins a fresh epoch.
			if isDryRunEpoch(receipt.Buffers) {
				receipt.Buffers = nil
			}
			receipt.Context = ctx
		}
	}
	if m := reLlamaKVTypes.FindStringSubmatch(line); m != nil {
		*curKType = strings.ToLower(m[1])
		*curVType = strings.ToLower(m[2])
	}
	if parseLlamaFailureLine(line, receipt) {
		return
	}
	if parseLlamaBufferEntry(line, receipt, *curKType, *curVType) {
		return
	}
	if strings.Contains(strings.ToLower(line), "buffer size") {
		receipt.UnparsedLines++
	}
}

func parseLlamaBufferEntry(line string, receipt *RuntimeBuffersReceipt, kType, vType string) bool {
	m := reLlamaBufferLine.FindStringSubmatch(line)
	if m == nil {
		return false
	}
	bytesVal, ok := parseSizedBytes(m[3], m[4])
	if !ok {
		receipt.UnparsedLines++
		return true
	}
	kind := normalizeBufferKind(m[2])
	entry := RuntimeBufferEntry{Kind: kind, Device: m[1], Bytes: bytesVal}
	if kind == "kv" || kind == "indexer_kv" {
		entry.KType = kType
		entry.VType = vType
	}
	// If a real non-zero model buffer arrives after a 0.00 MiB dry-run probe
	// (even if the probe also printed provisional compute buffers), reset the
	// dry-run epoch so provisional rows are never double-counted.
	if kind == "model" && bytesVal > 0 && isDryRunEpoch(receipt.Buffers) {
		receipt.Buffers = nil
	}
	receipt.Buffers = append(receipt.Buffers, entry)
	return true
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

func normalizeBufferKind(raw string) string {
	switch strings.ToLower(strings.Join(strings.Fields(raw), " ")) {
	case "model":
		return "model"
	case "kv":
		return "kv"
	case "indexer kv":
		return "indexer_kv"
	case "compute":
		return "compute"
	case "host":
		return "host"
	default:
		return ""
	}
}

func failedAllocationLeverHint(kind string) string {
	switch kind {
	case "compute":
		return "compute buffer failed to allocate; reduce context (-c) or ubatch size (-ub)"
	case "kv", "indexer_kv":
		return "KV cache failed to allocate; reduce context (-c), slot count (-np), or quantize KV types (-ctk/-ctv)"
	case "model":
		return "model weights failed to allocate; choose a smaller quantization or adjust layer offload (-ngl)"
	default:
		return "allocation failed; reduce context (-c), ubatch (-ub), or KV precision (-ctk/-ctv)"
	}
}

func parseSizedBytes(numText, unit string) (uint64, bool) {
	v, err := strconv.ParseFloat(numText, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0, false
	}
	var scale float64
	switch strings.ToLower(unit) {
	case "b":
		scale = 1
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
	if out > float64(math.MaxUint64/2) {
		return 0, false
	}
	return uint64(out), true
}

func isDryRunEpoch(entries []RuntimeBufferEntry) bool {
	if len(entries) == 0 {
		return false
	}
	if allBuffersZero(entries) {
		return true
	}
	hasModel := false
	for _, e := range entries {
		if e.Kind == "model" {
			hasModel = true
			if e.Bytes > 0 {
				return false
			}
		}
	}
	return hasModel
}

func allBuffersZero(entries []RuntimeBufferEntry) bool {
	if len(entries) == 0 {
		return false
	}
	for _, e := range entries {
		if e.Bytes > 0 {
			return false
		}
	}
	return true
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

func ReconcileRuntimeBuffers(projected map[string]int64, projectedContext int, projectedKType, projectedVType string, receipt RuntimeBuffersReceipt) BufferReconciliation {
	runtimeSums, hasModel, hasKV, kvMatchesConfig := sumRuntimeBuffers(projectedContext, projectedKType, projectedVType, receipt)
	rec := BufferReconciliation{Coverage: "incomplete"}
	if hasModel && hasKV {
		rec.Coverage = "complete"
	} else {
		rec.Notes = append(rec.Notes, "runtime buffer receipt is incomplete (missing model or KV buffer); allocation coverage is partial")
	}
	for _, kind := range []string{"model", "kv", "indexer_kv", "compute"} {
		if comp, ok := reconcileComponent(kind, projected, runtimeSums, kvMatchesConfig); ok {
			rec.Components = append(rec.Components, comp)
		}
	}
	return rec
}

func sumRuntimeBuffers(projectedContext int, projectedKType, projectedVType string, receipt RuntimeBuffersReceipt) (sums map[string]int64, hasModel, hasKV, kvMatches bool) {
	sums = map[string]int64{}
	kvMatches = projectedContext > 0 && receipt.Context == projectedContext
	for _, b := range receipt.Buffers {
		add := int64(min(b.Bytes, uint64(math.MaxInt64)))
		if add > math.MaxInt64-sums[b.Kind] {
			sums[b.Kind] = math.MaxInt64
		} else {
			sums[b.Kind] += add
		}
		if b.Kind == "model" {
			hasModel = true
		}
		if b.Kind == "kv" {
			hasKV = true
			if (projectedKType != "" && b.KType != "" && !strings.EqualFold(b.KType, projectedKType)) ||
				(projectedVType != "" && b.VType != "" && !strings.EqualFold(b.VType, projectedVType)) {
				kvMatches = false
			}
		}
	}
	return sums, hasModel, hasKV, kvMatches
}

func reconcileComponent(kind string, projected, runtimeSums map[string]int64, superseded bool) (BufferComponentReconciliation, bool) {
	pVal, hasP := projected[kind]
	rVal, hasR := runtimeSums[kind]
	if !hasP && !hasR {
		return BufferComponentReconciliation{}, false
	}
	comp := BufferComponentReconciliation{Kind: kind}
	if hasP {
		comp.ProjectedBytes = &pVal
	}
	if hasR {
		comp.RuntimeBytes = &rVal
	}
	if hasP && hasR {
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
	rowElems := desc.KVHeads * desc.HeadDim
	kRow, okK := KVRowBytes(desc.KType, rowElems)
	vRow, okV := KVRowBytes(desc.VType, rowElems)
	if !okK || !okV {
		return LoopedKVProjection{Resolved: false, Reason: fmt.Sprintf("unsupported KV row layout for %s/%s (%d elements)", desc.KType, desc.VType, rowElems)}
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
			kvB := perTok*float64(ctx) + in.Arch.cacheFixedBytes()
			if kvB > 0 && kvB < float64(math.MaxInt64) {
				projected["kv"] = int64(math.Round(kvB))
			}
		}
	}
	kvType := projectedKVTypeName(in)
	rec := ReconcileRuntimeBuffers(projected, ctx, kvType, kvType, *in.RuntimeBuffers)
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

func writeRuntimeBuffers(w io.Writer, r Report, width int) {
	rb := r.RuntimeBuffers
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
		line := fmt.Sprintf("%s  %s  %s GiB (%d bytes)", b.Kind, b.Device, trim1(round1(float64(b.Bytes)/GiB)), b.Bytes)
		if b.KType != "" || b.VType != "" {
			line += fmt.Sprintf("  k=%s v=%s", b.KType, b.VType)
		}
		render.Field(w, "  buffer", adviseLabelWidth, line, width)
	}
	if rb.FailedAllocation != nil {
		fa := rb.FailedAllocation
		render.Field(w, "  failed alloc", adviseLabelWidth,
			fmt.Sprintf("%s %s (%d bytes); %s", fa.Device, fa.Kind, fa.Bytes, fa.LeverHint), width)
	}
	if rb.UnparsedLines > 0 {
		render.Field(w, "  unparsed", adviseLabelWidth, fmt.Sprintf("%d unrecognized buffer line(s)", rb.UnparsedLines), width)
	}
	if rec := r.BufferReconciliation; rec != nil {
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
