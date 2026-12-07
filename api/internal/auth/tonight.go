package auth

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

const tonightRequestLimit = 8 << 10

type tonightRequest struct {
	RequestID          string             `json:"request_id"`
	Mode               string             `json:"mode,omitempty"`
	MediaTypes         []string           `json:"media_types"`
	Constraints        tonightConstraints `json:"constraints"`
	UseTasteProfile    bool               `json:"use_taste_profile"`
	UseLibraryEvidence bool               `json:"use_library_evidence,omitempty"`
	ClearConstraints   []string           `json:"clear_constraints"`
	RefineFrom         *tonightRefinement `json:"refine_from"`
	RefinementKind     string             `json:"refinement_kind"`
}

type tonightConstraints struct {
	AvailableMinutes *int     `json:"available_minutes"`
	EpisodeCount     *int     `json:"episode_count"`
	Mood             *string  `json:"mood"`
	Together         *bool    `json:"together"`
	ViewerCount      *int     `json:"viewer_count"`
	ContentLimits    []string `json:"content_limits"`
	GroupPrompt      *string  `json:"group_prompt"`
}

type tonightRefinement struct {
	ImpressionID          string `json:"impression_id"`
	CandidateImpressionID string `json:"candidate_impression_id"`
}

var tonightMediaTypes = []string{"movie", "show", "anime"}

var tonightContentLimits = map[string]struct{}{
	"violence": {}, "sexual_content": {}, "nudity": {}, "language": {}, "substance_use": {}, "frightening": {},
}

var tonightGroupGenres = map[string]string{
	"action": "Action", "adventure": "Adventure", "animation": "Animation", "comedy": "Comedy",
	"documentary": "Documentary", "drama": "Drama", "fantasy": "Fantasy", "mystery": "Mystery",
	"romance": "Romance", "science fiction": "Science Fiction", "thriller": "Thriller",
}

var tonightClearable = map[string]struct{}{
	"media_types": {}, "available_minutes": {}, "episode_count": {}, "content_limits": {}, "together": {}, "viewer_count": {},
}

var tonightRefinementKinds = map[string]struct{}{
	"shorter": {}, "less_scary": {}, "more_like_this": {},
}

var errTonightRefinementUnsupported = errors.New("unsupported refinement text")

func decodeTonightRequest(w http.ResponseWriter, r *http.Request) (tonightRequest, error) {
	var req tonightRequest
	r.Body = http.MaxBytesReader(w, r.Body, tonightRequestLimit)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return req, err
	}
	var value any
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return req, err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return req, errors.New("multiple JSON values")
	}
	if containsJSONNull(value) {
		return req, errors.New("null values are not allowed")
	}
	strict := json.NewDecoder(bytes.NewReader(body))
	strict.DisallowUnknownFields()
	if err := strict.Decode(&req); err != nil {
		return req, err
	}
	if _, err := uuid.Parse(req.RequestID); err != nil {
		return req, errors.New("invalid request id")
	}
	if err := validateTonightRequest(req); err != nil {
		return req, err
	}
	if req.Constraints.GroupPrompt != nil {
		genre, _ := tonightGroupGenre(*req.Constraints.GroupPrompt)
		req.Constraints.GroupPrompt = &genre
	}
	return req, nil
}

func containsJSONNull(value any) bool {
	switch value := value.(type) {
	case nil:
		return true
	case []any:
		for _, item := range value {
			if containsJSONNull(item) {
				return true
			}
		}
	case map[string]any:
		for _, item := range value {
			if containsJSONNull(item) {
				return true
			}
		}
	}
	return false
}

