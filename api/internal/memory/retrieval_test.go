package memory

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/adapters/postgres"
)

type fakeEmbedder struct {
	inputs []EmbeddingInput
	vec    EmbeddingVector
}

func (f *fakeEmbedder) Embed(_ context.Context, input EmbeddingInput) (EmbeddingVector, error) {
	f.inputs = append(f.inputs, input)
	if f.vec != nil {
		return append(EmbeddingVector(nil), f.vec...), nil
	}
	return testEmbeddingVector(1), nil
}

func testEmbeddingVector(seed float32) EmbeddingVector {
	vec := make(EmbeddingVector, SupportedEmbeddingDims)
	vec[0] = seed
	return vec
}

type fakeIndex struct {
	upserts []MemoryEmbeddingUpsertInput
	hits    []MemoryEmbeddingSearchHit
}

func (f *fakeIndex) UpsertMemoryEmbedding(_ context.Context, input MemoryEmbeddingUpsertInput) (MemoryEmbeddingRecord, error) {
	f.upserts = append(f.upserts, input)
	id := uuid.New()
	return MemoryEmbeddingRecord{ID: id, UserID: input.UserID, MemoryFactID: input.MemoryFactID, MemorySummaryID: input.MemorySummaryID, Provider: input.Provider, Model: input.Model, Dims: input.Dims, ContentHash: input.ContentHash, SourceTextHash: input.SourceTextHash, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}, nil
}

func (f *fakeIndex) SearchMemoryEmbeddings(_ context.Context, input SearchMemoryEmbeddingsInput) ([]MemoryEmbeddingSearchHit, error) {
	return append([]MemoryEmbeddingSearchHit(nil), f.hits...), nil
}

func TestIndexFactStoresEmbeddingMetadata(t *testing.T) {
	store := newFakeStore()
	factID := uuid.New()
	userID := uuid.New()
	store.facts[factID] = postgres.MemoryFact{ID: pgUUID(factID), UserID: pgUUID(userID), Category: string(CategoryAnimeTaste), TypedKey: textPg(ptr("anime.genre")), NormalizedValue: textPg(ptr("sci-fi")), Sensitivity: SensitivityNormal, SourceType: SourceTypeExplicit, Confidence: 0.9, Importance: 0.8, FirstObservedAt: pgNow(time.Now().UTC()), LastReinforcedAt: pgNow(time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)), CreatedAt: pgNow(time.Now().UTC()), UpdatedAt: pgNow(time.Now().UTC())}
	index := &fakeIndex{}
	embedder := &fakeEmbedder{vec: testEmbeddingVector(0.1)}
	svc := &Service{store: store, index: index, embedder: embedder, now: func() time.Time { return time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC) }}

	cfg := EmbeddingConfig{Provider: "openai", Model: "text-embedding-3-small", Dims: SupportedEmbeddingDims}
	rec, err := svc.IndexFact(context.Background(), userID, factID, cfg)
	if err != nil {
		t.Fatalf("IndexFact error: %v", err)
	}
	if len(store.deletedEmbeddings) != 1 {
		t.Fatalf("deleted embeddings = %d, want 1", len(store.deletedEmbeddings))
	}
	if len(index.upserts) != 1 {
		t.Fatalf("upserts = %d, want 1", len(index.upserts))
	}
	got := index.upserts[0]
	if got.Provider != cfg.Provider || got.Model != cfg.Model || got.Dims != cfg.Dims {
		t.Fatalf("embedding config not stored: %+v", got)
	}
	if got.MemoryFactID == nil || *got.MemoryFactID != factID {
		t.Fatalf("fact id not stored: %+v", got)
	}
	if got.ContentHash == "" || got.SourceTextHash == "" {
		t.Fatalf("embedding hashes missing: %+v", got)
	}
	if rec.Provider != cfg.Provider || rec.Model != cfg.Model || rec.Dims != cfg.Dims {
		t.Fatalf("returned embedding record mismatch: %+v", rec)
	}
}

