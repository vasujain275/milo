# Recommendation Evaluation — synthetic suites and bounded-feed diagnostics

This document records offline comparisons for Plan 01. The versioned v1–v3 suites use authored synthetic candidates and are retained as historical comparisons; they contain no account histories or measured user outcomes. A separately labeled diagnostic below runs the current parser and ranker against one public SIMKL feed snapshot and frozen authored briefs. It contains no account data and is not a live endpoint or human-quality test. Results below were reproduced locally on 2026-12-05.

## V1 corpus and method

The historical v1 corpus is `api/internal/auth/testdata/recommendation_eval_v1.json`. It has 12 scenarios, four each for movies, shows, and anime, and 20 typed candidates in fixed trending order per scenario. It includes authored relevance labels, hard media-type constraints, optional runtime and genre constraints, and optional genre taste signals. Cases cover sparse taste, missing runtime or genre facts, genre constraints, and expected no-feasible-match scenarios. The corpus records seed 417 and synthetic generator provenance. The v1 corpus and its original evaluator remain unchanged.

`TestRecommendationEvaluationCorpus` validates all 20 authored candidates and expected full-pool no-match labels, then runs the ranker twice per scenario to check determinism. Both historical methods receive exactly the same first 12 candidates. Candidates 13–20 do not enter this historical comparison. The ranker applies hard constraints before soft scores, and unknown runtime or genre facts fail a requested constraint. The raw trending baseline retains its unfiltered input order. Its hard-constraint violations are counted among the 144 returned candidates, 12 per scenario.

## V2 corpus and method

The separately versioned corpus is `api/internal/auth/testdata/recommendation_eval_v2.json`, SHA-256 `f9c519c744f65355b3ef8d22d4e8ef818e5a272625c5f87578ea2eb0713c2677`. It contains 12 scenarios, four per media type, and 20 candidates per scenario. Ten first-12 pools have feasible candidates and two cold-start scenarios expect abstention. Candidate facts, zero-based trending positions, and graded judgments are distinct. Grades 1–3 carry rationales; candidates omitted from judgments receive grade 0. Labels were authored from synthetic viewer briefs, explicit preferences, candidate facts, and hard constraints without consulting ranking scores. The fixture author checked typed identity, judgment references, constraint compliance of judged candidates, trend positions, and abstention agreement with first-12 feasibility.

`TestRecommendationEvaluationCorpusV2` runs both historical methods against the identical first 12 candidates and repeats ranking to check determinism. It also reports an unfiltered trending baseline and a diagnostic constraint-filtered trending baseline. The filtered baseline removes candidates that violate the scenario's hard constraints while preserving trending order. Constraint violations count returned candidates that violate or lack a required fact, once per candidate. Their rate denominator is the total number of returned candidates for each method. Abstentions and empty results count as zero for unconditional top-1 and NDCG@5. Feasible-case top-1 is reported separately and does not replace the all-scenario acceptance measure.

The v3 holdout is `api/internal/auth/testdata/recommendation_eval_v3.json`, SHA-256 `fc5c9604bca80b9000d46361c1d10f23a3fbf3c904f8ed3c869fda9d325daa1a`. It has 21 scenarios, seven per media type, and 20 candidates per scenario. Labels were authored independently of ranker outputs from viewer briefs, hard constraints, declared taste, and candidate facts. For requests that accept any item satisfying the stated constraints and give no taste signal, eligible candidates receive equal relevance grades. When a brief states a preference, labels reflect only that stated preference and verified candidate facts. A feasible scenario can have no relevant candidate when no candidate has verified evidence matching its stated soft preference. A no-match scenario means no candidate is feasible in the active first 12 feed candidates; candidates 13–20 are outside this decision. Before any aggregate scores were emitted, structural validation corrected only `anime-open-06`'s no-match and abstention expectations: none of its first 12 candidates met the verified genre and runtime constraints, and completion status was unknown. After unblinding, the scoring inputs (candidate facts and order, briefs, constraints, taste signals, and judgments) remained identical; only provenance wording was clarified. Final verification checked the frozen corpus digest and evaluator structure, including first-12 feasibility and abstention expectations.

The historical evaluators compare raw trending, constraint-filtered trending, and the ranker over the same first 12 candidates. The current opt-in implementation can rank from up to 100 cached candidates per media type, while its response remains capped at 12. No-match cases count as abstentions and contribute zero to unconditional relevance and NDCG. Feasible cases with no relevant candidate also contribute zero. The label oracle ceiling is reported separately to show when a corpus itself cannot meet the absolute top-1 threshold.

Run all versioned comparisons from `api/`:

```sh
GOCACHE=/tmp/milo-go-cache go test ./internal/auth -run '^TestRecommendationEvaluationCorpus' -count=1 -v
```

## Measured results

