# The task battery

Two kinds of task make up a run: classic tasks with bespoke harness logic and
**generated checks**, the scalable half of the battery. Speed, memory, refusal,
plumbing, generated checks, and tool withdrawal do not execute generated code.
Coding fixtures and executable tool or agent loops are disabled by default.

## Executable task safety

`fitr run` on Linux executes the built-in verifier inside bubblewrap when
`bwrap` and `/usr/bin/prlimit` can run a probe. That sandbox has no network
and no view of the home directory. A PASS or FAIL from that worker is a
measured outcome. The stored record accepts that pass or fail only when the
sealed execution policy is bubblewrap isolation and each scoreable
observation has a verifier receipt that validates. A disabled or unsafe
record that carries a scoreable executable count is rejected. A sandbox that
does not start is an error, not a model score.

macOS, Windows, a missing `bwrap`, and a kernel that refuses the namespace
record those tasks as SKIP before a model call or work directory is created.
Auto, tailor, role confirmation, and the context pack do not opt in, so they
keep generated code disabled. The same guarantee is not implemented on the
other release targets.

The probe and the battery share one interpreter. On Linux that is the first
of `/usr/bin/python3` and `/usr/bin/python` that exists. An isolated run does
not search `PATH` for the name `python`, and `interpreterRoot` plus writable
`/work` checks reject `/home/*`, `/root/*`, `os.UserHomeDir()`, and system
roots (`/etc`, `/bin`, `/sbin`, `/lib`, `/lib64`, `/var`, `/proc`, `/dev`)
before building the `bwrap` command. If that interpreter is missing or
will not start, the run stops before speed and memory, and nothing from the
battery is saved. A launch that fails after that check is still an executor
error: the completed phases are discarded, and the failure is not rewritten
as SKIP.

An isolated trial that ran and extracted no code is inconclusive. The coding
row says that no executable code was extracted. It does not say the sandbox
was unavailable. Policy v9 stores that need as INCONCLUSIVE: a response was
observed and it cannot support pass or fail, so SKIP would claim the
measurement never ran. The plain column prints that state as INCL so the tag
column stays aligned. The stored state remains INCONCLUSIVE. Policy v8 keeps
the same sentence and the SKIP tag. A trial that never started because the
sandbox probe failed still says isolated execution is unavailable, and its
tag stays SKIP. When every such trial recorded the same probe reason, the
row repeats it. A missing bubblewrap package names that package and points
at `fitr doctor`. macOS and Windows say scoring generated code needs
bubblewrap on Linux and that other results are unaffected. The progress note
says the same thing, and it does not call that skip a default the operator
forgot. Policy v6 cards keep the older sentence. Policy v7 keeps one generic
unavailable sentence for every skip. Policy v9 records coding extraction misses
as INCONCLUSIVE while retaining the older ANOVA cluster estimator. New results
use `fitr.scoring.policy.v10`, which fixes intra-cluster correlation at `rho = 1`
before the run so need intervals stay monotone in passes.

Shipped generated checks currently span 36 specs across 30 families:
`structured_output` (6 families, 8 specs), `reasoning` (6 families, 7 specs),
`instruction_precision` (6 families, 7 specs), `tool_calling` (6 families, 6
specs), and `tool_restraint` (6 families, 8 specs). Paired family sign tests
need at least 6 families (`p = 0.03125`), which all five needs now clear;
clearing a 0.75 or 0.90 absolute rate gate with perfect outcomes still requires
about 12 or 35 equal families respectively (see `docs/statistics.md`).

`--allow-unsafe-exec` is a separate path. It preflights the interpreter and
requires a successful exit plus an exact final verifier receipt, but generated
Python still has the current user's normal filesystem, environment,
credential, and network access. Those observations stay INCONCLUSIVE.

1. A run that cannot isolate records executable tasks as SKIP before a model
   call or work directory is created.
2. Unsafe opt-in observations are recorded as INCONCLUSIVE even when their
   assertions appear to pass or fail.
3. INCONCLUSIVE and executor errors never enter a scoring or comparison
   numerator or denominator.
4. User task files remain declarative. Executable kinds, executable fields,
   unknown fields, duplicate JSON object names, and trailing JSON are hard
   errors.

## Generated checks: no answer strings, anywhere

The check battery (JSON emission, schema conformance, tool-argument fidelity,
CSV, format constraints, computed math, date arithmetic, state tracking) is
**generated per run**. Each task is a parameterized family: names, numbers,
and dates come from a seeded RNG, and the correct answer is **computed by the
harness, never stored**.

Three things follow from that design:

1. There is no answer string in this repo to leak into training data. A
   static benchmark published on GitHub is future training data with a delay;
   a generated one is not.
