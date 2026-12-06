# Archived API documentation

Feature-module documentation from the pre-pivot runtime was removed from the active `api/docs/` index because those modules no longer exist in this branch. Historical implementation details remain available at [archived commit `a89d34b6dddeff5f11d468e054730e6ac9ecc113`](https://github.com/vasujain275/milo/tree/a89d34b6dddeff5f11d468e054730e6ac9ecc113).

Current docs describe only integrated code. When a feature returns, add its code and documentation together and update [`README.md`](README.md)'s module map.


## Taste Memory Plan 02 slice 2.1

- `docs/ARCHITECTURE.md`, `docs/API_IMPLEMENTATION.md`, `api/docs/conversation.md`, and `api/docs/recommendations.md` previously stated that adapters did not use durable taste signals. The current ranker adapters use bounded consented saved genres; conversation may additionally use private rating-derived genre signals only with taste consent, separate per-turn library consent, and a fresh projection (`api/internal/auth/recommendations.go:428-452`, `api/internal/auth/conversation.go:141-149`, `api/internal/auth/conversation.go:361-418`). The separate Tonight POST now accepts bounded request-local hard controls and has focused synthetic and PostgreSQL coverage. The shared flag remains off for GET/chat because those adapters do not accept request-local hard controls.
- `docs/SCHEMA.md` and `api/docs/library.md` previously stopped at schema v16; migrations 17/18 now add private rating projection state and constrained explicit/corrected genre hard avoids (`api/internal/adapters/postgres/migrations/00017_simkl_library_ratings.sql:1-19`, `00018_taste_hard_avoid.sql:1-18`).
