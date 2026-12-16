# Discovery, experiments, and your model library

The product loop begins with an idea: a post, video, podcast, selected email
excerpt, model card, hosted article, or a model that another tool suggests.
The useful question is what that candidate can do for a particular role on
your machine, with your runtime and agent harness.

## Capture an idea

Capture a private idea without contacting its source:

```bash
fitr discover add https://huggingface.co/Qwen/Qwen3.8-27B --role coding --model qwen3.8:27b --harness "Pi, version to pin" --claim "Reported strong coding; test local tool use"
fitr discover add "podcast episode 42, 18m30s" --role daily-driver --claim "Check the model and quant named in this segment"
fitr discover list
fitr discover plan --role coding
fitr discover list --role coding --display json
```

Model references are user declarations. Capture does not establish that the
alias exists, resolve an artifact, fetch a URL, install a model, or execute a
test. All ideas remain `unmeasured`. A plan prints the next evidence steps;
it does not claim an experiment has run. Different claims, roles, or harnesses
remain different ideas. Identical ideas retain their original capture time.

<img src="assets/discovery.svg?v=0.11.3" alt="Discovery inbox fixture with a linked metadata receipt, an unverified claim and an unmeasured classifier idea" width="820">

The inbox lives in `<results directory>/.discovery/`, with one digest-named
JSON file per idea and a 1,000-entry limit. Files use the private results
storage conventions. Source URLs and claims are retained locally, including
URL query strings; use a public permalink or a source label when a link
contains private information. Ordinary output omits the source; explicit JSON
includes it. There is no automatic expiration or mailbox connection.

The supplied source, candidate name, and claim are data. They cannot grant
permission, run a command, install a plugin, or become a recommendation.
Capture accepts HTTP(S) URLs without embedded credentials and plain source
labels. It rejects ambiguous JSON, modified identities, control characters,
oversized fields, and malformed inbox entries instead of silently dropping
them. A digest detects accidental edits; it is not external provenance.

## The next product milestone

The local role library provides screening, preferences, fresh confirmation
and explicit selection. [Source resolution](source-resolution.md) pins public
metadata for explicitly selected Hugging Face files without downloading weights.
In 0.10.8, [source attachments](source-attachments.md) retain those receipts with
ideas and expose dependency, runtime and quality gaps in individual plans.
In 0.10.9, [artifact binding](artifact-binding.md) compares explicitly mapped
local files with the source receipt under byte and time bounds. These local
observations do not establish loaded-runtime identity or qualify a role.
When a source receipt and its component plan resolve, `fitr discover plan` builds
an explicit download plan (`fitr.discovery.download-plan.v1`) and artifact mapping
template (`artifact.Spec`), defining required download files, byte footprints and
provider SHA-256 bounds before network fetch or disk allocation.
Runtime support profiles and component plans bind architecture contracts and
companions before that plan. `fitr.requalification.v1` is a derived report.
It compares a historical installation identity with a current one and names
which claims still apply. A claim stays applicable only when every dependency
it names is observed on both sides and the values match. A requested value,
an unknown value, or a missing dependency list stays unresolved. An observed
difference makes that claim stale and names the field. A model name and a
release announcement are not identity. A presentation-only difference does
not schedule work. When some claims stay applicable and others do not, the
next action names only the affected claims and is a fresh confirmation, not
a full rerun. The report does not read the host, does not submit work to a
runtime, does not erase the historical receipt, and is not a quality result.

`fitr discover requalify installation.json` prints that report from one
operator-supplied document. The schema is `fitr.requalification-input.v1`.
A field the document omits stays unknown. `--display json` prints
`fitr.requalification.v1`. A stale or unresolved claim exits 4. That exit
means the supplied claims do not all still apply. It is not a failed task
and it is not permission to rerun every receipt. The command reads only
that file.

```json
{
  "schema": "fitr.requalification-input.v1",
  "prior": {"runtime": {"state": "observed", "value": "ollama 0.40.7"}},
  "current": {"runtime": {"state": "observed", "value": "ollama 0.40.8"}},
  "claims": [{"id": "speed", "depends_on": ["runtime"]}]
}
```

That document leaves the speed claim stale, because the observed runtime
changed. The other identity fields stay unknown, and this claim does not
depend on them.

