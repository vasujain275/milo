<div align="center">
  <img src="app/assets/images/milo_appicon.png" alt="Milo app icon" width="132" />

  # Milo

  **A self-hosted Android companion for SIMKL.**
</div>

---

## Start here

Recommendations have an opt-in shared ranker, disabled by default. With it enabled, eligible solo feedback and consented Taste Memory genre preferences can influence ordering; conversation can additionally use private SIMKL ratings only with separate per-turn library consent and a fresh projection. Tonight POST has a separate bounded hard-control contract and synthetic evaluation. The shared flag defaults off and is configurable; GET/chat rollout remains held pending a separate gate because those routes do not accept request-local hard controls. See [the recommendation evaluation](docs/RECOMMENDATION_EVALUATION.md) and [the API reference](api/docs/recommendations.md).

v0.6.0 includes **Loved it**, **Not for me**, and **Not tonight** controls on Discover, Chat, and Tonight cards. **Not for me** offers fixed reasons; **Not tonight** is temporary. Feedback is tied to the signed-in owner’s emitted card, and transient or ambiguous failures can be retried with the same request ID; terminal 4xx responses cannot. Authenticated feedback read, revise, and delete endpoints are available; deletion removes the active reason while retaining an idempotency receipt until the parent impression expires. The latest eligible unexpired solo **Not for me** action suppresses that exact typed title. **Loved it** can give candidates one bounded boost when their current verified feed genres overlap. This uses no Taste Memory or SIMKL writes and makes no provider fetch. Discover and Chat feedback require the shared ranker flag (default off); per-turn library consent separately gates library and rating signals. Solo Tonight applies feedback, while Together does not. See the [feedback/API contract](api/docs/recommendations.md).

