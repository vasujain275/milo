# Commands — deterministic episode intent resolution

> The auth package maps a small English text grammar to exact, eligible Next Up episodes. It gives the user a short-lived confirmation before linking the selected episode to the durable watched-operation flow. These routes are active in the integrated API and do not use speech recognition or an LLM.

## 1. Overview

`POST /api/v1/commands/resolve` parses a text command and consults the signed-in account's cached library projection. It never discovers episodes from arbitrary provider data. A candidate must be a watching show or anime with a ready next-watch coordinate, and the snapshot must be fresh, clean, and outside any active retry window ([`commands.go:72-115`](../internal/auth/commands.go:72), [`commands.go:392-429`](../internal/auth/commands.go:392)).

Next Up requests may carry an optional `scope: {type, id}` to keep resolution within the series from which the command was opened. Scope identifies a show or anime by its canonical SIMKL ID and is distinct from `context`, which identifies one exact episode coordinate. If the scoped item has no ready next episode, the response is `stale` without a target; resolution never falls back to another series. Without scope, Next Up remains global ([`commands.go:94-115`](../internal/auth/commands.go:94), [`commands.go:496-508`](../internal/auth/commands.go:496)).

The resolver can return the first Next Up target, a bounded list of choices, a confirmation prompt for one exact target, or a safe business state. A confirmation expires after two minutes. Confirming it rechecks the projection and links the exact coordinate to the existing durable episode operation before provider I/O. Repeated confirmation verifies the linked operation rather than issuing a second submit ([`commands.go:16-17`](../internal/auth/commands.go:16), [`commands.go:188-309`](../internal/auth/commands.go:188), [`commands.go:354-365`](../internal/auth/commands.go:354)).

`POST /api/v1/commands/cancel` can cancel a matching pending confirmation. It cannot undo a claimed watched operation. The Flutter client displays the series title and episode coordinate before confirmation, and uses the shared watched-operation status and recovery UI ([`commands.go:311-352`](../internal/auth/commands.go:311), [`commands_screen.dart:329-375`](../../app/lib/features/commands/presentation/commands_screen.dart:329)).

## Instruction contract status

`/commands/resolve` parses with `parseCommand` first, then dispatches the resulting closed intent through PocketFlow. This graph wraps the existing deterministic resolver; it does not use a model to interpret commands, and the AI capability gate does not block supported deterministic commands. Confirmation and cancellation continue through the existing exact-target/session-bound lifecycle. Transcription still returns text only ([`commands.go:71-96`](../internal/auth/commands.go:71), [`commands.go:98-180`](../internal/auth/commands.go:98), [`instruction_router.go:31-87`](../internal/auth/instruction_router.go:31), [`speech.go:64-120`](../internal/auth/speech.go:64)).

Voice capture sends audio to `/commands/transcribe`; that endpoint returns transcript text only. The Commands screen routes the transcript, together with its current explicit episode context and series scope, through the same `/commands/resolve` path as typed input. A recognized command may create the usual exact-target confirmation prompt. A spoken `yes` is still resolved as text and never calls `/commands/confirm`; the prompt remains active for the user to select **Confirm watched**. Typed `yes` retains the existing local behavior only while that exact live prompt is active. Empty or noisy transcripts and spoken `yes` produce no watched write ([`speech.go:64-120`](../internal/auth/speech.go:64), [`commands.go:188-309`](../internal/auth/commands.go:188), [`commands_screen.dart:340-407`](../../app/lib/features/commands/presentation/commands_screen.dart:340), [`widget_test.dart:2540-2643`](../../app/test/widget_test.dart:2540)).

## 2. Files

