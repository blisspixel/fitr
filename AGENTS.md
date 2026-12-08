# fitr

A Go CLI that measures whether one exact local model configuration works on one
exact machine, and keeps the evidence behind every claim. One static binary, no
telemetry, no Python runtime dependency. Read `README.md`, `ROADMAP.md`, and
`docs/design.md` before changing anything consequential.

## Evidence law and layout

Missing evidence stays missing. Nothing unmeasured becomes a number, a ranking,
or a recommendation.

- Unavailable, cancelled, unknown-accounting, contaminated, and refused are
  distinct dispositions -- never a model-quality zero.
- A present value with the wrong shape is unmeasured, not coerced. Preserve
  absent fields, malformed values, and declared zero separately. A truncated
  GGUF header cannot prove an unread layout key is absent.
- Evidence compares only within one device fingerprint, runtime, artifact
  digest, effective context, and placement. Never add a global score or
  cross-configuration ranking.
- A runtime capability declaration is routing evidence, never a behavioral PASS.
- Exploration cannot certify its own winner; confirmation needs a fresh sealed
  plan and fresh evidence.
- fitr never mutates or restarts the user's serving runtime; `apply` prints a
  recipe, `cleanup` is read-only planning, and `fitr desktop remove --yes`
  deletes only a fitr-marked plugin directory.
- Exports and receipts omit raw model output, hostnames, local paths, and raw
  fingerprint keys. Receipts are mode `0600` on Unix. Mid-battery faults fail
  closed and name what was discarded.

Canonical seams (grep before adding a second copy):

- CLI dispatch, flags, exit codes (`0` ok, `1` error, `2` usage, `3` need FAIL,
  `4` unresolved/blocked, `130` interrupt): `cmd/fitr/main.go`. New
  value-taking flags also belong in `takesValue`; test space-separated forms.
- Serving runtimes: `internal/llm`, adapters in `internal/ollama`,
  `internal/llamaserver`, `internal/openaicompat`.
- Canonical run evidence, sealing, signing: `internal/record` (`omitempty` on
  new fields so historical signed payloads keep exact bytes).
- Source metadata & bounded reads: `internal/source`; fit math & GGUF parsing:
  `internal/advise` (overflow-checked, fuzzed via `FuzzReadMetadata`); device
  identity: `internal/device`; untrusted JSON: `internal/strictjson`.
- Derived facts & presentation: `internal/analysis` (rebuilt at load time),
  `internal/render` (CLI/HTML), `internal/top` (TUI). Renderers never recompute
  verdicts.
- Battery, graders, scoring: `internal/eval` (canonical `spec/`, embedded copy
  synced via `make spec-sync` and checked by `TestEmbeddedSpecMatchesCanonical`),
  `internal/score` (versioned policies; older cards replay unchanged).
- Measurements & interop: `internal/contextquality`, `internal/workload`,
  `internal/experiment`, `internal/reference`, `internal/mcp`, `plugins/fitr`,
  `internal/desktop`, `plugins/omarchy`.
- Files & locking: `internal/atomicfile`, `internal/boundedio`, `internal/lock`.
- Sources of truth: `README.md`, `ROADMAP.md`, `docs/design.md`, and one owning
  doc per subsystem under `docs/`. Source, tests, and lockfiles outrank prose.
- Agent scratch directory: `.agents/` (gitignored; `.tmp/` stays ignored too).

<!-- agent-baseline v1. Shared across repositories. Edit the canonical copy, not this block. -->
## Working agreements

### Start tidy, stop tidy
Work here may come from several agent tools, and sessions can end partway through a task.
- **Check first.** Before new work, run `git fetch --prune`, then check `git worktree list`, local and remote branches, and open PRs. Finish, merge or park leftover work instead of starting a parallel attempt. Squash merges hide merged work from ancestry, so check PR state, not only `git branch --merged`.
- **Checkpoint and hand off.** Commit and push at meaningful checkpoints. Before stopping, leave a short handoff note in the PR or commit message saying what is done and what is next.
- **Keep the tree clean.** Fixtures, scratch scripts, logs and generated output go only in the designated test or temp locations or this repository's gitignored agent scratch directory. Remove scratch artifacts before finishing.
- **Leave no orphans.** Merge promptly, delete merged branches, and close finished PRs and issues. Remove a worktree or branch only once its work is merged or pushed, never with `--force`. Run `git worktree prune` for entries whose directories are gone.
- **Goal state.** One `main` with CI passing. Never leave `main` red or work stranded on a side branch.
- **Ask when unclear.** If it is unclear whether leftover work should be finished, kept or removed, stop and ask instead of guessing.

