package memory

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

func (s *Service) ListMemorySummaries(ctx context.Context, userID uuid.UUID) ([]Summary, error) {
	if s.store == nil {
		return nil, fmt.Errorf("memory store is not configured")
	}
	rows, err := s.store.ListMemorySummaries(ctx, uuidToPgtype(userID))
	if err != nil {
		return nil, err
	}
	out := make([]Summary, 0, len(rows))
	for _, row := range rows {
		out = append(out, toSummary(row))
	}
	sortSummaries(out)
	return out, nil
}

func (s *Service) SearchMemory(ctx context.Context, userID uuid.UUID, query string, limit int) (RetrievalResult, error) {
	return s.retrieveMemory(ctx, userID, query, limit, false)
}

func (s *Service) GetMemoryContext(ctx context.Context, userID uuid.UUID, query string, limit int) (RetrievalResult, error) {
	return s.retrieveMemory(ctx, userID, query, limit, true)
}

func (s *Service) retrieveMemory(ctx context.Context, userID uuid.UUID, query string, limit int, includeFallback bool) (RetrievalResult, error) {
	if s.store == nil {
		return RetrievalResult{}, fmt.Errorf("memory store is not configured")
	}
	limit = clampContextLimit(limit)
	result, err := s.Retrieve(ctx, userID, query, RetrieveOptions{Limit: limit, EmbeddingConfig: s.embeddingConfig})
	if err == nil && (len(result.Facts) > 0 || len(result.Summaries) > 0) {
		return result, nil
	}
	if !includeFallback {
		return result, err
	}

	facts, factsErr := s.store.ListMemoryFactsForUser(ctx, uuidToPgtype(userID))
	if factsErr != nil {
		if err != nil {
			return RetrievalResult{}, err
		}
		return RetrievalResult{}, factsErr
	}
	summaries, summariesErr := s.ListMemorySummaries(ctx, userID)
	if summariesErr != nil {
		if err != nil {
			return RetrievalResult{}, err
		}
		return RetrievalResult{}, summariesErr
	}

	convertedFacts := make([]Fact, 0, len(facts))
	for _, fact := range facts {
		convertedFacts = append(convertedFacts, toFact(fact))
	}
	sortFacts(convertedFacts)
	convertedSummaries := append([]Summary(nil), summaries...)
	result = RetrievalResult{}
	for i, fact := range convertedFacts {
		if i >= limit {
			break
		}
		result.Facts = append(result.Facts, RetrievedFact{Fact: fact, Score: 0, Reasons: []string{"fallback:list"}})
	}
	for i, summary := range convertedSummaries {
		if len(result.Facts)+len(result.Summaries) >= limit {
			break
		}
		result.Summaries = append(result.Summaries, RetrievedSummary{Summary: summary, Score: 0, Reasons: []string{"fallback:list"}})
		if i >= limit {
			break
		}
	}
	return result, nil
}

type SessionCompactionResult struct {
	UserID      uuid.UUID       `json:"user_id"`
	Query       string          `json:"query,omitempty"`
	Limit       int             `json:"limit"`
	Summary     string          `json:"summary"`
	FactRefs    []uuid.UUID     `json:"fact_refs,omitempty"`
	SummaryRefs []uuid.UUID     `json:"summary_refs,omitempty"`
	Context     RetrievalResult `json:"context"`
	CreatedAt   time.Time       `json:"created_at"`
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

func (s *Service) ReindexUser(ctx context.Context, userID uuid.UUID, config EmbeddingConfig) ([]MemoryEmbeddingRecord, error) {
	if s.store == nil {
		return nil, fmt.Errorf("memory store is not configured")
	}
	if s.embedder == nil || s.index == nil {
		return nil, fmt.Errorf("memory embedder is not configured")
	}
	if err := validateEmbeddingConfig(config); err != nil {
		config = s.embeddingConfig
	}
	if err := validateEmbeddingConfig(config); err != nil {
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

func clampContextLimit(limit int) int {
	if limit <= 0 {
		return 10
	}
	if limit > 20 {
		return 20
	}
	return limit
}

func sortSummaries(summaries []Summary) {
	sort.SliceStable(summaries, func(i, j int) bool {
		if !summaries[i].GeneratedAt.Equal(summaries[j].GeneratedAt) {
			return summaries[i].GeneratedAt.After(summaries[j].GeneratedAt)
		}
		if !summaries[i].UpdatedAt.Equal(summaries[j].UpdatedAt) {
			return summaries[i].UpdatedAt.After(summaries[j].UpdatedAt)
		}
		if summaries[i].SummaryType != summaries[j].SummaryType {
			return summaries[i].SummaryType < summaries[j].SummaryType
		}
		return summaries[i].ID.String() < summaries[j].ID.String()
	})
}

func compactSessionSummary(query string, result RetrievalResult) string {
	parts := make([]string, 0, 5)
	for i, fact := range result.Facts {
		if i >= 3 {
			break
		}
		parts = append(parts, factCompactLabel(fact.Fact))
	}
	for i, summary := range result.Summaries {
		if i >= 2 {
			break
		}
		parts = append(parts, fmt.Sprintf("summary:%s", summary.Summary.SummaryType))
	}
	base := "compact session state"
	if trimmed := strings.TrimSpace(query); trimmed != "" {
		base = base + " for " + trimmed
	}
	if len(parts) == 0 {
		return base + ": no memory refs"
	}
	return base + ": " + strings.Join(parts, "; ")
}

func factCompactLabel(fact Fact) string {
	if fact.TypedKey != nil && fact.NormalizedValue != nil {
		return fmt.Sprintf("%s=%s", strings.TrimSpace(*fact.TypedKey), strings.TrimSpace(*fact.NormalizedValue))
	}
	if fact.Subject != nil || fact.Predicate != nil || fact.Object != nil {
		return strings.TrimSpace(strings.Join([]string{derefOrEmpty(fact.Subject), derefOrEmpty(fact.Predicate), derefOrEmpty(fact.Object)}, " "))
	}
	return string(fact.Category)
}

func derefOrEmpty(v *string) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(*v)
}