| File | Lines | Purpose |
|---|---:|---|
| `api/internal/auth/commands.go` | 511 | Parses commands, resolves current exact targets, prunes expired confirmations, and hands claimed confirmations to watched-episode processing. |
| `api/internal/auth/instruction_router.go` | 135 | Runs the typed command intent through one named PocketFlow branch; it does not parse text or perform command writes. |
| `api/internal/auth/instruction_router_test.go` | 75 | Covers closed intent dispatch, capability gating, cancellation, and invalid/mismatched dispatch results. |
| `api/internal/auth/commands_test.go` | 57 | Covers supported and rejected parser inputs and coordinate-only target selection. |
| `api/internal/auth/commands_integration_test.go` | 131 | Covers scoped Next Up and no-fallback behavior, expired-confirmation pruning, pending cancellation, session/account isolation, concurrent confirmation, and single provider submission. |
| `api/internal/adapters/postgres/migrations/00007_command_confirmations.sql` | 37 | Adds the confirmation table and advances the schema marker from version 6 to 7. |
| `api/cmd/api.go` | 89 | Registers resolve, confirm, and cancel endpoints. |
| `app/lib/features/commands/data/command_repository.dart` | 117 | Maps API states and exact target DTOs to Flutter command models, including Next Up scope. |
| `app/lib/features/commands/presentation/commands_screen.dart` | 381 | Provides text entry, choices, visible confirmation, cancellation, and watched-operation result handling. |

## 3. Key flows

### Resolve

1. The body is `{text, context?, scope?, selection?}`. Text must be non-empty and at most 512 bytes. Malformed text returns HTTP 400 `invalid_command`; unsupported or cancellation phrases return HTTP 200 business states without creating a confirmation ([`commands.go:72-90`](../internal/auth/commands.go:72)).
2. Actionable commands require an authenticated library session. The resolver loads ready watching targets and requires `projection_dirty = false`, a successful sync no older than 30 minutes, and no future `retry_at`; otherwise it returns `stale` before evaluating scope ([`commands.go:86-105`](../internal/auth/commands.go:86), [`commands.go:391-404`](../internal/auth/commands.go:391)).
3. For Next Up, an optional `scope` is validated as a canonical show/anime SIMKL ID, then narrows by media type and ID; invalid scope returns HTTP 400 `invalid_command`. Other command intents ignore `scope`. `context` and `selection` are matched against exact type, ID, numbering, season, and episode number; title is checked when supplied. Ambiguity returns up to five choices. One candidate is stored as a pending, session/account-bound confirmation expiring in two minutes ([`commands.go:106-119`](../internal/auth/commands.go:106), [`commands.go:496-508`](../internal/auth/commands.go:496), [`00007_command_confirmations.sql:6-30`](../internal/adapters/postgres/migrations/00007_command_confirmations.sql:6)).

```text
Client -> resolve {text, context?, scope?, selection?}
        -> deterministic parser -> fresh ready projection
        -> global or scoped next_up / choose / unsupported / stale
        -> one exact target: save two-minute confirmation -> confirm + target
```

### Confirm

1. `{confirmation_id}` must be a canonical UUID. Lookup is scoped to the authenticated Milo session-token hash and SIMKL user ID. Unknown, expired, or no-longer-current pending confirmations return `stale` as HTTP 200 ([`commands.go:188-247`](../internal/auth/commands.go:188)).
2. A pending confirmation must still match a fresh ready target. In a database transaction, the handler inserts or finds the durable operation by account and exact coordinate, then marks the confirmation claimed with that operation ID. After the transaction commits, only a newly inserted operation is submitted; an existing or previously claimed operation is verified ([`commands.go:248-309`](../internal/auth/commands.go:248), [`commands.go:354-365`](../internal/auth/commands.go:354)).
3. The result uses the existing watched-episode response and recovery behavior. See [`episodes.md`](./episodes.md) for provider proof, retry, and projection behavior.

```text
Client -> confirm {confirmation_id}
       -> session/account lookup -> expiry + fresh exact-target check
       -> transaction: create/find durable operation + claim confirmation
       -> new operation: submit; existing operation: verify
       <- watched-episode result
```

The client handles bare `yes` locally only while a live prompt is visible; without one, it displays feedback and makes no request. Cancel, Back, replacing a pending draft, or session change clears local confirmation state. Where an ID is pending, Cancel/Back or draft replacement attempts the authenticated cancel endpoint; route departure triggers best-effort cancellation. A typed cancellation phrase returns `canceled` without provider I/O ([`commands_screen.dart:95-116`](../../app/lib/features/commands/presentation/commands_screen.dart:95), [`commands_screen.dart:120-141`](../../app/lib/features/commands/presentation/commands_screen.dart:120), [`commands_screen.dart:261-264`](../../app/lib/features/commands/presentation/commands_screen.dart:261), [`instance_api.dart:261-271`](../../app/lib/features/instance/data/instance_api.dart:261)).

