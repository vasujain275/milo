package auth

import (
	"math"
	"sort"
	"strconv"
	"strings"
)

// Ranking weights are deliberately small and bounded: account-level type
// counts contribute at most 0.25, taste at most 0.60, and feedback 0.12.
const (
	maxLibraryScore  = 0.25
	maxTasteScore    = 0.60
	maxTasteWeight   = 1.0
	maxFeedbackScore = 0.12
)

// rankingRequest keeps durable account taste separate from per-request
// constraints. Constraints and verified facts are transient inputs only.
type rankingRequest struct {
	Candidates  []discoveryItem
	Excluded    map[string]struct{}
	TypeCounts  map[string]int
	Constraints rankingConstraints
	Facts       map[string]verifiedCandidateFacts
	Taste       []tasteSignal
	Feedback    []directFeedbackSignal
}

type rankingConstraints struct {
	MediaType     string
	MaxRuntime    *int
	RequiredGenre string
	ReleaseFrom   *int
	ReleaseTo     *int
}

// Facts are populated only from a source that verifies the named value. A nil
// field means unknown and cannot satisfy a corresponding hard constraint.
type verifiedCandidateFacts struct {
	RuntimeMinutes *int
	Genres         []string
	ReleaseYear    *int
}

type tasteSignal struct {
	Kind       string
	Value      string
	Weight     float64
	Scope      string
	Polarity   string
	Hard       bool
	Source     string
	EvidenceID string
}

type rankingEvidence struct {
	Kind  string
	Value int
	ID    string
}

type rankedCandidate struct {
	Item      discoveryItem
	Score     float64
	Evidence  []rankingEvidence
	Reason    string
	ReasonKey string
}

func rankCandidates(req rankingRequest) []rankedCandidate {
	feedbackExcluded := make(map[string]struct{})
	for _, signal := range req.Feedback {
		if signal.Action == "not_for_me" {
			feedbackExcluded[signal.MediaType+":"+strconv.FormatInt(signal.ItemID, 10)] = struct{}{}
		}
	}
	if len(feedbackExcluded) > 0 {
		excluded := make(map[string]struct{}, len(req.Excluded)+len(feedbackExcluded))
		for key := range req.Excluded {
			excluded[key] = struct{}{}
		}
		for key := range feedbackExcluded {
			excluded[key] = struct{}{}
		}
		req.Excluded = excluded
	}
	counts := req.TypeCounts
	coldStart := counts["movie"]+counts["show"]+counts["anime"] == 0
	candidates := req.Candidates
	if coldStart {
		candidates = roundRobinCandidates(candidates, req.Excluded)
	}
	feedbackGenres, feedbackTitles := lovedFeedbackGenres(req.Facts, req.Feedback)
	unique := make([]rankedCandidate, 0, len(candidates))
	seen := make(map[string]struct{}, len(req.Candidates))
	for _, item := range candidates {
		key := item.Type + ":" + item.ID
		if _, excluded := req.Excluded[key]; excluded {
			continue
		}
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}
		if req.Constraints.MediaType != "" && item.Type != req.Constraints.MediaType {
			continue
		}
		facts := req.Facts[key]
		if !satisfiesHardConstraints(facts, req.Constraints) {
			continue
		}
		if hasHardTasteAvoid(facts, item.Type, req.Taste) {
			continue
		}
		count := counts[item.Type]
		candidate := rankedCandidate{Item: item, Score: libraryTypeScore(count)}
		if count > 0 {
			candidate.Evidence = []rankingEvidence{{Kind: "library_type_count", Value: count}}
		}
		tasteScore, tasteEvidence, reasonKey := tasteMatchScore(facts, item.Type, req.Taste)
		candidate.Score += tasteScore
		feedbackMatch := !hasExplicitGenreTaste(facts, item.Type, req.Taste) && feedbackSupportsCandidate(key, facts, feedbackGenres, feedbackTitles)
		if feedbackMatch {
			candidate.Score += maxFeedbackScore
			reasonKey = "recommendation.feedback.loved_related"
		}
		candidate.Score = math.Max(-maxTasteScore*0.5, math.Min(1, candidate.Score))
		candidate.Evidence = append(candidate.Evidence, tasteEvidence...)
		candidate.ReasonKey = reasonKey
		if reasonKey != "" {
			if reasonKey == "recommendation.feedback.loved_related" {
				candidate.Reason = "Related to a title you marked as loved."
			} else {
				candidate.Reason = tasteReason(reasonKey)
			}
		}
		for _, evidence := range candidate.Evidence {
			switch evidence.Kind {
			case "genre_preference_match":
				candidate.Reason = "Matches a genre preference you supplied."
			case "library_type_count":
				if candidate.Reason == "" {
					candidate.Reason = recommendationReason(item.Type, evidence.Value)
				}
			}
		}
		unique = append(unique, candidate)
	}
	if !coldStart || len(req.Taste) != 0 || len(req.Feedback) != 0 {
		sort.SliceStable(unique, func(i, j int) bool { return unique[i].Score > unique[j].Score })
	}
	return unique
}

