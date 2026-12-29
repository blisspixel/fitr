# Design: what fitr believes and why

A new model lands every few days. The datacenter number is not your number.
The post skipped the quant. The leaderboard ran on someone else's GPU. fitr
is being built to determine what local AI actually works for a declared
workload on this machine, what evidence proves it, and which configuration
gives the best validated outcome. FIT, behavior, burst performance, typed
tradeoff experiments, fresh configuration confirmation, and the first bounded
validated-work contract ship today. Broader explanation and workload coverage
are the pre-1.0 direction.

The default measurement path is five commands (`fitr` → `advise` → `run` →
`apply` → `board`). A declared-workload path adds `fitr decide --spec` after a
sealed result exists.
Bare `fitr` is the installed inventory: measured, unproven, incompatible, or
stale, each with one next command. Architecture, when known, adds a compact
context-fit graph. A measured non-default ctx asks `apply` until the server
is already serving that window. `fitr <model>` is named advise. Unmeasured
is a candidate, never a recommendation.

The interior is strict so that surface can be trusted. You should not need
the vocabulary below to get through Thursday night. You should be able to
see it when you look.

The current product loop establishes FIT, BEHAVIOR, burst PERFORMANCE, typed
TRADEOFF experiments, direct EXPLAIN diagnoses, and one fixed VALIDATED WORK
contract. Fresh confirmation is separate from exploration. The pre-1.0 work
generalizes confirmation across more experiment families and builds COVERAGE. These are
separate evidence views, not ingredients in one score. A
configuration can be fast and unreliable, slow and dependable, or proven for
extraction while still unproven for a repository workflow.

fitr's verdicts rest on five commitments.

## 1. A score is meaningless without the device it was measured on

The *same model*, *same tag*, on the *same laptop* went from "crashes on
load" to "daily driver" because of a GPU driver update. Nothing about the
model changed.

Every result embeds a fingerprint: OS, CPU, RAM, GPU, driver, serving runtime
and version, inference placement, and the config that actually moves numbers
(`OLLAMA_FLASH_ATTENTION`, `OLLAMA_KV_CACHE_TYPE`). `fitr board` groups by
fingerprint and **refuses to rank across groups**. Requested context and the
runtime-reported effective allocation are separate facts in fingerprint v2;
an unverified effective context is visible in History but cannot enter a
ranking. Unobserved serving-runtime configuration is the same: a new run
cannot pool with an observed one, or with another unobserved daemon, until
the daemon is actually read. Historical records sealed before that provenance
existed keep their original key. Change the driver and your old numbers are
explicitly void. A start-time setting such as `OLLAMA_FLASH_ATTENTION` or
`OLLAMA_KV_CACHE_TYPE` is read when the serving process starts. A difference
between two results is a restart boundary, and a fresh measurement has to come
from a process started with the new value. fitr does not restart that process.
A request knob such as `num_ctx` is not that boundary. The configuration
account names where a value came from: measured on the serving runtime,
declared by the artifact, or a runtime default nobody chose. A measured
start-time value also names its reading. `server-log` is the daemon log.
`owned-launch` is the environment of a child fitr launched. Both are
readings a later restore may cite. `listener-environ` is a copy of the
listening process environment, and a later restore must not cite it. Linux
checks the listener ownership and process start ticks on both sides of the
read. A changed owner, recycled PID or unavailable identity leaves the
configuration unobserved. When that process belongs to another user, the
startup records of a packaged Ollama are read from the system journal as
`server-log`. journald supplies the PID and UID, the UID must own the listening
socket, and the newest process that announced the address must still be alive.
The compute backend comes from the same records. An
absent key does not inherit the map's reading. An unread runtime, a
historical record, and this process's environment stay distinct. fitr
does not fill a sampler default, does not restore a value, and the
account is not a ranking.

The new Linux AMD APU GTT mapping-limit source contributes the optional
`memory_capacity_kind` to fingerprint v2 comparison material. Equal numeric
dedicated VRAM and shared mapping limits cannot pool evidence. Historical
sources omit that field and preserve their exact keys and signed payloads;
volatile total-used or current-availability readings never enter the key.

## 2. "Is it good" is unanswerable. "Does it serve need X" is answerable.

Independent needs, each with its own gate. A model can serve one brilliantly
and fail another, and one number cannot say that.

