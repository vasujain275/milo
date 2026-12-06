package auth

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type libraryItem struct {
	ID                 string     `json:"id"`
	Type               string     `json:"type"`
	Title              string     `json:"title"`
	Status             string     `json:"status"`
	Poster             *string    `json:"poster"`
	LastWatchedAt      *time.Time `json:"-"`
	UserRatedAt        *time.Time `json:"-"`
	NextWatchMarker    *string    `json:"-"`
	NextWatchState     string     `json:"-"`
	NextWatchTitle     *string    `json:"-"`
	NextWatchSeason    *int       `json:"-"`
	NextWatchNumber    *int       `json:"-"`
	NextWatchNumbering *string    `json:"-"`
	NextWatchAirDate   *string    `json:"-"`
	UserRating         *int       `json:"-"`
	ratingPresent      bool
}

type librarySnapshot struct {
	Items         []libraryItem `json:"items"`
	LastSuccessAt *time.Time    `json:"last_success_at"`
	LastAttemptAt *time.Time    `json:"last_attempt_at"`
	RetryAt       *time.Time    `json:"retry_at"`
	AutoRefreshAt *time.Time    `json:"auto_refresh_at"`
}

type libraryActivities map[string]json.RawMessage

const (
	maxLibraryItemsPerRequest = 20000
	maxLibraryIDsPerRequest   = 60000
	maxLibraryItemsPerSync    = 100000
	maxLibraryIDsPerSync      = 300000
)

