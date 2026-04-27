package memory

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/google/uuid"
)

type TemplateSummaryGenerator struct{}

func (TemplateSummaryGenerator) Generate(_ context.Context, request SummaryGenerateRequest) (GeneratedSummary, error) {
	facts := append([]Fact(nil), request.Facts...)
	sort.SliceStable(facts, func(i, j int) bool {
		if !facts[i].LastReinforcedAt.Equal(facts[j].LastReinforcedAt) {
			return facts[i].LastReinforcedAt.After(facts[j].LastReinforcedAt)
		}
		return facts[i].ID.String() < facts[j].ID.String()
	})
	parts := make([]string, 0, len(facts))
	ids := make([]uuid.UUID, 0, len(facts))
	for _, fact := range facts {
		parts = append(parts, describeFact(fact))
		ids = append(ids, fact.ID)
	}
	text := fmt.Sprintf("%s: %s", request.SummaryType, strings.Join(parts, "; "))
	if len(parts) == 0 {
		text = fmt.Sprintf("%s: no grounded facts yet", request.SummaryType)
	}
	return GeneratedSummary{SummaryType: request.SummaryType, SummaryText: strings.TrimSpace(text), CitedFactIDs: ids, QualityScore: qualityScore(len(facts))}, nil
}

func describeFact(f Fact) string {
	if f.TypedKey != nil && f.NormalizedValue != nil {
		return fmt.Sprintf("%s=%s", *f.TypedKey, *f.NormalizedValue)
	}
	parts := []string{}
	if f.Subject != nil {
		parts = append(parts, *f.Subject)
	}
	if f.Predicate != nil {
		parts = append(parts, *f.Predicate)
	}
	if f.Object != nil {
		parts = append(parts, *f.Object)
	}
	if len(parts) > 0 {
		return strings.Join(parts, " ")
	}
	return string(f.Category)
}

func qualityScore(count int) float32 {
	if count <= 0 {
		return 0
	}
	if count > 5 {
		count = 5
	}
	return 0.5 + float32(count)*0.1
}
