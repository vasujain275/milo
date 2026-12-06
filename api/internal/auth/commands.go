package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

const commandConfirmationLifetime = 2 * time.Minute
const commandSnapshotFreshness = 30 * time.Minute

type commandTarget struct {
	Type      string `json:"type"`
	ID        string `json:"id"`
	Numbering string `json:"numbering"`
	Season    *int   `json:"season"`
	Number    int    `json:"number"`
	Title     string `json:"title"`
}

type commandRequest struct {
	Text      string         `json:"text"`
	Context   *commandTarget `json:"context"`
	Scope     *commandScope  `json:"scope"`
	Selection *commandTarget `json:"selection"`
}

type commandScope struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

type commandResponse struct {
	State          string          `json:"state"`
	Choices        []commandTarget `json:"choices,omitempty"`
	Target         *commandTarget  `json:"target,omitempty"`
	ConfirmationID string          `json:"confirmation_id,omitempty"`
	ExpiresAt      *time.Time      `json:"expires_at,omitempty"`
}

type commandConfirmationRequest struct {
	ConfirmationID string `json:"confirmation_id"`
}

type commandCoordinate struct {
	numbering string
	season    *int
	number    int
}

type commandIntent int

const (
	commandUnsupported commandIntent = iota
	commandNextUp
	commandMark
	commandContextualMark
	commandCancel
)

var commandTitlePattern = regexp.MustCompile(`^(?:mark|set)\s+(.+?)\s+(?:s([0-9]+)e([0-9]+)|e([0-9]+))\s+(?:as\s+)?watched$`)
var commandSeriesPattern = regexp.MustCompile(`^(?:mark|set)\s+(.+?)\s+(?:as\s+)?watched$`)

func (h *Handler) ResolveCommand(w http.ResponseWriter, r *http.Request) {
	var req commandRequest
	if decodeBody(r, &req) != nil || strings.TrimSpace(req.Text) == "" || len(req.Text) > 512 {
		writeError(w, http.StatusBadRequest, "invalid_command")
		return
	}
	intent, title, coordinate := parseCommand(req.Text)
	routeIntent := instructionUnsupported
	requiresModel := false
	switch intent {
	case commandCancel:
		routeIntent = instructionCancel
	case commandNextUp:
		routeIntent = instructionCommandNextUp
	case commandMark, commandContextualMark:
		routeIntent = instructionCommandMarkWatched
	}
	_, err := runInstructionRoute(r.Context(), instructionRoute{Intent: routeIntent, RequiresModel: requiresModel}, h.AIWorkflowsAvailable(), func(ctx context.Context, branch instructionIntent) (instructionDispatchResult[struct{}], error) {
		commandRequestContext := r.WithContext(ctx)
		h.resolveCommandIntent(w, commandRequestContext, req, intent, title, coordinate)
		return instructionDispatchResult[struct{}]{Intent: branch}, nil
	})
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "command_unavailable")
	}
}