func (h *Handler) Library(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	tx, userID, _, _, err := h.beginCachedLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	snapshot, err := readLibrarySnapshot(ctx, tx, userID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "library_unavailable")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "library_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}

func (h *Handler) RefreshLibrary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	automatic := r.URL.Query().Get("automatic") == "true"
	var tx *sql.Tx
	var userID int64
	var role, accessToken string
	var err error
	if automatic {
		tx, userID, role, _, err = h.beginCachedLibrarySession(r)
		if err != nil {
			h.writeLibraryAuthError(w, err)
			return
		}
	} else {
		tx, userID, role, accessToken, err = h.beginLibrarySession(r)
		if err != nil {
			h.writeLibraryAuthError(w, err)
			return
		}
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT INTO public.simkl_library_sync(simkl_user_id) VALUES($1) ON CONFLICT DO NOTHING`, userID); err != nil {
		writeError(w, http.StatusServiceUnavailable, "library_unavailable")
		return
	}
	var cursor sql.NullTime
	var retry sql.NullTime
	var projectionDirty bool
	var success, lastAttempt sql.NullTime
	var accountTier string
	var ratingsProjectedAt sql.NullTime
	err = tx.QueryRowContext(ctx, `SELECT activity_cursor,retry_at,projection_dirty,last_success_at,last_attempt_at,account_tier,ratings_projected_at FROM public.simkl_library_sync WHERE simkl_user_id=$1 FOR UPDATE`, userID).Scan(&cursor, &retry, &projectionDirty, &success, &lastAttempt, &accountTier, &ratingsProjectedAt)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "library_unavailable")
		return
	}
	storedCursor := cursor
	now := h.now().UTC()
	if automatic {
		eligible := libraryAutomaticEligible(success, lastAttempt, retry, projectionDirty, accountTier, now)
		if !eligible {
			snapshot, readErr := readLibrarySnapshot(ctx, tx, userID)
			if readErr != nil {
				writeError(w, http.StatusServiceUnavailable, "library_unavailable")
				return
			}
			if err := tx.Commit(); err != nil {
				writeError(w, http.StatusServiceUnavailable, "library_unavailable")
				return
			}
			if retry.Valid && retry.Time.After(now) {
				w.Header().Set("Retry-After", strconv.Itoa(max(1, int(retry.Time.Sub(now).Seconds()))))
				writeJSON(w, http.StatusTooManyRequests, snapshot)
				return
			}
			writeJSON(w, http.StatusOK, snapshot)
			return
		}
	}
	if projectionDirty || !ratingsProjectedAt.Valid {
		// A verified episode write can land after the activity snapshot. Force the
		// next bounded library reconciliation to start from the full snapshot.
		cursor.Valid = false
	}
	if retry.Valid && retry.Time.After(now) {
		if _, err := tx.ExecContext(ctx, `UPDATE public.simkl_library_sync SET last_attempt_at=$2,updated_at=$2 WHERE simkl_user_id=$1`, userID, now); err != nil {
			writeError(w, http.StatusServiceUnavailable, "library_unavailable")
			return
		}
		snapshot, readErr := readLibrarySnapshot(ctx, tx, userID)
		if readErr != nil {
			writeError(w, http.StatusServiceUnavailable, "library_unavailable")
			return
		}
		if err := tx.Commit(); err != nil {
			writeError(w, http.StatusServiceUnavailable, "library_unavailable")
			return
		}
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(retry.Time.Sub(now).Seconds()))))
		writeJSON(w, http.StatusTooManyRequests, snapshot)
		return
	}
	if _, err := tx.ExecContext(ctx, `UPDATE public.simkl_library_sync SET last_attempt_at=$2,retry_at=NULL,updated_at=$2 WHERE simkl_user_id=$1`, userID, now); err != nil {
		writeError(w, http.StatusServiceUnavailable, "library_unavailable")
		return
	}
	var headers http.Header
	var fetchErr error
	if automatic {
		accessToken, fetchErr = h.automaticLibraryAccessToken(ctx, tx, userID, role)
		if isProviderUnauthorized(fetchErr) {
			invalidateErr := h.invalidateAutomaticLibrarySession(ctx, tx, userID, role)
			if errors.Is(invalidateErr, errSessionInvalid) {
				h.writeLibraryAuthError(w, invalidateErr)
			} else {
				writeError(w, http.StatusServiceUnavailable, "library_unavailable")
			}
			return
		}
	}
	var activities libraryActivities
	if fetchErr == nil {
		activities, headers, fetchErr = h.provider.getActivities(ctx, accessToken)
	}
	if fetchErr == nil {
		var newCursor *time.Time
		newCursor, fetchErr = activityCursor(activities)
		if fetchErr == nil {
			var updates []libraryItem
			var removals map[string][]int64
			fullSnapshot := !cursor.Valid || !ratingsProjectedAt.Valid || projectionDirty
			if fullSnapshot || (newCursor != nil && newCursor.After(cursor.Time)) {
				updates, removals, headers, fetchErr = h.fetchLibraryDelta(ctx, accessToken, cursor, newCursor, activities)
			}
			var ratingUpdates []libraryItem
			if fetchErr == nil && !fullSnapshot && cursor.Valid && newCursor != nil {
				var changed bool
				changed, fetchErr = ratingActivityChanged(activities, cursor.Time, *newCursor)
				if fetchErr == nil && changed {
					ratingUpdates, headers, fetchErr = h.fetchLibraryRatings(ctx, accessToken, cursor.Time)
				}
			}
			if fetchErr == nil {
				var cursorValue any
				if newCursor != nil {
					cursorValue = *newCursor
				} else if storedCursor.Valid {
					cursorValue = storedCursor.Time
				}
				if _, fetchErr = tx.ExecContext(ctx, `SAVEPOINT library_projection`); fetchErr == nil {
					fetchErr = applyLibraryDelta(ctx, tx, userID, updates, removals)
					if fetchErr == nil {
						fetchErr = applyLibraryRatings(ctx, tx, userID, ratingUpdates)
					}
					if fetchErr == nil {
						if !fullSnapshot && cursor.Valid && newCursor != nil {
							// Cursor fences prevent an old event repeated by a later delta
							// from being attributed after its original card expires.
							ratingOutcomes := append(append([]libraryItem(nil), ratingUpdates...), updates...)
							fetchErr = applyRecommendationOutcomes(ctx, tx, userID, updates, ratingOutcomes, ratingUpdates, cursor.Time, *newCursor)
						}
					}
					if fetchErr == nil {
						_, fetchErr = tx.ExecContext(ctx, `UPDATE public.simkl_library_sync SET activity_cursor=$2,ratings_projected_at=COALESCE(ratings_projected_at,CASE WHEN $4::boolean THEN $3::timestamptz ELSE NULL::timestamptz END),last_success_at=$3,last_attempt_at=$3,retry_at=NULL,projection_dirty=false,updated_at=$3 WHERE simkl_user_id=$1`, userID, cursorValue, now, fullSnapshot)
					}
					if fetchErr != nil {
						_, _ = tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT library_projection`)
					}
					_, _ = tx.ExecContext(ctx, `RELEASE SAVEPOINT library_projection`)
				}
			}
		}
	}
	if fetchErr != nil {
		if errors.Is(fetchErr, errSessionInvalid) {
			h.writeLibraryAuthError(w, fetchErr)
			return
		}
		if isProviderUnauthorized(fetchErr) {
			invalidateErr := h.invalidateAutomaticLibrarySession(ctx, tx, userID, role)
			if errors.Is(invalidateErr, errSessionInvalid) {
				h.writeLibraryAuthError(w, invalidateErr)
			} else {
				writeError(w, http.StatusServiceUnavailable, "library_unavailable")
			}
			return
		}
		snapshot, readErr := readLibrarySnapshot(ctx, tx, userID)
		if readErr != nil {
			writeError(w, http.StatusServiceUnavailable, "library_unavailable")
			return
		}
		status, retryAt := classifyLibraryError(fetchErr, headers, now)
		if retryAt != nil {
			if _, err := tx.ExecContext(ctx, `UPDATE public.simkl_library_sync SET retry_at=$2 WHERE simkl_user_id=$1`, userID, *retryAt); err != nil {
				writeError(w, http.StatusServiceUnavailable, "library_unavailable")
				return
			}
			snapshot.RetryAt = retryAt
		}
		if err := tx.Commit(); err != nil {
			writeError(w, http.StatusServiceUnavailable, "library_unavailable")
			return
		}
		if status == http.StatusTooManyRequests {
			retryHeader := headers.Get("Retry-After")
			if retryHeader == "" && retryAt != nil {
				retryHeader = strconv.Itoa(max(1, int(retryAt.Sub(now).Seconds())))
			}
			w.Header().Set("Retry-After", retryHeader)
			writeJSON(w, status, snapshot)
		} else {
			if retryAt != nil {
				retryHeader := headers.Get("Retry-After")
				if retryHeader == "" {
					retryHeader = strconv.Itoa(max(1, int(retryAt.Sub(now).Seconds())))
				}
				w.Header().Set("Retry-After", retryHeader)
			}
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "library_unavailable", "snapshot": snapshot})
		}
		return
	}
	snapshot, err := readLibrarySnapshot(ctx, tx, userID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "library_unavailable")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "library_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}

