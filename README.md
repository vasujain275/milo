<div align="center">
  <img src="app/assets/images/milo_appicon.png" alt="Milo app icon" width="132" />

  # Milo

  **A self-hosted Android companion for SIMKL.**
</div>

---

## Project status

The active branch implements a SIMKL-backed Go API and Flutter Android client. The app supports instance setup, SIMKL sign-in, invite-only member access, a personal cached library, Next Up, SIMKL's shared Trending charts, account-aware chart recommendations, typed and touch episode commands, and optional push-to-talk transcription. Trending shows the same public charts to every account; Recommendations rank those bounded candidates using the signed-in account's completed and currently watching title counts, with a visible reason and cold-start fallback. Speech is disabled by default and typed commands remain available. A watched update still requires confirmation of the exact episode; uncertain writes use verification before retry.

This repository is preparing a local Android release candidate. It is not a public release or hosted service, and no public publishing workflow is active. The full `infra/acceptance.sh` run passed on 2026-11-30 using synthetic local fixtures; this does not establish live SIMKL or hosted provider compatibility. Start with [`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md), [`infra/README.md`](infra/README.md), and [`docs/ANDROID_RELEASE.md`](docs/ANDROID_RELEASE.md) for local setup and evidence scope.

The API uses a fresh SIMKL schema. Legacy Milo accounts and data are not migrated into it. The old source is archived at [commit `a89d34b6dddeff5f11d468e054730e6ac9ecc113`](https://github.com/vasujain275/milo/tree/a89d34b6dddeff5f11d468e054730e6ac9ecc113) and retained in the local `main-old` branch; that archive is code/history, not a database backup. The SIMKL and legacy PostgreSQL volumes are separate.

## Product direction

The current milestone is an Android-first SIMKL client for personal library review, public SIMKL Trending charts, explainable account-aware chart recommendations, and explicitly confirmed episode tracking. Discovery and Recommendations open titles through the existing details and Watchlist path. Conversational discovery and model-proposed actions are not part of the active runtime. See [`PIVOT_PLAN.md`](PIVOT_PLAN.md) for implementation status and acceptance criteria.

## Repository

- [Source code](https://github.com/vasujain275/milo)
- [Android development and setup](docs/DEVELOPMENT.md)
- [SIMKL operator and deployment setup](infra/README.md)
- [Local Android candidate procedure](docs/ANDROID_RELEASE.md)
- [API module documentation](api/docs/README.md)
- [Archived pre-pivot source](https://github.com/vasujain275/milo/tree/a89d34b6dddeff5f11d468e054730e6ac9ecc113)

The app icon and bundled fonts have independent notices; see [`NOTICE`](NOTICE) and [`LICENSE`](LICENSE).
