#!/bin/sh
set -eu

# Measured with Go 1.27.2, CGO_ENABLED=0, -trimpath and -ldflags="-s -w"
# on windows/amd64, the largest target. The Omarchy bar widget and
# `fitr desktop` in 0.11.3 added 85,504 bytes over 0.11.2 on Go 1.27.0:
# 16,065,536 -> 16,151,040. Moving to Go 1.27.2 for its standard library
# security fixes added 20,480 more: 16,171,520. Listening-process
# accelerator evidence, bubblewrap isolation, ranked cleanup, context
# boundary probes, and model suggestions added 77,312 bytes:
# 16,171,520 -> 16,248,832. The guided-fitting recommendation projection
# (validated records into evidence classes) and the cleanup component grouping
# added 48,640 bytes: 16,248,832 -> 16,297,472. One-session tailor, the
# usable-input token receipt, notice vocabulary, suggest weight partition,
# scoring policy v7, and the confirmed-winner projection added 186,368 bytes
# on the 2026-10-18 dist job: 16,297,472 -> 16,483,840. Suggest's measured
# memory selection, the empty-inventory and unmeasured-install next lines,
# the conversation preset, the role-review command, and the embedded Omarchy
# status and urgent-colour handlers added 49,664 bytes on the later dist job
# the same day: 16,483,840 -> 16,533,504. The configuration account, which
# names measured, declared, runtime-default, requested, historical,
# unobserved, and process-environment values, added 56,320 bytes on the
# following dist job: 16,533,504 -> 16,589,824. No new Go dependency was
# added. This deliberate release-envelope update retains the existing
# 38,824-byte headroom. The decision text page for a requested reasoning
# effort, and printing a next-action code instead of a blank experiment,
# added 38,912 bytes on the 2026-10-18 dist job: 16,589,824 -> 16,628,736.
# No new Go dependency was added. The same headroom stays. The recorded
# external reference pack, its command, and the board and history note
# added 125,952 bytes on the 2026-10-19 dist job: 16,628,736 -> 16,754,688.
# No new Go dependency was added. The same headroom stays.
# Fact preservation on new pi-workspace plans and the separate
# matched-condition token receipt added 103,936 bytes on the 2026-10-20
# dist job: 16,754,688 -> 16,858,624.
# No new Go dependency was added. The same headroom stays.
# Go 1.27.3 is the toolchain after GO-2026-6809 in crypto/x509. The
# 2026-10-21 dist job, which also contains the numbered context-refusal
# parser, measured windows/amd64 at 16,862,208 bytes. That is 3,584 above
# the 1.27.2 binary. The cap stays. Headroom is now 35,240 bytes.
# The model-set plan, its recorded-body classifier, and the command
# added 54,272 bytes on the 2026-11-09 dist job:
# 16,862,208 -> 16,916,480. No new Go dependency was added. The same
# headroom stays.
# Go 1.27.4 is the toolchain after GO-2026-6859 in net/http. A local
# windows/amd64 build with these flags measured 16,918,016 bytes.
# The cap stays. Headroom against that local binary is 33,704 bytes.
# Main at 7770890 measured 16,942,080 on the 2026-11-16 dist job, leaving
# 9,640 bytes under the cap. Loop-count configuration identity added
# 20,480 bytes on the pull 130 dist job the same day:
# 16,942,080 -> 16,962,560. No new Go dependency was added. The cap
# returns to the 35,240-byte headroom kept for the model-set plan.
# The requalification command, which prints the derived report from
# one operator document, added 37,376 bytes on the 2026-11-17 dist
# job of pull 139: 16,962,560 -> 16,999,936. No new Go dependency was
# added. The cap returns to the 35,240-byte headroom.
# The llama-server router allocation view adds 16,384 bytes over the
# Windows amd64 0.11.18 asset: 17,020,928 -> 17,037,312 with Go 1.27.4.
# PR 162's hosted dist job and an independent Windows build agreed.
# Increase the envelope by that measured delta and retain 14,248 bytes
# of headroom from 0.11.18. The view adds no Go dependency.
# Guided auto setup, its Ollama checks and setup receipt add 14,336
# bytes over the published 0.11.21 Windows amd64 binary:
# 17,042,432 -> 17,056,768. PR 169's Windows cross-build and the local
# Windows build agreed using Go 1.27.4. No Go dependency was added.
# Raise the envelope by the measured delta and retain 9,128 bytes of
# headroom from 0.11.21.
# The staging endpoint probe adds 22,528 bytes over 0.11.22 Windows
# amd64 (17,057,280 -> 17,079,808) in an independent Go 1.27.4 build.
# Increase the envelope by that measured delta, retaining 8,616 bytes
# of headroom. The probe reuses the existing compatible chat client.
# The saved vLLM counter comparison adds 53,760 bytes in local Go 1.27.4
# Windows amd64 builds (17,081,344 -> 17,135,104). The envelope moves by
# the measured delta, retaining 7,080 bytes of headroom. No dependency
# was added.
# Quantized KV block-scale sizing (#190), role preference-weight tolerance
# (#194), and deterministic 2D separation-power confirmation preflight (#193)
# add 46,080 bytes in local Go 1.27.4 Windows amd64 builds
# (17,135,104 -> 17,181,184). The envelope moves by the measured delta,
# retaining 7,080 bytes of headroom. No dependency was added.
# Monotone scoring policy v10 (#189), family-ceiling notices (#191), named
# latency estimands and serving tail bounds (#192), and actionable auto budget
# refusals (#182) add 29,184 bytes in local Go 1.27.4 Windows amd64 builds
# (17,181,184 -> 17,210,368). The envelope moves by the measured delta,
# retaining 7,080 bytes of headroom. No dependency was added.
# Grader self-tests and user-task examples (#183), read-only ownership report
# and --no-mutate (#181), scheduled endpoint probe (#186), serving output-digest
# agreement (#187), and vLLM window traffic + bounded scrape (#172) add 57,344
# bytes in local Go 1.27.4 Windows amd64 builds (17,210,368 -> 17,267,712).
# The envelope moves by the measured delta, retaining 7,080 bytes of headroom.
# No dependency was added.
# Runtime and memory provenance (#148, #145, #143, #144, #146), depth ladder
# (#147), exact-arg and injection tool families (#150), interleaved A/B (#149),
# and sealed-record requalification (#2) add 27,648 bytes in local Go 1.27.4
# Windows amd64 builds (17,267,712 -> 17,295,360). The envelope moves by the
# measured delta, retaining 7,080 bytes of headroom. No dependency was added.
# CLI wiring for --server-log (#145), experiment depth (#147), experiment ab
# (#149), AMD APU unified_pool_account and transient reserve (#144), Linux
# listener argv merging (#148), and Linux owned runtime (#185) add 50,176 bytes
# in local Go 1.27.4 Windows amd64 builds (17,295,360 -> 17,345,536). Live Linux
# process footprint sampling and analysis integration (#143), advise residency
# cliff and decide --allow-paged (#146), experiment prefix paired runner (#150),
# stdlib Ed25519 + ML-DSA-65 manifest signing (#155), and exploration
# certain-stop curtailment (#184) add 33,280 bytes (17,345,536 -> 17,378,816).
# Wave A/B fixes and completion (APU host availability injection #144, footprint
# presence/attribution fail-closed state #143, advise residency cliff text and
# combined --server-log reconciliation #146/#145, depth budget-skip and decision
# cold_prefill_seconds_at #147, argv/env conflict preservation and bounded file
# digest binding #148, A/B accepted-work counterexample and --expected-build
# #149, and separate tool-component grading with grader self-test #150) add
# 87,040 bytes in local Go 1.27.4 Windows amd64 builds
# (17,378,816 -> 17,465,856). Upgrading the toolchain to Go 1.27.5 for
# GO-2026-7038 and GO-2026-7049 in encoding/json and net/http adds 21,504 bytes
# in local Go 1.27.5 Windows amd64 builds (17,465,856 -> 17,487,360). Wave C
# (record-pair discover requalify CLI, 2x2 published-scores readback, offline
# response-bound model identity #2; context diagnostic evidence contract and
# Dec 2 harness binding fields #3; fitr.context-token-account.v2 CLI plan
# sealing and bundle readback #52; external-reference depth-specific prefill
# sizing, resolved_did_not_stop separation, and Unix-socket relay validation
# #38) adds 78,848 bytes in local Go 1.27.5 Windows amd64 builds
# (17,487,360 -> 17,566,208). The envelope moves by the measured delta,
# retaining 7,080 bytes of headroom. No dependency was added.
# Recorded llama.cpp buffer reconciliation (#145), sealed listener evidence,
# counter validation, pressure decisions and report warnings (#143, #146)
# add 37,888 bytes to the Go 1.27.5 Windows amd64 release build relative
# to 0.11.29 (17,572,352 -> 17,610,240). Retain the same 936 byte margin.
# Prefix condition sealing, strict tokenizer readback, paired fault handling
# and grader controls (#150) add 13,312 bytes (17,610,240 -> 17,623,552)
# with the same toolchain and remaining margin. No dependency was added.
# Listener launch provenance, redaction and speculative configuration
# labels including independent lazy mode (#148) add 9,728 bytes to the same Windows amd64 build
# (17,623,552 -> 17,633,280). The remaining margin stays 936 bytes.
# Optional paired component traces (#150) add 16,384 bytes
# (17,633,280 -> 17,649,664) with the same remaining margin.
# Local timing and draft pair checks, two-source APU policy replay, ordered
# workload reports and task coverage add 162,816 bytes with Go 1.27.5 on
# Windows amd64 (17,649,664 -> 17,812,480). Keep the 936 byte margin.
# CI and releases use this single measured gate.
# Per-step listener, paging and diagnostic footprint readback adds 6,144
# bytes (17,812,480 -> 17,818,624). The remaining margin stays 936 bytes.
# Parsing both expert-cache launch settings adds 512 bytes
# (17,818,624 -> 17,819,136). Preserve the 936 byte margin.
# Sealed confirmation block order, v1 proposal replay and pre-inference
# admission add 6,144 bytes to the Go 1.27.5 Windows amd64 build
# (17,819,136 -> 17,825,280). Retain the 936 byte margin.
# Bound Linux client GTT readings, descriptor deduplication, listener
# inspection and stricter footprint validation add 15,872 bytes with
# Go 1.27.5 on Windows amd64 (17,825,280 -> 17,841,152). No dependency
# was added. The remaining margin stays 936 bytes.
# Exact policy and receipt decoding, split session validation and per-task
# guidance add 23,040 bytes with Go 1.27.5 on Windows amd64
# (17,841,152 -> 17,864,192). Keep 936 bytes of headroom. No new Go modules.
# The unranked history view adds 3,072 bytes on the same development
# build (17,864,192 -> 17,867,264). The remaining margin stays 936 bytes.
# The staged workspace tools, signed order checks and live evaluation
# lock add 16,896 bytes with Go 1.27.5 on Windows amd64
# (17,867,264 -> 17,884,160). No new modules. Keep 936 bytes of headroom.
# Release metadata and digest verification, held asset checks and staged
# file rechecks add 4,608 bytes in the Windows amd64 Go 1.27.5 build
# (17,884,160 -> 17,888,768). No new modules. Retain 936 bytes of headroom.
# Offline depth and paired timing replay, exact build expectations and
# complete stop validation add 14,848 bytes on Windows amd64 with Go 1.27.5
# (17,888,768 -> 17,903,616). No new modules. Keep 936 bytes of headroom.
# At 935ba43 the Windows amd64 Go 1.27.5 build measured 17,904,128.
# Unique editable file selection and separate task observations for the
# terminal, HTML and JSON add 8,192 bytes (17,912,320). No new modules.
# Preserve the 424 bytes of remaining headroom.
# Prompt-rendering provenance, llama-server template/token completion adapter,
# and counterbalanced prompt-render experiment + replay (#220) add 103,424
# bytes on Windows amd64 with Go 1.27.5 (17,912,320 -> 18,015,744). No new
# modules. Preserve the 424 bytes of remaining headroom.
# Security and bug hardening (sandbox directory/home guards, HTTP redirect
# and SSRF controls, registry manifest size limit, single-open staged file
# verification, finite metric/round guards, and semver identifier rules)
# add 10,752 bytes on Windows amd64 (18,015,744 -> 18,026,496). No new
# modules. Preserve the 424 bytes of remaining headroom.
# Hills-Armitage crossover, Fisher-Pitman exact paired permutation,
# Hodges-Lehmann location, Holm-Bonferroni adjustment, Mann-Kendall +
# Theil-Sen drift detection, and paired McNemar analysis (#149, #220)
# add 26,112 bytes on Windows amd64 with Go 1.27.5
# (18,026,496 -> 18,052,608). No new modules. Preserve the 424 bytes of
# remaining headroom.
# Immutable exploration curtailment journal and replay verification (#184)
# in internal/automation add 11,776 bytes on Windows amd64 with Go 1.27.5
# (18,052,608 -> 18,064,384). Hybrid trust-bundle rotation in
# internal/manifestsig (#155) adds 0 bytes to cmd/fitr. No new Go modules.
# Preserve the 424 bytes of remaining headroom.
# Seeded role-confirmation block order (fitr.role.confirmation.plan.v2),
# auto/CLI slot reconciliation, and legacy v1 replay (#149) add 17,920
# bytes on Windows amd64 with Go 1.27.5 (18,064,384 -> 18,082,304). No new
# Go modules. Preserve the 424 bytes of remaining headroom.
# Exact-rational betting e-process engine, sealed sequential schedule,
# filtration controller, and offline replay verifier (#230) in
# internal/stats add 512 bytes on Windows amd64 with Go 1.27.5
# (18,082,304 -> 18,082,816). No new Go modules. Preserve the 424 bytes
# of remaining headroom.
# Reasoning-channel accounting, completion_tokens_details.reasoning_tokens
# parsing, starvation/unclosed/loop classification, and load-time analysis
# summary (#229) add 22,016 bytes on Windows amd64 with Go 1.27.5
# (18,082,816 -> 18,104,832). No new Go modules. Preserve the 424 bytes of
# remaining headroom.
# Paired grammar-constrained vs unconstrained decoding evaluation
# (fitr.experiment.decoding.{plan,report}.v1, #231) in internal/experiment
# adds 512 bytes on Windows amd64 with Go 1.27.5
# (18,104,832 -> 18,105,344). No new Go modules. Preserve the 424 bytes of
# remaining headroom.
# Optional read-only power/thermal telemetry receipt (fitr.device.power-thermal.v1),
# nvidia-smi / hwmon parsers, bounded sampler, and load-time analysis projection
# (#232) add 5,632 bytes on Windows amd64 with Go 1.27.5
# (18,105,344 -> 18,110,976). No new Go modules. Preserve the 424 bytes of
# remaining headroom.
# Wave 11 hardening (sealing and validating PowerThermalReceipt in signed
# evidence, rejecting empty-outside-think irrelevance passes, and closing the
# decoding disposition allowlist) adds 11,264 bytes on Windows amd64 with
# Go 1.27.5 (18,110,976 -> 18,122,240). No new Go modules. Preserve the
# 424 bytes of remaining headroom.
# Wave 12 check-family expansion (#228: 12 new parameterized generator/grader
# families in internal/eval/gen_families_v2.go, 14 new embedded check specs
# spanning 36 specs / 30 families / 6 families per need, and updated auto/fitting
# request defaults) adds 90,112 bytes on Windows amd64 with Go 1.27.5
# (18,122,240 -> 18,212,352). No new Go modules. Preserve the 424 bytes of
# remaining headroom.
# Wave 13 decoding CLI wiring (#231: llama-server json_schema capability probe
# and token-ID constrained completion, cmd/fitr experiment decoding live/offline
# plan and dual-grading runner, and fitr experiment replay integration linking
# Wave 9's decoding engine) adds 86,528 bytes on Windows amd64 with Go 1.27.5
# (18,212,352 -> 18,298,880). No new Go modules. Preserve the 424 bytes of
# remaining headroom.
# Wave 14 opt-in --power-telemetry CLI wiring (#232) and terminal/HTML summary
# rendering for PowerThermal and Reasoning (#229/#232) add 46,592 bytes on
# Windows amd64 with Go 1.27.5 (18,298,880 -> 18,345,472). No new Go modules.
# Preserve the 424 bytes of remaining headroom.
# Wave 15 paired thinking-disabled vs bounded thinking-enabled CLI & engine
# (#229: fitr.experiment.reasoning.{plan,report}.v1, fitr experiment reasoning
# live/offline runner, and offline replay support) add 72,704 bytes on
# Windows amd64 with Go 1.27.5 (18,345,472 -> 18,418,176). No new Go modules.
# Preserve the 424 bytes of remaining headroom.
# Wave 16 bug/security hardening (SelectLinuxHwmonPowerThermal GPU-first
# selection, cappedBuffer bounded nvidia-smi read, stop_type=limit decoding
# truncation, telemetry status sanitization, and flagExamples help entries)
# adds 1,536 bytes on Windows amd64 with Go 1.27.5 (18,418,176 -> 18,419,712).
# No new Go modules. Preserve the 424 bytes of remaining headroom.
# CPU-only memory budgets, contradictory allocation checks, Gemma 4 sliding
# patterns, Show thinking controls, SoC names and the busy-host note
# (#251, #252, #253, #246, #245, #255) add 27,136 bytes on Windows amd64
# with Go 1.27.5 (18,419,712 -> 18,446,848). No new Go modules. Preserve the
# 424 bytes of remaining headroom.
# Service journal evidence, CPU-only suggestions, prompt cache and context
# limits, and evidence that survives an unload (#256, #257, #258, #259) add
# 11,264 bytes on Windows amd64 with Go 1.27.5 (18,446,848 -> 18,458,112).
# No new Go modules. Preserve the 424 bytes of remaining headroom.
# Measure the commit with its release tag in place. Go embeds the version, and
# a tag can move the Windows file by one 512-byte block. The v0.11.37 tag did,
# passed the untagged limit by 88 bytes and stopped that release. The tagged
# build is 18,458,624 bytes. Preserve the 424 bytes of remaining headroom.
# Ollama /api/show thinking controls decoding, pure ResolveThinking, signed
# ThinkingModeReceipt, comparison provenance checks, and terminal/HTML
# reasoning-mode display (#245) add 31,232 bytes on Windows amd64 with
# Go 1.27.5 (untagged 18,458,112 -> 18,489,344; tagged 18,458,624 ->
# 18,489,856). No new Go modules. Preserve the 424 bytes of remaining headroom.
# Versioned post-quantum calibration evidence trust v2 (stdlib crypto/mldsa
# ML-DSA-87 + Ed25519 + SHA-512/SHA-384, purpose-separated policy bundles,
# rotation/revocation, and explicit legacy-ed25519 labeling) plus TLS 1.3
# minimum transport enforcement across remote HTTPS clients (#262) add 42,496
# bytes on Windows amd64 with Go 1.27.5 (untagged 18,489,344 -> 18,531,840;
# tagged 18,489,856 -> 18,532,352). No new Go modules. Preserve the 424 bytes
# of remaining headroom.
# Offline multi-run tool check stability view (fitr.experiment.tool-stability.v1,
# EvaluateToolStability, EvaluateRecordStability evidence gate, and fitr
# experiment stability CLI, #266) adds 67,584 bytes on Windows amd64 with Go
# 1.27.5 (untagged 18,531,840 -> 18,599,424; tagged 18,532,352 -> 18,599,936).
# No new Go modules. Preserve the 424 bytes of remaining headroom.
# Offline prefix-reuse distance planner and evaluator
# (fitr.experiment.prefix-distance.{plan,bundle,report}.v1, PlanPrefixDistance,
# EvaluatePrefixDistance, and fitr experiment prefix-distance CLI, #264) adds
# 70,656 bytes on Windows amd64 with Go 1.27.5 (untagged 18,599,424 ->
# 18,670,080; tagged 18,599,936 -> 18,670,592). No new Go modules. Preserve
# the 424 bytes of remaining headroom.
# Result schema 7 exact-rational sequential stopping integration
# (fitr.run.manifest.v3, fitr.evidence.completion.v3,
# fitr.scoring.policy.sequential.v1, score.ScoreSequential, opt-in
# `fitr run --sequential [--max-rounds N]`, offline replay wiring, and linking
# math/big + internal/stats sequential e-process engine into cmd/fitr, #230)
# adds 260,608 bytes on Windows amd64 with Go 1.27.5 (untagged 18,670,080 ->
# 18,930,688; tagged 18,670,592 -> 18,931,200). No new Go modules. Preserve
# the 424 bytes of remaining headroom.
# Saved MCP tool-catalog experiment at declared context
# (internal/eval catalog fanout/restraint generators + grader self-test,
# internal/experiment strictjson MCP ListToolsResult parser, sealed plan
# fitr.experiment.tool-catalog.plan.v1, load-time report derivation + Wilson
# intervals + context sizing advice + offline replay
# fitr.experiment.tool-catalog.report.v1, and `fitr experiment tool-catalog`
# CLI + replay integration, #249) adds 107,008 bytes on Windows amd64 with
# Go 1.27.5 (untagged 18,930,688 -> 19,037,696; tagged 18,931,200 ->
# 19,038,208). No new Go modules. Preserve the 424 bytes of remaining headroom.
# Paired streamed vs non-streamed tool-verdict route check
# (internal/oai StreamedChatPayload + bounded SSE delta.tool_calls parser,
# internal/openaicompat + internal/llamaserver ChatStream, internal/ollama
# bounded NDJSON /api/chat stream parser, internal/eval canonical 12-family
# tool-route selector + grader self-test, internal/experiment
# fitr.experiment.tool-route.{plan,report}.v1 with ABBA schedule + exact
# McNemar + A/A control + stop-on-first-fault + offline replay, and
# `fitr experiment tool-route` CLI + replay integration, #248) adds 241,152
# bytes on Windows amd64 with Go 1.27.5 (untagged 19,037,696 -> 19,278,848;
# tagged 19,038,208 -> 19,279,360). No new Go modules. Preserve the 424 bytes
# of remaining headroom.
max_bytes=19279784
dist_dir="${1:-dist}"
for binary in "$dist_dir"/fitr-*; do
  size="$(wc -c < "$binary")"
  printf '%-32s %10d bytes\n' "$binary" "$size"
  test "$size" -le "$max_bytes"
done
