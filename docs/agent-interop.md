# Agent ecosystem compatibility

Core protocol and package research checked September 13, 2026. Named-host
assessments retain their individual dates below. The MCP profile was introduced in v0.10.6.
Package discovery, wire-protocol behavior and independently
verified model-plus-harness work are separate acceptance boundaries.

## Use fitr from a shell

Run fitr on the machine whose hardware and inference you want to measure.
These same commands work in your terminal or an agent's authorized shell:

```bash
fitr --display json
fitr advise qwen3:8b --ctx 8192
fitr run qwen3:8b --quick --ctx 8192
fitr view qwen3:8b --display json
```

Use the installed model name shown by inventory and keep the context the same
when screening and measuring. Inventory and advice are the starting point.
The run starts inference and writes a local result. The view reads it back.
Use `fitr help <command>` for flags and review a shareable HTML report from
`fitr export qwen3:8b` before sending it elsewhere. Detailed local JSON is for
the local workflow, including `view --full` and stored records.

For a single-model llama-server, use the model name returned by
`fitr advise <name> --backend llama-server --display json`. On main the
`model` field follows the served artifact even if the input was an alias.
Compare it with the intended model before scheduling a run. A successful
command can return `tier: skip` when capacity remains unknown. Keep stderr
separate from the JSON stream and [check the binding requirements](usage.md#validated-work-experiment)
before requesting a workload.

The [fitr evidence skill](../plugins/fitr/skills/fitr-evidence/SKILL.md)
can be loaded on its own in a host that accepts an Agent Skills directory.
It teaches the shortlist, measurement, and confirmation workflow using CLI
commands. Shell-capable hosts can use it without configuring MCP. A host that
needs separately exposed read-only role summaries can load the MCP package
below. MCP cannot start a run, and fitr's stdio server runs where its client
launches the process. See the [Gemini CLI shell tool](https://geminicli.com/docs/tools/shell/)
and [MCP stdio transport](https://ts.sdk.modelcontextprotocol.io/v2/serving/stdio).

A hosted sandbox's shell measures that sandbox. To measure your machine, use
an authorized execution environment on it or run the commands yourself. In
the handoff workflow, the cloud agent researches exact artifacts and published
evaluations, prepares local commands, and interprets the report you choose
to share. See [hosted execution environments](https://code.claude.com/docs/en/claude-code-on-the-web)
and [hosted and custom environments](https://docs.github.com/en/copilot/how-tos/copilot-on-github/customize-copilot/customize-cloud-agent/customize-the-agent-environment).

### Use the skill in Claude Code

Open a shell on the target machine with `fitr` on its PATH. From this
checkout, run `claude --plugin-dir ./plugins/fitr` and invoke
`/fitr:fitr-evidence`. For a standalone install, copy the entire
`plugins/fitr/skills/fitr-evidence` directory into `~/.claude/skills/` and
invoke `/fitr-evidence`. Give it a concrete decision, such as “Find two
coding models for this machine at 32K context. Keep 16 GiB free and show
what you would test before downloading anything.”

This is the portable skill with the host's existing shell permissions. It
adds no background processes or permissions. The native manifest loads the
skill from the same directory as the portable package. The native manifest
can be checked with `claude plugin validate ./plugins/fitr`. Loaded-skill
execution and the hosted handoff still need named-host receipts. See
[Claude Code plugin manifests](https://code.claude.com/docs/en/plugins/manifest-reference),
[Claude Code skills](https://code.claude.com/docs/en/skills) and the
[Agent Skills directory format](https://agentskills.io/specification).

### Decide where research runs

A user's existing browsing agent can find model cards and protocol-specific
scores. fitr provides the machine-side evidence: resource readings, a
configuration-bound run and a way to inspect and share the result. When the
assistant is hosted, share only a reviewed report and avoid raw records,
private repository content and environment dumps.

For example, SWE-bench Verified separates general system submissions from
its mini-SWE-agent results. Even that scaffold's 1.x and 2.x results use
different action interfaces. Quote the suite, scaffold version and endpoint
with the score. Use the score to shortlist and then exercise the actual
local model and harness. See the [SWE-bench Verified methodology](https://www.swebench.com/verified).

A future built-in cloud option needs consent for a specific provider and data
payload. “Free” describes price or quota. For example, Ollama publishes its
own cloud content policy, and OpenRouter documents controls for the routes it
can use. Disclose the selected route's current terms, including retention and
training, before sending prompts or files. See the [Ollama FAQ](https://docs.ollama.com/faq#does-ollama-send-my-prompts-and-answers-back-to-ollamacom)
and [OpenRouter retention controls](https://openrouter.ai/docs/guides/features/zdr).

## Implemented profile

| Surface | Version | Current fitr implementation |
|---|---|---|
| MCP | 2026-07-28 | Read-only evidence server over stateless stdio; three bounded tools |
| Agent Plugins | 1.0.0 | Portable skill plus root MCP configuration |
| A2A | 1.0.0 specification, `1.0` wire version | Researched future evaluation adapter; no endpoint or adapter implemented |

The three MCP tools expose display titles. The `role` parameter takes a local
role name returned by `fitr_roles_list`, not a path or a role kind. This metadata
uses the existing [MCP 2026-07-28 tool contract](https://modelcontextprotocol.io/specification/2026-07-28/server/tools),
checked December 2, 2026. Tool names, validation and read-only authority stay
the same. SDK acceptance checks this metadata on the actual candidate binary;
it does not establish a named host's rendering.

The Omarchy bar widget is a local shell projection, not an MCP or A2A adapter.
See [the Omarchy bar](omarchy.md).

The current MCP revision is still `2026-07-28`, which can receive backwards
compatible corrections without changing its date. Agent Plugins `1.0.0` is
the published release; `1.1.0` is a working draft. The current acceptance pins
the upstream schemas to immutable revisions recorded in
[`scripts/testdata/interop-sources.json`](../scripts/testdata/interop-sources.json).
See [MCP versioning](https://modelcontextprotocol.io/docs/2026-07-28/learn/versioning)
and the [Agent Plugins repository status](https://github.com/agentplugins/agent-plugins-spec).

The [MCP July release](https://blog.modelcontextprotocol.io/posts/2026-07-28/)
replaces the initialization/session lifecycle with self-contained requests and
moves Tasks to an extension. fitr implements a specific stdio profile, not every
feature of that revision. Literal protocol fixtures and sealed local evidence
tests cover its behavior. **No named harness has passed complete live fitr
acceptance yet.** A pinned Hermes binary exchange below records a client trust
gate blocker after successful discovery.

## Load the portable package

[`plugins/fitr`](../plugins/fitr) contains `plugin.json`, the
`skills/fitr-evidence/SKILL.md` skill and this root `mcp.json` configuration:

```json
{
  "$schema": "https://agent-plugins.org/schemas/1.0.0/mcp.schema.json",
  "mcpServers": {
    "fitr-evidence": {
      "type": "stdio",
      "command": "fitr",
      "args": ["mcp", "serve"],
      "env": {
        "FITR_RESULTS": "${PLUGIN_DATA}/results"
      }
    }
  }
}
```

Use the host's documented local-package loading mechanism. An installed fitr
executable must be resolvable by the host. The package explicitly sets
`FITR_RESULTS` to `${PLUGIN_DATA}/results` in the host's persistent plugin data
directory. Agent Plugins section 9.1 permits a host to discard ambient
environment variables, so an ambient `FITR_RESULTS` is not the package's
configuration mechanism. The selected store may initially be empty. Prepare
evidence with the local CLI pointed at that same explicit path, or configure a
separate native MCP entry for an existing evidence directory. The package does
not install fitr or supply credentials, hooks,
an executable or an A2A endpoint. The host can launch the configured subprocess;
reading the skill alone does not launch it.

[Agent Plugins 1.0.0](https://agent-plugins.org/specification) standardizes
skills and MCP configuration at fixed package locations. Its
[MCP schema](https://agent-plugins.org/schemas/1.0.0/mcp.schema.json) separates
the executable token from arguments. Package validity does not prove that a
host speaks the requested MCP revision, and package containment does not
sandbox the subprocess.

## Read-only MCP tools

The executable entry point is:

```bash
fitr mcp serve
```

It reads newline-delimited JSON-RPC from stdin and writes protocol messages
only to stdout. `server/discover`, `tools/list`, `tools/call` and client
`notifications/cancelled` are implemented. Every request carries
`io.modelcontextprotocol/protocolVersion` set to `2026-07-28` and
`io.modelcontextprotocol/clientCapabilities` in `params._meta`. Optional client
identity grants no authority. There is no `initialize` handshake. This follows
the current [stdio binding](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/stdio).

| Tool | Arguments | Returned evidence |
|---|---|---|
| `fitr_roles_list` | `{}` | Role names, revision digests and attachment counts |
| `fitr_role_review` | `{"role":"coding"}` | Rechecked battery-screening state, evidence digests, candidate states, reason/gap counts, preference bounds and comparison readiness |
| `fitr_role_status` | `{"role":"coding"}` | Rechecked current selection, including auto-managed evidence: current revision, lifecycle digest, evaluation time, unselected/qualified/stale state and optional selected receipt, original revision, evidence digest and expiry |

Review and status invoke existing local role checks and always return
`adoption_authorized: false`. It does not expose confirmation, adoption,
rollback, downloads, model execution, arbitrary paths or endpoint selection.
Model names, source paths, run IDs, descriptions and raw diagnostics are
omitted. Role names and digests are shared, so role names must not contain
secrets. The host selects the evidence root; tool input cannot change it.

Review reports manually attached candidates. Status checks the selected
incumbent and its complete confirmation set without reading obsolete former
stores. A stale incumbent's digests remain visible with `state: "stale"`;
neither that identity nor a successful MCP call authorizes adoption or execution.

Results use `resultType: "complete"`. Unknown methods/tools are protocol
errors; invalid tool arguments or unavailable evidence return `isError: true`
with a fixed diagnostic. The fixed input/output schemas follow the
[tools contract](https://modelcontextprotocol.io/specification/2026-07-28/server/tools).
Annotations describe behavior but do not authorize an action.

Known nested client capability fields retain their specified object shapes;
extension identifiers require a namespace prefix. Unsupported optional
capabilities stay unused. Legacy `initialize` requests receive the supported
modern version in their diagnostic, without creating a legacy session.

The profile bounds input lines to 64 KiB, concurrency to four tool calls and
rate to 60 calls per minute. One evidence review runs at a time. Cancellation
suppresses the request's response; an already executing verification may finish
internally before observing cancellation. Evidence access has stricter size
limits than the CLI. See the [implementation profile](../internal/mcp/README.md)
for storage limits, shutdown behavior and the local filesystem race boundary.

Unsupported surfaces are HTTP/SSE, OAuth, subscriptions, resources, prompts,
sampling, elicitation, progress, logging, input-required continuations, JSON-RPC
batches, the Tasks extension and legacy protocol fallback. Supplying client
capabilities does not enable them. A legacy-only host can therefore fail to
connect even when it recognizes the plugin package.

## Official SDK acceptance

The SDK check builds both Go fixture helpers once in a separate temporary
directory. A [cold Windows build](https://github.com/blisspixel/fitr/actions/runs/50081478274/job/154404766342)
previously exhausted the 60-second fixture deadline during `go run`.
Compilation now has a separate 180-second limit per helper. The runner
checks each compiled helper's digest before use. Each fixture execution
still has 60 seconds and an isolated home and evidence store. The eight
SDK cases retain their 20-second limit and five-second shutdown check.

[`scripts/mcp_sdk_acceptance.py`](../scripts/mcp_sdk_acceptance.py) runs a built
fitr executable through the official Python SDK **`mcp==2.3.0`**. Its
[test-only lock](../scripts/mcp-sdk-requirements.txt) pins every dependency and
accepted wheel hash for CPython 3.15. These packages do not become Go runtime or
plugin dependencies. This lock targets Linux x64, macOS arm64 and Windows x64,
matching the CI matrix. Other platforms require their own acceptance, even
when a wheel is present in the lock. The December 2, 2026 refresh uses
published non-yanked wheel hashes for every resolved dependency, including
[cryptography 51.0.0](https://pypi.org/pypi/cryptography/51.0.0/json),
pydantic 2.14.4 and pydantic-core 2.50.5. A local Windows run with the published fitr 0.10.10 binary
passed both explicit `2026-07-28` and ordinary default client modes against
empty and synthetic current-schema evidence stores. The
[0.10.10 release receipt](release-acceptance.md#01010-release-receipt)
also records official SDK acceptance for the Linux x64, macOS arm64 and Windows
x64 CI binaries. Each receipt binds its own binary and inputs; these are not
named-host acceptance results.

The September 13 refresh upgrades only `mcp` and `mcp-types` to `2.2.0` using
official PyPI wheel hashes and retains the other dependency pins. The package
manifest, MCP configuration and actual request/response messages are validated
against frozen official schemas, without network schema retrieval. The SDK
child uses the portable package's arguments, explicit environment overlay and
default plugin-root working directory. The harness resolves its bare `fitr`
command to the exact candidate binary under test. Package and schema hashes
are bound into the acceptance receipt. This validates the shipped profile and
package; it does not establish every optional MCP feature or a named host.

On September 13, the frozen Windows x64 working-tree candidate for 0.10.13
passed all eight cases with CPython 3.14.7 and the hash-pinned SDK 2.2.0. Its
SHA-256 was `ed445b7fd2a0096ddd6d70ca6008d6f7a6330bb09f80eb7feb994703bce03c09`.
The separate raw-wire smoke observed exit 0. The candidate bytes, portable
plugin's complete five-entry working-directory tree, and every temporary
evidence tree remained unchanged. SDK cleanup took 0.012 to 0.026 seconds.
This records a local candidate, not a published release or named-host result.

The [0.10.14 release receipt](release-acceptance.md#01014-release-receipt)
records the subsequent eight-case SDK 2.2.0 suite on all three main CI platforms
and separately on the downloaded Windows release binary, with the actual
portable package and frozen schemas. Each receipt matches its own executable
and source inputs. Main and tag builds embed different Go module versions for
the same commit, so their binary hashes are not interchangeable. The public
Windows binary also passed the raw-wire smoke; named-host acceptance remains
separate.

The [0.10.12 release receipt](release-acceptance.md#01012-release-receipt)
records the expanded eight-case suite on all three CI platforms and the public
Windows binary, plus a read-only check of the retained real auto incumbent
through both client modes. The selected receipt and lifecycle remained
unchanged. This checks existing evidence compatibility without repeating model
inference or changing its original battery-screening scope.

The script uses the released SDK's `Client(stdio_client(...))` transport
contract. In explicit mode, `session.discover()` can return synthetic cached
discovery. The smoke instead calls `send_discover`, validates the real reply
and adopts it. The default client also performs its own initial discovery;
the transcript must contain both actual probes and no legacy `initialize`.
These details follow the pinned
[client implementation](https://github.com/modelcontextprotocol/python-sdk/blob/v2.3.0/src/mcp/client/client.py)
and [session implementation](https://github.com/modelcontextprotocol/python-sdk/blob/v2.3.0/src/mcp/client/session.py).

Each case validates the catalog, closed schemas, all three tools, exact response
IDs and complete results, an invalid role and an unknown tool. The synthetic
fixture passes through the canonical record store and real role CLI. Its
integrity-sealed evidence exercises qualification and preference bounds; it is
fabricated test data and establishes no model quality. MCP summaries must
match the local CLI, including optional exploration leads and clamped
preference intervals. Checks reject exposed paths, model/run identities,
descriptions and requirement identifiers, including escaped JSON text.

The suite now has eight cases: empty, manually attached, managed qualified and
managed stale evidence under both explicit and default client modes. The
[managed fixture helper](../scripts/mcp-selection-fixture.go) creates and closes
real stores, finishes fresh confirmation and adopts through public lifecycle
APIs using synthetic records. Its stale case changes the role revision after
adoption. Status must match CLI state, lifecycle, selected receipt, original
revision, evidence and expiry while keeping private aliases and store identity
out of the wire projection. Its helper hash is bound before and after the run.

After setup, each case snapshots the temporary home/config/results tree and
requires its file contents and directory entries to remain unchanged. This
does not observe transient writes or all filesystem metadata. The SDK receives a minimal child environment
with those locations redirected and no configured model backend. Python socket
connections are denied during the smoke; this is not an OS network sandbox
for subprocesses. No model requests are made. Temporary directory permissions
follow the host OS, including inherited Windows ACLs.

Every SDK phase has a 20-second deadline and its cleanup must finish within
five seconds. This establishes bounded SDK cleanup, not observed graceful
child exit: the official
[stdio transport](https://github.com/modelcontextprotocol/python-sdk/blob/v2.3.0/src/mcp/client/stdio.py)
can terminate an unresponsive child after its own two-second wait. The
separate [native raw-wire smoke](../scripts/mcp-acceptance.py) checks the child's
exit status. SDK acceptance does not test cancellation races or every protocol
feature; existing Go protocol fixtures cover those narrower server contracts.

Run from the repository using Go 1.27.5. CI SDK acceptance uses CPython
3.15.2 and requires the regular CPython 3.15 interpreter. The hash-pinned
lock permits only wheels and records mcp and mcp-types 2.3.0. A free-threaded
build has not been accepted by this matrix. The September 13
receipt above used CPython 3.14.7 and records that candidate, not this pin.
On Linux x64/macOS arm64:

```bash
python3.15 -m venv .agents/mcp-sdk-venv
.agents/mcp-sdk-venv/bin/python -I -m pip install --require-hashes -r scripts/mcp-sdk-requirements.txt
.agents/mcp-sdk-venv/bin/python -I -m pip check
go build -o .agents/fitr-sdk ./cmd/fitr
.agents/mcp-sdk-venv/bin/python -I -B -m unittest discover -s scripts -p test_mcp_sdk_acceptance.py
.agents/mcp-sdk-venv/bin/python -I scripts/mcp_sdk_acceptance.py .agents/fitr-sdk --out .agents/mcp-sdk-receipt.json
```

On Windows, use `python -m venv .agents/mcp-sdk-venv`, the interpreter
`.agents/mcp-sdk-venv/Scripts/python.exe`, and binary `.agents/fitr-sdk.exe`
with the same arguments. Keep `-I`; the test requires an isolated venv
interpreter.
Use a new receipt path on each run. Dependency installation needs PyPI; the
acceptance cases use local stdio only. Update the lock deliberately from
official [PyPI release metadata](https://pypi.org/pypi/mcp/2.3.0/json), retain
exact versions and matching wheel hashes, and rerun installation with
`--require-hashes`, `pip check` and all platform acceptance jobs.

The receipt records binary, script, fixture, helper, lock and plugin digests;
installed dependency versions; OS/Python identity; per-case evidence and
transcript digests; and measured SDK cleanup. Input file identities are checked
before and after all cases so a concurrent rebuild cannot silently relabel a
pass. Raw transcripts and temporary private fixture paths are not published.

## Named-host compatibility

These assessments were checked September 5, 2026. Hermes has a recorded real
connector exchange; the other rows remain source-based. Official SDK acceptance
does not establish named-host compatibility.

| Host and inspected release | Current boundary with fitr |
|---|---|
| Hermes Agent v2026.8.31 / 0.21.0 | **Discovery accepted; tool calls blocked by the pinned client.** Explicit stateless mode discovers the public fitr 0.10.11 binary and its two-tool catalog. The [connector trust reader](https://github.com/NousResearch/hermes-agent/blob/29112bef099274229cadff79cdff7bf7b99c4b77/tools/mcp_tool.py#L4627-L4716) checks camelCase `readOnlyHint`, while its locked SDK exposes `read_only_hint`. The unchanged untrusted gate rejects dispatch before any `tools/call`. |
| Pi v0.85.1 | **Extension required, unaccepted.** The [released agent](https://github.com/earendil-works/pi/blob/d981de1229ef899957bbe968bc8dcda02a21f477/packages/coding-agent/README.md) leaves MCP to extensions. Pin and test a specific adapter; the portable package does not establish built-in support. |
| Official DeepSeek Harness `dsh-v0.1.3-alpha.1` | **Legacy protocol mismatch, unaccepted.** This is a [developer-preview harness](https://github.com/deepseek-ai/deepseek-harness/releases/tag/dsh-v0.1.3-alpha.1), distinct from DeepSeek models. Its [lock](https://github.com/deepseek-ai/deepseek-harness/blob/d347e703908d0406b7a7ef80e3a0e594d86b2215/pnpm-lock.yaml) selects SDK 1.29.0 and its [connector](https://github.com/deepseek-ai/deepseek-harness/blob/d347e703908d0406b7a7ef80e3a0e594d86b2215/packages/mcp/mcp-client/src/connection.ts) uses the legacy client handshake. |
| OpenClaw v2026.9.1 | **Legacy protocol mismatch, unaccepted.** Its [release manifest](https://github.com/openclaw/openclaw/blob/v2026.9.1/package.json) pins SDK 1.30.0, whose [protocol declarations](https://github.com/modelcontextprotocol/typescript-sdk/blob/2d889f2b329e46680ec9bdd565de4616c497825a/src/types.ts) stop at `2025-11-25`. A catalog probe cannot make that client speak fitr's stateless revision. |
| NVIDIA NemoClaw v0.0.120 | **Managed transport mismatch, unaccepted.** Its [managed MCP contract](https://github.com/NVIDIA/NemoClaw/blob/2444537f5a77c7b2789de4d59430e228328b8279/docs/deployment/set-up-mcp-bridge.mdx) accepts authenticated Streamable HTTP and explicitly excludes host stdio bridges. fitr currently exposes stdio only. |

### Recorded Hermes boundary

The isolated Windows acceptance used Hermes commit
`29112bef099274229cadff79cdff7bf7b99c4b77`, Python 3.13.15, its unchanged source
and lock, 80 hash-verified locked wheels, and the public fitr 0.10.11 executable
with SHA-256 `c59fb2e73010021fa38ee33159bab95343d666470722ef4146c71b9bafc64540`.
Actual wire discovery and catalog inspection succeeded. The wire annotation was
`readOnlyHint: true`; the locked `mcp-types==2.0.0` object exposed
`read_only_hint=True`. The connector registered the tools but classified them
as write-capable, so its normal trust gate blocked dispatch. No trust override
or upstream patch was used. The definitive stateless receipt digest is
`8c7a11bca1cae779e2d748f8e099d94b8b1b0b69b3db03811724bec198dc4ae6`.

The legacy negative case recorded three actual `initialize` attempts with
`2025-11-25`, each rejected with `-32602` for missing stateless metadata. All
three children exited cleanly. The successful stateless child also exited
cleanly; evidence contents stayed unchanged. Dependent sealed-evidence, idle
and invalid-argument positive cases remain unaccepted because dispatch was
blocked. No model requests were made. This is a bounded client compatibility
finding, not complete Hermes acceptance or an OS network-confinement claim.

The proposed [Fit and Extended fit scopes](personal-fitting.md#fit-and-extended-fit)
separate connector acceptance from model-plus-harness task evaluation. fitr
now seals that second scope as an in-process session, `fitr.pi-session.v1`,
on `fitr experiment workload --workflow pi-workspace`. The schedule was
checked against Pi 0.85.1 at
`d981de1229ef899957bbe968bc8dcda02a21f477`: a split turn generates two
summaries, both count against one request budget, and the reopen turn is
mandatory. The verifier reads the workspace files and the summary digests. A
fake provider cannot establish the measurement. This process does not launch
Pi, and the MCP extension row above stays unaccepted. A recorded Pi process
and a recorded native local-model trial remain open. The earlier private
prototype of nine fake-response process cases is not this receipt and is not
replayed here.

The legacy SDK [initialization path](https://github.com/modelcontextprotocol/typescript-sdk/blob/v1.29.0/src/client/index.ts)
is incompatible with fitr's modern-only server. Hermes now has the negative
binary exchange above; other host paths still need their own acceptance. A
future legacy profile or transport adapter must be explicit and separately
tested.

## Ordered integration roadmap

1. **Resolve the Hermes trust-reader boundary, then finish acceptance.** Keep
   the failed pinned path as a regression. A separately pinned corrected client
   must accept read-only annotations without relaxing trust and pass an explicit
   three-tool allowlist. Exercise canonical and managed evidence, invalid
   arguments, idle keepalive, cancellation and bounded shutdown without an LLM.
2. **Keep the pinned session separate from Pi itself.** `fitr.pi-session.v1`
   already seals one budget, both split summaries, the checkpoint reopen, and
   the independent file verifier. Do not treat that adapter as Pi MCP
   acceptance or as a recorded Pi process. The open exit is a recorded trial
   through the pinned Pi process and a recorded native local-model trial.
3. **Explain the remaining host gaps.** Record OpenClaw and DeepSeek protocol
   failures honestly. Consider an explicit CLI integration while awaiting a
   compatible client, with a fixed redacted projection or explicit disclosure
   scope: ordinary CLI JSON is richer than MCP output. For NemoClaw, first
   consider an inert import of its versioned
   [host readiness report](https://github.com/NVIDIA/NemoClaw/blob/2444537f5a77c7b2789de4d59430e228328b8279/docs/reference/system-readiness.mdx).
   Preserve producer identity and inconclusive findings; imported readiness
   cannot establish local fit or justify starting a sandbox.
   A Pi MCP extension can separately expose the bounded read-only tools when
   that connector is needed; it requires its own binary acceptance.
4. **Record the native trial before any role floor.** The sealed session
   already counts both summary requests, rejects a repeated write, and refuses
   a Harbor reward. A tool connection, a model `DONE`, or this adapter cannot
   earn workflow quality for a role. Require a recorded native local-model
   trial, then fresh role confirmation, before selection.
5. **Add deployment or A2A only for a demonstrated need.** HTTP service
   exposure, credentials, shared-route changes and abort semantics introduce
   separate authority boundaries. Keep them outside the read-only profile.

Each accepted host row must record host/dependency identities, fitr
binary/plugin/configuration digests, requested protocol and transcript digest.
Require exact agreement with local CLI evidence, redacted output and unchanged
fixture contents. Do not count synthetic cached discovery as a wire exchange.
SDK and adapter dependencies stay outside fitr's standalone runtime.

Future configuration imports must remain inert. Pi's pinned
[model configuration](https://github.com/earendil-works/pi/blob/d981de1229ef899957bbe968bc8dcda02a21f477/packages/coding-agent/docs/models.md)
allows executable credential commands. Hermes's
[model configuration](https://github.com/NousResearch/hermes-agent/blob/29112bef099274229cadff79cdff7bf7b99c4b77/website/docs/user-guide/configuring-models.md)
includes auxiliary and fallback routes. Neither executing a resolver nor
recording only the main model establishes a read-only, reproducible import.

## Next bounded A2A adapter

A2A remains future work. Propose one deterministic loopback policy-repair
fixture over JSON-RPC, pinned to the
[A2A 1.0.0 specification](https://a2a-protocol.org/v1.0.0/specification/).
Seal the Agent Card digest, interface URL, `protocolBinding`, wire version
`protocolVersion: "1.0"`, task fixture and local verifier before submission.

Support `SendMessage`, bounded `GetTask` polling and `CancelTask` with observed
readback. Bind returned task/context IDs. Distinguish completed, failed,
canceled and rejected terminal states from input-required/auth-required
interruptions. Treat a message-only response as unsupported in this first
task-based profile. Do not automatically retry submission; cap polling and
record cancellation races explicitly.

Accept an artifact only after local verification, including a test where remote
completion returns an invalid artifact. Use harness-owned monotonic time for
end-to-end latency. Keep remote status, verified outcome, observed authority
and data boundary separate; opaque worker timing and model identity remain
unknown. Exclude streaming, webhooks, credential flows, arbitrary remote tools
and cross-version fallback. This proposal is not implemented or live-tested.

OpenClaw v2026.9.1 is not a suitable execution target for this bounded profile:
its [A2A implementation contract](https://github.com/openclaw/openclaw/blob/v2026.9.1/docs/channels/a2a.md)
refuses `CancelTask` because dispatched work cannot be stopped through that
plugin. A reply timeout can leave the task working. Do not relabel either
condition as observed cancellation.

## Source resolution and preflight options

The public HF metadata resolver ships in v0.10.7; llmfit remains a proposed
importer. Neither is a feature of the MCP server or authority to run a model.

**Hugging Face metadata:** the official
[`model_info`](https://huggingface.co/docs/huggingface_hub/package_reference/hf_api#huggingface_hub.HfApi.model_info)
API can resolve a requested revision and return file sizes, optional LFS
metadata, configuration and gating information. File-level
[`get_hf_file_metadata`](https://huggingface.co/docs/huggingface_hub/package_reference/file_download#huggingface_hub.get_hf_file_metadata)
exposes commit, ETag, size and download location. fitr's
[metadata resolver](source-resolution.md) records an immutable commit, explicit
filenames, declared byte counts and content hashes, query observation times and
unresolved dependencies. A Git object ID is not relabeled as a SHA-256 of model bytes.

It uses explicit repository/revision/file inputs and at most two fixed-host
anonymous metadata requests, following no redirects.

`--fit` and `--screen` can explicitly request an artifact prefix read and have
a different boundary from metadata resolution.
The bytes of a large artifact are not on the host that serves its metadata: the
provider answers the canonical URL with a redirect to a signed, expiring
location on a content network it chooses, so refusing every redirect refuses
the bytes. That read follows exactly one redirect, to an absolute HTTPS
location, takes a bounded byte range of the opening 32 KiB by default, sends no
credentials, and records the host that actually served the response. A
projection built from those bytes cites that host rather than implying the
canonical one served them, because it has a different provenance than a
projection built from a file on disk. Unavailable hashes, denied
metadata and ambiguous shard/encoder dependencies remain gaps. An explicit
`--header-bytes` can raise the prefix bound to 8 MiB; it never triggers an
automatic retry. `--screen` sequences publisher, license policy, architecture
and fit gates with caller-supplied requirements. These are explicit CLI
operations; the MCP profile has no source-resolution or network tool.
No model-card instructions, custom code or complete weight downloads are used.

**llmfit:** its [official CLI documentation](https://github.com/AlexsJones/llmfit/blob/main/docs/cli.md)
and [project overview](https://github.com/AlexsJones/llmfit) expose hardware/model
recommendations as JSON and describe the assumptions behind fit and speed
estimates. The smallest integration is an inert import of an explicitly
selected JSON report, retaining tool version, catalog identity when available,
hardware inputs, quantization/context assumptions and estimate provenance.
Separate estimates from reported measurements and do not inherit a quality
score as a fitr role pass. Avoid installer, download, benchmark and sharing
paths in that importer.

Neither source metadata nor an upstream fit estimate establishes runtime-bound
artifact identity, current free memory, peak allocation, simultaneous
residency or role quality. Use them to select the next measurement. Current
[role confirmation](role-confirmation.md) still requires its own verified
allocation, fresh capacity preflight and sealed quality evidence.

A host that can browse may use the portable evidence skill to
[shortlist candidates and record cited public evaluation claims](discovery.md#research-before-downloading).
The host performs that authorized lookup. The skill keeps external scores in
discovery, and the read-only MCP tools continue to report local role evidence.
