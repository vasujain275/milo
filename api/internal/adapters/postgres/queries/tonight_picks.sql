-- name: DeleteExpiredTonightPicks :exec
DELETE FROM public.simkl_tonight_impressions
WHERE simkl_user_id = $1 AND expires_at <= now();

-- name: GetTonightPickByRequest :one
SELECT id, simkl_user_id, request_id, request_fingerprint, taste_fingerprint,
       controls, response, taste_profile_used, refine_from_impression_id,
       refine_from_candidate_id, source, created_at, expires_at
FROM public.simkl_tonight_impressions
WHERE simkl_user_id = $1 AND source = 'tonight' AND request_id = $2 AND expires_at > now();

-- name: GetTonightPickByID :one
SELECT id, simkl_user_id, request_id, request_fingerprint, taste_fingerprint,
       controls, response, taste_profile_used, refine_from_impression_id,
       refine_from_candidate_id, source, created_at, expires_at
FROM public.simkl_tonight_impressions
WHERE simkl_user_id = $1 AND source = 'tonight' AND id = $2 AND expires_at > now();

-- name: CreateTonightPick :one
INSERT INTO public.simkl_tonight_impressions (
    id, simkl_user_id, admin_user_id, member_user_id, request_id,
    request_fingerprint, taste_fingerprint, controls, response, taste_profile_used,
    refine_from_impression_id, refine_from_candidate_id, source
)
VALUES (
    sqlc.arg(id), sqlc.arg(simkl_user_id), sqlc.narg(admin_user_id), sqlc.narg(member_user_id), sqlc.arg(request_id),
    sqlc.arg(request_fingerprint), sqlc.narg(taste_fingerprint), sqlc.arg(controls), sqlc.arg(response), sqlc.arg(taste_profile_used),
    sqlc.narg(refine_from_impression_id), sqlc.narg(refine_from_candidate_id), 'tonight'
)
RETURNING id, simkl_user_id, request_id, request_fingerprint, taste_fingerprint,
          controls, response, taste_profile_used, refine_from_impression_id,
          refine_from_candidate_id, source, created_at, expires_at;

-- name: CreateTonightPickCard :exec
INSERT INTO public.simkl_tonight_impression_cards (
    id, simkl_user_id, impression_id, media_type, simkl_item_id, position, card
)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: GetTonightPickCardForOwner :one
SELECT c.id, c.simkl_user_id, c.impression_id, c.media_type, c.simkl_item_id,
       c.position, c.card, p.request_id, p.request_fingerprint, p.taste_fingerprint,
       p.controls, p.response, p.taste_profile_used, p.created_at, p.expires_at
FROM public.simkl_tonight_impression_cards c
JOIN public.simkl_tonight_impressions p
  ON p.simkl_user_id = c.simkl_user_id AND p.id = c.impression_id
WHERE c.simkl_user_id = $1 AND c.id = $2 AND p.source = 'tonight' AND p.expires_at > now();
