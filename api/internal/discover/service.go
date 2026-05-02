package discover

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/anilist"
	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/entities"
	"github.com/vasujain275/milo/internal/logging"
	"github.com/vasujain275/milo/internal/metadata"
	"github.com/vasujain275/milo/internal/onboarding"
	"github.com/vasujain275/milo/internal/recommendation"
	"github.com/vasujain275/milo/internal/tmdb"
)

const (
	feedIDPrefix                        = "discover-v0.1"
	feedVersion                         = "v0.1"
	feedTTL                             = 6 * time.Hour
	sectionCount                        = 3
	cardsPerRail                        = 6
	minimumCardsForPersonalized         = 4
	hideCooldown                        = 7 * 24 * time.Hour
	recentActionLimit                   = 50
	localCorpusLimit                    = 500
	watchHistoryLimit                   = 200
	refreshWorkCap                      = 18
	refreshItemsPerSource               = 6
	refreshGenreSourceCount             = 2
	refreshProviderConcurrency          = 4
	preferenceSignalWeight      float64 = 10
	consumedSignalWeight        float64 = 4
	recentBoostWeight           float64 = 3
	recentPenaltyWeight         float64 = 4
	popularityTieBreak          float64 = 0.001
)

var errInvalidActionRequest = errors.New("invalid discover action request")

var defaultActions = []string{
	ActionAddToWatchlist,
	ActionMarkWatched,
	ActionHide,
	ActionBlockTitle,
	ActionMoreLikeThis,
	ActionLessLikeThis,
}

var tmdbGenreMap = map[string]int{
	"action":   28,
	"comedy":   35,
	"drama":    18,
	"horror":   27,
	"romance":  10749,
	"sci-fi":   878,
	"scifi":    878,
	"thriller": 53,
	"fantasy":  14,
	"mystery":  9648,
}

var westernDefaultGenres = []string{"drama", "action", "thriller", "comedy"}

type discoverStore interface {
	CreateDiscoverAction(ctx context.Context, arg postgres.CreateDiscoverActionParams) (postgres.DiscoverAction, error)
	GetUnifiedTitleByID(ctx context.Context, id pgtype.UUID) (postgres.UnifiedTitle, error)
	GetUserByID(ctx context.Context, id pgtype.UUID) (postgres.User, error)
	ListActiveHiddenDiscoverActions(ctx context.Context, userID pgtype.UUID) ([]postgres.DiscoverAction, error)
	ListBlockedTitles(ctx context.Context, userID pgtype.UUID) ([]postgres.BlockedTitle, error)
	ListMemoryFactsForUser(ctx context.Context, userID pgtype.UUID) ([]postgres.MemoryFact, error)
	ListRecentDiscoverActions(ctx context.Context, arg postgres.ListRecentDiscoverActionsParams) ([]postgres.DiscoverAction, error)
	ListRecentTitles(ctx context.Context, arg postgres.ListRecentTitlesParams) ([]postgres.UnifiedTitle, error)
	ListWatchHistory(ctx context.Context, arg postgres.ListWatchHistoryParams) ([]postgres.WatchHistory, error)
	ListWatchlist(ctx context.Context, userID pgtype.UUID) ([]postgres.Watchlist, error)
	UpsertBlockedTitle(ctx context.Context, arg postgres.UpsertBlockedTitleParams) (postgres.BlockedTitle, error)
	UpsertWatchEntry(ctx context.Context, arg postgres.UpsertWatchEntryParams) (postgres.WatchHistory, error)
	UpsertWatchlistEntry(ctx context.Context, arg postgres.UpsertWatchlistEntryParams) (postgres.Watchlist, error)
}

type entityResolver interface {
	GetOrCreateTitleByProviderID(ctx context.Context, provider, providerID string, titleType *string) (*entities.UnifiedTitle, error)
}

type metadataWarmer interface {
	GetMetadata(ctx context.Context, provider, providerID, titleType string) (*metadata.TitleMetadata, error)
}

type txRunner interface {
	WithinTx(ctx context.Context, fn func(store discoverStore) error) error
}

type pgxTxRunner struct {
	db      *pgxpool.Pool
	queries *postgres.Queries
}

func (r *pgxTxRunner) WithinTx(ctx context.Context, fn func(store discoverStore) error) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	if err := fn(r.queries.WithTx(tx)); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}

	return nil
}

