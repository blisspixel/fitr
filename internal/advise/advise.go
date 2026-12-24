// Package advise answers: does this model fit on this box, and if not, which
// flag to try?
//
// This is design rule 7: a verdict without a remedy is half an answer.
// Compatible / Low memory / Incompatible, with the flag and the resulting
// number on the negative tiers - the consumer-grade thing NIM ships and
// LM Studio / llmfit do not.
//
// Fit prefers an exact-context observed resident size over the weights+KV
// estimate. Observation includes runtime-managed allocation beyond modeled
// weights and KV; the estimate does not and says so. A fitter result remains a
// descriptive allocator projection until its effective context, placement,
// version, and resource domains are captured. When a required input is
// missing the verdict is SKIP, never a fabricated GiB number. Decode-speed
// class tracks *active* parameters, so a 30B MoE (~3B active) is not treated
// as a 30B dense model.
package advise

import (
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/blisspixel/fitr/internal/analysis"
	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/render"
)

const GiB = 1024 * 1024 * 1024

const (
	Compatible   = "compatible"
	LowMemory    = "low_memory"
	Incompatible = "incompatible"
	Skip         = "skip"
)

// Input is everything Evaluate needs. Zero means unknown: Evaluate must SKIP
// rather than invent a substitute.
type Input struct {
	Model string
	Quant string
	// ArtifactDigest is the runtime-bound content address when the serving
	// runtime supplied one. The quant string is never identity.
	ArtifactDigest string
	WeightsB       int64   // on-disk size; 0 unknown
	HaveGB         float64 // capacity input; HaveSrc defines whether it is a budget
	HaveSrc        string  // where HaveGB came from; empty if unmeasured
	// SharedMemory is true when device detection identified a shared host pool.
	// It remains true when --vram-gb replaces HaveGB so a
	// device-only allocator projection cannot be mistaken for whole-pool use.
	SharedMemory bool
	// FreeGB is GPU memory not currently committed elsewhere. Display only:
	// it moves minute to minute and must never reach a comparability key.
	FreeGB float64
	// HostAvailableBytes is an observed host-memory availability reading in
	// bytes, when measured separately from GPU FreeGB. Nil means unobserved.
	HostAvailableBytes *int64
	// Host is set when system memory is the pool being asked about.
	Host *HostMemory
	Ctx  int // requested context; 0 -> architecture max
	// KVBytes is bytes per KV element. 0 means f16 (2) was assumed.
	KVBytes float64
	KVSrc   string // "f16 (assumed)" / "OLLAMA_KV_CACHE_TYPE=q8_0"
	Backend string // ollama | llama-server | openai | ""
	Arch    Arch
	// AuthorSampling is what the artifact declares about sampler settings.
	AuthorSampling *AuthorSampling
	// Config and ConfigSource are the serving-runtime settings, when a
	// fingerprint supplied them. Empty source is historical, not measured.
	Config       map[string]string
	ConfigSource string
	Source       string // "GGUF metadata", "Ollama /api/show"
	// ResidentB is the server's own allocation (Ollama /api/ps size). Zero
	// means not observed. A running process is a measurement; file size is
	// not substituted for it.
	ResidentB   int64
	ResidentSrc string
	// ResidentRejected explains an allocation the runtime reported that cannot
	// be this model. The value itself is not kept.
	ResidentRejected string
	ResidentCtx      int // nonzero only when fitr loaded the model at this exact context
	// FitB is the final device-memory projection printed by llama-fit-params.
	// Zero means the binary was not run. The current adapter does not seal the
	// fitter's effective context or placement, so this remains descriptive and
	// cannot establish a point-specific verdict.
	FitB      int64
	FitSrc    string
	FitCannot bool // llama-fit-params could not stay inside device memory
	// LoadErr is set when --load was asked and the server refused. That is
	// a measurement (the box could not take the model), not a skip.
	LoadErr string
	// Timings overlay decode/prefill from saved runs at an exact ctx. Empty
	// means no overlay; never invent speed from file size.
	Timings []SavedTiming
	// RuntimeBuffers is an optional parsed llama.cpp load-log receipt supplied
	// via --server-log alongside a model for side-by-side reconciliation (#145).
	RuntimeBuffers *RuntimeBuffersReceipt
}

// SavedTiming is a measured decode/prefill at one request context.
type SavedTiming struct {
	Ctx        int
	DecodeTPS  float64
	PrefillTPS float64
}

// mulInt64 multiplies non-negative factors, reporting false rather than
// wrapping. A wrapped product is a negative size presented as a measurement.
func mulInt64(factors ...int64) (int64, bool) {
	out := int64(1)
	for _, f := range factors {
		if f < 0 {
			return 0, false
		}
		if f == 0 {
			return 0, true
		}
		if out > math.MaxInt64/f {
			return 0, false
		}
		out *= f
	}
	return out, true
}

// addInt64 sums non-negative terms, reporting false rather than wrapping.
func addInt64(terms ...int64) (int64, bool) {
	out := int64(0)
	for _, t := range terms {
		if t < 0 || out > math.MaxInt64-t {
			return 0, false
		}
		out += t
	}
	return out, true
}

// ReportSchema names the advise JSON contract. Every fitr JSON document
// carries one so a reader can tell what it is holding from the payload alone.
const ReportSchema = "fitr.advise.v1"

