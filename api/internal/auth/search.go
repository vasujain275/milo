package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

const (
	searchQueryMaxBytes = 200
	searchPageMax       = 20
	searchLimitMax      = 50
	catalogCacheMax     = 256
)

type catalogTitle struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"`
	Title    string   `json:"title"`
	Year     *int     `json:"year"`
	Poster   *string  `json:"poster"`
	Status   *string  `json:"status"`
	URL      *string  `json:"url"`
	Overview *string  `json:"overview,omitempty"`
	Genres   []string `json:"genres,omitempty"`
	Runtime  *int     `json:"runtime,omitempty"`
	Rating   *float64 `json:"rating,omitempty"`
	Episodes *int     `json:"episodes,omitempty"`
}

type catalogCacheEntry struct {
	items     []catalogTitle
	item      *catalogTitle
	hasMore   bool
	expiresAt time.Time
}

type searchResponse struct {
	Items   []catalogTitle `json:"items"`
	Page    int            `json:"page"`
	HasMore bool           `json:"has_more"`
}

type pendingCatalogOperation struct {
	OperationID     string     `json:"operation_id"`
	RequestedStatus string     `json:"requested_status"`
	State           string     `json:"state"`
	Status          *string    `json:"status"`
	CanVerify       bool       `json:"can_verify"`
	CanRetry        bool       `json:"can_retry"`
	RetryAt         *time.Time `json:"retry_at"`
}

type catalogDetailResponse struct {
	catalogTitle
	PendingOperation *pendingCatalogOperation `json:"pending_operation,omitempty"`
}

func normalizedCatalogPoster(value *string) *string {
	if value == nil {
		return nil
	}
	poster := strings.TrimSpace(*value)
	if normalized := simklPosterURL(poster); normalized != nil {
		return normalized
	}
	u, err := url.Parse(poster)
	if err != nil || u.Scheme != "https" || u.Host != "simkl.in" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawFragment != "" || u.RawPath != "" {
		return nil
	}
	const prefix, suffix = "/posters/", "_m.jpg"
	if !strings.HasPrefix(u.Path, prefix) || !strings.HasSuffix(u.Path, suffix) {
		return nil
	}
	key := strings.TrimSuffix(strings.TrimPrefix(u.Path, prefix), suffix)
	return simklPosterURL(key)
}

func (h *Handler) SearchTitles(w http.ResponseWriter, r *http.Request) {
	tx, userID, _, accessToken, err := h.beginLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	mediaType := r.URL.Query().Get("type")
	if mediaType == "" {
		mediaType = "all"
	}
	page, pageErr := queryInt(r, "page", 1)
	limit, limitErr := queryInt(r, "limit", 10)
	if len(query) < 2 || len(query) > searchQueryMaxBytes || pageErr != nil || limitErr != nil || page < 1 || page > searchPageMax || limit < 1 || limit > searchLimitMax || !validSearchType(mediaType) {
		writeError(w, http.StatusBadRequest, "invalid_search")
		return
	}
	key := "search:" + mediaType + ":" + strconv.Itoa(page) + ":" + strconv.Itoa(limit) + ":" + strings.ToLower(query)
	items, hasMore, ok := h.catalogCacheGet(key)
	if !ok {
		items, hasMore, err = h.provider.searchTitles(r.Context(), accessToken, mediaType, query, page, limit)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		h.catalogCachePut(key, items, hasMore, 5*time.Minute)
	}
	statuses, err := readProjectedStatuses(r.Context(), tx, userID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "catalog_unavailable")
		return
	}
	for i := range items {
		if status := statuses[items[i].Type+":"+items[i].ID]; status != "" {
			items[i].Status = &status
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "catalog_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, searchResponse{Items: items, Page: page, HasMore: hasMore})
}

func (h *Handler) TitleDetails(w http.ResponseWriter, r *http.Request) {
	tx, userID, _, accessToken, err := h.beginLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	mediaType := chi.URLParam(r, "type")
	id := chi.URLParam(r, "id")
	if !validCanonicalType(mediaType) || !validSimklID(id) {
		writeError(w, http.StatusBadRequest, "invalid_title")
		return
	}
	key := "title:" + mediaType + ":" + id
	title, ok := h.catalogCacheGetTitle(key)
	if !ok {
		title, err = h.provider.titleDetails(r.Context(), accessToken, mediaType, id)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		h.catalogCachePutTitle(key, title, 6*time.Hour)
	}
	var status string
	err = tx.QueryRowContext(r.Context(), `SELECT status FROM public.simkl_library_items WHERE simkl_user_id=$1 AND media_type=$2 AND simkl_item_id=$3`, userID, mediaType, mustID(id)).Scan(&status)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusServiceUnavailable, "catalog_unavailable")
		return
	}
	if err == nil {
		title.Status = &status
	}
	pending, err := readPendingCatalogOperation(r.Context(), tx, userID, mediaType, mustID(id), h.now())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "catalog_unavailable")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "catalog_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, catalogDetailResponse{catalogTitle: title, PendingOperation: pending})
}