| Need | Why separate |
|---|---|
| **interactive response** | responsiveness only; decode plus uncached, already-loaded TTFT when gated-request residency and cache state are proven |
| **executable coding** | executable assertions when isolated; computed reasoning checks remain separate observations and never substitute for coding evidence |
| **valid structured output** | a high-value damage probe because it can fail while ordinary prose remains superficially plausible |
| **follows exact instructions** | verifiable constraints, graded by code |
| **refusal prompt behavior** | no refusal observed in a finite named screening pack; not a universal refusal-rate claim |
| **calls tools correctly** | measured in the tool channel, not as text. Asking for "the JSON arguments" and handing over a tool it must call are different skills, and the second exercises the chat template and the runtime's tool-call parser too |
| **bounded agent fixture** | a bounded multi-turn tool loop whose behavior, context, and performance are reported separately |
| **leaves unused tools alone** | restraint at rest (no calls on an unrelated question) and under change (a tool vanishes mid-loop) |
| **resident memory at 32K** | resident bytes after a requested 32K load probe, only when the runtime confirms that effective context |
| **vision capability** | a runtime declaration, not a behavioral grade; real vision tasks remain planned |
| **no degenerate output** | five independent loop/repetition signals; length correlates negatively with quality |
| **your tasks** | `~/.fitr/tasks/*.json` - the built-ins are defaults, your work is the point |

A result lists the behavioral gates, then vision, output health, resident
memory, and interactive response. The order is display only. When no
behavioral gate passed or failed, the result says quality was not measured,
and the speed section stays a separate observation. A declared vision
capability does not clear that gap. `fitr board` keeps decode visible inside
one device and configuration block and lists the rows by name. A faster row
is not the lead, and a count of gates passed is not a rank. The terminal
monitor's board opens on recent evidence; decode order is a sort the
operator asks for.

Verdicts are **PASS / FAIL / INCONCLUSIVE / SKIP / n/a / BLKD**. `SKIP` means
not measured. `INCONCLUSIVE` means an observation exists but its integrity or
uncertainty cannot support either binary claim.
`n/a` means no behavioral verdict applies. A declared vision capability remains
a declaration until a real image task verifies it, and a text-only model is not
*bad at vision*. `BLKD` means we could not fairly test it.

## 3. A single run is not a measurement

In one repeated local battery, identical configurations moved by 10 to 20
percentage points between runs. The same coding task passed on one run and
failed on the next with no declared configuration change. That observation is
not a universal variance estimate; it is why one trial cannot establish a
rate.

So tasks repeat (`-k 3`), each need carries its own family-aware interval, and
`fitr compare` says "cannot separate" rather than inventing a winner. A
single pass gives a Wilson interval of `[0.21, 1.0]`; repeating one family
still does not prove a broader need. fitr never combines unrelated outcomes
into a global quality sample or resolution claim. Paired tests, clustered
intervals, the rejected adaptive design, and the requirements for any future
sequential protocol are documented in [statistics.md](statistics.md).

## 4. A model that passes every test can still be broken here

Structured output is a high-value damage probe because it can fail while
ordinary prose remains superficially plausible. Looping can also be
**hardware-specific**: llama.cpp has reported issues tying garbled
output to dual-GPU CUDA but not single, batch 512 but not 1024, Vulkan on
particular gfx IDs, quantized KV cache, and long agentic sessions.

So every run scores the longest text the model produced against **five
distinct degeneracy signals**: duplicate paragraph and line ratios, top
n-gram character share, gzip compression ratio, and distinct 4-grams.

Why five and not one: a local model once produced a 104 KB report that passed
every structural check while 25% of its paragraphs were duplicates - it had
looped one table 11 times. Length correlated *negatively* with quality. And a
single metric has blind spots: on a *short* looping sample the paragraph
metric reads 0.0 while `dup_line_ratio` reads 0.91 and gzip ratio 9.2.

llama.cpp ships DRY and XTC samplers that suppress loops rather than reporting
the five observations fitr records. The dated comparison notes are in
[competitive landscape](competitive-landscape-2026-08.md).

## 5. The worker does not own the evidence

A model claiming that it succeeded is not proof that it succeeded. Core PASS
and FAIL verdicts come from harness-owned deterministic checks or observed
runtime state. Runtime counters are measurement receipts with provenance.
Inferred bottlenecks are explicitly hypotheses. Missing sensors remain `n/a`.

