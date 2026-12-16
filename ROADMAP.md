# Roadmap

`fitr` answers one question: **what local AI actually works for my workload on
this machine, and what evidence proves it?**

The product is the local decision loop, not a benchmark score:

```text
inventory -> advise -> run -> apply -> compare
what exists   fits?    verify   persist   decide
```

Every step follows the same evidence contract. Measurements stay attached to
the artifact, runtime, context, and device that produced them. Unsupported or
uncertain facts remain visible without becoming rankings. Every negative fit
verdict carries a remedy.

The broader 1.0 thesis has seven evidence layers:

| Layer | Question |
|---|---|
| FIT | Can this artifact, context, and placement run within the measured capacity? |
| BEHAVIOR | Does it perform the required primitives correctly? |
| PERFORMANCE | How long do load, prompt processing, first response, and generation take? |
| EXPLAIN | Which observed constraint is most likely to matter, and how strong is that evidence? |
| VALIDATED WORK | Does speed survive correctness checks, retries, and independent verification? |
| TRADEOFFS | Which configurations are dominated, and which are genuine choices? |
| COVERAGE | Which declared workloads have earned local trust, and which still need evidence or fallback? |

There is no global score across these layers. A configuration can fit without
being fast, be fast without being correct, or be reliable for one bounded
workflow without earning unattended authority for another.

The rationale and invariants live in [design](docs/design.md). Commands and
flags live in [usage](docs/usage.md). Hardware decision evidence lives in
[choosing hardware](docs/choosing-hardware.md). Bounded workflow and proof
contracts live in [workload evidence](docs/workload-evidence.md). Statistical
methods live in [statistics](docs/statistics.md).

## Status