type Service struct {
	store          discoverStore
	txRunner       txRunner
	entities       entityResolver
	metadata       metadataWarmer
	tmdb           tmdb.TMDBClient
	anilist        anilist.AniListClient
	logger         *logging.Logger
	now            func() time.Time
	seasonProvider func(time.Time) (int, string)
}

type titleProfile struct {
	title     postgres.UnifiedTitle
	signalSet map[string]struct{}
}

type candidateScore struct {
	title          postgres.UnifiedTitle
	score          float64
	matchedSignals []string
	shortRationale string
	popularityRank int
	sectionRank    int
}

type rankedSignal struct {
	key    string
	weight float64
}

type userState struct {
	user          postgres.User
	preferences   []recommendation.Preference
	watchHistory  []postgres.WatchHistory
	watchlist     []postgres.Watchlist
	blocked       []postgres.BlockedTitle
	hidden        []postgres.DiscoverAction
	recentActions []postgres.DiscoverAction
	localTitles   []postgres.UnifiedTitle
	titleByID     map[uuid.UUID]postgres.UnifiedTitle
	profiles      map[uuid.UUID]titleProfile
	excludedIDs   map[uuid.UUID]struct{}
	positivePrefs map[string]float64
	consumedPrefs map[string]float64
	moreLikePrefs map[string]float64
	lessLikePrefs map[string]float64
	intent        string
}

type refreshCandidate struct {
	provider          string
	providerID        string
	entityTitleType   string
	metadataTitleType string
}

func NewService(
	queries *postgres.Queries,
	db *pgxpool.Pool,
	entitiesService entityResolver,
	metadataService metadataWarmer,
	tmdbClient tmdb.TMDBClient,
	anilistClient anilist.AniListClient,
	logger *logging.Logger,
) *Service {
	service := &Service{
		entities:       entitiesService,
		metadata:       metadataService,
		tmdb:           tmdbClient,
		anilist:        anilistClient,
		logger:         logger,
		now:            func() time.Time { return time.Now().UTC() },
		seasonProvider: currentAnimeSeason,
	}
	if queries != nil {
		service.store = queries
	}
	if queries != nil && db != nil {
		service.txRunner = &pgxTxRunner{db: db, queries: queries}
	}
	return service
}

func (s *Service) GetFeed(ctx context.Context) (*FeedResponse, error) {
	userID, ok := auth.GetUserID(ctx)
	if !ok {
		return nil, fmt.Errorf("discover user is not available")
	}
	return s.buildFeed(ctx, userID)
}

func (s *Service) RefreshFeed(ctx context.Context) (*FeedResponse, error) {
	userID, ok := auth.GetUserID(ctx)
	if !ok {
		return nil, fmt.Errorf("discover user is not available")
	}
	if err := s.refreshLocalCorpus(ctx, userID); err != nil {
		s.warn("discover refresh completed with errors", "error", err)
	}
	return s.buildFeed(ctx, userID)
}

func (s *Service) buildFeed(ctx context.Context, userID uuid.UUID) (*FeedResponse, error) {
	sections, err := recommendation.NewFacade(s).BuildFeed(ctx, userID)
	if err != nil {
		return nil, err
	}

	now := s.now()
	feed := &FeedResponse{
		FeedID:      fmt.Sprintf("%s-%s", feedIDPrefix, now.Format("2006010215")),
		FeedVersion: feedVersion,
		GeneratedAt: now.Format(time.RFC3339),
		ExpiresAt:   now.Add(feedTTL).Format(time.RFC3339),
		IsStale:     false,
		Sections:    make([]Section, 0, len(sections)),
	}
	for _, section := range sections {
		feed.Sections = append(feed.Sections, toDiscoverSection(section))
	}
	return feed, nil
}

func (s *Service) LoadRecommendationInput(ctx context.Context, userID uuid.UUID) (recommendation.Input, error) {
	if s.store == nil {
		return recommendation.Input{}, fmt.Errorf("discover store is not configured")
	}

	state, err := s.loadUserState(ctx, userID)
	if err != nil {
		return recommendation.Input{}, err
	}
	return toRecommendationInput(state), nil
}