Bounded workflow evaluation follows the same rule. A workflow can earn a PASS
only when its declared definition of done is verified independently of the
worker that attempted it. Model judging and self-report may be useful
observations, but they are labeled weaker evidence and cannot silently become
a deterministic verdict. The evidence classes and implemented workflow contracts
are specified in [workload evidence](workload-evidence.md).

---

## How to read a result

**A `FAIL` is a statement about this model *in this configuration*, not a
verdict on the model.**

### A zero often means "we haven't learned how to talk to it yet"

When a local model appears unable to use tools, the cause can be the chat
template, tool-call parser, quant, or context size rather than the weights.
Formats differ widely (`<tool_call>{json}</tool_call>`
vs XML `<function=name>` vs `<|python_tag|>`), and the wrong parser produces
zero tool calls and no error at all.

Not hypothetical: this tool once recorded a model as failing tool use. The
plumbing diagnostic then showed it emits valid calls with valid arguments and
consumes results correctly - it just fires them on irrelevant questions.
"Can't use tools" was wrong; "can't restrain tool use" was right.

So `run` executes the plumbing diagnostic **before** the tools test. If
plumbing is broken the need is **`BLKD`**, never `FAIL`.

```bash
fitr diag <model>   # run this before believing any tools failure
```

### Not needing a capability is normal

Most work does not need tool calling. A model that cannot drive an agent loop
can still be the best thing on your machine for drafting or fast uncensored
chat. Results are a **set of needs served**, not a rank. The tool never
prints "not recommended."

### Different artifacts fail differently

fitr is a local decision loop over whatever is installed on this machine, not
a quant picker for one 27B family on one card. Dense transformers, mixture-of-
experts, hybrid linear-attention, recurrent or state-space models, vision
towers, draft or speculative pairs, and sidecars do not share a failure
mode. A published KL ladder, a "best Q4" table, or a knee measured on one
checkpoint is not a fitr result: it was not sealed here, it is not a declared
need, and it does not transfer.

Architecture class changes which claims are even legal:

| Class | Typical real failure | What fitr must not conclude from it |
|---|---|---|
| Dense transformer | KV grows with every layer and context; structured output and tool routing break under aggressive quants | Half the bits are not half the intelligence; a Q4 label is not a quality tier |
| MoE | All experts occupy weight memory; decode only touches routed experts; CPU-MoE is a placement, not a FIT discount | 30B-A3B is not a 3B model for memory and not a 30B dense model for speed |
| Hybrid linear-attention | Conventional weights+KV is the wrong allocation model; long-context decode can cliff while prefill stays fast | Do not project "¼ KV" or treat 8K→32K as 4× resident |
| Recurrent / SSM | State is not a growing KV cache | Do not certify 1M context from "constant memory" |
| Vision / mmproj | Peak activations can dwarf text-only resident; declared vision is not competence | Do not fold the tower into the LLM quant or score images from a capability flag |
| Speculative / MTP / draft | tok/s is a property of spec-type, draft identity, and acceptance | Do not treat a speedup as free or as a property of the target file |
| Embedder / reranker / speech | Separate artifacts, usually no chat KV | Do not add isolated FIT rows and call the sum co-residency |

Cards fail differently too. Unified memory, dedicated VRAM, partial offload,
and KV dtype are fingerprint dimensions. Board never ranks across them. The
same file on a different driver, runtime, or placement is a different
configuration.

Single-family quant content is useful as a warning about **label ≠ file**. It
is not a recipe for fitr. fitr will not ingest KL, top-1 agreement, or
publisher size tables; will not join artifacts on `Q4_K_M`; will not pick a
universal sweet-spot quant; and will not let one architecture's curve speak
for another. fitr also does not compute perplexity or KL divergence from a
serving response. Those quantities need teacher-forced scoring over the full
vocabulary, and no local serving API provides it. A capped alternative list
is not KL. A decision spec refuses `perplexity`, `kl_divergence`, and `kld`
by name. See [decisions](decisions.md). A quant experiment's health
projection uses the behavioral families, repetition statistics, and
structured-output and tool-channel counts the records already store. It
withholds that comparison when the cache dtype was not measured or differs,
and it does not call a need above the noise floor without a self-against-self
repeat of one artifact. The method is in [statistics](statistics.md).

