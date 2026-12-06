# Speech transcription — authenticated WAV to configured provider

> `internal/auth/speech.go` accepts a short, authenticated WAV recording, sends it to the instance's explicitly configured speech provider, and returns only transcript text. The Flutter Commands screen routes that text, with its current explicit episode context and scope, through the same resolver as typed input. Transcription itself never resolves a target or confirms a write ([`speech.go:64-120`](../internal/auth/speech.go:64), [`commands.go:65-167`](../internal/auth/commands.go:65), [`commands_screen.dart:340-407`](../../app/lib/features/commands/presentation/commands_screen.dart:340)).
> Status note: active route is `POST /api/v1/commands/transcribe`; local synthetic provider fixtures cover the adapter. Hosted provider behavior and device hardware behavior are not verified by those fixtures.

## 1. Overview

The API keeps provider credentials server-side. An authenticated request carries the WAV bytes as its body with `Content-Type: audio/wav`; the API validates the media type, RIFF/WAVE layout, mono PCM16 format, 16 kHz sample rate, and the 480,044-byte maximum before making an outbound request ([`speech.go:64-135`](../internal/auth/speech.go:64)). The accepted PCM payload is at most 480,000 bytes, corresponding to 15 seconds at the required sample format ([`speech.go:17-23`](../internal/auth/speech.go:17)).

The outbound request is multipart with fields `file`, `model`, and `response_format=json`. OpenAI and Groq use fixed official URLs and model IDs; `custom` uses the configured HTTPS endpoint and model alias. Redirects are not followed, the outbound client/request timeout is 20 seconds, the server read timeout is 20 seconds, and the server write timeout is 45 seconds; there is no automatic provider fallback ([`speech.go:40-62`](../internal/auth/speech.go:40), [`speech.go:137-189`](../internal/auth/speech.go:137), [`main.go:99-105`](../cmd/main.go:99)). The response parser reads JSON `text`, trims it, rejects empty or over-512-byte values, and returns `{ "text": "..." }` ([`speech.go:174-188`](../internal/auth/speech.go:174)).

The endpoint first validates the Milo session and resolves its SIMKL account. Per-account in-flight requests return `409 speech_busy`; requests started less than two seconds after the previous request return `429 speech_rate_limited`. These limits are held in process memory, not persisted ([`speech.go:64-86`](../internal/auth/speech.go:64), [`speech.go:191-226`](../internal/auth/speech.go:191)).

## 2. Files

| File | Lines | Purpose |
|---|---:|---|
| `internal/auth/speech.go` | 235 | WAV validation, speech handler/client, and in-memory account limits. |
| `internal/auth/config.go` | 77 | Speech provider configuration validation. |
| `internal/auth/handler.go` | see [auth.md](auth.md) | Stores speech client and returns public speech mode in instance metadata. |
| `cmd/api.go` | see [cmd.md](cmd.md) | Registers the authenticated transcription route. |
| `cmd/main.go` | see [cmd.md](cmd.md) | Reads speech settings from environment and applies HTTP server timeouts. |

## 3. Key flows

### Authenticated upload and provider call

```text
App                 auth.Transcribe            speech client       Configured provider
 | POST audio/wav + Milo bearer token |
 |------------------>| validate session/account |
 |                   | check enabled + quota    |
 |                   | validate WAV bytes       |
 |                   | multipart WAV/model/json |
 |                   |------------------------->|
 |                   |<-------------------------| JSON {text}
 |<------------------| 200 {text}               |
```

The app requires the user to initiate recording. Transcription returns text only; it does not parse commands, confirm a target, or write watched history. The Commands screen passes the recognized text to the existing resolver. If resolution creates an exact-target prompt, the user must select **Confirm watched**. Transcribed `yes` does not call the confirm endpoint and leaves that prompt available. In saved Conversation, the transcript is placed in the composer for review; the user must submit it as a new turn. Spoken `yes` cannot confirm a saved-thread proposal either; its **Confirm** control remains the authorization step. Per-turn consent is supplied when that turn is submitted and is not inferred from audio or prior turns ([`commands.go:65-167`](../internal/auth/commands.go:65), [`speech.go:64-120`](../internal/auth/speech.go:64), [`commands_screen.dart:340-407`](../../app/lib/features/commands/presentation/commands_screen.dart:340), [`conversation_thread_screen.dart:551-567`](../../app/lib/features/conversation/presentation/conversation_thread_screen.dart:551)).

### Provider and request errors

