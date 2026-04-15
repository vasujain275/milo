# Milo — AI Evaluation And Reliability

**Version:** 0.1
**Status:** Target measurement framework
**Last Updated:** April 2026

---

## 1. Purpose

This document defines how Milo should measure AI quality, reliability, and regressions across chat, Discover, and memory.

It owns:

- core metrics
- offline eval categories
- online product metrics
- reliability/SLO targets
- release gates

---

## 2. Evaluation Principles

1. **Trust before cleverness.** A grounded mediocre answer is better than flashy nonsense.
2. **Measure product behavior, not only model output.** Runs, tools, cancellation, and replay all matter.
3. **Track chat and Discover separately.** They have different UX and failure modes.
4. **Memory must be judged by precision, not volume.** More extracted memory is not automatically better.

---

## 3. Core Run Metrics

Track at minimum:

- `run_start_rate`
- `run_completion_rate`
- `run_failure_rate`
- `run_cancel_rate`
- `run_supersede_rate`
- `time_to_first_event_p50/p95`
- `time_to_first_text_delta_p50/p95`
- `time_to_first_artifact_p50/p95`
- `total_run_duration_p50/p95`

---

## 4. Chat Quality Metrics

- `grounded_response_rate`
- `artifact_inclusion_rate`
- `tool_use_rate`
- `tool_success_rate`
- `tool_timeout_rate`
- `reconnect_resume_success_rate`
- `late_event_drop_rate`
- `empty_rationale_rate`
- `repeat_recommendation_rate`

### Product-facing signals

- follow-up question rate
- recommendation acceptance rate
- recommendation rejection rate
- conversation return rate within 7 days

---

## 5. Discover Metrics

- `feed_load_success_rate`
- `feed_generation_latency_p50/p95`
- `feed_stale_served_rate`
- `duplicate_suppression_fail_rate`
- `watchlist_add_rate`
- `mark_watched_rate`
- `hide_rate`
- `block_rate`
- `more_like_this_rate`
- `less_like_this_rate`

---

## 6. Memory Metrics

- `memory_promotion_rate`
- `memory_reversal_rate`
- `positive_preference_precision`
- `negative_preference_precision`
- `memory_snapshot_hit_rate`
- `vector_hit_usefulness_rate`
- `graph_hit_usefulness_rate`
- `overfitting_rate`

---

## 7. Offline Eval Categories

### Chat eval sets

- cold-start recommendation prompts
- follow-up refinement prompts
- contradiction/correction prompts
- grounded title-detail prompts
- mixed anime/western prompts
- reconnect/cancel/supersede scenarios

### Discover eval sets

- cold-start feed relevance
- section diversity
- rationale grounding
- duplicate suppression
- blocked-title suppression

### Memory eval sets

- promotion conservatism
- contradiction handling
- negative-signal handling
- retrieval usefulness

---

## 8. Reliability Targets

Initial targets should be practical, not fantasy.

Suggested early targets:

- run completion rate: `>= 97%`
- time to first text delta p95: `<= 2.5s`
- cancel acknowledgment p95: `<= 1.0s`
- reconnect resume success: `>= 90%`
- tool timeout rate: `<= 5%`
- empty rationale rate: `0` as product goal

These targets should tighten after first live iteration.

---

## 9. Release Gates

Do not roll forward if any of these regress badly:

- grounding regression on curated eval set
- duplicate/blocked-title suppression regression
- cancellation corruption of conversation state
- replay/resume reliability collapse
- major increase in run failures or first-token latency

---

## 10. Instrumentation Requirements

Every meaningful metric should be traceable with:

- `user_id`
- `conversation_id`
- `run_id`
- `event_id` where relevant
- `tool_call_id` where relevant
- `feed_id` and `section_id` for Discover
- model name and prompt/config version

---

## 11. Final Recommendation

Milo should measure AI as a **product system**, not only as a model prompt.

If streaming, cancellation, grounding, replay, and memory precision are not measured, Milo will ship something that looks smart in demos and feels flaky in real use.
