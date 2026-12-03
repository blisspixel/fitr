<h1><img src="docs/assets/fitr-lockup.svg" alt="fitr" width="208" height="80"></h1>

[![CI](https://github.com/blisspixel/fitr/actions/workflows/ci.yml/badge.svg)](https://github.com/blisspixel/fitr/actions/workflows/ci.yml)
[![Native acceptance](https://github.com/blisspixel/fitr/actions/workflows/native-acceptance.yml/badge.svg)](https://github.com/blisspixel/fitr/actions/workflows/native-acceptance.yml)

**Your tailor for local AI.**

Start with a model. Find the configuration that fits your machine, your work,
and your priorities. fitr measures the fit, tests the output, and keeps the
evidence behind each choice.

```bash
# macOS and Linux
curl -fsSL https://raw.githubusercontent.com/blisspixel/fitr/main/install.sh | sh
```

```powershell
# Windows PowerShell
irm https://raw.githubusercontent.com/blisspixel/fitr/main/install.ps1 | iex
```

Model names and public leaderboards do not answer the local questions. Will
this artifact fit at the context you need? Is the runtime really using the
accelerator? Are tool calls reaching the tool channel? Is the faster quant
still correct? Does a candidate complete a bounded workflow when another
system independently verifies the result?

fitr measures those questions against the model bytes, runtime, context,
placement, and device that produced the evidence. Missing evidence stays
missing. An unmeasured model stays a candidate, not a recommendation.

Each role has its own requirements and preferences. A coding agent, daily
driver and classifier need different fittings. Quality requirements come
first; speed and resource preferences help choose among models that meet them.
[0.11.15](https://github.com/blisspixel/fitr/releases/tag/v0.11.15) updates
the terminal library, Go system packages,
test-only MCP SDK and CI tooling. MCP role tools have readable titles and
explain that `role` is a name returned by `fitr_roles_list`. The
[work waves](ROADMAP.md#work-waves-reviewed-december-2-2026) group the remaining
work by evidence dependencies. A Windows Defender detection on the published
0.11.13 executable remains [under investigation](docs/release-acceptance.md#windows-antivirus-investigation-december-2-2026);
an independent build reproduced its exact bytes, which does not establish
antivirus clearance.

See [personal fitting](docs/personal-fitting.md) for `fitr tailor`, usable
context, compaction, and harness scorecards. 0.11.13 shows recovered
tool results beside an accepted workload outcome. New plans seal
`fitr.workload.analysis.v3`. A failed, malformed, or denied tool status
is distinct from verifier rejection, and a process count stays an
observation. Historical plans keep analysis v2. A GGUF that declares a
loop count, a recurrent KV cache mode, or a scalar loop layer count is
looped: the KV projection is withheld with reason `looped-architecture`,
a missing key is not filled in, and the file count is not the serving
configuration. A serving loop count or cache mode is sealed only when
one was observed. llama.cpp b12359 does not report a loop count.
The 0.11.13 native run used b12359. The
[0.11.15 acceptance receipt](docs/release-acceptance.md#01115-release-receipt)
records b12774 on Linux, macOS, and Windows. An ordered model-set plan
still refuses co-residency, and that
report stays unresolved.
`fitr suggest` names the library
tags checked on 2026-11-12: qwen3.5 at 2b, 9b and 27b, qwen3:8b,
gemma4:e4b, gemma4:26b, gpt-oss:20b and qwen3-coder:30b. A review date
more than 45 days old prints that age and does not search. Weight fit
stays the registry manifest against the same budget. The module and CI
toolchain are Go 1.27.4 after GO-2026-6859 in net/http. The release
workflow now uses 1.27.4. Rows 7 and 8, the simultaneous
observation, spill and eviction proof, and exact-context OTHER stay open.
The Jinja half of the oversized-prompt check, the Pi process, and the
native local-model check remain open.

In 0.11.15, `fitr discover requalify` prints the derived
report from an operator-supplied identity document. It names the
claims that still apply, the claims that need fresh confirmation,
and that next action. It does not read the host, does not submit
work, and is not a quality result. Source-claim extraction, an owned
download, and binding a listening daemon remain open. See
[discovery](docs/discovery.md). `fitr tune` and the advise configuration
account name how each present start-time setting was read. A daemon log
and a child fitr launched are not a copy of the listening process
environment. fitr does not restore a value and does not restart the server.

<img src="docs/assets/top.svg?v=0.11.3" alt="fitr top wide board with comparable configurations and selected evidence" width="1000">

The wide Board keeps the comparable configurations, selected evidence, exact
measurements, unresolved requirements, and one next action on one screen. The
same facts remain available as compact terminal output, JSON, and HTML.

## Install

Ordinary measurements need a running supported backend with at least one model.
Auto mode can own an installed Windows Ollama runtime. See
[backend requirements and identity limits](docs/backends.md).

macOS and Linux:

```bash
curl -fsSL https://raw.githubusercontent.com/blisspixel/fitr/main/install.sh | sh
```

Windows PowerShell:

```powershell
irm https://raw.githubusercontent.com/blisspixel/fitr/main/install.ps1 | iex
```

fitr is one static binary. It needs no Python environment and sends no
telemetry. Installers and `fitr update` verify the selected release asset
against its published SHA-256 checksum. Pinning a version, relocating the
binary, updating, and building from source are covered in the
[install guide](docs/usage.md#install).

## Start with the local decision loop

```bash
fitr                                # inventory, evidence state, one next action
fitr qwen3:30b                      # fit advice for one model
fitr run qwen3:30b --ctx 16384 --capacity-budget-gb 22
                                      # behavior, performance, and safe-budget fit
fitr apply qwen3:30b                # print, but do not execute, persistence steps
fitr board                          # compare compatible measured evidence
fitr decide qwen3:30b --spec local-coding.json
```

Every inventory row ends with one useful next command. A decision spec then
applies your workload requirements to sealed evidence without changing the
original measurement. Requirements may cover behavior, capability support,
effective context, a specific latency state, and exact-context resident
memory. The answer is eligible, ineligible, or unresolved, with exit code 4
reserved for required evidence that has not yet been established.

Linux AMD APUs use positively identified, adapter-bound GTT mapping capacity
when available. A BIOS VRAM carve-out is not the shared model budget. Automatic
fit from shared capacity stays unproven until an explicit budget or exact-context
runtime allocation supports the point. See [memory sources](docs/usage.md#hardware-coverage).

Read [usage](docs/usage.md) for all commands and flags, or
[decision specifications](docs/decisions.md) for the strict schema and
requirement semantics.

<img src="docs/assets/inventory.svg?v=0.11.15" alt="fitr inventory fixture with local evidence, memory limits and a remote model excluded from local measurement" width="820">

## Start with something you heard about

A post, video, podcast, model card, or selected email excerpt can become an
idea to investigate for coding, a daily driver, classification, or another
role. Capture the claim and intended harness without turning it into evidence:

```bash
fitr discover add https://huggingface.co/Qwen/Qwen3.8-27B --role coding --model qwen3.8:27b --harness Pi
fitr discover list
fitr discover plan --role coding
```

The private inbox deduplicates ideas and drafts the next evidence steps. It
keeps source claims unmeasured. For an explicit Hugging Face file selection,
resolve public metadata before considering a download:

```bash
fitr source resolve hf --repo owner/model --revision main --file model-Q4_K_M.gguf --out candidate.json
fitr source show candidate.json
fitr discover attach-source <idea-id> candidate.json
fitr discover plan <idea-id>
```

<img src="docs/assets/source.svg?v=0.11.3" alt="Source metadata fixture with a pinned file, declared size, a projector candidate and unresolved local fit" width="1000">

The receipt pins a commit, preserves declared file sizes and hashes, and
surfaces publisher lineage, declared license and dependency gaps. An optional
screen applies your policies before considering a complete download:

```bash
fitr source resolve hf --repo owner/model --revision main --file model-Q4_K_M.gguf --out screened-source.json --screen --ctx 8192 --fit-budget-gb 16 --allow-license apache-2.0 --allow-architecture qwen3
```

The gates are publisher, declared license, architecture and projected weights
plus cache. `--require-first-party` optionally requires every declared base
model to share the publisher's author. Third-party authorship is not a quality
failure. Missing policy or incomplete metadata keeps the screen unresolved.

Screening reads at most 32 KiB per selected file by default. A complete metadata
header is required; explicitly set `--header-bytes` up to 8 MiB when that bound
is insufficient. The memory ceiling excludes runtime overhead and companions;
clearing it does not establish runtime support, legal permission or measured
fit. With `--fit` or `--screen`, `--out` also stores the screening policy,
prefix observations, and component plan. Older receipts without those fields
keep their bytes. The same facts appear in command output. The model remains
unqualified for a role.
See [source resolution](docs/source-resolution.md),
[source attachments and investigation plans](docs/source-attachments.md),
[discovery and the model library](docs/discovery.md) for the
flow, and [agent interoperability](docs/agent-interop.md) for the portable
Agent Plugins package, read-only MCP tools, and the researched A2A, Hermes,
Pi and OpenClaw integration boundaries.

<img src="docs/assets/discovery.svg?v=0.11.3" alt="Discovery inbox fixture with a linked metadata receipt, an unverified claim and an unmeasured classifier idea" width="820">

For files already on disk, an explicit mapping can compare their local hashes
with the pinned receipt before any runtime experiment:

```bash
fitr artifact bind --source candidate.json --mapping local-files.json --max-bytes 68719476736 --timeout 10m --out artifact.json
```

Read [artifact binding](docs/artifact-binding.md) for the mapping and I/O bounds.

<img src="docs/assets/artifact.svg?v=0.11.3" alt="Local artifact fixture with a whole-file hash match and separate unverified dependencies, unbound runtime and unmeasured quality" width="820">

Matching local bytes still leaves runtime unbound, and capacity and quality
unmeasured.

## Choose for a role, with quality first

Declare the quality, context and memory requirements for a job, then attach
canonical measurements. Each role keeps its own versioned preferences:

```bash
fitr role init coding --quality user_tasks --memory-gb 22 --ctx 8192
fitr role attach coding /path/to/canonical-result.json
fitr role review coding
```

<img src="docs/assets/roles.svg?v=0.11.3" alt="Role review fixture showing a qualified daily model and a smaller model that fails the quality floor" width="900">

A candidate must clear every floor before preferences matter. Comparisons
retain uncertainty and check sensitivity to weight changes; missing evidence
and `no-qualified-candidate` are useful answers. With two to four compatible
candidates, `fitr role confirm coding` seals the policy and collects fresh
evidence after runtime and memory preflight. Explicit `role adopt` records the
selection; `role status` rechecks its evidence and expiry. A failed challenger
keeps the incumbent reference. See [roles](docs/roles.md) for the battery
screening scope and rollback limits. Automatic serving changes remain future work.

## Start with one fitting

`fitr tailor` guides one machine and one piece of work. With no subcommand
it asks for the workload, context, outcomes, and memory policy the machine
cannot observe, then measures only after the sealed plan is approved. A pipe
or `--display json` does not wait for input. `plan`, `start`, `status`,
`resume`, and `adopt` remain available for scripts. It seals the role,
the required outcomes, task definitions, installed candidates, context
window, and one capacity policy, then measures that plan. One model stays a non-comparative
assessment. Two to four models, with a reserve and an approved owned runtime,
use the bounded auto lifecycle. An absolute ceiling is not rewritten into
that reserve. A reserve also names `--memory-gb`, the role's resident limit.
Owned launch outside Windows is refused before a session is prepared. This
front door does not close the live document-pack or Pi checks.

```powershell
fitr tailor plan --role daily --outcome structured_output --candidate qwen3:30b --ctx 32768 --capacity-budget-gb 20
fitr tailor start fit-<id> --approve-plan
fitr tailor status fit-<id>
```

Nothing is downloaded, and an existing Ollama process is not stopped. A
coding qualification stops before inference while code execution is disabled.
A success-rate floor the sample cannot support is left unresolved. A
weights-plus-KV window larger than the measured one stays an untested
projection. A desired context is not rewritten down to the window that was
measured, weight quantization stays separate from KV-cache precision, and
`--kv q8_0` records the requested cache type plus a plan-level flash-attention
requirement. That record does not enable flash attention on a server that is
already running, and a client environment variable does not prove the server
applied the cache type.
Endpoint assessments stay unresolved for adoption and have no adoption path.
Their recommendation now projects each pinned point's validated record,
supplying artifact, runtime, device and tested context from observations; a
missing or changed record stays unresolved, and exploration does not certify a
winner.
Adoption records a fitr role selection only, and only after a
separate approval of a finished owned fitting. It does not change an Ollama
alias, configure an external agent, or restart a runtime.

## Let fitr run a bounded fitting

For a role whose requirements the text battery can measure, declare two to
four installed candidates and a fixed runtime configuration:

```powershell
fitr auto runtime C:/runtime/ollama.exe --models D:/ollama-models --out runtime.json
fitr auto start daily --mode establish --runtime runtime.json --candidate first:tag --candidate second:tag
fitr auto status auto-<id>
fitr auto adopt auto-<id>
```

fitr checks feasibility and resources, starts its own local runtime, reserves
each request, and collects comparable evidence. A preselected choice gets one
fresh confirmation attempt before adoption. Quality floors stay fixed, and
an uncertain result stays unresolved. Status explains each candidate's gaps.

<img src="docs/assets/auto.svg?v=0.11.3" alt="Auto fitting fixture with a confirmed preselected model, separate evidence progress and consumed allowances, and explicit adoption" width="820">

Manual adoption is the default. `--adoption confirmed-only` can authorize
selection in fitr after confirmation and runtime cleanup. The first owner is
Windows-only, for CPU-only machines or one NVIDIA GPU, explicit installed text artifacts,
and finite time, request and output-cap allowances. See [auto mode](docs/auto-mode.md)
for preparation, supported requirements, resume rules and limits.

## Review what occupies your model storage

```powershell
fitr cleanup plan D:\models
```

The read-only plan shows apparent storage, large files and aged partial
downloads worth investigating. Allocated bytes appear only when every accepted
file reported a stat block count, summed once per inode. They are not space a
deletion would free, and a listing without that count says unmeasured. The
plan does not delete files or assume a large encoder, projector, shard or
cache is unused. An aged partial beside a similarly named file is not a
completed copy; file integrity stays unmeasured. Links, incomplete scans and unresolved dependencies remain
explicit. See [cleanup planning](docs/cleanup.md).

## What ships today

| Capability | What it establishes | Details |
|---|---|---|
| Inventory and fit advice | Installed artifacts, evidence freshness, projected context fit, and an exact remedy when supported evidence says a configuration does not fit | [Usage](docs/usage.md), [choosing hardware](docs/choosing-hardware.md) |
| Local measurement | Structured output, instruction following, refusal, tool-channel behavior, degeneration, load state, TTFT, prefill, decode, context, placement, and allocation when the backend exposes them | [Design](docs/design.md), [tasks](docs/tasks.md) |
| Capacity policy | A pre-load sealed resource domain, timestamped availability, explicit operator budget or reserve, exact usable-budget formula, component projection, and observed safe headroom | [Choosing hardware](docs/choosing-hardware.md#capacity), [usage](docs/usage.md#capacity-policy-for-a-run) |
| Workload decisions | Constraint-based eligibility under a versioned declaration, with no universal weighted score | [Decisions](docs/decisions.md) |
| Guided fitting | A sealed preview of requirements, task definitions, context and one capacity policy; endpoint assessment or an approved handoff to owned auto. Recommendation projection remains unresolved | [Personal fitting](docs/personal-fitting.md) |
| Personal roles | Quality and resource floors, fixed preferences, fresh confirmation, explicit selection, evidence expiry and validated rollback | [Roles](docs/roles.md), [confirmation](docs/role-confirmation.md) |
| Source resolution and screening | Commit-pinned metadata, publisher lineage, explicit license and architecture filters, and bounded weights-plus-cache projections with unresolved dependencies | [Source metadata](docs/source-resolution.md) |
| Discovery investigations | Private source attachments and separately stated metadata, dependency, runtime and quality gaps | [Source attachments](docs/source-attachments.md) |
| Local artifact observations | Bounded whole-file hashes for explicit mappings, source comparisons and change detection without runtime promotion | [Artifact binding](docs/artifact-binding.md) |
| Agent interoperability | Read-only MCP 2026-07-28 candidate review and selected status, official SDK acceptance and an Agent Plugins 1.0.0 package | [Protocol and client limits](docs/agent-interop.md) |
| Cleanup planning | Read-only bounded storage inventory and aged partial-download review candidates, with no inferred deletion authority | [Cleanup](docs/cleanup.md) |
| Document context tasks | A sealed document pack at one operating window. `fitr run --context-tiers` collects it directly. Owned fitting collects it beside the battery and confirms it from a fresh plan when the role declares a usable-context floor. A battery record alone cannot clear that floor. A 64 KiB pack is not a 64000 usable-input token qualification; that receipt is separate and has no recorded native target. The matched-condition receipt is separate again, is not submitted to a runtime, and has no recorded native target. One Go-template run on Ollama 0.40.4 recorded an 8192-byte tier as context_limit without lowering the window or reserve. The Jinja template check is not recorded | [Context quality](docs/context-quality.md), [usage](docs/usage.md#document-context-tasks) |
| Context experiments | A predeclared exploratory context plan with shared task seeds, point-specific allocation, required-equal factors, and replayable bundles | [Context experiment](docs/usage.md#context-experiment) |
| Configuration tradeoffs | Conservative frontiers across sealed candidates, optional same-base conversion lineage, and no point-estimate winner when intervals overlap | [Quant experiment](docs/usage.md#quant-configuration-experiment), [calibration](docs/calibration.md) |
| Fresh confirmation | A sealed candidate set, a fresh shared task seed, full paired runs, and confirmation only when requirements resolve and the objective separates | [Confirmation](docs/usage.md#fresh-configuration-confirmation) |
| Validated work | Sealed workflow contracts, typed proof classes, per-trial timing, fixed policy-repair tools, and one pinned `pi-workspace` session with an independent file verifier. A new plan seals fact preservation against the file. A historical plan keeps its six checks. The session does not launch Pi. A Harbor reward is not the receipt | [Validated work](docs/usage.md#validated-work-experiment), [workload evidence](docs/workload-evidence.md) |

The broader 1.0 thesis has seven evidence layers:

```text
FIT          Can this exact configuration run within the relevant capacity?
BEHAVIOR     Does it perform the required primitives correctly?
PERFORMANCE  How long do distinct load and inference phases take?
EXPLAIN      What does the evidence support, contradict, or leave unresolved?
VALIDATED WORK
             Does speed survive retries and independent verification?
TRADEOFFS    Which configurations are dominated, and which remain choices?
COVERAGE     Which declared workloads have earned local trust or need fallback?
```

FIT, behavior, burst performance, typed capacity policy, direct receipt
diagnoses, typed context and configuration experiments, a collectable
document-task scorecard, fresh confirmation, one bounded validated-work
contract, a pinned pi-workspace session adapter, and a serving-concurrency
experiment are implemented. The serving result stays outside ordinary rankings.
The pi-workspace adapter does not launch Pi. A new plan checks the corrected
port and the unresolved recall in the file, and a historical plan keeps its
six checks. A recorded Pi process and a recorded native local-model trial of
that session remain open. A model-set plan seals an ordered set and
refuses co-residency without one simultaneous observation. Broader causal
explanation, soak, and declared workload coverage remain pre-1.0 work. The
[roadmap](ROADMAP.md) is the dependency order.

README screenshots are deterministic fixtures rendered through the real
presentation paths with `make screenshots`. Host identity and local paths are
omitted. Full receipts and the other command surfaces live in the linked docs,
where they can be explained without turning the front page into a transcript.

## Omarchy bar

On an Omarchy Quattro desktop, fitr can install a read-only bar widget, plugin
version 0.1.0, that shows one role's sealed evidence: model, requested
context, measured and estimated fit, freshness, unresolved requirements, and
the next action.

```sh
fitr desktop install
omarchy plugin enable dev.fitr.evidence --section right
omarchy restart shell
```

Opening the panel reads `fitr desktop status`. It does not download a model,
reconfigure serving, or call a model. A benchmark starts only from
`fitr desktop benchmark --confirm`, and only when that command can show the
run stays on a local `ollama` or `llama-server` runtime with no remote client
URL in the environment.

The widget ships in the fitr binary from 0.11.3. It is not an Omarchy
marketplace listing, and it is not the native desktop application described
in the interface direction. The built binary's install, status and removal
are checked in CI. A published 0.11.5 binary has been run on Omarchy 4.0.5:
empty, unresolved, and unavailable states, theme urgent colour, and
install and remove. 0.11.6 keeps the chip to one state word, and a later
session of that published binary showed the hidden empty chip, the state
word, and the short panel. A qualified selection and an allowlisted
benchmark click are still open. Details are in [the Omarchy bar](docs/omarchy.md).

## Why the evidence is useful

- **Fit is not performance.** Artifact size, KV projection, addressable
  capacity, current availability, observed allocation, and sustained residency
  are different claims.
- **Speed is not correctness.** A fast model can emit malformed structure,
  call a tool in message content, repeat a call after the tool disappears, or
  degenerate into a loop.
- **Capability is not competence.** A runtime declaration can route a test. It
  cannot become a behavioral PASS.
- **Exploration is not confirmation.** The observations that selected an
  attractive context or quant cannot certify that choice. Confirmation uses a
  fresh sealed plan and fresh evidence.
- **The worker is not the verifier.** Validated work requires harness-owned
  state and independent proof of the final outcome.
- **Uncertainty is an answer.** Missing receipts, overlapping intervals, and
  blocked observations remain visible instead of becoming estimates.

One renderer-neutral analysis path rebuilds presentation claims from validated
records. CLI, TUI, JSON, and HTML consume those facts; a renderer does not get
to invent a verdict.

## What fitr refuses to claim

- It does not rank evidence across incompatible machines or configurations.
- It does not call an unmeasured model good or turn missing input into a
  number.
- It does not reuse a result after the runtime-bound artifact identity changes.
- It does not add isolated model measurements and call the sum co-residency.
- It does not infer a hardware root cause from a timing ratio.
- It does not certify an exploration winner on the data that selected it.
- It does not mutate or restart your serving runtime. `fitr apply` prints a
  recipe.
- It does not run generated code on the host by default. `fitr run` on Linux
  scores coding and agent tasks only inside bubblewrap. A missing sandbox stays
  SKIP. `--allow-unsafe-exec` stays inconclusive and is not a score.
- It does not treat the Omarchy panel as a measurement, a ranking, or a
  substitute for the deferred native desktop applications.

These boundaries are part of the product. The detailed evidence model and
known limits are in [design](docs/design.md).

## Optional remote validation

OpenRouter and other OpenAI-compatible providers are optional. They can help
develop adversarial cases, calibrate heuristic graders, compare task-pack
behavior, or provide an explicitly labeled model-judged observation. They are
never required for installation, local measurement, decisions, exports, or
CI, and they cannot establish local fit, placement, residency, or performance.

The existing OpenAI-compatible backend can be used explicitly for protocol
diagnostics. Credentials come from environment variables and are not written
to a fitr result. Exact commands, current limits, and the future
experiment-scoped provider receipt are documented in
[optional external validation](docs/external-validation.md).

## Local, private, and inspectable

Installed-model evaluation talks only to the selected endpoint. With a local
backend and installed artifact, the measurement path can run offline. Network
access otherwise occurs only for an explicit install, update, pull, or remote
endpoint. Explicit source resolution also fetches public file metadata.

Ollama entries marked as remote are excluded from local measurement, even when
the daemon is on localhost. Absent markers are not proof of local execution;
see [execution provenance](docs/local-execution.md) for the checks and limits.

Results remain on your machine unless you explicitly export them. The HTML
export omits raw model output, hostnames, local paths, the raw device
fingerprint key, and arbitrary runtime configuration. Private workload bundles
retain hashes and the verifier receipt rather than raw prompts,
replies, or tool contents. The resulting integrity receipt is intentionally
not described as full replayability.

Local storage permissions matter: source and artifact receipts use mode `0600`
on Unix and inherit the destination directory's ACL on Windows. Use a directory
restricted to your account. fitr does not encrypt receipts or replace Windows ACLs.

## Documentation

- [Usage](docs/usage.md): installation, commands, flags, output modes, storage,
  and exit codes.
- [Design](docs/design.md): the evidence model, scoring principles, trust
  boundaries, and known limits.
- [Decision specifications](docs/decisions.md): workload requirements,
  eligibility, uncertainty, objectives, and evidence levels.
- [Workload evidence](docs/workload-evidence.md): bounded workflows,
  independent verification, timing, coverage, authority, and retention.
- [Choosing hardware](docs/choosing-hardware.md): capacity, performance,
  workload fit, and honest hardware evidence.
- [Tasks](docs/tasks.md), [statistics](docs/statistics.md), and
  [calibration](docs/calibration.md): battery construction and inference.
- [Backends](docs/backends.md), [doctor](docs/doctor.md), and
  [TUI](docs/tui.md): runtime contracts, measurement readiness, and the
  optional terminal monitor.
- [Optional external validation](docs/external-validation.md): the narrow,
  opt-in OpenRouter role and its evidence boundary.
- [Discovery](docs/discovery.md) and [agent interoperability](docs/agent-interop.md):
  ideas, role-specific choices, bounded automation and integration contracts.
- [Omarchy bar](docs/omarchy.md): the read-only shell projection, its install
  boundary, and what has not been accepted on a real Omarchy system.
- [Terminal design language](docs/design-language.md): color, layout, live
  activity and reduced-motion behavior.
- [Roadmap](ROADMAP.md) and [release acceptance](docs/release-acceptance.md):
  what comes next and the receipts required to publish.

## License

[Apache License 2.0](LICENSE). Dependency licenses are in
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