func TestIndexSummaryStoresEmbeddingMetadata(t *testing.T) {
	store := newFakeStore()
	summaryID := uuid.New()
	userID := uuid.New()
	store.summaries[SummaryTypeAnimeTaste] = postgres.MemorySummary{ID: pgUUID(summaryID), UserID: pgUUID(userID), SummaryType: postgres.MemorySummaryTypeAnimeTaste, SummaryText: "anime taste summary", FactIds: jsonBytesUUID([]uuid.UUID{uuid.New()}), Version: 1, QualityScore: 0.8, GeneratedAt: pgNow(time.Now().UTC()), CreatedAt: pgNow(time.Now().UTC()), UpdatedAt: pgNow(time.Now().UTC())}
	index := &fakeIndex{}
	embedder := &fakeEmbedder{vec: testEmbeddingVector(0.3)}
	svc := &Service{store: store, index: index, embedder: embedder, now: time.Now}

	cfg := EmbeddingConfig{Provider: "openai", Model: "text-embedding-3-small", Dims: SupportedEmbeddingDims}
	if _, err := svc.IndexSummary(context.Background(), userID, summaryID, cfg); err != nil {
		t.Fatalf("IndexSummary error: %v", err)
	}
	if len(store.deletedEmbeddings) != 1 {
		t.Fatalf("deleted embeddings = %d, want 1", len(store.deletedEmbeddings))
	}
	if len(index.upserts) != 1 {
		t.Fatalf("upserts = %d, want 1", len(index.upserts))
	}
	got := index.upserts[0]
	if got.MemorySummaryID == nil || *got.MemorySummaryID != summaryID {
		t.Fatalf("summary id not stored: %+v", got)
	}
	if got.Provider != cfg.Provider || got.Model != cfg.Model || got.Dims != cfg.Dims {
		t.Fatalf("embedding config not stored: %+v", got)
	}
}

func TestRetrieveRanksExplicitAndAvoidances(t *testing.T) {
	store := newFakeStore()
	userID := uuid.New()
	now := time.Date(2026, 4, 10, 12, 0, 0, 0, time.UTC)

	explicitID := uuid.New()
	inferredID := uuid.New()
	avoidID := uuid.New()
	recentID := uuid.New()
	oldID := uuid.New()
	store.facts[explicitID] = postgres.MemoryFact{ID: pgUUID(explicitID), UserID: pgUUID(userID), Category: string(CategoryAnimeTaste), TypedKey: textPg(ptr("anime.genre")), NormalizedValue: textPg(ptr("sci-fi")), Sensitivity: SensitivityNormal, SourceType: SourceTypeExplicit, Confidence: 0.8, Importance: 0.7, FirstObservedAt: pgNow(now.Add(-72 * time.Hour)), LastReinforcedAt: pgNow(now.Add(-24 * time.Hour)), CreatedAt: pgNow(now.Add(-72 * time.Hour)), UpdatedAt: pgNow(now.Add(-24 * time.Hour))}
	store.facts[inferredID] = postgres.MemoryFact{ID: pgUUID(inferredID), UserID: pgUUID(userID), Category: string(CategoryAnimeTaste), TypedKey: textPg(ptr("anime.genre")), NormalizedValue: textPg(ptr("sci-fi")), Sensitivity: SensitivityNormal, SourceType: SourceTypeInferred, Confidence: 0.9, Importance: 0.7, FirstObservedAt: pgNow(now.Add(-72 * time.Hour)), LastReinforcedAt: pgNow(now.Add(-24 * time.Hour)), CreatedAt: pgNow(now.Add(-72 * time.Hour)), UpdatedAt: pgNow(now.Add(-24 * time.Hour))}
	store.facts[avoidID] = postgres.MemoryFact{ID: pgUUID(avoidID), UserID: pgUUID(userID), Category: string(CategoryAvoidances), TypedKey: textPg(ptr("avoid.genre")), NormalizedValue: textPg(ptr("gore")), Sensitivity: SensitivityNormal, SourceType: SourceTypeExplicit, Confidence: 0.7, Importance: 0.9, FirstObservedAt: pgNow(now.Add(-48 * time.Hour)), LastReinforcedAt: pgNow(now.Add(-2 * time.Hour)), CreatedAt: pgNow(now.Add(-48 * time.Hour)), UpdatedAt: pgNow(now.Add(-2 * time.Hour))}
	store.facts[recentID] = postgres.MemoryFact{ID: pgUUID(recentID), UserID: pgUUID(userID), Category: string(CategoryWesternTaste), TypedKey: textPg(ptr("western.genre")), NormalizedValue: textPg(ptr("sci-fi")), Sensitivity: SensitivityNormal, SourceType: SourceTypeExplicit, Confidence: 0.6, Importance: 0.4, FirstObservedAt: pgNow(now.Add(-2 * time.Hour)), LastReinforcedAt: pgNow(now.Add(-1 * time.Minute)), CreatedAt: pgNow(now.Add(-2 * time.Hour)), UpdatedAt: pgNow(now.Add(-1 * time.Minute))}
	store.facts[oldID] = postgres.MemoryFact{ID: pgUUID(oldID), UserID: pgUUID(userID), Category: string(CategoryWesternTaste), TypedKey: textPg(ptr("western.genre")), NormalizedValue: textPg(ptr("action")), Sensitivity: SensitivityNormal, SourceType: SourceTypeExplicit, Confidence: 0.4, Importance: 0.1, FirstObservedAt: pgNow(now.Add(-15 * 24 * time.Hour)), LastReinforcedAt: pgNow(now.Add(-15 * 24 * time.Hour)), CreatedAt: pgNow(now.Add(-15 * 24 * time.Hour)), UpdatedAt: pgNow(now.Add(-15 * 24 * time.Hour))}

	summaryID := uuid.New()
	store.summaries[SummaryTypeAnimeTaste] = postgres.MemorySummary{ID: pgUUID(summaryID), UserID: pgUUID(userID), SummaryType: postgres.MemorySummaryTypeAnimeTaste, SummaryText: "anime taste summary", FactIds: jsonBytesUUID([]uuid.UUID{explicitID}), Version: 1, QualityScore: 0.8, GeneratedAt: pgNow(now.Add(-time.Hour)), RefreshedAt: pgNow(now.Add(-time.Hour)), CreatedAt: pgNow(now.Add(-time.Hour)), UpdatedAt: pgNow(now.Add(-time.Hour))}

	index := &fakeIndex{hits: []MemoryEmbeddingSearchHit{{MemoryFactID: &avoidID, Distance: 0.05}, {MemoryFactID: &explicitID, Distance: 0.05}, {MemoryFactID: &inferredID, Distance: 0.05}, {MemorySummaryID: &summaryID, Distance: 0.08}}}
	embedder := &fakeEmbedder{vec: testEmbeddingVector(1)}
	svc := &Service{store: store, index: index, embedder: embedder, ranker: DefaultMemoryRanker{Now: func() time.Time { return now }}, now: func() time.Time { return now }}

	result, err := svc.Retrieve(context.Background(), userID, "what should I avoid in anime", RetrieveOptions{Limit: 2, EmbeddingConfig: EmbeddingConfig{Provider: "openai", Model: "text-embedding-3-small", Dims: SupportedEmbeddingDims}})
	if err != nil {
		t.Fatalf("Retrieve error: %v", err)
	}
	if len(result.Facts)+len(result.Summaries) != 2 {
		t.Fatalf("result size = %d, want 2", len(result.Facts)+len(result.Summaries))
	}
	if len(result.Facts) == 0 || result.Facts[0].Fact.ID != avoidID {
		t.Fatalf("avoidance fact should rank first: %+v", result)
	}
	if len(result.Summaries) > 0 && result.Summaries[0].Score < 0 {
		t.Fatalf("summary score should be non-negative: %+v", result.Summaries[0])
	}
}

