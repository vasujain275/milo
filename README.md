<div align="center">
  <img src="app/assets/images/milo_appicon.png" alt="Milo app icon" width="132" />

  # Milo

  **A self-hosted Android companion for SIMKL.**
</div>

---

## Start here

- [Host the backend, install Milo, and test it on Android](docs/manual-testing-scenarios.md)
- [Backend hosting, HTTPS, and SIMKL operator setup](infra/README.md)
- [Development toolchain and test commands](docs/DEVELOPMENT.md)

## Project status

The active branch implements a SIMKL-backed Go API and Flutter Android client. The app supports instance setup, SIMKL sign-in, invite-only member access, a personal cached library, Next Up, SIMKL's shared Trending charts, account-aware chart recommendations, typed and touch episode commands, optional push-to-talk transcription, and saved model-assisted conversations with exact, confirmed Watchlist and episode proposals. Trending shows the same public charts to every account; Recommendations rank those bounded candidates using the signed-in account's completed and currently watching title counts, with a visible reason and cold-start fallback. Speech and conversation are disabled by default on an instance; typing and ordinary tracking remain available. A watched update still requires confirmation of the exact episode; uncertain writes use verification before retry.

Milo’s SIMKL release candidates are built by GitHub Actions. The workflow attaches the signed Android APK to a GitHub prerelease and publishes the versioned API image to GHCR. Operators host their own instances. The full `infra/acceptance.sh` run passed on 2026-12-01 using synthetic local fixtures; both model-disabled and compatible-model Android profiles passed, and 56 emulator screenshots were reviewed. This does not establish live SIMKL or hosted provider compatibility or physical-device behavior. Start with [`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md), [`infra/README.md`](infra/README.md), and [`docs/ANDROID_RELEASE.md`](docs/ANDROID_RELEASE.md) for local setup and evidence scope.

The API uses a fresh SIMKL schema. Legacy Milo accounts and data are not migrated into it. The old source is archived at [commit `a89d34b6dddeff5f11d468e054730e6ac9ecc113`](https://github.com/vasujain275/milo/tree/a89d34b6dddeff5f11d468e054730e6ac9ecc113) and retained in the local `main-old` branch; that archive is code/history, not a database backup. The SIMKL and legacy PostgreSQL volumes are separate.

## Product direction

The current milestone is an Android-first SIMKL client for personal library review, public SIMKL Trending charts, explainable account-aware chart recommendations, explicitly confirmed episode tracking, and private model-assisted conversation. Conversational proposals use server-validated exact targets, expire, and require explicit confirmation before an existing durable operation can write. See [`PIVOT_PLAN.md`](PIVOT_PLAN.md) for implementation status and acceptance criteria.

## Repository

- [Source code](https://github.com/vasujain275/milo)
- [Android development and setup](docs/DEVELOPMENT.md)
- [SIMKL operator and deployment setup](infra/README.md)
- [Local Android candidate procedure](docs/ANDROID_RELEASE.md)
- [API module documentation](api/docs/README.md)
- [Archived pre-pivot source](https://github.com/vasujain275/milo/tree/a89d34b6dddeff5f11d468e054730e6ac9ecc113)

The app icon and bundled fonts have independent notices; see [`NOTICE`](NOTICE) and [`LICENSE`](LICENSE).