func (s *Service) loadUserState(ctx context.Context, userID uuid.UUID) (*userState, error) {
	pgUserID := pgUUID(userID)

	user, err := s.store.GetUserByID(ctx, pgUserID)
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}
	memoryFacts, err := s.store.ListMemoryFactsForUser(ctx, pgUserID)
	if err != nil {
		s.warn("discover memory facts unavailable", "error", err)
		memoryFacts = nil
	}
	watchHistory, err := s.store.ListWatchHistory(ctx, postgres.ListWatchHistoryParams{UserID: pgUserID, Limit: watchHistoryLimit, Offset: 0})
	if err != nil {
		return nil, fmt.Errorf("list watch history: %w", err)
	}
	watchlist, err := s.store.ListWatchlist(ctx, pgUserID)
	if err != nil {
		return nil, fmt.Errorf("list watchlist: %w", err)
	}
	blocked, err := s.store.ListBlockedTitles(ctx, pgUserID)
	if err != nil {
		return nil, fmt.Errorf("list blocked titles: %w", err)
	}
	hidden, err := s.store.ListActiveHiddenDiscoverActions(ctx, pgUserID)
	if err != nil {
		return nil, fmt.Errorf("list hidden titles: %w", err)
	}
	recentActions, err := s.store.ListRecentDiscoverActions(ctx, postgres.ListRecentDiscoverActionsParams{UserID: pgUserID, Limit: recentActionLimit, Offset: 0})
	if err != nil {
		return nil, fmt.Errorf("list recent discover actions: %w", err)
	}
	localTitles, err := s.store.ListRecentTitles(ctx, postgres.ListRecentTitlesParams{Limit: localCorpusLimit, Offset: 0})
	if err != nil {
		return nil, fmt.Errorf("list local titles: %w", err)
	}

	titleByID := make(map[uuid.UUID]postgres.UnifiedTitle, len(localTitles))
	for _, title := range localTitles {
		titleByID[uuidFromPgtype(title.ID)] = title
	}

	for _, entry := range watchHistory {
		s.ensureTitleLoaded(ctx, titleByID, entry.UnifiedTitleID)
	}
	for _, entry := range watchlist {
		s.ensureTitleLoaded(ctx, titleByID, entry.UnifiedTitleID)
	}
	for _, action := range recentActions {
		s.ensureTitleLoaded(ctx, titleByID, action.UnifiedTitleID)
	}

	state := &userState{
		user:          user,
		preferences:   memoryFactsToPreferences(memoryFacts),
		watchHistory:  watchHistory,
		watchlist:     watchlist,
		blocked:       blocked,
		hidden:        hidden,
		recentActions: recentActions,
		titleByID:     titleByID,
		intent:        string(onboarding.ContentIntentMixed),
	}
	state.localTitles = make([]postgres.UnifiedTitle, 0, len(titleByID))
	for _, title := range titleByID {
		state.localTitles = append(state.localTitles, title)
	}
	sort.Slice(state.localTitles, func(i, j int) bool {
		if state.localTitles[i].CreatedAt.Time.Equal(state.localTitles[j].CreatedAt.Time) {
			return state.localTitles[i].CanonicalName < state.localTitles[j].CanonicalName
		}
		return state.localTitles[i].CreatedAt.Time.After(state.localTitles[j].CreatedAt.Time)
	})

	if user.ContentIntent.Valid && user.ContentIntent.String != "" {
		state.intent = user.ContentIntent.String
	}
	return state, nil
}

func (s *Service) ensureTitleLoaded(ctx context.Context, titleByID map[uuid.UUID]postgres.UnifiedTitle, id pgtype.UUID) {
	titleID := uuidFromPgtype(id)
	if titleID == uuid.Nil {
		return
	}
	if _, ok := titleByID[titleID]; ok {
		return
	}
	title, err := s.store.GetUnifiedTitleByID(ctx, id)
	if err != nil {
		s.warn("failed to load discover title context", "title_id", titleID.String(), "error", err)
		return
	}
	titleByID[titleID] = title
}

func (s *Service) buildExcludedSet(state *userState) {
	for _, item := range state.blocked {
		state.excludedIDs[uuidFromPgtype(item.UnifiedTitleID)] = struct{}{}
	}
	for _, item := range state.hidden {
		state.excludedIDs[uuidFromPgtype(item.UnifiedTitleID)] = struct{}{}
	}
	for _, item := range state.watchHistory {
		state.excludedIDs[uuidFromPgtype(item.UnifiedTitleID)] = struct{}{}
	}
	for _, item := range state.watchlist {
		state.excludedIDs[uuidFromPgtype(item.UnifiedTitleID)] = struct{}{}
	}
}

func (s *Service) buildPreferenceWeights(preferences []recommendation.Preference) map[string]float64 {
	return recommendation.BuildPreferenceWeights(preferences)
}

func (s *Service) buildConsumedWeights(state *userState) map[string]float64 {
	return recommendation.BuildConsumedWeights(recommendation.BuildState(toRecommendationInput(state)))
}