| Condition | HTTP status and error |
|---|---|
| Missing, invalid, or inactive session | Existing library/session auth error; see [auth.md](auth.md). |
| Speech disabled | `503 speech_disabled` ([`speech.go:74-76`](../internal/auth/speech.go:74)). |
| Concurrent request for same account | `409 speech_busy` ([`speech.go:78-84`](../internal/auth/speech.go:78)). |
| Request interval under two seconds | `429 speech_rate_limited` ([`speech.go:78-84`](../internal/auth/speech.go:78), [`speech.go:207-215`](../internal/auth/speech.go:207)). |
| Wrong media type | `415 invalid_audio` ([`speech.go:88-90`](../internal/auth/speech.go:88)). |
| Too many bytes | `413 audio_too_large` ([`speech.go:92-103`](../internal/auth/speech.go:92)). |
| Invalid WAV | `400 invalid_audio` ([`speech.go:96-107`](../internal/auth/speech.go:96)). |
| Provider HTTP 429; other provider HTTP errors, timeout, invalid JSON, or invalid transcript | `429 speech_rate_limited` for provider 429; otherwise `503 speech_unavailable` ([`speech.go:111-120`](../internal/auth/speech.go:111)). |

Provider response bodies and detailed provider errors are not returned to clients; the handler uses stable error codes ([`speech.go:171-188`](../internal/auth/speech.go:171)).

## 4. Key types

| Type | Purpose |
|---|---|
| `speechClient` | Holds the selected mode, endpoint, model, API key, and bounded HTTP client ([`speech.go:26-32`](../internal/auth/speech.go:26)). |
| `speechAccountLimit` | In-memory per-account in-flight flag and request timestamps ([`speech.go:34-38`](../internal/auth/speech.go:34)). |
| `Config` speech fields | `SpeechProvider`, `SpeechAPIKey`, `SpeechEndpoint`, and `SpeechModel` are validated with base auth configuration ([`config.go:10-20`](../internal/auth/config.go:10), [`config.go:39-76`](../internal/auth/config.go:39)). |

## 5. Function reference

| Function | Signature | What it does | Errors / HTTP behavior | Called by |
|---|---|---|---|---|
| `newSpeechClient` | `func newSpeechClient(config Config) speechClient` | Selects fixed OpenAI/Groq URL and model or custom configured values ([`speech.go:40-56`](../internal/auth/speech.go:40)). | Does not make a network call. | `NewHandler` ([`handler.go:48-55`](../internal/auth/handler.go:48)). |
| `speechHTTPClient` | `func speechHTTPClient(timeout time.Duration) *http.Client` | Builds a client with timeout and redirects disabled ([`speech.go:58-62`](../internal/auth/speech.go:58)). | Redirect response is returned to caller and treated as provider failure. | `newSpeechClient`, fallback in `transcribe`. |
| `(*Handler).Transcribe` | `func (h *Handler) Transcribe(w http.ResponseWriter, r *http.Request)` | Authenticates and resolves account, throttles, validates WAV, calls provider, and writes transcript JSON ([`speech.go:64-121`](../internal/auth/speech.go:64)). | Stable 4xx/5xx error codes listed above; session failures use existing auth mapping. | `POST /api/v1/commands/transcribe` ([`api.go:61-65`](../cmd/api.go:61)). |
| `validSpeechWAV` | `func validSpeechWAV(data []byte) bool` | Checks fixed 44-byte RIFF header, mono PCM16/16 kHz properties, exact chunk lengths, nonempty even PCM bytes, and maximum size ([`speech.go:123-135`](../internal/auth/speech.go:123)). | Returns false for malformed or unsupported WAV. | `Transcribe`. |
| `transcribe` | `func (c speechClient) transcribe(ctx context.Context, audio []byte) (string, int, error)` | Posts multipart audio/model/JSON-format fields, parses bounded JSON response, and returns trimmed text ([`speech.go:138-190`](../internal/auth/speech.go:138)). | Returns provider status and a generic local error; response details are not exposed. | `Transcribe`. |
| `(*Handler).acquireSpeech` | `func (h *Handler) acquireSpeech(accountID int64, now time.Time) string` | Applies per-account concurrency and two-second start interval; prunes idle entries older than five minutes and caps tracked accounts at 4096 ([`speech.go:191-217`](../internal/auth/speech.go:191)). | Returns `speech_busy`, `speech_rate_limited`, or empty string. | `Transcribe`. |
| `(*Handler).markSpeechStart` | `func (h *Handler) markSpeechStart(accountID int64, now time.Time)` | Records start time after a valid WAV is accepted so malformed attempts do not consume the interval ([`speech.go:109-110`](../internal/auth/speech.go:109), [`speech.go:219-226`](../internal/auth/speech.go:219)). | No returned error. | `Transcribe`. |
| `(*Handler).releaseSpeech` | `func (h *Handler) releaseSpeech(accountID int64)` | Clears in-flight state and updates last-seen time ([`speech.go:228-235`](../internal/auth/speech.go:228)). | No returned error. | Deferred by `Transcribe`. |

## 6. Dependencies