V1 preserves the historical result:

| Measure | Raw trending | Ranker v1 |
|---|---:|---:|
| Top-1 relevant rate, all 12 scenarios | 0.250 | 0.000 |
| NDCG@5, all 12 scenarios | 0.346 | 0.119 |
| Hard-constraint violations | 78 | 0 |

Within the measured v1 first-12 prefix, 3 scenarios had no feasible candidate and 9 were feasible. Six feasible prefixes contained a relevant candidate. The attainable top-1 ceiling was 6/12 (0.500) across all scenarios, or 6/9 (0.667) among feasible prefixes. Ranker v1 top-1 was 0/9 among feasible prefixes. Raw trending returned 144 candidates and had 78 violations. The historical v1 evaluator reports counts but does not record the ranker output denominator, so no v1 ranker violation rate is inferred here. The full 20-candidate pool is used only for the corpus feasibility validation.

V2 results from the same first-12 comparison:

| Measure | Raw trending | Constraint-filtered trending | Ranker |
|---|---:|---:|---:|
| Top-1 relevant rate, all 12 scenarios | 0.167 | 0.417 | 0.750 |
| NDCG@5, all 12 scenarios | 0.398 | 0.496 | 0.594 |
| Hard-constraint violations among returned candidates | 63/144 (0.438) | 0/81 (0.000) | 0/81 (0.000) |

V2 has 10 feasible first-12 scenarios, all with at least one relevant candidate. The label-based attainable top-1 ceiling is 10/12 (0.833) across all scenarios. Ranker top-1 is 9/12 (0.750) overall and 9/10 (0.900) among feasible scenarios. It returns no candidates in the two expected abstention cases, for 2/12 empty results and 2/2 expected abstentions correctly predicted. Candidate coverage is 10/12 (0.833).

The sole feasible v2 top-1 miss is a cold-start movie scenario with a runtime-only hard constraint. The top trending title meets that constraint and remains first under the ranker's stable tie order. The authored labels favor later comedies, but the brief supplies no comedy or other preference signal. This case does not provide a basis for inventing a preference or changing the frozen labels.

There are three v2 scenarios without taste signals. On that cold-start subset, raw trending top-1/NDCG@5 is 0.000/0.115 and ranker is 0.000/0.171. Two of three scenarios expect abstention, and the ranker predicts both. These are unconditional subset rates, so abstentions count as zero top-1 and NDCG.

V3 was authored as a fresh holdout with the relevance policy above:

| Measure | Raw trending | Constraint-filtered trending | Ranker |
|---|---:|---:|---:|
| Top-1 relevant rate, all 21 scenarios | 0.333 | 0.381 | 0.571 |
| NDCG@5, all 21 scenarios | 0.307 | 0.412 | 0.571 |
| Hard-constraint violations among returned candidates | 154/252 (0.611) | 0/98 (0.000) | 0/98 (0.000) |

V3 has 17 feasible first-12 scenarios, while 12/21 contain at least one relevant candidate in the measured pool. The oracle ceiling is therefore 12/21 (0.571). Ranker top-1 is 12/21 overall and 12/17 (0.706) among feasible scenarios. It returns no candidates in all four expected abstention cases, for 4/21 empty results and 4/4 expected abstentions correctly predicted. The nine no-taste scenarios have raw trending top-1/NDCG@5 of 0.444/0.383 and ranker rates of 0.556/0.556; four expect abstention, and all four are predicted. Abstentions count as zero in these unconditional cold-start rates.

## Wider V3 evaluation and one-snapshot feed diagnostic

The historical v1–v3 tables above remain unchanged. `TestRecommendationEvaluationCorpusV3WidePool` is a repeatable, separate comparison over the existing authored v3 briefs and a 20-candidate pool; it supplements, and does not replace, the historical first-12 result. Its top-1 relevant rate is 17/21 (0.810) for the ranker versus 7/21 (0.333) for raw trending, a 0.476 lift. The ranker records zero hard-constraint violations among 152 returned candidates. The cold-start subset is 6/9 for the ranker. Item, score, evidence, and reason replay is deterministic. Separate genre-only/no-count cases verify that positive-weight taste produces matching genre evidence and its reason, while absent or nonmatching taste produces neither. Reproduce from `api/` with `go test ./internal/auth -run '^TestRecommendationEvaluationCorpusV3WidePool$' -count=1 -v`. These are still synthetic authored judgments, not observed user choices.

The live-feed diagnostic uses the public combined SIMKL snapshot with `Last-Modified: 2026-12-05 07:32:02 UTC` and SHA-256 `c9e790dffa12146bfe3299a496ddf53aeb0154b4bd883b0e348f62cc79264941`. It uses the exact production decoder, metadata parsers, and ranker through an external Go test overlay; the scraped feed and authored briefs are not part of the repository. Twenty-one frozen briefs (seven per media type) were authored before candidate inspection. For each type, the first 20 valid unique rows in provider order were selected, then presented alphabetically to the labeler with ranker scores hidden. The corrected results are:

