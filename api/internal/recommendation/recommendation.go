package recommendation

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/anilist"
	"github.com/vasujain275/milo/internal/onboarding"
)

const (
	feedIDPrefix                        = "discover-v0.1"
	feedVersion                         = "v0.1"
	feedTTL                             = 6 * time.Hour
	sectionCount                        = 3
	cardsPerRail                        = 6
	minimumCardsForPersonalized         = 4
	recentActionLimit                   = 50
	preferenceSignalWeight      float64 = 10
	consumedSignalWeight        float64 = 4
	recentBoostWeight           float64 = 3
	recentPenaltyWeight         float64 = 4
	popularityTieBreak          float64 = 0.001
)

var defaultActions = []string{
	"add_to_watchlist",
	"mark_watched",
	"hide",
	"block_title",
	"more_like_this",
	"less_like_this",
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

type Section struct {
	SectionID   string `json:"section_id"`
	SectionType string `json:"section_type"`
	Title       string `json:"title"`
	Narration   string `json:"narration"`
	Cards       []Card `json:"cards"`
}

type Card struct {
	UnifiedTitleID   string   `json:"unified_title_id"`
	TitleType        string   `json:"title_type"`
	CanonicalName    string   `json:"canonical_name"`
	PosterURL        string   `json:"poster_url"`
	Year             int      `json:"year"`
	ShortRationale   string   `json:"short_rationale"`
	MatchedSignals   []string `json:"matched_signals"`
	AvailableActions []string `json:"available_actions"`
}

type Preference struct {
	Type            string
	Value           string
	Confidence      float32
	ObservationCount int32
}

type Input struct {
	User          postgres.User
	Preferences   []Preference
	WatchHistory  []postgres.WatchHistory
	Watchlist     []postgres.Watchlist
	Blocked       []postgres.BlockedTitle
	Hidden        []postgres.DiscoverAction
	RecentActions []postgres.DiscoverAction
	LocalTitles   []postgres.UnifiedTitle
}

type TitleProfile struct {
	Title     postgres.UnifiedTitle
	SignalSet map[string]struct{}
}

type CandidateScore struct {
	Title          postgres.UnifiedTitle
	Score          float64
	MatchedSignals []string
	ShortRationale string
	PopularityRank int
	SectionRank    int
}

type rankedSignal struct {
	key    string
	weight float64
}

type UserState struct {
	User          postgres.User
	Preferences   []Preference
	WatchHistory  []postgres.WatchHistory
	Watchlist     []postgres.Watchlist
	Blocked       []postgres.BlockedTitle
	Hidden        []postgres.DiscoverAction
	RecentActions []postgres.DiscoverAction
	LocalTitles   []postgres.UnifiedTitle
	TitleByID     map[uuid.UUID]postgres.UnifiedTitle
	Profiles      map[uuid.UUID]TitleProfile
	ExcludedIDs   map[uuid.UUID]struct{}
	PositivePrefs map[string]float64
	ConsumedPrefs map[string]float64
	MoreLikePrefs map[string]float64
	LessLikePrefs map[string]float64
	Intent        string
}

type SectionWeights struct {
	Name             string
	PreferSignal     float64
	PreferConsumed   float64
	PreferMoreLike   float64
	PenalizeLessLike float64
	IntentWeight     float64
	ExplorePenalty   float64
}

func BuildFeed(input Input) []Section {
	state := BuildState(input)
	return BuildSections(state)
}

func BuildState(input Input) *UserState {
	titleByID := make(map[uuid.UUID]postgres.UnifiedTitle, len(input.LocalTitles))
	for _, title := range input.LocalTitles {
		titleByID[uuidFromPgtype(title.ID)] = title
	}

	for _, entry := range input.WatchHistory {
		ensureTitleLoaded(input, titleByID, entry.UnifiedTitleID)
	}
	for _, entry := range input.Watchlist {
		ensureTitleLoaded(input, titleByID, entry.UnifiedTitleID)
	}
	for _, action := range input.RecentActions {
		ensureTitleLoaded(input, titleByID, action.UnifiedTitleID)
	}

	profiles := make(map[uuid.UUID]TitleProfile, len(titleByID))
	for id, title := range titleByID {
		profiles[id] = TitleProfile{Title: title, SignalSet: MakeTitleSignals(title)}
	}

	state := &UserState{
		User:          input.User,
		Preferences:   input.Preferences,
		WatchHistory:  input.WatchHistory,
		Watchlist:     input.Watchlist,
		Blocked:       input.Blocked,
		Hidden:        input.Hidden,
		RecentActions: input.RecentActions,
		TitleByID:     titleByID,
		Profiles:      profiles,
		ExcludedIDs:   make(map[uuid.UUID]struct{}),
		Intent:        string(onboarding.ContentIntentMixed),
	}
	state.LocalTitles = make([]postgres.UnifiedTitle, 0, len(profiles))
	for _, profile := range profiles {
		state.LocalTitles = append(state.LocalTitles, profile.Title)
	}
	sort.Slice(state.LocalTitles, func(i, j int) bool {
		if state.LocalTitles[i].CreatedAt.Time.Equal(state.LocalTitles[j].CreatedAt.Time) {
			return state.LocalTitles[i].CanonicalName < state.LocalTitles[j].CanonicalName
		}
		return state.LocalTitles[i].CreatedAt.Time.After(state.LocalTitles[j].CreatedAt.Time)
	})

	if input.User.ContentIntent.Valid && input.User.ContentIntent.String != "" {
		state.Intent = input.User.ContentIntent.String
	}
	buildExcludedSet(state)
	state.PositivePrefs = BuildPreferenceWeights(input.Preferences)
	state.ConsumedPrefs = BuildConsumedWeights(state)
	state.MoreLikePrefs, state.LessLikePrefs = BuildActionAffinityWeights(state)
	return state
}

func BuildSections(state *UserState) []Section {
	popularPool := RankPopularNow(state)
	used := make(map[uuid.UUID]struct{}, sectionCount*cardsPerRail)
	sections := make([]Section, 0, sectionCount)

	sections = append(sections, BuildSection("picked-for-you", "picked_for_you", "Picked for you", popularPool, used, RankPickedForYou(state)))
	sections = append(sections, BuildSection("based-on-your-taste", "based_on_your_taste", "Based on your taste", popularPool, used, RankBasedOnTaste(state)))
	sections = append(sections, BuildSection("outside-your-usual", "outside_your_usual", "Try something a bit outside your usual", popularPool, used, RankOutsideYourUsual(state)))
	return sections
}

func BuildPreferenceWeights(preferences []Preference) map[string]float64 {
	weights := map[string]float64{}
	for _, pref := range preferences {
		key := SignalKey(pref.Type, pref.Value)
		weights[key] += preferenceSignalWeight*float64(pref.Confidence) + float64(pref.ObservationCount)*0.25
	}
	return weights
}

func BuildConsumedWeights(state *UserState) map[string]float64 {
	weights := map[string]float64{}
	for _, item := range state.WatchHistory {
		profile, ok := state.Profiles[uuidFromPgtype(item.UnifiedTitleID)]
		if !ok {
			continue
		}
		for signal := range profile.SignalSet {
			weights[signal] += consumedSignalWeight
		}
	}
	for _, item := range state.Watchlist {
		profile, ok := state.Profiles[uuidFromPgtype(item.UnifiedTitleID)]
		if !ok {
			continue
		}
		for signal := range profile.SignalSet {
			weights[signal] += consumedSignalWeight / 2
		}
	}
	return weights
}

func BuildActionAffinityWeights(state *UserState) (map[string]float64, map[string]float64) {
	more := map[string]float64{}
	less := map[string]float64{}
	for index, action := range state.RecentActions {
		profile, ok := state.Profiles[uuidFromPgtype(action.UnifiedTitleID)]
		if !ok {
			continue
		}
		weight := float64(recentActionLimit-index) / float64(recentActionLimit)
		target := more
		scale := recentBoostWeight
		switch action.ActionType {
		case "more_like_this":
		case "less_like_this":
			target = less
			scale = recentPenaltyWeight
		default:
			continue
		}
		for signal := range profile.SignalSet {
			target[signal] += scale * weight
		}
	}
	return more, less
}

func RankPickedForYou(state *UserState) []CandidateScore {
	return RankCandidates(state, SectionWeights{
		Name:             "picked_for_you",
		PreferSignal:     1.25,
		PreferConsumed:   0.8,
		PreferMoreLike:   1.1,
		PenalizeLessLike: 1.2,
		IntentWeight:     1.0,
		ExplorePenalty:   0,
	})
}

func RankBasedOnTaste(state *UserState) []CandidateScore {
	return RankCandidates(state, SectionWeights{
		Name:             "based_on_your_taste",
		PreferSignal:     1.05,
		PreferConsumed:   1.2,
		PreferMoreLike:   0.9,
		PenalizeLessLike: 1.25,
		IntentWeight:     0.8,
		ExplorePenalty:   0.25,
	})
}

func RankOutsideYourUsual(state *UserState) []CandidateScore {
	return RankCandidates(state, SectionWeights{
		Name:             "outside_your_usual",
		PreferSignal:     0.65,
		PreferConsumed:   0.45,
		PreferMoreLike:   0.25,
		PenalizeLessLike: 1.1,
		IntentWeight:     0.6,
		ExplorePenalty:   -0.9,
	})
}

func RankPopularNow(state *UserState) []CandidateScore {
	ranked := make([]CandidateScore, 0, len(state.LocalTitles))
	for idx, title := range state.LocalTitles {
		id := uuidFromPgtype(title.ID)
		if !isAllowedForFeed(state, id) {
			continue
		}
		matchedSignals := TopSignalLabels(state.Profiles[id].SignalSet, nil, 2)
		ranked = append(ranked, CandidateScore{
			Title:          title,
			Score:          float64(len(state.LocalTitles)-idx) + float64(LocalPopularityScore(title))*popularityTieBreak,
			MatchedSignals: matchedSignals,
			ShortRationale: BuildPopularRationale(title, matchedSignals),
			PopularityRank: idx,
		})
	}
	return ranked
}

func RankCandidates(state *UserState, weights SectionWeights) []CandidateScore {
	ranked := make([]CandidateScore, 0, len(state.LocalTitles))
	for idx, title := range state.LocalTitles {
		id := uuidFromPgtype(title.ID)
		if !isAllowedForFeed(state, id) {
			continue
		}
		profile := state.Profiles[id]
		matched, signalScore, consumedScore, moreScore, lessScore := ScoreSignals(profile.SignalSet, state)
		if len(matched) == 0 && weights.Name != "outside_your_usual" {
			continue
		}
		score := signalScore*weights.PreferSignal + consumedScore*weights.PreferConsumed + moreScore*weights.PreferMoreLike - lessScore*weights.PenalizeLessLike
		score += TitleIntentBoost(title, state.Intent) * weights.IntentWeight
		score -= float64(len(matched)) * weights.ExplorePenalty
		score += float64(LocalPopularityScore(title)) * popularityTieBreak
		if weights.Name == "outside_your_usual" {
			if len(matched) == 0 {
				score -= 6
			}
			if len(matched) >= 4 {
				score -= 8
			}
		}
		ranked = append(ranked, CandidateScore{
			Title:          title,
			Score:          score,
			MatchedSignals: matched,
			ShortRationale: BuildCardRationale(title, matched),
			PopularityRank: idx,
		})
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].Score == ranked[j].Score {
			return CompareTitles(ranked[i].Title, ranked[j].Title)
		}
		return ranked[i].Score > ranked[j].Score
	})
	for i := range ranked {
		ranked[i].SectionRank = i
	}
	return ranked
}

