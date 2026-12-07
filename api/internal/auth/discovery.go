package auth

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	discoveryFeedURL        = "https://data.simkl.in/discover/trending/today_100.json"
	discoveryFreshFor       = time.Hour
	discoveryStaleFor       = 24 * time.Hour
	discoveryRetryFor       = 30 * time.Second
	discoveryMaxBodyBytes   = 4 << 20
	discoveryMaxFeedItems   = 100
	discoverySectionLimit   = 12
	discoveryCandidateLimit = discoveryMaxFeedItems
)

var discoveryPosterKey = regexp.MustCompile(`^[0-9]{2}/[A-Za-z0-9]{1,64}$`)

type discoveryCacheOnlyKey struct{}

func withDiscoveryCacheOnly(ctx context.Context) context.Context {
	return context.WithValue(ctx, discoveryCacheOnlyKey{}, true)
}

func discoveryCacheOnly(ctx context.Context) bool {
	cacheOnly, _ := ctx.Value(discoveryCacheOnlyKey{}).(bool)
	return cacheOnly
}

type discoveryItem struct {
	ID             string  `json:"id"`
	Type           string  `json:"type"`
	Title          string  `json:"title"`
	Year           *int    `json:"year"`
	Poster         *string `json:"poster"`
	URL            string  `json:"url"`
	genres         *[]string
	runtimeMinutes *int
}

type discoverySection struct {
	Type  string          `json:"type"`
	Items []discoveryItem `json:"items"`
}

type discoveryResponse struct {
	Source    string             `json:"source"`
	UpdatedAt time.Time          `json:"updated_at"`
	Stale     bool               `json:"stale"`
	Sections  []discoverySection `json:"sections"`
}

type discoveryState struct {
	client      *http.Client
	feedURL     string
	sections    []discoverySection
	updatedAt   time.Time
	fetchedAt   time.Time
	retryAt     time.Time
	hasSnapshot bool
}

type discoveryFeed struct {
	TV     []discoveryFeedItem `json:"tv"`
	Anime  []discoveryFeedItem `json:"anime"`
	Movies []discoveryFeedItem `json:"movies"`
}

type discoveryFeedItem struct {
	Title   string          `json:"title"`
	Year    json.RawMessage `json:"year"`
	Poster  string          `json:"poster"`
	URL     string          `json:"url"`
	Genres  json.RawMessage `json:"genres"`
	Runtime json.RawMessage `json:"runtime"`
	IDs     struct {
		SimklID json.RawMessage `json:"simkl_id"`
	} `json:"ids"`
}

func newDiscoveryState() discoveryState {
	return discoveryState{
		client: &http.Client{
			Timeout: 5 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
				Proxy:           nil,
			},
		},
		feedURL: discoveryFeedURL,
	}
}

func (h *Handler) Discovery(w http.ResponseWriter, r *http.Request) {
	tx, _, _, _, err := h.beginCachedLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "discovery_unavailable")
		return
	}

	response, err := h.discoverySnapshot(r.Context())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "discovery_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, discoveryPresentation(response))
}

