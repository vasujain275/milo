package memory

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/adapters/postgres"
)

func TestShouldCompactSession(t *testing.T) {
	state := SessionState{}
	tests := []struct {
		name             string
		budgetPct        float32
		userTurnCount    int
		meaningfulChange bool
		want             bool
	}{
		{name: "meaningful change", meaningfulChange: true, want: true},
		{name: "hard budget threshold", budgetPct: 0.65, want: true},
		{name: "soft budget with 8 turns", budgetPct: 0.55, userTurnCount: 8, want: true},
		{name: "hard turn threshold", userTurnCount: 12, want: true},
		{name: "below thresholds", budgetPct: 0.54, userTurnCount: 7, want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ShouldCompactSession(state, tc.budgetPct, tc.userTurnCount, tc.meaningfulChange); got != tc.want {
				t.Fatalf("ShouldCompactSession() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestUpsertSessionStateEnsuresConversationBeforeWrite(t *testing.T) {
	store := newFakeStore()
	svc := &Service{store: store, now: time.Now}
	userID := uuid.New()
	conversationID := uuid.New()

	_, err := svc.UpsertSessionState(context.Background(), userID, conversationID, SessionStateInput{PromptBudgetPct: 0.25})
	if err != nil {
		t.Fatalf("UpsertSessionState error: %v", err)
	}
	if len(store.conversationEnsures) != 1 {
		t.Fatalf("ensure conversation calls = %d, want 1", len(store.conversationEnsures))
	}
	if got := store.conversationEnsures[0]; uuidFromPg(got.ID) != conversationID || uuidFromPg(got.UserID) != userID {
		t.Fatalf("ensure conversation args = %+v, want user=%s conversation=%s", got, userID, conversationID)
	}
	if len(store.callOrder) != 2 || store.callOrder[0] != "ensure_conversation" || store.callOrder[1] != "upsert_chat_session_state" {
		t.Fatalf("call order = %+v, want [ensure_conversation upsert_chat_session_state]", store.callOrder)
	}
}

func TestSessionStateUpsertGetDeleteCaps(t *testing.T) {
	store := newFakeStore()
	svc := &Service{store: store, now: func() time.Time { return time.Date(2026, 4, 4, 12, 0, 0, 0, time.UTC) }}
	userID := uuid.New()
	conversationID := uuid.New()

	recentDecisions := make([]uuid.UUID, 0, 24)
	for i := 0; i < 24; i++ {
		recentDecisions = append(recentDecisions, uuid.New())
	}
	rawTurns := make([]SessionTurn, 0, 8)
	for i := 0; i < 8; i++ {
		rawTurns = append(rawTurns, SessionTurn{Role: "user", Content: "turn", CreatedAt: time.Date(2026, 4, 4, 11, i, 0, 0, time.UTC)})
	}
	toolRefs := make([]SessionRef, 0, 25)
	for i := 0; i < 25; i++ {
		toolRefs = append(toolRefs, SessionRef{ID: uuid.New().String(), Type: "tool"})
	}

	state, err := svc.UpsertSessionState(context.Background(), userID, conversationID, SessionStateInput{
		CurrentIntent:           ptrString("research anime"),
		ActiveConstraints:       []string{"concise", "no spoilers", "family-friendly", "prefer dubs", "recent", "must be legal"},
		SourceHandoff:           &SessionHandoff{Source: "chat", Target: "recommendations", Notes: "handoff"},
		RecentTitleDecisionIDs:  recentDecisions,
		PendingConfirmActions:   []SessionActionRef{{ID: "action-1", Kind: "confirm", Label: "confirm title"}, {ID: "action-2", Kind: "confirm", Label: "confirm source"}},
		UnresolvedUserQuestions: []string{"what platform?", "which region?"},
		CurrentMoodContext:      &SessionMoodContext{Mood: "curious", Tone: "light"},
		ToolResultRefs:          toolRefs,
		CandidatePoolRefs:       toolRefs,
		LastResponseSummary:     ptrString("summary"),
		RawTurnWindow:           rawTurns,
		CompactionMetadata:      map[string]any{"stage": "initial"},
		PromptBudgetPct:         0.5,
	})
	if err != nil {
		t.Fatalf("UpsertSessionState error: %v", err)
	}
	if len(state.RecentTitleDecisionIDs) != 20 {
		t.Fatalf("recent decisions = %d, want 20", len(state.RecentTitleDecisionIDs))
	}
	if len(state.ToolResultRefs) != 20 || len(state.CandidatePoolRefs) != 20 {
		t.Fatalf("ref caps not applied: tool=%d candidate=%d", len(state.ToolResultRefs), len(state.CandidatePoolRefs))
	}
	if len(state.RawTurnWindow) != 6 {
		t.Fatalf("raw turns = %d, want 6", len(state.RawTurnWindow))
	}

	got, err := svc.GetSessionState(context.Background(), userID, conversationID)
	if err != nil {
		t.Fatalf("GetSessionState error: %v", err)
	}
	if got.ID == uuid.Nil || got.UserID != userID || got.ConversationID != conversationID {
		t.Fatalf("unexpected session state ids: %+v", got)
	}
	if got.CurrentIntent == nil || *got.CurrentIntent != "research anime" {
		t.Fatalf("unexpected current intent: %+v", got.CurrentIntent)
	}
	if len(got.RawTurnWindow) != 6 {
		t.Fatalf("retrieved raw turns = %d, want 6", len(got.RawTurnWindow))
	}

	if err := svc.DeleteSessionState(context.Background(), userID, conversationID); err != nil {
		t.Fatalf("DeleteSessionState error: %v", err)
	}
	if _, err := svc.GetSessionState(context.Background(), userID, conversationID); err == nil {
		t.Fatalf("GetSessionState after delete = nil error, want not found")
	}
}

func TestUpdateSessionStateMergesExistingState(t *testing.T) {
	store := newFakeStore()
	svc := &Service{store: store, now: time.Now}
	userID := uuid.New()
	conversationID := uuid.New()
	_, err := svc.UpsertSessionState(context.Background(), userID, conversationID, SessionStateInput{
		CurrentIntent:     ptrString("old intent"),
		ActiveConstraints: []string{"keep"},
		PromptBudgetPct:   0.1,
	})
	if err != nil {
		t.Fatalf("UpsertSessionState error: %v", err)
	}
	updated, err := svc.UpdateSessionState(context.Background(), userID, conversationID, SessionStateUpdate{
		CurrentIntent: ptrString("new intent"),
		RawTurnWindow: &[]SessionTurn{{Role: "user", Content: "1"}, {Role: "assistant", Content: "2"}, {Role: "user", Content: "3"}, {Role: "assistant", Content: "4"}, {Role: "user", Content: "5"}, {Role: "assistant", Content: "6"}, {Role: "user", Content: "7"}},
	})
	if err != nil {
		t.Fatalf("UpdateSessionState error: %v", err)
	}
	if updated.CurrentIntent == nil || *updated.CurrentIntent != "new intent" {
		t.Fatalf("current intent not updated: %+v", updated.CurrentIntent)
	}
	if len(updated.RawTurnWindow) != 6 {
		t.Fatalf("updated raw turns = %d, want 6", len(updated.RawTurnWindow))
	}
}

func TestCompactSessionStateForConversationPersistsRefsAndSummary(t *testing.T) {
	store := newFakeStore()
	userID := uuid.New()
	conversationID := uuid.New()
	factID := uuid.New()
	summaryID := uuid.New()
	store.facts[factID] = postgres.MemoryFact{
		ID:               pgUUID(factID),
		UserID:           pgUUID(userID),
		Category:         string(CategoryWesternTaste),
		TypedKey:         textPg(ptr("western.genre")),
		NormalizedValue:  textPg(ptr("drama")),
		Sensitivity:      SensitivityNormal,
		SourceType:       SourceTypeExplicit,
		Confidence:       0.8,
		Importance:       0.7,
		FirstObservedAt:  pgNow(time.Now().UTC()),
		LastReinforcedAt: pgNow(time.Now().UTC()),
		CreatedAt:        pgNow(time.Now().UTC()),
		UpdatedAt:        pgNow(time.Now().UTC()),
	}
	store.summaries[SummaryTypeWesternTaste] = postgres.MemorySummary{
		ID:           pgUUID(summaryID),
		UserID:       pgUUID(userID),
		SummaryType:  postgres.MemorySummaryTypeWesternTaste,
		SummaryText:  "western taste",
		FactIds:      jsonBytesUUID([]uuid.UUID{factID}),
		Version:      1,
		QualityScore: 0.9,
		GeneratedAt:  pgNow(time.Now().UTC()),
		CreatedAt:    pgNow(time.Now().UTC()),
		UpdatedAt:    pgNow(time.Now().UTC()),
	}
	_, err := svcWithStoredTurns(t, store, userID, conversationID)
	if err != nil {
		t.Fatalf("svcWithStoredTurns error: %v", err)
	}
	svc := &Service{store: store, now: func() time.Time { return time.Date(2026, 4, 5, 12, 0, 0, 0, time.UTC) }}
	result, err := svc.CompactSessionStateForConversation(context.Background(), userID, conversationID, "western drama", 5)
	if err != nil {
		t.Fatalf("CompactSessionStateForConversation error: %v", err)
	}
	if result.Summary == "" || len(result.FactRefs) == 0 || len(result.SummaryRefs) == 0 {
		t.Fatalf("unexpected compaction result: %+v", result)
	}
	state, err := svc.GetSessionState(context.Background(), userID, conversationID)
	if err != nil {
		t.Fatalf("GetSessionState error: %v", err)
	}
	if state.LastResponseSummary == nil || *state.LastResponseSummary != result.Summary {
		t.Fatalf("last_response_summary not persisted: %+v", state.LastResponseSummary)
	}
	if len(state.ToolResultRefs) == 0 || len(state.CandidatePoolRefs) == 0 {
		t.Fatalf("refs not persisted: %+v", state)
	}
	if len(state.RawTurnWindow) != 6 {
		t.Fatalf("raw turns after compact = %d, want 6", len(state.RawTurnWindow))
	}
	if state.LastCompactedAt == nil {
		t.Fatalf("last_compacted_at not persisted")
	}
	meta, ok := state.CompactionMetadata["fact_refs"].([]any)
	if !ok || len(meta) == 0 {
		t.Fatalf("compaction metadata missing fact refs: %+v", state.CompactionMetadata)
	}
}

func svcWithStoredTurns(t *testing.T, store *fakeStore, userID, conversationID uuid.UUID) (*Service, error) {
	t.Helper()
	rawTurns := make([]SessionTurn, 0, 8)
	for i := 0; i < 8; i++ {
		rawTurns = append(rawTurns, SessionTurn{Role: "user", Content: "turn", CreatedAt: time.Date(2026, 4, 5, 11, i, 0, 0, time.UTC)})
	}
	svc := &Service{store: store, now: func() time.Time { return time.Date(2026, 4, 5, 12, 0, 0, 0, time.UTC) }}
	_, err := svc.UpsertSessionState(context.Background(), userID, conversationID, SessionStateInput{RawTurnWindow: rawTurns, PromptBudgetPct: 0.4})
	return svc, err
}