type Report struct {
	Schema         string    `json:"schema"`
	MemoryUnit     string    `json:"memory_unit,omitempty"`
	Tier           string    `json:"tier"`
	Model          string    `json:"model,omitempty"`
	Quant          string    `json:"quant,omitempty"`
	ArtifactDigest string    `json:"artifact_digest,omitempty"`
	Architecture   string    `json:"architecture,omitempty"`
	KVStrategy     string    `json:"kv_strategy,omitempty"`
	Why            string    `json:"why"`
	Remedy         string    `json:"remedy,omitempty"`
	KVRemedy       string    `json:"kv_remedy,omitempty"`
	Hint           string    `json:"hint,omitempty"`
	Flag           string    `json:"flag,omitempty"`
	FlagValue      int       `json:"flag_value,omitempty"`
	NeedGB         float64   `json:"need_gb,omitempty"`
	HaveGB         float64   `json:"have_gb,omitempty"`
	WeightsGB      float64   `json:"weights_gb,omitempty"`
	ObservedGB     float64   `json:"observed_gb,omitempty"`
	KVGB           float64   `json:"kv_gb,omitempty"`
	FitsGB         float64   `json:"fits_gb,omitempty"`
	Ctx            int       `json:"ctx,omitempty"`
	MaxCtx         int       `json:"max_ctx,omitempty"`
	TotalParamsB   float64   `json:"total_params_b,omitempty"`
	ActiveParamsB  float64   `json:"active_params_b,omitempty"`
	ActiveKnown    bool      `json:"active_known,omitempty"`
	Experts        int       `json:"experts,omitempty"`
	ExpertUsed     int       `json:"expert_used,omitempty"`
	Gaps           []string  `json:"gaps,omitempty"`
	Source         string    `json:"source,omitempty"`
	HaveSource     string    `json:"have_source,omitempty"`
	FreeGB         float64   `json:"free_gb,omitempty"`
	Fit            *FitTable `json:"context_fit,omitempty"`
	// Shape is the architecture this verdict was computed from. A fit verdict
	// is arithmetic over these values, so a reader who cannot see them cannot
	// check the arithmetic or tell which metadata source supplied it. Every
	// other claim here cites its evidence; this one was citing nothing.
	Shape *ArchShape `json:"architecture_shape,omitempty"`
	// AuthorSampling is the sampler configuration the artifact declares, when
	// it declares one. Absent means the file says nothing, which is the common
	// case and is reported as such rather than filled with a runtime default.
	AuthorSampling *AuthorSampling `json:"author_sampling,omitempty"`
	// Configuration is the provenance account for settings this projection
	// could cite. It is not a ranking and it does not fill a sampler default.
	Configuration *ConfigurationAccount `json:"configuration,omitempty"`
	// Residency predicts whether weights fit resident in the accelerator pool
	// or can load only by paging from storage (#146).
	Residency *ResidencyProjection `json:"residency,omitempty"`
	// RuntimeBuffers and BufferReconciliation carry parsed llama.cpp load-log
	// buffers and component-level reconciliation beside the projection (#145).
	RuntimeBuffers       *RuntimeBuffersReceipt `json:"runtime_buffers,omitempty"`
	BufferReconciliation *BufferReconciliation  `json:"buffer_reconciliation,omitempty"`
	// MemoryBudgets answers the dedicated and everyday questions separately
	// when system memory is the pool (#252).
	MemoryBudgets []MemoryBudget `json:"memory_budgets,omitempty"`
}

func (r Report) ExitCode() int {
	switch r.Tier {
	case LowMemory, Incompatible:
		return 3
	default:
		return 0
	}
}

func (r Report) Label() string {
	switch r.Tier {
	case Skip:
		return "SKIP"
	case LowMemory:
		return "low memory"
	default:
		return r.Tier
	}
}

// ContextFlag is the request-level knob that actually reduces KV for the
// serving runtime. Unknown OpenAI-compat servers do not get a guessed flag.
func ContextFlag(backend string) string {
	switch strings.ToLower(backend) {
	case "llama-server", "llamaserver":
		return "--ctx-size"
	case "openai":
		return ""
	default:
		return "num_ctx"
	}
}

// KVCacheFlag names the knob that sets KV cache dtype for a backend. An empty
// string means the runtime does not expose one, and no dtype remedy is
// offered rather than naming a flag the user cannot set.
func KVCacheFlag(backend string) string {
	switch strings.ToLower(backend) {
	case "llama-server", "llamaserver":
		return "--cache-type-k/--cache-type-v"
	case "openai":
		return ""
	case "ollama", "":
		return "OLLAMA_KV_CACHE_TYPE"
	}
	return ""
}

// kvCacheRemedy offers a quantized KV cache when the cache, not the weights,
// is what overflowed. q8_0 uses 34/32 bytes per element (1.0625, saving 46.9%
// against f16 once ggml's 32-element block fp16 scale is counted), so it buys
// back context that dtype was spending -- the third remedy next to "shorter
// window" and "smaller quant". It is only offered when it actually beats the
// f16 outcome, and it always says that the dtype is part of the device
// fingerprint: evidence measured under a different cache dtype is not
// comparable, so this is a re-measure, not a free win.
//
// elem is the current bytes per KV element and fitCtx is the window that fits
// at that dtype. A zero return means no honest improvement to offer.
func kvCacheRemedy(in Input, elem float64, ctx, fitCtx int, haveB float64) string {
	const q8Elem = kvQ8_0ElemBytes
	flag := KVCacheFlag(in.Backend)
	if flag == "" || elem <= q8Elem || in.WeightsB <= 0 {
		return ""
	}
	// Ctx 0 means "the model's max". The main path resolves that before
	// sizing the cache and the --fit path does not, so resolve here: a
	// remedy is offered for a real window or not at all.
	if ctx <= 0 {
		ctx = in.Arch.MaxCtx
	}
	if ctx <= 0 || (in.Arch.MaxCtx > 0 && ctx > in.Arch.MaxCtx) {
		return ""
	}
	perTok := in.Arch.kvBytesPerToken(q8Elem)
	if perTok <= 0 {
		return ""
	}
	// The recurrent state is fp32 and a cache dtype does not shrink it, so it
	// comes off the room a smaller KV element could buy back.
	fixedB := in.Arch.cacheFixedBytes(q8Elem)
	room := haveB - float64(in.WeightsB) - fixedB
	if room <= 0 {
		return ""
	}
	// Does the window the user actually asked for fit once the cache shrinks?
	if float64(ctx)*perTok <= room {
		fits := (float64(in.WeightsB) + float64(ctx)*perTok + fixedB) / GiB
		return fmt.Sprintf("%s=q8_0 keeps %d ctx -> fits in %s GiB; changes the fingerprint, so re-measure",
			flag, ctx, trim1(round1(fits)))
	}
	q8Ctx := (ctxTokens(room/perTok) / 256) * 256
	if q8Ctx < 512 || q8Ctx <= fitCtx {
		return ""
	}
	fits := (float64(in.WeightsB) + float64(q8Ctx)*perTok + fixedB) / GiB
	return fmt.Sprintf("%s=q8_0 raises the window to %d -> fits in %s GiB; changes the fingerprint, so re-measure",
		flag, q8Ctx, trim1(round1(fits)))
}

