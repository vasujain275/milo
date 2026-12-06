package auth

import (
	"context"
	"database/sql"
	"strconv"
	"time"
)

// applyRecommendationOutcomes links only provider event timestamps that are
// present in the current projection payload. It intentionally ignores status
// changes and keeps rating timestamps out of the durable library projection.
func applyRecommendationOutcomes(ctx context.Context, tx *sql.Tx, userID int64, watched, ratings, ratingDeltas []libraryItem, lowerBound, upperBound time.Time) error {
	for _, item := range watched {
		if item.LastWatchedAt == nil || !withinOutcomeCursor(*item.LastWatchedAt, lowerBound, upperBound) {
			continue
		}
		id, err := strconv.ParseInt(item.ID, 10, 64)
		if err != nil || id <= 0 {
			continue
		}
		if err := linkRecommendationOutcome(ctx, tx, userID, item.Type, id, "watched", "", *item.LastWatchedAt); err != nil {
			return err
		}
	}
	for _, item := range ratings {
		id, err := strconv.ParseInt(item.ID, 10, 64)
		if err != nil || id <= 0 || !item.ratingPresent {
			continue
		}
		if item.UserRating == nil {
			// A removed rating clears the current linked rating projection even
			// when the provider omits its per-title change timestamp.
			if _, err := tx.ExecContext(ctx, `DELETE FROM public.simkl_recommendation_outcomes WHERE simkl_user_id=$1 AND media_type=$2 AND simkl_item_id=$3 AND outcome_kind='rating'`, userID, item.Type, id); err != nil {
				return err
			}
			continue
		}
		if item.UserRatedAt == nil || !withinOutcomeCursor(*item.UserRatedAt, lowerBound, upperBound) {
			continue
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM public.simkl_recommendation_outcomes WHERE simkl_user_id=$1 AND media_type=$2 AND simkl_item_id=$3 AND outcome_kind='rating' AND observed_at<$4`, userID, item.Type, id, item.UserRatedAt.UTC()); err != nil {
			return err
		}
		band := recommendationRatingBand(*item.UserRating)
		if err := linkRecommendationOutcome(ctx, tx, userID, item.Type, id, "rating", band, *item.UserRatedAt); err != nil {
			return err
		}
	}
	for _, item := range ratingDeltas {
		if !item.ratingPresent || item.UserRatedAt != nil {
			continue
		}
		id, err := strconv.ParseInt(item.ID, 10, 64)
		if err != nil || id <= 0 {
			continue
		}
		// A ratings-feed row with no per-title timestamp still proves the
		// current rating changed; remove any now-stale linked rating outcome.
		if _, err := tx.ExecContext(ctx, `DELETE FROM public.simkl_recommendation_outcomes WHERE simkl_user_id=$1 AND media_type=$2 AND simkl_item_id=$3 AND outcome_kind='rating'`, userID, item.Type, id); err != nil {
			return err
		}
	}
	return nil
}

func withinOutcomeCursor(eventAt, lowerBound, upperBound time.Time) bool {
	return eventAt.After(lowerBound) && !eventAt.After(upperBound)
}

func linkRecommendationOutcome(ctx context.Context, tx *sql.Tx, userID int64, mediaType string, itemID int64, kind, band string, eventAt time.Time) error {
	if eventAt.IsZero() {
		return nil
	}
	var latest sql.NullTime
	err := tx.QueryRowContext(ctx, `SELECT max(observed_at) FROM public.simkl_recommendation_outcomes WHERE simkl_user_id=$1 AND media_type=$2 AND simkl_item_id=$3 AND outcome_kind=$4`, userID, mediaType, itemID, kind).Scan(&latest)
	if err != nil {
		return err
	}
	if latest.Valid && !eventAt.After(latest.Time) {
		return nil
	}
	var candidateID string
	err = tx.QueryRowContext(ctx, `
WITH eligible AS (
    SELECT c.id
    FROM public.simkl_tonight_impression_cards c
    JOIN public.simkl_tonight_impressions i ON i.simkl_user_id=c.simkl_user_id AND i.id=c.impression_id
    WHERE c.simkl_user_id=$1 AND c.media_type=$2 AND c.simkl_item_id=$3
      AND NOT (i.source='tonight' AND i.controls @> '{"together":true}'::jsonb)
      AND i.created_at < $4 AND i.expires_at > now() AND $4 <= now()
)
SELECT min(id::text) FROM eligible HAVING count(*)=1`, userID, mediaType, itemID, eventAt.UTC()).Scan(&candidateID)
	if err == sql.ErrNoRows {
		return nil // no active prior card, or multiple possible cards
	}
	if err != nil {
		return err
	}
	var ratingBand any
	if kind == "rating" {
		ratingBand = band
	}
	_, err = tx.ExecContext(ctx, `
INSERT INTO public.simkl_recommendation_outcomes
    (simkl_user_id,candidate_impression_id,media_type,simkl_item_id,outcome_kind,rating_band,observed_at,expires_at)
SELECT $1,$2::uuid,$3,$4,$5,$6,$7,LEAST(i.expires_at,$7::timestamptz + interval '30 days')
FROM public.simkl_tonight_impression_cards c
JOIN public.simkl_tonight_impressions i ON i.simkl_user_id=c.simkl_user_id AND i.id=c.impression_id
WHERE c.simkl_user_id=$1 AND c.id=$2::uuid AND i.expires_at>now()
ON CONFLICT (simkl_user_id,candidate_impression_id,outcome_kind) DO UPDATE SET
    rating_band=EXCLUDED.rating_band,
    observed_at=EXCLUDED.observed_at,
    expires_at=EXCLUDED.expires_at
WHERE public.simkl_recommendation_outcomes.observed_at < EXCLUDED.observed_at`, userID, candidateID, mediaType, itemID, kind, ratingBand, eventAt.UTC())
	return err
}

func recommendationRatingBand(rating int) string {
	switch {
	case rating >= 7:
		return "positive"
	case rating >= 5:
		return "neutral"
	default:
		return "negative"
	}
}

// RecommendationOutcomeMetrics returns fixed counts over unexpired private
// feedback, impressions, and linked provider outcomes for periodic telemetry.
func (h *Handler) RecommendationOutcomeMetrics(ctx context.Context) (RecommendationOutcomeSnapshot, error) {
	var result RecommendationOutcomeSnapshot
	err := h.db.QueryRowContext(ctx, `
WITH active_cards AS (
    SELECT c.simkl_user_id,c.id FROM public.simkl_tonight_impression_cards c
    JOIN public.simkl_tonight_impressions i ON i.simkl_user_id=c.simkl_user_id AND i.id=c.impression_id
    WHERE i.expires_at>now()
), feedback AS (
    SELECT count(*) FILTER (WHERE f.action='loved') AS loved,
           count(*) FILTER (WHERE f.action='not_for_me') AS not_for_me,
           count(*) FILTER (WHERE f.action='not_tonight') AS not_tonight
    FROM public.simkl_recommendation_feedback f
    JOIN active_cards c ON c.simkl_user_id=f.simkl_user_id AND c.id=f.candidate_impression_id
    WHERE f.expires_at>now()
), outcomes AS (
    SELECT count(*) FILTER (WHERE o.outcome_kind='watched') AS watched,
           count(*) FILTER (WHERE o.rating_band='positive') AS rating_positive,
           count(*) FILTER (WHERE o.rating_band='neutral') AS rating_neutral,
           count(*) FILTER (WHERE o.rating_band='negative') AS rating_negative
    FROM public.simkl_recommendation_outcomes o
    JOIN active_cards c ON c.simkl_user_id=o.simkl_user_id AND c.id=o.candidate_impression_id
    WHERE o.expires_at>now()
)
SELECT (SELECT count(*) FROM active_cards), feedback.loved, feedback.not_for_me, feedback.not_tonight,
       outcomes.watched, outcomes.rating_positive, outcomes.rating_neutral, outcomes.rating_negative
FROM feedback CROSS JOIN outcomes`).Scan(&result.ActiveCards, &result.Loved, &result.NotForMe, &result.NotTonight, &result.Watched, &result.RatingPositive, &result.RatingNeutral, &result.RatingNegative)
	return result, err
}

type RecommendationOutcomeSnapshot struct {
	ActiveCards    int64
	Loved          int64
	NotForMe       int64
	NotTonight     int64
	Watched        int64
	RatingPositive int64
	RatingNeutral  int64
	RatingNegative int64
}