- Internal auth/session lookup: `beginLibrarySession` resolves the authenticated SIMKL account before speech work ([`speech.go:64-72`](../internal/auth/speech.go:64)).
- External HTTP: OpenAI, Groq, or the operator-selected custom endpoint ([`speech.go:45-53`](../internal/auth/speech.go:45)).
- Routes: registration is in [`cmd/api.go`](../cmd/api.go); environment loading is in [`cmd/main.go`](../cmd/main.go).
- No database table is used for speech request state. Per-account abuse-control state is in the handler's in-memory map ([`handler.go:27-37`](../internal/auth/handler.go:27), [`speech.go:191-226`](../internal/auth/speech.go:191)).

## 7. Gotchas & design decisions

- Set `SPEECH_PROVIDER=disabled` (the default) to leave transcription unavailable. `openai` and `groq` require only `SPEECH_API_KEY`; `custom` requires key, endpoint, and model. Built-in modes reject custom endpoint/model values. Custom endpoint must be HTTPS and have no credentials, query, or fragment ([`config.go:49-76`](../internal/auth/config.go:49), [`main.go:72-81`](../cmd/main.go:72)).
- Invalid provider names or missing/mismatched settings fail startup configuration validation with a reason in the server log; review `SPEECH_PROVIDER`, `SPEECH_API_KEY`, and, for custom mode, `SPEECH_ENDPOINT` and `SPEECH_MODEL` ([`config.go:49-76`](../internal/auth/config.go:49), [`main.go:82-89`](../cmd/main.go:82)).
- Built-in OpenAI uses `gpt-transcribe` at `https://api.openai.com/v1/audio/transcriptions`; Groq uses `whisper-large-v3-turbo` at `https://api.groq.com/openai/v1/audio/transcriptions`. Custom mode uses the operator's endpoint and model alias ([`speech.go:40-53`](../internal/auth/speech.go:40)).
- Endpoint redirects are rejected so the bearer provider key is not forwarded to a redirect destination ([`speech.go:58-62`](../internal/auth/speech.go:58)).
- Audio and transcript bytes are processed in request memory and sent to the configured provider; the speech handler does not persist them. Provider retention and processing terms are outside this API's control. The configured key is server-side and must be kept in private deployment configuration ([`speech.go:64-120`](../internal/auth/speech.go:64), [`speech.go:137-189`](../internal/auth/speech.go:137)).
- Do not describe this feature as offline. `custom` sends recordings to the configured host, which should be a host the operator trusts; built-in providers are hosted services. The client advertises the configured mode before use ([`handler.go:77-80`](../internal/auth/handler.go:77)).
- Troubleshooting: `speech_disabled` means the instance has disabled speech; `invalid_audio` indicates unsupported media/WAV bytes; `audio_too_large` means the 15-second/byte cap was exceeded; `speech_busy` or `speech_rate_limited` means wait and try again; `speech_unavailable` covers provider/network/timeout/response failures. There is no cross-provider fallback ([`speech.go:74-120`](../internal/auth/speech.go:74), [`speech.go:137-188`](../internal/auth/speech.go:137)).
- The optional `MILO_TEST_SPEECH_FIXTURE=1` integration-runner provider and its scripted transcript/status overrides exist for local fixture journeys only; they are not a production provider mode ([`test/instance/main.go`](../test/instance/main.go), [`test_provider.go`](../internal/auth/test_provider.go)).
- The local adapter fixture verifies the documented HTTP shape only; it does not prove hosted account access, model availability, provider retention terms, cost, or Android microphone/playback behavior. See the Slice 09 plan and app tests for current verification scope ([`PIVOT_PLAN.md:217-226`](../../PIVOT_PLAN.md:217)).

## 8. Tests

`TestValidSpeechWAV`, `TestSpeechProviderRequestContracts`, `TestSpeechProviderStatusAndTranscriptBounds`, `TestSpeechAccountConcurrencyAndInterval`, and `TestSpeechProviderHonorsCancellationAndDoesNotFollowRedirect` in `speech_test.go` cover WAV validation and local HTTP contracts. `TestTranscribePostgresAuthAndAccountLimit` and `TestTranscribeProviderFailureMappingPostgres` in `speech_integration_test.go` cover authenticated handler behavior and provider error mapping using a local provider fixture and disposable PostgreSQL. Flutter widget coverage in `app/test/widget_test.dart` exercises empty/noisy command transcripts, spoken `yes` without command confirmation, and explicit confirmation. The fixture journey in `app/integration_test/simkl_sign_in_test.dart` checks that saved-thread dictation fills the composer without submitting a turn or mutating a proposal until the user selects **Confirm**. These are local fixture checks, not emulator or physical-device evidence. API tests use synthetic audio and local fixtures and do not call hosted providers; run tagged integration tests with `MILO_TEST_DATABASE_URL` set to a disposable PostgreSQL cluster. Emulator or physical-device voice behavior requires separate evidence.
