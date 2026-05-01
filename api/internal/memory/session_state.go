package memory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/vasujain275/milo/internal/adapters/postgres"
)

const (
	sessionStateMaxRawTurns             = 6
	sessionStateMaxRecentTitleDecisions = 20
	sessionStateMaxSessionRefs          = 20
	sessionStateBudgetSoftThreshold     = 0.55
	sessionStateBudgetHardThreshold     = 0.65
	sessionStateTurnSoftThreshold       = 8
	sessionStateTurnHardThreshold       = 12
)

func (s *Service) GetSessionState(ctx context.Context, userID, conversationID uuid.UUID) (SessionState, error) {
	if s.store == nil {
		return SessionState{}, fmt.Errorf("memory store is not configured")
	}
	row, err := s.store.GetChatSessionState(ctx, postgres.GetChatSessionStateParams{UserID: uuidToPgtype(userID), ConversationID: uuidToPgtype(conversationID)})
	if err != nil {
		return SessionState{}, err
	}
	return sessionStateFromRow(row)
}

func (s *Service) UpsertSessionState(ctx context.Context, userID, conversationID uuid.UUID, input SessionStateInput) (SessionState, error) {
	if s.store == nil {
		return SessionState{}, fmt.Errorf("memory store is not configured")
	}
	input = normalizeSessionStateInput(input)
	if err := s.store.EnsureConversation(ctx, postgres.EnsureConversationParams{ID: uuidToPgtype(conversationID), UserID: uuidToPgtype(userID)}); err != nil {
		return SessionState{}, err
	}
	row, err := s.store.UpsertChatSessionState(ctx, sessionStateUpsertParams(userID, conversationID, input))
	if err != nil {
		return SessionState{}, err
	}
	return sessionStateFromRow(row)
}

func (s *Service) UpdateSessionState(ctx context.Context, userID, conversationID uuid.UUID, input SessionStateUpdate) (SessionState, error) {
	current, err := s.GetSessionState(ctx, userID, conversationID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return SessionState{}, err
	}
	merged := mergeSessionState(current, input)
	return s.UpsertSessionState(ctx, userID, conversationID, merged)
}

func (s *Service) DeleteSessionState(ctx context.Context, userID, conversationID uuid.UUID) error {
	if s.store == nil {
		return fmt.Errorf("memory store is not configured")
	}
	_, err := s.store.DeleteChatSessionState(ctx, postgres.DeleteChatSessionStateParams{UserID: uuidToPgtype(userID), ConversationID: uuidToPgtype(conversationID)})
	return err
}

func ShouldCompactSession(state SessionState, budgetPct float32, userTurnCount int, meaningfulChange bool) bool {
	if meaningfulChange {
		return true
	}
	if budgetPct >= sessionStateBudgetHardThreshold {
		return true
	}
	if budgetPct >= sessionStateBudgetSoftThreshold && userTurnCount >= sessionStateTurnSoftThreshold {
		return true
	}
	if userTurnCount >= sessionStateTurnHardThreshold {
		return true
	}
	return false
}

func (s *Service) CompactSessionStateForConversation(ctx context.Context, userID, conversationID uuid.UUID, query string, limit int) (SessionCompactionResult, error) {
	limit = clampContextLimit(limit)
	contextResult, err := s.GetMemoryContext(ctx, userID, query, limit)
	if err != nil {
		return SessionCompactionResult{}, err
	}

	now := time.Now().UTC()
	if s != nil && s.now != nil {
		now = s.now()
	}

	compactResult := SessionCompactionResult{
		UserID:    userID,
		Query:     strings.TrimSpace(query),
		Limit:     limit,
		Summary:   compactSessionSummary(query, contextResult),
		Context:   contextResult,
		CreatedAt: now,
	}
	for _, fact := range contextResult.Facts {
		compactResult.FactRefs = append(compactResult.FactRefs, fact.Fact.ID)
	}
	for _, summary := range contextResult.Summaries {
		compactResult.SummaryRefs = append(compactResult.SummaryRefs, summary.Summary.ID)
	}

	state, getErr := s.GetSessionState(ctx, userID, conversationID)
	if getErr != nil && !errors.Is(getErr, pgx.ErrNoRows) {
		return SessionCompactionResult{}, getErr
	}

	refs := compactResultRefs(compactResult)
	input := SessionStateInput{
		CurrentIntent:           state.CurrentIntent,
		ActiveConstraints:       append([]string(nil), state.ActiveConstraints...),
		SourceHandoff:           state.SourceHandoff,
		RecentTitleDecisionIDs:  append([]uuid.UUID(nil), state.RecentTitleDecisionIDs...),
		PendingConfirmActions:   append([]SessionActionRef(nil), state.PendingConfirmActions...),
		UnresolvedUserQuestions: append([]string(nil), state.UnresolvedUserQuestions...),
		CurrentMoodContext:      state.CurrentMoodContext,
		ToolResultRefs:          refs,
		CandidatePoolRefs:       refs,
		LastResponseSummary:     ptrString(compactResult.Summary),
		RawTurnWindow:           capSessionTurns(state.RawTurnWindow),
		CompactionMetadata:      compactSessionMetadata(compactResult, query, limit),
		PromptBudgetPct:         state.PromptBudgetPct,
		LastCompactedAt:         &now,
	}
	if _, err := s.UpsertSessionState(ctx, userID, conversationID, input); err != nil {
		return SessionCompactionResult{}, err
	}
	return compactResult, nil
}

