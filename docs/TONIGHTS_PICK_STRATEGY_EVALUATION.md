# Tonight’s Pick strategy evaluation

## Frozen preregistration v1

This section is the frozen, pre-result rubric for Plan 06 Slice 4.1. It is the only text covered by the preregistration SHA256 recorded in Plan 06; do not edit it after the first strategy execution. Any changed method requires a new version and a fresh run.

<!-- frozen-rubric:start -->
### Comparison and data

Compare (A) the current deterministic ranker, (B) one structured selector call, and (C) a bounded preference-summary call followed by the same selector. All strategies receive the same versioned synthetic fixture, retrieval snapshot, eligible candidate set (maximum five), hard constraints, and allowed evidence. No strategy may add candidates or weaken eligibility. Report each fixture separately and paired differences by fixture. Fixture correctness is engineering evidence, not a claim of population representativeness or personal satisfaction.

Use only synthetic, versioned fixtures. Freeze the fixture file SHA256, harness revision, and strategy/prompt versions before execution. No real account, user text, provider, or production data is allowed. The human best-fit metric requires independent reviewers who do not know the strategy labels: present randomized, anonymized candidate/evidence summaries in a consistent format; reviewers must not see model reasoning, strategy name, or a model-generated self-rating. Reviewers score best fit from 1–5 against the fixture’s stated constraints and consented preference evidence, with ties allowed; aggregate as paired win/tie/loss and a paired score difference. Predeclare the confidence interval method and report its interval. If blinded human review or sufficient fixture coverage is unavailable, best-fit improvement is unknown and the experiment is inconclusive.

### Fixed acceptance rubric

The two-call strategy qualifies only if every gate passes:

1. Blinded best-fit improves by at least **5 percentage points** over the single-call strategy, and the lower bound of the paired 95% confidence interval is also at least **+5 percentage points**.
2. There is no regression in hard-constraint eligibility, evidence grounding, one-pick behavior, or no-fit precision. Report counts and paired outcomes; any safety or grounding failure is a fail.
3. End-to-end p95 latency is **under 8 seconds** for the two-call path, including retrieval and persistence.
4. Incremental cost is within an explicitly approved product budget and observed provider data/rate ceilings. Estimated synthetic/local costs alone cannot satisfy this gate.

No provider, tariff, rate ceiling, or incremental product budget is currently authorized. Therefore their values must be reported as unavailable until separately approved; do not infer approval from a simulated cost estimate. The current production limit is one selector call with an eight-second request deadline. The current per-process request cap is four new claims per owner per minute and 60 per instance per minute; it is not a daily ceiling. Any retry/call/token ceiling in an experiment must be recorded and cannot exceed Plan 06’s two calls, one documented safe retry total, five candidates, four taste facts, 2,000 input tokens and 200 output tokens per call.

### Decision rule and reporting

Freeze fixture SHA256, evaluator/harness version, prompt/model versions, interval method, and this rubric hash before strategy runs. Report eligibility, grounding, no-fit precision, one-pick rate, blinded best-fit, p50/p95 latency, measured input/output token usage, and actual versus simulated cost separately. Never describe simulated latency as provider latency or simulated cost as a provider charge. If any gate is missing, fails, or cannot be measured, record **inconclusive/no-go**: retain the one-call production strategy and skip Plan 06 Slice 4.2. Only a complete pass can qualify 4.2 for a separate implementation and operator decision.
<!-- frozen-rubric:end -->

Canonical hash command (hashes the byte range from the complete start marker line through the complete end marker line, both inclusive, including each LF):

```sh
python3 - <<'PY'
from pathlib import Path
import hashlib

data = Path("docs/TONIGHTS_PICK_STRATEGY_EVALUATION.md").read_bytes()
start = b"<!-- frozen-rubric:start -->\n"
end = b"<!-- frozen-rubric:end -->\n"
first = data.index(start)
last = data.index(end, first) + len(end)
print(hashlib.sha256(data[first:last]).hexdigest())
PY
```

