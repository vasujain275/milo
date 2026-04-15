# Milo — AI Chat Runtime

**Version:** 0.1
**Status:** Target architecture + phase-1 contract
**Last Updated:** April 2026

---

## 1. Purpose

This document defines Milo's chat runtime.

It owns:

- public chat API shape
- chat run lifecycle
- SSE event contract
- stop-and-replace semantics
- chat-specific tool orchestration rules
- replay and failure behavior

This document assumes the service boundaries defined in [AI_SERVICE.md](./AI_SERVICE.md).

---

## 2. Current Reality

Today:

- Flutter chat UI exists
- chat repository is fake/in-memory
- Go chat routes are not live
- no SSE client/runtime is implemented end-to-end

This document describes target phase-1 behavior, not current code reality.

---

## 3. Design Principles

1. **Conversation is home.** Chat is not a later add-on.
2. **Streaming is first-class.** Partial output is normal, not edge behavior.
3. **Artifacts are part of conversation.** Recommendation cards and graph snippets are streamed alongside text.
4. **Interruptions favor user intent.** New user turn cancels current run.
5. **Durable truth stays outside model runtime.** Chat reads and writes through Go-owned rules.

---

## 4. Public API Shape

All public chat endpoints are served by Go.

### Phase-1 endpoints

#### `POST /api/v1/chat/runs`

Creates a new run for a user turn.

Suggested request fields:

- `conversation_id` (nullable for new conversation)
- `message_text`
- `client_message_id`
- optional `context_title_id`
- optional `discover_context`

Suggested response fields:

- `conversation_id`
- `turn_id`
- `run_id`
- `run_status`
- `events_url`

### Definitions

- `turn_id` = grouping key for one user message and its assistant response artifacts
- phase-1 may implement `turn_id` as synthetic grouping derived from persisted user-message state if a dedicated turn table does not exist yet
- `title_type` in chat artifacts must use Milo canonical values: `anime | movie | series`

#### `GET /api/v1/chat/runs/{run_id}/events`

SSE stream for active run events.

#### `POST /api/v1/chat/runs/{run_id}/cancel`

Cancels an active run.

#### `GET /api/v1/chat/conversations/{conversation_id}`

Returns persisted conversation state.

#### `GET /api/v1/chat/conversations`

Returns user conversation list.

### Internal API shape

Go may call FastAPI via HTTP or gRPC using internal endpoints/RPCs such as:

- `StartRun`
- `CancelRun`
- `StreamRunEvents`

Exact transport remains open, but public contract stays Go-owned.

---

## 5. Run Lifecycle

### States

`queued -> running -> completed`

Possible terminal deviations:

- `failed`
- `canceled`
- `superseded`

### Active-run rule

Phase-1 supports one active run per conversation.

### Suggested lifecycle

1. user sends message
2. Go persists user turn and creates run record
3. Go starts internal AI execution
4. FastAPI streams events
5. Go relays or serves event stream to app
6. final assistant message and artifacts are persisted
7. run closes with terminal status

### Supersession rule

If a new user message arrives while a run is active:

1. Go creates new user turn
2. old run becomes `superseded`
3. cancellation is forwarded to FastAPI
4. late events from old run are ignored by run ID
5. new run becomes active run for conversation

This is Milo's agreed **stop-and-replace** model.

---

## 6. SSE Event Contract

### Transport rules

- every event has `event_id`
- every event has `run_id`
- every event has stable `event_type`
- stream should support `Last-Event-ID` replay when possible
- events must be ordered for a given run

### Core event types

#### `run.started`

Run accepted and execution began.

Suggested fields:

- `run_id`
- `conversation_id`
- `turn_id`
- `started_at`
- `schema_version`

#### `message.delta`

Incremental assistant text.

Suggested fields:

- `message_id`
- `delta`
- `sequence`

#### `artifact.card`

Recommendation card inserted into stream.

Suggested fields:

- `artifact_id`
- `unified_title_id`
- `title_type` (`anime | movie | series`)
- `canonical_name`
- `poster_url`
- `year`
- `short_rationale`
- `matched_signals`

#### `artifact.graph_snippet`

Relationship explanation snippet.

Suggested fields:

- `artifact_id`
- `text`
- optional `source_nodes`

