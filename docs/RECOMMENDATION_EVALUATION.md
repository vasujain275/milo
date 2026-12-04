# Recommendation Evaluation — synthetic baseline

This document records the offline baseline for Plan 01, slice 0.1. It provides a reproducible comparison fixture for later ranking changes. The corpus contains only authored synthetic data and does not contain account histories, provider responses, or measured user outcomes.

## Corpus and method

The versioned corpus is `api/internal/auth/testdata/recommendation_eval_v1.json`. It contains 12 scenarios, with four each for movies, shows, and anime. Each scenario has 20 typed candidates in fixed trending order, authored relevant IDs, explicit media-type constraints, optional runtime and genre constraints, and optional taste signals. Cases include sparse taste, missing runtime or genre metadata, genre constraints, and no feasible match. The corpus records seed 417 and synthetic generator provenance.

`TestRecommendationEvaluationCorpus` validates the scenario counts, candidate ordering and type, relevance IDs, taste signal bounds, required edge-case coverage, and no-match consistency. It runs the current deterministic recommendation ranker twice per scenario and compares its output with the trending order. Both receive the same first 12 candidates, matching the production recommendation response cap. Required unknown runtime or genre facts fail eligibility. Each returned candidate that fails a known constraint or lacks a required fact counts once as a hard-constraint violation.

Run from `api/`:

```sh
GOCACHE=/tmp/milo-go-cache go test ./internal/auth -run TestRecommendationEvaluationCorpus -count=1 -v
```

## Baseline result

Verified locally on 2026-12-05 with the command above:

| Measure | Trending baseline | Current ranker |
|---|---:|---:|
| Top-1 relevant rate | 0.25 | 0.25 |
| NDCG@5 | 0.346 | 0.346 |
| Hard-constraint violations | n/a | 78 |
| Reason/evidence agreement | n/a | n/a |

The 78 violations are summed over the current ranker's returned results across all scenarios. The legacy ranking response does not apply the fixture's runtime or genre constraints, so the trending comparison does not have a constraint-aware violation measure. Neither path currently returns structured evidence references, so reason/evidence agreement cannot yet be measured.

## Limits

These scores describe only the synthetic fixture. They do not establish recommendation quality for real users or a live SIMKL/provider catalog. The current ranker uses the existing bounded trending candidates, so this baseline does not measure retrieval beyond trending. The corpus labels are authored test relevance, not ratings, satisfaction, or observed selections. Time-to-choice and satisfaction are not measured. No live-provider or physical-device verification was performed for this evaluation.

API gates passed for this slice: `task sqlc:generate` completed without an unexpected generated diff, `GOCACHE=/tmp/milo-go-cache task test` passed, and `task lint` passed. PostgreSQL integration tests were skipped because no disposable test database URL was configured. This slice does not change database paths.

Plan 01's eventual fixture targets are at least 0.80 top-1 relevant rate, at least 0.10 absolute above the same-scenario trending baseline, zero hard-constraint violations, deterministic output, and evidence-backed reasons. The current baseline does not meet these future ranking targets.
