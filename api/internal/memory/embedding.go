package memory

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pgvector/pgvector-go"
)

const SupportedEmbeddingDims int32 = 1536

type EmbeddingVector []float32

type EmbeddingConfig struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Dims     int32  `json:"dims"`
}

type EmbeddingInput struct {
	EmbeddingConfig
	Text string `json:"text"`
}

type Embedder interface {
	Embed(ctx context.Context, input EmbeddingInput) (EmbeddingVector, error)
}

type MemoryIndex interface {
	UpsertMemoryEmbedding(ctx context.Context, input MemoryEmbeddingUpsertInput) (MemoryEmbeddingRecord, error)
	SearchMemoryEmbeddings(ctx context.Context, input SearchMemoryEmbeddingsInput) ([]MemoryEmbeddingSearchHit, error)
}

type MemoryRetriever interface {
	Retrieve(ctx context.Context, userID uuid.UUID, query string, options RetrieveOptions) (RetrievalResult, error)
}

type MemoryRanker interface {
	RankFact(query string, fact Fact, distance *float64, now time.Time) RankedFact
	RankSummary(query string, summary Summary, distance *float64, now time.Time) RankedSummary
}

type MemoryEmbeddingUpsertInput struct {
	UserID          uuid.UUID
	MemoryFactID    *uuid.UUID
	MemorySummaryID *uuid.UUID
	EmbeddingConfig
	Embedding      EmbeddingVector
	ContentHash    string
	SourceTextHash string
}