| Candidate cap per type | Raw trending top-1 | Ranker top-1 relevant | Source-order first hard-feasible | Label oracle top-1 ceiling | Ranker hard violations | Deterministic |
|---:|---:|---:|---:|---:|---:|---|
| 12 | 5/21 (0.238) | 14/21 (0.667) | 10/21 (0.476) | 14/21 (0.667) | 0 | Yes |
| 20 | 5/21 (0.238) | 15/21 (0.714) | 11/21 (0.524) | 15/21 (0.714) | 0 | Yes |
| 100 | 5/21 (0.238) | 18/21 (0.857) | 14/21 (0.667) | 18/21 (0.857) | 0 | Yes |

The label oracle is computed within each cap's pool. The 100-candidate result mechanically applies the same frozen constraint/taste rules to rows 21–100; briefs and relevance judgments were not revised. The first-20 label/feasibility predicate had zero mismatches. Genre matching does not canonicalize synonyms or punctuation (for example, `Science Fiction` versus `Science-Fiction`); that source-vocabulary issue is a separate follow-up and did not change these scores. These offline runs inject request-local hard constraints directly into `rankCandidates`; GET/chat adapters still do not accept those controls. Saved genre preferences are now wired into the opt-in ranker, and conversation can derive bounded signals from the private rating projection only with taste consent, per-turn library consent, and a fresh projection. This diagnostic does not establish end-to-end hard-control behavior for GET/chat, repeated-feed performance, or user satisfaction. It does not represent authenticated accounts.

The synthetic 20-candidate test and the live-feed 100-candidate diagnostic clear the numeric 0.80 top-1 mark within their respective evaluation scopes; the live-feed 12- and 20-candidate results do not. The public-feed result is one snapshot with request-local constraints injected directly into the ranker. Saved genres and separately consented fresh conversation ratings reach the opt-in GET/chat ranker, but GET/chat do not accept request-local hard controls. The authenticated Tonight POST route has a separate bounded hard-control contract, evaluated independently below. A further untouched source snapshot is a useful follow-up, and the human side-by-side protocol below is optional and unrun; neither is a reported outcome here.

Plan 03 Slice 3.2 adds a separate six-brief synthetic evaluation of the authenticated Tonight ranking path. It compares unconditional top-1 relevance of raw trending (1/6), hard-filtered trending (2/6), and Tonight (4/6). The denominator includes all six briefs, including the two expected abstentions. Both expected abstentions were observed. No returned card violated the tested hard facts (0/6 returned cards, counting four featured picks and two alternatives). Deterministic reasons and evidence, typed identities and ties, freshness, and absence of input mutation are also checked. Reproduce from `api/` with `go test ./internal/auth -run '^TestTonightOfflineEvaluation$' -count=1 -v`. This authored diagnostic is separate from the Plan 01 v1–v3 and public-feed measurements. It does not measure user choices or recommendation quality in live SIMKL data ([`tonight_evaluation_test.go:9-28`](../api/internal/auth/tonight_evaluation_test.go:9), [`tonight_evaluation_test.go:29-74`](../api/internal/auth/tonight_evaluation_test.go:29), [`tonight_evaluation_test.go:78-180`](../api/internal/auth/tonight_evaluation_test.go:78)).

Authenticated PostgreSQL route tests separately cover provider unavailability without partial rows, a successful retry followed by exact persisted `no_fit` replay, stale-cache fallback, and Together prompt provenance without raw prompt storage or Taste Memory writes ([`tonight_integration_test.go:76-160`](../api/internal/auth/tonight_integration_test.go:76), [`tonight_integration_test.go:162-209`](../api/internal/auth/tonight_integration_test.go:162)). The group test confirms structured Together/viewer controls persist. It does not store the raw group prompt.

## Thresholds and interpretation

Plan 01's fixture thresholds are at least 0.80 all-scenario top-1 relevant rate and at least 0.10 absolute improvement over the same-scenario raw trending baseline, plus zero hard-constraint violations, deterministic output, and evidence-backed reasons. V2 ranker clears the improvement threshold by 0.583 (0.750 minus 0.167), and records zero hard-constraint violations with deterministic output. It misses the absolute top-1 threshold by 0.050. The feasible-only rate of 0.900 does not replace the required unconditional result. V2 therefore misses the fixture quality threshold.

