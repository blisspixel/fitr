# The statistics of fitr

fitr runs a finite battery on one machine and turns it into verdicts. That
regime - small family counts, repeated instances, and three to ten timing
repeats - is exactly where most benchmark statistics quietly stop being true. This
document states every method fitr uses, why it was chosen over the obvious
alternative, and what it refuses to compute. Each section follows the same
shape: the situation, the method, the rejected alternative, the reference.

<img src="assets/compare.svg?v=0.9.12" alt="fitr compare (mock data)" width="820">

Two design rules govern everything below:

1. Never fabricate precision. No error bar from one observation, no p-value
   that was mathematically incapable of reaching significance, no interval
   from a degenerate formula.
2. "Cannot separate" is a real answer. When the sample does not decide, fitr
   says so in those words rather than picking a winner.

## 1. One binary rate: the Wilson score interval

Every genuinely unclustered binary pool is summarized as `passes/n` with a
95% Wilson score interval. Generated need-level pools use the cluster-adjusted
extension in section 2 instead:

    center = (p + z^2/2n) / (1 + z^2/n)
    half   = (z / (1 + z^2/n)) * sqrt(p(1-p)/n + z^2/4n^2)

Why Wilson: the textbook Wald interval (`p +/- z*sqrt(p(1-p)/n)`) collapses
to zero width at p = 0 or 1, which is precisely where small batteries live
(a 3/3 result is common and means far less than it looks: Wilson reports
[0.29, 1.0]). Brown, Cai and DasGupta (2001) co-recommend Wilson and
Jeffreys at small n; Wilson wins here because it needs one square root
instead of an inverse incomplete beta function (fitr has zero dependencies),
it behaves at the boundaries unmodified and provides the conservative iid
baseline that clustered intervals are not allowed to narrow.

## 2. Uncertainty belongs to each need

The current battery contains 36 generated checks across 30 families. Those
checks do not measure one exchangeable property. Structured output, exact
instructions, reasoning, tool calling, and tool restraint are independent
product questions with different gates and different family structures.

fitr therefore does not add all PASS, FAIL, SKIP, and INCONCLUSIVE outcomes
into a global sample size or print a global minimum detectable effect. Such a
number would invent a denominator that no verdict uses. Each need prints its
own count, family breakdown, interval, and gate. If the gate lies inside that
need's interval, the verdict is `INCONCLUSIVE`.

The practical reading is local: `6/7 [0.49-0.97]` against a 0.75 structured
output gate does not establish either side, even if several unrelated needs
passed. More repeats add instances within declared families. They do not turn
different needs into one quality score or make one family prove a broader
need.

## 2a. Need-level pooling is clustered by family

The generated checks are 36 task specs across 30 families, not 36 iid draws
of one skill.
`json_object` and `csv_strict` both feed `structured_output`, but a model
that emits valid objects and broken CSV is not a 15/16 Bernoulli process.
Pooling them as iid Wilson overstates n and can mint a PASS that hides a
dead family: 60/70 with one family at 0/10 looks like `[0.76, 0.93]`
against a 0.75 gate.

Need-level intervals therefore use a conservative cluster-adjusted Wilson
approximation. Each family is a cluster. Starting in scoring policy v10
(`fitr.scoring.policy.v10`), intra-cluster correlation is fixed at `rho = 1`
before the run rather than estimated from the judged run's own outcomes:

    deff = (1 + CV_size^2) * mean_size
    n_eff = n / deff = n^2 / sum(n_i^2)

Why fixed `rho = 1` instead of per-run ANOVA estimation: under the earlier
ANOVA estimator (policies v3 through v9), an all-pass run produced `0/0` and
fell back to `rho = 1` (`[0.537, 1.000]` on `structured_output`, INCONCLUSIVE
against 0.75 at any `-k`), whereas a single failure collapsed `rho` near 0 and
jumped the lower bound above 0.90 (PASS). Estimating the design effect from
the outcomes being judged made the verdict non-monotone: more passes could
weaken a verdict. Fixing `rho = 1` before the run gives every family at most
one effective unit, matches what a perfect run already received, keeps the
dead-family case (`60/70`, one family at `0/10`, `[0.402, 0.982]`) unchanged,
and guarantees strict monotonicity in passes (0 violations across all pass
configurations). Historical sealed scorecards from policies v3 through v9 still
replay unchanged under their original policy.

