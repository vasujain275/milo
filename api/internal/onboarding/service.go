package onboarding

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/anilist"
	"github.com/vasujain275/milo/internal/logging"
	"github.com/vasujain275/milo/internal/memory"
	"github.com/vasujain275/milo/internal/tmdb"
)

type MemoryRecorder interface {
	RecordExplicitMemory(ctx context.Context, userID uuid.UUID, input memory.FactInput) (memory.Fact, error)
}

type Service struct {
	db      *postgres.Queries
	tmdb    tmdb.TMDBClient
	anilist anilist.AniListClient
	logger  *logging.Logger
	memory  MemoryRecorder
}

func NewService(db *postgres.Queries, tmdbClient tmdb.TMDBClient, anilistClient anilist.AniListClient, logger *logging.Logger, memoryRecorder ...MemoryRecorder) *Service {
	svc := &Service{
		db:      db,
		tmdb:    tmdbClient,
		anilist: anilistClient,
		logger:  logger,
	}
	if len(memoryRecorder) > 0 {
		svc.memory = memoryRecorder[0]
	}
	return svc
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
	if err := s.validateCompletionGate(ctx, userID); err != nil {
		return nil, err
	}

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

func (s *Service) validateCompletionGate(ctx context.Context, userID uuid.UUID) error {
	user, err := s.db.GetUserByID(ctx, uuidToPgtype(userID))
	if err != nil {
		return err
	}
	if !user.ContentIntent.Valid {
		return ErrContentIntentRequired
	}

	intent := ContentIntent(user.ContentIntent.String)
	if intent == ContentIntentWesternOnly {
		return nil
	}
	if intent != ContentIntentAnimeOnly && intent != ContentIntentMixed {
		return ErrContentIntentRequired
	}

	_, err = s.db.GetProviderToken(ctx, postgres.GetProviderTokenParams{
		UserID:   uuidToPgtype(userID),
		Provider: "anilist",
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrAniListRequired
		}
		return err
	}
	return nil
}

func (s *Service) savePreferencesFromAnswers(ctx context.Context, userID uuid.UUID, answers []QuizAnswer) error {
	if s.memory == nil {
		return nil
	}
	for _, answer := range answers {
		var prefType string
		var category memory.Category
		switch answer.QuestionID {
		case "genres":
			prefType = "genre"
			category = memory.CategoryEntertainmentTaste
		case "themes":
			prefType = "theme"
			category = memory.CategoryEntertainmentTaste
		case "pacing":
			prefType = "pacing"
			category = memory.CategoryEntertainmentTaste
		case "welcome":
			prefType = "mood"
			category = memory.CategoryGlobalTaste
		default:
			continue // Skip movie_grid for now
		}

		for _, value := range answer.Values {
			typedKey := prefType
			normalizedValue := value
			evidenceQuote := "onboarding answer: " + value
			if _, err := s.memory.RecordExplicitMemory(ctx, userID, memory.FactInput{
				Category:        category,
				TypedKey:        &typedKey,
				NormalizedValue: &normalizedValue,
				Sensitivity:     memory.SensitivityNormal,
				SourceType:      memory.SourceTypeExplicit,
				SourceIDs:       []string{"onboarding:" + answer.QuestionID},
				Confidence:      0.8,
				Importance:      0.7,
				EvidenceQuote:   &evidenceQuote,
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
			PosterURL:   preferredAnimePosterURL(show),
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

const onboardingProviderConcurrencyLimit = 2

// GetMixedContentOptions fetches content from multiple types in parallel and combines results
func (s *Service) GetMixedContentOptions(ctx context.Context, genre string, intent ContentIntent, contentTypes []string) ([]ContentOption, error) {
	genreID := genreMap[genre]

	var wg sync.WaitGroup
	var mu sync.Mutex
	var allOptions []ContentOption
	var firstErr error
	sem := make(chan struct{}, onboardingProviderConcurrencyLimit)

	for _, contentType := range contentTypes {
		wg.Add(1)
		go func(ct string) {
			defer wg.Done()

			sem <- struct{}{}
			defer func() { <-sem }()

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

var onboardingPosterGenres = []int{28, 18, 878}

func (s *Service) GetPosterFeed(ctx context.Context, intent ContentIntent, limit int) ([]PosterItem, error) {
	if limit <= 0 {
		limit = 24
	}

	type posterSource struct {
		items []PosterItem
		err   error
	}

	results := make(map[string]posterSource)
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, onboardingProviderConcurrencyLimit)

	load := func(name string, fn func() ([]PosterItem, error)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			items, err := fn()
			mu.Lock()
			results[name] = posterSource{items: items, err: err}
			mu.Unlock()
		}()
	}

	if intent != ContentIntentAnimeOnly {
		if s.tmdb != nil {
			load("movies", func() ([]PosterItem, error) {
				return s.getMoviePosterFeed(ctx)
			})
			load("series", func() ([]PosterItem, error) {
				return s.getSeriesPosterFeed(ctx)
			})
		}
	}

	if intent != ContentIntentWesternOnly {
		if s.anilist != nil {
			load("anime-trending", func() ([]PosterItem, error) {
				page, err := s.anilist.GetTrendingAnime(ctx, 1, limit)
				if err != nil {
					return nil, err
				}
				return animePosterItems(page), nil
			})
			load("anime-popular", func() ([]PosterItem, error) {
				page, err := s.anilist.GetPopularAnime(ctx, 1, limit)
				if err != nil {
					return nil, err
				}
				return animePosterItems(page), nil
			})
			load("anime-seasonal", func() ([]PosterItem, error) {
				year, season := currentAnimeSeason(time.Now())
				page, err := s.anilist.GetSeasonalAnime(ctx, year, season, 1, limit)
				if err != nil {
					return nil, err
				}
				return animePosterItems(page), nil
			})
		}
	}

	wg.Wait()

	sources := make([][]PosterItem, 0, len(results))
	var errs []error
	for _, key := range posterSourceOrder(intent) {
		result, ok := results[key]
		if !ok {
			continue
		}
		if result.err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", key, result.err))
			continue
		}
		sources = append(sources, result.items)
	}

	items := interleavePosterItems(sources, limit)
	if len(items) == 0 && len(errs) > 0 {
		return nil, errs[0]
	}
	if len(errs) > 0 {
		s.logger.Warn("returning partial onboarding poster feed after provider failure", "intent", intent, "count", len(items), "errors", joinErrors(errs))
	}
	return items, nil
}

func (s *Service) getMoviePosterFeed(ctx context.Context) ([]PosterItem, error) {
	items := make([]PosterItem, 0, len(onboardingPosterGenres)*20)
	for _, genreID := range onboardingPosterGenres {
		movies, err := s.tmdb.GetPopularMoviesByGenre(ctx, genreID)
		if err != nil {
			return nil, err
		}
		for _, movie := range movies {
			posterURL := tmdb.GetPosterURL(movie.PosterPath)
			if posterURL == "" {
				continue
			}
			items = append(items, PosterItem{
				ID:          "tmdb:movie:" + strconv.Itoa(movie.ID),
				Provider:    "tmdb",
				ContentType: "movie",
				Title:       movie.Title,
				PosterURL:   posterURL,
			})
		}
	}
	return items, nil
}

func (s *Service) getSeriesPosterFeed(ctx context.Context) ([]PosterItem, error) {
	items := make([]PosterItem, 0, len(onboardingPosterGenres)*20)
	for _, genreID := range onboardingPosterGenres {
		shows, err := s.tmdb.GetPopularTVShowsByGenre(ctx, genreID)
		if err != nil {
			return nil, err
		}
		for _, show := range shows {
			posterURL := tmdb.GetPosterURL(show.PosterPath)
			if posterURL == "" {
				continue
			}
			items = append(items, PosterItem{
				ID:          "tmdb:tv:" + strconv.Itoa(show.ID),
				Provider:    "tmdb",
				ContentType: "series",
				Title:       show.Name,
				PosterURL:   posterURL,
			})
		}
	}
	return items, nil
}

func animePosterItems(page *anilist.Page) []PosterItem {
	if page == nil {
		return nil
	}
	items := make([]PosterItem, 0, len(page.Media))
	for _, media := range page.Media {
		posterURL := preferredAnimePosterURL(media)
		if posterURL == "" {
			continue
		}
		items = append(items, PosterItem{
			ID:          "anilist:" + strconv.Itoa(media.ID),
			Provider:    "anilist",
			ContentType: "anime",
			Title:       animeTitle(media),
			PosterURL:   posterURL,
		})
	}
	return items
}

func preferredAnimePosterURL(media anilist.Media) string {
	if media.CoverImage.ExtraLarge != "" {
		return media.CoverImage.ExtraLarge
	}
	return media.CoverImage.Large
}

func interleavePosterItems(sources [][]PosterItem, limit int) []PosterItem {
	if limit <= 0 {
		return nil
	}
	result := make([]PosterItem, 0, limit)
	seen := make(map[string]struct{}, limit)
	progress := true
	for len(result) < limit && progress {
		progress = false
		for idx := range sources {
			for len(sources[idx]) > 0 {
				candidate := sources[idx][0]
				sources[idx] = sources[idx][1:]
				key := candidate.Provider + ":" + candidate.ID
				if _, ok := seen[key]; ok {
					continue
				}
				seen[key] = struct{}{}
				result = append(result, candidate)
				progress = true
				break
			}
			if len(result) == limit {
				break
			}
		}
	}
	return result
}

func posterSourceOrder(intent ContentIntent) []string {
	switch intent {
	case ContentIntentWesternOnly:
		return []string{"movies", "series"}
	case ContentIntentAnimeOnly:
		return []string{"anime-trending", "anime-popular", "anime-seasonal"}
	default:
		return []string{"movies", "series", "anime-trending", "anime-popular", "anime-seasonal"}
	}
}

func joinErrors(errs []error) string {
	parts := make([]string, 0, len(errs))
	for _, err := range errs {
		parts = append(parts, err.Error())
	}
	return strings.Join(parts, "; ")
}

func currentAnimeSeason(now time.Time) (int, string) {
	year := now.UTC().Year()
	switch m := now.UTC().Month(); {
	case m >= 1 && m <= 3:
		return year, anilist.SeasonWinter
	case m >= 4 && m <= 6:
		return year, anilist.SeasonSpring
	case m >= 7 && m <= 9:
		return year, anilist.SeasonSummer
	default:
		return year, anilist.SeasonFall
	}
}
