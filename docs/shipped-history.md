# Shipped history

See the [current roadmap](../ROADMAP.md) for outstanding acceptance work and
[release acceptance](release-acceptance.md) for checks on specific builds.
These entries describe capabilities and limits at the time of each release.

## Release milestones

| Release | Milestone |
|---|---|
| 0.11.38 | Answer memory fit on CPU-only Linux before a load, for a dedicated machine and beside open applications. Reject CPU allocations smaller than the artifact, project Gemma 4 sliding-window caches, accept Ollama thinking controls, read a packaged Linux Ollama service through the system journal so its runs can be ranked and compared, keep evidence usable after a model unloads, and warn when CPU-only speed is measured on a busy machine. Verification draft while the [Windows hold](release-acceptance.md#windows-release-hold-for-01134) stands. The v0.11.37 tag was not released. |
| 0.11.33 | Separate Linux client GTT from adapter growth and require simultaneous footprint evidence. See the [release receipt](release-acceptance.md#01133-release-receipt). |
| 0.11.32 | Seal actual candidate block order and reject identity changes before inference. See the [release receipt](release-acceptance.md#01132-release-receipt). |
| 0.11.31 | Measure cold prompt depth and paired prefill, bind speculative pairs, check Linux APU reserves and report ordered workload coverage. See the [release receipt](release-acceptance.md#01131-release-receipt). |
| 0.11.30 | Record Linux listener and launch evidence, buffer-log reconciliation and paired prefix controls. See the [release receipt](release-acceptance.md#01130-release-receipt). |
| 0.11.29 | Align fitting guidance, protect updater errors and verify owned setup and fitting receipts. See the [release receipt](release-acceptance.md#01129-release-receipt). |
| 0.11.28 | Fix owned Linux runtime supervision, library hashing and environment isolation. Refresh dependencies and enable daily proposals with manual review. See the [release receipt](release-acceptance.md#01128-release-receipt). |
| 0.11.27 | Add Linux owned launch, runtime and memory observations, depth and A/B plans, paired tool checks, record-pair requalification, matched token plans and harness bindings. Live hardware and harness acceptance remain separate. |
| 0.11.26 | Account for quantized cache block scales, use policy v10 for monotone verdicts and report listener ownership. |
| 0.11.25 | Accept the Ollama 0.40.21 license list and bind the declared serving context in owned setup. |
| 0.11.24 | Label advice in GiB and inspect saved staging evidence. |
| 0.11.23 | Preview a bounded, synthetic probe of one named staging endpoint before sending requests. |
| 0.11.22 | Guide the first local Ollama setup, including an approved starter download for an empty store. |
| 0.11.21 | Retry transient Windows sharing conflicts on receipt replacement and read aggregate llama-fit-params estimates. |
| 0.11.20 | Preserves verified CUDA provenance through owned fitting and reads exact router memory fields. A real Windows two-model fitting completed without a qualified candidate. See the [release receipt](release-acceptance.md#01120-release-receipt). |
| 0.11.19 | Shows the loaded llama-server router's model, context, and compute allocations by pool. Windows Vulkan acceptance distinguished the allocation across slots from the per-slot context. See the [release receipt](release-acceptance.md#01119-release-receipt). |
| 0.11.18 | Withholds conventional KV estimates for latent and indexed attention and requires the saved confirmation when reporting a winning fitting. See the [release receipt](release-acceptance.md#01118-release-receipt). |
| 0.11.16 | Gives empty inventory an endpoint-specific next action and documents a shared-memory shortlist and shell-first agent workflow. Linux, macOS and Windows live checks passed. See the [release receipt](release-acceptance.md#01116-release-receipt). |
| 0.11.15 | Updates dependencies and test tooling, names the MCP role tools and their role parameter, and fixes Windows fixture listener identity under a Python venv. Releases verify the completed run results for the exact main commit. Python patch changes keep stable protected check names. Linux and macOS native acceptance and the Windows tagged-binary loop passed. See the [release receipt](release-acceptance.md#01115-release-receipt). |
| 0.11.13 | Shows recovered tool results beside an accepted workload outcome. New plans seal `fitr.workload.analysis.v3`. A failed, malformed, or denied tool status is distinct from verifier rejection. Process counts, including explicit zeros, stay observations. Historical plans keep analysis v2. A GGUF that declares `num_loops`, `recurrent_kv_cache_mode`, or a scalar loop layer count is looped. The KV projection is withheld with reason `looped-architecture`. A missing key is not filled in. A wrong shape is unmeasured. The file count is not the serving configuration, and a publisher recommendation that the artifact does not carry stays unobserved. A serving loop count or cache mode enters the sealed manifest only when the runtime reported it or the run was started with it. llama.cpp b12359 does not report a loop count. Two sealed results at different loop counts or cache modes are different configurations. The optional loop experiment axis stays out. Rows 7 and 8, the simultaneous observation, spill and eviction proof, and exact-context OTHER stay open. The Jinja half, the Pi process, and the native local-model check remain open. |
| 0.11.12 | Keeps llama-server `/props` readable when `chat_template_caps` contains a non-boolean value. llama.cpp b12359, the binary release of v1.0.0 commit b1b770d, writes `reasoning_effort_levels` as a string array beside the boolean flags. Native acceptance uses that build. A coding pass or fail is stored only when the sealed execution policy is bubblewrap isolation and each scoreable observation has a validating verifier receipt. A disabled or unsafe count stays rejected. A mistyped command or flag is a usage notice and is not sent to a runtime. Guided plan approval holds the fitting lease and does not start from a stale preview. `opentelemetry-api` is 1.45.2. No dependency was added. Rows 7 and 8, the simultaneous observation, spill and eviction proof, and exact-context OTHER stay open. The Jinja half, the Pi process, and the native local-model check remain open. |
| 0.11.11 | Seals `fitr experiment modelset` for an ordered set and derives an unresolved report with `co_resident` false. One Ollama process-list body is not one observation: membership is copied under a lock that is then released, and each runner's bytes are read afterward. A sum of isolated sizes, llama-server props, an unpinned router body, an empty OpenAI list, and a sleeping row do not establish co-residency. The command does not contact a runtime, and the result does not enter the single-model Board. The simultaneous observation, spill and eviction receipt, and exact-context OTHER remain open. Rows 7 and 8 stay open. `fitr suggest` names the library tags checked on 2026-11-12 (qwen3.5 at 2b, 9b and 27b, qwen3:8b, gemma4:e4b, gemma4:26b, gpt-oss:20b, qwen3-coder:30b). A review date more than 45 days old prints that age and does not search. Weight fit stays the registry manifest against the same budget. The module and CI toolchain are Go 1.27.4 after GO-2026-6859 in net/http. The release workflow now uses 1.27.4. |
| 0.11.10 | Retains the first 2048 bytes of Qwen3.5-0.8B.Q4_K_M.gguf from Khide/Qwen3.5-0.8B-Beam-ToolRouter-GGUF commit 22be680375651abdd30f4b771b7908a84cba5771. The boolean array matches llama.cpp 4a89937354190cef5a97baf8eeb17336105eb72d: 18 recurrent decoder layers, 6 full-attention decoder layers, and one non-recurrent prediction slot. Fixed state is 20201472 bytes and stays constant as context grows. Source screening of the truncated prefix stays unresolved. The prediction-slot KV tensor, sequence planes, and a measured resident total stay outside the projection. The Jinja half, the Pi process, the native local-model check, overnight sizing, qualified selection, and an allowlisted click remain open. |
| 0.11.9 | Recognizes the exact llama.cpp overflow sentence that Ollama 0.40.4 returns, so that refusal is context_limit. One Go-template run on Ollama 0.40.4 kept window 2048 and reserve 128, and the 8192-byte tier was context_limit. The module and CI toolchain are Go 1.27.3 after GO-2026-6809. The Jinja half, the Pi process, the native local-model check, overnight sizing, qualified selection, and an allowlisted click remain open. |
| 0.11.8 | New pi-workspace plans seal fitr.pi-preservation.v1 and read the corrected port from the task file. Historical plans keep six checks. Token conditions are a separate unsubmitted receipt, fitr.context-token-account.v2. The live oversized-prompt, Pi-process, native local-model, overnight, qualified-selection, and allowlisted-click checks remain open. |
| 0.11.7 | Scoring policy v9 stores a coding extraction miss as INCONCLUSIVE. The plain column prints INCL. A trial that never started stays SKIP. A sealed policy v8 card keeps the SKIP tag. The official MCP SDK job runs on CPython 3.15.0, and mcp stays at 2.2.0. The live oversized-prompt, Pi-process, native local-model, overnight, qualified-selection, and allowlisted-click checks remain open. |
| 0.11.6 | Records the partial Omarchy 4.0.5 session of the published 0.11.5 binary, and the embedded plugin readme points at that record. The bar chip is one state word and hides when no role is stored. The panel keeps the model, the gaps, and the next action. The 0.11.5 session was not repeated as a measurement of this binary. After publication, this binary showed the short chip on Omarchy 4.0.5. A qualified selection and an allowlisted click remain open. |
| 0.11.5 | Configuration provenance, an uncertified reasoning-effort comparison, cleanup that scans again and does not delete, a named missing sandbox, and a recorded external-reference pack that does not launch a harness. Live oversized-prompt, Pi-process, native local-model, overnight sizing, and Omarchy session checks remain open. |
| 0.11.4 | Listener evidence, scan order, boundary probes, and Linux execution corrections. A sandbox that does not start is an error. |
| 0.11.3 | Read-only Omarchy bar widget and `fitr desktop` status, install, remove and confirmed local benchmark; Omarchy session acceptance remains open. |
| 0.11.2 | Guided fitting and evidence/privacy corrections; live oversized-prompt and Pi-process acceptance remain open. |
| 0.11.1 | Workload plain text keeps the sealed contract in the header and inside the terminal width. Auto status reads a sealed document schedule from its sibling store. |
| 0.11.0 | Owned document-context collection and fresh confirmation inside fitting, and the pinned pi-workspace session. Live oversized-prompt, Pi-process, and native local-model checks remain open. |
| 0.10.15 | Source screening persistence, 1-command installer onboarding, usable-context role scorecards, runtime support profiles, component & download plans, boolean recurrent projections, generalized workflow evidence, and serving concurrency experiments |
| 0.10.14 | Ordered source screening, complete-header component projections, GGUF metadata corrections, context-quality HTML/TUI surfaces, precise comparison gaps and current MCP/package acceptance |
| 0.10.13 | Collectable context-quality scorecards and lock, interrupt and evidence corrections |
| 0.10.12 | Read-only MCP selection status for managed incumbents, bounded local path resolution and expanded official SDK acceptance |
| 0.10.11 | Bounded auto fitting for an installed shortlist, an owned Windows runtime, resource gates and fresh confirmation; a consistent terminal identity |
| 0.10.10 | Official MCP SDK acceptance with pinned dependencies and explicit Ollama remote-provenance rejection across local measurement paths |
| 0.10.9 | Bounded local artifact hashes, explicit source mappings, immutable observation receipts and separate runtime/capacity/quality gaps |
| 0.10.8 | Private source associations, individual source-aware plans, explicit receipt selection and concurrent inbox capture protection |
| 0.10.7 | Immutable public HF file metadata, separate declared hashes, explicit dependency gaps, private no-overwrite receipts and source terminal cards |
| 0.10.6 | Fresh weighted role confirmation, explicit selection and rollback, capacity and context preflight, and read-only MCP evidence tools |
| 0.10.5 | Quality-first role screening, fixed preferences and uncertainty, canonical evidence attachments, and read-only cleanup planning |
| 0.10.4 | Private candidate inbox, bounded planning, portable agent skill, and live terminal activity controls |
| 0.10.3 | Centralized diagnosis presentation, direct prefill-slower-phase diagnosis, runtime artifact identity, wide master-detail history, selection-aware help, and decision-relative explanations |
| 0.10.2 | Typed capacity policy, timestamped availability, pre-observation component projections, observed safe-budget fit and headroom, and renderer-neutral capacity explanations |
| 0.10.1 | Lowercase product language, wide master-detail Board, exact uncertainty tokens, and deterministic README product photography |
| 0.10.0 | Decision specifications, typed context and configuration experiments, fresh confirmation, and the first bounded validated-work contract |
| 0.9.12 | Module-independent Windows update handoff, encoded hidden helper execution, and end-to-end deferred replacement coverage |
| 0.9.11 | Distinct latency states, exact-context runtime allocation attribution, scoring-policy compatibility, secure self-update, native RTX 4090 validation, and terminal evidence polish |
| 0.9.10 | Non-persistent PowerShell installs, HTML performance and capacity parity, central validated analysis, fail-closed unified-memory advice, display-only history preservation, and hardened Board actions |
| 0.9.9 | Evidence correctness, native tool-channel behavior, package decomposition, the Linux and macOS native acceptance matrix, and exact-commit release gates |
| 0.9.8 | Output that fits: every surface composed to a resolved width, verdicts given a structure the renderer can lay out, sparklines refused where the data cannot support them, and the transport retry that stopped discarding completed runs |
| 0.9.7 | Second-machine correctness: the fit verdict restored on Ollama, device identity sealed and gated, untrusted GGUF and task-file input hardened and fuzzed, the KV dtype remedy, whole-loop live coverage, and a static analysis gate |
| 0.9.6 | Duplicate-key JSON rejection, fail-closed model inventory, bounded discovery and control calls, and portable task-file boundaries |
| 0.9.5 | Backend and GGUF boundary hardening, bounded local inputs, deterministic profiles, cancellation fixes, and Apache License 2.0 |
| 0.9.4 | Static Linux correction plus lock, probe, evidence recovery, atomic output, receipt, and reproducibility hardening |
| 0.9.3 | Hardening source release; superseded because its Linux artifacts linked to glibc |
| 0.9.2 | Exact saved-model identity, timezone-correct history selection, and fail-closed installer verification |
| 0.9.1 | Bug fixes for loaded resident fit, serving-context identity, backend selection, and inventory filtering |
| 0.9.0 | Serving versus measured context, compact inventory windows, and named advise through `fitr <model>` |
| 0.8.0 | Inventory fit tiers, Inventory TUI view, and one next-command grammar |
| 0.7.0 | Context-fit table with weights, KV, buffers, and headroom |
| 0.6.0 | Installed inventory as the default `fitr` surface |
| 0.5.0 | Evidence integrity, reproducibility receipts, same-base lineage, and family-stratified aggregation |
| 0.4.0 | Full-screen terminal monitor, immutable history, and presentation contracts |
| 0.3.0 | Closed advise, run, and apply basics; terminal data views and optional retonr export |
| 0.2.0 | Calibration reports and local device-profile scaffolding |

Release notes and artifacts are on the [releases page](https://github.com/blisspixel/fitr/releases).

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
matrix rows in [release acceptance](release-acceptance.md) still need a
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
      [release acceptance](release-acceptance.md).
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
