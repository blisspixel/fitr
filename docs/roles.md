# A personal model library, by role

Roles make the quality and resource requirements explicit before comparing
preferences. A fast model that fails a quality floor is ineligible. A model
with missing, uncertain or stale evidence remains unresolved.

## Start with a job

```bash
fitr role init coding --quality user_tasks --memory-gb 22 --ctx 8192
fitr role attach coding /path/to/canonical-result.json
fitr role review coding
fitr role list
```

`--quality` selects the behavioral evidence that matters for the job.
`user_tasks` needs your independently checked task pack. For a classifier,
test held-out labels and error cases; `structured_output` checks output
structure and does not establish classification accuracy. Coding needs
correctness checks for the actual work, not only a tool-call or formatting
test. The initial minimum rate is 0.90, with evidence at most 30 days old.
Both are explicit options: `--minimum-rate` and `--max-age-days`.

Rate-based initialization supports `user_tasks`, `structured_output`,
`instruction_precision`, `reasoning`, `tool_calling` and `tool_restraint`.
Composite needs such as `coding` do not have a measured rate. Use `role define`
with a `required_state` requirement when you need a composite PASS gate, and
choose a separate numeric preference. A role name does not select its tests.

The context floor and memory ceiling are mandatory. Memory is an observed
resident-allocation limit at the declared context, expressed in GiB by
`--memory-gb`. It does not infer that several individually fitting models
can stay resident together.

A usable-context floor is separate from that runtime window. It reads the
verified prefix of a document-context record, not the runtime's effective
token count. Declaring `minimum_usable_context_bytes` makes owned fitting
require `--context-tiers`. The fitting stores that phase beside the battery
and confirms it from a fresh plan. `fitr role confirm` does not collect the
pack, so a battery-only file cannot clear the floor. An attached
`fitr run --context-tiers` record can still supply the prefix to a decision
that reads that record.

Roles evaluate the existing battery evidence contract. They do not
establish broad coding competence, full agentic-workflow reliability or
compatibility with a named external harness. Fixed policy-repair bundles and
the pinned pi-workspace session remain separate evidence. The session is a
fitr adapter, not a claim that the Pi process ran. [Role confirmation](role-confirmation.md)
can establish a fresh selection under the declared battery policy; it does
not turn those screens into workflow competence evidence.

## Tune preferences without rewriting evidence

```bash
fitr role show coding > coding-role.json
# Edit the requirements or preferences, then seal a new revision:
fitr role define coding-role.json
fitr role review coding --display json
```

`role show` emits the editable JSON definition. `role define` preserves
previous revisions and keeps the candidate set, then every review reevaluates
the original evidence under the selected revision. The shipped
[coding example](../examples/roles/coding.json) includes quality, latency and
memory preferences. Its limits are a starting configuration to edit, not
hardware detection or a recommendation for every machine.

Every preference references a numeric requirement and declares `weight`,
`worst` and `best` anchors. Values between the anchors map linearly to zero
through one, with values beyond them capped at the ends. Anchors stay fixed
when candidates enter or leave the library. Behavior uses fractions,
performance uses the named metric's units, and memory uses bytes even when
its requirement was written in GiB. No universal model score is produced.

Only candidates that clear every quality and resource floor can receive a
preference assessment. Missing metrics are not zero, and a single timing
sample does not gain an invented zero-width uncertainty interval. The review
propagates per-metric bounds and checks simultaneous independent weight
changes of up to 20% in either direction. For eligible comparable pairs, the
review also reports the exact preference-weight perturbation tolerance: how far
weights can move before a candidate loses a guaranteed lead across the measured
bounds, naming the limiting candidate when three or more eligible candidates
compete. Losing that guarantee is not a reversal of the point estimates and is
not proof that another candidate wins. These propagated bounds and tolerances
are not a joint confidence interval, probability, or adoption trigger.

## Read the result

<img src="assets/roles.svg?v=0.11.3" alt="Role review fixture showing a qualified daily model and a smaller model that fails the quality floor" width="900">

| State | Meaning |
|---|---|
| `empty` | No candidate evidence is attached. |
| `no-qualified-candidate` | Every declared candidate definitively fails at least one floor. |
| `unresolved` | Some eligibility, freshness, comparison or preference evidence is missing. |
| `single-qualified` | Exactly one candidate clears the screening floors; this is not proof of a comparative winner. |
| `tradeoff` | Qualified comparable candidates overlap in their bounds or lose a guaranteed lead within the checked weight sensitivity. |
| `exploration-lead` | One qualified candidate leads across bounds and all tested weight perturbations. Fresh confirmation is still required before adoption. |

The text review prints one copyable command when an evaluation already
carries an argv. The candidate's model name replaces `<current-model>`, and
the action's reason is printed beside that command. When several candidates
are unresolved, the command is the one with the stronger collection priority
and the line names that candidate. Requirement rows stay `id: state` and do
not each grow a command. When no argv exists, the line says the next command
is unmeasured and keeps the review limit. `exploration-lead` reads only the
lead. It does not print a sibling candidate's command, because that would be
a switch this report does not authorize, and it does not synthesize
`fitr role confirm`. JSON keeps the evaluation, including the argv template.

The comparison retains the existing requirements for runtime, device,
requested and effective context, task and grading protocol. Adding an
unresolved candidate cannot silently improve the apparent certainty of a
winner. Different quantizations must earn their own evidence.

Review exits 0 for `single-qualified` or `exploration-lead`, 3 when every
candidate fails, and 4 for empty, unresolved or tradeoff states. Exit 0 does
not authorize an automatic model switch. Usage and processing errors retain
the usual exit codes 2 and 1.

## Evidence ownership and freshness

The library lives in `<results directory>/.roles/`. Each role keeps up to 32
definition revisions and 64 digest-pinned candidate references; the directory
supports 64 roles. Each library JSON is bounded to one MiB. Writes are locked
and atomic, with the private results-store permissions.

An attachment references the model's canonical current result and its exact
completion digest. It does not copy or weaken the evidence store's trust
contract. Repeated attachment does not create extra trials. Every review
reloads and validates the source; a replacement, deleted file, expired result
or copied archived success cannot silently become current qualification.
Absolute source paths appear in explicit library JSON, not ordinary output.

Remove a reference without deleting its source evidence:

```bash
fitr role detach coding sha256:<full-evidence-digest>
```

## Confirm and retain a selection

With two to four compatible full-run candidates attached, collect fresh
evidence after sealing the current role, preferences and selected candidate:

```bash
fitr role confirm coding
# Use the exact saved bundle path printed by the command:
fitr role adopt coding /path/to/saved-bundle.json
fitr role status coding
fitr role rollback coding
```

<img src="assets/selection.svg?v=0.11.3" alt="Role status fixture with a fitted line for the qualified incumbent and a separate failed challenger attempt" width="900">

An explicitly connected MCP host can use `fitr_role_status` for a bounded,
redacted observation of this incumbent, including selections from auto-managed
stores. It returns the current state and evidence digests; stale evidence never
becomes authority to adopt or execute. See [agent interoperability](agent-interop.md).

Confirmation keeps the incumbent reference until explicit adoption. Adoption
stores fitr's selection; it does not change a serving configuration. Rollback
requires the previous adoption's original evidence to remain current and
valid. Fresh runs overwrite canonical results, so previous attachments or
selections can become stale even when their references are retained.

See [role confirmation and lifecycle](role-confirmation.md) for the fixed
protocol, runtime and memory preflight, 24-hour plan window, evidence expiry,
failure states and rollback restrictions. Existing narrow-objective experiment
bundles cannot be relabeled as confirmation of role weights chosen after a run.