// ggml block geometry from llama.cpp 4a89937354190cef5a97baf8eeb17336105eb72d
// (ggml/src/ggml-common.h:194-256, src/llama-kv-cache.cpp:1280-1282).
// Each quantized KV type stores 32 elements per block plus fp16 scale metadata:
//   - q4_0: 2-byte fp16 scale + 16 packed bytes = 18 bytes / 32 elements (0.5625 B/elem)
//   - q4_1: two 2-byte fp16 values + 16 packed bytes = 20 bytes / 32 elements (0.625 B/elem)
//   - q8_0: 2-byte fp16 scale + 32 int8 bytes = 34 bytes / 32 elements (1.0625 B/elem)
//
// All three ratios have denominator 32, so they are exact in float64.
const (
	ggmlQuantBlockSize = 32
	kvQ8_0ElemBytes    = 34.0 / 32.0
	kvQ4_0ElemBytes    = 18.0 / 32.0
	kvQ4_1ElemBytes    = 20.0 / 32.0
)

// KVRowBytes returns the exact ggml_row_size in bytes for one row of elements
// at dtype, matching llama.cpp 4a89937354190cef5a97baf8eeb17336105eb72d.
// Quantized block types require elements to be a positive multiple of 32.
func KVRowBytes(dtype string, elements int) (int64, bool) {
	if elements <= 0 {
		return 0, false
	}
	blockSize, typeSize, ok := kvBlockLayout(dtype)
	if !ok || elements%blockSize != 0 {
		return 0, false
	}
	blocks := int64(elements / blockSize)
	if blocks > math.MaxInt64/typeSize {
		return 0, false
	}
	return blocks * typeSize, true
}

func kvBlockLayout(dtype string) (blockSize int, typeSize int64, ok bool) {
	switch strings.ToLower(strings.TrimSpace(dtype)) {
	case "f16", "float16", "fp16", "bf16", "bfloat16":
		return 1, 2, true
	case "f32", "float32", "fp32":
		return 1, 4, true
	case "q8_0", "q8":
		return ggmlQuantBlockSize, 34, true
	case "q4_0":
		return ggmlQuantBlockSize, 18, true
	case "q4_1":
		return ggmlQuantBlockSize, 20, true
	}
	return 0, 0, false
}

// KVElemBytes maps a cache dtype name onto bytes per element, including
// ggml's 32-element block scale metadata for quantized types. Unknown
// names return ok=false so the caller assumes f16 and says so, rather
// than inventing a packing.
func KVElemBytes(dtype string) (float64, bool) {
	switch strings.ToLower(strings.TrimSpace(dtype)) {
	case "f16", "float16", "fp16", "bf16", "bfloat16":
		return 2, true
	case "f32", "float32", "fp32":
		return 4, true
	case "q8_0", "q8":
		return kvQ8_0ElemBytes, true
	case "q4_0":
		return kvQ4_0ElemBytes, true
	case "q4_1":
		return kvQ4_1ElemBytes, true
	}
	return 0, false
}

func kvElemBytes(in Input) (float64, string, bool) {
	if in.KVBytes > 0 {
		src := in.KVSrc
		if src == "" {
			src = "supplied"
		}
		return in.KVBytes, src, false
	}
	return 2, "f16 (assumed; KV cache dtype not measured)", true
}

func Evaluate(in Input) Report {
	r := evaluateCore(in)
	r.Schema = ReportSchema
	r.MemoryUnit = "GiB"
	r.FreeGB = in.FreeGB
	r.Fit = contextFit(in, r.FlagValue)
	r.Configuration = configurationFrom(in)
	r.Residency = residencyFrom(in)
	r.MemoryBudgets = memoryBudgets(in)
	if r.Residency != nil && r.Residency.State == ResidencyPaged && r.Residency.Consequence != "" {
		r.Gaps = append(r.Gaps, "residency=paged: "+r.Residency.Consequence)
	}
	if in.RuntimeBuffers != nil {
		cp := *in.RuntimeBuffers
		r.RuntimeBuffers = &cp
		r.BufferReconciliation = reconcileReportBuffers(in, r)
		if cp.FailedAllocation != nil {
			r.Gaps = append(r.Gaps, fmt.Sprintf("runtime allocation failed (%s %s): %s",
				cp.FailedAllocation.Device, cp.FailedAllocation.Kind, cp.FailedAllocation.LeverHint))
		}
	}
	return r
}

func residencyFrom(in Input) *ResidencyProjection {
	if in.WeightsB <= 0 {
		return nil
	}
	var poolPtr, hostAvailPtr *int64
	if in.HaveGB > 0 && in.HaveGB < float64(math.MaxInt64)/GiB {
		v := int64(in.HaveGB * GiB)
		poolPtr = &v
	}
	if in.HostAvailableBytes != nil && *in.HostAvailableBytes > 0 {
		v := *in.HostAvailableBytes
		hostAvailPtr = &v
	}
	proj := ProjectResidency(in.WeightsB, poolPtr, hostAvailPtr)
	return &proj
}

