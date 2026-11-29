# SIMKL integration contract

Checked against the official SIMKL API documentation on 2026-11-28. The endpoint behavior below is the upstream contract Milo should implement. Emulator fixtures can validate Milo’s handling, but do not prove compatibility with a real SIMKL account.

## OAuth and identity

Register Milo as an AUTH V2 **Server apps & services** application because code exchange runs in the Go service and can keep a secret. Register the operator-owned HTTPS Go callback exactly. Android opens `https://simkl.com/oauth2/authorize` in a Custom Tab, then returns to Milo after the Go callback handles the provider redirect. SIMKL also permits a registered custom URI scheme for native app callbacks, but Milo's planned server callback is HTTPS. Redirect matching is exact. [Registration and AUTH V2 setup](https://api.simkl.org/api-reference/auth) · [OAuth redirect requirements](https://api.simkl.org/api-reference/oauth2-authorization-code)

PKCE S256 is mandatory for every client type. Bind a random `state` and verifier to a short-lived, single-use attempt. Validate callback `state` and the URL-decoded `iss` as exactly `https://simkl.com` on success and error callbacks. The issuer is a plain callback parameter, not a signed assertion. Exchange the code once within 10 minutes. A failed exchange can consume it. Request `media:read media:write` and check the returned `scope` as the authority. The server app secret is required for code exchange, refresh, and revocation. Rotate a compromised secret in developer settings. [AUTH V2 OAuth flow](https://api.simkl.org/api-reference/oauth2-authorization-code) · [Scopes and client secret](https://api.simkl.org/api-reference/auth)

Access tokens last 7 days. Refresh tokens last 180 days on a sliding basis and are non-rotating. Serialize refreshes for a grant because refresh replaces the access token immediately. Revoke on disconnect via `POST /oauth2/revoke`; a `200` response does not prove that a token was revoked. Keep both credentials server-side and protected. Identify users using numeric `account.id` from `GET /users/settings`; `account.type` is `free`, `pro`, or `vip`. Do not infer identity from a display name. [AUTH V2 token lifetimes, refresh and revoke](https://api.simkl.org/api-reference/oauth2-tokens) · [User settings response](https://api.simkl.org/api-reference/simkl/get-user-settings)

## Request budget

AUTH V2 daily quotas are per SIMKL account and shared among all connected V2 apps: Free 500, PRO 1,000, VIP 10,000 requests per day. Separately, the published per-second caps are 10 GET/s and 1 POST/s per `client_id` and per user token. Back off on `429`, `500`, `502`, and `503`, retrying with bounded exponential backoff. Batch supported writes. These are documented provider limits, not Milo release support guarantees. [Rate limits](https://api.simkl.org/resources/rate-limits) · [API usage rules](https://api.simkl.org/api-rules)

## Library synchronization

Read `GET /sync/activities` before fetching a library. On first sync, fetch `/sync/all-items/shows`, `/movies`, and `/anime` as needed without `date_from`, sequentially. Save the activity snapshot only after every required pull succeeds. For later syncs, compare activity timestamps and fetch only changed data with `date_from` set to the previously saved `all` timestamp. Advance the saved snapshot only after all required calls succeed. If `removed_from_list` changes, fetch current IDs with `extended=simkl_ids_only` and remove locally cached entries absent from that result. Trigger sync from user-visible events and avoid unconditional polling. [Sync guide](https://api.simkl.org/guides/sync) · [API usage rules](https://api.simkl.org/api-rules)

## Episodes and writes

For an initial watched-episode baseline, SIMKL documents `GET /sync/all-items/shows` with `extended=full`, `episode_watched_at=yes`, and `include_all_episodes=yes`. Per-episode rows include season and episode numbers and watched timestamps. Marking an episode watched uses `POST /sync/history` with the show and episode identity; verify the resulting library through a subsequent full read or `POST /sync/watched`. Treat the write response as acknowledgment, not proof of read-back convergence. [Sync guide](https://api.simkl.org/guides/sync) · [POST Add to History](https://api.simkl.org/api-reference/sync/add-to-history) · [POST Lookup watched](https://api.simkl.org/api-reference/sync/lookup-watched)

SIMKL's `/sync/all-items/{shows,anime}` response documents `next_to_watch` as a string marker or `null`; the sync guide describes the marker as the first unwatched regular episode after the last watched episode (specials excluded), and `null` as no aired episode remaining. Its example marker is `S02E04`. The `next_watch_info=yes` query flag optionally adds the response property `next_to_watch_info`, with episode title, season/episode details, and air date for a `watching` item with a next episode. The API reference says this property is included only when the flag is requested, the status is `watching`, and a next episode exists. ID-only response shapes omit next-watch data. These docs establish the marker's display role and the optional details, but do not specify a separate immutable episode ID or guarantee that the marker's string format covers every series. [Sync guide: next episode fields](https://api.simkl.org/guides/sync) · [Get all items](https://api.simkl.org/api-reference/simkl/get-all-items)

Milo's current projection exposes a TV target for a watching show when the marker parses as positive `S<n>E<n>` coordinates; marker-only responses are sufficient, while any optional season/episode values in `next_to_watch_info` must match. For anime, Milo supports only the documented flat-numbering path: a strict `E<n>` marker plus `next_to_watch_info.episode` with the same positive number and no season value. It stores this as `numbering=absolute`, `season=null`. Other marker shapes, missing anime episode details, conflicts, or a supplied anime season remain `unsupported`; Milo does not derive targets from watched counts. A provider `null` marker maps to `no_eligible_episode` for a watching row. These are deliberately narrow app policies, not stronger SIMKL guarantees. There is no episode tracking write in this slice. [Sync guide](https://api.simkl.org/guides/sync) · [Anime guide](https://api.simkl.org/guides/anime) · [Library decode and verification](../api/internal/auth/library.go:588-680)

## Evidence and open checks

Provider documented: OAuth endpoints and PKCE, exact redirect matching, scopes, settings identity, token lifetimes and refresh behavior, quotas, throttling, sync ordering and cursor semantics, deletion reconciliation, next-episode marker/details fields, anime flat episode numbering, and history writes. Milo modeled: conservative supported subsets, stale-cache presentation, and post-write read-back acceptance for the future tracking flow. No local fallback infers an episode when required SIMKL fields are absent.

Published API rules require a visible Simkl name/mark and a link to each displayed item's Simkl page, built with its stable numeric ID and slug when available. Tracker products must offer Simkl login and sync. Do not use Simkl as a generic metadata CDN. Cache user data for minutes, catalog responses for hours, and images indefinitely. Trending displays must name Simkl in the section title. The API is free for non-commercial use and commercial services below $150/month. At $150/month or more, obtain a commercial license. [SIMKL API rules](https://api.simkl.org/api-rules)

Unverified for release: live account compatibility, Milo's actual developer registration and callback configuration, and any additional distribution or commercial terms beyond the published API rules. Local fixtures model responses and failure controls. They do not establish compatibility with a real SIMKL account.

## Official references

- [AUTH V2 OAuth flow](https://api.simkl.org/api-reference/oauth2-authorization-code)
- [Authentication setup](https://api.simkl.org/api-reference/auth)
- [Tokens, refresh and revocation](https://api.simkl.org/api-reference/oauth2-tokens)
- [User settings](https://api.simkl.org/api-reference/simkl/get-user-settings)
- [Rate limits](https://api.simkl.org/resources/rate-limits)
- [Sync guide](https://api.simkl.org/guides/sync)
- [Anime guide](https://api.simkl.org/guides/anime)
- [SIMKL API rules](https://api.simkl.org/api-rules)
- [POST Add to History](https://api.simkl.org/api-reference/sync/add-to-history)
- [GET Lookup watched](https://api.simkl.org/api-reference/sync/lookup-watched)