func (s *Service) buildActionAffinityWeights(state *userState) (map[string]float64, map[string]float64) {
	return recommendation.BuildActionAffinityWeights(recommendation.BuildState(toRecommendationInput(state)))
}

func (s *Service) rankPickedForYou(state *userState) []candidateScore {
	return toDiscoverCandidateScores(recommendation.RankPickedForYou(recommendation.BuildState(toRecommendationInput(state))))
}

func (s *Service) rankBasedOnTaste(state *userState) []candidateScore {
	return toDiscoverCandidateScores(recommendation.RankBasedOnTaste(recommendation.BuildState(toRecommendationInput(state))))
}

func (s *Service) rankOutsideYourUsual(state *userState) []candidateScore {
	return toDiscoverCandidateScores(recommendation.RankOutsideYourUsual(recommendation.BuildState(toRecommendationInput(state))))
}

func (s *Service) rankPopularNow(state *userState) []candidateScore {
	return toDiscoverCandidateScores(recommendation.RankPopularNow(recommendation.BuildState(toRecommendationInput(state))))
}

type sectionWeights struct {
	name             string
	preferSignal     float64
	preferConsumed   float64
	preferMoreLike   float64
	penalizeLessLike float64
	intentWeight     float64
	explorePenalty   float64
}

func (s *Service) rankCandidates(state *userState, weights sectionWeights) []candidateScore {
	return toDiscoverCandidateScores(recommendation.RankCandidates(recommendation.BuildState(toRecommendationInput(state)), recommendationSectionWeights(weights)))
}

func scoreSignals(signalSet map[string]struct{}, state *userState) ([]string, float64, float64, float64, float64) {
	return recommendation.ScoreSignals(signalSet, recommendation.BuildState(toRecommendationInput(state)))
}

func (s *Service) isAllowedForFeed(state *userState, id uuid.UUID) bool {
	if _, excluded := state.excludedIDs[id]; excluded {
		return false
	}
	title, ok := state.titleByID[id]
	if !ok {
		return false
	}
	return recommendation.TitleAllowedForIntent(title.TitleType, state.intent)
}

func (s *Service) buildSection(sectionID, desiredType, title string, popularPool []candidateScore, used map[uuid.UUID]struct{}, ranked []candidateScore) Section {
	section := recommendation.BuildSection(sectionID, desiredType, title, toRecommendationCandidateScores(popularPool), used, toRecommendationCandidateScores(ranked))
	return toDiscoverSection(section)
}

func pickCards(ranked []candidateScore, used map[uuid.UUID]struct{}, limit int) []candidateScore {
	return toDiscoverCandidateScores(recommendation.PickCards(toRecommendationCandidateScores(ranked), used, limit))
}

func toCards(selected []candidateScore) []Card {
	return toDiscoverCards(recommendation.ToCards(toRecommendationCandidateScores(selected)))
}

func buildSectionNarration(sectionType string, selected []candidateScore) string {
	return recommendation.BuildSectionNarration(sectionType, toRecommendationCandidateScores(selected))
}

func buildCardRationale(title postgres.UnifiedTitle, matchedSignals []string) string {
	return recommendation.BuildCardRationale(title, matchedSignals)
}

func buildPopularRationale(title postgres.UnifiedTitle, matchedSignals []string) string {
	return recommendation.BuildPopularRationale(title, matchedSignals)
}

func collectTopSectionSignals(selected []candidateScore, limit int) []string {
	return recommendation.CollectTopSectionSignals(toRecommendationCandidateScores(selected), limit)
}

func topSignalLabels(signalSet map[string]struct{}, weights map[string]float64, limit int) []string {
	return recommendation.TopSignalLabels(signalSet, weights, limit)
}

func makeTitleSignals(title postgres.UnifiedTitle) map[string]struct{} {
	return recommendation.MakeTitleSignals(title)
}

func signalKey(kind, value string) string {
	return recommendation.SignalKey(kind, value)
}

func displaySignal(signal string) string {
	return recommendation.DisplaySignal(signal)
}

func joinNatural(items []string) string {
	return recommendation.JoinNatural(items)
}

func normalizeValues(values []string) []string {
	return recommendation.NormalizeValues(values)
}

func readableTitleType(titleType string) string {
	return recommendation.ReadableTitleType(titleType)
}

func compareTitles(left, right postgres.UnifiedTitle) bool {
	return recommendation.CompareTitles(left, right)
}

