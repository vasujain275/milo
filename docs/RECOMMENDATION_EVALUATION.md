# Recommendation Evaluation — synthetic baseline and ranker fixtures

This document records offline comparisons for Plan 01. Both corpora contain authored synthetic data only. They contain no account histories, provider responses, or measured user outcomes. Results below were reproduced locally on 2026-12-05.

## V1 corpus and method

The historical v1 corpus is `api/internal/auth/testdata/recommendation_eval_v1.json`. It has 12 scenarios, four each for movies, shows, and anime, and 20 typed candidates in fixed trending order per scenario. It includes authored relevance labels, hard media-type constraints, optional runtime and genre constraints, and optional genre taste signals. Cases cover sparse taste, missing runtime or genre facts, genre constraints, and expected no-feasible-match scenarios. The corpus records seed 417 and synthetic generator provenance. The v1 corpus and its original evaluator remain unchanged.

`TestRecommendationEvaluationCorpus` validates all 20 authored candidates and expected full-pool no-match labels, then runs the ranker twice per scenario to check determinism. Both measured methods receive exactly the same first 12 candidates, matching the current production response cap. Candidates 13–20 do not enter the measured comparison. The ranker applies hard constraints before soft scores, and unknown runtime or genre facts fail a requested constraint. The raw trending baseline retains its unfiltered input order. Its hard-constraint violations are counted among the 144 returned candidates, 12 per scenario.

## V2 corpus and method

The separately versioned corpus is `api/internal/auth/testdata/recommendation_eval_v2.json`, SHA-256 `f9c519c744f65355b3ef8d22d4e8ef818e5a272625c5f87578ea2eb0713c2677`. It contains 12 scenarios, four per media type, and 20 candidates per scenario. Ten first-12 pools have feasible candidates and two cold-start scenarios expect abstention. Candidate facts, zero-based trending positions, and graded judgments are distinct. Grades 1–3 carry rationales; candidates omitted from judgments receive grade 0. Labels were authored from synthetic viewer briefs, explicit preferences, candidate facts, and hard constraints without consulting ranking scores. The fixture author checked typed identity, judgment references, constraint compliance of judged candidates, trend positions, and abstention agreement with first-12 feasibility.

`TestRecommendationEvaluationCorpusV2` runs both methods against the identical first 12 candidates and repeats ranking to check determinism. It also reports an unfiltered trending baseline and a diagnostic constraint-filtered trending baseline. The filtered baseline removes candidates that violate the scenario's hard constraints while preserving trending order. Constraint violations count returned candidates that violate or lack a required fact, once per candidate. Their rate denominator is the total number of returned candidates for each method. Abstentions and empty results count as zero for unconditional top-1 and NDCG@5. Feasible-case top-1 is reported separately and does not replace the all-scenario acceptance measure.

The v3 holdout is `api/internal/auth/testdata/recommendation_eval_v3.json`, SHA-256 `fc5c9604bca80b9000d46361c1d10f23a3fbf3c904f8ed3c869fda9d325daa1a`. It has 21 scenarios, seven per media type, and 20 candidates per scenario. Labels were authored independently of ranker outputs from viewer briefs, hard constraints, declared taste, and candidate facts. For requests that accept any item satisfying the stated constraints and give no taste signal, eligible candidates receive equal relevance grades. When a brief states a preference, labels reflect only that stated preference and verified candidate facts. A feasible scenario can have no relevant candidate when no candidate has verified evidence matching its stated soft preference. A no-match scenario means no candidate is feasible in the active first 12 feed candidates; candidates 13–20 are outside this decision. Before any aggregate scores were emitted, structural validation corrected only `anime-open-06`'s no-match and abstention expectations: none of its first 12 candidates met the verified genre and runtime constraints, and completion status was unknown. After unblinding, the scoring inputs (candidate facts and order, briefs, constraints, taste signals, and judgments) remained identical; only provenance wording was clarified. Final verification checked the frozen corpus digest and evaluator structure, including first-12 feasibility and abstention expectations.

The evaluator compares raw trending, constraint-filtered trending, and the ranker over the same first 12 candidates. This is the bounded discovery pool used by the active feed. No-match cases count as abstentions and contribute zero to unconditional relevance and NDCG. Feasible cases with no relevant candidate also contribute zero. The label oracle ceiling is reported separately to show when a corpus itself cannot meet the absolute top-1 threshold.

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

## Thresholds and interpretation

Plan 01's fixture thresholds are at least 0.80 all-scenario top-1 relevant rate and at least 0.10 absolute improvement over the same-scenario raw trending baseline, plus zero hard-constraint violations, deterministic output, and evidence-backed reasons. V2 ranker clears the improvement threshold by 0.583 (0.750 minus 0.167), and records zero hard-constraint violations with deterministic output. It misses the absolute top-1 threshold by 0.050. The feasible-only rate of 0.900 does not replace the required unconditional result. The fixture quality threshold is therefore unmet.

V1's attainable first-12 relevance ceiling was only 0.500. V2 raises that ceiling to 0.833, so the absolute target is attainable from its labels, but the ranker did not attain it. V3's ceiling is 0.571, so this holdout cannot pass the 0.80 absolute threshold even with a perfect ordering. The ranker clears the required 0.10 lift over raw trending on v3 by 0.238, but its absolute result is bounded by the fixture's candidate coverage. The thresholds and frozen labels were not adjusted to improve results. These corpora describe synthetic tests and do not establish user-facing recommendation quality.

Production still uses the bounded SIMKL Trending candidate pool and consent-aware library counts. No provider metadata source or storage rights were verified for runtime, genre, or release facts. V2 and v3 supply synthetic facts directly and do not show that production can enforce metadata-dependent constraints or improve suggestions beyond trending. The documented fallback keeps catalog enrichment fixture-only and serves existing trending candidates without unverified enrichment.

## Human side-by-side protocol

An opt-in follow-up can compare personalized suggestions with the existing trending baseline. For each participant, use the same stated viewing intent and hard constraints for both sets, show the sets in randomized order, and ask which set they would actually watch. Obtain consent before using library signals, explain what account data informs the personalized set, and do not record raw library items or free-text preference details in evaluation telemetry. Record only the assigned anonymous session, randomized presentation order, set selection, and optional response time. Report aggregate counts and medians with sample sizes. Participation and results are not part of this offline evaluation; no participants were recruited and no human comparison was run.

## Gates and limits

The v1, v2, and v3 comparisons are synthetic and offline. They do not measure provider-cache hit or fallback rates, live provider behavior, time-to-choice, satisfaction, or human selections. Those measures are unavailable without a separately consented live evaluation. The opt-in human side-by-side protocol above has not been run. No emulator or physical-device evidence is represented by these scores.

For this slice, `task sqlc:generate` completed without an unexpected generated diff, `task test` passed, `task lint` passed, and the tagged auth integration test passed against a disposable PostgreSQL database. The ordinary `task test` run skipped its separate PostgreSQL schema test because it had no database URL; the tagged integration run exercised the disposable database. No provider metadata was fetched, no deployment or public release occurred, and no live SIMKL/provider or physical-device verification is represented.

The corpora use authored relevance labels, not ratings, satisfaction, selections, or observed outcomes. They measure only the supplied bounded candidate pools. Do not infer real-world usefulness from these fixture scores. See [the recommendations module reference](../api/docs/recommendations.md) for current production inputs and metadata fallback behavior.
