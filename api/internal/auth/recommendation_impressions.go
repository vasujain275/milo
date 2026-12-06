package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
)

type recommendationImpressionCard struct {
	ID        uuid.UUID
	MediaType string
	ItemID    int64
	Position  int16
	Card      json.RawMessage
}

type recommendationImpressionStored struct {
	ID                 uuid.UUID
	RequestFingerprint []byte
	TasteFingerprint   []byte
	TasteProfileUsed   bool
	Response           []byte
}

func createRecommendationImpression(ctx context.Context, tx *sql.Tx, userID int64, role, source string, impressionID, requestID uuid.UUID, requestFingerprint, tasteFingerprint []byte, tasteProfileUsed bool, controls, response json.RawMessage, cards []recommendationImpressionCard) error {
	if tx == nil || userID <= 0 || (role != "admin" && role != "member") || (source != "discover" && source != "chat") || impressionID == uuid.Nil || requestID == uuid.Nil || len(requestFingerprint) != 32 || len(cards) > 12 {
		return errors.New("invalid recommendation impression")
	}
	if tasteProfileUsed && len(tasteFingerprint) != 32 || !tasteProfileUsed && len(tasteFingerprint) != 0 || source == "chat" && tasteProfileUsed {
		return errors.New("invalid recommendation impression taste metadata")
	}
	if !jsonObject(controls) || string(controls) != "{}" || !jsonObject(response) {
		return errors.New("invalid recommendation impression snapshot")
	}
	if source == "chat" && string(response) != "{}" {
		return errors.New("chat impression snapshots cannot contain conversation data")
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM public.simkl_tonight_impressions WHERE simkl_user_id=$1 AND expires_at<=now()`, userID); err != nil {
		return err
	}
	var adminID, memberID any
	if role == "admin" {
		adminID = userID
	} else {
		memberID = userID
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO public.simkl_tonight_impressions (id,simkl_user_id,admin_user_id,member_user_id,request_id,request_fingerprint,taste_fingerprint,controls,response,taste_profile_used,refine_from_impression_id,refine_from_candidate_id,source) VALUES ($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9::jsonb,$10,NULL,NULL,$11)`, impressionID, userID, adminID, memberID, requestID, requestFingerprint, nullableBytes(tasteFingerprint), controls, response, tasteProfileUsed, source); err != nil {
		return err
	}
	for _, card := range cards {
		if card.ID == uuid.Nil || card.ItemID <= 0 || card.Position < 0 || card.Position > 11 || !recommendationMediaType(card.MediaType) || !jsonObject(card.Card) {
			return errors.New("invalid recommendation impression card")
		}
		if err := insertRecommendationImpressionCard(ctx, tx, userID, impressionID, card); err != nil {
			return err
		}
	}
	return nil
}

func insertRecommendationImpressionCard(ctx context.Context, tx *sql.Tx, userID int64, impressionID uuid.UUID, card recommendationImpressionCard) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO public.simkl_tonight_impression_cards (id,simkl_user_id,impression_id,media_type,simkl_item_id,position,card) VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb)`, card.ID, userID, impressionID, card.MediaType, card.ItemID, card.Position, card.Card)
	return err
}

func getRecommendationImpressionByRequest(ctx context.Context, tx *sql.Tx, userID int64, source string, requestID uuid.UUID) (recommendationImpressionStored, error) {
	var stored recommendationImpressionStored
	if tx == nil || userID <= 0 || (source != "discover" && source != "chat") || requestID == uuid.Nil {
		return stored, errors.New("invalid recommendation impression lookup")
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM public.simkl_tonight_impressions WHERE simkl_user_id=$1 AND expires_at<=now()`, userID); err != nil {
		return stored, err
	}
	err := tx.QueryRowContext(ctx, `SELECT id,request_fingerprint,taste_fingerprint,taste_profile_used,response FROM public.simkl_tonight_impressions WHERE simkl_user_id=$1 AND source=$2 AND request_id=$3 AND expires_at>now()`, userID, source, requestID).Scan(&stored.ID, &stored.RequestFingerprint, &stored.TasteFingerprint, &stored.TasteProfileUsed, &stored.Response)
	return stored, err
}

func jsonObject(raw json.RawMessage) bool {
	var object map[string]json.RawMessage
	return json.Unmarshal(raw, &object) == nil && object != nil
}

func recommendationMediaType(value string) bool {
	return value == "movie" || value == "show" || value == "anime"
}