func localPopularityScore(title postgres.UnifiedTitle) int64 {
	return recommendation.LocalPopularityScore(title)
}

func titleAllowedForIntent(titleType, intent string) bool {
	return recommendation.TitleAllowedForIntent(titleType, intent)
}

func titleIntentBoost(title postgres.UnifiedTitle, intent string) float64 {
	return recommendation.TitleIntentBoost(title, intent)
}

func toRecommendationInput(state *userState) recommendation.Input {
	return recommendation.Input{
		User:          state.user,
		Preferences:   state.preferences,
		WatchHistory:  state.watchHistory,
		Watchlist:     state.watchlist,
		Blocked:       state.blocked,
		Hidden:        state.hidden,
		RecentActions: state.recentActions,
		LocalTitles:   state.localTitles,
	}
}

func memoryFactsToPreferences(facts []postgres.MemoryFact) []recommendation.Preference {
	if len(facts) == 0 {
		return nil
	}
	preferences := make([]recommendation.Preference, 0, len(facts))
	for _, fact := range facts {
		pref, ok := memoryFactToPreference(fact)
		if !ok {
			continue
		}
		preferences = append(preferences, pref)
	}
	return preferences
}

func memoryFactToPreference(fact postgres.MemoryFact) (recommendation.Preference, bool) {
	typedKey := strings.TrimSpace(fact.TypedKey.String)
	if !fact.TypedKey.Valid {
		typedKey = ""
	}
	normalizedValue := strings.TrimSpace(fact.NormalizedValue.String)
	if !fact.NormalizedValue.Valid {
		normalizedValue = ""
	}
	if typedKey == "" || normalizedValue == "" {
		return recommendation.Preference{}, false
	}
	prefType := preferenceTypeFromTypedKey(typedKey)
	if prefType == "" {
		return recommendation.Preference{}, false
	}
	return recommendation.Preference{
		Type:             prefType,
		Value:            normalizedValue,
		Confidence:       fact.Confidence,
		ObservationCount: 1,
	}, true
}

func preferenceTypeFromTypedKey(typedKey string) string {
	key := strings.ToLower(strings.TrimSpace(typedKey))
	if key == "" {
		return ""
	}
	if idx := strings.LastIndex(key, "."); idx >= 0 && idx < len(key)-1 {
		suffix := key[idx+1:]
		switch suffix {
		case "genre", "theme", "pacing", "mood":
			return suffix
		}
	}
	return key
}

func toRecommendationCandidateScores(items []candidateScore) []recommendation.CandidateScore {
	out := make([]recommendation.CandidateScore, 0, len(items))
	for _, item := range items {
		out = append(out, recommendation.CandidateScore{
			Title:          item.title,
			Score:          item.score,
			MatchedSignals: append([]string(nil), item.matchedSignals...),
			ShortRationale: item.shortRationale,
			PopularityRank: item.popularityRank,
			SectionRank:    item.sectionRank,
		})
	}
	return out
}

func toDiscoverCandidateScores(items []recommendation.CandidateScore) []candidateScore {
	out := make([]candidateScore, 0, len(items))
	for _, item := range items {
		out = append(out, candidateScore{
			title:          item.Title,
			score:          item.Score,
			matchedSignals: append([]string(nil), item.MatchedSignals...),
			shortRationale: item.ShortRationale,
			popularityRank: item.PopularityRank,
			sectionRank:    item.SectionRank,
		})
	}
	return out
}

func toDiscoverCards(items []recommendation.Card) []Card {
	out := make([]Card, 0, len(items))
	for _, item := range items {
		out = append(out, Card{
			UnifiedTitleID:   item.UnifiedTitleID,
			TitleType:        item.TitleType,
			CanonicalName:    item.CanonicalName,
			PosterURL:        item.PosterURL,
			Year:             item.Year,
			ShortRationale:   item.ShortRationale,
			MatchedSignals:   append([]string(nil), item.MatchedSignals...),
			AvailableActions: append([]string(nil), item.AvailableActions...),
		})
	}
	return out
}

func toDiscoverSection(item recommendation.Section) Section {
	return Section{
		SectionID:   item.SectionID,
		SectionType: item.SectionType,
		Title:       item.Title,
		Narration:   item.Narration,
		Cards:       toDiscoverCards(item.Cards),
	}
}