type MemoryEmbeddingRecord struct {
	ID              uuid.UUID  `json:"id"`
	UserID          uuid.UUID  `json:"user_id"`
	MemoryFactID    *uuid.UUID `json:"memory_fact_id,omitempty"`
	MemorySummaryID *uuid.UUID `json:"memory_summary_id,omitempty"`
	Provider        string     `json:"provider"`
	Model           string     `json:"model"`
	Dims            int32      `json:"dims"`
	ContentHash     string     `json:"content_hash"`
	SourceTextHash  string     `json:"source_text_hash"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type SearchMemoryEmbeddingsInput struct {
	UserID uuid.UUID
	EmbeddingConfig
	Embedding EmbeddingVector
	Limit     int32
}

type MemoryEmbeddingSearchHit struct {
	ID              uuid.UUID  `json:"id"`
	UserID          uuid.UUID  `json:"user_id"`
	MemoryFactID    *uuid.UUID `json:"memory_fact_id,omitempty"`
	MemorySummaryID *uuid.UUID `json:"memory_summary_id,omitempty"`
	Provider        string     `json:"provider"`
	Model           string     `json:"model"`
	Dims            int32      `json:"dims"`
	ContentHash     string     `json:"content_hash"`
	SourceTextHash  string     `json:"source_text_hash"`
	Distance        float64    `json:"distance"`
}

type RetrieveOptions struct {
	Limit int
	EmbeddingConfig
}

type RetrievedFact struct {
	Fact     Fact     `json:"fact"`
	Score    float64  `json:"score"`
	Distance *float64 `json:"distance,omitempty"`
	Reasons  []string `json:"reasons,omitempty"`
}

type RetrievedSummary struct {
	Summary  Summary  `json:"summary"`
	Score    float64  `json:"score"`
	Distance *float64 `json:"distance,omitempty"`
	Reasons  []string `json:"reasons,omitempty"`
}

type RetrievalResult struct {
	Facts     []RetrievedFact    `json:"facts,omitempty"`
	Summaries []RetrievedSummary `json:"summaries,omitempty"`
}

type RankedFact struct {
	Fact     Fact
	Score    float64
	Distance *float64
	Reasons  []string
}

type RankedSummary struct {
	Summary  Summary
	Score    float64
	Distance *float64
	Reasons  []string
}

func BuildEmbeddingText(v any) string {
	switch x := v.(type) {
	case Fact:
		return buildFactEmbeddingText(x)
	case *Fact:
		if x == nil {
			return ""
		}
		return buildFactEmbeddingText(*x)
	case Summary:
		return buildSummaryEmbeddingText(x)
	case *Summary:
		if x == nil {
			return ""
		}
		return buildSummaryEmbeddingText(*x)
	default:
		return ""
	}
}

func buildFactEmbeddingText(f Fact) string {
	parts := []string{"fact"}
	parts = appendEmbeddingPart(parts, "category", string(f.Category))
	parts = appendEmbeddingPart(parts, "typed_key", derefString(f.TypedKey))
	parts = appendEmbeddingPart(parts, "normalized_value", derefString(f.NormalizedValue))
	parts = appendEmbeddingPart(parts, "subject", derefString(f.Subject))
	parts = appendEmbeddingPart(parts, "predicate", derefString(f.Predicate))
	parts = appendEmbeddingPart(parts, "object", derefString(f.Object))
	parts = appendEmbeddingPart(parts, "sensitivity", string(f.Sensitivity))
	parts = appendEmbeddingPart(parts, "source_type", string(f.SourceType))
	parts = appendEmbeddingPart(parts, "confidence", formatFloat32(f.Confidence))
	parts = appendEmbeddingPart(parts, "importance", formatFloat32(f.Importance))
	parts = appendEmbeddingPart(parts, "first_observed_at", f.FirstObservedAt.UTC().Format(time.RFC3339Nano))
	parts = appendEmbeddingPart(parts, "last_reinforced_at", f.LastReinforcedAt.UTC().Format(time.RFC3339Nano))
	parts = appendEmbeddingPart(parts, "evidence_quote", derefString(f.EvidenceQuote))
	parts = appendEmbeddingPart(parts, "source_ids", strings.Join(f.SourceIDs, ","))
	parts = appendEmbeddingPart(parts, "details_json", compactRawJSON(f.Details))
	return strings.Join(parts, "\n")
}

func buildSummaryEmbeddingText(s Summary) string {
	parts := []string{"summary"}
	parts = appendEmbeddingPart(parts, "summary_type", string(s.SummaryType))
	parts = appendEmbeddingPart(parts, "summary_text", s.SummaryText)
	parts = appendEmbeddingPart(parts, "fact_ids", joinUUIDs(s.FactIDs))
	parts = appendEmbeddingPart(parts, "version", fmt.Sprintf("%d", s.Version))
	parts = appendEmbeddingPart(parts, "quality_score", formatFloat32(s.QualityScore))
	parts = appendEmbeddingPart(parts, "generated_at", s.GeneratedAt.UTC().Format(time.RFC3339Nano))
	return strings.Join(parts, "\n")
}

func appendEmbeddingPart(parts []string, key, value string) []string {
	if strings.TrimSpace(value) == "" {
		return parts
	}
	return append(parts, key+"="+strings.TrimSpace(value))
}

func formatFloat32(v float32) string {
	formatted := strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", v), "0"), ".")
	if formatted == "" {
		return "0"
	}
	return formatted
}

func compactRawJSON(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var b bytes.Buffer
	if err := json.Compact(&b, raw); err != nil {
		return strings.TrimSpace(string(raw))
	}
	return b.String()
}

func joinUUIDs(ids []uuid.UUID) string {
	if len(ids) == 0 {
		return ""
	}
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, id.String())
	}
	return strings.Join(parts, ",")
}

func derefString(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func validateEmbeddingConfig(config EmbeddingConfig) error {
	if strings.TrimSpace(config.Provider) == "" || strings.TrimSpace(config.Model) == "" {
		return fmt.Errorf("embedding provider and model are required")
	}
	if config.Dims != SupportedEmbeddingDims {
		return fmt.Errorf("embedding dims must be %d", SupportedEmbeddingDims)
	}
	return nil
}

func validateEmbeddingVector(vec EmbeddingVector, config EmbeddingConfig) error {
	if err := validateEmbeddingConfig(config); err != nil {
		return err
	}
	if int32(len(vec)) != config.Dims {
		return fmt.Errorf("embedding vector length %d does not match dims %d", len(vec), config.Dims)
	}
	return nil
}

func (v EmbeddingVector) ToPGVector() pgvector.Vector {
	return pgvector.NewVector([]float32(v))
}

func embeddingVectorFromPG(v pgvector.Vector) EmbeddingVector {
	return EmbeddingVector(append([]float32(nil), v.Slice()...))
}

func contentHash(parts ...string) string {
	h := sha256.New()
	for _, part := range parts {
		_, _ = h.Write([]byte(part))
		_, _ = h.Write([]byte{'\n'})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func embeddingSimilarity(distance *float64) float64 {
	if distance == nil {
		return 0
	}
	if *distance < 0 {
		return 1
	}
	sim := 1 - (*distance / 2)
	if sim < 0 {
		return 0
	}
	if sim > 1 {
		return 1
	}
	return sim
}

func normalizeTokenSet(text string) map[string]struct{} {
	out := map[string]struct{}{}
	for _, token := range splitTokens(text) {
		if token == "" {
			continue
		}
		out[token] = struct{}{}
	}
	return out
}

func splitTokens(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
}

func overlapScore(a, b string) float64 {
	left := normalizeTokenSet(a)
	right := normalizeTokenSet(b)
	if len(left) == 0 || len(right) == 0 {
		return 0
	}
	shared := 0
	for token := range left {
		if _, ok := right[token]; ok {
			shared++
		}
	}
	denom := float64(len(left))
	if len(right) > len(left) {
		denom = float64(len(right))
	}
	return float64(shared) / denom
}

func recencyScore(now, then time.Time) float64 {
	if then.IsZero() {
		return 0
	}
	days := now.UTC().Sub(then.UTC()).Hours() / 24
	if days < 0 {
		days = 0
	}
	return 1 / (1 + days/30)
}

func sourceBoost(sourceType SourceType) float64 {
	switch sourceType {
	case SourceTypeExplicit:
		return 0.16
	case SourceTypeCorrection:
		return 0.12
	case SourceTypeImport:
		return 0.06
	case SourceTypeSystem:
		return 0.04
	case SourceTypeInferred:
		return 0
	default:
		return 0
	}
}

func categoryBoost(query string, category Category) float64 {
	queryTokens := normalizeTokenSet(query)
	if len(queryTokens) == 0 {
		return 0
	}
	aliases := categoryAliases(category)
	for _, alias := range aliases {
		if _, ok := queryTokens[alias]; ok {
			return 0.2
		}
	}
	if category == CategoryAvoidances {
		for _, token := range []string{"avoid", "avoidance", "avoidances", "skip", "hate", "dislike", "don't", "dont", "no"} {
			if _, ok := queryTokens[token]; ok {
				return 0.25
			}
		}
	}
	return 0
}

func categoryAliases(category Category) []string {
	switch category {
	case CategoryAnimeTaste:
		return []string{"anime", "japanese", "animation"}
	case CategoryWesternTaste:
		return []string{"western", "us", "american"}
	case CategoryAvoidances:
		return []string{"avoidances", "avoid", "avoidance", "blocked", "dont", "don't", "skip"}
	case CategoryCurrentContext:
		return []string{"context", "current", "now"}
	case CategoryGlobalTaste:
		return []string{"taste", "preference", "preferences"}
	case CategoryBroadPersonalContext:
		return []string{"personal", "context", "broad"}
	case CategoryRecommendationBehavior:
		return []string{"recommendation", "behavior", "recs"}
	case CategoryEntertainmentTaste:
		return []string{"entertainment", "movies", "shows"}
	default:
		return []string{strings.ReplaceAll(strings.ToLower(string(category)), "_", " ")}
	}
}

func scoreConfidenceImportance(confidence, importance float32) float64 {
	return float64(confidence)*0.18 + float64(importance)*0.22
}

func sortByScoreDesc[T any](items []T, scoreFn func(T) float64, tieFn func(i, j int) bool) {
	sort.SliceStable(items, func(i, j int) bool {
		si := scoreFn(items[i])
		sj := scoreFn(items[j])
		if si != sj {
			return si > sj
		}
		return tieFn(i, j)
	})
}

func vectorSimilarityScore(distance *float64) float64 {
	return embeddingSimilarity(distance)
}

func vectorDistancePtr(v float64) *float64 { return &v }

func maybeFloatPtr(v float64) *float64 {
	return &v
}

func toUUIDPtr(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	copy := id
	return &copy
}

func fromPgUUID(v pgtype.UUID) uuid.UUID { return uuid.UUID(v.Bytes) }
