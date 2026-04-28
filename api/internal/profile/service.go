package profile

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/memory"
	"github.com/vasujain275/milo/internal/providers"
)

type MemoryService interface {
	ListMemoryFacts(ctx context.Context, userID uuid.UUID, filter memory.FactListFilter) ([]memory.Fact, error)
	ListMemorySummaries(ctx context.Context, userID uuid.UUID) ([]memory.Summary, error)
	UpdateMemoryFact(ctx context.Context, userID uuid.UUID, factID uuid.UUID, input memory.FactUpdate) (memory.Fact, error)
	DeleteMemoryFact(ctx context.Context, userID uuid.UUID, factID uuid.UUID, confirmed bool) error
	ConfirmProposal(ctx context.Context, userID uuid.UUID, proposalID uuid.UUID) (memory.Fact, error)
	DismissProposal(ctx context.Context, userID uuid.UUID, proposalID uuid.UUID) error
}

type Service struct {
	db     *postgres.Queries
	memory MemoryService
}

func NewService(db *postgres.Queries, memoryService ...MemoryService) *Service {
	svc := &Service{db: db}
	if len(memoryService) > 0 {
		svc.memory = memoryService[0]
	}
	return svc
}

func (s *Service) GetProfile(ctx context.Context, userID uuid.UUID) (*ProfileResponse, error) {
	user, err := s.db.GetUserByID(ctx, uuidToPgtype(userID))
	if err != nil {
		return nil, err
	}

	connections, err := s.db.GetUserProviders(ctx, uuidToPgtype(userID))
	if err != nil {
		return nil, err
	}

	stats := map[string]int64{}
	if total, err := s.db.CountWatchHistory(ctx, uuidToPgtype(userID)); err == nil {
		stats["total"] = total
	}
	if completed, err := s.db.CountWatchHistoryByStatus(ctx, postgres.CountWatchHistoryByStatusParams{UserID: uuidToPgtype(userID), Status: "completed"}); err == nil {
		stats["completed"] = completed
	}
	if watching, err := s.db.CountWatchHistoryByStatus(ctx, postgres.CountWatchHistoryByStatusParams{UserID: uuidToPgtype(userID), Status: "watching"}); err == nil {
		stats["watching"] = watching
	}

	tasteMemory := TasteMemory{Categories: map[string][]TasteMemoryItem{}}
	if s.memory != nil {
		if facts, err := s.memory.ListMemoryFacts(ctx, userID, memory.FactListFilter{Categories: []memory.Category{memory.CategoryEntertainmentTaste, memory.CategoryGlobalTaste}}); err == nil {
			tasteMemory = buildTasteMemoryFromFacts(facts)
		}
	}

	resp := &ProfileResponse{
		User:        mapUser(user),
		TasteMemory: tasteMemory,
		Providers:   normalizeProviders(connections),
		WatchStats:  stats,
	}
	if s.memory != nil {
		if memoryProfile, err := s.GetMemoryProfile(ctx, userID); err == nil {
			resp.Memory = memoryProfile
		}
	}
	return resp, nil
}

func (s *Service) GetMemoryProfile(ctx context.Context, userID uuid.UUID) (*ProfileMemory, error) {
	if s.memory == nil {
		return nil, nil
	}
	facts, err := s.memory.ListMemoryFacts(ctx, userID, memory.FactListFilter{})
	if err != nil {
		return nil, err
	}
	summaries, err := s.memory.ListMemorySummaries(ctx, userID)
	if err != nil {
		return nil, err
	}
	return buildProfileMemory(facts, summaries), nil
}

func (s *Service) UpdateMemoryFact(ctx context.Context, userID, factID uuid.UUID, input memory.FactUpdate) (memory.Fact, error) {
	if s.memory == nil {
		return memory.Fact{}, fmt.Errorf("memory service is not configured")
	}
	return s.memory.UpdateMemoryFact(ctx, userID, factID, input)
}

func (s *Service) DeleteMemoryFact(ctx context.Context, userID, factID uuid.UUID, confirmed bool) error {
	if s.memory == nil {
		return fmt.Errorf("memory service is not configured")
	}
	return s.memory.DeleteMemoryFact(ctx, userID, factID, confirmed)
}

