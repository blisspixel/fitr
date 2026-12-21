# Release acceptance

This document tracks the evidence required for the 1.0 release. Automated
protocol tests are necessary, but they do not replace a native binary running
against real serving runtimes on clean operating-system installs.

Last updated on 2026-12-21. The recent receipts below cover their exact tagged
revisions and downloaded assets. Historical sections retain their original
candidates, including older metadata-only source receipts. 0.11.4 shipped
without a measurement receipt in this file.

### Repair grading control on December 21

A three-repeat quick run of [935ba43](https://github.com/blisspixel/fitr/commit/935ba433e4dc6cfc4b0f63d71510092365ffdf38)
on the Linux host below recorded zero successful repairs. In each response
the first Python block illustrated the bug and a later block named
`discounts.py`. The grader executed the illustration. Treat the earlier
repair failures on this host as unreliable.

A local isolated replay of the same six saved coding answers with
`unique_editable_fence_v2` passed all three named repairs. The three
duration parsers still failed. No new inference took place during
replay. This establishes a grader difference only. The original records
remain unchanged. A clean candidate run must retain the observed-only
identity restriction when the server cannot attest to the file.

### Linux development checks on December 20

On Ubuntu 26.04 amd64, a Ryzen AI Max+ PRO 495 with a running
llama-server b12977 served Qwen4-35B-A3B-BF16. These are development
checks, separate from the tagged releases below.

- A quick isolated run on [68ce0a5](https://github.com/blisspixel/fitr/commit/68ce0a5)
  failed all three Python checks before importing the task files. Discard
  those outcomes. With the task mount on the isolated import path, two
  known-good answers passed and an incorrect answer failed an assertion.
  A same-seed live rerun passed the cart tool loop and failed both coding
  tasks in generated code. It measured 21.38 decode tokens/s with system
  paging and one repeat. The server reported 1,048,576 effective tokens
  for an 8,192-token request. This does not establish usable context,
  repeatability or reliable coding ability.

- At [23fc6dc](https://github.com/blisspixel/fitr/commit/23fc6dc95969f0925c793dfc4973db5d831b0fd7),
  a live depth run using the README measured 512 and 1024 prompt tokens
  with zero cached tokens and 16 generated tokens per step. Prefill took
  1.2523 and 2.1571 seconds. Both steps saw system paging. Offline replay
  on the candidate reproduced the text exactly. The file digest was
  observational and the listener already existed. Neither step proves
  clean capacity or task quality.
- The endpoint probe at [ddf894b](https://github.com/blisspixel/fitr/commit/ddf894b)
  matched three of three synthetic markers with a 30 second deadline each.
  The two scripted Pi 0.85.1 restart controls preserved the correction and
  distinguished retained from dropped obligations. They made no model calls.
- The workload command previously hashed a 111,092,612,832 byte file
  before reporting a plan error. The candidate returned exit 4 in under
  10 ms on the same request. No workload ran. The missing runtime digest
  cannot be supplied by changing trial bounds.

Two separate local diagnostics used the same running server. These were
outside the fitr workload and context protocols.

1. Pi 0.85.1 ran two sessions with reversed service port updates and a
   different pending word each. Each used eight loopback requests, two
   manual compactions and two restarts. Both final JSON objects matched
   both fields. An earlier attempt stalled at shutdown and was excluded.
   The repeat used fresh values and drained process output. No tools were
   enabled. This checks recall without testing file actions.
2. A synthetic service register tested the selected port or a missing
   answer. The first schedule matched 18 of 18 at 69 to 4,777 prompt
   tokens. The second matched 9 of 10. Both corrections and absent
   answers matched at the longer points (8,348 to 16,253 tokens). One
   69-token control missed the exact answer. The two keys used reversed
   condition order. Each request reserved 32 output tokens and reported
   zero cached tokens, matching prompt counts and no truncation. These
   small samples cannot establish a usable maximum or a reliability rate.

### Independent rebuild of stable 0.11.33

On December 17 a clean Linux checkout of
[0d670cf](https://github.com/blisspixel/fitr/commit/0d670cf584d5f4b001bffb7802e874dfa219f550)
with Go 1.27.5 reproduced the six binaries, three license and notice
files and `SHA256SUMS` from [the public release](https://github.com/blisspixel/fitr/releases/tag/v0.11.33).
The manifest SHA-256 was `56ab4457ae390851255724457c994aa5435d16b1a95da9cc82ee7ffbbda135dd`.
Two [verification runs](release-signing.md#rebuild-the-published-files)
produced identical CycloneDX 1.6 inventories. Each passed a local schema
check and listed eight Go dependency modules. No downloaded binary was
executed for this comparison. This is local rebuild evidence. The new
tag workflow still needs a real draft check at a future release.

### Windows release hold for 0.11.34

**Windows amd64 acceptance is withheld.** On December 17, Microsoft
Defender quarantined the 0.11.34 download and installed file during an
update from 0.11.33. The [release](https://github.com/blisspixel/fitr/releases/tag/v0.11.34)
is marked prerelease. Keep 0.11.33 stable. Do not restore or allowlist
the quarantined file. See [Windows recovery](usage.md#windows-recovery)
and [the detection record](https://github.com/blisspixel/fitr/issues/151#issuecomment-7804630119).

The [tagged revision](https://github.com/blisspixel/fitr/commit/ccd88f1b3500b70cf0ad76bfedbc5abe2ebcf178)
passed [main CI](https://github.com/blisspixel/fitr/actions/runs/50037254886),
[native acceptance](https://github.com/blisspixel/fitr/actions/runs/50037277328)
and the [release workflow](https://github.com/blisspixel/fitr/actions/runs/50038342242).
A Windows rebuild with Go 1.27.5 reproduced all six binaries. All ten
GitHub asset digests and nine manifest entries matched. Windows amd64
was 17,866,752 bytes with SHA-256
`ced17a8f95b2fcb5474d53bf3d3ef4ea47fa4d302a3185739f10ac2dd011ae0e`,
including the installed copy before quarantine.

Custom scans reported no threats. Real-time protection blocked the
installed version check with `Trojan:Win32/Bearfoos.A!ml`, engine
1.1.26110.10 and intelligence 1.467.33.0. Event 1117 recorded quarantine
at 11:31:21 UTC. Defender reported `IsActive=false` and
`DidThreatExecute=false` for this detection. The download had already
returned its version and the local build had run tests before the alert.
After updating intelligence to 1.467.39.0 a custom scan of the local
rebuild again reported no threats. No flagged file was run after the
alert. These results leave the classification unresolved. The earlier
[0.11.13 detection](#windows-antivirus-investigation-december-2-2026)
needs separate review.

The previous 0.11.33 asset was downloaded separately and verified against
the manifest and release digest. Its installed SHA-256 was
`c98256d01f1b67132765c95ea1a8597630d53c884161113d0bd3138a5e141800`.
With protection enabled, its installed version check passed. The stable
update check initially still offered 0.11.34, then reported 0.11.33 current.

Review of the [0.11.33 to 0.11.34 changes](https://github.com/blisspixel/fitr/compare/v0.11.33...v0.11.34)
found no changes to the updater, installer scripts, module files or release
workflow. The version command prints the embedded version. The evidence
does not identify which signals triggered Defender. The [additional checks
on main](usage.md#update) address release selection and file integrity.
Neither the tests nor matching build hashes resolve the detections.

Before detection, the 0.11.34 rebuild passed eight official MCP SDK
2.3.0 cases. Four paired sets of the two fixed workflows below alternated
which ran first. Every set accepted 4/4 policy repairs and 4/4 workspace
trials. Each workspace trial repeated the same read twice. The earlier
development run below accepted 1/4 with the same workspace scenario
digest. No cause for this variation is established. These fixed tasks
do not establish reliability on fresh inputs or in the real Pi process.

### Ordered workspace development checks

On December 17, 2026 the in-process Go integration test on Windows amd64
ran a four-trial schedule per installed model through local Ollama 0.40.21.
Each requested 8192 tokens in two windows of two trials. Each wrote a
temporary signed bundle, loaded it through the verifier and reopened task
coverage. Both schedules returned coverage exit 0. These checks exercised
development source. Windows release acceptance remains on hold.

| Local artifact | Sealed plan prefix | Result in that schedule |
| --- | --- | --- |
| qwen2.5:14b, `7cdf5a0187d5c58cc5d369b255592f7841d1c4696d45a8c8a9489440385b22f6` | `71887b62659f` | Four accepted. Each had seven requests, one repeated tool call and one successful write. |
| ministral-3:8b, `1922accd5827ebe6829e536369195db25eaf664528dc66206d646ea3bb386b71` | `743b776ffa9b` | Four accepted. Each had six requests, no repeated calls and one successful write. |

The [ordered check](workload-evidence.md#read-before-writing) ran inside
fitr. Neither schedule launched Pi, measured effective context, qualified
unseen inputs or established a model preference. To exercise the same
command and replay path with a locally installed model on a test host:

```bash
FITR_LIVE_WORKSPACE=1 FITR_LIVE=qwen2.5:14b FITR_LIVE_BACKEND=ollama \
  go test ./cmd/fitr -run '^TestLiveWorkspaceReceipt$' -count=1 -timeout 14m -v
```

The integration test checks the evidence path. A verified model rejection
must retain a fallback and can pass that test. An incomplete schedule,
timeout or infrastructure fault cannot.

### Workload checks for 0.11.34

On December 17 two Windows amd64 development builds ran against local
Ollama 0.40.21 with qwen2.5:14b, artifact
`7cdf5a0187d5c58cc5d369b255592f7841d1c4696d45a8c8a9489440385b22f6`.
Each schedule requested 8192 tokens and sealed four trials in two windows.
The first binary SHA-256 was
`8bd14dccaa0d34794b13d39c93f8dd804e05b1c9840201da4789096311f23a9f`.
Policy repair with the exact-field verifier passed 4/4. The prior workspace
scenario passed 0/4. Each file digest matched the expected three lines
without the final LF. Each worker made two reads after reopening and stopped
without the required completion. The prompt had left the final LF implicit.

The next binary SHA-256 was
`03e31ccb87dbc6ceb5c524cf8653a0e669e1ea731743e8f12ff16be3c74f5a64`.
It specified the final LF and the no-tool reopen step. The same independent
file checks and seven-request ceiling applied. All four files matched.
One trial wrote twice, one passed and two stopped without the required
completion. No trial timed out or had an infrastructure fault. Coverage
reopened the repair and revised workspace bundles together and returned 4.
Only the workspace needed a fallback. This is a changed scenario with a
small sample. It establishes neither an improvement rate nor an effective
context length. Neither run launched Pi.

Separately, [the process test](workload-evidence.md#check-a-real-pi-process-separately)
ran Pi 0.85.1 on Windows with Node 26.12.1. The npm revision was
`d981de1229ef899957bbe968bc8dcda02a21f477`. Both the preservation and
deliberate-loss controls passed through two split compactions and two
restarts each. The second request sequence reflected the loss in the
negative control even though the session reopened successfully. This
checks RPC, transport and session state with a scripted loopback provider.
It grants no model, tool or workload acceptance.

### Pi restart diagnostic, December 17, 2026

A separate development probe connected the pinned Pi CLI above to the
same local Ollama model through a loopback relay. It used the same
no-tool, offline setup as the scripted process test, a fresh temporary
home per session, and an empty tool list on every request. The relay
checked the installed digest before forwarding each request and after
the session. This binds a local inventory observation. There was no
per-response artifact attestation.

Each case began with a correction to a stale service port and a failed
recall that should remain unresolved. A second correction after the
first restart superseded the first one. After the second restart the
worker had to return just the latest integer port and the open recall
status in JSON. The check parsed the final object and compared both
values. Neither summary quality nor an acknowledgement could pass it.

| History supplied after two restarts | 8080 to 7241 to 6352 | 8080 to 8117 to 8534 | Requests per session |
|---|---|---|---|
| Full conversation | Both fields matched | Both fields matched | 4 |
| Two split compactions | Stale first correction | Stale first correction | 8 |
| Splits plus verbatim earlier instructions | Acknowledgement only | Acknowledgement only | 8 |
| Splits plus the two current facts as data | Both fields matched | Both fields matched | 8 |

Each split used two model requests. Pi's settings declared 8192 context
tokens, 1024 reserved and one recent token to force a split on manual
compaction. The relay requested temperature zero and at most 512 output
tokens per request. In both split-only cases the second summary included
both port values and the final request included the newest value and
the unresolved state. The stale answer still failed. Replaying earlier
instructions also reintroduced an obsolete request to acknowledge the
update. The final control supplied the current values explicitly, so it
checks use of supplied facts, not unaided recall.

The first three conditions ran in reverse order for the second case.
The facts-only control was added after inspecting failures. Two earlier
full-history diagnostic attempts stalled at process shutdown and are
excluded from this table. Completed runs checked session state before
shutdown. These are exploratory observations with different request
counts, no sealed fitr plan, no measured effective token budget and no
file tools. They do not qualify Pi, justify a model ranking or establish
a general recovery strategy. A fresh test should keep the last source
update outside the summarizer, hold out new values and verify a bounded
action after reopening.

### 0.11.33 release receipt

At [0d670cf](https://github.com/blisspixel/fitr/commit/0d670cf584d5f4b001bffb7802e874dfa219f550),
[main CI](https://github.com/blisspixel/fitr/actions/runs/49972345058),
[native acceptance](https://github.com/blisspixel/fitr/actions/runs/49972355935)
and the [tagged release](https://github.com/blisspixel/fitr/actions/runs/49973180783)
passed. The [published assets](https://github.com/blisspixel/fitr/releases/tag/v0.11.33)
include the Windows amd64 binary of 17,840,640 bytes. Its installed
SHA-256 matched GitHub's asset digest
`c98256d01f1b67132765c95ea1a8597630d53c884161113d0bd3138a5e141800`.
The 17,841,152-byte measurement in the size gate is a development build.

### Linux DRM controls for 0.11.33

On December 16 a Ryzen AI Max+ PRO 495 ran a separate SmolLM2 135M
Q4_K_M llama-server b12977 beside an idle Qwen4 listener. The question
was why the client GTT reading differed from adapter growth by 2,068,480
bytes in the [earlier isolated run](#december-16-measurements-for-01131).
The test read the adapter before and after each sample and checked the
existing listener separately. It took ten stable samples after loading
and ten after a short prompt at each window. The background listener
stayed loaded. Each private shutdown returned the adapter to baseline.

| Context | Client resident GTT after load, bytes | Adapter growth after load, bytes | Difference, bytes |
|---:|---:|---:|---:|
| 4,096 | 396,251,136 | 394,182,656 | 2,068,480 |
| 8,192 | 494,817,280 | 492,748,800 | 2,068,480 |
| 16,384 | 691,949,568 | 689,881,088 | 2,068,480 |

The post-prompt differences matched the table. Opening only a render
node showed 2,097,152 resident bytes and zero shared bytes on the new
client, with zero adapter growth. In two separate HIP controls the
differences were 2,093,056 bytes after initialization and 2,084,864
after touching an 8 MiB allocation. These observations rule out one
fixed subtraction. The remaining 28,672 bytes between the render-only
and llama-server differences were not traced to individual allocations.

The Linux 7.0.14 source provides a mechanism consistent with the first
control. AMDGPU allocates a [2 MiB](https://github.com/gregkh/linux/blob/458c6079fc1d41d564c37679c8ace02cd83ee817/drivers/gpu/drm/amd/amdgpu/amdgpu_vm.h#L173)
[device buffer for seq64](https://github.com/gregkh/linux/blob/458c6079fc1d41d564c37679c8ace02cd83ee817/drivers/gpu/drm/amd/amdgpu/amdgpu_seq64.c#L235-L251),
[maps it on open](https://github.com/gregkh/linux/blob/458c6079fc1d41d564c37679c8ace02cd83ee817/drivers/gpu/drm/amd/amdgpu/amdgpu_kms.c#L1494-L1505)
and [accounts resources in each VM](https://github.com/gregkh/linux/blob/458c6079fc1d41d564c37679c8ace02cd83ee817/drivers/gpu/drm/amd/amdgpu/amdgpu_vm.c#L350-L375).
Mapping a resident buffer can increase a client's count without
increasing the [adapter total](https://docs.kernel.org/gpu/amdgpu/driver-misc.html#gpu-memory-usage-information).

**Independent unit check.** On Ubuntu kernel 7.0.0-44, one listener
reported 96,128,964 KiB in both the resident and deprecated memory
fields. The [DRM units](https://docs.kernel.org/gpu/drm-usage-stats.html#memory)
give 98,436,059,136 bytes. AMD SMI 27.2.0 reported 96,128,964,000 bytes.
The [10.2 reader](https://github.com/ROCm/rocm-systems/blob/43fa692e568e65a1fb84f2d1c74415b042839f10/projects/amdsmi/src/amd_smi/fdinfo.cc#L149-L163)
multiplies the numeric field by 1,000. This unit difference is independent
of the mapping effect. fitr reads the kernel units directly.

**Development binary.** On 7.0.0-48 the Linux amd64 build with SHA-256
`c1ee5a496a5630bbbb2096aca85f98141669a130cab43607bb3e380c8ab76f61`
matched independent adapter and client readings for both listeners.
The private 8,192-token listener again showed the 2,068,480-byte difference.
At 128 and 512 prompt tokens, two pairs per step gave sampled client peaks
of 499,912,704 and 543,481,856 bytes. Both steps detected the other
render holder and withheld clean fit. These are in-run snapshots.
They cannot establish exclusive allocation, exact context residency
or a continuous peak between samples.

### 0.11.32 release receipt

[Release 0.11.32](https://github.com/blisspixel/fitr/releases/tag/v0.11.32)
points at [498c3c4](https://github.com/blisspixel/fitr/commit/498c3c4e4b8c013eac68da0ce48a93be6eaac145).
[Main CI](https://github.com/blisspixel/fitr/actions/runs/49963240698)
passed all 18 checks with 82.34% coverage. [Native acceptance](https://github.com/blisspixel/fitr/actions/runs/49963264074)
passed on Linux x64 and macOS Arm64. The [release workflow](https://github.com/blisspixel/fitr/actions/runs/49964071938)
passed with 82.34% coverage. All ten assets matched the tested candidates
and all nine checksums verified. Windows amd64 reproduced SHA-256
`01edd0aeca1c1d8ab9af4ec5a76d203fb7369c1e5d8a48a816376b5ca4120186`.
The updated installation passed eight SDK stdio cases and replayed both
candidate orders and an earlier v1 confirmation fixture.

### 0.11.31 release receipt

[Release 0.11.31](https://github.com/blisspixel/fitr/releases/tag/v0.11.31)
points at [5223f02](https://github.com/blisspixel/fitr/commit/5223f02c1895d384e0851a974963110e457daf5f).
[Main CI](https://github.com/blisspixel/fitr/actions/runs/49957276455)
passed all 18 checks with 82.33% coverage. [Native acceptance](https://github.com/blisspixel/fitr/actions/runs/49957310990)
passed on Linux x64 and macOS Arm64. The [tagged workflow](https://github.com/blisspixel/fitr/actions/runs/49958153179)
passed with 82.32% coverage. All ten downloads matched the tested assets
and all nine manifest entries verified.

The rebuilt, downloaded and installed Windows amd64 executables shared
SHA-256 `6da005372bfb9db2fb182fa63d563333e521f5151a6c7f04b5d465dca8e0d0ef`.
The installed copy passed all eight SDK stdio cases without model calls.
The Linux amd64 executable replayed the development depth report below
with exit codes 0, 3, 4 and 4.

### December 16 measurements for 0.11.31

These are development builds. Timing and workload samples describe
specific configurations and do not qualify a model for other tasks.

**Cold depth.** A local Linux HIP llama-server with one 1,048,576-token
slot served Qwen4-35B-A3B BF16 on a Ryzen AI Max+ PRO 495. The live
collector (Linux amd64 SHA-256
`0c688d2fc814578e5602f808ada9f40c9249b045c711103975cdfd1a7c88e47e`)
used 2,612,939 UTF-8 bytes of public repository documentation and Go
source from 3a2f3c4. The local file digest was
`6d6bad5e4c8287cef7d90342aa75720cd4eb25ea7c6c3e8a5d906d3cec9ddcbc`.
The completion digest was
`55bb7f0dc4e2b3b2d541204965106adaba9a4a5a559f94cd68b48fc38c365049`.
Each measured step reported the exact prompt length, zero cached
tokens and 16 generated tokens.

| Prompt tokens | Prefill seconds | Decode tokens/s |
|---:|---:|---:|
| 1,024 | 2.04 | 22.77 |
| 8,192 | 15.49 | 22.17 |
| 32,768 | 66.11 | 20.84 |
| 65,536 | 150.61 | 19.34 |
| 131,072 | 376.84 | 16.77 |

The next projection was 829.30 seconds against a 720-second step
budget. The run exited 4. Replaying the 131,072-token measurement with
400- and 300-second limits returned 0 and 3 respectively. The skipped
262,144 and unattempted 491,520 targets both returned 4, even with more
generous decision limits. System swap-out counters moved across the
overall session, which included hashing a 111 GB file twice. Do not
infer clean residency, causal speed differences or task quality.

A separate 491,520-token attempt was interrupted after system-wide
swap-outs crossed the external test limit. The timing was discarded.
The counters also rose after the attempt stopped, so the data cannot
attribute that activity to one process.

**Linux APU.** A separate private llama-server b12977 with SmolLM2
135M Q4_K_M, one 8,192-token slot and an 8 GiB reserve exercised both
limiting inputs. The Linux amd64 development binary SHA-256 was
`68767e5efabf70c91b25fd29ebb9e5c9ece808d50713644884f1279a08140632`.
The host had 201,885,274,112 bytes in MemTotal and a 188,978,561,024-byte
GTT mapping limit. The 536,870,912-byte carve-out was counted separately.

| Test | GTT headroom, bytes | MemAvailable, bytes | Usable after reserve, bytes |
|---|---:|---:|---:|
| Shared | 90,015,264,768 | 48,335,523,840 | 39,745,589,248 |
| Isolated | 188,467,150,848 | 198,081,966,080 | 179,877,216,256 |

Both quick batteries exited 3 on behavior. Each listener receipt had
nine aligned readings and zero measured swap-out and OOM deltas.
The shared case detected a second render holder. The isolated case
had none. Neither in-run baseline supported a clean fit. In isolation,
40 independent 100 ms samples agreed with the receipt peaks of
338,354,176 anonymous bytes, 89,743,360 shared bytes and 560,979,968
GTT bytes. File-backed RSS was excluded. A separate process sampler
captured a pre-load GTT baseline of 18,661,376 bytes and a post-load
reading of 511,410,176 bytes. Adapter growth differed from the process
resident GTT counter by 2,068,480 bytes. Exact attribution remains
unresolved. The operator-authorized isolation and restoration were
external to fitr. The original command, model, build and slot were
verified after restoration.

**Windows.** Two private llama-server b12774 processes using the same
SmolLM2 file completed four counterbalanced rounds at 256 and 1,024
tokens. Other CPU work overlapped this functional test. A separate
Vulkan Qwen2.5 14B probe measured cold prefill through 30,720 tokens
on a 32,768-token slot. Neither comparison selects a route.

With isolated Ollama 0.40.21, Qwen2.5 14B at 8,192 requested tokens
completed two windows of two trials per task. Policy repair accepted
4/4 and the pinned workspace protocol accepted 0/4 with no infrastructure
faults or timeouts. Reopening both reports reproduced the counts.
Coverage returned 4 and named only the workspace task for fallback.
This exercised the protocol without launching Pi.

**Hosted native.** The [paired draft test](https://github.com/blisspixel/fitr/actions/runs/49952337186)
at 8e875e9 rejected a mismatched file on Linux and independently
reconstructed the target, draft and pair commitments. At 128 and 512
tokens it observed zero cached tokens and 11 of 11 draft tokens
accepted at each step. These small checks do not establish losslessness.

### 0.11.30 release receipt

[Release 0.11.30](https://github.com/blisspixel/fitr/releases/tag/v0.11.30)
points at [3a2f3c4](https://github.com/blisspixel/fitr/commit/3a2f3c4440ee1abe5c533e2347dfc240c93be608).
[Main CI](https://github.com/blisspixel/fitr/actions/runs/49931102436)
passed all 18 checks with 82.26% aggregate coverage.
[Native acceptance](https://github.com/blisspixel/fitr/actions/runs/49931114195)
passed on Linux x64 and macOS Arm64.
The [release workflow](https://github.com/blisspixel/fitr/actions/runs/49932256719)
passed with 82.25% coverage. All nine manifest entries matched.
Windows amd64 reproduced SHA-256
`ad7f32afd06becf6b6e8fc725f6d47cac47e15c9b6770c5adac0cf6a87f18ca4`.

### Linux owned runtime, December 16, 2026

`TestLiveLinuxOwnedRuntime` passed on Ubuntu amd64 under WSL2 with an
RTX 4090, Ollama 0.40.22 and the installed `mistral-openorca:7b` model.
The Linux process used a private loopback listener and home. The server and
runner shared the dedicated process group. An eight-token generation request
completed. The runtime reported the single requested artifact at 8,192
tokens and 5,368,279,203 accelerator bytes. The test checked the launch,
configuration and artifact binding, rechecked listener ownership and verified
the process group and private home were gone on close. No model was pulled
and no existing service was stopped.

The official Linux amd64 archive had SHA-256
`6145ff43ff5238ad5ff4ddec271f45ab87e6f068dd6be8c288b95417e78c4bc2`.
This was a physical test copy. Its 28 library symlinks were materialized
as hard links to verified in-tree targets. The verifier still refuses
symlinks. The standalone test used Linux tmpfs after an installation hash
on a Windows-mounted drive exceeded its deadline. This does not cover a
stock symlinked installation, bare-metal Linux or AMD memory attribution.

To reproduce with a reviewed physical installation and an installed model,
set `FITR_LIVE_OWNED_EXE`, `FITR_LIVE_OWNED_STORE` and `FITR_LIVE_OWNED_MODEL`
and run `go test ./internal/autoruntime -run '^TestLiveLinuxOwnedRuntime$' -count=1 -v`.
This test launches its own runtime, loads the specified local model and
checks ownership. It does not grade replies.

Three separate two-candidate fitting attempts stopped before qualification.
One lost listener evidence during confirmation after both exploration points.
One lost the required memory headroom. One could not verify resident identity
and context together. Each stopped its private processes. No role was
confirmed or adopted.

### Windows prefix experiment, December 16, 2026

A pre-release Windows amd64 executable with SHA-256
`831961dddd23625e35b19c8e7b616c9b6adcf4c4c93393f132ef18a0fa1960a4`
ran `fitr experiment prefix` against llama-server b12774 on CPU with one
8,192-token slot and SmolLM2-135M-Instruct-Q4_K_M. The model SHA-256 was
`ed5fa30c487b282ec156c29062f1222e5c20875a944ac98289dbd242e947f747`.
The serving tokenizer counted 2,813 prefix tokens. A declaration of 2,814
was refused before chat. The saved report omitted the private text marker.

Each of `tool_call`, `tool_args_exact` and `tool_result_injection` received one
short and one prefixed request. Three replies reached the 512-token output
limit and were excluded from quality counts. No family had a complete
scorable pair. This exercises the native request and reporting paths only.

A second run with `--components` used the same server build, model and
prefix and pre-release executable SHA-256
`c51db4af432860d689716b9e4dc8c905ea07eaeb865ee57a7981ea47906a32a0`.
It reproduced the three truncated family cells and reported the component
cases separately. Of three cases at each depth, two short and one prefixed
selection reached the output cap. No valid lookup was observed. The
controlled tests exercise valid, missing and interrupted lookup paths.
These figures describe the smoke run and cannot qualify a model.

### Windows owned fitting, December 16, 2026

A Windows amd64 build of [6492349](https://github.com/blisspixel/fitr/commit/6492349d9e62cda295872093c7de435314ce7fd3)
ran a sealed comparative fitting on an RTX 4090 using an isolated Ollama
0.40.21 child and two installed models. The executable SHA-256 was
`5a70f84ce23034ca6226b185656f4792de0d10b6ad189087891bfbc0fbd3372c`.
This was a pre-release build. The plan required `output_health`, 8,192
tokens of effective context and at most 13 GiB resident, with a 2 GiB
reserve and f16 KV requested.

Both `mistral-openorca:7b` and `qwen2.5:14b` completed exploration and
fresh confirmation. The journal accounted for 342 of 600 requests and
125,596 of 250,000 reserved output tokens. The latter is a budget charge.
The confirmed choice was `mistral-openorca:7b`, artifact SHA-256
`12dc6acc14d0c4d3309e035cac6ff83e64c023aa774b21c41e342982699f436c`.

| Sealed requirement | Fresh confirmation |
|---|---|
| Output health | PASS |
| Effective context | 8,192 tokens |
| Resident allocation at that context | 5,368,279,203 bytes |

The first `tailor status` readback showed zero direct points and exposed
the device key. Reopening the same records after the reporting fix showed
both journal counts at 2/2, the confirmed model and an opaque device ID.
The receipt reported `qualified=true` for this role. Delegated status
returned 4 and `auto status` returned 0. Adoption stayed pending. The
profile was uncalibrated and the boundary probe was shorter than the
window. This run leaves long-context quality, coding and harness behavior
unmeasured. The user's serving runtime was left in place.

### 0.11.29 release receipt

[Release 0.11.29](https://github.com/blisspixel/fitr/releases/tag/v0.11.29)
points at [c5bc327](https://github.com/blisspixel/fitr/commit/c5bc3278fdf487456f0cfa48cf60198fc58c2abe).
[Main CI](https://github.com/blisspixel/fitr/actions/runs/49891593352)
passed all 18 checks with 82.22% aggregate coverage.
[Native acceptance](https://github.com/blisspixel/fitr/actions/runs/49891616962)
passed on Linux x64 and macOS Arm64. The
[release workflow](https://github.com/blisspixel/fitr/actions/runs/49892933115)
passed with 82.23% coverage. The installed Windows amd64 executable printed
`fitr 0.11.29` and matched SHA-256
`eddc4974de76f81aec3efa0703a2405ab03412bca477986237382f7322be3e35`.

### 0.11.28 release receipt

[Release 0.11.28](https://github.com/blisspixel/fitr/releases/tag/v0.11.28)
points to `36ad14e753756777c49dcdda61f9d3bd24cdceb0`.
[Main CI](https://github.com/blisspixel/fitr/actions/runs/49702198733)
passed at 82.18% aggregate coverage. The same revision passed
[Linux x64 and macOS Arm64 native acceptance](https://github.com/blisspixel/fitr/actions/runs/49704560845)
and all three [tagged installer checks](https://github.com/blisspixel/fitr/actions/runs/49708843912).
The first upload stopped because the owner draft was absent. Creating the
draft and rerunning the failed job completed verification without moving
the tag. For future releases, create the owner draft before pushing the tag.

The downloaded release contained ten files. All nine payloads matched
`SHA256SUMS`. A clean Windows amd64 build with Go 1.27.5, `CGO_ENABLED=0`,
`-trimpath` and `-ldflags="-s -w"` matched the release executable. The
installed update from 0.11.25 printed `fitr 0.11.28` and matched SHA-256
`427b0dc9b2a716dbffa36905d36f39ebcfc4d9858adaf97f02f573135d9c483c`.
Linux owned runtime checks used a mock executable. Live Linux Ollama
acceptance and the [historical Defender investigation](#windows-antivirus-investigation-december-2-2026)
remain open.

### 0.11.23 release receipt

[Release 0.11.23](https://github.com/blisspixel/fitr/releases/tag/v0.11.23)
points to `33a4440038bd3c18a41c1fcccfb07699fc47864b`. The exact revision
passed [main CI](https://github.com/blisspixel/fitr/actions/runs/47468282499)
at 81.06% aggregate coverage,
[Linux x64 and macOS Arm64 native acceptance](https://github.com/blisspixel/fitr/actions/runs/47468287212),
and the three [tagged installer checks](https://github.com/blisspixel/fitr/actions/runs/47469200622).
All ten assets matched the manifest. An independent clean Go 1.27.4 Windows
amd64 rebuild and the installed executable both matched the asset SHA-256
`592ec8d55b56362049f535252793ff8cd000898acefebe7cba234fee15321263`.
The tagged Windows executable completed the three-case local Ollama endpoint
probe. A custom Defender scan reported no threats with intelligence
1.463.604.0 and real-time protection enabled. A December 5 rescan of the
matching installed bytes reported no threats with intelligence 1.463.608.0.

An independent Windows build of that revision exercised vLLM 0.34.0 in an
isolated CPU container with pinned Qwen2.5-0.5B-Instruct weights. An initial
three-request run hit its 20-second client deadlines. The repeat completed
three requests in 619 to 1,557 ms and missed all three exact markers. fitr
returned a measured failure. The engine's stop and latency observation
counts each increased by three across the observation window. The vLLM
image, model revision and remaining GPU acceptance are recorded in
[#172](https://github.com/blisspixel/fitr/issues/172).

### 0.11.22 Windows local setup and serving follow-up

The [0.11.22 release](https://github.com/blisspixel/fitr/releases/tag/v0.11.22)
is commit `1226979def4875e3f20d96a5196b4f28d9f5c534`. Its installed
Windows amd64 binary reported Ollama 0.40.19 and 15 models on an RTX 4090
and chose the existing-model path. An independent build from that source
changed only the default Ollama port for an isolated empty model store.
The preview left the store empty. An approved pull added
`qwen3:1.7b` (1,359,293,444 bytes; registry digest
`8f68893c685c3ddff2aa3fffce2aa60a30bb2da65ca488b61fff134a4d1730e7`) in
88 seconds. The installed binary then used the isolated endpoint to advise
at 4,096 tokens and complete one quick run with verified effective context.
That run produced JSON and HTML evidence. This exercised an existing runtime
with an empty store. First installation and repeatable model-quality
qualification remain open.

A separate CPU-only llama-server b12774 served
`SmolLM2-135M-Instruct-Q4_K_M.gguf` with four configured slots of 2,048
tokens each. Its serving experiment produced 20 nonempty completions after
two excluded warmups and reopened the sealed bundle offline. Request TTFT
p95 was 68.10 ms and client queue p95 was 4,667.45 ms in this short burst.
The configured slots were a preflight observation. The model file hash
remained observed-only. The same endpoint's OpenAI-compatible API listed
the model and refused a measured run without matching artifact identity.
Task quality and shared-deployment capacity remain unmeasured.

### Windows antivirus investigation, December 2, 2026

[#151](https://github.com/blisspixel/fitr/issues/151) tracks a Defender
`Trojan:Win32/Bearfoos.A!ml` detection during a Windows update from 0.11.10 to
0.11.13. Event 1117 reported quarantine; Defender reported `IsActive=false`
and `DidThreatExecute=false`. The operator subsequently allowed the file.
Real-time protection remained enabled. This is not vendor clearance.

The installed file's SHA-256 is
`d312dbbffb41f1efdb9e64f39bbe0a63b1abe96fcd49b6d1f40fe08bc73f8e9b`,
matching the public release asset and the original receipt below. Reading
build information without launching the executable reported Go 1.27.4,
revision `6e6de7795af321b1c5c228875e3c8afec3b18355`, `vcs.modified=false`,
and the recorded module checksums. The executable has no Authenticode
signature. An independent clean checkout of that exact tag, built on Windows
amd64 with Go 1.27.4, `CGO_ENABLED=0`, `-trimpath` and `-ldflags="-s -w"`,
produced the same SHA-256. `go mod verify` passed. This establishes matching
bytes from the tagged source and verified local module cache, not a malware
classification or independent toolchain attestation.

The original detection used engine 1.1.26100.4 and intelligence 1.463.565.0.
An intelligence update reached 1.463.568.0. A custom command-line scan of the
rebuilt file returned `0x80508023`, so it supplied no clean scan result.
The detection remains unresolved; do not describe it as a confirmed false
positive or use an exclusion as acceptance. The operator requested dependency
updates and a new release before Microsoft submission. That order does not
resolve the old detection or establish antivirus clearance for new bytes.
Historical CI and native receipts remain
historical evidence, with this later Windows finding explicitly attached.

### Unpublished 0.11.17 tag

The [0.11.17 tagged run](https://github.com/blisspixel/fitr/actions/runs/47246116413)
was rejected at runner setup because its workflow contained an abbreviated
action pin. It produced no release assets. PR CI now checks full action pins
in the tag-only workflow before a release tag is created.

### 0.11.20 release receipt

[Release 0.11.20](https://github.com/blisspixel/fitr/releases/tag/v0.11.20)
points to `2ffe00bb233575901fc61d1abd6ea4768def7165`.
[Main CI](https://github.com/blisspixel/fitr/actions/runs/47278586866) passed
18 checks with 81.13% aggregate coverage. The Windows suite passed at 80.27%.
[Linux and macOS native acceptance](https://github.com/blisspixel/fitr/actions/runs/47278594240)
and all three [tagged installer checks](https://github.com/blisspixel/fitr/actions/runs/47279261144)
passed.

All ten assets matched the manifest. The Windows amd64 asset matched a local
tagged rebuild at SHA-256
`831deb723fe6fbcf65f29b0f747713a0f6c61c397dc108dc583d2241a4b8c040`.
The same bytes passed eight official SDK cases and a router response replay.
An owned Ollama 0.40.19 fitting on a Windows RTX 4090 saved and reopened two
8,192-token CUDA records. Neither candidate met the required structured-output
floor with sufficient evidence. No confirmation or adoption ran.
Defender reported no threats after installation with real-time protection enabled.

### 0.11.19 release receipt

[Release 0.11.19](https://github.com/blisspixel/fitr/releases/tag/v0.11.19)
points to `702959b9516c38f41c639f9741ba79108d9da1a4`.
[Main CI](https://github.com/blisspixel/fitr/actions/runs/47273767747) passed
18 checks with 81.09% aggregate coverage.
[Native acceptance](https://github.com/blisspixel/fitr/actions/runs/47273773049)
passed Linux amd64 and macOS arm64. All three
[tagged installer checks](https://github.com/blisspixel/fitr/actions/runs/47274429902)
passed, and all ten downloaded assets matched the manifest.

The Windows amd64 release matched an independent tagged rebuild at SHA-256
`8eb27c032998283a273493c43666f894f281c874f40d47f8e5c91fdc27e22455`.
On an RTX 4090, llama-server b12774 reported an 8,192-token Vulkan allocation
for two 4,096-token slots. The CLI resolved the allocation, declined the
mismatched context, left an unloaded model unloaded, and withheld allocation
counters for a direct non-router server. Defender's custom scan reported no
threats after installation with real-time protection enabled.

### 0.11.18 release receipt

[Release 0.11.18](https://github.com/blisspixel/fitr/releases/tag/v0.11.18)
points to `5343fdb98e68a77919532a816a1fb3ede918babd`.
[Main CI](https://github.com/blisspixel/fitr/actions/runs/47247186809) passed
18 checks with 81.10% aggregate coverage.
[Native acceptance](https://github.com/blisspixel/fitr/actions/runs/47247193041)
passed Linux amd64 and macOS arm64.
[Tagged release checks](https://github.com/blisspixel/fitr/actions/runs/47247792904)
passed all three installers, and the ten downloaded assets matched the release
manifest.

The Windows amd64 release matched an independent tagged rebuild at SHA-256
`1ceb91d77cbe484bf9b4106b56b087e6f9cc6498f90842bbb06f79b60ffdec90`.
Those bytes passed the Windows two-model CPU loop, a Vulkan run on an RTX 4090
with 31 of 31 layers offloaded, and eight official SDK cases. Defender reported
no threats in the custom scan of the installed file with real-time protection
enabled. The original 0.11.13 detection remains open in
[#151](https://github.com/blisspixel/fitr/issues/151).

### 0.11.16 release receipt

The [0.11.16 release](https://github.com/blisspixel/fitr/releases/tag/v0.11.16)
points to `fd3e75c697b5f3742d63109a8b6213b457159290`.
[Main CI](https://github.com/blisspixel/fitr/actions/runs/47235328569) passed
all 18 hosted jobs. [Native acceptance](https://github.com/blisspixel/fitr/actions/runs/47235333174)
passed on Linux amd64 and macOS arm64 with llama.cpp b12774. The
[tagged workflow](https://github.com/blisspixel/fitr/actions/runs/47236632439/attempts/2)
passed all three installer jobs. The ten downloaded draft assets matched the
release manifest.

The Windows amd64 release and independent clean tagged rebuild both have
SHA-256 `a597fc68b2e24e3372e58f4848ccdf00a2a17196b77326d188265f42154c07ab`.
Those bytes passed a two-model CPU loop, a one-model Vulkan run whose server
logged all 31 layers offloaded on an RTX 4090, and eight MCP SDK cases.
Defender's custom scan found no threats with intelligence `1.463.588.0`.
The public installer verified and installed the same bytes. Microsoft's
software developer portal requires sign-in to submit the separate 0.11.13
detection in [#151](https://github.com/blisspixel/fitr/issues/151).

Go's embedded module version depends on whether the checkout can see the
release tag. Native acceptance's shallow checkout and an independent
pre-tag build had different hashes. The matched bytes above used the exact
tag in both builds.

### 0.11.15 release receipt

The published [0.11.15 release](https://github.com/blisspixel/fitr/releases/tag/v0.11.15) points to `cb75d1d07aa6a57768be348034c3f8d0701b7ece`.
[Main CI 46973735207](https://github.com/blisspixel/fitr/actions/runs/46973735207)
passed all 18 jobs at 81.09% aggregate coverage (31160/38427).
[Native acceptance 46973737570](https://github.com/blisspixel/fitr/actions/runs/46973737570)
passed Linux amd64 and macOS arm64 with llama.cpp b12774. Both native
receipts report four saved results and `fitr 0.11.15`.

The build job in
[release workflow 46988971397](https://github.com/blisspixel/fitr/actions/runs/46988971397)
passed at 81.09% coverage (31162/38427). It repeated the race, lint,
vulnerability and fuzz checks, six static target builds and the deterministic
Linux rebuild. Govulncheck reported no vulnerabilities. All three release installer jobs passed. The ten downloaded
draft assets passed the expected asset set and nine manifest checks.
The manifest SHA-256 is
`2a1ffaabc99402b429c11d5c74e12c76066079eaf4aed278557cfe17cef10f9f`.

The Windows amd64 executable is 17,013,248 bytes with SHA-256
`9ce09e558563f86c3878ac9b95ada3d2144020676f2da7cbff817005d86c5fe1`.
The exact tagged source independently built to the same bytes in WSL
with Linux Go 1.27.4, CGO disabled, trimpath and stripped symbols.
Those bytes passed the two-model CPU loop on Windows with llama.cpp b12774,
four threads, one slot and 8192 context. Four results were saved. Board and
Compare refused unbound artifacts. The official MCP SDK 2.3.0 passed all
eight cases with that executable. These tests cover native readback and
SDK interop. Role, long-context and named-harness acceptance remain open.

The published Windows installer verified and installed the same bytes with real-time protection enabled. The installed executable printed `fitr 0.11.15`.

The separate Microsoft Defender investigation remains open in
[#151](https://github.com/blisspixel/fitr/issues/151).

### 0.11.13 release receipt

Release [0.11.13](https://github.com/blisspixel/fitr/releases/tag/v0.11.13)
is bound to commit `6e6de7795af321b1c5c228875e3c8afec3b18355`.
[Main CI 43942270791](https://github.com/blisspixel/fitr/actions/runs/43942270791)
passed with **81.03% aggregate coverage** (30971/38224 statements). The
[release workflow 43943658513](https://github.com/blisspixel/fitr/actions/runs/43943658513)
measured **81.03%** (30974/38224 statements) and repeated race, lint with
golangci-lint v2.14.0, govulncheck v1.7.0 on Go 1.27.4 with no vulnerabilities
found, sixteen fuzz smoke targets including the context overflow parser, the
1600-line cap, six binary builds, deterministic rebuild, and all three
installer jobs. It uploaded ten verified assets into the owner draft. The
owner published the release on November 16 UTC. The tag is annotated.
`git verify-tag v0.11.13` reports no signature.

[Native acceptance 43942360571](https://github.com/blisspixel/fitr/actions/runs/43942360571)
passed the installed-binary loop on Linux amd64 and macOS against
checksum-pinned llama-server b12359 and both pinned GGUF artifacts. Each
run recorded result_count=4 and status=pass. The installed binary reported
`fitr 0.11.13`. The Linux job ran
`llama-b12359/llama-server`.

All ten published assets passed the release workflow's checksum check. The
downloaded Windows amd64 executable is **16,962,560 bytes**, below the shared
**16,997,800-byte** ceiling. Its build info is go1.27.4, revision
`6e6de7795af321b1c5c228875e3c8afec3b18355`, and `vcs.modified=false`. Its
SHA-256 is
`d312dbbffb41f1efdb9e64f39bbe0a63b1abe96fcd49b6d1f40fe08bc73f8e9b`,
checked against the downloaded bytes and `SHA256SUMS`. The release build
checked that the Linux amd64 binary prints `fitr 0.11.13`. The downloaded
Linux amd64 binary prints the same version. Manifest SHA-256:
`af761cb939fe460ce01be8aceaa8ea9dd9dd9334965cacac33bb18e27f95ff0a`.

The tagged revision shows recovered tool results beside an accepted
workload outcome. New plans seal `fitr.workload.analysis.v3`. A failed,
malformed, or denied tool status is distinct from verifier rejection.
Process counts, including explicit zeros, stay observations. Historical
plans keep analysis v2. A GGUF that declares `num_loops`,
`recurrent_kv_cache_mode`, or a scalar loop layer count is looped. The KV
projection is withheld with reason `looped-architecture`. A missing key is
not filled in. A wrong shape is unmeasured. The file count is not the
serving configuration, and a publisher recommendation that the artifact
does not carry stays unobserved. A serving loop count or cache mode enters
the sealed manifest only when the runtime reported it or the run was
started with it. llama.cpp b12359 does not report a loop count. Two sealed
results at different loop counts or cache modes are different
configurations. The optional loop experiment axis stays out. No dependency
was added. Sixteen fuzz smoke targets ran.
`FuzzDecodeModelSetBundle`, `FuzzDecodeServingBundle`, and
`FuzzDecodeTokenPlan` are in the tree and were not among those steps.

Native acceptance did not measure a resident model-set total. This receipt
does not accept the Jinja half of the oversized-prompt check, a recorded Pi
process, a native local-model pi-workspace trial, or an overnight pack's
wall time, disk, and resolved count. It does not accept a rendered qualified
selection or an allowlisted benchmark click. It does not accept native
Phoenix model-loading. It does not accept a simultaneous model-set
observation, a spill and eviction receipt, or exact-context OTHER. It does
not add a catalog, a delete path, Streamable HTTP, or A2A. It is not 1.0.
The 0.11.12 receipt is unchanged.

### 0.11.12 release receipt

Release [0.11.12](https://github.com/blisspixel/fitr/releases/tag/v0.11.12)
is bound to commit `9e9f4a8bbe3d052307c68b0339ea65f7b7b2d5ae`.
[Main CI 43924280951](https://github.com/blisspixel/fitr/actions/runs/43924280951)
passed with **80.98% aggregate coverage** (30804/38039 statements). The
[release workflow 43925434939](https://github.com/blisspixel/fitr/actions/runs/43925434939)
measured **80.99%** (30806/38039 statements) and repeated race, lint with
golangci-lint v2.14.0, govulncheck v1.7.0 on Go 1.27.4 with no vulnerabilities
found, sixteen fuzz smoke targets including the context overflow parser, the
1600-line cap, six binary builds, deterministic rebuild, and all three
installer jobs. It uploaded ten verified assets into the owner draft. The
owner published the release on November 16 UTC. The tag is annotated.
`git verify-tag v0.11.12` reports no signature.

[Native acceptance 43924336107](https://github.com/blisspixel/fitr/actions/runs/43924336107)
passed the installed-binary loop on Linux amd64 and macOS against
checksum-pinned llama-server b12359 and both pinned GGUF artifacts. Each
run recorded result_count=4 and status=pass. The installed binary reported
`fitr 0.11.12`. The Linux job ran
`llama-b12359/llama-server`.

All ten published assets passed the release workflow's checksum check. The
downloaded Windows amd64 executable is **16,932,352 bytes**, below the shared
**16,951,720-byte** ceiling. Its build info is go1.27.4, revision
`9e9f4a8bbe3d052307c68b0339ea65f7b7b2d5ae`, and `vcs.modified=false`. Its
SHA-256 is
`946d05c536ed2960be1417095238996ff3c952bda42058b369526857c4fffcb4`,
checked against the downloaded bytes and `SHA256SUMS`. The release build
checked that the Linux amd64 binary prints `fitr 0.11.12`. Manifest SHA-256:
`03ec88fbdddd068927df54558c6a2eeb0bd07ca9655bad666ed28e5028e1ee00`.

The tagged revision keeps llama-server `/props` readable when
`chat_template_caps` contains a non-boolean value. llama.cpp b12359 writes
`reasoning_effort_levels` as a string array beside the boolean flags. A
coding pass or fail is stored only when the sealed execution policy is
bubblewrap isolation and each scoreable observation has a validating
verifier receipt. A disabled or unsafe count stays rejected. A mistyped
command or flag is a usage notice and is not sent to a runtime. Guided plan
approval holds the fitting lease. `opentelemetry-api` is 1.45.2. No
dependency was added. Sixteen fuzz smoke targets ran.
`FuzzDecodeModelSetBundle`, `FuzzDecodeServingBundle`, and
`FuzzDecodeTokenPlan` are in the tree and were not among those steps.

Native acceptance did not measure a resident model-set total. This receipt
does not accept the Jinja half of the oversized-prompt check, a recorded Pi
process, a native local-model pi-workspace trial, or an overnight pack's
wall time, disk, and resolved count. It does not accept a rendered qualified
selection or an allowlisted benchmark click. It does not accept native
Phoenix model-loading. It does not accept a simultaneous model-set
observation, a spill and eviction receipt, or exact-context OTHER. It does
not add a catalog, a delete path, Streamable HTTP, or A2A. It is not 1.0.
The 0.11.11 receipt is unchanged.

### 0.11.11 release receipt

Release [0.11.11](https://github.com/blisspixel/fitr/releases/tag/v0.11.11)
is bound to commit `547777e48835bd89c3024ca2f2a34aaa654f65af`.
[Main CI 43288882538](https://github.com/blisspixel/fitr/actions/runs/43288882538)
passed with **80.82% aggregate coverage** (30606/37871 statements). The
[release workflow 43289744659](https://github.com/blisspixel/fitr/actions/runs/43289744659)
measured **80.81%** (30603/37871 statements) and repeated race, lint with
golangci-lint v2.14.0, govulncheck v1.7.0 on Go 1.27.4 with no vulnerabilities
found, sixteen fuzz smoke targets including the context overflow parser, the
1600-line cap, six binary builds, deterministic rebuild, and all three
installer jobs. It uploaded ten verified assets into the owner draft. The
owner published the release on November 12 UTC. The tag is annotated.
`git verify-tag v0.11.11` reports no signature.

[Native acceptance 43289953521](https://github.com/blisspixel/fitr/actions/runs/43289953521)
passed the installed-binary loop on Linux amd64 and macOS arm64 against
checksum-pinned llama-server b10700 and both pinned GGUF artifacts. Each
run recorded result_count=4 and status=pass. The installed binary reported
`fitr 0.11.11`.

All ten published asset digests match `SHA256SUMS`. The Windows amd64
executable is **16,918,016 bytes**, below the shared **16,951,720-byte**
ceiling. The downloaded file's build info is go1.27.4, revision
`547777e48835bd89c3024ca2f2a34aaa654f65af`, and `vcs.modified=false`. Its
SHA-256 is
`3c9876cd49533d7092ef1d5b4fd01e4cb173c279aa6a4993d222c9b189217fb3`,
checked against the downloaded bytes. The release build checked that the
Linux amd64 binary prints `fitr 0.11.11`. Manifest SHA-256:
`0e5dbb59a96b5dfa83229be3c191e1cf051aca92502d6c41441d36c2ef40e739`.

The tagged revision seals an ordered model-set plan and derives an
unresolved report. `co_resident` stays false. One process-list body is not
one observation. A sum of isolated sizes, llama-server props, an unpinned
router body, an empty OpenAI list, and a sleeping row do not establish
co-residency. The command does not contact a runtime, and the result does
not enter the single-model Board. The same revision names the suggest
library tags checked on 2026-11-12 and pins the module, CI, and the release
workflow to Go 1.27.4 after GO-2026-6859. Sixteen fuzz smoke targets ran.
`FuzzDecodeModelSetBundle`, `FuzzDecodeServingBundle`, and
`FuzzDecodeTokenPlan` are in the tree and were not among those steps.

Native acceptance did not measure a resident model-set total. This receipt
does not accept the Jinja half of the oversized-prompt check, a recorded Pi
process, a native local-model pi-workspace trial, or an overnight pack's
wall time, disk, and resolved count. It does not accept a rendered qualified
selection or an allowlisted benchmark click. It does not accept native
Phoenix model-loading. It does not accept a simultaneous model-set
observation, a spill and eviction receipt, or exact-context OTHER. It does
not add a catalog, a delete path, Streamable HTTP, or A2A. It is not 1.0.
The 0.11.10 receipt is unchanged.

### 0.11.10 release receipt

Release [0.11.10](https://github.com/blisspixel/fitr/releases/tag/v0.11.10)
is bound to commit `fb507ac70db3a5ecb84d525099a770bda51775e0`.
[Main CI 39541818872](https://github.com/blisspixel/fitr/actions/runs/39541818872)
passed with **80.85% aggregate coverage** (30298/37475 statements). The
[release workflow 39542422661](https://github.com/blisspixel/fitr/actions/runs/39542422661)
measured **80.85%** (30299/37475 statements) and repeated race, lint with
golangci-lint v2.14.0, govulncheck v1.7.0 on Go 1.27.3 with no vulnerabilities
found, sixteen fuzz smoke targets including the GGUF metadata reader seeded
with the published recurrent-layer prefix, the 1600-line cap, six binary
builds, deterministic rebuild, and all three installer jobs. It uploaded ten
verified assets into the owner draft. The owner published the release on
October 21 UTC. The tag is annotated and SSH-signed.

[Native acceptance 39541921041](https://github.com/blisspixel/fitr/actions/runs/39541921041)
passed the installed-binary loop on Linux amd64 and macOS arm64 against
checksum-pinned llama-server b10700 and both pinned GGUF artifacts. Each
run recorded result_count=4 and status=pass. The installed binary reported
`fitr 0.11.10`.

All ten downloaded public assets passed the checksum manifest. The Windows
amd64 executable is **16,862,208 bytes**, below the shared **16,897,448-byte**
ceiling, and was built with go1.27.3 from the tagged revision with
`vcs.modified=false`. It reports `fitr 0.11.10`. The release build checked
that the Linux amd64 binary prints the same version. Public Windows SHA-256:
`af94a9e06d80c90807e8f151129327da221cc60fd37790d11d13bf4fc2ba7d76`.
Manifest SHA-256:
`5072b1c16802edefd2128717493c543f443819add90fc052b28da4219269c1be`.

The retained header is the first 2048 bytes of a published Qwen3.5 GGUF.
Its boolean array matches llama.cpp
`4a89937354190cef5a97baf8eeb17336105eb72d`: 18 recurrent decoder layers,
6 full-attention decoder layers, and one non-recurrent prediction slot.
Fixed state is 20201472 bytes and stays constant as context grows. Source
screening of the truncated prefix stays unresolved. The prediction-slot KV
tensor, sequence planes, and a measured resident total stay outside the
projection. Native acceptance did not measure that resident total. This
receipt does not accept the Jinja half of the oversized-prompt check, a
recorded Pi process, a native local-model pi-workspace trial, or an
overnight pack's wall time, disk, and resolved count. It does not accept a
rendered qualified selection or an allowlisted benchmark click. It does not
accept native Phoenix model-loading. It does not add a catalog, a delete
path, Streamable HTTP, or A2A. It is not 1.0.

### 0.11.9 release receipt

Release [0.11.9](https://github.com/blisspixel/fitr/releases/tag/v0.11.9)
is bound to commit `7e435f1d0675f7b1063d1242b42eed2151455a64`.
[Main CI 39531163418](https://github.com/blisspixel/fitr/actions/runs/39531163418)
passed with **80.84% aggregate coverage** (30296/37475 statements). The
[release workflow 39532207405](https://github.com/blisspixel/fitr/actions/runs/39532207405)
measured **80.84%** (30295/37475 statements) and repeated race, lint with
golangci-lint v2.14.0, govulncheck v1.7.0 on Go 1.27.3 with no vulnerabilities
found, sixteen fuzz smoke targets including the context overflow parser,
the 1600-line cap, six binary builds, deterministic rebuild, and all three
installer jobs. It uploaded ten verified assets into the owner draft. The
owner published the release on October 21 UTC. The tag is annotated and
SSH-signed.

[Native acceptance 39531689662](https://github.com/blisspixel/fitr/actions/runs/39531689662)
passed the installed-binary loop on Linux amd64 and macOS arm64 against
checksum-pinned llama-server b10700 and both pinned GGUF artifacts. The
installed binary reported `fitr 0.11.9`.

All ten downloaded public assets passed the checksum manifest. The Windows
amd64 executable is **16,862,208 bytes**, below the shared **16,897,448-byte**
ceiling, and was built with go1.27.3 from the tagged revision with
`vcs.modified=false`. It reports `fitr 0.11.9`. The release build checked
that the Linux amd64 binary prints the same version. Public Windows SHA-256:
`bd7f1f8a0592434ffe677cea7d8082ea8df6f7b652cd5b63474072b8108dd09e`.
Manifest SHA-256:
`6cd21142561f12b112338a67f9fcfd52d956ead15db8109eda989cbb8c860edd`.

Ollama 0.40.4's exact numbered overflow sentence is recognized as
context_limit. One Go-template run kept window 2048 and reserve 128, and
the 8192-byte tier was context_limit. The 2048-byte tier failed
invalid_json, so that phase has no verified prefix. Native acceptance did
not repeat that run. This receipt does not accept the Jinja half of the
oversized-prompt check, a recorded Pi process, a native local-model
pi-workspace trial, or an overnight pack's wall time, disk, and resolved
count. It does not accept a rendered qualified selection or an allowlisted
benchmark click. It does not accept native Phoenix model-loading. It does
not add a catalog, a delete path, Streamable HTTP, or A2A. It is not 1.0.

### 0.11.8 release receipt

Release [0.11.8](https://github.com/blisspixel/fitr/releases/tag/v0.11.8)
is bound to commit `eb25802f5d37933222eeea31fb064123dbe4851c`.
[Main CI 39487808815](https://github.com/blisspixel/fitr/actions/runs/39487808815)
passed with **80.83% aggregate coverage** (30270/37451 statements). The
[release workflow 39488777231](https://github.com/blisspixel/fitr/actions/runs/39488777231)
measured **80.83%** (30271/37451 statements) and repeated race, lint with
golangci-lint v2.14.0, govulncheck v1.7.0 on Go 1.27.2 with no vulnerabilities
found, fifteen fuzz smoke targets including the token condition plan decoder,
the 1600-line cap, six binary builds, deterministic rebuild, and all three
installer jobs. It uploaded ten verified assets into the owner draft. The
owner published the release on October 20 UTC. The tag is annotated and
SSH-signed.

[Native acceptance 39487850457](https://github.com/blisspixel/fitr/actions/runs/39487850457)
passed the installed-binary loop on Linux amd64 and macOS arm64 against
checksum-pinned llama-server b10700 and both pinned GGUF artifacts. The
installed binary reported `fitr 0.11.8`.

All ten downloaded public assets passed the checksum manifest. The Windows
amd64 executable is **16,858,624 bytes**, below the shared **16,897,448-byte**
ceiling, and was built with go1.27.2 from the tagged revision with
`vcs.modified=false`. It reports `fitr 0.11.8`. The release build checked
that the Linux amd64 binary prints the same version. Public Windows SHA-256:
`8b84ab3dc33a24b31552593907b074de2f3a50a8efde489fd7c7a258c7d24669`.
Manifest SHA-256:
`8abe537e84b85748a0bfb868720752e84596367351004fd0310798c97af72e52`.

This receipt does not accept a live oversized-prompt refusal on a legacy Go
template and a Jinja template, a recorded Pi process, a native local-model
pi-workspace trial, or an overnight pack's wall time, disk, and resolved
count. It does not accept a rendered qualified selection or an allowlisted
benchmark click. It does not accept native Phoenix model-loading. New
pi-workspace plans seal fitr.pi-preservation.v1 and read the corrected port
from the task file. Historical plans keep six checks. Token conditions are a
separate unsubmitted receipt, fitr.context-token-account.v2. The request
budget stays seven, and a second reopen is not sealed. This receipt does not
launch Pi.

### 0.11.7 release receipt

Release [0.11.7](https://github.com/blisspixel/fitr/releases/tag/v0.11.7)
is bound to commit `cee81dcb22b1ba2ffc18befeb7e297da691652ba`.
[Main CI 39288448635](https://github.com/blisspixel/fitr/actions/runs/39288448635)
passed with **80.61% aggregate coverage** (29876/37062 statements). The
[release workflow 39289535435](https://github.com/blisspixel/fitr/actions/runs/39289535435)
measured **80.61%** (29877/37062 statements) and repeated race, lint with
golangci-lint v2.14.0, govulncheck v1.7.0 on Go 1.27.2 with no vulnerabilities
found, fourteen fuzz smoke targets including the external-reference verifier,
the 1600-line cap, six binary builds, deterministic rebuild, and all three
installer jobs. It uploaded ten verified assets into the owner draft. The
owner published the release on October 19 UTC. The tag is annotated and
SSH-signed.

[Native acceptance 39288623809](https://github.com/blisspixel/fitr/actions/runs/39288623809)
passed the installed-binary loop on Linux amd64 and macOS arm64 against
checksum-pinned llama-server b10700 and both pinned GGUF artifacts.

All ten downloaded public assets passed the checksum manifest. The Windows
amd64 executable is **16,756,224 bytes**, below the shared **16,793,512-byte**
ceiling, and was built with go1.27.2 from the tagged revision with
`vcs.modified=false`. The downloaded Linux amd64 executable reports
`fitr 0.11.7` with the same build identity. Public Windows SHA-256:
`130538077730a31ce27b9cca7256a2f0e7fc687beed0d19fd8525789a38fd4c2`.
Manifest SHA-256:
`9167c8a599602aceb3d47d08047c6815954a46ebcaf7e655f3dc4348f709a20f`.

This receipt does not accept a live oversized-prompt refusal on a legacy Go
template and a Jinja template, a recorded Pi process, a native local-model
pi-workspace trial, or an overnight pack's wall time, disk, and resolved
count. It does not accept a rendered qualified selection or an allowlisted
benchmark click. It does not accept native Phoenix model-loading. Scoring
policy v9 stores a coding extraction miss as INCONCLUSIVE. The plain column
prints INCL. A trial that never started stays SKIP. A sealed policy v8 card
keeps the SKIP tag. The official MCP SDK job runs on CPython 3.15.0, and mcp
stays at 2.2.0. The published 0.11.6 bar session was not repeated.

### 0.11.6 release receipt

Release [0.11.6](https://github.com/blisspixel/fitr/releases/tag/v0.11.6)
is bound to commit `3986f3830894818e4c6fa5b626c0d3e169beb3d1`.
[Main CI 39199505067](https://github.com/blisspixel/fitr/actions/runs/39199505067)
passed with **80.61% aggregate coverage** (29880/37068 statements). The
[release workflow 39200055798](https://github.com/blisspixel/fitr/actions/runs/39200055798)
measured **80.60%** (29877/37068 statements) and repeated race, lint with
golangci-lint v2.14.0, govulncheck v1.7.0 on Go 1.27.2 with no vulnerabilities
found, fourteen fuzz smoke targets including the external-reference verifier,
the 1600-line cap, six binary builds, deterministic rebuild, and all three
installer jobs. It uploaded ten verified assets into the owner draft. The
owner published the release on October 19 UTC. The tag is annotated and
SSH-signed.

[Native acceptance 39199523682](https://github.com/blisspixel/fitr/actions/runs/39199523682)
passed the installed-binary loop on Linux amd64 and macOS arm64 against
checksum-pinned llama-server b10700 and both pinned GGUF artifacts.

All ten downloaded public assets passed the checksum manifest. The Windows
amd64 executable is **16,754,688 bytes**, below the shared **16,793,512-byte**
ceiling, and was built with go1.27.2 from the tagged revision with
`vcs.modified=false`. The downloaded Linux amd64 executable reports
`fitr 0.11.6` with the same build identity. Public Windows SHA-256:
`b98ae34f21271afd43fe4f097a53e33164011a1a4ceb89690f173a173acaba79`.
Manifest SHA-256:
`a35444577ca124f76d99e21b46e3c0e4d25f744c818e253de297c52499687793`.

This receipt does not accept a live oversized-prompt refusal on a legacy Go
template and a Jinja template, a recorded Pi process, a native local-model
pi-workspace trial, or an overnight pack's wall time, disk, and resolved
count. It does not accept a rendered qualified selection or an allowlisted
benchmark click. The shorter bar chip shipped in this revision. The release
workflow did not exercise it. After publication, a session of this binary
on Omarchy 4.0.5 showed the hidden empty chip, the state word, and the
short panel. A shell restart was required before that chip replaced the
previous one. The note is in [the Omarchy bar](omarchy.md). That session
does not accept a rendered qualified selection or an allowlisted click.
The partial session of the published 0.11.5 binary remains in the section
below.

### 0.11.5 release receipt

Release [0.11.5](https://github.com/blisspixel/fitr/releases/tag/v0.11.5)
is bound to commit `44604a3d541542c4c5c4e1e054921c28e2b62f21`.
[Main CI 39185290384](https://github.com/blisspixel/fitr/actions/runs/39185290384)
passed with **80.61% aggregate coverage** (29879/37068 statements). The
[release workflow 39185742681](https://github.com/blisspixel/fitr/actions/runs/39185742681)
measured **80.60%** (29876/37068 statements) and repeated race, lint with
golangci-lint v2.14.0, govulncheck v1.7.0 on Go 1.27.2 with no vulnerabilities
found, fourteen fuzz smoke targets including the external-reference verifier,
the 1600-line cap, six binary builds, deterministic rebuild, and all three
installer jobs. It uploaded ten verified assets into the owner draft. The
owner published the release on October 19 UTC. The tag is annotated and has
no SSH signature.

[Native acceptance 39185317048](https://github.com/blisspixel/fitr/actions/runs/39185317048)
passed the installed-binary loop on Linux amd64 and macOS arm64 against
checksum-pinned llama-server b10700 and both pinned GGUF artifacts.

All ten downloaded public assets passed the checksum manifest. The Windows
amd64 executable reports `fitr 0.11.5`, was built with go1.27.2 from the
tagged revision with `vcs.modified=false`, and is **16,754,176 bytes**, below
the shared **16,793,512-byte** ceiling. Public Windows SHA-256:
`8e8a75630b8531ea32940092b39f2c8b82f388d93d6a9e4d97ff3dff4c47f79f`.
Manifest SHA-256:
`7c0953b24ffe63747f70aac5bd26ffed795e013209637b0f52694f80cbbe8fa6`.

This receipt does not accept a live oversized-prompt refusal on a legacy Go
template and a Jinja template, a recorded Pi process, a native local-model
pi-workspace trial, or an overnight pack's wall time, disk, and resolved
count. The Omarchy session below is partial.

#### Omarchy session, 2026-10-18

On Omarchy 4.0.5-1 with Quickshell 0.3.2 (`2b4501a`), the published Linux
amd64 binary was installed over the marked plugin directory and the shell was
restarted. SHA-256
`09a67954aba9328645b1c084037d678edb6d7775a94f69e19613908d0585a589`. The binary
reports `fitr 0.11.5`, go1.27.2, `vcs.modified=false`, revision
`44604a3d541542c4c5c4e1e054921c28e2b62f21`. `omarchy plugin validate` exited 0.
`qmllint` exited 0 with the shell's `qs.Ui` and `qs.Commons` import path, and
warned about host-injected members and nested unqualified ids. The embedded
QML has no hex colour literal.

The machine's result store has no role. Summon showed `empty` on the bar and
the same unmeasured rows in the panel. Toggle, hide, and Escape opened or
closed that panel. Toggle is the left-click handler, invoked through shell
IPC. A pointer event was not injected. Two temporary roles and no role
setting showed `unresolved` and the sentence that the desktop does not choose
among roles. One named role with an attached sealed run stayed unresolved.
Its urgent rows were bold, kept the word `unresolved`, and used the theme
`red`: `#50f872` on Hackerman and `#d20f39` on Catppuccin Latte. The theme
was restored to Hackerman. A missing command and a status exit of 1 both
showed `unavailable`, with "did not start" and "did not produce a document."
Neither was a quality zero.

`fitr desktop benchmark --confirm` on the empty store, and the same command
with a non-loopback `OLLAMA_BASE_URL`, each exited 4 with `started` false.
No panel state had a proven local run, so the second click did not start
one. This machine has no qualified selection, and none was written for the
panel. Disable, enable, Omarchy's remove of the hand-made folder, and
`fitr desktop remove --yes` behaved as [the Omarchy bar](omarchy.md)
describes. `fitr desktop` did not edit `shell.json`. The plugin was enabled
again from this binary, and the bar read `empty`.

This session does not accept a rendered qualified selection or an allowlisted
benchmark click. It does not accept native Phoenix model-loading. The full
note is in [the Omarchy bar](omarchy.md).

### 0.11.3 release receipt

Release [0.11.3](https://github.com/blisspixel/fitr/releases/tag/v0.11.3)
is bound to commit `a4dddff66cf47ba1d6eeda8d5278b0dbc234c76b`.
[Main CI 38025232706](https://github.com/blisspixel/fitr/actions/runs/38025232706)
passed with **80.43% aggregate coverage**, race, lint with golangci-lint
v2.14.0, govulncheck on Go 1.27.2, fuzz smoke targets, minimum-Go
compatibility, six binary builds, deterministic rebuild, the built-binary
Omarchy plugin install script, and all three SDK and installer platform jobs.
Local Windows aggregate coverage passed at **80.34%**.

[Native acceptance 38025473509](https://github.com/blisspixel/fitr/actions/runs/38025473509)
passed on Linux amd64 and macOS arm64. The
[release workflow 38025508668](https://github.com/blisspixel/fitr/actions/runs/38025508668)
repeated the release gates and all three installer jobs before uploading ten
verified assets to the owner-created draft. Its first attempt stopped at the
native-acceptance precondition because the tag was pushed before that run
finished; the rerun passed. The release was published on October 10 UTC.

All ten downloaded public assets passed the checksum manifest. The Windows
amd64 executable reports `fitr 0.11.3`, was built with go1.27.2 from the
tagged revision with `vcs.modified=false`, and is **16,171,520 bytes**, below
the shared **16,210,344-byte** ceiling. Public Windows SHA-256:
`4b4e60507896527f89a69fef84cb7782597012a84466036bd3eb03f4f13114d6`.
Manifest SHA-256:
`a118cc89574f49a2b32a76ec64108a0a0e20ef6a0b91d2445dbb8dd4be927469`.

This receipt does not include the independent byte comparison against the
workflow artifact or a fresh official SDK receipt for the public binary that
0.11.2 recorded. CI's built-binary script installs the embedded Omarchy
plugin into a temporary directory, reads an empty status and removes the
plugin; it does not start Quickshell. On 2026-10-12 the installed 0.11.3
binary was installed into a temporary directory on Omarchy 4.0.4.
`omarchy plugin validate` exited 0, and `qmllint` exited 0 with warnings
about dynamic members. The running bar was not changed: no enable, no shell
restart, and no panel summon, click, or removal. Acceptance on a running
Omarchy session remains open as listed in [the Omarchy bar](omarchy.md). The oversized-prompt
refusal on legacy Go and Jinja templates, a recorded Pi process, and a
recorded native local-model pi-workspace trial also remain open.

### 0.11.2 release receipt

Release [0.11.2](https://github.com/blisspixel/fitr/releases/tag/v0.11.2)
is bound to commit `dbae4e261006d0e406faf8fa25bd86fb00f93e8b`.
[Main CI 37580869299](https://github.com/blisspixel/fitr/actions/runs/37580869299)
passed with **81.17% aggregate coverage**, race, lint, thirteen fuzz smoke
targets, minimum-Go compatibility, six binary builds, deterministic rebuild,
and all three SDK and installer platform jobs. Local Windows aggregate
coverage passed at **80.69%**. These checks cover the tagged source, including
the guided fitting and evidence/privacy corrections.

[Native acceptance 37580870132](https://github.com/blisspixel/fitr/actions/runs/37580870132)
passed the installed-binary loop on Linux amd64 and macOS arm64 against
checksum-pinned llama-server b10700 and both pinned GGUF artifacts. The
[release workflow 37581388359](https://github.com/blisspixel/fitr/actions/runs/37581388359)
repeated the release gates and all three installer jobs before uploading ten
verified assets to the owner-created draft. The owner published the release
on October 7 UTC.

All ten independently downloaded public assets matched the workflow artifact
byte for byte, and every entry of the nine-file checksum manifest matched.
The downloaded Windows amd64 executable reports `fitr 0.11.2`, embeds the
tagged revision with `vcs.modified=false`, and is **16,065,536 bytes**, below the shared **16,104,360-byte** ceiling. Public Windows SHA-256:
`2ece6821b611aaa576c27abe2d1ca583c1dad65c54fe9591a9aac7c31bd1db8f`.
Manifest SHA-256:
`ee4725db6dfcbdffd8f731d8305b6cdd928d0d50d7aa225288fdfd2089b541b9`.

The public Windows binary passed the raw MCP smoke and all eight official SDK
**2.2.0** cases with the portable package's arguments, environment and working
directory. Independent verification matched the receipt to that binary and
all source inputs, including the plugin, dependency lock and frozen schemas.
Receipt SHA-256:
`c41e2ea76880bfe937c977a1caed618f557c6633bc5dfa61f163011dcf5e0037`.
The main and tag binaries have different module versions; each receipt remains
bound to its own binary. SDK acceptance establishes the implemented protocol
and package contract, not named-host compatibility or model qualification.

Guided fitting seals settings and task identity before collection, and the
session phase never establishes measured context or device identity. Endpoint
recommendation and adoption remain unresolved until canonical observation
projection is implemented; [issue 26](https://github.com/blisspixel/fitr/issues/26)
tracks that boundary. The oversized-prompt refusal on legacy Go and Jinja
templates, a recorded Pi process, and a recorded native local-model
pi-workspace trial remain open. Neither this native workflow nor SDK acceptance
discharges those separate checks.

### 0.11.1 release receipt

Release [0.11.1](https://github.com/blisspixel/fitr/releases/tag/v0.11.1)
is bound to commit `d80a02228f567df378ee9cd41ea9e3d244b04592`.
[Main CI 37479057731](https://github.com/blisspixel/fitr/actions/runs/37479057731)
passed with **81.41% aggregate coverage**.
[Native acceptance 37479761179](https://github.com/blisspixel/fitr/actions/runs/37479761179)
passed, and [release workflow 37480416960](https://github.com/blisspixel/fitr/actions/runs/37480416960)
passed before publication on October 6. These receipts cover that revision;
they do not cover later guided-fitting edits.

The live oversized-prompt refusal on legacy Go and Jinja templates, a
recorded Pi process, and a recorded native local-model pi-workspace trial
remain open. The native acceptance workflow's llama-server loop does not
establish those separate checks.

### 0.10.14 release receipt

Release [0.10.14](https://github.com/blisspixel/fitr/releases/tag/v0.10.14)
is bound to commit `b92b4c8159632f964f1c5b81fe5f33b164ae4054` and was
published on September 13. It passed
[main CI 34764697325](https://github.com/blisspixel/fitr/actions/runs/34764697325)
with **82.44% aggregate coverage**, race, lint, twelve fuzz smoke targets,
minimum-Go compatibility, six binary builds and all three SDK and installer
platform jobs. The
[release workflow 34765001821](https://github.com/blisspixel/fitr/actions/runs/34765001821)
repeated its source, CI/native, race, coverage, vulnerability, lint, build and
installer gates before uploading assets to the owner-created draft.

All ten independently downloaded public assets matched the nine-entry manifest
and the tagged release workflow artifact byte for byte. The Windows amd64
executable reports `fitr 0.10.14`, embeds the tagged revision with
`vcs.modified=false`, and is **15,423,488 bytes**, below the shared
15,455,000-byte CI/release ceiling. Public Windows SHA-256:
`1332c46c52b5911d71da0f172ec9440e9f5e0364686bdc559887fb5555690c46`.
Manifest SHA-256:
`65c554e84f5462f1a1fb7fd4eb3f7be183b32f6920c7fa350f74f5bc30849b14`.

The downloaded Windows release binary passed the raw MCP smoke and all eight
official SDK **2.2.0** cases, using the portable package's arguments,
environment and working directory. Independent verification matched the SDK
receipt to the subsequently downloaded public binary and every source input
identity, including the plugin, lock and frozen schemas. Receipt SHA-256:
`8c6588eaca755fc0672aa8e0cd3d746d0390e301cc0ba5ac447f8c517fd59682`.
The three main CI receipts separately match their own binaries and inputs.
Main and tag builds embed different Go module versions for the same revision;
their hashes and binary-bound receipts are not interchangeable. These checks
establish the implemented MCP profile and Agent Plugins package contract,
not named-host compatibility or model qualification.

[Native acceptance 34764697814](https://github.com/blisspixel/fitr/actions/runs/34764697814)
passed the installed-binary command sequence on Linux x64 and macOS arm64
against checksum-pinned llama-server b10700 and two GGUF artifacts. Each
platform retained two model result records and both server property
observations. Its candidate manifest matches main CI exactly. Board and Compare
correctly refuse the artifact-unbound observations; the records retain the
observed local hash and runtime-reported 8192-token context while compute
provenance is absent.
The diagnostic correction preserves those refusal gates and names missing
compute/configuration evidence separately from missing context.

The public Windows binary also repeated both live source checks documented
below against Qwen commit `23749fefcc72300e3a2ad315e1317431b06b590a`.
With first-party lineage, `apache-2.0`, `qwen3`, context 8192 and a 4 GiB
component ceiling, the default 32 KiB prefix left architecture unresolved and
fit not checked (exit 4). An explicit 8 MiB allowance cleared all four gates
(exit 0), projecting 639,446,688 declared weight bytes plus 939,524,096 f16
cache bytes. Both HTTP 206 responses matched the pinned complete file size.
The complete-prefix observation ran from `2026-09-13T15:27:05.3448226Z` to
`2026-09-13T15:27:06.9272706Z`; its prefix SHA-256 matches the recorded live
acceptance below. Source receipt digest:
`be774c324c1328bf803d6d132c054d4ab08891830d1b09c617ac90bf9a4c499d`.
This check performed no inference. Runtime support, resident allocation,
dependency closure, license permission and role quality remain unmeasured.
`--out` still saves metadata only; persisted screening is
[the next bounded task](https://github.com/blisspixel/fitr/issues/25).

### Source screening acceptance, 2026-09-13 working tree

The working tree's source CLI was checked against the official
[Qwen3-0.6B GGUF artifact](https://huggingface.co/Qwen/Qwen3-0.6B-GGUF/blob/23749fefcc72300e3a2ad315e1317431b06b590a/Qwen3-0.6B-Q8_0.gguf)
at commit `23749fefcc72300e3a2ad315e1317431b06b590a`. This is source metadata and
bounded artifact-prefix acceptance. No runtime was started and no inference was
performed; this is not a model quality result or release-binary receipt.

Both checks required first-party lineage, accepted `apache-2.0` and `qwen3`, and
used an 8192-token context with a 4 GiB component ceiling. The provider declared
639,446,688 weight bytes and SHA-256
`9465e63a22add5354d9bb4b99e90117043c7124007664907259bd16d043bb031`.
The publisher and base author were both `Qwen`.

| Explicit prefix allowance | Observed result | Exit |
|---|---|---:|
| Default 32,768 bytes | Publisher and license clear; metadata truncation leaves architecture unresolved and fit not checked | 4 |
| `--header-bytes 8388608` | Complete metadata supports `qwen3`; 639,446,688 declared weight bytes plus 939,524,096 projected f16 cache bytes total 1,578,970,784, within the declared ceiling | 0 |

Both prefix reads returned HTTP 206 from `us.aws.cdn.hf.co` after one redirect,
with exactly the requested byte allowance. The 8 MiB prefix observation ran
from `2026-09-13T14:02:52.6947652Z` to `2026-09-13T14:02:53.7937104Z`; its
SHA-256 was `8a76f69709bee54c9243a2f65621b60ecc00a736a611d8d42c26c3c7cc334c75`.
Its source receipt digest was
`88e767a8827986ed6e1eb964cddad413cf5ba3c7ee9cc73e16e4ea7dda88bde2`.
The default prefix SHA-256 was
`7344216109f903dd383b0bdc9634fd472bde9480fd56561b34f8f152f1281c2b`.

The raw pinned metadata response, default prefix and metadata receipt are
retained as offline fixtures under `internal/source/testdata/qwen3-0.6b-*`.
Tests check upstream lineage spellings and ensure the recorded incomplete
prefix cannot clear a projection. The larger live check establishes that the
complete-header path can clear; it does not establish runtime support, legal
permission, dependency closure, safe resident memory or role quality. Fresh
screening observations appear in stdout; `--out` retains metadata only.

After final review, the frozen Windows amd64 candidate with SHA-256
`ed445b7fd2a0096ddd6d70ca6008d6f7a6330bb09f80eb7feb994703bce03c09`
repeated the 8 MiB case successfully. The response's complete file size also
matched the pinned 639,446,688-byte declaration. The source receipt digest was
`0f625492e9c9fb8c894097c2ed209fee7a022323d0b6dce3c54d506db4826feb`.
This identifies a tested working-tree executable, not a published release.

### 0.10.12 release receipt

Release 0.10.12 is bound to commit
`43544f6126c027575f026f34cfaa4ed5051fd00d`. It passed
[main CI 33985587792](https://github.com/blisspixel/fitr/actions/runs/33985587792)
with **81.80% aggregate coverage**, all three official SDK platform jobs, and
[native acceptance 33985587571](https://github.com/blisspixel/fitr/actions/runs/33985587571).
[Release workflow 33985850646](https://github.com/blisspixel/fitr/actions/runs/33985850646)
passed its source, CI/native, race, coverage, vulnerability, lint, six-build,
installer and asset gates before publishing
[v0.10.12](https://github.com/blisspixel/fitr/releases/tag/v0.10.12).

All ten independently downloaded public assets matched the nine-entry manifest.
The Windows amd64 executable reports `fitr 0.10.12`, embeds the tagged revision
with `vcs.modified=false`, and is **15,101,952 bytes**, 48,128 bytes larger than
0.10.11. All six targets pass the measured 15,150,000-byte ceiling. Public
Windows SHA-256:
`7a31f3535c2b4839f08d1be9da0bbadf5a87fe5646dbe112af13a1a80f156eac`.
Manifest SHA-256:
`3986fb0bd2ea2e161db37de5a689f9d037f1bd64ea43f31eb5b99fcbec943754`.
Tagged installation preserved persistent user PATH. The public update check
and deferred reinstall completed with the expected hash/version, a newer
replacement timestamp and no staged files remaining.

The public binary passed raw MCP and **eight official SDK cases**: empty,
manually attached, managed qualified and managed stale evidence under explicit
and default client modes. Each CI/public receipt matched its actual binary and
seven source input groups, including the new managed-fixture helper. The
independent verifier checked artifact ZIP digests, selected revision/state
relationships and twelve rejected receipt mutations. The public SDK receipt
SHA-256 is `55e4c49a43d37dc6685908cc869ed06f95391e65cbcddbc503ebe50016364445`.
These are synthetic lifecycle/client tests, with the SDK cleanup and transcript
limits documented in [agent interoperability](agent-interop.md).

A separate read-only acceptance used the retained real Windows auto selection
from the 0.10.11 run below. The public 0.10.12 binary returned the same qualified
incumbent, selected receipt and lifecycle through both SDK modes. Its status
timestamp fell inside each actual call interval, redaction held, and the
evidence tree stayed unchanged. No model requests were made for this check.
This establishes compatibility with existing measured evidence; it does not
repeat the auto experiment or turn its engineering profile into a coding,
reasoning or classification recommendation.
The retained-selection receipt SHA-256 is
`9300037166a52637412345087a0ad1dd5e9d1b6c2c41db46feff7ba63c9c0322`.

Local final coverage was **81.95%**; pinned lint and `go vet` passed, and reachable
dependency checks found no vulnerabilities. Nineteen SDK assertion tests passed.
README assets were regenerated through the real renderers and visually checked.
No user model files were deleted. Paid model API spending remains $0. The
[compatibility matrix](agent-interop.md#named-host-compatibility) retains the
Hermes client blocker and separates Pi prototype mechanics from model quality.

### 0.10.11 release receipt

Release 0.10.11 is bound to commit
`e595f1c8fb84b258a1e532c5700a1c2683da394d`. It passed
[main CI 33982479224](https://github.com/blisspixel/fitr/actions/runs/33982479224)
with **81.67% aggregate coverage**, including the three official MCP SDK
platform cases, and
[native acceptance 33982479223](https://github.com/blisspixel/fitr/actions/runs/33982479223).
The [release workflow 33982697166](https://github.com/blisspixel/fitr/actions/runs/33982697166)
repeated the release gates and published
[v0.10.11](https://github.com/blisspixel/fitr/releases/tag/v0.10.11).
The macOS test fixture now resolves its platform temporary-directory alias;
production runtime-path symlink rejection is unchanged.

All ten independently downloaded public assets matched the nine-entry manifest.
The Windows amd64 binary is **15,053,824 bytes**, reports `fitr 0.10.11`, and has
SHA-256 `c59fb2e73010021fa38ee33159bab95343d666470722ef4146c71b9bafc64540`.
Embedded source metadata matches the release commit and reports an unmodified
tree. All six targets pass the new measured 15,100,000-byte ceiling. Tagged
installation preserved persistent user PATH. Public update check and deferred
reinstall completed with the expected version/hash, an advanced timestamp and
no staged files remaining.

The public binary passed the raw MCP stdio smoke and all four official Python
SDK cases. Independent review matched the three CI receipts to their candidate
binaries and the public receipt to the separately built public binary; all
input groups matched. The public locality fixture passed all 27 cases without
skips. These are protocol and synthetic locality checks. Linux/macOS native
acceptance uses llama-server; it does not establish owned Windows auto support.
Current MCP tools review canonical manual attachments and do not yet expose
auto-managed selections. Named-harness quality remains a separate boundary.

The independently downloaded Windows binary also completed a real owned-Ollama
auto cycle with two explicitly installed text artifacts at an 8192-token
operating window. A separate engineering role required output-health checks
and a memory ceiling, then preferred lower resident memory. It completed
**two exploration and two fresh confirmation points**, consumed **340 of 600
requests** and **126364 of 250000 requested output-token caps**, and adopted
the qualified choice under predeclared `confirmed-only` policy. Inspection
bound four distinct run IDs and evidence digests, a fresh confirmation seed,
closed managed stores and identical signed canonical/history twins. Repeated
adoption preserved lifecycle bytes. The owned runtime home was removed and
the pre-existing Ollama process identity remained unchanged.

That profile verifies lifecycle behavior, not coding, reasoning or
classification competence. Separate pre-release acceptance exercised manual
adoption and a stricter structured-output fitting that correctly remained
unresolved without changing its floor or selecting a model. Programmatic
runtime ownership, allocation and per-request checks are not an OS network
sandbox or proof of exclusive physical-memory ownership.

Local final coverage was 81.84%, pinned lint passed and dependency vulnerability
checks found none. README screenshots were regenerated from the actual
renderers. No user model files were deleted. Paid model API spending remains $0.

### 0.10.10 release receipt

Release 0.10.10 is bound to commit
`92542c19ba61fa9205b203de9516f2769c09ad65`. It passed
[main CI 33964109842](https://github.com/blisspixel/fitr/actions/runs/33964109842)
with **84.13% aggregate coverage**, including official MCP SDK acceptance on
Linux x64, macOS arm64 and Windows x64, and
[native acceptance 33964109502](https://github.com/blisspixel/fitr/actions/runs/33964109502).
The [release workflow 33964416213](https://github.com/blisspixel/fitr/actions/runs/33964416213)
repeated the release gates and published
[v0.10.10](https://github.com/blisspixel/fitr/releases/tag/v0.10.10).

All ten independently downloaded public assets matched the nine-entry manifest.
The Windows amd64 binary is **13,572,096 bytes**, reports `fitr 0.10.10`, and has
SHA-256 `0df666a909e106f4d805c48d89966f75cd3e18c116d49420a96eafcf353f2dd0`.
It remains below the unchanged 13,600,000-byte six-target ceiling. The tagged
Windows installer preserved persistent user PATH. Public update check and
reinstall passed, including deferred replacement with the expected hash,
version, advanced timestamp and no staged files remaining.

The downloaded binary passed the raw MCP stdio smoke and all four official
MCP Python 2.0.0 client cases: explicit July protocol and ordinary client modes,
each against empty and synthetic canonical evidence. Independent review matched
the three CI receipts to their actual candidate binaries and the public receipt
to the separately built public binary. All receipt input groups matched. This
establishes official SDK interoperability, not named-harness compatibility or
model quality. SDK cleanup is bounded; that fixture does not independently
observe the child's exit status. The raw-wire smoke does observe successful exit.

A private public-binary fixture passed all 27 Ollama locality cases without
skips. Twenty-four command preflight cases rejected positive or malformed remote
metadata with zero inference requests. Two late streaming cases rejected output
and timing after exactly one request. Mixed inventory omitted local fit, size,
residency and context for both remote aliases while retaining an unrelated local
entry. Saved-evidence reuse is covered by repository regression tests. Five
negative fixture checks also passed. All HTTP listeners belonged to the fixture;
this is not an OS network sandbox or proof that absent markers establish locality.

Local final coverage was 82.77%, lint passed for production code and the SDK
fixture helper, and dependency vulnerability checks found none. No real model
inference or user model deletion was needed. Paid model API spending remains $0.

### 0.10.9 release receipt

Release 0.10.9 is bound to commit
`968f76a1444a379896670df224cfd3e3d3fb8a6b`. It passed
[main CI 33962071184](https://github.com/blisspixel/fitr/actions/runs/33962071184)
with **84.01% aggregate coverage** and
[native acceptance 33962071033](https://github.com/blisspixel/fitr/actions/runs/33962071033)
before tagging. The
[release workflow 33962265419](https://github.com/blisspixel/fitr/actions/runs/33962265419)
repeated all release gates and published
[v0.10.9](https://github.com/blisspixel/fitr/releases/tag/v0.10.9).

All ten independently downloaded public assets matched the nine-entry manifest.
The Windows amd64 binary is **13,557,248 bytes**, reports `fitr 0.10.9`, and has
SHA-256 `bb6f6a1aa94a2f73ab527dcfaa2f668c3315e0a9745cbfc23922e11135c79656`.
It adds 116,736 bytes over 0.10.8 and remains below the unchanged
13,600,000-byte six-target ceiling.

The tagged Windows installer preserved persistent user PATH. `update --check`
reported current; `update --reinstall` completed deferred replacement with the
expected hash/version, an advanced timestamp and no staged files remaining.
The public MCP stdio binary smoke passed without evidence writes.

An offline public-binary artifact fixture matched two explicitly mapped files
at an exact 45-byte budget. It rejected a wrong source digest and existing
output, retained provider hash and size mismatches, and reported zero reads
when the byte budget was insufficient. Historical display still validated
after only fixture-owned inputs were moved or removed. Original source and
mapping bytes remained unchanged. The fixture used injected metadata and tiny
synthetic files; it did not measure a model's fit or quality. Configured
backend/proxy canaries received zero requests; this is not an OS network
sandbox claim.

Native regressions cover replacement with preserved size/time, real Windows
short-path aliases, final-set change detection, cancellation and rehashed
inconsistent observations. Local final coverage was 82.63%, lint reported zero
issues and dependency vulnerability checks found none. Documentation clarifies
that Unix mode `0600` does not replace inherited Windows ACLs or encrypt saved
receipts. No user model files were modified or deleted. Paid model API spending
remains $0.

### 0.10.8 release receipt

Release 0.10.8 is bound to commit
`b2a137cb39701b289445a11b0bb5909a68eae3ec`. It passed
[main CI 33960172659](https://github.com/blisspixel/fitr/actions/runs/33960172659)
with **83.87% aggregate coverage** and
[native acceptance 33960172436](https://github.com/blisspixel/fitr/actions/runs/33960172436)
before tagging. The
[release workflow 33960420332](https://github.com/blisspixel/fitr/actions/runs/33960420332)
repeated all release gates before publishing
[v0.10.8](https://github.com/blisspixel/fitr/releases/tag/v0.10.8).

All ten independently downloaded public assets matched the nine-entry manifest.
The Windows amd64 binary is **13,440,512 bytes**, reports `fitr 0.10.8`, and has
SHA-256 `f7b2931d5b63e310a1e15d3a239482d34244eb5463630c0d978b63f536f6ea9a`.
Source attachments and concurrency fixes add 69,632 bytes over 0.10.7. The
13,600,000-byte six-target ceiling retains approximately 1.2% headroom.

The tagged Windows installer preserved persistent user PATH. `update --check`
reported current; `update --reinstall` completed deferred replacement with the
expected hash/version, an advanced timestamp and no staged files remaining.
The public MCP binary smoke passed with clean stdio framing and no evidence
writes.

The public discovery binary captured an isolated idea, attached a previously
resolved source receipt, produced a plan v2 with runtime unbound and no executable
alias recipe, and detached only the managed copy. Original idea and source
receipt hashes remained unchanged. Offline regressions additionally exercise
concurrent capture, exactly 1,000 existing ideas, a single source-store snapshot,
custom-inbox isolation, strict receipt selection and Windows lock-reader cleanup.
No model weights were downloaded or executed. Paid model API spending remains $0.

### 0.10.7 release receipt

Release 0.10.7 is bound to commit
`a977533f4791b8e92297168bc7e7477dd4ec6cf8`. The exact commit passed
[main CI 33958533161](https://github.com/blisspixel/fitr/actions/runs/33958533161)
with **83.70% aggregate coverage** and
[native acceptance 33958533181](https://github.com/blisspixel/fitr/actions/runs/33958533181)
before tagging. The
[release workflow 33958822198](https://github.com/blisspixel/fitr/actions/runs/33958822198)
repeated all release gates and published
[v0.10.7](https://github.com/blisspixel/fitr/releases/tag/v0.10.7).

Independent download verification matched all ten public assets against the
nine-entry checksum manifest. The Windows amd64 binary is **13,370,880 bytes**,
reports `fitr 0.10.7`, and has SHA-256
`1909521a88b174ec3d446dfebf60c526dd864e9045d1fc6020f40a887abeb691`.
It remains below the unchanged 13,420,000-byte six-target ceiling.
The tagged PowerShell installer left persistent user PATH unchanged. Public
`update --check` reported current; `update --reinstall` completed its deferred
replacement with an advanced target timestamp, correct hash/version and no
staged files left behind.

The downloaded Windows binary passed the real MCP stdio smoke. Its source
resolver also completed two anonymous metadata requests at an explicitly pinned
public HF commit, saved a resolved private receipt, and reopened it offline.
No weights were downloaded and no fit or quality result was inferred. Review
regressions cover raw parent traversal, symlink paths, impossible rehashed HTTP
observations, malformed metadata and report write failures. Paid model API
spending remains $0.

### 0.10.6 release receipt

Release 0.10.6 is bound to commit
`8622ba8d796484c87718e8968021cd9727b2c1d8`. The exact commit passed
[main CI 33957092930](https://github.com/blisspixel/fitr/actions/runs/33957092930)
with **83.44% aggregate coverage** and
[native acceptance 33957093133](https://github.com/blisspixel/fitr/actions/runs/33957093133)
before tagging. The
[release workflow 33957316679](https://github.com/blisspixel/fitr/actions/runs/33957316679)
repeated the test, coverage, race, vulnerability, fuzz, lint, reproducibility,
static binary, size and installer gates before publishing
[v0.10.6](https://github.com/blisspixel/fitr/releases/tag/v0.10.6).

An earlier candidate failed MCP tests on macOS and Windows because saved
attachment paths used platform aliases while the server pinned a physical
root. The fix resolves each attachment parent to that same root, preserves
the saved evidence, and still rejects escaping aliases and symlinked leaves.
The successful final CI covers this production fix and its regressions.

All ten public assets were downloaded independently and matched the nine-entry
checksum manifest. The public Windows amd64 binary is **13,257,216 bytes**,
reports `fitr 0.10.6`, and has SHA-256
`445de2129ca5ef89d0c5ddb656c079932a5caa9e95dc567da2e55e813643d872`.
The tagged PowerShell installer installed that asset into an isolated directory
with `FITR_NO_PATH=1` and left persistent user PATH unchanged. `update --check`
reported current. `update --reinstall` staged the verified asset and its hidden
helper completed replacement: the target write time advanced, no staged files
remained, and version plus checksum still matched the public release.

Native Linux/macOS acceptance and the downloaded public Windows binary passed
the real MCP stdio smoke: three typed request IDs, current protocol metadata,
discovery, exact tool catalog, empty-role output, clean framing and no evidence
writes. This is binary/profile acceptance, not live acceptance by a named agent
harness. A2A remains unimplemented. No paid model API calls were used.

### 0.10.5 release receipt

Release 0.10.5 is bound to commit
`2a4fc13beaa44399092aacb0d48fd6563340a9da`. The exact commit passed
[main CI](https://github.com/blisspixel/fitr/actions/runs/33953933128), including
83.10% aggregate coverage, and
[native Linux/macOS acceptance](https://github.com/blisspixel/fitr/actions/runs/33953933030)
before the
[release workflow](https://github.com/blisspixel/fitr/actions/runs/33954218252)
published [v0.10.5](https://github.com/blisspixel/fitr/releases/tag/v0.10.5).

All ten public assets were downloaded independently and the nine-entry
manifest matched every asset. The Windows amd64 binary is 12,983,808 bytes
and has SHA-256
`8ce6bc508468cc58dde75da4b400607a47c425085443ecb3b5ba253f13d73626`.
The tagged PowerShell installer verified and installed it to an isolated
directory with persistent user PATH unchanged. Public `update --check`
identified the current release; `update --reinstall` staged the verified asset
and the hidden helper completed replacement after exit. The replacement
reported `fitr 0.10.5`, matched the public hash and left no staged files.

The role and cleanup commands add about 1.25% to the Windows binary relative
to 0.10.4. CI and release retain a size ceiling of 13,140,000 bytes, roughly
1.2% above the measured candidate. Read-only storage acceptance also exercised
a local tree exceeding 100,000 files; no personal paths or inventory receipts
are published here.

## Automated gates

| Gate | Coverage |
|---|---|
| Public command contract | Help succeeds, malformed input fails before discovery, positional counts and numeric bounds are exact, and diagnostics include a next action. Runs on Windows, macOS, and Linux CI. |
| Backend wire contract | Mock HTTP servers cover discovery, generation, chat and tool calls, timing receipts, artifact identity, effective context, authentication, redirects, bounded responses, and error redaction. |
| Evidence contract | Tests cover runtime-bound model identity, context verification, device fingerprints, immutable history, signed completion records, contamination, and comparison refusal. |
| Native candidate acceptance | A manual clean-run workflow installs the candidate artifact on ephemeral Linux and macOS runners, starts a pinned llama-server with two independently hashed GGUFs, exercises the everyday loop, checks evidence refusals, verifies cleanup, and uploads the complete transcript. |
| Release binary smoke | The built Linux binary must pass global and subcommand help, then reject a malformed command with exit 2 and a useful hint. |
| Installer smoke | Windows, macOS, and Linux runners install locally served candidate artifacts, bind the native asset to its exact checksum entry, and validate its version command. |
| Updater | Unit and command-contract tests cover the six platform assets, canonical stable tags, duplicate or missing assets and checksums, bounded downloads and version output, hash mismatch cleanup, staged version identity, pre-replacement digest guards, JSON disclosure, and unsupported targets. A Windows subprocess test proves deferred replacement after the updating process exits. Public replacement is verified and recorded after release publication. |
| Release quality | Formatting, vet, unit tests, race detection, cross-compilation, deterministic Linux rebuild comparison, static ELF verification, size limits, vulnerability scanning, fuzz smoke tests, and installer syntax checks must all pass. |

### 0.9.10 release receipt

Release 0.9.10 is bound to commit
`4c69505d4aad7a29bfbebb55cdd1d732e03248e8`. The exact commit passed
[aggregate CI run 33335116411](https://github.com/blisspixel/fitr/actions/runs/33335116411)
and
[native acceptance run 33335118599](https://github.com/blisspixel/fitr/actions/runs/33335118599)
before the tag was published. The
[release workflow run 33335321170](https://github.com/blisspixel/fitr/actions/runs/33335321170)
then published the public
[v0.9.10 release](https://github.com/blisspixel/fitr/releases/tag/v0.9.10).

All ten public assets were downloaded independently after publication. The
manifest contained exactly nine file entries, each downloaded asset matched
its SHA-256 entry, and the public Windows amd64 binary reported
`fitr 0.9.10`. The tagged PowerShell installer was then run against GitHub
with `FITR_VERSION=v0.9.10`, an isolated `FITR_BIN`, and `FITR_NO_PATH=1`.
It verified the public binary checksum, installed to the requested directory,
left the persistent user `PATH` byte-for-byte unchanged, made the isolated
directory first on the current process `PATH`, and installed a binary that
reported `fitr 0.9.10`.

### 0.9.11 release receipt and public updater finding

Release 0.9.11 is bound to commit
`e364299a5177d08992a90a9152ca2725728e03d5`. The exact commit passed
[aggregate CI run 33341787024](https://github.com/blisspixel/fitr/actions/runs/33341787024)
and
[native acceptance run 33341932166](https://github.com/blisspixel/fitr/actions/runs/33341932166)
before
[release workflow run 33342178090](https://github.com/blisspixel/fitr/actions/runs/33342178090)
published the public
[v0.9.11 release](https://github.com/blisspixel/fitr/releases/tag/v0.9.11).

The public PowerShell installer then installed the Windows amd64 asset into an
isolated directory, kept persistent `PATH` unchanged, and matched SHA-256
`de3e3477d4625d7ff3937126c8c744c5d33d009e1d34abeff753481360637684`.
`update --check` succeeded and `update --reinstall` downloaded, checked, and
staged that exact asset. The detached helper did not complete replacement:
Windows PowerShell did not auto-load the module providing `Get-FileHash` in
that hidden no-profile process. The candidate remained staged and the target
remained unchanged. This public-path finding is fixed in 0.9.12 with a
module-independent SHA-256 implementation and a subprocess replacement test.

### 0.9.12 release receipt

Release 0.9.12 is bound to commit
`ed7add5e0da44d99973f136c63cecc420fd640a5`. The exact commit passed
[aggregate CI run 33342996701](https://github.com/blisspixel/fitr/actions/runs/33342996701)
and
[native acceptance run 33343012240](https://github.com/blisspixel/fitr/actions/runs/33343012240)
before
[release workflow run 33343160364](https://github.com/blisspixel/fitr/actions/runs/33343160364)
published the public
[v0.9.12 release](https://github.com/blisspixel/fitr/releases/tag/v0.9.12).

The public PowerShell installer installed the Windows amd64 asset into a fresh
isolated directory with `FITR_NO_PATH=1`. The installed binary reported
`fitr 0.9.12` and matched the release manifest at SHA-256
`25dc60d226ee392b6531125441b0bb83dcf2261f1ae72dae260d3ef23ede41c0`.
`update --check` identified 0.9.12 as current. `update --reinstall` downloaded
and verified that same public asset, staged it beside the running executable,
and launched the hidden helper. After the updating process exited, the helper
removed the staged file and replaced the target. The replaced binary again
reported `fitr 0.9.12` and matched the same published SHA-256.

### 0.10.0 release receipt

Release 0.10.0 is bound to commit
`7bcf2a6991608e40111e0b4eae3604a9492f7f6f`. The exact commit passed
[aggregate CI run 33570791085](https://github.com/blisspixel/fitr/actions/runs/33570791085)
and
[native acceptance run 33570801126](https://github.com/blisspixel/fitr/actions/runs/33570801126)
before
[release workflow run 33571114233](https://github.com/blisspixel/fitr/actions/runs/33571114233)
published the public
[v0.10.0 release](https://github.com/blisspixel/fitr/releases/tag/v0.10.0).

The release workflow re-ran the full test, coverage, race, vulnerability,
fuzz, lint, file-length, reproducibility, static-binary, size, CLI, checksum,
and three-platform installer gates. It then downloaded all ten release assets,
verified the nine-entry manifest, and published only after every asset matched.

After publication, GitHub's latest stable release metadata reported 0.10.0 as
non-draft and non-prerelease with exactly ten assets. The public manifest was
downloaded independently. The public Windows amd64 binary was also downloaded
independently, matched SHA-256
`4031c03e0d899146c17314ed219bfc89fe50c8cb88e6fd6e360b77d20a6b4304`,
reported `fitr 0.10.0`, and identified 0.10.0 as current through
`update --check`.

### 0.10.1 release receipt

Release 0.10.1 is bound to commit
`6ee1fef77e7c5f7e780b2d72189b242ad1d23607`. The exact commit passed
[aggregate CI run 33574512752](https://github.com/blisspixel/fitr/actions/runs/33574512752)
and
[native acceptance run 33574737854](https://github.com/blisspixel/fitr/actions/runs/33574737854)
before
[release workflow run 33575013788](https://github.com/blisspixel/fitr/actions/runs/33575013788)
published the public
[v0.10.1 release](https://github.com/blisspixel/fitr/releases/tag/v0.10.1).

The release workflow re-ran the full test, coverage, race, vulnerability,
fuzz, lint, file-length, reproducibility, static-binary, size, CLI, checksum,
and three-platform installer gates. It verified every release asset before
publishing. GitHub then reported the stable release as non-draft and
non-prerelease with exactly ten public assets.

The public manifest and Windows amd64 binary were downloaded independently
after publication. The executable matched SHA-256
`8fb3c2eb408894f75d6f5cd1ad46f1b7e264c8c4522a1215dc3323a555c7b632`,
reported `fitr 0.10.1`, and identified 0.10.1 as current through
`update --check`.

### 0.10.2 release receipt

Release 0.10.2 is bound to commit
`beba22cb50ccb4db0ce578e5a3e248430b2e8b91`. The exact commit passed
[aggregate CI run 33583896986](https://github.com/blisspixel/fitr/actions/runs/33583896986)
and
[native acceptance run 33583901290](https://github.com/blisspixel/fitr/actions/runs/33583901290)
before
[release workflow run 33584236132](https://github.com/blisspixel/fitr/actions/runs/33584236132)
published the public
[v0.10.2 release](https://github.com/blisspixel/fitr/releases/tag/v0.10.2).

The release workflow re-ran the full test, coverage, race, vulnerability,
fuzz, lint, file-length, reproducibility, static-binary, size, CLI, checksum,
and three-platform installer gates. It downloaded and verified the published
asset set before exposing the release. GitHub then reported the stable release
as non-draft and non-prerelease with exactly ten public assets.

The public manifest and Windows amd64 binary were downloaded independently
after publication. The executable matched SHA-256
`3f3ec62e60fdd6e01e926523a50e57eb2cf1739fa4d7d5934fa7b8f78ff56cea`,
reported `fitr 0.10.2`, and identified 0.10.2 as current through
`update --check`. The checksum-verifying public installer then replaced the
existing Windows PATH installation; the installed executable matched the same
public checksum and version.

### 0.10.3 release receipt

Release 0.10.3 is bound to commit
`4724971d07a94b6a36622f08d6ed9760fb022c15`. The exact commit passed
[aggregate CI run 33943207005](https://github.com/blisspixel/fitr/actions/runs/33943207005)
and
[native acceptance run 33943209271](https://github.com/blisspixel/fitr/actions/runs/33943209271)
before
[release workflow run 33943415531](https://github.com/blisspixel/fitr/actions/runs/33943415531)
published the public
[v0.10.3 release](https://github.com/blisspixel/fitr/releases/tag/v0.10.3).

The release workflow re-ran the full test, coverage, race, vulnerability,
fuzz, lint, file-length, reproducibility, static-binary, size, CLI, checksum,
and three-platform installer gates. It downloaded and verified the published
asset set before exposing the release. GitHub then reported the stable release
as non-draft and non-prerelease with exactly ten public assets.

The public manifest and Windows amd64 binary were downloaded independently
after publication. The executable matched SHA-256
`b6644a8d9195e8233251d7045304200f64f30bbb127877e86cecee303b95095e`,
reported `fitr 0.10.3`, and identified 0.10.3 as current through
`update --check`. The checksum-verifying public installer then replaced the
existing Windows PATH installation; the installed executable matched the same
public checksum and version.

### 0.10.4 release receipt

Release 0.10.4 is bound to commit
`bee470363b3036dc4b9eb50218cdc80d042e884b`. The exact commit passed
[aggregate CI run 33951141026](https://github.com/blisspixel/fitr/actions/runs/33951141026)
with 82.46% merged coverage and
[native acceptance run 33951140512](https://github.com/blisspixel/fitr/actions/runs/33951140512)
on clean Linux and macOS runners. The
[release workflow run 33951311551](https://github.com/blisspixel/fitr/actions/runs/33951311551)
then published [v0.10.4](https://github.com/blisspixel/fitr/releases/tag/v0.10.4).
Local Windows merged coverage was 81.07%. Lint, reachable vulnerability checks,
race detection, fuzz smoke tests, six bounded-size builds, screenshot drift
and three-platform installer checks passed.

Publication exposed a draft-resume bug: the release-by-tag REST lookup
returned 404 for an existing draft. The empty draft was removed and only the
failed publication job was rerun against the already verified candidate.
The workflow now reads `isDraft` through `gh release view`, preserving its
guard against overwriting a published release.

All ten public assets were downloaded independently. The manifest contained
exactly nine unique expected entries, and every file matched its SHA-256.
The Windows amd64 binary reported `fitr 0.10.4` and matched SHA-256
`1b5c063e246886fa182a7d46c30f8d7d376f62ccbed9949dd5b9b74ddd4b3f0f`.
The tagged public PowerShell installer installed into an isolated directory
with `FITR_NO_PATH=1`, kept persistent user PATH unchanged, and verified the
same version and checksum. `update --check` reported current.
`update --reinstall` staged the public asset, and its hidden helper completed
replacement after exit: the staged file disappeared, the target write time
advanced, and the replaced executable retained the public version and checksum.

The scoped workload security review found model-controlled policy keys and
unknown tool names retained as raw text in otherwise hash-only receipts.
Regression tests now verify fixed verifier diagnostics, hashed unknown tool
identities and denied empty tool calls. Review also fixed contradictory
terminal outcomes, per-turn call limits and aggregate timing overflow.
This is a scoped review, not a claim of exhaustive repository security.

The portable AgentPlugins 1.0.0 manifest passed the official versioned schema,
and its skill passed local validation. MCP, A2A and harness documentation
records researched contracts; no live adapter conformance is claimed.
No paid model API calls were used for this release.

### Reproducible native candidate acceptance

`.github/workflows/native-acceptance.yml` is a manual release gate, not a
mock-backend test. It builds the candidate once, installs it through the
checksum-verifying installer on clean ephemeral Linux and macOS runners, and
then runs `scripts/native-acceptance.sh` against a pinned llama-server build
and two pinned GGUF artifacts. Runtime archives, model bytes, and the candidate
binary are checked against exact SHA-256 values before any measurement.

The script isolates `FITR_RESULTS`, starts a dedicated CPU-only loopback
server at a fixed 8192-token context, and records inventory, advise, run,
apply, doctor, diag, device, view, export, and `top --snapshot`. It also proves
that Board and Compare refuse the observed-only llama-server artifact identity
rather than turning a readable local file hash into a runtime binding. Every
job stops the exact server process and verifies that its listener closed.
The saved schema-6 records must identify the native backend, verify the exact
context, keep resident memory SKIP, record first output, prove uncached decode
and prefill from `timings.cache_n`, and prove the replayed prefix was reused.
Operational exit 1 from Doctor or Diag fails the job.

The uploaded evidence artifact contains the operating-system and architecture
record, binary and model hashes, `/props`, launch and request logs, every fitr
command transcript, isolated result JSON, and a pass summary. A green job is
therefore a reviewable receipt for that candidate and runner, not a permanent
claim about all llama.cpp builds or accelerators.

## Native operating-system matrix

A row may only claim a passing live loop if every command in the README's
everyday loop table was invoked and its output recorded. The 0.9.6 Windows row
below claimed a passing loop while `advise` returned SKIP for every Ollama
model, because the recorded path never called `advise`. A partial path is
recorded as partial.

| Operating system | Clean install | Bare inventory | Advise | Live loop with isolated results | Reopen and apply | Status |
|---|---:|---:|---:|---:|---:|---|
| Windows amd64 (host A) | Pending final clean VM | Pass | Pass | Pass with Ollama, all documented commands | Pass | Pass on a used host |
| Windows amd64 (host B, 0.9.6) | Pending final clean VM | Pass | Failed: SKIP for every model | Recorded pass, advise not exercised | Pass | Superseded |
| macOS arm64 | Pass, checksum-verified candidate | Pass | Pass with supplied 8 GB planning budget | Pass with llama-server; ranking refusal expected | Pass | Pass on clean ephemeral runner |
| Linux amd64 | Pass, checksum-verified candidate | Pass | Pass with supplied 8 GB planning budget | Pass with llama-server; ranking refusal expected | Pass | Pass on clean ephemeral runner |

Rows must also record environment depth, not only the operating system: shell
and probe tooling version, serving-runtime version, GPU vendor, and driver. A
matrix whose finest grain is "Windows" cannot see a defect that only appears
on Windows PowerShell 5.1, which is how one shipped in 0.9.6. `fitr device`
prints the interpreter its probes run through so a row can record it.

### Windows amd64, host A

Environment: Windows 11, **Windows PowerShell 5.1.26100.9168**, Go 1.26.4,
Ollama 0.24.0, NVIDIA GeForce RTX 4090, driver 32.0.16.1047, 24.0 GB reported
by nvidia-smi, `OLLAMA_MODELS` on a separate volume.

Run through `TestLiveLoopSmoke` with an isolated `FITR_RESULTS` directory. All
documented commands were invoked and each was required to produce its
artifact, not merely exit zero: inventory, advise, run, apply, board, doctor,
diag, device, view, export, `top --snapshot`, and compare across two measured
models. Advise produced a fit verdict and a context-fit table; export produced
self-contained HTML with no remote references; board and view reopened the run
just measured.

This host is the reason three defects are fixed in 0.9.7. It was not a clean
install, which is what made it useful: a used machine carries the virtual
display adapter, the older interpreter, and the mixed model store that a clean
VM does not.

#### 0.9.11 full-run validation

On 2026-08-30, a development 0.9.11 binary completed the full default battery
against `qwen3-coder:30b` Q4_K_M with Ollama 0.24.0 at a verified 8192-token
request context. Generated-code execution remained disabled, so coding and
long-horizon executable tasks correctly stayed SKIP rather than becoming
unverified PASS or FAIL evidence.

Three speed observations produced 119.64 tok/s decode with SD 1.74,
4801.81 tok/s prefill with SD 70.46, and 0.17 s request TTFT with SD 0.01. The
development binary did not retain a gated-request load receipt, so this value
does not establish loaded TTFT. The release candidate closes that gap. The
separate runtime-unloaded observation was 6.39 s and runtime-reported load was
6.30 s, each with `n=1`. The verified requested-32K load probe reported
20.49 GB resident and 20.49 GB runtime-classified accelerator allocation. The
0.00 GB non-accelerator value remained labeled as a derived remainder.

The behavior battery passed 60 of 66 generated checks. Tool-channel plumbing
and all 9 ordinary tool calls passed, while the independent tool-withdrawal
scenario caught repeated calls and failure to terminate after a tool vanished.
That produced a real tool-restraint FAIL despite high raw generation speed.
The result saved, reopened, and entered Inventory as measured. This run also
found and fixed an integration bug where `GPU 100%` and
`CUDA / NVIDIA GeForce RTX 4090` described equivalent full-accelerator
placement but caused fresh evidence to appear stale. A regression now preserves
the distinction between equivalent full-accelerator labels and a genuinely
partial `GPU 50%` placement.

The README run image is a deterministic reconstruction from selected values
above. It is not the original sealed native record and does not claim that
lineage.

After the residency contract was finalized, the release candidate completed a
second native quick run with three speed observations. The runtime status probe
reported the model resident immediately before every gated request, so 0.16 s
was correctly promoted to loaded TTFT. Decode was 136.55 tok/s with SD 1.34,
prefill was 5261.84 tok/s with SD 17.63, runtime-unloaded TTFT was 6.13 s, and
runtime load was 6.05 s. Cache state remained unknown and therefore did not
establish the loaded-uncached behavioral gate. This is the intended separation
between residency proof and cache proof.

### Windows amd64, host B (0.9.6, superseded)

The earlier row used Ollama 0.32.15 and `qwen3:0.6b-q4_K_M` at a requested
2048-token context, and recorded a passing live loop. The recorded path never
invoked `advise`, which was returning SKIP for every Ollama model at the time.
The run did resolve the served tag to a runtime-bound digest, verify 2048
effective tokens, complete speed, resident-memory and tool-plumbing checks,
save and reopen a schema 5 result, and produce a non-mutating apply recipe. It
left no model resident and did not read or modify existing user evidence.

### macOS arm64, clean candidate

Environment: macOS 26.5.2 arm64, Darwin 25.5.0, Bash 3.2.57, Apple M1
(Virtual) with 3 logical CPUs, and 7.0 GB system RAM. `fitr device` identified
the Apple processor as the GPU fallback rather than printing the `arm64`
architecture string, and kept the unavailable driver explicitly `unknown`.

The [native acceptance run 33331095501](https://github.com/blisspixel/fitr/actions/runs/33331095501)
tested commit `4bea4986f13fc1dd3e08f96a0ff23231268b7ebe` with fitr 0.9.9 and
llama-server b10700 (`bebc9350e`). The checksum-verifying installer installed
the candidate built by the workflow. Two independently hashed SmolLM2 GGUFs
then completed the recorded loop at an exact 8192-token server context.

Advise used an explicit 8 GB operator planning budget and labeled it as
`--vram-gb`; the live run did not turn that input into measured resident
memory. Both schema-6 result files passed structural validation, including
the native protocol, exact effective context, first-output receipt, uncached
decode and prefill receipts, and positive cache reuse on replay. Board and
Compare refused ranking because llama-server could not bind the readable file
hash to the served runtime artifact. That refusal is the expected identity
contract. The dedicated server process and listener were gone at completion.

### Linux amd64, clean candidate

Environment: Ubuntu 24.04.4 LTS amd64, Linux 6.17.0-1022-azure, Bash 5.2.21,
AMD EPYC 7763 with 4 logical CPUs, 15.6 GB system RAM, and no measured GPU or
driver. The same [native acceptance run 33331095501](https://github.com/blisspixel/fitr/actions/runs/33331095501)
installed and exercised the exact candidate, llama-server build, context, and
two model hashes used by the macOS row.

Inventory, advice, both measured runs, apply, Doctor, Diag, Device, View,
Export, and `top --snapshot` produced their recorded artifacts. The schema-6
and cache validation, expected Board and Compare refusals, and exact listener
cleanup all passed. The 8 GB advice budget was operator supplied; live resident
memory remained SKIP because the runtime supplied no matching allocation
receipt.

## Live backend matrix

A backend row and an operating-system row prove different things. An operating
system row must execute the complete everyday loop. A backend row needs one
positive measured run with the backend selected explicitly, an isolated
results directory, the backend's identity and context receipts, saved evidence
reopened by `view`, and server request logs. Honest SKIP fields remain SKIP and
do not fail the row. The exact launch command, runtime version, model digest,
device state, fitr command, result path, and cleanup must be recorded.

For llama-server, lifecycle cleanup is external because the backend cannot
unload a server-owned model. Acceptance must start a dedicated loopback server,
record `/props`, run with `--backend llama-server`, stop that exact process,
and confirm the listener closed. Do not start the run while unrelated GPU work
would contaminate timing or require killing another process. A server preloads
its model, so its probe wall time is not an unloaded-runtime measurement.

| Backend | Discovery and inventory | Positive measured run | Identity gate | Context gate | Status |
|---|---:|---:|---:|---:|---|
| Ollama | Pass on two Windows hosts | Pass | Runtime digest pass | `/api/ps.context_length` pass | Pass on native hosts |
| llama-server | Pass on clean Linux amd64 and macOS arm64 | Pass on both native runners | Observed file hash remains unrankable; Board and Compare refuse | Exact `/props` receipt at 8192 | Pass for measurement; ranking unavailable by design |
| Generic OpenAI-compatible | Pass against Ollama's compatibility route, 14 of 14 models listed | Blocked, not pending: see below | Both refusal modes pass live | Unknown remains unrankable by design | Partial by design |

Against Ollama's compatibility route the generic backend listed every served
model and produced correct inventory rows. Size and architecture are absent
from `/v1/models`, so `advise` returns SKIP rather than a fit verdict. That is
the documented contract, not a defect: the protocol does not carry the facts
the verdict needs.

Both identity refusals were exercised live on host A, and they are distinct:

- with no pin, evaluation stops at the identity step with *"openai-compat
  model identity requires FITR_OPENAI_MODEL_SHA256"*;
- with a pin set against an endpoint that reports no digest, it stops with
  *"endpoint did not report a model digest to match against
  FITR_OPENAI_MODEL_SHA256"*.

Neither refusal generated a token or wrote a result file. The isolated results
directory was empty afterwards.

A positive OpenAI-compatible run is **blocked rather than pending**. The gate
requires the endpoint to report an artifact digest, and the OpenAI model
schema has no field for one, so Ollama's compatibility route cannot satisfy
it and neither can any endpoint that speaks only the standard schema. Closing
this row needs an endpoint that publishes artifact identity as an extension.
Until then the honest status is that a generic OpenAI-compatible endpoint is
usable for inventory and unrankable for evidence, which is what the backend
contract already says.

## Completion rule

0. Every command in the README's everyday loop table appears in the recorded
   path for each row, with its observed output.
1. Finish the clean-install rows on all supported operating systems.
2. Complete a positive native run for llama-server. Completed on clean Linux
   amd64 and macOS arm64 in run 33331095501. A generic
   OpenAI-compatible endpoint cannot supply the documented receipts through
   the standard schema, so that row closes as "usable for inventory,
   unrankable for evidence" unless a conforming endpoint appears; it does not
   block 1.0, because refusing to rank what cannot be identified is the
   contract working.
3. Resolve every blocker without weakening an identity, context, contamination,
   or comparison gate.
4. Run the full release workflow on the intended release tag.
5. Verify that all six binaries appear exactly once in `SHA256SUMS`, then run
   the POSIX installer against candidate artifacts on Linux and macOS and the
   PowerShell installer against the Windows candidate before promoting 1.0.

The release workflow requires successful aggregate CI and native acceptance
for the exact tagged commit. It also uses the same checksum-manifest target as
aggregate CI and native acceptance, so candidate and release asset sets cannot
silently diverge.

Backend receipt requirements and failure semantics are defined in
[backends](backends.md). The product-level exit criteria remain in the
[roadmap](../ROADMAP.md).
