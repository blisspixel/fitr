# Bounded auto mode

## Start on a new machine

```bash
fitr auto
fitr auto --display json
```

The setup command reports detected system RAM, the accelerator, the default
local Ollama server's reported version and its model inventory. Existing models
lead to `fitr tailor`. An explicitly configured runtime leads to `fitr`
inventory. If the default server cannot be reached, setup points to the
official installer or the existing Ollama service. The reported version does
not check for updates.

When Ollama's inventory has no entries eligible for local setup and detected
system RAM is at least 8 GiB, setup offers one download. The [published starter
tag](https://ollama.com/library/qwen3:1.7b) was listed as Q4_K_M at 1.4 GB on
December 4, 2026. It is a mutable tag and a candidate for a first smoke test.
The RAM threshold is a setup filter. Actual placement, effective context,
resident memory and task quality need their own measurements.

Answer `y` at the terminal, or pass `fitr auto --yes` to approve that starter
pull on default local Ollama. JSON, quiet and non-interactive invocations
require the explicit flag to pull. The configured-endpoint handoff never
pulls. The success path checks the tag in Ollama's inventory and prints a
4,096-token advice command. Runtime installation, inference, research,
updates and cloud calls each require their own user action.

## Run a bounded role experiment

Version 0.10.11 adds a first auto cycle for two to four explicit installed text
models for one role. It checks resources, collects comparable evidence, and gives
a preselected choice one fresh confirmation attempt. It never changes the
role's quality floor to produce a winner.

## Prepare a fitting

Define a role using the current [role schema](roles.md). This first cycle uses
the full execution-disabled battery. Structured output and other supported
text or tool-channel needs can qualify. Requirements that depend on generated
code execution or arbitrary agent workflows fail feasibility before inference.
Multimodal models and additional projector, adapter or draft components are
outside this first runtime profile.

Inspect an explicitly installed Windows or Linux Ollama executable and existing
model store. The output path must be new:

```powershell
fitr auto runtime C:/runtime/ollama.exe --models D:/ollama-models --out runtime.json
```

On Linux, both standard `<prefix>/bin/ollama` (with sibling `../lib/ollama`)
and unpacked `<dir>/ollama` (with adjacent `lib/ollama`) layouts are supported.
All library entries must be physical files. Symlinked library aliases are
refused. The [Linux hardware readback](release-acceptance.md#linux-owned-runtime-december-16-2026)
describes the tested installation and the limits of that evidence.

```bash
fitr auto runtime /usr/local/bin/ollama --models /var/lib/ollama/models --out runtime.json
```

Pass the physical model-store directory. On Windows, if you moved the store to
another drive and left a junction under your user profile, use the target
directory in `--models`. The owned process validates the executable, its
verified library tree (`lib/ollama` on Windows; `lib/ollama` or sibling
`../lib/ollama` on Linux), and the physical store before it starts.

Review the runtime file's context, KV precision, flash-attention setting and
memory reserve. Defaults are 8192 tokens, f16 KV, flash attention and a 2 GiB
reserve. These are an explicit starting configuration, not a recommendation
for every workload. Large-context preferences require their own fitting.

Start with two distinct installed artifacts and the fixed configuration:

```powershell
fitr auto start daily --mode establish --runtime runtime.json --candidate first:tag --candidate second:tag
fitr auto start daily --mode establish --runtime runtime.json --candidate first:tag --candidate second:tag --context-tiers 2048,8192
```

`--context-tiers` is required when the role declares
`minimum_usable_context_bytes`, and it is rejected when the role does not.
The sizes are payload bytes, two to four strictly increasing values from
2048 to 65536. The largest must reach the floor. One schedule is sealed from
the session seed before inference and is shared by every candidate. The
document pack is a separate record from the battery. Fresh confirmation seals
a new schedule from the confirmation seed. A model served by Ollama's MLX
runner is refused before that schedule exists, because the runner silently
reduces the output reserve.

`establish` requires an unselected role. `improve` requires a currently
qualified incumbent with the same owned runtime profile and includes its
exact artifact and model configuration in the shortlist. Legacy unowned
evidence cannot silently become owned-runtime evidence.

There are no implicit downloads, paid providers, arbitrary launch arguments,
context reductions, quantization substitutions or role-policy edits. A smaller
model is a separately declared candidate. The runtime owner starts a private
Ollama child with cloud disabled, fixed settings and an existing model store;
it does not stop the user's tray process or reuse an ambient daemon.

## Allowances and quality

The default limits are 600 inference attempts, 250000 requested output tokens,
8 points and two hours, including downtime. One hour and the full remaining
confirmation request/token schedule are protected from exploration. Use
`--max-requests`, `--max-requested-output-tokens`, `--max-points`, `--max-wall`
and `--confirmation-wall` to declare different finite limits. `-k` fixes both
noisy-task and generated-check repeats, from 3 to 20.

The preflight calculates the complete request envelope from the actual task
set and retry policy. With the current full battery at three repeats, the
defaults fund two candidates. They also fund a two-tier document pack for
those two candidates (572 requests and 188984 reserved output tokens). A third
tier needs 608 requests, and a third candidate needs both a larger request cap
and a larger output-token cap. The defaults are not raised to hide that. If
the complete exploration and confirmation schedule cannot be funded, the
session does not begin inference. The preflight is the authority when the task
set changes.

Every actual inference attempt, including internal retries and load probes,
is durably charged before dispatch. Requested output caps measure admission
allowance, not actual tokens, billed cost or completed work. An interrupted
request is not refunded. Budget limits never become a progress percentage.

Before loading, every required text component must have a capacity projection
and current usable headroom after the reserve. During the bounded load probe,
the owned process must report the exact context, one resident candidate and
recognized execution placement. Partial offload and unverified components
stop the first profile. The program does not shrink the requested context.

Every inference attempt is followed by fresh resident-artifact, context and
allocation checks before its output is accepted or retried. The original
usable ceiling remains fixed, and fresh free memory must preserve the declared
reserve. Owned allocation logs establish the observed compute family for the
point; they do not provide an ordered attestation of every internal reload.

The first accelerator path requires one NVIDIA device whose identity and total
memory match the machine fingerprint. Multiple devices and other accelerator
types remain unsupported until their available memory can be tied to the
selected device. CPU-only execution uses current host memory.

The owned configuration digest binds the prompt renderer when Ollama reports
`template_source`. The accepted names come from
[Ollama 0.40.19](https://github.com/ollama/ollama/blob/8ae8acb81afba9c3c67adf08190964eb7d1207ef/server/images.go#L377-L399).
An unrecognized value stops the owned run. Earlier responses without the
field keep their original digest.

[Ollama 0.40.21](https://github.com/ollama/ollama/blob/v0.40.21/api/types.go)
can also return `licenses`, with one string per license layer. The owned
runtime validates that shape and excludes it from the behavior digest,
along with the earlier joined `license` string.
The same version can report `serving_context_length`, a configured limit
known before loading. The digest binds that declaration when present. A
zero is unknown, and an effective context still requires a load-time probe.

The compute backend becomes observed after the owned load probe confirms
the requested context and approved memory domain. The initial inventory can
leave it unknown while the runtime is still empty.

Quality and resource floors precede weighted preferences. Comparisons retain
measurement uncertainty and the existing simultaneous weight-sensitivity
check. No qualified candidate, overlapping evidence and failed confirmation
remain valid outcomes. A failed or uncertain challenge preserves the selected
role reference.

## Inspect, resume and adopt

```powershell
fitr auto status auto-<id>
fitr auto resume auto-<id>
fitr auto adopt auto-<id>
```

<img src="assets/auto.svg?v=0.11.3" alt="Auto fitting fixture with a confirmed preselected model, separate evidence progress and consumed allowances, and explicit adoption" width="820">

Status leads with the role, current selection, candidate and acceptance state.
The fixed preselected choice remains visible while other candidates collect
confirmation evidence and before manual adoption.
Completed evidence points are separate from consumed allowances. Plain, rich,
JSON and silent modes share exit codes; a terminal unresolved result or an
expired unfinished session returns 4. JSON includes the validated plan,
journal state and presentation state. Progress follows the normal display
contract: text on stderr, structured phase events on stdout in JSON mode, and
no progress in `none` mode. Errors remain diagnostics on stderr.

Unresolved, overlapping and unqualified terminal outcomes include a fresh
review of the original exploration evidence: each candidate's state, exact
gaps and available preference bounds. When the session sealed a document
schedule, that review reads the sibling context store. A missing or changed
sibling makes the review unavailable. It does not describe the usable-context
floor as unmeasured. JSON retains the full review and its evaluation time.
Missing or changed evidence is explicitly unavailable. This inspection
preserves the recorded session outcome. Review the gaps before declaring a
new task schedule or shortlist for another investigation.

Exploration resumes only at completed point boundaries. A fully saved,
integrity-checked signed point can reconcile a crash before its journal event;
an incomplete point cannot be rerun within the session. The original clock,
budgets, software, tasks, device, runtime and role policy still apply.

Interrupted confirmation ends that session's adoption path. It cannot resume,
obtain another seed or gain another attempt. Manual adoption is the default.
`--adoption confirmed-only` authorizes adoption after successful fresh
confirmation and runtime cleanup. Adoption updates fitr's selected role
evidence; it does not change serving aliases. An exact already-durable adoption
can reconcile a crash before the session journal advanced, without adopting
a second time.

First adoption rechecks the original deadline under the role lock after
validating the evidence. Its event records that final admission time. An
already-admitted atomic local write can finish just after the cutoff; this
does not authorize further inference or a new adoption attempt.

## Evidence and limits

The immutable session plan and bounded digest-linked journal live under
`FITR_RESULTS/.auto`. Exploration and confirmation use separate sealed managed
evidence stores under `FITR_RESULTS/.evidence-stores`; the existing selected
record is preserved. Original signed bytes, run IDs and evidence digests are
retained. Ordinary result-writing APIs cannot overwrite managed evidence.

The Windows and Linux runtime owners enforce process ownership and listener
binding before serving traffic. On Windows, fitr retains installation read
handles that deny ordinary writes and replacement, starts the child in its own
process job, checks the listener's PID, clears inherited provider credentials
and proxies, and disables cloud execution. On Linux, fitr verifies the server
binary via `O_RDONLY|O_NOFOLLOW|O_CLOEXEC` regular-file checks, starts and
waits on the child from a dedicated OS-thread-locked goroutine in its own
process group with `Pdeathsig: SIGTERM`, verifies the loopback listener PID
through procfs (`internal/listen`), keeps private directories mode `0700`,
strips ambient `HOME`, `LD_LIBRARY_PATH`, provider credentials, and proxies,
and derives `LD_LIBRARY_PATH` strictly from the verified `lib/ollama` tree.
Both terminate only their own process group or job and private temporary home
when the session ends. Metadata and inference have separate bounded header
waits so a cold model load can complete without extending metadata operations.
Serving logs are continuously drained into bounded line buffers and a bounded
diagnostic tail. Readiness and allocation facts are retained separately, so
ordinary log volume does not impose a lifetime limit on an auto session.

These are process ownership and evidence controls, not an OS sandbox against
another program with the same account's authority. Installation-directory
entry races and filesystem power-loss durability are not claimed solved.
Session seals detect inconsistent edits; they do not authenticate an authorized
writer who replaces the entire local state. No model deletion is part of auto.

`internal/automation` also supports hash-chained exploration curtailment
receipts (`fitr.auto.curtailment.v1` and journal event `point_curtailed`) when
the optimistic plain-Wilson upper completion bound on remaining planned checks
drops strictly below a declared `minimum_rate` requirement floor. Replay
re-verifies the requirement floor and exact optimistic bound from the sealed
role spec, excludes curtailed candidates from confirmation while allowing
surviving candidates to confirm, and never permits curtailment during
confirmation. Live cycle collection still runs the full battery until an
operator opt-in lands.

Static specification validation and saved status are portable. Owned runtime
launch supports Windows and Linux. Linux now seals the process-group policy
separately from the Windows job policy. Create a fresh plan after upgrading
if the earlier launch digest differs. CI tests process ownership with a mock
binary. macOS and other platforms still need process and listener controls.
Continuous scheduling, source-driven downloads, automatic context-size search,
named-harness task evaluation and A2A execution remain separate work. A
declared document pack is collected with the fitting. It is not a search over
context sizes.