### Evidence over assertion
- Done means the repository's own checks pass on the exact revision and the evidence matches the claim: a test, a smoke run, a measurement. Say which commands ran and what they showed.
- The author of a change never certifies its own work. Tests you wrote or changed are judged by CI or an independent reviewer, not by your summary.
- Never weaken, skip or delete a check, test or lint rule to get green. Fix the root cause, or stop and report.

### Stay current
- Use the latest stable release of dependencies, toolchains, actions and base images. Pins and lockfiles exist for reproducibility and are bumped by automation; they are never a reason to stay on an old version.
- Never downgrade or pin back to make CI pass. A hold needs a reason, a linked upstream issue and an expiry date, and is tracked as debt.
- Fix security advisories by updating.

### Privacy, spend and CI
- Privacy first: no telemetry, analytics or phone-home code. Network calls only for the product's stated purpose.
- No paid service calls, cloud resources or new spend without the owner's explicit approval. Add a dependency only with a stated need.
- Private repositories run CI only on the self-hosted runners, with no hosted fallback. Public repositories never use self-hosted runners.
- Never cancel CI runs, and never set `cancel-in-progress: true`.

### Writing and attribution
- No AI or tool attribution anywhere: no `Co-authored-by` trailer naming a tool, model or bot, no "Generated with" lines, and no tool names as credit in commits, PRs, issues, release notes, comments or docs.
- No em dashes, en dashes or emoji in anything written to the repository or forge.
- Instruction files name no individuals. Say "the owner" or "the maintainer".
<!-- end agent-baseline v1 -->

## Verify

Toolchain and linter versions are pinned in `go.mod` and
`.github/workflows/ci.yml`. Do not restate versions here. Portable checks:

```bash
go build ./...
go vet ./...
go test ./... -count=1
golangci-lint run ./...
sh scripts/check-coverage.sh 80        # Windows: pwsh -NoProfile -File scripts/check-coverage.ps1 80
go run ./cmd/fitr screenshots docs/assets && git diff --exit-code -- docs/assets
git ls-files '*.go' | xargs gofmt -l
git ls-files '*.go' | grep -v '_test\.go$' | xargs wc -l | grep -v ' total$' | awk '$1 > 1600'
```

`.github/workflows/ci.yml` additionally runs `-race`, fuzz smoke targets,
`scripts/check-binary-size.sh`, deterministic rebuild, installer smokes,
official MCP SDK acceptance, and `govulncheck`. CI has no GPU or runtime; live
backend checks use `FITR_LIVE=<model> go test ./cmd/fitr -run TestLive` and are
recorded in `docs/release-acceptance.md`. On Windows, Defender can briefly
block `internal/updater` or cause ~1s local HTTP dial timeouts in `cmd/fitr`;
re-run the package before assuming a regression.

## Repository gates

- **Regression tests:** Prove every regression test fails before applying the
  fix (or by reverting the fix one defect at a time), then restore and pass.
- **No weakened gates:** `.golangci.yml` has no production path exclusions;
  every `//nolint` names one linter and explains why. Deliberate gate updates
  (such as `scripts/check-binary-size.sh`) record measured deltas and reasons.
- **Constants you do not own:** Check borrowed GGUF, MCP, Ollama, llama.cpp,
  and vLLM names against the upstream source and cite the revision checked.
  Prefer recorded wire/artifact fixtures over hand-built maps.
- **Adding a measurement:** Follow `internal/contextquality`,
  `internal/workload`, and `internal/experiment`: (1) seal the plan before
  inference, (2) derive verdicts at load time, (3) separate transport/refusal
  faults from quality, (4) add fuzz targets for untrusted decoders and frozen
  fixtures for signed payloads, (5) document what the result does not establish.
- **Issues & prose:** Comment on an issue before closing it (what changed,
  commit/PR link, exact checks run and results; distinguish unit/CI, native,
  and release evidence). Leave open if acceptance is unmet. File out-of-scope
  findings in the tracker. Lowercase `fitr` in prose; use `--` for dashes;
  write imperative commit titles with a body explaining cause, change,
  boundary, and test proof.

## Deeper docs

- [README.md](README.md) -- shipped capabilities and boundaries
- [ROADMAP.md](ROADMAP.md) -- dependency order, exit criteria, and limits
- [docs/design.md](docs/design.md) -- evidence model and trust boundaries
- [docs/release-acceptance.md](docs/release-acceptance.md) -- native and release receipts
- [docs/agent-interop.md](docs/agent-interop.md), [docs/source-resolution.md](docs/source-resolution.md),
  [docs/context-quality.md](docs/context-quality.md), [docs/workload-evidence.md](docs/workload-evidence.md),
  [docs/omarchy.md](docs/omarchy.md) -- subsystem owners