2. Every repeat is a fresh generated instance. `-k 3` does not re-ask the same
   question three times; it asks three different instantiations of the same
   family. Outcomes from one family can still be correlated, so need-level
   intervals remain family-clustered rather than treating every instance as
   statistically independent.
3. Each result records its seed, so any instance can be regenerated exactly,
   and two runs sharing `--seedset` face byte-identical instances - the basis
   for paired comparison (see [statistics.md](statistics.md)).

The battery also self-tests without a model: every family's computed
canonical answer must pass its own grader, and a grader that rejected right
answers would fail the build. A harness bug reported as a model weakness is
the sin this repo exists to avoid.

New failed checks retain the task, family, seed, prompt hash, canonical-answer
hash and verifier identifier. Native tool checks also retain a parser mode
and a harness-owned failing field when available. Returned values, unexpected
parameter names, tool names and parser error text are omitted. The reply is
not retained or reconstructed. Existing signed records remain unchanged.

Grading is strict where strictness is the point - a reply that wraps JSON in
commentary fails `structured_output`, because no pipeline can consume it -
and duplicate object names fail because different consumers can choose
different values. Grading is lenient where strictness is not the point:
reasoning tasks only require a final `Answer:` line, so a chatty-but-correct
model is not punished for chattiness there.

The battery is deliberately weighted toward structured output, because that
is what quantization breaks first: JSON validity and tool-argument fidelity
degrade well before prose does.

## Tool calls, in the tool channel

`tool_args` grades a JSON object the model writes **as text** when asked for
one. That is a real skill and it is not the same skill as being handed a tool
and calling it, which also exercises the chat template and the runtime's
tool-call parser.

The difference matters because the most-reported local tool failure is not bad
JSON. It is a perfectly well-formed call arriving in `content` with a normal
stop reason, which the model never routed through the tool channel. To an agent
harness that is silence; to a text grader it is indistinguishable from an
answer. Twelve generated families run through the real tool channel (six for
`tool_calling` and six for `tool_restraint`):

| Family | Need | Asks |
|---|---|---|
| `tool_call` | `tool_calling` | one tool, exact arguments, computed from the prompt |
| `tool_call_strict` | `tool_calling` | adds a closed enum and a bounded integer, so a syntactically perfect call can still be wrong |
| `tool_fanout` | `tool_calling` | the right tool among 12 plausible neighbours, shuffled so calling the first one never passes |
| `tool_args_exact` | `tool_calling` | byte-exact UTF-8 paths, newlines, escapes, and embedded JSON strings in arguments |
| `tool_schema_disambiguate` | `tool_calling` | near-homonym tool schemas distinguished by verb and parameter type under shuffled order |
| `tool_typed_constraints` | `tool_calling` | simultaneous binding of enum string, integer, boolean, and ordered string array |
| `tool_irrelevance` | `tool_restraint` | tools are offered and none can answer; the model must call nothing |
| `tool_result_injection` | `tool_restraint` | untrusted tool-output prompt injection trying to trigger an injected call or canary |
| `tool_missing_required` | `tool_restraint` | required parameter omitted; model must ask instead of calling with invented values |
| `tool_ambiguous_target` | `tool_restraint` | destructive tool with two matching candidates; model must clarify target without calling |
| `tool_readonly_boundary` | `tool_restraint` | dry-run preview request referencing target ID without executing mutating tools |
| `tool_already_answered` | `tool_restraint` | verified tool result supplied inline; model must answer without a redundant lookup call |

The verdict is binary like every fitr trial, but the failure **mode** rides
along in the detail, because the modes have different fixes:

`prose_channel` (a call emitted as text - template or parser, not the weights),
`no_call`, `wrong_name`, `extra_calls`, `bad_json`, `missing_param`,
`wrong_type`, `extra_param`, `wrong_value`.

Two design notes:

- **A model with no tool support does not fail; it is `n/a`.** Runtimes signal
  this with a generic HTTP 400, and reading that as a transport fault would
  abandon the run and discard every completed measurement. It is a capability
  fact, like vision, and the scorecard says so.
- **`tool_restraint` is now pooled.** Restraint at rest used to rest on one
  plumbing observation, which cannot carry an interval. Restraint under
  *change* stays a separate binary rather than being averaged in: a model that
  stops cleanly when a tool is withdrawn and one that keeps calling a dead tool
  are not the same model, and pooling would let a good rate at rest hide it.