func validateTonightRequest(req tonightRequest) error {
	if req.Mode != "" && req.Mode != "ai" {
		return errors.New("unsupported recommendation mode")
	}
	if req.UseLibraryEvidence && req.Mode != "ai" {
		return errors.New("library evidence requires AI mode")
	}
	if req.MediaTypes != nil && len(req.MediaTypes) == 0 {
		return errors.New("media types cannot be empty")
	}
	if len(req.MediaTypes) > 0 {
		if err := validateUniqueAllowed(req.MediaTypes, map[string]struct{}{"movie": {}, "show": {}, "anime": {}}); err != nil {
			return err
		}
	}
	if req.Constraints.AvailableMinutes != nil && (*req.Constraints.AvailableMinutes < 1 || *req.Constraints.AvailableMinutes > 480) {
		return errors.New("invalid available minutes")
	}
	if req.Constraints.EpisodeCount != nil {
		if *req.Constraints.EpisodeCount < 1 || *req.Constraints.EpisodeCount > 3 {
			return errors.New("invalid episode count")
		}
		if len(req.MediaTypes) > 0 && !containsTonightString(req.MediaTypes, "show") && !containsTonightString(req.MediaTypes, "anime") {
			return errors.New("episode count requires an episodic media type")
		}
	}
	if req.Constraints.Mood != nil {
		mood := strings.TrimSpace(*req.Constraints.Mood)
		if utf8.RuneCountInString(mood) < 1 || utf8.RuneCountInString(mood) > 120 {
			return errors.New("invalid mood")
		}
	}
	if req.Constraints.GroupPrompt != nil {
		genre, ok := tonightGroupGenre(*req.Constraints.GroupPrompt)
		if !ok {
			return errors.New("invalid group prompt")
		}
		req.Constraints.GroupPrompt = &genre
	}
	together := req.Constraints.Together != nil && *req.Constraints.Together
	if req.Constraints.GroupPrompt != nil && !together && req.RefineFrom == nil {
		return errors.New("group prompt requires together mode")
	}
	if req.RefineFrom == nil && req.Constraints.ViewerCount != nil && (!together || *req.Constraints.ViewerCount < 2 || *req.Constraints.ViewerCount > 12) {
		return errors.New("invalid viewer count")
	}
	if req.RefineFrom != nil && req.Constraints.ViewerCount != nil && (*req.Constraints.ViewerCount < 2 || *req.Constraints.ViewerCount > 12) {
		return errors.New("invalid viewer count")
	}
	if err := validateUniqueAllowed(req.Constraints.ContentLimits, tonightContentLimits); err != nil {
		return err
	}
	if len(req.ClearConstraints) > 0 {
		if req.RefineFrom == nil {
			return errors.New("clear constraints require refinement")
		}
		if err := validateUniqueAllowed(req.ClearConstraints, tonightClearable); err != nil {
			return err
		}
	}
	for _, field := range req.ClearConstraints {
		if field == "available_minutes" && req.Constraints.AvailableMinutes != nil ||
			field == "episode_count" && req.Constraints.EpisodeCount != nil ||
			field == "together" && req.Constraints.Together != nil ||
			field == "viewer_count" && req.Constraints.ViewerCount != nil ||
			field == "content_limits" && req.Constraints.ContentLimits != nil ||
			field == "media_types" && req.MediaTypes != nil {
			return errors.New("constraint cannot be set and cleared")
		}
	}
	if req.RefineFrom != nil {
		if _, err := uuid.Parse(req.RefineFrom.ImpressionID); err != nil {
			return errors.New("invalid refinement impression id")
		}
		if _, err := uuid.Parse(req.RefineFrom.CandidateImpressionID); err != nil {
			return errors.New("invalid refinement candidate id")
		}
	}
	if req.RefinementKind != "" {
		if _, ok := tonightRefinementKinds[req.RefinementKind]; !ok {
			return errors.New("invalid refinement kind")
		}
		if req.RefineFrom == nil {
			return errors.New("refinement kind requires refinement source")
		}
	}
	return nil
}

func tonightGroupGenre(value string) (string, bool) {
	canonical, ok := tonightGroupGenres[strings.ToLower(strings.Join(strings.Fields(value), " "))]
	return canonical, ok
}

func tonightHasCanonicalGenre(genres *[]string, want string) bool {
	if genres == nil {
		return false
	}
	for _, genre := range *genres {
		if canonicalGenre(genre) == want {
			return true
		}
	}
	return false
}

func validateUniqueAllowed(values []string, allowed map[string]struct{}) error {
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		if _, ok := allowed[value]; !ok {
			return errors.New("unsupported value")
		}
		if _, ok := seen[value]; ok {
			return errors.New("duplicate value")
		}
		seen[value] = struct{}{}
	}
	return nil
}

func containsTonightString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

type tonightResponse struct {
	Status           string        `json:"status"`
	ImpressionID     string        `json:"impression_id"`
	Source           string        `json:"source"`
	UpdatedAt        time.Time     `json:"updated_at"`
	Stale            bool          `json:"stale"`
	LibraryUpdatedAt *time.Time    `json:"library_updated_at"`
	LibraryStale     bool          `json:"library_stale"`
	TasteProfileUsed bool          `json:"taste_profile_used"`
	NoFitAxes        []string      `json:"no_fit_axes"`
	Items            []tonightItem `json:"items"`
}

type tonightItem struct {
	CandidateImpressionID string            `json:"candidate_impression_id"`
	ID                    string            `json:"id"`
	Type                  string            `json:"type"`
	Title                 string            `json:"title"`
	Year                  *int              `json:"year"`
	Poster                *string           `json:"poster"`
	URL                   string            `json:"url"`
	Reason                string            `json:"reason"`
	SourceClass           string            `json:"source_class,omitempty"`
	Uncertainty           string            `json:"uncertainty,omitempty"`
	ReasonKey             string            `json:"reason_key,omitempty"`
	EvidenceIDs           []string          `json:"evidence_ids,omitempty"`
	ConstraintMatch       map[string]string `json:"constraint_match"`
}