func (h *Handler) discoverySnapshot(ctx context.Context) (discoveryResponse, error) {
	h.discoveryMu.Lock()
	defer h.discoveryMu.Unlock()
	state := &h.discovery
	now := h.now().UTC()
	if discoveryCacheOnly(ctx) {
		if !state.hasSnapshot {
			return discoveryResponse{}, errors.New("discovery cache is empty")
		}
		return state.response(now.Sub(state.fetchedAt) >= discoveryFreshFor), nil
	}
	if state.hasSnapshot && now.Sub(state.fetchedAt) < discoveryFreshFor {
		return state.response(false), nil
	}
	if !state.retryAt.IsZero() && now.Before(state.retryAt) {
		if state.hasSnapshot && now.Sub(state.fetchedAt) <= discoveryStaleFor {
			return state.response(true), nil
		}
		return discoveryResponse{}, errors.New("discovery feed temporarily unavailable")
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, state.feedURL, nil)
	if err != nil {
		state.noteRetry("", now)
		return state.staleOrError(now, err)
	}
	query := request.URL.Query()
	query.Set("client_id", h.config.ClientID)
	query.Set("app-name", "milo")
	query.Set("app-version", simklAppVersion)
	request.URL.RawQuery = query.Encode()
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "Milo/"+simklAppVersion)
	if state.hasSnapshot {
		request.Header.Set("If-Modified-Since", state.updatedAt.Format(http.TimeFormat))
	}
	response, err := state.client.Do(request)
	if err != nil {
		state.noteRetry("", now)
		return state.staleOrError(now, err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotModified && state.hasSnapshot {
		state.fetchedAt = now
		state.retryAt = time.Time{}
		return state.response(false), nil
	}
	if response.StatusCode != http.StatusOK {
		state.noteRetry(response.Header.Get("Retry-After"), now)
		return state.staleOrError(now, fmt.Errorf("discovery feed HTTP %d", response.StatusCode))
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, discoveryMaxBodyBytes+1))
	if err != nil || len(body) > discoveryMaxBodyBytes {
		state.noteRetry(response.Header.Get("Retry-After"), now)
		return state.staleOrError(now, errors.New("discovery feed body is invalid or too large"))
	}
	updatedAt, err := http.ParseTime(response.Header.Get("Last-Modified"))
	if err != nil {
		state.noteRetry(response.Header.Get("Retry-After"), now)
		return state.staleOrError(now, errors.New("discovery feed has no valid Last-Modified"))
	}
	sections, err := decodeDiscoveryFeed(body)
	if err != nil {
		state.noteRetry(response.Header.Get("Retry-After"), now)
		return state.staleOrError(now, err)
	}
	state.sections = sections
	state.updatedAt = updatedAt.UTC()
	state.fetchedAt = now
	state.retryAt = time.Time{}
	state.hasSnapshot = true
	return state.response(false), nil
}

func (s *discoveryState) response(stale bool) discoveryResponse {
	sections := make([]discoverySection, len(s.sections))
	for i, section := range s.sections {
		sections[i] = discoverySection{Type: section.Type, Items: cloneDiscoveryItems(section.Items)}
	}
	return discoveryResponse{Source: "SIMKL", UpdatedAt: s.updatedAt.UTC(), Stale: stale, Sections: sections}
}

func (s *discoveryState) staleOrError(now time.Time, cause error) (discoveryResponse, error) {
	if s.hasSnapshot && !now.After(s.fetchedAt.Add(discoveryStaleFor)) {
		return s.response(true), nil
	}
	return discoveryResponse{}, cause
}

func (s *discoveryState) noteRetry(header string, now time.Time) {
	delay := discoveryRetryFor
	if seconds, err := strconv.Atoi(strings.TrimSpace(header)); err == nil && seconds > 0 {
		if seconds > 300 {
			seconds = 300
		}
		delay = time.Duration(seconds) * time.Second
	}
	s.retryAt = now.Add(delay)
}

func decodeDiscoveryFeed(body []byte) ([]discoverySection, error) {
	var present map[string]json.RawMessage
	if err := json.Unmarshal(body, &present); err != nil {
		return nil, errors.New("discovery feed JSON is invalid")
	}
	for _, key := range []string{"tv", "anime", "movies"} {
		if len(present[key]) == 0 || string(present[key]) == "null" {
			return nil, errors.New("discovery feed is missing a media array")
		}
	}
	var feed discoveryFeed
	if err := json.Unmarshal(body, &feed); err != nil {
		return nil, errors.New("discovery feed JSON is invalid")
	}
	if len(feed.TV) > discoveryMaxFeedItems || len(feed.Anime) > discoveryMaxFeedItems || len(feed.Movies) > discoveryMaxFeedItems {
		return nil, errors.New("discovery feed exceeds item limit")
	}
	return []discoverySection{
		{Type: "movie", Items: mapDiscoveryItems("movie", "movies", feed.Movies)},
		{Type: "show", Items: mapDiscoveryItems("show", "tv", feed.TV)},
		{Type: "anime", Items: mapDiscoveryItems("anime", "anime", feed.Anime)},
	}, nil
}