func (h *Handler) resolveCommandIntent(w http.ResponseWriter, r *http.Request, req commandRequest, intent commandIntent, title string, coordinate *commandCoordinate) {
	if intent == commandCancel {
		writeJSON(w, http.StatusOK, commandResponse{State: "canceled"})
		return
	}
	if intent == commandUnsupported {
		writeJSON(w, http.StatusOK, commandResponse{State: "unsupported"})
		return
	}
	tx, userID, _, _, err := h.beginLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	sessionHash, err := librarySessionHash(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	items, fresh, err := loadCommandTargets(r.Context(), tx, userID, h.now())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "command_unavailable")
		return
	}
	if !fresh {
		writeJSON(w, http.StatusOK, commandResponse{State: "stale"})
		return
	}
	if intent == commandNextUp {
		if req.Scope != nil {
			if !validCommandScope(*req.Scope) {
				writeError(w, http.StatusBadRequest, "invalid_command")
				return
			}
			for _, item := range items {
				if commandTargetInScope(item, *req.Scope) {
					writeJSON(w, http.StatusOK, commandResponse{State: "next_up", Target: &item})
					return
				}
			}
			writeJSON(w, http.StatusOK, commandResponse{State: "stale"})
			return
		}
		if len(items) == 0 {
			writeJSON(w, http.StatusOK, commandResponse{State: "unsupported"})
			return
		}
		writeJSON(w, http.StatusOK, commandResponse{State: "next_up", Target: &items[0]})
		return
	}
	eligible := items
	if intent == commandMark && title != "" {
		eligible = make([]commandTarget, 0, len(items))
		for _, item := range items {
			if normalizeCommandText(item.Title) == normalizeCommandText(title) {
				eligible = append(eligible, item)
			}
		}
		if len(eligible) == 0 {
			writeJSON(w, http.StatusOK, commandResponse{State: "unsupported"})
			return
		}
	}
	if intent == commandContextualMark {
		if req.Context == nil {
			if req.Selection == nil {
				if len(eligible) == 0 {
					writeJSON(w, http.StatusOK, commandResponse{State: "unsupported"})
				} else {
					writeJSON(w, http.StatusOK, commandResponse{State: "choose", Choices: boundedCommandChoices(eligible)})
				}
				return
			}
		} else {
			selected, ok := findCommandTarget(items, *req.Context)
			if !ok {
				writeJSON(w, http.StatusOK, commandResponse{State: "stale"})
				return
			}
			eligible = []commandTarget{selected}
		}
	}
	if coordinate != nil {
		matched := make([]commandTarget, 0, 1)
		for _, item := range eligible {
			if item.Numbering == coordinate.numbering && item.Number == coordinate.number && sameCommandSeason(item.Season, coordinate.season) {
				matched = append(matched, item)
			}
		}
		eligible = matched
		if len(eligible) == 0 {
			writeJSON(w, http.StatusOK, commandResponse{State: "unsupported"})
			return
		}
	}
	if req.Selection != nil {
		selected, ok := findCommandTarget(eligible, *req.Selection)
		if !ok {
			writeJSON(w, http.StatusOK, commandResponse{State: "stale"})
			return
		}
		eligible = []commandTarget{selected}
	}
	if len(eligible) == 0 {
		writeJSON(w, http.StatusOK, commandResponse{State: "unsupported"})
		return
	}
	if len(eligible) > 1 {
		writeJSON(w, http.StatusOK, commandResponse{State: "choose", Choices: boundedCommandChoices(eligible)})
		return
	}
	target := eligible[0]
	confirmationID := uuid.New()
	expiresAt := h.now().UTC().Add(commandConfirmationLifetime)
	var season any
	if target.Season != nil {
		season = *target.Season
	}
	if _, err := tx.ExecContext(r.Context(), `WITH expired AS (SELECT id FROM public.simkl_command_confirmations WHERE expires_at <= $1 ORDER BY expires_at LIMIT 100 FOR UPDATE SKIP LOCKED) DELETE FROM public.simkl_command_confirmations WHERE id IN (SELECT id FROM expired)`, h.now()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "command_unavailable")
		return
	}
	_, err = tx.ExecContext(r.Context(), `INSERT INTO public.simkl_command_confirmations(id,session_token_hash,simkl_user_id,media_type,simkl_item_id,numbering,season,episode_number,series_title,status,expires_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,'pending',$10)`, confirmationID, sessionHash, userID, target.Type, targetIntID(target.ID), target.Numbering, season, target.Number, target.Title, expiresAt)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "command_unavailable")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "command_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, commandResponse{State: "confirm", Target: &target, ConfirmationID: confirmationID.String(), ExpiresAt: &expiresAt})
}

