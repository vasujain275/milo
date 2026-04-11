package discover

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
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
	GetPreferencesForUser(ctx context.Context, userID pgtype.UUID) ([]postgres.UserPreference, error)
	GetUnifiedTitleByID(ctx context.Context, id pgtype.UUID) (postgres.UnifiedTitle, error)
	GetUserByID(ctx context.Context, id pgtype.UUID) (postgres.User, error)
	ListActiveHiddenDiscoverActions(ctx context.Context, userID pgtype.UUID) ([]postgres.DiscoverAction, error)
	ListBlockedTitles(ctx context.Context, userID pgtype.UUID) ([]postgres.BlockedTitle, error)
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
	preferences   []postgres.UserPreference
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
	if s.store == nil {
		return nil, fmt.Errorf("discover store is not configured")
	}

	state, err := s.loadUserState(ctx, userID)
	if err != nil {
		return nil, err
	}

	popularPool := s.rankPopularNow(state)
	used := make(map[uuid.UUID]struct{}, sectionCount*cardsPerRail)
	sections := make([]Section, 0, sectionCount)

	sections = append(sections, s.buildSection("picked-for-you", "picked_for_you", "Picked for you", popularPool, used, s.rankPickedForYou(state)))
	sections = append(sections, s.buildSection("based-on-your-taste", "based_on_your_taste", "Based on your taste", popularPool, used, s.rankBasedOnTaste(state)))
	sections = append(sections, s.buildSection("outside-your-usual", "outside_your_usual", "Try something a bit outside your usual", popularPool, used, s.rankOutsideYourUsual(state)))

	now := s.now()
	feed := &FeedResponse{
		FeedID:      fmt.Sprintf("%s-%s", feedIDPrefix, now.Format("2006010215")),
		FeedVersion: feedVersion,
		GeneratedAt: now.Format(time.RFC3339),
		ExpiresAt:   now.Add(feedTTL).Format(time.RFC3339),
		IsStale:     false,
		Sections:    sections,
	}
	return feed, nil
}

