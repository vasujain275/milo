package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/google/uuid"
)

type watchlistOperationRequest struct {
	OperationID    string          `json:"operation_id"`
	Action         string          `json:"action"`
	Type           string          `json:"type"`
	ID             string          `json:"id"`
	Status         string          `json:"status"`
	ExpectedStatus json.RawMessage `json:"expected_status,omitempty"`
}

type watchlistOperationResponse struct {
	OperationID string     `json:"operation_id"`
	State       string     `json:"state"`
	Status      *string    `json:"status"`
	CanVerify   bool       `json:"can_verify"`
	CanRetry    bool       `json:"can_retry"`
	RetryAt     *time.Time `json:"retry_at"`
}

type storedWatchlistOperation struct {
	id            uuid.UUID
	userID        int64
	mediaType     string
	itemID        int64
	requested     string
	expected      sql.NullString
	actual        sql.NullString
	state         string
	retryAt       sql.NullTime
	verifiedUnset sql.NullTime
}

func (h *Handler) WatchlistOperation(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	accountTx, userID, _, access, err := h.beginLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = accountTx.Rollback() }()
	var req watchlistOperationRequest
	if decodeBody(r, &req) != nil || !validWatchlistRequest(req) {
		writeError(w, http.StatusBadRequest, "invalid_watchlist_operation")
		return
	}
	id, _ := uuid.Parse(req.OperationID)
	itemID, _ := strconv.ParseInt(req.ID, 10, 64)
	var expected *string
	if req.Action == "submit" {
		if len(req.ExpectedStatus) == 0 {
			writeError(w, http.StatusBadRequest, "invalid_watchlist_operation")
			return
		}
		if string(req.ExpectedStatus) != "null" {
			var value string
			if json.Unmarshal(req.ExpectedStatus, &value) != nil || !validWatchlistStatus(req.Type, value) {
				writeError(w, http.StatusBadRequest, "invalid_watchlist_operation")
				return
			}
			expected = &value
		}
	}
	if req.Action != "submit" && len(req.ExpectedStatus) != 0 {
		writeError(w, http.StatusBadRequest, "invalid_watchlist_operation")
		return
	}

	var op storedWatchlistOperation
	created := false
	if req.Action == "submit" {
		if proposalReservedExecution(ctx, req.OperationID) {
			op, err = h.loadWatchlistOperation(ctx, userID, id)
			if err == nil && (op.mediaType != req.Type || op.itemID != itemID || op.requested != req.Status || !nullableStringEqual(op.expected, expected)) {
				err = errWatchlistConflict
			}
			created = err == nil
		} else {
			op, created, err = h.createWatchlistOperation(ctx, userID, id, req, expected)
		}
		if err == nil && op.userID != userID {
			err = errWatchlistConflict
		}
		if errors.Is(err, errWatchlistConflict) {
			writeError(w, http.StatusConflict, "operation_conflict")
			return
		}
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "watchlist_unavailable")
			return
		}
		if !created {
			if op.state == "submitting" {
				op, err = h.setWatchlistProviderFailure(ctx, userID, op.id, errors.New("operation was interrupted"), nil)
				if err != nil {
					writeError(w, http.StatusServiceUnavailable, "watchlist_unavailable")
					return
				}
			}
			writeJSON(w, http.StatusOK, watchlistResponse(op, h.now()))
			return
		}
		if op.state == "accepted" || op.state == "already_set" || op.state == "rejected" {
			writeJSON(w, http.StatusOK, watchlistResponse(op, h.now()))
			return
		}
	} else {
		op, err = h.loadWatchlistOperation(ctx, userID, id)
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "operation_not_found")
			return
		}
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "watchlist_unavailable")
			return
		}
		if op.userID != userID || op.mediaType != req.Type || op.itemID != itemID || op.requested != req.Status {
			writeError(w, http.StatusConflict, "operation_conflict")
			return
		}
		if op.state == "already_set" || op.state == "rejected" {
			writeJSON(w, http.StatusOK, watchlistResponse(op, h.now()))
			return
		}
		if op.retryAt.Valid && op.retryAt.Time.After(h.now()) {
			setRetryHeader(w, op.retryAt, h.now())
			writeJSON(w, http.StatusOK, watchlistResponse(op, h.now()))
			return
		}
		if req.Action == "retry" && (op.state != "retryable" || !op.verifiedUnset.Valid) {
			writeError(w, http.StatusConflict, "operation_conflict")
			return
		}
	}

	current, headers, readErr := h.readProviderWatchlistStatus(ctx, access, req.Type, itemID)
	if readErr != nil {
		op, err = h.setWatchlistProviderFailure(ctx, userID, op.id, readErr, headers)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "watchlist_unavailable")
			return
		}
		setRetryHeader(w, op.retryAt, h.now())
		writeJSON(w, http.StatusOK, watchlistResponse(op, h.now()))
		return
	}
	if current != nil && *current == req.Status {
		op, err = h.finishWatchlistOperation(ctx, userID, op.id, "already_set", current, true)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "watchlist_unavailable")
			return
		}
		writeJSON(w, http.StatusOK, watchlistResponse(op, h.now()))
		return
	}
	if req.Action == "verify" {
		if statusEqual(current, op.expected) {
			op, err = h.finishWatchlistOperation(ctx, userID, op.id, "retryable", current, false)
		} else {
			op, err = h.finishWatchlistOperation(ctx, userID, op.id, "rejected", current, false)
		}
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "watchlist_unavailable")
			return
		}
		writeJSON(w, http.StatusOK, watchlistResponse(op, h.now()))
		return
	}
	if !statusEqual(current, op.expected) {
		op, err = h.finishWatchlistOperation(ctx, userID, op.id, "rejected", current, false)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "watchlist_unavailable")
			return
		}
		writeJSON(w, http.StatusOK, watchlistResponse(op, h.now()))
		return
	}
	if req.Action == "retry" && (op.state != "retryable" || !op.verifiedUnset.Valid) {
		writeError(w, http.StatusConflict, "operation_conflict")
		return
	}
	if req.Action == "retry" {
		if err := h.claimWatchlistRetry(ctx, userID, op.id, op.verifiedUnset); err != nil {
			if errors.Is(err, errWatchlistConflict) {
				writeError(w, http.StatusConflict, "operation_conflict")
			} else {
				writeError(w, http.StatusServiceUnavailable, "watchlist_unavailable")
			}
			return
		}
	} else if err := h.markWatchlistSubmitting(ctx, userID, op.id); err != nil {
		writeError(w, http.StatusServiceUnavailable, "watchlist_unavailable")
		return
	}
	providerErr, response, headers := h.provider.addToWatchlist(ctx, access, req.Type, itemID, req.Status)
	if providerErr != nil {
		op, err = h.setWatchlistProviderFailure(ctx, userID, op.id, providerErr, headers)
	} else if response == "not_found" {
		op, err = h.finishWatchlistOperation(ctx, userID, op.id, "rejected", nil, false)
	} else if response != req.Status {
		actual := response
		op, err = h.finishWatchlistOperation(ctx, userID, op.id, "rejected", &actual, true)
	} else {
		actual := response
		op, err = h.finishWatchlistOperation(ctx, userID, op.id, "accepted", &actual, false)
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "watchlist_unavailable")
		return
	}
	setRetryHeader(w, op.retryAt, h.now())
	if err := accountTx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "watchlist_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, watchlistResponse(op, h.now()))
}