func (s *Service) CompactSessionState(ctx context.Context, userID uuid.UUID, query string, limit int) (SessionCompactionResult, error) {
	limit = clampContextLimit(limit)
	contextResult, err := s.GetMemoryContext(ctx, userID, query, limit)
	if err != nil {
		return SessionCompactionResult{}, err
	}

	now := time.Now().UTC()
	if s != nil && s.now != nil {
		now = s.now()
	}
	out := SessionCompactionResult{
		UserID:    userID,
		Query:     strings.TrimSpace(query),
		Limit:     limit,
		Summary:   compactSessionSummary(query, contextResult),
		Context:   contextResult,
		CreatedAt: now,
	}
	for _, fact := range contextResult.Facts {
		out.FactRefs = append(out.FactRefs, fact.Fact.ID)
	}
	for _, summary := range contextResult.Summaries {
		out.SummaryRefs = append(out.SummaryRefs, summary.Summary.ID)
	}
	return out, nil
}

func sessionStateFromRow(row postgres.ChatSessionState) (SessionState, error) {
	state := SessionState{
		ID:              fromPgUUID(row.ID),
		UserID:          fromPgUUID(row.UserID),
		ConversationID:  fromPgUUID(row.ConversationID),
		PromptBudgetPct: row.PromptBudgetPct,
		CreatedAt:       pgTime(row.CreatedAt),
		UpdatedAt:       pgTime(row.UpdatedAt),
	}
	if row.CurrentIntent.Valid {
		state.CurrentIntent = ptrString(row.CurrentIntent.String)
	}
	if err := decodeSessionJSON(row.ActiveConstraintsJson, &state.ActiveConstraints); err != nil {
		return SessionState{}, fmt.Errorf("decode active_constraints: %w", err)
	}
	if err := decodeSessionJSON(row.SourceHandoffJson, &state.SourceHandoff); err != nil {
		return SessionState{}, fmt.Errorf("decode source_handoff: %w", err)
	}
	if err := decodeSessionJSON(row.RecentTitleDecisionIds, &state.RecentTitleDecisionIDs); err != nil {
		return SessionState{}, fmt.Errorf("decode recent_title_decision_ids: %w", err)
	}
	if err := decodeSessionJSON(row.PendingConfirmActionsJson, &state.PendingConfirmActions); err != nil {
		return SessionState{}, fmt.Errorf("decode pending_confirm_actions: %w", err)
	}
	if err := decodeSessionJSON(row.UnresolvedUserQuestionsJson, &state.UnresolvedUserQuestions); err != nil {
		return SessionState{}, fmt.Errorf("decode unresolved_user_questions: %w", err)
	}
	if err := decodeSessionJSON(row.CurrentMoodContextJson, &state.CurrentMoodContext); err != nil {
		return SessionState{}, fmt.Errorf("decode current_mood_context: %w", err)
	}
	if err := decodeSessionJSON(row.ToolResultRefsJson, &state.ToolResultRefs); err != nil {
		return SessionState{}, fmt.Errorf("decode tool_result_refs: %w", err)
	}
	if err := decodeSessionJSON(row.CandidatePoolRefsJson, &state.CandidatePoolRefs); err != nil {
		return SessionState{}, fmt.Errorf("decode candidate_pool_refs: %w", err)
	}
	if row.LastResponseSummary.Valid {
		state.LastResponseSummary = ptrString(row.LastResponseSummary.String)
	}
	if err := decodeSessionJSON(row.RawTurnWindowJson, &state.RawTurnWindow); err != nil {
		return SessionState{}, fmt.Errorf("decode raw_turn_window: %w", err)
	}
	if err := decodeSessionJSON(row.CompactionMetadataJson, &state.CompactionMetadata); err != nil {
		return SessionState{}, fmt.Errorf("decode compaction_metadata: %w", err)
	}
	if row.LastCompactedAt.Valid {
		state.LastCompactedAt = &row.LastCompactedAt.Time
	}
	return state, nil
}