## 4. Key types

| Type | Fields | Meaning |
|---|---|---|
| `commandTarget` | `type`, `id`, `numbering`, `season`, `number`, `title` | Exact target; `title` is the series title. Show coordinates use season numbering; anime coordinates use absolute numbering ([`commands.go:19-26`](../internal/auth/commands.go:19)). |
| `commandRequest` | `text`, `context`, `scope`, `selection` | Text plus optional exact displayed episode context, series scope for Next Up, and/or selected choice. Scope contains only media `type` and canonical SIMKL `id` ([`commands.go:28-39`](../internal/auth/commands.go:28), [`commands.go:496-508`](../internal/auth/commands.go:496)). |
| `commandResponse` | `state`, `choices`, `target`, `confirmation_id`, `expires_at` | Resolve business state and optional choices or target confirmation ([`commands.go:34-40`](../internal/auth/commands.go:34)). |
| `commandConfirmationRequest` | `confirmation_id` | UUID submitted to confirm or cancel ([`commands.go:42-44`](../internal/auth/commands.go:42)). |
| `commandConfirmationLifetime`, `commandSnapshotFreshness` | 2 minutes, 30 minutes | Maximum confirmation lifetime and maximum age of the last successful library snapshot ([`commands.go:16-17`](../internal/auth/commands.go:16)). |

Resolve states are `next_up`, `choose`, `confirm`, `unsupported`, `canceled`, and `stale`. These business results use HTTP 200; malformed request bodies use HTTP 400, auth errors use the standard session responses, and local command processing failures use HTTP 503 `command_unavailable` ([`commands.go:65-79`](../internal/auth/commands.go:65), [`commands.go:188-223`](../internal/auth/commands.go:188), [`commands.go:311-351`](../internal/auth/commands.go:311)). Confirm returns the watched-episode operation response. The router exposes all three POST routes ([`api.go:61-63`](../cmd/api.go:61)).

For example, a resolve request can include the exact current context or an exact offered selection:

```json
{
  "text": "Mark this episode watched",
  "context": {
    "type": "show",
    "id": "123",
    "numbering": "season",
    "season": 2,
    "number": 7
  }
}
```

A `choose` response contains `choices`; a unique match returns a `confirm` response with a series-title `target`, `confirmation_id`, and `expires_at`. Both confirm and cancel accept `{"confirmation_id":"<uuid>"}`. A target includes `title` in responses, while context/selection coordinates sent by the app omit it ([`command_repository.dart:25-35`](../../app/lib/features/commands/data/command_repository.dart:25)).

For scoped Next Up, send `scope` independently of episode-level `context`, for example `{"text":"What's next?","scope":{"type":"show","id":"123"}}`. This prevents a stale or completed source series from silently resolving to a different global Next Up item.

The implemented grammar accepts:

- Next Up: `What's next?`, `What is next?`, `What's next up?`, `What is next up?`, `What comes next?`
- Current episode: `Mark this episode watched`, `Mark it watched`, `Watch this episode`, `Mark that episode watched`
- Series title: `Mark <series title> watched` or `Set <series title> as watched`
- Exact show coordinate: `Mark <series title> S2E7 watched` (also `Set`, optional `as`, and zero-padded coordinates)
- Exact anime coordinate: `Mark <series title> E403 watched` (also `Set` and optional `as`)
- Cancellation: `Cancel`, `Cancel that`, `Never mind`, `Nevermind`, `Stop`

Matching ignores case, surrounding/repeated whitespace, and `?`, `!`, `.`, and normalizes curly apostrophes. Negation patterns and unmatched text are `unsupported`; bare `yes` is not an API command. Explicit coordinates and titles must identify eligible current projection entries; they do not bypass readiness or freshness checks ([`commands.go:62-63`](../internal/auth/commands.go:62), [`commands.go:407-447`](../internal/auth/commands.go:407)).

## 5. Function reference

### `api/internal/auth/commands.go`