func rankTonight(discovery discoveryResponse, library []libraryItem, libraryUpdatedAt *time.Time, libraryStale bool, req tonightRequest, taste []tasteSignal) (tonightResponse, []rankedCandidate) {
	return rankTonightRefined(discovery, library, libraryUpdatedAt, libraryStale, req, taste, nil, "", nil)
}

type tonightRefinementSource struct {
	ImpressionID uuid.UUID
	CandidateID  uuid.UUID
	MediaType    string
	ItemID       int64
	Card         tonightItem
	Controls     tonightControls
}

func rankTonightRefined(discovery discoveryResponse, library []libraryItem, libraryUpdatedAt *time.Time, libraryStale bool, req tonightRequest, taste []tasteSignal, source *tonightRefinementSource, kind string, target *discoveryItem, feedback ...[]directFeedbackSignal) (tonightResponse, []rankedCandidate) {
	types := req.MediaTypes
	if len(types) == 0 {
		types = tonightMediaTypes
	}
	allowedTypes := make(map[string]struct{}, len(types))
	for _, mediaType := range types {
		allowedTypes[mediaType] = struct{}{}
	}
	seen, counts := recommendationLibrarySignals(library)
	excluded := make(map[string]struct{}, len(seen)+1)
	for key := range seen {
		excluded[key] = struct{}{}
	}
	if source != nil {
		excluded[source.MediaType+":"+strconv.FormatInt(source.ItemID, 10)] = struct{}{}
	}
	candidates := make([]discoveryItem, 0)
	matchingCandidates := 0
	availableCandidates := 0
	libraryExcludedCandidates := 0
	for _, section := range discovery.Sections {
		if _, allowed := allowedTypes[section.Type]; !allowed {
			continue
		}
		for _, item := range section.Items {
			if source != nil && item.Type == source.MediaType && item.ID == strconv.FormatInt(source.ItemID, 10) {
				continue
			}
			matchingCandidates++
			if _, excluded := seen[item.Type+":"+item.ID]; excluded {
				libraryExcludedCandidates++
			} else {
				availableCandidates++
			}
			if len(req.Constraints.ContentLimits) > 0 {
				continue
			}
			if kind == "less_scary" && item.genres != nil && candidateHasGenre(*item.genres, "Horror") {
				continue
			}
			// Trending has no verified per-episode duration, and movies do not
			// satisfy an episode-count request. No candidate can prove this fit.
			if req.Constraints.EpisodeCount != nil || (req.Constraints.AvailableMinutes != nil && item.Type != "movie") {
				continue
			}
			if kind == "shorter" && (item.Type != "movie" || item.runtimeMinutes == nil || target == nil || target.runtimeMinutes == nil || *item.runtimeMinutes >= *target.runtimeMinutes) {
				continue
			}
			candidates = append(candidates, item)
		}
	}
	constraints := rankingConstraints{MaxRuntime: req.Constraints.AvailableMinutes}
	var feedbackSignals []directFeedbackSignal
	if (req.Constraints.Together == nil || !*req.Constraints.Together) && len(feedback) > 0 {
		feedbackSignals = feedback[0]
	}
	ranked := rankCandidates(rankingRequest{
		Candidates: candidates, Excluded: excluded, TypeCounts: counts,
		Constraints: constraints, Facts: discoveryFacts(candidates), Taste: taste, Feedback: feedbackSignals,
	})
	if kind == "more_like_this" && target != nil && target.genres != nil {
		sort.SliceStable(ranked, func(i, j int) bool {
			return len(sharedTonightGenres(ranked[i].Item.genres, *target.genres)) > len(sharedTonightGenres(ranked[j].Item.genres, *target.genres))
		})
	}
	if req.Constraints.GroupPrompt != nil {
		want := canonicalGenre(*req.Constraints.GroupPrompt)
		sort.SliceStable(ranked, func(i, j int) bool {
			return tonightHasCanonicalGenre(ranked[i].Item.genres, want) && !tonightHasCanonicalGenre(ranked[j].Item.genres, want)
		})
	}
	noFitAxes := make([]string, 0, 3)
	if len(ranked) == 0 {
		if matchingCandidates == 0 {
			noFitAxes = append(noFitAxes, "media_type")
		} else {
			if len(req.Constraints.ContentLimits) > 0 {
				noFitAxes = append(noFitAxes, "content_limits")
			} else if req.Constraints.EpisodeCount != nil {
				noFitAxes = append(noFitAxes, "episode_count")
			} else if availableCandidates == 0 && libraryExcludedCandidates > 0 {
				noFitAxes = append(noFitAxes, "library_exclusion")
			} else if req.Constraints.AvailableMinutes != nil {
				noFitAxes = append(noFitAxes, "available_minutes")
			}
			if len(noFitAxes) == 0 {
				noFitAxes = append(noFitAxes, "candidate_pool")
			}
		}
	}
	items := make([]tonightItem, 0, min(3, len(ranked)))
	tasteUsed := false
	for _, candidate := range ranked[:min(3, len(ranked))] {
		match := make(map[string]string)
		if req.Constraints.AvailableMinutes != nil {
			match["available_minutes"] = "matched"
		}
		reason := candidate.Reason
		if kind == "shorter" && source != nil {
			reason = "Shorter than " + source.Card.Title + " using verified runtimes."
		} else if kind == "less_scary" {
			reason = "No Horror genre label; intensity is unknown."
		} else if kind == "more_like_this" {
			if genres := sharedTonightGenres(candidate.Item.genres, targetGenres(target)); len(genres) > 0 && target != nil {
				reason = "Shares the verified " + genres[0] + " genre with " + target.Title + "."
			} else {
				reason = "No verified genre overlap is available; this pick follows your constraints."
			}
		} else if req.Constraints.GroupPrompt != nil && tonightHasCanonicalGenre(candidate.Item.genres, canonicalGenre(*req.Constraints.GroupPrompt)) {
			reason = "Matches the verified " + *req.Constraints.GroupPrompt + " genre requested for this group."
		} else if reason == "" && req.Constraints.AvailableMinutes != nil {
			reason = fmt.Sprintf("Fits your %d-minute time limit.", *req.Constraints.AvailableMinutes)
		}
		if reason == "" {
			reason = "Fits the titles and constraints available for tonight."
		}
		if candidate.ReasonKey == "recommendation.feedback.loved_related" && !strings.Contains(reason, "Related to a title you marked as loved.") {
			reason += " Related to a title you marked as loved."
		}
		evidenceIDs := make([]string, 0, len(candidate.Evidence))
		for _, evidence := range candidate.Evidence {
			if evidence.ID != "" {
				evidenceIDs = append(evidenceIDs, evidence.ID)
			}
			if evidence.Kind == "taste_preference" || evidence.Kind == "genre_preference_match" {
				tasteUsed = true
			}
		}
		reasonKey := candidate.ReasonKey
		if kind == "" && req.Constraints.GroupPrompt != nil && tonightHasCanonicalGenre(candidate.Item.genres, canonicalGenre(*req.Constraints.GroupPrompt)) {
			reasonKey = "group_genre_fit"
			evidenceIDs = append(evidenceIDs, "simkl:"+candidate.Item.Type+":"+candidate.Item.ID+":genre:"+canonicalGenre(*req.Constraints.GroupPrompt))
		}
		items = append(items, tonightItem{
			ID: candidate.Item.ID, Type: candidate.Item.Type, Title: candidate.Item.Title,
			Year: candidate.Item.Year, Poster: candidate.Item.Poster, URL: candidate.Item.URL,
			Reason: reason, ReasonKey: reasonKey, EvidenceIDs: evidenceIDs, ConstraintMatch: match,
		})
	}
	response := tonightResponse{
		Status: "ready", Source: discovery.Source, UpdatedAt: discovery.UpdatedAt.UTC(), Stale: discovery.Stale,
		LibraryUpdatedAt: libraryUpdatedAt, LibraryStale: libraryStale, TasteProfileUsed: tasteUsed,
		NoFitAxes: []string{}, Items: items,
	}
	if len(items) == 0 {
		response.Status = "no_fit"
		response.NoFitAxes = noFitAxes
	}
	return response, ranked
}

func targetGenres(target *discoveryItem) []string {
	if target == nil || target.genres == nil {
		return nil
	}
	return *target.genres
}

func sharedTonightGenres(candidate *[]string, target []string) []string {
	if candidate == nil || len(*candidate) == 0 || len(target) == 0 {
		return nil
	}
	matched := make([]string, 0)
	seen := make(map[string]struct{})
	for _, genre := range target {
		canonical := canonicalGenre(genre)
		if canonical == "" {
			continue
		}
		if _, ok := seen[canonical]; ok {
			continue
		}
		for _, candidateGenre := range *candidate {
			if canonicalGenre(candidateGenre) == canonical {
				matched = append(matched, candidateGenre)
				seen[canonical] = struct{}{}
				break
			}
		}
	}
	return matched
}

func tonightBodyError(w http.ResponseWriter) {
	writeError(w, http.StatusBadRequest, "invalid_request")
}

type tonightStored struct {
	RequestFingerprint []byte
	TasteFingerprint   []byte
	TasteProfileUsed   bool
	Response           []byte
}

type tonightControls struct {
	MediaTypes       []string `json:"media_types"`
	AvailableMinutes *int     `json:"available_minutes"`
	EpisodeCount     *int     `json:"episode_count"`
	ContentLimits    []string `json:"content_limits"`
	Together         bool     `json:"together"`
	ViewerCount      *int     `json:"viewer_count"`
}