func (s *Service) ConfirmMemoryProposal(ctx context.Context, userID, proposalID uuid.UUID) (memory.Fact, error) {
	if s.memory == nil {
		return memory.Fact{}, fmt.Errorf("memory service is not configured")
	}
	return s.memory.ConfirmProposal(ctx, userID, proposalID)
}

func (s *Service) DismissMemoryProposal(ctx context.Context, userID, proposalID uuid.UUID) error {
	if s.memory == nil {
		return fmt.Errorf("memory service is not configured")
	}
	return s.memory.DismissProposal(ctx, userID, proposalID)
}

func mapUser(user postgres.User) UserProfile {
	var nick, display, picture, intent *string
	if user.Nickname.Valid {
		v := user.Nickname.String
		nick = &v
		display = &v
	}
	if user.PictureUrl.Valid {
		v := user.PictureUrl.String
		picture = &v
	}
	if user.ContentIntent.Valid {
		v := user.ContentIntent.String
		intent = &v
	}
	var completedAt *time.Time
	if user.OnboardingCompletedAt.Valid {
		t := user.OnboardingCompletedAt.Time
		completedAt = &t
	}
	return UserProfile{ID: uuid.UUID(user.ID.Bytes).String(), Email: user.Email, Name: user.Name, Nickname: nick, DisplayName: display, PictureURL: picture, ContentIntent: intent, OnboardingCompletedAt: completedAt}
}

func buildTasteMemoryFromFacts(facts []memory.Fact) TasteMemory {
	byType := map[string]map[string]TasteMemoryItem{}
	for _, fact := range facts {
		typeKey := ""
		if fact.TypedKey != nil {
			typeKey = *fact.TypedKey
		}
		if typeKey == "" || fact.NormalizedValue == nil {
			continue
		}
		if _, ok := byType[typeKey]; !ok {
			byType[typeKey] = map[string]TasteMemoryItem{}
		}
		item := byType[typeKey][*fact.NormalizedValue]
		item.Type = typeKey
		item.Value = *fact.NormalizedValue
		item.Count++
		if fact.Confidence > item.Score {
			item.Score = fact.Confidence
		}
		byType[typeKey][*fact.NormalizedValue] = item
	}
	resp := TasteMemory{Categories: map[string][]TasteMemoryItem{}}
	for typ, items := range byType {
		vals := make([]TasteMemoryItem, 0, len(items))
		for _, item := range items {
			vals = append(vals, item)
		}
		sort.Slice(vals, func(i, j int) bool { return vals[i].Score > vals[j].Score })
		resp.Categories[typ] = vals
	}
	return resp
}

func normalizeProviders(tokens []postgres.ProviderToken) map[string]ProviderConnection {
	resp := map[string]ProviderConnection{
		providers.ProviderAniList: {Connected: false},
		providers.ProviderTrakt:   {Connected: false},
	}
	for _, token := range tokens {
		conn := ProviderConnection{Connected: true}
		if token.ProviderUsername.Valid {
			v := token.ProviderUsername.String
			conn.Username = &v
		}
		if token.ProviderUserID != "" {
			v := token.ProviderUserID
			conn.ProviderUser = &v
		}
		if token.CreatedAt.Valid {
			t := token.CreatedAt.Time
			conn.ConnectedAt = &t
		}
		if token.ExpiresAt.Valid {
			t := token.ExpiresAt.Time
			conn.ExpiresAt = &t
		}
		resp[token.Provider] = conn
	}
	return resp
}

func buildProfileMemory(facts []memory.Fact, summaries []memory.Summary) *ProfileMemory {
	factGroups := map[string][]ProfileMemoryFact{}
	for _, fact := range facts {
		group := string(fact.Sensitivity)
		factGroups[group] = append(factGroups[group], mapMemoryFact(fact))
	}
	summaryGroups := map[string][]ProfileMemorySummary{}
	for _, summary := range summaries {
		group := string(summary.SummaryType)
		summaryGroups[group] = append(summaryGroups[group], mapMemorySummary(summary))
	}
	return &ProfileMemory{
		FactGroups:    orderedFactGroups(factGroups),
		SummaryGroups: orderedSummaryGroups(summaryGroups),
	}
}

