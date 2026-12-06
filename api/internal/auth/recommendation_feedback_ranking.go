package auth

import (
	"context"
	"database/sql"
	"time"
)

type directFeedbackSignal struct {
	MediaType string
	ItemID    int64
	Action    string
}

func loadDirectFeedbackSignals(ctx context.Context, tx *sql.Tx, userID int64, now time.Time) ([]directFeedbackSignal, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT DISTINCT ON (media_type, simkl_item_id) media_type, simkl_item_id, action
FROM public.simkl_recommendation_feedback
WHERE simkl_user_id=$1 AND scope='solo' AND action IN ('loved','not_for_me') AND expires_at>$2
ORDER BY media_type, simkl_item_id, updated_at DESC, candidate_impression_id DESC`, userID, now.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	signals := make([]directFeedbackSignal, 0)
	for rows.Next() {
		var signal directFeedbackSignal
		if err := rows.Scan(&signal.MediaType, &signal.ItemID, &signal.Action); err != nil {
			return nil, err
		}
		signals = append(signals, signal)
	}
	return signals, rows.Err()
}