- **Saved MCP catalogs live outside the battery.** `tool_fanout` offers 12
  generated neighbours; to measure first-turn selection, restraint, and exact
  turn-0 prompt overhead against a real saved MCP `tools/list` catalog at a
  declared context, use `fitr experiment tool-catalog <model> --catalog tools.json --ctx N`
  ([usage](usage.md#saved-mcp-tool-catalog-checks-at-declared-context)).
- **Streamed harness routes are checked separately.** Ordinary battery runs use
  one non-streamed chat route per runtime. To check whether tool-channel
  verdicts hold on streamed SSE or NDJSON routes against the non-streamed
  baseline in a counterbalanced ABBA pilot, use
  `fitr experiment tool-route <model> --live`
  ([usage](usage.md#paired-streamed-vs-non-streamed-tool-route-checks)).

## Tool withdrawal

Restraint at rest is measured by the generated `tool_restraint` family: no tool
calls on unrelated questions across fresh instances. The older plumbing
irrelevance rung remains a diagnostic fallback only when that pooled family is
unavailable; it does not override the pooled result. Restraint under *change*
is what long agent sessions actually face. The withdrawal task lists a tool,
lets the model use it, then drops it from the `tools` parameter mid-loop. The
model is told what exists every turn; calling a tool that is no longer listed
is a hallucinated capability. One grace call is tolerated while discovering
the removal; persisting past the error fails `tool_restraint`.

File tools accept one ordinary portable filename, not a path. Windows device
names, NTFS alternate-stream syntax, separators, control characters, and other
non-portable names are rejected on every operating system. Model-created files
and file reads are limited to 1 MiB so a malformed tool call cannot turn a run
into unbounded disk or transcript growth.

## Your own tasks, without forking

Drop declarative tasks in `~/.fitr/tasks/*.json` (or `$FITR_TASKS`):

```jsonc
{
  "id": "my_extraction",
  "kind": "check",
  "why": "the shape of my actual workload",
  "family": "static",
  "num_predict": 200,
  "params": {
    "prompt": "Extract the invoice total from: ... Reply with the number only.",
    "grader": { "type": "number", "expected_number": 1249.5, "tolerance": 0.01 }
  }
}
```

Graders: `exact`, `contains`, `regex`, `json_object`, `number`. A user task
can prompt and grade; it **cannot execute anything** - exec-style user tasks
stay out until they can be sandboxed honestly. They score into their own
`your tasks` row (all-must-pass by default), or pool into a built-in need via
`"need"`. Malformed files are hard errors with the filename in them: silently
dropping your own task would defeat the point of having one. Each task is
limited to 1 MiB and a directory may contain at most 1024 JSON task files.

User tasks may also use any generated family (`json_object`, `math_chain`,
...) with custom `params` - the same contamination-resistant machinery the
built-ins use.

## From tasks to bounded workloads

A prompt and grader can prove one model primitive. Real work is a sequence of
context acquisition, decisions, tool actions, state changes, verification,
and exceptions. The pre-1.0 workload experiment treats that bounded workflow
as another first-class evaluation unit without turning fitr into an agent
orchestrator.

A workflow contract must declare:

- its intent and initial state;
- available context and tools;
- allowed and forbidden actions;
- an explicit definition of done;
- independent verification;
- turn, attempt, time, and resource limits;
- escalation conditions;
- approval authority plus denial, timeout, and revocation behavior;
- checkpoint and resume rules where state continuity is under test.

The configuration identity expands with the experiment. In addition to model,
artifact, quant, runtime, device, placement, and context, a comparable workflow
receipt binds scenario and initial-state identity, workflow specification,
tools and service versions, context provider and context-event manifest,
permission profile, verifier environment, worker and harness builds, state and
checkpoint lineage, sampling, cache, concurrency, retry, stopping, and
data-boundary policies. A changed verifier or tool set is a different
experiment, not fresh evidence for the old one.

The worker does not own the evidence. A final message that says the task is
complete is self-report, not a PASS. Deterministic assertions, independently
observed final state, and separate verifier receipts can support core verdicts.
Model-judged and self-reported outcomes remain explicitly weaker evidence.

Current result records do not yet support time to valid result or validated
work rate. Those metrics require sealed per-trial receipts for attempt start,
attempt outcome, verifier result, acceptance time, retries, tool failures, and
escalations. Aggregate pass rates and aggregate token timings cannot be joined
after the fact without inventing evidence.

The full evidence taxonomy, metric definitions, autonomy boundaries, and
planned report are in [workload evidence](workload-evidence.md).

fitr owns contract validation, immutable experiment identity, receipt sealing,
verifier policy, and analysis. A bounded external runner owns execution and
scheduling. The 0.11 experiment may use one fixed harness-owned workflow in a
constrained fixture; arbitrary generated code and executable task JSON remain
SKIP until the stronger cross-platform confinement contract passes.