func mapDiscoveryItems(mediaType, pathType string, rows []discoveryFeedItem) []discoveryItem {
	items := make([]discoveryItem, 0, min(len(rows), discoveryCandidateLimit))
	seen := make(map[string]struct{}, discoveryCandidateLimit)
	for _, row := range rows {
		if len(items) == discoveryCandidateLimit {
			break
		}
		title := strings.TrimSpace(row.Title)
		id, ok := parseDiscoveryID(row.IDs.SimklID)
		if !ok || title == "" || len(title) > 512 || !validDiscoveryURL(row.URL, pathType, id) {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		var year *int
		if len(row.Year) > 0 && string(row.Year) != "null" {
			var value int
			if json.Unmarshal(row.Year, &value) == nil && value >= 1800 && value <= 2200 {
				year = &value
			}
		}
		var poster *string
		if discoveryPosterKey.MatchString(row.Poster) {
			value := "https://simkl.in/posters/" + row.Poster + "_m.jpg"
			poster = &value
		}
		genres := parseDiscoveryGenres(row.Genres)
		runtimeMinutes := parseDiscoveryRuntime(row.Runtime)
		items = append(items, discoveryItem{
			ID: id, Type: mediaType, Title: title, Year: year, Poster: poster,
			URL: "https://simkl.com" + row.URL, genres: genres, runtimeMinutes: runtimeMinutes,
		})
	}
	return items
}

func discoveryPresentation(discovery discoveryResponse) discoveryResponse {
	sections := make([]discoverySection, len(discovery.Sections))
	for i, section := range discovery.Sections {
		items := section.Items
		if len(items) > discoverySectionLimit {
			items = items[:discoverySectionLimit]
		}
		sections[i] = discoverySection{Type: section.Type, Items: cloneDiscoveryItems(items)}
	}
	discovery.Sections = sections
	return discovery
}

func cloneDiscoveryItems(items []discoveryItem) []discoveryItem {
	cloned := make([]discoveryItem, len(items))
	for i, item := range items {
		cloned[i] = item
		if item.genres != nil {
			genres := append([]string(nil), (*item.genres)...)
			cloned[i].genres = &genres
		}
		if item.runtimeMinutes != nil {
			minutes := *item.runtimeMinutes
			cloned[i].runtimeMinutes = &minutes
		}
	}
	return cloned
}

func parseDiscoveryGenres(raw json.RawMessage) *[]string {
	if len(raw) == 0 || len(raw) > 2048 {
		return nil
	}
	var values []string
	if json.Unmarshal(raw, &values) != nil || len(values) > 32 {
		return nil
	}
	genres := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || len(value) > 64 {
			continue
		}
		key := strings.ToLower(value)
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}
		genres = append(genres, value)
	}
	if len(genres) == 0 {
		return nil
	}
	return &genres
}

var discoveryRuntimePattern = regexp.MustCompile(`^(?:([0-9]{1,2})h(?: ([0-9]{1,2})m)?|([0-9]{1,3})m)$`)

func parseDiscoveryRuntime(raw json.RawMessage) *int {
	if len(raw) == 0 || len(raw) > 32 {
		return nil
	}
	var value string
	if json.Unmarshal(raw, &value) != nil {
		return nil
	}
	parts := discoveryRuntimePattern.FindStringSubmatch(value)
	if parts == nil {
		return nil
	}
	minutes := 0
	if parts[1] != "" {
		hours, err := strconv.Atoi(parts[1])
		if err != nil {
			return nil
		}
		minutes = hours * 60
	}
	minutePart := parts[2]
	if minutePart == "" {
		minutePart = parts[3]
	}
	if minutePart != "" {
		parsed, err := strconv.Atoi(minutePart)
		if err != nil || (parts[1] != "" && parsed >= 60) {
			return nil
		}
		minutes += parsed
	}
	if minutes <= 0 || minutes > 24*60 {
		return nil
	}
	return &minutes
}

func parseDiscoveryID(raw json.RawMessage) (string, bool) {
	var number json.Number
	if err := json.Unmarshal(raw, &number); err != nil {
		return "", false
	}
	id := number.String()
	parsed, err := strconv.ParseInt(id, 10, 64)
	if err != nil || parsed <= 0 || strconv.FormatInt(parsed, 10) != id {
		return "", false
	}
	return id, true
}

func validDiscoveryURL(raw, pathType, id string) bool {
	if raw == "" || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.IsAbs() || u.Host != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	return len(parts) >= 2 && parts[0] == pathType && parts[1] == id
}