func (h *Handler) ConfirmCommand(w http.ResponseWriter, r *http.Request) {
	var req commandConfirmationRequest
	if decodeBody(r, &req) != nil {
		writeError(w, http.StatusBadRequest, "invalid_confirmation")
		return
	}
	confirmationID, err := uuid.Parse(req.ConfirmationID)
	if err != nil || confirmationID.String() != req.ConfirmationID {
		writeError(w, http.StatusBadRequest, "invalid_confirmation")
		return
	}
	accountTx, userID, _, access, err := h.beginLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = accountTx.Rollback() }()
	sessionHash, err := librarySessionHash(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	var target commandTarget
	var season sql.NullInt64
	var itemID int64
	var status string
	var operationID sql.NullString
	var expiresAt time.Time
	err = accountTx.QueryRowContext(r.Context(), `SELECT media_type,simkl_item_id,numbering,season,episode_number,series_title,status,operation_id::text,expires_at FROM public.simkl_command_confirmations WHERE id=$1 AND session_token_hash=$2 AND simkl_user_id=$3`, confirmationID, sessionHash, userID).Scan(&target.Type, &itemID, &target.Numbering, &season, &target.Number, &target.Title, &status, &operationID, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, http.StatusOK, commandResponse{State: "stale"})
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "command_unavailable")
		return
	}
	target.ID = strconv.FormatInt(itemID, 10)
	if season.Valid {
		value := int(season.Int64)
		target.Season = &value
	}
	if !h.now().Before(expiresAt) {
		writeJSON(w, http.StatusOK, commandResponse{State: "stale"})
		return
	}
	if status == "pending" {
		items, fresh, loadErr := loadCommandTargets(r.Context(), accountTx, userID, h.now())
		if loadErr != nil {
			writeError(w, http.StatusServiceUnavailable, "command_unavailable")
			return
		}
		if !fresh {
			writeJSON(w, http.StatusOK, commandResponse{State: "stale"})
			return
		}
		if _, ok := findCommandTarget(items, target); !ok {
			writeJSON(w, http.StatusOK, commandResponse{State: "stale"})
			return
		}
		claimTx, claimErr := h.db.BeginTx(r.Context(), nil)
		if claimErr != nil {
			writeError(w, http.StatusServiceUnavailable, "command_unavailable")
			return
		}
		defer func() { _ = claimTx.Rollback() }()
		operationUUID := uuid.New()
		var targetSeason any
		if target.Season != nil {
			targetSeason = *target.Season
		}
		result, insertErr := claimTx.ExecContext(r.Context(), `INSERT INTO public.simkl_episode_operations(id,simkl_user_id,media_type,simkl_item_id,numbering,season,episode_number,state) VALUES($1,$2,$3,$4,$5,$6,$7,'uncertain') ON CONFLICT DO NOTHING`, operationUUID, userID, target.Type, itemID, target.Numbering, targetSeason, target.Number)
		if insertErr != nil {
			writeError(w, http.StatusServiceUnavailable, "command_unavailable")
			return
		}
		rows, _ := result.RowsAffected()
		operationUUIDCreated := rows == 1
		if err := claimTx.QueryRowContext(r.Context(), `SELECT id FROM public.simkl_episode_operations WHERE simkl_user_id=$1 AND media_type=$2 AND simkl_item_id=$3 AND numbering=$4 AND COALESCE(season,0)=COALESCE($5::integer,0) AND episode_number=$6`, userID, target.Type, itemID, target.Numbering, targetSeason, target.Number).Scan(&operationUUID); err != nil {
			writeError(w, http.StatusServiceUnavailable, "command_unavailable")
			return
		}
		if _, err := claimTx.ExecContext(r.Context(), `UPDATE public.simkl_command_confirmations SET status='claimed',operation_id=$2 WHERE id=$1 AND status='pending'`, confirmationID, operationUUID); err != nil {
			writeError(w, http.StatusServiceUnavailable, "command_unavailable")
			return
		}
		if err := claimTx.Commit(); err != nil {
			writeError(w, http.StatusServiceUnavailable, "command_unavailable")
			return
		}
		response, statusCode, finishErr := h.finishCommandConfirmation(r, userID, target, operationUUID, operationUUIDCreated, access)
		if finishErr != nil {
			writeEpisodeOperationError(w, statusCode, finishErr)
			return
		}
		if err := accountTx.Commit(); err != nil {
			writeError(w, http.StatusServiceUnavailable, "command_unavailable")
			return
		}
		writeJSON(w, http.StatusOK, response)
		return
	}
	if status != "claimed" || !operationID.Valid {
		writeJSON(w, http.StatusOK, commandResponse{State: "stale"})
		return
	}
	operationUUID, parseErr := uuid.Parse(operationID.String)
	if parseErr != nil {
		writeError(w, http.StatusServiceUnavailable, "command_unavailable")
		return
	}
	response, statusCode, finishErr := h.finishCommandConfirmation(r, userID, target, operationUUID, false, access)
	if finishErr != nil {
		writeEpisodeOperationError(w, statusCode, finishErr)
		return
	}
	if err := accountTx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "command_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (h *Handler) CancelCommand(w http.ResponseWriter, r *http.Request) {
	var req commandConfirmationRequest
	if decodeBody(r, &req) != nil {
		writeError(w, http.StatusBadRequest, "invalid_confirmation")
		return
	}
	confirmationID, err := uuid.Parse(req.ConfirmationID)
	if err != nil || confirmationID.String() != req.ConfirmationID {
		writeError(w, http.StatusBadRequest, "invalid_confirmation")
		return
	}
	tx, userID, _, _, err := h.beginLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	sessionHash, err := librarySessionHash(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	result, err := tx.ExecContext(r.Context(), `UPDATE public.simkl_command_confirmations SET status='canceled' WHERE id=$1 AND session_token_hash=$2 AND simkl_user_id=$3 AND status='pending' AND expires_at>$4`, confirmationID, sessionHash, userID, h.now().UTC())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "command_unavailable")
		return
	}
	count, err := result.RowsAffected()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "command_unavailable")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "command_unavailable")
		return
	}
	state := "stale"
	if count == 1 {
		state = "canceled"
	}
	writeJSON(w, http.StatusOK, commandResponse{State: state})
}