func recommendationSectionWeights(weights sectionWeights) recommendation.SectionWeights {
	return recommendation.SectionWeights{
		Name:             weights.name,
		PreferSignal:     weights.preferSignal,
		PreferConsumed:   weights.preferConsumed,
		PreferMoreLike:   weights.preferMoreLike,
		PenalizeLessLike: weights.penalizeLessLike,
		IntentWeight:     weights.intentWeight,
		ExplorePenalty:   weights.explorePenalty,
	}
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

func (s *Service) refreshLocalCorpus(ctx context.Context, userID uuid.UUID) error {
	if s.store == nil || s.entities == nil || s.metadata == nil {
		return fmt.Errorf("discover refresh dependencies are not configured")
	}
	state, err := s.loadUserState(ctx, userID)
	if err != nil {
		return err
	}
	refreshErrs := s.refreshCandidates(ctx, s.buildRefreshCandidates(ctx, state))
	if len(refreshErrs) > 0 {
		return errors.New(strings.Join(refreshErrs, "; "))
	}
	return nil
}

func (s *Service) refreshCandidates(ctx context.Context, candidates []refreshCandidate) []string {
	if len(candidates) == 0 {
		return nil
	}

	concurrency := minInt(refreshProviderConcurrency, len(candidates))
	jobs := make(chan int)
	errs := make([]string, len(candidates))
	var wg sync.WaitGroup
	wg.Add(concurrency)
	for i := 0; i < concurrency; i++ {
		go func() {
			defer wg.Done()
			for idx := range jobs {
				candidate := candidates[idx]
				titleType := candidate.entityTitleType
				if _, err := s.entities.GetOrCreateTitleByProviderID(ctx, candidate.provider, candidate.providerID, &titleType); err != nil {
					errs[idx] = fmt.Sprintf("resolve %s:%s: %v", candidate.provider, candidate.providerID, err)
					continue
				}
				if _, err := s.metadata.GetMetadata(ctx, candidate.provider, candidate.providerID, candidate.metadataTitleType); err != nil {
					errs[idx] = fmt.Sprintf("metadata %s:%s: %v", candidate.provider, candidate.providerID, err)
				}
			}
		}()
	}
	for idx := range candidates {
		jobs <- idx
	}
	close(jobs)
	wg.Wait()

	result := make([]string, 0, len(candidates))
	for _, err := range errs {
		if err != "" {
			result = append(result, err)
		}
	}
	return result
}

func (s *Service) buildRefreshCandidates(ctx context.Context, state *userState) []refreshCandidate {
	all := make([]refreshCandidate, 0, refreshWorkCap)
	switch state.intent {
	case string(onboarding.ContentIntentAnimeOnly):
		all = append(all, s.animeRefreshCandidates(ctx)...)
	case string(onboarding.ContentIntentWesternOnly):
		all = append(all, s.westernRefreshCandidates(ctx, state)...)
	default:
		anime := s.animeRefreshCandidates(ctx)
		western := s.westernRefreshCandidates(ctx, state)
		all = append(all, anime[:minInt(len(anime), refreshWorkCap/2)]...)
		all = append(all, western[:minInt(len(western), refreshWorkCap-(refreshWorkCap/2))]...)
	}
	seen := make(map[string]struct{}, len(all))
	result := make([]refreshCandidate, 0, refreshWorkCap)
	for _, item := range all {
		key := item.provider + ":" + item.providerID + ":" + item.metadataTitleType
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, item)
		if len(result) == refreshWorkCap {
			break
		}
	}
	return result
}

func (s *Service) animeRefreshCandidates(ctx context.Context) []refreshCandidate {
	if s.anilist == nil {
		return nil
	}
	result := make([]refreshCandidate, 0, refreshItemsPerSource*3)
	if page, err := s.anilist.GetTrendingAnime(ctx, 1, refreshItemsPerSource); err == nil {
		result = append(result, animePageCandidates(page)...)
	} else {
		s.warn("discover anime trending refresh failed", "error", err)
	}
	if page, err := s.anilist.GetPopularAnime(ctx, 1, refreshItemsPerSource); err == nil {
		result = append(result, animePageCandidates(page)...)
	} else {
		s.warn("discover anime popular refresh failed", "error", err)
	}
	year, season := s.seasonProvider(s.now())
	if page, err := s.anilist.GetSeasonalAnime(ctx, year, season, 1, refreshItemsPerSource); err == nil {
		result = append(result, animePageCandidates(page)...)
	} else {
		s.warn("discover anime seasonal refresh failed", "error", err, "season", season, "year", year)
	}
	return result
}