| Horizon | Release | Outcome |
|---|---|---|
| Shipped | 0.9.8 | Output that fits the terminal, and verdicts the renderer can lay out |
| Shipped | 0.9.9 | Evidence correctness, tool-channel behavior, internal decomposition, and the native matrix |
| Shipped | 0.9.10 | Release and installer polish, then the first renderer-neutral explanation slice |
| Shipped | 0.9.11 | Distinct latency states and exact-context runtime allocation attribution |
| Shipped | 0.9.12 | Public Windows self-update completion and an end-to-end replacement gate |
| Shipped | 0.10.0 | Decision specifications, typed context and configuration experiments, fresh confirmation, and the first bounded validated-work contract |
| Shipped | 0.10.1 | Lowercase product language, a wide master-detail Board, exact uncertainty tokens, and README product photography from the real renderer |
| Shipped | 0.10.3 | Centralized diagnosis presentation, direct prefill-slower-phase diagnosis, runtime artifact identity, wide master-detail history, and decision-relative explanations |
| Shipped | 0.10.4 | Private discovery inbox, portable evidence skill, sealed workflow contract, typed proof classes, timing partitions and receipt privacy fixes |
| Shipped | 0.10.5 | Personal role screening with quality floors and uncertainty-aware preferences, canonical evidence attachments, and read-only cleanup planning |
| Shipped | 0.10.6 | Fresh role confirmation, explicit selection and validated rollback, runtime and memory preflight, and read-only MCP role tools |
| Shipped | 0.10.7 | Bounded immutable HF file metadata resolution, dependency gaps and private receipts without weight downloads |
| Shipped | 0.10.8 | Private source attachments, explicit receipt selection and source-aware investigation plans with unmeasured fit and quality |
| Shipped | 0.10.9 | Bounded local artifact observations, explicit file mappings and source hash comparisons without runtime promotion |
| Shipped | 0.10.10 | Official MCP SDK binary acceptance and Ollama remote-provenance checks before local experiments |
| Shipped | 0.10.11 | Bounded auto fitting with an explicit shortlist, owned Windows runtime, resource gates, quality-first comparison and fresh confirmation; a consistent terminal identity |
| Shipped | 0.10.12 | Read-only MCP selection status for managed incumbents, bounded local path resolution and expanded official SDK acceptance |
| Shipped | 0.10.13 | A collectable context-quality scorecard, plus lock, interrupt and evidence corrections |
| Shipped | 0.10.14 | Context-quality HTML and TUI surfaces, ordered source screening, complete-header component projections, runtime provenance and current MCP package validation |
| Shipped | 0.10.15 | Source screening persistence, 1-command installer onboarding, usable-context role scorecards, runtime support profiles, component & download plans, boolean recurrent projections, generalized workflow evidence, and serving concurrency experiments |
| Shipped | 0.11.0 | Owned fitting collects and freshly confirms the document-context scorecard. The pinned pi-workspace session seals an independent file receipt. Live oversized-prompt, Pi-process, and native local-model checks remain open. |
| Shipped | 0.11.1 | Workload plain text keeps the sealed contract in the header and inside the terminal width. Auto status reads a sealed document schedule from its sibling store. |
| Shipped | 0.11.2 | Guided fitting previews fixed requirements and task definitions, reuses run or owned auto collection, and keeps endpoint assessments unresolved. Checked byte conversion, endpoint identity, private check diagnoses and exact-context memory probes. |
| Shipped | 0.11.3 | A read-only Omarchy Quattro bar widget over sealed role and analysis evidence, installed and removed only by `fitr desktop`, with a confirmed local-only benchmark gate. Session acceptance on a running Omarchy shell remains open. |
| Shipped | 0.11.4 | Listener evidence, scan order, boundary probes, and Linux execution corrections. A sandbox that does not start is an error. |
| Shipped | 0.11.5 | Configuration provenance, an uncertified reasoning-effort comparison, cleanup that scans again and does not delete, a named missing sandbox, and a recorded external-reference pack that does not launch a harness. Live oversized-prompt, Pi-process, native local-model, overnight sizing, and Omarchy session checks remain open. |
| Shipped | 0.11.6 | Records the partial Omarchy 4.0.5 session of the published 0.11.5 binary, and the embedded plugin readme points at that record. The bar chip is one state word and hides when no role is stored. The panel keeps the model, the gaps, and the next action. The 0.11.5 session was not repeated as a measurement of this binary. After publication, this binary showed the short chip on Omarchy 4.0.5. A qualified selection and an allowlisted click remain open. |
| Shipped | 0.11.7 | Scoring policy v9 stores a coding extraction miss as INCONCLUSIVE. The plain column prints INCL. A trial that never started stays SKIP. A sealed policy v8 card keeps the SKIP tag. The official MCP SDK job runs on CPython 3.15.0, and mcp stays at 2.2.0. The live oversized-prompt, Pi-process, native local-model, overnight, qualified-selection, and allowlisted-click checks remain open. |
| Shipped | 0.11.8 | New pi-workspace plans seal fitr.pi-preservation.v1 and read the corrected port from the task file. Historical plans keep six checks. Token conditions are a separate unsubmitted receipt, fitr.context-token-account.v2. The live oversized-prompt, Pi-process, native local-model, overnight, qualified-selection, and allowlisted-click checks remain open. |
| Shipped | 0.11.9 | Recognizes the exact llama.cpp overflow sentence that Ollama 0.40.4 returns, so that refusal is context_limit. One Go-template run on Ollama 0.40.4 kept window 2048 and reserve 128, and the 8192-byte tier was context_limit. The module and CI toolchain are Go 1.27.3 after GO-2026-6809. The Jinja half, the Pi process, the native local-model check, overnight sizing, qualified selection, and an allowlisted click remain open. |
| Shipped | 0.11.10 | Retains the first 2048 bytes of Qwen3.5-0.8B.Q4_K_M.gguf from Khide/Qwen3.5-0.8B-Beam-ToolRouter-GGUF commit 22be680375651abdd30f4b771b7908a84cba5771. The boolean array matches llama.cpp 4a89937354190cef5a97baf8eeb17336105eb72d: 18 recurrent decoder layers, 6 full-attention decoder layers, and one non-recurrent prediction slot. Fixed state is 20201472 bytes and stays constant as context grows. Source screening of the truncated prefix stays unresolved. The prediction-slot KV tensor, sequence planes, and a measured resident total stay outside the projection. The Jinja half, the Pi process, the native local-model check, overnight sizing, qualified selection, and an allowlisted click remain open. |
| Shipped | 0.11.11 | Seals `fitr experiment modelset` for an ordered set and derives an unresolved report with `co_resident` false. One Ollama process-list body is not one observation: membership is copied under a lock that is then released, and each runner's bytes are read afterward. A sum of isolated sizes, llama-server props, an unpinned router body, an empty OpenAI list, and a sleeping row do not establish co-residency. The command does not contact a runtime, and the result does not enter the single-model Board. The simultaneous observation, spill and eviction receipt, and exact-context OTHER remain open. Rows 7 and 8 stay open. `fitr suggest` names the library tags checked on 2026-11-12 (qwen3.5 at 2b, 9b and 27b, qwen3:8b, gemma4:e4b, gemma4:26b, gpt-oss:20b, qwen3-coder:30b). A review date more than 45 days old prints that age and does not search. Weight fit stays the registry manifest against the same budget. The module and CI toolchain are Go 1.27.4 after GO-2026-6859 in net/http. The release workflow now uses 1.27.4. |
| Shipped | 0.11.12 | Keeps llama-server `/props` readable when `chat_template_caps` contains a non-boolean value. llama.cpp b12359, the binary release of v1.0.0 commit b1b770d, writes `reasoning_effort_levels` as a string array beside the boolean flags. Native acceptance uses that build. A coding pass or fail is stored only when the sealed execution policy is bubblewrap isolation and each scoreable observation has a validating verifier receipt. A disabled or unsafe count stays rejected. A mistyped command or flag is a usage notice and is not sent to a runtime. Guided plan approval holds the fitting lease and does not start from a stale preview. `opentelemetry-api` is 1.45.2. No dependency was added. Rows 7 and 8, the simultaneous observation, spill and eviction proof, and exact-context OTHER stay open. The Jinja half, the Pi process, and the native local-model check remain open. |
| Shipped | 0.11.13 | Shows recovered tool results beside an accepted workload outcome. New plans seal `fitr.workload.analysis.v3`. A failed, malformed, or denied tool status is distinct from verifier rejection. Process counts, including explicit zeros, stay observations. Historical plans keep analysis v2. A GGUF that declares `num_loops`, `recurrent_kv_cache_mode`, or a scalar loop layer count is looped. The KV projection is withheld with reason `looped-architecture`. A missing key is not filled in. A wrong shape is unmeasured. The file count is not the serving configuration, and a publisher recommendation that the artifact does not carry stays unobserved. A serving loop count or cache mode enters the sealed manifest only when the runtime reported it or the run was started with it. llama.cpp b12359 does not report a loop count. Two sealed results at different loop counts or cache modes are different configurations. The optional loop experiment axis stays out. Rows 7 and 8, the simultaneous observation, spill and eviction proof, and exact-context OTHER stay open. The Jinja half, the Pi process, and the native local-model check remain open. |
| Shipped | 0.11.15 | Updates dependencies and test tooling, names the MCP role tools and their role parameter, and fixes Windows fixture listener identity under a Python venv. Releases verify the completed run results for the exact main commit. Python patch changes keep stable protected check names. Linux and macOS native acceptance and the Windows tagged-binary loop passed. See the [release receipt](docs/release-acceptance.md#01115-release-receipt). |
| Shipped | 0.11.16 | Gives empty inventory an endpoint-specific next action and documents a shared-memory shortlist and shell-first agent workflow. Linux, macOS and Windows live checks passed. See the [release receipt](docs/release-acceptance.md#01116-release-receipt). |
| Shipped | 0.11.18 | Withholds conventional KV estimates for latent and indexed attention and requires the saved confirmation when reporting a winning fitting. See the [release receipt](docs/release-acceptance.md#01118-release-receipt). |
| Shipped | 0.11.19 | Shows the loaded llama-server router's model, context, and compute allocations by pool. Windows Vulkan acceptance distinguished the allocation across slots from the per-slot context. See the [release receipt](docs/release-acceptance.md#01119-release-receipt). |
| Shipped | 0.11.20 | Preserves verified CUDA provenance through owned fitting and reads exact router memory fields. A real Windows two-model fitting completed without a qualified candidate. See the [release receipt](docs/release-acceptance.md#01120-release-receipt). |
| Shipped | 0.11.27 | Wires record-pair `fitr discover requalify --prior ... --current ...` (with optional claims and mode `0600` output), 2x2 model-by-harness published-scores readback refusing mixed protocols, offline response-bound model-version identity fixtures, workload context diagnostic evidence and Dec 2 harness binding fields (`omitempty` preserving historical signed bytes), `fitr experiment context --target-tokens ... --plan-out` / `--evaluate` for `fitr.context-token-account.v2`, external-reference depth-specific prefill sizing / `resolved_did_not_stop` / Unix-socket relay validation, and connected tailor missing/insufficient document sibling regressions on Go 1.27.5 with zero new Go dependencies. Native 64000/128000/250000 token-accounted targets, Jinja oversized-prompt refusal, live Pi process, overnight external-reference sizing, positive native owned-fitting confirmation, and Omarchy qualified-selection/click checks remain open. |
| Prepared | 0.11.28 | Fixes Linux owned-runtime supervision, layout, and environment isolation (`#185`: single OS-thread-locked `cmd.Start`/`cmd.Wait` avoiding Go `#27505` `Pdeathsig` premature kills and double-`Wait` races, `<dir>/lib/ollama` plus sibling `../lib/ollama` and `.so`/`.so.*` hashing while keeping Windows `LibrariesSHA256` frozen, ambient `HOME`/`LD_LIBRARY_PATH` stripping, and Linux `-race` mock-binary integration tests), adds daily Dependabot discovery for `github-actions`, `gomod`, and `/reference-python` `pip` (`#179`, without `GITHUB_TOKEN` auto-merge), updates existing `golang.org/x/*` dependencies, `govulncheck` v1.11.0, `golangci-lint` v2.16.0, and Python CI pins (`3.14.11`, `3.15.3`), and aligns owned-runtime documentation and release receipt links. Live Linux Ollama hardware acceptance, native 64000/128000/250000 token-accounted targets, Jinja oversized-prompt refusal, live Pi process, overnight external-reference sizing, positive native owned-fitting confirmation, and Omarchy qualified-selection/click checks remain open. |
| Now | 0.11 | Rows 7 and 8 stay open for those live checks. The model-set simultaneous observation, spill and eviction receipt, and exact-context OTHER stay open. A derived requalification report on main names the claims a changed installation leaves stale. `fitr discover requalify` prints that report from an operator-supplied document or two sealed run records without reading the host. Source-claim extraction, an owned download, and binding a listening daemon remain open. See [discovery](docs/discovery.md). The configuration account names the reading on each present start-time knob. A listener-environment copy is not a restore source. fitr does not restore a value. |
| Then | 1.0 | A clean-machine, evidence-backed local decision system with native acceptance |
| Later | Trust C | Stronger confinement, release provenance, and calibrated profile provenance |
| Later | Discovery and disk ownership | Research citations and a pull-ownership record, then a non-ranked catalog. A delete path waits on that record. Download plans, screening, and runtime profiles already ship. |

Progress is counted in releases, not dates. The immediate build order is a
dependency order, not a schedule. Each pre-1.0 release below states its own
exit criterion. 1.0 ships when those criteria are met and not before: the
point of the version is that it is trustworthy, not that it is reached.

The Omarchy bar shipped in 0.11.3 is a read-only projection beside those
surfaces. It does not close rows 7 through 12, it is not in the build order
below, and it is not the native desktop application in the interface
direction. A session of the published 0.11.5 binary on Omarchy 4.0.5
recorded empty, unresolved, and unavailable panel states and the theme
urgent colour. 0.11.6 writes that session down and keeps the bar chip to
one state word. After publication, that binary showed the short chip on
the same host. A rendered qualified selection and an allowlisted
benchmark click remain open. See [the Omarchy bar](docs/omarchy.md).

Linux AMD APU capacity now distinguishes a positively identified GTT mapping
limit from the BIOS VRAM carve-out and a safe model budget. Historical evidence
keeps its exact comparison keys. Kernel counter observations and fixture gates
do not close native Phoenix/ROCm model-loading or performance acceptance.

## Immediate build order

### Delivery waves

Land one bounded change at a time, then check the exact merged revision before
starting the next wave. Record fixture coverage separately from native
measurements. A release follows a useful shipped checkpoint with its own
tagged and native checks.

| Wave | Work | Exit evidence |
| --- | --- | --- |
| CLI clarity | [#167](https://github.com/blisspixel/fitr/issues/167), [#168](https://github.com/blisspixel/fitr/issues/168) | One explicit GiB unit in advise, preserved JSON values and flag names, and help that distinguishes inventory from named advice. |
| Shared staging | [#172](https://github.com/blisspixel/fitr/issues/172), [#174](https://github.com/blisspixel/fitr/issues/174), then the staging portions of [#149](https://github.com/blisspixel/fitr/issues/149) | Reproduce counter windows on the pinned engine, finish warm-up before evaluation, then qualify one direct GPU endpoint with client timing and a verifier. See [team endpoint qualification](#team-endpoint-qualification). |
| Runtime and memory provenance | [#143](https://github.com/blisspixel/fitr/issues/143), [#144](https://github.com/blisspixel/fitr/issues/144), [#145](https://github.com/blisspixel/fitr/issues/145), [#146](https://github.com/blisspixel/fitr/issues/146), [#148](https://github.com/blisspixel/fitr/issues/148) | Establish runtime/build, device pool and loaded-worker identity first. Validate allocation, residency and paging independently on the hardware and runtime used for each claim. |
| Confirmed workload and long context | [#53](https://github.com/blisspixel/fitr/issues/53), [#52](https://github.com/blisspixel/fitr/issues/52), [#147](https://github.com/blisspixel/fitr/issues/147), [#150](https://github.com/blisspixel/fitr/issues/150), [#38](https://github.com/blisspixel/fitr/issues/38) | Confirm one real qualifying winner and keep effective-token and outcome evidence together. Add depth, tool behavior and external reference cases behind independent verifiers. |
| Guided workflow and host acceptance | [#2](https://github.com/blisspixel/fitr/issues/2), [#3](https://github.com/blisspixel/fitr/issues/3), [#27](https://github.com/blisspixel/fitr/issues/27), [#88](https://github.com/blisspixel/fitr/issues/88) | Live first-run and named-host receipts precede broader claims. Ownership evidence precedes any cleanup action that changes disk state. |

Release trust runs alongside these waves. [#155](https://github.com/blisspixel/fitr/issues/155)
needs verified signing and rotation policy. [#151](https://github.com/blisspixel/fitr/issues/151)
needs vendor classification of the historic sample. Checksums and current
Defender scans remain separate release observations.

0.10.0 establishes the decision substrate and three demanding vertical probes:
context treatment, configuration choice with fresh confirmation, and bounded
validated work. The work below deepens that center rather than adding parallel
evidence paths.

| Order | State | Build next | Why it comes next |
|---:|---|---|---|
| 1 | complete | Versioned capacity policy and pre-observation prediction receipts | FIT now distinguishes addressable capacity, current availability, operator reserve, component projection, observed allocation, and safe headroom. The original policy and projection are sealed before allocation. |
| 2 | complete | One central analysis and decision path across CLI, TUI, HTML, and JSON | Every surface must explain the same claim, gap, support class, and next evidence action. This prevents seven product layers from becoming seven adjacent systems. |
| 3 | complete | Decision-relative master-detail views and `why not?` explanations | Evidence volume now exceeds what a flat Board can communicate. The selected workload should promote the relevant requirements while detail remains available without inventing a global score. |
| 4 | complete | Generalized validated-work receipts and explicit evidence classes | Multi-attempt, approval, escalation, human wait, compaction, and external protocol receipts are sealed with explicit evidence classes and partitioned timing. |
| 5 | complete | Source ideas into a personal role library and bounded fitting | Source receipts, screening policies, runtime support profiles, component plans, boolean recurrent projections, and owned download plans (`fitr.discovery.download-plan.v1`) with bounded artifact mappings (`artifact.Spec`) are explicit before local execution. See [source resolution](docs/source-resolution.md), [auto mode](docs/auto-mode.md) and [roles](docs/roles.md). |
| 6 | complete | Serving concurrency experiments | Client queueing sits beside dispatch-to-completion time. A preflight slot count checks configured capacity where the runtime exposes it. Warmup is excluded, and p95 needs at least 20 samples. The result stays out of the single-model Board. |
| 7 | now | Collect and freshly confirm the document-context scorecard inside the owned fitting | Owned fitting seals one document schedule for every candidate, collects it beside the battery, and confirms the byte floor from a fresh plan. A battery record alone cannot clear the floor. `fitr role confirm` still does not collect the pack. One Go-template run on Ollama 0.40.4 recorded the oversized tier as context_limit without lowering the window or reserve. The Jinja half of that check is still open. |
| 8 | now | One pinned local model-plus-harness workflow | `fitr experiment workload --workflow pi-workspace` seals `fitr.pi-session.v1`. One request budget funds the ordinary cap, both split-compaction summaries, and the reopen turn. The independent file verifier accepts a trial only from the files, the summary digests, and a reopened checkpoint. A new plan also seals `fitr.pi-preservation.v1`: the file must carry the corrected port and the unresolved recall, and the context action must be the sealed model-generated summary. A historical plan keeps the six-check contract. A summary that names the port is not the file check. A blank summary stays missing. A fake provider cannot establish coverage or a rate. The schedule was checked against `@earendil-works/pi-coding-agent` 0.85.1 at `d981de1229ef899957bbe968bc8dcda02a21f477`; this process does not launch Pi. A Harbor reward is not this receipt. A recorded Pi process and a recorded native local-model trial remain open. Coverage and validated-outcome soak both wait on this receipt. |
| 9 | next | Model-set experiment | `fitr experiment modelset` seals `fitr.experiment.modelset.plan.v1` for an ordered set and derives an unresolved report. One model's concurrency is not co-residency. An Ollama process list cannot discharge it: membership is copied under a lock that is then released, and each runner's bytes are read afterward. A llama-server router response stays a candidate until that response is shown to be one observation of membership and bytes together. The simultaneous observation, spill and eviction receipt, and exact-context `OTHER` remain open. |
| 10 | next | Soak | Speed drift is a trajectory of ordered windows. Validated-outcome drift waits until the workflow from step 8 is part of the experiment. Throughput alone has stayed healthy in a run whose tool calls collapsed. |
| 11 | then | Declared workload coverage for that one workflow | Say whether the configuration is proven, unproven, blocked, inconclusive, or capacity-limited, and what still needs a fallback. This is the COVERAGE layer in the 1.0 acceptance outcome. |
| 12 | then | Clean-machine acceptance and the 1.0 candidate | Windows, macOS, and Linux installs of the core loop, including the workload and coverage contracts that have graduated. Open experiment commands need not all graduate. |

Automatic selection must pass programmatic resource preflight and a separate
role quality floor. Speed cannot compensate for failed task outcomes. A
smaller model or quantization is a new candidate, not an automatic quality
equivalent. Preserve `no-qualified-candidate` when none earns the role, and
evaluate retries, human corrections and verified completion cost before
throughput. The bounded auto-mode contract is in [discovery](docs/discovery.md).

Fit keeps today's behavioral screening. Extended fit adds the document
scorecard and one named harness scorecard, each independently verified.
Preference weights apply only after every floor passes. Compaction and restart
must preserve decisions, constraints, and completed effects under external
verification. The [personal fitting design](docs/personal-fitting.md) separates
that measurement from today's runtime-window requirement. `fitr tailor` is a
front door over the current auto and run paths. With no subcommand it asks
for what the machine cannot observe and starts inference only after the
sealed plan is approved. A pipe or `--display json` does not read stdin.
Owned launch supports Windows and Linux and is refused on unsupported operating
systems before a session is prepared (CI verifies Linux owned launch with
mock-binary race tests; live Linux Ollama hardware acceptance remains open).
It seals one plan and does
not close the live checks in rows 7 and 8. Endpoint recommendation projection
still leaves measured facts unresolved. The
[context task foundation](docs/context-quality.md) already supplies the document pack, the verifier, the sealed phase, and `fitr run --context-tiers`.
A model served by Ollama's MLX runner is refused, because that runner silently
reduces the output reserve the qualification rests on. The
[host compatibility matrix](docs/agent-interop.md) records current protocol
gaps before any named-harness support is claimed.

### Where the older open boxes wait

Unchecked boxes in the 0.10 and 0.11 sections below are not a second queue.
A checked box shipped. An unchecked box waits in this order:

| Wait until | Open contract |
|---|---|
| Step 7's exit check | An oversized document prompt is refused without shrinking the document, window, or output reserve, on both a legacy Go template and a Jinja template. |
| Step 8's exit check | A recorded trial through the pinned Pi process, and a recorded native local-model trial of `pi-workspace`. The in-process adapter does not discharge either. |
| Before another configuration search | The confirmation preflight, the sealed context-point permutation, the uncached-timing seal, the start-time knob contract, and the configuration account are in. A value is measured, declared by the artifact, or a runtime default nobody chose. An unread runtime, a historical record, and this process's environment are not measurements, and a sampler default is not filled in. The account is not a ranking. A start-time difference is a restart boundary and needs a fresh measurement from a process started with the new value. fitr does not restart the server. Request knobs, including num_ctx, are not that boundary. A nonzero cached-token count fails a prefill or loaded-TTFT claim; unknown cache stays unproven. A confirmation still measures each candidate as one block, so thermal drift can still load onto one candidate. A ranked-alternative margin waits until the native chat schema in use actually returns one. Ollama's OpenAI-compatible route documents logprobs as unsupported. Perplexity and true KL stay refused. |
| After step 8 | Further checkpoint, resume, and bounded-authority prototypes. They generalize the one harness workflow. Arbitrary executable tasks stay SKIP until Trust C. |
| Step 9 | The model-set projection. Exact-context `OTHER` is learned from matched allocation receipts and is never a guessed percentage. |
| Beside the fitting, before any server restart | Read-only tune steps: listener inspection and per-key configuration provenance are in. Next is an ownership report, then `--no-mutate`, then `tune --scratch` on a fitr-owned instance. |
| After a measured candidate can be promoted | Source-claim extraction, a research citation that cannot become a floor, a pull-ownership record written before any fetch, then a non-ranked catalog. The deleter waits on that record. See [keeping a machine current](#later-keeping-a-machine-current). |
| After the fixed-configuration tailor path | An optional local decision assistant. It may explain tradeoffs among options the plan already declared, ask which constraint the operator wants to change, or draft a finite search the operator approves. It is not a requirement. It does not close rows 7 and 8, and it does not enter rows 9 through 12. A suggestion is not a verdict, not fresh confirmation, and not a measurement. It cannot certify a winner, rewrite the sealed goal, walk context downward, or change the user's serving runtime. Component arithmetic still stands with no model in the loop. Shipping it needs its own receipt: why each drafted option was offered, which constraints stayed mandatory, and which operator approval changed a constraint. This is separate from the discovery small-model assist below. |
| After 1.0 | Trust C confinement, release signing, and calibrated profile provenance. |
| When its own receipt exists | Intervention-supported limiter diagnoses, scoring fitr's own capacity predictions, stable selectors before `compare --ctx`, a device requirement brief, and resolved llama.cpp offload evidence. None of these enters a verdict early, and none jumps the fitting queue. |

Tracked implementation work: [quality-first role library](https://github.com/blisspixel/fitr/issues/1),
[bounded auto mode](https://github.com/blisspixel/fitr/issues/2), and
[MCP, A2A and harness adapters](https://github.com/blisspixel/fitr/issues/3).
[Storage review and safe replacements](https://github.com/blisspixel/fitr/issues/4)
tracks dependency-aware cleanup beyond the read-only inventory in 0.10.5.
[Immutable source metadata](https://github.com/blisspixel/fitr/issues/5) and
[source attachments](https://github.com/blisspixel/fitr/issues/6) track the first
steps from an idea to an exact artifact investigation.
[Serving-runtime configuration provenance](https://github.com/blisspixel/fitr/issues/10)
tracks binding runtime configuration to the process listening on the measured
endpoint. New runs already refuse ranking when that configuration is unobserved;
historical records keep their original key.

Optional OpenRouter validation can develop adversarial cases and grader
calibration alongside this sequence. It remains experiment-scoped, explicitly
invoked, spending-capped, and outside the local FIT and PERFORMANCE trust
boundary. Normal use, offline tests, CI, and releases never depend on it.

- [ ] Extend the document scorecard with opt-in, token-accounted long-context
      qualification. The versioned receipt `fitr.context-token-account.v1` is
      in code and refuses to read a 64 KiB pack, or the label 64K, as 64000
      usable-input tokens. `fitr.context-token-account.v2` seals
      matched-condition identity in code and is not submitted to a runtime.
      It does not record a 64000, 128000 or 250000 result. No native target
      has been recorded, so this row stays open. The current 2--64 KiB byte tiers and fixed 128-token output
      reserve do not establish usable context near a large operating window.
      Seal the exact artifact, quant, runtime build, endpoint and applicable
      tokenizer or native accounting source; include system/tool overhead and
      an explicit output reserve. Keep declared, runtime-reported, enforced and
      demonstrated usable context separate. Reuse capacity policy and allocation
      receipts, with time, request and resource bounds fixed before collection.
      Untested lengths and missing accounting stay unresolved; never shrink the
      payload, window or reserve, or substitute a route to obtain a pass.
      Build on [boundary probes](https://github.com/blisspixel/fitr/issues/16)
      and keep [named-harness qualification](https://github.com/blisspixel/fitr/issues/3)
      separate from the document scorecard.

### Work waves reviewed December 4, 2026

Use a clean-machine journey to accept the hardware-facing work. Start with
an accelerator the owner just installed, then get from inventory to a
measured workload decision with one clear action at each step. Exercise a
discrete GPU, a Linux GB10, and a Linux AMD APU. Keep DGX Station / GB300
separate until the selected runtime and resource domain are observed. Record
the actual route from a missing runtime or empty model store through the
first result and a comparison at a declared workload. Include a wrong
endpoint, CPU placement, unavailable capacity, and an identity refusal.
Measure both elapsed time and the setup steps people must take. No purchase
or hardware ranking follows from this acceptance.

This groups the open tracker while preserving the exit criteria above. Each
wave lands in small verified changes and returns to one clean main.

Start each hardware journey with the user's actual decision. Record which
artifact and context they want to try, how they identified their available
memory, what measurement they ran, and whether the result changed their next
command. At each unresolved step, check that the command explains what evidence
to collect next. Carry forward the source citation, exact artifact identity,
role requirements, and local evidence from the shortlist to confirmation.

| Wave | Work grouped together | Exit evidence |
|---|---|---|
| 0: restore release readiness | [#134](https://github.com/blisspixel/fitr/issues/134) completed the cold/warm comparison and kept the measured job budgets. MCP guidance [#141](https://github.com/blisspixel/fitr/issues/141) and playtest [#142](https://github.com/blisspixel/fitr/issues/142) are closed. The historical Windows Defender detection [#151](https://github.com/blisspixel/fitr/issues/151) still needs vendor determination. | Exact-source lint, tests, aggregate coverage at least 80%, full CI, and official SDK against the candidate and actual plugin configuration. The historical detection needs its own vendor receipt. |
| 1: explain the confirmed fitting | Finish [#53](https://github.com/blisspixel/fitr/issues/53) using the validated confirmation winner and exact role floors. Reuse the change-impact report in [#2](https://github.com/blisspixel/fitr/issues/2). | Connected two-artifact regressions, unsuccessful and changed confirmation refusals, sibling-pack and numeric-floor checks, then native owned-fitting readback before journey acceptance. Losing candidates remain comparison detail. |
| 2: bind the running configuration | Bind listener argv and MoE/load-mode settings in [#148](https://github.com/blisspixel/fitr/issues/148), then check build expectations from [#149](https://github.com/blisspixel/fitr/issues/149). | Bounded listener-bound reads, version-pinned upstream option aliases, conflict/absence handling, digest-bound draft/template identity, start-boundary and historical-key fixtures. Missing counters cannot become speculative acceptance. |
| 3: establish the memory account | Implement shared-pool availability [#144](https://github.com/blisspixel/fitr/issues/144), process observations [#143](https://github.com/blisspixel/fitr/issues/143), runtime-buffer parsing and unsizable architectures [#145](https://github.com/blisspixel/fitr/issues/145), then paging evidence [#146](https://github.com/blisspixel/fitr/issues/146). | Procfs/sysfs and recorded-log fixtures, overflow and malformed-input fuzzing, exact-context and contamination refusals, and a native AMD APU receipt. Keep adapter-wide counters, process bytes, buffer declarations, post-load residency and phase peaks separate. |
| 4: measure depth and behavior under load | Share content identity and token accounting between depth performance [#147](https://github.com/blisspixel/fitr/issues/147), usable-context qualification [#52](https://github.com/blisspixel/fitr/issues/52), and prefixed tool families [#150](https://github.com/blisspixel/fitr/issues/150). Add exact-string and injection families with independent grader self-tests. | Sealed overhead/reserve and token targets, private content digests, enforced-context refusal, cache-state evidence, explicit projected-time skips, and separate short/prefixed cells. Speed at depth does not certify task quality at depth. |
| 5: confirm without order bias | Counterbalanced paired experiments and confirmation ordering [#149](https://github.com/blisspixel/fitr/issues/149), after configuration and depth identity are available. | Fixture second-run slowdown disappears under the sealed schedule; a real paired effect remains; underpowered, order-sensitive and overlapping results stay unresolved. Historical schedules replay unchanged. Two resident endpoints need explicit contamination handling. |
| 6: earn native workflow acceptance | Complete the Jinja refusal check, pinned Pi process and repeated state-preservation checks [#3](https://github.com/blisspixel/fitr/issues/3), overnight sizing [#38](https://github.com/blisspixel/fitr/issues/38), and qualified Omarchy selection/click [#27](https://github.com/blisspixel/fitr/issues/27). Then resume model-set, soak and coverage in rows 9--12. | Separate native receipts in release acceptance for each actual platform, runtime and named process. Fixtures cannot close hardware or named-host acceptance. Streamable HTTP and A2A remain separately scoped work under #3. |

When implementing wave 3, reconcile the proposed formulas with the evidence
contract. Subtracting a baseline taken after a model was loaded cannot recover
its full resident allocation. Adding independent peaks can overstate a
simultaneous footprint; host and GPU accounting may overlap. Adapter-wide GTT
cannot be assigned to one PID from a quiet-looking sample alone. File size
above a pool proves a capacity gap, not actual paging; zero page-fault or I/O
deltas do not prove residency. Retain unknown states until the observation
supports a stronger claim. The [kernel procfs contract](https://docs.kernel.org/filesystems/proc.html)
and [AMDGPU counter definitions](https://docs.kernel.org/gpu/amdgpu/driver-misc.html)
were reviewed December 2; per-process identity and counter scope still require
fixtures and native validation. Pin the exact implementation revision when
borrowing names, rather than treating current master as an accepted runtime.

For [#145](https://github.com/blisspixel/fitr/issues/145), prefer the structured
router allocation when present. Implement a bounded explicitly supplied
log read for single-model servers and failed launches. Bind each parsed
section to one startup, and exercise a fit preview followed by the actual
load of the same model. The preview can report zero-sized buffers. Keep
allocation phase, total allocation context, and per-slot context distinct.
Reconcile components only when placement and buffer definitions agree.

For [#143](https://github.com/blisspixel/fitr/issues/143) and
[#144](https://github.com/blisspixel/fitr/issues/144), use the
[Linux DRM client accounting contract](https://kernel.org/doc/html/v6.19-rc3/gpu/drm-usage-stats.html)
to deduplicate DRM clients before interpreting per-process GTT. Record
process identity, adapter identity, measurement interval, and whether
the driver distinguishes resident and shared bytes. Cross-check a native
AMD APU against the [AMD SMI documented counters](https://rocmdocs.amd.com/projects/amdsmi/en/latest/how-to/amdsmi-cli-tool.html).
Use scoped observations for paging experiments in
[#146](https://github.com/blisspixel/fitr/issues/146) only after they can
distinguish warm mappings from repeated backing-file activity.

For [#148](https://github.com/blisspixel/fitr/issues/148), inspect the
router's loaded worker separately from its parent before assigning start-time
settings. The listing can expose paths and full launch arguments. Export only
allowlisted, typed settings and bind draft identity independently. Keep
cache precision and speculative mode fixed when first validating the
counterbalanced comparisons in [#149](https://github.com/blisspixel/fitr/issues/149).

On December 4, [llama.cpp v1.1.1](https://github.com/ggml-org/llama.cpp/releases/tag/v1.1.1)
listed new architecture support and fixes to shared sliding-window attention
and quantized cache scheduling. Recheck the exact build and model after
upgrading. Use the upstream [fit-params log](https://github.com/ggml-org/llama.cpp/blob/1579b02545274244eb159d204218d8dfab37baf0/common/fit.cpp)
to verify the aggregate GPU estimate before comparing per-pool figures.
For depth testing, use [llama-bench's prefilled-depth axis](https://github.com/ggml-org/llama.cpp/blob/1579b02545274244eb159d204218d8dfab37baf0/tools/llama-bench/README.md)
as a control. Seal real content, cache state and output reserve separately.
For serving load, [vLLM's serving benchmark](https://docs.vllm.ai/en/latest/cli/bench/serve/)
offers a useful reference for latency percentiles, independently timed probe
traffic and latency-qualified goodput. Keep that last count separate from
fitr's independently verified work and report whether cache reuse was observed.

The next changes can land independently:

1. For #53, extend the existing sealed two-artifact regression with an
   insufficient or missing document sibling and a changed configuration.
   Walk a native fitting through fresh confirmation, then reopen it and check
   that the explanation and exact role floors agree with the saved evidence.
   The 0.11.20 Windows fitting exercised real exploration and conservative
   readback. A native positive confirmation still needs a qualifying workload.
2. For #148, first bind one bounded argv read to a stable Linux listener
   identity and parse an allowlist from the pinned upstream build. Its
   `b12774` option parser consumes separate argument values and refuses
   `--ctx-size=2048`. Treat option arity and precedence as pinned grammar.
   Preserve
   historical receipts, omit unknown arguments and local paths, and test
   aliases, repeated flags, env conflicts and listener replacement. Bind
   draft and template digests in a later change once the identity is proven.
   Add the MoE knobs only where the pinned build and a real observation justify
   their effect on comparison.
3. For #143 and the log path of #145, use source-backed fixture parsers and expose
   counter scope and units. Establish clean baseline, load and inference
   boundaries in a native receipt before combining observations. For #144
   require an AMD APU sample before reporting availability, and for #146
   require attributed paging evidence with a measured speed change before
   naming a cliff.
4. For #147, #52 and #150, first agree on one reusable token-accounted
   content condition. Add depth timing and exact-string grader tests as
   independently reviewable changes. Keep verifier outcomes paired by
   condition and seed, and defer native long-prefix tool runs until context
   accounting and reserve refusal work for that exact stack.

[#88](https://github.com/blisspixel/fitr/issues/88) remains behind a durable
pull-ownership record; none of these waves authorizes model deletion. Discovery
automation in #2 stays bounded by its existing research, download, measure and
adopt permissions. Each release contains only completed slices. Publish after
passing main CI and native acceptance for the exact version commit, verified
assets, and the release receipt; do not wait for every wave or call this 1.0.

## What the second machine changed

Running 0.9.6 on a second Windows box surfaced three defects, one of which
disabled the headline command:

| Defect | Consequence |
|---|---|
| `advise` sourced weight size from Ollama `/api/show`, which has no size field | Every Ollama model returned SKIP "model weights were not measured" while bare `fitr` printed that model's size on the same screen. The fit verdict was unavailable on the primary backend. |
| Windows GPU detection took the first enumerated video controller | A headset or remote-desktop virtual adapter outranked the real card. GPU name is part of the device fingerprint key, so evidence was sealed to the wrong device and would silently stop comparing when that adapter came or went. |
| The GPU probe used a PowerShell 7 flag | On Windows PowerShell 5.1 the probe failed silently and the GPU line vanished rather than reporting an unmeasured device. |

None were caught by CI, and none were visible on the development machine.
That is the finding that reshapes the plan below. Two conclusions:

**Acceptance is not a formality that follows the work; it is what finds the
work.** The previous claim that 1.0 functionality already existed and only
needed hardening was wrong on its own terms.

**The automated gates cannot see the product.** CI has no GPU and no serving
runtime, so it covers protocol and rendering logic thoroughly and covers the
decision loop not at all. The opt-in live smoke in `cmd/fitr/live_test.go`
exercises check machinery only -- it never calls advise, inventory, board, or
apply. A one-line live assertion that advise does not SKIP on an installed
model would have caught the first defect immediately.

A fourth item is a contract decision rather than a defect: an intermittent
transport error in the final battery step aborted a run and discarded every
completed measurement. It reproduced once and not on retry. Fixed in 0.9.8 by
retrying exactly the case that produced it: a chat reply carrying neither a
generation nor a terminal receipt.

## Pre-1.0 releases

The three milestones below were planned as separate releases. They were cut as
one, 0.9.7, because the work turned out to be a single thread: taking the
product to a machine that was not the development box, and fixing everything
that fell out of it. The headings are kept because the exit criteria are still
what the work has to be judged against.

### 0.9.7 - second-machine correctness [shipped]

- [x] Source advise weight size from the runtime model list, the same reading
      inventory already uses. Fit verdict and the context-fit table work on
      Ollama.
- [x] Select the GPU that serves inference: prefer the card `nvidia-smi`
      sized, then the largest adapter. Virtual displays no longer name the
      device fingerprint.
- [x] Parse both JSON shapes Windows PowerShell 5.1 emits, and keep an
      unmeasured device explicitly unmeasured instead of silently blank.
- [x] Bound the count knobs in user task files. A task file is user input
      whose parameters index fixed pools, and `~/.fitr/tasks` accepted one
      asking for a negative or impossible row count, then crashed generating
      it: a negative slice length, and a permutation sliced past its end. The
      count is now rejected at load with a diagnostic naming the field, the
      draw is bounded by its pool, and the float-to-int read is clamped rather
      than converted. The decode, validate and generate chain is a CI fuzz
      gate holding one invariant: whatever validation accepts, generation
      survives and can grade its own canonical answer.
- [x] Fuzz the GGUF metadata decoder and refuse unbelievable architecture.
      A GGUF header is the largest untrusted binary surface fitr has and had
      no fuzz target. Four million executions found a header whose dimensions
      wrapped the KV arithmetic negative, so bytes-per-token came out below
      zero, need came out below weights, and advise answered *compatible* for
      a model that does not fit -- with a negative GB figure printed beside
      the verdict. Implausible dimensions are now unmeasured, which routes to
      SKIP; the KV and parameter arithmetic is overflow-checked; and display
      rounding no longer converts an oversized float through int64. The
      decoder is a CI fuzz gate alongside the other three.
- [x] Stop re-probing inference placement after the battery. Placement is
      derived from the resident VRAM split, so it moves as an allocation
      changes; it is observed once while the model is resident for context
      verification and sealed into the v2 fingerprint and the comparability
      key. Overwriting the sealed value afterwards made the legacy and v2
      device fields disagree, and the manifest check then refused the save --
      a completed measurement discarded at the last step, on a machine where
      the split happened to move.
- [x] Extend the live smoke from check machinery to the whole documented loop,
      so a human with a runtime can prove inventory, advise, run, apply, and
      board in one command: `FITR_LIVE=<model> go test ./cmd/fitr -run TestLive`.
      It isolates `FITR_RESULTS`, treats a failed gate as a real answer, and
      was verified to fail when the advise defect is reintroduced.

Exit criterion: met. The three defects have regression tests, and the live
smoke fails if any documented command stops working against a real runtime.

### The acceptance path covers the product [shipped in 0.9.7]

The Windows acceptance row recorded a passing live loop while advise was
broken, because the recorded path never invoked advise. An acceptance path
that skips the command the README calls the fit verdict is not acceptance.

- [x] Redefine the acceptance path as every command in the README's everyday
      loop table, with the observed output recorded per row. The live smoke
      now walks inventory, advise, run, apply, board, doctor, diag, device,
      view, export, `top --snapshot` and compare, and asserts each produced
      its documented artifact rather than merely exiting zero. Export is held
      to being self-contained; compare skips loudly when no second model is
      named, because a skipped row that reads as green is the failure this
      test exists to prevent.
- [x] Record environment depth, not just operating system: shell and probe
      tooling version, serving-runtime version, GPU vendor, and driver. The
      PowerShell 5.1 defect is invisible in a matrix whose finest grain is
      "Windows", so `fitr device` now prints the interpreter its probes run
      through. It is display-only: Detect is on the path of every command and
      does not need another round-trip, and the sealed fingerprint does not
      need a field that cannot change a measurement.
- [x] Add a device-identity gate. Fingerprint errors are the worst failure
      class this product has, because they corrupt comparison silently and
      produce no error text. `IdentityConflicts` cross-checks the parts of a
      fingerprint that were derived independently -- the vendor tool that
      sized memory, the compute API the runtime reports, and the name of the
      card -- and says so before a run is sealed, and in `fitr device`. It
      fires only on contradiction, never on absence: unmeasured is a
      legitimate state and must not be dressed up as a fault.

Exit criterion: met for the automated path. A reviewer can read the live smoke
and see which commands ran and what each is required to produce. The native
matrix rows in [release acceptance](docs/release-acceptance.md) still need a
clean install on each operating system.

### Run resilience and backend breadth [shipped in 0.9.7, except the native matrix]

- [x] Decide and document the partial-evidence contract. **Resolved as
      fail-closed, stated out loud.** A fault mid-battery still abandons the
      whole run and saves nothing: the steps that already ran were measured
      under conditions that stopped holding, so keeping them would keep
      evidence collected on a machine that changed underneath. What was wrong
      was the silence. A late failure discarded a minute of completed work
      with nothing said about it, which is indistinguishable from the tool
      losing the result. The run now names the step that failed, says nothing
      was saved, and lists what was completed and thrown away.
- [x] Stop a slow probe from cancelling a measurement. Four device probes
      shared one five-second budget, and an empty CPU name is fatal:
      fingerprint v2 refuses to seal without it, so a run died with
      "fingerprint is missing CPU". A loaded machine is exactly when someone
      measures, and this was first seen failing repeatedly on a busy CI runner
      rather than reasoned about.
      Host facts cannot change while one process runs, and `Detect` is on the
      path of nearly every command -- a run calls it several times -- so each
      call was re-running the same subprocesses and re-rolling the same dice.
      They are now read once per process, the CPU probe retries on its own
      budget, and the diagnostic says a probe returned nothing and to try
      again rather than reading like broken hardware. Only successful readings
      are cached: one slow moment must not pin an empty value for the life of
      the process.
- [x] Retry the one transport fault that measures nothing. The intermittent
      "missing the terminal receipt" failure recurred during a measurement
      campaign and was captured: the server returns a reply that is not
      finished, carries tool calls, and has evaluated **zero tokens on either
      side**. Nothing was generated, so nothing was measured and nothing can
      be contaminated; the shape is not one a model can produce. That case,
      and only that case, is now asked again once. Anything with a token count
      above zero is a real partial generation and still stops the run on the
      first attempt, because a retry that hides a real fault is worse than a
      run that stops. It had cost three completed batteries, each minutes in.
- [x] Offer KV cache dtype as a remedy. The contract says every negative fit
      verdict carries a remedy, and `q8_0` halves KV bytes per element, which
      buys back context that `f16` spends. `advise` now prints it as a second
      `or` line on every low-memory and cache-bound incompatible verdict,
      names the knob per backend, stays silent when the cache is already
      quantized or the runtime exposes no knob, and says that the dtype is
      part of the device fingerprint so the result must be re-measured.
- [x] Complete a positive native run for llama-server and exercise the generic
      OpenAI-compatible route against the documented identity and context
      gates. The standard OpenAI schema cannot supply artifact identity, so
      that route remains usable for inventory and unrankable for evidence by
      design rather than becoming a false positive run.
- [x] Resolve every release-blocking defect found by the matrix while keeping
      cross-platform CI, race detector, vulnerability scan, fuzz smoke tests,
      distribution build, and installer syntax checks green.

Exit criterion: an interrupted or degraded run produces an interpretable
result, and all three backends have a native positive run.

### 0.9.8 - output that fits [shipped]

The scorecard drew a 78-column rule and then crossed it on 7 of 10 verdict
rows, the longest at 224 characters. `doctor` reached 286, the inventory 117,
`compare` 107, and `board` drew a 104-column rule around 123-column rows. On an
ordinary terminal the thing a reader looks at most wrapped into mush.

- [x] Give `Verdict` a structure. The width was the symptom; the cause was one
      string assembled in the scorer with `"; "` and `", "` joins, which a
      renderer can only print or truncate. `Measure`, `Gate`, `Detail` and
      `Note` are now separate, `Why` is composed from them so the persisted
      contract is unchanged, and results saved before the parts existed still
      render their explanation.
- [x] Compose every surface to a resolved width: `FITR_WIDTH`, then the
      terminal if it is narrower than 80, then 80. The terminal may narrow but
      never widen, so piped output is byte-identical to what was on screen.
      Nothing is truncated to fit; long text wraps under its own column.
- [x] Stop drawing sparklines the data does not support. They normalise to the
      series min and max, so a 0.4% wobble drew the same zigzag as a tenfold
      swing. Below a 5% relative spread there is no line, the ASCII ramp
      `.:-=+*#@` is gone because nobody can order it by height, and where a
      line does draw its own min and max sit on the row as the scale. The
      monitor had a second copy of the same two faults; it has the same fix.
- [x] Retry the transport case that discarded three completed batteries: a
      chat reply with neither a generation nor a terminal receipt.
- [x] Say what is free, not only what the card holds. A fit verdict computed
      against total memory answers a question nobody has: nobody uses a machine
      only for inference. This box reports 24.0 GB total with 0.7 GB free,
      because a compositor and six unrelated processes hold the rest, and
      advise was cheerfully certifying a 17.3 GB model at a 73216 window.
      The verdict is unchanged, because the card is still capable, and a
      caveat now names the gap. Free memory is display-only and never enters
      the comparability key: it moves minute to minute, and a volatile value
      in the key would put every run in a block of its own.
- [x] Correct the README's positioning line. "`llmfit` tells you what fits"
      stopped being true: `llmfit bench` measures on your own machine and
      `bench --share` feeds a hardware-keyed leaderboard. Verified against its
      own docs rather than from memory.

Guards, because measuring this was worth doing and nobody was doing it: a test
renders all eight demo surfaces and fails on any line past the width, a second
one renders them with implausibly long device names so the guard does not
depend on whose hardware runs it, and a third asserts the design doc names
every need the code does.

### 0.9.9 - tool calls in the tool channel, and the native matrix [shipped]

- [x] Measure tool calls where they actually happen. `tool_args` grades a JSON
      object written as text; it never populated the `tools` parameter and
      never looked at `message.tool_calls`, so the single most-reported local
      failure -- a well-formed call arriving in `content` with a normal stop
      reason -- was invisible to it. Four generated families now run through
      the real channel (`tool_call`, `tool_call_strict`, `tool_fanout`,
      `tool_irrelevance`) with a mechanical failure taxonomy, so the detail
      line distinguishes "buy a better model" from "your GGUF ships no PARSER
      directive".
- [x] Make `tool_restraint` interval-bearing. It rested on a single plumbing
      observation, which cannot carry an interval. Restraint under *change*
      stays a separate binary rather than being averaged in: a model that stops
      cleanly when a tool is withdrawn and one that keeps calling a dead tool
      are not the same model.
- [x] Stop abandoning a run over a fault in the last behavioural task. A
      transport fault inside the withdrawal loop now makes that task
      INCONCLUSIVE. The loop is self-contained -- its own conversation, its own
      workspace -- so a fault there cannot reach back into speed, memory or the
      check pools, which is the only thing that ever justified discarding a
      run. This closes the contract decision recorded above.
- [x] A model with no tool support is `n/a`, not a failure and not a fault.
      Runtimes signal it with a generic HTTP 400; reading that as transport
      discarded the whole battery for a model that is simply text-only.
- [x] Read candidate architecture fields without downloading the complete
      artifact. A 4 KiB HTTP range read recovered these GGUF fields --
      block_count, head counts, key and value length, context length, embedding
      length, and the MoE expert fields -- ahead of one artifact's vocabulary.
      Verified against a real 5 GB model: `arch=qwen3 layers=36
      kv_heads=8 ctx=40960` from 4,096 bytes, KV-ready.

      `ReadMetadata` discarded all of it, because an `io.ErrUnexpectedEOF` in
      the middle of the vocab array is the right answer for a local file and
      the wrong one for a deliberately bounded read. `ReadMetadataPrefix`
      returns what it decoded and distinguishes truncation from corruption,
      which is the distinction that keeps the two callers from sharing a
      failure mode. It is covered by the existing CI fuzz gate, which now
      exercises both entry points.

      This proved a partial observation, not that later keys cannot change
      the cache layout. Source projections now require complete metadata
      inside an explicit bounded prefix: 32 KiB by default, at most 8 MiB
      with `--header-bytes`, and no automatic escalation. The same fuzzed
      decoder serves both local files and source projections.
- [x] Remove the unsound adaptive verdict path from current runs. A second
      statistical audit found that the sequential Bernoulli process and the
      scorecard's clustered-family estimand did not match, and several specs
      share a family. Current runs use fixed, sealed denominators and the
      cluster-adjusted fixed-sample interval. Legacy Wald receipts remain
      readable only in display-only schema-5 history.
- [x] Freeze the statistical contract for any future adaptive mode before
      exposing it again. The estimand remains the current equal-spec pass
      probability, not an accidental equal-family average. Each complete round
      selects one spec uniformly within every family and weights that binary
      observation by the family's declared spec count. A two-sided mixture
      betting process is evaluated only at complete-round boundaries. Exact
      gates, weights, bet fractions, the maximum schedule, every terminal
      outcome, and the first crossing must be sealed and replayable. The full
      contract and references are in `docs/statistics.md`.
- [x] Keep adaptive sampling unavailable for 0.9.9. Reintroduction requires
      result schema 7, an adaptive-specific score path, exact-rational replay,
      boundary and mutation tests, and power and false-crossing simulations.
      Fixed `ClusteredWilson`, its dead-family rule, compare, and calibration
      must never consume optionally stopped evidence.
- [x] Bind inventory reuse to the model artifact without putting the digest in
      the device comparability key. Different models still share a board block,
      while a saved run is reusable only when the current runtime-bound digest
      matches. Replacing the bytes behind `:latest` produces STALE, never
      MEASURED.
- [x] Say what went stale. Artifact changes, missing verified identity, stored
      evidence integrity, contamination, and field-level fingerprint drift now
      have distinct explanations and the same direct re-run remedy.
- [x] Reuse performance evidence only when the artifact, effective context,
      placement, device fields, runtime digest, and integrity all match. Advise
      no longer attaches timing from a mutable tag or a superficially similar
      device key.
- [x] Make TTFT cache state evidence rather than an assumption. The probe nonce
      now precedes the measured prompt, cache-known survives the evaluator and
      score receipt, and unknown or cache-hit observations cannot prove the
      uncached responsiveness gate. A prefill probe with unknown cache state
      or any observed cache hit likewise cannot establish an uncached prefill
      gate or comparison claim.
- [x] Seal the memory probe's exact bytes and requested/effective context. The
      low-footprint need is scored only when the runtime confirms the requested
      32K allocation. Output labels the observation as the requested 32K load
      probe instead of presenting it as a general memory number.
- [x] Make explicit HTML export privacy-safe by construction. The share model
      allowlists the comparison settings it needs and replaces the raw device
      key with an opaque ID. Raw outputs, hostnames, local paths, and arbitrary
      runtime configuration do not enter the artifact.
- [x] Version the changed evidence contract. Result schema 6 and completion
      receipt v2 bind replayable cache state and point-specific memory
      receipts. Schema-5 records remain readable but are
      display-only, so an older footprint or TTFT PASS cannot survive without
      the evidence now required for that claim. The exact legacy Wald JSON
      shape is retained and covered by a signed round-trip fixture.
- [x] Seal the remaining current-run denominators and timing receipts. The
      generated check schedule and exact refusal prompt IDs are digest-bound
      before inference; a speed observation proves that first output occurred;
      unplanned memory fields and missing planned evidence are rejected.
- [x] Make paired behavior claims respect both terminal outcomes and family
      clustering. SKIP and INCONCLUSIVE never become failures. Item flips stay
      descriptive, while the exact test gives each generated family at most
      one direction.
- [x] Decompose the production and test paths far enough to turn on every
      planned complexity gate. `dupl`, `gocyclo`, `funlen`, `gocognit`, and
      `nestif` are hard global gates with no linter-specific path exclusions or
      suppressions. Every control-flow unit is at or below cyclomatic
      complexity 30, and the same length, cognitive-complexity, and nesting
      limits apply to the test harness that proves the production behavior.
- [x] Treat Linux NVIDIA GB10 and Thor as shared-memory systems when
      `nvidia-smi` has no dedicated-memory value. Report operating-system
      `MemTotal` as addressable capacity, never as a safe or free budget.
      Automatic advice keeps the KV curve but marks every unobserved point
      SKIP, including a full-residency artifact projection above the pool,
      because mmap, paging, and partial placement can change what runs. An
      exact-context runtime allocation can prove one loaded point. Operator
      `--vram-gb` budgets and allocator projections remain separately labeled.
- [x] Add a reproducible native candidate workflow that installs the exact
      release artifact on clean Linux and macOS runners, executes the complete
      llama-server loop against two pinned GGUFs, checks expected evidence
      refusals, schema-6 cache receipts, exact context, memory SKIP, and
      listener cleanup, then uploads hashes, `/props`, logs, command
      transcripts, and result files for review.
- [x] Complete a positive native run for llama-server, the one backend row
      still resting on automated tests alone.
- [x] Run the acceptance path on clean macOS and Linux installs. The exact
      candidate, environment, hashes, command transcripts, and expected
      evidence refusals are recorded in
      [release acceptance](docs/release-acceptance.md).
- [x] Make release publication require passing aggregate CI and native
      acceptance for the exact tagged main commit, and generate the candidate,
      CI, and release checksum manifest through one target.

Exit criterion: every evidence-correctness item above is complete, the
complexity linters are enabled with no suppressions in the run pipeline, and
every rankable backend row rests on a native run. A protocol that cannot bind
artifact identity remains explicitly unrankable instead of blocking on a
receipt its schema cannot carry.

### 0.9.10 - release and installer polish [shipped]

- [x] Publish 0.9.9 only after aggregate CI and native Linux/macOS acceptance
      pass on the exact tagged main commit, then independently download and
      verify all ten public assets and their checksums.
- [x] Give PowerShell automation an explicit `FITR_NO_PATH=1` mode that leaves
      the persistent user `PATH` unchanged while keeping fitr available to the
      current host. Candidate CI and release installation assert that contract.
- [x] Bring HTML export to the CLI and TUI's existing performance and capacity
      split. It now includes TTFT, units, and verified requested-32K resident
      allocation without inventing headroom or a bottleneck diagnosis.
- [x] Land the smallest renderer-neutral analysis contract needed to group
      performance, capacity, evidence gaps, and next actions without letting a
      CLI, TUI, or HTML client recompute the conclusion. The v1 report is
      derived only after schema-6 validation, never persisted as evidence, and
      keeps contaminated or runtime-unbound observations descriptive only.

Exit criterion: the public install path is verifiable without persistent host
mutation, main is visibly ahead of the shipped release, and one central
analysis contract owns the supported facts and actions across CLI, TUI, Board,
and HTML. Each client may render a deliberate subset, but no client recomputes
an evidence claim.

### 0.9.11 - latency, allocation, and terminal evidence [shipped]

- [x] Separate loaded, runtime-unloaded, and verified loaded cache-hit TTFT,
      plus runtime-reported model-load duration, in the central analysis
      contract and every result surface. Runtime-unloaded never implies a
      machine-cold or disk-cold measurement.
- [x] Report exact-context resident bytes, positive runtime-classified
      accelerator bytes, and the derived non-accelerator remainder without
      claiming host spill, layer placement, host traffic, or exclusive
      physical pools.
- [x] Fail closed on a zero accelerator byte field in schema 6 because the
      receipt cannot distinguish an explicit CPU-only allocation from a missing
      field. Unplanned memory work no longer produces a misleading placement
      gap.
- [x] Move auxiliary latency out of behavior verdict prose under scoring policy
      v4 while preserving exact validation of sealed v3 scorecards.
- [x] Require a gated-request residency receipt for loaded-TTFT claims under
      scoring policy v5 while preserving exact validation of sealed v3 and v4
      scorecards.
- [x] Keep verdicts and the next command above secondary TUI diagnostics, use
      human evidence labels in terminal and HTML output, and regenerate the
      fail-closed unified-memory demos.
- [x] Add `fitr update` for the latest stable official release. Require the
      exact platform asset, one matching published checksum, a staged binary
      version check, and a pre-replacement target-digest guard. Do not run a
      remote install script or check automatically during ordinary commands.
- [x] Repair TUI span spacing, mark semantic truncation, summarize a full
      Result honestly at 80x24, label observation counts consistently, add a
      Board measurement legend, and make help and footer controls view-specific.

Exit criterion: CLI, TUI, and HTML use the same central latency and allocation
semantics; unsupported zero-valued attribution stays unavailable; v3 evidence
remains valid; the verified updater and public demos agree with the release;
aggregate and native CI pass on the exact tagged main commit.

### 0.9.12 - public Windows update completion [shipped]

- [x] Remove the detached Windows helper's dependency on PowerShell module
      auto-loading. Its pre-replacement digest guard now uses the platform
      cryptography API directly.
- [x] Pass the fixed helper program as an encoded command and launch it in a
      hidden process group that survives the updating process.
- [x] Add a Windows subprocess test that proves the helper waits for its
      parent, verifies the current target, removes the staged file, and
      replaces the target.
- [x] Exercise the published Windows amd64 binary through `update --check`
      and `update --reinstall`, then verify the replaced executable's version
      and release checksum before closing the release.

Exit criterion: a fresh public install can verify and reinstall the latest
stable release on Windows without leaving a staged candidate behind.

### 0.10 - explain and choose

Unchecked items in this section are not the current queue. Their place is
[where the older open boxes wait](#where-the-older-open-boxes-wait).

The first two questions in a hardware decision are different: can the model
fit, and how does it perform once it does? This release makes that separation
structural and adds cautious explanation without turning vendor specifications
or arithmetic proxies into measured facts.

The next capacity sequence is explicit, based on the 2026-08-30 GB10 field
reports:

1. [x] Seal current shared-memory availability as a transient operating-system
   receipt with source and observation time. Test `/proc/meminfo`
   `MemAvailable`, container limits, swap policy, and an explicit operator
   reserve before allowing it to become a safe budget. Addressable total stays
   a different fact and `--vram-gb` continues to win when supplied.
2. [ ] Learn exact-context `OTHER` from matched runtime allocation receipts.
   Resident remainder and sampled in-flight peak are separate observations;
   neither is guessed from a percentage. This is especially important for
   vision towers, graphs, mappings, and compute buffers.
3. [ ] Build a model-set projection from those receipts, then require a
   simultaneous runtime observation before claiming co-residency. Single-model
   fit never proves that a resident model, vision model, embedder, reranker,
   and audio model can share one pool.

- [ ] Extend `fitr.analysis.run.v1` across CLI, TUI, HTML, and later clients.
      Add typed capacity policy, model shape, placement, cautious diagnoses,
      and broader client coverage without letting a renderer recompute a
      verdict or bottleneck.
- [x] Separate the legacy profile's meanings behind typed policy boundaries.
      The compatibility adapter projects device selection and hints, screening
      grades, resident-memory policy, and presentation independently.
      Measurement protocol comes from the sealed manifest. It never invents a
      workload decision from device matching or a screening threshold.
- [x] Add `fitr.decision.spec.v1`, `fitr.configuration.v1`, and
      `fitr.decision.evaluation.v1`. `fitr decide` re-evaluates validated sealed
      evidence under explicit behavior, capability, context, latency, and
      exact-context memory requirements without rewriting the source
      scorecard. It distinguishes eligible, disproven, unresolved, and blocked
      states, uses exit 4 for unresolved required evidence, and selects one
      deterministic next evidence action.
- [x] Establish the terminal design language around lowercase `fitr`, dense
      facts, sparse chrome, exact state vocabulary, and a 120-column
      master-detail Board. The selected receipt keeps its requirements,
      measurements, and next command beside the comparable configurations;
      narrower terminals retain the one-column evidence path. README product
      photography comes from the real renderer rather than a styled mockup.
- [x] Separate runtime capability availability from behavioral verdicts.
      A runtime declaration is useful routing evidence but cannot enter the
      served-needs list or become a behavioral PASS. Protocol verification is
      a stronger capability state and still remains distinct from task
      competence.
- [x] Preserve supported latency states as separate central observations.
      Request TTFT, receipt-proven loaded TTFT, runtime-unloaded TTFT, verified
      loaded cache-hit TTFT, and runtime-reported load time now retain their
      own acquisition and support claims across CLI, TUI, and HTML.
      Runtime-unloaded is explicitly not a machine-cold claim.
- [x] Surface exact-context allocation attribution without inventing a
      physical memory topology. Runtime-classified accelerator bytes and the
      derived non-accelerator remainder now share the verified memory-probe
      context.
      The output does not rename that remainder as spill, infer layer
      placement, or claim exclusive pools on unified-memory systems.
- [x] Version typed memory evidence and an explicit capacity policy. Keep
      physical or addressable total, OS availability, runtime allocation,
      accelerator allocation, process residency, and allocator projection as
      different semantics and resource domains. Seal operator reserve, swap
      policy, container limit, observation time, and the exact usable-budget
      formula. A nominal vendor number never substitutes for an operating
      system reading.
- [ ] Complete the existing PERFORMANCE and CAPACITY split with a sealed
      capacity policy, safe headroom, model shape, and broader context
      evidence. Keep TTFT, prefill, decode, and load separate from resident
      allocation.
- [x] Show dense versus MoE shape with total and active-per-token parameters
      only when artifact metadata supports those facts. Do not infer either
      from a model name. Expose a compact architecture and KV-strategy label
      in inventory only when the installed artifact supplies that metadata.
- [x] Establish the diagnosis evidence contract and direct receipt patterns.
      Every diagnosis now carries an explicit support class, evidence
      references, optional contradictions and missing evidence, and a semantic
      next experiment. Direct diagnoses cover context adjustment, resident
      contamination, partial placement, cache contamination, nonresident TTFT,
      first-sample decode instability, unusual prefill-vs-decode phase order,
      and tool calls emitted in content.
- [ ] Add intervention-supported and suggestive limiter diagnoses. Labels such
      as `consistent with memory-traffic pressure` are allowed; an unmeasured
      claim such as `memory-bandwidth bound` is not. Each hypothesis must name
      contradictory or missing evidence and a discriminating experiment.
- [x] Make help selection-aware for TTFT, prefill, decode, resident memory,
      placement, model shape, and verdict uncertainty. Explain what each fact
      answers and what comparisons remain valid.
- [x] Add responsive master-detail views to Board, History, and Inventory:
      side-by-side at wide widths, stacked at medium widths, and an explicit
      detail surface when narrow. Preserve the decision spine, view-specific
      controls, exact values, and comparison boundaries.
- [ ] Score fitr's own capacity predictions. Store predicted weights plus KV
      beside observed runtime allocation, accumulate residuals by architecture
      and context, and publish uncertainty. A correction never enters a fit
      verdict until its calibration and versioned provenance support that use.
- [x] Prototype a context sweep as its own experiment schema. Each point binds
      requested/effective context, allocation, TTFT cache state, placement, and
      comparable performance. A predeclared point plan is bound into every
      sealed run manifest with its exact sequence, quick measurement level,
      and one fresh shared task seed. One failed point stops the plan and
      explicitly leaves later points not run. Completed plans write a local
      replay bundle containing the individually signed point records; reopening
      the bundle re-derives and verifies the stored report. The experiment
      remains exploratory and cannot certify its observed winner.
- [ ] Give saved runs stable CLI selectors and version comparison JSON before
      adding context filters. A future `compare --ctx N` may select only
      receipts whose requested and verified effective contexts both equal N;
      it never relabels an existing result.
- [ ] Prototype multi-model capacity as a separate experiment. A projection
      binds every artifact, role, context, placement intention, and capacity
      policy, and labels additive projections as derived. It refuses a
      co-residency claim until one runtime receipt proves simultaneous
      residency, spill, and eviction state. Model-set results never enter the
      ordinary single-model Board.
- [x] When the requested context is unresolved and advice stays SKIP, title
      enumerated context rows as projections and suppress the suggestion star.
      A projected compatible row must not look like it overrides the headline
      refusal.
- [x] Clarify Inventory's `CTX` as measured evidence, not artifact maximum.
      Either rename the column to `EVID CTX` or add a separately sourced
      metadata-maximum field without fetching every artifact on the hot path.
- [x] Prototype a quant and configuration frontier. Every sealed candidate is
      evaluated under one decision spec. Required-equal runtime, device,
      context, task-plan, seed-set, grading, and profile factors are checked.
      Dominance requires separated bounds showing one eligible configuration
      no worse on decode, request TTFT, and resident bytes, and strictly better
      on at least one. Optional conversion lineage binds all artifacts to one
      base revision without turning a configuration comparison into a causal
      quant-only claim. Any objective winner remains exploratory.
- [x] Add the explicit exploration-to-confirmation transition. The live
      confirmation command resolves and seals two to four runtime-backed
      candidates, device identity, context, full-run protocol, confirm-level
      decision spec, and a fresh shared task seed before inference. Every point
      carries the plan digest and candidate position. Ordinary results cannot
      be relabeled as confirmation. A winner is confirmed only after every
      candidate's eligibility resolves and either it is the sole eligible
      choice or its fresh 95% objective interval separates from every eligible
      alternative; the replay bundle rebuilds that conclusion from the sealed
      point records.
- [ ] Extend llama.cpp configuration evidence to resolved offload,
      fitter-adjusted context, tensor or layer placement, CPU-MoE placement,
      tensor split, and mmap/mlock policy when the runtime exposes them. Advice
      may repeat an observed resolved setting; it must not turn a generic mmap
      or `-ngl` guess into a remedy.
- [ ] Produce a device requirement brief from the user's declared workloads:
      capacity window, interactive latency, prompt-processing demand,
      sustained or concurrent regime, portability, software support, and
      missing evidence. Vendor bandwidth, TOPS, prices, and power limits remain
      labeled specifications rather than measurements.

Exit criterion: every shipped explanation is generated centrally, cites its
evidence, survives missing receipts without guesswork, and renders identically
in meaning across CLI, TUI, and HTML. The device requirement brief is usable
without turning specifications into measurements. Context and quant prototypes
either earn a versioned command contract or remain clearly named experiments.

### 0.11 - validated workload evidence

Unchecked items in this section are not the current queue. The order is the
[immediate build order](#immediate-build-order). Checked boxes shipped in
earlier releases.

The model is not always the largest useful evaluation unit. A bounded workflow
can be measured when its authority, state, definition of done, and independent
verifier are explicit. fitr evaluates that system; it does not become its work
queue, scheduler, or organizational memory.

- [x] Ship one complete safe vertical workflow before generalizing the schema.
      `fitr experiment workload` seals a runtime-bound policy-repair plan,
      grants only four capability-scoped virtual-filesystem tools, permits
      writes only to `policy.json`, records monotonic model, tool, worker,
      verifier, and terminal events, and runs a deterministic verifier after
      the worker stops. Every trial is signed with the plan's ephemeral key.
      Accepted, rejected, timed-out, and infrastructure outcomes remain
      distinct; the median is withheld below three acceptances; accepted-work
      rate includes the elapsed time of every terminal outcome. Saved evidence
      retains hashes and verifier output rather than raw model or tool content.
      Arbitrary workflows and generated-code execution remain out of scope for
      this slice.

- [ ] Complete generalized sealed per-trial receipts for scenario release, worker start/end,
      model and tool intervals, verifier queue/start/end, verifier outcome,
      independent acceptance, approval and escalation events, retries, and
      terminal state. Analysis separates worker, tool, queue, verifier, and
      human-wait time. Aggregate result files alone must never be reverse-joined
      into a time-to-valid-result claim.
- [x] Ship the fixed-workflow receipt foundation in 0.10.4: plan v2 seals
      scenario/tool digests, verifier, authority, isolation, retry, approval
      and context policies. Analysis v2 partitions worker, model, tool, queue,
      verifier and harness time from the signed sequence. Model/tool time is
      inside worker time. Unsupported human wait and escalation remain explicit.
      Legacy plans and reports retain their original v1 semantics.
- [x] Define evidence classes: deterministic assertion, external system state,
      independent verifier, harness state machine, heuristic, model judged,
      self-reported, and none. Core workflow PASS and FAIL require an allowed
      independent class; self-report never upgrades itself into proof.
- [x] Define the optional external-validation boundary. OpenRouter and other
      providers may support task development, grader calibration, adversarial
      proposals, and explicitly labeled model-judged observations. They never
      enter local fit or performance, never replace deterministic proof, never
      run automatically, and remain optional for users and CI.
- [ ] Add an experiment-scoped external-validation provider receipt with
      provider/model identity, task and rubric digests, prompt/response hashes,
      retention policy, timing, usage, cost, abstention, and terminal status.
      Start with OpenRouter behind explicit invocation and a spending cap.
- [ ] Version a bounded workflow contract with intent, initial state, supplied
      context, allowed tools, forbidden actions, definition of done, verifier,
      budgets, approval authority, denial/timeout/revocation behavior,
      escalation conditions, and optional checkpoint/resume rules.
- [ ] Bind comparability to a workflow fingerprint covering the workflow spec,
      scenario, seed, initial state, tools and service versions, context
      provider and event manifest, verifier environment, permission profile,
      state and checkpoint lineage, worker and harness builds, sampling, cache,
      concurrency, retry, stopping, and data-boundary policy in addition to the
      existing model and machine identity.
- [ ] Report pass rate and attempt latency side by side. Add time to valid
      result, attempts per accepted outcome, and validated work rate only when
      their required receipts exist. Do not produce a global productivity
      score or assign a monetary value to human time.
- [ ] Add local workload coverage from user-declared task groups. A workload is
      proven, unproven, blocked, inconclusive, or capacity-limited on this exact
      configuration. The report states what still needs a fallback.
- [ ] Prototype bounded-authority tests: recommend-only behavior, approval
      gates, permission removal, ambiguity escalation, scope restraint, and
      completion without authority expansion.
- [ ] Prototype checkpoint and resume tests plus context-robustness cases for
      distractors, stale versus current facts, late relevant facts, and excess
      irrelevant context. Resume verification also rejects duplicated side
      effects. Maximum context and effective context are different measurements.
- [ ] Build the minimum isolated verifier/worker boundary required for any
      executable workflow verdict. The 0.11 experiment may run one fixed,
      harness-owned workflow in a constrained fixture. Arbitrary generated code
      and executable user-task JSON remain SKIP until the stronger Trust C
      boundary passes the native safety matrix.
- [ ] Prototype sustained and concurrent operation as separate experiment
      families. Soak measures performance drift and accepted work over time.
      A soak reports validated-outcome drift only when an independently
      verified bounded workload is part of the experiment. Serving tests
      measure total and per-request throughput, nonempty completions per exposure
      wall time, and TTFT distributions at declared concurrency. Neither
      contaminates `fitr run` or enters its rankings.
- [ ] Keep data-boundary, energy, and economics claims evidence-based. Report
      the endpoint and transport fitr observed without claiming to inspect the
      runtime's egress. Energy requires a trustworthy named sensor. Economics
      accepts user assumptions and never downloads prices or invents retained
      cloud spend.

Exit criterion: fitr can demonstrate one bounded workload with an explicit
definition of done and independent verifier, report accepted outcomes without
joining incompatible evidence, and state exactly how much autonomy that
configuration has earned. Experimental operation modes keep distinct schemas
and comparison domains.

### 1.0 - proven local decision system

- [ ] Run the complete acceptance path on clean Windows, macOS, and Linux
      installs.
- [x] Review every command's first-run error and next-action text from a new
      user's perspective. Cross-platform command-contract tests pin successful
      help, exact positional arguments, numeric validation, and useful hints.
- [ ] Complete the core 0.10 analysis contract and the core 0.11 workload
      receipt, independent-proof, and coverage contracts. Optional experiment
      commands need not all graduate, but their findings must be reflected in
      the final CLI and schema decisions.
- [ ] Cut a release candidate, verify all six binaries and checksums through
      both installers, then publish 1.0.

### Acceptance outcome

A new user can:

1. Install one static binary on Windows, macOS, or Linux.
2. Run bare `fitr` to see installed models as `measured`, `unproven`,
   `incompatible`, or `stale`.
3. Follow one next command per row through fit advice and a local measurement,
   with advise returning a real verdict rather than SKIP.
4. Persist the measured context with `fitr apply`, which prints instructions
   and never restarts or mutates the server.
5. Reopen and compare only evidence that is valid for the current device and
   runtime fingerprint.
6. Read capacity and performance separately, understand what evidence supports
   each diagnosis, and see the next experiment when the cause is uncertain.
7. Evaluate at least one declared bounded workload against an independent
   definition of done, then see which local work is proven and which still
   needs evidence or fallback.

The native and backend evidence matrix is tracked in
[release acceptance](docs/release-acceptance.md).

### Product contract already in place

| Surface | Contract |
|---|---|
| Inventory | Runtime-installed models only. Unmeasured models are candidates, never recommendations. |
| Advise | Compatible, low-memory, incompatible, or SKIP, with measured and estimated components kept distinct. |
| Run | Independent needs, explicit uncertainty, no generated-code execution by default. |
| Apply | Prints a persistence recipe. It does not restart or mutate a server. |
| Board and compare | Refuse cross-fingerprint or context-unverified rankings. |
| Export | Opt-in and self-contained. Uses an opaque device ID and allowlisted comparison configuration; omits raw output, hostname, paths, raw fingerprint key, and arbitrary runtime configuration. |

Backend identity details are in [backends](docs/backends.md). The task and
execution-safety contract is in [tasks](docs/tasks.md). Doctor's measurement
preflight is in [doctor](docs/doctor.md).

## Honest limits for 1.0

| Limitation | Consequence |
|---|---|
| 22 generated task specs across 16 families and five needs | Uncertainty is per need and cluster-aware. Unrelated outcomes are never combined into a global quality sample or resolution claim. Thin evidence remains INCONCLUSIVE. |
| OpenAI-compatible timings are client-derived | Usage supplies token counts, but the generic protocol does not expose server timing receipts. |
| Two device profiles | `lappy` is calibrated; `default` is explicitly uncalibrated. No hardware SKU gates are invented from names. |
| Device detection is probe-derived | Vendor tools and OS inventories disagree about what a GPU is. The fingerprint is only as good as the probe, which is why device identity gets its own gate. |
| Serving-runtime configuration may be unobserved | A local Ollama endpoint copies known keys from the initial environment of the single process bound to that port. An owned auto launch seals the child environment it started. Anything else, including Windows and macOS listeners, stays unobserved: empty values are not the daemon's unset settings, and a new run cannot enter ranking or comparison until the daemon is actually read. Historical records sealed before provenance existed keep their original key. |
| Conventional attention uses weights plus KV by default | `--load` can observe runtime allocation. `--fit` reports a descriptive allocator projection but cannot establish a context-specific tier until its final context, placement, version, and resource domains are sealed. A remainder from an observed total may include compute buffers, mappings, and runtime overhead, but is not an independently measured buffer breakdown. A hybrid is projected when the artifact determines both the layers that scale with context and the fixed recurrent state held by the rest; one that does not carry its `ssm` shape stays SKIP without a load receipt. A per-layer `head_count_kv` array is projected by summing its layers. An artifact declaring a sliding window stays SKIP, because which layers slide is a per-architecture decision in the runtime rather than a fact the artifact carries. |
| Inventory comes from the serving runtime | There is no disk crawl or internet catalog. A llama-server exposes one model row. |
| `--full` is a long agent loop | On Linux, `fitr run` scores executable coding and the agent task inside bubblewrap when that sandbox is available. Other operating systems, and a Linux machine without the sandbox, stay SKIP. The default battery is the first real measurement. |
| Scored inference is single-flight | Parallel prompts would contaminate throughput and context measurements. |
| TTFT cache state may be unknown | The timing remains visible, but unknown or cache-hit TTFT cannot prove the uncached responsiveness gate. |
| Low-footprint is a requested 32K load probe | It is scored only when the runtime confirms that effective context. Older receipts remain visible but cannot support the claim. |
| Bottleneck explanations are hypotheses | A diagnosis cites observations and uncertainty. fitr does not turn a speed ratio or vendor bandwidth specification into a measured root cause. |
| Validated throughput needs per-trial receipts | Aggregate pass rates and token timings cannot honestly yield time to valid result, accepted outcomes per hour, retries, or escalation cost. |

These limits are part of the contract, not hidden release notes. More detail is
in [design](docs/design.md), [statistics](docs/statistics.md), and
[backends](docs/backends.md).

## Next: Trust C

Trust C strengthens provenance and generalizes the minimum safe execution
boundary required by the 1.0 workload experiment.

- [ ] Harden the cross-platform isolated worker beyond the Linux bubblewrap
      verifier. `fitr run` on Linux scores the built-in verifier inside that
      sandbox. The other release targets stay SKIP until confinement has the
      same testable guarantees there.

      The requirement that the guarantee be the same on all six is what rules
      out the obvious answers. macOS has no kernel memory bound without root.
      Windows has no authoritative deny-read and no egress control without
      either administrator rights or a hand-rolled process launch. Unprivileged
      user namespaces are disabled by default on current Ubuntu, which removes
      the rootless Linux options, and `/dev/kvm` is group-restricted, which
      removes the microVM tiers. Each of those is a platform where the
      guarantee would have to be weaker, stated separately, or asserted without
      proof.

      A WebAssembly worker is uniform instead of nearly uniform, and that is
      the whole argument for it. Under the wasip1 target there is no
      socket-creation call and no process-spawn facility, so no-network and
      no-subprocess are structural rather than a policy written three times and
      maintained three times. The host is cgo-free and cross-compiles to all six
      targets. Two hazards must be designed against from the start rather than
      discovered: a guest-created relative symlink can escape a mounted host
      directory, so the worker mounts an in-memory filesystem and never a host
      path; and a notarized macOS build lacking the JIT entitlement falls back
      to an interpreter roughly two orders of magnitude slower, which would
      quietly corrupt the timing this product exists to measure.

      Confinement is claimed only where it is proven, by paired probes: a
      negative that must be denied and a positive that must still work, so a
      sandbox that denies everything cannot pass by breaking the task. The
      result is a receipt like any other evidence here, and an unproven
      guarantee leaves the task SKIP.

      Prior art is thinner than its reputation and does not lower this bar.
      A widely cited coding benchmark runs model patches with elevated
      container privileges while documenting only reproducibility; another
      harness's own documentation calls its no-network path untested; a third
      removed its advertised execution opt-in while the README continued to
      describe it. Matching the field would mean claiming more than fitr can
      show.

- [ ] Sign what the release publishes, and say what each step proves.
      Today's checksum manifest is unsigned and served from the same place as
      the artifacts, so it establishes transfer integrity and not authenticity:
      anything able to publish a release can publish a consistent pair. The
      install guide already says so, and the steps below each buy one specific
      thing.
      Print the verified digest and a command a user can run independently,
      which costs nothing and removes the need to trust fitr's own report of
      its own verification. Emit an SBOM from the build information the
      standard library already embeds, adding no module. Attest the manifest in
      CI, which raises the build-provenance level without any runtime cost or
      client dependency. Extend the deterministic rebuild from one target to
      all six on a clean runner and publish a recipe a third party can follow,
      which is what converts determinism into reproducibility. Then sign the
      manifest with an algorithm the standard library verifies, which is the
      only step that adds authenticity without adding a dependency, a network
      call, or a trusted third party, and which must not ship before its key
      custody is written down.
      [#155](https://github.com/blisspixel/fitr/issues/155) tracks ML-DSA
      and hybrid signature options. Go 1.27 supplies the primitives.
      Before choosing a profile, document the independently distributed
      trust root, signing-key custody and recovery, rotation, version
      binding, and freshness policy. Detached signatures alone cover the
      signed bytes. A client also needs evidence that the manifest belongs
      to the intended release and is current under its update policy.
      A full signing library is rejected deliberately: the leading one pulls
      dozens of modules against this binary's handful and would not fit the
      measured size gate. Verifying model signatures is a separate question and
      is not in this milestone.
- [ ] Define calibrated profile provenance and community calibration tooling.
- [ ] Add externally anchored share provenance and a trust-root workflow for
      decision-grade community evidence.
- [ ] Extend 0.10 measurement calibration into reviewable cross-device studies
      and externally reproducible calibration artifacts.
- [ ] Publish repeatability and test-retest studies. First measurements taken,
      on one host with a 7B model:
      | Condition | Decode CV | Note |
      |---|---|---|
      | Within one run, k=3, resident | 1.6% | the sampling noise the intervals model |
      | Across 5 separate runs, same placement | 0.6% | reload does not add much |
      | Across placements, resident vs `GPU 65%` | ~1000% | 179 tok/s against 16 tok/s |
      The dominant source of variance is not sampling, and it is not reload.
      It is machine state: the same model, the same binary and the same box
      differ by an order of magnitude depending on how much of it fits. That
      is why placement belongs in the comparability key, and why a run now
      says so while the operator can still act on it. A behavioural task is
      separately unstable -- ten seeded, temperature-zero runs of the tool
      withdrawal loop took four to eight turns and split nine to one on
      outcome, so turn counts are not a measurement.
- [x] Warn at measurement time when inference is not really on the
      accelerator. Doctor had this rule and run did not, so a partial-offload
      run was saved looking like any other. Found by accident: a repeatability
      study returned 16 tok/s for a model that had measured 179 an hour
      earlier, because something else had taken most of the VRAM.
- [ ] Build a formal backend-conformance corpus.

Exit criterion: an independent reviewer can reproduce the protocol and
distinguish unsupported, inconclusive, contaminated, and measured outcomes
without reading the implementation.

## Active: candidate discovery and the personal role library

### Guided setup and agent workflow

1. **First run.** Inspect default local Ollama and installed models. Offer
   one starter pull with approval and send existing users to a fitting.
   Validate both reuse and a clean-machine setup on Windows, macOS and Linux.
2. **Bring a decision to the shell.** Use the portable skill to turn a role
   into research constraints, a cited shortlist and a bounded local check.
   Verify this workflow in named hosts on a local machine and in a hosted
   sandbox using an operator-reviewed handoff.
3. **Bootstrap on a clean machine.** Review the official platform install
   and version channels. Preview the installer source, privileges and
   download before any approved execution. Establish platform receipts
   before promising unattended installation or upgrades.
4. **Use a small model as an adviser.** Constrain it to a structured draft
   against the operator's role and budgets. Independently verify sources,
   screen exact artifacts and ask before downloading or measuring. A local
   adviser and a browsing harness can share that flow without sharing authority.
5. **Offer explicit hosted research.** Show the exact endpoint, provider,
   data fields, current retention and training terms, and a request budget
   before sending anything. Keep provider outputs separate from local
   measurement and live acceptance.

0.10.4 ships a private, deduplicated idea inbox with `discover add`, `list`,
and `plan`. It records source claims and intended model, role and harness.
It does not perform live search, install models or promote claims to evidence.
The next milestone and acceptance rules are in [discovery](docs/discovery.md),
with researched protocol and harness profiles in [agent interoperability](docs/agent-interop.md).

- [x] Capture ideas from user-selected sources without executing their content.
- [x] Resolve explicit public HF file metadata at an immutable commit through a bounded adapter.
- [x] Link resolution receipts to inbox ideas and report dependency, runtime and quality gaps.
- [x] Screen publisher, declared license, accepted architecture and projected components in order under explicit operator policy.
- [x] [Persist bounded header observations and screening policy](https://github.com/blisspixel/fitr/issues/25), then rederive source projections on reopen. With `--fit` or `--screen`, `--out` stores the policy, prefix observations, and component plan. Older receipts without those fields keep their bytes.
- [x] Define versioned runtime support profiles and establish complete dependency and component plans before download ownership.
- [x] Project [explicit boolean recurrent-layer patterns](https://github.com/blisspixel/fitr/issues/21) only when complete artifact metadata determines both cache components; unsupported patterns remain unresolved.
- [ ] Extract source claims without converting them into evidence.
- [x] Attach role-specific battery evidence; bind model and runtime changes.
- [ ] Bind independently validated external harness evidence to role qualification.
- [x] Add user weights after hard constraints, fixed normalization, uncertainty
      and sensitivity checks; never fabricate missing metrics.
- [x] Maintain an incumbent reference per role, with fresh confirmation,
      explicit adoption, evidence expiry and validated rollback.
- [ ] Maintain operational fallbacks and apply an authorized serving change.
- [x] Expose bounded read-only role summaries through MCP 2026-07-28 stdio.
- [ ] Walk the same CLI shortlist and measurement flow on a target machine
      with and without an agent. Check that the user can recover from an empty
      runtime and a wrong endpoint, and that the agent can read saved results
      using the CLI alone. Test a separate cloud handoff with a shareable report.
- [ ] Verify named harness clients and add the bounded A2A profile.
- [ ] Build bounded opt-in automation over the same steps, with separate
      research, download, measurement, refinement and adoption authority.

[Immutable artifact resolution](https://github.com/blisspixel/fitr/issues/5)
now supports explicit public HF repository, revision and file metadata. Declared
hashes remain separate from verified bytes. Receipts already attach to ideas;
local artifact bindings already hash explicit file mappings. `source resolve
--screen` now sequences publisher, declared license, accepted architecture and
weights-plus-cache ceiling checks. A complete metadata section is required
inside the operator's bounded header read. The default 32 KiB was insufficient
for the official Qwen3-0.6B artifact in live acceptance, which correctly remained
unresolved rather than treating missing layout fields as conventional attention.
Versioned runtime support profiles (`fitr.runtime.profile.v1`) and explicit
component plans (`fitr.source.component-plan.v1`) now bind runtime architecture
contracts and companion allocations (such as vision projectors and model shards)
before download ownership.

Completed source increments:

| Shipped increment | What it established | Exit evidence |
|---|---|---|
| Persist screening observations and policy ([#25](https://github.com/blisspixel/fitr/issues/25)) | Saved screening policies and prefix observations into the receipt without invalidating historical digests. | Offline reopen derives the same gates from validated observations and exact policy, without implicit network access. |
| Define support profiles for pinned runtime builds | Versioned profiles (`fitr.runtime.profile.v1`) bind upstream contracts to the exact runtime build. | Unsupported and unknown cases stay unresolved, and capability declarations remain separate from behavioral evidence. |
| Bind dependency and component plans | Binds model shards and companion allocations into sealed plans (`fitr.source.component-plan.v1`). | Required, optional, disabled and unresolved components are explicit before an owned download or source-driven local experiment can be planned. |
| Plan owned downloads and bounded local evidence | Bounded download plans (`fitr.discovery.download-plan.v1`) with provider SHA-256 verification bounds and artifact mapping templates (`artifact.Spec`). | Required download files, byte sums, and local artifact binding are explicit before network fetch or disk allocation. |

Current screening establishes neither runtime support nor legal permission.
A download plan is not a pull, and it is not a role qualification. The
0.10.14 public-binary checks are recorded in
[release acceptance](docs/release-acceptance.md#01014-release-receipt).
Claim extraction, a research citation, and a pull-ownership record wait until
a measured candidate can be promoted.

Today fitr answers "is what I already have any good here?" The larger question
is "what should I get?" fitr is positioned to answer it with the same local
verifier rather than an unmeasured ranking. A candidate does not have to be
trusted; it has to be pulled and measured. A name that does not exist fails at
pull, loudly and cheaply.

The loop extends by one step at the front:

```text
discover -> advise -> pull -> run -> apply -> compare
what exists  fits?   fetch  verify  persist   decide
anywhere
```

Design constraints, in priority order:

1. **Component arithmetic is deterministic; interest is not.** Complete
   artifact metadata plus a declared ceiling can screen modeled components
   with no model in the loop, and
   that path must stand alone: a new user has no local model to think with.
   But it does not answer "what is worth considering". Sorting a registry by
   downloads is a lagging indicator, structurally biased against exactly the
   new releases the user is asking about. That signal lives in release notes,
   model cards, and announcements -- unstructured text.
2. **A language model reads; it does not recall.** A small local model asked
   what is new answers from a stale cutoff, and the models worth finding are
   the new ones. Fetched text is the source; the model extracts and
   summarises it, and turns a stated workflow into filters. Reading fetched
   text is work a 4 GB-class model can do, and whether it fits is a question
   fitr already answers.
3. **Candidates never enter the evidence path.** Everything discovery produces
   is a candidate, and candidates are never recommendations. The measurement
   is what promotes one.
4. **Every candidate resolves before it becomes an experiment.** An
   unresolvable idea stays visible as unresolved, outside the measured Board.

- [ ] **A shipped starting point.** An empty machine is the moment of highest
      user intent and lowest product value: bare `fitr` has nothing to say to
      someone with no models. A curated catalog, grouped by memory budget and
      platform, converts that empty screen into a next command. It is dated by
      construction, and that is acceptable -- the facts it carries (params,
      quant, size, architecture) are immutable properties of an artifact, so
      the fit math never decays; only novelty does. Constraints that keep it a
      starting point rather than a ranking:
      - Curated and small enough that a human actually reviews each refresh.
        An unreviewed monthly agent PR is worse than no catalog, because it
        launders generated text through a trusted repo.
      - Grouped into buckets, never rank-ordered. A sorted list is read as a
        leaderboard whatever the header says.
      - Freshness shown, not hidden. Disclosed staleness is a known quantity.
      - Displaced by evidence. Suggestions fill the empty state and recede as
        measured rows accumulate. The catalog is scaffolding.
      - Split by platform for the budget math, not for the artifact. A GGUF is
        a GGUF; Apple unified memory is what changes the tier arithmetic.
- [ ] **Ship the artifact, not the agent.** Research fan-out runs in CI on a
      schedule and lands as a reviewable pull request, not inside the binary.
      That keeps generated text behind a human merge gate, adds no network
      surface to the release, and needs no local model -- so discovery works
      on the clean machine that has nothing installed yet. `spec/` already
      demonstrates the shape: canonical at the repo root, embedded copy,
      versioned, with drift tests failing the build.
- [ ] **Replaceable live discovery.** Query a public model index through an
      adapter, cache source timestamps and immutable artifact metadata, and
      rank only by fit eligibility plus the user's stated workflows.
- [ ] **Research receipts.** Show why a candidate entered the set, source
      freshness, license, architecture, quant, shard completeness, expected
      fit range, runtime support, missing evidence, and the exact local test.
- [ ] **Optional small-model assist.** Once any model is installed, use it to
      read fetched text and to turn a stated need into filters. Availability
      is an enhancement, never a requirement; it must work on a small machine
      across Windows, macOS, and Linux. This assist reads source text. It is
      not the tailor decision assistant, which waits until the
      fixed-configuration fitting path is sound and still cannot certify a
      winner or change the serving runtime.
- [ ] **Optional tailor decision assistant.** After that fixed path, a local
      model may explain tradeoffs, ask which constraint to change, or draft a
      predeclared finite search for the operator to approve. It does not close
      the live checks in rows 7 and 8, and it does not enter the model-set,
      soak, coverage, or clean-machine rows. The model does not certify a
      winner, rewrite a sealed goal, invent a measurement, walk context
      downward, or change the user's serving runtime. Before it can ship, a
      receipt has to record why each drafted option was offered, which
      constraints stayed mandatory, and which operator approval changed a
      constraint. Fit arithmetic still runs with no model in the loop.

## Later: keeping a machine current

Discovery answers "what should I get?" once. The recurring form answers "am I
still running the right thing?" without the user having to care. A pile of
models collected whenever attention was last paid is the normal state of a
local setup, and nothing today tells someone that a newer release is better
*on their box*. A scheduled updater alone cannot: only measurement can, which
is why this is fitr's job and not a package manager's.

This also serves the second audience. The same engine has two surfaces: the
operator who tunes context, KV dtype, and quant reads the fit table and the
calibration pairs; the user who just wants a good model reads one line a week.
The second surface is only trustworthy because the first one exists.

Sequence matters: this composes the candidate inbox, role library, measurement
queue and fingerprint-scoped comparison. It follows the explicit acceptance
criteria in [discovery](docs/discovery.md); the inbox alone is not auto mode.

- [ ] **Opt-in recurring reevaluation.** Produce an OS-native scheduled plan
      only after explicit confirmation. Default to a dry run with network,
      disk, wall-time, thermal, and external-cost budgets.
- [ ] **Report only what the instrument resolves.** The default generated
      battery spans 22 task specs, 16 families, and five independent needs.
      Each need has its own interval and gate; there is no defensible global
      quality denominator. Throughput is a different instrument: k=3 on one
      device measured decode at a 1.6 percent coefficient of variation. An
      unattended report may state fit, memory, speed, and established
      breakage. It must never call one model globally smarter. Complete paired,
      family-aware evidence may support only a scoped directional claim about
      the declared need and families it actually separates.
- [ ] **Spend background time on statistical power, in pre-registered batches.**
      Wall-clock is the one resource a scheduled job has and an interactive user
      does not. Repeats nobody would wait for are affordable overnight, and
      trials are what convert an unrankable pair into a real answer. Depth, not
      breadth, is what the background buys.
      The frozen sequential design in [statistics](docs/statistics.md) does not
      cover this and must not be stretched to: it is a one-sample gate-crossing
      test, and that document states that paired compare and calibration remain
      fixed-plan only. A scheduler that kept collecting until a pair separated
      would be optionally stopping on paired evidence, which the fixed-sample
      interval and the family sign test are not valid under.
      The scheduler therefore chooses the batch size before the batch runs, from
      the previous result and the budget, never from the batch in progress. The
      stopping rule stays data-independent, so the existing fixed-sample methods
      apply unchanged and no new statistical contract is needed. Preflight can
      also refuse a batch outright: the minimum achievable paired p-value is
      bounded by the discordant-pair count, so a budget too small to separate
      the pair is a refusal before any inference rather than an inconclusive
      result after it.
- [ ] **Never contaminate, never intrude.** Scored inference is single-flight,
      so a background run must not start while the GPU is busy. The courtesy
      constraint and the evidence-validity constraint are the same constraint.
- [ ] **Own the disk consequence.** Weekly candidate pulls grow without bound,
      so testing tidies up after itself by default. fitr currently has no
      delete path at all -- its most destructive act is declining to restart a
      server -- so this adds a capability class, not a flag, and the
      invariants come first:
      - **Remove only what fitr pulled.** A candidate fitr fetched is fitr's
        to clean up. A model the user already had is never eligible, even if
        the run just measured it. Deleting someone's existing 17 GB artifact
        because a test touched it is the one bug that would end the project's
        credibility.
      - **Record provenance before the pull, not after.** Ownership has to
        survive a crash mid-run, or the next run cannot tell a leftover
        candidate from a user's model. In-memory tracking is not enough.
      - **Default by who initiated the pull.** An explicit `fitr run x --pull`
        is the user asking for that model: keep it, and print the reclaim
        command the way `apply` prints a recipe. An unattended candidate the
        user never named is fitr's mess: clean it. Same option, different
        default, because the consent is different.
      - **Bound the worst case with a budget, not just a boolean.** A cap on
        candidate disk holds even when cleanup fails or a run is killed.
      - Evidence survives cleanup. A sealed result carries the digest, so
        removing the artifact costs re-download to re-verify, not the record.
- [ ] **End at a next command.** A finding is not a switch. Report the
      comparison and print the apply recipe; the user decides.

## Later: tune, and the mutation stance

`fitr does not restart or mutate the serving process` is right for `apply` and
was wrong as a blanket rule. Persisting a context genuinely needs no restart --
`num_ctx` is a per-request option and `ollama create` writes a derived tag --
so that command loses nothing by printing a recipe. But two knobs are read only
at server start, `OLLAMA_KV_CACHE_TYPE` and `OLLAMA_FLASH_ATTENTION`, and
declining to orchestrate a restart turns a five-second operation into a manual
chore. On the machine fitr is built for, the operator owns the server.

The distinction is consent and blast radius, not purity. Four facts about how
Ollama is actually installed reorder the work below, and each is a constraint
rather than a preference:

**Killing the server does not stop it.** Every supported install is
supervised. The desktop app respawns its child after a second, the systemd
unit uses `Restart=always`, and the Homebrew service sets `keep_alive`. A tune
that signals a process and relaunches it measures a server it did not
configure, because the supervisor wins the race.

**The knobs may be pinned where no shell can see them.** The Homebrew service
definition sets both `OLLAMA_FLASH_ATTENTION` and `OLLAMA_KV_CACHE_TYPE`, and
neither pinned value is the documented default. Reading a knob from this
process's environment, or assuming an unset knob means the default, is wrong
on those machines. Restoring a prior value read that way would be worse than
wrong: it would write a setting the daemon never had.

**In-flight requests are severed, not drained.** The shutdown path closes the
server rather than draining it. The disclosure this milestone requires is a
statement of fact, not a hedge.

**The desktop app kills stray servers by image name, not by port.** A scratch
instance is a valid target for that sweep, so an owned instance must not be
mistakable for one.

The consequence is that the owned-instance path needs no new mutation
authority at all, while the in-place restart needs a consent subsystem that
does not exist yet. So the order inverts: five shippable steps that mutate
nothing come before any restart code.

- [x] **Separate listener inspection from listener ownership.** The owned
      check still asserts a loopback row held by the expected process. The
      read-only inspector names the process bound to the measured port on
      either address family, and it fails closed when that row is missing,
      unreadable, or shared. Tracked as
      [issue 14](https://github.com/blisspixel/fitr/issues/14).
- [x] **Per-key configuration provenance.** The configuration account records
      how each present start-time knob was observed. A daemon-log reading and
      a value sealed from a child fitr launched may be cited by a later
      restore. A copy of the listening process environment may not. An absent
      key does not inherit the map's reading. A value nobody observed stays
      unobserved. fitr does not restore a value and does not restart the server.
- [x] **A read-only ownership report.** Say whether the serving process is a
      user session process or a supervised service, which supervisor holds it,
      and whether its socket is loopback-only. Print it (`fitr tune --ownership`);
      change nothing.
- [x] **`--no-mutate`.** Established on `fitr tune` and `fitr apply` with a
      print-only contract (`--no-mutate=false` is refused) before anything can
      mutate, so the escape hatch predates the hazard.
- [ ] **`fitr tune --scratch`.** Sweep knobs on a fitr-owned instance. Cache
      dtype is already in the device key, so the sweep separates its own
      evidence with no new machinery, and the owned Windows and Linux launcher
      already seals these two knobs into its launch digest. This is close to a
      loop over an existing field. Extend the launcher beyond Windows and Linux
      before claiming the command is available on macOS.
- [ ] **Only then, `fitr tune` against the user's own server.** Confirmed,
      never silent, never a default, and refused outright against a supervised
      service until the supervisor itself is driven rather than the process.
      Say what a restart costs before asking, restore the prior value only when
      its provenance permits, and verify the server came back before reporting
      success.

## Team endpoint qualification

The first team decision is whether a candidate endpoint can take a defined
class of traffic under the team's latency, failure and task requirements.
Use fitr's existing serving bundle, work verifiers and experiment comparison
rules as the starting points. Measure the endpoint from the team's client
perspective. Add backing-engine claims only when supported by independent,
request-bound observations.

### Build order

1. **Qualify one explicitly named staging endpoint.** Seal a workload, a
   bounded arrival schedule, input and output size classes, deadlines,
   request and token budgets, warmup, and cache intent. Start with synthetic
   traffic on a scoped key. Default to a plan preview and require approval
   before sending load. Keep client system identity, endpoint alias, and
   independently supplied deployment identity distinct. An opaque endpoint
   can still answer client latency and completion questions.
   `fitr experiment endpoint` previews and approves bounded synthetic tests,
   including optional arrival schedules, synthetic size classes, client latency
   targets, offered vs dispatched timing, `missed_schedule` disposition, and
   separate completion/target/verified counts while keeping defaults at 20
   requests / 30s / 120s / 32 output tokens. Live validation on a direct GPU
   vLLM endpoint remains open.
2. **Add one native vLLM receipt.** Pin the engine release and image,
   artifact and tokenizer revisions, context cap, GPU topology and
   parallelism. Read a bounded allowlist of metrics under a read-only
   credential. Correlate per-request timing where available and preserve
   aggregate metrics as window-level observations. Exercise a direct GPU
   staging endpoint before implementing the SGLang counterpart. Use the
   [vLLM metrics](https://docs.vllm.ai/en/latest/serving/metrics/) contract and
   compare the same traffic with [vLLM bench serve](https://docs.vllm.ai/en/latest/cli/bench/serve/).
   Verify separate access controls for the metrics route in staging. vLLM's
   chat API key protects only selected path prefixes. See the
   [vLLM security guide](https://docs.vllm.ai/en/stable/usage/security/).
   [#172](https://github.com/blisspixel/fitr/issues/172) starts with the
   isolated v0.34.0 CPU fixture recorded for fitr 0.11.23. The offline
   `fitr experiment vllm-counters` command replays the saved window. Match
   exact metric identities across scrape windows. Keep decreases, missing series and
   changed label sets visible. A nondecreasing counter alone cannot exclude
   a reset between scrapes. Use the
   [Prometheus counter contract](https://prometheus.io/docs/concepts/metric_types/#counter).
   For per-request timing, verify support for vLLM's
   [opt-in response metrics](https://docs.vllm.ai/en/latest/features/per_request_metrics/)
   on the selected build and measure the overhead separately. Preserve
   missing timings when a response covers multiple generations and the
   runtime cannot attribute timing to that work.
3. **Compare two deployable configurations.** Interleave a baseline and
   challenger at identical offered rates and workload mixes. Report offered
   and achieved request rates, client and observed server queueing, TTFT,
   completion latency, failures, and throughput meeting declared latency
   targets. Use a separate independently verified task outcome and show its
   denominator. Have a fresh staging run confirm any passing candidate.
4. **Attach the result to a team workflow.** Make a shareable evidence bundle
   that strips credentials, hostnames, prompts and raw device keys. Allow a
   release gate to verify evidence against a team policy. Rehearse route
   changes, throttling and replica loss in an isolated staging namespace
   before a production canary. The team's serving system keeps responsibility for
   deployment, routing, access controls and rollback.

The first milestone is one direct staging endpoint with measured client
latency, an independently verified task, an explicit workload envelope and
a receipt that another operator can verify. Identifying the serving replica
requires request-bound evidence alongside fleet gauges and route aliases.

### From one machine to a fleet

Extend the unit of evidence in steps. A host observation describes one
hardware and software fingerprint. A serving observation describes traffic
through one endpoint. A fleet qualification binds the workload, topology,
route policy and evidence window to a deployment revision. Each layer can
be reviewed independently.

| Scale | Runtime and hardware candidates | Decision to validate |
| --- | --- | --- |
| Home or developer workstation | Ollama and [llama.cpp](https://github.com/ggml-org/llama.cpp) across CPU, CUDA, ROCm, Vulkan and Metal builds. [MLX LM](https://github.com/ml-explore/mlx-lm) on Apple silicon. LM Studio and LocalAI offer compatible endpoints. [Strata](https://github.com/mehbul/strata) is a separate Windows AMD placement trial. | Establish exact artifact, configured slots, effective context and placement on that machine. Verify Strata placement and its worker identity with a pinned build on AMD hardware. |
| Dedicated box or shared accelerator node | [vLLM](https://docs.vllm.ai/en/stable/getting_started/installation/index.html) and [SGLang](https://docs.sglang.io/) first. Pin the exact accelerator backend and image for CUDA, ROCm, XPU or an accelerator plugin. | Verify interactive and batch workload envelopes, memory reserve, concurrency and a service latency target. Qualify each backend and hardware pair separately. |
| Multi-node or multi-tenant fleet | [llm-d Router](https://github.com/llm-d/llm-d-router), [KServe](https://kserve.github.io/website/docs/model-serving/generative-inference/overview) or [NVIDIA Dynamo](https://docs.nvidia.com/dynamo/latest/) over the engine selected by the operator. Use [LiteLLM](https://docs.litellm.ai/docs/proxy/virtual_keys) for scoped credentials and budgets where deployed. Include TensorRT-LLM as a distinct engine. | Verify queue and latency at the client, route and replica provenance, eviction behavior and service during an approved staged replica loss. Separate route fallback and retry traffic from successful task outcomes. |

The December 5 upstream review found strong community activity around
Ollama, llama.cpp, vLLM, SGLang and LocalAI. The hosted runtime and fleet
work should start where it has a testable upstream contract and available
native hardware. Keep [TGI](https://github.com/huggingface/text-generation-inference)
on the compatibility list for existing deployments because its repository
is archived. Use [LM Studio's compatible API](https://lmstudio.ai/docs/developer/openai-compat)
or [LocalAI](https://localai.io/) for protocol probes and qualify runtime
identities separately.

For a fleet purchase or upgrade, start with a small staging slice with the
intended accelerator, interconnect and runtime. Record per-node memory,
topology and placement as well as the device count. Capture model, quant,
tokenizer and template revisions, engine and scheduler versions, parallelism,
cache policy, and the route clients actually use. Different replicas and
backend revisions remain distinct until the evidence can bind them.

Use a seeded open-loop arrival schedule for capacity and tail latency. Use
a separate multi-turn profile with think time for user and agent workflows.
Keep offered, dispatched, completed, on-time and independently verified
requests separate. Run both a representative input and output mix and a
long-context stress case. Count timeouts, retries, cancellations and rejected
requests. Measure soak and overload separately. Use [GuideLLM](https://github.com/vllm-project/guidellm/blob/main/docs/en/getting-started/benchmark.md)
or [vLLM bench serve](https://docs.vllm.ai/en/latest/cli/bench/serve/) as an
external load driver where useful. Record driver version, stopping bounds,
   seed, dataset digest, actual offered schedule and generator queue time.
   Reject a capacity claim when the load generator cannot sustain the
   schedule within its declared tolerance. Use [AIPerf's distributed load generator](https://docs.nvidia.com/dynamo/latest/digest/aiperf-benchmarking)
   when one client is the bottleneck. The [MLPerf Inference LoadGen rules](https://github.com/mlcommons/inference_policies/blob/master/inference_rules.adoc)
provide a reference for arrival timing and latency reporting.

Use the existing fitr verifier contracts for task outcomes. Import only
version-pinned verifier evidence from a selected harness such as
[Inspect AI](https://inspect.aisi.org.uk/) or the frozen SWE-rebench reference
pack. For coding agents, record harness/model revisions, tool policy, step
budget and verifier result. Record effective prompt and tool-schema digests,
template and parser revisions, and the API route. Verify completion of tool
arguments and delivery of tool results across turns. Measure time to usable
tool call and validated output for interactive work. See
[Dynamo's multi-turn harness study](https://docs.nvidia.com/dynamo/latest/digest/agentic-harnesses)
for the effect of parser and prompt-prefix changes. Compare baseline and
candidate at the same declared traffic and workload policy. Require fresh
confirmation for the proposed deployment.

### Evaluations on larger hardware

Use three evaluations for a change that matters to a team:

| Evaluation | Keep fixed | Primary output |
| --- | --- | --- |
| Quality and safety | Declared case IDs, prompts, tool policy, verifier, token and step budgets, seeds, and candidate artifacts | Paired outcomes by task family, unexplained differences, missing cases and verifier failures. |
| Service capacity | Arrival schedule, request size and output reserve, workload mix, stopping bounds, and active deployment | Offered and achieved load, client and server queue evidence, latency tails, refusals, retries and completions meeting the stated latency targets. |
| Deployment resilience | Baseline, canary and rollback identities, acceptance policy, and approved failure schedule | Verification under scale-up, route fallback, throttling and replica loss, with missing correlation kept visible. |

Pilot a short sample before spending a full run budget. Then freeze the
holdout IDs and assign disjoint shards deterministically. Keep case ID,
attempt ID, shard owner, seed and terminal reason so resumes retry only
eligible unfinished work and overlapping shards cannot count twice. For
paired A/B runs, counterbalance order and match workloads across time
windows. Treat replications within one task family as clustered evidence.
Preserve cancellation, infrastructure failure and unavailable verifier
results separately from wrong answers. Require independent validation of the
effects the user cares about, including produced files, valid tools or
answers at genuinely populated context.

Seal the practical improvement required to change a deployment and the
maximum elapsed time, requests and tokens before starting. Use the pilot to
find broken routes, test verifiers and bound the full schedule. Keep pilot
cases out of confirmation. Repeat candidate and baseline in matched time
blocks with only the declared treatment changed. A topology change belongs
in an explicitly paired experiment, with each deployment retaining its own
identity and receipts. Ordinary saved-run comparisons stay within their
existing identity rules.

Record harness concurrency and batch policy separately from tensor,
pipeline, data and expert parallelism on the inference engine. Preserve
observed request overlap, prompt-cache state and served model identity
where available. Run clean and warm cache profiles separately. Caches of
harness responses can accelerate debugging. A replayed response contributes
no fresh inference timing. A larger accelerator pool can change packing
and queueing as well as capacity, so recheck quality under the chosen
production configuration. Record whether batch invariance was enabled.
For vLLM, even reproducibility features are scoped to the same hardware and
engine version, and batch invariance can change performance. A seed is a
recorded control, with repeatability measured separately.
See [vLLM reproducibility](https://docs.vllm.ai/en/stable/usage/reproducibility/)
and [batch invariance](https://docs.vllm.ai/en/stable/features/batch_invariance/).

Use [Inspect eval sets](https://inspect.aisi.org.uk/eval-sets.html) for
resumable workloads, [lm-evaluation-harness](https://github.com/EleutherAI/lm-evaluation-harness/blob/main/docs/interface.md)
for pinned model-task comparisons, and the existing reference pack for the
frozen coding subset. A separate load driver such as
[GuideLLM](https://github.com/vllm-project/guidellm) or
[AIPerf](https://github.com/ai-dynamo/aiperf) owns pacing and requests.
Record its full visible schedule and denominator, including driver-side
delays and offered requests that missed the deadline. Record scheduled
arrival, actual dispatch, first token and completion separately. Count
transport retries as attempts, with one outcome per original request.
CLI load tools can report requests meeting timing objectives as goodput.
Join those observations with independent verifier results before reporting
the rate of correct on-time work. Keep unverified outcomes visible.
Require a single original request ID with distinct attempt IDs and match
each terminal verifier report once. Preserve duplicate, missing and
ambiguous joins. Measure client latencies from the client's own clock and
keep server durations distinct. Include the verifier's completion time when
the service promise is time to validated output.
See [GuideLLM's goodput definition](https://vllm-project.github.io/guidellm/latest/reference/guidellm/schemas/benchmark/goodput/).
Carry harness versions and verifier evidence into fitr for review. Plan
tail sample size and desired precision before claiming p95 or p99. Quantify uncertainty
alongside any reported tail. The [MLPerf benchmark rules](https://docs.mlcommons.org/inference/benchmarks/)
are a useful example of publishing an accuracy requirement alongside
latency and throughput.

The first large-hardware acceptance is a bounded staging run on one direct
GPU endpoint, with an independent task verifier, a request budget and
observable queueing. Include an interactive coding or document case, a
long-context case and a batch case if the intended deployment serves them.
Next run the same declared workload through the gateway and repeat against
the smallest viable and proposed topologies to measure scaling efficiency.
A procurement decision can compare validated, on-time work per cost and per
unit of energy after measuring a representative workload and accounting for
costs on the same boundary. A GPU sensor can describe that GPU. Whole-system
energy needs a meter covering the system and the same run window.
See [MLPerf data center power methodology](https://mlcommons.org/benchmarks/inference-datacenter/).

## Model-set, soak, and serving experiments

Three families, each with its own schema and comparison domain, none of them
entering the single-model Board. Serving comes first because it builds the
concurrency instrument the other two report through.

**Serving.** Total and per-request token throughput, nonempty completions per
exposure time, and TTFT distributions at a declared client concurrency. fitr
measures its client queue separately from dispatch-to-completion time.
llama-server exposes a preflight configured slot count. Ollama keeps the
level declared-only. Simultaneous activity requires an observation during
load. Warm-up is explicit and excluded. A percentile needs the sample size
that supports it.
Serving is implemented via `fitr experiment serving` (`fitr.experiment.serving.plan.v1`, `fitr.experiment.serving.analysis.v1`, `fitr.experiment.serving.bundle.v1`).

**Model sets.** `fitr experiment modelset plan` seals the ordered artifacts,
roles, requested contexts, and placement intentions before any observation is
read. `classify` derives `fitr.experiment.modelset.analysis.v1` from that plan
and one recorded body. The claim is unresolved, and `co_resident` is false.
The report does not enter the single-model Board. Isolated measurements are
never summed into a co-residency claim. Ollama cannot discharge it.
`loadedModels` copies runner pointers under `loadedMu`, releases that lock,
and then reads each runner's memory under a separate lock. That is the racing
pair fitr refuses, inside one HTTP response, so the sum is still not a
receipt. A llama-server router list is a candidate observation only after its
handler is shown to read membership and byte figures as one observation. A
sleeping or offloaded model is spill, not residency, and is recorded as such
rather than counted as loaded. This command does not contact a runtime. The
simultaneous observation is still open.

Byte figures from either runtime are the runner's own allocation accounting
rather than an independent residency reading, and per-process accelerator
memory is unavailable on Windows WDDM, so on the platform fitr is most often
run there is no second source to corroborate them.

**Soak.** Performance drift and accepted work over time. The finding that
shapes this: a sustained run has been observed where tool-call emission
collapsed while throughput stayed healthy, so a soak that watches only speed
would have reported a clean run. Drift is therefore a trajectory of ordered
windows, never a single scalar, and a soak may report validated-outcome drift
only when an independently verified bounded workload is part of the experiment.
That makes soak depend on the generalized workload receipts in build-order item
4, which is why it is last.

## Finding a configuration, and knowing when not to claim one

The knobs interact and the search space is large, so the appeal of an automatic
optimizer is obvious. The constraint that shapes it is not the search method.
It is that most of the differences people want to tune for are smaller than
this instrument can resolve at the repeat counts anyone will wait for.

At the 1.6 percent coefficient of variation measured on one device, three
repeats give a 95 percent interval of about four percent on the mean, so two
configurations do not separate until they differ by roughly eight. At five
percent variation, three repeats give about twelve. Confirmation already
requires separated intervals and already refuses a winner when they overlap,
which is the correct behavior, but it currently discovers that after spending
the time rather than before.

So the first thing to build is not a search. It is a preflight that computes
whether the declared budget could resolve the difference being asked about, and
refuses with the repeat count that would be needed. A run that cannot answer
the question is better refused in a second than concluded in an hour, and this
is the same discipline that already refuses a ranking when configuration is
unobserved. A timed `fitr experiment confirm` now does that for the
non-overlapping t-interval rule. The coefficient of variation comes from a
claimable result on the same device and verified context. The 1.6 percent
figure below is one device's observation and is not a default.

The second thing is validity, because the published tooling is weaker here than
its confidence suggests. One widely used benchmark reports a dispersion figure
computed in a way that overstates it substantially. Stock warmup biases prompt
processing measurably. Running all repeats of one candidate together confounds
thermal drift with the candidate, and that bias does not shrink with more
repeats, so ordering must be randomized rather than merely repeated. A
new context experiment seals a seeded permutation of its windows before the
first request. A confirmation still measures each candidate as one block.
Prompt caching is on by default in both engines. A zero cached-token count
is the seal that a prefill or loaded-TTFT timing is what it claims. A
nonzero count fails that seal. Unknown cache stays unproven. Request TTFT
does not claim to be uncached.

Only then a search, and a modest one. Methods that need on the order of a
hundred evaluations do not fit a desktop budget where each evaluation costs
minutes, and short-run proxies are not valid here because the start-time knobs
change what the run is. Racing a small candidate set on a shared seed, blocked
and randomized, discarding candidates as they fall out, fits the budget that
exists. Whatever survives goes through the existing fresh confirmation rather
than being reported from the data that selected it.

- [x] Confirmation preflight: refuse a comparison the budget cannot resolve,
      naming the repeat count that would resolve it. Confirmation candidates
      are still measured as blocks.
- [x] Randomize the sealed context-point order and seal that permutation in
      the plan digest, so drift is not loaded onto the last declared window.
      A confirmation still measures each candidate as one block.
- [x] Treat a nonzero cached-token count as a failed validity seal for any
      timing that claims to be uncached. Unknown cache stays unproven. The
      observed number remains visible and is not a quality zero. Request
      TTFT does not claim to be uncached.
- [x] A typed contract for start-time-only knobs. A difference is a restart
      boundary and needs a fresh measurement from a process started with the
      new value. fitr does not restart the server. Request knobs, including
      num_ctx, are not that boundary. A confirmation still measures each
      candidate as one block.
- [x] A configuration account with per-value provenance. A value read from
      the serving runtime is measured. A sampler field stored in the artifact
      is declared. A value this tree supplies because nobody set it is a
      runtime default. An unread runtime, a historical record, and this
      process's environment stay distinct and are not filled in as a
      measurement. The account is not a ranking. A confirmation still
      measures each candidate as one block.

Named tiers rather than a continuous slider, and no global score. A
configuration that is faster and worse is not better, and the frontier is the
honest output when the floors do not separate the candidates.

## Quantization health

A model quantized too far keeps producing fluent text. That is not an accident
of particular builds: the language-model head preferentially preserves
high-ranked tokens, so surface fluency is structurally the last property to
break, and a reader who judges by reading the output will judge wrong. The
decision margin behind each token collapses long before the prose does.

This is the sharpest case of the product's own thesis, and the evidence that a
serving API can support is narrower than it first appears.

**What the wire cannot give.** Perplexity and true KL divergence both need
teacher-forced scoring over the full vocabulary. No local serving API offers
either: top-k alternatives are capped, and there is no scoring endpoint. They
stay refused rather than approximated, and fitr will not shell out to a
separate binary to obtain them, because a single static binary is a product
property rather than a packaging convenience.

**What the wire does give.** Native Ollama `POST /api/chat` documents
`logprobs` and `top_logprobs`. llama-server documents capped alternatives on
`/completion` when `n_probs` is set. Ollama's OpenAI-compatible chat route
documents logprobs as unsupported, so that route cannot feed the probe. A
single-token forced-prefix probe at a fixed seed can then report three finite
observations: the margin between the first and second returned choice, the
rate at which two configurations choose the same token at the same position,
and a divergence over the returned alternatives, named as the truncated
quantity it is rather than as KL. The confirmation preflight, the
context-point permutation, and the uncached-timing seal are in. The probe
still waits until a confirmation measures candidates in a sealed randomized
order.

**What it must compare against.** A margin distribution alone says nothing.
The comparison is a sibling artifact of the same base at higher precision,
under the required-equal factors the configuration frontier already checks,
and every such comparison needs a self-against-self run first to establish the
noise floor that separates a real difference from the same model twice.

**Why execution stays the floor.** An audit of published artifacts found
several that were silently defective, scoring zero across every task while
their output statistics sat inside the healthy range. Surface heuristics could
not have caught them; running the tasks did. Any health signal added here
supplements the behavioral battery and does not replace it.

- [x] Paired quant comparison using the evidence already available: behavioral
      families, degeneration statistics, structured-output and tool-channel
      failure rates, with the cache dtype treated as part of the configuration
      rather than an afterthought, and a mandatory self-against-self baseline.
      An absent `OLLAMA_KV_CACHE_TYPE` is not the same configuration. A need
      is above that floor only when the repeated artifact measured the need
      and the family sign test separates a larger discordant count. The
      result is a configuration difference, not a ranking and not a
      quantization attribution. Inconclusive checks stay out of the fail count.
- [ ] A ranked-alternatives probe, once the sealed-plan shape above exists.
      Margin, same-choice rate and truncated divergence, each reported as a
      finite observation at declared positions rather than as a model-wide
      score.
- [x] Refuse perplexity and KL divergence explicitly in the documentation, so
      their absence reads as a boundary rather than an omission. The exact
      names `perplexity`, `kl_divergence`, and `kld` are refused decision
      metrics. They need teacher-forced scoring over the full vocabulary,
      which no local serving API provides. fitr does not approximate them
      and does not shell out. A misspelled name stays an ordinary rejection.
      The boundary is in [decisions](docs/decisions.md) and
      [design](docs/design.md).

## Later: loop extensions

These features must preserve the evidence contract.

- [ ] **Real vision tasks.** Add them only when the evidence and scoring path is
      as explicit as the text path.
- [ ] **Native desktop clients.** Consider SwiftUI/AppKit, WinUI 3, and GTK 4
      only after the terminal information architecture is proven. See
      [interface](docs/interface.md).

## Intentionally deferred

| Item | Why it waits |
|---|---|
| Community SKU profiles | Real measured gates are required. `fitr profiles new` already creates an explicitly uncalibrated local profile. |
| Battery changes in `spec/` | Gate changes need lineage-verified pairs across at least two devices and two model families. |
| Automatic server-mutating tune sweeps | Context and quant experiments begin in 0.10, but changing process-wide runtime settings still requires the explicit restart and restoration contract in the tune milestone. |
| Parallel ordinary scored inference | Shared GPU work produces plausible but invalid timing data. A separate serving-test schema may measure declared concurrency without entering ordinary rankings. |
| Arbitrary executable user tasks | The 0.11 bounded workflow prototype requires an isolated verifier boundary. Unrestricted code from task JSON remains out of scope. |
| Long-context needle tests | They add depth coverage but do not block the core local decision loop. |
| Public leaderboard | Cross-device ranking contradicts the product's evidence model. A shipped catalog is not this: it groups candidates by what fits, which is reproducible arithmetic, and never orders them by quality, which is not. |
| LLM-as-judge correctness | Computed ground truth remains the default wherever mechanical grading is possible. |

## Shipped history

| Release | Milestone |
|---|---|
| 0.2.0 | Calibration reports and local device-profile scaffolding |
| 0.3.0 | Closed advise, run, and apply basics; terminal data views and optional retonr export |
| 0.4.0 | Full-screen terminal monitor, immutable history, and presentation contracts |
| 0.5.0 | Evidence integrity, reproducibility receipts, same-base lineage, and family-stratified aggregation |
| 0.6.0 | Installed inventory as the default `fitr` surface |
| 0.7.0 | Context-fit table with weights, KV, buffers, and headroom |
| 0.8.0 | Inventory fit tiers, Inventory TUI view, and one next-command grammar |
| 0.9.0 | Serving versus measured context, compact inventory windows, and named advise through `fitr <model>` |
| 0.9.1 | Bug fixes for loaded resident fit, serving-context identity, backend selection, and inventory filtering |
| 0.9.2 | Exact saved-model identity, timezone-correct history selection, and fail-closed installer verification |
| 0.9.3 | Hardening source release; superseded because its Linux artifacts linked to glibc |
| 0.9.4 | Static Linux correction plus lock, probe, evidence recovery, atomic output, receipt, and reproducibility hardening |
| 0.9.5 | Backend and GGUF boundary hardening, bounded local inputs, deterministic profiles, cancellation fixes, and Apache License 2.0 |
| 0.9.6 | Duplicate-key JSON rejection, fail-closed model inventory, bounded discovery and control calls, and portable task-file boundaries |
| 0.9.7 | Second-machine correctness: the fit verdict restored on Ollama, device identity sealed and gated, untrusted GGUF and task-file input hardened and fuzzed, the KV dtype remedy, whole-loop live coverage, and a static analysis gate |
| 0.9.8 | Output that fits: every surface composed to a resolved width, verdicts given a structure the renderer can lay out, sparklines refused where the data cannot support them, and the transport retry that stopped discarding completed runs |
| 0.9.9 | Evidence correctness, native tool-channel behavior, package decomposition, the Linux and macOS native acceptance matrix, and exact-commit release gates |
| 0.9.10 | Non-persistent PowerShell installs, HTML performance and capacity parity, central validated analysis, fail-closed unified-memory advice, display-only history preservation, and hardened Board actions |
| 0.9.11 | Distinct latency states, exact-context runtime allocation attribution, scoring-policy compatibility, secure self-update, native RTX 4090 validation, and terminal evidence polish |
| 0.9.12 | Module-independent Windows update handoff, encoded hidden helper execution, and end-to-end deferred replacement coverage |
| 0.10.0 | Decision specifications, typed context and configuration experiments, fresh confirmation, and the first bounded validated-work contract |
| 0.10.1 | Lowercase product language, wide master-detail Board, exact uncertainty tokens, and deterministic README product photography |
| 0.10.2 | Typed capacity policy, timestamped availability, pre-observation component projections, observed safe-budget fit and headroom, and renderer-neutral capacity explanations |
| 0.10.3 | Centralized diagnosis presentation, direct prefill-slower-phase diagnosis, runtime artifact identity, wide master-detail history, selection-aware help, and decision-relative explanations |
| 0.10.4 | Private candidate inbox, bounded planning, portable agent skill, and live terminal activity controls |
| 0.10.5 | Quality-first role screening, fixed preferences and uncertainty, canonical evidence attachments, and read-only cleanup planning |
| 0.10.6 | Fresh weighted role confirmation, explicit selection and rollback, capacity and context preflight, and read-only MCP evidence tools |
| 0.10.7 | Immutable public HF file metadata, separate declared hashes, explicit dependency gaps, private no-overwrite receipts and source terminal cards |
| 0.10.8 | Private source associations, individual source-aware plans, explicit receipt selection and concurrent inbox capture protection |
| 0.10.9 | Bounded local artifact hashes, explicit source mappings, immutable observation receipts and separate runtime/capacity/quality gaps |
| 0.10.10 | Official MCP SDK acceptance with pinned dependencies and explicit Ollama remote-provenance rejection across local measurement paths |
| 0.10.11 | Bounded auto fitting for an installed shortlist, an owned Windows runtime, resource gates and fresh confirmation; a consistent terminal identity |
| 0.10.12 | Read-only MCP selection status for managed incumbents, bounded local path resolution and expanded official SDK acceptance |
| 0.10.13 | Collectable context-quality scorecards and lock, interrupt and evidence corrections |
| 0.10.14 | Ordered source screening, complete-header component projections, GGUF metadata corrections, context-quality HTML/TUI surfaces, precise comparison gaps and current MCP/package acceptance |
| 0.10.15 | Source screening persistence, 1-command installer onboarding, usable-context role scorecards, runtime support profiles, component & download plans, boolean recurrent projections, generalized workflow evidence, and serving concurrency experiments |
| 0.11.0 | Owned document-context collection and fresh confirmation inside fitting, and the pinned pi-workspace session. Live oversized-prompt, Pi-process, and native local-model checks remain open. |
| 0.11.1 | Workload plain text keeps the sealed contract in the header and inside the terminal width. Auto status reads a sealed document schedule from its sibling store. |
| 0.11.2 | Guided fitting and evidence/privacy corrections; live oversized-prompt and Pi-process acceptance remain open. |
| 0.11.3 | Read-only Omarchy bar widget and `fitr desktop` status, install, remove and confirmed local benchmark; Omarchy session acceptance remains open. |
| 0.11.4 | Listener evidence, scan order, boundary probes, and Linux execution corrections. A sandbox that does not start is an error. |
| 0.11.5 | Configuration provenance, an uncertified reasoning-effort comparison, cleanup that scans again and does not delete, a named missing sandbox, and a recorded external-reference pack that does not launch a harness. Live oversized-prompt, Pi-process, native local-model, overnight sizing, and Omarchy session checks remain open. |
| 0.11.6 | Records the partial Omarchy 4.0.5 session of the published 0.11.5 binary, and the embedded plugin readme points at that record. The bar chip is one state word and hides when no role is stored. The panel keeps the model, the gaps, and the next action. The 0.11.5 session was not repeated as a measurement of this binary. After publication, this binary showed the short chip on Omarchy 4.0.5. A qualified selection and an allowlisted click remain open. |
| 0.11.7 | Scoring policy v9 stores a coding extraction miss as INCONCLUSIVE. The plain column prints INCL. A trial that never started stays SKIP. A sealed policy v8 card keeps the SKIP tag. The official MCP SDK job runs on CPython 3.15.0, and mcp stays at 2.2.0. The live oversized-prompt, Pi-process, native local-model, overnight, qualified-selection, and allowlisted-click checks remain open. |
| 0.11.8 | New pi-workspace plans seal fitr.pi-preservation.v1 and read the corrected port from the task file. Historical plans keep six checks. Token conditions are a separate unsubmitted receipt, fitr.context-token-account.v2. The live oversized-prompt, Pi-process, native local-model, overnight, qualified-selection, and allowlisted-click checks remain open. |
| 0.11.9 | Recognizes the exact llama.cpp overflow sentence that Ollama 0.40.4 returns, so that refusal is context_limit. One Go-template run on Ollama 0.40.4 kept window 2048 and reserve 128, and the 8192-byte tier was context_limit. The module and CI toolchain are Go 1.27.3 after GO-2026-6809. The Jinja half, the Pi process, the native local-model check, overnight sizing, qualified selection, and an allowlisted click remain open. |
| 0.11.10 | Retains the first 2048 bytes of Qwen3.5-0.8B.Q4_K_M.gguf from Khide/Qwen3.5-0.8B-Beam-ToolRouter-GGUF commit 22be680375651abdd30f4b771b7908a84cba5771. The boolean array matches llama.cpp 4a89937354190cef5a97baf8eeb17336105eb72d: 18 recurrent decoder layers, 6 full-attention decoder layers, and one non-recurrent prediction slot. Fixed state is 20201472 bytes and stays constant as context grows. Source screening of the truncated prefix stays unresolved. The prediction-slot KV tensor, sequence planes, and a measured resident total stay outside the projection. The Jinja half, the Pi process, the native local-model check, overnight sizing, qualified selection, and an allowlisted click remain open. |
| 0.11.11 | Seals `fitr experiment modelset` for an ordered set and derives an unresolved report with `co_resident` false. One Ollama process-list body is not one observation: membership is copied under a lock that is then released, and each runner's bytes are read afterward. A sum of isolated sizes, llama-server props, an unpinned router body, an empty OpenAI list, and a sleeping row do not establish co-residency. The command does not contact a runtime, and the result does not enter the single-model Board. The simultaneous observation, spill and eviction receipt, and exact-context OTHER remain open. Rows 7 and 8 stay open. `fitr suggest` names the library tags checked on 2026-11-12 (qwen3.5 at 2b, 9b and 27b, qwen3:8b, gemma4:e4b, gemma4:26b, gpt-oss:20b, qwen3-coder:30b). A review date more than 45 days old prints that age and does not search. Weight fit stays the registry manifest against the same budget. The module and CI toolchain are Go 1.27.4 after GO-2026-6859 in net/http. The release workflow now uses 1.27.4. |
| 0.11.12 | Keeps llama-server `/props` readable when `chat_template_caps` contains a non-boolean value. llama.cpp b12359, the binary release of v1.0.0 commit b1b770d, writes `reasoning_effort_levels` as a string array beside the boolean flags. Native acceptance uses that build. A coding pass or fail is stored only when the sealed execution policy is bubblewrap isolation and each scoreable observation has a validating verifier receipt. A disabled or unsafe count stays rejected. A mistyped command or flag is a usage notice and is not sent to a runtime. Guided plan approval holds the fitting lease and does not start from a stale preview. `opentelemetry-api` is 1.45.2. No dependency was added. Rows 7 and 8, the simultaneous observation, spill and eviction proof, and exact-context OTHER stay open. The Jinja half, the Pi process, and the native local-model check remain open. |
| 0.11.13 | Shows recovered tool results beside an accepted workload outcome. New plans seal `fitr.workload.analysis.v3`. A failed, malformed, or denied tool status is distinct from verifier rejection. Process counts, including explicit zeros, stay observations. Historical plans keep analysis v2. A GGUF that declares `num_loops`, `recurrent_kv_cache_mode`, or a scalar loop layer count is looped. The KV projection is withheld with reason `looped-architecture`. A missing key is not filled in. A wrong shape is unmeasured. The file count is not the serving configuration, and a publisher recommendation that the artifact does not carry stays unobserved. A serving loop count or cache mode enters the sealed manifest only when the runtime reported it or the run was started with it. llama.cpp b12359 does not report a loop count. Two sealed results at different loop counts or cache modes are different configurations. The optional loop experiment axis stays out. Rows 7 and 8, the simultaneous observation, spill and eviction proof, and exact-context OTHER stay open. The Jinja half, the Pi process, and the native local-model check remain open. |

Release notes and artifacts are on the
[GitHub releases page](https://github.com/blisspixel/fitr/releases).