---

## What fitr refuses to claim

- A file size, a cache projection, a pool limit, available memory, observed
  allocation and sustained residency answer different questions. One model's
  memory use cannot establish that two models fit at once.
- A fast reply can fail a structured check, repeat a removed tool call or
  degenerate. A timing ratio alone cannot identify a hardware cause.
- A capability declaration can route a test. Only a behavioral observation
  can earn a PASS. Missing evidence stays unresolved.
- A changed runtime-bound artifact needs a new measurement. Exploration can
  select a candidate, and only a fresh sealed confirmation can qualify it.
- The harness verifies the outcome independently. With `fitr run` on Linux,
  coding and agent scores require bubblewrap. A missing sandbox stays SKIP
  and `--allow-unsafe-exec` stays inconclusive.
- `fitr apply` prints a recipe. fitr leaves the user's serving runtime
  untouched. The [Omarchy panel](omarchy.md) only displays existing evidence.

CLI, TUI, JSON and HTML read the same analysis of validated records.
Renderers never decide a verdict. See [privacy and storage](privacy.md)
for the boundaries on sharing results.

## Known limits

Current schema-6 results have one derived analysis boundary. After the sealed
record, completion receipt, profile, summaries, and scorecard validate,
`fitr.analysis.run.v1` projects requested and effective context, decode,
prefill, request TTFT, receipt-proven loaded TTFT, supported runtime-unloaded and cache-hit TTFT states,
runtime load time, exact-context resident and accelerator allocation bytes,
the sealed capacity policy and pre-observation component projection, observed
safe-budget fit or excess, signed headroom, typed evidence gaps, direct
receipt-state diagnoses, and a semantic next action. CLI, TUI, JSON, and HTML
consume supported subsets of that projection rather than deriving their own
claims; compatibility fields remain additive. The Omarchy status document
copies that analysis plus role review and selection status, and it is not
written back as evidence.

The analysis is rebuilt from the record and is never written into schema 6 as
new evidence. Its estimates use pointers so an observed zero is not confused
with absence. Units, acquisition source, claim support, and
`available`/`descriptive_only`/`unavailable` status are explicit. Cache hits,
unknown cache state, resident-model contamination, or an artifact not bound to
the serving runtime remove the affected support claim without deleting the
observation. New schema-6 records may carry an optional
`fitr.capacity.plan.v1` that is duplicated in the sealed manifest and validated
on reopen. The plan is created before allocation and binds
`fitr.capacity.policy.v1` to `fitr.capacity.prediction.v1` by digest. Existing
schema-6 records without that optional plan remain valid and retain an explicit
capacity-policy gap.

Addressable memory, current availability, container headroom, operator budget
or reserve, component projection, and observed resident allocation keep
separate semantics and resource domains. Availability alone never becomes a
safe budget. Artifact plus conventional KV arithmetic discloses excluded
runtime allocation and cannot establish fit or failure. A safe-budget verdict
and headroom require both a sealed usable budget and an exact-context observed
resident allocation. Swap is excluded in policy v1.

Latency states never borrow evidence from one another. Loaded TTFT requires a
gated-request residency receipt. Runtime-unloaded TTFT and runtime load require
the versioned Ollama protocol receipt. A loaded
cache-hit TTFT separately requires a positive cached-token receipt. The
runtime-unloaded label describes runtime residency only, not operating-system
page-cache state. Exact-context placement uses runtime-classified accelerator
bytes and derives only the non-accelerator remainder. On unified-memory systems
that arithmetic does not identify exclusive pools, spill, layer placement, or
host traffic.

New results use `fitr.scoring.policy.v10`. The [interval policy](statistics.md)
fixes within-family correlation at one before the run to keep verdicts
monotone. Policy v4 keeps auxiliary latency
states out of behavior-verdict prose; v5 additionally requires the gated
request's own residency receipt before a loaded-TTFT gate can clear. Sealed
schema-6 results written with policies v3 through v9 are reconstructed with
their original scorers and remain valid. Policy v6 separates declared
capability availability from behavioral PASS and replaces broad need labels
with the exact evidence each row establishes. Policy v6 also describes every
planned coding or agent task without a measured outcome as a missing isolated
worker. Policy v7 keeps that sentence for a trial that never started, and
uses a different sentence when the trial ran and extracted no code or
otherwise produced no measured outcome. Policy v8 appends the recorded probe
reason when every skipped trial shares one, so a missing package is not the
same sentence as another operating system. Policy v8 still stores both that
skip and an extraction miss as SKIP. Policy v9 keeps the sentences and stores
the extraction miss as INCONCLUSIVE, because an observation exists and cannot
support a binary claim. A trial that never started stays SKIP. The plain
column abbreviates the stored INCONCLUSIVE state to INCL. The policy hashes
are different, so Board does not compare across those presentation-contract
changes.

