# Backends

`fitr` auto-detects what is running, in this order:

| Backend | Default endpoint | Override |
|---|---|---|
| Ollama | `http://127.0.0.1:11434` | `OLLAMA_BASE_URL` |
| llama.cpp `llama-server` | `http://127.0.0.1:8080` | `LLAMA_SERVER_URL` |
| any OpenAI-compatible server (LM Studio, vLLM, SGLang) | `http://127.0.0.1:1234` | `FITR_OPENAI_URL` |

Force one with `--backend ollama|llama-server|openai` or `FITR_BACKEND`.

For an OpenAI-compatible endpoint that requires bearer authentication, set
`FITR_OPENAI_API_KEY`. `OPENAI_API_KEY` is used only when `FITR_OPENAI_URL`
names the official HTTPS OpenAI endpoint, so a cloud credential is never
silently forwarded to a local compatible server. Credentials are sent only in
the `Authorization` header and are redacted if a server echoes them in an error
response. Authenticated remote endpoints must use HTTPS; plain HTTP is allowed
only on loopback. Credential-bearing redirects must preserve the exact origin
and transport safety. Auto-discovered endpoints are always probed without
credentials. Keep tokens out of endpoint URLs and command arguments.

OpenRouter can be reached explicitly with `FITR_OPENAI_URL` set to
`https://openrouter.ai/api` and the dedicated fitr key variable. This is useful
for opt-in protocol diagnostics and future external validation, but it does not
create local model evidence. Routed services normally do not expose the exact
served weight digest required by a decision-bearing `fitr run`, so artifact
identity fails closed. See [optional external validation](external-validation.md).

Auto-detect identifies the *runtime* by response shape, not by port:
`/api/tags` is Ollama, `/props` with a build or model path is llama-server,
`/v1/models` is OpenAI-compatible. llama-server also speaks `/v1/models`,
so the `/props` hit wins on the same URL. Extra ports (vLLM 8000, Jan 1337,
SGLang 30000, koboldcpp 5001, ...) are probed only as fallbacks; a forgotten
vLLM does not steal the measurement from a running Ollama. Add more with
`$FITR_DISCOVER_URLS` (comma-separated, up to 128 unique base URLs). If more
than one runtime answers, fitr uses the first and prints the others. A sweep
uses at most 16 concurrent probes and has a three-second overall deadline, so
an unavailable endpoint or a long custom list cannot stall the first command.

## Hugging Face GGUF links

Paste an unpinned Hugging Face repository URL as the model argument. fitr
rewrites it to the `hf.co/{user}/{repo}[:quant]` alias Ollama pulls natively,
then fetches it if it is not already installed:

```bash
fitr run https://huggingface.co/bartowski/Qwen2.5-Coder-7B-Instruct-GGUF
fitr run hf.co/bartowski/Qwen2.5-Coder-7B-Instruct-GGUF:Q4_K_M
```

Repository URLs ending in `/tree/main` are accepted as unpinned aliases.
File URLs (`/blob/...` and `/resolve/...`), other revisions, subdirectories,
and URL query or fragment selectors are rejected before backend access.
Rewriting those links could silently lose an exact file, shard, or commit.
Keep an exact link in `fitr discover add <source> --role <role>`, or load that
artifact yourself and pass its served name. Discovery stores the link as an
unmeasured idea; it does not yet resolve or download the artifact. Repository
aliases are mutable and do not establish a pinned source revision.

That is an Ollama feature. llama-server and OpenAI-compatible servers already
have a model loaded; pointing them at an HF URL is a mismatch, not a download.
For those, pass the served name (or start llama-server yourself with `-hf`).

The serving runtime and its version are part of the device fingerprint: a
backend change is a different measurement, and `fitr board` will not rank
across it.

## What each backend can measure, honestly

**Ollama** is the native path: server-side timings, resident memory via
`/api/ps`, capabilities via `/api/show`, and config read from the server's
own log when that log is found. Without a log, those settings are unobserved
rather than taken from this process's environment, and a new run cannot enter
ranking until the daemon is actually read.