func orderedFactGroups(groups map[string][]ProfileMemoryFact) []ProfileMemoryFactGroup {
	order := []string{string(memory.SensitivityNormal), string(memory.SensitivityPrivate), string(memory.SensitivitySensitive)}
	resp := make([]ProfileMemoryFactGroup, 0, len(groups))
	for _, sensitivity := range order {
		facts, ok := groups[sensitivity]
		if !ok {
			continue
		}
		resp = append(resp, ProfileMemoryFactGroup{Sensitivity: sensitivity, Facts: facts})
	}
	for sensitivity, facts := range groups {
		if sensitivity == string(memory.SensitivityNormal) || sensitivity == string(memory.SensitivityPrivate) || sensitivity == string(memory.SensitivitySensitive) {
			continue
		}
		resp = append(resp, ProfileMemoryFactGroup{Sensitivity: sensitivity, Facts: facts})
	}
	return resp
}

func orderedSummaryGroups(groups map[string][]ProfileMemorySummary) []ProfileMemorySummaryGroup {
	order := []string{string(memory.SummaryTypeGlobalTaste), string(memory.SummaryTypeAnimeTaste), string(memory.SummaryTypeWesternTaste), string(memory.SummaryTypeAvoidances), string(memory.SummaryTypeCurrentContext)}
	resp := make([]ProfileMemorySummaryGroup, 0, len(groups))
	for _, summaryType := range order {
		summaries, ok := groups[summaryType]
		if !ok {
			continue
		}
		resp = append(resp, ProfileMemorySummaryGroup{SummaryType: summaryType, Summaries: summaries})
	}
	for summaryType, summaries := range groups {
		if summaryType == string(memory.SummaryTypeGlobalTaste) || summaryType == string(memory.SummaryTypeAnimeTaste) || summaryType == string(memory.SummaryTypeWesternTaste) || summaryType == string(memory.SummaryTypeAvoidances) || summaryType == string(memory.SummaryTypeCurrentContext) {
			continue
		}
		resp = append(resp, ProfileMemorySummaryGroup{SummaryType: summaryType, Summaries: summaries})
	}
	return resp
}

func mapMemoryFact(fact memory.Fact) ProfileMemoryFact {
	return ProfileMemoryFact{
		ID:               fact.ID.String(),
		Category:         string(fact.Category),
		TypedKey:         fact.TypedKey,
		NormalizedValue:  fact.NormalizedValue,
		Subject:          fact.Subject,
		Predicate:        fact.Predicate,
		Object:           fact.Object,
		Details:          fact.Details,
		Sensitivity:      string(fact.Sensitivity),
		SourceType:       string(fact.SourceType),
		SourceIDs:        append([]string(nil), fact.SourceIDs...),
		Confidence:       fact.Confidence,
		Importance:       fact.Importance,
		EvidenceQuote:    fact.EvidenceQuote,
		FirstObservedAt:  fact.FirstObservedAt,
		LastReinforcedAt: fact.LastReinforcedAt,
		CreatedAt:        fact.CreatedAt,
		UpdatedAt:        fact.UpdatedAt,
	}
}

func mapMemorySummary(summary memory.Summary) ProfileMemorySummary {
	return ProfileMemorySummary{
		ID:                 summary.ID.String(),
		SummaryType:        string(summary.SummaryType),
		SummaryText:        summary.SummaryText,
		FactIDs:            uuidStrings(summary.FactIDs),
		Version:            summary.Version,
		QualityScore:       summary.QualityScore,
		GeneratedAt:        summary.GeneratedAt,
		RefreshScheduledAt: summary.RefreshScheduledAt,
		RefreshedAt:        summary.RefreshedAt,
		CreatedAt:          summary.CreatedAt,
		UpdatedAt:          summary.UpdatedAt,
	}
}

func uuidStrings(ids []uuid.UUID) []string {
	if len(ids) == 0 {
		return nil
	}
	resp := make([]string, 0, len(ids))
	for _, id := range ids {
		resp = append(resp, id.String())
	}
	return resp
}

func uuidToPgtype(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }
