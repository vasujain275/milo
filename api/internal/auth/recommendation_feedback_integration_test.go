//go:build integration

package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestRecommendationFeedbackPostgresReplayScopeAndUniqueness(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 951, 952)
	now := time.Now().UTC().Truncate(time.Second)
	h.now = func() time.Time { return now }
	parentID, candidateID := uuid.New(), uuid.New()
	if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impressions
(id,simkl_user_id,member_user_id,request_id,request_fingerprint,controls,response,taste_profile_used,source,expires_at)
VALUES($1,951,951,$2,decode(repeat('ab',32),'hex'),'{"together":true}','{}',false,'tonight',$3)`, parentID, uuid.New(), now.Add(30*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impression_cards
(id,simkl_user_id,impression_id,media_type,simkl_item_id,position,card) VALUES($1,951,$2,'movie',42,0,'{}')`, candidateID, parentID); err != nil {
		t.Fatal(err)
	}
	requestID := uuid.New()
	body := `{"request_id":"` + requestID.String() + `","candidate_impression_id":"` + candidateID.String() + `","media_type":"movie","simkl_item_id":"42","action":"loved"}`
	first := sendRecommendationFeedback(h, tokens[951], body)
	if first.Code != http.StatusOK {
		t.Fatalf("submit feedback = %d %s", first.Code, first.Body.String())
	}
	var response recommendationFeedbackResponse
	if err := json.Unmarshal(first.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Scope != "group_session" || response.Action != "loved" || response.RequestID != requestID.String() || response.CandidateImpressionID != candidateID.String() || response.ExpiresAt.Sub(now.Add(24*time.Hour)) > time.Second || response.ExpiresAt.Before(now.Add(24*time.Hour).Add(-time.Second)) {
		t.Fatalf("initial response = %#v, expected group scope and 24-hour cap", response)
	}
	replay := sendRecommendationFeedback(h, tokens[951], body)
	if replay.Code != http.StatusOK || replay.Body.String() != first.Body.String() {
		t.Fatalf("replay differs: first=%d %s replay=%d %s", first.Code, first.Body.String(), replay.Code, replay.Body.String())
	}
	conflict := sendRecommendationFeedback(h, tokens[951], strings.Replace(body, `"loved"`, `"not_tonight"`, 1))
	if conflict.Code != http.StatusConflict || !strings.Contains(conflict.Body.String(), `"feedback_request_conflict"`) {
		t.Fatalf("same request with changed payload = %d %s", conflict.Code, conflict.Body.String())
	}
	secondRequest := uuid.NewString()
	duplicate := sendRecommendationFeedback(h, tokens[951], strings.Replace(body, requestID.String(), secondRequest, 1))
	if duplicate.Code != http.StatusConflict || !strings.Contains(duplicate.Body.String(), `"feedback_already_exists"`) {
		t.Fatalf("fresh request for active card = %d %s", duplicate.Code, duplicate.Body.String())
	}
	foreign := sendRecommendationFeedback(h, tokens[952], body)
	if foreign.Code != http.StatusNotFound || !strings.Contains(foreign.Body.String(), `"feedback_impression_not_found"`) {
		t.Fatalf("foreign impression = %d %s", foreign.Code, foreign.Body.String())
	}
	mismatchBody := strings.Replace(body, requestID.String(), uuid.NewString(), 1)
	mismatch := sendRecommendationFeedback(h, tokens[951], strings.Replace(mismatchBody, `"movie"`, `"show"`, 1))
	if mismatch.Code != http.StatusNotFound || !strings.Contains(mismatch.Body.String(), `"feedback_impression_not_found"`) {
		t.Fatalf("typed mismatch = %d %s", mismatch.Code, mismatch.Body.String())
	}
	if _, err := db.Exec(`DELETE FROM public.simkl_tonight_impressions WHERE id=$1`, parentID); err != nil {
		t.Fatal(err)
	}
	var remaining int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_recommendation_feedback WHERE simkl_user_id=951 AND request_id=$1`, requestID).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 0 {
		t.Fatalf("parent impression deletion left %d feedback rows", remaining)
	}
}

func TestRecommendationFeedbackPostgresExpiryCleanupAndConcurrentCardClaim(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 953)
	now := time.Now().UTC().Truncate(time.Second)
	h.now = func() time.Time { return now }
	parentID := uuid.New()
	if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impressions
(id,simkl_user_id,member_user_id,request_id,request_fingerprint,controls,response,taste_profile_used,source,expires_at)
VALUES($1,953,953,$2,decode(repeat('ab',32),'hex'),'{}','{}',false,'discover',$3)`, parentID, uuid.New(), now.Add(30*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	staleCard, raceCard := uuid.New(), uuid.New()
	for i, candidateID := range []uuid.UUID{staleCard, raceCard} {
		if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impression_cards
(id,simkl_user_id,impression_id,media_type,simkl_item_id,position,card) VALUES($1,953,$2,'show',$3,$4,'{}')`, candidateID, parentID, 80+i, i); err != nil {
			t.Fatal(err)
		}
	}
	staleRequestID := uuid.New()
	if _, err := db.Exec(`INSERT INTO public.simkl_recommendation_feedback
(simkl_user_id,request_id,candidate_impression_id,media_type,simkl_item_id,action,scope,expires_at)
VALUES(953,$1,$2,'show',80,'loved','solo',now()-interval '1 second')`, staleRequestID, staleCard); err != nil {
		t.Fatal(err)
	}
	notTonightID := uuid.NewString()
	body := `{"request_id":"` + notTonightID + `","candidate_impression_id":"` + staleCard.String() + `","media_type":"show","simkl_item_id":"80","action":"not_tonight"}`
	result := sendRecommendationFeedback(h, tokens[953], body)
	var response recommendationFeedbackResponse
	if result.Code != http.StatusOK || json.Unmarshal(result.Body.Bytes(), &response) != nil {
		t.Fatalf("submit after expired row = %d %s", result.Code, result.Body.String())
	}
	if response.Scope != "solo" || response.ExpiresAt.Before(now.Add(24*time.Hour).Add(-time.Second)) || response.ExpiresAt.After(now.Add(24*time.Hour).Add(time.Second)) {
		t.Fatalf("not-tonight response = %#v, expected solo 24-hour expiry", response)
	}
	var staleCount int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_recommendation_feedback WHERE simkl_user_id=953 AND request_id=$1`, staleRequestID).Scan(&staleCount); err != nil || staleCount != 0 {
		t.Fatalf("expired feedback remains: count=%d err=%v", staleCount, err)
	}
	var wg sync.WaitGroup
	statuses := make(chan int, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			requestBody := `{"request_id":"` + uuid.NewString() + `","candidate_impression_id":"` + raceCard.String() + `","media_type":"show","simkl_item_id":"81","action":"loved"}`
			statuses <- sendRecommendationFeedback(h, tokens[953], requestBody).Code
		}()
	}
	wg.Wait()
	close(statuses)
	accepted, rejected := 0, 0
	for status := range statuses {
		if status == http.StatusOK {
			accepted++
		} else if status == http.StatusConflict {
			rejected++
		} else {
			t.Fatalf("concurrent feedback status = %d, want 200 or 409", status)
		}
	}
	if accepted != 1 || rejected != 1 {
		t.Fatalf("concurrent card claims accepted/rejected=%d/%d, want 1/1", accepted, rejected)
	}
}

func sendRecommendationFeedback(h *Handler, token, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/api/v1/recommendations/feedback", strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.SubmitRecommendationFeedback(w, r)
	return w
}
