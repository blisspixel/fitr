# Recorded allocation rows

The excerpts retain only the build banner, context initialization, buffer
rows and cache summaries in their original order. They are parser fixtures.
Do not infer the cause or outcome of a run from these lines.

| Fixture | Recorded source | Checked llama.cpp revision |
|---|---|---|
| [b9468](b9468.txt) | [Linux, Meta backend](https://github.com/ggml-org/llama.cpp/issues/24015) | [354ebac8c](https://github.com/ggml-org/llama.cpp/commit/354ebac8cb92e93eb6f22bd507d4249b6846b90d) |
| [b10016](b10016.txt) | [Windows, CUDA and recurrent state](https://github.com/ggml-org/llama.cpp/issues/25721) | [32b741c33](https://github.com/ggml-org/llama.cpp/commit/32b741c336decea914e4c1c24a9c9815485901b2) |
| [b12774](b12774.txt) | [Windows, Vulkan dry run and load](../../../../docs/release-acceptance.md) from the 0.11.14 acceptance capture | [171527522](https://github.com/ggml-org/llama.cpp/commit/171527522610996f5f0acf12334e185156ca8f44) |

At b12774 the build banner comes from `common/common.cpp`. The model,
output, compute, KV and RS labels were checked in `src/llama-model.cpp`,
`src/llama-context.cpp`, `src/llama-kv-cache.cpp` and
`src/llama-memory-recurrent.cpp`. The separate inline examples in Go
tests exercise synthetic failure and malformed-input cases.