func (s *Service) loadUserState(ctx context.Context, userID uuid.UUID) (*userState, error) {
	pgUserID := pgUUID(userID)

	user, err := s.store.GetUserByID(ctx, pgUserID)
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}
	preferences, err := s.store.GetPreferencesForUser(ctx, pgUserID)
	if err != nil {
		return nil, fmt.Errorf("get preferences: %w", err)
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

	profiles := make(map[uuid.UUID]titleProfile, len(titleByID))
	for id, title := range titleByID {
		profiles[id] = titleProfile{title: title, signalSet: makeTitleSignals(title)}
	}

	state := &userState{
		user:          user,
		preferences:   preferences,
		watchHistory:  watchHistory,
		watchlist:     watchlist,
		blocked:       blocked,
		hidden:        hidden,
		recentActions: recentActions,
		titleByID:     titleByID,
		profiles:      profiles,
		excludedIDs:   make(map[uuid.UUID]struct{}),
		intent:        string(onboarding.ContentIntentMixed),
	}
	state.localTitles = make([]postgres.UnifiedTitle, 0, len(profiles))
	for _, profile := range profiles {
		state.localTitles = append(state.localTitles, profile.title)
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
	s.buildExcludedSet(state)
	state.positivePrefs = s.buildPreferenceWeights(preferences)
	state.consumedPrefs = s.buildConsumedWeights(state)
	state.moreLikePrefs, state.lessLikePrefs = s.buildActionAffinityWeights(state)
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

func (s *Service) buildPreferenceWeights(preferences []postgres.UserPreference) map[string]float64 {
	weights := map[string]float64{}
	for _, pref := range preferences {
		key := signalKey(pref.PreferenceType, pref.Value)
		weights[key] += preferenceSignalWeight*float64(pref.Confidence) + float64(pref.ObservationCount)*0.25
	}
	return weights
}

func (s *Service) buildConsumedWeights(state *userState) map[string]float64 {
	weights := map[string]float64{}
	for _, item := range state.watchHistory {
		profile, ok := state.profiles[uuidFromPgtype(item.UnifiedTitleID)]
		if !ok {
			continue
		}
		for signal := range profile.signalSet {
			weights[signal] += consumedSignalWeight
		}
	}
	for _, item := range state.watchlist {
		profile, ok := state.profiles[uuidFromPgtype(item.UnifiedTitleID)]
		if !ok {
			continue
		}
		for signal := range profile.signalSet {
			weights[signal] += consumedSignalWeight / 2
		}
	}
	return weights
}

func (s *Service) buildActionAffinityWeights(state *userState) (map[string]float64, map[string]float64) {
	more := map[string]float64{}
	less := map[string]float64{}
	for index, action := range state.recentActions {
		profile, ok := state.profiles[uuidFromPgtype(action.UnifiedTitleID)]
		if !ok {
			continue
		}
		weight := float64(recentActionLimit-index) / float64(recentActionLimit)
		target := more
		scale := recentBoostWeight
		switch action.ActionType {
		case ActionMoreLikeThis:
		case ActionLessLikeThis:
			target = less
			scale = recentPenaltyWeight
		default:
			continue
		}
		for signal := range profile.signalSet {
			target[signal] += scale * weight
		}
	}
	return more, less
}

func (s *Service) rankPickedForYou(state *userState) []candidateScore {
	return s.rankCandidates(state, sectionWeights{
		name:             "picked_for_you",
		preferSignal:     1.25,
		preferConsumed:   0.8,
		preferMoreLike:   1.1,
		penalizeLessLike: 1.2,
		intentWeight:     1.0,
		explorePenalty:   0,
	})
}

func (s *Service) rankBasedOnTaste(state *userState) []candidateScore {
	return s.rankCandidates(state, sectionWeights{
		name:             "based_on_your_taste",
		preferSignal:     1.05,
		preferConsumed:   1.2,
		preferMoreLike:   0.9,
		penalizeLessLike: 1.25,
		intentWeight:     0.8,
		explorePenalty:   0.25,
	})
}

func (s *Service) rankOutsideYourUsual(state *userState) []candidateScore {
	return s.rankCandidates(state, sectionWeights{
		name:             "outside_your_usual",
		preferSignal:     0.65,
		preferConsumed:   0.45,
		preferMoreLike:   0.25,
		penalizeLessLike: 1.1,
		intentWeight:     0.6,
		explorePenalty:   -0.9,
	})
}

func (s *Service) rankPopularNow(state *userState) []candidateScore {
	ranked := make([]candidateScore, 0, len(state.localTitles))
	for idx, title := range state.localTitles {
		id := uuidFromPgtype(title.ID)
		if !s.isAllowedForFeed(state, id) {
			continue
		}
		matchedSignals := topSignalLabels(state.profiles[id].signalSet, nil, 2)
		ranked = append(ranked, candidateScore{
			title:          title,
			score:          float64(len(state.localTitles)-idx) + float64(localPopularityScore(title))*popularityTieBreak,
			matchedSignals: matchedSignals,
			shortRationale: buildPopularRationale(title, matchedSignals),
			popularityRank: idx,
		})
	}
	return ranked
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
	ranked := make([]candidateScore, 0, len(state.localTitles))
	for idx, title := range state.localTitles {
		id := uuidFromPgtype(title.ID)
		if !s.isAllowedForFeed(state, id) {
			continue
		}
		profile := state.profiles[id]
		matched, signalScore, consumedScore, moreScore, lessScore := scoreSignals(profile.signalSet, state)
		if len(matched) == 0 && weights.name != "outside_your_usual" {
			continue
		}
		score := signalScore*weights.preferSignal + consumedScore*weights.preferConsumed + moreScore*weights.preferMoreLike - lessScore*weights.penalizeLessLike
		score += titleIntentBoost(title, state.intent) * weights.intentWeight
		score -= float64(len(matched)) * weights.explorePenalty
		score += float64(localPopularityScore(title)) * popularityTieBreak
		if weights.name == "outside_your_usual" {
			if len(matched) == 0 {
				score -= 6
			}
			if len(matched) >= 4 {
				score -= 8
			}
		}
		ranked = append(ranked, candidateScore{
			title:          title,
			score:          score,
			matchedSignals: matched,
			shortRationale: buildCardRationale(title, matched),
			popularityRank: idx,
		})
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].score == ranked[j].score {
			return compareTitles(ranked[i].title, ranked[j].title)
		}
		return ranked[i].score > ranked[j].score
	})
	for i := range ranked {
		ranked[i].sectionRank = i
	}
	return ranked
}