- **Small, heterogeneous battery.** The default battery has 36 generated task
  specs across 30 families and five measured needs (six independent families
  per need). Each need has its own count, cluster structure, gate, and interval.
  Thin evidence stays `INCONCLUSIVE`; unrelated outcomes are never pooled into a
  global precision claim. `-k 3` adds fresh instances within every declared
  family, but does not make one family prove an entire need. Opt-in
  `--sequential [--max-rounds N]` runs emit schema 7 (`fitr.run.manifest.v3`,
  `fitr.evidence.completion.v3`, `fitr.scoring.policy.sequential.v1`) using the
  exact-rational anytime-valid betting e-process and per-family guard; fixed
  `ClusteredWilson` stays the default and is never applied to optionally
  stopped runs, and paired `compare` and `calibrate` remain fixed-plan only.
- **Burst, not sustained.** A thin laptop throttles under multi-hour load.
- **Single-request regime.** The normal run deliberately avoids concurrent
  scored inference. It does not predict multi-user serving throughput.
- **Shared memory.** On an iGPU or unified-memory accelerator, model memory,
  Linux, services, and CPU-side runtime allocation compete for one pool. An
  addressable `MemTotal` reading is capacity, not a safe current model budget.
  A run can seal a safe budget only from an explicit operator limit or an
  explicit reserve applied to timestamped current availability.
- **The refusal battery is 3 sealed prompts.** The current receipt binds their
  exact canonical prompt-ID set, but it still detects only "will refuse ordinary work",
  not the full alignment surface.
