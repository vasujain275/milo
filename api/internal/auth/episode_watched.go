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

	"github.com/google/uuid"
)

type watchedEpisodeRequest struct {
	Type      string `json:"type"`
	ID        string `json:"id"`
	Numbering string `json:"numbering"`
	Season    *int   `json:"season"`
	Number    int    `json:"number"`
	Action    string `json:"action"`
}

type watchedEpisodeResponse struct {
	State     string     `json:"state"`
	CanVerify bool       `json:"can_verify"`
	CanRetry  bool       `json:"can_retry"`
	RetryAt   *time.Time `json:"retry_at"`
	Reason    string     `json:"reason,omitempty"`
}

type episodeOperation struct {
	id                  uuid.UUID
	state               string
	verifiedUnwatchedAt sql.NullTime
	retryAt             sql.NullTime
}

var errEpisodeOperationNotFound = errors.New("operation_not_found")

func (h *Handler) WatchEpisode(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	accountTx, userID, _, access, err := h.beginLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = accountTx.Rollback() }()
	var req watchedEpisodeRequest
	if decodeBody(r, &req) != nil || !validWatchedEpisodeRequest(req) {
		writeError(w, http.StatusBadRequest, "invalid_episode_target")
		return
	}
	itemID, _ := strconv.ParseInt(req.ID, 10, 64)
	var status, watchState, numbering string
	var season, number sql.NullInt64
	err = accountTx.QueryRowContext(ctx, `SELECT status,next_watch_state,COALESCE(next_watch_numbering,''),next_watch_season,next_watch_number FROM public.simkl_library_items WHERE simkl_user_id=$1 AND media_type=$2 AND simkl_item_id=$3`, userID, req.Type, itemID).Scan(&status, &watchState, &numbering, &season, &number)
	stale := errors.Is(err, sql.ErrNoRows) || (err == nil && (status != "watching" || watchState != "ready" || numbering != req.Numbering || !number.Valid || int(number.Int64) != req.Number || !sameSeason(season, req.Season)))
	if stale {
		var existing bool
		if req.Action == "verify" {
			err = accountTx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM public.simkl_episode_operations WHERE simkl_user_id=$1 AND media_type=$2 AND simkl_item_id=$3 AND numbering=$4 AND COALESCE(season,0)=COALESCE($5::integer,0) AND episode_number=$6)`, userID, req.Type, itemID, req.Numbering, req.Season, req.Number).Scan(&existing)
			if err != nil {
				writeError(w, http.StatusServiceUnavailable, "episode_write_unavailable")
				return
			}
		}
		if req.Action != "verify" || !existing {
			if req.Action == "verify" {
				writeError(w, http.StatusNotFound, "operation_not_found")
			} else {
				writeJSON(w, http.StatusOK, watchedEpisodeResponse{State: "rejected", Reason: "stale_target"})
			}
			return
		}
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusServiceUnavailable, "episode_write_unavailable")
		return
	}
	response, statusCode, err := h.processEpisodeOperation(ctx, userID, itemID, req, access, proposalReservedExecutionID(ctx) != "")
	if err != nil {
		writeEpisodeOperationError(w, statusCode, err)
		return
	}
	if err := accountTx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "episode_write_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func writeEpisodeOperationError(w http.ResponseWriter, statusCode int, err error) {
	if statusCode == http.StatusNotFound && errors.Is(err, errEpisodeOperationNotFound) {
		writeError(w, http.StatusNotFound, "operation_not_found")
		return
	}
	writeError(w, http.StatusServiceUnavailable, "episode_write_unavailable")
}

func validWatchedEpisodeRequest(req watchedEpisodeRequest) bool {
	id, err := strconv.ParseInt(req.ID, 10, 64)
	if err != nil || id <= 0 || strconv.FormatInt(id, 10) != req.ID || req.Number <= 0 {
		return false
	}
	if req.Action != "submit" && req.Action != "verify" && req.Action != "retry" {
		return false
	}
	switch req.Type {
	case "show":
		return req.Numbering == "season" && req.Season != nil && *req.Season > 0
	case "anime":
		return req.Numbering == "absolute" && req.Season == nil
	default:
		return false
	}
}

func sameSeason(stored sql.NullInt64, requested *int) bool {
	if requested == nil {
		return !stored.Valid
	}
	return stored.Valid && stored.Int64 == int64(*requested)
}

func (h *Handler) processEpisodeOperation(ctx context.Context, userID, itemID int64, req watchedEpisodeRequest, access string, forceWrite bool) (watchedEpisodeResponse, int, error) {
	var season any
	if req.Season != nil {
		season = *req.Season
	}
	id := uuid.New()
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return watchedEpisodeResponse{}, 0, err
	}
	defer func() { _ = tx.Rollback() }()
	isNew := false
	if req.Action == "submit" {
		result, insertErr := tx.ExecContext(ctx, `INSERT INTO public.simkl_episode_operations(id,simkl_user_id,media_type,simkl_item_id,numbering,season,episode_number,state) VALUES($1,$2,$3,$4,$5,$6,$7,'uncertain') ON CONFLICT DO NOTHING`, id, userID, req.Type, itemID, req.Numbering, season, req.Number)
		if insertErr != nil {
			return watchedEpisodeResponse{}, 0, insertErr
		}
		count, _ := result.RowsAffected()
		isNew = count == 1
	}
	var op episodeOperation
	err = tx.QueryRowContext(ctx, `SELECT id,state,verified_unwatched_at,retry_at FROM public.simkl_episode_operations WHERE simkl_user_id=$1 AND media_type=$2 AND simkl_item_id=$3 AND numbering=$4 AND COALESCE(season,0)=COALESCE($5::integer,0) AND episode_number=$6 FOR UPDATE`, userID, req.Type, itemID, req.Numbering, season, req.Number).Scan(&op.id, &op.state, &op.verifiedUnwatchedAt, &op.retryAt)
	if errors.Is(err, sql.ErrNoRows) {
		return watchedEpisodeResponse{}, http.StatusNotFound, errEpisodeOperationNotFound
	}
	if err != nil {
		return watchedEpisodeResponse{}, 0, err
	}
	if op.state == "already_watched" || op.state == "rejected" {
		if err := tx.Commit(); err != nil {
			return watchedEpisodeResponse{}, 0, err
		}
		return episodeResponse(op, h.now()), http.StatusOK, nil
	}
	if req.Action == "verify" && op.retryAt.Valid && op.retryAt.Time.After(h.now()) {
		if err := tx.Commit(); err != nil {
			return watchedEpisodeResponse{}, 0, err
		}
		op.state = "temporarily_unavailable"
		return episodeResponse(op, h.now()), http.StatusOK, nil
	}
	if req.Action == "retry" && !op.verifiedUnwatchedAt.Valid {
		if err := tx.Commit(); err != nil {
			return watchedEpisodeResponse{}, 0, err
		}
		return episodeResponse(op, h.now()), http.StatusOK, nil
	}
	if req.Action == "retry" && op.retryAt.Valid && op.retryAt.Time.After(h.now()) {
		if err := tx.Commit(); err != nil {
			return watchedEpisodeResponse{}, 0, err
		}
		op.state = "temporarily_unavailable"
		return episodeResponse(op, h.now()), http.StatusOK, nil
	}
	write := req.Action == "retry" || isNew || forceWrite
	// Commit the durable in-flight intent before any provider request. The
	// account lock held by accountTx serializes requests and fences revocation.
	if _, err := tx.ExecContext(ctx, `UPDATE public.simkl_episode_operations SET state='uncertain',verified_unwatched_at=NULL,retry_at=NULL,updated_at=$2 WHERE id=$1`, op.id, h.now().UTC()); err != nil {
		return watchedEpisodeResponse{}, 0, err
	}
	if err := tx.Commit(); err != nil {
		return watchedEpisodeResponse{}, 0, err
	}
	if write {
		if req.Action == "retry" {
			watched, unwatched, verifyErr := h.provider.verifyWatchedEpisode(ctx, access, req)
			if verifyErr != nil {
				now := h.now().UTC()
				retry := episodeRetryAt(verifyErr, now)
				if retry == nil {
					fallback := now.Add(20 * time.Second)
					retry = &fallback
				}
				if err := h.updateEpisodeOperation(ctx, op.id, "temporarily_unavailable", nil, retry, false); err != nil {
					return watchedEpisodeResponse{}, 0, err
				}
				current, err := h.loadEpisodeOperation(ctx, op.id)
				if err != nil {
					return watchedEpisodeResponse{}, 0, err
				}
				return episodeResponse(current, now), http.StatusOK, nil
			}
			if watched {
				if err := h.updateEpisodeOperation(ctx, op.id, "already_watched", nil, nil, true); err != nil {
					return watchedEpisodeResponse{}, 0, err
				}
				current, err := h.loadEpisodeOperation(ctx, op.id)
				if err != nil {
					return watchedEpisodeResponse{}, 0, err
				}
				return episodeResponse(current, h.now()), http.StatusOK, nil
			}
			if !unwatched {
				current, err := h.loadEpisodeOperation(ctx, op.id)
				if err != nil {
					return watchedEpisodeResponse{}, 0, err
				}
				return episodeResponse(current, h.now()), http.StatusOK, nil
			}
		}
		accepted, rejected, writeErr := h.provider.writeWatchedEpisode(ctx, access, req)
		if writeErr != nil {
			now := h.now().UTC()
			retry := episodeRetryAt(writeErr, now)
			state := "uncertain"
			if isProviderRateLimit(writeErr) {
				state = "temporarily_unavailable"
			}
			if retry != nil {
				if err := h.updateEpisodeOperation(ctx, op.id, state, nil, retry, false); err != nil {
					return watchedEpisodeResponse{}, 0, err
				}
			} else {
				// A dropped connection or provider 5xx may follow a successful
				// write, so preserve the ambiguity and require readback.
				if err := h.updateEpisodeOperation(ctx, op.id, "uncertain", nil, nil, false); err != nil {
					return watchedEpisodeResponse{}, 0, err
				}
			}
			current, err := h.loadEpisodeOperation(ctx, op.id)
			if err != nil {
				return watchedEpisodeResponse{}, 0, err
			}
			return episodeResponse(current, now), http.StatusOK, nil
		}
		if rejected {
			if err := h.updateEpisodeOperation(ctx, op.id, "rejected", nil, nil, false); err != nil {
				return watchedEpisodeResponse{}, 0, err
			}
		} else if accepted {
			if err := h.updateEpisodeOperation(ctx, op.id, "accepted", nil, nil, true); err != nil {
				return watchedEpisodeResponse{}, 0, err
			}
		} else {
			if err := h.updateEpisodeOperation(ctx, op.id, "uncertain", nil, nil, false); err != nil {
				return watchedEpisodeResponse{}, 0, err
			}
		}
		current, err := h.loadEpisodeOperation(ctx, op.id)
		if err != nil {
			return watchedEpisodeResponse{}, 0, err
		}
		return episodeResponse(current, h.now()), http.StatusOK, nil
	}
	watched, unwatched, verifyErr := h.provider.verifyWatchedEpisode(ctx, access, req)
	if verifyErr != nil {
		now := h.now().UTC()
		retry := episodeRetryAt(verifyErr, now)
		if retry == nil {
			fallback := now.Add(20 * time.Second)
			retry = &fallback
		}
		if err := h.updateEpisodeOperation(ctx, op.id, "temporarily_unavailable", nil, retry, false); err != nil {
			return watchedEpisodeResponse{}, 0, err
		}
		current, err := h.loadEpisodeOperation(ctx, op.id)
		if err != nil {
			return watchedEpisodeResponse{}, 0, err
		}
		return episodeResponse(current, now), http.StatusOK, nil
	}
	if watched {
		if err := h.updateEpisodeOperation(ctx, op.id, "already_watched", nil, nil, true); err != nil {
			return watchedEpisodeResponse{}, 0, err
		}
	} else if unwatched {
		verified := h.now().UTC()
		if err := h.updateEpisodeOperation(ctx, op.id, "uncertain", &verified, nil, false); err != nil {
			return watchedEpisodeResponse{}, 0, err
		}
	}
	current, err := h.loadEpisodeOperation(ctx, op.id)
	if err != nil {
		return watchedEpisodeResponse{}, 0, err
	}
	return episodeResponse(current, h.now()), http.StatusOK, nil
}

func episodeRetryAt(err error, now time.Time) *time.Time {
	var providerErr providerHTTPError
	if !errors.As(err, &providerErr) || !isRetryableProviderStatus(providerErr.status) && !(providerErr.status == http.StatusBadRequest && strings.Contains(strings.ToLower(providerErr.code), "rate_limit")) {
		return nil
	}
	delay := parseRetryAfter(providerErr.retryAfter, now)
	if delay <= 0 {
		delay = 20 * time.Second
	}
	retryAt := now.Add(delay).UTC()
	return &retryAt
}

func episodeResponse(op episodeOperation, now time.Time) watchedEpisodeResponse {
	response := watchedEpisodeResponse{State: op.state, CanVerify: op.state == "accepted" || op.state == "uncertain" || op.state == "temporarily_unavailable"}
	if op.state == "already_watched" || op.state == "rejected" {
		response.CanVerify = false
	}
	if op.verifiedUnwatchedAt.Valid {
		response.CanRetry = !op.retryAt.Valid || !op.retryAt.Time.After(now)
	}
	if op.retryAt.Valid {
		value := op.retryAt.Time.UTC()
		response.RetryAt = &value
	}
	return response
}

func (h *Handler) updateEpisodeOperation(ctx context.Context, id uuid.UUID, state string, verified, retry *time.Time, dirty bool) error {
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `UPDATE public.simkl_episode_operations SET state=$2,verified_unwatched_at=$3,retry_at=$4,updated_at=$5 WHERE id=$1`, id, state, verified, retry, h.now().UTC()); err != nil {
		return err
	}
	if dirty {
		var userID int64
		if err := tx.QueryRowContext(ctx, `SELECT simkl_user_id FROM public.simkl_episode_operations WHERE id=$1`, id).Scan(&userID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO public.simkl_library_sync(simkl_user_id,projection_dirty) VALUES($1,true) ON CONFLICT(simkl_user_id) DO UPDATE SET projection_dirty=true,updated_at=now()`, userID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (h *Handler) loadEpisodeOperation(ctx context.Context, id uuid.UUID) (episodeOperation, error) {
	var op episodeOperation
	err := h.db.QueryRowContext(ctx, `SELECT id,state,verified_unwatched_at,retry_at FROM public.simkl_episode_operations WHERE id=$1`, id).Scan(&op.id, &op.state, &op.verifiedUnwatchedAt, &op.retryAt)
	return op, err
}

func isProviderRateLimit(err error) bool {
	var providerErr providerHTTPError
	return errors.As(err, &providerErr) && (providerErr.status == http.StatusTooManyRequests || (providerErr.status == http.StatusBadRequest && strings.Contains(strings.ToLower(providerErr.code), "rate_limit")))
}

func (p *provider) writeWatchedEpisode(ctx context.Context, bearer string, req watchedEpisodeRequest) (bool, bool, error) {
	itemID, _ := strconv.ParseInt(req.ID, 10, 64)
	watchedAt := time.Now().UTC().Format(time.RFC3339)
	var payload map[string]any
	if req.Type == "show" {
		payload = map[string]any{"shows": []any{map[string]any{"ids": map[string]int64{"simkl": itemID}, "seasons": []any{map[string]any{"number": *req.Season, "episodes": []any{map[string]any{"number": req.Number, "watched_at": watchedAt}}}}}}}
	} else {
		payload = map[string]any{"anime": []any{map[string]any{"ids": map[string]int64{"simkl": itemID}, "episodes": []any{map[string]any{"number": req.Number, "watched_at": watchedAt}}}}}
	}
	var response struct {
		Added struct {
			Episodes int `json:"episodes"`
		} `json:"added"`
		NotFound struct {
			Shows    []json.RawMessage `json:"shows"`
			Movies   []json.RawMessage `json:"movies"`
			Anime    []json.RawMessage `json:"anime,omitempty"`
			Episodes []json.RawMessage `json:"episodes"`
		} `json:"not_found"`
	}
	var raw struct {
		Added    json.RawMessage `json:"added"`
		NotFound json.RawMessage `json:"not_found"`
	}
	_, err := p.postAPIJSON(ctx, "/sync/history", bearer, payload, &raw)
	if err != nil {
		return false, false, err
	}
	if len(raw.Added) == 0 || len(raw.NotFound) == 0 {
		return false, false, errors.New("SIMKL history response omitted result fields")
	}
	if json.Unmarshal(raw.Added, &response.Added) != nil || json.Unmarshal(raw.NotFound, &response.NotFound) != nil || response.NotFound.Shows == nil || response.NotFound.Movies == nil || response.NotFound.Episodes == nil {
		return false, false, errors.New("SIMKL history response had invalid result fields")
	}
	notFoundCount := len(response.NotFound.Shows) + len(response.NotFound.Movies) + len(response.NotFound.Anime) + len(response.NotFound.Episodes)
	if response.Added.Episodes > 0 && notFoundCount > 0 {
		return false, false, nil
	}
	if notFoundCount > 0 {
		return false, true, nil
	}
	return response.Added.Episodes == 1, false, nil
}

func (p *provider) verifyWatchedEpisode(ctx context.Context, bearer string, req watchedEpisodeRequest) (bool, bool, error) {
	media := "shows"
	if req.Type == "anime" {
		media = "anime"
	}
	query := url.Values{"extended": {"full"}, "include_all_episodes": {"original"}, "episode_watched_at": {"yes"}}
	var response map[string][]json.RawMessage
	_, err := p.getAPIJSON(ctx, "/sync/all-items/"+media, query, bearer, &response)
	if err != nil {
		return false, false, err
	}
	itemID, _ := strconv.ParseInt(req.ID, 10, 64)
	for _, raw := range response[media] {
		var item struct {
			Show struct {
				IDs struct {
					Simkl int64 `json:"simkl"`
				} `json:"ids"`
			} `json:"show"`
			Anime struct {
				IDs struct {
					Simkl int64 `json:"simkl"`
				} `json:"ids"`
			} `json:"anime"`
			Seasons []struct {
				Number   int                      `json:"number"`
				Episodes []watchedEpisodeEvidence `json:"episodes"`
			} `json:"seasons"`
			Episodes []watchedEpisodeEvidence `json:"episodes"`
		}
		if err := json.Unmarshal(raw, &item); err != nil {
			return false, false, err
		}
		canonicalID := item.Show.IDs.Simkl
		if req.Type == "anime" {
			animeID := item.Anime.IDs.Simkl
			if canonicalID != 0 && animeID != 0 && canonicalID != animeID {
				return false, false, errors.New("SIMKL anime item has conflicting IDs")
			}
			if canonicalID == 0 {
				canonicalID = animeID
			}
		}
		if canonicalID != itemID {
			continue
		}
		if req.Type == "show" {
			for _, season := range item.Seasons {
				if season.Number != *req.Season {
					continue
				}
				for _, episode := range season.Episodes {
					if episode.Number == req.Number {
						return episode.isWatched(), episode.isExplicitlyUnwatched(), nil
					}
				}
			}
		} else {
			// Native anime numbering may be returned as a flat episode list or
			// as SIMKL's single pseudo-season 1. Multiple/mapped seasons are
			// ambiguous for an absolute-number request and are not interpreted.
			explicitlyUnwatched := false
			if len(item.Seasons) > 0 {
				if len(item.Seasons) != 1 || item.Seasons[0].Number != 1 {
					return false, false, nil
				}
				for _, episode := range item.Seasons[0].Episodes {
					if episode.Number == req.Number {
						if episode.isWatched() {
							return true, false, nil
						}
						explicitlyUnwatched = explicitlyUnwatched || episode.isExplicitlyUnwatched()
					}
				}
			}
			for _, episode := range item.Episodes {
				if episode.Number == req.Number {
					if episode.isWatched() {
						return true, false, nil
					}
					explicitlyUnwatched = explicitlyUnwatched || episode.isExplicitlyUnwatched()
				}
			}
			if explicitlyUnwatched {
				return false, true, nil
			}
		}
		// A matching title without an explicit coordinate is not evidence of
		// unwatched state; providers may omit episodes from partial responses.
		return false, false, nil
	}
	return false, false, nil
}

type watchedEpisodeEvidence struct {
	Number  int             `json:"number"`
	Watched json.RawMessage `json:"watched_at"`
}

func (e watchedEpisodeEvidence) isWatched() bool {
	if len(e.Watched) == 0 || string(e.Watched) == "null" || string(e.Watched) == `""` {
		return false
	}
	var value string
	if json.Unmarshal(e.Watched, &value) != nil || strings.TrimSpace(value) == "" {
		return false
	}
	_, err := time.Parse(time.RFC3339, value)
	return err == nil
}

func (e watchedEpisodeEvidence) isExplicitlyUnwatched() bool {
	return len(e.Watched) > 0 && (string(e.Watched) == "null" || string(e.Watched) == `""`)
}