func scoreSignals(signalSet map[string]struct{}, state *userState) ([]string, float64, float64, float64, float64) {
	matched := make([]rankedSignal, 0, len(signalSet))
	var signalScore float64
	var consumedScore float64
	var moreScore float64
	var lessScore float64
	for signal := range signalSet {
		base := state.positivePrefs[signal]
		consumed := state.consumedPrefs[signal]
		more := state.moreLikePrefs[signal]
		less := state.lessLikePrefs[signal]
		if base == 0 && consumed == 0 && more == 0 && less == 0 {
			continue
		}
		signalScore += base
		consumedScore += consumed
		moreScore += more
		lessScore += less
		matched = append(matched, rankedSignal{key: signal, weight: base + consumed + more - less})
	}
	sort.Slice(matched, func(i, j int) bool {
		if matched[i].weight == matched[j].weight {
			return matched[i].key < matched[j].key
		}
		return matched[i].weight > matched[j].weight
	})
	labels := make([]string, 0, minInt(3, len(matched)))
	for _, item := range matched {
		if len(labels) == 3 {
			break
		}
		labels = append(labels, displaySignal(item.key))
	}
	return labels, signalScore, consumedScore, moreScore, lessScore
}

func (s *Service) isAllowedForFeed(state *userState, id uuid.UUID) bool {
	if _, excluded := state.excludedIDs[id]; excluded {
		return false
	}
	title, ok := state.titleByID[id]
	if !ok {
		return false
	}
	return titleAllowedForIntent(title.TitleType, state.intent)
}

func (s *Service) buildSection(sectionID, desiredType, title string, popularPool []candidateScore, used map[uuid.UUID]struct{}, ranked []candidateScore) Section {
	tentativeUsed := make(map[uuid.UUID]struct{}, len(used)+cardsPerRail)
	for id := range used {
		tentativeUsed[id] = struct{}{}
	}
	selected := pickCards(ranked, tentativeUsed, cardsPerRail)
	sectionType := desiredType
	sectionTitle := title
	if len(selected) < minimumCardsForPersonalized {
		selected = pickCards(popularPool, used, cardsPerRail)
		sectionType = "popular_now"
		sectionTitle = "Popular now"
	} else {
		for _, item := range selected {
			used[uuidFromPgtype(item.title.ID)] = struct{}{}
		}
	}
	return Section{
		SectionID:   sectionID,
		SectionType: sectionType,
		Title:       sectionTitle,
		Narration:   buildSectionNarration(sectionType, selected),
		Cards:       toCards(selected),
	}
}

func pickCards(ranked []candidateScore, used map[uuid.UUID]struct{}, limit int) []candidateScore {
	selected := make([]candidateScore, 0, limit)
	for _, item := range ranked {
		id := uuidFromPgtype(item.title.ID)
		if _, exists := used[id]; exists {
			continue
		}
		used[id] = struct{}{}
		selected = append(selected, item)
		if len(selected) == limit {
			break
		}
	}
	return selected
}

func toCards(selected []candidateScore) []Card {
	cards := make([]Card, 0, len(selected))
	for _, item := range selected {
		year := 0
		if item.title.Year.Valid {
			year = int(item.title.Year.Int32)
		}
		posterURL := ""
		if item.title.PosterUrl.Valid {
			posterURL = item.title.PosterUrl.String
		}
		cards = append(cards, Card{
			UnifiedTitleID:   uuidFromPgtype(item.title.ID).String(),
			TitleType:        item.title.TitleType,
			CanonicalName:    item.title.CanonicalName,
			PosterURL:        posterURL,
			Year:             year,
			ShortRationale:   item.shortRationale,
			MatchedSignals:   append([]string(nil), item.matchedSignals...),
			AvailableActions: append([]string(nil), defaultActions...),
		})
	}
	return cards
}