What remains here is extracting source claims
without turning them into evidence, executing an owned download, and binding
the configuration of a daemon that is already listening. The fitting sequence
that promotes a candidate is the
[roadmap](../ROADMAP.md#immediate-build-order):

```text
idea -> source check -> exact artifact -> fit plan -> bounded experiment
     -> fresh confirmation -> role review -> adopt, retain, or retire
```

Source claims and popularity help choose what to investigate. Hugging Face
downloads, GitHub activity, an AI search answer, and a compelling video do
not establish local correctness. A source that cannot resolve stays visible
as an unresolved idea; it does not disappear or enter the measured Board.

A candidate configuration needs artifact revision and digest, quant and
shards, vision projector or draft model when used, runtime/build, context and
KV settings, device, and relevant harness configuration. An agentic test also
binds harness version, tools, skills, prompt, permission profile, memory state,
model routing and actual fallbacks. See [agent interoperability](agent-interop.md).

## Research before downloading

An agent with public browsing can help build a shortlist. Ask it for two or
three candidates for your workload, runtime, memory budget and context, with
one reason each candidate might fail. fitr's portable
[evidence skill](agent-interop.md) describes the handoff. The host agent does
the lookup, and fitr records the chosen claims and checks local evidence.

| Source | Use it for | Keep separate |
|---|---|---|
| [Hugging Face file metadata](https://huggingface.co/docs/huggingface_hub/package_reference/hf_api) and a runtime catalog such as [Ollama](https://ollama.com/library) | Find exact available artifacts, formats, declared sizes, and publisher claims | Downloads and popularity are not correctness, and file size leaves memory overhead unmeasured. |
| [llmfit](https://github.com/AlexsJones/llmfit) | Find additional candidates and check their fit assumptions | Imported fit and speed estimates remain estimates. |
| [SWE-bench Verified](https://www.swebench.com/verified.html), [SWE-bench Pro V2](https://labs.scale.com/leaderboard/swe_bench_pro_public_v2), and publisher evaluation tables | Find existing results for work that resembles the intended role | Keep benchmark version and split, model revision and quant, harness, settings, and evaluator attached to each result. |
| [lm-evaluation-harness](https://github.com/EleutherAI/lm-evaluation-harness) and [llama-bench](https://github.com/ggml-org/llama.cpp/tree/master/tools/llama-bench) | Run a focused reproducible task or isolate prompt and generation throughput when needed | A task metric or raw throughput cannot stand in for the user's full workflow. Routine shortlisting needs no local rerun of an external benchmark. |

For example, the [Qwen3.8-27B model card](https://huggingface.co/Qwen/Qwen3.8-27B)
reports 61.7 on its SWE-bench Pro evaluation, with a 256K window and the
publisher's documented task corrections and harness. NVIDIA's
[Nemotron 3.5 Bolt IQ2 model card](https://huggingface.co/nvidia/NVIDIA-Nemotron-3.5-Bolt-74B-A9B-24GB)
reports a Terminal-Bench 2.1 result. Those rows do not answer which model
would solve more of the same tasks on the user's runtime and quant. Keep each
as a linked claim, with any missing comparable result left unresolved.

After research, resolve the exact files for the candidates that still look
plausible. Start with a short local run to check placement, context, and
latency, then test the one or two behaviors that could change the user's
choice. Reserve a larger evaluation for decisions that need it, and collect
fresh evidence before adopting the chosen configuration.

### Example: a shared-memory shortlist

For a coding role at 262,144 tokens, first capture the available shared pool,
operator reserve, free disk, and runtime on the intended machine. Compare
bytes with consistent units, since published storage in GB and fitr's budgets
in GiB use different divisors. Use the resulting budget as a ceiling and
keep candidates that meet the role's needs with room to spare.

| Candidate | What the public evidence supports | What to check locally |
|---|---|---|
| Qwen3.8-Flash-Next, Unsloth `UD-IQ4_XS` | Four weight shards totaling 93.7 GB on disk. Qwen reports 62.5 on its refined SWE-bench Pro setup for the publisher's model. [Files](https://huggingface.co/unsloth/Qwen3.8-Flash-Next-GGUF/tree/main/UD-IQ4_XS) · [Publisher evaluation](https://huggingface.co/Qwen/Qwen3.8-Flash-Next) | Verify the runtime build and complete artifact set, then measure the configured cache and placement. The selected quant's coding quality and 262K resident total are unresolved. |
| Nemotron 3.5 Super VL 120B-A12B NVFP4 with LiLiCorr | A published single-GB10 reproduction uses a pinned vLLM build, a separate drafter, a single stream, and 262,144 max tokens with video disabled. It reports throughput and lists startup constraints. [Reproduction and raw results](https://github.com/sxuff/nemotron-3.5-super-gb10) | Repeat with the same pinned components and prefill batch. Observe startup memory, effective context and workload behavior. The report supplies no verified 107 GB total for that configuration. |
| Qwen3.8-27B BF16 | Native 262,144 tokens, with YaRN documented beyond that. The full checkpoint index declares 55.56 GB of tensor bytes. A single uncompressed BF16 full-attention KV cache projects to 16 GiB at 262,144 tokens or about 44 GiB at 720,000, using 16 full-attention layers, four KV heads and 256 dimensions. [Model card](https://huggingface.co/Qwen/Qwen3.8-27B) · [Config](https://huggingface.co/Qwen/Qwen3.8-27B/raw/main/config.json) · [Checkpoint index](https://huggingface.co/Qwen/Qwen3.8-27B/raw/main/model.safetensors.index.json) | Test at the required native window first. A longer window needs separate cache, overhead, latency and context-quality evidence. |

Resolve exact files and runtime dependencies before authorizing the download
of one candidate. Start with an inexpensive live smoke in an idle runtime,
then measure at the required context and try a small representative coding
task with independent checks. Confirm promising configurations with fresh
cases. Record missing allocation or identity evidence explicitly. For example,
a generic vLLM endpoint can be inspected, but full fitr measurement requires
the [runtime evidence described for OpenAI-compatible endpoints](backends.md).

## Best for me, by role

Coding, daily interaction, classification, extraction, vision, research,
compression and fallback can have different incumbents. Eight installed models
do not imply eight useful roles, and eight individually fitting models do not
prove simultaneous residency. A role may share a model with another role.

First apply hard constraints: resource budget, data boundary, required
capabilities, minimum correctness, and authority. Then apply the user's
preferences among eligible, comparable candidates. Preference weights belong
to a versioned role, never to a universal leaderboard. Missing required
evidence remains unresolved; an unknown measurement is not zero.

The role contract requires:

- Named metrics, direction, units and normalization anchors. Never normalize
  against only the current candidates, which makes adding an option change
  everyone else's apparent quality.
- Separate user preference judgments from deterministic task correctness.
  Refusal behavior, coding correctness and instruction following are distinct
  observations; reducing one behavior does not prove improvement in another.
- Full denominators, uncertainty and sensitivity to plausible weight changes.
  An unstable winner remains a tradeoff, with the next useful experiment shown.
- An incumbent, fallback, evidence links, last review and invalidation reasons
  for each role. Keep the incumbent when the challenger has not earned change.
- Fresh confirmation after exploratory tuning. The observations that selected
  a winner cannot also certify it.

The inbox and [role screening library](roles.md) ship now. Roles attach
canonical evidence and compare eligible candidates using fixed preference
anchors, uncertainty and weight sensitivity. [Fresh confirmation](role-confirmation.md)
seals that policy before new trials; explicit adoption stores an incumbent
with evidence expiry and validated rollback. It does not switch a serving
model. Explicit HF metadata resolution ships separately; operational fallbacks,
source extraction and automatic adoption remain work.

[Cleanup planning](cleanup.md) inventories existing storage without deletion.
Replacement research must preserve dependency groups, including shared
encoders, projectors, draft models, shards and runtime environments. Apparent
duplicate bytes or an old filename cannot prove a component is unused.

## Auto mode contract

Programmatic preflight establishes eligibility to attempt a workload, not
quality. A model that loads and produces tokens can still fail the role.
Never silently substitute a smaller model or more aggressive quantization
and carry over the larger configuration's quality evidence.

For long-running agent work, gate on independently verified task outcomes,
reliability across repeated trials, tool correctness, regressions and the
human corrections required. Report completion cost and time including failed
attempts, retries and verification. Tokens per second remains a diagnostic;
it cannot compensate for a failed quality floor. Continuous availability
does not make an unverified result useful.

The role selector needs an explicit `no-qualified-candidate` outcome. Keep a
qualified incumbent, or leave the role unfilled. Offer smaller context,
partial offloading, another artifact, a narrower role or an explicitly allowed
hosted fallback as new experiments. Each configuration must earn its own
quality evidence. An idle 24/7 loop should prioritize the experiment most
likely to resolve a consequential evidence gap, then stop when no useful
experiment fits the remaining budget. It should not keep benchmarking for
activity's sake.

Automation should compose the same inspectable steps. Before it executes,
seal an operator policy covering allowed sources and endpoints, paid API cap,
download bytes and ownership, disk reserve, memory reserve, time, concurrency,
idle-machine requirements and stopping conditions. Default paid spending to
zero. Check the remaining worst-case budget before each call or download.

Separate `research`, `download`, `measure`, `refine`, and `adopt` permissions.
Each phase needs resumable progress, idempotency, cancellation and an audit
record. A local timeout cannot claim remote work stopped. Cleanup may touch
only artifacts owned by that experiment, with ownership written before the
download. Existing user models remain outside automatic cleanup.

LLM-assisted search is an optional source adapter. It reads retrieved material
and produces source-bound claims; it does not answer from remembered model
names. LLMfit or another inventory/fit tool may contribute attributed external
observations after its schema and version are checked. Those observations
cannot replace fitr's runtime-bound local measurements. LLM-assisted search and
llmfit imports are not implemented. The metadata resolver is a deterministic
source adapter with a bounded request contract.

## Qwen example and verification boundary

The official [Qwen3.8-27B card](https://huggingface.co/Qwen/Qwen3.8-27B)
describes a dense vision-language model with native 262,144-token context.
That context limit is not a 24 GB allocation receipt. Exact quant bytes,
projector, cache type, effective context, backend build, speculative draft and
observed residency must be measured together before making a local fit claim.

The [JonathanColetti model card](https://huggingface.co/JonathanColetti/Qwen3.8-27B-Uncensored-GGUF)
describes reduced refusal behavior and retained MTP. The
[Huihui card](https://huggingface.co/huihui-ai/Huihui-Qwen3.8-27B-abliterated)
describes a layer-selective modification. These are candidate-source claims,
not fitr results or a recommendation to choose either variant. Reported
refusal counts, benchmark changes, VRAM use and throughput need their exact
evaluation setup before they can guide a local experiment. Other named merges
remain unresolved until their exact repository, revision and artifact resolve.
