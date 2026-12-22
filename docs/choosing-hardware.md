# Choosing hardware with fitr

fitr is useful for a hardware decision only when it keeps three questions
separate:

1. Can the exact artifact fit at the required context?
2. How did the measured configuration perform?
3. Did it complete the behavior and workload the user actually needs?

Memory capacity, token speed, and validated behavior are different facts. A
large-memory device can fit a model that generates slowly. A smaller model can
generate quickly and still fail the tool or structured-output behavior that
made it worth running. fitr does not combine those facts into a hardware score.

## Start with your machine

| Setup | First thing to verify |
|---|---|
| New discrete GPU | Verify which card the runtime uses. Check free VRAM and observed placement before comparing candidates. |
| DGX Spark / GB10 | Check that fitr can reach the inference API. NVIDIA's Open WebUI playbook may put Ollama inside a container. On Linux, fitr can identify the GB10 shared pool from host observations. |
| DGX Station / GB300 | Verify the accelerator and memory domain the runtime actually uses. Coherent CPU and GPU memory and an optional second GPU do not establish one usable model budget. The GB10 rule has not been validated on Station. |
| Ryzen AI Halo / Gorgon Halo | Verify acceleration in the chosen Linux or Windows runtime. A Linux APU mapping observation is distinct from current availability. Installed shared RAM does not establish the model's usable allocation. |