The Wilson interval is evaluated at `n_eff` and is never allowed to become
narrower than iid Wilson. Singleton families reduce exactly to ordinary
Wilson. A single repeated family has one effective unit because between-family
variation is not identifiable; it can establish behavior inside that family,
not the broader need. Per-family counts remain on the explanation line so the
interval is not the only disclosure.

### Family design targets per need

Because each family counts as at most one effective unit under `rho = 1` and
contributes one direction to the paired sign test, resolution targets are
properties of family count rather than `-k`:

| Target | Minimum independent families | Current shipped counts |
|---|---|---|
| Establish a need-level rate floor (not single-family) | 2 | `structured_output` 6, `reasoning` 6, `instruction_precision` 6, `tool_calling` 6, `tool_restraint` 6 |
| Paired exact sign test can reach `p < 0.05` (`2^(1-n)`) | 6 (`p = 0.03125`; at 5, min `p = 0.0625`) | All 5 shipped needs reach 6 (`36` specs across `30` families total) |
| Perfect need clears `0.75` gate (equal families of 10) | 12 (`Lo = 0.7575`) | None yet |
| Perfect need clears `0.90` gate (equal families of 10) | 35 (`Lo = 0.9011`) | None yet |

All five shipped needs now declare six independent families, clearing both
the single-family rate floor (`>= 2`) and the paired exact sign test floor
(`>= 6`, `p = 0.03125`) without relaxing `rho = 1`. Clearing a strict absolute
rate gate (`0.75` or `0.90`) at `alpha = 0.05` under fixed `rho = 1` still
requires 12 or 35 equal families respectively; `role init`, `compare`, and
`experiment quant` continue to disclose any family ceiling when a custom or
subset check pack falls below these thresholds.

A family whose own Wilson interval lies entirely below the gate cannot
let the need PASS. Reasoning checks observed while executable coding is
SKIP are printed on the coding line as observations, not as a coding
verdict.

Rejected alternative: raising default `-k` until iid Wilson looks wide
enough. That spends wall time to paper over a dependence structure the
interval should have named.

This is a fixed-sample design-effect approximation, not an exact interval and
not a sequential confidence sequence. Its implementation is pinned by
boundary, single-family, singleton-family, dead-family, and unequal-size
tests.

## 3. Why unpaired behavior does not get a winner claim

Newcombe's hybrid score interval is an appropriate difference interval for
two independent binomial proportions. fitr retains a pinned implementation
for that statistical primitive. It does not apply it to the generated
behavior battery, because repeated task instances are clustered by family and
the two runs usually face different instances. Treating those observations as
independent binomial arms would overstate evidence and can conflict with the
paired item-level result.

For reference, the independent-arm interval is assembled from Wilson bounds:

    L = d - sqrt((p1-l1)^2 + (u2-p2)^2)
    U = d + sqrt((u1-p1)^2 + (p2-l2)^2)

The CLI instead prints no unpaired behavior winner and tells the operator how
to create a paired run. Descriptive per-need rates remain visible inside each
scorecard.

## 4. Comparing two models, paired: seedsets and a family-level exact sign test

Generated check tasks are drawn from a seeded RNG. Two runs that share a
`--seedset` face byte-identical instances. fitr prints item-level flips as a
descriptive view, but does not treat repeated instances from one generated
family as independent evidence.

For a claim, fitr first requires matching sealed plans and a scorable PASS or
FAIL on both sides for every planned instance. Missing, SKIP, or INCONCLUSIVE
evidence leaves the flips descriptive only. It then totals paired passes inside
each family and need. A family contributes one direction within that need:
model A had more paired passes, model B had more, or the family tied. Unrelated
needs never form a global winner. With b discordant family directions favoring
A and c favoring B inside one need, an exact two-sided sign test evaluates the
split against Binomial(b+c, 1/2):

    p = min(1, 2 * P[X <= min(b,c)])

