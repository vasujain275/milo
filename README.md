<div align="center">
  <img src="app/assets/images/milo_appicon.png" alt="Milo app icon" width="132" />

  # Milo

  **A voice-first, self-hostable, open-source companion for SIMKL.**

  Discover what to watch, manage your library naturally, track your progress, and get recommendations shaped by your taste.
</div>

---

## Project status

The API on `main` is the fresh SIMKL foundation, and the Flutter app now opens to an instance-entry shell. SIMKL sign-in and the tracking and discovery features are still planned work, so this is not yet a usable SIMKL companion release.

The first release is planned as an **Android-first, SIMKL-only** experience. Android is the first target. Other Flutter platform runners have not been verified for this pivot. The API starts with a fresh Milo database: legacy Milo accounts and data are not migrated, and the new product does not support the old database.

The planned deployment model is **invite-only and multi-account**. One **Instance Admin** completes onboarding during deployment and can generate invite codes from the app. A standalone web admin console is deferred.

The app entry route is `/` and currently collects an instance address. Connecting to an instance and SIMKL authentication are planned for the next implementation slice. The pre-pivot source and its documentation are archived at [commit `a89d34b6dddeff5f11d468e054730e6ac9ecc113`](https://github.com/vasujain275/milo/tree/a89d34b6dddeff5f11d468e054730e6ac9ecc113) and preserved in the local `main-old` branch. This archive preserves the code and repository history; it does not mean the old database has been backed up.

The detailed implementation roadmap is in [`PIVOT_PLAN.md`](PIVOT_PLAN.md).

## Product direction

Milo is intended to be an independent client for a person's SIMKL account, with voice and touch as ways to explore and manage their library.

### First release

The first release is planned to focus on two Android episode-tracking tasks:

- Review **Next Up** and choose an episode with voice or touch.
- Mark an episode watched with voice or touch.
- Use typed input as a fallback to voice.

Speech recognition is planned to support these configurable backends:

- OpenAI `gpt-transcribe`.
- Groq Whisper Large v3 Turbo.
- An operator-configured OpenAI-compatible endpoint hosting Whisper Large v3 Turbo.

### Longer-term direction

After the Android tracking milestone, Milo is planned to grow into a voice-first discovery and library companion with a conversational assistant for discussion and personalized recommendations. The assistant will show its replies and speak them aloud. Each member will have private conversation threads saved in their Milo instance and be able to delete them.

The assistant will use an operator-configured OpenAI-compatible language model, separate from the speech-recognition provider. It may suggest changes to a member's SIMKL Watchlist or watched progress, but Milo will require the member's explicit confirmation before applying a change.

The broader product direction includes:

- Discover movies, shows, and anime through SIMKL-backed catalog and library context.
- Add and organize titles in SIMKL using natural language and direct controls.
- Review and update watched progress.
- Get personalized recommendations informed by the user's taste and SIMKL activity.
- Run a self-hosted Milo instance as open-source software.

These are product goals, not claims about the current code. The pivot plan will define the implementation slices and acceptance criteria.

## Repository

- [Source code](https://github.com/vasujain275/milo)
- [Pre-pivot source and docs (archived commit)](https://github.com/vasujain275/milo/tree/a89d34b6dddeff5f11d468e054730e6ac9ecc113)

The app icon above is retained from the existing project. Current API architecture and deployment instructions describe the SIMKL pivot foundation, not a complete SIMKL companion release.
