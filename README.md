<h1><img src="docs/assets/fitr-lockup.svg" alt="fitr" width="208" height="80"></h1>

[![CI](https://github.com/blisspixel/fitr/actions/workflows/ci.yml/badge.svg)](https://github.com/blisspixel/fitr/actions/workflows/ci.yml)
[![Native acceptance](https://github.com/blisspixel/fitr/actions/workflows/native-acceptance.yml/badge.svg)](https://github.com/blisspixel/fitr/actions/workflows/native-acceptance.yml)

**Your tailor for local AI.**

Find out which local model works for your workload on this machine. `fitr`
checks your hardware and serving runtime, estimates memory at the context you
need, then tests the exact configuration you choose. Each result keeps the
evidence behind it -- including what remains unmeasured.

<img src="docs/assets/inventory.svg?v=0.11.37" alt="fitr inventory fixture with local evidence, memory limits and a remote model excluded from local measurement" width="820">

## Install

> [!WARNING]
> **Windows amd64 users should stay on 0.11.33.** Microsoft Defender
> quarantined the 0.11.34 executable. Do not run or restore it. The
> [stable release](https://github.com/blisspixel/fitr/releases/tag/v0.11.33)
> remains available. See [Windows recovery](docs/usage.md#windows-recovery)
> and the [investigation](https://github.com/blisspixel/fitr/issues/151).

macOS and Linux:

```bash
curl -fsSL https://raw.githubusercontent.com/blisspixel/fitr/main/install.sh | sh
```

Windows PowerShell:

```powershell
irm https://raw.githubusercontent.com/blisspixel/fitr/main/install.ps1 | iex
```

`fitr` is a single static binary with no Python runtime dependency. For guided
Ollama setup when no models are installed yet, run [`fitr auto`](docs/auto-mode.md#start-on-a-new-machine).
See [updates](docs/usage.md#update), [reproducible builds](docs/release-signing.md#rebuild-the-published-files),
and the [Windows release hold](docs/release-acceptance.md#windows-release-hold-for-01134).

## Quick start

The core workflow measures one exact artifact, runtime, context, and device
fingerprint without mutating your server or compressing unrelated results into
one opaque score:

```text
inventory  ->  advise  ->  run     ->  view / board / decide
what exists    fits?       measure     inspect gaps & decide
```

Run `fitr` to list installed models, replace `qwen3:8b` below with one it
lists, and start while the machine is idle:

```bash
fitr                                  # inventory and next action
fitr advise qwen3:8b --ctx 8192       # estimate memory for this window
fitr run qwen3:8b --quick --ctx 8192  # collect a first measurement
fitr view qwen3:8b                    # inspect placement, timing, and behavior
```

A quick run checks setup. To [compare two candidates](docs/usage.md#after-the-first-run),
keep context, repeats, and `--seedset` fixed and satisfy required behaviors
before comparing speed. If `fitr board` shows **UNRANKED HISTORY**, open
`fitr top history` to inspect what provenance is still missing. See
[how trials are recorded](docs/usage.md#read-the-recorded-trials) for how
code writing, repair, and tool checks are separated.

| Exit | Meaning |
|---|---|
| `0` | Eligible or complete measurement (`fitr run`, `decide`, `replay`) |
| `3` | Measured need or requirement failed |
| `4` | Unresolved or blocked (missing runtime receipt, residency, or coverage) |
| `2` | Usage error (malformed flags or arguments) |
| `1` | Runtime, verification, or I/O error |
| `130` | Interrupted by signal (`SIGINT`) |

## Supported runtimes

| Runtime | Auto-detect endpoint | Measures natively | Stays SKIP or gated |
|---|---|---|---|
| Ollama | `127.0.0.1:11434` (`OLLAMA_BASE_URL`) | Server timings, `/api/ps` residency, capabilities, digest | Log-dependent startup flags when log unavailable |
| `llama-server` | `127.0.0.1:8080` (`LLAMA_SERVER_URL`) | `/props` capabilities, GPU backend, `timings.cache_n`, `/apply-template`, `/tokenize` | Resident memory SKIP; file hash alone is not load identity |
| OpenAI-compatible (LM Studio, vLLM, SGLang) | `127.0.0.1:1234` (`FITR_OPENAI_URL`) | Client-derived timing, tool plumbing verification | Residency & KV projection SKIP; requires `FITR_OPENAI_MODEL_SHA256` |

See [Backends](docs/backends.md) for authentication rules (`FITR_OPENAI_API_KEY`),
multi-endpoint sweeps, and HF GGUF aliases.

## Beyond the baseline battery

Start a bounded repair task in a virtual workspace (requires tool support and
a runtime-bound artifact digest), then check task coverage across workflows:

```bash
fitr experiment workload qwen3:8b --workflow policy-repair --ctx 8192 -n 3
fitr experiment coverage --workflows policy-repair,pi-workspace path/to/bundle.json
```

See [validated work and task coverage](docs/workload-evidence.md#ordered-windows-and-task-coverage)
and [evaluating a running server](docs/usage.md#read-the-recorded-trials) for
why unpinned server identities exit `4` with `INCONCLUSIVE`.

Targeted diagnostic experiments keep tricky variables isolated and replayable:

- **Long-context prefill & offline verification:** measure cold prefill across
  depths (`fitr experiment depth`, `ab`) and re-verify saved reports offline with
  `fitr experiment replay report.json` ([usage](docs/usage.md#depth-ladder-and-counterbalanced-ab-plans)).
- **Plain completion vs. chat-template coding:** separate prompt formatting
  effects from coding ability on `llama-server` with
  `fitr experiment prompt-render` ([usage](docs/usage.md#plain-completion-vs-chat-template-coding-checks)).
- **Grammar constraints & bounded reasoning traces:** separate JSON syntax
  compliance from semantic accuracy (`fitr experiment decoding`,
  [usage](docs/usage.md#unconstrained-vs-grammar-constrained-decoding-checks))
  and compare `thinking_disabled` vs. bounded `thinking_enabled` runs without
  hiding starvation or unclosed `<think>` failures (`fitr experiment reasoning`,
  [usage](docs/usage.md#thinking-disabled-vs-bounded-thinking-enabled-checks)).
- **Read-only power and thermal telemetry:** add `--power-telemetry` to `fitr run`
  to sample bounded `nvidia-smi` or Linux GPU `hwmon` sensors and compute energy
  per verified task only across complete trajectories
  ([flags](docs/usage.md#flags-worth-knowing)).
- **Linux AMD GTT inspection:** inspect an idle `llama-server` without running
  a prompt via `fitr device --endpoint http://127.0.0.1:8080`
  ([choosing hardware](docs/choosing-hardware.md#read-linux-listener-counters)).
- **Roles, fitting, logs & storage:** screen ideas with [discovery](docs/discovery.md),
  define [personal roles](docs/personal-fitting.md) with explicit
  [quality and memory specs](docs/roles.md), run [bounded fitting](docs/auto-mode.md),
  read [llama.cpp allocation logs](docs/choosing-hardware.md#read-an-existing-llamacpp-allocation-log),
  inspect [model storage](docs/cleanup.md), or wire up the [Omarchy bar](docs/omarchy.md).

## Privacy

`fitr` has no telemetry or analytics. With an installed model and local
backend, measurements run offline. Results stay local on your machine unless
you explicitly export or share a stripped receipt; exports omit raw model output,
hostnames, local paths, and raw fingerprint keys. Read
[privacy and local storage](docs/privacy.md) and
[local execution provenance](docs/local-execution.md).

## Documentation

| Focus | Guides |
|---|---|
| Getting started | [Commands & flags](docs/usage.md) · [Backends](docs/backends.md) · [Capabilities & limits](docs/capabilities.md) · [Doctor](docs/doctor.md) · [Terminal monitor (TUI)](docs/tui.md) |
| Hardware & sources | [Choosing hardware](docs/choosing-hardware.md#start-with-your-machine) · [Source screening](docs/source-resolution.md) · [Source attachments](docs/source-attachments.md) · [Artifact binding](docs/artifact-binding.md) · [Cleanup](docs/cleanup.md) |
| Evidence & statistics | [Design & invariants](docs/design.md) · [Decision specs](docs/decisions.md) · [Statistics](docs/statistics.md) · [Task battery](docs/tasks.md) · [Calibration](docs/calibration.md) · [Comparison](docs/model-comparison.md) |
| Workloads & interop | [Workload evidence](docs/workload-evidence.md) · [Context quality](docs/context-quality.md) · [Personal fitting](docs/personal-fitting.md) · [Role confirmation](docs/role-confirmation.md) · [Agent interop & MCP](docs/agent-interop.md) · [External validation](docs/external-validation.md) |
| Project & releases | [Roadmap](ROADMAP.md) · [Shipped history](docs/shipped-history.md) · [Release acceptance](docs/release-acceptance.md) · [Release signing](docs/release-signing.md) |

## License

[Apache License 2.0](LICENSE). Dependency notices live in
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
