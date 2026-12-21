<h1><img src="docs/assets/fitr-lockup.svg" alt="fitr" width="208" height="80"></h1>

[![CI](https://github.com/blisspixel/fitr/actions/workflows/ci.yml/badge.svg)](https://github.com/blisspixel/fitr/actions/workflows/ci.yml)
[![Native acceptance](https://github.com/blisspixel/fitr/actions/workflows/native-acceptance.yml/badge.svg)](https://github.com/blisspixel/fitr/actions/workflows/native-acceptance.yml)

**Your tailor for local AI.**

Find out which local model works for your workload on this machine. fitr
checks your hardware and serving runtime, estimates memory at the context
you need, then tests the exact configuration you choose. Each result keeps
the evidence behind it, including what remains unmeasured.

<img src="docs/assets/inventory.svg?v=0.11.35" alt="fitr inventory fixture with local evidence, memory limits and a remote model excluded from local measurement" width="820">

## Install

> [!WARNING]
> **Windows amd64 users should stay on 0.11.33.** Microsoft Defender
> quarantined the 0.11.34 executable. Do not run or restore it. The
> [stable release](https://github.com/blisspixel/fitr/releases/tag/v0.11.33)
> remains available. See [Windows recovery](docs/usage.md#windows-recovery)
> and the [investigation](https://github.com/blisspixel/fitr/issues/151).

macOS and Linux

```bash
curl -fsSL https://raw.githubusercontent.com/blisspixel/fitr/main/install.sh | sh
```

Windows PowerShell

```powershell
irm https://raw.githubusercontent.com/blisspixel/fitr/main/install.ps1 | iex
```

fitr is one static binary with no Python requirement. It works with
[Ollama, llama-server and supported OpenAI-compatible endpoints](docs/backends.md).
For guided Ollama setup, run [`fitr auto`](docs/auto-mode.md#start-on-a-new-machine).
If the model list is empty, you can approve a starter download.

See [updates](docs/usage.md#update), [how to reproduce all six binaries](docs/release-signing.md#rebuild-the-published-files)
and the
[Windows release hold](docs/release-acceptance.md#windows-release-hold-for-01134).

## Quick start

Run `fitr` to list installed models. Replace `qwen3:8b` below with one it
lists. Start while the machine is idle.

```bash
fitr                                 # see the inventory and next action
fitr advise qwen3:8b --ctx 8192       # estimate memory for this window
fitr run qwen3:8b --quick --ctx 8192  # collect a first measurement
fitr view qwen3:8b                    # inspect placement, timing and behavior
```

If advice suggests a shorter window, use that value for `--ctx` in the run.
A quick run checks setup. To [compare two candidates](docs/usage.md#after-the-first-run),
use the same context, repeats and `--seedset` and check required behaviors
before comparing speed.

If the board shows **UNRANKED HISTORY**, open `fitr top history` to
inspect the saved measurements. [Check the missing runtime evidence](docs/usage.md#after-the-first-run)
before spending time on another run.

On main, [recorded trials](docs/usage.md#read-the-recorded-trials) separate
writing a function, repairing a file and using tools. A repair can pass
even if the same model cannot write the function. Repeats of one exercise
only show how often that particular check worked.

## Can I trust it with a task?

Start with a bounded repair in a virtual workspace. This needs a local
model with tool support and a runtime-bound digest. Use the same installed
Ollama model and window as above. If you already run llama-server, start
with the [live timing check](docs/usage.md#measure-a-running-server).
A hash of the file on disk cannot prove which bytes the server loaded.
On main, a scored `fitr run` with only that file evidence saves the
measurements and exits 4. Both the live card and `fitr view` show
`INCONCLUSIVE`. More repeats cannot resolve the missing identity.

```bash
fitr experiment workload qwen3:8b --workflow policy-repair --ctx 8192 -n 3
```

Copy the printed bundle path into the next command. It only reads saved
evidence. Declaring both tasks shows what still needs a fallback.

```bash
fitr experiment coverage --workflows policy-repair,pi-workspace path/to/bundle.json
```

With only the repair bundle, the workspace task stays unproven and the
command exits 4. [Run both tasks](docs/workload-evidence.md#ordered-windows-and-task-coverage)
to see accepted counts, failed checks and where the worker stopped.
The workspace test simulates a split session inside fitr. On main, the
worker must [read a correction before it can write](docs/workload-evidence.md#read-before-writing).
A correct guess or a read and write in the same reply cannot pass. Earlier
file checks still open. Run a fresh schedule to verify the order.

For a long document or repository, [measure cold prefill](docs/usage.md#depth-ladder-and-counterbalanced-ab-plans)
on a local llama-server and [test task quality](docs/context-quality.md)
separately. Use `fitr experiment replay report.json` to check a saved
depth or paired timing report offline, even after the servers have stopped.

On Linux with AMD graphics, [inspect an already running llama-server](docs/choosing-hardware.md#read-linux-listener-counters)
with `fitr device --endpoint http://127.0.0.1:8080`. It reads local counters
without sending a prompt.

## What to try next

- [Investigate a model you heard about](docs/discovery.md) before downloading it.
- [Fit a model to a role](docs/personal-fitting.md) with explicit [quality and memory requirements](docs/roles.md).
- [Run a bounded fitting](docs/auto-mode.md) with two to four installed candidates.
- [Read a llama.cpp allocation log](docs/choosing-hardware.md#read-an-existing-llamacpp-allocation-log) without loading the model.
- [Review model storage](docs/cleanup.md) without deleting files.
- [Display role evidence on the Omarchy bar](docs/omarchy.md).

## Privacy

fitr has no telemetry. With an installed model and local backend, measurement
can run offline. Results stay on your machine unless you share them. Read
[privacy and storage](docs/privacy.md) and [how fitr checks local execution](docs/local-execution.md).

## Documentation

- [Capabilities and limits](docs/capabilities.md), [commands and flags](docs/usage.md),
  [doctor](docs/doctor.md) and the [terminal monitor](docs/tui.md)
- [Choosing hardware](docs/choosing-hardware.md#start-with-your-machine),
  [source screening](docs/source-resolution.md), [source attachments](docs/source-attachments.md)
  and [local file verification](docs/artifact-binding.md)
- [Evidence rules](docs/design.md), [decision specifications](docs/decisions.md)
  and [validated work](docs/workload-evidence.md)
- [Tasks](docs/tasks.md), [statistics](docs/statistics.md), [calibration](docs/calibration.md)
  and [optional external validation](docs/external-validation.md)
- [Agent interoperability](docs/agent-interop.md) and [terminal design](docs/design-language.md)
- [Roadmap](ROADMAP.md), [shipped history](docs/shipped-history.md),
  [release acceptance](docs/release-acceptance.md) and [release signing](docs/release-signing.md)

## License

[Apache License 2.0](LICENSE). Dependency licenses are in
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