func evaluateCore(in Input) Report {
	r := newCoreReport(in)
	if in.HaveGB <= 0 {
		r.Tier = Skip
		r.Why = "GPU memory was not measured"
		if r.ObservedGB > 0 {
			r.Why = fmt.Sprintf("GPU memory was not measured; model is resident at %s GiB", trim1(r.ObservedGB))
		}
		r.Hint = "pass --vram-gb N, or run where nvidia-smi / unified memory / drm sysfs is readable"
		return r
	}
	r.HaveGB = round1(in.HaveGB)
	haveB := in.HaveGB * GiB

	if in.LoadErr != "" {
		r.Tier = Incompatible
		r.Why = "server refused the load: " + in.LoadErr
		r.Remedy = "try a smaller quant, or a shorter context (num_ctx=2048)"
		r.Source = "observed load failure"
		return r
	}
	if evaluateResident(in, haveB, &r) {
		return r
	}
	if in.FitB > 0 {
		return evaluateFit(in, r)
	}
	if automaticSharedMemoryCapacity(in) {
		return evaluateAutomaticSharedMemoryCapacity(in, haveB, r)
	}
	// A hybrid whose artifact determines both halves of its cache -- the layers
	// that scale with context, and the fixed recurrent state held by the rest
	// -- is projected like any other estimate. The refusal below is for the
	// hybrids whose allocation the metadata genuinely does not describe, which
	// is what it was always meant to cover.
	if in.Arch.Hybrid && !in.Arch.intervalHybridProjectable() {
		r.Tier = Skip
		r.Why = "hybrid recurrent architecture cannot be safely projected from weights plus a conventional KV cache"
		r.Hint = allocationHint(in.Backend)
		r.Gaps = append(r.Gaps, "recurrent state and other runtime allocation were not measured")
		return r
	}
	return evaluateWeightsAndKV(in, haveB, r)
}

func newCoreReport(in Input) Report {
	r := Report{
		Model:          in.Model,
		Quant:          in.Quant,
		ArtifactDigest: in.ArtifactDigest,
		Architecture:   in.Arch.ShapeClass(),
		KVStrategy:     in.Arch.KVStrategy(),
		Shape:          in.Arch.Shape(),
		AuthorSampling: in.AuthorSampling,
		Source:         in.Source,
		HaveSource:     in.HaveSrc,
		MaxCtx:         in.Arch.MaxCtx,
		Experts:        in.Arch.Experts,
		ExpertUsed:     in.Arch.ExpertUsed,
	}
	if in.Arch.Params > 0 {
		r.TotalParamsB = float64(in.Arch.Params) / 1e9
	}
	if n, ok := in.Arch.ActiveParams(); ok {
		r.ActiveKnown = true
		r.ActiveParamsB = float64(n) / 1e9
	} else if in.Arch.Experts > 0 {
		r.Gaps = append(r.Gaps, "MoE detected but active params not sized (need expert FFN length)")
	}

	if in.ResidentB > 0 {
		r.ObservedGB = round1(float64(in.ResidentB) / GiB)
	}
	if in.WeightsB > 0 {
		r.WeightsGB = round1(float64(in.WeightsB) / GiB)
	}
	if in.ResidentRejected != "" {
		r.Gaps = append(r.Gaps, in.ResidentRejected)
	}
	if in.Host != nil && in.Host.PlacementAssumed {
		r.Gaps = append(r.Gaps, hostAssumedGap)
	}
	if automaticSharedMemoryCapacity(in) && in.FreeGB <= 0 && in.HostAvailableBytes == nil {
		r.Gaps = append(r.Gaps,
			"shared pool includes the operating system and other processes; whole-pool available memory was not measured")
	}
	return r
}

func evaluateResident(in Input, haveB float64, r *Report) bool {
	if in.ResidentB <= 0 {
		return false
	}
	if float64(in.ResidentB) > haveB {
		// The process is running. Calling that Incompatible would
		// trust a budget reading over a live allocation.
		r.Tier = Skip
		r.Why = fmt.Sprintf("resident %s GiB exceeds the %s GiB budget reading; the process is running, so the budget is the suspect number",
			trim1(r.ObservedGB), trim1(r.HaveGB))
		r.Hint = "pass --vram-gb N if the card is larger than what fitr read"
		r.Source = in.ResidentSrc
		if r.Source == "" {
			r.Source = "observed resident"
		}
		return true
	}
	if sharedMemoryPool(in) {
		return evaluateSharedMemoryResident(in, r)
	}
	if requested := requestedResidentContext(in); requested > 0 {
		if in.ResidentCtx != requested {
			r.Gaps = append(r.Gaps,
				"resident allocation was not observed at the requested context, so it does not prove that point")
			return false
		}
		r.Tier = Compatible
		r.NeedGB = r.ObservedGB
		r.Ctx = requested
		r.Why = fmt.Sprintf("resident %s GiB of %s GiB available at the requested %d context (measured)",
			trim1(r.ObservedGB), trim1(r.HaveGB), requested)
		r.Source = residentSource(in)
		r.Gaps = append(r.Gaps,
			"resident is total runtime allocation; its non-weight, non-KV remainder is derived")
		if in.Arch.Hybrid {
			r.Gaps = append(r.Gaps, "hybrid recurrent state is included in the measured allocation")
		}
		return true
	}
	// Observed fit at the current load. A requested --ctx still needs
	// architecture to size; without one, this is the answer.
	if in.Ctx <= 0 || !in.Arch.KVReady() {
		r.Tier = Compatible
		r.NeedGB = r.ObservedGB
		r.Why = fmt.Sprintf("resident %s GiB of %s GiB available (measured)", trim1(r.ObservedGB), trim1(r.HaveGB))
		r.Source = residentSource(in)
		r.Gaps = append(r.Gaps, "resident is total runtime allocation; its non-weight, non-KV remainder is derived")
		if !in.Arch.KVReady() {
			r.Gaps = append(r.Gaps, "other context lengths not sized (no GGUF architecture)")
		}
		return true
	}
	r.Gaps = append(r.Gaps, "current resident "+trim1(r.ObservedGB)+" GiB (measured)")
	return false
}

func evaluateSharedMemoryResident(in Input, r *Report) bool {
	if !residentMatchesRequestedContext(in) {
		r.Gaps = append(r.Gaps,
			"resident allocation was not observed at the requested context, so it does not prove that point")
		return false
	}
	r.Tier = Compatible
	r.NeedGB = r.ObservedGB
	r.Ctx = in.ResidentCtx
	capacity := fmt.Sprintf("the %s GiB declared planning budget", trim1(r.HaveGB))
	if automaticSharedMemoryCapacity(in) {
		capacity = fmt.Sprintf("the %s GiB addressable shared pool", trim1(r.HaveGB))
	}
	r.Why = fmt.Sprintf("resident %s GiB within %s at the requested %d context (measured)",
		trim1(r.ObservedGB), capacity, in.ResidentCtx)
	r.Source = residentSource(in)
	r.Gaps = append(r.Gaps,
		"runtime allocation proves this loaded point; it does not establish a reusable free-memory budget")
	return true
}

