# What fitr can establish

Start with [one measurement](../README.md#quick-start). Each result belongs
to one machine, runtime, artifact, effective context and placement. The
table links the evidence you can collect to its limits.

## Choose the evidence you need

| Question | Evidence available today | Guide |
|---|---|---|
| What can I try? | Installed artifacts, evidence age, projected memory by window and a shorter context when supported. | [Inventory and advice](usage.md#advise), [hardware](choosing-hardware.md) |
| Did it fit? | A sealed capacity policy records the resource domain, timestamped availability, explicit budget or reserve, usable budget formula and component projection. Observed headroom requires matching allocation evidence. | [Capacity policy](usage.md#capacity-policy-for-a-run) |
| Did it work? | Separate checks across 36 specs in 30 families for structure, reasoning, instructions, tool calling and restraint, plus optional read-only `--power-telemetry` receipts (`fitr.device.power-thermal.v1`). Load, first response, prefill, decode, effective context, placement and allocation depend on backend evidence. | [Tasks](tasks.md), [design](design.md), [flags](usage.md#flags-worth-knowing) |
| Is it eligible? | A versioned decision applies declared constraints to sealed results. Missing required evidence keeps eligibility unresolved. | [Decisions](decisions.md) |
| Which configuration meets my needs? | Guided fitting seals requirements, tasks, context and one capacity policy. Endpoint assessment cannot adopt. Owned fitting needs fresh confirmation. | [Personal fitting](personal-fitting.md), [bounded fitting](auto-mode.md) |
| Can I keep a selection? | Roles use quality and resource floors, fixed preferences, uncertainty, explicit adoption, expiry checks and validated rollback. | [Roles](roles.md), [confirmation](role-confirmation.md) |
| What should I investigate? | A private inbox separates claims from commit-pinned metadata, publisher lineage, declared licenses, architecture, projected weights and cache, and unresolved dependencies. | [Discovery](discovery.md), [source screening](source-resolution.md), [attachments](source-attachments.md) |
| Are these the same files? | Explicit mappings and bounded whole-file hashes expose matches and changes. A match alone leaves the runtime, capacity and quality unverified. | [Artifact binding](artifact-binding.md) |
| What occupies disk space? | Read-only scans report apparent and available allocated byte counts and flag aged partial downloads for review. They grant no deletion authority. | [Cleanup](cleanup.md) |
| Can another client read the result? | Read-only MCP 2026-07-28 candidate review and selection status, official SDK checks and an Agent Plugins 1.0.0 package. Named hosts have separate acceptance criteria. | [Agent interoperability](agent-interop.md) |

## Context, experiments and validated work

- **Document tasks.** `fitr run --context-tiers` collects a sealed document
  pack at one window. Owned fitting collects it beside the battery and
  confirms it with a fresh plan when a role requires usable context. The
  battery alone cannot clear that floor. A 64 KiB pack cannot qualify 64,000
  usable input tokens. [Context quality](context-quality.md) distinguishes
  byte tiers from token accounting.
- **Token targets.** `fitr experiment context --target-tokens ... --plan-out`
  seals matched conditions for `fitr.context-token-account.v2`. `--evaluate`
  reads a recorded bundle offline. Neither this nor the earlier token receipt
  has a recorded native target. An Ollama 0.40.4 Go-template run reported
  `context_limit` at 8,192 bytes without shrinking the window or reserve.
  Jinja acceptance is open. See [context experiments](usage.md#context-experiment).
- **Tradeoffs.** Exploratory context plans share task seeds, bind allocation
  to each point, specify equal factors and support bundle replay. [Quant
  experiments](usage.md#quant-configuration-experiment) retain conversion
  lineage when available and leave overlapping intervals unresolved.
  [Fresh confirmation](usage.md#fresh-configuration-confirmation) seals the
  candidates and a new shared seed before full paired runs. Requirements
  must resolve and the objective must separate.
- **Verified outcomes.** [Validated work](usage.md#validated-work-experiment)
  records proof classes, trial timing and bounded policy-repair tools.
  The pinned `pi-workspace` adapter uses an independent file verifier.
  New plans check the corrected port and unresolved recall in the file.
  Historical plans retain six checks. The adapter does not launch Pi, and
  a Harbor reward cannot replace the verifier. The Pi process and native
  local-model trial remain open. See [workload evidence](workload-evidence.md).
- **Serving & `llama-server` mechanism isolation.** [Concurrent requests](usage.md#serving-experiments) yield a
  separate report outside ordinary rankings. [Model-set plans](usage.md#model-set-experiments)
  require one simultaneous observation to establish co-residency. See also
  [depth measurements and paired prefill comparisons](usage.md#depth-ladder-and-counterbalanced-ab-plans),
  [grammar-constrained decoding checks](usage.md#unconstrained-vs-grammar-constrained-decoding-checks)
  (`fitr experiment decoding`),
  [bounded thinking-toggle checks](usage.md#thinking-disabled-vs-bounded-thinking-enabled-checks)
  (`fitr experiment reasoning`),
  [saved vLLM counters](usage.md#saved-vllm-counter-windows) and
  [runtime buffer audits](usage.md#advise).

## The seven evidence layers

| Layer | Question |
|---|---|
| Fit | Can the configuration run within the relevant capacity? |
| Behavior | Does it perform the required tasks correctly? |
| Performance | How long do load, prompt processing and generation take? |
| Explanation | Which constraints does the evidence support or leave unresolved? |
| Validated work | Does a result survive retries and independent verification? |
| Tradeoffs | Which configurations remain choices under the declared requirements? |
| Coverage | Which workloads have earned local trust and which still need a fallback? |

Direct diagnoses, burst measurements and [two-workflow coverage](workload-evidence.md#ordered-windows-and-task-coverage)
ship today. Broader causal explanations, sustained load tests and coverage
beyond these fixed tasks remain
[roadmap work](../ROADMAP.md#immediate-build-order). The [evidence rules](design.md#what-fitr-refuses-to-claim)
keep these layers separate. The terminal images in these guides are
deterministic fixtures rendered through the CLI presentation code with
`make screenshots`. They omit host identity and local paths.