V1's historical first-12 attainable relevance ceiling was only 0.500. V2 raises that ceiling to 0.833, so the absolute target is attainable from its labels, but the ranker did not attain it. V3's historical first-12 ceiling is 0.571, so this holdout cannot pass the 0.80 absolute threshold even with a perfect ordering. The ranker clears the required 0.10 lift over raw trending on v3 by 0.238, but its absolute result is bounded by the fixture's candidate coverage. The thresholds and frozen labels were not adjusted to improve results. These corpora describe synthetic tests and do not establish user-facing recommendation quality.

Production uses the bounded SIMKL Trending candidate pool and consent-aware library counts. Runtime, genres, and year are available as private facts from the existing feed; no detail endpoint or durable metadata storage is used. V2 and v3 supply synthetic facts directly, while the one-snapshot diagnostic shows parser/ranker behavior against one observed feed only. GET/chat adapters still do not accept request-local hard constraints, so that diagnostic does not show that production GET/chat can enforce them. Authenticated Tonight POST has a separate bounded hard-control contract tested in the six-brief diagnostic above. The current opt-in adapters also use saved genres and, for consented fresh conversation turns, private rating signals; this does not establish improved user choices. See the [catalog source decision](RECOMMENDATION_CATALOG.md) for the narrow process-cache and attribution scope.

## Human side-by-side protocol

An opt-in follow-up can compare personalized suggestions with the existing trending baseline. For each participant, use the same stated viewing intent and hard constraints for both sets, show the sets in randomized order, and ask which set they would actually watch. Obtain consent before using library signals, explain what account data informs the personalized set, and do not record raw library items or free-text preference details in evaluation telemetry. Record only the assigned anonymous session, randomized presentation order, set selection, and optional response time. Report aggregate counts and medians with sample sizes. Participation and results are not part of this offline evaluation; no participants were recruited and no human comparison was run.

## Gates and limits

The v1, v2, and v3 comparisons are synthetic and offline. They do not measure provider-cache hit or fallback rates, live provider behavior, time-to-choice, satisfaction, or human selections. Those measures are unavailable without a separately consented live evaluation. The opt-in human side-by-side protocol above has not been run. No emulator or physical-device evidence is represented by these scores.

Historical implementation-gate record for the earlier fixture-only slice: `task sqlc:generate` completed without an unexpected generated diff, `task test` passed, `task lint` passed, and the tagged auth integration test passed against a disposable PostgreSQL database. That ordinary `task test` run skipped its separate PostgreSQL schema test because it had no database URL; the tagged integration run exercised the disposable database. The separate diagnostic in this document did inspect one public feed snapshot, but used no authenticated accounts and was not a deployed endpoint run. No deployment or public release is represented here.

The authored corpora use relevance judgments, not ratings, satisfaction, selections, or observed outcomes. The public-feed diagnostic is one snapshot with authored briefs and injected request-local signals; it does not measure real user outcomes. Do not infer sustained or real-world usefulness from these results. See [the recommendations module reference](../api/docs/recommendations.md) for current production inputs and metadata behavior.

## Response telemetry and rollout readiness

The API records one process-local aggregate for each successful Recommendations GET. Every five minutes it logs fixed cohort counts for `legacy_unobserved`, `shared_memory_off`, and `shared_memory_on`. These counts cover successful responses, responses with cards, empty responses, compatible saved-genre retrievals, enabled retrievals with no compatible preferences, and cards with fixed like/avoid reason keys. Separately, it logs retained all-surface counts under `AllRecommendationSurfaces` for currently unexpired cards, direct feedback, watched outcomes, and positive/neutral/negative rating bands. The latter aggregate runs every five minutes and at graceful shutdown with a three-second query deadline. These fixed counts contain no account or candidate IDs, preference text, event timestamps, or per-request records. The outcome counters describe currently retained rows with a maximum 30-day card lifetime; they are not five-minute event counts, client impressions, item selections, conversions, or recommendation-quality measures. Watched and rating bands are attributable provider events, not ratings of the recommendation itself. Neither aggregate is a human comparison or evidence of real-world quality. Conversation is not included. See the [provider outcome contract](../api/docs/recommendations.md#incremental-provider-outcome-correlation-and-aggregates).

On graceful shutdown, the API stops accepting requests and emits any pending aggregate window. `window_seconds` reports the elapsed interval rounded up to the next whole second, with a minimum of one second. Unexpected process termination can still lose the in-memory window. `RECOMMENDATION_RANKER_ENABLED` defaults off and is configurable. GET/chat rollout remains held pending its separate gate because those routes do not accept request-local hard controls; the historical evaluations do not meet that gate. Authenticated Tonight POST now has its own bounded hard-control contract, and its synthetic evaluation and route tests cover that path. This does not change the GET/chat gate or establish a user-quality result. The Plan 03 Slice 3.1 local compatible-model Android fixture run is documented in [app/README.md](../app/README.md). No live SIMKL behavior, public release, or physical-device behavior is established by that run.