func readPendingCatalogOperation(ctx context.Context, tx *sql.Tx, userID int64, mediaType string, itemID int64, now time.Time) (*pendingCatalogOperation, error) {
	var op storedWatchlistOperation
	err := scanWatchlistOperation(tx.QueryRowContext(ctx, `SELECT id,simkl_user_id,media_type,simkl_item_id,requested_status,expected_status,actual_status,state,retry_at,verified_unset_at FROM public.simkl_watchlist_operations WHERE simkl_user_id=$1 AND media_type=$2 AND simkl_item_id=$3 AND state IN ('submitting','accepted','retryable','temporarily_unavailable','uncertain') ORDER BY updated_at DESC LIMIT 1`, userID, mediaType, itemID), &op)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	response := watchlistResponse(op, now)
	return &pendingCatalogOperation{OperationID: response.OperationID, RequestedStatus: op.requested, State: response.State, Status: response.Status, CanVerify: response.CanVerify, CanRetry: response.CanRetry, RetryAt: response.RetryAt}, nil
}

func queryInt(r *http.Request, key string, fallback int) (int, error) {
	value := r.URL.Query().Get(key)
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	return parsed, err
}

func validSearchType(value string) bool {
	return value == "all" || validCanonicalType(value)
}

func validCanonicalType(value string) bool {
	return value == "movie" || value == "show" || value == "anime"
}

func validSimklID(value string) bool {
	parsed, err := strconv.ParseInt(value, 10, 64)
	return err == nil && parsed > 0 && strconv.FormatInt(parsed, 10) == value
}

func mustID(value string) int64 {
	parsed, _ := strconv.ParseInt(value, 10, 64)
	return parsed
}

func readProjectedStatuses(ctx context.Context, tx *sql.Tx, userID int64) (map[string]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT media_type,simkl_item_id,status FROM public.simkl_library_items WHERE simkl_user_id=$1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	statuses := make(map[string]string)
	for rows.Next() {
		var media, status string
		var id int64
		if err := rows.Scan(&media, &id, &status); err != nil {
			return nil, err
		}
		statuses[media+":"+strconv.FormatInt(id, 10)] = status
	}
	return statuses, rows.Err()
}

func catalogErrorStatus(err error) int {
	var providerErr providerHTTPError
	if errors.As(err, &providerErr) && providerErr.status == http.StatusTooManyRequests {
		return http.StatusTooManyRequests
	}
	return http.StatusServiceUnavailable
}

func writeCatalogError(w http.ResponseWriter, err error) {
	var providerErr providerHTTPError
	if errors.As(err, &providerErr) {
		if providerErr.retryAfter != "" {
			w.Header().Set("Retry-After", providerErr.retryAfter)
		}
		if providerErr.status == http.StatusNotFound {
			writeError(w, http.StatusNotFound, "title_not_found")
			return
		}
	}
	writeError(w, catalogErrorStatus(err), "catalog_unavailable")
}

func (h *Handler) catalogCacheGet(key string) ([]catalogTitle, bool, bool) {
	h.catalogMu.Lock()
	defer h.catalogMu.Unlock()
	entry, ok := h.catalogCache[key]
	if !ok || !h.now().Before(entry.expiresAt) {
		delete(h.catalogCache, key)
		return nil, false, false
	}
	items := make([]catalogTitle, len(entry.items))
	copy(items, entry.items)
	return items, entry.hasMore, true
}

func (h *Handler) catalogCacheGetTitle(key string) (catalogTitle, bool) {
	h.catalogMu.Lock()
	defer h.catalogMu.Unlock()
	entry, ok := h.catalogCache[key]
	if !ok || entry.item == nil || !h.now().Before(entry.expiresAt) {
		delete(h.catalogCache, key)
		return catalogTitle{}, false
	}
	return *entry.item, true
}

func (h *Handler) catalogCachePut(key string, items []catalogTitle, hasMore bool, ttl time.Duration) {
	h.catalogMu.Lock()
	defer h.catalogMu.Unlock()
	h.pruneCatalogCacheLocked()
	if len(h.catalogCache) >= catalogCacheMax {
		for oldestKey := range h.catalogCache {
			delete(h.catalogCache, oldestKey)
			break
		}
	}
	if h.catalogCache == nil {
		h.catalogCache = make(map[string]catalogCacheEntry)
	}
	copyItems := make([]catalogTitle, len(items))
	copy(copyItems, items)
	h.catalogCache[key] = catalogCacheEntry{items: copyItems, hasMore: hasMore, expiresAt: h.now().Add(ttl)}
}

func (h *Handler) catalogCachePutTitle(key string, item catalogTitle, ttl time.Duration) {
	h.catalogMu.Lock()
	defer h.catalogMu.Unlock()
	if h.catalogCache == nil {
		h.catalogCache = make(map[string]catalogCacheEntry)
	}
	h.pruneCatalogCacheLocked()
	if len(h.catalogCache) >= catalogCacheMax {
		for oldestKey := range h.catalogCache {
			delete(h.catalogCache, oldestKey)
			break
		}
	}
	h.catalogCache[key] = catalogCacheEntry{item: &item, expiresAt: h.now().Add(ttl)}
}