A measurement always begins on a runner fitr unloaded first. That rule exists
because scored inference is single-flight and a co-resident model contaminates
timing, and it turns out to carry a second guarantee. A long-lived Ollama
runner that has hosted a second model can keep emitting corrupted output after
that model is gone, with nothing in `/api/ps` saying so, and the corruption
persists until the runner restarts
([ollama#18208](https://github.com/ollama/ollama/issues/18208), open, observed
2026-09-03). Inheriting such a runner would record that corruption as a
model-quality failure, which is the worst mistake this product can make.
Unloading every resident model before the battery, and verifying none remain,
is what prevents it.

`/api/ps` byte figures are the runner's own allocation accounting, not an
independent residency reading, and fitr reports them as exactly that. They can
understate badly in cases the runtime does not account for, such as a draft
model ([ollama#17951](https://github.com/ollama/ollama/issues/17951), fixed).
Per-process accelerator memory is unavailable on Windows WDDM, so there is no
second source to corroborate them there. `fitr experiment modelset` classifies
one saved process-list body as `not_one_observation`. The server copies
membership under a lock it then releases, and reads each runner's bytes
afterward, so the body is not a simultaneous co-residency receipt.

**llama-server** is not just reach - it is measurement surface Ollama does
not expose: per-request **cached-token counts** (the evidence needed to
separate loaded/uncached prompt processing from a prefix-cache hit), and a
**capability probe** via `/props`, so tool and vision support is read from
the endpoint, never guessed from the model's name. A boolean flag in
`chat_template_caps` is that probe. llama.cpp b12359 also puts
`reasoning_effort_levels`, a list of strings, in the same object. A value
that is not a boolean is not a capability flag, and it does not make
`/props` unreadable. Current llama-server
builds report the prefix actually reused as `timings.cache_n`. The top-level
`tokens_cached` field describes slot state after processing and is not a
reuse receipt; treating it as one can label a fresh prompt as a cache hit.
When `timings.cache_n` is absent, fitr records cache state as unknown instead
of inferring it. Resident-memory needs SKIP on llama-server - it does not
report resident bytes, and a made-up number would be worse than a gap.

The GPU compute API (CUDA / Metal / Vulkan / ROCm) is read from `/props`
when the build exposes it, and is part of the device fingerprint: a Vulkan
run and a CUDA run of the same binary are not comparable. For prompt-render
experiments (`fitr experiment prompt-render`), paired grammar-decoding
experiments (`fitr experiment decoding`), and paired reasoning-toggle
experiments (`fitr experiment reasoning`), the adapter calls `/apply-template`,
`/tokenize`, and token-ID `/completion` (with optional `json_schema`) against
[llama.cpp b12774](https://github.com/ggml-org/llama.cpp/blob/171527522610996f5f0acf12334e185156ca8f44/tools/server/README.md)
so plain-completion and template-rendered prompts share one exact token
interface. Both the Ollama and `llama-server` HTTP clients refuse redirects
(`http.ErrUseLastResponse`), and `/slots` slot inspections read bounded
response frames.

### llama-server router memory

When you run llama-server in router mode with `--models-memory-margin`, set
`LLAMA_SERVER_URL` to the router's base URL and use the exact model ID from
`GET /models`:

```sh
fitr advise SmolLM2-135M-Instruct-Q4_K_M --runtime-memory --display json
fitr advise SmolLM2-135M-Instruct-Q4_K_M --runtime-memory --ctx 8192
```

fitr issues one read of the listing and uses `memory.effective` only for a
loaded model. It never starts a load or sends a reload request. Plain output
shows the router's model, context, and compute bytes per reported device or
host pool. JSON uses `fitr.llama-runtime-memory.v1` and preserves an explicit
zero. An unavailable report exits 4 and explains which observation is missing.
For example, a direct single-model server may omit the report. The router's
`min` and `max` are estimates and cannot fill a missing effective report.
The router's field names are case-sensitive. Unknown spellings leave the
corresponding observation missing.

The reported context is the allocation across slots. On Windows, llama.cpp
b12774 reported 8,192 tokens in its effective allocation while `/props`
reported 4,096 tokens per slot with two slots. `--ctx` checks the former.
The snapshot describes the router's allocator accounting. Residency, peaks,
artifact identity, and a fit verdict each require separate evidence. The
source is [llama.cpp b12774's router contract](https://github.com/ggml-org/llama.cpp/blob/171527522610996f5f0acf12334e185156ca8f44/tools/server/README.md#memory-based-unloading).

### Fit projections

**`fitr advise`** sizes a model from GGUF architecture: a local `.gguf`,
Ollama `/api/show` `model_info`, or llama-server's `model_path` when that
file is readable. OpenAI-compatible servers do not expose GGUF metadata, so
advise SKIPs the KV cache (and says so) unless you pass a `.gguf` path.
Unmeasured GPU memory is SKIP, never a card-from-name number. A GGUF that
declares `{arch}.num_loops` or `{arch}.recurrent_kv_cache_mode` is looped.
Those names were checked against llama.cpp pull 30306 head
`ab0ffa188bbc3be15ce8e5d3f1278ba5224f4358`, open and unmerged on 2026-11-16.
The pinned acceptance binary, llama.cpp b12359 (commit `b1b770d`), does not
serve or report a loop count. vLLM pull 60149 merge
`75fc05a53a366068f534a61ab3ee6b50485419f2` is in tag v0.33.0 and not in
v0.32.0. fitr does not read that override. A serving loop count enters a
sealed manifest only when the runtime reported it or the run was started
with it. The file's `num_loops` value is not that observation, and a missing
key is not replaced with 1, 2, or 4.

**Generic OpenAI-compatible** covers roughly ten of the twelve relevant
local runtimes with one adapter. Its honesty notes: timings are
**client-derived** (token counts from usage, rates from wall clock) and the
scorecard labels them so they cannot be mistaken for Ollama or llama-server
counters; tool support is claimed optimistically and then **verified by the
plumbing diagnostic** before any tools verdict is issued; vision is never
claimed unverifiably; resident-memory needs SKIP.

A rankable run also needs a verified artifact identity. Ollama supplies a
runtime content digest. A local GGUF path reported by an already-running
llama-server is not a receipt for the bytes already loaded: fitr records the
observed file hash for inspection but excludes the result from artifact-ranked
claims unless the runtime supplies a binding receipt.

An observed context also does not establish runtime configuration or compute
provenance. Their comparison gates retain separate reasons. For example,
llama-server [b10700 properties](https://github.com/ggml-org/llama.cpp/blob/bebc9350ecc42a31ad119da1513998386671cf5b/tools/server/server-context.cpp#L4124-L4196)
can report an 8192-token window while leaving the compute
backend unobserved; fitr must not describe that window as missing. Artifact
integrity and contamination are checked before grouping otherwise claimable
results by their comparison key.

The generic OpenAI API does not standardize artifact identity. For a measured
run, set `FITR_OPENAI_MODEL_SHA256` to the independently obtained expected
SHA-256. The selected `/v1/models` entry must assert the same digest, using
either 64 hexadecimal characters or canonical `sha256:` form. A server
assertion alone is not trusted. Missing, malformed, or conflicting identities
stop evaluation. Discovery and non-measurement commands still work.

The generic API also does not standardize the context allocation the runtime
actually chose. A strictly identified run can remain in History, but Board and
Compare exclude it until the endpoint supplies a verified effective-context
receipt. Ollama exposes `/api/ps.context_length`; llama-server exposes
`/props.default_generation_settings.n_ctx`.

Across all three, tool-call arguments are normalized to one shape, and
malformed ones survive as malformed so the tool loop counts them instead of
laundering them into empty objects. Reasoning content round-trips across
agentic turns on every backend - a harness that silently drops it records
its own loss as the model's failure.

Terminal chat receipts must identify an assistant response. OpenAI-shaped chat
receipts must contain exactly one choice. Negative prompt or completion token
counts are protocol errors, not measurements. An OpenAI-compatible generation
stream must end with `[DONE]` after a finish reason and the requested usage
receipt. Conflicting receipts, multiple choices, or data after `[DONE]` are
rejected before they can enter task outcomes or derived rates. Duplicate JSON
object names are rejected across native frames, OpenAI streams, inventories,
and metadata rather than interpreted with last-value-wins semantics.

Inventory, model metadata, resident-state, and unload calls have a 15-second
control-plane deadline. Generation and model pulls keep their longer runtime
budget and remain interruptible with Ctrl-C.