func residentMatchesRequestedContext(in Input) bool {
	if in.ResidentCtx <= 0 {
		return false
	}
	requested := requestedResidentContext(in)
	return requested > 0 && in.ResidentCtx == requested
}

func requestedResidentContext(in Input) int {
	if in.Ctx > 0 {
		return in.Ctx
	}
	return in.Arch.MaxCtx
}

func residentSource(in Input) string {
	if in.ResidentSrc != "" {
		return in.ResidentSrc
	}
	return "observed resident"
}

func sharedMemoryPool(in Input) bool {
	return in.SharedMemory || wholeSystemUnifiedMemorySource(in.HaveSrc)
}

func wholeSystemUnifiedMemorySource(src string) bool {
	switch strings.TrimSpace(src) {
	case device.NVIDIAUnifiedMemorySource, device.NVIDIAUnifiedProbeSource,
		device.AppleLegacyRAMSource, device.AMDGTTMappingSource, "system physical memory":
		return true
	default:
		return false
	}
}

func automaticSharedMemoryCapacity(in Input) bool {
	return sharedMemoryPool(in) && !strings.HasPrefix(strings.TrimSpace(in.HaveSrc), "--vram-gb")
}

func evaluateAutomaticSharedMemoryCapacity(in Input, haveB float64, r Report) Report {
	r.Gaps = append(r.Gaps,
		"automatic shared-memory capacity is not a safe planning budget after the operating system, other processes, and runtime reserve")
	if in.Arch.Hybrid && (in.Host == nil || !in.Arch.intervalHybridProjectable()) {
		return evaluateAutomaticSharedMemoryHybrid(in, haveB, r)
	}
	lower := evaluateWeightsAndKV(in, haveB, r)
	constrainAutomaticSharedMemoryClaim(&lower, in.Backend, in.Host != nil && in.HostAvailableBytes != nil)
	return lower
}

func allocationHint(backend string) string {
	if backend == "llama-server" || backend == "llamaserver" {
		return "inspect recorded allocations with fitr advise --server-log FILE"
	}
	return "use --load with Ollama for allocation. --vram-gb N sets a planning budget only"
}

func evaluateAutomaticSharedMemoryHybrid(in Input, haveB float64, r Report) Report {
	if in.WeightsB > 0 {
		r.WeightsGB = round1(float64(in.WeightsB) / GiB)
	}
	if in.WeightsB > 0 && float64(in.WeightsB) > haveB {
		r.Tier = Skip
		r.NeedGB = r.WeightsGB
		r.Why = fmt.Sprintf("artifact bytes are %s GiB, above the %s GiB addressable shared pool, but mmap, paging, and partial placement were not measured",
			trim1(r.WeightsGB), trim1(r.HaveGB))
		r.Hint = "try a smaller quant, or verify a runtime-supported mmap or partial-placement configuration outside this projection"
		return r
	}
	r.Tier = Skip
	r.Why = "the model's known allocation does not exceed physical capacity, but safe available shared memory was not measured"
	r.Hint = allocationHint(in.Backend)
	r.Gaps = append(r.Gaps,
		"hybrid recurrent state and host/device allocation domains were not reconciled")
	return r
}

func constrainAutomaticSharedMemoryClaim(r *Report, backend string, hostMeasured bool) {
	switch r.Tier {
	case Compatible:
		r.Tier = Skip
		r.Why = fmt.Sprintf("%d ctx has a %s GiB weights-plus-KV projection within the %s GiB addressable pool, but safe available shared memory was not measured",
			r.Ctx, trim1(r.NeedGB), trim1(r.HaveGB))
		if hostMeasured {
			r.Why = fmt.Sprintf("%d ctx projects %s GiB of weights plus KV within %s GiB of physical memory; that is not a measured fit",
				r.Ctx, trim1(r.NeedGB), trim1(r.HaveGB))
		}
		r.Hint = allocationHint(backend)
	case LowMemory:
		r.Tier = Skip
		r.Why = fmt.Sprintf("%d ctx projects %s GiB of artifact bytes plus KV, above the %s GiB addressable pool, but mmap, paging, partial placement, and safe availability were not measured",
			r.Ctx, trim1(r.NeedGB), trim1(r.HaveGB))
		r.Hint = "try a smaller quant or shorter context, or verify a resolved runtime configuration with an exact-context load receipt"
		r.Remedy = ""
		clearShorterContextClaim(r)
	case Incompatible:
		r.Tier = Skip
		r.Why = fmt.Sprintf("the full-residency artifact projection is %s GiB, above the %s GiB addressable pool, but mmap, paging, partial placement, and safe availability were not measured",
			trim1(r.NeedGB), trim1(r.HaveGB))
		r.Hint = "try a smaller quant or verify a resolved runtime configuration with an exact-context load receipt"
		r.Remedy = ""
		clearShorterContextClaim(r)
	}
}

func clearShorterContextClaim(r *Report) {
	r.Flag = ""
	r.FlagValue = 0
	r.FitsGB = 0
	r.KVRemedy = ""
}

func evaluateFit(in Input, r Report) Report {
	r.NeedGB = round1(float64(in.FitB) / GiB)
	if in.FitSrc != "" {
		r.Source = in.FitSrc
	}
	r.Tier = Skip
	r.Why = fmt.Sprintf("llama-fit-params projected %s GiB of device memory, but its effective context and placement were not captured",
		trim1(r.NeedGB))
	r.Hint = "inspect allocation with --load for an installed Ollama model or --runtime-memory for a loaded llama-server router model; omit --fit for the weights-plus-KV projection"
	r.Gaps = append(r.Gaps,
		"allocator projection is not bound to final context, offload, tensor placement, binary version, or host-memory use")
	if in.FitCannot {
		r.Gaps = append(r.Gaps, "the fitter's final status did not satisfy its device-memory target")
	}
	if automaticSharedMemoryCapacity(in) {
		r.Gaps = append(r.Gaps,
			"automatic shared-memory capacity is not a safe whole-pool budget")
	} else if sharedMemoryPool(in) {
		r.Gaps = append(r.Gaps,
			"host and device allocations share one physical pool and were not reconciled")
	}
	return r
}

