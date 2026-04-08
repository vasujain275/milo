package profile

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/providers"
)

type Service struct{ db *postgres.Queries }

func NewService(db *postgres.Queries) *Service { return &Service{db: db} }

func (s *Service) GetProfile(ctx context.Context, userID uuid.UUID) (*ProfileResponse, error) {
	user, err := s.db.GetUserByID(ctx, uuidToPgtype(userID))
	if err != nil {
		return nil, err
	}

	prefs, err := s.db.GetPreferencesForUser(ctx, uuidToPgtype(userID))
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

	resp := &ProfileResponse{
		User:        mapUser(user),
		TasteMemory: buildTasteMemory(prefs),
		Providers:   normalizeProviders(connections),
		WatchStats:  stats,
	}
	return resp, nil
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

func buildTasteMemory(prefs []postgres.UserPreference) TasteMemory {
	byType := map[string]map[string]TasteMemoryItem{}
	for _, p := range prefs {
		if _, ok := byType[p.PreferenceType]; !ok {
			byType[p.PreferenceType] = map[string]TasteMemoryItem{}
		}
		item := byType[p.PreferenceType][p.Value]
		item.Type = p.PreferenceType
		item.Value = p.Value
		item.Count = int(p.ObservationCount)
		item.Score = p.Confidence
		byType[p.PreferenceType][p.Value] = item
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

func uuidToPgtype(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }
