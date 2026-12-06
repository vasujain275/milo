package auth

import (
	"sort"
	"strconv"
	"strings"
	"time"
)

const tonightAIOptionLimit = 5

type tonightAIInput struct {
	Request          tonightRequest
	Discovery        discoveryResponse
	Library          []libraryItem
	LibraryUpdatedAt *time.Time
	LibraryStale     bool
	Taste            []tasteSignal
	Feedback         []directFeedbackSignal
	Refinement       *tonightRefinementSource
	RefinementKind   string
	RefinementTarget *discoveryItem
}

type tonightAIOption struct {
	Item   tonightItem
	Source string
	Facts  []tonightAIFact
}

type tonightAIFact struct {
	Kind   string
	Value  string
	Reason string
}

func buildTonightAIShortlist(input tonightAIInput) (tonightResponse, []tonightAIOption) {
	request := input.Request
	together := request.Constraints.Together != nil && *request.Constraints.Together
	taste := allowedTonightAITaste(request, input.LibraryStale, together, input.Taste)
	feedback := input.Feedback
	if together || !request.UseTasteProfile {
		feedback = nil
	}

	// rankTonightRefined is the source of truth for Discovery eligibility and
	// Tonight's existing no-fit semantics. The merged pass below uses the same
	// shared ranker after adding eligible watchlist candidates.
	discoveryResponse, discoveryRanked := rankTonightRefined(
		input.Discovery, input.Library, input.LibraryUpdatedAt, input.LibraryStale,
		request, taste, input.Refinement, input.RefinementKind, input.RefinementTarget, feedback,
	)
	candidates := make([]discoveryItem, 0, len(discoveryRanked)+len(input.Library))
	sources := make(map[string]string, cap(candidates))
	facts := make(map[string]verifiedCandidateFacts, cap(candidates))
	for _, candidate := range discoveryRanked {
		candidateFacts := discoveryFacts([]discoveryItem{candidate.Item})[candidate.Item.Type+":"+candidate.Item.ID]
		if !tonightAIHardConstraints(candidate.Item, candidateFacts, request) || !tonightAIRefinementAllows(candidate.Item, candidateFacts, input) {
			continue
		}
		key := candidate.Item.Type + ":" + candidate.Item.ID
		candidates = append(candidates, candidate.Item)
		sources[key] = "discovery"
		facts[key] = candidateFacts
	}
	if request.UseLibraryEvidence && !input.LibraryStale && !together {
		allowedTypes := make(map[string]struct{}, len(request.MediaTypes))
		for _, mediaType := range request.MediaTypes {
			allowedTypes[mediaType] = struct{}{}
		}
		for _, item := range input.Library {
			if item.Status != "plantowatch" || !validTonightLibraryCandidate(item) {
				continue
			}
			if len(allowedTypes) > 0 {
				if _, ok := allowedTypes[item.Type]; !ok {
					continue
				}
			}
			key := item.Type + ":" + item.ID
			if _, exists := sources[key]; exists {
				continue
			}
			if input.Refinement != nil && key == input.Refinement.MediaType+":"+strconv.FormatInt(input.Refinement.ItemID, 10) {
				continue
			}
			candidate := discoveryItem{ID: item.ID, Type: item.Type, Title: item.Title, Poster: item.Poster}
			candidateFacts := verifiedCandidateFacts{}
			if !tonightAIRefinementAllows(candidate, candidateFacts, input) {
				continue
			}
			if !tonightAIHardConstraints(candidate, candidateFacts, request) {
				continue
			}
			candidates = append(candidates, candidate)
			sources[key] = "watchlist"
			facts[key] = candidateFacts
		}
	}

	// Sorting input before the stable shared ranker makes ties deterministic
	// regardless of SQL row or provider feed order.
	sort.SliceStable(candidates, func(i, j int) bool {
		left := candidates[i].Type + ":" + candidates[i].ID
		right := candidates[j].Type + ":" + candidates[j].ID
		return left < right
	})
	_, counts := recommendationLibrarySignals(input.Library)
	if together || !request.UseLibraryEvidence {
		counts = map[string]int{"movie": 0, "show": 0, "anime": 0}
	}
	var tasteFacts []tonightAIFact
	if !together {
		tasteFacts = tonightAITasteFacts(taste)
	}
	ranked := rankCandidates(rankingRequest{
		Candidates: candidates, TypeCounts: counts, Facts: facts, Taste: taste, Feedback: feedback,
	})
	options := tonightAIOptions(ranked, sources, facts, tasteFacts)
	if len(options) > tonightAIOptionLimit {
		options = balanceTonightAISources(options, tonightAIOptionLimit)
	}

	response := discoveryResponse
	response.Items = []tonightItem{}
	response.TasteProfileUsed = len(tasteFacts) > 0
	response.Status = "ready"
	response.NoFitAxes = []string{}
	if len(options) == 0 {
		response.Status = "no_fit"
		response.NoFitAxes = tonightAINoFitAxes(input, len(discoveryRanked))
	}
	return response, options
}