func evaluateWeightsAndKV(in Input, haveB float64, r Report) Report {
	prepared, ok := prepareWeightsAndKV(in, haveB, r)
	if !ok {
		return prepared.report
	}
	return evaluateKVContext(in, haveB, prepared)
}

type weightsAndKVEstimate struct {
	report Report
	elem   float64
	ctx    int
}

func prepareWeightsAndKV(in Input, haveB float64, r Report) (weightsAndKVEstimate, bool) {
	if in.WeightsB <= 0 {
		r.Tier = Skip
		r.Why = "model weights were not measured"
		r.Hint = "pass a .gguf path, or use Ollama so /api/show exposes size"
		return weightsAndKVEstimate{report: r}, false
	}
	r.WeightsGB = round1(float64(in.WeightsB) / GiB)

	if float64(in.WeightsB) > haveB {
		r.Tier = Incompatible
		r.Why = fmt.Sprintf("weights alone are %s GiB; %s GiB available", trim1(r.WeightsGB), trim1(r.HaveGB))
		r.Remedy = "try a smaller quant, or runtime-supported partial/CPU placement; performance is a separate measurement and placement must match for comparison"
		r.Gaps = append(r.Gaps, "other runtime allocation not included")
		return weightsAndKVEstimate{report: r}, false
	}

	elem, kvSrc, assumed := kvElemBytes(in)
	if assumed {
		r.Gaps = append(r.Gaps, kvSrc)
	} else if kvSrc != "" {
		r.Gaps = append(r.Gaps, "KV dtype "+kvSrc)
	}

	if !in.Arch.KVReady() {
		note, hint := in.Arch.UnsizableReason()
		r.Tier = Skip
		r.Why = fmt.Sprintf("weights fit (%s GiB of %s GiB) but the KV cache was not sized",
			trim1(r.WeightsGB), trim1(r.HaveGB))
		r.Hint = hint
		r.Gaps = append(r.Gaps, note)
		return weightsAndKVEstimate{report: r}, false
	}
	if in.Arch.KeyLength == 0 {
		r.Gaps = append(r.Gaps, "attention head dim assumed embed/heads (key_length missing)")
	}

	ctx := in.Ctx
	if ctx <= 0 {
		ctx = in.Arch.MaxCtx
	}
	if ctx <= 0 {
		r.Tier = Skip
		r.Why = "no context length in metadata"
		r.Hint = "pass --ctx N"
		return weightsAndKVEstimate{report: r}, false
	}
	r.Ctx = ctx
	if automaticSharedMemoryCapacity(in) && aboveDeclaredContext(in.Arch, ctx) {
		skipAboveDeclaredContext(&r, in.Arch, ctx)
		return weightsAndKVEstimate{report: r}, false
	}
	return weightsAndKVEstimate{report: r, elem: elem, ctx: ctx}, true
}

func aboveDeclaredContext(a Arch, ctx int) bool { return a.MaxCtx > 0 && ctx > a.MaxCtx }

// Memory for a window the model does not declare is not a fit for it.
func skipAboveDeclaredContext(r *Report, a Arch, ctx int) {
	r.Tier = Skip
	r.Why = fmt.Sprintf("%d ctx is above the %d the model declares", ctx, a.MaxCtx)
	r.Hint = fmt.Sprintf("pass --ctx %d or less", a.MaxCtx)
}

func fittingContext(r Report, a Arch, ctx int) Report {
	if aboveDeclaredContext(a, ctx) {
		skipAboveDeclaredContext(&r, a, ctx)
		return r
	}
	r.Tier = Compatible
	r.Why = fmt.Sprintf("%d ctx needs %s GiB; %s GiB available", ctx, trim1(r.NeedGB), trim1(r.HaveGB))
	return r
}

func evaluateKVContext(in Input, haveB float64, prepared weightsAndKVEstimate) Report {
	r, elem, ctx := prepared.report, prepared.elem, prepared.ctx
	perTok := in.Arch.kvBytesPerToken(elem)
	// The --fit branch already refuses a non-positive per-token cost; this
	// path divided and compared without checking. An unsizable cache is a
	// SKIP, never a fit verdict computed from a number that cannot be real.
	if perTok <= 0 {
		note, hint := in.Arch.UnsizableReason()
		r.Tier = Skip
		r.Why = "the KV cache could not be sized from this architecture"
		r.Hint = hint
		r.Gaps = append(r.Gaps, note)
		return r
	}
	// A hybrid's recurrent state is part of the cache and does not scale with
	// context, so it is added once here and subtracted from the room available
	// to the scaling half below.
	fixedB := in.Arch.cacheFixedBytes(elem)
	kvB := perTok*float64(ctx) + fixedB
	r.KVGB = round1(kvB / GiB)
	needB := float64(in.WeightsB) + kvB
	r.NeedGB = round1(needB / GiB)
	r.Gaps = append(r.Gaps, projectionScope(in.Arch)...)

	flag := ContextFlag(in.Backend)
	if needB <= haveB {
		return fittingContext(r, in.Arch, ctx)
	}

	// Largest context that still fits, aligned down to 256. Below 512 is not
	// a useful chat window - treat as incompatible even though weights fit.
	maxTok := (haveB - float64(in.WeightsB) - fixedB) / perTok
	fitCtx := min(ctxTokens(maxTok), ctx)
	if in.Arch.MaxCtx > 0 {
		fitCtx = min(fitCtx, in.Arch.MaxCtx)
	}
	fitCtx = (fitCtx / 256) * 256
	if fitCtx < 512 {
		r.Tier = Incompatible
		r.Why = fmt.Sprintf("%d ctx needs %s GiB; %s GiB available", ctx, trim1(r.NeedGB), trim1(r.HaveGB))
		r.Remedy = "try a smaller quant; even a 512-token window does not fit next to the weights"
		r.KVRemedy = kvCacheRemedy(in, elem, ctx, fitCtx, haveB)
		return r
	}
	fitB := float64(in.WeightsB) + perTok*float64(fitCtx) + fixedB
	r.Tier = LowMemory
	r.Flag = flag
	r.FlagValue = fitCtx
	r.FitsGB = round1(fitB / GiB)
	r.Why = fmt.Sprintf("%d ctx needs %s GiB; %s GiB available", ctx, trim1(r.NeedGB), trim1(r.HaveGB))
	r.Remedy = remedyLine(flag, fitCtx, r.FitsGB)
	r.KVRemedy = kvCacheRemedy(in, elem, ctx, fitCtx, haveB)
	return r
}

