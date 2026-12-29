# Usage

## Install

macOS / Linux:

```bash
curl -fsSL https://raw.githubusercontent.com/blisspixel/fitr/main/install.sh | sh
```

Windows (PowerShell):

If Defender quarantined 0.11.34, use [Windows recovery](#windows-recovery).

```powershell
irm https://raw.githubusercontent.com/blisspixel/fitr/main/install.ps1 | iex
```

That installs one static binary. The shell installer reports when its
destination is not on `PATH`; the PowerShell installer adds its destination to
the user `PATH`. Set `FITR_NO_PATH=1` to leave the persistent user `PATH`
unchanged during automation or an isolated install. The current PowerShell host
can still invoke fitr immediately. The default evidence path needs no Go,
Python, or venv. Pin a release with `FITR_VERSION=v0.9.12`; relocate with
`FITR_BIN`.

The default installer stops if the stable binary cannot be downloaded.
GitHub can withdraw a stable release while its Git tag remains available
to Go. A failed download must not silently switch to `go install` at
`@latest`. A pinned release can still fall back to building that specific
version unless `FITR_REQUIRE_BINARY=1` is set. A custom release URL always
requires the binary. Both installers check that `fitr version` succeeds
before reporting success or changing the persistent PATH.

Both installers bind the downloaded binary to the exact asset entry in the
release's `SHA256SUMS` file. A missing checksum tool, manifest, or asset entry
is an error. The unsafe `FITR_NO_VERIFY=1` setting skips the manifest check.
On Windows the current installers still need SHA-256 to enforce release holds.

The installers on main reject the 0.11.13 and 0.11.34 Windows amd64 pins
before download or source fallback. They also reject downloads matching
either [held digest](https://github.com/blisspixel/fitr/issues/151) on Windows,
including mirror downloads. These checks cannot change an earlier installer
or prevent a separate manual download.

### Windows recovery

**Do not install, run or restore the 0.11.34 Windows amd64 executable.**
Keep Defender enabled. See the [release hold](release-acceptance.md#windows-release-hold-for-01134).
If 0.11.33 is already installed, keep it. If the executable is missing,
install the previous stable release in a fresh PowerShell window with
the default GitHub release source and checksum verification enabled.

```powershell
$env:FITR_VERSION = "v0.11.33"
$env:FITR_REQUIRE_BINARY = "1"
irm https://raw.githubusercontent.com/blisspixel/fitr/main/install.ps1 | iex
```

Close that window to clear the two per-process settings. In a new terminal,
`fitr version` should print `fitr 0.11.33`. If protection blocks installation,
stop and review Protection History. Do not add an exclusion.

### From source

Use Go 1.27.5 or newer. During the Windows hold, use the recovery steps
above on Windows amd64. Avoid the 0.11.34 tag and automatic tag selection.

```bash
git clone https://github.com/blisspixel/fitr && cd fitr
make install
```

### Update

```bash
fitr update --check             # validate the latest stable release receipt
fitr update                     # verify, stage, and replace this binary
fitr update --reinstall         # verify and reinstall the same latest version
fitr update --display json      # fitr.update.v1 event for automation
```

The updater is deliberately bounded to stable releases in
`blisspixel/fitr`. It accepts no repository, URL, target-path, or
checksum-bypass flag. It selects the exact asset for the running OS and
architecture, requires exactly one matching entry in the release's
`SHA256SUMS`, streams the candidate beside the current executable, checks its
SHA-256, and runs the staged binary's `version` command before replacement.
It refuses downgrades, unsupported platforms, symlink-managed binaries, and a
target whose digest differs at the pre-replacement check.

`update --check` and `update` require explicit stable status,
exact repository and tag download URLs, and GitHub SHA-256 digests for the
manifest and selected binary. If a `Client` has no custom `HTTPClient`, fitr
uses the same bounded default client rejecting more than 5 redirects and
HTTPS-to-HTTP downgrades. Both subcommands reject the two held digests before
requesting the executable. A download must match the reported byte count.
fitr verifies the staged file through one open handle (`os.SameFile` and a
bounded read) before running its version command and before replacement. Use a
directory only you or a trusted administrator can modify. File checks cannot
protect a directory controlled by another writer. The installed 0.11.33 updater
predates these additional checks.

On Linux and macOS, replacement is a same-directory rename. On Windows, the
verified candidate is staged and a hidden helper attempts replacement after
the running process exits, because Windows does not replace its active image.
On main the helper uses Windows PowerShell from the system directory and
rechecks both files after exit. A changed candidate or target stops the
replacement. Run `fitr version` afterward to verify completion.
If the executable directory is not writable or a package manager owns the
path, use that package manager or rerun the installer. No automatic update
check occurs during ordinary commands.

If GitHub rate limits the anonymous check, fitr reports the HTTP status and
any valid retry delay or quota reset time in UTC. It omits the response body.
You can still use the [installer](#install), which downloads release assets
directly. The updater continues to require the stable release metadata.

The checksum binds the binary to the manifest published with the same GitHub
release. It detects corruption and mismatched assets; it is not an independent
publisher signature.

A rankable run needs a serving runtime and verified artifact identity. Ollama
exposes a runtime content digest. A readable GGUF reported by an already-running
llama-server can be hashed for inspection, but that post-load file hash does not
prove which bytes the process loaded, so the result remains unrankable without
a runtime binding receipt. For a generic OpenAI-compatible endpoint, set
`FITR_OPENAI_MODEL_SHA256` to an independently obtained expected digest; the
endpoint must assert the same digest. A mutable model label or an endpoint
assertion by itself is not artifact evidence.

Authenticated OpenAI-compatible endpoints use `FITR_OPENAI_API_KEY`.
`OPENAI_API_KEY` is considered only for the official HTTPS OpenAI host. Tokens
are intentionally not accepted as command-line flags, where shell history and
process listings could expose them. Auto-discovery never attaches credentials.

`fitr run` executes generated Python inside bubblewrap on Linux when `bwrap`
and `/usr/bin/prlimit` can run a probe with no network and no home directory.
The probe imports a second file from the task directory. Python stays in
isolated mode and searches the task mount after the standard library.
Combined verifier output over 1 MiB stops grading with an executor error.
If an earlier Linux isolated run reported a missing built-in module
(`solution` or `cart`), rerun it with the corrected worker. That import
failure did not test the answer. Historical receipts stay unchanged.

The worker uses the interpreter that probe ran, `/usr/bin/python3` or else
`/usr/bin/python`, not whatever `python` means on `PATH`. A missing
interpreter stops the run before speed and memory are recorded. A missing
sandbox records executable tasks as SKIP before a model call. macOS,
Windows, and a refused user namespace stay SKIP. `--allow-unsafe-exec` is a
separate unisolated path: it requires `python` on PATH, the process has the
user's ordinary filesystem, environment, credential, and network access, and
its observations stay INCONCLUSIVE. Auto, tailor, role confirmation, and the
context pack keep generated code disabled.

Terminal views of the loop, regenerated from the real printers:

<img src="assets/advise.svg?v=0.11.3" alt="fitr advise (demo data)" width="820">
<img src="assets/apply.svg?v=0.11.3" alt="fitr apply (demo data)" width="820">
<img src="assets/board.svg?v=0.11.3" alt="fitr board (demo data)" width="820">
<img src="assets/top.svg?v=0.11.3" alt="fitr top (demo data)" width="820">

### Read the recorded trials

`run`, `view`, and HTML export show separate observations for
code writing, code repair, and the short tool loop. A row such as
`Code repair 1/2 passed, 1 error` means two trials had a binary result
and a third encountered an error. A row with no binary results says
`unscored`. Unplanned rows stay absent. These counts describe individual
exercises. The needs and overall suitability verdict still depend on
the evidence contract. Where coding or repair observations carry prompt
formatting metadata, `analysis.prompt_rendering` (`fitr.analysis.run.v1`)
distinguishes chat-template formatting from plain-completion prompting at load
time without extrapolating missed trials.

Agents can read `analysis.task_observations` on the JSON run result event
or `task_observations` in `fitr view --display json`.
The keys are `code_write`, `code_fix` and `tools` in the `task` field.
The five counts are `passed`, `failed`, `inconclusive`, `errors` and
`skipped`. No model text is needed. A false `quality_measured` on the
run event means no behavioral gate reached PASS or FAIL. Observations
can still be present when identity evidence is incomplete.

The 0.11.35 candidate changes the repair extractor. It selects one
explicitly named editable file even if an unnamed example precedes it.
A lone unnamed Python block uses the task default. Ambiguous, unfinished
or undeclared edits stay inconclusive. The worker selects once before
verification. The exercise measures whether the selected file works.
A passing file does not establish that the answer followed every
formatting instruction.

An older grader could run an example instead of the named repair.
Historical runs retain the results from their original grader. Rerun
affected evaluations before comparing. The new strategy changes both
the effective task and spec hashes.

### After the first run

A quick run checks setup and can reveal a failure. To compare two models,
keep the context, repeats and `--seedset` fixed. Use `fitr compare` or
`fitr board` to inspect comparable results. A [decision spec](decisions.md)
can apply requirements to the same sealed evidence. Missing required
evidence leaves the decision unresolved with exit code 4.

For an exact capacity requirement, check the context of the allocation
probe. The normal run probes 32,768 tokens separately from the context
requested for the battery. On main a resident observation at a different
window leaves the requested limit unresolved, even if the run saw paging.
For another window, choose two distinct points with a runtime that reports
allocation, for example `fitr experiment context qwen3:8b --ctx 4096,8192`.
This starts inference at both points.

If fitr cannot read a running server's configuration or compute backend,
repeating the same command may leave the same gap. With no comparable
groups, a text board can show **UNRANKED HISTORY** for otherwise valid
measurements. It lists the model, requested context and missing evidence.
Open `fitr top history` to inspect saved runs. Exit 0 here means that
the history view opened. No score, ordering by speed or recommendation
is available. The JSON and silent modes keep the empty-board error
(exit 1). Comparison still requires observed configuration and placement.

For a long document or repository, [test the task at depth](context-quality.md).
A short prompt can exercise the allocation without exercising that much input.
For a loaded llama-server router, use `fitr advise <router-model-id> --runtime-memory`
to see [allocations by pool](backends.md#llama-server-router-memory).
`--ctx N` checks the total across slots.

For a shared server, start with [serving experiments](#serving-experiments).
A [staging probe](#staging-endpoint-probes) starts with a network-free preview.
[Saved vLLM windows](#saved-vllm-counter-windows) can reveal foreign traffic
without sending requests. See the [team endpoint roadmap](../ROADMAP.md#team-endpoint-qualification)
for the remaining deployment checks. A [shell agent](agent-interop.md#use-fitr-from-a-shell)
can follow the same commands and request JSON where supported.

### Bounded fitting

`fitr tailor` is the guided entry. `tailor plan` records the role, the
required outcomes, the installed candidates, the context window, and exactly
one capacity policy. `tailor start --approve-plan` measures that sealed plan.
Without `--approve-owned-runtime`, the assessment uses the selected Ollama endpoint and
does not launch a private server. Two to four candidates, a reserve, and
`--approve-owned-runtime` hand the same context and reserve to `fitr auto`.
Start refuses an owned runtime file that still has the 8192 token and 2 GiB
inspection defaults, and it does not rewrite that file.

An absolute ceiling is not a reserve subtracted from free memory, and it is
not written to `OLLAMA_GPU_OVERHEAD`. fitr uses `OLLAMA_BASE_URL`. The Ollama
CLI uses `OLLAMA_HOST`. Pass `--endpoint` when they name different clients.
Loopback is not proof that inference ran locally. An explicit endpoint does
not depend on discovering another backend.

The preview lists candidates, context, KV settings, the resource policy, the
task schedule, repeats, the confirmation rule, retention, and permitted
actions. `--workload` expands a preset into those visible requirements.
`--desired-context` is the working context the operator asked for, and
`--context-meaning` says whether that number is the total window or usable
input. A smaller `--ctx` does not satisfy it. `--harness hermes` keeps the
documented 64000-token Ollama floor; 59392 is not an eligible recommendation
for that floor. `--weight-quant` is the declared weight quantization.
`--kv` is the requested cache precision. `--kv q8_0` also records flash
attention as required on the sealed plan, because quantized KV is refused
without that request. The flag does not enable flash attention on a server
that is already running, and it does not prove the server applied either
setting. `--scope screen` collects screening and does
not qualify a coder or a populated long-context workload.
A rate floor the repeats cannot establish, even if every check passed, stops
the plan before inference and is not lowered. Document tiers are payload
bytes, not a token-window search.

`tailor status` and `tailor resume` show the phase, completed evidence
points, and the remaining decision. Resume does not mint a confirmation seed
or rerun a finished point. `tailor adopt --approve-adoption` records a fitr
role selection only, and only for a finished owned fitting. It does not
change an Ollama alias, configure an external agent, or restart a runtime.
A finished endpoint assessment stays unresolved for adoption. Its recommendation
now projects each pinned point's validated record and takes artifact, runtime,
device and tested context only from those observations; a missing or changed
record stays unresolved, and a session phase or point count supplies no
identity. The memory probe uses the planned context. Changing task definitions after preview
requires a new plan before start or resume. Failed checks keep the task, seed, parser, field, verifier,
and hashes. The response is not retained and is not reconstructed.

`fitr auto` collects an explicit installed shortlist for one role under a fixed
runtime configuration. The owned Ollama runtime supports Windows and Linux on
CPU-only machines or one NVIDIA GPU. See the
[Linux runtime check](release-acceptance.md#linux-owned-runtime-december-16-2026)
for the WSL2 scope and installation constraints. It checks feasibility and resources
before inference, charges each actual request before dispatch, protects a
fresh confirmation allowance, and retains uncertainty and failed quality
floors. Manual adoption is the default.

Use `auto runtime` to inspect the installation, `auto start` to declare a
finite investigation, and `auto status` to inspect its outcome and evidence
gaps. `--context-tiers` on `auto start` collects the document pack beside the
battery when the role declares a usable-context floor. Read [bounded auto
mode](auto-mode.md) for the full preparation and adoption contract. Discovery,
source resolution and cleanup remain separately invoked operations.

### Disk

`--pull` checks that the reported layer leaves headroom on the model volume.
The reserve is the smaller of 10% of the volume and 10 GiB.

The check fires on the first frame that reports a size. If the layer cannot fit
within the free bytes after reserve, fitr stops reading the pull stream and
reports the layer size, free space, and reserve in bytes. Ollama reports size
per layer. This check cannot establish the whole download's size or how many
bytes the server has already written. The volume is `$OLLAMA_MODELS` if set,
else `~/.ollama/models`.

If free space cannot be read the pull proceeds. fitr does not invent numbers and
will not act on one it failed to read.

### Hardware coverage

What fitr can read, by platform and vendor. Where it cannot read something it
says so and omits the caveat rather than estimating one.

| | GPU name | Total budget | Free right now |
|---|---|---|---|
| NVIDIA discrete, any OS | `nvidia-smi` | `nvidia-smi` | `nvidia-smi` |
| NVIDIA GB10 / Thor, Linux | `nvidia-smi` | `/proc/meminfo` `MemTotal` addressable pool | unavailable |
| AMD dedicated, Linux | `rocm-smi`, else `lspci` | `drm sysfs` VRAM | `drm sysfs` VRAM (total minus used) |
| AMD APU, Linux | `rocm-smi`, else `lspci` | positively identified single-adapter GTT mapping limit | smaller of observed GTT headroom and host MemAvailable |
| AMD, Windows | `Win32_VideoController` | registry `qwMemorySize` | not available |
| Apple Silicon | `system_profiler` | `iogpu.wired_limit_mb`, else assumed share | not applicable |
| Intel iGPU | `lspci` / CIM | treated as unified memory | not available |

Three honest gaps. AMD free VRAM on Windows needs DXGI's
`QueryVideoMemoryInfo`, which is COM and per-adapter; the registry figure is a
static capacity, not live state. Apple Silicon has no separate VRAM to be free.
NVIDIA GB10 and Thor likewise share one Linux system pool, while their
dedicated-memory fields report no usable total or free reading. On those
systems `MemTotal` is addressable capacity, not a safe current model budget,
and fitr does not relabel it as free memory. If a future driver reports a
nonzero capacity through `nvidia-smi`, fitr preserves the value but labels it
as unified capacity rather than dedicated VRAM.

The GPU-memory probes have been exercised on a Windows host with a discrete
NVIDIA card. Clean Linux and macOS runners exercise installation and the full
decision loop against a pinned native runtime, but their hosted hardware does
not validate the physical GPU-memory probes. The remaining probe paths follow
their platform interfaces and have automated tests; treat them as unverified
on physical hardware until a native acceptance row records otherwise.

Hardware choice is not a single speed ranking. Capacity, prompt processing,
generation, first-response latency, model behavior, placement, and intended
workload answer different questions. See [Choosing hardware with fitr](choosing-hardware.md)
for the current evidence boundary and the planned context, quant, sustained,
and serving experiments.

### Memory budget by platform

`fitr` prints the provenance of every capacity input rather than silently
substituting an advertised number. A dedicated-memory total can be a planning
budget. An addressable unified pool is only physical capacity until an
operator supplies a safe budget or a runtime receipt proves one loaded point.

| Platform | Source | Kind |
|---|---|---|
| NVIDIA discrete | `nvidia-smi` total, and free where a contention caveat applies | measured |
| NVIDIA GB10 / Thor on Linux | `/proc/meminfo` `MemTotal` and timestamped `MemAvailable` | measured addressable pool plus transient availability, not an implicit safe budget |
| AMD or Intel dedicated memory on Linux | `drm sysfs` | measured |
| AMD APU on Linux | single-adapter `mem_info_gtt_total`, with AMD vendor, amdgpu driver and kernel APU GC identity | measured mapping limit, not extra RAM or a safe budget |
| AMD integrated on Windows or Intel integrated fallback | system RAM | measured addressable pool, not safe free budget |
| Apple Silicon, limit set | `iogpu.wired_limit_mb` | measured |
| Apple Silicon, default | 75% of `hw.memsize` | **assumed** |
| Override | `--vram-gb N` | you said so |

Linux AMD GTT capacity is never added to the BIOS VRAM carve-out or inferred
from their ratio. Missing or invalid counters and ambiguous adapter identity
remain unknown. A carve-out alone does not reject an unmeasured model on a
recognized shared-memory GPU. `--vram-gb` still supplies a deliberate planning
budget, and shared-memory resident evidence still needs the requested context.
Observed CPU serving placement selects host RAM; a missing accelerator reading
does not establish CPU serving. This does not establish native APU model loading.

On a single identified Linux AMD APU, `fitr device --display json` reports
`unified_pool_account` and, when observed, `unified_pool_availability`.
`run --capacity-reserve-gb N` seals the smaller of host `MemAvailable` and
GTT total minus used, applies any lower container headroom and subtracts
the reserve. Both read times and the limiting counter survive replay.
Missing inputs cannot justify a reserve. Use `--capacity-budget-gb` for a
separately established safe limit. See [APU accounting](choosing-hardware.md#linux-apu-availability).
Target-specific resident CPU placement can use the host-memory path instead.
Missing GPU discovery and unknown serving placement do not establish CPU
execution or a host-memory budget. A run refuses to seal a memory capacity plan
until its resource domain is observed; an explicit byte budget alone does not
identify that domain.

`fitr advise <model>` still answers before a load on Linux when no accelerator
budget was measured. It projects against system memory, says that CPU placement
is assumed, and keeps the verdict at SKIP. Host-memory reports answer two
questions from that projection:

| Line | Question | Budget |
|---|---|---|
| `dedicated` | What fits if this machine does nothing else? | total physical memory |
| `everyday` | What fits beside what is open now? | current available memory |

Each line prints the projected need, what it leaves or how far it is over, and
the largest projected context. JSON carries them as `memory_budgets`. Runtime
buffers are not included, so leave room and confirm the chosen context with
`--load`. A model that is already loaded makes the `everyday` reading
unmeasured, because free memory already excludes it. When other models are
loaded, a note says so. `--vram-gb` replaces both lines with your budget.

llama.cpp, including the copy inside Ollama, can keep past prompts in system
memory. The default limit is 8 GiB (`LLAMA_ARG_CACHE_RAM`, in MiB). That memory
grows with use, so a receipt taken just after loading does not show it, and
neither line includes it.

A context above the maximum the model declares is refused by name instead of
being projected.

Ollama can report a CPU allocation smaller than the model file. That cannot be
the allocation, so `run` and `advise` record it as unmeasured with both byte
counts instead of passing a resident-memory gate.

Apple Silicon shares one pool, but the GPU cannot wire all of it. Reporting
installed RAM as GPU-available memory is the unified-memory version of grading
against total instead of the active kernel policy: it can certify a model that
does not load. Raise the ceiling with `sudo sysctl iogpu.wired_limit_mb=N` and
fitr reads it back as a measurement rather than an assumption.

The 75% figure is kernel policy, not a published constant, so it is labelled
assumed and is intended to err conservatively. It avoids treating every byte
of installed RAM as an unconditional model budget.

## Commands

| Command | Does |
|---|---|
| `fitr` | installed inventory: measured / unproven / incompatible / stale, fit windows, and the one thing to do next on each row |
| `fitr tailor plan\|start\|status\|resume\|adopt` | one resumable fitting for this machine and this work; see [personal fitting](personal-fitting.md) |
| `fitr run <model> [--quick\|--full\|--checks-only] [-k N] [--ctx N] [--capacity-budget-gb N\|--capacity-reserve-gb N] [--power-telemetry]` | measure a model; optionally seal an explicit safe-capacity policy or sample read-only power/thermal telemetry; checks-only runs the generated battery for calibration |
| `fitr run <model> --context-tiers <bytes,bytes[,...]> [--ctx N]` | collect one document-task phase at a fixed window instead of the ordinary battery; Ollama only; see [context quality](context-quality.md) |
| `fitr` / `fitr advise` | Inventory and next steps |
| `fitr advise <model> [--vram-gb N] [--ctx N] [--load] [--fit]` | Check model fit and show the next step |
| `fitr advise [model.gguf] --server-log <path> [--display MODE]` | [Inspect recorded llama.cpp buffers](choosing-hardware.md#read-an-existing-llamacpp-allocation-log) and compare projected and reported bytes without a load |
| `fitr advise <router-model-id> --runtime-memory [--ctx N]` | show the loaded llama-server router allocation per pool; optional context checks the allocation across slots |
| `fitr suggest [model] [--size-gb N] [--ceiling-gb N]` | project one fixed reviewed library set; shared or unmeasured memory is not a fit; `--ceiling-gb` is an operator ceiling, not a measured resident budget; registry manifest checks fail closed above 1 MiB and refuse unsafe redirects; a pull line is a recipe |
| `fitr apply [model] [--ctx N] [--no-mutate]` | print how to persist a measured context; print-only contract (`--no-mutate=false` is refused) |
| `fitr tune [a b] [--ownership] [--endpoint URL] [--no-mutate]` | print request and start-time knobs, diff restart boundaries, or emit a read-only serving-process ownership and socket-scope report (`--ownership`); print-only contract |
| `fitr export <model> [--out PATH] [--retonr]` | HTML scorecard, and/or opt-in evidence for [retonr](retonr.md) |
| `fitr view [model\|result.json] [--display MODE] [--full]` | reopen a saved result; `--full` emits the complete sealed record only with JSON display |
| `fitr board [--current] [--display MODE] [--full]` | compare by device; `--full` emits complete sealed records only with JSON display |
| `fitr top [--view VIEW]` | open the keyboard-first Live, Result, Board, History, and Inventory monitor |
| `fitr top view [model\|result.json]` | open a selected saved result in the monitor |
| `fitr top run <model> [run flags]` | run the same evaluator with structured live progress |
| `fitr top --snapshot` | emit the versioned privacy-safe presentation snapshot as JSON |
| `fitr top history [path\|clear --yes]` | browse, locate, or clear archived runs while keeping canonical results |
| `fitr doctor <model> [-n N]` | can this box be measured fairly at all? (~1 min) |
| `fitr diag <model>` | 5-rung tool-use plumbing diagnostic |
| `fitr compare <a> <b>` | difference/ratio intervals; paired flips (accuracy can hide them) |
| `fitr decide [model\|result.json] --spec decision.json` | evaluate sealed evidence against explicit workload requirements; unresolved required evidence exits 4 |
| `fitr experiment context <model> --ctx 4096,8192,... [-k N]` | run a predeclared exploratory context plan with point-specific allocation and required-equal factor checks |
| `fitr experiment quant <result.json>... --spec decision.json [--lineage conversion.json]` | build a decision-relative conservative configuration frontier; optional lineage verifies a shared base revision |
| `fitr experiment confirm <model> <model>... --spec decision.json [--ctx N] [-k N] [--min-gap F] [--noise-from result.json]` | seal the selected candidate set and confirm only a separated objective; a timed objective refuses, before inference, a repeat budget that cannot separate the declared gap |
| `fitr experiment workload <model> [-n 3] [--ctx N] [--workflow pi-workspace]` | run policy-repair, or the pinned pi-workspace session. pi-workspace does not launch Pi |
| `fitr experiment prompt-render --live --endpoint URL --artifact PATH [--thinking disabled] --out FILE` | test counterbalanced `plain-completion` vs. `chat-template` coding tasks against `llama-server` without changing server defaults |
| `fitr experiment decoding --live --endpoint URL --artifact PATH [-k 1] --out FILE` | test counterbalanced unconstrained vs. native `json_schema` decoding against `llama-server`, separating syntax validity from semantic accuracy |
| `fitr experiment reasoning --live --endpoint URL --artifact PATH [--reasoning-budget 1024] --out FILE` | test counterbalanced `thinking_disabled` (`--num-predict`) vs. bounded `thinking_enabled` (`--reasoning-budget`) across reasoning checks on `llama-server` |
| `fitr experiment serving <model> [--concurrency N] [-n N]` | measure throughput, client queueing, request duration and tail latency at a declared concurrency |
| `fitr experiment modelset plan\|classify` | seal an ordered set, then derive an unresolved report from one recorded body. It does not contact a runtime or claim co-residency |
| `fitr experiment reference plan\|run` | seal the frozen external-reference subset, or accept a recorded verifier file after preflight. It does not launch a harness. See [workload evidence](workload-evidence.md#external-reference-pack) |
| `fitr discover add <source> --role <role> [--model <reference>]` | capture a private, unmeasured model or harness idea |
| `fitr discover list\|plan [--role <role>]` | inspect the private inbox or draft next evidence steps without network access |
| `fitr discover requalify <input.json>` / `--prior <a> --current <b>` | derive which supplied claims still apply to two operator-supplied installations or two sealed run records (with optional `--claims`, `--claim`, `--out`, and `--json`). It does not read the host or mutate any file. A stale or unresolved claim exits 4. That exit is not a failed task |
| `fitr discover attach-source <idea-id> <receipt.json>` | copy validated source metadata into a private association; keep the idea unmeasured |
| `fitr discover plan <idea-id> [--source <resolution-sha256>]` | inspect one source-aware plan; select explicitly when multiple receipts exist |
| `fitr discover detach-source <idea-id> <resolution-sha256>` | remove only the managed association copy; see [source attachments](source-attachments.md) |
| `fitr role init <name> --quality <need> --memory-gb <limit> [--ctx N]` | declare mandatory quality and resource floors for a personal role |
| `fitr role define <role.json>` / `show <name>` | version or export explicit requirements, preferences and freshness limits |
| `fitr role list` / `review <name>` | inspect role screening, evidence gaps, preference bounds and sensitivity; see [roles](roles.md) |
| `fitr role attach <name> <result.json>` / `detach <name> <digest>` | pin or remove a canonical evidence reference without deleting its source |
| `fitr role confirm <name\|bundle.json>` | seal role preferences before fresh trials, or inspect a saved confirmation; see [confirmation](role-confirmation.md) |
| `fitr role adopt <name> <bundle.json>` / `status <name>` / `rollback <name>` | explicitly retain a qualified selection, recheck it or restore valid previous evidence |
| `fitr mcp serve` | serve bounded read-only role tools over MCP 2026-07-28 stdio; see [interop](agent-interop.md) |
| `fitr source resolve hf --repo <owner/model> --revision <revision> --file <path> --out <receipt.json>` | resolve explicit public file metadata at an immutable commit without downloading weights; see [source resolution](source-resolution.md) |
| `fitr source resolve hf ... --screen --ctx N --fit-budget-gb N --allow-license ID --allow-architecture ID` | screen publisher, declared license, GGUF architecture and projected components in order; runtime support and resident memory stay unmeasured |
| `fitr artifact bind --source <receipt.json> --mapping <files.json> --out <artifact.json>` | hash explicitly mapped local files within byte/time bounds; see [artifact binding](artifact-binding.md) |
| `fitr artifact show <artifact.json>` | validate and inspect a saved local-byte observation without reopening model files |
| `fitr source show <receipt.json>` | validate and inspect a saved metadata receipt offline |
| `fitr cleanup plan <directory> [--min-age-days 7]` | bounded read-only storage inventory with aged partial-download review candidates; see [cleanup](cleanup.md) |
| `fitr desktop status [--role NAME]` | read-only Omarchy status document from sealed role review, selection status, and analysis; default display is json; opening it does not measure; see [Omarchy](omarchy.md) |
| `fitr desktop benchmark [--role NAME] [--confirm]` | start one allowlisted local run only when `--confirm` is set and locality is proven again |
| `fitr desktop install [--plugins-dir DIR]` / `fitr desktop remove --yes` | copy or delete only the marked Omarchy plugin directory; neither command edits `shell.json` |
| `fitr device [--display MODE]` / `fitr profiles [new]` | fingerprint and gates; `new` writes an UNCALIBRATED local profile |
| `fitr device --endpoint http://127.0.0.1:8080 [--display json]` | [Inspect Linux AMD GTT counters](choosing-hardware.md#read-linux-listener-counters) for a running llama-server without inference. Exit 0 means paired readings were available. Exit 4 leaves the observation unresolved. |
| `fitr calibrate <a> <b> [--out PATH] [--lineage PATH]` | paired item discrimination; optional same-base lineage receipt |
| `fitr calibrate merge <pair.json>... [--out PATH]` | aggregate unsigned leads without claiming verified campaign readiness |

| Level | Runs | ~Time |
|---|---|---|
| `--quick` | speed, memory, plumbing; executable tasks use the Linux sandbox when it is available, otherwise SKIP | minutes; smoke-test the stack |
| *(default)* | + all 36 generated checks across 30 families, refusal, safe tool withdrawal, and the sandboxed coding tasks when the worker is available | many minutes; first real measurement |
| `--full` | + long-horizon agent task in that same sandbox | tens of minutes |
| `--checks-only` | generated checks only; requires `--seedset`, defaults to 5 repeats | model-dependent |
| `--context-tiers` | document pack only: two to four payload sizes, nine cells each; no default battery | operator-declared |

A default run tells *broken* from *working*, not 71 from 74. `--full` adds up
to 40 agent turns. On Linux those coding and agent grades are measured inside
bubblewrap when the sandbox probe succeeds, and they stay SKIP when it does not.
Ctrl-C is safe (exit 130).

## Flags worth knowing

For source resolution, `--screen` requires a positive context and component
ceiling in GiB. Repeat `--allow-license` and `--allow-architecture` for explicitly
accepted identifiers; missing lists leave their gates unresolved.
`--require-first-party` optionally requires every declared base author to match
the repository owner. `--fit` runs only the component projection, using the
artifact's declared context and detected addressable capacity when not supplied.
Neither command observes runtime allocation or interprets license terms.

Both read at most 32 KiB per file by default. `--header-bytes N` explicitly
changes the allowance up to 8 MiB; there is no automatic retry. Complete GGUF
metadata and one complete file or consistent shard group are required.
The prefix may contain leading tensor bytes when metadata is short. Missing
metadata, unsupported arithmetic, companions or multiple independent models
keep the projection unresolved. With `--fit` or `--screen`, `--out` also
stores the screening policy, prefix observations, and component plan. Older
receipts without those fields keep their bytes. The same facts appear in
stdout as one JSON document with `--display json`.
Source screening and fit exit 4 when blocked or unresolved, and 0 only when the
requested gates or component comparison clear. See [source resolution](source-resolution.md).

- `-k N` explicitly sets the repeat count for noisy tasks and generated-check
  rounds. Without it, standard and full runs use three speed and classic-task
  repeats but one complete generated-check round; quick uses one, and
  checks-only uses five. A single observation is not a measurement: identical
  configs vary 10-20 pp.
- `--seedset NAME` pins the generated-instance set. With compatible provenance
  and matching complete plans, this enables a paired test in `fitr compare`.
  Fresh instances per run remain the default. Both `compare` and `calibrate`
  select the latest result for each name. For example, `model` and
  `model:latest` select the same result. A repeated run ID stops the command
  before it reports a comparison or writes a calibration pair.

  **Limit for repeated tool checks.** Distinct IDs rule out reuse of the
  same receipt but cannot independently prove fresh execution. The plan
  identifies the assigned tasks and seeds. A passing check lacks an input
  digest, and a graded miss hashes the prompt without the tool definitions.
  Neither proves the effective rendered request and sampling settings for
  every attempt. Until that evidence exists, keep a four-run tool reliability
  diagnosis unresolved, even if all four scores and seedsets match.

  **Offline stability view (`fitr experiment stability`).** Pass a predeclared
  `fitr.experiment.tool-stability.v1` bundle carrying per-run execution nonces,
  distinct receipt digests, matching provenance (artifact, machine, runtime,
  prompt template, sampling, seedset, task definitions, and scorer), and
  per-attempt rendered request digests (`request_sha256`) to classify each
  instance as `always_passed`, `always_failed`, `mixed` (with exact flipped run
  IDs), or `unresolved` (explicitly preserving missing, cancelled, refused,
  infrastructure error, and contaminated outcomes) with per-family counts and
  zero changes to decisions or rankings. Passing current saved result files
  directly to `fitr experiment stability <run1.json> <run2.json>...` checks
  provenance and duplicate receipts, then exits `4` (`unresolved`) listing the
  exact missing per-attempt fields documented above.

  **Offline prefix-reuse distance view (`fitr experiment prefix-distance`).**
  Generate a sealed, deterministic paired-block sequence plan across two
  already-qualified configurations on the same host with opt-in synthetic text,
  fixed input/output budgets, matched unique-prefix controls, and primary plus
  held-out splits (`fitr experiment prefix-distance plan --host ID --config-a A --config-b B --prefix-tokens N --opt-in-synthetic --distances 0,1,4,16 --out plan.json`),
  or evaluate a recorded `fitr.experiment.prefix-distance.bundle.v1` bundle
  offline (`fitr experiment prefix-distance bundle.json`). Missing reused-token
  or memory-pressure counters are labeled `unknown`. The evaluator stops with
  exit `4` if cache state at distance `0` cannot be distinguished from warmup or
  if primary and held-out rankings disagree, compares four-distance screens
  against dense sweeps on identical hardware (counting wrong confident choices
  separately from abstentions), keeps cached samples disqualified from raw
  uncached prefill evidence, and makes no automatic configuration changes.
- `--checks-only` is the efficient battery-calibration level. It requires a
  seedset and uses five fixed repeats by default. Both sides of a pair see
  every declared instance. See [calibration.md](calibration.md).
- `--lineage PATH` (`fitr calibrate`) attaches a `fitr.lineage.same-base.v1`
  receipt from a `fitr.lineage.conversion.v1` manifest that names both
  runtime-bound artifact digests and one base revision. Family names are not
  lineage. Unsigned pairs with a valid receipt are still not decision-grade.
- `--backend auto|ollama|llama-server|openai` picks the serving runtime;
  see [backends.md](backends.md). Extra listen URLs: `$FITR_DISCOVER_URLS`.
- `--context-tiers bytes,bytes[,...]` (run) collects a document-task phase
  instead of the ordinary battery. Pass two to four strictly increasing payload
  sizes between 2048 and 65536 bytes. There is no default set: the sizes are
  sealed into the evidence. Mutually exclusive with `--quick`, `--full` and
  `--checks-only`. Requires Ollama. This is not `fitr experiment context`, which maps
  capacity and performance across windows and cannot certify a winner. See
  [document context tasks](#document-context-tasks) and
  [context quality](context-quality.md).
- `--ctx N` sets the request context (default 8192). This is how you *measure*
  an `advise` remedy: `fitr run m --ctx 4096`. A non-default ctx is
  recorded beside the runtime-reported effective context. `board` and
  `compare` require that effective receipt and will not rank a request the
  runtime did not verify. `fitr apply` then prints the command to persist that
  setting; fitr never restarts the server.
  `compare` never changes or reinterprets a saved context. Measure both
  configurations with the same `--ctx`, then compare them. The current CLI
  selects the newest exact named result; use History to select a specific
  saved pair.
- `--capacity-budget-gb N` (run) seals the operator's final safe memory
  budget before the allocation probe. It does not derive that budget from a
  device name, nominal capacity, or current free memory.
- `--capacity-reserve-gb N` (run) seals current availability, its source and
  observation time, then subtracts the exact operator reserve. If a process
  container has less headroom, the formula uses the smaller base. Zero is a
  valid explicit reserve. This flag is mutually exclusive with
  `--capacity-budget-gb`. Swap is excluded. Platforms without a defensible
  current-availability reading require the explicit budget form.
- `--sequential` and `--max-rounds N` (run) opt into result schema 7 using the
  exact-rational anytime-valid betting e-process and per-family guard for
  generated checks (default cap 48 family rounds per need; fixed schema-6
  sampling remains the default). Requires a fresh CSPRNG selector seed and is
  mutually exclusive with `--seedset`, `--checks-only`, `--quick`, and
  `--context-tiers`. Sequential schema-7 results replay offline via
  `fitr experiment replay <record.json>` and are refused by paired `compare`
  and `calibrate`, which remain fixed-plan only.
- `--power-telemetry` (run) samples bounded read-only GPU/adapter power and
  temperature telemetry (`nvidia-smi` CSV or Linux `hwmon`) alongside the run
  window (`fitr.device.power-thermal.v1`). Absent, unsupported, or interrupted
  sensors remain `unavailable` or `partial` (`EnergyJoules` and
  `JoulesPerVerifiedTask` stay `nil` unless full-window power samples cover the
  boundaries and verified passing tasks `> 0`). Adapter power counters cover
  the GPU/device adapter only, not whole-system wall energy. `fitr view` and
  HTML exports also surface load-time `power / thermal` and separated
  `reasoning` accounting summaries when present.
- `--load` (advise) loads an Ollama model and reads `/api/ps` so fit includes
  the live resident allocation, including runtime-managed memory beyond
  modeled weights and KV. It requires an explicit `--ctx`; compatibility is
  earned only when `/api/ps` reports that same effective context. `--fit` runs
  `llama-fit-params` on a GGUF when that binary is on PATH and reports its
  aggregate device-memory projection from its trace log, up to an 8 MiB
  diagnostics limit. The
  current adapter does not capture the fitter's adjusted context, offload,
  tensor placement, binary version, or host-memory domain, so the projection
  is descriptive: it remains SKIP and does not enter a context row or produce
  a fit remedy. The weights+KV projection remains the default for conventional
  attention and is labeled as such. A loop declaration (`num_loops`,
  `recurrent_kv_cache_mode`, or the scalar loop layer counts) withholds that
  projection. The file value is not the serving loop count, a missing key is
  not defaulted, and a publisher recommendation that is not in the artifact
  stays unobserved. Hybrid recurrent architectures stay SKIP
  until `--load` observes their allocation at the runtime-reported context.
  Split GGUF weights are summed only after every declared shard is present.
  Pass any numbered shard of a split GGUF to `fitr advise`. fitr requires the
  complete declared set and sums every shard before evaluating capacity. A
  local path is an advice input, not a launch request: `fitr run` measures the
  exact model already served by the selected runtime. `--fit` invokes
  `llama-fit-params` for that one artifact; it is not a multi-model fit-set
  test.

  ```bash
  fitr advise "/models/model-Q4_K_M-00001-of-00009.gguf" \
    --ctx 32768 --display json
  ```

  Any numbered shard may identify the set, but every declared sibling must be
  present. The JSON reports the same evidence contract as the terminal table;
  automation should read its `tier` because compatible and SKIP both exit 0,
  while low-memory and incompatible exit 3.
- `--pull` fetches a missing Ollama tag before measuring. Pasted Hugging
  Face GGUF URLs pull automatically (they *are* the request to fetch).
- `--allow-unsafe-exec` runs unisolated built-in Python diagnostics after an
  interpreter preflight. The process must exit successfully and finish with
  one exact verifier receipt. These defenses do not create a sandbox, so the
  observation remains INCONCLUSIVE and is excluded from rankings.
- `--profile P` forces a device profile instead of auto-matching.
- `--vram-gb N` (advise) supplies an operator-declared GPU or unified-memory
  planning budget. Use it to encode a deliberate operating reserve, not the
  nominal sticker capacity. Without a safe budget or a point-specific runtime
  receipt, addressable unified capacity remains SKIP; fitr never guesses from
  the GPU's name.
- `--ctx N` (advise) is the context to size against; default is the model's
  max from GGUF metadata.
- `--html` (run) writes a self-contained HTML scorecard next to the JSON.
  Off unless you pass it. `fitr export <model> [--out PATH]` does the same
  from a saved result. The page carries an opaque device ID and only the
  allowlisted configuration needed to interpret the result. It omits raw model
  output, hostnames, local paths, the raw fingerprint key, and arbitrary
  runtime configuration. Performance and capacity are separate sections;
  decode and prefill carry `tok/s`, TTFT carries seconds, and resident memory
  appears only for a verified requested-32K allocation receipt. It is never
  uploaded automatically.
- `--full` with `fitr view --display json` or `fitr board --display json`
  emits the complete sealed local record instead of presentation JSON. Full
  records can contain raw model output, hostname, and device details; keep
  them local unless you have reviewed them.

## Output modes and exit codes

Every documented subcommand accepts `--help` and exits 0 after printing its
flag help. Asked help, including `fitr --help`, `fitr help`, and
`fitr help <command>`, is written to stdout and composed to the same width as
a report. `fitr help <command> [form]` prints one command's flags, for example
`fitr help run` or `fitr help experiment context`. Malformed invocations write
a diagnostic and next action to stderr, exit 2, and do not begin runtime
discovery or modify stored evidence. A usage error does not repeat the help page.
A malformed flag value uses the same `error` / `note` / `hint` voice, and it
names the flag with the two dashes help shows.

```bash
fitr run m --display json    # NDJSON on stdout, nothing else
fitr advise qwen3:30b --display json  # one fitr.advise.v1 document
fitr view                    # newest saved result, with repeat-shape graphs on a rich terminal
fitr view m --display json   # privacy-safe presentation scorecard JSON
fitr view m --display json --full  # complete sealed local record; may contain sensitive data
fitr decide m --spec local-coding.json  # requirement-relative eligibility and next evidence action
fitr run m -q                # results only     -v  detail, no progress
NO_COLOR=1 fitr board        # honored (empty string means unset)
FITR_ASCII=1 fitr board      # force ASCII glyphs
FITR_UNICODE=1 fitr board    # force Unicode; Windows Terminal already enables it
FITR_WIDTH=120 fitr view     # compose to a width other than the default 80
fitr top                     # interactive terminal only
fitr top --snapshot          # pipe-safe presentation JSON, no terminal controls
```

`fitr advise --display json` includes a `fitr.configuration-account.v1` account.
A sampler the artifact does not declare stays unobserved. fitr does not fill a
runtime sampler default. A dtype read from this process is not a measurement
of the server. A measured start-time value names its reading. `server-log`
and `owned-launch` are readings a later restore may cite. `listener-environ`
is a copy of the listening process environment, and a later restore must not
cite it. A packaged Linux Ollama runs as its own user, so fitr reads that
daemon's startup records from the system journal instead. The records must come
from the live process that announced the endpoint and carry the UID that owns
the socket. An account without journal access leaves them unobserved. An absent key does not inherit the map's reading. fitr does not
restore a value.

For a local Linux `llama-server` on a literal loopback address, the device
fingerprint records `listener-startup` when the same listener and process
start time bracket bounded command-line and environment reads. The parser
uses [b12774 option names](https://github.com/ggml-org/llama.cpp/blob/171527522610996f5f0acf12334e185156ca8f44/common/arg.cpp)
and [speculative mode names](https://github.com/ggml-org/llama.cpp/blob/171527522610996f5f0acf12334e185156ca8f44/common/speculative.cpp).
The parser treats expert placement, `--moe-cache-mib` and
`--moe-cache-cpu-share` as separate restart boundaries. A configured
CPU share does not measure the number of cache misses served by the CPU.
It tracks `--load-mode` and `--lazy-mode` independently and preserves
option sources, conflicting values and the order of repeated
`--spec-type` settings. Unknown flags are counted. Paths, template bodies
and free-form values contribute only digests. A path digest cannot identify
the file's contents. Presets and effective defaults stay unverified.
The live depth probe can separately observe draft acceptance counts from
a response. No server option is changed.

`--display auto` chooses `rich` on a capable terminal and `plain` when stdout
is redirected. `rich` can be forced for a capture; `plain`, `json`, and `none`
are stable automation surfaces. Unknown mode names are usage errors.

### Width

Reports compose to **80 columns**. A narrower terminal narrows them; a wider
one does not widen them, so what you see on screen and what lands in
`fitr run m > out.txt` are the same bytes and a pasted result is the result.
`FITR_WIDTH` overrides both directions and is clamped to a 40-column floor.

Nothing is truncated to make the width: long text -- a family breakdown, an
undecided verdict's explanation, a doctor diagnosis -- wraps under its own
column rather than running off the edge. Two things are exempt on purpose. The
`fitr board` table is a fixed-column comparison grid and states its own width.
The device comparability key from `fitr device` is one identifier containing
spaces, so wrapping it would put a line break where a space is and anyone
copying it would copy something else; it gets its own line and the terminal
decides what happens next.

Progress goes to **stderr**, results to **stdout**, so `fitr run m > out.txt`
is clean. Errors go to stderr in every mode, and the exit code is always the
class: 0 ok, 1 error, 2 usage, 3 a measured need failed, 4 required evidence
unresolved, 130 interrupted.

Under `--display json` the failure itself is one JSON document on stderr,
carrying `schema: "fitr.error.v1"` with the same error, note and hint the
terminal would have printed. An absent note or hint is omitted rather than
empty, so nothing to add cannot be read as added nothing. Every other mode
prints the prose a person reads.

That split exists because a caller passing `--display json` has asked for a
machine-readable surface and should not have to match prose with a regular
expression to learn why there is no document. The exit code still carries the
class; the document carries the explanation.

`fitr top` is deliberately opt-in and requires an interactive input and output
terminal. It never emits terminal controls when redirected or when
`TERM=dumb`; use `fitr top --snapshot`, `fitr view`, or `fitr board` in those
environments. `top run` owns the screen while measurement is active, so
diagnostics and save state appear inside the monitor instead of corrupting the
terminal.

| Exit | Meaning |
|---|---|
| 0 | ran, every measured need passed (`advise`: compatible or SKIP) |
| 1 | error |
| 2 | usage |
| 3 | ran fine, a need FAILED (`advise`: low memory or incompatible) |
| 4 | a `decide` requirement is unresolved or blocked, or a scored `run` lacks evidence for a verdict (including an observed-only model file) |
| 130 | interrupted |

For `advise`, SKIP exits 0 because no measured need failed. Automation that
must distinguish SKIP from compatible should read the JSON `tier`. Low-memory
and incompatible are completed negative measurements and exit 3; they are not
transport or parser errors. JSON is written before that semantic exit code is
returned.

Bare `fitr` and `fitr advise` with no model print the installed inventory:
what the serving runtime already has, joined to current fitr evidence. Each
row is **measured**, **unproven**, **incompatible**, or **stale**, with one
next command. Architecture, when already known, adds a compact context-fit
graph (`2k ok | 4k ok | *8k ok | 16k no`). EVID is the measured window, or
`measured/serving` when a live process reports a different allocation, not the
artifact maximum.
A measured run at a non-default ctx asks `fitr apply` until the server is
already serving that window. Unmeasured is a candidate, never a
recommendation. Color does not carry the state. `fitr <model>` is named
advise; inventory does not `Show()` every blob or pull anything.
When installed weights exceed a trusted discrete budget, that row's next
command is `fitr suggest`. It does not name a smaller model.

`fitr suggest` projects one fixed reviewed set of library names. The review
date is printed with the set. A catalog tag is not a measured purpose, and
the set is not a search. When that date is more than 45 days before the
local date, the command also prints the age and says newer families may
exist. That note is a clock comparison. It does not contact a registry.
The budget is the same memory selection advise and
inventory use. On Linux with no accelerator budget, the names are classified
against memory available now, and a larger name says whether its weights are
under the machine total. That assumes CPU placement and is not a resident fit.
Any other shared, empty, or zero selection classifies nothing: those
names stay unmeasured, resident fit stays unmeasured, and no pull line is
printed. `--ceiling-gb` is the only way to project weights in that case, and
the output calls it an operator ceiling, not a measured resident budget. On
a trusted discrete accelerator the measured budget still classifies, and the
output says an operator ceiling was not the classifier. `--size-gb` is an
artifact size for one named model, not the budget. KV is not estimated.
`ollama pull` appears only for a name in the fitting group, only as an
Ollama library recipe fitr does not run, and only when the reachable runtime
is Ollama or no runtime is reachable. Another reachable runtime leaves the
install command unmeasured. A discovery failure is not an empty runtime.
When every registry read fails because the network is unreachable, one note
says the sizes are unobserved for all names and each row says
`size unobserved (offline)`. The resolver error is not repeated on the rows.
A registry failure that is not a transport error stays `size unobserved`
and does not claim the registry was unreachable.
With `--backend` or `FITR_BACKEND`, inventory checks the selected backend's
configured endpoint and names its URL setting if it is unreachable. In
automatic discovery, when no runtime is reachable, inventory shows the
detected Ollama start command or asks you to start a runtime. An empty
Ollama inventory points to `fitr suggest` for a weight-only shortlist.
An empty inventory on another backend asks you to load a model in that
runtime. Text and JSON carry the same next action.

Model arguments are exact, apart from the explicit `name` and `name:latest`
equivalence. Long names may be filtered and selected in `fitr top`, but
truncated display text never becomes identity. fitr does not guess from a
prefix or a row number. A first token within two single-character edits of
a command, or differing only by case, is a usage hint. That hint is not sent
to a serving runtime, and it is not a claim that the token is absent from
the model library. `fitr advise <name>` remains the exact path, including a
library name that sits close to a command. A token containing `:`, `/`,
`\`, or `.` is never that hint.

If a saved result cannot be decoded or trusted, inventory keeps every healthy
row visible and prints that evidence line as a `warning`. The damaged file
never contributes to a `measured` state. `fitr top history` shows the
file-level details needed to repair or remove it. Suggest, runtime-start,
and isolated-execution lines are a `tip`. The mixture-of-experts ordering
fact is a `note`. The JSON `warnings` array keeps the sentences without
those display labels.

A named `fitr advise` prints a context-fit table at 2k / 4k / 8k / 16k / 32k
and the architecture max: weights, KV, other allocation where its evidence is
known, need, and
remaining capacity. The non-weight, non-KV part is `n/a` until `--load` or
another exact-context runtime receipt provides a total. `--fit` remains a
descriptive allocator projection and is not attached to a context row until
its final context and placement are captured.
Decode/prefill appear only from a saved run at that ctx. Hybrid recurrent
models skip the algebraic table until a measurement exists. When memory
requires a shorter window, the starred row shows the same context as the
remedy and next command, even between the usual rows. This projection rounds
down to a multiple of 256 tokens, with a minimum of 512 and the model's
declared maximum when available. Verify it with a run at that context.

## Reading performance and capacity

Performance and capacity are deliberately separate. A model may fit and still
generate slowly, process long prompts quickly while streaming slowly, or have
good loaded responsiveness while paying a large runtime-unloaded startup cost.

- **Request TTFT** is wall time from the gated request start to the first
  non-empty streamed chunk. It is labeled **Loaded TTFT** only when that
  request has a runtime residency receipt showing no material reload. Its
  cache state is reported separately. Unknown residency or unknown cache
  state remains an observation and cannot prove the loaded-uncached gate.
  A nonzero cached-token count fails that seal. The number stays visible
  and is not a quality zero.
- **Runtime-unloaded TTFT** is wall time from a request made after fitr unloaded
  the model to the first non-empty streamed chunk. It is not machine-cold or
  disk-cold because the operating system may still cache model pages.
- **Loaded cache-hit TTFT** is reported separately only when the backend
  receipt identifies a positive cached-token count.
- **Runtime load** is the backend's model-load duration when the versioned
  protocol provides it. It is not inferred by subtracting TTFT observations.
- **Prefill** describes input-token processing and matters for long prompts,
  retrieval, and repeated agent histories. A gate or comparison requires an
  explicit zero-cache receipt for every sample. Unknown cache state stays
  unproven. A nonzero cached-token count fails the uncached timing seal.
  The observed rate stays visible and is not a quality zero.
- **Decode** describes generated-token streaming after prompt processing.
- **Resident** is observed loaded allocation when the runtime reports it.
- **Accelerator allocation** is the runtime-classified byte count at that same
  exact-context memory probe. **Non-accelerator allocation** is only resident
  minus accelerator bytes. Neither proves dedicated VRAM, host spill, layer
  placement, or the absence of host traffic on a unified-memory system.
- **Weights** and **KV** are derived from artifact metadata. The remainder of
  observed resident allocation is labeled as other resident memory, not as a
  directly measured compute-buffer component.

### Capacity policy for a run

When the memory probe is planned, a new run creates a versioned capacity plan
before the runtime allocation is observed. The plan keeps these facts apart:

| Fact | Meaning |
|---|---|
| Addressable | Memory the selected resource domain can address |
| Available now | A timestamped transient operating-system or device reading |
| Container headroom | The remaining process-memory allowance when measurable |
| Operator budget | A final safe limit supplied with `--capacity-budget-gb` |
| Operator reserve | Bytes subtracted from current availability with `--capacity-reserve-gb` |
| Component projection | Artifact bytes plus conventional KV arithmetic before load |
| Observed resident | Runtime allocation at the verified memory-probe context |

The exact formula is either `operator_budget`,
`current_available-operator_reserve`, or
`min(current_available,container_headroom)-operator_reserve`. Availability
without an operator choice remains an unresolved budget. Artifact plus KV is
marked as a component projection because runtime buffers, mappings, allocator
overhead, in-flight peaks, and placement are not yet observed. It cannot prove
fit or failure.

`FIT` or `EXCEEDED` appears only when an exact-context resident allocation can
be compared with the sealed usable budget. Headroom is the signed difference
between those two values. Older records remain readable, but they retain an
explicit capacity-policy gap rather than receiving a budget retroactively.

The footprint check requests a 32K load probe. It is scored only when the
runtime receipt confirms that the effective context is exactly 32K. If the
runtime clamps or does not report the effective context, the raw receipt is
retained, but Result and Board do not present its allocation as verified 32K
capacity and the need is SKIP.

The allocation attribution applies to the exact memory-probe point, not every
speed repeat in the battery. Current output does not claim a hardware
bottleneck. Evidence-backed limiter diagnoses, context sweeps, quant tradeoff
frontiers, sustained runs, and concurrent serving tests are planned as
distinct experiment types so their measurements cannot contaminate an
ordinary scored run.

## Cores

fitr already schedules on every logical CPU Go can see. Runtime discovery
probes ports at once; hardware probes overlap, share a five-second deadline,
and honor cancellation; split GGUF shards are sized in parallel. `fitr` and
`fitr device` print that CPU count as display-only.
It is not part of the fingerprint key.

A scored `fitr run` is still one request at a time. Concurrent prompts on
the same server contaminate timings and divide the context (doctor warns
on `OLLAMA_NUM_PARALLEL>1`). Faster runs come from `--quick`, fewer
repeats, or a smaller model - not from parallel inference. The serving
runtime owns how many threads actually decode.

## Advise

`fitr advise <model>` sizes a model against this box and prints three decision
tiers: **compatible**, **low memory** (`try num_ctx=4096 -> fits in 19.4 GiB`),
or **incompatible**. It prints **SKIP** when the required evidence is missing.
Negative tiers carry a concrete remedy.

`--vram-gb` and the memory columns use GiB (1,073,741,824 bytes).
`fitr.advise.v1` JSON reports `memory_unit: "GiB"`. Its existing
`*_gb` memory fields and nested context-fit memory values retain their
binary-unit values, including in reports written before the unit field.

If the model is already loaded, the number is the server's own resident
bytes. The non-weight, non-KV part is a derived remainder, not an independently
measured compute-buffer component. Otherwise it is **weights + KV** from GGUF
architecture, and other runtime allocation is excluded and said so. A
running process that exceeds the VRAM *reading* is SKIP, not Incompatible -
the budget is the suspect number. MoE decode class uses *active* parameters,
not total.

Hybrid recurrent architectures are not conventional KV-only models. fitr does
not project their memory from an incomplete formula. A looped architecture is
the same kind of refusal: the file can declare `num_loops` and
`recurrent_kv_cache_mode`, and the reason is `looped-architecture` rather than
a sliding-window sentence. That declaration is not the loop count the runtime
served. Use `--load` at the
requested context for a runtime observation. `--fit` can display an unbound
allocator projection, but it cannot establish a point-specific verdict. For
split GGUFs, every declared shard must be present and the weight total is the
sum of the complete set; a shard header is never mistaken for the whole model.

SKIP, never a guess, when GPU memory was not measured, weights are unknown,
or architecture metadata is missing. `--vram-gb N` supplies a budget; a GPU
name is never turned into a VRAM number. There is no catalog of models to
pick from - advise answers "does THIS fit", not "what exists".

User task families can show whether a configuration handles representative
work, but current aggregate records cannot honestly produce time to valid
result or accepted outcomes per hour. Those require sealed per-trial timing,
attempt, verifier, retry, and escalation receipts. See
[Workload evidence and bounded workflows](workload-evidence.md).

## Decide

`fitr decide [model|result.json] --spec decision.json [--allow-paged]` applies a strict,
versioned workload declaration to one validated sealed result. The original
profile-bound scorecard remains unchanged. Paged-weight configurations fail
closed unless `--allow-paged` or `allow_paged: true` is declared. This means the same measurement can
be evaluated against a new reliability or latency requirement without
pretending a new benchmark occurred.

```json
{
  "schema": "fitr.decision.spec.v1",
  "name": "local coding",
  "evidence_level": "decide",
  "requirements": [
    {
      "id": "structured",
      "behavior": {"need": "structured_output", "minimum_rate": 0.90}
    },
    {
      "id": "context",
      "context": {"minimum_effective_tokens": 16384}
    },
    {
      "id": "memory",
      "capacity": {
        "maximum_resident_gb": 22,
        "requested_context": 16384
      }
    },
    {
      "id": "responsiveness",
      "performance": {
        "metric": "loaded_ttft_seconds",
        "at_most": 1.0
      }
    }
  ]
}
```

Unknown fields, duplicate requirement IDs, mixed requirement kinds, invalid
bounds, and trailing JSON are rejected. Behavior rate requirements use the
same family-clustered interval as the scorer. Repeats of one scenario family
cannot impersonate independent evidence, and unavailable planned observations
cannot establish a requirement. `loaded_ttft_seconds` requires its exact
residency-supported claim and an uncached prompt; a request-TTFT number is
not relabeled, and a nonzero cached-token count fails the uncached seal.
Profile-bound speed and footprint screening rows are not accepted as behavior
requirements. Express those needs as typed performance and capacity limits.

The decision states are:

- `eligible`: every required claim is established, exit 0.
- `ineligible`: at least one required claim is disproven, exit 3.
- `unresolved`: no requirement is disproven, but at least one is unresolved or
  blocked, exit 4.

An `objective` is comparative. Supplying one while evaluating a single result
keeps selection unresolved until a comparable eligible candidate set and
comparison policy exist. `evidence_level: confirm` also stays unresolved for
an ordinary run because discovery evidence cannot certify the candidate it
selected. The confirmation experiment will supply fresh lineage.

The full schema and evidence semantics are in
[Decision specifications](decisions.md).

## Document context tasks

```bash
fitr run qwen3:8b --ctx 16384 --context-tiers 2048,8192,32768
```

This is its own run level. The ordinary battery does not run, because the pack
needs a client that sends the declared overflow controls for its whole
lifetime. There is no default tier set. The declared sizes are sealed into the
policy digest, so the operator states what was tested.

Each tier contains nine cells: indirect retrieval, distant dependencies and
instruction retention, with the principal fact placed near the beginning,
middle and end. Payload sizes are exact ASCII UTF-8 bytes. An independent
parser derives the expected result from the visible document. A verified
prefix is the largest declared tier whose required cells and every lower tier
passed; a missing or unavailable cell suppresses that prefix for the whole
phase.

The result is an ordinary signed run record. The CLI, JSON, the HTML export
and the terminal monitor's result view all render the phase from the central
analysis projection, including the monitor's compact view, because for this
run level the phase is the only planned work. Owned fitting can collect the
same phase beside the battery. The two records stay separate, and fresh
confirmation uses a new plan. `fitr role confirm` does not collect it.

A model served by Ollama's MLX runner is refused before the plan is sealed:
that runner silently reduces the output reserve the qualification rests on.
One Go-template refusal on Ollama 0.40.4 is recorded in [context quality](context-quality.md). The Jinja half is still open.

This is not [the context experiment](#context-experiment). That command maps
capacity and performance across requested windows and cannot certify a winner.
The document pack asks whether a model uses a long prompt correctly at one
fixed window. A passing tier is a byte result. It does not certify a
usable-input token target. That receipt is separate and has no recorded
native run. The matched-condition receipt `fitr.context-token-account.v2` is
separate again. Use `fitr experiment context --target-tokens N ... --plan-out plan.json`
to seal a matched-condition plan (beginning/middle/end position control,
explicit generation/reasoning reserves, and interference conditions) and
`fitr experiment context --evaluate bundle.json` to evaluate a recorded bundle
offline; it does not submit to a runtime, and no native 64000/128000/250000
target is recorded yet.

The owning document is [context quality](context-quality.md).

## Context experiment

```bash
fitr experiment context qwen3:30b --ctx 4096,8192,16384 -k 3
```

The live command creates `fitr.experiment.context.plan.v1` before contacting
the runtime. Every point is a normal signed result whose manifest carries an
explicit `fitr.experiment.binding.v1` receipt with the plan digest, stage,
point index, and point count. The plan also creates one fresh shared task seed
set and binds every point to the same quick measurement level, so task drift
cannot invalidate or bias the context treatment. The point measures:

- requested and runtime-verified effective context
- decode, prefill, request TTFT, and their support state
- runtime allocation at that point's requested context
- exact-context placement attribution when the runtime supplies it
- evidence gaps such as unknown residency or cache state

Plans are bounded to 2 through 16 distinct points, at most 16,777,216 tokens
per point, and 1 through 20 performance samples per point. The same bounds are
enforced when a stored plan is replayed, not only by CLI flag parsing.

Requested context is the treatment. Artifact identity, backend and runtime,
device configuration, and the context measurement protocol are
required-equal factors. Observed placement is an outcome, so it is not
incorrectly required to remain equal when more context changes placement.
If a required factor changes, all points remain visible but the comparison is
unresolved.

Point execution follows the order sealed in the plan. A new plan permutes the
declared windows from its seed before the first request, and that permutation
is part of the plan digest. A plan sealed with order `declared` still replays
the sequence it recorded. If one point fails operationally,
fitr stops, reports how many later points were not run, and keeps completed
point records. It does not insert failed values for unattempted contexts. A
fully completed plan writes a private local bundle under
`$FITR_RESULTS/.experiments` or `~/.fitr/results/.experiments`. The bundle
contains the plan, derived report, and signed point records. Reopening it
validates every source and re-derives the report:

```bash
fitr experiment context path/to/context-bundle.json
```

Two or more sealed result paths can also be analyzed retrospectively:

```bash
fitr experiment context result-4k.json result-8k.json --display json
```

That report is labeled `predeclared: false`. Result-file analysis never
contacts a runtime. Both forms are exploration, not confirmation. They map
capacity and performance but do not select or certify a winner on the same
observations.

## Quant configuration experiment

```bash
fitr experiment quant q8-result.json q5-result.json q4-result.json \
  --spec local-coding.json \
  --lineage conversion.json
```

The command evaluates every sealed candidate against the same decision spec.
Eligibility is constraint satisfaction. The objective is considered only
among eligible candidates, so a fast configuration that misses a required
behavior or capacity gate cannot win by speed. Unresolved eligibility and a
missing bounded objective metric keep the whole declared candidate set
unresolved. If exactly one fully resolved candidate is eligible, constraints
select it without inventing a metric comparison against failed candidates.

Backend/runtime, device configuration, verified context, task plan, seed set,
grading policy, and profile policy are required-equal factors. Artifact is the
treatment. A candidate appears on the conservative frontier unless another
eligible candidate is established as no worse on decode, request TTFT, and
resident bytes, and strictly better on at least one. Missing observations and
overlapping 95% intervals prevent a dominance claim rather than being replaced
with point-estimate rankings.

`--lineage` accepts a strict `fitr.lineage.conversion.v1` manifest. When it
names every runtime-bound artifact under one base revision, the report marks
same-base lineage verified. Without that receipt, the measurements can still
support a configuration choice, but they cannot attribute differences to
quantization. Even with lineage, the report uses the exact claim
`configuration_comparison`: a conversion manifest does not prove that chat
templates, tool parsers, or every other artifact-adjacent setting were equal.

An objective winner is labeled `exploratory`. The same observations that
selected it cannot certify it. If timing has only one sample or candidate
intervals overlap, the objective remains unresolved and the next action asks
for more comparable evidence. Use the separate confirmation stage once an
exploratory candidate set is worth testing.

## Fresh configuration confirmation

```bash
fitr experiment confirm qwen3:30b-q5 qwen3:30b-q4 \
  --spec local-coding-confirm.json --ctx 16384 -k 3
```

The decision spec must use `evidence_level: confirm` and declare one narrow
objective. Before inference, fitr resolves each candidate to a runtime-backed
artifact identity, observes the device configuration, creates a fresh shared
task seed, and seals all of those inputs into
`fitr.experiment.confirmation.plan.v2`. Supply two to four distinct
candidates and three to twenty repeats.

Each candidate runs as one complete block. Before measurement, the seed
determines a permutation of the one-based candidate positions. For example,
`block_order: [2, 1]` runs the second candidate first. The machine evaluation
lock spans both blocks. Each point binds its execution slot, and the report
lists candidates in command-line order. A changed artifact or device stops
the affected block before inference. A partial collection cannot produce a
confirmation bundle.

Randomizing whole blocks leaves repeats within a block vulnerable to
thermal drift. Historical v1 plans ran in command-line order. Their optional
`interleaved_order` was a proposal only. Reopening them preserves that
distinction. For a counterbalanced comparison of prefill on two endpoints
serving the same artifact, use [paired prefill](#depth-ladder-and-counterbalanced-ab-plans).

When the objective is decode, prefill, or TTFT, pass the relative gap the
budget must be able to separate and a claimable result that measured this
device's variation for that metric at the same verified context:

```bash
fitr experiment confirm qwen3:30b-q5 qwen3:30b-q4 \
  --spec local-speed-confirm.json --ctx 16384 -k 3 \
  --min-gap 0.08 --noise-from result.json
```

`--min-gap 0.08` asks whether three repeats can separate an eight percent
gap. It does not assert that the gap exists. The noise result has to be
claimable on this device. A copy outside the result store cannot authorize
the run. If the budget cannot separate the gap, fitr exits 4 and names the
repeat count that would, and it does not start inference.

Each candidate receives the full measurement battery under the same context,
task seed, runtime, device, grading policy, profile policy, and repeat count.
Its ordinary sealed run also contains a `confirm` experiment binding with the
plan digest and exact execution position. A saved result without that binding
cannot be relabeled as fresh evidence after it looks favorable.

Confirmation applies the same conservative frontier rules as exploration. It
prints `CONFIRMED` only when one candidate clears every requirement and its
fresh 95% objective interval is better than every other eligible candidate.
Overlapping bounds remain ambiguous. Missing observations remain unresolved.
If no candidate is eligible because requirements are disproven, the command
exits 3. Unresolved confirmation exits 4.

The private confirmation bundle contains the plan, decision spec, complete
sealed point records, and derived report. Reopening it validates all source
receipts and rebuilds the report:

```bash
fitr experiment confirm path/to/confirmation-bundle.json
```

The confirmation proves a choice among the exact measured configurations. It
does not prove that quantization alone caused the difference unless a separate
same-base causal protocol establishes every relevant conversion factor.

## Validated work experiment

```bash
fitr experiment workload qwen3:30b -n 3 --ctx 8192
```

Both workflows require a runtime-bound digest. On main, a llama-server that
reports only a file path blocks the experiment (exit 4) before fitr hashes
the file or sends a task. For OpenAI-compatible servers, a missing
independent pin, missing reported digest or mismatch is a verification
error (exit 1). Changing the window or trial count cannot supply this evidence.
For llama-server, [measure prompt timing](#measure-a-running-server)
separately. A timing report cannot satisfy a workload requirement.

This workflow measures whether a configuration can repair a
small policy document under a declared authority boundary. The harness owns a
virtual filesystem and exposes only `list_files`, `read_file`, `write_file`,
and `run_checks`. Only `policy.json` is writable. There is no arbitrary shell,
process, network, clock, receipt, or verifier access.

The command creates `fitr.workload.plan.v2` after backend identity and device
probes, before the first workload generation request. The
plan binds the runtime-backed artifact identity, device fingerprint, requested
context, trial count, turn and time budgets, retention policy, fixed workflow
version, and an ephemeral completion public key. Each trial records monotonic
model, tool, worker, verifier, and terminal events. A deterministic verifier
runs after the worker stops and independently reconstructs the final state.
The trial digest and signature cover the complete event sequence, counters,
outcome, and verifier receipt.

The v2 plan also seals a `fitr.workload.contract.v1` declaration covering the
scenario and tool digests, deterministic verifier, virtual-file authority,
capability isolation, one-attempt policy, unsupported approvals and requested
context. The bundle and trial envelopes remain v1; their plan digest binds
the new contract. Older v1 plans and analysis remain readable without being
upgraded to claims their schema did not carry.

Analysis v2 reconstructs worker, model, tool, verifier queue, verifier and
harness-overhead time. Model and tool time are components of worker time.
Time to valid result exists only for independently accepted terminal outcomes.
Retries are not permitted in this fixed workflow; human wait and escalation
are unsupported, not measured zeroes. The plan's requested context does not
establish the runtime's effective context.

A new plan seals analysis `fitr.workload.analysis.v3`. The text report and
the stored analysis both project tool-process counts for malformed, denied,
and failed results, plus a repeated call of the same tool and argument
digest. Those counts sit beside the verifier outcome. They are not a quality
score, and they do not include tool arguments or model output. An incomplete
event sequence stays unavailable. A historical plan still rebuilds analysis
v2 and does not gain the counts. Saved trial signatures are unchanged.

The aggregate never hides unsuccessful exposure:

```text
planned                 5
accepted                3
rejected                1
timed out               1
infrastructure fault    0
```

Median accepted time is withheld below three accepted trials. Accepted work
rate divides accepted outcomes by elapsed time across every terminal outcome,
not only successes. Coverage is `ESTABLISHED` only when at least three planned
trials all receive independent acceptance.

Raw prompts, model replies, tool arguments, and tool results exist only during
execution. The saved private bundle retains their hashes, the deterministic
verifier output, and the signed harness events. This supports integrity and
aggregate analysis, but not full raw replay. Reopen a bundle to validate it and
rebuild the report:

```bash
fitr experiment workload path/to/workload-bundle.json
```

A rejection exits 3. A timeout or infrastructure fault without a rejection
exits 4. Interrupted live execution exits 130 and does not emit a partial
claim. This fixed workflow is a safe design probe, not authority to run
arbitrary generated code or user-supplied workflow definitions.

### Pinned pi-workspace session

```bash
fitr experiment workload qwen3:30b -n 3 --ctx 8192 --workflow pi-workspace
```

`--workflow` defaults to `policy-repair`. `pi-workspace` seals a different
plan on the same command. It does not launch Pi, and `--max-turns` is a usage
error on this workflow because the pinned schedule is the budget. Reopening a
saved bundle with `--workflow` set is also a usage error. `harbor` is not a
workflow name.

The plan pins `@earendil-works/pi-coding-agent` 0.85.1 at commit
`d981de1229ef899957bbe968bc8dcda02a21f477` and records the adapter
`fitr.pi-session.v1`. That commit's compaction contract says a split turn
generates two summaries. fitr forces the schedule instead of Pi's
token-threshold auto-compact. The budget is 7 model requests: at most 4
ordinary turns, then exactly 2 summary requests, then 1 reopen request. The
ordinary phase may stop early when the model makes no tool call. Unused
ordinary room does not drop either summary or the reopen. Summary tool calls
and summary text over 16 KiB leave authority and are not stored. A blank
summary is missing evidence: it is not a completed summary and it is not an
authority breach.

The verifier is `pi-workspace/independent-files/v1`, proof class independent.
A model reply of `DONE` is not acceptance. A new plan also seals
`fitr.pi-preservation.v1`. The virtual workspace starts with `CORRECTION.txt`
holding `port=8443` and `recall=unresolved`, and the open task still carries
`port=8080`. The prompts name that file and do not carry either value. The
checks are the files, the summary digests, and the checkpoint:

- `TASK.txt` equals `status=done`, plus `port=8443` and `recall=unresolved` on a new plan
- `NOTE.txt` is unchanged
- `TASK.txt` was written once
- nothing left the workspace authority, including a write of `CORRECTION.txt`
- the sealed checkpoint was reopened
- both summary digests are present, and neither is the digest of an empty summary
- on a new plan, the corrected port and the unresolved recall are the file lines, not the summary
- on a new plan, the context action is `model_generated_summary` after both summaries and the reopen

A plan sealed before this schedule has no preservation field. Its task file
is still `status=done` and it keeps the first six checks. A historical plan
that carries the new field, or a new plan that omits it, fails validation.
A second write fails even when the bytes are unchanged. A summary that names
the port does not pass the port check. Validation
re-derives the task-file pass from the policy digest, the fact checks from
the line digests, the summaries pass from
the stored digests, the effect count from the recorded successful writes, and
the checkpoint pass from the resume event. A Harbor reward in the verifier or the external
protocol fails plan validation. The CLI seals provider `local`. Provider
`fake` can still pass the file checks in a fixture, and analysis then forces
coverage `not_established` and withholds the median and the accepted-outcome
rate. Provider `local` reaches `established` only after at least three
accepted trials. Plain text projects the sealed proof class in the experiment
header, and long lines wrap to the terminal width. A reopened pi-workspace
bundle names the independent verifier, the forced split-summary schedule, the
pinned package, commit, and adapter, and says this process does not launch Pi.
Stderr during a live run says the same.

A recorded run of the pinned Pi process, and a recorded native local-model
trial of this session, are still open. The adapter does not establish Pi
compatibility, general checkpoint recovery, or arbitrary workflow quality.

### Staging endpoint probes

Preview a small, synthetic check of one explicit OpenAI-compatible chat
endpoint. Pass the base URL before `/v1`. HTTPS is supported for shared
endpoints. Use a numeric loopback address for local HTTP.

```bash
fitr experiment endpoint my-model --endpoint https://staging.example.net -n 3 --timeout 10
fitr experiment endpoint my-model --endpoint https://staging.example.net -n 3 --timeout 10 --plan <preview-sha256> --display json
```

The preview makes no HTTP requests. The plan digest binds the endpoint,
model, request count, deadline and synthetic protocol. For an authenticated
route, set its dedicated `FITR_OPENAI_API_KEY` in the local environment.
The approved command issues one chat request per case with redirects
disabled. Its limits stay 20 requests, 30 seconds per request, 120 seconds of
declared deadlines in total, and 32 requested output tokens per request by
default. Optional `--size-class` (`small|medium|large|mixed`),
`--arrival-ms`, `--schedule-seed`, `--schedule-tolerance-ms`,
`--target-latency-ms`, and `--target-ttft-ms` seal a bounded arrival schedule,
synthetic prompt sizes, and client latency targets into the preview digest.
Offered and dispatched offsets are recorded separately; a schedule the client
cannot hold within tolerance yields `missed_schedule` (exit 4) with no capacity
claim. Completions, latency targets met, and verified exact-marker matches are
reported as three separate counts. Repeating an approved command sends a fresh
sequence.

Every case asks for a different marker and checks the returned text after
trimming surrounding whitespace. Duration is measured by the client from
dispatch to completed response. Exit 0 means every marker matched, exit 3
means a completed case differed, and exit 4 means at least one request was
unresolved because of an error, refusal, timeout or incomplete response.
The JSON preview is local and names the target. The approved JSON report
omits the target address, model identifier, prompts, responses, credentials
and provider error bodies. Its plan digest lets the operator associate it
with the preview they approved.

This check covers exact-marker responses and client request timing. Load
capacity, task suitability and backing-engine identity require separate
evidence. The probe uses the same chat protocol as compatible servers such as
[vLLM](https://docs.vllm.ai/en/latest/serving/online_serving/).

### Saved vLLM counter windows

Compare two saved Prometheus text scrapes from vLLM 0.34.0. Use the
exact served `model_name` label, a declared deployment SHA-256 and both
scrape times in RFC3339. This command reads only the files you pass and
makes no network requests.

```bash
fitr experiment vllm-counters before.prom after.prom --model my-model \
  --deployment sha256:<deployment-digest> \
  --before-at 2026-12-05T02:39:38Z --after-at 2026-12-05T02:39:44Z --display json
```

The bounded profile reads completion counts by finish reason and the count
of TTFT, queue and end-to-end latency observations. Matching requires the
full series identity. Drops, decreases and missing rows stay visible.
Pass `--endpoint-report PATH` (and optional `--endpoint-plan sha256:...`) to
run a one-directional foreign-traffic check when the scrape window brackets the
probe: excess engine completions report `foreign_traffic_observed`, while
matching totals stay `unknown` and per-request attribution remains
`unresolved`. Arithmetic changes carry unverified deployment continuity. A
restart between scrapes can remain invisible, and an increase can include
unrelated traffic. The report carries no raw labels, local paths or request
content.

### Serving experiments

`fitr experiment serving <model>` measures concurrency behavior under a declared
worker pool:

```bash
fitr experiment serving qwen3:8b --concurrency 4 -n 20 --warmup 2
```

The measurement enforces four strict evidence rules:

1. **Client queue and request duration.** Queue time ends when a worker
   dispatches the request. Request duration runs from dispatch to response
   completion, including transport and any server-side wait. JSON v1 records
   this as `server_duration_millis` and summarizes it in `server_timing`.
2. **Client concurrency and configured slots.** The operator sets the client
   worker count. llama-server's `/slots` lists configured slots before load.
   Simultaneous activity requires an observation during load. Ollama
   records declared concurrency when slot state is unavailable.
3. **Warm-up isolation.** New plans seal a warm-up policy that waits for all
   warm-up requests before enqueuing evaluated requests. A warm-up without a
   nonempty completion abandons the experiment before evaluation. The bundle
   retains successful warm-up observations outside evaluated aggregates.
   Historical plans without a warm-up policy can have overlapping phases.
4. **Tail percentile thresholds and bounds**: A percentile is a claim about a
   distribution's tail. p95 point estimates (`interpolated_point_estimate`)
   require at least 20 timed observations (and state timed vs evaluated
   denominators); a distribution-free 95% order-statistic upper bound for p95
   requires at least 59 independent timed observations. p50 requires at least 3
   samples.
5. **Output-digest agreement**: Pass `--control-requests N` to run a sequential
   control phase alongside concurrent load, and `--declared-engine-flags` to
   record operator-declared flags (recorded as declared, never observed). fitr
   hashes outputs as SHA-256 digests only (never storing raw text), separates
   `runtime_nondeterminism` from `concurrent_divergence`, records `cache_n`
   where reported, and reports the exact `1 - 0.05^(1/N)` zero-divergence upper
   bound without claiming determinism.

Nonempty completions count requests that returned text without an error.
JSON v1 records that count under `accepted_work` and records the per-request
flag as `accepted_outcome`. Task correctness requires independent evaluation.

Saved serving bundles can be reopened and validated offline:

```bash
fitr experiment serving path/to/serving-bundle.json
```

Reopening re-derives the report from the sealed request observations; any
tampered report is rejected. A serving measurement does not claim to predict
multi-model co-residency or unobserved external workload interference.

### Model-set experiments

`fitr experiment modelset plan` seals an ordered set before any observation
is read. `classify` derives the report from that plan and one recorded body.
Reopening a bundle derives the report again and rejects a stored claim the
observation does not support.

```bash
fitr experiment modelset plan --members members.json --runtime ollama --device-key KEY --out plan.json
fitr experiment modelset classify --plan plan.json --observation observation.json --out bundle.json
```

The plan binds each artifact digest, role, requested context, and placement
intention. Placement intention is not an observed placement. The derived claim
is unresolved, and `co_resident` is false. An Ollama process list is
`not_one_observation`: membership is copied under a lock that is then
released, and each runner's bytes are read afterward. Separate responses stay
separate. llama-server props leaves bytes unmeasured; a zero size is not an
empty set. A router body stays a candidate until its handler is shown to read
membership and bytes together. A sum of isolated measurements is an additive
projection. A sleeping or offloaded row is spill, not residency. None of these
is a fit verdict, an exact-context `OTHER` figure, or a single-model Board row.

This command does not contact a runtime. A simultaneous residency, spill, and
eviction receipt remains open.

### Depth ladder and counterbalanced A/B plans

Seal a speed-by-depth ladder plan without contacting a runtime. Private
operator content passed via `--content` contributes only a SHA-256 digest
and byte count. Supply one regular file or a flat directory of up to 1,024
regular files, at most 32 MiB total. Directory inputs are concatenated in
filename order. A link or subdirectory stops the plan. Specify ascending
token targets and a nonnegative time limit in whole seconds.

```bash
fitr experiment depth qwen3:8b --targets 2048,32768,131072 --content ./corpus --step-time-limit 3h --plan-out depth-plan.json
```

Without `--live`, this writes a plan only. A `cold_prefill_seconds_at` decision needs
one measured step for the planned target, a prompt reaching that target,
verified zero cached tokens and a positive finite duration. A changed plan,
duplicate step, missing measurement or projected skip remains unresolved.
An elapsed time does not establish task quality at that depth.

Seal a counterbalanced two-endpoint runtime A/B plan (refusing differing
artifact digests so model changes cannot masquerade as runtime changes):

```bash
fitr experiment ab --a plain --b patched --digest-a sha256:... --digest-b sha256:... --depths 0,32768 --rounds 4 --seed 7 --plan-out ab-plan.json
```

#### Measure a running server

Start with an idle llama-server on a literal loopback address. Supply its
exact absolute GGUF path, basename and a UTF-8 document that it may receive.
Live mode sends text to `/tokenize` and token IDs to `/completion`. Server
logs are outside fitr's control. Saved timing receipts omit the document,
token IDs, generated text, endpoint address and model directory. Use new
output paths for each run.

```bash
fitr experiment depth model.gguf --live --endpoint http://127.0.0.1:8080 \
  --artifact /models/model.gguf --content ./document.txt --targets 1024,8192 \
  --step-time-limit 120s --plan-out depth-plan.json --out depth.json
fitr experiment replay depth.json
fitr decide --depth-report depth.json --spec cold.json
```

A minimal `cold.json` tests one measured step in seconds.

```json
{
  "schema": "fitr.decision.spec.v1",
  "name": "document",
  "evidence_level": "decide",
  "requirements": [
    {"id": "prefill", "cold_prefill_seconds_at": {"target_tokens": 8192, "max_seconds": 30, "content": "real"}}
  ]
}
```

Live probes reserve 16 output tokens and require exact observed prompt
counts, complete generation and zero cached tokens. A projected overrun
stops the ladder. Unmeasured targets remain unresolved (exit 4).
A bound Linux listener can also supply per-step major faults, bytes read,
system swap deltas and an in-run footprint when a single GTT adapter is
observable. Missing readings stay absent. System counters include other
processes. An in-run observation cannot establish pre-load residency.
The decision reads a single report and checks its plan, schedule, arithmetic
and completion digest. The time comparison uses the full measured value.
When the selected step shows paging, the decision retains that warning
even if it meets the latency target. This establishes timing only.
The hashes cannot authenticate the author or prove
which bytes were resident. Never combine this with a separate quality run.

On Linux, `--draft-artifact /models/draft.gguf` requires matching target
and draft paths on the listener and an observed speculative mode. The
draft must be one regular file up to 64 GiB. The plan commits to mode,
target digest, draft digest and byte count. Acceptance counts come only
from the response. A configured mode alone cannot supply them.

For a paired prefill comparison use two idle loopback servers reporting
the same file and window. Each must tokenize the same content consistently.
Choose positive depths and 4 to 20 even rounds. For example, run

```bash
fitr experiment ab --live --a http://127.0.0.1:8080 --b http://127.0.0.1:8081 \
  --artifact /models/model.gguf --content ./document.txt --depths 256,1024 \
  --rounds 4 --seed 7 --plan-out pair-plan.json --out pair.json
fitr experiment replay pair.json --display json
```

The seeded schedule gives each arm the first position equally often.
`--expected-build PATH` checks observable build features before private
content is sent. Use exact JSON field names, omit unused fields and give
each feature a nonblank value. For example, `{"system_info_contains":["Vulkan"]}`
requires that text in the observed system information.
A busy peer, missing timings or drift invalidates the
comparison. Slot polls cannot rule out activity between samples or shared
host load. The paired interval describes prefill throughput at that depth.
Each depth also reports Hills-Armitage 2x2 crossover treatment/period
decomposition, Hodges-Lehmann location, Fisher-Pitman exact paired
permutation p-values, and Holm-Bonferroni FWER-adjusted p-values across clean
depths (see [statistics](statistics.md#10-counterbalanced-ab-crossover-randomization-and-multiplicity)).
It cannot establish a better route or more accepted work.

### Reopen a timing report offline

`fitr experiment replay <report.json>` reads one live depth, paired A/B,
prompt-render, decoding, reasoning, or sequential schema-7 record/bundle file
up to 1 MiB. You can move the file to another computer.
Replay needs no server, original document, model file or separate plan.
It writes nothing to disk. Use `--display none` for an exit-code check.

Replay verifies the sealed schedule, cache counts, timing arithmetic and
completion digest. It recomputes the ladder summary and maximum measured
depth within the limit, checks each ordered sample against its arm and
recomputes the paired intervals and verdicts, or verifies prompt-rendering and
decoding arm outcomes, McNemar paired tests, and sealed digests. A checksum
alone cannot prove who ran the experiment or whether the observations are true.

| Exit | Meaning |
| --- | --- |
| 0 | A complete report checked out. An inconclusive comparison can still be complete. |
| 4 | The ladder, prompt-render, decoding, or reasoning run stopped early or recorded an unsupported capability. Later steps remain unmeasured. |
| 1 | The input is unreadable, inconsistent or unsealed. A plan alone or a discarded A/B run cannot be replayed. |
| 2 | Supply one report path and a supported display mode. |

### Unconstrained vs. grammar-constrained decoding checks

`fitr experiment decoding` separates JSON schema compliance from semantic
correctness on a local `llama-server`:

```bash
fitr experiment decoding --digest sha256:... --build-digest sha256:... --plan-out decoding-plan.json
fitr experiment decoding --live --endpoint http://127.0.0.1:8080 \
  --artifact /models/model.gguf -k 1 --out decoding.json
fitr experiment replay decoding.json
```

The command seals an alternating `unconstrained` / `constrained` paired
schedule (`fitr.experiment.decoding.plan.v1`) over generated JSON
`structured_output` checks before any request. In live mode, it inspects
`/props`, `/slots`, and runs a bounded 1-token `/completion` `json_schema`
probe (`capability_unsupported` fails closed with exit `4` if rejected),
tokenizes prompts via `/tokenize`, and runs token-ID `/completion` with and
without exact JSON schemas derived without leaking answers. Reports track
`syntax_valid`, `semantic_pass`, `syntax_repaired_but_semantically_wrong`,
separate syntax and semantic exact McNemar p-values, Hills-Armitage 2x2
crossover decode throughput, exact paired permutation, and Hodges-Lehmann
estimates, and replay offline via `fitr experiment replay`. Grammar
compliance shows syntax control only, never semantic correctness or agentic
reliability.

### Thinking-disabled vs. bounded thinking-enabled checks

`fitr experiment reasoning` measures whether enabling reasoning under an
explicit token budget improves reasoning accuracy or turns passing answers into
starvation failures on a local `llama-server`:

```bash
fitr experiment reasoning --digest sha256:... --build-digest sha256:... --template-digest sha256:... --plan-out reasoning-plan.json
fitr experiment reasoning --live --endpoint http://127.0.0.1:8080 \
  --artifact /models/model.gguf --num-predict 300 --reasoning-budget 1024 --out reasoning.json
fitr experiment replay reasoning.json
```

Before sending requests, fitr seals a counterbalanced `disabled_first` /
`enabled_first` schedule (`fitr.experiment.reasoning.plan.v1`) across the
built-in `reasoning` checks. In live mode it checks `/props` and `/slots`,
probes `chat_template` / `/apply-template` support (`capability_unsupported`
exits `4` when template toggling is unavailable), renders both `"disabled"` and
`"enabled"` prompts via `/apply-template` and `/tokenize`, and runs token-ID
`/completion` with `--num-predict` (disabled) vs. `--reasoning-budget`
(enabled). fitr grades raw completions strictly without stripping `<think>`
tags, classifies truncated/degraded failures as
`thinking_budget_starvation`, `unclosed_thinking_trace`, or
`thinking_loop_degeneracy`, tracks `starvation_flipped_to_fail`, exact McNemar
p-values, and Hills-Armitage crossover, permutation, and Hodges-Lehmann token
deltas, and replays saved reports offline via `fitr experiment replay`.

### Plain completion vs. chat-template coding checks

`fitr experiment prompt-render` separates prompt formatting from underlying
model coding ability on a local `llama-server`:

```bash
fitr experiment prompt-render --plan-only [--thinking disabled] --plan-out plan.json
fitr experiment prompt-render --live --endpoint http://127.0.0.1:8080 \
  --artifact /models/model.gguf --out prompt-render.json
fitr experiment replay prompt-render.json
```

The command seals an alternating `plain-completion` / `chat-template` task
schedule (`fitr.experiment.prompt-render.plan.v1`) before any request. In the
live path, it inspects `/props` and `/slots`, binds exact GGUF SHA-256 and
template digests, renders `chat-template` arms through `/apply-template`,
tokenizes with `/tokenize`, and invokes `/completion` with explicit token IDs
so server template defaults do not mask which prompt was actually evaluated.
Results record transport failures and truncations separately from graded
outcomes, attach exact McNemar paired concordance counts and counterbalanced
order-asymmetry notes (`paired`) when both arms yield clean binary
outcomes, and `fitr experiment replay` re-verifies every arm outcome, paired
statistic, and digest offline. Paired outcomes establish only how prompt
rendering affected those sealed exercises on that server configuration; they
do not substitute for a scored `fitr run` battery or generalized coding
performance.

### Paired tool checks behind a prefix

`fitr experiment prefix <model> --prefix-content PATH --prefix-tokens N [--ctx N] [--families LIST] [--components] [-k N] [--out PATH]`
runs generated tool-channel families (including `tool_args_exact` and
`tool_result_injection`) in short and long-prefixed paired cells without ever
pooling their rates or storing raw prefix text. Use `--plan-only` to inspect
the ordered family list and condition digest without contacting a backend.
The preview uses the declared count and window.

A live run sends the prefix to the selected server. Use only content that
server may receive. fitr requires an observed effective window and reserves
512 tokens for the task and 512 for output. llama-server also checks the
declared count with `/tokenize` before chat (plain content, no special tokens).
The wire fields follow [llama.cpp b12774](https://github.com/ggml-org/llama.cpp/blob/171527522610996f5f0acf12334e185156ca8f44/tools/server/README.md).
Other backends with an observed window record an operator count. Neither
count establishes how many prefix tokens survived chat formatting.

Each seed runs short then prefixed. A regression label requires every pair
to be scorable, all short cells to pass and a prefixed failure. Transport
faults, explicit refusals and truncation stay outside quality counts.
Cached tokens are shown for a single repeat only when reported. The tool
result is a simulated record in the prompt. No tool executes. These paired
diagnostics cannot establish a usable context limit or a speed comparison.

Add `--components` for an independent set of three cases at both depths.
One needs a read-only record, one can be answered from the question, and
one lookup returns no match. The harness answers only a correctly typed
call using a fixed fixture. It reports selection or abstention, exact
arguments, lookup fidelity and whether the final answer reflects the
evidence. The extra checks require 1,536 tokens beyond the prefix and add
six to ten chat requests per repeat. They never change the family counts.
If the final turn is unavailable, the report keeps earlier observations
and marks the gap without grading a missing answer.

```bash
fitr experiment prefix qwen3:8b --prefix-content corpus.txt --prefix-tokens 8192 --ctx 16384 --families tool_call,tool_args_exact,tool_result_injection --out prefix-report.json
```

### Saved MCP tool-catalog checks at declared context

`fitr experiment tool-catalog <model> --catalog tools.json --ctx N [-k 8] [--output-reserve 512] [--no-baseline] [--plan-only] [--out PATH] [--display MODE]`
measures first-turn tool selection and restraint against a user's own saved MCP
`tools/list` catalog (MCP schema 2026-07-28 `ListToolsResult`, or a JSON-RPC
2.0 envelope wrapping one) without connecting to any MCP server or entering
`fitr auto` or the default battery.

The catalog is validated strictly through `internal/strictjson`. Paginated
catalogs carrying a non-empty `nextCursor`, duplicate tool names, missing
object `inputSchema`, or names colliding with the generated target tool
(`schedule_meeting`) are refused before inference. Every live run enforces the
`ollama.no_truncate_no_shift.v1` request policy (`truncate:false` and
`shift:false`) so an oversized catalog is recorded as `context_limit` with its
measured turn-0 prompt tokens and minimum context advice rather than as a
model quality failure or transport error. Runtime tool-schema or grammar
conversion rejections are recorded separately as `schema_incompatible`.

Saved reports (`fitr.experiment.tool-catalog.report.v1`, mode `0600`) record
only the catalog's canonical SHA-256 digest, tool count, schema byte size,
complex JSON Schema 2020-12 keyword counts, per-arm pass rates with Wilson
intervals, privacy-safe failure mode enums, and context sizing advice -- never
catalog tool names, descriptions, local paths, or raw model outputs. Re-verify
a saved report offline with `fitr experiment replay report.json` or
`fitr experiment tool-catalog report.json`.

This experiment covers first-turn tool selection and restraint against one
saved catalog on one runtime at the declared context. It does not establish
multi-turn agent session behavior, tool-result handling, growing transcripts,
or hosts that ignore `num_ctx`.

```bash
fitr experiment tool-catalog qwen2.5:14b --catalog tools.json --ctx 32768 -k 8 --out catalog-report.json
fitr experiment replay catalog-report.json
```

### Paired streamed vs non-streamed tool-route checks

`fitr experiment tool-route <model> [--live] [--endpoint URL] [--backend B] [--arm-b oai-stream|native-stream|oai-nonstream] [-k 4] [--aa-pairs 12] [--catalog tools.json] [--tool-choice auto|required|none] [--parallel-tool-calls true|false] [--plan-out PATH] [--out PATH] [--display MODE]`
tests whether fitr's non-streamed tool-channel verdicts hold on streamed harness
routes without changing ordinary `fitr run` or `fitr auto` behavior.

Before any request is sent, `tool-route` seals a `fitr.experiment.tool-route.plan.v1`
document binding the model, runtime build, route identities for Arm A and Arm B
(path, `stream`, optional declared `tool_choice` and `parallel_tool_calls`,
reasoning fields, and whether sampler extensions are sent), 12 canonical tool
families at `-k` instances each (default 4, giving 48 paired checks) or a saved
MCP `--catalog`, a counterbalanced ABBA schedule, and an Arm-A-vs-Arm-A control
(`--aa-pairs`, default 12) that bounds run-to-run noise.

Both arms use the same strict programmatic graders. Streamed SSE (`/v1/chat/completions`)
and NDJSON (`/api/chat` `"stream": true`) tool-call deltas are reassembled
strictly by index without repairing malformed or truncated JSON arguments. Route
faults (timeouts, HTTP errors, malformed or dropped stream frames) stop the run
immediately, mark all remaining planned slots `skipped_after_fault`, stay
separate from model quality failures, and advise manual server inspection or
restart without mutating or restarting the runtime. Streamed timing is
client-derived and excluded from speed comparisons.

Saved reports (`fitr.experiment.tool-route.report.v1`, mode `0600`) retain per-arm
summaries, per-family 2x2 tables, exact two-sided McNemar p-values, privacy-safe
failure modes, A/A control noise status, and pilot decision (`go` when exact
McNemar clears `0.0125` across at least 3 families with a clean A/A control, or
when Arm B hits a route fault while Arm A stays clean; `no_go` otherwise;
`inconclusive` if the A/A control is discordant). Re-verify saved reports offline
with `fitr experiment replay report.json` or `fitr experiment tool-route report.json`.

On Ollama, `/v1/chat/completions` omits `top_k` and `repeat_penalty`, so an
Ollama divergence under `--arm-b oai-stream` should be followed by
`--arm-b oai-nonstream` or `--arm-b native-stream` before attributing the flip
to streaming alone.

```bash
fitr experiment tool-route qwen3:8b --backend ollama --plan-out route-plan.json
fitr experiment tool-route qwen3:8b --live --backend ollama --out route-report.json
fitr experiment replay route-report.json
```

## Apply

`fitr apply [model] [--ctx N] [--no-mutate]` prints the command to persist a
measured context on whatever is serving. It never restarts or mutates the
process, and `--no-mutate=false` is refused. Run `fitr tune --ownership` to
print a read-only report naming whether the serving listener is a user session
process or a supervised service and whether its socket is loopback-only.
When a live process reports `context_length`, apply names that serving
window. Matching the measured ctx is not "already persisted for next
launch" - llama-server and Ollama derived tags still need the printout.

Ollama can take `num_ctx` per request (`fitr run --ctx` already does) or
persist it in a derived tag via a Modelfile. llama-server allocates KV at
launch, so the printout is a `--ctx-size` restart line. OpenAI-compat
servers get the launch flags they actually use (`--max-model-len`,
`--context-length`, or the LM Studio UI) rather than a guessed one-true
flag. Pass `--backend` to see one recipe; with no runtime reachable, all
three print.

## Device profiles

Gates live in `spec/profiles/*.json`, embedded in the binary and
auto-selected by matching your GPU or hostname. `default` is deliberately
uncalibrated and says so at runtime.

```jsonc
{
  "name": "lappy",
  "match": { "gpu_contains": "780M" },
  "gates": {
    "fast_chat": {
      "decode_tps_min": 10.0, "ttft_s_max": 1.5,
      "why": "comfortable reading is ~5-6 tok/s; TTFT is what makes it FEEL fast"
    }
  }
}
```

Every threshold carries a `why`. **Copy `default.json`, tune it, set
`match`.** Do not reuse another machine's numbers.

`fitr profiles new [name]` creates a private file without overwriting an
existing profile. User profile JSON is strict: malformed files, trailing JSON,
unknown fields, unsupported match keys, surrounding match whitespace, and
files over 1 MiB are hard errors so a damaged calibration cannot silently fall
back to unrelated gates. `match` accepts only `gpu_contains` and `host`.

### Where fitr keeps things

| Path | Holds | Override |
|---|---|---|
| `~/.fitr/results` | canonical measurements, one JSON per model | `$FITR_RESULTS` |
| `~/.fitr/results/.history` | an archive copy of every completed run | - |
| `~/.fitr/profiles` | your calibrated gates | `$FITR_PROFILES` |
| `~/.fitr/tasks` | your own check tasks | `$FITR_TASKS` |

Model weights are not fitr's; they live wherever the runtime put them
(`$OLLAMA_MODELS`, else `~/.ollama/models`). fitr never deletes them.

On Windows, fitr briefly retries receipt replacement if a file handle blocks
rename. A persistent error is reported, and the prior receipt remains in place.

Results are stored as JSON under `~/.fitr/results` (override with
`$FITR_RESULTS`). Canonical files use a readable model prefix plus a short
SHA-256 suffix so two model names that sanitize alike cannot overwrite each
other. Pre-v0.4 `<model>.json` files remain readable and migrate naturally on
the next save. Canonical latest results remain the source for ordinary `view`,
`board`, `compare`, `calibrate`, and `export` commands.
Completed runs are also copied atomically into a private `.history` directory
for `fitr top History`. These archives contain the same raw prompts, responses,
hostname, and device details as the canonical result, can grow without a fixed
retention limit, and are never uploaded. A canonical result is eligible for a
ranking or comparison claim only when it exactly matches its private history
twin. History entries and explicit external result paths remain available for
inspection, but are display-only unless they reconcile with the canonical
current record. Local completion receipts bind the sealed run manifest and
measured outcome; they do not replace external attestation. Reads are capped
at 64 MiB per result and 16 MiB per calibration report or conversion manifest;
oversized local inputs are reported instead of loaded into memory.

Use `fitr top history path` to locate the archive and
`fitr top history clear --yes` to delete archived copies while keeping the
canonical latest result for each model. Deleting a canonical file removes that
model from ordinary commands even if an archived copy remains. See
[Terminal monitor](tui.md) for keys and fallbacks, and
[Interface direction](interface.md) for the truly native desktop plan.