func buildSectionNarration(sectionType string, selected []candidateScore) string {
	signals := collectTopSectionSignals(selected, 2)
	signalText := joinNatural(signals)
	switch sectionType {
	case "picked_for_you":
		if signalText == "" {
			return "A deterministic first pass built from your strongest local Milo taste signals."
		}
		return fmt.Sprintf("A deterministic first pass leaning into %s from your local Milo history.", signalText)
	case "based_on_your_taste":
		if signalText == "" {
			return "These picks mirror patterns from the genres, themes, and titles you already reinforce in Milo."
		}
		return fmt.Sprintf("These picks stay close to the patterns you reinforce most, especially %s.", signalText)
	case "outside_your_usual":
		if signalText == "" {
			return "A controlled stretch section that stays adjacent to your profile without repeating the same lane."
		}
		return fmt.Sprintf("A controlled stretch section with lighter overlap through %s.", signalText)
	default:
		if signalText == "" {
			return "Best-effort local picks from Milo's current catalog."
		}
		return fmt.Sprintf("Best-effort local picks with recent local strength around %s.", signalText)
	}
}

func buildCardRationale(title postgres.UnifiedTitle, matchedSignals []string) string {
	parts := make([]string, 0, 2)
	if len(matchedSignals) > 0 {
		parts = append(parts, fmt.Sprintf("Matches your %s signals", joinNatural(matchedSignals[:minInt(2, len(matchedSignals))])))
	}
	if len(title.Genres) > 0 {
		parts = append(parts, fmt.Sprintf("with %s", joinNatural(normalizeValues(title.Genres[:minInt(2, len(title.Genres))]))))
	} else if len(title.Themes) > 0 {
		parts = append(parts, fmt.Sprintf("with %s themes", joinNatural(normalizeValues(title.Themes[:minInt(2, len(title.Themes))]))))
	}
	if len(parts) == 0 {
		return fmt.Sprintf("A deterministic local pick from Milo's %s catalog.", readableTitleType(title.TitleType))
	}
	return strings.TrimSuffix(strings.Join(parts, " "), ".") + "."
}

func buildPopularRationale(title postgres.UnifiedTitle, matchedSignals []string) string {
	if len(matchedSignals) > 0 {
		return fmt.Sprintf("Popular in Milo's local %s pool, with nearby signals like %s.", readableTitleType(title.TitleType), joinNatural(matchedSignals))
	}
	return fmt.Sprintf("Popular in Milo's local %s pool and kept as a deterministic fallback.", readableTitleType(title.TitleType))
}

func collectTopSectionSignals(selected []candidateScore, limit int) []string {
	counts := map[string]int{}
	for _, item := range selected {
		for _, signal := range item.matchedSignals {
			counts[signal]++
		}
	}
	type pair struct {
		label string
		count int
	}
	pairs := make([]pair, 0, len(counts))
	for label, count := range counts {
		pairs = append(pairs, pair{label: label, count: count})
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].count == pairs[j].count {
			return pairs[i].label < pairs[j].label
		}
		return pairs[i].count > pairs[j].count
	})
	result := make([]string, 0, minInt(limit, len(pairs)))
	for _, item := range pairs {
		if len(result) == limit {
			break
		}
		result = append(result, item.label)
	}
	return result
}

func topSignalLabels(signalSet map[string]struct{}, weights map[string]float64, limit int) []string {
	type pair struct {
		key    string
		weight float64
	}
	pairs := make([]pair, 0, len(signalSet))
	for signal := range signalSet {
		weight := 0.0
		if weights != nil {
			weight = weights[signal]
		}
		pairs = append(pairs, pair{key: signal, weight: weight})
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].weight == pairs[j].weight {
			return pairs[i].key < pairs[j].key
		}
		return pairs[i].weight > pairs[j].weight
	})
	labels := make([]string, 0, minInt(limit, len(pairs)))
	for _, item := range pairs {
		if len(labels) == limit {
			break
		}
		labels = append(labels, displaySignal(item.key))
	}
	return labels
}