func remedyLine(flag string, ctx int, fits float64) string {
	n := trim1(fits)
	if flag == "" {
		return fmt.Sprintf("try a shorter context (%d) -> fits in %s GiB", ctx, n)
	}
	return fmt.Sprintf("try %s=%d -> fits in %s GiB", flag, ctx, n)
}

// ctxTokens turns a token budget into a count. The quotient comes from
// user-supplied memory and context figures, and converting a float64 outside
// int range is undefined in Go, so it is clamped. No real context window
// approaches the ceiling; anything that does is already not a measurement.
func ctxTokens(tokens float64) int {
	if math.IsNaN(tokens) || tokens <= 0 {
		return 0
	}
	if tokens > math.MaxInt32 {
		return math.MaxInt32
	}
	return int(tokens)
}

// round1 rounds to one decimal for display. Converting a float64 outside
// int64's range is undefined in Go and in practice yields the most negative
// int64, so an oversized GiB figure printed as a large negative number. Values
// that cannot survive the conversion are returned unrounded: a wrong-looking
// big number is a visible fault, a negative one reads as a real measurement.
func round1(v float64) float64 {
	const lim = float64(math.MaxInt64) / 10
	if math.IsNaN(v) || math.IsInf(v, 0) || v > lim || v < -lim {
		return v
	}
	return math.Floor(v*10+0.5) / 10
}

func trim1(v float64) string {
	return strconv.FormatFloat(v, 'f', 1, 64)
}

// adviseLabelWidth holds "  [incompatible]", the widest label in the report,
// so every value in the block starts in the same column.
const adviseLabelWidth = 17

// Write prints the human report. SKIP never prints a 0.0 GiB budget as if it
// were a measurement.
func Write(w io.Writer, r Report) {
	width := render.Width()
	var bits []string
	if r.Model != "" {
		bits = append(bits, render.SingleLine(r.Model))
	}
	if r.Quant != "" {
		bits = append(bits, render.SingleLine(r.Quant))
	}
	if p := formatParams(&r); p != "" {
		bits = append(bits, p)
	}
	if len(bits) > 0 {
		fmt.Fprintf(w, "  %s\n\n", strings.Join(bits, "  "))
	}
	if shape := strings.TrimSpace(strings.Join([]string{r.Architecture, r.KVStrategy}, "  ")); shape != "" {
		render.Field(w, "  shape", adviseLabelWidth, shape, width)
	}
	if digest := analysis.ShortDigest(r.ArtifactDigest); digest != "" {
		render.Field(w, "  artifact", adviseLabelWidth, "sha256:"+digest+"  (quant string is a recipe label, not identity)", width)
	}
	render.Field(w, "  ["+render.SingleLine(r.Label())+"]", adviseLabelWidth, r.Why, width)
	writeMemoryBudgets(w, r.MemoryBudgets, width)
	if r.Residency != nil && r.Residency.State == ResidencyPaged {
		render.Field(w, "  residency", adviseLabelWidth, formatResidencyCliff(*r.Residency), width)
	}
	if r.Remedy != "" {
		render.Field(w, "  try", adviseLabelWidth, r.Remedy, width)
	}
	if r.KVRemedy != "" {
		render.Field(w, "  or", adviseLabelWidth, r.KVRemedy, width)
	}
	if r.Hint != "" {
		render.Field(w, "  hint", adviseLabelWidth, r.Hint, width)
	}
	for _, g := range r.Gaps {
		render.Field(w, "  note", adviseLabelWidth, g, width)
	}
	if lines := r.Configuration.Lines(); len(lines) > 0 {
		for _, line := range lines {
			render.Field(w, "  setting", adviseLabelWidth, line, width)
		}
	} else if sampling := r.AuthorSampling.Summary(); sampling != "" {
		// Printed only when the artifact actually declares settings, which is
		// uncommon. Saying "declares none" on every ordinary model would be
		// noise; the JSON carries the absence for anyone who needs it.
		render.Field(w, "  sampling", adviseLabelWidth, sampling, width)
	}
	if r.Source != "" {
		render.Field(w, "  source", adviseLabelWidth, r.Source, width)
	}
	writeAdviseMemory(w, &r, width)
	if r.RuntimeBuffers != nil {
		WriteRuntimeBuffers(w, r.RuntimeBuffers, r.BufferReconciliation, width)
	}
	if r.Fit != nil && len(r.Fit.Points) > 0 {
		render.WriteContextFit(w, fitPresentation(*r.Fit), "auto")
	}
}

func writeAdviseMemory(w io.Writer, r *Report, width int) {
	if r.HaveSource == "" || r.Tier == Skip {
		return
	}
	render.Field(w, "  memory", adviseLabelWidth,
		fmt.Sprintf("%s GiB (%s)", trim1(r.HaveGB), render.SingleLine(r.HaveSource)), width)
	// The verdict above is computed against the whole card, which is the
	// right question only on a machine doing nothing else. Say what is
	// actually free when that is a materially different number, because
	// "compatible" is cold comfort if the model cannot load right now.
	if r.FreeGB > 0 && r.WeightsGB > 0 && r.FreeGB < r.WeightsGB {
		render.Field(w, "  ! free now", adviseLabelWidth, fmt.Sprintf(
			"%s GiB, less than this model's %s GiB of weights. The verdict above "+
				"assumes the card is yours; right now it is not",
			trim1(r.FreeGB), trim1(r.WeightsGB)), width)
	}
}