func ScoreSignals(signalSet map[string]struct{}, state *UserState) ([]string, float64, float64, float64, float64) {
	matched := make([]rankedSignal, 0, len(signalSet))
	var signalScore float64
	var consumedScore float64
	var moreScore float64
	var lessScore float64
	for signal := range signalSet {
		base := state.PositivePrefs[signal]
		consumed := state.ConsumedPrefs[signal]
		more := state.MoreLikePrefs[signal]
		less := state.LessLikePrefs[signal]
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
		labels = append(labels, DisplaySignal(item.key))
	}
	return labels, signalScore, consumedScore, moreScore, lessScore
}

func isAllowedForFeed(state *UserState, id uuid.UUID) bool {
	if _, excluded := state.ExcludedIDs[id]; excluded {
		return false
	}
	title, ok := state.TitleByID[id]
	if !ok {
		return false
	}
	return TitleAllowedForIntent(title.TitleType, state.Intent)
}

func BuildSection(sectionID, desiredType, title string, popularPool []CandidateScore, used map[uuid.UUID]struct{}, ranked []CandidateScore) Section {
	tentativeUsed := make(map[uuid.UUID]struct{}, len(used)+cardsPerRail)
	for id := range used {
		tentativeUsed[id] = struct{}{}
	}
	selected := PickCards(ranked, tentativeUsed, cardsPerRail)
	sectionType := desiredType
	sectionTitle := title
	if len(selected) < minimumCardsForPersonalized {
		selected = PickCards(popularPool, used, cardsPerRail)
		sectionType = "popular_now"
		sectionTitle = "Popular now"
	} else {
		for _, item := range selected {
			used[uuidFromPgtype(item.Title.ID)] = struct{}{}
		}
	}
	return Section{
		SectionID:   sectionID,
		SectionType: sectionType,
		Title:       sectionTitle,
		Narration:   BuildSectionNarration(sectionType, selected),
		Cards:       ToCards(selected),
	}
}