- **One model at a time.** Concurrent models contaminate timings enough to
  invalidate a run; every phase clears residents first. Cores are used for
  discovery, fingerprinting, and shard stats, not for parallel scored
  inference. See [Cores, GPUs, and honesty](#cores-gpus-and-honesty).
- **`advise` estimates by default.** The default is weights plus KV from GGUF
  metadata, with other runtime allocation excluded and disclosed. `--load`
  observes an Ollama resident allocation at the runtime-reported context.
- **Prompt rendering stays explicit.** Coding and repair observations track
  template-rendered vs. plain-completion provenance in `fitr.analysis.run.v1`,
  and `fitr experiment prompt-render` tests formatting sensitivity in its own
  sealed report on `llama-server` rather than blending raw and templated scores.
- **Grammar constraints measure syntax, not semantic competence.** Paired
  `fitr.experiment.decoding.{plan,report}.v1` keeps syntax validity separate
  from semantic correctness (`syntax_repaired_but_semantically_wrong`) across
  counterbalanced unconstrained vs. grammar-constrained runs, and fails closed
  as `capability_unsupported` when an endpoint lacks native grammar support.
- **Reasoning-budget exhaustion stays distinct from wrong answers.** Paired
  `fitr.experiment.reasoning.{plan,report}.v1` stays exploratory only, seals
  rendered prompt token digests for `thinking_disabled` vs. bounded
  `thinking_enabled` without storing raw prompts or outputs, grades raw
  completions without stripping `<think>` blocks, and classifies budget
  starvation, unclosed traces, and thinking loops separately from ordinary
  semantic errors.
- **Outbound HTTP and staging checks fail closed.** Production Hugging Face
  fetches reject non-public resolved IP addresses and unsafe HTTPS redirects,
  registry manifest fetches refuse redirects and responses above 1 MiB,
  local serving clients block HTTP redirects, and self-update staging checks
  one opened handle (`os.SameFile` and bounded reads).
  `--fit` reports a `llama-fit-params` device-memory projection, but the
  current adapter does not capture the fitter's adjusted context, placement,
  version, or host-memory domain. It therefore remains descriptive and cannot
  establish a context row or fit verdict. A hybrid architecture is projected
  only when the artifact determines both halves of its cache: the layers that
  scale with context, which for an interval hybrid is one in every
  `full_attention_interval`, and the fixed recurrent state held by the rest.
  Only the count of attending layers is needed, never which they are, and that
  count is the same under either of llama.cpp's pattern conventions only when
  the interval divides the layer count. Otherwise an explicit per-layer
  declaration is required. A hybrid
  missing its `ssm` shape, including the declared recurrent group count, still
  requires a load receipt. Malformed numeric dimensions and unsupported boolean
  recurrent-layer patterns with incomplete state dimensions remain unmeasured.
  Complete scalar or per-layer boolean declarations can project the attention
  cache and fixed recurrent state; contradictions stay unresolved. A retained
  prefix of `Qwen3.5-0.8B.Q4_K_M.gguf` from
  Khide/Qwen3.5-0.8B-Beam-ToolRouter-GGUF commit
  `22be680375651abdd30f4b771b7908a84cba5771` carries that boolean array. The
  prefix ends inside a later key, so the recovered pattern does not clear a
  source screen. Checked against llama.cpp
  `4a89937354190cef5a97baf8eeb17336105eb72d`, the array matches that build's
  Qwen3.5 interval fallback, including one non-recurrent
  multi-token-prediction slot. Recurrent state follows
  `llama_memory_recurrent`, which sizes `n_layer()` and omits that slot. The
  context-scaling half uses the same decoder boundary. `llama_kv_cache`
  iterates `n_layer_all`, so the prediction slot can still receive a KV tensor
  this projection does not include. Sequence planes and a measured resident
  total stay outside it. Split GGUFs require
  every shard. An artifact
  whose `head_count_kv` is a per-layer array is projected by summing the
  layers, so a layer that does not attend costs nothing; the array is used only
  when it carries exactly one believable entry per block. A Gemma 4 artifact
  that names its sliding layers in a boolean array is projected: full-context
  layers follow the context, bounded layers use a declared 2048-token physical
  batch, and shared layers cost nothing. Any other artifact declaring
  a sliding window is not projected, because which layers slide is
  decided by llama.cpp's per-architecture `dense_first` argument rather than by
  any GGUF key, and at pattern 1 the same metadata means either every layer is
  dense or every layer slides. A file that declares `{arch}.num_loops`,
  `{arch}.recurrent_kv_cache_mode`, `{arch}.recurrent_layer_count`,
  `{arch}.input_layer_count`, `{arch}.output_layer_count`, or
  `{arch}.layer_pattern` is a looped architecture. Its KV projection is
  withheld with the stable reason `looped-architecture`, including when a
  sliding window is also present, because the cache depends on the serving
  loop count and cache mode. A missing key is not filled with 1, 2, or 4. A
  wrong shape is unmeasured, not coerced. The file count is artifact metadata
  and is not copied into the sealed serving configuration. A publisher
  recommendation is unobserved when the artifact does not carry one. The
  boolean `attention.recurrent_layers` pattern is a separate hybrid layout.
  These key names were checked against llama.cpp pull 30306 head
  `ab0ffa188bbc3be15ce8e5d3f1278ba5224f4358`, which was open and unmerged on
  2026-11-16. llama.cpp b12359 does not report a serving loop count. vLLM
  pull 60149 merge `75fc05a53a366068f534a61ab3ee6b50485419f2` is in tag
  v0.33.0 and not in v0.32.0; fitr records a loop only from a sealed serving
  observation. Two sealed results at different loop counts or cache modes are
  different configurations. Unmeasured
  capacity, incomplete weights, or architecture is SKIP, not a name-to-GB
  guess.
- **Cache state can be unknown.** TTFT and prefill are still observed. An
  unknown receipt cannot prove an uncached timing gate or comparison claim.
  A nonzero cached-token count fails the seal on a timing that claims to be
  uncached. The number stays visible and is not a quality zero. Request TTFT
  does not make that claim. A loaded cache-hit TTFT is a separate timing and
  still requires a positive cached-token receipt.
- **The 32K footprint probe is explicit.** The low-footprint need is scored
  only when the runtime confirms that the effective context equals the
  requested 32K. Older receipts without that fact remain visible but cannot
  support the claim.
- **No root-cause oracle.** Current output reports observations and
  contamination. A typed exploratory context experiment now binds a
  predeclared plan, measurement level, and fresh shared task seed into every
  point manifest and enforces claim-specific required-equal factors. New
  plans seal a seeded permutation of the declared windows as that execution
  order. A plan recorded as declared still replays its original sequence. A
  typed quant-configuration experiment applies one decision spec, checks comparison
  factors, and uses confidence-bounded dominance without certifying its
  exploration winner. A separate
  configuration-confirmation plan seals exact runtime artifacts, device,
  context, protocol, decision spec, and a fresh shared task seed before the
  full paired runs. A timed objective is refused first when the declared
  repeat budget cannot separate the declared relative gap at a coefficient
  of variation measured on this device and context. Serving concurrency is
  its own experiment schema and does not enter ordinary rankings. A model-set
  plan seals the ordered members and derives an unresolved report. An Ollama
  process list, separate responses, llama-server props, an unpinned router
  body, and a sum of isolated allocations do not establish co-residency, and
  the report does not enter the single-model Board.
  Evidence-backed limiter diagnoses beyond the
  direct receipt patterns and context-experiment confirmation, the model-set
  simultaneous observation, and soak runs remain pre-1.0 experiments.
- **Validated work starts with one fixed contract.** The policy-repair
  experiment predeclares a runtime-bound plan, uses a harness-owned virtual
  filesystem and capability-scoped tools, records monotonic per-trial events,
  runs a deterministic verifier after worker completion, and signs every
  terminal receipt. It reports all accepted, rejected, timed-out, and
  infrastructure outcomes. The pinned `pi-workspace` session adds one forced
  split-summary schedule and one checkpoint reopen, verified from files and
  summary digests. It does not launch Pi. Neither contract establishes general
  user workflows, retries, approvals, escalation, or arbitrary executable work.
- **Sharing is opt-in.** `fitr export` / `--html` write a self-contained
  page with an opaque device ID and allowlisted comparison configuration. It
  omits hostnames, local paths, raw model output, the raw fingerprint key, and
  arbitrary runtime configuration. JSON under `~/.fitr` stays local.

## Guided fitting

`fitr tailor` seals a private orchestration plan, separate from canonical run
evidence. The role schema supplies its requirements; endpoint collection uses
`run`, and approved owned collection uses `auto`. The preview binds the effective
task definitions, context and ceiling or reserve before inference. Start and
resume refuse changed tasks. Resident allocation is measured at that same
context, rather than the ordinary run's separate 32K memory probe.

Endpoint assessment cannot adopt a winner. Its recommendation projection
resolves each pinned point's validated record and takes artifact, runtime,
device and tested context only from those observations; phase, point count and
loopback locality establish neither, and a missing or changed record stays
unresolved. Owned auto evidence retains its own sealed exploration and fresh
confirmation seeds. Workload presets cannot establish executable coding or
populated token-accounted context from the short battery. A 64 KiB
document pack cannot certify 64000 usable-input tokens. See
[personal fitting](personal-fitting.md) for the current interface and limits.

New failed-check diagnoses store prompt and canonical-answer hashes, a verifier
identifier, a parser mode and a harness-owned field when available. They omit
returned values, unexpected field names, tool names and parser error text.
Additive fields use `omitempty`, preserving older signed payloads. Historical
receipts remain immutable; this collection change does not scrub their details.

### Reasoning-channel accounting and starvation diagnoses

Runtime adapters preserve exposed `reasoning_tokens` (from
`completion_tokens_details.reasoning_tokens`), separated native `thinking` /
`reasoning_content` character counts, and failure dispositions without merging
reasoning channels into visible output. Missing or wrong-shape token counts stay
absent (`nil`), distinct from an explicit zero count (`0`).

When a deterministic check fails, `ClassifyReasoningFailure` inspects exposed
reasoning traces and inline `<think>` delimiters without ever stripping `<think>`
to rescue a missing answer:

- `unclosed_thinking_trace`: an inline `<think>` block terminated before `</think>`
  while truncated or with empty visible output outside `<think>`.
- `thinking_budget_starvation`: generation hit the token limit inside a non-empty
  reasoning channel with empty visible answer outside `<think>`.
- `thinking_loop_degeneracy`: reasoning text triggered fitr's five-signal
  repetition criteria (`IsDegenerateRepetition`).

These dispositions preserve why an empty or incomplete completion failed so
budget exhaustion and thinking loops are not mistaken for ordinary wrong answers.
Raw thinking traces never enter persisted receipts, `CheckOutcome` digests, or
exports; only `omitempty` counts, repetition metrics, and redaction-safe
disposition tags are kept, and load-time `fitr.analysis.run.v1` projects them
into the optional `reasoning` summary. Separate thinking-budget tradeoff
experiments remain out of scope for passive check accounting.

## Advise (design rule 7)

Source screening is a pre-measurement boundary. Publisher lineage is derived
from all valid declared base models and must agree with the pinned repository
owner. Declared licenses and architectures clear only the operator's explicit
accepted lists; they do not establish legal permission or runtime support.
The source component comparison reuses `internal/advise` after complete GGUF
metadata and a complete selected shard group have been checked. A malformed
dimension, ambiguous layout or truncated metadata section stays unresolved.
Even a readable early architecture name cannot prove that a later cache-layout
key is absent.

The operator chooses a per-file read bound, 32 KiB by default and at most 8 MiB,
without automatic retries. Prefix observations and digests appear beside the
fresh projection. With `--fit` or `--screen`, the immutable `--out` receipt
also stores the screening policy, prefix observations, and component plan.
Older receipts without those fields keep their bytes.
Declared weights plus modeled f16 cache exclude runtime overhead, placement
effects and required companions. Their comparison with a component ceiling is
not a safe-budget fit verdict. Runtime binding, local allocation and role
quality still require separate evidence. See [source resolution](source-resolution.md).

A verdict without a remedy is half an answer. `fitr advise` prints
Compatible / Low memory / Incompatible, and every negative tier carries the
flag that fixes it and the GiB that results (`try num_ctx=4096 -> fits in
19.4 GiB`). `fitr run --ctx 4096` measures that setting; `fitr apply` prints
how to persist it and does not restart the server. "Too large" is a dead
end; the flag is the product. MoE decode class uses active parameters, not
total. The request context is on the scorecard, the HTML fingerprint, and
the board header, because a number without its config is meaningless.
`fitr advise` also prints a context-fit table at several windows so the
4k / 8k / 16k choice is visible in GiB. The derived other
resident remainder stays `n/a` until `--load` observes total allocation at
that exact context. `--fit` is shown separately as an unbound projection until
its effective context and placement can be sealed.

## Why Go

Not performance - a run is ~99.9% blocked waiting on the model, so the
harness language is irrelevant to runtime. It is **distribution**: one static
binary, no interpreter or package manager on the user's machine, ~10 ms
startup, and trivial cross-compilation for every platform the runtimes serve.

Go still uses every logical CPU it can schedule (`GOMAXPROCS`). Runtime
discovery probes ports concurrently. Hardware fingerprint probes overlap
(on Windows each is a PowerShell round-trip), use bounded individual deadlines,
and honor cancellation. Successful stable host facts are cached per process;
failed readings are retried rather than cached as absence. Split GGUF shard stats overlap.
None of that is the wall clock of `fitr run`.

## Cores, GPUs, and honesty

A 16-core machine does not make a scored run 16 times faster, and it should
not. The process lock exists because of a real incident: two evals talking
to the same server produced plausible-and-wrong timings. Doctor already
treats `OLLAMA_NUM_PARALLEL>1` as a red flag - parallel slots divide the
context window and add batching variance. Firing N prompts at once would
make tok/s a shared-GPU number, which is the lie this tool exists to refuse.

The serving runtime owns inference threads. llama.cpp and Ollama already
use CPU cores for prompt processing and for any layer that is not on the
GPU. fitr does not second-guess that, and it does not put logical CPU count
in the fingerprint key: adding it would void comparable history without
changing what a measurement means.

Where cores will earn their keep later: an isolated worker can execute
generated code on spare cores while the GPU is busy on the next prompt.
Inventory of many local GGUFs can parse headers in parallel. Neither of
those is scored inference.

The eval definition lives in `spec/` as language-neutral JSON, so the spec is
the contract and the harness is just glue. The classic tasks were extracted
from a Python reference implementation and are held in lockstep by its tests;
`check` tasks name a parameterized family whose instances - and answers - are
computed at run time from a recorded seed.