func makeTitleSignals(title postgres.UnifiedTitle) map[string]struct{} {
	signals := map[string]struct{}{
		signalKey("title_type", title.TitleType): {},
	}
	for _, genre := range title.Genres {
		signals[signalKey("genre", genre)] = struct{}{}
	}
	for _, theme := range title.Themes {
		signals[signalKey("theme", theme)] = struct{}{}
	}
	return signals
}

func signalKey(kind, value string) string {
	return strings.ToLower(strings.TrimSpace(kind)) + ":" + strings.ToLower(strings.TrimSpace(value))
}

func displaySignal(signal string) string {
	parts := strings.SplitN(signal, ":", 2)
	if len(parts) != 2 {
		return signal
	}
	value := strings.ReplaceAll(parts[1], "_", " ")
	value = strings.ReplaceAll(value, "-", " ")
	value = strings.TrimSpace(value)
	return value
}

func joinNatural(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	case 2:
		return items[0] + " and " + items[1]
	default:
		return strings.Join(items[:len(items)-1], ", ") + ", and " + items[len(items)-1]
	}
}

func normalizeValues(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		out = append(out, displaySignal("v:"+value))
	}
	return out
}

func readableTitleType(titleType string) string {
	switch titleType {
	case "anime":
		return "anime"
	case "series":
		return "series"
	default:
		return "movie"
	}
}

func compareTitles(left, right postgres.UnifiedTitle) bool {
	if left.CreatedAt.Time.Equal(right.CreatedAt.Time) {
		if left.CanonicalName == right.CanonicalName {
			return uuidFromPgtype(left.ID).String() < uuidFromPgtype(right.ID).String()
		}
		return left.CanonicalName < right.CanonicalName
	}
	return left.CreatedAt.Time.After(right.CreatedAt.Time)
}

func localPopularityScore(title postgres.UnifiedTitle) int64 {
	return title.CreatedAt.Time.Unix()
}

func titleAllowedForIntent(titleType, intent string) bool {
	switch intent {
	case string(onboarding.ContentIntentAnimeOnly):
		return titleType == "anime"
	case string(onboarding.ContentIntentWesternOnly):
		return titleType == "movie" || titleType == "series"
	default:
		return titleType == "anime" || titleType == "movie" || titleType == "series"
	}
}

func titleIntentBoost(title postgres.UnifiedTitle, intent string) float64 {
	if !titleAllowedForIntent(title.TitleType, intent) {
		return -1000
	}
	switch intent {
	case string(onboarding.ContentIntentAnimeOnly):
		return 12
	case string(onboarding.ContentIntentWesternOnly):
		if title.TitleType == "movie" || title.TitleType == "series" {
			return 10
		}
		return -1000
	default:
		switch title.TitleType {
		case "anime":
			return 4
		case "series":
			return 3
		default:
			return 2
		}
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
	candidates := s.buildRefreshCandidates(ctx, state)
	var refreshErrs []string
	for _, candidate := range candidates {
		titleType := candidate.entityTitleType
		if _, err := s.entities.GetOrCreateTitleByProviderID(ctx, candidate.provider, candidate.providerID, &titleType); err != nil {
			refreshErrs = append(refreshErrs, fmt.Sprintf("resolve %s:%s: %v", candidate.provider, candidate.providerID, err))
			continue
		}
		if _, err := s.metadata.GetMetadata(ctx, candidate.provider, candidate.providerID, candidate.metadataTitleType); err != nil {
			refreshErrs = append(refreshErrs, fmt.Sprintf("metadata %s:%s: %v", candidate.provider, candidate.providerID, err))
		}
	}
	if len(refreshErrs) > 0 {
		return errors.New(strings.Join(refreshErrs, "; "))
	}
	return nil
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

func preferredRefreshGenres(preferences []postgres.UserPreference) []string {
	weights := map[string]float64{}
	for _, pref := range preferences {
		if pref.PreferenceType != "genre" {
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