| Function | Signature | What it does | Errors / result | Called by |
|---|---|---|---|---|
| `(*Handler).ResolveCommand` | `(w http.ResponseWriter, r *http.Request)` | Parses text, loads current account targets, and returns a business state or persists a pending confirmation. | 400 `invalid_command`; standard library-session auth errors; 503 `command_unavailable`; business outcomes are JSON 200. | Router `POST /commands/resolve`. |
| `(*Handler).ConfirmCommand` | `(w http.ResponseWriter, r *http.Request)` | Scopes the confirmation to session/account, revalidates a pending target, atomically links a durable operation, then submits once or verifies. | 400 `invalid_confirmation`; standard auth errors; 503 command failure; episode errors use watched-operation errors; stale is JSON 200. | Router `POST /commands/confirm`. |
| `(*Handler).CancelCommand` | `(w http.ResponseWriter, r *http.Request)` | Cancels a matching pending, unexpired confirmation. | 400 `invalid_confirmation`; standard auth errors; 503 `command_unavailable`; `canceled` or `stale` JSON 200. | Router `POST /commands/cancel`. |
| `(*Handler).finishCommandConfirmation` | `(r *http.Request, userID int64, target commandTarget, operationID uuid.UUID, writeIfNew bool, access string) (watchedEpisodeResponse, int, error)` | Calls the shared durable episode processor, choosing `submit` only for a newly created operation and `verify` otherwise. | Propagates watched-operation status and error. | `ConfirmCommand`. |
| `loadCommandTargets` | `(ctx context.Context, tx *sql.Tx, userID int64, now time.Time) ([]commandTarget, bool, error)` | Loads valid ready targets only when snapshot freshness gates pass. | Returns freshness separately; propagates SQL errors. | Resolve and confirm handlers. |
| `parseCommand` | `(text string) (commandIntent, string, *commandCoordinate)` | Parses exact phrases, title, and optional coordinate; unrecognized or rejected input is unsupported. | No error return. | `ResolveCommand`. |
| `normalizeCommandText` | `(value string) string` | Normalizes case, punctuation, apostrophe, and whitespace for matching. | No error. | Parser and title matching. |
| `findCommandTarget` | `(items []commandTarget, wanted commandTarget) (commandTarget, bool)` | Matches type, ID, numbering, season, and episode number; also matches title when supplied. | No error. | Resolve and confirm handlers. |
| `sameCommandSeason` | `(a, b *int) bool` | Compares nullable season coordinates. | No error. | `findCommandTarget`, resolver. |
| `boundedCommandChoices` | `(items []commandTarget) []commandTarget` | Caps returned choices at five. | No error. | `ResolveCommand`. |
| `targetIntID` | `(id string) int64` | Converts canonical projection IDs to database integers. | Parse error is ignored because IDs originate from validated projection rows. | Resolve and confirmation processing. |

### `api/internal/auth/instruction_router.go`

| Function | Signature | What it does | Errors / result | Called by |
|---|---|---|---|---|
| `runInstructionRoute` | `(ctx context.Context, route instructionRoute, capability bool, dispatch func(context.Context, instructionIntent) (instructionDispatchResult[T], error)) (T, error)` | Validates context and the closed intent, applies the model capability check only when the route requires it, then runs a request-scoped PocketFlow flow with one named branch per allowed intent. | Returns context, disabled-capability, missing-state, invalid-branch, or dispatch errors; each node is configured for one attempt. | `Handler.ResolveCommand`; `Handler.runConversation`. |
| `newInstructionNode` | `(run func(*pocketflow.PfContext, *instructionRunState[T]) (string, error)) *pocketflow.Node` | Wraps one graph step with request-state lookup and context checks. | Returns node-state/action errors or the wrapped step error. | `runInstructionRoute`. |

## 6. Dependencies