Two honesty rules ride along. First, the smallest achievable p is
2^(1-(b+c)), so with fewer than six discordant family directions no split can reach
p < 0.05; fitr prints "too few to separate regardless of split" instead of
a p-value that was never in play. Second, the mid-p variant (Fagerland,
Lydersen and Laake 2013 recommend it as less conservative) is reported as a
secondary figure, never as the headline: when the two disagree about
significance, fitr sides with the conservative one.

Pinned seedsets trade contamination resistance for pairing power, so fresh
instances per run remain the default and the pinning is explicit.

Accuracy deltas hide item-level disagreement. One run can fail three items the
other passed and pass three the other failed, and both score 6/8.
`fitr compare` on a shared seedset therefore prints the flips even when the
rates match ("accuracy hid N item-level flips"). Those flips are descriptive;
only complete, need-stratified family directions feed an exact test. fitr does not attribute those
flips to quantization: matching family, parameter size, and a ranked GGUF dtype
do not prove both artifacts descend from the same exact base revision. Until a
sealed same-base lineage receipt binds both runtime-bound artifact digests,
directional quant attribution is INCONCLUSIVE. `fitr calibrate --lineage`
attaches that receipt; `fitr compare` still does not. IQ and unknown schemes also SKIP dtype ordering.

`fitr experiment quant` projects the same family directions, the sealed
repetition statistics, and structured-output and tool-channel counts. A need
is above its self floor only when every run carries the same measured
`OLLAMA_KV_CACHE_TYPE`, one artifact was repeated on shared scorable
instances, and that need's discordant family count is larger than the repeat
and separable by the sign test above. An absent cache dtype is not the same
configuration. Inconclusive and skipped checks stay out of the fail count.
The projection is a configuration difference, not a quantization attribution
and not a ranking. Lineage stays the separate receipt above.

## 5. Ratios of means: Fieller's theorem

"Model A is 1.6x faster" needs an interval, and the ratio of two noisy
means is not normally distributed, so mean +/- propagated error is the
wrong shape. fitr uses Fieller's theorem (1954), the exact interval for a
ratio of independent normal means, with Welch-Satterthwaite degrees of
freedom floored into the t-table (fewer degrees of freedom widen the
interval - the conservative direction):

Prefill comparison adds an evidence rule before any ratio is allowed: every
sample on both sides must carry an explicit zero-cache receipt. Unknown cache
state remains visible and unproven. A nonzero cached-token count fails the
uncached timing seal. Either way the means stay visible and cannot support
an uncached-prefill winner claim, and neither one is a quality zero.

    g    = t^2 * (sb^2/nb) / mb^2
    half = (t/|mb|) * sqrt((sa^2/na)(1-g) + R^2(sb^2/nb))
    CI   = [(R-half)/(1-g), (R+half)/(1-g)]