func sessionStateUpsertParams(userID, conversationID uuid.UUID, input SessionStateInput) postgres.UpsertChatSessionStateParams {
	var lastCompactedAt pgtype.Timestamptz
	if input.LastCompactedAt != nil {
		lastCompactedAt = pgtype.Timestamptz{Time: input.LastCompactedAt.UTC(), Valid: true}
	}
	return postgres.UpsertChatSessionStateParams{
		UserID:                      uuidToPgtype(userID),
		ConversationID:              uuidToPgtype(conversationID),
		CurrentIntent:               textPg(input.CurrentIntent),
		ActiveConstraintsJson:       mustJSON(capStrings(input.ActiveConstraints, sessionStateMaxSessionRefs)),
		SourceHandoffJson:           mustJSON(input.SourceHandoff),
		RecentTitleDecisionIds:      mustJSON(capUUIDs(input.RecentTitleDecisionIDs, sessionStateMaxRecentTitleDecisions)),
		PendingConfirmActionsJson:   mustJSON(capSessionActionRefs(input.PendingConfirmActions, sessionStateMaxSessionRefs)),
		UnresolvedUserQuestionsJson: mustJSON(capStrings(input.UnresolvedUserQuestions, sessionStateMaxSessionRefs)),
		CurrentMoodContextJson:      mustJSON(input.CurrentMoodContext),
		ToolResultRefsJson:          mustJSON(capSessionRefs(input.ToolResultRefs, sessionStateMaxSessionRefs)),
		CandidatePoolRefsJson:       mustJSON(capSessionRefs(input.CandidatePoolRefs, sessionStateMaxSessionRefs)),
		LastResponseSummary:         textPg(input.LastResponseSummary),
		RawTurnWindowJson:           mustJSON(capSessionTurns(input.RawTurnWindow)),
		CompactionMetadataJson:      mustJSON(input.CompactionMetadata),
		PromptBudgetPct:             input.PromptBudgetPct,
		LastCompactedAt:             lastCompactedAt,
	}
}

func mergeSessionState(current SessionState, update SessionStateUpdate) SessionStateInput {
	out := SessionStateInput{
		CurrentIntent:           current.CurrentIntent,
		ActiveConstraints:       append([]string(nil), current.ActiveConstraints...),
		SourceHandoff:           current.SourceHandoff,
		RecentTitleDecisionIDs:  append([]uuid.UUID(nil), current.RecentTitleDecisionIDs...),
		PendingConfirmActions:   append([]SessionActionRef(nil), current.PendingConfirmActions...),
		UnresolvedUserQuestions: append([]string(nil), current.UnresolvedUserQuestions...),
		CurrentMoodContext:      current.CurrentMoodContext,
		ToolResultRefs:          append([]SessionRef(nil), current.ToolResultRefs...),
		CandidatePoolRefs:       append([]SessionRef(nil), current.CandidatePoolRefs...),
		LastResponseSummary:     current.LastResponseSummary,
		RawTurnWindow:           append([]SessionTurn(nil), current.RawTurnWindow...),
		CompactionMetadata:      cloneAnyMap(current.CompactionMetadata),
		PromptBudgetPct:         current.PromptBudgetPct,
		LastCompactedAt:         current.LastCompactedAt,
	}
	if update.CurrentIntent != nil {
		out.CurrentIntent = update.CurrentIntent
	}
	if update.ActiveConstraints != nil {
		out.ActiveConstraints = append([]string(nil), (*update.ActiveConstraints)...)
	}
	if update.SourceHandoff != nil {
		out.SourceHandoff = update.SourceHandoff
	}
	if update.RecentTitleDecisionIDs != nil {
		out.RecentTitleDecisionIDs = append([]uuid.UUID(nil), (*update.RecentTitleDecisionIDs)...)
	}
	if update.PendingConfirmActions != nil {
		out.PendingConfirmActions = append([]SessionActionRef(nil), (*update.PendingConfirmActions)...)
	}
	if update.UnresolvedUserQuestions != nil {
		out.UnresolvedUserQuestions = append([]string(nil), (*update.UnresolvedUserQuestions)...)
	}
	if update.CurrentMoodContext != nil {
		out.CurrentMoodContext = update.CurrentMoodContext
	}
	if update.ToolResultRefs != nil {
		out.ToolResultRefs = append([]SessionRef(nil), (*update.ToolResultRefs)...)
	}
	if update.CandidatePoolRefs != nil {
		out.CandidatePoolRefs = append([]SessionRef(nil), (*update.CandidatePoolRefs)...)
	}
	if update.LastResponseSummary != nil {
		out.LastResponseSummary = update.LastResponseSummary
	}
	if update.RawTurnWindow != nil {
		out.RawTurnWindow = append([]SessionTurn(nil), (*update.RawTurnWindow)...)
	}
	if update.CompactionMetadata != nil {
		out.CompactionMetadata = cloneAnyMap(update.CompactionMetadata)
	}
	if update.PromptBudgetPct != nil {
		out.PromptBudgetPct = *update.PromptBudgetPct
	}
	if update.LastCompactedAt != nil {
		out.LastCompactedAt = update.LastCompactedAt
	}
	return normalizeSessionStateInput(out)
}