func fitPresentation(t FitTable) render.ContextFit {
	out := render.ContextFit{
		HaveGB: t.HaveGB, HaveSource: t.HaveSrc,
		CapacityOnly: t.HaveSemantics == "addressable_capacity", Note: t.Note,
	}
	for _, p := range t.Points {
		marginGB := p.HeadroomGB
		if p.CapacityDeltaGB != nil {
			marginGB = *p.CapacityDeltaGB
		}
		out.Points = append(out.Points, render.ContextFitPoint{
			Ctx: p.Ctx, Tier: p.Tier, WeightsGB: p.WeightsGB, KVGB: p.KVGB, KVUnknown: p.KVUnknown,
			OtherGB: p.OtherGB, OtherKnown: p.OtherKnown,
			NeedGB: p.NeedGB, MarginGB: marginGB,
			DecodeTPS: p.DecodeTPS, PrefillTPS: p.PrefillTPS,
			Requested: p.Requested, Suggested: p.Suggested, Note: p.Note,
		})
	}
	return out
}

func formatParams(r *Report) string {
	total := ""
	if r.TotalParamsB > 0 {
		total = trim1(r.TotalParamsB) + "B"
	}
	if r.Experts <= 0 || (total == "" && !r.ActiveKnown) {
		return total
	}
	if !r.ActiveKnown {
		return total + " total (MoE; active params not sized)"
	}
	prefix := total + " total, "
	if total == "" {
		prefix = "total unknown, ~"
	}
	return prefix + fmt.Sprintf("%.1fB active (MoE %d of %d)", r.ActiveParamsB, r.ExpertUsed, r.Experts)
}

// ApplyPlan is the copy-paste to persist a measured context. Mutates is
// always false: fitr prints these commands, it never restarts a server.
type ApplyPlan struct {
	Model        string   `json:"model,omitempty"`
	Ctx          int      `json:"ctx"`
	Backend      string   `json:"backend,omitempty"`
	Mutates      bool     `json:"mutates"`
	Note         string   `json:"note"`
	Steps        []string `json:"steps"`
	ServingCtx   int      `json:"serving_ctx,omitempty"`
	ServingKnown bool     `json:"serving_known,omitempty"`
}

// PlanApply names the commands that persist ctx on a serving runtime.
// Unknown or empty backend prints every known recipe rather than guessing.
func PlanApply(backend, model string, ctxN int) ApplyPlan {
	p := ApplyPlan{
		Model:   model,
		Ctx:     ctxN,
		Backend: strings.ToLower(backend),
		Mutates: false,
		Note:    "fitr does not restart or mutate the serving process",
	}
	switch p.Backend {
	case "ollama":
		p.Steps = applyOllama(model, ctxN)
	case "llama-server", "llamaserver":
		p.Backend = "llama-server"
		p.Steps = applyLlama(ctxN)
	case "openai":
		p.Steps = applyOpenAI(ctxN)
	default:
		p.Backend = ""
		p.Steps = append(p.Steps, "ollama:")
		p.Steps = append(p.Steps, applyOllama(model, ctxN)...)
		p.Steps = append(p.Steps, "llama-server:")
		p.Steps = append(p.Steps, applyLlama(ctxN)...)
		p.Steps = append(p.Steps, "openai-compat:")
		p.Steps = append(p.Steps, applyOpenAI(ctxN)...)
	}
	return p
}

func applyOllama(model string, ctxN int) []string {
	from := model
	if from == "" {
		from = "<model>"
	}
	tag := fmt.Sprintf("%s-ctx%d", from, ctxN)
	return []string{
		fmt.Sprintf("per-request: already what `fitr run --ctx %d` sends as options.num_ctx", ctxN),
		fmt.Sprintf("persist a derived tag: write a Modelfile with FROM %s and PARAMETER num_ctx %d", from, ctxN),
		fmt.Sprintf("then: ollama create %s -f Modelfile", tag),
	}
}

func applyLlama(ctxN int) []string {
	return []string{
		"KV is allocated at launch; a per-request n_ctx cannot grow it",
		fmt.Sprintf("restart with: llama-server -m <your.gguf> --ctx-size %d", ctxN),
	}
}

func applyOpenAI(ctxN int) []string {
	return []string{
		"context is launch-time on these servers; flag names differ",
		fmt.Sprintf("vLLM: --max-model-len %d", ctxN),
		fmt.Sprintf("SGLang: --context-length %d", ctxN),
		"LM Studio: set context length in the server UI",
	}
}

// WriteApply prints the human form. Never claims fitr ran the commands.
func WriteApply(w io.Writer, p ApplyPlan) {
	width := render.Width()
	fmt.Fprintln(w, "  apply prints how to persist a measured context.")
	render.Field(w, "", 2, render.SingleLine(p.Note)+".", width)
	fmt.Fprintln(w)
	if p.Model != "" {
		fmt.Fprintf(w, "  model          %s\n", render.SingleLine(p.Model))
	}
	fmt.Fprintf(w, "  ctx            %d\n", p.Ctx)
	if p.Backend != "" {
		fmt.Fprintf(w, "  runtime        %s\n", render.SingleLine(p.Backend))
	}
	if p.ServingKnown && p.ServingCtx > 0 {
		if p.ServingCtx == p.Ctx {
			fmt.Fprintf(w, "  serving        %d (this process already has this window)\n", p.ServingCtx)
		} else {
			fmt.Fprintf(w, "  serving        %d\n", p.ServingCtx)
		}
	}
	fmt.Fprintln(w)
	for _, s := range p.Steps {
		if strings.HasSuffix(s, ":") && !strings.Contains(s, " ") {
			fmt.Fprintf(w, "  %s\n", render.SingleLine(s))
			continue
		}
		// A step is prose plus, sometimes, a command. Wrap it under its own
		// indent rather than letting the terminal break it at an arbitrary
		// column: a step the reader has to reassemble is a step they mistype.
		render.Field(w, "", 4, s, width)
	}
}

// maxArchDim bounds a single architecture dimension. The largest real models
// are three orders of magnitude below this, so it rejects nothing genuine
// while keeping products of these fields far inside int64. A GGUF header is
// an untrusted file: a corrupt or hostile one declaring a block count near
// 2^62 overflowed the KV arithmetic to a NEGATIVE bytes-per-token, and advise
// then reported "compatible" for a model that does not fit, with a negative
// GiB figure printed next to it. Wrong in the direction that matters.
const maxArchDim = 1 << 20

func asString(v any) string {
	s, _ := v.(string)
	return s
}