func hasExplicitGenreTaste(facts verifiedCandidateFacts, mediaType string, signals []tasteSignal) bool {
	for _, signal := range matchingTasteSignals(facts, mediaType, signals) {
		if signal.Source == "user_explicit" || signal.Source == "user_correction" {
			return true
		}
	}
	return false
}

func lovedFeedbackGenres(facts map[string]verifiedCandidateFacts, feedback []directFeedbackSignal) (map[string]struct{}, map[string]struct{}) {
	genres := make(map[string]struct{})
	titles := make(map[string]struct{})
	for _, signal := range feedback {
		if signal.Action != "loved" {
			continue
		}
		seedKey := signal.MediaType + ":" + strconv.FormatInt(signal.ItemID, 10)
		seedFacts, ok := facts[seedKey]
		if !ok || len(seedFacts.Genres) == 0 {
			continue
		}
		titles[seedKey] = struct{}{}
		for _, seedGenre := range seedFacts.Genres {
			if genre := canonicalGenre(seedGenre); genre != "" {
				genres[genre] = struct{}{}
			}
		}
	}
	return genres, titles
}

func feedbackSupportsCandidate(candidateKey string, candidateFacts verifiedCandidateFacts, genres, titles map[string]struct{}) bool {
	if _, seed := titles[candidateKey]; seed {
		return false
	}
	for _, candidateGenre := range candidateFacts.Genres {
		if genre := canonicalGenre(candidateGenre); genre != "" {
			if _, matched := genres[genre]; matched {
				return true
			}
		}
	}
	return false
}

func tasteReason(reasonKey string) string {
	switch reasonKey {
	case "taste.preference.avoid":
		return "Reflects a saved preference to avoid this genre."
	case "taste.preference.simkl_rating":
		return "Reflects a pattern in your linked ratings."
	default:
		return "Reflects a saved genre preference."
	}
}

func libraryTypeScore(count int) float64 {
	if count <= 0 {
		return 0
	}
	return maxLibraryScore * float64(min(count, 10)) / 10
}

