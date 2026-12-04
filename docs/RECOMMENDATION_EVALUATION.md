# Recommendation Evaluation — synthetic baseline and ranker v1

This document records the deterministic offline comparison for Plan 01. The corpus contains only authored synthetic data; it does not contain account histories, provider responses, or measured user outcomes. Results below were verified locally on 2026-12-05.

## Corpus and method

The versioned corpus is `api/internal/auth/testdata/recommendation_eval_v1.json`. It contains 12 scenarios, four each for movies, shows, and anime, with 20 typed candidates in fixed trending order per scenario. Authored relevance labels, explicit media-type constraints, optional runtime and genre constraints, and optional genre taste signals are included. Cases cover sparse taste, missing runtime or genre facts, genre constraints, and expected no-feasible-match scenarios. The corpus records seed 417 and synthetic generator provenance.

`TestRecommendationEvaluationCorpus` validates all 20 authored candidates and expected full-pool no-match labels, then runs the ranker twice per scenario to check determinism. For the measured comparison, both trending and ranker receive exactly the same first 12 candidates, matching the current production response cap; candidates 13–20 are not available to either measured ranking. The hard-constraint oracle and attainable-relevance ceiling are also calculated within this first-12 prefix, while the full 20-candidate pool is used only for corpus feasibility validation. The ranker applies hard constraints before soft scores. Unknown runtime or genre facts fail a requested constraint. Each returned candidate that violates or lacks a required fact counts once as a hard-constraint violation. The trending baseline retains its unfiltered input order.

Run from `api/`:

```sh
GOCACHE=/tmp/milo-go-cache go test ./internal/auth -run TestRecommendationEvaluationCorpus -count=1 -v
```

## Measured results

| Measure | Trending baseline | Ranker v1 |
|---|---:|---:|
| Top-1 relevant rate, all 12 scenarios | 0.25 | 0.00 |
| NDCG@5, all 12 scenarios | 0.346 | 0.119 |
| Hard-constraint violations | 78 | 0 |

Within the measured first-12 prefix, there were 3 no-match scenarios and 9 feasible scenarios. Of the feasible prefixes, 6 contained at least one relevant candidate: therefore the label-based top-1 ceiling was 6/12 (0.50) across the full corpus, or 6/9 (0.667) among feasible prefixes. Ranker v1 achieved 0.00 top-1 among feasible prefixes as well. The corpus separately validates expected no-match status across all 20 candidates, so that full-pool validation should not be confused with prefix feasibility.

The trending baseline is intentionally unfiltered and its relevance score can credit a label that is ineligible under that scenario's constraints, even though both methods receive identical first-12 candidates. Its relevance metrics are therefore not a constraint-aware comparison. The 78 trending violations show this mismatch; they are counted over the baseline's returned top 12. The ranker returned only eligible items and had zero violations. Treat relevance metrics as diagnostic synthetic measurements, not evidence of a user-facing quality improvement.

## Thresholds and interpretation

The Plan 01 fixture targets are at least 0.80 top-1 relevant rate, at least 0.10 absolute above the same-scenario trending baseline, zero hard-constraint violations, deterministic output, and evidence-backed reasons. Ranker v1 met the zero-violation and deterministic-output checks, but missed the relevance thresholds: its 0.00 top-1 is below 0.80 and 0.25 below the 0.25 trending baseline. The final relevance threshold is unmet. The first-12 6/12 attainable ceiling also shows that the authored labels cap the measured prefix below the 0.80 target even for a perfect ranking; the corpus cannot demonstrate that target without revised labels or scenarios.

The ranker's soft inputs are deliberately bounded: library type counts contribute at most 0.25 and optional verified genre matches at most 0.60. Production still uses the SIMKL Trending candidate pool, and no verified provider metadata source or storage rights were established for runtime, genre, or release facts. The evaluation supplies synthetic facts directly; it does not show that production can enforce metadata-dependent constraints or improve recommendations beyond trending.

## Gates and limits

Independent API gates passed for this slice: `task sqlc:generate` completed without an unexpected generated diff, `task test` passed, `task lint` passed, and the PostgreSQL integration test passed against a disposable database. No provider metadata was fetched and no live SIMKL/provider result, public release, emulator screenshot, or physical-device result is represented by these evaluation numbers.

The corpus uses authored relevance labels, not ratings, satisfaction, selections, or observed outcomes. It does not measure candidate coverage beyond the bounded trending pool, time-to-choice, or real-world usefulness. Do not infer user benefit from these fixture scores. See [the recommendations module reference](../api/docs/recommendations.md) for current production inputs and metadata fallback behavior.
