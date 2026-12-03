package auth

import (
	"database/sql"
	"net/http"
	"strconv"
	"time"
)

type nextUpSeries struct {
	ID     string  `json:"id"`
	Type   string  `json:"type"`
	Title  string  `json:"title"`
	Poster *string `json:"poster"`
}

type nextUpEpisode struct {
	Title     *string `json:"title"`
	Season    *int    `json:"season"`
	Number    int     `json:"number"`
	Numbering string  `json:"numbering"`
	AirDate   *string `json:"air_date"`
}

type nextUpResponse struct {
	State         string         `json:"state"`
	Series        *nextUpSeries  `json:"series"`
	Episode       *nextUpEpisode `json:"episode"`
	LastSuccessAt *time.Time     `json:"last_success_at"`
	LastAttemptAt *time.Time     `json:"last_attempt_at"`
	RetryAt       *time.Time     `json:"retry_at"`
}

func (h *Handler) NextUp(w http.ResponseWriter, r *http.Request) {
	tx, userID, _, _, err := h.beginCachedLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	response := nextUpResponse{State: "no_eligible_episode"}
	var success, attempt, retry sql.NullTime
	if err := tx.QueryRowContext(r.Context(), `SELECT last_success_at,last_attempt_at,retry_at FROM public.simkl_library_sync WHERE simkl_user_id=$1`, userID).Scan(&success, &attempt, &retry); err != nil && err != sql.ErrNoRows {
		writeError(w, http.StatusServiceUnavailable, "next_up_unavailable")
		return
	}
	response.LastSuccessAt = nullableUTCTime(success)
	response.LastAttemptAt = nullableUTCTime(attempt)
	response.RetryAt = nullableUTCTime(retry)

	selectedType, selectedID := r.URL.Query().Get("type"), r.URL.Query().Get("id")
	if (selectedType == "") != (selectedID == "") || (selectedType != "" && selectedType != "show" && selectedType != "anime") {
		writeError(w, http.StatusBadRequest, "invalid_selection")
		return
	}
	var id int64
	if selectedID != "" {
		parsed, parseErr := strconv.ParseInt(selectedID, 10, 64)
		if parseErr != nil || parsed <= 0 || strconv.FormatInt(parsed, 10) != selectedID {
			writeError(w, http.StatusBadRequest, "invalid_selection")
			return
		}
		id = parsed
	}
	query := `SELECT simkl_item_id,media_type,title,status,poster_url,last_watched_at,next_watch_state,next_watch_title,next_watch_season,next_watch_number,next_watch_numbering,next_watch_air_date FROM public.simkl_library_items WHERE simkl_user_id=$1 AND media_type IN ('show','anime')`
	args := []any{userID}
	if id > 0 {
		query += ` AND media_type=$2 AND simkl_item_id=$3`
		args = append(args, selectedType, id)
	}
	query += ` ORDER BY last_watched_at DESC NULLS LAST,media_type,simkl_item_id`
	rows, err := tx.QueryContext(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "next_up_unavailable")
		return
	}
	found, hadWatching := false, false
	for rows.Next() {
		var itemID int64
		var itemType, title, status, state string
		var poster sql.NullString
		var watched sql.NullTime
		var episodeTitle sql.NullString
		var season, number sql.NullInt64
		var numbering, airDate sql.NullString
		if err := rows.Scan(&itemID, &itemType, &title, &status, &poster, &watched, &state, &episodeTitle, &season, &number, &numbering, &airDate); err != nil {
			rows.Close()
			writeError(w, http.StatusServiceUnavailable, "next_up_unavailable")
			return
		}
		found = true
		if status != "watching" {
			continue
		}
		hadWatching = true
		if state == "no_eligible_episode" {
			continue
		}
		if id > 0 || state == "ready" || (state != "no_eligible_episode" && response.Series == nil) {
			setNextUpCandidate(&response, itemID, itemType, title, poster, state, episodeTitle, season, number, numbering, airDate)
		}
		if id > 0 || state == "ready" {
			break
		}
	}
	rowsErr := rows.Err()
	rows.Close()
	if rowsErr != nil {
		writeError(w, http.StatusServiceUnavailable, "next_up_unavailable")
		return
	}
	if id > 0 && !found {
		writeError(w, http.StatusNotFound, "series_not_found")
		return
	}
	if !found || !hadWatching {
		response.State = "no_eligible_episode"
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "next_up_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func setNextUpCandidate(response *nextUpResponse, itemID int64, itemType, title string, poster sql.NullString, state string, episodeTitle sql.NullString, season, number sql.NullInt64, numbering, airDate sql.NullString) {
	response.State = state
	series := &nextUpSeries{ID: strconv.FormatInt(itemID, 10), Type: itemType, Title: title}
	if poster.Valid {
		series.Poster = &poster.String
	}
	response.Series = series
	response.Episode = nil
	if state != "ready" {
		response.State = "unsupported"
		return
	}
	if !number.Valid || number.Int64 <= 0 || !numbering.Valid {
		response.State = "unsupported"
		return
	}
	episode := &nextUpEpisode{Number: int(number.Int64), Numbering: numbering.String}
	if episodeTitle.Valid {
		episode.Title = &episodeTitle.String
	}
	switch numbering.String {
	case "season":
		if itemType != "show" || !season.Valid || season.Int64 <= 0 {
			response.State = "unsupported"
			return
		}
		value := int(season.Int64)
		episode.Season = &value
	case "absolute":
		if itemType != "anime" || season.Valid {
			response.State = "unsupported"
			return
		}
	default:
		response.State = "unsupported"
		return
	}
	if airDate.Valid {
		episode.AirDate = &airDate.String
	}
	response.Episode = episode
}

func nullableUTCTime(value sql.NullTime) *time.Time {
	if !value.Valid {
		return nil
	}
	result := value.Time.UTC()
	return &result
}
