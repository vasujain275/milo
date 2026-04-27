package memory

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/adapters/postgres"
)

func TestListMemorySummariesReturnsSortedSummaries(t *testing.T) {
	store := newFakeStore()
	userID := uuid.New()
	firstID := uuid.New()
	secondID := uuid.New()
	store.summaries[SummaryTypeWesternTaste] = postgres.MemorySummary{ID: pgUUID(firstID), UserID: pgUUID(userID), SummaryType: postgres.MemorySummaryTypeWesternTaste, SummaryText: "western", GeneratedAt: pgNow(time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)), UpdatedAt: pgNow(time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)), CreatedAt: pgNow(time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC))}
	store.summaries[SummaryTypeAnimeTaste] = postgres.MemorySummary{ID: pgUUID(secondID), UserID: pgUUID(userID), SummaryType: postgres.MemorySummaryTypeAnimeTaste, SummaryText: "anime", GeneratedAt: pgNow(time.Date(2026, 4, 2, 12, 0, 0, 0, time.UTC)), UpdatedAt: pgNow(time.Date(2026, 4, 2, 12, 0, 0, 0, time.UTC)), CreatedAt: pgNow(time.Date(2026, 4, 2, 12, 0, 0, 0, time.UTC))}
	svc := &Service{store: store, now: time.Now}

	summaries, err := svc.ListMemorySummaries(context.Background(), userID)
	if err != nil {
		t.Fatalf("ListMemorySummaries error: %v", err)
	}
	if len(summaries) != 2 {
		t.Fatalf("len(summaries) = %d, want 2", len(summaries))
	}
	if summaries[0].SummaryType != SummaryTypeAnimeTaste || summaries[1].SummaryType != SummaryTypeWesternTaste {
		t.Fatalf("summaries not sorted: %+v", summaries)
	}
}

func TestGetMemoryContextReturnsBoundedRetrievalResult(t *testing.T) {
	store := newFakeStore()
	userID := uuid.New()
	factID := uuid.New()
	summaryID := uuid.New()
	store.facts[factID] = postgres.MemoryFact{ID: pgUUID(factID), UserID: pgUUID(userID), Category: string(CategoryAnimeTaste), TypedKey: textPg(ptr("anime.genre")), NormalizedValue: textPg(ptr("mecha")), Sensitivity: SensitivityNormal, SourceType: SourceTypeExplicit, Confidence: 0.9, Importance: 0.9, FirstObservedAt: pgNow(time.Now().UTC()), LastReinforcedAt: pgNow(time.Now().UTC()), CreatedAt: pgNow(time.Now().UTC()), UpdatedAt: pgNow(time.Now().UTC())}
	store.summaries[SummaryTypeAnimeTaste] = postgres.MemorySummary{ID: pgUUID(summaryID), UserID: pgUUID(userID), SummaryType: postgres.MemorySummaryTypeAnimeTaste, SummaryText: "anime taste", FactIds: jsonBytesUUID([]uuid.UUID{factID}), Version: 1, QualityScore: 0.8, GeneratedAt: pgNow(time.Now().UTC()), CreatedAt: pgNow(time.Now().UTC()), UpdatedAt: pgNow(time.Now().UTC())}
	svc := &Service{store: store, now: time.Now}

	result, err := svc.GetMemoryContext(context.Background(), userID, "mecha anime", 1)
	if err != nil {
		t.Fatalf("GetMemoryContext error: %v", err)
	}
	if len(result.Facts)+len(result.Summaries) != 1 {
		t.Fatalf("result size = %d, want 1", len(result.Facts)+len(result.Summaries))
	}
}

func TestCompactSessionStateBuildsSummaryAndRefs(t *testing.T) {
	store := newFakeStore()
	userID := uuid.New()
	factID := uuid.New()
	summaryID := uuid.New()
	store.facts[factID] = postgres.MemoryFact{ID: pgUUID(factID), UserID: pgUUID(userID), Category: string(CategoryWesternTaste), TypedKey: textPg(ptr("western.genre")), NormalizedValue: textPg(ptr("drama")), Sensitivity: SensitivityNormal, SourceType: SourceTypeExplicit, Confidence: 0.8, Importance: 0.7, FirstObservedAt: pgNow(time.Now().UTC()), LastReinforcedAt: pgNow(time.Now().UTC()), CreatedAt: pgNow(time.Now().UTC()), UpdatedAt: pgNow(time.Now().UTC())}
	store.summaries[SummaryTypeWesternTaste] = postgres.MemorySummary{ID: pgUUID(summaryID), UserID: pgUUID(userID), SummaryType: postgres.MemorySummaryTypeWesternTaste, SummaryText: "western taste", FactIds: jsonBytesUUID([]uuid.UUID{factID}), Version: 1, QualityScore: 0.9, GeneratedAt: pgNow(time.Now().UTC()), CreatedAt: pgNow(time.Now().UTC()), UpdatedAt: pgNow(time.Now().UTC())}
	svc := &Service{store: store, now: func() time.Time { return time.Date(2026, 4, 3, 12, 0, 0, 0, time.UTC) }}

	state, err := svc.CompactSessionState(context.Background(), userID, "western drama", 5)
	if err != nil {
		t.Fatalf("CompactSessionState error: %v", err)
	}
	if len(state.FactRefs) == 0 || len(state.SummaryRefs) == 0 {
		t.Fatalf("missing refs: %+v", state)
	}
	if !strings.Contains(state.Summary, "western") {
		t.Fatalf("summary missing compacted content: %q", state.Summary)
	}
}

func TestReindexUserRequiresConfiguredEmbedder(t *testing.T) {
	store := newFakeStore()
	userID := uuid.New()
	svc := &Service{store: store, now: time.Now}

	_, err := svc.ReindexUser(context.Background(), userID, EmbeddingConfig{})
	if err == nil || !strings.Contains(err.Error(), "memory embedder is not configured") {
		t.Fatalf("ReindexUser error = %v, want memory embedder is not configured", err)
	}
}