Hardware references:
[DGX Spark](https://docs.nvidia.com/dgx/dgx-spark/hardware.html),
[Spark Ollama setup](https://build.nvidia.com/spark/open-webui/t),
[DGX Station](https://www.nvidia.com/en-us/products/workstations/dgx-station/),
[Ryzen AI Halo 495](https://www.amd.com/en/products/processors/desktops/ryzen/ryzen-ai-halo/ryzen-ai-max-plus-pro-495.html).
See [release acceptance](release-acceptance.md) for the hardware,
runtimes and models exercised with fitr.

1. Run `fitr` on the inference host. If the runtime is in a container,
   [point fitr at its API](backends.md). Check the inventory first.
   Reserve an idle runtime for testing. The Ollama battery unloads resident
   models to isolate its measurements.
2. Choose two installed candidates. Example Ollama catalog entries include
   [Qwen3.8 27B](https://ollama.com/library/qwen3.8) and
   [Nemotron 3.5 Bolt 74B-A9B](https://ollama.com/library/nemotron-3.5-bolt/tags).
   Catalog size describes the artifact and the context listing is a declared
   limit. Measure resident fit for the exact artifact and operating window.
3. Run each candidate on the same backend, with the same `--ctx`, repeats,
   and `--seedset`. Choose a context and memory budget appropriate for your
   work. Check placement, time to first token and generation speed.
   Compare where fitr can validate the saved configurations. Use a
   [role](roles.md) to put required behavior ahead of speed.
4. Recheck at your actual context and with your workflow. Basic throughput
   and generated tool tests can screen a candidate. Qualifying a long
   document or a named agent requires separate workload evidence.

## Where fitr's attention goes

The machines this tool is built around have an accelerator: a discrete GPU, or
a unified-memory system where the accelerator and the host share one pool, such
as Apple Silicon and the NVIDIA shared-memory SoCs. That is where the capacity
arithmetic is hard, where placement can silently change what a number means,
and where a wrong answer costs the most.

CPU inference is supported and measured honestly. Placement is reported, a
CPU-only allocation is a real observation rather than a failure, and a
CPU-served run is comparable to other CPU-served runs on the same machine. It
is not the case this product optimizes for. Treat it as the answer when no
accelerator is available rather than the configuration to tune toward, and read
a CPU result as what that machine can do rather than as what the model can do.

The practical consequence is a priority, not a restriction. Gaps that affect
accelerator and unified-memory machines matter more here than gaps that affect
CPU-only ones: a probe that works on one vendor's accelerator and not another's
is a larger hole than a missing CPU refinement.

## What fitr can and cannot decide today

fitr can measure the machine in front of it and attach the result to the exact
artifact, runtime, effective context, placement, and configuration that
produced it. `advise` can turn model metadata and a device memory budget into a
context-capacity envelope. Saved runs add exact-context timing observations
only when the artifact and current placement still match.

fitr cannot honestly predict the speed of an unmeasured device from advertised
TOPS, TFLOPS, or memory bandwidth. It also does not know current prices,
resale value, electricity rates, warranty terms, or the value of the user's
time. Those can become explicit scenario inputs later, but they are not
benchmark evidence.

The safe near-term product is a device requirement brief, not a hardware
leaderboard:

```text
TARGET
  artifact       runtime-bound digest
  quant          Q5_K_M
  context        32768
  workload       tool-assisted coding

CAPACITY REQUIREMENT
  artifact       observed
  KV             derived for the named context and dtype
  other resident unknown until measured at that context

BEHAVIOR REQUIREMENT
  coding         required
  tool calling   required
  tool restraint required

PERFORMANCE TARGET
  generation     at least 20 tok/s
  loaded TTFT    at most 1.0 s

CANDIDATE DEVICE
  capacity       eligible / insufficient / unknown
  speed          unknown until this workload is measured
```

## Read the evidence in layers

### Capacity

Capacity answers whether a configuration can run. The components have
different evidence strength:

| Component | Meaning | Evidence label |
|---|---|---|
| Artifact bytes | File or runtime-listed artifact size | observed |
| KV cache | Architecture, context, and KV dtype arithmetic | derived |
| Addressable memory | Memory exposed for the selected resource domain | observed |
| Current availability | Timestamped operating-system or device reading | observed now |
| Safe budget | Explicit operator budget, or current availability minus an explicit reserve | derived from sealed policy |
| Runtime allocation | Runtime receipt at a named context and configuration | observed |
| Allocator projection | Versioned fitter output for its declared resource domain | projected |
| Other resident | Runtime allocation minus artifact bytes minus modeled KV | derived remainder |
| Safe headroom | Sealed usable budget minus exact-context observed resident allocation | derived |

`other resident` is not an independently measured buffer breakdown. It can
include runtime overhead, mappings, allocator effects, and compute buffers.
When total allocation was not observed, the context table projects from the
components it has and keeps the missing remainder visible.

The current `--fit` adapter does not yet satisfy the versioned allocator row
above. It reports the final device-memory projection as descriptive evidence,
but keeps the verdict at SKIP because the fitter's adjusted context, placement,
binary version, and host-memory resource domain are not sealed.

### Unified memory and operating reserve

On a unified-memory machine, installed capacity, addressable capacity, current
system availability, and a safe model budget are four different quantities.
They must not share one label.

On Linux GB10 and Thor systems, fitr can use `/proc/meminfo` `MemTotal` as the
addressable pool when the dedicated `nvidia-smi` memory fields have no value.
It never substitutes the advertised capacity for that operating-system
reading. The addressable pool still contains Linux, services, page cache, and
every CPU and accelerator allocation. It is not a live free-memory receipt or
an unconditional fit budget.

### Linux APU availability

Linux AMD APUs expose a BIOS VRAM carve-out and a GTT mapping limit through
`amdgpu`. fitr uses GTT only for one unambiguous AMD adapter whose kernel GC IP
identity explicitly identifies an APU. A larger GTT than VRAM is not identity.
The GTT limit is neither extra physical RAM nor memory to add to the carve-out.
Missing, zero, malformed, ambiguous, or physically inconsistent observations
remain unknown; fitr does not substitute all installed RAM. Advice, inventory,
source component projections and run capacity share this routing decision.
An observed CPU placement takes
host memory precedence over the graphics adapter's physical type.

`fitr device` reports host memory, swap, the carve-out, kernel reservation,
GTT counters and the observed limit source separately. Unknown installed
capacity stays unknown. For `run --capacity-reserve-gb N` the policy records
both timestamps and inputs to `min(gtt_total - gtt_used, MemAvailable)`.
A mapping limit larger than MemTotal has a diagnostic and supplies no
automatic budget. When an explicit positive reserve leaves room above
the mapping limit, the page-count calculation shows the tradeoff with
host memory. fitr writes no kernel settings. These observations can
change during allocation. An in-run baseline or another render holder
prevents a clean attributed fit even when all pressure deltas are zero.

This read-only capacity path does not establish ROCm support, acceleration,
model loading, or performance on Phoenix or another APU. Those claims still
require a native serving-runtime observation at the exact configuration.

The source semantics follow the [Linux amdgpu memory ABI](https://docs.kernel.org/gpu/amdgpu/driver-misc.html)
and the kernel's [APU IP identity table](https://github.com/torvalds/linux/blob/24a19b953e2a3d0ea5a8c4951a0ab8f32720c907/drivers/gpu/drm/amd/amdgpu/amdgpu_discovery.c#L3413).

For advice, an operator can pass a deliberately conservative planning budget
with `--vram-gb`. That value is labeled as supplied rather than measured. For
a scored run, `--capacity-budget-gb` seals a final safe limit before the model
loads. Alternatively, `--capacity-reserve-gb` seals a timestamped current
availability reading and subtracts the declared reserve. On a constrained
process, the smaller of current availability and container headroom becomes
the base. Swap is explicitly excluded.

The policy schemas are `fitr.capacity.policy.v1` and
`fitr.capacity.plan.v1`. They retain the resource domain, source, observation
time, operator choice, container receipt when available, and exact formula.
On Linux, host availability comes from `/proc/meminfo` `MemAvailable`.
The AMD APU mapping domain also requires the GTT headroom above.
On Windows the host or unified-memory reading comes from `Win32_OperatingSystem.FreePhysicalMemory`. Dedicated accelerator
availability uses the vendor reading when one exists. Platforms without a
defensible current-availability source can use an explicit budget, but cannot
derive one from a reserve.

No flag silently turns addressable or nominal capacity into a safe budget.
Current availability without an explicit operator budget or reserve remains a
useful observation and an unresolved policy.

For example, if the idle inference host reports 120 GiB currently available,
a 15 GiB operating reserve leaves 105 GiB before any tighter container limit.
Use the budget as a ceiling. Choose the context for the workload and allow for
prompt plus output. Start with a smaller context if that answers the decision,
then test larger windows only when there is a concrete requirement. The
[shared-memory shortlist example](discovery.md#example-a-shared-memory-shortlist)
shows how to turn public evidence into exact trial configurations.

Before allocation, the same plan seals artifact bytes and conventional KV
arithmetic as a `component_projection`. Runtime buffers, mappings, allocator
overhead, in-flight peaks, and runtime placement remain explicitly excluded.
The projection is not called a lower bound and cannot establish fit or
failure. Only an exact-context observed resident allocation compared with the
sealed usable budget can produce `FIT`, `EXCEEDED`, and signed headroom.

The second step learns `OTHER` only from matched observations. A resident
remainder is exact-context runtime allocation minus bound artifact bytes and
modeled KV. A sampled in-flight peak is a separate receipt. Vision-tower
activations and compute graphs can make peak demand much larger than resident
demand, so one must never be relabeled as the other.

Single-model capacity also does not prove co-residency. Adding independent
weights and KV estimates ignores eviction, shared runtime state, mmap policy,
placement, compute allocation, and the contexts active at the same time.
`fitr experiment modelset` binds the ordered artifacts, roles, contexts, and
placement intentions, and labels a sum of isolated measurements as an additive
projection. It does not accept an Ollama process list, separate responses,
llama-server props, or an unpinned router body as a simultaneous-residency
receipt. Until that receipt exists, a sum is not proof that the set co-fits.

Pageability and offload settings change this problem without making it simple.
An mmap setting is not proof that pages are absent from physical memory, and a
fitter's proposed `-ngl` or tensor override is not evidence that the serving
runtime applied it. fitr records coarse observed placement today. Future
llama.cpp advice must first bind resolved mmap/mlock, layer and tensor
placement, CPU-MoE settings, effective context, and the runtime process that
actually served the request.

The standard run currently performs a separate requested-32K load probe. New
receipts always retain its requested context and outcome. When the runtime
reports them, they also retain effective context, total bytes, and
accelerator-resident bytes. Older results have only a rounded resident value.
They remain readable, but they cannot establish a verified 32K footprint. The
Result screen labels a verified observation as a requested-32K load probe and
does not present it as memory at the run's ordinary 8K or 16K context.

### Read Linux listener counters

To inspect a running llama-server on a Linux AMD machine, give its literal
loopback address and port. The command uses the local socket table, procfs
and sysfs. It makes no HTTP request, loads no model and saves no run.

```bash
fitr device --endpoint http://127.0.0.1:8080
fitr device --endpoint http://127.0.0.1:8080 --display json
```

Exit 0 means fitr observed paired counters. Exit 4 means the observation
was unavailable or inconsistent. Neither result establishes a clean fit.

| Reading | What it counts |
|---|---|
| Client resident | GTT bytes mapped to one AMD DRM client, including allocations that may also appear in other clients. |
| Adapter used | GTT usage across the device, including other processes and driver allocations. |
| Reported shared | Bytes the driver reports as shared in the preferred GTT placement. Zero cannot establish private ownership. |

The sampler matches the PCI device and checks the listener lifetime.
Duplicate descriptors for the same client must agree. Multiple distinct
clients return `multiple_clients`. A changed adapter count across a client
read returns `unstable`. Incomplete readings withhold the client series.
The JSON keeps the first, highest resident and last samples, each paired with
its own adapter reading. An absent shared or total field stays absent.
No process ID, PCI address, endpoint or client identifier is exported.
See the [measured examples and counter sources](release-acceptance.md#linux-drm-controls-for-01133).

On Linux, `fitr run` against a `llama-server` executable on a literal loopback
address seals `linux-listener-v1` before inference. Each observed phase stores
the listener's major faults and storage read bytes alongside host-wide swap-in
and swap-out deltas. The PID and start time are checked locally and stay out of
the receipt. A changed listener discards the observation. Missing or reset
counters leave a gap. A remote server or unverified listener provides no sample.

`analysis.capacity.paging` marks a phase `paged` when the listener has major
faults and reads at least 10% of declared artifact bytes, or when the system
swaps. A first read can include a cold file mapping. Background tasks can
cause host swap. This signal cannot identify which file was read or predict
a slowdown. `below_threshold` establishes no resident byte count. A projected
shortfall in `advise` only describes the gap between weights and the pool.

Results, the board and role review show the phase warning. A capacity requirement
rejects paging unless its `allow_paged` field explicitly allows it. An allowance
still needs independent evidence for every requested byte limit. Observed
swap-out, increased swap use or an OOM kill disproves clean fit even with the
allowance.

With one readable AMD GTT adapter, fitr also samples every 500 ms. The
`process_footprint` diagnostic separates anonymous and shared RSS from
file-backed RSS, which it excludes. GTT is adapter-wide. Other render-node
holders contaminate the observation. On main, an incomplete scan of visible
processes leaves contention unresolved, even if the final scan succeeds.
This includes inaccessible descriptor directories, unreadable links and
scan limits. Any observed holder still counts. A complete scan covers only
the processes visible through this procfs mount at sampling time.

The server is already loaded when the
first sample is taken, and the independent peaks need not coincide. This path
cannot establish exact-context resident bytes or assign GTT to one process.
The optional `client_gtt` series appears in this diagnostic and in measured
live depth steps. It never enters the footprint sum. Incomplete sampling,
unobserved process identity, GTT below baseline or peaks in different
samples prevent a clean claim. Allocation ownership and overlap remain
open in [#143](https://github.com/blisspixel/fitr/issues/143).

### Performance

Performance answers how the measured configuration felt:

| Metric | User question |
|---|---|
| Decode | How quickly does the answer stream after prompt processing? |
| Prefill | How quickly does the runtime ingest the prompt? |
| Request TTFT | How long until the first non-empty output, with loaded state claimed only from a gated-request residency receipt? |
| Runtime-unloaded TTFT | How long until first output after fitr unloads the runtime model? |
| Loaded cache-hit TTFT | How responsive was a request with verified cached prompt tokens? |
| Runtime load | What model-load duration did the backend report? |
| Repeat dispersion | How much did the observation move within this run? |

TTFT needs an explicit cache and residency state. The useful categories are:

- runtime unloaded;
- loaded with a verified cache miss;
- loaded with a verified cache hit;
- request residency or cache state unknown.

Unknown cache state is not the same as an observed zero cached-token count.
fitr preserves that distinction and will not certify a loaded/uncached latency
gate from unknown residency or cache receipts. Result presents request,
receipt-proven loaded, runtime-unloaded, and
verified loaded cache-hit TTFT separately. Runtime-unloaded is also not machine cold:
the operating system may still cache model pages.

### Behavior and workload

Capacity says the model can load. Performance says how quickly it ran.
Behavior says whether the output was usable for the declared need. A hardware
purchase intended for local tool agents needs tool-channel, restraint,
context, and workflow evidence, not just decode speed.

User-defined tasks are the bridge from a generic battery to actual work. A
future workload evidence report will add end-to-end trial timing and bounded
workflow contracts. Until those receipts ship, do not divide the current
mixed battery pass count by total run time and call it productivity or useful
throughput. See [workload evidence](workload-evidence.md).

## Explanation without fake certainty

The explanation layer uses five evidence grades:

| Grade | Meaning |
|---|---|
| observed | Present in a sealed measurement receipt |
| derived | Deterministic arithmetic from observed facts |
| projected | A model-based estimate with named assumptions |
| hypothesis | Consistent with a cause, with alternatives still unresolved |
| unavailable | Required evidence is missing |

Current evidence can support statements such as:

- token generation was the slower observed phase;
- the runtime reported partial accelerator placement;
- decode varied by a named amount across the recorded repeats;
- the projected capacity envelope crosses the configured budget between two
  context points;
- a runtime-unloaded probe took a named wall time;
- a saved timing belongs to this exact artifact and placement.

A large prefill-to-decode ratio does not, by itself, prove a memory-bandwidth
bottleneck. Prefill and decode have different algorithms and parallelism. The
honest explanation is:

> Generation was the slower observed phase. This run does not distinguish
> memory traffic, compute, kernel efficiency, contention, or power limits.

Controlled interventions or hardware counters are required before a stronger
root-cause claim.

## Model shape and allocation attribution

The allocation attribution described below is shipped. Compact architecture and
KV-strategy labels appear in inventory and advise only when the installed
artifact's metadata supplies them. Serving tags and model names are not
architecture.

Different shapes need different labels, and they fail in different ways:

```text
MODEL SHAPE
  architecture       MoE | dense | hybrid-linear | recurrent | looped
  kv strategy        full-kv | hybrid-interval-N | recurrent-state
  total parameters   metadata-derived
  active per token   nominal estimate from routing metadata, MoE only
  quant              Q5_K_M   (recipe label, not identity)
```

A `looped` label means the file declared a loop count, a recurrent KV cache
mode, or a scalar loop layer count. fitr does not project that cache. The
label is not a serving measurement, and it is not a recommendation to run
any particular loop count.

Total parameters help explain artifact capacity. Nominal active parameters
help describe the MoE compute path. An interval hybrid supports cache arithmetic
when the artifact establishes both its attending-layer count and complete fixed
recurrent state, including the recurrent group count. A per-layer KV-head array
can establish the count directly; a uniform interval must divide the layer count
to avoid choosing between runtime pattern conventions. Missing state dimensions,
unsupported boolean recurrence patterns, sliding-window layouts, latent
attention, and sparse-attention indexers still require an observed allocation.
fitr withholds conventional KV arithmetic for those layouts. Component
arithmetic remains separate from a measured
safe-budget fit verdict. None of these labels predict
speed, tool competence, or "the best quant for 24 GB." A quant string is a
requested recipe class; two files with the same label remain different
artifacts.

Allocation attribution is similarly specific. At an exact-context memory probe, fitr can
show the runtime-classified accelerator bytes and derive the non-accelerator
remainder from total resident allocation. That observation applies to the
probe point. It does not prove an exact layer count, dedicated VRAM, host
spill, exclusive residency on unified memory, or the absence of every
host-memory transfer.

### Read an existing llama.cpp allocation log

```sh
fitr advise --server-log load.log
fitr advise ./model.gguf --ctx 8192 --server-log load.log --display json
```

The first command reads a regular file of at most 4 MiB. The second
compares model and cache projections with the allocation rows. The
difference is runtime bytes minus projected bytes. An omitted figure
means one side is missing. Logs print rounded sizes, so converted byte
counts inherit that rounding. `Meta()` is a backend label. Its row
cannot be multiplied by a guessed device count.

Each launch starts a new receipt. A zero-size probe and its provisional
compute rows are discarded when the actual model loads. The parser
uses the context initialization line, ignores later slot lengths, and
associates K and V types with the preceding device rows. It counts
unrecognized buffer lines. The summary does not add a second allocation.
`coverage=complete` means both model and KV totals were found. A failed
allocation still appears with its own hint. Neither that coverage nor a
matching context authenticates the log against a GGUF or proves residency,
peak use or a successful load. The CLI therefore keeps both values and
does not supersede projections from a standalone file.

Run load, pull, fit and router probes separately. The [recorded log
fixtures](../internal/advise/testdata/runtime-buffers/README.md) identify
the builds used to check these formats.

## Experiments that answer different purchase questions

These experiments must remain separate evidence families:

### Context sweep

A controlled sweep needs a sealed point plan, verified effective context,
point-specific placement and allocation, unique prompt prefixes, and repeated
speed observations. Changing the allocated maximum while sending the same
short prompt does not test long-context effectiveness.

### Quant tradeoff

A quant view should show the nondominated choices rather than one winner.
Behavioral attribution requires verified same-base lineage, identical task
instances, matching runtime and context, and enough trials to resolve the
difference.

### Sustained run

A soak experiment reports throughput and validated-outcome drift over time.
Without temperature, clock, or power evidence it may say sustained performance
declined. It may not call the cause thermal throttling.

When optional read-only power and thermal telemetry
(`fitr.device.power-thermal.v1` in `internal/device`) is recorded over the run
window, fitr keeps sensor scope explicit: `nvidia-smi` and Linux `hwmon`
counters report `adapter` power/thermal state rather than whole-system wall
energy (which requires a `system`-scoped meter). Absent, `[N/A]`, or
permission-blocked sensors stay `unavailable` rather than coercing to zero.

### Concurrent serving

Concurrency intentionally changes the single-flight protocol. It needs a
separate serving record with aggregate throughput, queueing-inclusive latency,
completion counts, errors, and scheduler configuration. It never enters the
ordinary model Board.

## Buying checklist

Before spending money, pin the decision inputs:

1. Exact target artifact and quant.
2. Required requested and effective context.
3. Workload families and independent validators.
4. Latency and throughput targets.
5. Single-user, sustained, or concurrent operating regime.
6. Required runtime and backend support.
7. Full-accelerator or partial-placement tolerance.
8. Unmeasured requirements that still need a controlled experiment.

Advertised bandwidth, TOPS, price, power, and availability remain sourced
specifications or user assumptions. They never become fitr measurements by
appearing beside them.