func (h *Handler) finishCommandConfirmation(r *http.Request, userID int64, target commandTarget, operationID uuid.UUID, writeIfNew bool, access string) (watchedEpisodeResponse, int, error) {
	itemID := targetIntID(target.ID)
	req := watchedEpisodeRequest{Type: target.Type, ID: target.ID, Numbering: target.Numbering, Season: target.Season, Number: target.Number, Action: "verify"}
	if writeIfNew {
		req.Action = "submit"
	}
	response, status, err := h.processEpisodeOperation(r.Context(), userID, itemID, req, access, writeIfNew)
	if err != nil {
		return watchedEpisodeResponse{}, status, err
	}
	return response, http.StatusOK, nil
}

func loadCommandTargets(ctx context.Context, tx *sql.Tx, userID int64, now time.Time) ([]commandTarget, bool, error) {
	var success, retry sql.NullTime
	var projectionDirty bool
	if err := tx.QueryRowContext(ctx, `SELECT last_success_at,retry_at,projection_dirty FROM public.simkl_library_sync WHERE simkl_user_id=$1`, userID).Scan(&success, &retry, &projectionDirty); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if projectionDirty || !success.Valid || success.Time.Before(now.Add(-commandSnapshotFreshness)) || (retry.Valid && retry.Time.After(now)) {
		return nil, false, nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT media_type,simkl_item_id,title,next_watch_numbering,next_watch_season,next_watch_number FROM public.simkl_library_items WHERE simkl_user_id=$1 AND status='watching' AND next_watch_state='ready' ORDER BY last_watched_at DESC NULLS LAST,media_type,simkl_item_id`, userID)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	items := make([]commandTarget, 0, 8)
	for rows.Next() {
		var target commandTarget
		var id int64
		var season sql.NullInt64
		if err := rows.Scan(&target.Type, &id, &target.Title, &target.Numbering, &season, &target.Number); err != nil {
			return nil, false, err
		}
		target.ID = strconv.FormatInt(id, 10)
		if season.Valid {
			value := int(season.Int64)
			target.Season = &value
		}
		if validWatchedEpisodeRequest(watchedEpisodeRequest{Type: target.Type, ID: target.ID, Numbering: target.Numbering, Season: target.Season, Number: target.Number, Action: "submit"}) {
			items = append(items, target)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	return items, true, nil
}

func parseCommand(text string) (commandIntent, string, *commandCoordinate) {
	normalized := normalizeCommandText(text)
	switch normalized {
	case "cancel", "cancel that", "never mind", "nevermind", "stop":
		return commandCancel, "", nil
	}
	if strings.Contains(" "+normalized+" ", " don't ") || strings.Contains(" "+normalized+" ", " do not ") || strings.Contains(" "+normalized+" ", " never ") || strings.HasPrefix(normalized, "not ") {
		return commandUnsupported, "", nil
	}
	switch normalized {
	case "what's next", "what is next", "what's next up", "what is next up", "what comes next":
		return commandNextUp, "", nil
	case "mark this episode watched", "mark it watched", "watch this episode", "mark that episode watched":
		return commandContextualMark, "", nil
	}
	if match := commandTitlePattern.FindStringSubmatch(normalized); len(match) == 5 {
		if match[2] != "" {
			season, err1 := strconv.Atoi(match[2])
			number, err2 := strconv.Atoi(match[3])
			if err1 != nil || err2 != nil || season > 99 || number > 9999 {
				return commandUnsupported, "", nil
			}
			return commandMark, strings.TrimSpace(match[1]), &commandCoordinate{numbering: "season", season: &season, number: number}
		}
		number, err := strconv.Atoi(match[4])
		if err != nil || number > 99999 {
			return commandUnsupported, "", nil
		}
		return commandMark, strings.TrimSpace(match[1]), &commandCoordinate{numbering: "absolute", number: number}
	}
	if match := commandSeriesPattern.FindStringSubmatch(normalized); len(match) == 2 {
		return commandMark, strings.TrimSpace(match[1]), nil
	}
	return commandUnsupported, "", nil
}

func normalizeCommandText(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.NewReplacer("’", "'", "?", "", "!", "", ".", "", "  ", " ", "  ", " ").Replace(value)
	return strings.Join(strings.Fields(value), " ")
}

func findCommandTarget(items []commandTarget, wanted commandTarget) (commandTarget, bool) {
	for _, item := range items {
		if item.Type == wanted.Type && item.ID == wanted.ID && item.Numbering == wanted.Numbering && item.Number == wanted.Number && sameCommandSeason(item.Season, wanted.Season) && (wanted.Title == "" || normalizeCommandText(item.Title) == normalizeCommandText(wanted.Title)) {
			return item, true
		}
	}
	return commandTarget{}, false
}

func sameCommandSeason(a, b *int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func boundedCommandChoices(items []commandTarget) []commandTarget {
	if len(items) > 5 {
		items = items[:5]
	}
	return items
}

func validCommandScope(scope commandScope) bool {
	if scope.Type != "show" && scope.Type != "anime" {
		return false
	}
	id, err := strconv.ParseInt(scope.ID, 10, 64)
	return err == nil && id > 0 && strconv.FormatInt(id, 10) == scope.ID
}

func commandTargetInScope(target commandTarget, scope commandScope) bool {
	return target.Type == scope.Type && target.ID == scope.ID
}

func targetIntID(id string) int64 {
	value, _ := strconv.ParseInt(id, 10, 64)
	return value
}