var errWatchlistConflict = errors.New("watchlist operation conflict")

func validWatchlistRequest(req watchlistOperationRequest) bool {
	parsed, err := uuid.Parse(req.OperationID)
	if err != nil || parsed.String() != req.OperationID || !validCanonicalType(req.Type) || !validSimklID(req.ID) || !validWatchlistStatus(req.Type, req.Status) {
		return false
	}
	return req.Action == "submit" || req.Action == "verify" || req.Action == "retry"
}

func validWatchlistStatus(mediaType, status string) bool {
	if mediaType == "movie" {
		return status == "plantowatch" || status == "completed" || status == "dropped"
	}
	return status == "watching" || status == "plantowatch" || status == "hold" || status == "completed" || status == "dropped"
}

func (h *Handler) createWatchlistOperation(ctx context.Context, userID int64, id uuid.UUID, req watchlistOperationRequest, expected *string) (storedWatchlistOperation, bool, error) {
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return storedWatchlistOperation{}, false, err
	}
	defer func() { _ = tx.Rollback() }()
	var existing storedWatchlistOperation
	err = scanWatchlistOperation(tx.QueryRowContext(ctx, `SELECT id,simkl_user_id,media_type,simkl_item_id,requested_status,expected_status,actual_status,state,retry_at,verified_unset_at FROM public.simkl_watchlist_operations WHERE id=$1 FOR UPDATE`, id), &existing)
	if err == nil {
		if existing.mediaType != req.Type || existing.itemID != mustID(req.ID) || existing.requested != req.Status || !nullableStringEqual(existing.expected, expected) {
			return storedWatchlistOperation{}, false, errWatchlistConflict
		}
		if err := tx.Commit(); err != nil {
			return storedWatchlistOperation{}, false, err
		}
		return existing, false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return storedWatchlistOperation{}, false, err
	}
	var sameTarget storedWatchlistOperation
	err = scanWatchlistOperation(tx.QueryRowContext(ctx, `SELECT id,simkl_user_id,media_type,simkl_item_id,requested_status,expected_status,actual_status,state,retry_at,verified_unset_at FROM public.simkl_watchlist_operations WHERE simkl_user_id=$1 AND media_type=$2 AND simkl_item_id=$3 AND state IN ('submitting','accepted','retryable','temporarily_unavailable','uncertain') FOR UPDATE`, userID, req.Type, mustID(req.ID)), &sameTarget)
	if err == nil {
		if sameTarget.requested != req.Status || !nullableStringEqual(sameTarget.expected, expected) {
			return storedWatchlistOperation{}, false, errWatchlistConflict
		}
		if err := tx.Commit(); err != nil {
			return storedWatchlistOperation{}, false, err
		}
		return sameTarget, false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return storedWatchlistOperation{}, false, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO public.simkl_watchlist_operations(id,simkl_user_id,media_type,simkl_item_id,requested_status,expected_status,state) VALUES($1,$2,$3,$4,$5,$6,'submitting')`, id, userID, req.Type, mustID(req.ID), req.Status, expected)
	if err != nil {
		return storedWatchlistOperation{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return storedWatchlistOperation{}, false, err
	}
	op, err := h.loadWatchlistOperation(ctx, userID, id)
	return op, err == nil, err
}

func (h *Handler) loadWatchlistOperation(ctx context.Context, userID int64, id uuid.UUID) (storedWatchlistOperation, error) {
	var op storedWatchlistOperation
	err := scanWatchlistOperation(h.db.QueryRowContext(ctx, `SELECT id,simkl_user_id,media_type,simkl_item_id,requested_status,expected_status,actual_status,state,retry_at,verified_unset_at FROM public.simkl_watchlist_operations WHERE id=$1 AND simkl_user_id=$2`, id, userID), &op)
	return op, err
}

type rowScanner interface{ Scan(...any) error }

func scanWatchlistOperation(row rowScanner, op *storedWatchlistOperation) error {
	return row.Scan(&op.id, &op.userID, &op.mediaType, &op.itemID, &op.requested, &op.expected, &op.actual, &op.state, &op.retryAt, &op.verifiedUnset)
}

func nullableStringEqual(stored sql.NullString, value *string) bool {
	return stored.Valid == (value != nil) && (!stored.Valid || stored.String == *value)
}

func statusEqual(current *string, expected sql.NullString) bool {
	return (current == nil && !expected.Valid) || (current != nil && expected.Valid && *current == expected.String)
}

func (h *Handler) readProviderWatchlistStatus(ctx context.Context, access, mediaType string, itemID int64) (*string, http.Header, error) {
	media := map[string]string{"movie": "movies", "show": "shows", "anime": "anime"}[mediaType]
	items, headers, err := h.provider.getLibraryItems(ctx, access, media, url.Values{})
	if err != nil {
		return nil, headers, err
	}
	needle := strconv.FormatInt(itemID, 10)
	var found *string
	for _, item := range items {
		if item.Type == mediaType && item.ID == needle {
			if found != nil || !validWatchlistStatus(mediaType, item.Status) {
				return nil, headers, errors.New("SIMKL watchlist readback contains conflicting exact items")
			}
			status := item.Status
			found = &status
		}
	}
	return found, headers, nil
}

func (h *Handler) markWatchlistSubmitting(ctx context.Context, userID int64, id uuid.UUID) error {
	result, err := h.db.ExecContext(ctx, `UPDATE public.simkl_watchlist_operations SET state='submitting',retry_at=NULL,updated_at=$3 WHERE id=$1 AND simkl_user_id=$2`, id, userID, h.now().UTC())
	return requireOneWatchlistRow(result, err)
}

// claimWatchlistRetry consumes the exact fresh proof observed by this request.
// The account lock held by beginLibrarySession serializes Milo operations for
// that account; this row-locked compare-and-set also prevents stale/replayed
// requests from claiming a proof another request already consumed.
func (h *Handler) claimWatchlistRetry(ctx context.Context, userID int64, id uuid.UUID, proof sql.NullTime) error {
	if !proof.Valid {
		return errWatchlistConflict
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var state string
	var storedProof, retryAt sql.NullTime
	err = tx.QueryRowContext(ctx, `SELECT state,verified_unset_at,retry_at FROM public.simkl_watchlist_operations WHERE id=$1 AND simkl_user_id=$2 FOR UPDATE`, id, userID).Scan(&state, &storedProof, &retryAt)
	if errors.Is(err, sql.ErrNoRows) {
		return errWatchlistConflict
	}
	if err != nil {
		return err
	}
	now := h.now().UTC()
	if state != "retryable" || !storedProof.Valid || !storedProof.Time.Equal(proof.Time) || (retryAt.Valid && retryAt.Time.After(now)) {
		return errWatchlistConflict
	}
	result, err := tx.ExecContext(ctx, `UPDATE public.simkl_watchlist_operations SET state='submitting',retry_at=NULL,verified_unset_at=NULL,updated_at=$3 WHERE id=$1 AND simkl_user_id=$2 AND state='retryable' AND verified_unset_at=$4`, id, userID, now, proof.Time)
	if err = requireOneWatchlistRow(result, err); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errWatchlistConflict
		}
		return err
	}
	return tx.Commit()
}

func (h *Handler) finishWatchlistOperation(ctx context.Context, userID int64, id uuid.UUID, state string, actual *string, verified bool) (storedWatchlistOperation, error) {
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return storedWatchlistOperation{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var actualValue any
	if actual != nil {
		actualValue = *actual
	}
	var unset any
	if state == "retryable" {
		unset = h.now().UTC()
	}
	result, err := tx.ExecContext(ctx, `UPDATE public.simkl_watchlist_operations SET state=$3,actual_status=$4,retry_at=NULL,verified_unset_at=$5,updated_at=$6 WHERE id=$1 AND simkl_user_id=$2`, id, userID, state, actualValue, unset, h.now().UTC())
	if err = requireOneWatchlistRow(result, err); err != nil {
		return storedWatchlistOperation{}, err
	}
	if verified {
		if _, err := tx.ExecContext(ctx, `INSERT INTO public.simkl_library_sync(simkl_user_id,projection_dirty) VALUES($1,true) ON CONFLICT(simkl_user_id) DO UPDATE SET projection_dirty=true,updated_at=now()`, userID); err != nil {
			return storedWatchlistOperation{}, err
		}
	}
	var op storedWatchlistOperation
	if err := scanWatchlistOperation(tx.QueryRowContext(ctx, `SELECT id,simkl_user_id,media_type,simkl_item_id,requested_status,expected_status,actual_status,state,retry_at,verified_unset_at FROM public.simkl_watchlist_operations WHERE id=$1 AND simkl_user_id=$2`, id, userID), &op); err != nil {
		return storedWatchlistOperation{}, err
	}
	if err := tx.Commit(); err != nil {
		return storedWatchlistOperation{}, err
	}
	return op, nil
}

func (h *Handler) setWatchlistProviderFailure(ctx context.Context, userID int64, id uuid.UUID, cause error, headers http.Header) (storedWatchlistOperation, error) {
	state := "uncertain"
	var retryAt *time.Time
	var providerErr providerHTTPError
	if errors.As(cause, &providerErr) && providerErr.status == http.StatusTooManyRequests {
		state = "temporarily_unavailable"
		delay := parseRetryAfter(providerErr.retryAfter, h.now())
		if delay <= 0 {
			delay = time.Minute
		}
		at := h.now().UTC().Add(delay)
		retryAt = &at
	}
	if retryAt != nil {
		result, err := h.db.ExecContext(ctx, `UPDATE public.simkl_watchlist_operations SET state=$3,retry_at=$4,verified_unset_at=NULL,updated_at=$5 WHERE id=$1 AND simkl_user_id=$2`, id, userID, state, *retryAt, h.now().UTC())
		if err = requireOneWatchlistRow(result, err); err != nil {
			return storedWatchlistOperation{}, err
		}
	} else {
		result, err := h.db.ExecContext(ctx, `UPDATE public.simkl_watchlist_operations SET state=$3,retry_at=NULL,verified_unset_at=NULL,updated_at=$4 WHERE id=$1 AND simkl_user_id=$2`, id, userID, state, h.now().UTC())
		if err = requireOneWatchlistRow(result, err); err != nil {
			return storedWatchlistOperation{}, err
		}
	}
	var op storedWatchlistOperation
	err := scanWatchlistOperation(h.db.QueryRowContext(ctx, `SELECT id,simkl_user_id,media_type,simkl_item_id,requested_status,expected_status,actual_status,state,retry_at,verified_unset_at FROM public.simkl_watchlist_operations WHERE id=$1 AND simkl_user_id=$2`, id, userID), &op)
	return op, err
}

func requireOneWatchlistRow(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return sql.ErrNoRows
	}
	return nil
}

func setRetryHeader(w http.ResponseWriter, retryAt sql.NullTime, now time.Time) {
	if retryAt.Valid && retryAt.Time.After(now) {
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(retryAt.Time.Sub(now).Seconds()))))
	}
}

func watchlistResponse(op storedWatchlistOperation, now time.Time) watchlistOperationResponse {
	state := op.state
	if state == "submitting" || state == "retryable" {
		state = "uncertain"
	}
	response := watchlistOperationResponse{OperationID: op.id.String(), State: state, CanVerify: state == "accepted" || state == "uncertain" || state == "temporarily_unavailable", CanRetry: op.state == "retryable" && (!op.retryAt.Valid || !op.retryAt.Time.After(now))}
	if op.actual.Valid {
		value := op.actual.String
		response.Status = &value
	}
	if op.retryAt.Valid {
		value := op.retryAt.Time.UTC()
		response.RetryAt = &value
	}
	return response
}

func (p *provider) addToWatchlist(ctx context.Context, bearer, mediaType string, id int64, status string) (error, string, http.Header) {
	media := map[string]string{"movie": "movies", "show": "shows", "anime": "anime"}[mediaType]
	item := map[string]any{"ids": map[string]int64{"simkl": id}, "to": status}
	request := map[string]any{media: []any{item}}
	var result struct {
		Added struct {
			Movies []watchlistAddedItem `json:"movies"`
			Shows  []watchlistAddedItem `json:"shows"`
		} `json:"added"`
		NotFound struct {
			Movies []json.RawMessage `json:"movies"`
			Shows  []json.RawMessage `json:"shows"`
		} `json:"not_found"`
	}
	headers, err := p.postAPIJSON(ctx, "/sync/add-to-list", bearer, request, &result)
	if err != nil {
		return err, "", headers
	}
	var added []watchlistAddedItem
	var notFound []json.RawMessage
	switch media {
	case "movies":
		added, notFound = result.Added.Movies, result.NotFound.Movies
	case "shows":
		added, notFound = result.Added.Shows, result.NotFound.Shows
	case "anime":
		added, notFound = result.Added.Shows, result.NotFound.Shows
	}
	if len(added) == 1 && added[0].IDs.Simkl == id && added[0].To != "" && (mediaType != "anime" || added[0].Type == "show") {
		return nil, added[0].To, headers
	}
	if len(notFound) == 1 && len(added) == 0 {
		return nil, "not_found", headers
	}
	return errors.New("SIMKL add-to-list response is ambiguous"), "", headers
}

type watchlistAddedItem struct {
	To   string `json:"to"`
	Type string `json:"type"`
	IDs  struct {
		Simkl int64 `json:"simkl"`
	} `json:"ids"`
}