func allowedTonightAITaste(request tonightRequest, libraryStale, together bool, taste []tasteSignal) []tasteSignal {
	if together {
		return nil
	}
	allowed := make([]tasteSignal, 0, min(4, len(taste)))
	for _, signal := range taste {
		if signal.Source == "simkl_rating" {
			if !request.UseLibraryEvidence || libraryStale {
				continue
			}
		} else if !request.UseTasteProfile {
			continue
		}
		if signal.Kind != "genre" || canonicalGenre(signal.Value) == "" || (signal.Polarity != "like" && signal.Polarity != "avoid") {
			continue
		}
		allowed = append(allowed, signal)
		if len(allowed) == 4 {
			break
		}
	}
	return allowed
}

func tonightAITasteFacts(taste []tasteSignal) []tonightAIFact {
	facts := make([]tonightAIFact, 0, min(4, len(taste)))
	seen := make(map[string]struct{})
	for _, signal := range taste {
		value := canonicalGenre(signal.Value)
		if value == "" {
			continue
		}
		key := signal.Polarity + ":" + value
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		reason := "Matches a saved genre preference."
		if signal.Source == "simkl_rating" {
			reason = "Matches a pattern in your linked ratings."
		}
		facts = append(facts, tonightAIFact{Kind: "genre_" + signal.Polarity, Value: value, Reason: reason})
		if len(facts) == 4 {
			break
		}
	}
	return facts
}

func validTonightLibraryCandidate(item libraryItem) bool {
	if item.Status != "plantowatch" || strings.TrimSpace(item.Title) == "" ||
		(item.Type != "movie" && item.Type != "show" && item.Type != "anime") {
		return false
	}
	id, err := strconv.ParseInt(item.ID, 10, 64)
	return err == nil && id > 0 && strconv.FormatInt(id, 10) == item.ID
}

func tonightAIHardConstraints(item discoveryItem, facts verifiedCandidateFacts, request tonightRequest) bool {
	if request.Constraints.AvailableMinutes != nil &&
		(facts.RuntimeMinutes == nil || *facts.RuntimeMinutes > *request.Constraints.AvailableMinutes) {
		return false
	}
	if request.Constraints.EpisodeCount != nil || len(request.Constraints.ContentLimits) > 0 {
		return false
	}
	if request.Constraints.GroupPrompt != nil && !tonightHasCanonicalGenre(item.genres, canonicalGenre(*request.Constraints.GroupPrompt)) {
		return false
	}
	return true
}

func tonightAIRefinementAllows(item discoveryItem, facts verifiedCandidateFacts, input tonightAIInput) bool {
	switch input.RefinementKind {
	case "":
		return true
	case "less_scary":
		return facts.Genres != nil && !hasCanonicalGenre(facts.Genres, "Horror")
	case "shorter":
		target := input.RefinementTarget
		return item.Type == "movie" && facts.RuntimeMinutes != nil && target != nil && target.runtimeMinutes != nil && *facts.RuntimeMinutes < *target.runtimeMinutes
	case "more_like_this":
		return input.RefinementTarget != nil && input.RefinementTarget.genres != nil && len(sharedTonightGenres(item.genres, *input.RefinementTarget.genres)) > 0
	default:
		return false
	}
}