func normalizeSessionStateInput(input SessionStateInput) SessionStateInput {
	input.ActiveConstraints = capStrings(input.ActiveConstraints, sessionStateMaxSessionRefs)
	input.RecentTitleDecisionIDs = capUUIDs(input.RecentTitleDecisionIDs, sessionStateMaxRecentTitleDecisions)
	input.PendingConfirmActions = capSessionActionRefs(input.PendingConfirmActions, sessionStateMaxSessionRefs)
	input.UnresolvedUserQuestions = capStrings(input.UnresolvedUserQuestions, sessionStateMaxSessionRefs)
	input.ToolResultRefs = capSessionRefs(input.ToolResultRefs, sessionStateMaxSessionRefs)
	input.CandidatePoolRefs = capSessionRefs(input.CandidatePoolRefs, sessionStateMaxSessionRefs)
	input.RawTurnWindow = capSessionTurns(input.RawTurnWindow)
	if input.CompactionMetadata == nil {
		input.CompactionMetadata = map[string]any{}
	}
	if input.PromptBudgetPct < 0 {
		input.PromptBudgetPct = 0
	}
	if input.PromptBudgetPct > 1 {
		input.PromptBudgetPct = 1
	}
	return input
}

func capStrings(values []string, limit int) []string {
	if len(values) <= limit {
		return append([]string(nil), values...)
	}
	return append([]string(nil), values[len(values)-limit:]...)
}

func capUUIDs(values []uuid.UUID, limit int) []uuid.UUID {
	if len(values) <= limit {
		return append([]uuid.UUID(nil), values...)
	}
	return append([]uuid.UUID(nil), values[len(values)-limit:]...)
}

func capSessionActionRefs(values []SessionActionRef, limit int) []SessionActionRef {
	if len(values) <= limit {
		return append([]SessionActionRef(nil), values...)
	}
	return append([]SessionActionRef(nil), values[len(values)-limit:]...)
}

func capSessionRefs(values []SessionRef, limit int) []SessionRef {
	if len(values) <= limit {
		return append([]SessionRef(nil), values...)
	}
	return append([]SessionRef(nil), values[len(values)-limit:]...)
}

func capSessionTurns(values []SessionTurn) []SessionTurn {
	if len(values) <= sessionStateMaxRawTurns {
		return append([]SessionTurn(nil), values...)
	}
	return append([]SessionTurn(nil), values[len(values)-sessionStateMaxRawTurns:]...)
}

func decodeSessionJSON(raw []byte, out any) error {
	if len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func compactResultRefs(result SessionCompactionResult) []SessionRef {
	refs := make([]SessionRef, 0, len(result.FactRefs)+len(result.SummaryRefs))
	for _, id := range result.FactRefs {
		refs = append(refs, SessionRef{ID: id.String(), Type: "fact"})
	}
	for _, id := range result.SummaryRefs {
		refs = append(refs, SessionRef{ID: id.String(), Type: "summary"})
	}
	return capSessionRefs(refs, sessionStateMaxSessionRefs)
}

func compactSessionMetadata(result SessionCompactionResult, query string, limit int) map[string]any {
	meta := map[string]any{
		"query":        strings.TrimSpace(query),
		"limit":        limit,
		"summary":      result.Summary,
		"fact_refs":    uuidStrings(result.FactRefs),
		"summary_refs": uuidStrings(result.SummaryRefs),
		"created_at":   result.CreatedAt,
	}
	return meta
}

func uuidStrings(values []uuid.UUID) []string {
	out := make([]string, 0, len(values))
	for _, id := range values {
		out = append(out, id.String())
	}
	return out
}

func cloneAnyMap(input map[string]any) map[string]any {
	if len(input) == 0 {
		return map[string]any{}
	}
	out := make(map[string]any, len(input))
	keys := make([]string, 0, len(input))
	for key := range input {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		out[key] = input[key]
	}
	return out
}

func ptrString(v string) *string { return &v }