- Migration 00007 adds `simkl_command_confirmations`, with session-token hash, SIMKL account, exact episode coordinate, `pending`/`claimed`/`canceled` state, optional linked operation, expiry, and an expiry index ([`00007_command_confirmations.sql:6-30`](../internal/adapters/postgres/migrations/00007_command_confirmations.sql:6)).
- Existing library session validation, ready projection, and `processEpisodeOperation` from [`episodes.md`](./episodes.md); provider I/O is owned by the durable operation flow.
- Flutter command repository and screen; choice and contextual targets are sent as exact coordinates ([`command_repository.dart:25-35`](../../app/lib/features/commands/data/command_repository.dart:25), [`instance_api.dart:261-271`](../../app/lib/features/instance/data/instance_api.dart:261)).
- This route uses PocketFlow for typed dispatch only. It has no LLM call; speech transcription remains a separate text-only route. Direct SIMKL writes still require the existing confirmation and durable operation flow.

## 7. Gotchas & design decisions

- **The grammar is deliberately narrow.** Do not infer that other natural language or synonyms work ([`commands.go:407-440`](../internal/auth/commands.go:407)).
- **Ambiguity requires a choice.** Up to five choices are returned with series title and exact episode coordinates; a selected coordinate is checked again against the current eligible targets ([`commands.go:121-167`](../internal/auth/commands.go:121), [`commands.go:449-455`](../internal/auth/commands.go:449)).
- **Freshness gates resolve and pending confirm.** Projection dirtiness, missing/older-than-30-minute sync, or active `retry_at` makes a target unusable. Confirmation repeats the fresh exact-target check ([`commands.go:367-404`](../internal/auth/commands.go:367), [`commands.go:234-247`](../internal/auth/commands.go:234)).
- **Scope preserves Next Up source context.** Scoped requests require a canonical show/anime ID, match only that item's ready target, and return `stale` when there is none. They do not fall back globally; exact episode `context` remains a separate coordinate filter ([`commands.go:94-115`](../internal/auth/commands.go:94), [`commands.go:496-508`](../internal/auth/commands.go:496)).
- **Confirmation is bound to session and account.** A UUID from another Milo session or SIMKL account is reported as `stale` ([`commands.go:199-223`](../internal/auth/commands.go:199), [`00007_command_confirmations.sql:6-8`](../internal/adapters/postgres/migrations/00007_command_confirmations.sql:6)).
- **Cancel only affects pending confirmation.** The conditional update requires matching session/account, `pending`, and unexpired status; a claimed operation cannot be undone through this route ([`commands.go:333-351`](../internal/auth/commands.go:333)).
- **The claim links one durable operation before provider I/O.** Concurrent or repeated confirmation uses the account-and-coordinate operation record; only a newly inserted operation is submitted, while existing operations are verified ([`commands.go:248-309`](../internal/auth/commands.go:248), [`commands.go:354-365`](../internal/auth/commands.go:354)).
- **Expired confirmations are pruned in bounded batches.** Before storing a new pending confirmation, resolve deletes at most 100 expired rows ordered by expiry using the migration's expiry index and `SKIP LOCKED`. Unexpired rows are untouched; deleting an expired claimed confirmation does not delete its separately stored watched operation ([`commands.go:196-201`](../internal/auth/commands.go:196), [`00007_command_confirmations.sql:29-30`](../internal/adapters/postgres/migrations/00007_command_confirmations.sql:29)).
- **No undo is implemented.** The watched operation is one-way and follows the proof, retry, and recovery behavior in [`episodes.md`](./episodes.md).

## 8. Tests

`TestParseCommand` covers accepted Next Up, contextual, title, show-coordinate, anime-coordinate, cancellation, negation, and bare-yes inputs. `TestFindCommandTargetSelectionDoesNotRequireTitle` checks that a coordinate-only choice matches ([`commands_test.go:5-57`](../internal/auth/commands_test.go:5)). `TestCommandsConfirmCancelAndReplayPostgres` covers scoped Next Up, no global fallback, expiry pruning, cancel-before-confirm, wrong-session isolation, concurrent confirmation, and a single provider history write ([`commands_integration_test.go:18-113`](../internal/auth/commands_integration_test.go:18)). The Flutter widget test covers contextual coordinates, ambiguity selection, local bare-yes behavior, cancel, repeated confirmation, and shared watched-result recovery ([`widget_test.dart:1123-1310`](../../app/test/widget_test.dart:1123)); the Android journey exercises explicit anime coordinates and contextual confirmation ([`simkl_sign_in_test.dart:405-430`](../../app/integration_test/simkl_sign_in_test.go:405)).
