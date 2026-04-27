package memory

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/adapters/postgres"
)

func (s *Service) IndexFact(ctx context.Context, userID uuid.UUID, factID uuid.UUID, config EmbeddingConfig) (MemoryEmbeddingRecord, error) {
	if err := validateEmbeddingConfig(config); err != nil {
		return MemoryEmbeddingRecord{}, err
	}
	if s.embedder == nil {
		return MemoryEmbeddingRecord{}, fmt.Errorf("memory embedder is not configured")
	}
	if s.store == nil || s.index == nil {
		return MemoryEmbeddingRecord{}, fmt.Errorf("memory store is not configured")
	}
	fact, err := s.store.GetMemoryFact(ctx, postgres.GetMemoryFactParams{ID: uuidToPgtype(factID), UserID: uuidToPgtype(userID)})
	if err != nil {
		return MemoryEmbeddingRecord{}, err
	}
	text := BuildEmbeddingText(toFact(fact))
	vec, err := s.embedder.Embed(ctx, EmbeddingInput{EmbeddingConfig: config, Text: text})
	if err != nil {
		return MemoryEmbeddingRecord{}, err
	}
	if err := validateEmbeddingVector(vec, config); err != nil {
		return MemoryEmbeddingRecord{}, err
	}
	if err := s.store.DeleteMemoryEmbeddingsForFact(ctx, postgres.DeleteMemoryEmbeddingsForFactParams{UserID: uuidToPgtype(userID), MemoryFactID: uuidToPgtype(factID)}); err != nil {
		return MemoryEmbeddingRecord{}, err
	}
	return s.index.UpsertMemoryEmbedding(ctx, MemoryEmbeddingUpsertInput{
		UserID:          userID,
		MemoryFactID:    &factID,
		EmbeddingConfig: config,
		Embedding:       vec,
		ContentHash:     contentHash("fact", factID.String(), config.Provider, config.Model, fmt.Sprintf("%d", config.Dims), text),
		SourceTextHash:  contentHash(text),
	})
}

func (s *Service) IndexSummary(ctx context.Context, userID uuid.UUID, summaryID uuid.UUID, config EmbeddingConfig) (MemoryEmbeddingRecord, error) {
	if err := validateEmbeddingConfig(config); err != nil {
		return MemoryEmbeddingRecord{}, err
	}
	if s.embedder == nil {
		return MemoryEmbeddingRecord{}, fmt.Errorf("memory embedder is not configured")
	}
	if s.store == nil || s.index == nil {
		return MemoryEmbeddingRecord{}, fmt.Errorf("memory store is not configured")
	}
	summary, err := s.store.GetMemorySummary(ctx, postgres.GetMemorySummaryParams{ID: uuidToPgtype(summaryID), UserID: uuidToPgtype(userID)})
	if err != nil {
		return MemoryEmbeddingRecord{}, err
	}
	text := BuildEmbeddingText(toSummary(summary))
	vec, err := s.embedder.Embed(ctx, EmbeddingInput{EmbeddingConfig: config, Text: text})
	if err != nil {
		return MemoryEmbeddingRecord{}, err
	}
	if err := validateEmbeddingVector(vec, config); err != nil {
		return MemoryEmbeddingRecord{}, err
	}
	if err := s.store.DeleteMemoryEmbeddingsForSummary(ctx, postgres.DeleteMemoryEmbeddingsForSummaryParams{UserID: uuidToPgtype(userID), MemorySummaryID: uuidToPgtype(summaryID)}); err != nil {
		return MemoryEmbeddingRecord{}, err
	}
	return s.index.UpsertMemoryEmbedding(ctx, MemoryEmbeddingUpsertInput{
		UserID:          userID,
		MemorySummaryID: &summaryID,
		EmbeddingConfig: config,
		Embedding:       vec,
		ContentHash:     contentHash("summary", summaryID.String(), config.Provider, config.Model, fmt.Sprintf("%d", config.Dims), text),
		SourceTextHash:  contentHash(text),
	})
}

func (s *Service) ReindexUser(ctx context.Context, userID uuid.UUID, config EmbeddingConfig) ([]MemoryEmbeddingRecord, error) {
	if err := validateEmbeddingConfig(config); err != nil {
		return nil, err
	}
	if s.store == nil {
		return nil, fmt.Errorf("memory store is not configured")
	}
	if s.embedder == nil || s.index == nil {
		return nil, fmt.Errorf("memory embedder is not configured")
	}
	facts, err := s.store.ListMemoryFactsForUser(ctx, uuidToPgtype(userID))
	if err != nil {
		return nil, err
	}
	summaries, err := s.store.ListMemorySummaries(ctx, uuidToPgtype(userID))
	if err != nil {
		return nil, err
	}
	out := make([]MemoryEmbeddingRecord, 0, len(facts)+len(summaries))
	for _, fact := range facts {
		record, err := s.IndexFact(ctx, userID, uuid.UUID(fact.ID.Bytes), config)
		if err != nil {
			return nil, err
		}
		out = append(out, record)
	}
	for _, summary := range summaries {
		record, err := s.IndexSummary(ctx, userID, uuid.UUID(summary.ID.Bytes), config)
		if err != nil {
			return nil, err
		}
		out = append(out, record)
	}
	return out, nil
}