func (h *Handler) automaticLibraryAccessToken(ctx context.Context, tx *sql.Tx, userID int64, role string) (string, error) {
	var accessCipher, refreshCipher string
	var accessExpiry time.Time
	if role == "admin" {
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(access_token_ciphertext,''),COALESCE(refresh_token_ciphertext,''),COALESCE(access_expires_at,now()) FROM public.simkl_admin WHERE singleton`).Scan(&accessCipher, &refreshCipher, &accessExpiry); err != nil {
			return "", err
		}
	} else if err := tx.QueryRowContext(ctx, `SELECT COALESCE(access_token_ciphertext,''),COALESCE(refresh_token_ciphertext,''),COALESCE(access_expires_at,now()) FROM public.simkl_members WHERE simkl_user_id=$1 AND status='active'`, userID).Scan(&accessCipher, &refreshCipher, &accessExpiry); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", errSessionInvalid
		}
		return "", err
	}
	accessToken, err := h.crypt.Decrypt(accessCipher)
	if err != nil {
		return "", err
	}
	if accessExpiry.After(h.now().Add(2 * time.Minute)) {
		return accessToken, nil
	}
	refreshToken, err := h.crypt.Decrypt(refreshCipher)
	if err != nil {
		return "", err
	}
	newToken, err := h.provider.refresh(ctx, refreshToken)
	if err != nil {
		if isProviderUnauthorized(err) {
			return "", h.invalidateAutomaticLibrarySession(ctx, tx, userID, role)
		}
		return "", err
	}
	newAccess, _, err := h.crypt.Encrypt(newToken.AccessToken)
	if err != nil {
		return "", err
	}
	newRefresh, _, err := h.crypt.Encrypt(newToken.RefreshToken)
	if err != nil {
		return "", err
	}
	expires := h.now().Add(time.Duration(newToken.ExpiresIn) * time.Second)
	if role == "admin" {
		_, err = tx.ExecContext(ctx, `UPDATE public.simkl_admin SET access_token_ciphertext=$1,refresh_token_ciphertext=$2,access_expires_at=$3,updated_at=now() WHERE singleton`, newAccess, newRefresh, expires)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE public.simkl_members SET access_token_ciphertext=$2,refresh_token_ciphertext=$3,access_expires_at=$4,updated_at=now() WHERE simkl_user_id=$1 AND status='active'`, userID, newAccess, newRefresh, expires)
	}
	return newToken.AccessToken, err
}