#### `tool.started`

Tool execution began.

Suggested fields:

- `tool_call_id`
- `tool_name`
- `display_label`

#### `tool.progress`

Human-readable progress update.

Suggested fields:

- `tool_call_id`
- `progress_text`
- optional `progress_percent`

#### `tool.completed`

Tool finished.

Suggested fields:

- `tool_call_id`
- `tool_name`
- `duration_ms`
- optional `result_summary`

#### `message.completed`

Assistant message finalized.

Suggested fields:

- `message_id`
- `final_text`
- optional `artifact_ids`

#### `run.completed`

Run complete.

Suggested fields:

- `run_id`
- `completed_at`
- `usage`
- `model`

#### `run.failed`

Run terminated with error.

Suggested fields:

- `run_id`
- `error_code`
- `recoverable`

#### `run.canceled`

Run canceled without supersession.

Suggested fields:

- `run_id`
- `reason` (`user_cancel`, `timeout`, `system_abort`)

#### `run.superseded`

Run replaced by newer user turn.

Suggested fields:

- `run_id`
- `superseded_by_run_id`

---

## 7. Persistence And Replay

### Durable in Go

- conversation rows
- user turn grouping key or turn table
- user messages
- finalized assistant messages
- run records and statuses
- artifact payloads needed for later rendering

### Ephemeral or buffer-backed

- partial deltas
- transient tool progress text
- intermediate planning details not needed for final product state

### Replay policy

Phase-1 should support replay for active run from recent buffered events where possible.

If exact replay buffer is unavailable:

- return latest durable run state
- return finalized assistant message if run already completed
- never restart a completed run just because connection dropped

### Rule

Reconnect should favor user trust, not perfect internal fidelity.

---

## 8. Phase-1 Schema Impact

Current schema has `conversations` and `messages`, but not full chat-run execution records.

Phase-1 chat runtime likely requires schema expansion for:

- `chat_runs` or equivalent durable run table
- optional `chat_turns` table or clear turn-grouping strategy
- tool-call log table or equivalent durable audit record
- optional recent event/replay buffer ownership model

---

## 9. Phase-1 Tooling

Phase-1 chat tools remain read-only.

### Allowed tools

- title recommendation/retrieval tool
- title detail lookup tool
- taste memory snapshot read tool
- watch history/context read tool
- Discover-context bridge read tool

### Deferred tools

- watch logging
- watchlist writes
- provider import triggers
- preference mutation
- provider write-back

### Tool policy

- all tools go through Go-owned internal APIs
- all tools have explicit timeouts
- all tool inputs/outputs are logged with `run_id` and `tool_call_id`
- tool outputs must be trimmed to prompt-safe grounded summaries before model use

---

## 10. PocketFlow Runtime Shape

Suggested phase-1 graph:

1. `load_run_context`
2. `build_memory_snapshot`
3. `select_tools`
4. `execute_tools`
5. `compose_response`
6. `emit_artifacts`
7. `finalize_run`

### Constraints

- no speculative multi-agent branching in phase-1
- no autonomous background follow-ups
- no write tool execution
- no direct provider calls from model runtime

---

## 11. Failure And Degradation Rules

### AI service unavailable

- run fails cleanly
- user sees recoverable error state
- prior conversation remains intact

### Tool timeout

- surface limited progress/failure
- continue with partial grounded answer when safe

### SSE disconnect

- client reconnects with `Last-Event-ID`
- server resumes from buffer if available
- otherwise returns current durable run state and terminal event if complete

### Late canceled events

- ignore events for non-active run IDs
- never merge superseded run text into new run

---

## 12. App Model Impact

Current chat UI model supports text, recommendation content, and graph snippet content.

Phase-1 backend should preserve that direction while extending app state to handle:

- streaming text accumulation
- active run status
- tool progress UI
- cancellation state
- replay and reconnect status

---

## 13. Out Of Scope For Phase 1

- write tools
- rich approval workflows
- background autonomous runs
- duplex voice transport
- exposing raw chain-of-thought or internal planning traces

---

## 14. Final Recommendation

Build chat around **durable runs + SSE event streaming + bounded PocketFlow orchestration**.

That gives Milo first-class conversational behavior without letting transport or tool complexity outrun product control.