func tonightAIOptions(ranked []rankedCandidate, sources map[string]string, facts map[string]verifiedCandidateFacts, taste []tonightAIFact) []tonightAIOption {
	options := make([]tonightAIOption, 0, len(ranked))
	for _, candidate := range ranked {
		key := candidate.Item.Type + ":" + candidate.Item.ID
		candidateFacts := facts[key]
		option := tonightAIOption{Source: sources[key]}
		if option.Source == "" {
			continue
		}
		reason := candidate.Reason
		if reason == "" {
			reason = "Fits the verified viewing options for tonight."
		}
		option.Item = tonightItem{
			ID: candidate.Item.ID, Type: candidate.Item.Type, Title: candidate.Item.Title,
			Year: candidate.Item.Year, Poster: candidate.Item.Poster, URL: candidate.Item.URL,
			Reason: reason, ReasonKey: candidate.ReasonKey, ConstraintMatch: map[string]string{},
		}
		if option.Source == "watchlist" {
			option.Facts = append(option.Facts, tonightAIFact{
				Kind: "watchlist_status", Value: "plantowatch", Reason: "This title is saved on your watchlist.",
			})
		}
		for _, genre := range candidateFacts.Genres {
			value := canonicalGenre(genre)
			if value != "" {
				option.Facts = append(option.Facts, tonightAIFact{Kind: "genre", Value: value, Reason: "Verified catalog genre."})
			}
			if len(option.Facts) == 4 {
				break
			}
		}
		if candidateFacts.RuntimeMinutes != nil && len(option.Facts) < 4 {
			option.Facts = append(option.Facts, tonightAIFact{Kind: "runtime_minutes", Value: strconv.Itoa(*candidateFacts.RuntimeMinutes), Reason: "Verified runtime."})
		}
		if candidateFacts.ReleaseYear != nil && len(option.Facts) < 4 {
			option.Facts = append(option.Facts, tonightAIFact{Kind: "release_year", Value: strconv.Itoa(*candidateFacts.ReleaseYear), Reason: "Verified release year."})
		}
		for _, preference := range taste {
			if len(option.Facts) == 4 {
				break
			}
			if preference.Kind == "genre_like" && hasCanonicalGenre(candidateFacts.Genres, preference.Value) {
				option.Facts = append(option.Facts, preference)
			}
		}
		options = append(options, option)
	}
	return options
}

func balanceTonightAISources(options []tonightAIOption, limit int) []tonightAIOption {
	if limit <= 0 || len(options) <= limit {
		return options
	}
	selected := append([]tonightAIOption(nil), options[:limit]...)
	hasSource := func(source string) bool {
		for _, option := range selected {
			if option.Source == source {
				return true
			}
		}
		return false
	}
	for _, source := range []string{"watchlist", "discovery"} {
		if hasSource(source) {
			continue
		}
		for _, candidate := range options[limit:] {
			if candidate.Source == source {
				selected[limit-1] = candidate
				break
			}
		}
	}
	return selected
}

func tonightAINoFitAxes(input tonightAIInput, discoveryEligible int) []string {
	if input.Request.Constraints.AvailableMinutes != nil {
		return []string{"available_minutes"}
	}
	if input.Request.Constraints.EpisodeCount != nil {
		return []string{"episode_count"}
	}
	if len(input.Request.Constraints.ContentLimits) > 0 {
		return []string{"content_limits"}
	}
	if input.Request.Constraints.GroupPrompt != nil {
		return []string{"group_genre"}
	}
	if discoveryEligible == 0 && input.LibraryStale {
		return []string{"library_stale"}
	}
	return []string{"candidate_pool"}
}

func hasCanonicalGenre(genres []string, want string) bool {
	for _, genre := range genres {
		if canonicalGenre(genre) == want {
			return true
		}
	}
	return false
}
