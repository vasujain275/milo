package onboarding

import (
	"context"
	"encoding/json"
	"math/rand"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/anilist"
	"github.com/vasujain275/milo/internal/logging"
	"github.com/vasujain275/milo/internal/tmdb"
)

type Service struct {
	db      *postgres.Queries
	tmdb    tmdb.TMDBClient
	anilist anilist.AniListClient
	logger  *logging.Logger
}

func NewService(db *postgres.Queries, tmdbClient tmdb.TMDBClient, anilistClient anilist.AniListClient, logger *logging.Logger) *Service {
	return &Service{
		db:      db,
		tmdb:    tmdbClient,
		anilist: anilistClient,
		logger:  logger,
	}
}

func (s *Service) GetQuestions() []QuizQuestion {
	return GetStaticQuizQuestions()
}

func (s *Service) GetOnboardingStatus(ctx context.Context, userID uuid.UUID) (*OnboardingStatusResponse, error) {
	user, err := s.db.GetUserByID(ctx, uuidToPgtype(userID))
	if err != nil {
		return nil, err
	}

	resp := &OnboardingStatusResponse{
		Completed: user.OnboardingCompletedAt.Valid,
	}
	if user.OnboardingCompletedAt.Valid {
		resp.CompletedAt = &user.OnboardingCompletedAt.Time
	}
	if user.Nickname.Valid {
		resp.Nickname = &user.Nickname.String
	}
	if user.ContentIntent.Valid {
		intent := ContentIntent(user.ContentIntent.String)
		resp.ContentIntent = &intent
	}
	return resp, nil
}

func (s *Service) SubmitQuiz(ctx context.Context, userID uuid.UUID, req *SubmitQuizRequest) (*SubmitQuizResponse, error) {
	// Save nickname
	if req.Nickname != "" {
		if err := s.db.UpdateUserNickname(ctx, postgres.UpdateUserNicknameParams{
			ID:       uuidToPgtype(userID),
			Nickname: pgText(req.Nickname),
		}); err != nil {
			return nil, err
		}
	}

	// Save quiz answers
	for _, answer := range req.Answers {
		answerJSON, err := json.Marshal(answer.Values)
		if err != nil {
			return nil, err
		}

		if err := s.db.UpsertTasteQuizResponse(ctx, postgres.UpsertTasteQuizResponseParams{
			UserID:      uuidToPgtype(userID),
			QuestionID:  answer.QuestionID,
			AnswerValue: string(answerJSON),
		}); err != nil {
			return nil, err
		}
	}

	// Convert answers to preferences and save them
	if err := s.savePreferencesFromAnswers(ctx, userID, req.Answers); err != nil {
		return nil, err
	}

	// Mark onboarding as complete
	now := time.Now()
	if err := s.db.CompleteOnboarding(ctx, postgres.CompleteOnboardingParams{
		ID:                    uuidToPgtype(userID),
		OnboardingCompletedAt: pgTimestamptz(now),
	}); err != nil {
		return nil, err
	}

	return &SubmitQuizResponse{
		Success:     true,
		Message:     "Welcome to Milo! Your taste profile has been saved.",
		CompletedAt: now,
	}, nil
}