func tasteMatchScore(facts verifiedCandidateFacts, mediaType string, signals []tasteSignal) (float64, []rankingEvidence, string) {
	matched := matchingTasteSignals(facts, mediaType, signals)
	keys := make([]string, 0, len(matched))
	for key := range matched {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	likes, avoids := 0.0, 0.0
	evidence := make([]rankingEvidence, 0, len(keys))
	reasonKey := ""
	legacyEvidence := false
	for _, key := range keys {
		signal := matched[key]
		weight := boundedTasteWeight(signal.Weight)
		if weight == 0 || hardTasteAvoid(signal) {
			continue
		}
		if signal.Polarity == "avoid" {
			avoids += weight
		} else {
			likes += weight
		}
		if signal.Source == "" && signal.Polarity != "avoid" {
			legacyEvidence = true
			continue
		}
		value := 1
		if signal.Polarity == "avoid" {
			value = -1
		}
		evidence = append(evidence, rankingEvidence{Kind: "taste_preference", Value: value, ID: signal.EvidenceID})
		if reasonKey == "" {
			switch {
			case signal.Source == "simkl_rating":
				reasonKey = "taste.preference.simkl_rating"
			case signal.Polarity == "avoid":
				reasonKey = "taste.preference.avoid"
			default:
				reasonKey = "taste.preference.like"
			}
		}
	}
	if legacyEvidence {
		evidence = append(evidence, rankingEvidence{Kind: "genre_preference_match", Value: 1})
	}
	likes = math.Min(likes, 1) * maxTasteScore
	avoids = math.Min(avoids, 1) * maxTasteScore * 0.5
	return likes - avoids, evidence, reasonKey
}

func applicableTasteSignals(mediaType string, signals []tasteSignal) []tasteSignal {
	applicable := make([]tasteSignal, 0, len(signals))
	for _, signal := range signals {
		if signal.Kind != "genre" || !validTastePolarity(signal.Polarity) || !validTasteSource(signal.Source) {
			continue
		}
		if signal.Scope != "" && signal.Scope != "all" && signal.Scope != mediaType {
			continue
		}
		if !validTasteScope(signal.Scope) || canonicalGenre(signal.Value) == "" {
			continue
		}
		applicable = append(applicable, signal)
	}
	return applicable
}

func hasHardTasteAvoid(facts verifiedCandidateFacts, mediaType string, signals []tasteSignal) bool {
	for _, signal := range matchingTasteSignals(facts, mediaType, signals) {
		if hardTasteAvoid(signal) {
			return true
		}
	}
	return false
}

func matchingTasteSignals(facts verifiedCandidateFacts, mediaType string, signals []tasteSignal) map[string]tasteSignal {
	matched := make(map[string]tasteSignal)
	for _, signal := range applicableTasteSignals(mediaType, signals) {
		if !candidateHasGenre(facts.Genres, signal.Value) {
			continue
		}
		key := canonicalGenre(signal.Value)
		if current, ok := matched[key]; !ok || tasteSignalWins(signal, current) {
			matched[key] = signal
		}
	}
	return matched
}

func hardTasteAvoid(signal tasteSignal) bool {
	return signal.Polarity == "avoid" && signal.Hard && (signal.Source == "user_explicit" || signal.Source == "user_correction")
}

func tasteSignalWins(candidate, current tasteSignal) bool {
	if tasteSourcePriority(candidate.Source) != tasteSourcePriority(current.Source) {
		return tasteSourcePriority(candidate.Source) > tasteSourcePriority(current.Source)
	}
	if candidate.Polarity != current.Polarity {
		if scopeIsTyped(candidate.Scope) != scopeIsTyped(current.Scope) {
			return scopeIsTyped(candidate.Scope)
		}
		if candidate.Hard != current.Hard {
			return candidate.Hard
		}
		return candidate.Polarity == "avoid"
	}
	if scopeIsTyped(candidate.Scope) != scopeIsTyped(current.Scope) {
		return scopeIsTyped(candidate.Scope)
	}
	if candidate.Hard != current.Hard {
		return candidate.Hard
	}
	if boundedTasteWeight(candidate.Weight) != boundedTasteWeight(current.Weight) {
		return boundedTasteWeight(candidate.Weight) > boundedTasteWeight(current.Weight)
	}
	return candidate.EvidenceID < current.EvidenceID
}

func tasteSourcePriority(source string) int {
	switch source {
	case "user_correction":
		return 4
	case "user_explicit":
		return 3
	case "confirmed_inference":
		return 2
	case "simkl_rating":
		return 1
	default:
		return 0
	}
}

func boundedTasteWeight(weight float64) float64 {
	if math.IsNaN(weight) || math.IsInf(weight, 0) || weight <= 0 {
		return 0
	}
	return min(weight, maxTasteWeight)
}

func validTasteScope(scope string) bool {
	return scope == "" || scope == "all" || scope == "movie" || scope == "show" || scope == "anime"
}

func scopeIsTyped(scope string) bool { return scope != "" && scope != "all" }

func validTastePolarity(polarity string) bool {
	return polarity == "" || polarity == "like" || polarity == "avoid"
}

func validTasteSource(source string) bool {
	return source == "" || source == "user_explicit" || source == "user_correction" || source == "confirmed_inference" || source == "simkl_rating"
}

func candidateHasGenre(genres []string, value string) bool {
	want := canonicalGenre(value)
	for _, genre := range genres {
		if want != "" && canonicalGenre(genre) == want {
			return true
		}
	}
	return false
}

func canonicalGenre(value string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(value)) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	switch b.String() {
	case "scifi", "sciencefiction":
		return "sciencefiction"
	case "romcom", "romanticcomedy":
		return "romanticcomedy"
	default:
		return b.String()
	}
}

func satisfiesHardConstraints(facts verifiedCandidateFacts, constraints rankingConstraints) bool {
	if constraints.MaxRuntime != nil && (facts.RuntimeMinutes == nil || *facts.RuntimeMinutes > *constraints.MaxRuntime) {
		return false
	}
	if constraints.RequiredGenre != "" {
		found := false
		for _, genre := range facts.Genres {
			if canonicalGenre(genre) == canonicalGenre(constraints.RequiredGenre) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	if constraints.ReleaseFrom != nil && (facts.ReleaseYear == nil || *facts.ReleaseYear < *constraints.ReleaseFrom) {
		return false
	}
	if constraints.ReleaseTo != nil && (facts.ReleaseYear == nil || *facts.ReleaseYear > *constraints.ReleaseTo) {
		return false
	}
	return true
}

func roundRobinCandidates(candidates []discoveryItem, excluded map[string]struct{}) []discoveryItem {
	byType := make(map[string][]discoveryItem)
	types := make([]string, 0, 3)
	seen := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		key := candidate.Type + ":" + candidate.ID
		if _, skip := excluded[key]; skip {
			continue
		}
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}
		if _, exists := byType[candidate.Type]; !exists {
			types = append(types, candidate.Type)
		}
		byType[candidate.Type] = append(byType[candidate.Type], candidate)
	}

	ordered := make([]discoveryItem, 0, len(seen))
	for offset := 0; len(ordered) < len(seen); offset++ {
		added := false
		for _, mediaType := range types {
			if offset < len(byType[mediaType]) {
				ordered = append(ordered, byType[mediaType][offset])
				added = true
			}
		}
		if !added {
			break
		}
	}
	return ordered
}