func TestRetrieveExplicitBeatsInferredWhenSimilar(t *testing.T) {
	store := newFakeStore()
	userID := uuid.New()
	now := time.Date(2026, 4, 10, 12, 0, 0, 0, time.UTC)
	explicitID := uuid.New()
	inferredID := uuid.New()
	store.facts[explicitID] = postgres.MemoryFact{ID: pgUUID(explicitID), UserID: pgUUID(userID), Category: string(CategoryAnimeTaste), TypedKey: textPg(ptr("anime.genre")), NormalizedValue: textPg(ptr("mecha")), Sensitivity: SensitivityNormal, SourceType: SourceTypeExplicit, Confidence: 0.6, Importance: 0.6, FirstObservedAt: pgNow(now.Add(-10 * time.Hour)), LastReinforcedAt: pgNow(now.Add(-5 * time.Hour)), CreatedAt: pgNow(now.Add(-10 * time.Hour)), UpdatedAt: pgNow(now.Add(-5 * time.Hour))}
	store.facts[inferredID] = postgres.MemoryFact{ID: pgUUID(inferredID), UserID: pgUUID(userID), Category: string(CategoryAnimeTaste), TypedKey: textPg(ptr("anime.genre")), NormalizedValue: textPg(ptr("mecha")), Sensitivity: SensitivityNormal, SourceType: SourceTypeInferred, Confidence: 0.95, Importance: 0.6, FirstObservedAt: pgNow(now.Add(-10 * time.Hour)), LastReinforcedAt: pgNow(now.Add(-5 * time.Hour)), CreatedAt: pgNow(now.Add(-10 * time.Hour)), UpdatedAt: pgNow(now.Add(-5 * time.Hour))}
	index := &fakeIndex{hits: []MemoryEmbeddingSearchHit{{MemoryFactID: &explicitID, Distance: 0.02}, {MemoryFactID: &inferredID, Distance: 0.02}}}
	svc := &Service{store: store, index: index, embedder: &fakeEmbedder{vec: testEmbeddingVector(1)}, ranker: DefaultMemoryRanker{Now: func() time.Time { return now }}, now: func() time.Time { return now }}

	result, err := svc.Retrieve(context.Background(), userID, "anime mecha preference", RetrieveOptions{Limit: 1, EmbeddingConfig: EmbeddingConfig{Provider: "openai", Model: "text-embedding-3-small", Dims: SupportedEmbeddingDims}})
	if err != nil {
		t.Fatalf("Retrieve error: %v", err)
	}
	if len(result.Facts) != 1 {
		t.Fatalf("facts = %d, want 1", len(result.Facts))
	}
	if result.Facts[0].Fact.ID != explicitID {
		t.Fatalf("explicit fact should outrank inferred: %+v", result.Facts[0])
	}
}