The g >= 1 condition is not a technicality: it means the denominator mean is
not statistically separated from zero, Fieller's confidence set is no longer
an interval, and any numbers printed from it would be fiction. fitr reports
"no interval" and shows the bare ratio unclaimed. The old quadrature
propagation (hyperfine's method) survives only as that fallback display.

## 5a. Confirmation budget separation-power preflight

A timed `fitr experiment confirm` objective is decided by non-overlapping
95% Student-t intervals, the rule in `establishedBetter`. Checking only
whether the *expected* intervals fail to overlap approves budgets that separate
a true gap of the declared size only about half the time (for example, at 5%
CV and an 8% gap, `-k 9` separates roughly 54% of the time).

Before inference, a decode, prefill, or TTFT objective requires the relative
gap the operator wants the budget to resolve and at least one claimable sealed
result for the coefficient of variation (`--noise-from`, with optional second
route-matched `--noise-from-b` for unequal noise). Each noise source must come
from that metric, on the same device fingerprint, at the same requested and
verified effective context. Prefill variation must be an uncached observation;
loaded TTFT variation must be a loaded uncached observation. Display-only
results are refused. The 1.6 percent figure elsewhere in the roadmap is one
device's observation and is not a default.

The preflight computes the exact separation probability of the non-overlapping
95% Student-t interval rule under independent normal samples (a deterministic
2D integral over two independent chi distributions of the normal tail) and
approves a repeat count `k` in `3..20` only when that probability reaches the
sealed target power (default `0.80`). When refused, the message prints the
computed probability, the target, the CV(s) used, and the smallest `-k` in
`3..20` that reaches `0.80` (for example, `-k 14` at 5% equal CV and an 8% gap),
or states that no count in `3..20` reaches the target. When only one prior
noise observation is supplied, the equal-CV assumption is labeled alongside an
illustrative adverse unequal-noise sensitivity (`1.6x` CV on the second route).
When the prior sample count is known, the preflight also reports sensitivity at
the one-sided 95% upper confidence bound on SD (`s * sqrt(df / chi2_{0.05, df})`)
with the prior mean held fixed (explicitly labeled as a fixed-mean sensitivity,
not an exact confidence bound on CV). New plans seal the budget target,
probability, and sources; historical sealed plans without a budget block replay
unchanged.

The refusal does not say the gap was measured, does not randomize point order,
and does not replace the cached-token rule on an uncached timing claim.
`fitr compare` still uses Fieller for a ratio of means.

## 6. Fixed denominators and sealed schedules

Current runs execute every task spec in every requested round. Before
inference, the manifest seals the ordered task ID, family, need, origin, and
derived seed for every scheduled observation. A count alone would allow a
missing hard task to be replaced with a duplicate easy task.

PASS and FAIL are the only outcomes that enter a rate. SKIP, ERROR, and
INCONCLUSIVE remain terminal observations, are never anonymously padded, and
cannot establish a need. The raw observations, outcome counts, scorecard, and
profile are signed at completion. Readers recompute the scorecard from those
raw observations and the sealed profile before accepting it.

The former public adaptive mode is intentionally unavailable. Its sequential
Bernoulli process treated heterogeneous raw task specs as exchangeable while
the scorecard treated their families as clusters. Several specs share a
family, so completing every spec in a round was spec-balanced, not
equal-family-balanced. That mismatch could not support the advertised
anytime-valid pooled-rate claim.

A future sequential design now has a frozen estimand and sampling contract. It
is still not a public mode. For need `n`, let `S_nf` be the declared specs in
family `f`, let `m_nf` be that family's spec count, and let `M_n` be the total
declared spec count. The target is

    theta_n = (1/M_n) sum_f sum_(s in S_nf) P(pass on a fresh instance from s)

This is the pass probability for a uniformly selected declared spec. It
preserves the meaning of current gates and fixed runs. An unweighted average
of family rates would target a different quantity and cannot silently reuse
those gates or historical scorecards.

Each complete adaptive round selects one spec uniformly within every family,
generates one fresh instance, and observes binary outcome `X_nft`. The round
score is

    Z_nt = (1/M_n) sum_f m_nf X_nft

so its mean is `theta_n` under the sealed randomized design. For the
conditional-mean claim used by the betting process, the filtration at a round
boundary contains completed assignments and outcomes only. The next round's
fresh assignment and outcome are revealed together after the continue/stop
decision. Future entries may be committed before inference for replay, but
the stopping implementation must not inspect them. An equivalent
implementation may commit a selector seed and derive each round only after
the preceding decision. A user-picked deterministic seed schedule is
ineligible for this claim. Paired compare and calibration remain fixed-plan
only.

For gate `g`, the candidate anytime-valid test is a finite mixture of bounded
mean betting processes. With the frozen bet grid
`C = {1/16, 1/8, 1/4, 1/2, 3/4}`:

    E_plus(t,g)  = mean_(c in C) product_(i=1..t) [1 + (c/g)(Z_i-g)]
    E_minus(t,g) = mean_(c in C) product_(i=1..t) [1 - (c/(1-g))(Z_i-g)]

At per-need alpha 0.05, allocate 0.025 to each side and cross at wealth 40.
Boundaries are evaluated only after a complete family round. The first upper
crossing means above gate, the first lower crossing means below gate, a cap
without crossing is inconclusive, and a same-round double crossing is a
protocol conflict. Any SKIP, ERROR, or INCONCLUSIVE inside a round terminates
that need as unscorable. Missing evidence is never dropped or replaced.

The implementation must use exact rational arithmetic for gates, weights, bet
fractions, wealth updates, and boundary comparisons. The maximum schedule is
sealed before inference with ordered needs, families, task membership, spec
weights, selection distribution, instance seeds, execution order, profile and
policy digests, and a schedule commitment. Future assignments remain hidden
from the stopping path until their round begins. Completion records preserve
every schedule index and round, all outcome counts, the decision, stop reason,
first crossing, and final wealths. Raw outcomes remain authoritative; replay
recomputes every round and rejects gaps, duplicates, reorder, substitution,
resampling, observations after stopping, or a stored decision that is not the
first valid crossing.

This requires result schema 7, a new manifest and completion payload, an
adaptive-specific scorer, exact golden vectors, mutation tests, and calibrated
false-crossing and power simulations. Fixed `ClusteredWilson` and its
fixed-sample Wilson dead-family check are invalid after optional stopping and
must not be reused; multi-family sequential needs replace that dead-family check
with the sealed anytime-valid per-family lower-side guard below. A need with
only one family can establish only within-family behavior under the existing
product policy. The built-in `tool_restraint` battery now spans six families.

The design follows anytime-valid confidence-sequence and bounded-mean betting
results from [Howard et al. (2021)](https://doi.org/10.1214/20-AOS1991) and
[Waudby-Smith and Ramdas (2023)](https://doi.org/10.1093/jrsssb/qkad009).
The exact-rational betting engine, per-family sequential guard, sealed schedule
generator, online filtration barrier, and offline replay verifier live in
`internal/stats` (`BettingProcess`, `FamilyGuardSet`, `SequentialNeedProcess`,
`SealSequentialSchedule`, `FiltrationController`, `VerifySequentialReplay`).
Result schema 7 (`fitr.run.manifest.v3`, `fitr.evidence.completion.v3`,
`fitr.scoring.policy.sequential.v1`, `score.ScoreSequential`) and the opt-in
CLI path (`fitr run <model> --sequential [--max-rounds N]`, replayed offline
via `fitr experiment replay`) now wire that engine alongside fixed-horizon
schema 6 (`ClusteredWilson`). Fixed sampling remains the default; paired
`compare` and `calibrate` remain fixed-plan only and reject sequential schema-7
results, and `decision.Evaluate` never applies fixed `ClusteredWilson` after
optional stopping.

### Per-family sequential guard

A pooled crossing can hide a family that fails every time. To reproduce
[#247](https://github.com/blisspixel/fitr/issues/247), run
`go test ./internal/stats -run 'FamilyGuard|SequentialControllerRejectsDeadFamilyPass' -count=1`.
These checks compare the pooled engine with the per-family lower-side guard
using the built-in spec weights. Each row holds all other families at a perfect
pass rate.

| Need | Always failing family | Gate | Pooled ABOVE round | Family guard stop round |
| --- | --- | --- | ---: | ---: |
| tool_restraint | tool_result_injection | 0.70 | 30 | 7 |
| tool_calling | tool_args_exact | 0.70 | 38 | 7 |
| structured_output | tool_args | 0.75 | 44 | 6 |
| instruction_precision | delimited_fields | 0.70 | 33 | 7 |

For every multi-family need (`K >= 2`), `SealSequentialSchedule` seals a
`FamilyGuardSpec` containing the exact rational floor (`FamilyGuardFloor` in
`(0, gate]`, defaulting to `gate` when omitted) and the Bonferroni-split
threshold `40 * K`. Single-family needs (`K = 1`) use the pooled lower-side
process directly and reject a separate `family_guard_floor`.

After each complete scorable round, each family updates its own lower-side
mixture over `X_f in {0, 1}`: with floor `g` and bet fraction `c`, a pass
multiplies wealth by `1 - c` and a failure by `1 + c*g/(1 - g)`. Under each
family's conditional null (`E[X_f | F_(t-1)] >= g`), its lower mixture is a
nonnegative supermartingale starting at one. Ville's inequality bounds each
family's crossing probability at `40 * K` by `1/(40 * K)`, and a union bound
keeps any false flag at or below `1/40` (2.5%) without assuming independence
across families.

Simultaneous crossings on the same round follow strict precedence:
`PROTOCOL_CONFLICT` (`double_crossing`) > `BELOW_GATE` (`lower_crossing`) >
per-family guard `INCONCLUSIVE` (`family_below_gate:<families>`) > `ABOVE_GATE`
(`upper_crossing`). A guard crossing always withholds `ABOVE_GATE`, even on a
same-round collision, and cannot establish `BELOW_GATE` for the whole need.
Unscorable rounds stop immediately as `UNSCORABLE` while preserving prior
pooled and guard wealths. `VerifySequentialReplay` recomputes every family's
exact rational guard wealth, crossing round, and flagged set from raw
observations and rejects missing, altered, or unsealed guard states.

For a more specific control, assume independent Bernoulli rounds with a
constant pass probability within each family. The test propagates the
exact probability of each surviving pass count, removing paths on first
crossing. Multiplying one family's probability by six bounds the chance
of any flag through 400 rounds, even if the pool would have stopped
earlier. Values below are rounded up to the next 0.001 percentage point.

| Gate | Every family at gate | Every family 0.05 above gate |
| --- | ---: | ---: |
| 0.70 | 1.452% | 0.122% |
| 0.75 | 1.623% | 0.146% |

All-pass controls cross at the usual pooled round without a flag. A weak but
nonzero family can still escape detection before a pooled crossing. Fixed-sample
`ClusteredWilson` is unchanged on default schema-6 runs, while opt-in schema-7
runs (`fitr run <model> --sequential [--max-rounds N]`) seal and replay both
the pooled e-process and per-family guards in exact rational arithmetic.

## 7. Zero failures observed: the exact bound behind "deterministic"

`fitr doctor` runs the same request N times and byte-compares. When all N
agree, the honest claim is not "deterministic" but an upper bound: zero
events in n trials bounds the event probability below

    p_upper = 1 - 0.05^(1/n)

at 95% confidence (Hanley and Lippman-Hand 1983; the folk "rule of three",
3/n, is its large-n approximation and is badly wrong at fitr's n - at n = 3
the exact bound is 0.63, not 1.0). Five identical runs still admit a 45%
per-run divergence rate, and the doctor's PASS line says so, with the
sample size that would tighten it.

## 8. Outliers in timing repeats: modified z-scores, annotate only

With five or more repeats, decode samples are screened by the modified
z-score (Iglewicz and Hoaglin 1993): 0.6745 * (x - median) / MAD against
the 3.5 threshold. When MAD is zero (at least half the samples tie the
median, common with coarse timers) the mean absolute deviation about the
median scaled by 1.253314 substitutes; when that is also zero, all values
are identical and nothing is flagged. Below five repeats the estimator is
degenerate and stays silent.

Flagged runs are annotated, never deleted: the summary keeps every sample
and the warning names the likely cause and the fix, following hyperfine's
practice (whose own threshold, at roughly ten robust standard deviations,
is deliberately laxer because its warning gates advice rather than data).

## 9. Small honesty devices

- Flakiness: a task that neither always passes nor always fails within one
  run is flagged; the mean was hiding the interesting fact.
- First-run-slow: a first repeat 1.25x slower than the rest is called out
  (cold caches), following hyperfine, rather than vanishing into a standard
  deviation.
- CV: the coefficient of variation rides along with every mean +/- sd line;
  it is the one dimensionless stability number comparable across devices.
- Borderline gates: when a gate value sits inside the Wilson interval of the
  pool being judged, the verdict is `INCONCLUSIVE` because the interval does
  not establish either side of the gate;
  the point estimate picked a side, the sample did not.
- No error bar is ever printed from a single observation, and a summary at
  n = 1 is labeled "(abs, n=1)" instead of "+/- 0.00".

## 10. Counterbalanced A/B crossover, randomization, and multiplicity

When two idle endpoints are compared in a counterbalanced `AB` / `BA` schedule,
a naive pooled mean difference `D = B - A` mixes genuine endpoint difference
with period drift (warm-up, thermal slope, or cache settling across first vs.
second execution in each round). Pooling both orders inflates within-group
variance whenever period drift is nonzero, producing wide intervals that hide
real differences alongside alternating signs.

- **Hills-Armitage 2x2 crossover decomposition (`CrossoverAnalysis`).** Let
  `D_AB` be the per-round `B - A` differences recorded in order `AB`, and
  `D_BA` in order `BA`. Combining sequence means gives unbiased estimators for
  treatment `tau = (mean(D_AB) + mean(D_BA)) / 2` and period drift
  `pi = (mean(D_AB) - mean(D_BA)) / 2` even if one sequence loses rounds and
  `n_AB != n_BA`. With `n_AB >= 2` and `n_BA >= 2`, standard error is
  `0.5 * sqrt(s_AB^2/n_AB + s_BA^2/n_BA)` using Welch-Satterthwaite effective
  degrees of freedom (Hills and Armitage 1979; Senn 2002).
- **Exact paired sign-flip permutation test (`ExactPairedPermutation`).** Below
  30 rounds a normal or Student-t assumption is fragile. For `n <= 20` paired
  rounds, fitr evaluates Fisher's exact two-sided randomization test (Pitman
  1937) over all `2^n_eff` sign assignments of non-zero differences. Because
  the minimum achievable two-sided p-value is `2^(1-n_eff)`, `separable` is
  false below 6 non-zero rounds (`p_min = 0.0625` at 5 vs `0.03125` at 6).
- **Hodges-Lehmann location (`HodgesLehmann`).** Alongside the mean, fitr
  computes the median of all pairwise Walsh averages `(d_i + d_j)/2` for
  `i <= j` (Hodges and Lehmann 1963), providing a 29% breakdown-point location
  estimate resilient to single-round scheduler or cold-cache spikes.
- **Holm-Bonferroni across depths (`HolmAdjust`).** Testing multiple prompt
  depths creates multiple correlated hypotheses per experiment. fitr adjusts
  per-depth exact permutation p-values with Holm's step-down procedure (Holm
  1979), controlling family-wise error rate without assuming independence.

Rejected alternative: fixed-effect pooling without separating `AB`/`BA`
sequences, asymptotic Wilcoxon signed-rank normal approximations at `n = 4..8`,
or unadjusted per-depth testing across context ladders.

## 11. Monotonic thermal and latency drift: Mann-Kendall and Theil-Sen

Under repeated decode repeats (`k >= 5`) or sustained serving workloads, a
single-sample outlier screen (`ModifiedZOutliers`) can miss a steady
thermal-throttling ramp or progressive queueing buildup where adjacent repeats
sit close together.

fitr applies the non-parametric Mann-Kendall trend statistic `S` alongside
Theil-Sen median pairwise slope `(x_j - x_i) / (j - i)` (Mann 1945; Kendall
1975; Sen 1968). When there are no ties and `n <= 10`, fitr computes exact
two-sided permutation p-values via the exact inversion-count generating
function (with `separable` requiring `n >= 5`, since `n = 4` has minimum
exact two-sided `p = 2/24 = 0.0833 > 0.05`); when ties exist or `n > 10`,
it uses Kendall's tie-corrected variance with continuity correction. Both
`fitr.analysis.run.v1` (`performance.decode_tps.monotonic_trend` and
`performance.decode_monotonic_decay`) and `fitr.experiment.serving.analysis.v1`
(`server_latency_trend`) record the test without deleting or reweighting
observations.

Rejected alternative: ordinary least-squares linear regression against sample
index, which breaks down under single cold-start spikes and non-Gaussian tail
latencies.

## 12. Optional power/thermal integration and Joules per verified task

When read-only power/thermal sampling is explicitly enabled over a measurement
window (`fitr.device.power-thermal.v1`), `EnergyJoules` and `MeanPowerWatts` are
integrated via the trapezoidal rule across monotonic timestamped readings only
when power coverage is complete (at least two valid power samples covering both
window ends without dropouts or coerced zeros). Missing or partial coverage
keeps the receipt `partial` or `unavailable` with `EnergyJoules` and `EnergyWh`
omitted.

`JoulesPerVerifiedTask` (`EnergyJoules / VerifiedTasksCompleted`) is reported
only when energy coverage is `complete` and independently verified tasks
completed (`VerifiedTasksCompleted > 0`), preventing degenerate, skipped, or
unverified outputs from producing misleading efficiency numbers. Sensor scope
(`adapter` vs `system`) remains explicit, and telemetry alone never ranks hardware
SKUs or vendors.

## References

- Brown, L.D., Cai, T.T., DasGupta, A. (2001). Interval estimation for a
  binomial proportion. Statistical Science 16(2):101-133.
- Newcombe, R.G. (1998). Interval estimation for the difference between
  independent proportions: comparison of eleven methods. Statistics in
  Medicine 17(8):873-890.
- Schenker, N., Gentleman, J.F. (2001). On judging the significance of
  differences by examining the overlap between confidence intervals. The
  American Statistician 55(3):182-186.
- Payton, M.E., Greenstone, M.H., Schenker, N. (2003). Overlapping
  confidence intervals or standard error intervals: what do they mean in
  terms of statistical significance? Journal of Insect Science 3:34.
- McNemar, Q. (1947). Note on the sampling error of the difference between
  correlated proportions or percentages. Psychometrika 12:153-157.
- Fagerland, M.W., Lydersen, S., Laake, P. (2013). The McNemar test for
  binary matched-pairs data: mid-p and asymptotic are better than exact
  conditional. BMC Medical Research Methodology 13:91.
- Fieller, E.C. (1954). Some problems in interval estimation. Journal of
  the Royal Statistical Society B 16(2):175-185.
- Robbins, H. (1970). Statistical methods related to the law of the iterated
  logarithm. Annals of Mathematical Statistics 41(5):1397-1409.
- Howard, S.R., Ramdas, A., McAuliffe, J., Sekhon, J. (2021). Time-uniform,
  nonparametric, nonasymptotic confidence sequences. Annals of Statistics
  49(2):1055-1080.
- Hanley, J.A., Lippman-Hand, A. (1983). If nothing goes wrong, is
  everything all right? Interpreting zero numerators. JAMA 249(13):1743-1745.
- Iglewicz, B., Hoaglin, D.C. (1993). How to Detect and Handle Outliers.
  ASQC Basic References in Quality Control, Vol. 16.
- Welch, B.L. (1947). The generalization of Student's problem when several
  different population variances are involved. Biometrika 34:28-35.
- Hills, M., Armitage, P. (1979). The two-period cross-over clinical trial.
  British Journal of Clinical Pharmacology 8(1):7-20.
- Senn, S. (2002). Cross-over Trials in Clinical Research (2nd ed.). Wiley.
- Pitman, E.J.G. (1937). Significance tests which may be applied to samples
  from any populations. Supplement to the Journal of the Royal Statistical
  Society 4(1):119-130.
- Hodges, J.L., Lehmann, E.L. (1963). Estimates of location based on rank
  tests. Annals of Mathematical Statistics 34(2):598-611.
- Holm, S. (1979). A simple sequentially rejective multiple test procedure.
  Scandinavian Journal of Statistics 6(2):65-70.
- Mann, H.B. (1945). Nonparametric tests against trend. Econometrica
  13(3):245-259.
- Kendall, M.G. (1975). Rank Correlation Methods (4th ed.). Charles Griffin.
- Sen, P.K. (1968). Estimates of the regression coefficient based on
  Kendall's tau. Journal of the American Statistical Association 63:1379-1389.