func PickCards(ranked []CandidateScore, used map[uuid.UUID]struct{}, limit int) []CandidateScore {
	selected := make([]CandidateScore, 0, limit)
	for _, item := range ranked {
		id := uuidFromPgtype(item.Title.ID)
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

func ToCards(selected []CandidateScore) []Card {
	cards := make([]Card, 0, len(selected))
	for _, item := range selected {
		year := 0
		if item.Title.Year.Valid {
			year = int(item.Title.Year.Int32)
		}
		posterURL := ""
		if item.Title.PosterUrl.Valid {
			posterURL = item.Title.PosterUrl.String
		}
		cards = append(cards, Card{
			UnifiedTitleID:   uuidFromPgtype(item.Title.ID).String(),
			TitleType:        item.Title.TitleType,
			CanonicalName:    item.Title.CanonicalName,
			PosterURL:        posterURL,
			Year:             year,
			ShortRationale:   item.ShortRationale,
			MatchedSignals:   append([]string(nil), item.MatchedSignals...),
			AvailableActions: append([]string(nil), defaultActions...),
		})
	}
	return cards
}

func BuildSectionNarration(sectionType string, selected []CandidateScore) string {
	signals := CollectTopSectionSignals(selected, 2)
	signalText := JoinNatural(signals)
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

func BuildCardRationale(title postgres.UnifiedTitle, matchedSignals []string) string {
	parts := make([]string, 0, 2)
	if len(matchedSignals) > 0 {
		parts = append(parts, fmt.Sprintf("Matches your %s signals", JoinNatural(matchedSignals[:minInt(2, len(matchedSignals))])))
	}
	if len(title.Genres) > 0 {
		parts = append(parts, fmt.Sprintf("with %s", JoinNatural(NormalizeValues(title.Genres[:minInt(2, len(title.Genres))]))))
	} else if len(title.Themes) > 0 {
		parts = append(parts, fmt.Sprintf("with %s themes", JoinNatural(NormalizeValues(title.Themes[:minInt(2, len(title.Themes))]))))
	}
	if len(parts) == 0 {
		return fmt.Sprintf("A deterministic local pick from Milo's %s catalog.", ReadableTitleType(title.TitleType))
	}
	return strings.TrimSuffix(strings.Join(parts, " "), ".") + "."
}

func BuildPopularRationale(title postgres.UnifiedTitle, matchedSignals []string) string {
	if len(matchedSignals) > 0 {
		return fmt.Sprintf("Popular in Milo's local %s pool, with nearby signals like %s.", ReadableTitleType(title.TitleType), JoinNatural(matchedSignals))
	}
	return fmt.Sprintf("Popular in Milo's local %s pool and kept as a deterministic fallback.", ReadableTitleType(title.TitleType))
}

func CollectTopSectionSignals(selected []CandidateScore, limit int) []string {
	counts := map[string]int{}
	for _, item := range selected {
		for _, signal := range item.MatchedSignals {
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

func TopSignalLabels(signalSet map[string]struct{}, weights map[string]float64, limit int) []string {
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
		labels = append(labels, DisplaySignal(item.key))
	}
	return labels
}

func MakeTitleSignals(title postgres.UnifiedTitle) map[string]struct{} {
	signals := map[string]struct{}{
		SignalKey("title_type", title.TitleType): {},
	}
	for _, genre := range title.Genres {
		signals[SignalKey("genre", genre)] = struct{}{}
	}
	for _, theme := range title.Themes {
		signals[SignalKey("theme", theme)] = struct{}{}
	}
	return signals
}

func SignalKey(kind, value string) string {
	return strings.ToLower(strings.TrimSpace(kind)) + ":" + strings.ToLower(strings.TrimSpace(value))
}

func DisplaySignal(signal string) string {
	parts := strings.SplitN(signal, ":", 2)
	if len(parts) != 2 {
		return signal
	}
	value := strings.ReplaceAll(parts[1], "_", " ")
	value = strings.ReplaceAll(value, "-", " ")
	value = strings.TrimSpace(value)
	return value
}

func JoinNatural(items []string) string {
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

func NormalizeValues(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		out = append(out, DisplaySignal("v:"+value))
	}
	return out
}

func ReadableTitleType(titleType string) string {
	switch titleType {
	case "anime":
		return "anime"
	case "series":
		return "series"
	default:
		return "movie"
	}
}

func CompareTitles(left, right postgres.UnifiedTitle) bool {
	if left.CreatedAt.Time.Equal(right.CreatedAt.Time) {
		if left.CanonicalName == right.CanonicalName {
			return uuidFromPgtype(left.ID).String() < uuidFromPgtype(right.ID).String()
		}
		return left.CanonicalName < right.CanonicalName
	}
	return left.CreatedAt.Time.After(right.CreatedAt.Time)
}

func LocalPopularityScore(title postgres.UnifiedTitle) int64 {
	return title.CreatedAt.Time.Unix()
}

func TitleAllowedForIntent(titleType, intent string) bool {
	switch intent {
	case string(onboarding.ContentIntentAnimeOnly):
		return titleType == "anime"
	case string(onboarding.ContentIntentWesternOnly):
		return titleType == "movie" || titleType == "series"
	default:
		return titleType == "anime" || titleType == "movie" || titleType == "series"
	}
}

func TitleIntentBoost(title postgres.UnifiedTitle, intent string) float64 {
	if !TitleAllowedForIntent(title.TitleType, intent) {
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

func ensureTitleLoaded(input Input, titleByID map[uuid.UUID]postgres.UnifiedTitle, id pgtype.UUID) {
	titleID := uuidFromPgtype(id)
	if titleID == uuid.Nil {
		return
	}
	if _, ok := titleByID[titleID]; ok {
		return
	}
	for _, title := range input.LocalTitles {
		if uuidFromPgtype(title.ID) == titleID {
			titleByID[titleID] = title
			return
		}
	}
}

func buildExcludedSet(state *UserState) {
	for _, item := range state.Blocked {
		state.ExcludedIDs[uuidFromPgtype(item.UnifiedTitleID)] = struct{}{}
	}
	for _, item := range state.Hidden {
		state.ExcludedIDs[uuidFromPgtype(item.UnifiedTitleID)] = struct{}{}
	}
	for _, item := range state.WatchHistory {
		state.ExcludedIDs[uuidFromPgtype(item.UnifiedTitleID)] = struct{}{}
	}
	for _, item := range state.Watchlist {
		state.ExcludedIDs[uuidFromPgtype(item.UnifiedTitleID)] = struct{}{}
	}
}

func uuidFromPgtype(id pgtype.UUID) uuid.UUID {
	return uuid.UUID(id.Bytes)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