func tonightRefinementKind(req tonightRequest) (string, error) {
	kind := req.RefinementKind
	if req.Constraints.Mood != nil {
		phrase := strings.ToLower(strings.Join(strings.Fields(*req.Constraints.Mood), " "))
		mapped := map[string]string{"shorter": "shorter", "less scary": "less_scary", "more like this": "more_like_this"}[phrase]
		if mapped == "" || (kind != "" && kind != mapped) {
			return "", errTonightRefinementUnsupported
		}
		kind = mapped
	}
	if req.RefineFrom == nil && kind != "" {
		return "", errors.New("refinement requires source")
	}
	return kind, nil
}

func inheritTonightControls(req *tonightRequest, prior tonightControls) error {
	clear := make(map[string]struct{}, len(req.ClearConstraints))
	for _, field := range req.ClearConstraints {
		clear[field] = struct{}{}
	}
	if _, ok := clear["media_types"]; ok {
		req.MediaTypes = append([]string(nil), tonightMediaTypes...)
	} else if req.MediaTypes == nil {
		req.MediaTypes = append([]string(nil), prior.MediaTypes...)
	}
	c := &req.Constraints
	if _, ok := clear["available_minutes"]; ok {
		c.AvailableMinutes = nil
	} else if c.AvailableMinutes == nil {
		c.AvailableMinutes = prior.AvailableMinutes
	}
	if _, ok := clear["episode_count"]; ok {
		c.EpisodeCount = nil
	} else if c.EpisodeCount == nil {
		c.EpisodeCount = prior.EpisodeCount
	}
	if _, ok := clear["content_limits"]; ok {
		c.ContentLimits = []string{}
	} else if len(c.ContentLimits) == 0 {
		c.ContentLimits = append([]string{}, prior.ContentLimits...)
	}
	if _, ok := clear["together"]; ok {
		c.Together = tonightBoolPointer(false)
		c.ViewerCount = nil
	} else if c.Together == nil {
		c.Together = tonightBoolPointer(prior.Together)
	}
	if _, ok := clear["viewer_count"]; ok {
		c.ViewerCount = nil
	} else if c.ViewerCount == nil && c.Together != nil && *c.Together {
		c.ViewerCount = prior.ViewerCount
	}
	req.ClearConstraints = nil
	return validateEffectiveTonightControls(*req)
}

func validateEffectiveTonightControls(req tonightRequest) error {
	if req.Constraints.EpisodeCount != nil && !containsTonightString(req.MediaTypes, "show") && !containsTonightString(req.MediaTypes, "anime") {
		return errors.New("episode count requires episodic media type")
	}
	together := req.Constraints.Together != nil && *req.Constraints.Together
	if req.Constraints.GroupPrompt != nil {
		if _, ok := tonightGroupGenre(*req.Constraints.GroupPrompt); !ok || !together {
			return errors.New("group prompt requires together mode")
		}
	}
	if req.Constraints.ViewerCount != nil && (!together || *req.Constraints.ViewerCount < 2 || *req.Constraints.ViewerCount > 12) {
		return errors.New("invalid viewer count")
	}
	return nil
}

func tonightBoolPointer(value bool) *bool { return &value }