func animePageCandidates(page *anilist.Page) []refreshCandidate {
	if page == nil {
		return nil
	}
	result := make([]refreshCandidate, 0, len(page.Media))
	for _, media := range page.Media {
		result = append(result, refreshCandidate{
			provider:          "anilist",
			providerID:        strconv.Itoa(media.ID),
			entityTitleType:   "anime",
			metadataTitleType: "anime",
		})
	}
	return result
}

func (s *Service) westernRefreshCandidates(ctx context.Context, state *userState) []refreshCandidate {
	if s.tmdb == nil {
		return nil
	}
	genres := preferredRefreshGenres(state.preferences)
	result := make([]refreshCandidate, 0, refreshItemsPerSource*refreshGenreSourceCount*2)
	for _, genre := range genres[:minInt(refreshGenreSourceCount, len(genres))] {
		genreID, ok := tmdbGenreMap[genre]
		if !ok {
			continue
		}
		if movies, err := s.tmdb.GetPopularMoviesByGenre(ctx, genreID); err == nil {
			result = append(result, movieCandidates(movies[:minInt(refreshItemsPerSource, len(movies))])...)
		} else {
			s.warn("discover movie refresh failed", "genre", genre, "error", err)
		}
		if shows, err := s.tmdb.GetPopularTVShowsByGenre(ctx, genreID); err == nil {
			result = append(result, tvCandidates(shows[:minInt(refreshItemsPerSource, len(shows))])...)
		} else {
			s.warn("discover tv refresh failed", "genre", genre, "error", err)
		}
	}
	return result
}

func preferredRefreshGenres(preferences []recommendation.Preference) []string {
	weights := map[string]float64{}
	for _, pref := range preferences {
		if pref.Type != "genre" {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(pref.Value))
		if _, ok := tmdbGenreMap[key]; !ok {
			continue
		}
		weights[key] += float64(pref.Confidence) + float64(pref.ObservationCount)*0.25
	}
	if len(weights) == 0 {
		return append([]string(nil), westernDefaultGenres...)
	}
	type pair struct {
		genre  string
		weight float64
	}
	pairs := make([]pair, 0, len(weights))
	for genre, weight := range weights {
		pairs = append(pairs, pair{genre: genre, weight: weight})
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].weight == pairs[j].weight {
			return pairs[i].genre < pairs[j].genre
		}
		return pairs[i].weight > pairs[j].weight
	})
	result := make([]string, 0, len(pairs))
	for _, item := range pairs {
		result = append(result, item.genre)
	}
	for _, fallback := range westernDefaultGenres {
		if len(result) >= refreshGenreSourceCount {
			break
		}
		if !containsString(result, fallback) {
			result = append(result, fallback)
		}
	}
	return result
}

func movieCandidates(items []tmdb.Movie) []refreshCandidate {
	result := make([]refreshCandidate, 0, len(items))
	for _, item := range items {
		result = append(result, refreshCandidate{provider: "tmdb", providerID: strconv.Itoa(item.ID), entityTitleType: "movie", metadataTitleType: "movie"})
	}
	return result
}

func tvCandidates(items []tmdb.TVShow) []refreshCandidate {
	result := make([]refreshCandidate, 0, len(items))
	for _, item := range items {
		result = append(result, refreshCandidate{provider: "tmdb", providerID: strconv.Itoa(item.ID), entityTitleType: "series", metadataTitleType: "tv"})
	}
	return result
}

func containsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (s *Service) RecordAction(ctx context.Context, userID uuid.UUID, req ActionRequest) (*ActionResponse, error) {
	if s.store == nil {
		return nil, fmt.Errorf("discover action store is not configured")
	}

	normalized := ActionRequest{
		ActionType:     strings.TrimSpace(req.ActionType),
		UnifiedTitleID: strings.TrimSpace(req.UnifiedTitleID),
		FeedID:         strings.TrimSpace(req.FeedID),
		SectionID:      strings.TrimSpace(req.SectionID),
	}

	titleID, err := validateActionRequest(normalized)
	if err != nil {
		return nil, err
	}

	var response *ActionResponse
	exec := func(store discoverStore) error {
		now := time.Now().UTC()
		var actionExpiresAt pgtype.Timestamptz

		switch normalized.ActionType {
		case ActionAddToWatchlist:
			if _, err := store.UpsertWatchlistEntry(ctx, postgres.UpsertWatchlistEntryParams{
				UserID:          pgUUID(userID),
				UnifiedTitleID:  pgUUID(titleID),
				Priority:        0,
				Notes:           pgtype.Text{},
				Source:          "recommendation",
				SourceMessageID: pgtype.UUID{},
			}); err != nil {
				return fmt.Errorf("upsert watchlist entry: %w", err)
			}
		case ActionMarkWatched:
			if _, err := store.UpsertWatchEntry(ctx, postgres.UpsertWatchEntryParams{
				UserID:          pgUUID(userID),
				UnifiedTitleID:  pgUUID(titleID),
				Source:          "manual_ui",
				ProviderEntryID: pgtype.Text{},
				Status:          "completed",
				Progress:        0,
				TotalEpisodes:   pgtype.Int4{},
				Rating:          pgtype.Int4{},
				StartedAt:       pgTimestamptz(now),
				CompletedAt:     pgTimestamptz(now),
				LastWatchedAt:   pgTimestamptz(now),
			}); err != nil {
				return fmt.Errorf("upsert watch history entry: %w", err)
			}
		case ActionBlockTitle:
			if _, err := store.UpsertBlockedTitle(ctx, postgres.UpsertBlockedTitleParams{
				UserID:         pgUUID(userID),
				UnifiedTitleID: pgUUID(titleID),
				Reason:         pgtype.Text{},
			}); err != nil {
				return fmt.Errorf("upsert blocked title: %w", err)
			}
		case ActionHide:
			actionExpiresAt = pgTimestamptz(now.Add(hideCooldown))
		case ActionMoreLikeThis, ActionLessLikeThis:
		}

		action, err := store.CreateDiscoverAction(ctx, postgres.CreateDiscoverActionParams{
			UserID:         pgUUID(userID),
			UnifiedTitleID: pgUUID(titleID),
			ActionType:     normalized.ActionType,
			FeedID:         normalized.FeedID,
			SectionID:      normalized.SectionID,
			ExpiresAt:      actionExpiresAt,
		})
		if err != nil {
			return fmt.Errorf("create discover action: %w", err)
		}

		response = toActionResponse(action)
		return nil
	}

	if s.txRunner != nil {
		if err := s.txRunner.WithinTx(ctx, exec); err != nil {
			return nil, err
		}
		return response, nil
	}

	if err := exec(s.store); err != nil {
		return nil, err
	}

	return response, nil
}

func validateActionRequest(req ActionRequest) (uuid.UUID, error) {
	if req.ActionType == "" {
		return uuid.Nil, fmt.Errorf("%w: action_type is required", errInvalidActionRequest)
	}
	if req.UnifiedTitleID == "" {
		return uuid.Nil, fmt.Errorf("%w: unified_title_id is required", errInvalidActionRequest)
	}
	if req.FeedID == "" {
		return uuid.Nil, fmt.Errorf("%w: feed_id is required", errInvalidActionRequest)
	}
	if req.SectionID == "" {
		return uuid.Nil, fmt.Errorf("%w: section_id is required", errInvalidActionRequest)
	}

	switch req.ActionType {
	case ActionAddToWatchlist, ActionMarkWatched, ActionHide, ActionBlockTitle, ActionMoreLikeThis, ActionLessLikeThis:
	default:
		return uuid.Nil, fmt.Errorf("%w: unsupported action_type %q", errInvalidActionRequest, req.ActionType)
	}

	titleID, err := uuid.Parse(req.UnifiedTitleID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: invalid unified_title_id", errInvalidActionRequest)
	}

	return titleID, nil
}

func toActionResponse(action postgres.DiscoverAction) *ActionResponse {
	response := &ActionResponse{
		ActionID:       uuidFromPgtype(action.ID).String(),
		ActionType:     action.ActionType,
		UnifiedTitleID: uuidFromPgtype(action.UnifiedTitleID).String(),
		FeedID:         action.FeedID,
		SectionID:      action.SectionID,
		CreatedAt:      action.CreatedAt.Time.UTC(),
		Persisted:      true,
	}
	if action.ExpiresAt.Valid {
		expiresAt := action.ExpiresAt.Time.UTC()
		response.ExpiresAt = &expiresAt
	}
	return response
}

func pgUUID(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
}

func pgTimestamptz(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t.UTC(), Valid: true}
}

func uuidFromPgtype(id pgtype.UUID) uuid.UUID {
	return uuid.UUID(id.Bytes)
}

func (s *Service) warn(msg string, keysAndValues ...any) {
	if s.logger != nil {
		s.logger.Warn(msg, keysAndValues...)
	}
}