func (s *Service) Retrieve(ctx context.Context, userID uuid.UUID, query string, options RetrieveOptions) (RetrievalResult, error) {
	if s.store == nil {
		return RetrievalResult{}, fmt.Errorf("memory store is not configured")
	}
	useVectorSearch := strings.TrimSpace(options.Provider) != "" || strings.TrimSpace(options.Model) != "" || options.Dims > 0
	if useVectorSearch {
		if err := validateEmbeddingConfig(options.EmbeddingConfig); err != nil {
			return RetrievalResult{}, err
		}
	}
	if s.ranker == nil {
		s.ranker = DefaultMemoryRanker{Now: func() time.Time { return s.now() }}
	}
	limit := options.Limit
	if limit <= 0 {
		limit = 5
	}
	facts, err := s.store.ListMemoryFactsForUser(ctx, uuidToPgtype(userID))
	if err != nil {
		return RetrievalResult{}, err
	}
	summaries, err := s.store.ListMemorySummaries(ctx, uuidToPgtype(userID))
	if err != nil {
		return RetrievalResult{}, err
	}

	factByID := map[uuid.UUID]Fact{}
	for _, fact := range facts {
		converted := toFact(fact)
		factByID[converted.ID] = converted
	}
	summaryByID := map[uuid.UUID]Summary{}
	for _, summary := range summaries {
		converted := toSummary(summary)
		summaryByID[converted.ID] = converted
	}

	var hits []MemoryEmbeddingSearchHit
	var searchErr error
	if s.embedder != nil && s.index != nil && useVectorSearch {
		vec, err := s.embedder.Embed(ctx, EmbeddingInput{EmbeddingConfig: options.EmbeddingConfig, Text: query})
		if err != nil {
			return RetrievalResult{}, err
		}
		if err := validateEmbeddingVector(vec, options.EmbeddingConfig); err != nil {
			return RetrievalResult{}, err
		}
		hits, searchErr = s.index.SearchMemoryEmbeddings(ctx, SearchMemoryEmbeddingsInput{UserID: userID, EmbeddingConfig: options.EmbeddingConfig, Embedding: vec, Limit: int32(limit * 3)})
	}
	if searchErr != nil {
		hits = nil
	}

	factDistances := map[uuid.UUID]*float64{}
	summaryDistances := map[uuid.UUID]*float64{}
	for _, hit := range hits {
		if hit.MemoryFactID != nil {
			factDistances[*hit.MemoryFactID] = vectorDistancePtr(hit.Distance)
		}
		if hit.MemorySummaryID != nil {
			summaryDistances[*hit.MemorySummaryID] = vectorDistancePtr(hit.Distance)
		}
	}

	rankedFacts := make([]RankedFact, 0, len(facts))
	for _, fact := range factByID {
		if dist, ok := factDistances[fact.ID]; ok || len(hits) == 0 {
			rankedFacts = append(rankedFacts, s.ranker.RankFact(query, fact, dist, s.now()))
		}
	}
	if len(rankedFacts) == 0 {
		for _, fact := range factByID {
			rankedFacts = append(rankedFacts, s.ranker.RankFact(query, fact, nil, s.now()))
		}
	}

	rankedSummaries := make([]RankedSummary, 0, len(summaries))
	for _, summary := range summaryByID {
		if dist, ok := summaryDistances[summary.ID]; ok || len(hits) == 0 {
			rankedSummaries = append(rankedSummaries, s.ranker.RankSummary(query, summary, dist, s.now()))
		}
	}
	if len(rankedSummaries) == 0 {
		for _, summary := range summaryByID {
			rankedSummaries = append(rankedSummaries, s.ranker.RankSummary(query, summary, nil, s.now()))
		}
	}

	sort.SliceStable(rankedFacts, func(i, j int) bool {
		if rankedFacts[i].Score != rankedFacts[j].Score {
			return rankedFacts[i].Score > rankedFacts[j].Score
		}
		return rankedFacts[i].Fact.ID.String() < rankedFacts[j].Fact.ID.String()
	})
	sort.SliceStable(rankedSummaries, func(i, j int) bool {
		if rankedSummaries[i].Score != rankedSummaries[j].Score {
			return rankedSummaries[i].Score > rankedSummaries[j].Score
		}
		return rankedSummaries[i].Summary.ID.String() < rankedSummaries[j].Summary.ID.String()
	})

	combined := make([]any, 0, len(rankedFacts)+len(rankedSummaries))
	for _, fact := range rankedFacts {
		combined = append(combined, fact)
	}
	for _, summary := range rankedSummaries {
		combined = append(combined, summary)
	}
	sort.SliceStable(combined, func(i, j int) bool {
		scoreI := 0.0
		scoreJ := 0.0
		if fact, ok := combined[i].(RankedFact); ok {
			scoreI = fact.Score
		} else if summary, ok := combined[i].(RankedSummary); ok {
			scoreI = summary.Score
		}
		if fact, ok := combined[j].(RankedFact); ok {
			scoreJ = fact.Score
		} else if summary, ok := combined[j].(RankedSummary); ok {
			scoreJ = summary.Score
		}
		if scoreI != scoreJ {
			return scoreI > scoreJ
		}
		return i < j
	})

	result := RetrievalResult{}
	for _, item := range combined {
		if len(result.Facts)+len(result.Summaries) >= limit {
			break
		}
		switch v := item.(type) {
		case RankedFact:
			result.Facts = append(result.Facts, RetrievedFact{Fact: v.Fact, Score: v.Score, Distance: v.Distance, Reasons: v.Reasons})
		case RankedSummary:
			result.Summaries = append(result.Summaries, RetrievedSummary{Summary: v.Summary, Score: v.Score, Distance: v.Distance, Reasons: v.Reasons})
		}
	}
	return result, nil
}
