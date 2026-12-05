# Shared API utilities

This page covers the retained shared packages. These packages are utilities; the old feature packages that previously consumed them are archived with the pre-pivot source.

| Package | Current role |
|---|---|
| `internal/env` | Typed getters with defaults; malformed bool/int/duration values fall back to the supplied default ([`env.go:9-45`](../internal/env/env.go:9)). |
| `internal/logging` | Zap-based stdout/stderr logger; production gets ISO8601 timestamps, other environments use development config ([`logging.go:17-42`](../internal/logging/logging.go:17)). |
| `internal/crypto` | AES-GCM token encryptor with a SHA-256-derived key ([`encryptor.go:17-39`](../internal/crypto/encryptor.go:17)); wired by `internal/auth` to protect SIMKL token material ([`handler.go:34-48`](../internal/auth/handler.go:34)). |
| `internal/utils` | JSON response envelope and success/error writers ([`response.go:8-53`](../internal/utils/response.go:8)); used by health/readiness handlers. |

Recommendation response telemetry uses the existing Zap logger to emit process-local aggregates during five-minute intervals and after graceful shutdown. Counters remain in memory until drained, so unexpected process termination can lose the current window. See [cmd.md](cmd.md#startup-and-migration) for the command lifecycle and log fields, and [recommendations.md](recommendations.md#7-privacy-and-dependencies) for telemetry scope and privacy boundaries.

The former `internal/stream` package and its async job flow are not part of this branch's runtime. See [`auth.md`](auth.md) for the active provider token and session lifecycle.

## Maintenance

Update this page when retained package behavior changes. See [`api/docs/README.md`](README.md) for the current runtime map and validation commands.