func (h *Handler) invalidateAutomaticLibrarySession(ctx context.Context, tx *sql.Tx, userID int64, role string) error {
	if role != "admin" {
		return h.invalidateMemberTx(ctx, tx, userID)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM public.milo_sessions`); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return errSessionInvalid
}

func libraryAutomaticEligible(success, attempt, retry sql.NullTime, dirty bool, tier string, now time.Time) bool {
	if retry.Valid && retry.Time.After(now) {
		return false
	}
	if !success.Valid {
		// A foreground visit may make one initial import. Persisted attempts
		// suppress another one until the normal tier cadence has elapsed.
		if !attempt.Valid {
			return true
		}
		return !libraryAutoRefreshAt(success, attempt, tier).After(now)
	}
	if dirty {
		return true
	}
	return !libraryAutoRefreshAt(success, attempt, tier).After(now)
}

func libraryAutoRefreshAt(success, attempt sql.NullTime, tier string) *time.Time {
	var base time.Time
	if success.Valid {
		base = success.Time
	} else if attempt.Valid {
		// A failed first import has no success timestamp, but clients still need
		// the next eligible automatic attempt to avoid retrying on every visit.
		base = attempt.Time
	} else {
		return nil
	}
	if success.Valid && attempt.Valid && attempt.Time.After(base) {
		base = attempt.Time
	}
	interval := 30 * time.Minute
	switch strings.ToLower(strings.TrimSpace(tier)) {
	case "pro":
		interval = 15 * time.Minute
	case "vip":
		interval = 5 * time.Minute
	case "free", "", "unknown":
		interval = 30 * time.Minute
	}
	value := base.UTC().Add(interval)
	return &value
}

// beginLibrarySession validates the provider grant, then locks the owning account
// before its Milo session. Those locks remain held through the projection write,
// so a member revoke cannot commit while an import is in flight.
func (h *Handler) beginLibrarySession(r *http.Request) (*sql.Tx, int64, string, string, error) {
	return h.beginLibrarySessionMode(r, true)
}

func (h *Handler) beginCachedLibrarySession(r *http.Request) (*sql.Tx, int64, string, string, error) {
	return h.beginLibrarySessionMode(r, false)
}

func (h *Handler) beginLibrarySessionMode(r *http.Request, validateProvider bool) (*sql.Tx, int64, string, string, error) {
	ctx := r.Context()
	tokenHash, err := librarySessionHash(r)
	if err != nil {
		return nil, 0, "", "", err
	}
	var userID int64
	var role string
	err = h.db.QueryRowContext(ctx, `SELECT s.simkl_user_id,CASE WHEN EXISTS(SELECT 1 FROM public.simkl_admin a WHERE a.simkl_user_id=s.simkl_user_id) THEN 'admin' ELSE 'member' END FROM public.milo_sessions s WHERE s.token_hash=$1 AND s.revoked_at IS NULL AND s.expires_at>now() AND (EXISTS(SELECT 1 FROM public.simkl_admin a WHERE a.simkl_user_id=s.simkl_user_id) OR EXISTS(SELECT 1 FROM public.simkl_members m WHERE m.simkl_user_id=s.simkl_user_id AND m.status='active'))`, tokenHash).Scan(&userID, &role)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, "", "", errSessionInvalid
	}
	if err != nil {
		return nil, 0, "", "", err
	}
	if validateProvider {
		if role == "admin" {
			err = h.validateProviderSession(ctx, tokenHash)
		} else {
			err = h.validateMemberProviderSession(ctx, tokenHash)
		}
		if err != nil {
			return nil, 0, "", "", err
		}
	}
	tx, err := h.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, 0, "", "", err
	}
	rollback := func(e error) (*sql.Tx, int64, string, string, error) { _ = tx.Rollback(); return nil, 0, "", "", e }
	var lockedUser int64
	var accessCipher string
	if role == "admin" && validateProvider {
		err = tx.QueryRowContext(ctx, `SELECT simkl_user_id,access_token_ciphertext FROM public.simkl_admin WHERE singleton FOR UPDATE`).Scan(&lockedUser, &accessCipher)
	} else if role == "admin" {
		err = tx.QueryRowContext(ctx, `SELECT simkl_user_id FROM public.simkl_admin WHERE singleton FOR UPDATE`).Scan(&lockedUser)
	} else if validateProvider {
		var status string
		err = tx.QueryRowContext(ctx, `SELECT simkl_user_id,status,COALESCE(access_token_ciphertext,'') FROM public.simkl_members WHERE simkl_user_id=$1 FOR UPDATE`, userID).Scan(&lockedUser, &status, &accessCipher)
		if err == nil && status != "active" {
			err = errSessionInvalid
		}
	} else {
		var status string
		err = tx.QueryRowContext(ctx, `SELECT simkl_user_id,status FROM public.simkl_members WHERE simkl_user_id=$1 FOR UPDATE`, userID).Scan(&lockedUser, &status)
		if err == nil && status != "active" {
			err = errSessionInvalid
		}
	}
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, errSessionInvalid) {
		return rollback(errSessionInvalid)
	}
	if err != nil {
		return rollback(err)
	}
	var sessionUser int64
	var expiry time.Time
	err = tx.QueryRowContext(ctx, `SELECT simkl_user_id,expires_at FROM public.milo_sessions WHERE token_hash=$1 AND revoked_at IS NULL FOR UPDATE`, tokenHash).Scan(&sessionUser, &expiry)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (!h.now().Before(expiry) || sessionUser != userID || lockedUser != userID)) {
		return rollback(errSessionInvalid)
	}
	if err != nil {
		return rollback(err)
	}
	if validateProvider {
		access, err := h.crypt.Decrypt(accessCipher)
		if err != nil {
			return rollback(err)
		}
		return tx, userID, role, access, nil
	}
	return tx, userID, role, "", nil
}

func (h *Handler) writeLibraryAuthError(w http.ResponseWriter, err error) {
	if errors.Is(err, errSessionInvalid) {
		writeError(w, http.StatusUnauthorized, "session_invalid")
		return
	}
	writeError(w, http.StatusServiceUnavailable, "library_unavailable")
}

func readLibrarySnapshot(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, userID int64) (librarySnapshot, error) {
	snapshot := librarySnapshot{Items: make([]libraryItem, 0)}
	var success, attempt, retry sql.NullTime
	var accountTier string
	if err := q.QueryRowContext(ctx, `SELECT last_success_at,last_attempt_at,retry_at,account_tier FROM public.simkl_library_sync WHERE simkl_user_id=$1`, userID).Scan(&success, &attempt, &retry, &accountTier); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return snapshot, err
	}
	if success.Valid {
		t := success.Time.UTC()
		snapshot.LastSuccessAt = &t
	}
	if attempt.Valid {
		t := attempt.Time.UTC()
		snapshot.LastAttemptAt = &t
	}
	if retry.Valid {
		t := retry.Time.UTC()
		snapshot.RetryAt = &t
	}
	snapshot.AutoRefreshAt = libraryAutoRefreshAt(success, attempt, accountTier)
	rows, err := q.QueryContext(ctx, `SELECT simkl_item_id,media_type,title,status,poster_url,last_watched_at,next_watch_marker,next_watch_state,next_watch_title,next_watch_season,next_watch_number,next_watch_numbering,next_watch_air_date,user_rating FROM public.simkl_library_items WHERE simkl_user_id=$1 ORDER BY media_type,simkl_item_id`, userID)
	if err != nil {
		return snapshot, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var item libraryItem
		var marker, episodeTitle, numbering, airDate sql.NullString
		var season, number, rating sql.NullInt64
		if err := rows.Scan(&id, &item.Type, &item.Title, &item.Status, &item.Poster, &item.LastWatchedAt, &marker, &item.NextWatchState, &episodeTitle, &season, &number, &numbering, &airDate, &rating); err != nil {
			return snapshot, err
		}
		item.ID = strconv.FormatInt(id, 10)
		if marker.Valid {
			item.NextWatchMarker = &marker.String
		}
		if episodeTitle.Valid {
			item.NextWatchTitle = &episodeTitle.String
		}
		if season.Valid {
			value := int(season.Int64)
			item.NextWatchSeason = &value
		}
		if number.Valid {
			value := int(number.Int64)
			item.NextWatchNumber = &value
		}
		if numbering.Valid {
			item.NextWatchNumbering = &numbering.String
		}
		if airDate.Valid {
			item.NextWatchAirDate = &airDate.String
		}
		if rating.Valid {
			value := int(rating.Int64)
			item.UserRating = &value
		}
		snapshot.Items = append(snapshot.Items, item)
	}
	return snapshot, rows.Err()
}

func (h *Handler) fetchLibraryDelta(ctx context.Context, access string, oldCursor sql.NullTime, newCursor *time.Time, activities libraryActivities) ([]libraryItem, map[string][]int64, http.Header, error) {
	updates := make([]libraryItem, 0)
	removals := make(map[string][]int64)
	var last http.Header
	dateFrom := ""
	if oldCursor.Valid {
		dateFrom = oldCursor.Time.UTC().Format(time.RFC3339Nano)
	}
	for _, media := range []string{"shows", "movies", "anime"} {
		query := url.Values{}
		if media != "movies" {
			query.Set("next_watch_info", "yes")
		}
		if dateFrom != "" {
			query.Set("date_from", dateFrom)
		}
		rows, headers, err := h.provider.getLibraryItems(ctx, access, media, query)
		last = headers
		if err != nil {
			return nil, nil, last, err
		}
		updates = append(updates, rows...)
		if len(updates) > maxLibraryItemsPerSync {
			return nil, nil, last, errors.New("SIMKL sync exceeds supported item limit")
		}
		changed := false
		if newCursor != nil {
			changed, err = removalChanged(activities, media, oldCursor, *newCursor)
			if err != nil {
				return nil, nil, last, err
			}
		}
		if changed {
			ids, headers, err := h.provider.getLibraryIDs(ctx, access, media)
			last = headers
			if err != nil {
				return nil, nil, last, err
			}
			removals[mediaSingular(media)] = ids
			totalIDs := 0
			for _, existing := range removals {
				totalIDs += len(existing)
			}
			if totalIDs > maxLibraryIDsPerSync {
				return nil, nil, last, errors.New("SIMKL sync exceeds supported ID limit")
			}
		}
	}
	return updates, removals, last, nil
}

func activityCursor(activities libraryActivities) (*time.Time, error) {
	if len(activities["all"]) == 0 {
		return nil, errors.New("SIMKL activities lacks all timestamp")
	}
	var raw *string
	if err := json.Unmarshal(activities["all"], &raw); err != nil {
		return nil, errors.New("SIMKL activities lacks all timestamp")
	}
	if raw == nil {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339Nano, *raw)
	if err != nil {
		return nil, errors.New("SIMKL activities has invalid all timestamp")
	}
	t = t.UTC()
	return &t, nil
}

func ratingActivityChanged(activities libraryActivities, oldCursor, newCursor time.Time) (bool, error) {
	changed := false
	for _, key := range []string{"movies", "tv_shows", "anime"} {
		var fields map[string]string
		if raw := activities[key]; len(raw) > 0 {
			if err := json.Unmarshal(raw, &fields); err != nil {
				return false, errors.New("SIMKL activities has invalid rating timestamp")
			}
		}
		stamp := fields["rated_at"]
		if stamp == "" {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, stamp)
		if err != nil {
			return false, errors.New("SIMKL activities has invalid rating timestamp")
		}
		if at.After(oldCursor) && !at.After(newCursor) {
			changed = true
		}
	}
	return changed, nil
}

func removalChanged(activities libraryActivities, media string, oldCursor sql.NullTime, newCursor time.Time) (bool, error) {
	key := media
	if media == "shows" {
		key = "tv_shows"
	}
	var fields map[string]string
	if raw := activities[key]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &fields); err != nil {
			return false, err
		}
	}
	stamp := fields["removed_from_list"]
	if stamp == "" {
		return false, nil
	}
	t, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil {
		return false, errors.New("SIMKL activities has invalid removal timestamp")
	}
	return !oldCursor.Valid || (t.After(oldCursor.Time) && !t.After(newCursor)), nil
}

func applyLibraryDelta(ctx context.Context, tx *sql.Tx, userID int64, updates []libraryItem, removals map[string][]int64) error {
	for _, item := range updates {
		id, err := strconv.ParseInt(item.ID, 10, 64)
		if err != nil || id <= 0 {
			return errors.New("SIMKL library item has invalid id")
		}
		if item.Type == "" || item.Title == "" || item.Status == "" {
			return errors.New("SIMKL library item is incomplete")
		}
		if item.NextWatchState == "" {
			item.NextWatchState = "unsupported"
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO public.simkl_library_items(simkl_user_id,media_type,simkl_item_id,title,status,poster_url,last_watched_at,next_watch_marker,next_watch_state,next_watch_title,next_watch_season,next_watch_number,next_watch_numbering,next_watch_air_date,user_rating) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,CASE WHEN $15::boolean THEN $16::smallint ELSE NULL END) ON CONFLICT(simkl_user_id,media_type,simkl_item_id) DO UPDATE SET title=EXCLUDED.title,status=EXCLUDED.status,poster_url=COALESCE(EXCLUDED.poster_url,simkl_library_items.poster_url),last_watched_at=EXCLUDED.last_watched_at,next_watch_marker=EXCLUDED.next_watch_marker,next_watch_state=EXCLUDED.next_watch_state,next_watch_title=EXCLUDED.next_watch_title,next_watch_season=EXCLUDED.next_watch_season,next_watch_number=EXCLUDED.next_watch_number,next_watch_numbering=EXCLUDED.next_watch_numbering,next_watch_air_date=EXCLUDED.next_watch_air_date,user_rating=CASE WHEN $15::boolean THEN EXCLUDED.user_rating ELSE simkl_library_items.user_rating END,updated_at=now()`, userID, item.Type, id, item.Title, item.Status, item.Poster, item.LastWatchedAt, item.NextWatchMarker, item.NextWatchState, item.NextWatchTitle, item.NextWatchSeason, item.NextWatchNumber, item.NextWatchNumbering, item.NextWatchAirDate, item.ratingPresent, item.UserRating); err != nil {
			return err
		}
	}
	for media, ids := range removals {
		if _, err := tx.ExecContext(ctx, `DELETE FROM public.simkl_recommendation_outcomes WHERE simkl_user_id=$1 AND media_type=$2 AND outcome_kind='rating' AND NOT(simkl_item_id=ANY($3::bigint[]))`, userID, media, ids); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM public.simkl_library_items WHERE simkl_user_id=$1 AND media_type=$2 AND NOT(simkl_item_id=ANY($3::bigint[]))`, userID, media, ids); err != nil {
			return err
		}
	}
	return nil
}

func (h *Handler) fetchLibraryRatings(ctx context.Context, access string, cursor time.Time) ([]libraryItem, http.Header, error) {
	query := url.Values{"date_from": {cursor.UTC().Format(time.RFC3339Nano)}}
	var rawBuckets map[string]json.RawMessage
	headers, err := h.provider.getAPIJSON(ctx, "/sync/ratings", query, access, &rawBuckets)
	if err != nil {
		return nil, headers, err
	}
	mediaTypes := []string{"movies", "shows", "anime"}
	if len(rawBuckets) != len(mediaTypes) {
		return nil, headers, errors.New("SIMKL ratings response has unexpected media buckets")
	}
	items := make([]libraryItem, 0)
	for _, media := range mediaTypes {
		bucket, exists := rawBuckets[media]
		if !exists || len(bucket) == 0 || bucket[0] != '[' {
			return nil, headers, errors.New("SIMKL ratings response has unexpected media bucket")
		}
		var rows []json.RawMessage
		if err := json.Unmarshal(bucket, &rows); err != nil {
			return nil, headers, errors.New("SIMKL ratings response has malformed media bucket")
		}
		for _, raw := range rows {
			item, err := decodeLibraryItem(raw, media)
			if err != nil {
				return nil, headers, err
			}
			if !item.ratingPresent || item.Title == "" || item.Status == "" {
				return nil, headers, errors.New("SIMKL rating row is incomplete")
			}
			items = append(items, item)
			if len(items) > maxLibraryItemsPerSync {
				return nil, headers, errors.New("SIMKL ratings exceed supported item limit")
			}
		}
	}
	return items, headers, nil
}

func applyLibraryRatings(ctx context.Context, tx *sql.Tx, userID int64, updates []libraryItem) error {
	for _, item := range updates {
		id, err := strconv.ParseInt(item.ID, 10, 64)
		if err != nil || id <= 0 || !item.ratingPresent {
			return errors.New("SIMKL rating item has invalid identity or rating")
		}
		if _, err := tx.ExecContext(ctx, `UPDATE public.simkl_library_items SET user_rating=$4,updated_at=now() WHERE simkl_user_id=$1 AND media_type=$2 AND simkl_item_id=$3`, userID, item.Type, id, item.UserRating); err != nil {
			return err
		}
	}
	return nil
}

func classifyLibraryError(err error, headers http.Header, now time.Time) (int, *time.Time) {
	var providerErr providerHTTPError
	if errors.As(err, &providerErr) && isRetryableProviderStatus(providerErr.status) {
		delay := parseRetryAfter(headers.Get("Retry-After"), now)
		t := now.Add(delay).UTC()
		if providerErr.status == http.StatusTooManyRequests {
			return http.StatusTooManyRequests, &t
		}
		return http.StatusServiceUnavailable, &t
	}
	return http.StatusServiceUnavailable, nil
}

func isRetryableProviderStatus(status int) bool {
	return status == http.StatusTooManyRequests || status == http.StatusInternalServerError || status == http.StatusBadGateway || status == http.StatusServiceUnavailable
}

func parseRetryAfter(value string, now time.Time) time.Duration {
	if seconds, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && seconds > 0 {
		if seconds >= int(time.Hour/time.Second) {
			return time.Hour
		}
		return time.Duration(seconds) * time.Second
	}
	if t, err := http.ParseTime(value); err == nil && t.After(now) {
		return min(t.Sub(now), time.Hour)
	}
	return 30 * time.Second
}

func mediaSingular(media string) string {
	if media == "shows" {
		return "show"
	}
	if media == "movies" {
		return "movie"
	}
	return "anime"
}

func (p *provider) getActivities(ctx context.Context, bearer string) (libraryActivities, http.Header, error) {
	result := make(libraryActivities)
	query := url.Values{}
	header, err := p.getAPIJSON(ctx, "/sync/activities", query, bearer, &result)
	return result, header, err
}

func (p *provider) getLibraryItems(ctx context.Context, bearer, media string, query url.Values) ([]libraryItem, http.Header, error) {
	items, header, err := p.getLibraryItemsRequest(ctx, bearer, media, query)
	if !isMaxItemsError(err) {
		return items, header, err
	}
	items = make([]libraryItem, 0)
	for _, status := range libraryStatuses(media) {
		rows, statusHeader, statusErr := p.getLibraryItemsRequest(ctx, bearer, media+"/"+status, query)
		header = statusHeader
		if statusErr != nil {
			return nil, header, statusErr
		}
		if len(items)+len(rows) > maxLibraryItemsPerSync {
			return nil, header, errors.New("SIMKL library exceeds supported item limit")
		}
		items = append(items, rows...)
	}
	return items, header, nil
}

func (p *provider) getLibraryItemsRequest(ctx context.Context, bearer, endpoint string, query url.Values) ([]libraryItem, http.Header, error) {
	var result map[string]json.RawMessage
	header, err := p.getAPIJSON(ctx, "/sync/all-items/"+endpoint, query, bearer, &result)
	if err != nil {
		return nil, header, err
	}
	media := strings.Split(endpoint, "/")[0]
	if result == nil {
		return nil, header, errors.New("SIMKL library response is invalid")
	}
	if len(result) == 0 {
		return []libraryItem{}, header, nil
	}
	for key := range result {
		if key != media {
			return nil, header, errors.New("SIMKL library response has an unexpected media bucket")
		}
	}
	field, ok := result[media]
	if !ok || len(field) == 0 || string(field) == "null" {
		return nil, header, errors.New("SIMKL library response omitted its media bucket")
	}
	var bucket []json.RawMessage
	if err := json.Unmarshal(field, &bucket); err != nil || bucket == nil {
		return nil, header, errors.New("SIMKL library media bucket is invalid")
	}
	if len(bucket) > maxLibraryItemsPerRequest {
		return nil, header, errors.New("SIMKL library response exceeds item limit")
	}
	items := make([]libraryItem, 0)
	for _, raw := range bucket {
		item, err := decodeLibraryItem(raw, media)
		if err != nil {
			return nil, header, err
		}
		items = append(items, item)
	}
	return items, header, nil
}

func (p *provider) getLibraryIDs(ctx context.Context, bearer, media string) ([]int64, http.Header, error) {
	query := url.Values{}
	query.Set("extended", "simkl_ids_only")
	ids, header, err := p.getLibraryIDsRequest(ctx, bearer, media, query)
	if !isMaxItemsError(err) {
		return ids, header, err
	}
	ids = make([]int64, 0)
	for _, status := range libraryStatuses(media) {
		rows, statusHeader, statusErr := p.getLibraryIDsRequest(ctx, bearer, media+"/"+status, query)
		header = statusHeader
		if statusErr != nil {
			return nil, header, statusErr
		}
		if len(ids)+len(rows) > maxLibraryIDsPerSync {
			return nil, header, errors.New("SIMKL library exceeds supported ID limit")
		}
		ids = append(ids, rows...)
	}
	return ids, header, nil
}

func (p *provider) getLibraryIDsRequest(ctx context.Context, bearer, endpoint string, query url.Values) ([]int64, http.Header, error) {
	var result map[string]json.RawMessage
	header, err := p.getAPIJSON(ctx, "/sync/all-items/"+endpoint, query, bearer, &result)
	if err != nil {
		return nil, header, err
	}
	media := strings.Split(endpoint, "/")[0]
	if result == nil {
		return nil, header, errors.New("SIMKL library ID response is invalid")
	}
	if len(result) == 0 {
		return []int64{}, header, nil
	}
	for key := range result {
		if key != media {
			return nil, header, errors.New("SIMKL library ID response has an unexpected media bucket")
		}
	}
	var bucket []json.RawMessage
	if err := json.Unmarshal(result[media], &bucket); err != nil || bucket == nil {
		return nil, header, errors.New("SIMKL library ID media bucket is invalid")
	}
	if len(bucket) > maxLibraryIDsPerRequest {
		return nil, header, errors.New("SIMKL library ID response exceeds item limit")
	}
	ids := make([]int64, 0, len(bucket))
	for _, raw := range bucket {
		item, err := decodeLibraryItem(raw, media)
		if err != nil {
			return nil, header, err
		}
		id, _ := strconv.ParseInt(item.ID, 10, 64)
		ids = append(ids, id)
	}
	return ids, header, nil
}

func libraryStatuses(media string) []string {
	if media == "movies" {
		return []string{"plantowatch", "completed", "dropped"}
	}
	return []string{"watching", "plantowatch", "hold", "completed", "dropped"}
}

func isMaxItemsError(err error) bool {
	var providerErr providerHTTPError
	return errors.As(err, &providerErr) && providerErr.status == http.StatusBadRequest && providerErr.code == "max_items"
}

func decodeLibraryItem(raw json.RawMessage, media string) (libraryItem, error) {
	var row map[string]json.RawMessage
	if err := json.Unmarshal(raw, &row); err != nil {
		return libraryItem{}, err
	}
	entityKey := "show"
	if media == "movies" {
		entityKey = "movie"
	}
	var entity struct {
		Title  string `json:"title"`
		Poster string `json:"poster"`
		IDs    struct {
			Simkl json.RawMessage `json:"simkl"`
		} `json:"ids"`
	}
	if err := json.Unmarshal(row[entityKey], &entity); err != nil {
		return libraryItem{}, err
	}
	var id int64
	if err := json.Unmarshal(entity.IDs.Simkl, &id); err != nil || id <= 0 {
		var textID string
		if err2 := json.Unmarshal(entity.IDs.Simkl, &textID); err2 != nil {
			return libraryItem{}, errors.New("SIMKL item has no numeric id")
		}
		parsed, err2 := strconv.ParseInt(textID, 10, 64)
		if err2 != nil || parsed <= 0 {
			return libraryItem{}, errors.New("SIMKL item has invalid id")
		}
		id = parsed
	}
	var status string
	_ = json.Unmarshal(row["status"], &status)
	kind := mediaSingular(media)
	if entity.Title == "" {
		// ID-only rows intentionally omit title; callers only use their identity.
		entity.Title = ""
	}
	item := libraryItem{ID: strconv.FormatInt(id, 10), Type: kind, Title: entity.Title, Status: status, Poster: simklPosterURL(entity.Poster), NextWatchState: "unsupported"}
	if rawRating, exists := row["user_rating"]; exists {
		item.ratingPresent = true
		if string(rawRating) != "null" {
			var rating int
			if err := json.Unmarshal(rawRating, &rating); err != nil || rating < 1 || rating > 10 {
				return libraryItem{}, errors.New("SIMKL item has invalid user_rating")
			}
			item.UserRating = &rating
		}
	}
	var lastWatched string
	if json.Unmarshal(row["last_watched_at"], &lastWatched) == nil {
		if parsed, err := time.Parse(time.RFC3339Nano, lastWatched); err == nil {
			parsed = parsed.UTC()
			item.LastWatchedAt = &parsed
		}
	}
	var userRatedAt string
	if json.Unmarshal(row["user_rated_at"], &userRatedAt) == nil && userRatedAt != "" {
		if parsed, err := time.Parse(time.RFC3339Nano, userRatedAt); err == nil {
			parsed = parsed.UTC()
			item.UserRatedAt = &parsed
		}
	}
	if media == "shows" || media == "anime" {
		if rawMarker, exists := row["next_to_watch"]; exists {
			if string(rawMarker) == "null" {
				if status == "watching" {
					item.NextWatchState = "no_eligible_episode"
				}
			} else {
				var marker string
				if json.Unmarshal(rawMarker, &marker) == nil && marker != "" {
					item.NextWatchMarker = &marker
					item.NextWatchState = "unsupported"
					if (media == "shows" || media == "anime") && status == "watching" {
						setVerifiedNextWatchInfo(&item, marker, row["next_to_watch_info"], media)
					}
				}
			}
		}
	}
	return item, nil
}

func simklPosterURL(key string) *string {
	if !discoveryPosterKey.MatchString(key) {
		return nil
	}
	value := "https://simkl.in/posters/" + key + "_m.jpg"
	return &value
}

func setVerifiedNextWatchInfo(item *libraryItem, marker string, raw json.RawMessage, media string) {
	var season, episode int
	parts := strings.Split(marker, "E")
	if len(parts) != 2 {
		return
	}
	if media == "anime" && parts[0] != "" {
		return
	}
	episodeText := parts[1]
	if episodeText == "" || strings.Trim(episodeText, "0123456789") != "" {
		return
	}
	if strings.HasPrefix(parts[0], "S") {
		seasonText := strings.TrimPrefix(parts[0], "S")
		if seasonText == "" || strings.Trim(seasonText, "0123456789") != "" {
			return
		}
		var err error
		season, err = strconv.Atoi(seasonText)
		if err != nil || season <= 0 {
			return
		}
	} else if parts[0] != "" {
		return
	}
	var err error
	episode, err = strconv.Atoi(episodeText)
	if err != nil || episode <= 0 {
		return
	}
	var info struct {
		Title   *string `json:"title"`
		Season  *int    `json:"season"`
		Episode *int    `json:"episode"`
		Date    *string `json:"date"`
	}
	if len(raw) > 0 && string(raw) != "null" {
		if json.Unmarshal(raw, &info) != nil || (info.Episode != nil && *info.Episode != episode) {
			return
		}
		if media == "shows" && info.Season != nil && *info.Season != season {
			return
		}
		if media == "anime" && info.Season != nil {
			return
		}
		if info.Date != nil {
			date, ok := normalizeNextWatchAirDate(*info.Date)
			if !ok {
				return
			}
			item.NextWatchAirDate = &date
		}
	}
	item.NextWatchTitle = info.Title
	if media == "shows" {
		if !strings.HasPrefix(parts[0], "S") {
			return
		}
		item.NextWatchSeason = &season
		numbering := "season"
		item.NextWatchNumbering = &numbering
	} else {
		if info.Episode == nil {
			return
		}
		numbering := "absolute"
		item.NextWatchNumbering = &numbering
	}
	item.NextWatchNumber = &episode
	item.NextWatchState = "ready"
}

func normalizeNextWatchAirDate(value string) (string, bool) {
	if _, err := time.Parse("2006-01-02", value); err == nil {
		return value, true
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return "", false
	}
	// SIMKL's offset identifies the network's local broadcast date. Keep that
	// calendar date instead of converting the timestamp to UTC first.
	return parsed.Format("2006-01-02"), true
}

func librarySessionHash(r *http.Request) ([]byte, error) {
	token := bearerToken(r)
	if token == "" {
		return nil, errSessionInvalid
	}
	sum := sha256.Sum256([]byte(token))
	return sum[:], nil
}