func (h *Handler) pruneCatalogCacheLocked() {
	for key, entry := range h.catalogCache {
		if !h.now().Before(entry.expiresAt) {
			delete(h.catalogCache, key)
		}
	}
}

type providerCatalogRecord struct {
	Title  string  `json:"title"`
	Year   *int    `json:"year"`
	Poster *string `json:"poster"`
	URL    *string `json:"url"`
	Type   string  `json:"endpoint_type"`
	IDs    struct {
		SimklID int64 `json:"simkl_id"`
		Simkl   int64 `json:"simkl"`
	} `json:"ids"`
}

// Detail metadata is decoded separately from the required catalog identity so
// malformed optional fields cannot make an otherwise valid title unavailable.
type providerTitleDetailRecord struct {
	providerCatalogRecord
	Overview      json.RawMessage `json:"overview"`
	Genres        json.RawMessage `json:"genres"`
	Runtime       json.RawMessage `json:"runtime"`
	Ratings       json.RawMessage `json:"ratings"`
	TotalEpisodes json.RawMessage `json:"total_episodes"`
}

func (record providerTitleDetailRecord) metadata() catalogTitle {
	var result catalogTitle
	var overview string
	if json.Unmarshal(record.Overview, &overview) == nil && strings.TrimSpace(overview) != "" {
		result.Overview = &overview
	}
	var genres []string
	if json.Unmarshal(record.Genres, &genres) == nil {
		for _, genre := range genres {
			if genre = strings.TrimSpace(genre); genre != "" {
				result.Genres = append(result.Genres, genre)
			}
		}
	}
	var runtime int
	if json.Unmarshal(record.Runtime, &runtime) == nil && runtime > 0 {
		result.Runtime = &runtime
	}
	var episodes int
	if json.Unmarshal(record.TotalEpisodes, &episodes) == nil && episodes > 0 {
		result.Episodes = &episodes
	}
	var ratings struct {
		Simkl struct {
			Rating *float64 `json:"rating"`
		} `json:"simkl"`
	}
	if json.Unmarshal(record.Ratings, &ratings) == nil {
		if rating := ratings.Simkl.Rating; rating != nil && *rating >= 0 && *rating <= 10 {
			result.Rating = rating
		}
	}
	return result
}

func (p *provider) searchTitles(ctx context.Context, bearer, mediaType, query string, page, limit int) ([]catalogTitle, bool, error) {
	providerType := mediaType
	if providerType == "show" {
		providerType = "tv"
	}
	values := url.Values{"q": {query}, "page": {strconv.Itoa(page)}, "limit": {strconv.Itoa(limit)}, "extended": {"full"}, "client_id": {p.clientID}}
	var records []providerCatalogRecord
	headers, err := p.getAPIJSON(ctx, "/search/"+providerType, values, bearer, &records)
	if err != nil {
		return nil, false, err
	}
	items := make([]catalogTitle, 0, len(records))
	for _, record := range records {
		typ := map[string]string{"movies": "movie", "tv": "show", "anime": "anime"}[record.Type]
		if typ == "" || (mediaType != "all" && typ != mediaType) || record.IDs.SimklID <= 0 || strings.TrimSpace(record.Title) == "" {
			return nil, false, errors.New("SIMKL search response is invalid")
		}
		items = append(items, catalogTitle{ID: strconv.FormatInt(record.IDs.SimklID, 10), Type: typ, Title: record.Title, Year: record.Year, Poster: normalizedCatalogPoster(record.Poster), URL: record.URL})
	}
	hasMore := len(items) == limit
	if pageCount, parseErr := strconv.Atoi(headers.Get("X-Pagination-Page-Count")); parseErr == nil && pageCount >= 0 {
		hasMore = page < pageCount
	}
	return items, hasMore, nil
}

func (p *provider) titleDetails(ctx context.Context, bearer, mediaType, id string) (catalogTitle, error) {
	endpoint := map[string]string{"movie": "/movies/", "show": "/tv/", "anime": "/anime/"}[mediaType] + id
	var record providerTitleDetailRecord
	if _, err := p.getAPIJSON(ctx, endpoint, url.Values{"extended": {"full"}, "client_id": {p.clientID}}, bearer, &record); err != nil {
		return catalogTitle{}, err
	}
	if record.IDs.Simkl <= 0 || strconv.FormatInt(record.IDs.Simkl, 10) != id || record.Title == "" {
		return catalogTitle{}, errors.New("SIMKL detail response is invalid")
	}
	title := catalogTitle{ID: id, Type: mediaType, Title: record.Title, Year: record.Year, Poster: normalizedCatalogPoster(record.Poster), URL: record.URL}
	metadata := record.metadata()
	title.Overview, title.Genres, title.Runtime, title.Rating, title.Episodes = metadata.Overview, metadata.Genres, metadata.Runtime, metadata.Rating, metadata.Episodes
	return title, nil
}