func TestRetrieveRecencyAndImportanceBoost(t *testing.T) {
	store := newFakeStore()
	userID := uuid.New()
	now := time.Date(2026, 4, 10, 12, 0, 0, 0, time.UTC)
	recentID := uuid.New()
	oldID := uuid.New()
	store.facts[recentID] = postgres.MemoryFact{ID: pgUUID(recentID), UserID: pgUUID(userID), Category: string(CategoryWesternTaste), TypedKey: textPg(ptr("western.genre")), NormalizedValue: textPg(ptr("drama")), Sensitivity: SensitivityNormal, SourceType: SourceTypeExplicit, Confidence: 0.5, Importance: 0.9, FirstObservedAt: pgNow(now.Add(-1 * time.Hour)), LastReinforcedAt: pgNow(now.Add(-1 * time.Hour)), CreatedAt: pgNow(now.Add(-1 * time.Hour)), UpdatedAt: pgNow(now.Add(-1 * time.Hour))}
	store.facts[oldID] = postgres.MemoryFact{ID: pgUUID(oldID), UserID: pgUUID(userID), Category: string(CategoryWesternTaste), TypedKey: textPg(ptr("western.genre")), NormalizedValue: textPg(ptr("drama")), Sensitivity: SensitivityNormal, SourceType: SourceTypeExplicit, Confidence: 0.9, Importance: 0.1, FirstObservedAt: pgNow(now.Add(-14 * 24 * time.Hour)), LastReinforcedAt: pgNow(now.Add(-14 * 24 * time.Hour)), CreatedAt: pgNow(now.Add(-14 * 24 * time.Hour)), UpdatedAt: pgNow(now.Add(-14 * 24 * time.Hour))}
	index := &fakeIndex{hits: []MemoryEmbeddingSearchHit{{MemoryFactID: &recentID, Distance: 0.05}, {MemoryFactID: &oldID, Distance: 0.05}}}
	svc := &Service{store: store, index: index, embedder: &fakeEmbedder{vec: testEmbeddingVector(1)}, ranker: DefaultMemoryRanker{Now: func() time.Time { return now }}, now: func() time.Time { return now }}

	result, err := svc.Retrieve(context.Background(), userID, "western drama", RetrieveOptions{Limit: 1, EmbeddingConfig: EmbeddingConfig{Provider: "openai", Model: "text-embedding-3-small", Dims: SupportedEmbeddingDims}})
	if err != nil {
		t.Fatalf("Retrieve error: %v", err)
	}
	if len(result.Facts) != 1 || result.Facts[0].Fact.ID != recentID {
		t.Fatalf("recent fact should outrank old fact: %+v", result.Facts)
	}
}

func TestIndexFactRejectsUnsupportedDims(t *testing.T) {
	store := newFakeStore()
	factID := uuid.New()
	userID := uuid.New()
	store.facts[factID] = postgres.MemoryFact{ID: pgUUID(factID), UserID: pgUUID(userID), Category: string(CategoryAnimeTaste), TypedKey: textPg(ptr("anime.genre")), NormalizedValue: textPg(ptr("sci-fi")), Sensitivity: SensitivityNormal, SourceType: SourceTypeExplicit, Confidence: 0.9, Importance: 0.8, FirstObservedAt: pgNow(time.Now().UTC()), LastReinforcedAt: pgNow(time.Now().UTC()), CreatedAt: pgNow(time.Now().UTC()), UpdatedAt: pgNow(time.Now().UTC())}
	svc := &Service{store: store, index: &fakeIndex{}, embedder: &fakeEmbedder{}, now: time.Now}
	_, err := svc.IndexFact(context.Background(), userID, factID, EmbeddingConfig{Provider: "openai", Model: "text-embedding-3-small", Dims: 3})
	if err == nil {
		t.Fatal("expected unsupported dims error")
	}
}

func TestPublicEmbeddingTypesDoNotExposePgvector(t *testing.T) {
	types := []any{EmbeddingInput{}, MemoryEmbeddingUpsertInput{}, MemoryEmbeddingRecord{}, MemoryEmbeddingSearchHit{}, RetrieveOptions{}, RetrievedFact{}, RetrievedSummary{}, RetrievalResult{}}
	for _, sample := range types {
		typ := reflect.TypeOf(sample)
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			if field.Type.PkgPath() == "github.com/pgvector/pgvector-go" {
				t.Fatalf("%s exposes pgvector type on field %s", typ.Name(), field.Name)
			}
		}
	}
}