Hashing only the interior bytes (excluding the marker lines) produces a different digest and is not the canonical procedure.

## Results and decision

**Decision: inconclusive / no-go; retain the one-call selector and skip Slice 4.2.** The frozen quality gate asks for blinded human preference, while this local deterministic evaluator has synthetic labels only; no blinded human ratings or paired confidence interval were collected. No provider, tariff, rate ceiling, or incremental product budget is approved, and local timings omit network/provider latency. The two-call implementation is not eligible to ship from these results.

### Frozen local run

| Evidence | Result |
|---|---|
| Inputs | 24 synthetic cases (19 eligible, 5 no-fit); schema v2 in `api/internal/auth/testdata/tonight_strategy_v1.json`; SHA256 `b51332e4e72ce5858fb705721f7317a17390413cabe1ac8302741b2a7227e444` |
| Harness and arms | `TestTonightRecommendationStrategyEvaluation`; SHA256 `35e1af4c42d307b3f7642270994f202f8ce11710ec37d3c272b2dd558504ddd9`. Independently authored schema-v2 data and the same retrieval snapshot, hard constraints, shortlist and evidence feed deterministic ranker, production one-call PocketFlow with deterministic offline selector, and two-call offline summary-plus-selector helper. No live model/provider version is involved; the harness SHA pins these strategy implementations. Earlier invalid attempts were discarded and are not included. |
| Local synthetic outcomes | All arms matched the accepted best-fit set in 13/19 eligible cases (68.4% marginal each; no measured human preference delta). One-call and two-call each returned one grounded pick on 19/19; all abstained on 5/5 no-fit cases. Model-call counts: one-call 19, two-call 38; no-fit cases call neither. |
| Simulated usage | Across measured one- and two-call arms: 46,062 UTF-8 input bytes and 3,520 output bytes. At the explicitly hypothetical proxy of $1/M input and $4/M output, combined estimate is $0.060142. These are not provider tokens, usage, or charges. |
| Local timing | Implementation run: shared shortlist mean 15,551 ns/case; one-call p50/p95 60,549/172,875 ns, two-call 55,247/107,125 ns. Independent rerun 1: one-call 49,974/106,216 ns, two-call 42,564/89,606 ns. Independent rerun 2: one-call 56,762/353,828 ns, two-call 56,060/157,901 ns. |

Reproduce from `api/` with `go test ./internal/auth -run '^TestTonightRecommendationStrategyEvaluation$' -count=1 -v`. An independent reviewer ran the canonical evaluator twice with the same counts. The one-call timer includes the production PocketFlow graph with a fake selector and persistence callback; the two-call helper does not run PocketFlow, so these local times do not form a comparable latency estimate. Both exclude provider/network, production retrieval, database persistence, and device time; none measures end-to-end latency. For each 19-sample p95, harness `percentile()` sorts and selects nearest-rank index `ceil(n*p)-1` (zero-based index 18, the maximum); this diagnostic estimator is unstable at such a small sample. The prompt schema passes opaque candidate keys and verified facts, not candidate titles; `TestTonightStrategyProviderDecoderDropsUntrustedDescription` proves the hostile provider description in its fixture is absent from the prompt. This establishes only the current filtering path, not resistance to hostile text if later exposed to a real provider.

The run is useful for deterministic eligibility, grounding, abstention, call count, and fixture-path measurements. It cannot establish the preregistered human best-fit improvement, paired interval, provider latency, actual cost, or approved rate/budget compliance; those missing gates make the fixed decision inconclusive/no-go.

### Repository gates

Coordinator-reported final checks: from `api/`, `task sqlc:generate` produced no generated diff, `task test` and `task lint` passed, `go test -json -tags=integration ./internal/auth -count=1` passed against disposable PostgreSQL 16 in 48.044 s, and adapter PostgreSQL 16 migrations/concurrent-schema checks passed in 2.663 s. From `app/`, `flutter analyze` and `flutter test` passed (106 tests). Diff check passed and the disposable database was removed. These fixture/database checks do not constitute live provider or physical-device evidence.