func (h *Handler) Tonight(w http.ResponseWriter, r *http.Request) {
	req, err := decodeTonightRequest(w, r)
	if err != nil {
		tonightBodyError(w)
		return
	}
	if req.Mode == "ai" {
		h.tonightAI(w, r, req)
		return
	}
	_, err = tonightRefinementKind(req)
	if err != nil {
		code := "refinement_not_supported"
		if req.RefineFrom == nil {
			code = "mood_not_supported"
		}
		writeError(w, http.StatusUnprocessableEntity, code)
		return
	}
	requestID, _ := uuid.Parse(req.RequestID)
	req.RequestID = requestID.String()
	fingerprint, err := tonightFingerprint(h.config.TokenEncryptKey, "request", req)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "recommendations_unavailable")
		return
	}

	// A fast owner-scoped lookup allows retries to replay without Discovery.
	tx, userID, role, _, err := h.beginCachedLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	if err := deleteExpiredTonightPicks(r.Context(), tx, userID); err != nil {
		writeTonightUnavailable(w)
		return
	}
	stored, lookupErr := getTonightByRequest(r.Context(), tx, userID, requestID)
	if lookupErr != nil && !errors.Is(lookupErr, sql.ErrNoRows) {
		writeTonightUnavailable(w)
		return
	}
	if lookupErr == nil {
		response, status := h.replayTonight(r, tx, userID, role, req, fingerprint, stored)
		if status != 0 {
			writeError(w, status, tonightReplayError(status, stored, fingerprint))
			return
		}
		if err := tx.Commit(); err != nil {
			writeTonightUnavailable(w)
			return
		}
		writeJSON(w, http.StatusOK, response)
		return
	}
	var library librarySnapshot
	var taste []tasteSignal
	var feedback []directFeedbackSignal
	refinement, err := runTonightRefinementFlow(r.Context(), req, tonightRefinementHooks{
		LoadSource: func(ctx context.Context) (*tonightRefinementSource, error) {
			if req.RefineFrom == nil {
				return nil, nil
			}
			source, sourceErr := loadTonightRefinementSource(ctx, tx, userID, req.RefineFrom)
			if errors.Is(sourceErr, sql.ErrNoRows) {
				return nil, errTonightRefinementMissing
			}
			return source, sourceErr
		},
		ReadSnapshot: func(ctx context.Context, effective tonightRequest) error {
			var readErr error
			library, readErr = readLibrarySnapshot(ctx, tx, userID)
			if readErr != nil {
				return readErr
			}
			if effective.Constraints.Together == nil || !*effective.Constraints.Together {
				feedback, readErr = loadDirectFeedbackSignals(ctx, tx, userID, h.now())
				if readErr != nil {
					return readErr
				}
			}
			if effective.UseTasteProfile {
				var enabled bool
				taste, enabled, readErr = loadTasteSignals(r.WithContext(ctx), tx, userID, role)
				if readErr != nil {
					return readErr
				}
				if !enabled {
					return errTasteMemoryDisabled
				}
			}
			return nil
		},
		Discovery: func(ctx context.Context) (discoveryResponse, error) {
			if commitErr := tx.Commit(); commitErr != nil {
				return discoveryResponse{}, commitErr
			}
			return h.discoverySnapshot(ctx)
		},
	})
	if err != nil {
		switch {
		case errors.Is(err, errTonightRefinementMissing):
			writeError(w, http.StatusNotFound, "refinement_not_found")
		case errors.Is(err, errTonightRefinementInvalid):
			writeError(w, http.StatusUnprocessableEntity, "refinement_constraints_invalid")
		case errors.Is(err, errTonightRuntimeUnknown):
			writeError(w, http.StatusUnprocessableEntity, "refinement_runtime_unknown")
		case errors.Is(err, errTasteMemoryDisabled):
			writeError(w, http.StatusForbidden, "taste_memory_disabled")
		default:
			writeTonightUnavailable(w)
		}
		return
	}
	req, source, kind := refinement.Request, refinement.Source, refinement.Kind
	discovery, target := refinement.Discovery, refinement.Target
	now := h.now().UTC()
	updatedAt := library.LastSuccessAt
	libraryStale := updatedAt == nil ||
		(library.LastAttemptAt != nil && library.LastAttemptAt.After(*updatedAt)) ||
		(library.RetryAt != nil && library.RetryAt.After(now))
	response, _ := rankTonightRefined(discovery, library.Items, updatedAt, libraryStale, req, taste, source, kind, target, feedback)
	response.ImpressionID = uuid.NewString()
	for i := range response.Items {
		response.Items[i].CandidateImpressionID = uuid.NewString()
	}
	responseJSON, err := json.Marshal(response)
	if err != nil {
		writeTonightUnavailable(w)
		return
	}
	controls := tonightControls{
		MediaTypes:       normalizedTonightMediaTypes(req.MediaTypes),
		AvailableMinutes: req.Constraints.AvailableMinutes,
		EpisodeCount:     req.Constraints.EpisodeCount,
		ContentLimits:    append([]string{}, req.Constraints.ContentLimits...),
		Together:         req.Constraints.Together != nil && *req.Constraints.Together,
		ViewerCount:      req.Constraints.ViewerCount,
	}
	controlsJSON, _ := json.Marshal(controls)
	var tasteFingerprint []byte
	if response.TasteProfileUsed {
		tasteFingerprint, err = tonightFingerprint(h.config.TokenEncryptKey, "taste", taste)
		if err != nil {
			writeTonightUnavailable(w)
			return
		}
	}

	// Reacquire account/session locks after Discovery. This rechecks revocation and
	// serializes a concurrent retry without holding a database lock during I/O.
	writeTx, writeUserID, writeRole, _, err := h.beginCachedLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = writeTx.Rollback() }()
	if writeUserID != userID || writeRole != role {
		h.writeLibraryAuthError(w, errSessionInvalid)
		return
	}
	if err := deleteExpiredTonightPicks(r.Context(), writeTx, userID); err != nil {
		writeTonightUnavailable(w)
		return
	}
	stored, lookupErr = getTonightByRequest(r.Context(), writeTx, userID, requestID)
	if lookupErr != nil && !errors.Is(lookupErr, sql.ErrNoRows) {
		writeTonightUnavailable(w)
		return
	}
	if lookupErr == nil {
		replayed, status := h.replayTonight(r, writeTx, userID, role, req, fingerprint, stored)
		if status != 0 {
			writeError(w, status, tonightReplayError(status, stored, fingerprint))
			return
		}
		if err := writeTx.Commit(); err != nil {
			writeTonightUnavailable(w)
			return
		}
		writeJSON(w, http.StatusOK, replayed)
		return
	}
	if source != nil {
		latestSource, sourceErr := loadTonightRefinementSource(r.Context(), writeTx, userID, req.RefineFrom)
		if errors.Is(sourceErr, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "refinement_not_found")
			return
		}
		if sourceErr != nil {
			writeTonightUnavailable(w)
			return
		}
		if latestSource.MediaType != source.MediaType || latestSource.ItemID != source.ItemID || latestSource.ImpressionID != source.ImpressionID {
			writeError(w, http.StatusNotFound, "refinement_not_found")
			return
		}
	}
	if req.UseTasteProfile {
		latestTaste, enabled, tasteErr := loadTasteSignals(r, writeTx, userID, role)
		if tasteErr != nil {
			writeTonightUnavailable(w)
			return
		}
		if !enabled {
			writeError(w, http.StatusForbidden, "taste_memory_disabled")
			return
		}
		if response.TasteProfileUsed {
			latestFingerprint, fpErr := tonightFingerprint(h.config.TokenEncryptKey, "taste", latestTaste)
			if fpErr != nil || !hmac.Equal(latestFingerprint, tasteFingerprint) {
				writeError(w, http.StatusConflict, "taste_profile_changed")
				return
			}
		}
	}
	resultID, _ := uuid.Parse(response.ImpressionID)
	var adminID, memberID any
	if role == "admin" {
		adminID = userID
	} else {
		memberID = userID
	}
	var parentImpressionID, selectedCandidateID any
	if source != nil {
		parentImpressionID, selectedCandidateID = source.ImpressionID, source.CandidateID
	}
	_, err = writeTx.ExecContext(r.Context(), `INSERT INTO public.simkl_tonight_impressions (id,simkl_user_id,admin_user_id,member_user_id,request_id,request_fingerprint,taste_fingerprint,controls,response,taste_profile_used,refine_from_impression_id,refine_from_candidate_id) VALUES ($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9::jsonb,$10,$11,$12)`, resultID, userID, adminID, memberID, requestID, fingerprint, nullableBytes(tasteFingerprint), controlsJSON, responseJSON, response.TasteProfileUsed, parentImpressionID, selectedCandidateID)
	if err != nil {
		writeTonightUnavailable(w)
		return
	}
	for i, item := range response.Items {
		itemID, parseErr := strconv.ParseInt(item.ID, 10, 64)
		cardID, uuidErr := uuid.Parse(item.CandidateImpressionID)
		cardJSON, marshalErr := json.Marshal(item)
		if parseErr != nil || uuidErr != nil || marshalErr != nil {
			writeTonightUnavailable(w)
			return
		}
		if err := insertRecommendationImpressionCard(r.Context(), writeTx, userID, resultID, recommendationImpressionCard{ID: cardID, MediaType: item.Type, ItemID: itemID, Position: int16(i), Card: cardJSON}); err != nil {
			writeTonightUnavailable(w)
			return
		}
	}
	if err := writeTx.Commit(); err != nil {
		writeTonightUnavailable(w)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (h *Handler) replayTonight(r *http.Request, tx *sql.Tx, userID int64, role string, req tonightRequest, fingerprint []byte, stored tonightStored) (tonightResponse, int) {
	var response tonightResponse
	if !hmac.Equal(stored.RequestFingerprint, fingerprint) {
		return response, http.StatusConflict
	}
	if stored.TasteProfileUsed {
		latest, enabled, err := loadTasteSignals(r, tx, userID, role)
		if err != nil {
			return response, http.StatusServiceUnavailable
		}
		if !enabled {
			return response, http.StatusConflict
		}
		latestFingerprint, err := tonightFingerprint(h.config.TokenEncryptKey, "taste", latest)
		if err != nil || !hmac.Equal(latestFingerprint, stored.TasteFingerprint) {
			return response, http.StatusConflict
		}
	} else if req.UseTasteProfile {
		_, enabled, err := loadTasteSignals(r, tx, userID, role)
		if err != nil {
			return response, http.StatusServiceUnavailable
		}
		if !enabled {
			return response, http.StatusForbidden
		}
	}
	if err := json.Unmarshal(stored.Response, &response); err != nil {
		return response, http.StatusServiceUnavailable
	}
	return response, 0
}

func tonightReplayError(status int, stored tonightStored, fingerprint []byte) string {
	if !hmac.Equal(stored.RequestFingerprint, fingerprint) {
		return "recommendation_request_conflict"
	}
	if status == http.StatusForbidden {
		return "taste_memory_disabled"
	}
	if status == http.StatusServiceUnavailable {
		return "recommendations_unavailable"
	}
	if stored.TasteProfileUsed {
		return "taste_profile_changed"
	}
	return "recommendations_unavailable"
}

func getTonightByRequest(ctx context.Context, tx *sql.Tx, userID int64, requestID uuid.UUID) (tonightStored, error) {
	var stored tonightStored
	err := tx.QueryRowContext(ctx, `SELECT request_fingerprint,taste_fingerprint,taste_profile_used,response FROM public.simkl_tonight_impressions WHERE simkl_user_id=$1 AND source='tonight' AND request_id=$2 AND expires_at>now()`, userID, requestID).Scan(&stored.RequestFingerprint, &stored.TasteFingerprint, &stored.TasteProfileUsed, &stored.Response)
	return stored, err
}

func loadTonightRefinementSource(ctx context.Context, tx *sql.Tx, userID int64, ref *tonightRefinement) (*tonightRefinementSource, error) {
	var source tonightRefinementSource
	var candidateID, impressionID, cardJSON, controlsJSON string
	err := tx.QueryRowContext(ctx, `SELECT c.id::text,c.impression_id::text,c.media_type,c.simkl_item_id,c.card::text,p.controls::text
FROM public.simkl_tonight_impression_cards c
JOIN public.simkl_tonight_impressions p ON p.simkl_user_id=c.simkl_user_id AND p.id=c.impression_id
WHERE c.simkl_user_id=$1 AND c.id=$2::uuid AND p.id=$3::uuid AND p.source='tonight' AND p.expires_at>now()`, userID, ref.CandidateImpressionID, ref.ImpressionID).
		Scan(&candidateID, &impressionID, &source.MediaType, &source.ItemID, &cardJSON, &controlsJSON)
	if err != nil {
		return nil, err
	}
	var errParse error
	source.CandidateID, errParse = uuid.Parse(candidateID)
	if errParse != nil {
		return nil, errors.New("invalid stored candidate impression id")
	}
	source.ImpressionID, errParse = uuid.Parse(impressionID)
	if errParse != nil {
		return nil, errors.New("invalid stored impression id")
	}
	if err := json.Unmarshal([]byte(cardJSON), &source.Card); err != nil {
		return nil, err
	}
	if source.Card.CandidateImpressionID != candidateID || source.Card.Type != source.MediaType || source.Card.ID != strconv.FormatInt(source.ItemID, 10) || source.Card.Title == "" {
		return nil, errors.New("stored candidate card does not match its typed identity")
	}
	if err := json.Unmarshal([]byte(controlsJSON), &source.Controls); err != nil {
		return nil, err
	}
	if len(source.Controls.MediaTypes) == 0 {
		return nil, errors.New("stored refinement controls are invalid")
	}
	return &source, nil
}

func findTonightDiscoveryItem(discovery discoveryResponse, mediaType, id string) *discoveryItem {
	for _, section := range discovery.Sections {
		if section.Type != mediaType {
			continue
		}
		for i := range section.Items {
			if section.Items[i].Type == mediaType && section.Items[i].ID == id {
				return &section.Items[i]
			}
		}
	}
	return nil
}

func deleteExpiredTonightPicks(ctx context.Context, tx *sql.Tx, userID int64) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM public.simkl_tonight_impressions WHERE simkl_user_id=$1 AND expires_at<=now()`, userID)
	return err
}

func tonightFingerprint(key, domain string, value any) ([]byte, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	derive := hmac.New(sha256.New, []byte(key))
	_, _ = derive.Write([]byte("milo-tonight:" + domain + ":v1"))
	mac := hmac.New(sha256.New, derive.Sum(nil))
	_, _ = mac.Write(encoded)
	return mac.Sum(nil), nil
}

func nullableBytes(value []byte) any {
	if len(value) == 0 {
		return nil
	}
	return value
}

func normalizedTonightMediaTypes(types []string) []string {
	if len(types) == 0 {
		return append([]string(nil), tonightMediaTypes...)
	}
	return append([]string(nil), types...)
}

func writeTonightUnavailable(w http.ResponseWriter) {
	writeError(w, http.StatusServiceUnavailable, "recommendations_unavailable")
}