func (s *Service) savePreferencesFromAnswers(ctx context.Context, userID uuid.UUID, answers []QuizAnswer) error {
	for _, answer := range answers {
		var prefType string
		switch answer.QuestionID {
		case "genres":
			prefType = "genre"
		case "themes":
			prefType = "theme"
		case "pacing":
			prefType = "pacing"
		case "welcome":
			prefType = "mood"
		default:
			continue // Skip movie_grid for now
		}

		for _, value := range answer.Values {
			if err := s.db.UpsertPreference(ctx, postgres.UpsertPreferenceParams{
				UserID:         uuidToPgtype(userID),
				PreferenceType: prefType,
				Value:          value,
				Confidence:     0.8, // High confidence from explicit quiz answers
				Source:         "explicit",
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) SetNickname(ctx context.Context, userID uuid.UUID, nickname string) error {
	return s.db.UpdateUserNickname(ctx, postgres.UpdateUserNicknameParams{
		ID:       uuidToPgtype(userID),
		Nickname: pgText(nickname),
	})
}

func (s *Service) SetContentIntent(ctx context.Context, userID uuid.UUID, intent ContentIntent) error {
	_, err := s.db.UpdateUserContentIntent(ctx, postgres.UpdateUserContentIntentParams{
		ID:            uuidToPgtype(userID),
		ContentIntent: pgText(string(intent)),
	})
	return err
}

// Helper functions for pgtype conversions
func uuidToPgtype(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
}

func pgText(s string) pgtype.Text {
	if s == "" {
		return pgtype.Text{Valid: false}
	}
	return pgtype.Text{String: s, Valid: true}
}

func pgTimestamptz(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t, Valid: true}
}

// GetContentOptions fetches movie options from TMDB for a given genre
func (s *Service) GetContentOptions(ctx context.Context, genreID int) ([]ContentOption, error) {
	movies, err := s.tmdb.GetPopularMoviesByGenre(ctx, genreID)
	if err != nil {
		return nil, err
	}

	options := make([]ContentOption, 0, len(movies))
	for _, movie := range movies {
		year := 0
		if len(movie.ReleaseDate) >= 4 {
			if y, err := strconv.Atoi(movie.ReleaseDate[:4]); err == nil {
				year = y
			}
		}

		options = append(options, ContentOption{
			ID:          "tmdb:movie:" + strconv.Itoa(movie.ID),
			Provider:    "tmdb",
			ContentType: "movie",
			Title:       movie.Title,
			PosterURL:   tmdb.GetPosterURL(movie.PosterPath),
			Year:        year,
		})
	}

	return options, nil
}

// GetTVShowOptions fetches TV show options from TMDB for a given genre
func (s *Service) GetTVShowOptions(ctx context.Context, genreID int) ([]ContentOption, error) {
	shows, err := s.tmdb.GetPopularTVShowsByGenre(ctx, genreID)
	if err != nil {
		return nil, err
	}

	options := make([]ContentOption, 0, len(shows))
	for _, show := range shows {
		year := 0
		if len(show.FirstAirDate) >= 4 {
			if y, err := strconv.Atoi(show.FirstAirDate[:4]); err == nil {
				year = y
			}
		}

		options = append(options, ContentOption{
			ID:          "tmdb:tv:" + strconv.Itoa(show.ID),
			Provider:    "tmdb",
			ContentType: "series",
			Title:       show.Name,
			PosterURL:   tmdb.GetPosterURL(show.PosterPath),
			Year:        year,
		})
	}

	return options, nil
}

// GetAnimeOptions fetches anime options from AniList.
func (s *Service) GetAnimeOptions(ctx context.Context) ([]ContentOption, error) {
	page, err := s.anilist.GetTrendingAnime(ctx, 1, 20)
	if err != nil {
		return nil, err
	}

	options := make([]ContentOption, 0, len(page.Media))
	for _, show := range page.Media {
		year := 0
		if show.SeasonYear != nil {
			year = *show.SeasonYear
		}

		options = append(options, ContentOption{
			ID:          "anilist:" + strconv.Itoa(show.ID),
			Provider:    "anilist",
			ContentType: "anime",
			Title:       animeTitle(show),
			PosterURL:   show.CoverImage.Large,
			Year:        year,
		})
	}

	return options, nil
}

func animeTitle(media anilist.Media) string {
	if media.Title.English != "" {
		return media.Title.English
	}
	if media.Title.Romaji != "" {
		return media.Title.Romaji
	}
	return media.Title.Native
}

// Genre name to TMDB genre ID mapping
var genreMap = map[string]int{
	"action":   28,
	"comedy":   35,
	"drama":    18,
	"horror":   27,
	"romance":  10749,
	"sci-fi":   878,
	"thriller": 53,
	"fantasy":  14,
}

// GetMixedContentOptions fetches content from multiple types in parallel and combines results
func (s *Service) GetMixedContentOptions(ctx context.Context, genre string, intent ContentIntent, contentTypes []string) ([]ContentOption, error) {
	genreID := genreMap[genre]

	var wg sync.WaitGroup
	var mu sync.Mutex
	var allOptions []ContentOption
	var firstErr error

	for _, contentType := range contentTypes {
		wg.Add(1)
		go func(ct string) {
			defer wg.Done()

			var options []ContentOption
			var err error

			switch ct {
			case "movies", "content":
				if genreID != 0 {
					options, err = s.GetContentOptions(ctx, genreID)
				}
			case "series":
				if genreID != 0 {
					options, err = s.GetTVShowOptions(ctx, genreID)
				}
			case "anime":
				if intent == ContentIntentAnimeOnly || intent == ContentIntentMixed {
					options, err = s.GetAnimeOptions(ctx)
				}
			}

			mu.Lock()
			defer mu.Unlock()

			if err != nil && firstErr == nil {
				firstErr = err
				return
			}
			allOptions = append(allOptions, options...)
		}(contentType)
	}

	wg.Wait()

	if intent == ContentIntentAnimeOnly && len(allOptions) == 0 {
		options, err := s.GetAnimeOptions(ctx)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
		} else {
			allOptions = append(allOptions, options...)
		}
	}

	if len(allOptions) == 0 && firstErr != nil {
		return nil, firstErr
	}

	if firstErr != nil {
		s.logger.Warn("returning partial onboarding content after provider failure", "error", firstErr, "intent", intent, "count", len(allOptions))
	}

	// Shuffle to mix content types
	rand.Shuffle(len(allOptions), func(i, j int) {
		allOptions[i], allOptions[j] = allOptions[j], allOptions[i]
	})

	return allOptions, nil
}