v0.6.0 also correlates incremental SIMKL `last_watched_at` and `user_rated_at` events to a uniquely matching prior solo recommendation card. Watched is recorded separately from rating sentiment; ratings are stored only as positive, neutral, or negative bands. Provider timestamps remain transient sync inputs, and attribution commits or rolls back with the library projection and cursor. Fixed all-surface counts over currently unexpired cards, feedback, and outcomes are logged every five minutes and at graceful shutdown; they do not include owner/title IDs or measure client views. See [recommendation outcome details](api/docs/recommendations.md#incremental-provider-outcome-correlation-and-aggregates) and [schema version 23](api/docs/schema.md).

Tonight’s Pick is available from the signed-in Discover screen. Choose Surprise me, Movie, Series, or Anime, then optionally set a time or episode count and opt in to saved Taste Memory for that request. The result explains its fit, offers up to two alternatives, and opens the existing typed title-details screen. **Pick again** submits a new request; **Try again** retries the current request. A ready result can be refined with **Shorter**, **Less scary**, or **More like this**. These choices use only verified movie runtimes and genre labels. Less scary excludes a known Horror label and does not assert intensity. Together mode adds an optional 2–12 viewer count, hard content-limit choices, and a soft preference for one supported genre. It remains one signed-in account request, with no co-viewer identities or library data. Raw prompt text is excluded from stored controls and responses; the [contract](docs/TONIGHTS_PICK_CONTRACT.md) describes the persisted 30-day structured controls. General mood interpretation and persistent group sessions remain future work. Movie runtime is verified and episode runtime is not, so a time or episode limit can return no fit. See the [Discover product notes](docs/DISCOVER_SURFACE.md), [API reference](api/docs/recommendations.md), and [Tonight’s Pick contract](docs/TONIGHTS_PICK_CONTRACT.md).

v0.7.0 extends saved conversations with an optional exact-title discussion context and a separate one-turn spoiler permission. **Find one thing to watch** requires per-turn library consent and a fresh account library snapshot, then checks the shared SIMKL Trending cache, including its bounded stale fallback. It excludes titles already in that library, active exact-title **Not for me** feedback, and any exactly resolved discussion target. It returns at most one card, with a fixed reason only when a requested verified genre or eligible saved genre like supports the pick. Taste Memory is a separate opt-in. See the [conversation guide](app/README.md), [API contract](api/docs/conversation.md), [Android release guide](docs/ANDROID_RELEASE.md), and [GitHub Releases](https://github.com/vasujain275/milo/releases).

- [Host the backend, install Milo, and test it on Android](docs/manual-testing-scenarios.md)
- [Backend hosting, HTTPS, and SIMKL operator setup](infra/README.md)
- [Development toolchain and test commands](docs/DEVELOPMENT.md)

## App screenshots

Setup and screenshots marked “fixture” use synthetic data. The other signed-in screenshots come from a disposable live SIMKL account. Invite codes and account identifiers are excluded.

### Setup and access

<table>
  <tr>
    <td align="center"><a href="docs/images/screenshots/welcome.webp"><img src="docs/images/screenshots/welcome.webp" width="190" alt="Milo welcome screen with cinematic artwork and a Connect to Milo button" /></a><br /><strong>Connect to Milo</strong><br /><sub>Start with the instance you host.</sub></td>
    <td align="center"><a href="docs/images/screenshots/instance-connect.webp"><img src="docs/images/screenshots/instance-connect.webp" width="190" alt="Your Milo server dialog with a blank instance URL field" /></a><br /><strong>Connect to your server</strong><br /><sub>Enter the hosted HTTPS address.</sub></td>
    <td align="center"><a href="docs/images/screenshots/instance-setup.webp"><img src="docs/images/screenshots/instance-setup.webp" width="190" alt="Set up Milo dialog with an empty setup credential field" /></a><br /><strong>First-time setup</strong><br /><sub>Create the first admin account.</sub></td>
    <td align="center"><a href="docs/images/screenshots/member-access-settings.webp"><img src="docs/images/screenshots/member-access-settings.webp" width="190" alt="Member access with a centered Generate invite button above the empty members and invites lists" /></a><br /><strong>Member access · fixture</strong><br /><sub>Create a one-time invitation.</sub></td>
  </tr>
</table>

### Discover

<table>
  <tr>
    <td align="center"><a href="docs/images/screenshots/discovery-trending.webp"><img src="docs/images/screenshots/discovery-trending.webp" width="190" alt="SIMKL Trending screen with cinematic movie and television posters" /></a><br /><strong>Trending</strong><br /><sub>Shared SIMKL charts across movies and shows.</sub></td>
    <td align="center"><a href="docs/images/screenshots/recommendations-personalized.webp"><img src="docs/images/screenshots/recommendations-personalized.webp" width="190" alt="Recommendations tab showing title rows and an info icon" /></a><br /><strong>Recommendations · fixture</strong><br /><sub>Browse account-aware picks from SIMKL charts.</sub></td>
    <td align="center"><a href="docs/images/screenshots/recommendation-source.webp"><img src="docs/images/screenshots/recommendation-source.webp" width="190" alt="Recommendation sources dialog showing when charts were updated and the library last synced" /></a><br /><strong>Recommendation sources · fixture</strong><br /><sub>Tap the info icon to see chart and library freshness.</sub></td>
    <td align="center"><a href="docs/images/screenshots/recommendation-explanation.webp"><img src="docs/images/screenshots/recommendation-explanation.webp" width="190" alt="Recommendation preview explains a match from one completed or currently watching show" /></a><br /><strong>Why this pick?</strong><br /><sub>Open a recommendation to see its library match reason.</sub></td>
  </tr>
</table>

### Library tabs

<table>
  <tr>
    <td align="center"><a href="docs/images/screenshots/library-movies.webp"><img src="docs/images/screenshots/library-movies.webp" width="190" alt="Live SIMKL account library with Movies selected" /></a><br /><strong>Movies</strong><br /><sub>Browse the synced movie collection.</sub></td>
    <td align="center"><a href="docs/images/screenshots/library-tv-shows.webp"><img src="docs/images/screenshots/library-tv-shows.webp" width="190" alt="Live SIMKL account library with TV shows selected" /></a><br /><strong>TV shows</strong><br /><sub>Browse shows and their watch status.</sub></td>
    <td align="center"><a href="docs/images/screenshots/library-anime.webp"><img src="docs/images/screenshots/library-anime.webp" width="190" alt="Live SIMKL account library with anime selected" /></a><br /><strong>Anime</strong><br /><sub>Browse synced anime titles.</sub></td>
  </tr>
</table>

### Search and tracking

<table>
  <tr>
    <td align="center"><a href="docs/images/screenshots/simkl-search.webp"><img src="docs/images/screenshots/simkl-search.webp" width="190" alt="Live SIMKL Arrival search results with titles, years, artwork, and catalog IDs" /></a><br /><strong>Search SIMKL</strong><br /><sub>Compare same-name results by year and artwork.</sub></td>
    <td align="center"><a href="docs/images/screenshots/title-compact-preview.webp"><img src="docs/images/screenshots/title-compact-preview.webp" width="190" alt="Compact Whalefall title preview with an option to open details" /></a><br /><strong>Compact title preview</strong><br /><sub>Open details from a discovery card.</sub></td>
    <td align="center"><a href="docs/images/screenshots/title-details.webp"><img src="docs/images/screenshots/title-details.webp" width="190" alt="The Rings of Power title details with artwork, synopsis, metadata, and list actions" /></a><br /><strong>Title details</strong><br /><sub>Review a show before choosing a list status.</sub></td>
    <td align="center"><a href="docs/images/screenshots/next-up-episode.webp"><img src="docs/images/screenshots/next-up-episode.webp" width="190" alt="Next Up screen from a live SIMKL account showing an episode to track" /></a><br /><strong>Next Up</strong><br /><sub>Review the exact next episode before tracking.</sub></td>
  </tr>
  <tr>
    <td align="center"><a href="docs/images/screenshots/status-confirmation.webp"><img src="docs/images/screenshots/status-confirmation.webp" width="190" alt="Confirmation dialog for Arrival, changing SIMKL status to Plan to watch" /></a><br /><strong>Confirm a change</strong><br /><sub>Review Arrival and the exact status before writing.</sub></td>
    <td align="center"><a href="docs/images/screenshots/status-simkl-verified.webp"><img src="docs/images/screenshots/status-simkl-verified.webp" width="190" alt="Arrival details showing SIMKL verified Plan to watch status" /></a><br /><strong>SIMKL verified</strong><br /><sub>Live account read-back confirmed the saved status.</sub></td>
  </tr>
</table>

### AI and voice

<table>
  <tr>
    <td align="center"><a href="docs/images/screenshots/ai-conversation.webp"><img src="docs/images/screenshots/ai-conversation.webp" width="190" alt="Live Milo conversation with movie suggestions, a Whalefall title card, and read-reply control" /></a><br /><strong>Conversation</strong><br /><sub>Get suggestions with title cards and read a reply aloud.</sub></td>
    <td align="center"><a href="docs/images/screenshots/ai-title-preview.webp"><img src="docs/images/screenshots/ai-title-preview.webp" width="190" alt="Compact Whalefall preview with an AI suggestion and a title-details action" /></a><br /><strong>AI title preview</strong><br /><sub>Review the suggestion before opening title actions.</sub></td>
    <td align="center"><a href="docs/images/screenshots/saved-conversations.webp"><img src="docs/images/screenshots/saved-conversations.webp" width="190" alt="Saved Milo conversations with dates and turn counts" /></a><br /><strong>Saved conversations</strong><br /><sub>Return to earlier chats.</sub></td>
  </tr>
  <tr>
    <td align="center"><a href="docs/images/screenshots/ai-watchlist-proposal.webp"><img src="docs/images/screenshots/ai-watchlist-proposal.webp" width="190" alt="Whalefall Watchlist action card with explicit Confirm and Cancel controls" /></a><br /><strong>Review an AI proposal</strong><br /><sub>Inspect a pending Watchlist change; this live capture stops before confirmation.</sub></td>
    <td align="center"><a href="docs/images/screenshots/voice-title-preview.webp"><img src="docs/images/screenshots/voice-title-preview.webp" width="190" alt="Compact TV show preview with a Title details action after a fixture voice follow-up" /></a><br /><strong>Voice title preview · fixture</strong><br /><sub>Refine a suggestion by voice and preview the result.</sub></td>
    <td align="center"><a href="docs/images/screenshots/ai-episode-review.webp"><img src="docs/images/screenshots/ai-episode-review.webp" width="190" alt="Historical episode proposal mockup with spoken-confirmation guidance and Confirm and Cancel buttons; spoken confirmation is no longer supported" /></a><br /><strong>Earlier voice-confirmation mockup · historical fixture</strong><br /><sub>Current commands and saved-thread proposals require selecting their explicit confirmation control.</sub></td>
  </tr>
</table>

#### Conversation · fixture

<table>
  <tr>
    <td align="center"><a href="docs/images/screenshots/conversation-discussion-options.webp"><img src="docs/images/screenshots/conversation-discussion-options.webp" width="190" alt="Conversation options with an exact title discussion target and one-turn spoiler permission" /></a><br /><strong>Title discussion options</strong><br /><sub>Set an exact title and one-turn spoiler choice.</sub></td>
    <td align="center"><a href="docs/images/screenshots/conversation-discussion-unknown.webp"><img src="docs/images/screenshots/conversation-discussion-unknown.webp" width="190" alt="Conversation finds a matching title and asks the viewer to confirm their progress" /></a><br /><strong>Unknown viewing progress</strong><br /><sub>Confirm where you stopped before discussing a title.</sub></td>
    <td align="center"><a href="docs/images/screenshots/conversation-next-pick.webp"><img src="docs/images/screenshots/conversation-next-pick.webp" width="190" alt="Conversation offers one evidence-grounded title card for Find one thing to watch" /></a><br /><strong>One thing to watch</strong><br /><sub>Get one card with its fixed match reason.</sub></td>
    <td align="center"><a href="docs/images/screenshots/conversation-next-pick-uncertain.webp"><img src="docs/images/screenshots/conversation-next-pick-uncertain.webp" width="190" alt="Conversation explains that available evidence is insufficient to choose a title" /></a><br /><strong>Insufficient evidence</strong><br /><sub>See when the available signals cannot support a pick.</sub></td>
  </tr>
</table>

These synthetic fixture captures illustrate the exact-title discussion and model-free one-card flow. See the [conversation guide](docs/CHAT_EXPERIENCE.md) and [Android verification notes](docs/ANDROID_RELEASE.md) for behavior and local evidence limits.

### Commands and episode tracking

<table>
  <tr>
    <td align="center"><a href="docs/images/screenshots/commands.webp"><img src="docs/images/screenshots/commands.webp" width="190" alt="Commands screen with typed input and push-to-talk controls" /></a><br /><strong>Commands</strong><br /><sub>Type a request or use push-to-talk.</sub></td>
    <td align="center"><a href="docs/images/screenshots/voice-next-up.webp"><img src="docs/images/screenshots/voice-next-up.webp" width="190" alt="Live Next Up screen after voice transcription recognized What is next" /></a><br /><strong>Voice command</strong><br /><sub>Live emulator transcription recognized “What is next?” and opened Next Up.</sub></td>
  </tr>
  <tr>
    <td align="center"><a href="docs/images/screenshots/episode-confirmation.webp"><img src="docs/images/screenshots/episode-confirmation.webp" width="190" alt="Confirm watched for Breaking Bad season 2 episode 4, Down" /></a><br /><strong>Review an episode action</strong><br /><sub>Confirm Breaking Bad S2E4, “Down,” before tracking.</sub></td>
    <td align="center"><a href="docs/images/screenshots/episode-verified.webp"><img src="docs/images/screenshots/episode-verified.webp" width="190" alt="Breaking Bad season 2 episode 4 confirmed watched on SIMKL" /></a><br /><strong>Verified on SIMKL</strong><br /><sub>Live write/read-back confirmed the exact episode.</sub></td>
  </tr>
</table>

Tap an image to open the full-size capture.

## Project status

The active branch implements a SIMKL-backed Go API and Flutter Android client. It supports instance setup, SIMKL sign-in, invite-only member access, a personal cached library, Next Up, shared SIMKL Trending charts, account-aware recommendations, Tonight’s Pick from Discover, typed and touch episode commands, optional push-to-talk, and saved model-assisted conversations with exact, confirmed Watchlist and episode proposals. Tonight’s Pick offers bounded choices, optional per-request use of consented Taste Memory, a reasoned pick with up to two alternatives, retry, typed title details, and supported refinement choices. Shorter requires verified movie runtimes. Less scary excludes candidates labeled Horror and states that intensity is unknown. More like this prefers verified genre overlap. Together mode provides an optional viewer count, hard content-limit choices, and a soft genre preference for one request. Its shared time limit does not collect co-viewer accounts or data. General mood interpretation and persistent group sessions remain future work. Movie runtime is verified; episode runtime is not. The shared recommendation ranker is disabled by default. When enabled, it can use eligible solo feedback and opted-in saved genre preferences. Solo Tonight also uses eligible direct feedback, while Together does not. Incremental library refresh correlates eligible SIMKL watched and rating events to prior solo recommendation cards; rating sentiment is stored in three bands. Fixed aggregate logs include current unexpired cards, feedback, and outcomes, not client views or conversion rates. Conversation can use private SIMKL ratings only with separate per-turn library consent and a fresh rating projection. The shared flag defaults off and can be enabled; GET/chat do not accept request-local hard controls and require separate rollout evaluation. Tonight POST has its own bounded control contract. See [the recommendation evaluation](docs/RECOMMENDATION_EVALUATION.md).

Automatic library refresh is foreground-only and paced by the verified SIMKL account type: 30 minutes for Free or unknown, 15 minutes for PRO, and 5 minutes for VIP, measured from the latest success or attempt. When eligible, it checks `/sync/activities` once and fetches item details only for changed records; it does not repeat the settings lookup. A retry window suppresses repeated probes, and the last successful library snapshot stays available during provider outages. Library and Next Up read from PostgreSQL without contacting SIMKL. Discovery and Recommendations share one public chart cache across accounts, revalidated after an hour with a stale fallback for up to 24 hours. All four screens use the local Milo session and membership to authorize cached reads. Sign-out, expiry, or local revocation blocks further reads. SIMKL remains the quota authority; these intervals pace requests and are not a local daily quota guarantee. Speech and conversation are disabled by default, and a watched update still requires confirmation of the exact episode; uncertain writes use verification before retry.

GitHub Actions builds releases with a signed Android APK and a versioned multi-architecture API image on GHCR. Stable versions such as `v0.3.0` are marked latest, while suffixed versions publish as prereleases. Operators host their own instances. See [`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md), [`infra/README.md`](infra/README.md), and [`docs/ANDROID_RELEASE.md`](docs/ANDROID_RELEASE.md) for setup and test procedures.

Local verification covered production Compose startup and restart, fresh database setup, preservation of legacy data, and installation and launch of the signed x86 Android APK. Android fixtures verified invite enrollment, separate admin and member libraries, exact TV and anime episode updates, and member revocation. The compatible-model fixture also verified a simulated voice follow-up, the matching title preview and details, and confirmed Watchlist and episode updates with provider read-back. A separate headless Android session with a disposable live account verified SIMKL OAuth, Library, Discovery, Recommendations, Search, a status update, and an episode write with SIMKL read-back. A live headless Android session also showed assistant replies and title previews, and synthetic audio through the virtual microphone was transcribed as “What is next?” before opening Next Up. Physical Android devices have not been tested for this change.

The API uses a fresh SIMKL schema. Legacy Milo accounts and data are not migrated into it. The old source is archived at [commit `a89d34b6dddeff5f11d468e054730e6ac9ecc113`](https://github.com/vasujain275/milo/tree/a89d34b6dddeff5f11d468e054730e6ac9ecc113) and retained in the local `main-old` branch; that archive is code/history, not a database backup. The SIMKL and legacy PostgreSQL volumes are separate.

## Product direction

The current milestone is an Android-first SIMKL client for personal library review, public SIMKL Trending charts, explainable account-aware chart recommendations with bounded card feedback capture, explicitly confirmed episode tracking, and private model-assisted conversation. Conversational proposals use server-validated exact targets, expire, and require explicit confirmation before an existing durable operation can write. With Taste memory enabled, saved-thread chat can also offer a short list of recognized preference statements for confirmation before saving. See [`PIVOT_PLAN.md`](PIVOT_PLAN.md) for implementation status and acceptance criteria.

## Repository

- [Source code](https://github.com/vasujain275/milo)
- [Android development and setup](docs/DEVELOPMENT.md)
- [SIMKL operator and deployment setup](infra/README.md)
- [Local Android candidate procedure](docs/ANDROID_RELEASE.md)
- [API module documentation](api/docs/README.md)
- [Archived pre-pivot source](https://github.com/vasujain275/milo/tree/a89d34b6dddeff5f11d468e054730e6ac9ecc113)

The app icon and bundled fonts have independent notices; see [`NOTICE`](NOTICE) and [`LICENSE`](LICENSE).
